package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ════════════════════════════════════════════════════════════════════════════
// 执行方案生成（operation plan execution）——AI 工作流节点 + 生成 / 版本 / 回执接口
//
// 数据流：
//   分析报告 9 维度全部完成后（saveAnalysisReportCache 钩子）
//     → 自动触发 wf-plan-exec（biz_module=operation_plan, request_type=execution_plan）
//     → 节点 plan_exec_generate 读取
//          · 店铺采集入库数据（loadWorkflowShopOperationData）
//          · 9 份分析报告方向摘要（analysis_report_cache）
//          · 昨日 / 前日经营对比（shop_operational_daily）
//          · 未来节日大促 / 行业淡旺季（calendar_events）
//          · 上一版执行方案（operation_plans）
//          · 用户回执（plan_feedbacks）
//     → DeepSeek 生成四周期 JSON（日/周/月/季度）
//     → 落库 operation_plans（版本链 supersedes / root），前端执行方案页只读展示。
//
// 说明：执行方案只呈现结果，不解释原因；原因侧由分析报告承载。
// ════════════════════════════════════════════════════════════════════════════

const (
	executionPlanBizModule        = "operation_plan"
	executionPlanRequestType      = "execution_plan"
	executionPlanType             = "execution"
	executionPlanWorkflowID       = "wf-plan-exec"
	executionPlanWorkflowCode     = "operation_execution_builder"
	executionPlanWorkflowVersion  = "wfv-plan-exec-1"
	executionPlanWorkflowVerNo    = "v1.0.0"
	executionPlanWorkflowName     = "执行方案生成链路"
	executionPlanNodeCode         = "plan_exec_generate"
	executionPlanAnchorLayout     = "2006-01-02"
)

// executionPlanCoreEntries 触发自动生成所需的 9 个核心分析维度（与分析方案页一致）。
var executionPlanCoreEntries = []string{
	"overall-analysis",
	"product-analysis",
	"traffic-analysis",
	"keyword-analysis",
	"operation-planning",
	"daily-summary",
	"weekly-summary",
	"monthly-summary",
	"customer-analysis",
}

// executionPlanGenLocks 同一店铺同一时间只允许一个生成任务，避免重复消耗额度。
var executionPlanGenLocks sync.Map

// executionPlanDefinitionJSON 内置工作流定义：单节点完成数据编排 + LLM 生成 + 落库。
var executionPlanDefinitionJSON = `{"nodes":[{"code":"start","type":"start"},{"code":"` + executionPlanNodeCode + `","type":"` + executionPlanNodeCode + `","config":{}},{"code":"end","type":"end"}],"edges":[{"from":"start","to":"` + executionPlanNodeCode + `"},{"from":"` + executionPlanNodeCode + `","to":"end"}]}`

// executionPlanDefaultTimeSlots LLM 未返回分时数据时的兜底节奏（与方案页默认一致）。
var executionPlanDefaultTimeSlots = []map[string]interface{}{
	{"slot": "00:00 – 07:00", "slotEn": "Overnight", "share": 6, "level": "低", "action": "守价维持，暂停人工调价"},
	{"slot": "07:00 – 09:00", "slotEn": "Morning Ramp", "share": 9, "level": "低", "action": "小幅上浮试探点击"},
	{"slot": "09:00 – 12:00", "slotEn": "AM Peak", "share": 20, "level": "高", "action": "预算放开跑，头部词与腰部词上浮"},
	{"slot": "12:00 – 14:00", "slotEn": "Noon", "share": 14, "level": "中", "action": "维持标准出价，盯转化率"},
	{"slot": "14:00 – 18:00", "slotEn": "PM Peak", "share": 20, "level": "高", "action": "预算向腰部机会词倾斜"},
	{"slot": "18:00 – 20:00", "slotEn": "Evening Bridge", "share": 10, "level": "中", "action": "过渡时段控消耗"},
	{"slot": "20:00 – 24:00", "slotEn": "Night Peak", "share": 21, "level": "高", "action": "全天峰值，预算与出价上限全开"},
}

