package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// ==================== 用户级页面布局：持久化 + AI 生成 ====================
//
// 设计：AI 在分析时依据店铺数据清单生成个性化页面布局（blocks + style），
// 持久化到 merchant_page_layouts；前端刷新时直接读取生效布局复用，不重复调用 AI。
// 确定性自动布局在前端兜底（buildAutoLayout），本文件负责持久化与 AI 生成。

type pageLayoutGenerateRequest struct {
	ShopID  string `json:"shopId"`
	PageKey string `json:"pageKey"`
}

type pageLayoutSaveRequest struct {
	ShopID      string                 `json:"shopId"`
	PageKey     string                 `json:"pageKey"`
	Layout      map[string]interface{} `json:"layout"`
	Style       map[string]interface{} `json:"style"`
	GeneratedBy string                 `json:"generatedBy"`
}

// pageLayoutGenerationPrompt AI 布局生成提示词：要求输出严格 JSON（blocks + style），binding 引用真实存在的主题与字段。
const pageLayoutGenerationPrompt = `你是电商数据看板设计专家。请根据下方「当前店铺数据清单」，为该商户设计一个个性化的数据看板布局。
仅输出如下 JSON，不要任何额外文字：
{
  "blocks": [
    { "type": "hero", "title": "看板标题", "subtitle": "副标题", "tags": ["标签"] },
    { "type": "section", "title": "分组标题" },
    { "type": "kpi_grid", "title": "可选标题", "binding": { "source": "flexible_subject", "subject": "数据主题", "metrics": ["指标字段"] } },
    { "type": "line_chart", "title": "趋势图标题", "binding": { "source": "flexible_subject", "subject": "数据主题", "metrics": ["指标字段"], "xField": "日期" } },
    { "type": "bar_chart", "title": "柱状图标题", "binding": { "source": "flexible_subject", "subject": "数据主题", "metric": "指标字段", "dimension": "维度字段" } },
    { "type": "donut_chart", "title": "占比图标题", "binding": { "source": "flexible_subject", "subject": "数据主题", "metric": "指标字段", "dimension": "维度字段" } },
    { "type": "table", "title": "明细表标题", "binding": { "source": "flexible_subject", "subject": "数据主题", "dimensions": ["维度字段"], "metrics": ["指标字段"] } }
  ],
  "style": { "density": "comfortable", "accent": "primary", "cardRadius": "lg" }
}
要求：
1. blocks 中 binding 的 subject 与字段必须来自上方数据清单中真实存在的主题与字段，禁止编造。
2. 有日期粒度(day/week/month)的主题优先用 line_chart 展示其指标趋势；无时间维度的主题用 bar_chart 或 donut_chart 按维度对比。
3. 每个主题先用 section 分组，再配 kpi_grid（核心指标）+ 一个图表 + 可选 table 明细。
4. 组件数量控制在 6~14 个，突出该商户最具价值的数据。
5. style 根据数据主题的行业气质选择强调色(accent)与密度(density)。`

// handlePageLayouts 处理页面布局的读取(GET)与保存(POST)。
func (a *app) handlePageLayouts(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		pageKey := strings.TrimSpace(r.URL.Query().Get("pageKey"))
		if pageKey == "" {
			pageKey = "dashboard"
		}
		layout, err := a.getActivePageLayout(user.ID, pageKey)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeSuccess(w, map[string]interface{}{"layout": nil})
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, layout)
	case http.MethodPost:
		var payload pageLayoutSaveRequest
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.PageKey = strings.TrimSpace(payload.PageKey)
		if payload.PageKey == "" {
			payload.PageKey = "dashboard"
		}
		if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		generatedBy := strings.TrimSpace(payload.GeneratedBy)
		if generatedBy == "" {
			generatedBy = "manual"
		}
		if _, err := a.savePageLayout(user, payload.ShopID, payload.PageKey, generatedBy, payload.Layout, payload.Style); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		result, err := a.getActivePageLayout(user.ID, payload.PageKey)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, result)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// handlePageLayoutsGenerate 由 AI 依据店铺数据清单生成个性化布局并落库（旧 active 转 draft）。
