package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// 微信小程序登录与绑定。
//
// 设计要点（契约见 用户端/微信小程序/README.md 与 文档/微信小程序技术准备方案.md 第 2、3 章）：
//  1. 会话完全复用现有 merchant_sessions 体系（同样获取 token / refreshToken、同样走
//     /api/auth/refresh 轮换），仅用 merchant_sessions.client='miniprogram' 区分端。
//  2. 一人一账号是现行模型：wx_miniprogram_bindings 通过 uk_wx_open_id + uk_wx_active_user
//     两个唯一键同时防「一个 openid 绑多个账号」与「一个账号被多个 openid 绑定」。
//  3. 绑定票据（bindTicket）为 HMAC 签名串，密钥由 WX_APP_SECRET 派生，不落库、5 分钟有效，
//     避免在换手机号/账号密码之前就把 openid 暴露给客户端自行提交。
//  4. AppSecret 只从环境变量读取；日志中不得出现 code / openid / session_key / AppSecret
//     （需要定位时只打印 openid 的短哈希前缀）。
const (
	wxClientMiniProgram = "miniprogram"

	wxCode2SessionEndpoint = "https://api.weixin.qq.com/sns/jscode2session"
	wxAccessTokenEndpoint  = "https://api.weixin.qq.com/cgi-bin/token"
	wxPhoneNumberEndpoint  = "https://api.weixin.qq.com/wxa/business/getuserphonenumber"

	wxBindTicketTTL    = 5 * time.Minute
	wxBindTicketPrefix = "v1"
	wxRateLimitPerMin  = 10
	wxRateLimitWindow  = time.Minute
	wxTokenCacheSkew   = 5 * time.Minute
)

// 小程序侧业务错误码（与前端 api-error.ts 一一对应）。
// 40901 与 codeUsernameExists 同值：同属 409 冲突族，按接口上下文区分语义。
const (
	codeWxCodeInvalid       = 40101 // wx.login code 无效 / 已使用
	codeWxBindTicketInvalid = 40102 // 绑定票据无效或已过期
	codeWxPhoneVerifyFailed = 40103 // 手机号快速验证失败
	codeWxMerchantDisabled  = 40313 // 账号停用（非到期），请联系管理员
	codeWxAccountNotFound   = 40401 // 未找到可绑定账号
	codeWxAlreadyBound      = 40901 // 该微信已绑定其他账号
	codeWxPhoneMultiMatch   = 40902 // 手机号匹配到多个账号
	codeWxAccountBound      = 40903 // 该账号已绑定其他微信
)

var (
	errWxCodeInvalid       = errors.New("wx code invalid")
	errWxRateLimited       = errors.New("wx api rate limited")
	errWxBindTicketInvalid = errors.New("wx bind ticket invalid")
	errWxPhoneVerifyFailed = errors.New("wx phone verify failed")
	errWxAlreadyBound      = errors.New("wx openid already bound")
	errWxAccountBound      = errors.New("wx account already bound")
)

var wxHTTPClient = &http.Client{Timeout: 10 * time.Second}

// ---------------------------------------------------------------------------
// 配置
// ---------------------------------------------------------------------------

func wxAppID() string     { return strings.TrimSpace(os.Getenv("WX_APP_ID")) }
func wxAppSecret() string { return strings.TrimSpace(os.Getenv("WX_APP_SECRET")) }

// wxReviewAccount 审核号绑定的预置演示账号用户名（默认 demo）。
func wxReviewAccount() string {
	if name := strings.TrimSpace(os.Getenv("WX_REVIEW_USERNAME")); name != "" {
		return name
	}
	return "demo"
}

// wxReviewOpenIDSet 审核用 openid 白名单（WX_REVIEW_OPENIDS，逗号分隔）。
func wxReviewOpenIDSet() map[string]struct{} {
	set := make(map[string]struct{})
	for _, item := range strings.Split(os.Getenv("WX_REVIEW_OPENIDS"), ",") {
		if id := strings.TrimSpace(item); id != "" {
			set[id] = struct{}{}
		}
	}
	return set
}

func wxConfigReady() bool { return wxAppID() != "" && wxAppSecret() != "" }

// wxOpenIDTag 日志用的 openid 摘要，禁止直接打印 openid。
func wxOpenIDTag(openID string) string {
	if openID == "" {
		return "-"
	}
	sum := sha256.Sum256([]byte(openID))
	return hex.EncodeToString(sum[:4])
}

// ---------------------------------------------------------------------------
// 限流（进程内滑动窗口，按 IP / openid 维度）
// ---------------------------------------------------------------------------

type wxRateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

