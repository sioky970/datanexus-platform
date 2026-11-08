package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 采集失败证据（2026-11-04，客户端开发）
//
// 业务约定：采集流程中任一页面失败时，客户端（sidecar）把失败现场上报平台：
//   - 失败页面 URL / 页面类型 / 错误信息 / 页面标题
//   - 页面正文摘录与 DOM 摘录（便于定位选择器或页面结构变化）
//   - 失败页面截图（base64 JPEG，单张 ≤ 400KB，单次运行最多 3 张）
//
// 数据独立表 collect_flow_failures，不写入 collect_flow_runs（避免大字段拖慢台账查询）。
// 管理后台可经 GET /api/admin/collect-failures 查询、GET .../{id} 查看截图与页面摘录。

const (
	collectFailureMaxTextChars  = 8000
	collectFailureMaxShotChars  = 700000 // base64 约 512KB 原图
	collectFailureMaxPerRequest = 3
)

// ensureCollectFailures 建表（幂等，启动时调用）
func ensureCollectFailures(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_flow_failures (
  id VARCHAR(64) NOT NULL,
  run_id VARCHAR(64) NOT NULL DEFAULT '',
  user_id VARCHAR(64) NOT NULL DEFAULT '',
  merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  flow_code VARCHAR(128) NOT NULL DEFAULT '',
  page_url VARCHAR(512) NOT NULL DEFAULT '',
  page_type VARCHAR(128) NOT NULL DEFAULT '',
  error_message TEXT,
  page_title VARCHAR(255) NOT NULL DEFAULT '',
  page_text LONGTEXT,
  dom_excerpt LONGTEXT,
  screenshot_base64 LONGTEXT,
  client_version VARCHAR(64) NOT NULL DEFAULT '',
  captured_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (id),
  KEY idx_collect_failure_user (user_id, created_at),
  KEY idx_collect_failure_run (run_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	return err
}

// collectFailureRequest 客户端上报的失败证据（字段与引擎 sidecar 一一对应，未知字段会被拒绝）
type collectFailureRequest struct {
	FlowCode         string `json:"flowCode"`
	PageURL          string `json:"pageUrl"`
	PageType         string `json:"pageType"`
	Error            string `json:"error"`
	PageTitle        string `json:"pageTitle"`
	PageText         string `json:"pageText"`
	DOMExcerpt       string `json:"domExcerpt"`
	ScreenshotBase64 string `json:"screenshotBase64"`
	CapturedAt       string `json:"capturedAt"`
	ClientVersion    string `json:"clientVersion"`
}

// POST /api/collect-flow-runs/{runId}/failure —— 上报单页失败证据
func (a *app) handleCollectFlowRunFailure(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimSuffix(r.URL.Path, "/")
	runID := ""
	if i := strings.Index(trimmed, "/api/collect-flow-runs/"); i == 0 {
		rest := strings.TrimPrefix(trimmed, "/api/collect-flow-runs/")
		runID = strings.TrimSuffix(rest, "/failure")
	}
	if runID == "" || strings.Contains(runID, "/") {
		writeError(w, http.StatusBadRequest, "runId 不合法", 40001)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取上报内容失败", 40001)
		return
	}
	defer r.Body.Close()
	var req collectFailureRequest
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "上报内容格式错误: "+err.Error(), 40001)
		return
	}

	// 归属校验：run 必须属于当前商户（商户通道）；上传密钥通道按 run 记录归属
	var runMerchant, runShop, runFlowCode string
	var runStarted time.Time
	err = a.db.QueryRow(`SELECT merchant_id, shop_id, flow_code, started_at FROM collect_flow_runs WHERE id = ?`, runID).
		Scan(&runMerchant, &runShop, &runFlowCode, &runStarted)
	if err != nil {
		if err == sql.ErrNoRows {
			// 记录尚未建立（极早期失败）：仍允许落库，归属取当前商户
			runMerchant, runShop = user.MerchantID, ""
		} else {
			writeError(w, http.StatusInternalServerError, "查询采集记录失败: "+err.Error(), 50000)
			return
		}
	} else if user != zeroCollectionUser && runMerchant != user.MerchantID {
		writeError(w, http.StatusForbidden, "无权上报该采集记录的失败证据", 40301)
		return
	}
	if req.FlowCode == "" {
		req.FlowCode = runFlowCode
	}
	// 同一页面同一错误在 5 分钟内只落一条，避免失败重试刷屏
	var dup int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM collect_flow_failures
		WHERE run_id = ? AND page_url = ? AND created_at >= ?`, runID, req.PageURL, time.Now().UTC().Add(-5*time.Minute)).Scan(&dup)
	if dup > 0 {
		writeSuccess(w, map[string]interface{}{"ok": true, "dedup": true})
		return
	}

	id := "cff_" + randomTokenOrTime()
	captured := time.Now().UTC()
	if strings.TrimSpace(req.CapturedAt) != "" {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(req.CapturedAt)); err == nil {
			captured = t.UTC()
		}
	}
	shot := strings.TrimSpace(req.ScreenshotBase64)
	if len(shot) > collectFailureMaxShotChars {
		shot = ""
	}
	_, err = a.db.Exec(`INSERT INTO collect_flow_failures
		(id, run_id, user_id, merchant_id, shop_id, flow_code, page_url, page_type, error_message,
		 page_title, page_text, dom_excerpt, screenshot_base64, client_version, captured_at, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, runID, user.ID, runMerchant, runShop, req.FlowCode,
		truncateRunes(req.PageURL, 500), truncateRunes(req.PageType, 120), truncateRunes(req.Error, 4000),
		truncateRunes(req.PageTitle, 250), truncateRunes(req.PageText, collectFailureMaxTextChars),
		truncateRunes(req.DOMExcerpt, collectFailureMaxTextChars), shot,
		truncateRunes(req.ClientVersion, 60), captured, time.Now().UTC(),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存失败证据失败: "+err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"ok": true, "id": id})
}

// randomTokenOrTime 生成失败证据 ID 后缀（时间戳 + 纳秒余数，保证唯一即可）
func randomTokenOrTime() string {
	return fmt.Sprintf("%d%d", time.Now().UnixNano(), time.Now().UnixNano()%100000)
}

// GET /api/admin/collect-failures —— 管理后台查询失败证据列表（不含截图与大文本）
func (a *app) handleAdminCollectFailures(w http.ResponseWriter, r *http.Request, admin *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	days := 7
	if n, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("days"))); err == nil {
		days = clampInt(n, 1, 90)
	}
	limit := 100
	if n, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit"))); err == nil {
		limit = clampInt(n, 1, 500)
	}
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))

	query := `SELECT id, run_id, user_id, merchant_id, shop_id, flow_code, page_url, page_type,
		error_message, page_title, client_version, captured_at, created_at,
		CASE WHEN screenshot_base64 IS NULL OR screenshot_base64 = '' THEN 0 ELSE 1 END AS has_shot
		FROM collect_flow_failures WHERE created_at >= ?`
	args := []interface{}{time.Now().UTC().AddDate(0, 0, -days)}
	if userID != "" {
		query += " AND user_id = ?"
		args = append(args, userID)
	}
	if shopID != "" {
		query += " AND shop_id = ?"
		args = append(args, shopID)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0, limit)
	for rows.Next() {
		var (
			id, runID, uid, mid, sid, flowCode, pageURL, pageType string
			errMsg, pageTitle, clientVersion                      string
			captured, created                                     time.Time
			hasShot                                               int
		)
		if err := rows.Scan(&id, &runID, &uid, &mid, &sid, &flowCode, &pageURL, &pageType,
			&errMsg, &pageTitle, &clientVersion, &captured, &created, &hasShot); err != nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"id": id, "runId": runID, "userId": uid, "merchantId": mid, "shopId": sid,
			"flowCode": flowCode, "pageUrl": pageURL, "pageType": pageType,
			"error": errMsg, "pageTitle": pageTitle, "clientVersion": clientVersion,
			"capturedAt": captured.In(cstLocation).Format("2006-01-02 15:04:05"),
			"createdAt":  created.In(cstLocation).Format("2006-01-02 15:04:05"),
			"hasScreenshot": hasShot == 1,
		})
	}
	writeSuccess(w, map[string]interface{}{"rows": items, "days": days})
}

