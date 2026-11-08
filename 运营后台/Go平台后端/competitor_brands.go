// competitor_brands.go 竞品品牌列表管理
//
// 用户（merchant_users.competitor_brands，JSON 数组）可维护 0-20 个竞品品牌，
// 管理后台可在用户管理页为用户增删改查；行业数据「竞品分析」章节生成时
// 将该列表注入提示词，与采集榜单真实实体相互参考后交由大模型输出。
//
// 路由：
//   - GET  /api/admin/competitor-brands/{userId}   管理后台读取（回显）
//   - PUT  /api/admin/competitor-brands/{userId}   管理后台保存（全量覆盖）
//   - GET  /api/merchant/competitor-brands          用户端读取当前竞品品牌列表
//   - PUT  /api/merchant/competitor-brands          用户端保存当前竞品品牌列表

package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

const (
	competitorBrandMaxCount   = 20 // 每用户最多竞品品牌数
	competitorBrandMaxNameLen = 50 // 单个竞品品牌名最大长度
)

// sanitizeCompetitorBrandList 清洗竞品品牌列表：去空白、去空项、去重、限制数量与长度。
func sanitizeCompetitorBrandList(brands []string) []string {
	out := make([]string, 0, len(brands))
	seen := make(map[string]struct{}, len(brands))
	for _, b := range brands {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if len([]rune(b)) > competitorBrandMaxNameLen {
			b = string([]rune(b)[:competitorBrandMaxNameLen])
		}
		if _, dup := seen[b]; dup {
			continue
		}
		seen[b] = struct{}{}
		out = append(out, b)
		if len(out) >= competitorBrandMaxCount {
			break
		}
	}
	return out
}

// readCompetitorBrands 读取竞品品牌列表（merchant_users.competitor_brands JSON 数组）。
func (a *app) readCompetitorBrands(userID string) []string {
	var raw string
	err := a.db.QueryRow(`SELECT COALESCE(competitor_brands,'') FROM merchant_users WHERE id = ?`, userID).Scan(&raw)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var brands []string
	if err := json.Unmarshal([]byte(raw), &brands); err != nil {
		return nil
	}
	return brands
}

// writeCompetitorBrands 写入竞品品牌列表（全量覆盖，空列表清空）。
func (a *app) writeCompetitorBrands(userID string, brands []string) error {
	payload := ""
	if len(brands) > 0 {
		buf, err := json.Marshal(brands)
		if err != nil {
			return err
		}
		payload = string(buf)
	}
	_, err := a.db.Exec(`UPDATE merchant_users SET competitor_brands = ? WHERE id = ?`, payload, userID)
	return err
}

// handleAdminCompetitorBrands 管理后台竞品品牌读取（GET）与保存（PUT）。
// 路径：/api/admin/competitor-brands/{userId}
func (a *app) handleAdminCompetitorBrands(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	userID := strings.TrimPrefix(r.URL.Path, "/api/admin/competitor-brands/")
	userID = strings.Trim(userID, "/")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "缺少用户 ID", codeFieldMissing)
		return
	}

	switch r.Method {
	case http.MethodGet:
		brands := a.readCompetitorBrands(userID)
		if brands == nil {
			brands = []string{}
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
		brands := sanitizeCompetitorBrandList(body.Brands)
		if err := a.writeCompetitorBrands(userID, brands); err != nil {
			writeError(w, http.StatusInternalServerError, "保存竞品品牌失败", codeInternalError)
			return
		}
		writeSuccess(w, map[string]any{"brands": brands})

	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET/PUT", codeInternalError)
	}
}

// handleMerchantCompetitorBrands 用户端竞品品牌读取（GET）与保存（PUT，最多 20 个）。
// 路由：/api/merchant/competitor-brands（withMerchantAuth）
func (a *app) handleMerchantCompetitorBrands(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		brands := a.readCompetitorBrands(user.ID)
		if brands == nil {
			brands = []string{}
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
		brands := sanitizeCompetitorBrandList(body.Brands)
		if err := a.writeCompetitorBrands(user.ID, brands); err != nil {
			writeError(w, http.StatusInternalServerError, "保存竞品品牌失败", codeInternalError)
			return
		}
		writeSuccess(w, map[string]any{"brands": brands})

	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET/PUT", codeInternalError)
	}
}