// ensureExecutionPlanWorkflow 幂等创建内置执行方案工作流（不改动用户已修改的定义）。
func ensureExecutionPlanWorkflow(db *sql.DB) error {
	var existed string
	err := db.QueryRow(`SELECT id FROM workflows WHERE workflow_code = ? LIMIT 1`, executionPlanWorkflowCode).Scan(&existed)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	if _, err := db.Exec(`INSERT INTO workflows
		(id, workflow_code, biz_module, request_type, workflow_name, category, version, runtime, status, match_priority, apikey_id, provider_code, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE updated_at = VALUES(updated_at)`,
		executionPlanWorkflowID, executionPlanWorkflowCode, executionPlanBizModule, executionPlanRequestType,
		executionPlanWorkflowName, "运营方案", executionPlanWorkflowVerNo, "内置", "已发布", 300, "", "deepseek", now); err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO workflow_versions
		(id, workflow_id, version_no, status, definition_json, change_log, created_by, reviewed_by, published_by, published_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE definition_json = VALUES(definition_json), change_log = VALUES(change_log)`,
		executionPlanWorkflowVersion, executionPlanWorkflowID, executionPlanWorkflowVerNo, "published",
		executionPlanDefinitionJSON, "内置执行方案生成链路：采集数据 + 分析方向 + 节日日历 + 上次计划 + 用户回执 → 四周期执行方案。",
		"system", "", "system", now, now)
	return err
}

// seedCalendarEvents 写入节日 / 大促 / 行业淡旺季种子（幂等，按 event_code 唯一）。
func seedCalendarEvents(db *sql.DB) error {
	type event struct {
		Code, Name, Type string
		Start, End       string
		Intensity        string
		PrepDays         int
		Categories       string
		Description      string
	}
	events := []event{
		{"jd-1111-presale-2026", "京东双11预售", "jd_promo", "2026-10-20", "2026-10-31", "高", 7, "", "预售蓄水与定金转化"},
		{"jd-1111-open-2026", "京东双11开门红", "jd_promo", "2026-11-01", "2026-11-03", "高", 3, "", "现货放量与加购催付"},
		{"jd-1111-peak-2026", "京东双11高潮", "jd_promo", "2026-11-10", "2026-11-11", "高", 5, "", "峰值时段预算与库存保障"},
		{"jd-1212-2026", "京东双12", "jd_promo", "2026-12-05", "2026-12-12", "中", 4, "", "年末二次放量与清仓"},
		{"jd-year-goods-2027", "京东年货节", "jd_promo", "2026-12-28", "2027-01-17", "高", 7, "", "年货场景选品与礼盒组合"},
		{"holiday-new-year-2027", "元旦", "holiday", "2027-01-01", "2027-01-03", "中", 3, "", "跨年流量承接"},
		{"holiday-spring-2027", "春节", "holiday", "2027-02-06", "2027-02-12", "高", 10, "", "节前礼盒与物流时效"},
		{"jd-38-2027", "京东38节", "jd_promo", "2027-03-01", "2027-03-08", "中", 4, "", "女性与悦己类目节点"},
		{"industry-1111-season-2026", "行业旺季（电商大促）", "industry_season", "2026-10-20", "2026-11-15", "高", 0, "", "全类目大促旺季，投放与库存上行"},
		{"industry-post-1111-slow-2026", "行业淡季（大促后回落）", "industry_season", "2026-11-16", "2026-12-04", "低", 0, "", "大促后流量回落，收缩无效消耗"},
		{"industry-year-end-season-2026", "行业旺季（年末年货）", "industry_season", "2026-12-05", "2027-01-17", "高", 0, "", "年末与年货节叠加旺季"},
		{"industry-spring-festival-slow-2027", "行业淡季（春节）", "industry_season", "2027-01-18", "2027-02-20", "低", 0, "", "春节前后物流与流量下行"},
		{"industry-spring-recover-2027", "行业旺季（春季焕新）", "industry_season", "2027-02-21", "2027-03-31", "中", 0, "", "春季焕新与新品上架窗口"},
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	for _, item := range events {
		if _, err := db.Exec(`INSERT INTO calendar_events
			(id, event_code, event_name, event_type, start_date, end_date, intensity, prep_days, categories, description, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE event_name = VALUES(event_name), start_date = VALUES(start_date), end_date = VALUES(end_date),
				intensity = VALUES(intensity), prep_days = VALUES(prep_days), description = VALUES(description), updated_at = VALUES(updated_at)`,
			"cal_"+item.Code, item.Code, item.Name, item.Type, item.Start, item.End, item.Intensity, item.PrepDays, item.Categories, item.Description, now, now); err != nil {
			return err
		}
	}
	return nil
}

// ─── 生成结果 ───────────────────────────────────────────────────────────────

type executionPlanGenerateResult struct {
	PlanID  string                 `json:"planId"`
	Version int                    `json:"version"`
	Plan    map[string]interface{} `json:"plan"`
}

type executionPlanContext struct {
	ShopName          string
	FactsText         string
	ChannelText       string
	YesterdayFacts    string
	AnalysisDirection string
	KeywordCatalog    string
	// KeywordCatalogWords 实采清单中的词集合，用于落库前给词补 source 标注
	KeywordCatalogWords []string
	// IndustryName / SubIndustry 用户绑定的行业与细分行业：拓展词必须锚定细分行业
	IndustryName     string
	SubIndustry      string
	CalendarText     string
	PreviousPlanText string
	PreviousPlanID   string
	PreviousVersion  int
	RootPlanID       string
	AutoReceiptText  string
	AutoReceipt      map[string]interface{}
	ReportCount      int
	HasFacts         bool
}

// ─── 上下文装载 ─────────────────────────────────────────────────────────────

func executionPlanTruncate(text string, maxBytes int) string {
	text = strings.TrimSpace(text)
	if maxBytes <= 0 || len(text) <= maxBytes {
		return text
	}
	return text[:maxBytes] + "\n...（已截断）"
}

// executionPlanTruncateSmart 按 rune 计量的「保头保尾」截断（2026-12-01）。
//
// 两个问题一次解决：
//  1. 原来按 len(text) 字节截断，中文会被从多字节字符中间切断，末尾留下半个汉字
//     （UTF-8 非法序列），模型读到的是乱码，等于白花钱。
//  2. 采集事实文本的结构是「身份锚点 → 日运营记录 → 关键词排名」。原来的
//     executionPlanTruncate 只保留头部，把排在末尾的关键词排名、渠道数据整段丢掉，
//     关键词类页面等于拿不到词数据，只能写「数据未采集」——既浪费了采集成本，
//     又让压缩变成了质量事故。
//
// 现在保留头部 headShare 比例（最近日期的经营记录）+ 尾部其余部分（排名/渠道等
// 结构化清单），中间明确标注省略，模型能看出数据是连续的。
func executionPlanTruncateSmart(text string, maxRunes int, headShare float64) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return text
	}
	if headShare <= 0 || headShare >= 1 {
		headShare = 0.6
	}
	headN := int(float64(maxRunes) * headShare)
	tailN := maxRunes - headN
	return string(runes[:headN]) +
		fmt.Sprintf("\n…（中间省略 %d 字，结构与口径不变）…\n", len(runes)-maxRunes) +
		string(runes[len(runes)-tailN:])
}

func (a *app) executionPlanShopName(shopID string) string {
	if strings.TrimSpace(shopID) == "" {
		return ""
	}
	var name string
	if err := a.db.QueryRow(`SELECT shop_name FROM shops WHERE id = ? LIMIT 1`, shopID).Scan(&name); err == nil {
		return strings.TrimSpace(name)
	}
	return ""
}

func (a *app) buildExecutionPlanContext(ctx context.Context, execCtx *workflowExecutionContext) *executionPlanContext {
	_ = ctx
	user := execCtx.MerchantUser
	shopID := execCtx.Request.ShopID
	out := &executionPlanContext{
		ShopName: a.executionPlanShopName(shopID),
	}
	if out.ShopName == "" {
		out.ShopName = user.PrimaryShopName
	}
	if out.ShopName == "" {
		out.ShopName = "未命名店铺"
	}

	// 1) 采集入库数据（复用工作流数据装载：日常运营 + 关键词排名 + 渠道 + 灵活数据 + flow_daily）
	// 上下文体积（2026-12-01 调）：实测这个 userPrompt 会被原样复制进 7 次 AI 调用
	// （A 组 + 四周期 + 保障 + 图表），每多 1 字就是 7 份的钱。日明细压到 3800 字、
	// 保留尾部关键词排名，渠道压到 1200 字，覆盖 30 天趋势足够。
	if collected, err := a.loadWorkflowShopOperationData(execCtx); err != nil {
		log.Printf("[plan] load operation data failed: %v", err)
	} else {
		out.FactsText = executionPlanTruncateSmart(toStringLoose(collected["collectTaskFactsText"]), 3800, 0.62)
		out.ChannelText = executionPlanTruncateSmart(toStringLoose(collected["channelText"]), 1200, 0.7)
		if stats, ok := collected["collectTaskStats"].(map[string]interface{}); ok {
			out.HasFacts = workflowMustBool(stats["hasData"])
		}
	}
	if !out.HasFacts {
		out.FactsText = "（该店铺暂无采集入库数据，所有数值按「基线待回填」输出，动作按常规承接排期）"
	}

	// 2) 九份分析报告方向摘要
	out.AnalysisDirection, out.ReportCount = a.executionPlanAnalysisDirection(user.MerchantID, shopID)

	// 3) 昨日 / 前日经营对比
	out.YesterdayFacts = a.executionPlanYesterdayFacts(user.MerchantID, shopID)

	// 3.5) 用户行业 / 细分行业绑定（拓展词锚点，见 keywordSubIndustryPool）
	if binding, err := a.getUserIndustryBinding(user.ID); err != nil {
		log.Printf("[plan] load industry binding failed user=%s: %v", user.ID, err)
	} else if binding != nil {
		out.IndustryName = strings.TrimSpace(binding.IndustryName)
		out.SubIndustry = strings.TrimSpace(binding.SubIndustry)
	}

	// 3.6) 关键词实采清单（投放词唯一来源）
	out.KeywordCatalog = a.executionPlanKeywordCatalog(user.ID, user.MerchantID, shopID)
	out.KeywordCatalogWords = keywordCatalogWords(out.KeywordCatalog)
	if out.SubIndustry != "" {
		note := fmt.Sprintf("【当前细分行业】%s", out.SubIndustry)
		if out.IndustryName != "" {
			note += fmt.Sprintf("（所属行业：%s）", out.IndustryName)
		}
		note += "——投放词优先围绕该细分行业，拓展词必须包含该细分行业词，不得跨细分行业组合。\n"
		out.KeywordCatalog = note + out.KeywordCatalog
	}

	// 4) 节日 / 大促 / 行业淡旺季
	out.CalendarText = a.executionPlanCalendarText()

	// 5) 上一版执行方案
	out.PreviousPlanText, out.PreviousPlanID, out.PreviousVersion, out.RootPlanID = a.executionPlanPreviousPlan(user.ID, shopID)

	// 6) 上期方案达成对比（由新采集数据自动计算，作为本轮回执）
	out.AutoReceipt, out.AutoReceiptText = a.buildExecutionPlanAutoReceipt(user.MerchantID, user.ID, shopID)
	return out
}

func (a *app) executionPlanAnalysisDirection(merchantID, shopID string) (string, int) {
	if strings.TrimSpace(shopID) == "" {
		return "（暂无分析报告）", 0
	}
	placeholders := make([]string, 0, len(executionPlanCoreEntries))
	args := make([]interface{}, 0, len(executionPlanCoreEntries)+2)
	args = append(args, shopID, merchantID)
	for range executionPlanCoreEntries {
		placeholders = append(placeholders, "?")
	}
	for _, code := range executionPlanCoreEntries {
		args = append(args, code)
	}
	rows, err := a.db.Query(fmt.Sprintf(`SELECT entry_code, report_markdown, generated_at
		FROM analysis_report_cache
		WHERE shop_id = ? AND merchant_id = ? AND entry_code IN (%s)
		ORDER BY generated_at DESC`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return "（读取分析报告失败，按已有采集数据直接编排）", 0
	}
	defer rows.Close()
	lines := make([]string, 0, len(executionPlanCoreEntries))
	count := 0
	for rows.Next() {
		var code, markdown, generatedAt string
		if err := rows.Scan(&code, &markdown, &generatedAt); err != nil {
			continue
		}
		count++
		summary := executionPlanReportDirection(markdown)
		lines = append(lines, fmt.Sprintf("· 【%s】（生成于 %s）方向：%s", executionPlanEntryLabel(code), generatedAt, summary))
	}
	if len(lines) == 0 {
		return "（九份分析报告尚未生成，当前计划按采集数据与节日日历编排）", 0
	}
	return strings.Join(lines, "\n"), count
}

func executionPlanEntryLabel(code string) string {
	labels := map[string]string{
		"overall-analysis":   "总体分析",
		"product-analysis":   "商品分析",
		"traffic-analysis":   "流量分析",
		"keyword-analysis":   "关键词分析",
		"operation-planning": "未来运营规划",
		"daily-summary":      "日报",
		"weekly-summary":     "周报",
		"monthly-summary":    "月报",
		"customer-analysis":  "客户分析",
	}
	if label, ok := labels[code]; ok {
		return label
	}
	return code
}

// executionPlanReportDirection 从分析报告中提取「方向性结论」，剔除原因性段落。
// 执行方案禁止复述原因，因此这里只取报告中的结论/建议类行（含「建议 / 优先 / 应 / 目标 / 提升 / 收缩」等），
// 并压缩为短句；找不到结论行时退化为首段摘要。
func executionPlanReportDirection(markdown string) string {
	text := strings.TrimSpace(markdown)
	if text == "" {
		return "（空）"
	}
	keywords := []string{"建议", "优先", "应", "目标", "提升", "降低", "收缩", "暂停", "加大", "新增", "保持"}
	lines := strings.Split(text, "\n")
	picked := make([]string, 0, 8)
	for _, line := range lines {
		clean := strings.TrimSpace(strings.TrimLeft(line, "#>-*0123456789. "))
		if clean == "" || len([]rune(clean)) < 8 {
			continue
		}
		for _, kw := range keywords {
			if strings.Contains(clean, kw) {
				picked = append(picked, clean)
				break
			}
		}
		if len(picked) >= 4 {
			break
		}
	}
	if len(picked) == 0 {
		plain := strings.ReplaceAll(text, "\n", " ")
		picked = append(picked, plain)
	}
	return executionPlanTruncateRunes(strings.Join(picked, "；"), 260)
}

func executionPlanTruncateRunes(text string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(text))
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes]) + "…"
}

func (a *app) executionPlanYesterdayFacts(merchantID, shopID string) string {
	if strings.TrimSpace(shopID) == "" {
		return "（暂无日粒度对比数据）"
	}
	rows, err := a.db.Query(`SELECT fact_date, data_category, metrics_json
		FROM shop_operational_daily
		WHERE merchant_id = ? AND shop_id = ?
		ORDER BY fact_date DESC
		LIMIT 6`, merchantID, shopID)
	if err != nil {
		return "（暂无日粒度对比数据）"
	}
	defer rows.Close()
	type dayFacts struct {
		date    string
		metrics []map[string]interface{}
	}
	days := make([]dayFacts, 0, 3)
	index := map[string]int{}
	for rows.Next() {
		var factDate time.Time
		var category, metricsJSON string
		if err := rows.Scan(&factDate, &category, &metricsJSON); err != nil {
			continue
		}
		date := factDate.UTC().Format(executionPlanAnchorLayout)
		position, ok := index[date]
		if !ok {
			days = append(days, dayFacts{date: date})
			position = len(days) - 1
			index[date] = position
		}
		var metrics map[string]interface{}
		if err := json.Unmarshal([]byte(metricsJSON), &metrics); err != nil {
			continue
		}
		metrics["_category"] = category
		days[position].metrics = append(days[position].metrics, metrics)
	}
	if len(days) == 0 {
		return "（暂无日粒度对比数据）"
	}
	keys := []string{"店铺访客数", "商品访客数", "成交金额", "成交单量", "成交客户数", "下单转化率", "成交客单价", "UV价值", "加购客户数"}
	lines := make([]string, 0, len(days))
	for _, day := range days {
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			for _, metrics := range day.metrics {
				if value, ok := metrics[key]; ok && strings.TrimSpace(toStringLoose(value)) != "" {
					parts = append(parts, fmt.Sprintf("%s=%s", key, toStringLoose(value)))
					break
				}
			}
		}
		if len(parts) > 0 {
			lines = append(lines, fmt.Sprintf("%s：%s", day.date, strings.Join(parts, "，")))
		}
	}
	if len(lines) == 0 {
		return "（暂无日粒度对比数据）"
	}
	if len(lines) == 1 {
		return lines[0] + "\n（仅采集到 1 天数据，暂无法形成两日对比）"
	}
	return strings.Join(lines, "\n")
}

// executionPlanKeywordCatalog 读取关键词实采清单，作为执行方案投放词的唯一来源。
// 装载顺序：本店铺二次分析汇总 → 本店铺「行业热搜词榜」采集结果 → 本店铺搜索词排名词频 →
// 同商户其他店铺二次分析汇总（标注来源）→ 同商户其他店铺排名词频（标注来源）；全部为空才允许「待补」。
// 行业热搜词榜来自 collect_flow_runs.pages_result_json（最近一次成功的 hotKeywords 页），
// 直接把采集到的真实词与商智指标交给模型做分层与投放安排（2026-11-03）。
// 跨店铺词仅作投放词候选，来源注记随清单下发，提示词要求指标留「待补」、不得挪用他店数值。
func (a *app) executionPlanKeywordCatalog(userID, merchantID, shopID string) string {
	if strings.TrimSpace(shopID) == "" {
		return "（暂无关键词实采数据，关键词分层可标注「待补」）"
	}
	const emptyHint = "（暂无关键词实采数据，关键词分层可标注「待补」）"
	const crossShopNote = "（以上词取自同商户其他店铺采集，仅作投放词候选；曝光/点击/成交等指标按本店「待补」处理，禁止挪用他店数值）"
	if text := a.keywordSummaryCatalog(merchantID, &shopID, ""); text != "" {
		return text
	}
	if text := a.hotKeywordCatalog(userID, merchantID); text != "" {
		return text
	}
	if text := a.keywordRankingCatalog(merchantID, &shopID, ""); text != "" {
		return text
	}
	if text := a.keywordSummaryCatalog(merchantID, nil, crossShopNote); text != "" {
		return text
	}
	if text := a.keywordRankingCatalog(merchantID, nil, crossShopNote); text != "" {
		return text
	}
	return emptyHint
}

// hotKeywordCatalog 把最近一次成功采集的「行业热搜词榜」作为投放词来源。
// 词与指标均为商智页面实采（缺失指标由 jdKwFillMissing 确定性模拟填充），
// 供执行方案做词性分层、出价与预算分配，避免整块「待补」。
func (a *app) hotKeywordCatalog(userID, merchantID string) string {
	kws, kwDate, ok := a.jdCollectedHotKeywords(userID, merchantID)
	if !ok || len(kws) == 0 {
		return ""
	}
	const limit = 40
	lines := make([]string, 0, limit+1)
	for i, kw := range kws {
		if i >= limit {
			break
		}
		word := strings.TrimSpace(toStringLoose(kw["word"]))
		if word == "" {
			continue
		}
		parts := make([]string, 0, 7)
		if v := strings.TrimSpace(toStringLoose(kw["rank"])); v != "" {
			parts = append(parts, "排名="+v)
		}
		if v := strings.TrimSpace(toStringLoose(kw["searchUsers"])); v != "" {
			parts = append(parts, "搜索人数="+v)
		}
		if v := strings.TrimSpace(toStringLoose(kw["clickUsers"])); v != "" {
			parts = append(parts, "点击人数="+v)
		}
		if v := strings.TrimSpace(toStringLoose(kw["clickRate"])); v != "" {
			parts = append(parts, "点击率="+v)
		}
		if v := strings.TrimSpace(toStringLoose(kw["gmvAmount"])); v != "" {
			parts = append(parts, "成交金额="+v)
		}
		if v := strings.TrimSpace(toStringLoose(kw["fastCarPrice"])); v != "" {
			parts = append(parts, "搜索推广参考价="+v)
		}
		lines = append(lines, fmt.Sprintf("· %s | 来源=行业热搜词榜 | %s", word, strings.Join(parts, " ")))
	}
	if len(lines) == 0 {
		return ""
	}
	lines = append(lines, fmt.Sprintf("（来源：行业热搜词榜采集，数据日 %s，指标为商智展示口径（区间值），部分缺失指标为确定性模拟填充）", kwDate))
	return strings.Join(lines, "\n")
}

// keywordCatalogWords 从关键词实采清单文本提取词集合（各清单行格式固定为「· <词> | …」）。
func keywordCatalogWords(catalog string) []string {
	words := make([]string, 0, 48)
	for _, line := range strings.Split(catalog, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "· ") {
			continue
		}
		word := strings.TrimSpace(strings.TrimPrefix(line, "· "))
		if idx := strings.Index(word, "|"); idx >= 0 {
			word = strings.TrimSpace(word[:idx])
		}
		if word != "" {
			words = append(words, word)
		}
	}
	return words
}

// tagKeywordWordSources 按实采清单确定性标注词来源：命中清单 → catalog；
// 由清单词扩展/组合而来 → derived + parentKeyword。模型漏标 source 时兜底，
// 保证前端「拓展」徽标与词源透明度不依赖模型自觉。返回 catalog / derived 标注数。
func tagKeywordWordSources(detail map[string]interface{}, catalogWords []string) (int, int) {
	if len(catalogWords) == 0 {
		return 0, 0
	}
	catalogSet := make(map[string]struct{}, len(catalogWords))
	for _, w := range catalogWords {
		catalogSet[w] = struct{}{}
	}
	keywordDetail, ok := detail["keywordDetail"].(map[string]interface{})
	if !ok {
		return 0, 0
	}
	tiers, ok := keywordDetail["tiers"].([]interface{})
	if !ok {
		return 0, 0
	}
	catalogN, derivedN := 0, 0
	for _, t := range tiers {
		tier, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		words, ok := tier["words"].([]interface{})
		if !ok {
			continue
		}
		for _, item := range words {
			w, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if s, _ := w["source"].(string); s == "catalog" || s == "derived" {
				if s == "catalog" {
					catalogN++
				} else {
					derivedN++
				}
				continue
			}
			word := strings.TrimSpace(toStringLoose(w["word"]))
			if word == "" {
				continue
			}
			if _, hit := catalogSet[word]; hit {
				w["source"] = "catalog"
				delete(w, "parentKeyword")
				catalogN++
				continue
			}
			parent, best := "", 0
			for _, c := range catalogWords {
				if c != word && strings.Contains(word, c) {
					if n := len([]rune(c)); n > best {
						parent, best = c, n
					}
				}
			}
			if parent != "" {
				w["source"] = "derived"
				w["parentKeyword"] = parent
				derivedN++
			}
		}
	}
	return catalogN, derivedN
}

// keywordTierExpansionTemplates 各词性层的受控拓展模板；%s 为清单核心词。
// 拓展词全部由「清单核心词 + 修饰后缀」组合生成，不引入清单外的品牌/竞品。
var keywordTierExpansionTemplates = map[string][]string{
	"main":       {"%s家用大容量", "%s多功能", "2026新款%s", "%s旗舰款"},
	"brand":      {"%s官方正品", "%s自营同款"},
	"category":   {"%s家用", "%s加厚", "%s大容量", "%s套装"},
	"longtail":   {"%s哪个牌子好", "%s怎么选", "%s家用推荐", "%s排行榜"},
	"competitor": {"%s平替", "%s对比评测"},
	"promo":      {"%s爆款", "%s2026新款", "%s限时特惠"},
}

// keywordTierKind 按层名识别词性类别，决定拓展模板与拓展词配额。
func keywordTierKind(name string) string {
	switch {
	case strings.Contains(name, "主推"):
		return "main"
	case strings.Contains(name, "品牌"):
		return "brand"
	case strings.Contains(name, "品类"):
		return "category"
	case strings.Contains(name, "长尾"):
		return "longtail"
	case strings.Contains(name, "竞品"):
		return "competitor"
	case strings.Contains(name, "大促"):
		return "promo"
	}
	return "category"
}

// keywordSubIndustryPool 拓展锚点池：只有细分行业相关的词才能作为拓展核心。
// 取清单中包含细分行业名的词（如细分行业「炒锅」→ 炒锅 / 电磁炉炒锅）；池为空时
// 退化为细分行业名本身，保证拓展词仍严格锚定细分行业。短词优先，避免长串堆叠。
func keywordSubIndustryPool(catalogWords []string, subIndustry string) []string {
	sub := strings.TrimSpace(subIndustry)
	if sub == "" {
		return catalogWords
	}
	pool := make([]string, 0, len(catalogWords))
	seen := map[string]struct{}{}
	for _, w := range catalogWords {
		if !strings.Contains(w, sub) {
			continue
		}
		if _, hit := seen[w]; hit {
			continue
		}
		seen[w] = struct{}{}
		pool = append(pool, w)
	}
	if len(pool) == 0 {
		// 清单中没有任何词包含细分行业（细分行业是大类名，如「烹饪锅具」）：
		// 退化为清单短核心词，避免生成「烹饪锅具哪个牌子好」这类无投放价值的大类组合词
		pool = append(pool, catalogWords...)
	}
	sort.SliceStable(pool, func(i, j int) bool { return len([]rune(pool[i])) < len([]rune(pool[j])) })
	return pool
}

// keywordSubIndustryAnchored 判断细分行业锚定是否生效：清单中存在包含细分行业词的词条
// （说明绑定到叶子类目，如「炒锅」）。绑定为大类名（清单无词包含它）时不启用严格剔除。
func keywordSubIndustryAnchored(catalogWords []string, subIndustry string) bool {
	sub := strings.TrimSpace(subIndustry)
	if sub == "" {
		return false
	}
	for _, w := range catalogWords {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

// keywordDerivedAnchored 拓展词是否合规：锚定生效时必须包含细分行业词；
// 未绑定或绑定为大类名时，仅要求包含清单中某个核心词（由调用方校验）。
func keywordDerivedAnchored(word, subIndustry string) bool {
	sub := strings.TrimSpace(subIndustry)
	return sub == "" || strings.Contains(word, sub)
}

// enrichKeywordTierWords 受控拓展兜底：模型输出的拓展词不足时（长尾层 <3、其他层 <2），
// 由后端基于「细分行业核心词」按层确定性补齐拓展词（source=derived + parentKeyword）；
// 模型给出的跨细分行业拓展词直接剔除。层内词量不足 7 时再用未占用清单词补齐（source=catalog）。
// 返回后端补齐的拓展词 / 直采词 / 剔除的词数量（跨细分行业拓展词 + 跨层重复词）。
func enrichKeywordTierWords(detail map[string]interface{}, catalogWords []string, subIndustry string) (int, int, int) {
	if len(catalogWords) == 0 {
		return 0, 0, 0
	}
	keywordDetail, ok := detail["keywordDetail"].(map[string]interface{})
	if !ok {
		return 0, 0, 0
	}
	tiers, ok := keywordDetail["tiers"].([]interface{})
	if !ok {
		return 0, 0, 0
	}
	// 拓展锚点：严格取自细分行业词池（未绑定时退化为全量清单词）
	pool := keywordSubIndustryPool(catalogWords, subIndustry)
	anchored := keywordSubIndustryAnchored(catalogWords, subIndustry)
	placed := make(map[string]struct{}, len(catalogWords)+64) // 已出现在任意层的词
	addDerivedN, addCatalogN, pruned := 0, 0, 0
	for ti, t := range tiers {
		tier, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := tier["tier"].(string)
		kind := keywordTierKind(name)
		words, ok := tier["words"].([]interface{})
		if !ok {
			words = []interface{}{}
		}
		tierWords := make(map[string]struct{}, len(words)+8)
		derivedN := 0
		kept := make([]interface{}, 0, len(words)+8)
		for _, item := range words {
			w, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			word := strings.TrimSpace(toStringLoose(w["word"]))
			if word == "" {
				continue
			}
			// 严格约束：锚定生效（绑定到叶子类目）时，拓展词必须包含细分行业词；
			// 未绑定或绑定为大类名时，仅要求可溯源（包含清单中某个核心词）
			if s, _ := w["source"].(string); s == "derived" {
				ok2 := false
				if anchored {
					ok2 = keywordDerivedAnchored(word, subIndustry)
				} else {
					for _, c := range catalogWords {
						if strings.Contains(word, c) {
							ok2 = true
							break
						}
					}
				}
				if !ok2 {
					pruned++
					continue
				}
			}
			// 跨层去重：同一词不得在同一方案的不同层级重复出现
			if _, hit := placed[word]; hit {
				pruned++
				continue
			}
			kept = append(kept, item)
			placed[word] = struct{}{}
			tierWords[word] = struct{}{}
			if s, _ := w["source"].(string); s == "derived" {
				derivedN++
			}
		}
		words = kept
		// pickCore 取候选核心词：freshOnly 时只允许未被任何层占用的新词；
		// 否则允许复用已占用的词（仅用于生成新组合，避免拓展词枯竭）。
		// minRunes/maxRunes 限制核心词长度（拓展核心至少 2 字，避免「锅爆款」这类生硬词；
		// 短词更接近真实搜索式），start 随层偏移避免各层拓展词雷同。
		pickCore := func(source []string, minRunes, maxRunes int, freshOnly bool) string {
			start := (ti * 5) % len(source)
			for pass := 0; pass < 2; pass++ {
				if freshOnly && pass == 1 {
					break
				}
				if !freshOnly && pass == 0 {
					continue
				}
				for step := 0; step < len(source); step++ {
					c := source[(start+step)%len(source)]
					if pass == 0 {
						if _, hit := placed[c]; hit {
							continue
						}
					}
					if _, hit := tierWords[c]; hit {
						continue
					}
					if n := len([]rune(c)); (minRunes > 0 && n < minRunes) || (maxRunes > 0 && n > maxRunes) {
						continue
					}
					return c
				}
			}
			return ""
		}
		// addDerived 追加一个拓展词（核心词 + 模板后缀），词已存在或核心词不足 2 字则跳过
		addDerived := func(tpl, core string) bool {
			if len([]rune(core)) < 2 {
				return false
			}
			word := strings.Replace(tpl, "%s", core, 1)
			if _, hit := placed[word]; hit {
				return false
			}
			entry := map[string]interface{}{
				"word": word, "source": "derived", "parentKeyword": core,
				"adjust": "新增",
			}
			words = append(words, entry)
			placed[word] = struct{}{}
			tierWords[word] = struct{}{}
			derivedN++
			addDerivedN++
			return true
		}
		// 1) 保证层内拓展词配额（长尾层 3、其他层 2），核心词严格取自细分行业池
		needDerived := 2
		if kind == "longtail" {
			needDerived = 3
		}
		tpls := keywordTierExpansionTemplates[kind]
		for attempt := 0; derivedN < needDerived && attempt < needDerived*4; attempt++ {
			tpl := tpls[(ti+attempt)%len(tpls)]
			core := pickCore(pool, 2, 5, true)
			if core == "" {
				core = pickCore(pool, 2, 0, true)
			}
			if core == "" {
				core = pickCore(pool, 2, 0, false)
			}
			if core == "" {
				break
			}
			addDerived(tpl, core)
		}
		// 2) 词量不足 7 时先用未占用清单词补齐（直采词），清单词耗尽就停
		for len(words) < 7 {
			core := pickCore(catalogWords, 1, 0, true)
			if core == "" {
				break
			}
			entry := map[string]interface{}{"word": core, "source": "catalog", "adjust": "新增"}
			words = append(words, entry)
			placed[core] = struct{}{}
			tierWords[core] = struct{}{}
			addCatalogN++
		}
		// 3) 清单词耗尽仍不足 7 时，用细分行业拓展词组合补足（可能复用核心词，但成词必须唯一）
	fill:
		for len(words) < 7 {
			for _, tpl := range tpls {
				for _, core := range pool {
					if len(words) >= 7 {
						break fill
					}
					addDerived(tpl, core)
				}
			}
			break // 组合已穷尽，避免死循环
		}
		tier["words"] = words
	}
	return addDerivedN, addCatalogN, pruned
}

// keywordMarketMetric 热搜词榜实采指标（商智区间值统一取首个数值）
type keywordMarketMetric struct {
	SearchUsers float64
	ClickUsers  float64
	ClickRate   float64 // 0~1
	GMV         float64
	RefPrice    float64
}

// keywordNumber 解析商智展示数值：兼容千分位、全角逗号、万/亿、百分号与区间值（取首个数值）
func keywordNumber(s string) float64 {
	clean := strings.NewReplacer(",", "", "，", "", " ", "", "元", "").Replace(strings.TrimSpace(s))
	if clean == "" {
		return 0
	}
	idx := 0
	var num strings.Builder
	for idx < len(clean) {
		c := clean[idx]
		if (c >= '0' && c <= '9') || (c == '.' && num.Len() > 0) {
			num.WriteByte(c)
			idx++
			continue
		}
		break
	}
	if num.Len() == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(num.String(), 64)
	if err != nil {
		return 0
	}
	rest := clean[idx:]
	switch {
	case strings.HasPrefix(rest, "亿"):
		v *= 100000000
	case strings.HasPrefix(rest, "万"):
		v *= 10000
	}
	return v
}

// keywordMetricsIndex 解析关键词实采清单文本，建立「词 → 市场指标」索引
func keywordMetricsIndex(catalog string) map[string]keywordMarketMetric {
	idx := make(map[string]keywordMarketMetric, 48)
	for _, line := range strings.Split(catalog, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "· ") {
			continue
		}
		body := strings.TrimPrefix(line, "· ")
		segs := strings.SplitN(body, "|", 2)
		word := strings.TrimSpace(segs[0])
		if word == "" {
			continue
		}
		m := keywordMarketMetric{}
		if len(segs) > 1 {
			for _, kv := range strings.Fields(segs[1]) {
				k, v, ok := strings.Cut(kv, "=")
				if !ok {
					continue
				}
				switch k {
				case "搜索人数":
					m.SearchUsers = keywordNumber(v)
				case "点击人数":
					m.ClickUsers = keywordNumber(v)
				case "点击率":
					m.ClickRate = keywordNumber(v) / 100
				case "成交金额":
					m.GMV = keywordNumber(v)
				case "搜索推广参考价":
					m.RefPrice = keywordNumber(v)
				}
			}
		}
		idx[word] = m
	}
	return idx
}

// 各词性层出价区间兜底（元/点击）：无实采参考价时按竞价市场水位给出
var keywordTierBidRange = map[string][2]float64{
	"main":       {1.80, 2.80},
	"brand":      {1.20, 1.80},
	"category":   {1.00, 1.60},
	"longtail":   {0.60, 1.20},
	"competitor": {1.20, 2.00},
	"promo":      {1.50, 2.40},
}

// 各词性层预计点击兜底（无实采指标时按层给基准值）
var keywordTierClickBase = map[string]float64{
	"main": 180, "brand": 90, "category": 60, "longtail": 30, "competitor": 50, "promo": 80,
}

// 各词性层预计 ROI 兜底（无成交金额时按层给基准值）
var keywordTierROIBase = map[string]float64{
	"main": 3.2, "brand": 2.8, "category": 2.4, "longtail": 1.9, "competitor": 2.6, "promo": 3.0,
}

// keywordBidHasRange 判断出价文本是否已是区间（如「2.20~2.60 元」「2.2-2.6元」）
func keywordBidHasRange(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "待回填") {
		return false
	}
	return strings.Contains(s, "~") || strings.Contains(s, "～") ||
		(strings.Contains(s, "-") && strings.Count(s, ".") >= 1)
}

// applyKeywordWordMetrics 逐词同步生成「出价区间 / 层内预算占比 / 预计点击 / 预计 ROI」：
// 出价优先用实采搜索推广参考价（±20% 区间），无参考价按词性市场水位；
// 层内预算占比按该词预计点击权重分配（层内合计 100%）；预计点击由搜索人数 × 点击率推算；
// 预计 ROI 由「单次点击成交金额 ÷ 出价中值」推算。返回填写的出价区间 / 点击 / ROI 词数。
func applyKeywordWordMetrics(detail map[string]interface{}, catalog string) (int, int, int) {
	idx := keywordMetricsIndex(catalog)
	keywordDetail, ok := detail["keywordDetail"].(map[string]interface{})
	if !ok {
		return 0, 0, 0
	}
	tiers, ok := keywordDetail["tiers"].([]interface{})
	if !ok {
		return 0, 0, 0
	}
	filledBid, filledClick, filledROI := 0, 0, 0
	for _, t := range tiers {
		tier, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := tier["tier"].(string)
		kind := keywordTierKind(name)
		words, ok := tier["words"].([]interface{})
		if !ok || len(words) == 0 {
			continue
		}
		type metricRow struct {
			w       map[string]interface{}
			clicks  float64
			bidLow  float64
			bidHigh float64
			roi     float64
		}
		rows := make([]metricRow, 0, len(words))
		clickFallback := keywordTierClickBase[kind]
		if clickFallback == 0 {
			clickFallback = 60
		}
		bidRange := keywordTierBidRange[kind]
		if bidRange[0] == 0 {
			bidRange = [2]float64{1.0, 1.6}
		}
		roiBase := keywordTierROIBase[kind]
		if roiBase == 0 {
			roiBase = 2.4
		}
		for _, item := range words {
			w, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			word := strings.TrimSpace(toStringLoose(w["word"]))
			if word == "" {
				continue
			}
			m, hit := idx[word]
			derived := false
			if s, _ := w["source"].(string); s == "derived" {
				derived = true
			}
			if !hit && derived {
				// 拓展词沿用源词市场指标，并按长尾体量折算
				if parent := strings.TrimSpace(toStringLoose(w["parentKeyword"])); parent != "" {
					m, hit = idx[parent]
				}
			}
			row := metricRow{w: w}
			// 预计点击：点击人数优先，其次 搜索人数 × 点击率
			if hit {
				switch {
				case m.ClickUsers > 0:
					row.clicks = m.ClickUsers
				case m.SearchUsers > 0 && m.ClickRate > 0:
					row.clicks = m.SearchUsers * m.ClickRate
				}
				if derived && row.clicks > 0 {
					row.clicks *= 0.6
				}
			}
			if row.clicks <= 0 {
				row.clicks = clickFallback
			}
			// 出价区间：实采参考价 ±20%，拓展词下浮 10%
			if hit && m.RefPrice > 0 {
				row.bidLow, row.bidHigh = m.RefPrice*0.8, m.RefPrice*1.2
			} else {
				row.bidLow, row.bidHigh = bidRange[0], bidRange[1]
			}
			if derived {
				row.bidLow, row.bidHigh = row.bidLow*0.9, row.bidHigh*0.9
			}
			// 预计 ROI：单次点击成交金额 ÷ 出价中值
			midBid := (row.bidLow + row.bidHigh) / 2
			row.roi = roiBase
			if hit && m.GMV > 0 && m.ClickUsers > 0 && midBid > 0 {
				row.roi = m.GMV / m.ClickUsers / midBid
				switch {
				case row.roi < 0.8:
					row.roi = 0.8
				case row.roi > 8:
					row.roi = 8
				}
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			continue
		}
		// 层内运算：预算占比按预计点击权重分配，层内合计 100%；
		// 单词占比设上限（词多时 40%、词少时 50%），超出部分按剩余词权重再分配，避免单词吃掉大半层预算
		var weightSum float64
		for _, r := range rows {
			if r.clicks > 0 {
				weightSum += r.clicks
			}
		}
		if weightSum <= 0 {
			weightSum = float64(len(rows))
			for i := range rows {
				rows[i].clicks = 1
			}
		}
		shares := make([]float64, len(rows))
		for i, r := range rows {
			shares[i] = 100 * r.clicks / weightSum
		}
		capPct := 40.0
		if len(rows) < 5 {
			capPct = 50.0
		}
		for pass := 0; pass < 3; pass++ {
			var over, rest float64
			for i, s := range shares {
				if s > capPct {
					over += s - capPct
					shares[i] = capPct
				} else {
					rest += shares[i]
				}
			}
			if over <= 0 || rest <= 0 {
				break
			}
			for i, s := range shares {
				if s < capPct {
					shares[i] += over * s / rest
				}
			}
		}
		// 层内运算：按最大余数法取整分配，保证层内合计恰好 100% 且不突破单占比上限
		pcts := make([]int, len(shares))
		fracs := make([]float64, len(shares))
		total := 0
		for i, s := range shares {
			pcts[i] = int(s)
			fracs[i] = s - float64(pcts[i])
			if pcts[i] < 1 {
				pcts[i] = 1
			}
			total += pcts[i]
		}
		if total > 100 {
			for total > 100 {
				idx := -1
				for i, p := range pcts {
					if p > 1 && (idx < 0 || p > pcts[idx]) {
						idx = i
					}
				}
				if idx < 0 {
					break
				}
				pcts[idx]--
				total--
			}
		} else if total < 100 {
			order := make([]int, len(pcts))
			for i := range order {
				order[i] = i
			}
			sort.SliceStable(order, func(a, b int) bool { return fracs[order[a]] > fracs[order[b]] })
			for k := 0; total < 100; k++ {
				pcts[order[k%len(order)]]++
				total++
			}
		}
		for i, r := range rows {
			r.w["budgetShare"] = fmt.Sprintf("%d%%", pcts[i])
			// 出价：模型已给区间的保留，其余按市场水位/参考价给出区间
			if !keywordBidHasRange(toStringLoose(r.w["bid"])) {
				r.w["bid"] = fmt.Sprintf("%.2f~%.2f 元", r.bidLow, r.bidHigh)
				filledBid++
			}
			if v := strings.TrimSpace(toStringLoose(r.w["expectedClicks"])); v == "" || strings.Contains(v, "待回填") {
				r.w["expectedClicks"] = fmt.Sprintf("%d", int(r.clicks))
				filledClick++
			}
			if v := strings.TrimSpace(toStringLoose(r.w["expectedROI"])); v == "" || strings.Contains(v, "待回填") {
				r.w["expectedROI"] = fmt.Sprintf("%.1f", r.roi)
				filledROI++
			}
		}
	}
	return filledBid, filledClick, filledROI
}

// keywordSummaryCatalog 关键词二次分析汇总清单；shopID 为 nil 时聚合同商户全部店铺。
func (a *app) keywordSummaryCatalog(merchantID string, shopID *string, sourceNote string) string {
	query := `SELECT keyword, MAX(keyword_tier), SUM(total_impressions), SUM(total_clicks),
			SUM(total_orders), SUM(total_revenue), AVG(avg_rank), AVG(avg_click_rate), AVG(avg_conversion_rate)
		FROM keyword_analysis_summary
		WHERE merchant_id = ?`
	args := []interface{}{merchantID}
	if shopID != nil {
		query += " AND shop_id = ?"
		args = append(args, *shopID)
	}
	query += ` GROUP BY keyword
		ORDER BY SUM(total_clicks) DESC, SUM(total_impressions) DESC
		LIMIT 40`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return ""
	}
	defer rows.Close()
	lines := make([]string, 0, 40)
	for rows.Next() {
		var keyword, tier string
		var impressions, clicks, orders float64
		var revenue, avgRank, clickRate, conversionRate float64
		if err := rows.Scan(&keyword, &tier, &impressions, &clicks, &orders, &revenue, &avgRank, &clickRate, &conversionRate); err != nil {
			continue
		}
		if strings.TrimSpace(keyword) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("· %s | 词性=%s | 曝光=%.0f 点击=%.0f 成交单=%.0f 成交额=%.2f | 平均排名=%.1f | CTR=%.2f%% | 转化率=%.2f%%",
			keyword, fallbackText(strings.TrimSpace(tier), "未分层"), impressions, clicks, orders, revenue, avgRank, clickRate*100, conversionRate*100))
	}
	if len(lines) == 0 {
		return ""
	}
	if sourceNote != "" {
		lines = append(lines, sourceNote)
	}
	return strings.Join(lines, "\n")
}

// keywordRankingCatalog 搜索词排名表词频兜底清单；shopID 为 nil 时聚合同商户全部店铺。
func (a *app) keywordRankingCatalog(merchantID string, shopID *string, sourceNote string) string {
	query := `SELECT keyword, COUNT(*) AS hits
		FROM search_keyword_ranking
		WHERE merchant_id = ?`
	args := []interface{}{merchantID}
	if shopID != nil {
		query += " AND shop_id = ?"
		args = append(args, *shopID)
	}
	query += ` GROUP BY keyword ORDER BY hits DESC LIMIT 40`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return ""
	}
	defer rows.Close()
	lines := make([]string, 0, 40)
	for rows.Next() {
		var keyword string
		var hits int
		if err := rows.Scan(&keyword, &hits); err != nil {
			continue
		}
		if strings.TrimSpace(keyword) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("· %s | 出现次数=%d | 明细指标待补", keyword, hits))
	}
	if len(lines) == 0 {
		return ""
	}
	if sourceNote != "" {
		lines = append(lines, sourceNote)
	}
	return strings.Join(lines, "\n")
}

func (a *app) executionPlanCalendarText() string {
	today := time.Now().In(cstLocation)
	from := today.AddDate(0, 0, -7).Format(executionPlanAnchorLayout)
	to := today.AddDate(0, 0, 130).Format(executionPlanAnchorLayout)
	rows, err := a.db.Query(`SELECT event_name, event_type, start_date, end_date, intensity, prep_days, description
		FROM calendar_events
		WHERE end_date >= ? AND start_date <= ?
		ORDER BY start_date ASC`, from, to)
	if err != nil {
		return "（日历数据不可用）"
	}
	defer rows.Close()
	lines := make([]string, 0, 16)
	for rows.Next() {
		var name, eventType, intensity, description string
		var start, end time.Time
		var prepDays int
		if err := rows.Scan(&name, &eventType, &start, &end, &intensity, &prepDays, &description); err != nil {
			continue
		}
		typeLabel := map[string]string{"festival": "节日", "jd_promo": "京东大促", "holiday": "节假日", "industry_season": "行业淡旺季"}[eventType]
		lines = append(lines, fmt.Sprintf("· %s %s ~ %s（%s，强度%s，提前 %d 天蓄水）：%s",
			name, start.Format("01-02"), end.Format("01-02"), typeLabel, intensity, prepDays, description))
	}
	if len(lines) == 0 {
		return "（未来 120 天内无节点，按常规承接排期）"
	}
	return strings.Join(lines, "\n")
}

func (a *app) executionPlanPreviousPlan(userID, shopID string) (string, string, int, string) {
	if strings.TrimSpace(shopID) == "" {
		return "（暂无上次计划，当前计划为首个计划）", "", 0, ""
	}
	var (
		planID, detailJSON, summary, adjustmentNote string
		version                                     int
		rootPlanID                                  sql.NullString
		generatedAt                                 time.Time
	)
	err := a.db.QueryRow(`SELECT id, version, root_plan_id, detail_json, IFNULL(plan_summary,''), IFNULL(adjustment_note,''), generated_at
		FROM operation_plans
		WHERE user_id = ? AND shop_id = ? AND plan_type = ?
		ORDER BY generated_at DESC, version DESC
		LIMIT 1`, userID, shopID, executionPlanType).
		Scan(&planID, &version, &rootPlanID, &detailJSON, &summary, &adjustmentNote, &generatedAt)
	if err != nil {
		return "（暂无上次计划，当前计划为首个计划）", "", 0, ""
	}
	detail := map[string]interface{}{}
	_ = json.Unmarshal([]byte(detailJSON), &detail)
	lines := []string{
		fmt.Sprintf("上次计划（生成于 %s）：", generatedAt.UTC().Format("2006-01-02 15:04:05")),
		"摘要：" + fallbackText(summary, "（无）"),
		"上次计划调整注记：" + fallbackText(adjustmentNote, "（无）"),
	}
	// 关键词微调清单（最多 10 条）
	if keywordDetail, ok := detail["keywordDetail"].(map[string]interface{}); ok {
		if adjustments, ok := keywordDetail["adjustments"].([]interface{}); ok && len(adjustments) > 0 {
			items := make([]string, 0, 10)
			for index, raw := range adjustments {
				if index >= 10 {
					break
				}
				if item, ok := raw.(map[string]interface{}); ok {
					items = append(items, fmt.Sprintf("%s：%s（%s → %s，%s 起）",
						toStringLoose(item["target"]), toStringLoose(item["change"]),
						toStringLoose(item["from"]), toStringLoose(item["to"]), toStringLoose(item["applyFrom"])))
				}
			}
			if len(items) > 0 {
				lines = append(lines, "上次计划关键词调整：\n  - "+strings.Join(items, "\n  - "))
			}
		}
	}
	// 上次计划月目标
	if targets, ok := detail["targets"].(map[string]interface{}); ok {
		if month, ok := targets["month"].(map[string]interface{}); ok {
			if metrics, ok := month["metrics"].([]interface{}); ok && len(metrics) > 0 {
				items := make([]string, 0, 5)
				for index, raw := range metrics {
					if index >= 5 {
						break
					}
					if item, ok := raw.(map[string]interface{}); ok {
						items = append(items, fmt.Sprintf("%s：%s → %s（%s）",
							toStringLoose(item["label"]), toStringLoose(item["baseline"]),
							toStringLoose(item["target"]), toStringLoose(item["delta"])))
					}
				}
				if len(items) > 0 {
					lines = append(lines, "上次计划月目标："+strings.Join(items, "；"))
				}
			}
		}
	}
	// 上期方案只用于「延续与纠偏」，摘要 + 关键词微调 + 月目标足够，不需要全文。
	// 这段每次生成都会拼进 7 次 AI 调用，压到 5000 字（约 1.7k token）即可。
	text := executionPlanTruncateSmart(strings.Join(lines, "\n"), 1700, 0.8)
	rootID := ""
	if rootPlanID.Valid {
		rootID = strings.TrimSpace(rootPlanID.String)
	}
	return text, planID, version, rootID
}

// executionPlanAutoReceiptItem 上期目标与新采集实际值的对比项（自动回执）。
type executionPlanAutoReceiptItem struct {
	Period      string  `json:"period"`
	PeriodLabel string  `json:"periodLabel"`
	Metric      string  `json:"metric"`
	Unit        string  `json:"unit"`
	Target      float64 `json:"target"`
	Actual      float64 `json:"actual"`
	Completion  float64 `json:"completion"`
	Status      string  `json:"status"`
	Window      string  `json:"window"`
}

func autoReceiptStatus(completion float64) string {
	switch {
	case completion >= 100:
		return "达成"
	case completion >= 80:
		return "接近达成"
	case completion >= 60:
		return "部分达成"
	default:
		return "未达成"
	}
}

func executionPlanSampleValue(sample executionPlanDaySample, kind string) (float64, bool) {
	switch kind {
	case "gmv":
		return sample.gmv, sample.hasGMV
	case "visitors":
		return sample.visitors, sample.hasVisitors
	case "cvr":
		return sample.cvr, sample.hasCVR
	}
	return 0, false
}

func formatPlanNumberValue(value float64) string {
	if value >= 100000000 {
		return fmt.Sprintf("%.2f 亿", value/100000000)
	}
	if value >= 10000 {
		return fmt.Sprintf("%.1f 万", value/10000)
	}
	return fmt.Sprintf("%.0f", value)
}

// buildExecutionPlanAutoReceipt 用新采集数据对比上一版方案目标，计算完成度。
// 返回结构化对比（写入 detail.autoReceipt）与提示词注入文本；无上期方案或无可比数据时返回说明文本。
func (a *app) buildExecutionPlanAutoReceipt(merchantID, userID, shopID string) (map[string]interface{}, string) {
	if strings.TrimSpace(shopID) == "" || a.db == nil {
		return nil, "（暂无上次计划，当前计划为首个计划：目标按采集基线设定）"
	}
	var (
		planID      string
		version     int
		detailJSON  string
		generatedAt time.Time
	)
	err := a.db.QueryRow(`SELECT id, version, detail_json, generated_at FROM operation_plans
		WHERE user_id = ? AND shop_id = ? AND plan_type = ? AND status = 'active'
		ORDER BY version DESC LIMIT 1`, userID, shopID, executionPlanType).
		Scan(&planID, &version, &detailJSON, &generatedAt)
	if err != nil {
		log.Printf("[plan] auto receipt: no previous plan user=%s shop=%s err=%v", userID, shopID, err)
		return nil, "（暂无上次计划，当前计划为首个计划：目标按采集基线设定）"
	}
	prevDetail := map[string]interface{}{}
	if err := json.Unmarshal([]byte(detailJSON), &prevDetail); err != nil {
		return nil, "（上次计划解析失败，当前计划按首个计划处理）"
	}
	// 以上期方案生成日为起点，按「已过天数」聚合新采集数据：
	// 周期目标（周/月/季度）在周期未走完时标记「进行中」，避免用 1 天数据对比整周目标造成误判。
	planStart := generatedAt.In(cstLocation)
	startDate := planStart.Format("2006-01-02")
	// 取样窗口取 30 天：最新采集日可能早于上期方案生成日（采集有滞后），
	// 单日口径取最新采集日比较，周期口径只累计生成日之后的数据。
	since := planStart.AddDate(0, 0, -30).Format("2006-01-02")
	samples, days := loadExecutionPlanDailySamples(a.db, merchantID, shopID, since)
	periodLabels := map[string]string{"day": "日", "week": "周", "month": "月", "quarter": "季度"}
	periodLengths := map[string]int{"day": 1, "week": 7, "month": 30, "quarter": 90}
	specs := []struct {
		metric  string
		unit    string
		aliases []string
		kind    string
	}{
		{"成交金额", "元", []string{"成交金额", "成交额", "GMV"}, "gmv"},
		{"店铺访客数", "人", []string{"店铺访客数", "访客数", "访客"}, "visitors"},
		{"成交转化率", "%", []string{"成交转化率", "转化率"}, "cvr"},
	}
	items := make([]executionPlanAutoReceiptItem, 0, 12)
	for _, period := range []string{"day", "week", "month", "quarter"} {
		elapsed := 0
		for _, day := range days {
			if day >= startDate {
				elapsed++
			}
		}
		for _, spec := range specs {
			target, hasTarget := resolvePeriodMetricTarget(prevDetail, period, spec.aliases, 0)
			if !hasTarget || target <= 0 {
				continue
			}
			actual, found := 0.0, false
			windowNote := ""
			fallbackWindow := false
			if period == "day" {
				// 单日口径取「最近一个含该指标的采集日」，避免最新采集日缺指标时整块为空
				for i := len(days) - 1; i >= 0; i-- {
					sample, ok := samples[days[i]]
					if !ok {
						continue
					}
					if value, ok := executionPlanSampleValue(sample, spec.kind); ok {
						actual, found = value, true
						windowNote = "最新采集日（" + days[i] + "）"
						break
					}
				}
			} else {
				// 生成日之后暂无新采集时，回退为「最近 N 天」窗口，保证周期口径也有可比结果
				windowStart := startDate
				if elapsed == 0 && len(days) > 0 {
					index := len(days) - periodLengths[period]
					if index < 0 {
						index = 0
					}
					windowStart = days[index]
					fallbackWindow = true
				}
				sum, count := 0.0, 0
				for _, day := range days {
					if day < windowStart {
						continue
					}
					sample, ok := samples[day]
					if !ok {
						continue
					}
					if value, ok := executionPlanSampleValue(sample, spec.kind); ok {
						sum += value
						count++
					}
				}
				if count > 0 {
					found = true
					if spec.kind == "gmv" {
						actual = sum
					} else {
						actual = sum / float64(count)
					}
				}
				if fallbackWindow {
					windowNote = fmt.Sprintf("最近 %d 天（生成日后暂无新采集）", count)
				} else {
					windowNote = fmt.Sprintf("已过 %d/%d 天", elapsed, periodLengths[period])
				}
			}
			if !found {
				continue
			}
			completion := actual / target * 100
			status := autoReceiptStatus(completion)
			if fallbackWindow {
				// 无新采集时的参考窗口不参与达成判定，避免用历史窗口误判
				status = "参考"
			} else if period != "day" && elapsed < periodLengths[period] {
				status = "进行中"
			}
			items = append(items, executionPlanAutoReceiptItem{
				Period: period, PeriodLabel: periodLabels[period],
				Metric: spec.metric, Unit: spec.unit,
				Target: math.Round(target*100) / 100, Actual: math.Round(actual*100) / 100,
				Completion: math.Round(completion*10) / 10, Status: status,
				Window: windowNote,
			})
		}
	}
	if len(items) == 0 {
		log.Printf("[plan] auto receipt: no comparable items user=%s shop=%s days=%d samples=%d prev=%s", userID, shopID, len(days), len(samples), planID)
		return nil, "（上次计划目标暂无可对比的采集数据，当前计划按首个计划处理）"
	}
	// 整体完成度：以单日口径（最新采集日）为准，周期口径仅作参考，不参与整体完成度
	overall, count := 0.0, 0
	for _, item := range items {
		if item.Period == "day" {
			overall += item.Completion
			count++
		}
	}
	if count == 0 {
		for _, item := range items {
			if item.Status != "参考" && item.Status != "进行中" {
				overall += item.Completion
				count++
			}
		}
	}
	if count == 0 {
		for _, item := range items {
			overall += item.Completion
			count++
		}
	}
	if count > 0 {
		overall /= float64(count)
	}
	log.Printf("[plan] auto receipt: prev=%s version=%d items=%d days=%d samples=%d", planID, version, len(items), len(days), len(samples))
	receipt := map[string]interface{}{
		"planId":            planID,
		"version":           version,
		"generatedAt":       generatedAt.In(cstLocation).Format("2006-01-02 15:04:05"),
		"compareAt":         time.Now().In(cstLocation).Format("2006-01-02 15:04:05"),
		"overallCompletion": math.Round(overall*10) / 10,
		"items":             items,
		"summary": fmt.Sprintf("上次计划目标整体完成度 %.1f%%，共 %d 项指标可对比",
			math.Round(overall*10)/10, len(items)),
	}
	lines := []string{fmt.Sprintf("上次计划（生成于 %s）的关键目标与新采集数据对比如下：",
		generatedAt.In(cstLocation).Format("2006-01-02"))}
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("- %s口径（%s）｜%s：目标 %s %s，实际 %s %s，完成度 %.1f%%（%s）",
			item.PeriodLabel, fallbackText(item.Window, "最新区间"), item.Metric,
			formatPlanNumberValue(item.Target), item.Unit,
			formatPlanNumberValue(item.Actual), item.Unit,
			item.Completion, item.Status))
	}
	lines = append(lines, fmt.Sprintf("整体完成度 %.1f%%。", math.Round(overall*10)/10))
	return receipt, strings.Join(lines, "\n")
}

// ─── 提示词渲染与 LLM 调用 ──────────────────────────────────────────────────

func renderExecutionPlanPrompt(template string, values map[string]string) string {
	out := template
	for key, value := range values {
		out = strings.ReplaceAll(out, "{{"+key+"}}", value)
	}
	return out
}

// executePlanExecutionGenerateNode 工作流节点：plan_exec_generate。
func (a *app) executePlanExecutionGenerateNode(execCtx *workflowExecutionContext, node workflowNodeDefinition) (*workflowNodeExecutionResult, error) {
	ctx := context.Background()
	planCtx := a.buildExecutionPlanContext(ctx, execCtx)

	today := time.Now().In(cstLocation)
	periodLabel := fmt.Sprintf("日：%s；周：%s ~ %s；月：%s ~ %s；季度：%s ~ %s",
		today.Format("2006-01-02"),
		executionPlanWeekStart(today).Format("2006-01-02"), executionPlanWeekStart(today).AddDate(0, 0, 6).Format("2006-01-02"),
		today.Format("2006-01-02"), today.AddDate(0, 1, -1).Format("2006-01-02"),
		today.Format("2006-01-02"), today.AddDate(0, 3, -1).Format("2006-01-02"))

	// 上期达成对比由采集数据自动计算，作为本轮调整依据（取消人工回执录入）
	autoReceiptSection := "【上次计划目标达成（新采集数据自动回执，最高优先执行依据）】\n" + planCtx.AutoReceiptText
	if planCtx.AutoReceipt != nil {
		autoReceiptSection += "\n" + getPrompt("plan.execution-autoreceipt")
	}

	// 方案分 A / B 两组并发生成后合并（2026-10-29）：
	// 单次响应受模型单请求输出上限（约 3.2 万 token）约束，一次性输出全部高密度字段会在
	// 思考阶段被截断导致 JSON 解析失败，故按「目标与关键词（A）」+「行动计划与保障（B）」拆分。
	systemBase := renderExecutionPlanPrompt(strings.TrimSpace(getPrompt("plan.execution-system")), map[string]string{
		"today": today.Format("2006-01-02"),
	})
	userPrompt := renderExecutionPlanPrompt(getPrompt("plan.execution-user"), map[string]string{
		"today":              today.Format("2006-01-02"),
		"shopName":           planCtx.ShopName,
		"periodLabel":        periodLabel,
		"yesterdayFacts":     planCtx.YesterdayFacts,
		"dataFacts":          planCtx.FactsText,
		"channelText":        fallbackText(planCtx.ChannelText, "（暂无渠道数据）"),
		"analysisDirection":  planCtx.AnalysisDirection,
		"keywordCatalog":     planCtx.KeywordCatalog,
		"calendar":           planCtx.CalendarText,
		"previousPlan":       planCtx.PreviousPlanText,
		"autoReceiptSection": autoReceiptSection,
	})

	buildPayload := func(suffix, schemaText, scopeNote string) aiExecuteInput {
		systemPrompt := systemBase + "\n\n" + strings.TrimSpace(schemaText)
		payload := aiExecuteInput{
			RequestID:     fmt.Sprintf("plan_%s_%s_%s", execCtx.RunID, node.Code, suffix),
			ClientType:    "workflow",
			ShopID:        execCtx.Request.ShopID,
			BizModule:     executionPlanBizModule,
			BizID:         execCtx.Request.BizID,
			WorkflowID:    execCtx.WorkflowID,
			WorkflowRunID: execCtx.RunID,
			NodeID:        node.Code,
			ModelPreset:   "report_standard",
			Prompt:        userPrompt + scopeNote,
			Messages: []aiMessage{
				{Role: "system", Content: systemPrompt},
				{Role: "user", Content: userPrompt + scopeNote},
			},
			Stream: false,
			// 关闭思考模式：思考 token 与 JSON 输出共享同一输出上限，关闭后可为正文留出空间。
			DisableThinking: true,
			// 执行方案的 JSON 结构字段密集（A 组含 keywordDetail，各周期含 7 个字段数组），
			// report_standard 的 12000 上限不足会截断 JSON 导致解析失败（2026-11-24 实测）。
			MaxTokens: 24000,
		}
		if boundID := resolveWorkflowBoundAPIKeyID(a.db, execCtx.WorkflowID); boundID != "" {
			payload.ForceAPIKeyID = boundID
		}
		return payload
	}

	runPartWithSchema := func(suffix, schemaText, scopeNote string) (map[string]interface{}, *aiExecutionOutcome, error) {
		payload := buildPayload(suffix, schemaText, scopeNote)
		if err := normalizeAIExecutePayload(&payload); err != nil {
			return nil, nil, err
		}
		outcome, err := a.executeMerchantAIPreset(ctx, execCtx.MerchantUser, payload)
		if err != nil {
			return nil, nil, err
		}
		rawText := strings.TrimSpace(toStringLoose(outcome.OutputPayload["text"]))
		if rawText == "" {
			rawText = strings.TrimSpace(toStringLoose(outcome.OutputPayload["reasoningText"]))
		}
		if rawText == "" {
			return nil, outcome, fmt.Errorf("执行方案生成失败（%s）：模型未返回内容", suffix)
		}
		detail, err := parseExecutionPlanJSONRaw(rawText)
		return detail, outcome, err
	}

	runPart := func(suffix, schemaKey, scopeNote string) (map[string]interface{}, *aiExecutionOutcome, error) {
		return runPartWithSchema(suffix, getPrompt(schemaKey), scopeNote)
	}

	// 周期化生成（2026-11-12）：原 B 组一次性输出四周期共用的诊断 / 策略 / 指标 / 攻防 / 复盘，
	// 导致切换周期时除目标值与行动计划外内容完全相同。改为每个周期各调用一次，
	// 各自输出该周期的 summary / actionPhases / diagnosis / strategies / kpis / offenseDefense / review。
	//
	// 数量减半（2026-12-01）：实测四周期调用单轮 completion 21.8 万 token、产出 117KB JSON，
	// 是仅次于行业数据的第二大支出。前端每个周期是一屏看板，字段数组超过 6~8 条后
	// 滚动条之外根本没人看，原「≥8 条问题 / ≥10 个 KPI / ≥4 组复盘」属于纯体量浪费。
	// 这里把各项下限整体砍半，字段结构与字段含义一个不动，前端渲染逻辑零改动。
	type executionPlanPeriodCall struct {
		key   string
		name  string
		scope string
		rule  string
	}
	weekStart := executionPlanWeekStart(today)
	periodCalls := []executionPlanPeriodCall{
		{
			key:   "day",
			name:  "日度",
			scope: today.Format("2006-01-02") + " 单日",
			rule: "actionPhases 固定 1 个阶段（phase 写「今日」，theme 写当日主线），任务 6~8 条；\n" +
				"diagnosis.problems 与 opportunities 各 4 条；strategies 3 条且每条 points 3 条；\n" +
				"kpis 6 条，freq 全部写「每日」；\n" +
				"offenseDefense.offense 3 条、defense 3 条、dailyBoard 4 条、scoring 2 条（period 写「每日」）；\n" +
				"review 2 组，cadence 写「每日」或「当日」，每组 items 3 条。",
		},
		{
			key:   "week",
			name:  "周度",
			scope: weekStart.Format("2006-01-02") + " ~ " + weekStart.AddDate(0, 0, 6).Format("2006-01-02"),
			rule: "actionPhases 固定 3 个阶段（周初 / 周中 / 周末），每阶段任务 6~8 条；\n" +
				"diagnosis.problems 与 opportunities 各 4 条；strategies 4 条且每条 points 3 条；\n" +
				"kpis 6 条，freq 写「每日」或「每周」；\n" +
				"offenseDefense.offense 3 条、defense 3 条、dailyBoard 4 条、scoring 2 条（period 写「每周」）；\n" +
				"review 2 组，cadence 写「每日」或「每周」，每组 items 3 条。",
		},
		{
			key:   "month",
			name:  "月度",
			scope: today.Format("2006-01-02") + " ~ " + today.AddDate(0, 1, -1).Format("2006-01-02"),
			rule: "actionPhases 固定 4 个阶段（第 1-2 周 / 第 3-4 周 / 第 5-8 周 / 第 9-12 周），每阶段任务 7~9 条；\n" +
				"diagnosis.problems 与 opportunities 各 4 条；strategies 4 条且每条 points 3 条；\n" +
				"kpis 6 条，freq 写「每周」或「每月」；\n" +
				"offenseDefense.offense 3 条、defense 3 条、dailyBoard 4 条、scoring 2 条（period 写「每周」或「每月」）；\n" +
				"review 2 组，cadence 写「每周」或「每月」，每组 items 3 条。",
		},
		{
			key:   "quarter",
			name:  "季度",
			scope: today.Format("2006-01-02") + " ~ " + today.AddDate(0, 3, -1).Format("2006-01-02"),
			rule: "actionPhases 固定 3 个阶段（第 1 个月 / 第 2 个月 / 第 3 个月），每阶段任务 8~10 条；\n" +
				"diagnosis.problems 与 opportunities 各 4 条；strategies 4 条且每条 points 3 条；\n" +
				"kpis 6 条，freq 写「每月」或「每季」；\n" +
				"offenseDefense.offense 3 条、defense 3 条、dailyBoard 4 条、scoring 2 条（period 写「每月」或「每季」）；\n" +
				"review 2 组，cadence 写「每月」或「每季」，每组 items 3 条。",
		},
	}

	periodSchemaRaw := strings.TrimSpace(getPrompt("plan.execution-period-schema"))

	type executionPlanPeriodResult struct {
		key  string
		data map[string]interface{}
		out  *aiExecutionOutcome
		err  error
	}
	periodResults := make([]executionPlanPeriodResult, len(periodCalls))

	var (
		partA, partSupport map[string]interface{}
		outA, outSupport   *aiExecutionOutcome
		errA, errSupport   error
		wg                 sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		partA, outA, errA = runPart("a", "plan.execution-schema", "\n\n【本次输出范围】只输出 summary / goals / targets / timeSlots / keywordDetail 五个顶层字段，其他字段一律不得出现。")
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		partSupport, outSupport, errSupport = runPart("s", "plan.execution-support-schema", "\n\n【本次输出范围】只输出 receiptRequirements / adjustmentNote 两个顶层字段。")
	}()
	for i := range periodCalls {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			call := periodCalls[index]
			schemaText := renderExecutionPlanPrompt(periodSchemaRaw, map[string]string{
				"periodName":  call.name,
				"periodScope": call.scope,
				"periodRule":  call.rule,
			})
			scopeNote := fmt.Sprintf("\n\n【本次输出范围】只输出「%s（%s）」这一个周期的 summary / actionPhases / diagnosis / strategies / kpis / offenseDefense / review 七个字段，其他周期与字段一律不得出现。", call.name, call.scope)
			data, outcome, err := runPartWithSchema("p-"+call.key, schemaText, scopeNote)
			periodResults[index] = executionPlanPeriodResult{key: call.key, data: data, out: outcome, err: err}
		}(i)
	}
	wg.Wait()
	if errA != nil {
		return nil, fmt.Errorf("执行方案解析失败（A 组）：%v", errA)
	}
	for _, result := range periodResults {
		if result.err != nil {
			return nil, fmt.Errorf("执行方案解析失败（%s 周期）：%v", result.key, result.err)
		}
	}
	if errSupport != nil {
		log.Printf("[plan] support part failed shop=%s: %v", execCtx.Request.ShopID, errSupport)
	}

	// A 组为主结构；四周期各取各自字段写入 periods.<周期>，行动计划写入 actionPhases.<周期>。
	planDetail := map[string]interface{}{}
	for k, v := range partA {
		planDetail[k] = v
	}
	periodsMap := map[string]interface{}{}
	phasesMap := map[string]interface{}{}
	for _, result := range periodResults {
		periodPayload := map[string]interface{}{}
		for _, field := range []string{"summary", "diagnosis", "strategies", "kpis", "offenseDefense", "review"} {
			if v, ok := result.data[field]; ok {
				periodPayload[field] = v
			}
		}
		periodsMap[result.key] = periodPayload
		phasesMap[result.key] = result.data["actionPhases"]
	}
	planDetail["periods"] = periodsMap
	planDetail["actionPhases"] = phasesMap
	if partSupport != nil {
		if v, ok := partSupport["receiptRequirements"]; ok {
			planDetail["receiptRequirements"] = v
		}
		if v, ok := partSupport["adjustmentNote"]; ok {
			planDetail["adjustmentNote"] = v
		}
	}
	normalizeExecutionPlanDetail(planDetail)
	// 词来源确定性标注：直接取自实采清单标 catalog，清单词组合拓展标 derived + parentKeyword
	catalogTagged, derivedTagged := tagKeywordWordSources(planDetail, planCtx.KeywordCatalogWords)
	// 受控拓展兜底：模型拓展词不足时按细分行业锚点补齐长尾/组合词，词量不足 7 用清单词补齐
	enrichDerived, enrichCatalog, prunedDerived := enrichKeywordTierWords(planDetail, planCtx.KeywordCatalogWords, planCtx.SubIndustry)
	// 出价区间 / 层内预算分配 / 预计点击 / 预计 ROI：按热搜词实采指标逐词同步生成
	mBid, mClick, mROI := applyKeywordWordMetrics(planDetail, planCtx.KeywordCatalog)
	log.Printf("[plan] keyword metrics shop=%s 出价区间=%d 预计点击=%d 预计ROI=%d",
		execCtx.Request.ShopID, mBid, mClick, mROI)
	log.Printf("[plan] keyword sources tagged shop=%s catalog=%d derived=%d 清单词=%d 细分行业=%q 锚定=%v 补拓展=%d 补直采=%d 剔除（跨行业/重复）=%d",
		execCtx.Request.ShopID, catalogTagged, derivedTagged, len(planCtx.KeywordCatalogWords), planCtx.SubIndustry,
		keywordSubIndustryAnchored(planCtx.KeywordCatalogWords, planCtx.SubIndustry), enrichDerived, enrichCatalog, prunedDerived)
	// C 组：基于 A / B 合并结果生成全章节图表数据（串行在 A/B 之后，保证图表与方案口径一致）
	chartDigest := buildExecutionPlanChartDigest(planDetail, planCtx.AutoReceipt)
	partC, outC, errC := runPart("c", "plan.execution-chart-schema",
		"\n\n【本次输出范围】只输出 charts 字段。\n\n【当前计划要点】\n"+chartDigest)
	if errC != nil {
		// 图表属于展示增强，失败时降级为无图表的方案，不阻断方案落库
		log.Printf("[plan] charts generate failed shop=%s: %v", execCtx.Request.ShopID, errC)
	} else if charts, ok := partC["charts"].([]interface{}); ok && len(charts) > 0 {
		planDetail["charts"] = charts
	}

	// 计划称谓统一（2026-11-04）：全部字段与图表文案一律「上次计划 / 当前计划 / 首个计划」
	if normalized, n := normalizeExecutionPlanWordingDetail(planDetail); n > 0 {
		planDetail = normalized
		log.Printf("[plan] wording normalized shop=%s replaced=%d", execCtx.Request.ShopID, n)
	}

	// 上期达成对比（自动回执）随方案落库，供前端「达成对比」板块展示
	if planCtx.AutoReceipt != nil {
		planDetail["autoReceipt"] = planCtx.AutoReceipt
	}
	// 术语统一：AI 可能沿用旧产品名，落库前强制替换为「搜索推广」
	planDetail = sanitizeExecutionPlanTerms(planDetail).(map[string]interface{})

	result, err := a.saveExecutionPlan(execCtx.MerchantUser, execCtx.Request.ShopID, planCtx, planDetail)
	if err != nil {
		return nil, err
	}

	text := toStringLoose(planDetail["summary"])
	if text == "" {
		text = "执行方案已生成"
	}
	// 汇总 A 组 / 支撑组 / 四周期各组的调用用量
	var promptTokens, completionTokens, totalTokens int
	var estimatedCost float64
	outcomes := []*aiExecutionOutcome{outA, outSupport, outC}
	for _, result := range periodResults {
		outcomes = append(outcomes, result.out)
	}
	for _, o := range outcomes {
		if o == nil || o.Result == nil {
			continue
		}
		promptTokens += o.Result.Usage.PromptTokens
		completionTokens += o.Result.Usage.CompletionTokens
		totalTokens += o.Result.Usage.TotalTokens
		estimatedCost += o.Result.Usage.EstimatedCost
	}
	return &workflowNodeExecutionResult{
		Status: "succeeded",
		Output: map[string]interface{}{
			"planId":  result.PlanID,
			"version": result.Version,
			"plan":    result.Plan,
			"summary": text,
			"text":    text,
			"finalOutput": map[string]interface{}{
				"planId":  result.PlanID,
				"version": result.Version,
				"plan":    result.Plan,
			},
		},
		TokenUsage: map[string]interface{}{
			"promptTokens":     promptTokens,
			"completionTokens": completionTokens,
			"totalTokens":      totalTokens,
			"estimatedCost":    formatFloatPrice(estimatedCost),
		},
		CostAmount: formatFloatPrice(estimatedCost),
	}, nil
}

func executionPlanWeekStart(t time.Time) time.Time {
	// 以周一为周起点（Go 的 Weekday 周日为 0）
	offset := int(t.Weekday())
	if offset == 0 {
		offset = 7
	}
	return time.Date(t.Year(), t.Month(), t.Day()-offset+1, 0, 0, 0, 0, t.Location())
}

func executionPlanQuarterStart(t time.Time) time.Time {
	month := ((int(t.Month()) - 1) / 3) * 3
	return time.Date(t.Year(), time.Month(month+1), 1, 0, 0, 0, 0, t.Location())
}

// parseExecutionPlanJSON 从模型输出中提取并规范化执行方案 JSON。
func parseExecutionPlanJSON(raw string) (map[string]interface{}, error) {
	detail, err := parseExecutionPlanJSONRaw(raw)
	if err != nil {
		return nil, err
	}
	normalizeExecutionPlanDetail(detail)
	return detail, nil
}

// parseExecutionPlanJSONRaw 解析模型返回的 JSON，不做结构兜底。
// 分组生成时先各自原样解析，合并后再统一 normalize，避免 B 组的空默认值覆盖 A 组内容。
func parseExecutionPlanJSONRaw(raw string) (map[string]interface{}, error) {
	candidate := extractWorkflowJSONText(raw)
	var detail map[string]interface{}
	if err := json.Unmarshal([]byte(candidate), &detail); err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, errors.New("empty plan payload")
	}
	return detail, nil
}

// ════════════════════════════════════════════════════════════════════════════
// 术语统一（2026-11-01）
// 全站不再使用「京东快车 / 快车」，统一为「搜索推广」；AI 输出残留的旧产品名
// 在方案落库前递归替换，保证页面与历史详情中不出现上述词。
// ════════════════════════════════════════════════════════════════════════════

var executionPlanTermReplacer = strings.NewReplacer(
	"京东快车", "搜索推广",
	"搜索快车", "搜索推广",
	"快车参考价", "搜索推广参考价",
	"快车", "搜索推广",
)

func sanitizeExecutionPlanTerms(value interface{}) interface{} {
	switch v := value.(type) {
	case string:
		return executionPlanTermReplacer.Replace(v)
	case map[string]interface{}:
		for key, item := range v {
			v[key] = sanitizeExecutionPlanTerms(item)
		}
		return v
	case []interface{}:
		for i, item := range v {
			v[i] = sanitizeExecutionPlanTerms(item)
		}
		return v
	default:
		return value
	}
}

// executionPlanWordingReplacements 计划称谓统一替换表（2026-11-04）。
// 面向用户的文案一律用「上次计划 / 当前计划 / 首个计划」，不再出现版本式表述。
var executionPlanWordingReplacements = []struct{ old, new string }{
	{"上一版方案", "上次计划"},
	{"上一版", "上次计划"},
	{"前一版", "上次计划"},
	{"旧版", "上次计划"},
	{"上期", "上次计划"},
	{"本版方案", "当前计划"},
	{"本版", "当前计划"},
	{"新版", "当前计划"},
	{"本期", "当前计划"},
	{"本轮", "当前计划"},
	{"首版", "首个计划"},
}

// normalizeExecutionPlanWordingText 对单条文案做称谓替换，返回替换次数。
func normalizeExecutionPlanWordingText(s string) (string, int) {
	total := 0
	for _, r := range executionPlanWordingReplacements {
		if n := strings.Count(s, r.old); n > 0 {
			s = strings.ReplaceAll(s, r.old, r.new)
			total += n
		}
	}
	// 替换后可能产生「上次计划方案」「当前计划方案」叠词，收敛为单一称谓
	for _, dup := range [][2]string{
		{"上次计划方案", "上次计划"},
		{"当前计划方案", "当前计划"},
		{"首个计划方案", "首个计划"},
	} {
		s = strings.ReplaceAll(s, dup[0], dup[1])
	}
	return s, total
}

// normalizeExecutionPlanWordingDetail 对整个方案做文本级称谓替换（序列化后替换再解析），
// 覆盖任意嵌套层级与图表的 title / insight 等文案，返回新方案与替换次数。
func normalizeExecutionPlanWordingDetail(detail map[string]interface{}) (map[string]interface{}, int) {
	raw, err := json.Marshal(detail)
	if err != nil {
		return detail, 0
	}
	replaced, n := normalizeExecutionPlanWordingText(string(raw))
	if n == 0 {
		return detail, 0
	}
	var out map[string]interface{}
	if err := json.Unmarshal([]byte(replaced), &out); err != nil {
		return detail, 0
	}
	return out, n
}

// normalizeExecutionPlanDetail 补齐结构、保证四周期齐全，避免前端空板块。
func normalizeExecutionPlanDetail(detail map[string]interface{}) {
	if strings.TrimSpace(toStringLoose(detail["summary"])) == "" {
		detail["summary"] = "按周期推进既定执行动作"
	}
	if _, ok := detail["goals"].([]interface{}); !ok {
		detail["goals"] = []interface{}{}
	}

	targets, ok := detail["targets"].(map[string]interface{})
	if !ok {
		targets = map[string]interface{}{}
		detail["targets"] = targets
	}
	periodKeys := []string{"day", "week", "month", "quarter"}
	for _, key := range periodKeys {
		rangeTarget, ok := targets[key].(map[string]interface{})
		if !ok {
			// 缺失周期用月度结构兜底，保证切换周期不出现空板块
			if month, ok := targets["month"].(map[string]interface{}); ok {
				cloned := map[string]interface{}{}
				for k, v := range month {
					cloned[k] = v
				}
				targets[key] = cloned
				continue
			}
			rangeTarget = map[string]interface{}{}
			targets[key] = rangeTarget
		}
		if _, ok := rangeTarget["metrics"].([]interface{}); !ok {
			rangeTarget["metrics"] = []interface{}{}
		}
		if _, ok := rangeTarget["channels"].([]interface{}); !ok {
			rangeTarget["channels"] = []interface{}{}
		}
		if _, ok := rangeTarget["keywords"].([]interface{}); !ok {
			rangeTarget["keywords"] = []interface{}{}
		}
		if _, ok := rangeTarget["festivals"].([]interface{}); !ok {
			rangeTarget["festivals"] = []interface{}{}
		}
	}

	if slots, ok := detail["timeSlots"].([]interface{}); !ok || len(slots) == 0 {
		fallback := make([]interface{}, 0, len(executionPlanDefaultTimeSlots))
		for _, item := range executionPlanDefaultTimeSlots {
			fallback = append(fallback, item)
		}
		detail["timeSlots"] = fallback
	}

	keywordDetail, ok := detail["keywordDetail"].(map[string]interface{})
	if !ok {
		keywordDetail = map[string]interface{}{}
		detail["keywordDetail"] = keywordDetail
	}
	for _, key := range []string{"tiers", "dailyWindows", "adjustments"} {
		if _, ok := keywordDetail[key].([]interface{}); !ok {
			keywordDetail[key] = []interface{}{}
		}
	}
	if windows, ok := keywordDetail["dailyWindows"].([]interface{}); ok && len(windows) == 0 {
		fallback := make([]interface{}, 0, len(executionPlanDefaultTimeSlots))
		for _, item := range executionPlanDefaultTimeSlots {
			fallback = append(fallback, map[string]interface{}{
				"slot": item["slot"], "share": item["share"],
				"bidPolicy": "按上次计划节奏维持", "note": item["action"],
			})
		}
		keywordDetail["dailyWindows"] = fallback
	}

	diagnosis, ok := detail["diagnosis"].(map[string]interface{})
	if !ok {
		diagnosis = map[string]interface{}{}
		detail["diagnosis"] = diagnosis
	}
	if _, ok := diagnosis["problems"].([]interface{}); !ok {
		diagnosis["problems"] = []interface{}{}
	}
	if _, ok := diagnosis["opportunities"].([]interface{}); !ok {
		diagnosis["opportunities"] = []interface{}{}
	}

	if _, ok := detail["strategies"].([]interface{}); !ok {
		detail["strategies"] = []interface{}{}
	}

	phases, ok := detail["actionPhases"].(map[string]interface{})
	if !ok {
		phases = map[string]interface{}{}
		detail["actionPhases"] = phases
	}
	for _, key := range periodKeys {
		if _, ok := phases[key].([]interface{}); !ok {
			if month, ok := phases["month"].([]interface{}); ok {
				phases[key] = month
				continue
			}
			phases[key] = []interface{}{}
		}
	}

	for _, key := range []string{"kpis", "review", "receiptRequirements"} {
		if _, ok := detail[key].([]interface{}); !ok {
			detail[key] = []interface{}{}
		}
	}

	// 周期性章节（2026-11-12）：periods.<周期> = {summary, diagnosis, strategies, kpis, offenseDefense, review}
	// 新方案由四周期并发生成各自内容；旧方案没有 periods 时从扁平字段回填，保证前端按周期切换不出现空板块。
	periodSections := []string{"diagnosis", "strategies", "kpis", "offenseDefense", "review"}
	periods, ok := detail["periods"].(map[string]interface{})
	if !ok {
		periods = map[string]interface{}{}
		detail["periods"] = periods
	}
	for _, key := range periodKeys {
		period, ok := periods[key].(map[string]interface{})
		if !ok {
			source := map[string]interface{}{}
			if month, ok := periods["month"].(map[string]interface{}); ok {
				for k, v := range month {
					source[k] = v
				}
			} else {
				if v, ok := detail["summary"]; ok {
					source["summary"] = v
				}
				for _, field := range periodSections {
					if v, ok := detail[field]; ok {
						source[field] = v
					}
				}
			}
			period = map[string]interface{}{}
			for k, v := range source {
				period[k] = v
			}
			periods[key] = period
		}
		if strings.TrimSpace(toStringLoose(period["summary"])) == "" {
			period["summary"] = detail["summary"]
		}
		periodDiagnosis, ok := period["diagnosis"].(map[string]interface{})
		if !ok {
			periodDiagnosis = map[string]interface{}{}
			period["diagnosis"] = periodDiagnosis
		}
		for _, field := range []string{"problems", "opportunities"} {
			if _, ok := periodDiagnosis[field].([]interface{}); !ok {
				periodDiagnosis[field] = []interface{}{}
			}
		}
		for _, field := range []string{"strategies", "kpis", "review"} {
			if _, ok := period[field].([]interface{}); !ok {
				period[field] = []interface{}{}
			}
		}
		periodOd, ok := period["offenseDefense"].(map[string]interface{})
		if !ok {
			periodOd = map[string]interface{}{}
			period["offenseDefense"] = periodOd
		}
		for _, field := range []string{"offense", "defense", "dailyBoard", "scoring"} {
			if _, ok := periodOd[field].([]interface{}); !ok {
				periodOd[field] = []interface{}{}
			}
		}
	}
	// 顶层扁平字段统一取月度周期内容，兼容旧前端与图表摘要 / 说明字段读取
	if month, ok := periods["month"].(map[string]interface{}); ok {
		if v := strings.TrimSpace(toStringLoose(month["summary"])); v != "" {
			detail["summary"] = month["summary"]
		}
		for _, field := range periodSections {
			if v, ok := month[field]; ok {
				detail[field] = v
			}
		}
	}

	if strings.TrimSpace(toStringLoose(detail["adjustmentNote"])) == "" {
		detail["adjustmentNote"] = "当前计划为首个计划"
	}
}

// ─── 落库 ───────────────────────────────────────────────────────────────────

func (a *app) saveExecutionPlan(user *merchantUser, shopID string, planCtx *executionPlanContext, detail map[string]interface{}) (*executionPlanGenerateResult, error) {
	if user == nil {
		return nil, errors.New("invalid user")
	}
	shopID = strings.TrimSpace(shopID)
	if shopID == "" {
		return nil, errors.New("shopId is required")
	}
	now := time.Now().UTC()
	token, err := randomToken(10)
	if err != nil {
		return nil, err
	}
	planID := "op_" + token
	version := planCtx.PreviousVersion + 1
	if version < 1 {
		version = 1
	}
	rootPlanID := planCtx.RootPlanID
	if rootPlanID == "" {
		rootPlanID = planID
	}
	anchor := time.Now().In(cstLocation).Format(executionPlanAnchorLayout)

	detail["planNo"] = fmt.Sprintf("EP-%s-%03d", strings.ReplaceAll(anchor, "-", ""), version)
	detail["generatedAt"] = now.In(cstLocation).Format("2006-01-02 15:04:05")
	detail["status"] = "已生效"
	detail["version"] = version
	detail["periodKey"] = anchor
	detail["shopName"] = planCtx.ShopName
	detail["shopId"] = shopID
	detail["reportCount"] = planCtx.ReportCount
	detail["hasCollectedData"] = planCtx.HasFacts
	// 趋势序列（2026-10-21）：按 日/周/月/季度 四种粒度由采集库真实数据聚合历史点，
	// 并按本期目标追加未来预期点（前端以实线=实际、虚线=预期呈现）。
	// 数值来自采集入库与方案目标本身，模型不参与计算，避免编造曲线。
	detail["trends"] = buildExecutionPlanTrends(a.db, user.MerchantID, shopID, detail)
	if _, ok := detail["adjustmentNote"]; !ok || strings.TrimSpace(toStringLoose(detail["adjustmentNote"])) == "" {
		detail["adjustmentNote"] = "当前计划为首个计划"
	}
	// 计划称谓统一（2026-11-04，落库最后一道）：统一「上次计划 / 当前计划 / 首个计划」，
	// 覆盖趋势序列、图表文案等所有在此之后补充的字段。
	if normalized, n := normalizeExecutionPlanWordingDetail(detail); n > 0 {
		detail = normalized
		log.Printf("[plan] wording normalized (save) shop=%s replaced=%d", shopID, n)
	}

	detailJSON, err := marshalJSONText(detail)
	if err != nil {
		return nil, err
	}
	goalsJSON, _ := marshalJSONText(detail["goals"])
	risksJSON, _ := marshalJSONText(detail["offenseDefense"]) // 原 risks 列改存进攻防守表
	receiptJSON, _ := marshalJSONText(detail["receiptRequirements"])
	resourcesJSON, _ := marshalJSONText(executionPlanBudgets(detail))
	sourceJSON, _ := marshalJSONText(map[string]interface{}{
		"reports":          executionPlanSourceReports(detail, planCtx),
		"previousPlanId":   planCtx.PreviousPlanID,
		"hasCollectedData": planCtx.HasFacts,
		"reportCount":      planCtx.ReportCount,
	})
	planTitle := fmt.Sprintf("执行方案 · %s · v%d", anchor, version)

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	if planCtx.PreviousPlanID != "" {
		if _, err := tx.Exec(`UPDATE operation_plans SET status = 'superseded', updated_at = ? WHERE id = ? AND user_id = ?`,
			now.Format("2006-01-02 15:04:05"), planCtx.PreviousPlanID, user.ID); err != nil {
			tx.Rollback()
			return nil, err
		}
	}
	_, err = tx.Exec(`INSERT INTO operation_plans
		(id, merchant_id, user_id, shop_id, plan_type, period_key, version, root_plan_id, supersedes_plan_id, parent_plan_id,
		 plan_summary, goals_json, resources_json, plan_risks_json, receipt_requirements_json, source_analysis_json, adjustment_note,
		 plan_title, source_report_id, status, detail_json, generated_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		planID, user.MerchantID, user.ID, shopID, executionPlanType, anchor, version, rootPlanID, planCtx.PreviousPlanID, planCtx.PreviousPlanID,
		toStringLoose(detail["summary"]), goalsJSON, resourcesJSON, risksJSON, receiptJSON, sourceJSON, toStringLoose(detail["adjustmentNote"]),
		planTitle, "", "active", detailJSON, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &executionPlanGenerateResult{PlanID: planID, Version: version, Plan: detail}, nil
}

func executionPlanBudgets(detail map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	targets, ok := detail["targets"].(map[string]interface{})
	if !ok {
		return out
	}
	for _, key := range []string{"day", "week", "month", "quarter"} {
		if item, ok := targets[key].(map[string]interface{}); ok {
			out[key] = toStringLoose(item["keywordBudget"])
		}
	}
	return out
}

func executionPlanSourceReports(detail map[string]interface{}, planCtx *executionPlanContext) []string {
	codes := make([]string, 0, len(executionPlanCoreEntries))
	for _, code := range executionPlanCoreEntries {
		codes = append(codes, code)
	}
	_ = detail
	_ = planCtx
	return codes
}

// buildExecutionPlanChartDigest 汇总方案要点与上期完成度，作为图表生成请求的输入（控制输入规模）。
func buildExecutionPlanChartDigest(detail map[string]interface{}, autoReceipt map[string]interface{}) string {
	var sb strings.Builder
	if summary := strings.TrimSpace(toStringLoose(detail["summary"])); summary != "" {
		sb.WriteString("执行主线：" + summary + "\n")
	}
	if goals, ok := detail["goals"].([]interface{}); ok && len(goals) > 0 {
		items := make([]string, 0, 10)
		for i, raw := range goals {
			if i >= 10 {
				break
			}
			if g, ok := raw.(map[string]interface{}); ok {
				items = append(items, fmt.Sprintf("%s %s→%s", toStringLoose(g["label"]), toStringLoose(g["baseline"]), toStringLoose(g["target"])))
			}
		}
		sb.WriteString("整体目标：" + strings.Join(items, "；") + "\n")
	}
	if targets, ok := detail["targets"].(map[string]interface{}); ok {
		periodNames := map[string]string{"day": "日", "week": "周", "month": "月", "quarter": "季度"}
		for _, period := range []string{"day", "week", "month", "quarter"} {
			item, ok := targets[period].(map[string]interface{})
			if !ok {
				continue
			}
			metrics := make([]string, 0, 6)
			if list, ok := item["metrics"].([]interface{}); ok {
				for i, raw := range list {
					if i >= 6 {
						break
					}
					if m, ok := raw.(map[string]interface{}); ok {
						metrics = append(metrics, fmt.Sprintf("%s目标%s%s", toStringLoose(m["label"]), toStringLoose(m["numericTarget"]), toStringLoose(m["unit"])))
					}
				}
			}
			channels := make([]string, 0, 6)
			if list, ok := item["channels"].([]interface{}); ok {
				for i, raw := range list {
					if i >= 6 {
						break
					}
					if c, ok := raw.(map[string]interface{}); ok {
						channels = append(channels, fmt.Sprintf("%s%s", toStringLoose(c["channel"]), toStringLoose(c["share"])))
					}
				}
			}
			sb.WriteString(fmt.Sprintf("%s口径指标：%s；渠道：%s\n", periodNames[period], strings.Join(metrics, "；"), strings.Join(channels, "；")))
		}
	}
	if kd, ok := detail["keywordDetail"].(map[string]interface{}); ok {
		if list, ok := kd["tiers"].([]interface{}); ok {
			items := make([]string, 0, 7)
			for i, raw := range list {
				if i >= 7 {
					break
				}
				if tier, ok := raw.(map[string]interface{}); ok {
					wordCount := 0
					if words, ok := tier["words"].([]interface{}); ok {
						wordCount = len(words)
					}
					items = append(items, fmt.Sprintf("%s%s（%d词）", toStringLoose(tier["tier"]), toStringLoose(tier["budgetShare"]), wordCount))
				}
			}
			sb.WriteString("词层结构：" + strings.Join(items, "；") + "\n")
		}
		if list, ok := kd["dailyWindows"].([]interface{}); ok {
			items := make([]string, 0, 10)
			for i, raw := range list {
				if i >= 10 {
					break
				}
				if w, ok := raw.(map[string]interface{}); ok {
					items = append(items, fmt.Sprintf("%s %v%%", toStringLoose(w["slot"]), w["share"]))
				}
			}
			sb.WriteString("分时预算：" + strings.Join(items, "；") + "\n")
		}
	}
	if phases, ok := detail["actionPhases"].(map[string]interface{}); ok {
		periodNames := map[string]string{"day": "日", "week": "周", "month": "月", "quarter": "季度"}
		for _, period := range []string{"day", "week", "month", "quarter"} {
			list, _ := phases[period].([]interface{})
			tasks := 0
			names := make([]string, 0, 4)
			for _, raw := range list {
				if phase, ok := raw.(map[string]interface{}); ok {
					if sub, ok := phase["tasks"].([]interface{}); ok {
						tasks += len(sub)
					}
					names = append(names, toStringLoose(phase["phase"]))
				}
			}
			sb.WriteString(fmt.Sprintf("%s行动：%d 个阶段（%s），共 %d 条任务\n", periodNames[period], len(list), strings.Join(names, "/"), tasks))
		}
	}
	if list, ok := detail["kpis"].([]interface{}); ok {
		items := make([]string, 0, 8)
		for i, raw := range list {
			if i >= 8 {
				break
			}
			if k, ok := raw.(map[string]interface{}); ok {
				items = append(items, fmt.Sprintf("%s 目标%s", toStringLoose(k["name"]), toStringLoose(k["target"])))
			}
		}
		sb.WriteString("关键指标：" + strings.Join(items, "；") + "\n")
	}
	if od, ok := detail["offenseDefense"].(map[string]interface{}); ok {
		sb.WriteString("攻防方针：" + toStringLoose(od["summary"]) + "\n")
		if list, ok := od["offense"].([]interface{}); ok {
			items := make([]string, 0, 10)
			for i, raw := range list {
				if i >= 10 {
					break
				}
				if o, ok := raw.(map[string]interface{}); ok {
					items = append(items, fmt.Sprintf("进攻·%s %s %s→%s", toStringLoose(o["target"]), toStringLoose(o["metric"]), toStringLoose(o["baseline"]), toStringLoose(o["goal"])))
				}
			}
			sb.WriteString("进攻项：" + strings.Join(items, "；") + "\n")
		}
		if list, ok := od["defense"].([]interface{}); ok {
			items := make([]string, 0, 10)
			for i, raw := range list {
				if i >= 10 {
					break
				}
				if d, ok := raw.(map[string]interface{}); ok {
					items = append(items, fmt.Sprintf("防守·%s %s 下限%s", toStringLoose(d["target"]), toStringLoose(d["metric"]), toStringLoose(d["floor"])))
				}
			}
			sb.WriteString("防守项：" + strings.Join(items, "；") + "\n")
		}
		if list, ok := od["dailyBoard"].([]interface{}); ok {
			items := make([]string, 0, 12)
			for i, raw := range list {
				if i >= 12 {
					break
				}
				if b, ok := raw.(map[string]interface{}); ok {
					items = append(items, fmt.Sprintf("%s 攻%s/守%s", toStringLoose(b["metric"]), toStringLoose(b["offenseLine"]), toStringLoose(b["defenseLine"])))
				}
			}
			sb.WriteString("盯盘阈值：" + strings.Join(items, "；") + "\n")
		}
	}
	if autoReceipt != nil {
		if list, ok := autoReceipt["items"].([]executionPlanAutoReceiptItem); ok && len(list) > 0 {
			items := make([]string, 0, len(list))
			for _, item := range list {
				items = append(items, fmt.Sprintf("%s %s 完成度%.1f%%（%s）", item.PeriodLabel, item.Metric, item.Completion, item.Status))
			}
			sb.WriteString("上期完成度：" + strings.Join(items, "；") + "\n")
		}
	}
	if notes := strings.TrimSpace(toStringLoose(detail["adjustmentNote"])); notes != "" {
		sb.WriteString("上一版调整注记：" + executionPlanTruncate(notes, 800) + "\n")
	}
	return sb.String()
}

// ─── 生成入口（同步）+ 自动触发（异步） ─────────────────────────────────────

// generateExecutionPlan 通过内置工作流生成一版执行方案。
// 本轮调整依据由新一轮采集数据自动计算（上期达成对比），不再接受人工回执参数。
func (a *app) generateExecutionPlan(ctx context.Context, user *merchantUser, shopID string) (*executionPlanGenerateResult, error) {
	shopID = strings.TrimSpace(shopID)
	if shopID == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40001, Message: "shopId is required"}
	}
	payload := workflowExecuteRequest{
		BizModule:   executionPlanBizModule,
		RequestType: executionPlanRequestType,
		ShopID:      shopID,
		Title:       "执行方案",
		Prompt:      "生成本周期执行方案",
		WorkflowID:  executionPlanWorkflowID,
	}
	if err := sanitizeWorkflowExecuteRequest(&payload); err != nil {
		return nil, err
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		return nil, err
	}
	if planErr := a.ensureMerchantPlanActive(user); planErr != nil {
		return nil, planErr
	}
	target, err := a.resolveWorkflowRuntimeTarget(payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if seedErr := ensureExecutionPlanWorkflow(a.db); seedErr != nil {
				return nil, seedErr
			}
			target, err = a.resolveWorkflowRuntimeTarget(payload)
		}
		if err != nil {
			return nil, err
		}
	}
	prepared, err := a.prepareWorkflowRun(ctx, user, payload, target)
	if err != nil {
		return nil, err
	}
	run, err := a.executePreparedWorkflowRun(ctx, prepared)
	if err != nil {
		return nil, err
	}
	planID := ""
	if run != nil {
		if finalOutput, ok := run.OutputJSON["finalOutput"].(map[string]interface{}); ok {
			planID = strings.TrimSpace(toStringLoose(finalOutput["planId"]))
		}
		if planID == "" {
			planID = strings.TrimSpace(toStringLoose(run.OutputJSON["planId"]))
		}
	}
	if planID == "" {
		// 兜底：取该店铺最新一版
		_ = a.db.QueryRow(`SELECT id FROM operation_plans WHERE user_id = ? AND shop_id = ? AND plan_type = ? ORDER BY generated_at DESC LIMIT 1`,
			user.ID, shopID, executionPlanType).Scan(&planID)
	}
	if planID == "" {
		return nil, errors.New("执行方案生成失败：未落库")
	}
	detail, version, err := a.loadExecutionPlanByID(user.ID, planID)
	if err != nil {
		return nil, err
	}
	return &executionPlanGenerateResult{PlanID: planID, Version: version, Plan: detail}, nil
}

