package main

// =====================================================================
// 客户端（Windows 桌面端）状态与日志同步
// ---------------------------------------------------------------------
// 业务目标：
//   1) 用户 web 前端 DataNexus 平台应记录「用户是否登录过 Windows 客户端」。
//      客户端登录/启动后调用心跳上报，服务端记录最近一次在线时间与客户端版本，
//      web 前端据此展示「客户端已登录」「需要下载安装并登录商家后台」等引导。
//   2) 客户端采集/上传日志同步到服务器，供用户本人与管理后台排查问题。
//
// 接口：
//   商户鉴权：POST /api/client/heartbeat  上报心跳（登录后调用）
//              GET  /api/client/status    查询客户端在线状态
//              POST /api/client/logs      批量追加采集/上传日志
//   管理后台：GET  /api/admin/client-logs 分页查询客户端日志
// =====================================================================

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// updateClientHeartbeat 记录客户端心跳：最近在线时间 + 客户端版本 + 平台。
func (a *app) updateClientHeartbeat(userID, version, platform string) error {
	now := time.Now().UTC()
	_, err := a.db.Exec(
		`UPDATE merchant_users SET client_last_seen_at=?, client_version=?, client_platform=?, updated_at=? WHERE id=?`,
		now, truncateStr(version, 64), truncateStr(platform, 32), now, userID,
	)
	return err
}

// 客户端心跳上报：POST /api/client/heartbeat（body {clientVersion, platform}）
func (a *app) handleClientHeartbeat(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ClientVersion string `json:"clientVersion"`
		Platform      string `json:"platform"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := a.updateClientHeartbeat(user.ID, req.ClientVersion, req.Platform); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"ok": true})
}

// 客户端在线状态查询：GET /api/client/status
func (a *app) handleClientStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var (
		lastSeen   sql.NullTime
		version    string
		platform   string
		lastReport time.Time
	)
	err := a.db.QueryRow(`SELECT client_last_seen_at, client_version, client_platform, updated_at
		FROM merchant_users WHERE id = ?`, user.ID).
		Scan(&lastSeen, &version, &platform, &lastReport)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	loggedIn := lastSeen.Valid
	resp := map[string]interface{}{
		"loggedIn":     loggedIn,
		"clientVersion": version,
		"platform":     platform,
	}
	if loggedIn {
		resp["lastSeen"] = lastSeen.Time.Format(time.RFC3339)
	}
	writeSuccess(w, resp)
}

// clientLogEntry 单条客户端日志。
type clientLogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Channel string `json:"channel"`
	Message string `json:"message"`
	RunID   string `json:"runId"`
}

// 客户端批量追加日志：POST /api/client/logs（body {clientVersion, logs:[...]})
func (a *app) handleClientLogs(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ClientVersion string           `json:"clientVersion"`
		Logs          []clientLogEntry `json:"logs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	if len(req.Logs) == 0 {
		writeSuccess(w, map[string]interface{}{"inserted": 0})
		return
	}
	// 限制单批日志条数，防止超大请求体
	if len(req.Logs) > 200 {
		req.Logs = req.Logs[:200]
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50020)
		return
	}
	stmt, err := tx.Prepare(`INSERT INTO client_sync_logs
		(user_id, merchant_id, channel, level, message, run_id, client_version, created_at)
		VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	defer stmt.Close()
	inserted := 0
	for _, lg := range req.Logs {
		level := lg.Level
		if level == "" {
			level = "info"
		}
		channel := lg.Channel
		if channel == "" {
			channel = "collect"
		}
		msg := truncateStr(lg.Message, 4000)
		var ts time.Time
		if t, perr := time.Parse(time.RFC3339, lg.Time); perr == nil {
			ts = t.UTC()
		} else {
			ts = now
		}
		if _, err := stmt.Exec(user.ID, user.MerchantID, truncateStr(channel, 32), truncateStr(level, 16), msg, truncateStr(lg.RunID, 64), truncateStr(req.ClientVersion, 64), ts); err != nil {
			continue
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50021)
		return
	}
	writeSuccess(w, map[string]interface{}{"inserted": inserted})
}

// 管理后台分页查询客户端日志：GET /api/admin/client-logs?userId=&level=&channel=&from=&to=&page=&pageSize=
func (a *app) handleAdminClientLogs(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	q := r.URL.Query()
	page := 1
	if v, err := strconv.Atoi(q.Get("page")); err == nil && v > 0 {
		page = v
	}
	pageSize := 50
	if v, err := strconv.Atoi(q.Get("pageSize")); err == nil && v > 0 && v <= 200 {
		pageSize = v
	}
	where := []string{"1=1"}
	args := make([]interface{}, 0, 6)
	if v := strings.TrimSpace(q.Get("userId")); v != "" {
		where = append(where, "user_id = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("level")); v != "" {
		where = append(where, "level = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("channel")); v != "" {
		where = append(where, "channel = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("from")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			where = append(where, "created_at >= ?")
			args = append(args, t.UTC())
		}
	}
	if v := strings.TrimSpace(q.Get("to")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			where = append(where, "created_at < ?")
			args = append(args, t.UTC().AddDate(0, 0, 1))
		}
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM client_sync_logs WHERE `+whereSQL, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	offset := (page - 1) * pageSize
	listArgs := append(append([]interface{}{}, args...), pageSize, offset)
	rows, err := a.db.Query(`SELECT user_id, merchant_id, channel, level, message, run_id, client_version, created_at
		FROM client_sync_logs WHERE `+whereSQL+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var (
			uid, mid, channel, level, msg, runID, cver string
			createdAt                                     time.Time
		)
		if err := rows.Scan(&uid, &mid, &channel, &level, &msg, &runID, &cver, &createdAt); err != nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"userId": uid, "merchantId": mid, "channel": channel, "level": level,
			"message": msg, "runId": runID, "clientVersion": cver,
			"createdAt": createdAt.Format(time.RFC3339),
		})
	}
	writeSuccess(w, map[string]interface{}{
		"list":     items,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}

// truncateStr 截断字符串到指定最大字节（按 UTF-8 安全截断），避免超长字段写入失败。
func truncateStr(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}