// GET /api/admin/collect-failures/{id} —— 失败证据详情（含页面摘录与截图 base64）
func (a *app) handleAdminCollectFailureDetail(w http.ResponseWriter, r *http.Request, admin *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/collect-failures/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少失败证据 id", 40001)
		return
	}
	var (
		runID, uid, mid, sid, flowCode, pageURL, pageType string
		errMsg, pageTitle, pageText, domExcerpt, shot, clientVersion string
		captured, created time.Time
	)
	err := a.db.QueryRow(`SELECT run_id, user_id, merchant_id, shop_id, flow_code, page_url, page_type,
		error_message, page_title, page_text, dom_excerpt, screenshot_base64, client_version, captured_at, created_at
		FROM collect_flow_failures WHERE id = ?`, id).
		Scan(&runID, &uid, &mid, &sid, &flowCode, &pageURL, &pageType,
			&errMsg, &pageTitle, &pageText, &domExcerpt, &shot, &clientVersion, &captured, &created)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "失败证据不存在", 40404)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id": id, "runId": runID, "userId": uid, "merchantId": mid, "shopId": sid,
		"flowCode": flowCode, "pageUrl": pageURL, "pageType": pageType,
		"error": errMsg, "pageTitle": pageTitle, "pageText": pageText, "domExcerpt": domExcerpt,
		"screenshotBase64": shot, "clientVersion": clientVersion,
		"capturedAt": captured.In(cstLocation).Format("2006-01-02 15:04:05"),
		"createdAt":  created.In(cstLocation).Format("2006-01-02 15:04:05"),
	})
}