var wxAttempts = &wxRateLimiter{hits: make(map[string][]time.Time)}

func (l *wxRateLimiter) allow(key string) bool {
	if key == "" {
		return true
	}
	now := time.Now()
	cutoff := now.Add(-wxRateLimitWindow)

	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 2048 {
		for k, times := range l.hits {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	kept := l.hits[key][:0]
	for _, hit := range l.hits[key] {
		if hit.After(cutoff) {
			kept = append(kept, hit)
		}
	}
	if len(kept) >= wxRateLimitPerMin {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

// ---------------------------------------------------------------------------
// 绑定票据（HMAC 签名，无状态）
// ---------------------------------------------------------------------------

type wxBindTicket struct {
	OpenID  string `json:"o"`
	UnionID string `json:"u,omitempty"`
	Exp     int64  `json:"e"`
	Nonce   string `json:"n"`
}

func wxTicketKey() []byte {
	sum := sha256.Sum256([]byte("datanexus-wx-bind-ticket|" + wxAppSecret()))
	return sum[:]
}

func wxSignTicket(body string) []byte {
	mac := hmac.New(sha256.New, wxTicketKey())
	mac.Write([]byte(wxBindTicketPrefix + "." + body))
	return mac.Sum(nil)
}

func (a *app) issueWxBindTicket(openID, unionID string) (string, error) {
	nonce, err := randomToken(8)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(wxBindTicket{
		OpenID:  openID,
		UnionID: unionID,
		Exp:     time.Now().Add(wxBindTicketTTL).Unix(),
		Nonce:   nonce,
	})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	signature := base64.RawURLEncoding.EncodeToString(wxSignTicket(body))
	return wxBindTicketPrefix + "." + body + "." + signature, nil
}

func verifyWxBindTicket(ticket string) (*wxBindTicket, error) {
	parts := strings.Split(strings.TrimSpace(ticket), ".")
	if len(parts) != 3 || parts[0] != wxBindTicketPrefix {
		return nil, errWxBindTicketInvalid
	}
	actual, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(wxSignTicket(parts[1]), actual) {
		return nil, errWxBindTicketInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errWxBindTicketInvalid
	}
	var payload wxBindTicket
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, errWxBindTicketInvalid
	}
	if payload.OpenID == "" || time.Now().Unix() > payload.Exp {
		return nil, errWxBindTicketInvalid
	}
	return &payload, nil
}

// ---------------------------------------------------------------------------
// 微信开放接口
// ---------------------------------------------------------------------------

type wxCode2SessionResult struct {
	OpenID  string
	UnionID string
}

// wxDoJSON 发起请求并解析 JSON；不回传原始响应体，避免把 session_key 之类内容带进日志。
func wxDoJSON(req *http.Request, target interface{}) error {
	resp, err := wxHTTPClient.Do(req)
	if err != nil {
		// ⚠️ http.Client 的错误（*url.Error）会带完整 URL，其中含 secret / js_code，
		// 只能取底层错误再包装，禁止原样落日志。
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("wx api request failed: %v", urlErr.Err)
		}
		return fmt.Errorf("wx api request failed: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("wx api http status %d", resp.StatusCode)
	}
	return json.Unmarshal(body, target)
}

func (a *app) wxCode2Session(code string) (*wxCode2SessionResult, error) {
	values := url.Values{}
	values.Set("appid", wxAppID())
	values.Set("secret", wxAppSecret())
	values.Set("js_code", code)
	values.Set("grant_type", "authorization_code")

	req, err := http.NewRequest(http.MethodGet, wxCode2SessionEndpoint+"?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// session_key 刻意不解析：本服务不维护微信登录态，避免敏感值进入内存与日志。
	var resp struct {
		OpenID  string `json:"openid"`
		UnionID string `json:"unionid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := wxDoJSON(req, &resp); err != nil {
		return nil, err
	}
	if resp.ErrCode != 0 {
		log.Printf("[wx_auth] jscode2session 失败 errcode=%d", resp.ErrCode)
		switch resp.ErrCode {
		case 40029, 40163:
			return nil, errWxCodeInvalid
		case 45011:
			return nil, errWxRateLimited
		default:
			return nil, fmt.Errorf("jscode2session errcode=%d", resp.ErrCode)
		}
	}
	if resp.OpenID == "" {
		return nil, errWxCodeInvalid
	}
	return &wxCode2SessionResult{OpenID: resp.OpenID, UnionID: resp.UnionID}, nil
}

var wxTokenCache struct {
	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time
}

func wxInvalidateAccessToken() {
	wxTokenCache.mu.Lock()
	wxTokenCache.accessToken = ""
	wxTokenCache.expiresAt = time.Time{}
	wxTokenCache.mu.Unlock()
}

func (a *app) wxAccessToken() (string, error) {
	wxTokenCache.mu.Lock()
	defer wxTokenCache.mu.Unlock()
	if wxTokenCache.accessToken != "" && time.Now().Before(wxTokenCache.expiresAt) {
		return wxTokenCache.accessToken, nil
	}

	values := url.Values{}
	values.Set("grant_type", "client_credential")
	values.Set("appid", wxAppID())
	values.Set("secret", wxAppSecret())
	req, err := http.NewRequest(http.MethodGet, wxAccessTokenEndpoint+"?"+values.Encode(), nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := wxDoJSON(req, &resp); err != nil {
		return "", err
	}
	if resp.ErrCode != 0 || resp.AccessToken == "" {
		log.Printf("[wx_auth] 获取 access_token 失败 errcode=%d", resp.ErrCode)
		return "", fmt.Errorf("access_token errcode=%d", resp.ErrCode)
	}
	ttl := time.Duration(resp.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	ttl -= wxTokenCacheSkew
	if ttl < time.Minute {
		ttl = time.Minute
	}
	wxTokenCache.accessToken = resp.AccessToken
	wxTokenCache.expiresAt = time.Now().Add(ttl)
	return resp.AccessToken, nil
}

func (a *app) wxFetchPhoneNumber(phoneCode string) (string, error) {
	payload, err := json.Marshal(map[string]string{"code": phoneCode})
	if err != nil {
		return "", err
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, err := a.wxAccessToken()
		if err != nil {
			return "", err
		}
		req, err := http.NewRequest(http.MethodPost, wxPhoneNumberEndpoint+"?access_token="+url.QueryEscape(token), bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")

		var resp struct {
			ErrCode   int    `json:"errcode"`
			ErrMsg    string `json:"errmsg"`
			PhoneInfo struct {
				PhoneNumber     string `json:"phone_number"`
				PurePhoneNumber string `json:"pure_phone_number"`
				CountryCode     string `json:"country_code"`
			} `json:"phone_info"`
		}
		if err := wxDoJSON(req, &resp); err != nil {
			return "", err
		}
		switch resp.ErrCode {
		case 0:
			phone := strings.TrimSpace(resp.PhoneInfo.PurePhoneNumber)
			if phone == "" {
				phone = strings.TrimSpace(resp.PhoneInfo.PhoneNumber)
			}
			if phone == "" {
				return "", errWxPhoneVerifyFailed
			}
			return phone, nil
		case 40001, 40014, 42001:
			// access_token 失效：清缓存后重试一次
			wxInvalidateAccessToken()
			continue
		default:
			log.Printf("[wx_auth] getuserphonenumber 失败 errcode=%d", resp.ErrCode)
			return "", errWxPhoneVerifyFailed
		}
	}
	return "", errWxPhoneVerifyFailed
}

// ---------------------------------------------------------------------------
// 绑定数据访问
// ---------------------------------------------------------------------------

type wxBinding struct {
	ID         string
	UserID     string
	OpenID     string
	UnionID    string
	Phone      string // 已解密，展示前必须脱敏
	Status     string
	BindSource string
	BoundAt    time.Time
}

const wxBindingColumns = `id, user_id, open_id, union_id, phone, status, bind_source, bound_at`

func scanWxBinding(row interface {
	Scan(dest ...interface{}) error
}) (*wxBinding, error) {
	var binding wxBinding
	if err := row.Scan(&binding.ID, &binding.UserID, &binding.OpenID, &binding.UnionID, &binding.Phone, &binding.Status, &binding.BindSource, &binding.BoundAt); err != nil {
		return nil, err
	}
	binding.Phone = decryptField(binding.Phone)
	binding.BoundAt = dbTimeToCST(binding.BoundAt)
	return &binding, nil
}

func (a *app) findWxBindingByOpenID(openID string) (*wxBinding, error) {
	binding, err := scanWxBinding(a.db.QueryRow(`SELECT `+wxBindingColumns+` FROM wx_miniprogram_bindings WHERE open_id = ? LIMIT 1`, openID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return binding, nil
}

func (a *app) findActiveWxBindingByUserID(userID string) (*wxBinding, error) {
	binding, err := scanWxBinding(a.db.QueryRow(`SELECT `+wxBindingColumns+` FROM wx_miniprogram_bindings WHERE user_id = ? AND status = 'active' LIMIT 1`, userID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return binding, nil
}

func isDuplicateKeyError(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	msg := err.Error()
	if !strings.Contains(msg, "Duplicate entry") {
		return "", false
	}
	if strings.Contains(msg, "uk_wx_open_id") {
		return "open_id", true
	}
	if strings.Contains(msg, "uk_wx_active_user") {
		return "active_user", true
	}
	return "", false
}

// bindWxAccount 在事务内完成绑定：先按 openid 加锁，再按 user_id 查活跃绑定，
// 由 uk_wx_open_id / uk_wx_active_user 两个唯一键兜底并发请求。
// openid 行一旦存在（含已解绑）就复用该行，保证同一微信只有一条绑定记录。
func (a *app) bindWxAccount(openID, unionID, userID, source, phone string) (*wxBinding, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	existing, err := scanWxBinding(tx.QueryRow(`SELECT `+wxBindingColumns+` FROM wx_miniprogram_bindings WHERE open_id = ? FOR UPDATE`, openID))
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	var activeBindingID string
	err = tx.QueryRow(`SELECT id FROM wx_miniprogram_bindings WHERE user_id = ? AND status = 'active' LIMIT 1 FOR UPDATE`, userID).Scan(&activeBindingID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	hasActiveBinding := err == nil

	now := beijingNow()
	nowLiteral := cstTimeString(now)

	if existing != nil {
		// 账号密码绑定不带手机号：保留历史审计手机号，避免被空值覆盖
		bindPhone := phone
		if bindPhone == "" {
			bindPhone = existing.Phone
		}
		if existing.Status == "active" {
			if existing.UserID != userID {
				return nil, errWxAlreadyBound
			}
			// 同微信同账号重复绑定：幂等成功
			if _, err := tx.Exec(`UPDATE wx_miniprogram_bindings SET union_id = ?, phone = ?, last_login_at = ?, updated_at = ? WHERE id = ?`,
				unionID, encryptField(bindPhone), nowLiteral, nowLiteral, existing.ID); err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			existing.Phone = bindPhone
			existing.UnionID = unionID
			return existing, nil
		}
		// 该微信曾被解绑：仅当目标账号当前没有其他活跃绑定时才允许复用
		if hasActiveBinding {
			return nil, errWxAccountBound
		}
		if _, err := tx.Exec(`UPDATE wx_miniprogram_bindings SET user_id = ?, union_id = ?, phone = ?, status = 'active', bind_source = ?, bound_at = ?, last_login_at = ?, revoked_at = NULL, updated_at = ? WHERE id = ?`,
			userID, unionID, encryptField(bindPhone), source, nowLiteral, nowLiteral, nowLiteral, existing.ID); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &wxBinding{ID: existing.ID, UserID: userID, OpenID: openID, UnionID: unionID, Phone: bindPhone, Status: "active", BindSource: source, BoundAt: now}, nil
	}

	if hasActiveBinding {
		return nil, errWxAccountBound
	}

	bindingID, err := randomToken(16)
	if err != nil {
		return nil, err
	}
	bindingID = "wxb_" + bindingID
	if _, err := tx.Exec(`INSERT INTO wx_miniprogram_bindings (id, user_id, open_id, union_id, phone, status, bind_source, bound_at, last_login_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'active', ?, ?, ?, ?, ?)`,
		bindingID, userID, openID, unionID, encryptField(phone), source, nowLiteral, nowLiteral, nowLiteral, nowLiteral); err != nil {
		if field, ok := isDuplicateKeyError(err); ok {
			if field == "open_id" {
				return nil, errWxAlreadyBound
			}
			return nil, errWxAccountBound
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &wxBinding{ID: bindingID, UserID: userID, OpenID: openID, UnionID: unionID, Phone: phone, Status: "active", BindSource: source, BoundAt: now}, nil
}

func (a *app) touchWxBindingLogin(bindingID string) error {
	nowLiteral := cstTimeString(beijingNow())
	_, err := a.db.Exec(`UPDATE wx_miniprogram_bindings SET last_login_at = ?, updated_at = ? WHERE id = ?`, nowLiteral, nowLiteral, bindingID)
	return err
}

// unbindWxUser 解绑并作废该用户全部小程序会话（Web 会话不受影响）。
func (a *app) unbindWxUser(userID string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	nowLiteral := cstTimeString(beijingNow())
	if _, err := tx.Exec(`UPDATE wx_miniprogram_bindings SET status = 'revoked', revoked_at = ?, updated_at = ? WHERE user_id = ? AND status = 'active'`,
		nowLiteral, nowLiteral, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE merchant_sessions SET revoked_at = ? WHERE user_id = ? AND client = ? AND revoked_at IS NULL`,
		time.Now().UTC(), userID, wxClientMiniProgram); err != nil {
		return err
	}
	return tx.Commit()
}

// normalizeWxPhone 归一化为 11 位大陆手机号；无法归一化时返回空串（视为不匹配）。
func normalizeWxPhone(raw string) string {
	digits := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] >= '0' && raw[i] <= '9' {
			digits = append(digits, raw[i])
		}
	}
	value := string(digits)
	if len(value) == 13 && strings.HasPrefix(value, "86") {
		value = value[2:]
	}
	if len(value) != 11 || !strings.HasPrefix(value, "1") {
		return ""
	}
	return value
}

func maskWxPhone(phone string) string {
	if len(phone) != 11 {
		return ""
	}
	return phone[:3] + "****" + phone[7:]
}

// findMerchantUsersByPhone 手机号列加密存储，无法用 SQL 等值匹配，只能逐行解密后归一化比对。
// 只与 merchant_users.phone 比对（技术方案 2.2：不以 contact_phone 作为绑定依据），
// 且只扫描 status='active' 的账号（用户量级为商户级，扫描成本可接受）。
func (a *app) findMerchantUsersByPhone(phone string) ([]*merchantUser, error) {
	rows, err := a.db.Query(`SELECT id, phone FROM merchant_users WHERE status = 'active'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id, rawPhone string
		if err := rows.Scan(&id, &rawPhone); err != nil {
			return nil, err
		}
		if normalizeWxPhone(decryptField(rawPhone)) != phone {
			continue
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	users := make([]*merchantUser, 0, len(ids))
	for _, id := range ids {
		user, err := a.getMerchantUserProfile(id)
		if err != nil {
			return nil, err
		}
		if user != nil {
			users = append(users, user)
		}
	}
	return users, nil
}

// ---------------------------------------------------------------------------
// 会话下发
// ---------------------------------------------------------------------------

// formatWxTime 小程序侧时间一律用带时区的 RFC3339（+08:00）。
// 原因：小程序运行时（尤其 iOS JSCore）对 "YYYY-MM-DD HH:mm:ss" 的解析不可靠，
// 契约（README 第 9 节）也明确 expiresAt 为 ISO 时间字符串；Web 端沿用原有格式不受影响。
func formatWxTime(t time.Time) string { return t.In(cstZone).Format(time.RFC3339) }

func buildWxLoginPayload(user *merchantUser, pageIds []string, token, refreshToken string, expiresAt, refreshExpiresAt time.Time) map[string]interface{} {
	payload := buildMerchantLoginPayload(user, pageIds, token, refreshToken, expiresAt, refreshExpiresAt)
	payload["bound"] = true
	payload["client"] = wxClientMiniProgram
	payload["expiresAt"] = formatWxTime(expiresAt)
	payload["refreshExpiresAt"] = formatWxTime(refreshExpiresAt)
	// 小程序按 user.pageIds 判断页面可见性，与 Web 端的 user 结构保持字段对齐
	if userPayload, ok := payload["user"].(map[string]interface{}); ok {
		userPayload["pageIds"] = pageIds
		userPayload["name"] = user.DisplayName
	}
	return payload
}

func (a *app) writeWxBindTicketResponse(w http.ResponseWriter, openID, unionID string) {
	ticket, err := a.issueWxBindTicket(openID, unionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue bind ticket", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"bound":           false,
		"bindTicket":      ticket,
		"ticketExpiresIn": int(wxBindTicketTTL.Seconds()),
	})
}

// respondWxSession 下发与 Web 端同构的会话（token / refreshToken / user / pageIds）。
func (a *app) respondWxSession(w http.ResponseWriter, user *merchantUser, binding *wxBinding) {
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
	if err := a.createMerchantSessionWithClient(token, refreshToken, user.ID, wxClientMiniProgram, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist merchant session", 50001)
		return
	}
	pageIds, err := a.merchantPageIDs(user.ID)
	if err != nil {
		log.Printf("[wx_auth] 读取页面权限失败 user=%s：%v", user.ID, err)
		pageIds = append([]string(nil), defaultUserPageIDs...)
	}
	if binding != nil {
		if err := a.touchWxBindingLogin(binding.ID); err != nil {
			log.Printf("[wx_auth] 更新最近登录时间失败 user=%s：%v", user.ID, err)
		}
	}
	writeSuccess(w, buildWxLoginPayload(user, pageIds, token, refreshToken, expiresAt, refreshExpiresAt))
}

// checkWxUserEligible 账号可用性判定：与 Web 登录保持一致（停用 40313 / 到期 40312）。
func (a *app) checkWxUserEligible(w http.ResponseWriter, user *merchantUser) bool {
	if strings.TrimSpace(user.Status) != "active" {
		writeError(w, http.StatusForbidden, "账号已停用，请联系管理员", codeWxMerchantDisabled)
		return false
	}
	if exp, ok, err := a.merchantUserExpiry(user.ID); err == nil && ok && !exp.After(time.Now()) {
		writeError(w, http.StatusForbidden, fmt.Sprintf("账号已于 %s 到期，请联系管理员续费后使用", exp.Format("2006-01-02 15:04")), 40312)
		return false
	}
	return true
}

// wxLoginByOpenID 已绑定 → 直接登录；未绑定 / 绑定失效 → 下发绑定票据。
func (a *app) wxLoginByOpenID(w http.ResponseWriter, openID, unionID string) {
	binding, err := a.findWxBindingByOpenID(openID)
	if err != nil {
		log.Printf("[wx_auth] 查询绑定失败 openid=%s：%v", wxOpenIDTag(openID), err)
		writeError(w, http.StatusInternalServerError, "failed to load wx binding", 50001)
		return
	}
	if binding == nil || binding.Status != "active" {
		a.writeWxBindTicketResponse(w, openID, unionID)
		return
	}
	user, err := a.getMerchantUserProfile(binding.UserID)
	if err != nil {
		log.Printf("[wx_auth] 加载绑定用户失败 user=%s：%v", binding.UserID, err)
		writeError(w, http.StatusInternalServerError, "failed to load merchant user", 50001)
		return
	}
	if user == nil {
		// 绑定指向的账号已被删除：吊销残留绑定，回到未绑定态，避免 openid 被死记录占用
		if err := a.unbindWxUser(binding.UserID); err != nil {
			log.Printf("[wx_auth] 吊销失效绑定失败 user=%s：%v", binding.UserID, err)
		}
		a.writeWxBindTicketResponse(w, openID, unionID)
		return
	}
	if !a.checkWxUserEligible(w, user) {
		return
	}
	a.respondWxSession(w, user, binding)
}

// ---------------------------------------------------------------------------
// HTTP handlers
// ---------------------------------------------------------------------------

func (a *app) handleWxAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", 40001)
		return
	}
	payload.Code = strings.TrimSpace(payload.Code)
	if payload.Code == "" {
		writeError(w, http.StatusBadRequest, "code is required", 40002)
		return
	}
	if !wxConfigReady() {
		log.Printf("[wx_auth] 未配置 WX_APP_ID / WX_APP_SECRET，无法完成微信登录")
		writeError(w, http.StatusInternalServerError, "微信登录未配置", 50001)
		return
	}
	if !wxAttempts.allow("login:ip:" + clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后重试", 42901)
		return
	}

	session, err := a.wxCode2Session(payload.Code)
	switch {
	case errors.Is(err, errWxCodeInvalid):
		writeError(w, http.StatusUnauthorized, "微信登录凭证已失效，请重试", codeWxCodeInvalid)
		return
	case errors.Is(err, errWxRateLimited):
		writeError(w, http.StatusTooManyRequests, "微信接口调用过于频繁，请稍后重试", 42901)
		return
	case err != nil:
		log.Printf("[wx_auth] 微信登录失败：%v", err)
		writeError(w, http.StatusInternalServerError, "微信登录失败，请稍后重试", 50001)
		return
	}

	a.wxLoginByOpenID(w, session.OpenID, session.UnionID)
}

func (a *app) handleWxAuthBindPhone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		BindTicket string `json:"bindTicket"`
		PhoneCode  string `json:"phoneCode"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", 40001)
		return
	}
	payload.BindTicket = strings.TrimSpace(payload.BindTicket)
	payload.PhoneCode = strings.TrimSpace(payload.PhoneCode)
	if payload.BindTicket == "" || payload.PhoneCode == "" {
		writeError(w, http.StatusBadRequest, "bindTicket and phoneCode are required", 40002)
		return
	}
	if !wxConfigReady() {
		log.Printf("[wx_auth] 未配置 WX_APP_ID / WX_APP_SECRET，无法完成手机号验证")
		writeError(w, http.StatusInternalServerError, "微信登录未配置", 50001)
		return
	}
	ticket, err := verifyWxBindTicket(payload.BindTicket)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "绑定凭证已失效，请重新进入小程序", codeWxBindTicketInvalid)
		return
	}
	if !wxAttempts.allow("bind:openid:"+ticket.OpenID) || !wxAttempts.allow("bind:ip:"+clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后重试", 42901)
		return
	}

	phone, err := a.wxFetchPhoneNumber(payload.PhoneCode)
	switch {
	case errors.Is(err, errWxPhoneVerifyFailed):
		writeError(w, http.StatusUnauthorized, "手机号验证失败，请重新授权", codeWxPhoneVerifyFailed)
		return
	case err != nil:
		log.Printf("[wx_auth] 获取手机号失败：%v", err)
		writeError(w, http.StatusInternalServerError, "手机号验证失败，请稍后重试", 50001)
		return
	}

	normalized := normalizeWxPhone(phone)
	if normalized == "" {
		writeError(w, http.StatusNotFound, "未找到可绑定账号，请联系客服", codeWxAccountNotFound)
		return
	}
	users, err := a.findMerchantUsersByPhone(normalized)
	if err != nil {
		log.Printf("[wx_auth] 手机号匹配账号失败：%v", err)
		writeError(w, http.StatusInternalServerError, "绑定失败，请稍后重试", 50001)
		return
	}
	if len(users) == 0 {
		writeError(w, http.StatusNotFound, "未找到可绑定账号，请联系客服", codeWxAccountNotFound)
		return
	}
	if len(users) > 1 {
		writeError(w, http.StatusConflict, "该手机号匹配到多个账号，请使用账号密码绑定", codeWxPhoneMultiMatch)
		return
	}
	a.finishWxBind(w, ticket, users[0], "phone", normalized)
}

