package main

// ==================== OCR 多页数据汇总总体分析并入库（客户端「OCR 采集」栏目） ====================
//
// 客户端对多个京东商家后台页面做整页截图 + OCR 识别，逐页经 /api/analysis/ocr-analyze
// 归类别为结构化数据后，把多页归类结果一并提交到本端（POST /api/analysis/ocr-summary）。
// 本端拼接提示词后交给 DeepSeek 大模型（复用 ai_relay.go 中继，不另立密钥）做总体分析，
// 并把「多页归类原始数据 + 总体分析结果」以 source_type=ocr_summary 写入 merchant_daily_data，
// 作为本日店铺数据留存（UPSERT 按 (merchant_id, shop_id, fact_date, source_type) 当日最后一次为准）。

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

// ocrSummaryPage 单页采集归类别结果（由客户端本地累计后整批提交）。
type ocrSummaryPage struct {
	PageURL    string                 `json:"pageUrl"`    // 采集页面地址（可选）
	PageType   string                 `json:"pageType"`   // 页面类型（可选，如 流量概况/交易概览）
	SourceType string                 `json:"sourceType"` // 来源类型（可选，如 flow-summary / overview）
	Structured map[string]interface{} `json:"structured"` // 单页归类结果（/api/analysis/ocr-analyze 返回的 structured）
	Texts      []string               `json:"texts"`      // 单页 OCR 识别文本行（可选，补充参考）
}

// ocrSummaryRequest 多页汇总总体分析请求。
type ocrSummaryRequest struct {
	Date       string           `json:"date"`       // 数据日期 YYYY-MM-DD（可选，缺省取今天 CST）
	SourceType string           `json:"sourceType"` // 入库来源类型（可选，缺省 ocr_summary）
	ShopID     string           `json:"shopId"`     // 店铺 ID（可选，缺省用户主店铺）
	Pages      []ocrSummaryPage `json:"pages"`      // 多页采集归类别结果
}

// ocrSummaryResponse 多页汇总总体分析响应。
type ocrSummaryResponse struct {
	Analysis   string                 `json:"analysis"`   // AI 返回的原始总体分析（结构化 JSON 字符串）
	Structured map[string]interface{} `json:"structured"` // 解析后的结构化数据
	ModelUsed  string                 `json:"modelUsed"`  // 实际使用的模型
	Stored     map[string]interface{} `json:"stored"`     // 入库结果（date/sourceType/shopId/stored）
}

