package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
)

// 每日方案分析额度（2026-11-04，2026-11-05 升级为可配置次数）
//
// 业务约定：顶部「一键生成全部」每日对每个用户可执行的次数由管理后台设置
// （merchant_users.daily_analysis_limit，0 = 不限；unlimited_analysis=1 亦视为不限），
// 默认每日 1 次；记录表 analysis_daily_runs 按 (user_id, run_date) 统计当日已用次数。

// ensureAnalysisDailyRuns 建表（幂等，启动时调用）
func ensureAnalysisDailyRuns(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS analysis_daily_runs (
  id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  run_date DATE NOT NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (id),
  KEY idx_analysis_daily_user_date (user_id, run_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	// 兼容升级（2026-11-05）：旧表 (user_id, run_date) 唯一，只能记录当日一次；
	// 支持「每日分析次数 > 1」后需去掉唯一约束，改为普通索引。
	var uniqueCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = 'analysis_daily_runs'
		AND index_name = 'uniq_analysis_daily_user_date'`).Scan(&uniqueCount); err != nil {
		return err
	}
	if uniqueCount > 0 {
		if _, err := db.Exec(`ALTER TABLE analysis_daily_runs DROP INDEX uniq_analysis_daily_user_date`); err != nil {
			return err
		}
	}
	var indexCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = 'analysis_daily_runs'
		AND index_name = 'idx_analysis_daily_user_date'`).Scan(&indexCount); err != nil {
		return err
	}
	if indexCount == 0 {
		if _, err := db.Exec(`ALTER TABLE analysis_daily_runs ADD INDEX idx_analysis_daily_user_date (user_id, run_date)`); err != nil {
			return err
		}
	}
	return nil
}

// analysisDailyQuota 读取该用户当日已用次数与每日上限。
// 上限来源 merchant_users.daily_analysis_limit（0 = 不限）；unlimited_analysis=1 亦视为不限；
// 查询失败按每日 1 次处理（保守兜底）。
func (a *app) analysisDailyQuota(userID string) (used int, limit int, unlimited bool) {
	var flag, lim int
	if err := a.db.QueryRow(
		`SELECT COALESCE(daily_analysis_limit, 1), COALESCE(unlimited_analysis, 0) FROM merchant_users WHERE id = ?`, userID,
	).Scan(&lim, &flag); err != nil {
		return 0, 1, false
	}
	if lim < 0 {
		lim = 0
	}
	today := beijingNow().Format("2006-01-02")
	if err := a.db.QueryRow(
		`SELECT COUNT(*) FROM analysis_daily_runs WHERE user_id = ? AND run_date = ?`, userID, today,
	).Scan(&used); err != nil {
		return 0, lim, flag == 1 || lim == 0
	}
	return used, lim, flag == 1 || lim == 0
}

// isUnlimitedAnalysis 判断该用户是否开启「无限次分析」。
// 开启后「一键生成全部」不受每日次数限制；查询失败按受限处理。
func (a *app) isUnlimitedAnalysis(userID string) bool {
	_, _, unlimited := a.analysisDailyQuota(userID)
	return unlimited
}

// POST /api/analysis/daily-run/claim —— 占用当日额度
func (a *app) handleAnalysisDailyRunClaim(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "方法不允许", 40005)
		return
	}
	var payload struct {
		ShopID string `json:"shopId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&payload)

	now := beijingNow()
	today := now.Format("2006-01-02")
	used, limit, unlimited := a.analysisDailyQuota(user.ID)
	// allowed：无限次分析，或当日已用次数未达上限（analysis_daily_runs 每次分析记一行）
	allowed := unlimited || used < limit
	if allowed {
		id := fmt.Sprintf("adr_%s_%s_%d", user.ID, today, now.UnixNano())
		if _, err := a.db.Exec(
			`INSERT INTO analysis_daily_runs (id, user_id, run_date, created_at) VALUES (?, ?, ?, ?)`,
			id, user.ID, today, cstTimeString(now),
		); err != nil {
			writeError(w, http.StatusInternalServerError, "记录每日分析额度失败", 50000)
			return
		}
		used++
	}
	message := ""
	if !allowed {
		message = fmt.Sprintf("今日方案分析已执行 %d 次，已达每日上限（%d 次），请明日再试", used, limit)
	}
	writeSuccess(w, map[string]interface{}{
		"allowed":    allowed,
		"unlimited":  unlimited,
		"runDate":    today,
		"usedToday":  used,
		"dailyLimit": limit,
		"message":    message,
	})
}

// isAnalysisDailyRunClaimed 判断该用户今日是否已占用「一键生成全部」额度。
// 执行方案已并入统一入口（2026-11-04），其生成接口凭本标记放行，不再单独计数。
func (a *app) isAnalysisDailyRunClaimed(userID string) (bool, error) {
	today := beijingNow().Format("2006-01-02")
	var count int
	if err := a.db.QueryRow(
		`SELECT COUNT(*) FROM analysis_daily_runs WHERE user_id = ? AND run_date = ?`, userID, today,
	).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// GET /api/analysis/daily-run/status —— 查询当日额度与最近一次执行日期
func (a *app) handleAnalysisDailyRunStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "方法不允许", 40005)
		return
	}
	today := beijingNow().Format("2006-01-02")
	used, limit, unlimited := a.analysisDailyQuota(user.ID)
	var lastDate string
	_ = a.db.QueryRow(
		`SELECT COALESCE(DATE_FORMAT(MAX(run_date), '%Y-%m-%d'), '') FROM analysis_daily_runs WHERE user_id = ?`, user.ID,
	).Scan(&lastDate)
	writeSuccess(w, map[string]interface{}{
		"claimedToday": !unlimited && used >= limit,
		"unlimited":    unlimited,
		"runDate":      today,
		"usedToday":    used,
		"dailyLimit":   limit,
		"lastRunDate":  lastDate,
	})
}
