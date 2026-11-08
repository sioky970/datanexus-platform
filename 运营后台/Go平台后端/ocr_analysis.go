package main

// ==================== OCR 页面数据归类（客户端「OCR 采集」栏目） ====================
//
// 客户端（Windows 桌面端）对京东商家后台页面做整页截图 + OCR 识别后，
// 把识别到的文本行 JSON 上传到本端（POST /api/analysis/ocr-analyze），
// 本端拼接提示词后交给 DeepSeek 大模型（复用 ai_relay.go 中继，不另立密钥），
// 要求以结构化 JSON 返回页面内店铺数据的「整理归类」结果（指标/数值/分组，不做经营分析），
// 回传客户端，客户端采集多页后调 /api/analysis/ocr-summary 汇总总体分析并入库留存。

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// ocrAnalyzeRequest OCR 页面数据归类请求。
// texts 为 OCR 识别出的文本行（整页截图识别结果，可含表格行列拼接文本）；
// domXml 为页面 DOM 提取的精简 XML 结构文本（保留标签层级的可见文本，数值更精确）；
// imageBase64 为整页截图（纯 base64 或 data URL），提供时走视觉模型直接读取图片，texts/domXml 仅作补充参考。
type ocrAnalyzeRequest struct {
	Texts       []string `json:"texts"`       // OCR 识别的文本行（可选，视觉链路作为补充）
	DomXml      string   `json:"domXml"`      // 页面精简 XML 结构文本（可选，视觉链路作为精确数值参考）
	PageURL     string   `json:"pageUrl"`     // 采集页面地址（可选）
	SourceType  string   `json:"sourceType"`  // 来源类型（可选，如 flow-summary / overview）
	ImageBase64 string   `json:"imageBase64"` // 整页截图（纯 base64 或 data URL），提供时走视觉模型
}

// ocrVisionModelName DeepSeek 视觉模型（支持图片输入，与 v4-flash 同价，单图 ≤384 tokens）。
const ocrVisionModelName = "deepseek-v4-flash-vision-exp"
// ocrTextModelName DeepSeek 快速文本模型（DOM XML 已含页面精确数值时，逐页归类走该模型，远快于视觉模型）。
const ocrTextModelName = "deepseek-v4-flash"

// ocrAnalyzeResponse OCR 页面数据归类响应。
type ocrAnalyzeResponse struct {
	Analysis   string                 `json:"analysis"`   // AI 返回的原始归类结果（结构化 JSON 字符串）
	Structured map[string]interface{} `json:"structured"` // 解析后的结构化数据（AI 返回 JSON 时）
	ModelUsed  string                 `json:"modelUsed"`  // 实际使用的模型
}