// handleOCRSummary 接收多页归类数据，交由 DeepSeek 总体分析并把结果入库为当日店铺数据。
func (a *app) handleOCRSummary(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload ocrSummaryRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if len(payload.Pages) == 0 {
		writeError(w, http.StatusBadRequest, "pages 为空，请先采集归类至少一个页面", 40002)
		return
	}
	if len(payload.Pages) > 50 {
		writeError(w, http.StatusBadRequest, "pages 数量过多（上限 50）", 40002)
		return
	}

	// 店铺：缺省用用户主店铺，并校验归属
	shopID := strings.TrimSpace(payload.ShopID)
	if shopID == "" {
		shopID = user.PrimaryShopID
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 采集后置口径：采集上报不再重复校验店铺ID，统一归一到用户平台绑定店铺
	// （采集出队前置校验已完成「登录店铺 == 平台绑定店铺」核对；此处仅防历史口径值/
	//  缓存串号导致 403 阻断入库，绝不解析到其他商户的店铺）
	shopID = a.resolveEffectiveShopID(user, shopID)

	// 日期：缺省取今天 CST（本日店铺数据留存）
	factDate := strings.TrimSpace(payload.Date)
	if factDate == "" {
		factDate = cstNow().Format("2006-01-02")
	}
	if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
		writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
		return
	} else {
		factDate = t.Format("2006-01-02")
	}

	sourceType := strings.TrimSpace(payload.SourceType)
	if sourceType == "" {
		sourceType = "ocr_summary"
	}
	if len(sourceType) > 64 {
		sourceType = sourceType[:64]
	}

	// 覆盖策略收紧（Phase 2 补采）：flow_daily 重复入库时按 pageUrl 合并既有页与新页
	//（URL 相同以新页覆盖，既有独有页保留），避免「补采只提交缺页」把此前已入库的
	// 完整页数据覆盖丢失。合并后的完整页面集合参与 AI 总体分析，保证 summary 与
	// raw_json 始终反映当日全量页面。其余 sourceType 维持原样覆盖语义。
	summaryPages := payload.Pages
	if sourceType == "flow_daily" {
		merged, merr := a.mergeFlowDailyPages(user.MerchantID, shopID, factDate, payload.Pages)
		if merr != nil {
			log.Printf("[ocr-summary] flow_daily 页面合并失败（按提交页继续）merchant=%s date=%s: %v", user.MerchantID, factDate, merr)
		} else if len(merged) > len(payload.Pages) {
			summaryPages = merged
		}
	}

	// 多页数据 → 总体分析
	aiPayload := aiExecuteInput{
		Prompt:         buildOCRSummaryPrompt(summaryPages, factDate, strings.TrimSpace(user.PrimaryShopName)),
		ModelPreset:    "report_standard", // 报告标准模式，适合总体分析任务
		BizModule:      "ocr_summary",
		Stream:         false,
		ResponseFormat: "json_object", // 强制结构化 JSON 输出
		MaxTokens:      4096,
		// 显式关闭思考模式：避免模型先输出大段推理文本，保证直接返回纯 JSON
		DisableThinking: true,
		// 快速文本模型：汇总仅做数据合并与结论生成，无需 pro 慢推理模型
		ForceModelName: "deepseek-v4-flash",
	}
	if err := normalizeAIExecutePayload(&aiPayload); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	outcome, err := a.executeMerchantAIPreset(r.Context(), user, aiPayload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}

	text, _ := outcome.Result.OutputPayload["text"].(string)
	modelUsed := outcome.Result.ModelName

	// AI 可能先输出思考/推理文本再输出 JSON：清洗提取 JSON 片段后再解析
	cleanText := sanitizeAIJSON(extractJSONFromAIOutput(text))

	structured := map[string]interface{}{}
	if cleanText != "" {
		var parsed interface{}
		if err := json.Unmarshal([]byte(cleanText), &parsed); err == nil {
			if obj, ok := parsed.(map[string]interface{}); ok {
				structured = obj
			} else {
				structured = map[string]interface{}{"raw": parsed}
			}
		} else {
			structured = map[string]interface{}{"summary": cleanText}
		}
	}

	// 健壮性兜底：AI 输出经 sanitizeAIJSON 重建后仍可能丢失 dataGroups（畸形 JSON 被
	// 重建时分组挂到错位键上，生产实例见 2026-11-07）。此时用各页已归类分组回填，
	// 避免 summary_json 只剩渠道摘要，后续 flow_daily 事实文本取不到当日店铺指标。
	if len(summaryStructuredGroups(structured)) == 0 {
		if merged := mergeSummaryPageGroups(summaryPages); len(merged) > 0 {
			structured["dataGroups"] = merged
			log.Printf("[ocr-summary] AI 汇总缺少 dataGroups，已按页面归类数据回填：merchant=%s date=%s groups=%d",
				user.MerchantID, factDate, len(merged))
		}
	}

	// 采集原文权威渠道结构注入（见 flow_facts_sync.go）：AI 单页归类对「流量来源」页只产出
	// 拍平且缺项严重的「渠道-指标」条目（无渠道层级、无成交指标），而采集服务已通过接口旁路
	// 捕获把权威渠道结构挂在该页 structured.flowSource 上；这里把它转为一条数据组随
	// summary_json 入库，供 flow_daily 事实文本（AI 报告）使用真实层级与全指标。
	if sourceType == "flow_daily" {
		injectFlowSourceDigest(summaryPages, structured)
	}

	// 入库：merchant_daily_data，raw_json 存多页归类原始数据，summary_json 存总体分析结果
	// analysis 字段直接存解析后的结构化对象（structured 的别名透出），避免把 AI 返回的
	// JSON 文本二次序列化造成「字符串里嵌套转义 JSON」的双重编码（旧实现曾以 cleanText
	// 字符串再经 mustJSONText 转义，导致 analysis 字段出现 \"...\" 双重转义）。
	id, err := randomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create id", 50001)
		return
	}
	id = "mdd_" + id

	now := time.Now().UTC()
	rawJSON := mustJSONText(map[string]interface{}{
		"date":       factDate,
		"sourceType": sourceType,
		"shopId":     shopID,
		"pages":      summaryPages,
		"collectedAt": now.Format("2006-01-02 15:04:05"),
	})
	summaryJSON := mustJSONText(map[string]interface{}{
		"analysis":   structured,
		"structured": structured,
		"modelUsed":  modelUsed,
		"analyzedAt": now.Format("2006-01-02 15:04:05"),
	})

	// 完整性列快照（Phase 2）：flow_daily 以页级台账口径统计期望/成功/失败页数；
	// 台账为空（历史客户端直传等场景）时按本次提交页数兜底（提交页均为成功归类页）。
	pagesTotal, pagesSuccess, pagesFailed := a.collectPageCounts(user.MerchantID, factDate)
	if pagesTotal == 0 {
		pagesTotal = len(summaryPages)
		pagesSuccess = len(summaryPages)
	}

	_, err = a.db.Exec(`INSERT INTO merchant_daily_data (id, merchant_id, shop_id, fact_date, source_type, raw_json, summary_json, source_ref, pages_total, pages_success, pages_failed, uploaded_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			raw_json = VALUES(raw_json),
			summary_json = VALUES(summary_json),
			source_ref = VALUES(source_ref),
			pages_total = VALUES(pages_total),
			pages_success = VALUES(pages_success),
			pages_failed = VALUES(pages_failed),
			uploaded_at = VALUES(uploaded_at),
			updated_at = VALUES(updated_at)`,
		id, user.MerchantID, shopID, factDate, sourceType, rawJSON, summaryJSON, "ocr_summary",
		pagesTotal, pagesSuccess, pagesFailed, now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store ocr summary: "+err.Error(), 50001)
		return
	}
	log.Printf("[ocr-summary] success: merchant=%s shop=%s date=%s sourceType=%s pages=%d merged=%d model=%s bytes=%d",
		user.MerchantID, shopID, factDate, sourceType, len(payload.Pages), len(summaryPages), modelUsed, len(rawJSON))

	// 采集入库成功后同步构建行业榜单快照（真实品牌/店铺/商品榜/子行业排名/关键词），
	// 供行业数据生成与细分行业分析作为真实数据锚点。无绑定或本批无榜单分组时内部静默跳过。
	// flow_daily 提供品牌/商品/关键词榜；overview 提供行竞分析-行业成交TOP店铺（行业
	// 竞品店铺唯一真实来源）；同 (merchant, industry, fact_date) 下按组合并，互不覆盖。
	//
	// 触发门控（Phase 2 补采）：flow_daily 当日仍存在待补采页（失败且未达重试上限）时
	// 暂不构建快照，待补采完成入库（完整提交，门控通过）后再构建，避免用残缺数据构建
	// 快照、补采完成后又重复重建。overview 为快照类附加页（不入页级台账），无补采门控
	// 语义，入库即构建。
	//
	// 采集与内容生成解耦：入库只做数据落地（含行业榜单快照），不再触发数据准备编排，
	// 行业数据 / 日报总结 / 总体分析等 AI 内容统一由用户显式发起（报表页「重新分析」、
	// 客户端「分析生成」页），避免采集完成即消耗模型额度。
	if sourceType == "flow_daily" {
		if a.hasPendingRetryPages(user.MerchantID, factDate) {
			log.Printf("[ocr-summary] 当日(%s)仍存在待补采页，暂缓行业榜单快照构建 merchant=%s", factDate, user.MerchantID)
		} else {
			a.buildIndustryRankSnapshot(user.MerchantID, shopID, factDate, sourceType, []byte(rawJSON), []byte(summaryJSON))
		}
	} else if sourceType == "overview" {
		a.buildIndustryRankSnapshot(user.MerchantID, shopID, factDate, sourceType, []byte(rawJSON), []byte(summaryJSON))
	} else if sourceType == "industry_top" {
		// 行业榜单-热销商品榜专页（采集服务结构化直采 SPU Top20）：商品榜权威来源，
		// 同 key 冲突时优先级高于 flow_daily/overview 的 AI 归类分组（见 industry_rank.go）
		a.buildIndustryRankSnapshot(user.MerchantID, shopID, factDate, sourceType, []byte(rawJSON), []byte(summaryJSON))
	}

	writeSuccess(w, ocrSummaryResponse{
		Analysis:   cleanText,
		Structured: structured,
		ModelUsed:  modelUsed,
		Stored: map[string]interface{}{
			"date":       factDate,
			"sourceType": sourceType,
			"shopId":     shopID,
			"stored":     true,
		},
	})
}

