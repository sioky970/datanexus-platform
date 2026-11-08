// merchant_brands.go 商户品牌列表管理
//
// 管理后台为每个商户设置一个或多个品牌（merchant_users.brands，JSON 数组），
// 用户端产品文本方案页通过下拉菜单选择管理员设置的品牌。
//
// 路由：
//   - GET  /api/admin/merchant-brands/{userId}   管理后台读取（回显）
//   - PUT  /api/admin/merchant-brands/{userId}   管理后台保存（全量覆盖）
//   - GET  /api/merchant/brands                  用户端读取当前商户品牌列表

package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

const (
	merchantBrandMaxCount    = 50 // 每商户最多品牌数
	merchantBrandMaxNameLen  = 50 // 单个品牌名最大长度
)

// sanitizeBrandList 清洗品牌列表：去空白、去空项、去重、限制数量与长度。
func sanitizeBrandList(brands []string) []string {
	out := make([]string, 0, len(brands))
	seen := make(map[string]struct{}, len(brands))
	for _, b := range brands {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if len([]rune(b)) > merchantBrandMaxNameLen {
			b = string([]rune(b)[:merchantBrandMaxNameLen])
		}
		if _, dup := seen[b]; dup {
			continue
		}
		seen[b] = struct{}{}
		out = append(out, b)
		if len(out) >= merchantBrandMaxCount {
			break
		}
	}
	return out
}

// readMerchantBrands 读取商户品牌列表（merchant_users.brands JSON 数组）。
func (a *app) readMerchantBrands(userID string) ([]string, error) {
	var raw string
	err := a.db.QueryRow(`SELECT COALESCE(brands,'') FROM merchant_users WHERE id = ?`, userID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}, nil
	}
	var brands []string
	if err := json.Unmarshal([]byte(raw), &brands); err != nil {
		return []string{}, nil
	}
	if brands == nil {
		brands = []string{}
	}
	return brands, nil
}

// writeMerchantBrands 写入商户品牌列表（全量覆盖）。
func (a *app) writeMerchantBrands(userID string, brands []string) error {
	payload := ""
	if len(brands) > 0 {
		buf, err := json.Marshal(brands)
		if err != nil {
			return err
		}
		payload = string(buf)
	}
	_, err := a.db.Exec(`UPDATE merchant_users SET brands = ? WHERE id = ?`, payload, userID)
	return err
}

// handleAdminMerchantBrands 管理后台品牌读取（GET）与保存（PUT）。
// 路径：/api/admin/merchant-brands/{userId}
func (a *app) handleAdminMerchantBrands(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	userID := strings.TrimPrefix(r.URL.Path, "/api/admin/merchant-brands/")
	userID = strings.Trim(userID, "/")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "缺少用户 ID", codeFieldMissing)
		return
	}

	switch r.Method {
	case http.MethodGet:
		brands, err := a.readMerchantBrands(userID)
		if err != nil {
			writeError(w, http.StatusNotFound, "用户不存在", codeInternalError)
			return
		}
		writeSuccess(w, map[string]any{"brands": brands})

	case http.MethodPut:
		var body struct {
			Brands []string `json:"brands"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "请求体格式错误", codeFieldFormatInvalid)
			return
		}
		brands := sanitizeBrandList(body.Brands)
		if err := a.writeMerchantBrands(userID, brands); err != nil {
			writeError(w, http.StatusInternalServerError, "保存品牌失败", codeInternalError)
			return
		}
		writeSuccess(w, map[string]any{"brands": brands})

	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET/PUT", codeInternalError)
	}
}

// handleMerchantBrands 用户端读取当前商户品牌列表。
// 路由：GET /api/merchant/brands（withMerchantAuth）
func (a *app) handleMerchantBrands(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	brands, err := a.readMerchantBrands(user.ID)
	if err != nil {
		// 未查到记录时按空列表处理，前端回退手输
		brands = []string{}
	}
	writeSuccess(w, map[string]any{"brands": brands})
}