func (a *app) loadExecutionPlanByID(userID, planID string) (map[string]interface{}, int, error) {
	var raw string
	var version int
	err := a.db.QueryRow(`SELECT detail_json, version FROM operation_plans WHERE id = ? AND user_id = ? LIMIT 1`,
		planID, userID).Scan(&raw, &version)
	if err != nil {
		return nil, 0, err
	}
	detail := map[string]interface{}{}
	if err := json.Unmarshal([]byte(raw), &detail); err != nil {
		return nil, 0, err
	}
	return detail, version, nil
}

// loadLatestExecutionPlan 读取店铺最新一版执行方案。
func (a *app) loadLatestExecutionPlan(userID, shopID string) (map[string]interface{}, string, int, string, error) {
	var raw, planID, status string
	var version int
	err := a.db.QueryRow(`SELECT id, detail_json, version, status FROM operation_plans
		WHERE user_id = ? AND shop_id = ? AND plan_type = ?
		ORDER BY generated_at DESC, version DESC LIMIT 1`, userID, shopID, executionPlanType).
		Scan(&planID, &raw, &version, &status)
	if err != nil {
		return nil, "", 0, "", err
	}
	detail := map[string]interface{}{}
	if err := json.Unmarshal([]byte(raw), &detail); err != nil {
		return nil, "", 0, "", err
	}
	return detail, planID, version, status, nil
}