// mergeFlowDailyPages 读取既有 flow_daily 行的 raw_json.pages，与本次提交页按
// PageURL 合并（URL 相同以新页覆盖，既有独有页保留），返回合并后的完整页面集合。
// 无既有行 / 解析失败 / 存在缺 URL 的提交页（无法判定覆盖关系）时返回本次提交页
// 原样（保持旧的全量覆盖语义）。
func (a *app) mergeFlowDailyPages(merchantID, shopID, factDate string, pages []ocrSummaryPage) ([]ocrSummaryPage, error) {
	var raw []byte
	err := a.db.QueryRow(`SELECT raw_json FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND fact_date = ? AND source_type = 'flow_daily'`,
		merchantID, shopID, factDate).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return pages, nil
		}
		return pages, err
	}
	var prev struct {
		Pages []ocrSummaryPage `json:"pages"`
	}
	if err := json.Unmarshal(raw, &prev); err != nil || len(prev.Pages) == 0 {
		return pages, nil
	}
	for _, p := range pages {
		if strings.TrimSpace(p.PageURL) == "" {
			return pages, nil
		}
	}
	merged := make([]ocrSummaryPage, 0, len(prev.Pages)+len(pages))
	seen := make(map[string]bool, len(pages))
	for _, p := range pages {
		seen[strings.TrimSpace(p.PageURL)] = true
		merged = append(merged, p)
	}
	for _, p := range prev.Pages {
		u := strings.TrimSpace(p.PageURL)
		if u == "" || seen[u] {
			continue
		}
		merged = append(merged, p)
	}
	return merged, nil
}