func (a *app) handleWxAuthBindAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		BindTicket string `json:"bindTicket"`
		Username   string `json:"username"`
		Password   string `json:"password"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", 40001)
		return
	}
	payload.BindTicket = strings.TrimSpace(payload.BindTicket)
	payload.Username = strings.TrimSpace(payload.Username)
	payload.Password = strings.TrimSpace(payload.Password)
	if payload.BindTicket == "" || payload.Username == "" || payload.Password == "" {
		writeError(w, http.StatusBadRequest, "bindTicket, username and password are required", 40002)
		return
	}
	ticket, err := verifyWxBindTicket(payload.BindTicket)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "绑定凭证已失效，请重新进入小程序", codeWxBindTicketInvalid)
		return
	}
	if !wxAttempts.allow("bind:openid:"+ticket.OpenID) || !wxAttempts.allow("bind:ip:"+clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后重试", 42901)
		return
	}

	user, err := a.findMerchantUserByCredentials(payload.Username, payload.Password)
	if err != nil {
		log.Printf("[wx_auth] 账号密码校验失败：%v", err)
		writeError(w, http.StatusInternalServerError, "绑定失败，请稍后重试", 50001)
		return
	}
	if user == nil {
		writeError(w, http.StatusBadRequest, "账号或密码错误", 40011)
		return
	}
	a.finishWxBind(w, ticket, user, "account", "")
}

// finishWxBind 先校验账号可用性再写绑定，避免把不可用账号绑定后锁死 openid。
func (a *app) finishWxBind(w http.ResponseWriter, ticket *wxBindTicket, user *merchantUser, source, phone string) {
	if !a.checkWxUserEligible(w, user) {
		return
	}
	binding, err := a.bindWxAccount(ticket.OpenID, ticket.UnionID, user.ID, source, phone)
	switch {
	case errors.Is(err, errWxAlreadyBound):
		writeError(w, http.StatusConflict, "该微信已绑定其他账号，请先解绑", codeWxAlreadyBound)
		return
	case errors.Is(err, errWxAccountBound):
		writeError(w, http.StatusConflict, "该账号已绑定其他微信，请先解绑", codeWxAccountBound)
		return
	case err != nil:
		log.Printf("[wx_auth] 写入绑定失败 openid=%s user=%s：%v", wxOpenIDTag(ticket.OpenID), user.ID, err)
		writeError(w, http.StatusInternalServerError, "绑定失败，请稍后重试", 50001)
		return
	}
	if binding.Phone == "" && phone != "" {
		binding.Phone = phone
	}
	a.respondWxSession(w, user, binding)
}

func (a *app) handleWxAuthBinding(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.findActiveWxBindingByUserID(user.ID)
	if err != nil {
		log.Printf("[wx_auth] 查询绑定失败 user=%s：%v", user.ID, err)
		writeError(w, http.StatusInternalServerError, "查询绑定失败，请稍后重试", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{"bound": false})
		return
	}
	writeSuccess(w, map[string]interface{}{
		"bound":       true,
		"phoneMasked": maskWxPhone(binding.Phone),
		"boundAt":     binding.BoundAt.In(cstZone).Format(time.RFC3339),
		"source":      binding.BindSource,
		"status":      binding.Status,
	})
}

func (a *app) handleWxAuthUnbind(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	if err := a.unbindWxUser(user.ID); err != nil {
		log.Printf("[wx_auth] 解绑失败 user=%s：%v", user.ID, err)
		writeError(w, http.StatusInternalServerError, "解绑失败，请稍后重试", 50001)
		return
	}
	writeSuccess(w, map[string]string{"message": "unbound"})
}

// handleWxAuthReviewLogin 审核专用登录：openid 命中 WX_REVIEW_OPENIDS 时绑定到预置演示账号；
// 未命中则按普通登录处理（不返回任何白名单信息）。
func (a *app) handleWxAuthReviewLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Code       string `json:"code"`
		ReviewCode string `json:"reviewCode"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", 40001)
		return
	}
	payload.Code = strings.TrimSpace(payload.Code)
	if payload.Code == "" {
		writeError(w, http.StatusBadRequest, "code is required", 40002)
		return
	}
	if !wxConfigReady() {
		log.Printf("[wx_auth] 未配置 WX_APP_ID / WX_APP_SECRET，无法完成审核登录")
		writeError(w, http.StatusInternalServerError, "微信登录未配置", 50001)
		return
	}
	if !wxAttempts.allow("review:ip:" + clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后重试", 42901)
		return
	}

	session, err := a.wxCode2Session(payload.Code)
	switch {
	case errors.Is(err, errWxCodeInvalid):
		writeError(w, http.StatusUnauthorized, "微信登录凭证已失效，请重试", codeWxCodeInvalid)
		return
	case errors.Is(err, errWxRateLimited):
		writeError(w, http.StatusTooManyRequests, "微信接口调用过于频繁，请稍后重试", 42901)
		return
	case err != nil:
		log.Printf("[wx_auth] 审核登录失败：%v", err)
		writeError(w, http.StatusInternalServerError, "微信登录失败，请稍后重试", 50001)
		return
	}

	if _, ok := wxReviewOpenIDSet()[session.OpenID]; !ok {
		a.wxLoginByOpenID(w, session.OpenID, session.UnionID)
		return
	}

	binding, err := a.findWxBindingByOpenID(session.OpenID)
	if err != nil {
		log.Printf("[wx_auth] 审核登录查询绑定失败 openid=%s：%v", wxOpenIDTag(session.OpenID), err)
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试", 50001)
		return
	}
	if binding != nil && binding.Status == "active" {
		user, err := a.getMerchantUserProfile(binding.UserID)
		if err != nil {
			log.Printf("[wx_auth] 审核登录加载用户失败 user=%s：%v", binding.UserID, err)
			writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试", 50001)
			return
		}
		if user != nil {
			if !a.checkWxUserEligible(w, user) {
				return
			}
			a.respondWxSession(w, user, binding)
			return
		}
		// 演示账号被删除：先吊销残留绑定，再重新绑定，否则会被「该微信已绑定其他账号」挡住
		if err := a.unbindWxUser(binding.UserID); err != nil {
			log.Printf("[wx_auth] 审核登录吊销失效绑定失败 user=%s：%v", binding.UserID, err)
			writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试", 50001)
			return
		}
	}

	demo, err := a.findMerchantUserByAccount(wxReviewAccount())
	if err != nil {
		log.Printf("[wx_auth] 审核登录查询演示账号失败：%v", err)
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试", 50001)
		return
	}
	if demo == nil {
		log.Printf("[wx_auth] 审核登录未找到预置演示账号 %q", wxReviewAccount())
		writeError(w, http.StatusForbidden, "审核账号未就绪，请联系管理员", codeWxMerchantDisabled)
		return
	}
	if !a.checkWxUserEligible(w, demo) {
		return
	}
	// 审核号绑定前的占位清理：若演示账号已被其他 openid 绑定，不再覆盖，直接提示
	reviewBinding, err := a.bindWxAccount(session.OpenID, session.UnionID, demo.ID, "review", "")
	switch {
	case errors.Is(err, errWxAlreadyBound):
		writeError(w, http.StatusConflict, "该微信已绑定其他账号，请先解绑", codeWxAlreadyBound)
		return
	case errors.Is(err, errWxAccountBound):
		writeError(w, http.StatusConflict, "审核账号已绑定其他微信", codeWxAccountBound)
		return
	case err != nil:
		log.Printf("[wx_auth] 审核登录写入绑定失败 openid=%s：%v", wxOpenIDTag(session.OpenID), err)
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试", 50001)
		return
	}
	a.respondWxSession(w, demo, reviewBinding)
}
