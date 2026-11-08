package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// ─── 登录 ────────────────────────────────────────────

// handleAdminLogin 管理员登录端点，仅接受 role=admin 的用户。
func (a *app) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	a.handleLogin(w, r, "admin")
}

// handleUserLogin 用户登录端点，仅接受 role=user 的用户。
func (a *app) handleUserLogin(w http.ResponseWriter, r *http.Request) {
	a.handleLogin(w, r, "user")
}

// handleLogin 通用登录逻辑。
// expectedRole 用于隔离管理员与用户登录入口：admin 端点拒绝 user 角色，反之亦然。
func (a *app) handleLogin(w http.ResponseWriter, r *http.Request, expectedRole string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Username = strings.TrimSpace(payload.Username)
	payload.Password = strings.TrimSpace(payload.Password)
	if payload.Username == "" || payload.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required", 40002)
		return
	}

	user, err := a.findIndustryUserByUsername(payload.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed", 50001)
		return
	}
	if user == nil || verifyPassword(user.Password, payload.Password) != nil {
		writeError(w, http.StatusUnauthorized, "用户名或密码错误", 40011)
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "账号已禁用", 40012)
		return
	}
	if user.Role != expectedRole {
		writeError(w, http.StatusForbidden, "该账号无权登录此入口", 40013)
		return
	}

	token, err := randomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
		return
	}
	refreshToken, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
		return
	}
	expiresAt := time.Now().Add(accessTokenTTL)
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	if err := a.createIndustrySession(token, refreshToken, user.ID, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist session", 50001)
		return
	}
	writeSuccess(w, buildLoginPayload(user, token, refreshToken, expiresAt, refreshExpiresAt))
}

// handleLogout 登出（管理员/用户共用），撤销当前 access token。
func (a *app) handleLogout(w http.ResponseWriter, r *http.Request, user *industryUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	token := bearerToken(r.Header.Get("Authorization"))
	if token != "" {
		_ = a.deleteIndustrySession(token)
	}
	writeSuccess(w, map[string]string{"message": "logout success", "user": user.Name})
}

// handleRefresh 刷新 token（管理员/用户共用）。
// 使用 refresh token 换取新的 access token + refresh token，旧 refresh token 立即失效。
func (a *app) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.RefreshToken = strings.TrimSpace(payload.RefreshToken)
	if payload.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refreshToken is required", 40002)
		return
	}
	user, err := a.findIndustryUserByRefreshToken(payload.RefreshToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "refresh failed", 50001)
		return
	}
	if user == nil {
		writeError(w, http.StatusUnauthorized, "refresh token invalid", 40011)
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "账号已禁用", 40012)
		return
	}
	_ = a.deleteIndustrySessionByRefresh(payload.RefreshToken)

	token, err := randomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
		return
	}
	refreshToken, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
		return
	}
	expiresAt := time.Now().Add(accessTokenTTL)
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	if err := a.createIndustrySession(token, refreshToken, user.ID, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist session", 50001)
		return
	}
	writeSuccess(w, buildLoginPayload(user, token, refreshToken, expiresAt, refreshExpiresAt))
}

// handleMe 返回当前登录用户信息（管理员/用户共用）。
func (a *app) handleMe(w http.ResponseWriter, r *http.Request, user *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id":                 user.ID,
		"username":           user.Username,
		"name":               user.Name,
		"role":               user.Role,
		"status":             user.Status,
		"email":              user.Email,
		"phone":              user.Phone,
		"mustChangePassword": user.MustChangePassword,
	})
}

// ─── 用户管理 CRUD（仅管理员）────────────────────────

