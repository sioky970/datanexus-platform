package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ─── 常量 ────────────────────────────────────────────

const (
	// bcryptCost 是 bcrypt 密码哈希成本因子，与主平台 Go 后端保持一致。
	bcryptCost = 12
	// accessTokenTTL 是 access token 有效期（2 小时）。
	accessTokenTTL = 2 * time.Hour
	// refreshTokenTTL 是 refresh token 有效期（15 天）。
	refreshTokenTTL = 15 * 24 * time.Hour
	// minPasswordLength 是密码最小长度。
	minPasswordLength = 6
	// minUsernameLength 是用户名最小长度。
	minUsernameLength = 3
)

// ─── 密码哈希 ────────────────────────────────────────

func hashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// verifyPassword 校验明文密码与 bcrypt 哈希是否匹配。
// 返回 nil 表示匹配，非 nil 表示不匹配或哈希格式错误。
func verifyPassword(hash, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
}

// ─── Token / ID 生成 ─────────────────────────────────

// randomToken 生成 n 字节的随机 hex 字符串（长度 2n）。
// 用于 access token（n=24 → 48 字符）、refresh token（n=32 → 64 字符）、用户 ID（n=32 → 64 字符）。
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// bearerToken 从 Authorization 头提取 Bearer token，支持 SSE 场景的 query.token 兜底。
func bearerToken(authHeader string) string {
	s := strings.TrimSpace(authHeader)
	if s == "" {
		return ""
	}
	// 兼容 "Bearer xxx" 与裸 token 两种写法
	if strings.HasPrefix(strings.ToLower(s), "bearer ") {
		return strings.TrimSpace(s[7:])
	}
	return s
}

// ─── 认证中间件 ──────────────────────────────────────

// authorize 从请求中提取 token 并返回对应的用户。
// token 来源优先级：Authorization 头 > query.token（SSE 场景）。
func (a *app) authorize(r *http.Request) (*industryUser, error) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if token == "" {
		return nil, errors.New("missing token")
	}
	user, err := a.findIndustryUserByToken(token)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("token expired or invalid")
	}
	if user.Status != "active" {
		return nil, errors.New("user disabled")
	}
	return user, nil
}

// withAuth 是通用认证中间件：校验 token 并将 user 注入 handler。
// 用于需要登录但不限定角色的端点（如 /me、/logout）。
func (a *app) withAuth(next func(http.ResponseWriter, *http.Request, *industryUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.authorize(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error(), 50008)
			return
		}
		next(w, r, user)
	}
}

// requireRole 是带角色校验的认证中间件：仅允许指定 role 的用户通过。
// 用于管理员侧（requireRole("admin", ...)）与用户侧（requireRole("user", ...)）端点隔离。
func (a *app) requireRole(role string, next func(http.ResponseWriter, *http.Request, *industryUser)) http.HandlerFunc {
	return a.withAuth(func(w http.ResponseWriter, r *http.Request, user *industryUser) {
		if user.Role != role {
			writeError(w, http.StatusForbidden, "permission denied: requires role "+role, 40301)
			return
		}
		next(w, r, user)
	})
}

// ─── 登录响应构造 ────────────────────────────────────

// buildLoginPayload 构造登录/刷新成功后的响应数据。
func buildLoginPayload(user *industryUser, token, refreshToken string, expiresAt, refreshExpiresAt time.Time) map[string]interface{} {
	return map[string]interface{}{
		"token":           token,
		"refreshToken":    refreshToken,
		"expiresAt":       expiresAt.UTC().Format("2006-01-02 15:04:05"),
		"refreshExpiresAt": refreshExpiresAt.UTC().Format("2006-01-02 15:04:05"),
		"user": map[string]interface{}{
			"id":                 user.ID,
			"username":           user.Username,
			"name":               user.Name,
			"role":               user.Role,
			"status":             user.Status,
			"email":              user.Email,
			"phone":              user.Phone,
			"mustChangePassword": user.MustChangePassword,
		},
	}
}

// ─── 校验工具 ────────────────────────────────────────

func isValidRole(role string) bool {
	return role == "admin" || role == "user"
}

func isValidStatus(status string) bool {
	return status == "active" || status == "disabled"
}
