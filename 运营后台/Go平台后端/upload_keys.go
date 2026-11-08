// =====================================================================
// upload_keys.go 每账户长效上传密钥（X-Upload-Key）模型与鉴权
// ---------------------------------------------------------------------
// 供「服务器无头浏览器采集服务」按账户长期、稳定地把采集数据归属到
// 密钥所属用户并写入平台库，替代 admin JWT + 请求体 merchantId 的方式。
//
// 设计（文档/服务器无头浏览器采集服务多账户与密钥体系详细设计.md §3）：
//   - 一账户一密钥（merchant_upload_keys.merchant_id UNIQUE）；
//   - 密钥只存 sha256 哈希（upload_key_hash），明文仅创建/重置时返回一次；
//   - 请求头携带 X-Upload-Key 或 Authorization: Bearer <key>；
//   - 归属硬锁定：解析出的 user = 密钥所属用户，与请求体填充的 merchantId
//     无关，调用方写入的归属一律收敛到密钥用户，杜绝跨租户污染；
//   - withUploadKeyAuth 中间件把「已加载的 *merchantUser」传入复用方，
//     与 withMerchantAuth 同构，可直接复用既有商户 handler
//     （handleCollectFlowActive / handleCollectFlowRunStart /
//      handleCollectFlowRunRoutes / handleOCRAnalyze / handleOCRSummary）。
// =====================================================================

package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// uploadKeyLen 明文密钥字节数（randomToken(24) → 48 位十六进制 = 192 bit 熵）。
const uploadKeyLen = 24

// hashUploadKey 生成密钥的 sha256 十六进制摘要，用于落库存放与查询。
func hashUploadKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// uploadKeyFromRequest 从请求头提取长效上传密钥（X-Upload-Key 优先，其次 Authorization: Bearer）。
func uploadKeyFromRequest(r *http.Request) string {
	if k := strings.TrimSpace(r.Header.Get("X-Upload-Key")); k != "" {
		return k
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
}

// withUploadKeyAuth：解析上传密钥 → 加载密钥所属用户 → 校验禁用态 →
// 就近更新 last_used_at → 以该用户身份调用复用方 handler。
func (a *app) withUploadKeyAuth(next func(http.ResponseWriter, *http.Request, *merchantUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := uploadKeyFromRequest(r)
		if raw == "" {
			writeError(w, http.StatusUnauthorized, "缺少上传密钥（X-Upload-Key 或 Authorization: Bearer）", 40101)
			return
		}

		var merchantID, shopID string
		err := a.db.QueryRow(`SELECT merchant_id, shop_id FROM merchant_upload_keys WHERE upload_key_hash = ? LIMIT 1`, hashUploadKey(raw)).Scan(&merchantID, &shopID)
		if err == sql.ErrNoRows {
			writeError(w, http.StatusUnauthorized, "上传密钥无效", 40101)
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "校验上传密钥失败: "+err.Error(), 50001)
			return
		}

		user, err := a.getMerchantUserProfile(merchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "加载上传密钥所属用户失败: "+err.Error(), 50001)
			return
		}
		if user == nil {
			writeError(w, http.StatusNotFound, "上传密钥所属用户不存在", 40004)
			return
		}
		if normalizeMerchantStatus(user.Status) == "disabled" {
			writeError(w, http.StatusForbidden, "上传密钥所属用户已被停用", 40003)
			return
		}

		// 就近更新使用时间（不阻塞请求）
		_ = a.touchUploadKeyByHash(hashUploadKey(raw))

		next(w, r, user)
	}
}

// touchUploadKeyByHash 更新最近使用时间。
func (a *app) touchUploadKeyByHash(hash string) error {
	_, err := a.db.Exec(`UPDATE merchant_upload_keys SET last_used_at = ? WHERE upload_key_hash = ?`, time.Now().UTC(), hash)
	return err
}

// ===================== 管理后台：密钥 CRUD =====================

// uploadKeyCreateRequest 创建/重置上传密钥的请求体。
type uploadKeyCreateRequest struct {
	MerchantID string `json:"merchantId"`
	ShopID     string `json:"shopId"`
	Remark     string `json:"remark"`
}