func (a *app) handlePageLayoutsGenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload pageLayoutGenerateRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.PageKey = strings.TrimSpace(payload.PageKey)
	if payload.PageKey == "" {
		payload.PageKey = "dashboard"
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}

	subjects, err := a.queryFlexibleInventory(user.MerchantID, payload.ShopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	fixedTypes, err := a.queryFixedDataTypes(user.MerchantID, payload.ShopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	if len(subjects) == 0 && len(fixedTypes) == 0 {
		writeError(w, http.StatusBadRequest, "该店铺暂无已入库数据，无法生成个性化布局", 40001)
		return
	}

	inventoryText := buildInventoryPromptText(subjects, fixedTypes)
	basePrompt := getPrompt("page_layout.system")
	if basePrompt == "" {
		basePrompt = pageLayoutGenerationPrompt
	}
	prompt := basePrompt + "\n\n当前店铺数据清单：\n" + inventoryText

	token, err := randomToken(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create request id", 50001)
		return
	}
	requestID := "pagelayout_" + token

	outcome, execErr := a.executeMerchantAIPreset(r.Context(), user, aiExecuteInput{
		RequestID:      requestID,
		ClientType:     "web",
		ShopID:         payload.ShopID,
		BizModule:      "page_layout_generation",
		BizID:          requestID,
		ModelPreset:    "report_standard",
		Prompt:         prompt,
		ResponseFormat: "json_object",
	})
	if execErr != nil {
		if apiErr, ok := execErr.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, "AI 生成布局失败："+apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, "AI 生成布局失败："+execErr.Error(), 50001)
		return
	}

	outputText := fallbackText(fmt.Sprint(outcome.OutputPayload["text"]), "")
	jsonText := extractJSONFromAIOutput(outputText)
	var generated struct {
		Blocks []map[string]interface{} `json:"blocks"`
		Style  map[string]interface{}   `json:"style"`
	}
	if err := json.Unmarshal([]byte(jsonText), &generated); err != nil || len(generated.Blocks) == 0 {
		// AI 输出容错重试（裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
		if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(jsonText)), &generated); err2 != nil || len(generated.Blocks) == 0 {
			log.Printf("[page-layout] ai output parse failed: merchant=%s pageKey=%s err=%v raw=%.500s", user.MerchantID, payload.PageKey, err2, outputText)
			writeError(w, http.StatusInternalServerError, "AI 返回结果无法解析为有效布局", 50001)
			return
		}
	}

	layout := map[string]interface{}{"blocks": generated.Blocks, "version": 1}
	style := generated.Style
	if style == nil {
		style = map[string]interface{}{}
	}
	if _, err := a.savePageLayout(user, payload.ShopID, payload.PageKey, "ai", layout, style); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	log.Printf("[page-layout] generate success: merchant=%s pageKey=%s blocks=%d", user.MerchantID, payload.PageKey, len(generated.Blocks))

	result, err := a.getActivePageLayout(user.ID, payload.PageKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, result)
}

// getActivePageLayout 读取某用户某页面的生效布局。
func (a *app) getActivePageLayout(userID, pageKey string) (map[string]interface{}, error) {
	var id, layoutJSON, styleJSON, generatedBy string
	var version int
	var generatedAt time.Time
	err := a.db.QueryRow(`SELECT id, layout_json, style_json, version, generated_by, generated_at
		FROM merchant_page_layouts WHERE user_id = ? AND page_key = ? AND status = 'active'
		ORDER BY generated_at DESC LIMIT 1`, userID, pageKey).
		Scan(&id, &layoutJSON, &styleJSON, &version, &generatedBy, &generatedAt)
	if err != nil {
		return nil, err
	}
	var layout interface{}
	if json.Unmarshal([]byte(layoutJSON), &layout) != nil {
		layout = map[string]interface{}{}
	}
	var style interface{}
	if json.Unmarshal([]byte(styleJSON), &style) != nil {
		style = map[string]interface{}{}
	}
	return map[string]interface{}{
		"id":          id,
		"pageKey":     pageKey,
		"layout":      layout,
		"style":       style,
		"version":     version,
		"generatedBy": generatedBy,
		"generatedAt": generatedAt.UTC().Format("2006-01-02 15:04:05"),
	}, nil
}

// savePageLayout 保存新布局：旧 active 转 draft，版本号递增。
func (a *app) savePageLayout(user *merchantUser, shopID, pageKey, generatedBy string, layout, style interface{}) (string, error) {
	layoutJSON := mustJSONText(layout)
	if layoutJSON == "" || layoutJSON == "null" {
		layoutJSON = "{}"
	}
	styleJSON := mustJSONText(style)
	if styleJSON == "" || styleJSON == "null" {
		styleJSON = "{}"
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var maxVer int
	_ = tx.QueryRow(`SELECT COALESCE(MAX(version),0) FROM merchant_page_layouts WHERE user_id = ? AND page_key = ?`, user.ID, pageKey).Scan(&maxVer)
	if _, err := tx.Exec(`UPDATE merchant_page_layouts SET status = 'draft', updated_at = ? WHERE user_id = ? AND page_key = ? AND status = 'active'`, now, user.ID, pageKey); err != nil {
		return "", err
	}
	id := fmt.Sprintf("mpl-%d", time.Now().UnixNano())
	if _, err := tx.Exec(`INSERT INTO merchant_page_layouts (id, merchant_id, user_id, shop_id, page_key, layout_json, style_json, version, status, generated_by, generated_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, ?)`,
		id, user.MerchantID, user.ID, shopID, pageKey, layoutJSON, styleJSON, maxVer+1, generatedBy, now, now); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

// buildInventoryPromptText 将数据清单转为提示词文本。
func buildInventoryPromptText(subjects []flexibleSubjectInventory, fixedTypes []string) string {
	var sb strings.Builder
	if len(subjects) > 0 {
		sb.WriteString("【灵活数据主题】\n")
		for _, s := range subjects {
			sb.WriteString(fmt.Sprintf("- 主题「%s」：粒度=%s，行数=%d，日期范围=%s~%s\n",
				s.Subject, fallbackText(s.TimeGranularity, "none"), s.RowCount, s.MinDate, s.MaxDate))
			sb.WriteString(fmt.Sprintf("  维度字段：%s\n", strings.Join(s.DimensionKeys, "、")))
			sb.WriteString(fmt.Sprintf("  指标字段：%s\n", strings.Join(s.MetricKeys, "、")))
			if s.Summary != "" {
				sb.WriteString(fmt.Sprintf("  说明：%s\n", s.Summary))
			}
		}
	}
	if len(fixedTypes) > 0 {
		sb.WriteString("【固定表数据类型】\n- " + strings.Join(fixedTypes, "\n- ") + "\n")
	}
	return sb.String()
}