// ─── HTTP 接口 ──────────────────────────────────────────────────────────────

// handleExecutionPlansRoot GET /api/operation-plans
func (a *app) handleExecutionPlansRoot(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	shopID, err := a.ensureOperationShopAccess(user, shopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := a.db.Query(`SELECT id, version, plan_title, status, IFNULL(plan_summary,''), generated_at
		FROM operation_plans WHERE user_id = ? AND shop_id = ? AND plan_type = ?
		ORDER BY generated_at DESC, version DESC LIMIT ?`, user.ID, shopID, executionPlanType, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0, limit)
	for rows.Next() {
		var id, title, status, summary string
		var version int
		var generatedAt time.Time
		if err := rows.Scan(&id, &version, &title, &status, &summary, &generatedAt); err != nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"id": id, "version": version, "planTitle": title, "status": status,
			"summary": summary, "generatedAt": generatedAt.In(cstLocation).Format("2006-01-02 15:04:05"),
		})
	}
	writeSuccess(w, map[string]interface{}{"rows": items})
}

func (a *app) writeOperationError(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*aiExecutionError); ok {
		writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error(), 50001)
}

// handleExecutionPlanRoutes /api/operation-plans/*
func (a *app) handleExecutionPlanRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/operation-plans/"), "/")
	if trimmed == "" {
		a.handleExecutionPlansRoot(w, r, user)
		return
	}
	parts := strings.Split(trimmed, "/")
	switch {
	case len(parts) == 1 && parts[0] == "latest" && r.Method == http.MethodGet:
		a.handleExecutionPlanLatest(w, r, user)
	case len(parts) == 1 && parts[0] == "versions" && r.Method == http.MethodGet:
		a.handleExecutionPlansRoot(w, r, user)
	case len(parts) == 1 && parts[0] == "generate" && r.Method == http.MethodPost:
		a.handleExecutionPlanGenerate(w, r, user)
	case len(parts) == 1 && r.Method == http.MethodGet:
		a.handleExecutionPlanDetail(w, r, user, parts[0])
	case len(parts) == 2 && parts[1] == "diff" && r.Method == http.MethodGet:
		a.handleExecutionPlanDiff(w, r, user, parts[0])
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleExecutionPlanLatest(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	shopID, err := a.ensureOperationShopAccess(user, shopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	detail, planID, version, status, err := a.loadLatestExecutionPlan(user.ID, shopID)
	if errors.Is(err, sql.ErrNoRows) {
		writeSuccess(w, map[string]interface{}{"found": false})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"found":   true,
		"planId":  planID,
		"version": version,
		"status":  status,
		"plan":    detail,
		"shopId":  shopID,
	})
}

func (a *app) handleExecutionPlanDetail(w http.ResponseWriter, r *http.Request, user *merchantUser, planID string) {
	detail, version, err := a.loadExecutionPlanByID(user.ID, planID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "plan not found", 40404)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"planId": planID, "version": version, "plan": detail})
}