// upsertUploadKey 生成全新密钥并写入（同用户重复调用即轮换），返回明文密钥。
func (a *app) upsertUploadKey(merchantID, shopID, remark string) (string, error) {
	key, err := randomToken(uploadKeyLen)
	if err != nil {
		return "", err
	}
	hash := hashUploadKey(key)
	id := "muk_" + hash[:24]
	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO merchant_upload_keys (id, merchant_id, shop_id, upload_key_hash, remark, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			upload_key_hash = VALUES(upload_key_hash),
			shop_id = VALUES(shop_id),
			remark = VALUES(remark),
			updated_at = VALUES(updated_at)`,
		id, merchantID, shopID, hash, remark, now, now)
	if err != nil {
		return "", err
	}
	return key, nil
}

// handleAdminUploadKeysCollection 管理后台密钥集合（GET 列表 / POST 创建）。
// /api/admin/upload-keys
func (a *app) handleAdminUploadKeysCollection(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	switch r.Method {
	case http.MethodGet:
		a.handleAdminListUploadKeys(w, r, nil)
	case http.MethodPost, http.MethodPut:
		a.handleAdminCreateUploadKey(w, r, nil)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// handleAdminCreateUploadKey 生成/重置某用户的上传密钥（明文仅返回一次）。
// POST /api/admin/upload-keys
func (a *app) handleAdminCreateUploadKey(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	var req uploadKeyCreateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效: "+err.Error(), 40001)
		return
	}
	req.MerchantID = strings.TrimSpace(req.MerchantID)
	if req.MerchantID == "" {
		writeError(w, http.StatusBadRequest, "缺少 merchantId", 40002)
		return
	}
	if u, err := a.getMerchantUserProfile(req.MerchantID); err != nil {
		writeError(w, http.StatusInternalServerError, "加载用户失败: "+err.Error(), 50001)
		return
	} else if u == nil {
		writeError(w, http.StatusNotFound, "目标用户不存在: "+req.MerchantID, 40004)
		return
	}

	key, err := a.upsertUploadKey(req.MerchantID, req.ShopID, req.Remark)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存上传密钥失败: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"merchantId": req.MerchantID,
		"shopId":     req.ShopID,
		"remark":     req.Remark,
		"uploadKey":  key, // 明文仅本次返回
	})
}

// handleMerchantOwnUploadKey 商户查询本人上传密钥状态（不返回明文）。
// GET /api/uploads/key
func (a *app) handleMerchantOwnUploadKey(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var shopID, remark string
	var lastUsed sql.NullTime
	err := a.db.QueryRow(`SELECT shop_id, remark, COALESCE(last_used_at, NULL) FROM merchant_upload_keys WHERE merchant_id = ? LIMIT 1`, user.ID).
		Scan(&shopID, &remark, &lastUsed)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "查询上传密钥失败: "+err.Error(), 50001)
		return
	}
	hasKey := err != sql.ErrNoRows
	lu := ""
	if lastUsed.Valid && !lastUsed.Time.IsZero() {
		lu = lastUsed.Time.Format(time.RFC3339)
	}
	writeSuccess(w, map[string]interface{}{
		"merchantId": user.ID,
		"shopId":     shopID,
		"remark":     remark,
		"hasKey":     hasKey,
		"lastUsedAt": lu,
	})
}

// handleMerchantRotateUploadKey 商户轮换本人上传密钥（明文仅返回一次）。
// POST /api/uploads/key/rotate
func (a *app) handleMerchantRotateUploadKey(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var req struct {
		ShopID string `json:"shopId"`
		Remark string `json:"remark"`
	}
	_ = decodeJSONBody(r, &req)
	key, err := a.upsertUploadKey(user.ID, req.ShopID, req.Remark)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "轮换上传密钥失败: "+err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"merchantId": user.ID,
		"shopId":     req.ShopID,
		"uploadKey":  key, // 明文仅本次返回
	})
}

// adminUploadKeyItem 列表项（密钥仅标记是否存在，不返回明文）。
type adminUploadKeyItem struct {
	MerchantID string `json:"merchantId"`
	ShopID     string `json:"shopId"`
	Remark     string `json:"remark"`
	HasKey     bool   `json:"hasKey"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

// handleAdminListUploadKeys 列表。
// GET /api/admin/upload-keys
func (a *app) handleAdminListUploadKeys(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.db.Query(`SELECT merchant_id, shop_id, remark, upload_key_hash, COALESCE(last_used_at,''), updated_at
		FROM merchant_upload_keys ORDER BY updated_at DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询上传密钥失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	items := []adminUploadKeyItem{}
	for rows.Next() {
		var it adminUploadKeyItem
		var hash string
		var lastUsed, updated sql.NullTime
		if err := rows.Scan(&it.MerchantID, &it.ShopID, &it.Remark, &hash, &lastUsed, &updated); err != nil {
			writeError(w, http.StatusInternalServerError, "读取上传密钥失败: "+err.Error(), 50001)
			return
		}
		it.HasKey = hash != ""
		if lastUsed.Valid && !lastUsed.Time.IsZero() {
			it.LastUsedAt = lastUsed.Time.Format(time.RFC3339)
		}
		if updated.Valid {
			it.UpdatedAt = updated.Time.Format(time.RFC3339)
		}
		items = append(items, it)
	}
	writeSuccess(w, items)
}

// handleAdminDeleteUploadKey 吊销某用户上传密钥。
// DELETE /api/admin/upload-keys/{merchantId}
func (a *app) handleAdminDeleteUploadKey(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	merchantID := strings.TrimPrefix(r.URL.Path, "/api/admin/upload-keys/")
	merchantID = strings.TrimSuffix(merchantID, "/")
	if merchantID == "" {
		writeError(w, http.StatusBadRequest, "缺少 merchantId", 40002)
		return
	}
	res, err := a.db.Exec(`DELETE FROM merchant_upload_keys WHERE merchant_id = ?`, merchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "吊销上传密钥失败: "+err.Error(), 50001)
		return
	}
	affected, _ := res.RowsAffected()
	writeSuccess(w, map[string]interface{}{"deleted": affected, "merchantId": merchantID})
}

// decodeJSONBody 读取并解析请求体 JSON。
func decodeJSONBody(r *http.Request, v interface{}) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}