// handleAdminUsers 处理 GET（列表）与 POST（创建）。
func (a *app) handleAdminUsers(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listIndustryUsers()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list users", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Name     string `json:"name"`
			Role     string `json:"role"`
			Status   string `json:"status"`
			Email    string `json:"email"`
			Phone    string `json:"phone"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.Username = strings.TrimSpace(payload.Username)
		payload.Password = strings.TrimSpace(payload.Password)
		payload.Name = strings.TrimSpace(payload.Name)
		payload.Role = strings.TrimSpace(payload.Role)
		payload.Status = strings.TrimSpace(payload.Status)
		payload.Email = strings.TrimSpace(payload.Email)
		payload.Phone = strings.TrimSpace(payload.Phone)
		if payload.Username == "" || payload.Password == "" || payload.Name == "" {
			writeError(w, http.StatusBadRequest, "username, password and name are required", 40002)
			return
		}
		if len(payload.Username) < minUsernameLength {
			writeError(w, http.StatusBadRequest, "username too short (min 3)", 40002)
			return
		}
		if len(payload.Password) < minPasswordLength {
			writeError(w, http.StatusBadRequest, "password too short (min 6)", 40002)
			return
		}
		if payload.Role == "" {
			payload.Role = "user"
		}
		if !isValidRole(payload.Role) {
			writeError(w, http.StatusBadRequest, "invalid role", 40002)
			return
		}
		if payload.Status == "" {
			payload.Status = "active"
		}
		if !isValidStatus(payload.Status) {
			writeError(w, http.StatusBadRequest, "invalid status", 40002)
			return
		}
		created, err := a.createIndustryUser(industryUserCreateInput{
			Username: payload.Username,
			Password: payload.Password,
			Name:     payload.Name,
			Role:     payload.Role,
			Status:   payload.Status,
			Email:    payload.Email,
			Phone:    payload.Phone,
		})
		if err != nil {
			if isDuplicateEntry(err) {
				writeError(w, http.StatusBadRequest, "username already exists", 40002)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to create user", 50001)
			return
		}
		writeSuccess(w, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// handleAdminUserRoutes 处理 PATCH（更新）与 DELETE（删除），按 id 操作。
// 业务约束：禁止删除自己、禁止禁用自己、禁止降级/禁用/删除最后一个 admin。
func (a *app) handleAdminUserRoutes(w http.ResponseWriter, r *http.Request, currentUser *industryUser) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "user route not found", 40401)
		return
	}

	target, err := a.findIndustryUserByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user", 50001)
		return
	}
	if target == nil {
		writeError(w, http.StatusNotFound, "user not found", 40004)
		return
	}

	switch r.Method {
	case http.MethodPatch:
		var payload struct {
			Name     *string `json:"name"`
			Role     *string `json:"role"`
			Status   *string `json:"status"`
			Email    *string `json:"email"`
			Phone    *string `json:"phone"`
			Password *string `json:"password"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if payload.Name != nil {
			*payload.Name = strings.TrimSpace(*payload.Name)
			if *payload.Name == "" {
				writeError(w, http.StatusBadRequest, "name cannot be empty", 40002)
				return
			}
		}
		if payload.Role != nil {
			*payload.Role = strings.TrimSpace(*payload.Role)
			if !isValidRole(*payload.Role) {
				writeError(w, http.StatusBadRequest, "invalid role", 40002)
				return
			}
		}
		if payload.Status != nil {
			*payload.Status = strings.TrimSpace(*payload.Status)
			if !isValidStatus(*payload.Status) {
				writeError(w, http.StatusBadRequest, "invalid status", 40002)
				return
			}
		}
		if payload.Password != nil {
			*payload.Password = strings.TrimSpace(*payload.Password)
			if *payload.Password != "" && len(*payload.Password) < minPasswordLength {
				writeError(w, http.StatusBadRequest, "password too short (min 6)", 40002)
				return
			}
		}

		// 禁止禁用自己
		if payload.Status != nil && *payload.Status == "disabled" && id == currentUser.ID {
			writeError(w, http.StatusBadRequest, "cannot disable yourself", 40002)
			return
		}
		// 最后一个 admin 保护：禁止降级或禁用
		if target.Role == "admin" {
			newRole := target.Role
			if payload.Role != nil {
				newRole = *payload.Role
			}
			newStatus := target.Status
			if payload.Status != nil {
				newStatus = *payload.Status
			}
			if newRole != "admin" || newStatus == "disabled" {
				count, err := a.countIndustryAdmins()
				if err != nil {
					writeError(w, http.StatusInternalServerError, "failed to verify admin count", 50001)
					return
				}
				if count <= 1 {
					writeError(w, http.StatusBadRequest, "at least one active admin must remain", 40002)
					return
				}
			}
		}

		updated, err := a.updateIndustryUser(id, industryUserUpdateInput{
			Name:     payload.Name,
			Role:     payload.Role,
			Status:   payload.Status,
			Email:    payload.Email,
			Phone:    payload.Phone,
			Password: payload.Password,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update user", 50001)
			return
		}
		writeSuccess(w, updated)

	case http.MethodDelete:
		// 禁止删除自己
		if id == currentUser.ID {
			writeError(w, http.StatusBadRequest, "cannot delete yourself", 40002)
			return
		}
		// 禁止删除最后一个 admin
		if target.Role == "admin" {
			count, err := a.countIndustryAdmins()
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to verify admin count", 50001)
				return
			}
			if count <= 1 {
				writeError(w, http.StatusBadRequest, "at least one admin must remain", 40002)
				return
			}
		}
		if err := a.deleteIndustryUser(id); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to delete user", 50001)
			return
		}
		writeSuccess(w, map[string]string{"message": "user deleted", "id": id})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// ─── 工具函数 ────────────────────────────────────────

// decodeJSON 解析请求体 JSON 到目标结构。
// 空请求体返回 nil（不报错），便于可选字段请求。
func decodeJSON(r *http.Request, dst interface{}) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(r.Body)
	// 默认允许未知字段（前端可向后兼容新增字段）
	if err := dec.Decode(dst); err != nil {
		if err.Error() == "EOF" {
			return nil
		}
		return err
	}
	return nil
}

// isDuplicateEntry 判断 MySQL 错误是否为唯一键冲突（Error 1062）。
func isDuplicateEntry(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "Error 1062") || strings.Contains(s, "Duplicate entry")
}