// handleOCRAnalyze 接收 OCR 识别结果 JSON，交给 DeepSeek 整理归类为页面数据（非经营分析）。
func (a *app) handleOCRAnalyze(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload ocrAnalyzeRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	// 收集 OCR 文本（可选；文本链路必需，视觉链路作为补充参考）
	var lines []string
	for _, t := range payload.Texts {
		t = strings.TrimSpace(t)
		if t != "" {
			lines = append(lines, t)
		}
	}
	if len(lines) > 2000 {
		lines = lines[:2000]
	}
	ocrText := strings.Join(lines, "\n")
	if len(ocrText) > 8000 {
		ocrText = ocrText[:8000]
	}

	// 分支：提供 imageBase64 时走视觉模型直接分析整页截图；否则走文本链路（DOM XML / OCR 文本）。
	useVision := strings.TrimSpace(payload.ImageBase64) != ""
	hasText := len(lines) > 0
	hasDom := strings.TrimSpace(payload.DomXml) != ""
	if !useVision && !hasText && !hasDom {
		writeError(w, http.StatusBadRequest, "texts 或 domXml 为空，请先完成采集识别", 40002)
		return
	}

	var aiPayload aiExecuteInput
	if useVision {
		aiPayload = aiExecuteInput{
			Prompt:         buildOCRImageAnalyzePrompt(payload, ocrText),
			ModelPreset:    "report_standard", // 报告标准模式，适合分析任务
			BizModule:      "ocr_analysis",
			Stream:         false,
			ResponseFormat: "json_object", // 强制结构化 JSON 输出
			MaxTokens:      4096,
			// 显式关闭思考模式：避免模型先输出大段推理文本，保证直接返回纯 JSON
			DisableThinking: true,
			// 强制使用视觉模型：仅该模型支持图片输入（data URL 由中继层组装）
			ForceModelName: ocrVisionModelName,
			ImageBase64:    payload.ImageBase64,
		}
	} else {
		aiPayload = aiExecuteInput{
			Prompt:         buildOCRAnalyzePrompt(payload, ocrText),
			ModelPreset:    "report_standard", // 报告标准模式，适合分析任务
			BizModule:      "ocr_analysis",
			Stream:         false,
			ResponseFormat: "json_object", // 强制结构化 JSON 输出
			MaxTokens:      4096,
			// 显式关闭思考模式：避免模型先输出大段推理文本，保证直接返回纯 JSON
			DisableThinking: true,
			// 快速文本模型：DOM XML 已提供页面精确数值，无需 pro 慢推理模型
			ForceModelName: ocrTextModelName,
		}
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

	// AI 可能先输出思考/推理文本再输出 JSON：清洗提取 JSON 片段后再解析，
	// 保证 structured 稳定为结构化对象（而非把思考文本当结果）。
	cleanText := sanitizeAIJSON(extractJSONFromAIOutput(text))

	resp := ocrAnalyzeResponse{
		Analysis:   cleanText,
		Structured: map[string]interface{}{},
		ModelUsed:  modelUsed,
	}
	// AI 返回的应为 JSON：尽量解析为结构化对象，解析失败则原样返回文本
	var parsed interface{}
	if err := json.Unmarshal([]byte(cleanText), &parsed); err == nil {
		if obj, ok := parsed.(map[string]interface{}); ok {
			resp.Structured = obj
		} else {
			resp.Structured = map[string]interface{}{"raw": parsed}
		}
	} else {
		// 非 JSON 时也提供结构外壳，便于前端稳定渲染
		resp.Structured = map[string]interface{}{"summary": cleanText}
	}

	mode := "text"
	if useVision {
		mode = "vision"
	}
	log.Printf("[ocr-analysis] success: merchant=%s mode=%s texts=%d model=%s", user.MerchantID, mode, len(lines), modelUsed)
	writeSuccess(w, resp)
}

// buildOCRImageAnalyzePrompt 拼接整页截图（图片直传）数据归类提示词。
// 图片由视觉模型直接读取；domXml（页面精简 XML 结构文本）若提供则作为精确数值参考，
// ocrText 若提供则作为补充参考（帮助对齐指标名/日期）。
// 本提示词仅做「数据获取与整理归类」，不做经营分析（不输出洞察/风险/建议），
// 归类结果供客户端多页汇总（/api/analysis/ocr-summary）后统一入库留存。
func buildOCRImageAnalyzePrompt(payload ocrAnalyzeRequest, ocrText string) string {
	var sb strings.Builder
	sb.WriteString(`你是一名专业的京东电商店铺数据归类助手。下面这张图片是京东商家后台页面的整页截图，你的任务【仅限】把页面中的店铺数据整理归类：结合截图与随附的页面文本，读取指标、数值、日期、表格、标签等，按业务板块分组归类，并以严格 JSON 对象输出。不要输出任何 JSON 之外的文字；尤其禁止输出思考、推理、解释或说明过程（输出思考文本会直接导致解析失败）。输出必须以 { 开头、以 } 结尾，不要使用 markdown 代码块或引号包裹。不要做经营分析（不写洞察、风险、建议）。JSON 结构固定如下：
{
  "pageType": "页面类型（如 流量概况/交易概览/商品表现，未知则空字符串）",
  "date": "页面数据日期（如 2026-08-24，未识别到则空字符串）",
  "summary": "本页数据归类说明（简洁中文，1-2 句，仅说明本页包含哪些数据）",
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
  "note": "数据完整性说明（如哪些区域未识别到、哪些字段无法读取，无则空字符串）"
}

要求：
1. 仅做数据获取与整理归类，不输出经营洞察、风险或建议。
2. 只提取页面中真实出现的数据，不要编造或推算；无法识别的字段用空字符串。
3. 数据优先以「DOM XML 页面文本」中的精确值为准（页面直接取出的文本，无识别误差）；截图用于校验版式、定位分组、补漏 XML 中未覆盖的区域。两者冲突时以 XML 精确文本为准。
4. dataGroups 按页面业务板块归类；同组内每类指标仅保留一条最有价值的值；数值去掉货币符号与千分位，保留原始数值与单位。
   例外（榜单/排行类页面，必须严格遵守）：若页面为榜单/排行/排名页（如 商家榜/店铺榜/商品榜/品牌榜/热搜榜/飙升榜/搜索词榜），必须逐行完整保留榜单明细，严禁只保留页面头部汇总标签或截断榜单行——榜单每一行输出一条 item：name=榜单主体名称（商家名/店铺名/商品名/品牌名/关键词等，取页面真实文本），value=该行核心指标数值（如成交金额），unit=对应单位，date=数据日期；该行的其余指标（成交单量/访客数/关注人数/搜索点击次数/排名等）在 value 中以「主体名｜指标1: 值1｜指标2: 值2」形式或拆分为多条 item 完整保留，一行都不允许丢弃。
5. 若页面无法识别为有效经营数据，则 summary 说明情况，dataGroups 返回空数组。

`)
	if strings.TrimSpace(payload.PageURL) != "" {
		sb.WriteString("页面地址：")
		sb.WriteString(payload.PageURL)
		sb.WriteString("\n")
	}
	if strings.TrimSpace(payload.SourceType) != "" {
		sb.WriteString("页面类型：")
		sb.WriteString(payload.SourceType)
		sb.WriteString("\n")
	}
	if strings.TrimSpace(payload.DomXml) != "" {
		sb.WriteString("\nDOM XML 页面文本（页面直接提取的精确文本，已剔除导航/页脚等冗余内容，数值以此为准）：\n")
		sb.WriteString(cleanDomXML(payload.DomXml))
	}
	if strings.TrimSpace(ocrText) != "" {
		sb.WriteString("\n\n补充参考（同页 OCR 识别文本，用于对齐指标名/日期，仅作参考）：\n")
		sb.WriteString(ocrText)
	}
	return sb.String()
}

// buildOCRAnalyzePrompt 拼接 OCR 文本数据归类提示词。
func buildOCRAnalyzePrompt(payload ocrAnalyzeRequest, ocrText string) string {
	var sb strings.Builder
	sb.WriteString(`你是一名专业的京东电商店铺数据归类助手。以下文本是从京东商家后台页面（整页截图）经 OCR 识别得到的原始内容，可能包含指标、数值、日期、表格行列、标签等，顺序可能错乱或带有识别噪声。

你的任务【仅限】把页面中的店铺数据整理归类：从文本中提取指标、数值、日期，按业务板块分组归类，并以严格 JSON 对象输出。不要输出任何 JSON 之外的文字；尤其禁止输出思考、推理、解释或说明过程（输出思考文本会直接导致解析失败）。输出必须以 { 开头、以 } 结尾，不要使用 markdown 代码块或引号包裹。不要做经营分析（不写洞察、风险、建议）。JSON 结构固定如下：
{
  "pageType": "页面类型（如 流量概况/交易概览/商品表现，未知则空字符串）",
  "date": "页面数据日期（如 2026-08-24，未识别到则空字符串）",
  "summary": "本页数据归类说明（简洁中文，1-2 句，仅说明本页包含哪些数据）",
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
  "note": "数据完整性说明（如哪些区域未识别到、哪些字段无法读取，无则空字符串）"
}

要求：
1. 仅做数据获取与整理归类，不输出经营洞察、风险或建议。
2. 只提取页面中真实出现的数据，不要编造或推算；无法识别的字段用空字符串。
3. 数据优先以「DOM XML 页面文本」中的精确值为准（页面直接取出的文本，无识别误差）；OCR 识别文本用于对齐指标名/日期，仅作参考。两者冲突以 XML 精确文本为准。
4. dataGroups 按页面业务板块归类；同组内每类指标仅保留一条最有价值的值；数值去掉货币符号与千分位，保留原始数值与单位。
   例外（榜单/排行类页面，必须严格遵守）：若页面为榜单/排行/排名页（如 商家榜/店铺榜/商品榜/品牌榜/热搜榜/飙升榜/搜索词榜），必须逐行完整保留榜单明细，严禁只保留页面头部汇总标签或截断榜单行——榜单每一行输出一条 item：name=榜单主体名称（商家名/店铺名/商品名/品牌名/关键词等，取页面真实文本），value=该行核心指标数值（如成交金额），unit=对应单位，date=数据日期；该行的其余指标（成交单量/访客数/关注人数/搜索点击次数/排名等）在 value 中以「主体名｜指标1: 值1｜指标2: 值2」形式或拆分为多条 item 完整保留，一行都不允许丢弃。
5. 若页面无法识别为有效经营数据，则 summary 说明情况，dataGroups 返回空数组。

`)
	if strings.TrimSpace(payload.PageURL) != "" {
		sb.WriteString("页面地址：")
		sb.WriteString(payload.PageURL)
		sb.WriteString("\n")
	}
	if strings.TrimSpace(payload.SourceType) != "" {
		sb.WriteString("页面类型：")
		sb.WriteString(payload.SourceType)
		sb.WriteString("\n")
	}
	if strings.TrimSpace(payload.DomXml) != "" {
		sb.WriteString("\n\nDOM XML 页面文本（页面直接提取的精确文本，已剔除导航/页脚等冗余内容，数值以此为准）：\n")
		sb.WriteString(cleanDomXML(payload.DomXml))
	}
	sb.WriteString("\n\nOCR 识别内容（补充参考）：\n")
	sb.WriteString(ocrText)
	return sb.String()
}

// ==================== DOM XML 预处理（去冗余，仅保留有效数据行） ====================

// domNoiseKeywords 固定冗余噪声关键词：出现在站点导航/页脚/顶栏/占位等固定文案中，
// 与店铺数据无关。任一关键词命中即剔除整行。
var domNoiseKeywords = []string{
	"©", "京ICP", "京公网安备", "备案号",
	"关于我们", "联系我们", "帮助中心", "客服热线", "意见反馈", "投诉建议",
	"加入收藏", "设为首页", "返回顶部", "回到顶部", "下载app", "扫码登录", "扫一扫",
	"登录", "注册", "退出登录", "个人中心", "消息中心", "我的消息",
	"加载中", "请稍候", "暂无数据", "没有更多", "loading",
}

// cleanDomXML 预处理页面 DOM XML 精简文本：逐行剔除明显冗余噪声行，
// 仅保留可能与店铺数据相关的有效行（含数字 / 含汉字指标名 / 含单位等），
// 并控制行数与总长度，避免把大量导航/页脚等冗余文本与超长输入喂给大模型
// （超长还会触发 API 静默截断、丢掉尾部真实数据）。
func cleanDomXML(xml string) string {
	if xml == "" {
		return ""
	}
	var sb strings.Builder
	kept := 0
	const maxLines = 4000 // 行数上限（防极端超长页）
	for _, line := range strings.Split(xml, "\n") {
		if kept >= maxLines {
			break
		}
		t := strings.TrimSpace(line)
		if !isDataRelevantLine(t) {
			continue
		}
		sb.WriteString(t)
		sb.WriteByte('\n')
		kept++
	}
	out := sb.String()
	// 总长度上限（中文约 1 字符≈1 token）：剔除冗余后单页有效数据远小于此
	const maxRunes = 16000
	if n := len([]rune(out)); n > maxRunes {
		out = string([]rune(out)[:maxRunes])
	}
	return strings.TrimSpace(out)
}

// isDataRelevantLine 判断一行精简 XML 是否可能是有效店铺数据。
// 空行 / 纯符号行（无数字、无汉字）与固定噪声关键词行直接剔除；
// <frame>/</frame> 为同源 iframe 内容分隔标记，保留以维持页面结构。
func isDataRelevantLine(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, "<frame>") || strings.Contains(s, "</frame>") {
		return true
	}
	hasDigit := false
	hasCJK := false
	for _, c := range s {
		switch {
		case (c >= '0' && c <= '9') || (c >= '０' && c <= '９') || c == '％' || c == '%':
			hasDigit = true
		case (c >= 0x4E00 && c <= 0x9FFF) || (c >= 0xFF00 && c <= 0xFFEF):
			hasCJK = true
		}
	}
	// 无数字且无汉字：纯符号/纯英文界面文案（导航、版权、装饰）→ 冗余
	if !hasDigit && !hasCJK {
		return false
	}
	low := strings.ToLower(s)
	for _, k := range domNoiseKeywords {
		if strings.Contains(low, k) {
			return false
		}
	}
	return true
}