// summaryStructuredGroups 读取汇总结果中的 dataGroups 数组（缺失/类型不符时返回 nil）。
func summaryStructuredGroups(structured map[string]interface{}) []interface{} {
	groups, _ := structured["dataGroups"].([]interface{})
	return groups
}

// mergeSummaryPageGroups 合并各页已归类 dataGroups，作为 AI 汇总结果缺失分组时的回填来源。
func mergeSummaryPageGroups(pages []ocrSummaryPage) []interface{} {
	out := make([]interface{}, 0, 16)
	for _, p := range pages {
		if p.Structured == nil {
			continue
		}
		groups, _ := p.Structured["dataGroups"].([]interface{})
		out = append(out, groups...)
	}
	return out
}

// buildOCRSummaryPrompt 拼接多页归类数据总体分析提示词。
// 仅基于客户端提交的页面归类数据做汇总与总体分析，不做任何数据编造。
// shopName 为本店铺权威名称（京麦实采同步值，可空）：用于给 AI 提供身份锚点，
// 防止把行业榜单中的同品牌竞品店铺误认为本店主体。
func buildOCRSummaryPrompt(pages []ocrSummaryPage, date string, shopName string) string {
	var sb strings.Builder
	sb.WriteString("你是京东电商店铺的数据分析专家。下面是一个商家店铺在 ")
	sb.WriteString(date)
	sb.WriteString(" 多个后台页面中采集整理归类的数据（每页数据均已由前置步骤从真实页面中提取归类，请勿编造）。")
	if shopName != "" {
		sb.WriteString("【本店铺身份】本店铺名称：《")
		sb.WriteString(shopName)
		sb.WriteString("》（京东京麦「店铺信息」页实采值，身份锚点）——页面数据中「行业榜单」「行业商家交易榜」「行业成交TOP店铺」等分组是全行业商家排名列表：仅名称与本店铺名称完全一致的条目才是本店，其余条目（包括同品牌的其他店铺）均为竞品，结构化输出时严禁把任何竞品店铺名称当作本店主体。")
	}
	sb.WriteString(`请对这些页面数据做【总体分析】，并以严格 JSON 对象输出，不要输出任何 JSON 之外的文字；尤其禁止输出思考、推理、解释或说明过程（输出思考文本会直接导致解析失败）。输出必须以 { 开头、以 } 结尾，不要使用 markdown 代码块或引号包裹。JSON 结构固定如下：
{
  "date": "数据日期",
  "summary": "店铺当日数据总体分析结论（简洁中文，2-4 句）",
  "dataGroups": [
    {
      "group": "数据分组名称（如 流量概况/交易概览/商品表现）",
      "items": [
        {
          "name": "指标名称",
          "value": "数值",
          "unit": "单位（如 元/单/个/%，无则空字符串）",
          "date": "数据日期（如 2026-08-24，未识别到则空字符串）"
        }
      ]
    }
  ],
  "insights": ["基于当日数据的经营洞察要点（每条一句，最多 5 条）"],
  "risks": ["识别到的风险或异常点（如数据为0、环比大跌、数据缺失，最多 5 条）"]
}

要求：
1. 仅基于提供的页面归类数据进行汇总与总体分析，不得编造或推算页面中不存在的指标。
2. dataGroups 为跨页面合并归类后的完整指标集合：同名指标合并为一条，按业务板块分组。
3. summary 概括当日整体经营情况；insights/risks 基于真实数据给出。
4. 若数据不足以分析，summary 说明情况，insights/risks 返回空数组。

以下是各页面采集归类数据：
`)
	for i, p := range pages {
		sb.WriteString(fmt.Sprintf("\n===== 第 %d 页 =====\n", i+1))
		if strings.TrimSpace(p.PageType) != "" {
			sb.WriteString("页面类型：")
			sb.WriteString(p.PageType)
			sb.WriteString("\n")
		}
		if strings.TrimSpace(p.PageURL) != "" {
			sb.WriteString("页面地址：")
			sb.WriteString(p.PageURL)
			sb.WriteString("\n")
		}
		if strings.TrimSpace(p.SourceType) != "" {
			sb.WriteString("来源类型：")
			sb.WriteString(p.SourceType)
			sb.WriteString("\n")
		}
		if p.Structured != nil {
			// 只取归类相关字段，避免把整页大对象全部塞入提示词
			compact := map[string]interface{}{
				"date":       p.Structured["date"],
				"pageType":   p.Structured["pageType"],
				"summary":    p.Structured["summary"],
				"dataGroups": p.Structured["dataGroups"],
				"note":       p.Structured["note"],
			}
			if b, err := json.Marshal(compact); err == nil {
				sb.WriteString("归类数据：")
				sb.WriteString(string(b))
				sb.WriteString("\n")
			}
		}
		if len(p.Texts) > 0 {
			txt := strings.Join(p.Texts, " ")
			runes := []rune(txt)
			if len(runes) > 1500 {
				txt = string(runes[:1500])
			}
			sb.WriteString("页面识别文本（补充参考）：")
			sb.WriteString(txt)
			sb.WriteString("\n")
		}
	}
	return sb.String()
}
