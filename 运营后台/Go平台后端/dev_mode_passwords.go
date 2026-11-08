package main

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// =====================================================================
// 客户端开发模式密码（Dev Mode Passwords）
// ---------------------------------------------------------------------
// 管理后台可配置多个「开发模式密码」，所有客户端用户通用。
// Windows 桌面端「设置 → 开发模式」开启时需要输入其中一个密码，
// 客户端调用 POST /api/auth/dev-mode/verify 校验通过后才允许开启。
// =====================================================================

// devModePassword 表示一条客户端开发模式密码。
type devModePassword struct {
	ID        string `json:"id"`
	Password  string `json:"password"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (a *app) newDevModePasswordID() (string, error) {
	token, err := randomToken(16)
	if err != nil {
		return "", err
	}
	return "dmp_" + token, nil
}

// scanDevModePassword 从一行扫描结果构造密码对象。
func scanDevModePassword(row interface {
	Scan(dest ...interface{}) error
}) (*devModePassword, error) {
	var (
		p         devModePassword
		createdAt time.Time
		updatedAt time.Time
		enabled   int
	)
	if err := row.Scan(&p.ID, &p.Password, &enabled, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	p.Enabled = enabled == 1
	p.CreatedAt = createdAt.Format(time.RFC3339)
	p.UpdatedAt = updatedAt.Format(time.RFC3339)
	return &p, nil
}

// listDevModePasswords 返回全部开发模式密码（按创建时间倒序）。
func (a *app) listDevModePasswords() ([]devModePassword, error) {
	rows, err := a.db.Query(`SELECT id, password, enabled, created_at, updated_at
		FROM dev_mode_passwords ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]devModePassword, 0)
	for rows.Next() {
		p, err := scanDevModePassword(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// handleAdminDevModePasswords：GET 列表 / POST 新增
func (a *app) handleAdminDevModePasswords(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	switch r.Method {
	case http.MethodGet:
		list, err := a.listDevModePasswords()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"list": list})
	case http.MethodPost:
		var req struct {
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		req.Password = strings.TrimSpace(req.Password)
		if req.Password == "" {
			writeError(w, http.StatusBadRequest, "password 不能为空", 40002)
			return
		}
		if len(req.Password) > 128 {
			writeError(w, http.StatusBadRequest, "password 长度不能超过 128", 40002)
			return
		}
		id, err := a.newDevModePasswordID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "生成 ID 失败: "+err.Error(), 50000)
			return
		}
		now := time.Now()
		if _, err := a.db.Exec(
			`INSERT INTO dev_mode_passwords (id, password, enabled, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`,
			id, req.Password, now, now,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "保存开发模式密码失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// handleAdminDevModePasswordRoutes：PATCH 启用/停用、DELETE 删除
func (a *app) handleAdminDevModePasswordRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/dev-mode/passwords/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少密码 ID", 40002)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		if req.Enabled == nil {
			writeError(w, http.StatusBadRequest, "enabled 不能为空", 40002)
			return
		}
		enabled := 0
		if *req.Enabled {
			enabled = 1
		}
		if _, err := a.db.Exec(
			`UPDATE dev_mode_passwords SET enabled = ?, updated_at = ? WHERE id = ?`,
			enabled, time.Now(), id,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "更新开发模式密码失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "enabled": *req.Enabled})
	case http.MethodDelete:
		if _, err := a.db.Exec(`DELETE FROM dev_mode_passwords WHERE id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, "删除开发模式密码失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// handleDevModeVerify：客户端校验开发模式密码（POST /api/auth/dev-mode/verify，商户登录态）。
// 匹配任意一条「已启用」的密码即通过，所有用户通用。
func (a *app) handleDevModeVerify(w http.ResponseWriter, r *http.Request, _ *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.Password = strings.TrimSpace(req.Password)
	if req.Password == "" {
		writeSuccess(w, map[string]interface{}{"ok": false, "message": "请输入开发模式密码"})
		return
	}
	var id string
	err := a.db.QueryRow(
		`SELECT id FROM dev_mode_passwords WHERE enabled = 1 AND password = ? LIMIT 1`,
		req.Password,
	).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			writeSuccess(w, map[string]interface{}{"ok": false, "message": "开发模式密码错误"})
			return
		}
		writeError(w, http.StatusInternalServerError, "校验开发模式密码失败: "+err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"ok": true})
}