func (a *app) handleExecutionPlanDiff(w http.ResponseWriter, r *http.Request, user *merchantUser, planID string) {
	baseID := strings.TrimSpace(r.URL.Query().Get("baseId"))
	detail, version, err := a.loadExecutionPlanByID(user.ID, planID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "plan not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	result := map[string]interface{}{
		"planId":         planID,
		"version":        version,
		"adjustmentNote": detail["adjustmentNote"],
	}
	if keywordDetail, ok := detail["keywordDetail"].(map[string]interface{}); ok {
		result["adjustments"] = keywordDetail["adjustments"]
	}
	if baseID != "" {
		baseDetail, baseVersion, baseErr := a.loadExecutionPlanByID(user.ID, baseID)
		if baseErr == nil {
			result["basePlanId"] = baseID
			result["baseVersion"] = baseVersion
			result["baseSummary"] = baseDetail["summary"]
		}
	}
	writeSuccess(w, result)
}

type executionPlanGenerateRequest struct {
	ShopID string `json:"shopId"`
}

func (a *app) handleExecutionPlanGenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	// 每日额度统一（2026-11-04）：执行方案已并入顶部「一键生成全部」，
	// 仅在当日额度已被占用（即本次属于统一生成流程）时放行，杜绝绕过统一入口重复生成。
	claimed, err := a.isAnalysisDailyRunClaimed(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "校验每日分析额度失败", 50000)
		return
	}
	if !claimed {
		writeError(w, http.StatusForbidden, "执行方案已并入每日「一键生成全部」，请使用顶部按钮生成（每日一次）", 40306)
		return
	}
	var payload executionPlanGenerateRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopID, err := a.ensureOperationShopAccess(user, payload.ShopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	lockKey := "plan:" + user.ID + ":" + shopID
	if _, loaded := executionPlanGenLocks.LoadOrStore(lockKey, struct{}{}); loaded {
		writeError(w, http.StatusConflict, "执行方案正在生成中，请稍候", 40901)
		return
	}
	defer executionPlanGenLocks.Delete(lockKey)

	result, err := a.generateExecutionPlan(r.Context(), user, shopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	writeSuccess(w, result)
}

// ─── 回执接口 ───────────────────────────────────────────────────────────────

// handlePlanFeedbackRoutes /api/plan-feedbacks
func (a *app) handlePlanFeedbackRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/plan-feedbacks"), "/")
	parts := []string{}
	if trimmed != "" {
		parts = strings.Split(trimmed, "/")
	}
	switch {
	case len(parts) == 0 && r.Method == http.MethodGet:
		a.handlePlanFeedbackList(w, r, user)
	case len(parts) == 0 && r.Method == http.MethodPost:
		a.handlePlanFeedbackCreate(w, r, user)
	case len(parts) == 1 && r.Method == http.MethodGet:
		a.handlePlanFeedbackDetail(w, r, user, parts[0])
	case len(parts) == 2 && parts[1] == "skip" && r.Method == http.MethodPost:
		a.handlePlanFeedbackSkip(w, r, user, parts[0])
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handlePlanFeedbackList(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	shopID, err := a.ensureOperationShopAccess(user, shopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	query := `SELECT id, plan_id, period_key, IFNULL(due_at,''), IFNULL(submitted_at,''), status, IFNULL(qualitative_text,''), created_at
		FROM plan_feedbacks WHERE user_id = ? AND shop_id = ?`
	args := []interface{}{user.ID, shopID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY created_at DESC LIMIT 50`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id, planID, periodKey, dueAt, submittedAt, statusValue, qualitative string
		var createdAt time.Time
		if err := rows.Scan(&id, &planID, &periodKey, &dueAt, &submittedAt, &statusValue, &qualitative, &createdAt); err != nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"id": id, "planId": planID, "periodKey": periodKey, "dueAt": dueAt,
			"submittedAt": submittedAt, "status": statusValue, "qualitative": qualitative,
			"createdAt": createdAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}
	writeSuccess(w, map[string]interface{}{"rows": items, "implemented": true})
}

func (a *app) handlePlanFeedbackDetail(w http.ResponseWriter, r *http.Request, user *merchantUser, feedbackID string) {
	var (
		planID, periodKey, dueAt, submittedAt, status, chaptersJSON, metricsJSON, actionsJSON, qualitative, resultPlanID string
		createdAt                                                                                                        time.Time
	)
	err := a.db.QueryRow(`SELECT plan_id, period_key, IFNULL(due_at,''), IFNULL(submitted_at,''), status,
		IFNULL(chapters_json,''), IFNULL(metrics_json,''), IFNULL(action_results_json,''), IFNULL(qualitative_text,''), IFNULL(result_plan_id,''), created_at
		FROM plan_feedbacks WHERE id = ? AND user_id = ? LIMIT 1`, feedbackID, user.ID).
		Scan(&planID, &periodKey, &dueAt, &submittedAt, &status, &chaptersJSON, &metricsJSON, &actionsJSON, &qualitative, &resultPlanID, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "feedback not found", 40404)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id": feedbackID, "planId": planID, "periodKey": periodKey, "dueAt": dueAt,
		"submittedAt": submittedAt, "status": status, "metrics": jsonRawValue(metricsJSON),
		"actionResults": jsonRawValue(actionsJSON), "chapters": jsonRawValue(chaptersJSON),
		"qualitative": qualitative, "resultPlanId": resultPlanID,
		"createdAt": createdAt.UTC().Format("2006-01-02 15:04:05"),
	})
}

func jsonRawValue(raw string) interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []interface{}{}
	}
	var value interface{}
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return raw
	}
	return value
}

type executionPlanFeedbackRequest struct {
	ShopID        string                   `json:"shopId"`
	PlanID        string                   `json:"planId"`
	PeriodKey     string                   `json:"periodKey"`
	DueAt         string                   `json:"dueAt"`
	Metrics       []map[string]interface{} `json:"metrics"`
	ActionResults []map[string]interface{} `json:"actionResults"`
	Qualitative   string                   `json:"qualitative"`
	Deviation     string                   `json:"deviation"`
	Regenerate    *bool                    `json:"regenerate"`
}

func (a *app) handlePlanFeedbackCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var payload executionPlanFeedbackRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopID, err := a.ensureOperationShopAccess(user, payload.ShopID)
	if err != nil {
		a.writeOperationError(w, err)
		return
	}
	token, err := randomToken(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	feedbackID := "fb_" + token
	now := time.Now().UTC()
	metricsJSON, _ := marshalJSONText(payload.Metrics)
	actionsJSON, _ := marshalJSONText(payload.ActionResults)
	chaptersJSON, _ := marshalJSONText(map[string]interface{}{
		"deviation": payload.Deviation,
		"metrics":   payload.Metrics,
		"actions":   payload.ActionResults,
	})
	periodKey := strings.TrimSpace(payload.PeriodKey)
	if periodKey == "" {
		periodKey = now.In(cstLocation).Format(executionPlanAnchorLayout)
	}
	dueAt := strings.TrimSpace(payload.DueAt)
	if dueAt == "" {
		// 生产表 due_at 为 NOT NULL：未显式给出时按「提交后 24 小时」登记回执到期。
		dueAt = now.Add(24 * time.Hour).Format("2006-01-02 15:04:05")
	}
	if _, err := a.db.Exec(`INSERT INTO plan_feedbacks
		(id, plan_id, merchant_id, user_id, shop_id, plan_type, period_key, due_at, submitted_at, status,
		 chapters_json, metrics_json, action_results_json, qualitative_text, attachments_json, result_plan_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'submitted', ?, ?, ?, ?, '[]', '', ?, ?)`,
		feedbackID, strings.TrimSpace(payload.PlanID), user.MerchantID, user.ID, shopID, executionPlanType,
		periodKey, dueAt, now.Format("2006-01-02 15:04:05"),
		chaptersJSON, metricsJSON, actionsJSON, strings.TrimSpace(payload.Qualitative),
		now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}

	// 默认回执提交后立即按回执微调重新生成一版（前端不再二次点击）
	regenerate := true
	if payload.Regenerate != nil {
		regenerate = *payload.Regenerate
	}
	response := map[string]interface{}{"feedbackId": feedbackID, "regenerated": false}
	if regenerate {
		lockKey := "plan:" + user.ID + ":" + shopID
		if _, loaded := executionPlanGenLocks.LoadOrStore(lockKey, struct{}{}); loaded {
			response["message"] = "回执已保存；方案正在生成中，稍后自动刷新"
		} else {
			result, genErr := a.generateExecutionPlan(r.Context(), user, shopID)
			executionPlanGenLocks.Delete(lockKey)
			if genErr != nil {
				response["message"] = "回执已保存；方案微调生成失败：" + genErr.Error()
			} else {
				response["regenerated"] = true
				response["planId"] = result.PlanID
				response["version"] = result.Version
				response["plan"] = result.Plan
			}
		}
	}
	writeSuccess(w, response)
}

func (a *app) handlePlanFeedbackSkip(w http.ResponseWriter, r *http.Request, user *merchantUser, feedbackID string) {
	res, err := a.db.Exec(`UPDATE plan_feedbacks SET status = 'skipped', updated_at = ? WHERE id = ? AND user_id = ?`,
		time.Now().UTC().Format("2006-01-02 15:04:05"), feedbackID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "feedback not found", 40404)
		return
	}
	writeSuccess(w, map[string]interface{}{"id": feedbackID, "status": "skipped"})
}

// ════════════════════════════════════════════════════════════════════════════
// 趋势序列（日 / 周 / 月 / 季度）
//
// 口径：历史点一律取自采集库 shop_operational_daily，未来预期点一律取自本版方案的
// 周期目标值，模型不参与任何数值计算——保证折线图不出现编造曲线。
// 前端约定：actual = 实线（已发生），target = 虚线（预期达成）。
// ════════════════════════════════════════════════════════════════════════════

type executionPlanTrendPoint struct {
	Label  string   `json:"label"`
	Actual *float64 `json:"actual,omitempty"`
	Target *float64 `json:"target,omitempty"`
}

type executionPlanTrendMetric struct {
	Key       string                    `json:"key"`
	Label     string                    `json:"label"`
	Unit      string                    `json:"unit"`
	Baseline  float64                   `json:"baseline"`
	TargetVal float64                   `json:"targetValue"`
	Points    []executionPlanTrendPoint `json:"points"`
}

// executionPlanDaySample 单日采集口径的最小样本集（成交金额 / 访客 / 转化率）。
type executionPlanDaySample struct {
	gmv, visitors, cvr          float64
	hasGMV, hasVisitors, hasCVR bool
}

// buildExecutionPlanTrends 生成四个粒度的趋势序列；任何一步取不到数就返回空区间，
// 由前端降级为「仅目标值」呈现，而不是编造历史点。
func buildExecutionPlanTrends(db *sql.DB, merchantID, shopID string, detail map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	if db == nil || strings.TrimSpace(shopID) == "" {
		return out
	}
	since := time.Now().In(cstLocation).AddDate(0, 0, -400).Format("2006-01-02")
	samples, days := loadExecutionPlanDailySamples(db, merchantID, shopID, since)

	type grainSpec struct {
		key   string
		limit int
	}
	grains := []grainSpec{{"day", 8}, {"week", 6}, {"month", 6}, {"quarter", 4}}
	for _, grain := range grains {
		out[grain.key] = map[string]interface{}{
			"grain":      grain.key,
			"hasHistory": len(days) > 0,
			"metrics":    buildGrainTrendMetrics(grain.key, grain.limit, days, samples, detail),
		}
	}
	return out
}

// loadExecutionPlanDailySamples 读取采集日样本（明细表优先，采集日报补缺）。
func loadExecutionPlanDailySamples(db *sql.DB, merchantID, shopID, since string) (map[string]executionPlanDaySample, []string) {
	samples := map[string]executionPlanDaySample{}
	days := make([]string, 0, 400)
	rows, err := db.Query(`SELECT fact_date, metrics_json FROM shop_operational_daily
		WHERE merchant_id = ? AND shop_id = ? AND fact_date >= ?
		ORDER BY fact_date ASC`, merchantID, shopID, since)
	if err != nil {
		return samples, days
	}
	defer rows.Close()
	for rows.Next() {
		var factDate time.Time
		var metricsJSON string
		if err := rows.Scan(&factDate, &metricsJSON); err != nil {
			continue
		}
		date := factDate.In(cstLocation).Format("2006-01-02")
		sample, ok := samples[date]
		if !ok {
			days = append(days, date)
		}
		var metrics map[string]interface{}
		if err := json.Unmarshal([]byte(metricsJSON), &metrics); err != nil {
			continue
		}
		if !sample.hasGMV {
			if value, ok := parsePlanNumber(toStringLoose(metrics["成交金额"])); ok {
				sample.gmv, sample.hasGMV = value, true
			}
		}
		if !sample.hasVisitors {
			if value, ok := parsePlanNumber(toStringLoose(metrics["店铺访客数"])); ok {
				sample.visitors, sample.hasVisitors = value, true
			} else if value, ok := parsePlanNumber(toStringLoose(metrics["商品访客数"])); ok {
				sample.visitors, sample.hasVisitors = value, true
			}
		}
		if !sample.hasCVR {
			if value, ok := parsePlanNumber(toStringLoose(metrics["成交转化率"])); ok {
				sample.cvr, sample.hasCVR = value, true
			} else if value, ok := parsePlanNumber(toStringLoose(metrics["下单转化率"])); ok {
				sample.cvr, sample.hasCVR = value, true
			}
		}
		samples[date] = sample
	}
	// 采集日报（merchant_daily_data.source_type=flow_daily）只补齐缺失指标，已有值不覆盖。
	mergeFlowDailyTrendSamples(db, merchantID, shopID, since, samples, &days)
	sort.Strings(days)
	return samples, days
}

// mergeFlowDailyTrendSamples 从采集日报原始块补齐趋势样本（只补缺失字段）。
func mergeFlowDailyTrendSamples(db *sql.DB, merchantID, shopID, since string, samples map[string]executionPlanDaySample, days *[]string) {
	rows, err := db.Query(`SELECT fact_date, raw_json FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND source_type = 'flow_daily' AND fact_date >= ?
		ORDER BY fact_date ASC`, merchantID, shopID, since)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var factDate time.Time
		var rawJSON string
		if err := rows.Scan(&factDate, &rawJSON); err != nil {
			continue
		}
		var payload struct {
			Pages []struct {
				Structured struct {
					DataGroups []struct {
						Items []struct {
							Date  string `json:"date"`
							Name  string `json:"name"`
							Value string `json:"value"`
						} `json:"items"`
					} `json:"dataGroups"`
				} `json:"structured"`
			} `json:"pages"`
		}
		if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
			continue
		}
		fallbackDate := factDate.In(cstLocation).Format("2006-01-02")
		for _, page := range payload.Pages {
			for _, group := range page.Structured.DataGroups {
				for _, item := range group.Items {
					date := fallbackDate
					if strings.TrimSpace(item.Date) != "" {
						if parsed, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(item.Date), cstLocation); parseErr == nil {
							date = parsed.Format("2006-01-02")
						}
					}
					sample, ok := samples[date]
					if !ok {
						samples[date] = executionPlanDaySample{}
						*days = append(*days, date)
						sample = executionPlanDaySample{}
					}
					value, parsed := parsePlanNumber(item.Value)
					if !parsed {
						continue
					}
					name := strings.TrimSpace(item.Name)
					switch {
					case name == "成交金额":
						if !sample.hasGMV {
							sample.gmv, sample.hasGMV = value, true
						}
					case name == "店铺访客数" || name == "商品访客数":
						if !sample.hasVisitors {
							sample.visitors, sample.hasVisitors = value, true
						}
					case name == "成交转化率" || name == "店铺成交转化率" || name == "下单转化率" || name == "店铺下单转化率":
						if !sample.hasCVR {
							sample.cvr, sample.hasCVR = value, true
						}
					}
					samples[date] = sample
				}
			}
		}
	}
}

// buildGrainTrendMetrics 按粒度聚合历史点，并按本期目标追加预期点。
func buildGrainTrendMetrics(grain string, limit int, days []string, samples map[string]executionPlanDaySample, detail map[string]interface{}) []executionPlanTrendMetric {
	type bucket struct {
		key                                     string
		label                                   string
		gmvSum, visitorsSum, cvrSum             float64
		gmvCount, visitorsCount, cvrCount       int
		dayCount                                int
		lastGMV, lastVisitors, lastCVR          float64
		hasLastGMV, hasLastVisitors, hasLastCVR bool
	}
	buckets := map[string]*bucket{}
	order := make([]string, 0, len(days))
	for _, date := range days {
		sample := samples[date]
		if !sample.hasGMV && !sample.hasVisitors && !sample.hasCVR {
			continue
		}
		parsed, err := time.ParseInLocation("2006-01-02", date, cstLocation)
		if err != nil {
			continue
		}
		key, label := trendBucketKey(parsed, grain)
		current, ok := buckets[key]
		if !ok {
			current = &bucket{key: key, label: label}
			buckets[key] = current
			order = append(order, key)
		}
		current.dayCount++
		if sample.hasGMV {
			current.gmvSum += sample.gmv
			current.gmvCount++
			current.lastGMV, current.hasLastGMV = sample.gmv, true
		}
		if sample.hasVisitors {
			current.visitorsSum += sample.visitors
			current.visitorsCount++
			current.lastVisitors, current.hasLastVisitors = sample.visitors, true
		}
		if sample.hasCVR {
			current.cvrSum += sample.cvr
			current.cvrCount++
			current.lastCVR, current.hasLastCVR = sample.cvr, true
		}
	}
	sort.Strings(order)
	if len(order) > limit {
		order = order[len(order)-limit:]
	}

	specs := []struct {
		key       string
		label     string
		unit      string
		aliases   []string
		aggregate bool // true=区间合计（GMV），false=区间均值
		pick      func(b *bucket) (float64, bool)
	}{
		{"gmv", "成交金额", "元", []string{"成交金额", "成交额", "GMV"}, true, func(b *bucket) (float64, bool) {
			if b.gmvCount == 0 {
				return 0, false
			}
			if grain == "day" {
				return b.lastGMV, true
			}
			return b.gmvSum, true
		}},
		{"visitors", "店铺访客数", "人", []string{"店铺访客数", "访客数", "访客"}, false, func(b *bucket) (float64, bool) {
			if b.visitorsCount == 0 {
				return 0, false
			}
			if grain == "day" {
				return b.lastVisitors, true
			}
			return b.visitorsSum / float64(b.visitorsCount), true
		}},
		{"cvr", "成交转化率", "%", []string{"成交转化率", "转化率", "CVR"}, false, func(b *bucket) (float64, bool) {
			if b.cvrCount == 0 {
				return 0, false
			}
			if grain == "day" {
				return b.lastCVR, true
			}
			return b.cvrSum / float64(b.cvrCount), true
		}},
	}

	metrics := make([]executionPlanTrendMetric, 0, len(specs))
	for _, spec := range specs {
		points := make([]executionPlanTrendPoint, 0, len(order)+1)
		baseline := 0.0
		for _, key := range order {
			value, ok := spec.pick(buckets[key])
			if !ok {
				continue
			}
			v := value
			points = append(points, executionPlanTrendPoint{Label: buckets[key].label, Actual: &v})
			baseline = value
		}
		targetValue, hasTarget := resolvePeriodMetricTarget(detail, grain, spec.aliases, baseline)
		if hasTarget && targetValue > 0 {
			if len(points) > 0 {
				// 锚点：最后一个实际点同时作为预期线起点，虚线从实际值延伸到目标值
				anchor := *points[len(points)-1].Actual
				points[len(points)-1].Target = &anchor
			} else if baseline > 0 {
				b := baseline
				points = append(points, executionPlanTrendPoint{Label: "基线", Actual: &b})
				anchor := baseline
				points[0].Target = &anchor
			}
			label := "本期目标"
			if grain == "quarter" {
				label = "季末目标"
			}
			tv := targetValue
			points = append(points, executionPlanTrendPoint{Label: label, Target: &tv})
		}
		if len(points) == 0 {
			continue
		}
		metrics = append(metrics, executionPlanTrendMetric{
			Key:       spec.key,
			Label:     spec.label,
			Unit:      spec.unit,
			Baseline:  baseline,
			TargetVal: targetValue,
			Points:    points,
		})
	}
	return metrics
}

// trendBucketKey 返回粒度分桶键与展示标签。
func trendBucketKey(day time.Time, grain string) (string, string) {
	switch grain {
	case "week":
		offset := (int(day.Weekday()) + 6) % 7 // 周一为一周起点
		monday := day.AddDate(0, 0, -offset)
		return monday.Format("2006-01-02"), monday.Format("01-02") + " 周"
	case "month":
		return day.Format("2006-01"), day.Format("2006-01")
	case "quarter":
		quarter := (int(day.Month())-1)/3 + 1
		return fmt.Sprintf("%d-%d", day.Year(), quarter), fmt.Sprintf("%dQ%d", day.Year(), quarter)
	default:
		return day.Format("2006-01-02"), day.Format("01-02")
	}
}

// resolvePeriodMetricTarget 从本版方案的目标值中解析某个指标在指定周期的目标数值。
// 优先使用提示词要求模型给出的 numericTarget；缺失时回退解析 target 文案（支持 +8% 相对口径）。
func resolvePeriodMetricTarget(detail map[string]interface{}, period string, aliases []string, baseline float64) (float64, bool) {
	targets, ok := detail["targets"].(map[string]interface{})
	if !ok {
		return 0, false
	}
	periodPayload, ok := targets[period].(map[string]interface{})
	if !ok {
		return 0, false
	}
	rawMetrics, ok := periodPayload["metrics"].([]interface{})
	if !ok {
		return 0, false
	}
	for _, raw := range rawMetrics {
		metric, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		label := toStringLoose(metric["label"])
		matched := false
		for _, alias := range aliases {
			if alias != "" && strings.Contains(label, alias) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if value, ok := parsePlanNumber(toStringLoose(metric["numericTarget"])); ok && value > 0 {
			return value, true
		}
		base := baseline
		if value, ok := parsePlanNumber(toStringLoose(metric["numericBaseline"])); ok && value > 0 {
			base = value
		}
		rawTarget := toStringLoose(metric["target"])
		value, ok := parsePlanNumber(rawTarget)
		if !ok || value <= 0 {
			continue
		}
		if strings.Contains(rawTarget, "%") {
			if base <= 0 {
				continue
			}
			return base * (1 + value/100), true
		}
		return value, true
	}
	return 0, false
}

// parsePlanNumber 从「1,800 元 / 日」「+8%」「2.4万」等文案中提取首个数值。
func parsePlanNumber(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	s = strings.ReplaceAll(s, ",", "")
	multiplier := 1.0
	if strings.Contains(s, "万") {
		multiplier = 10000
	} else if strings.Contains(s, "亿") {
		multiplier = 100000000
	}
	start, end := -1, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || c == '.' || c == '-' {
			if start < 0 {
				start = i
			}
			end = i + 1
			continue
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 || end <= start {
		return 0, false
	}
	value, err := strconv.ParseFloat(s[start:end], 64)
	if err != nil {
		return 0, false
	}
	return value * multiplier, true
}
