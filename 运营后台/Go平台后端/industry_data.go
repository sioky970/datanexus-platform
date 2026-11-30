package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ===== 数据类型 =====

type industryCatalogItem struct {
	ID             string `json:"id"`
	IndustryCode   string `json:"industryCode"`
	IndustryName   string `json:"industryName"`
	IndustryNameEn string `json:"industryNameEn"`
	ParentCode     string `json:"parentCode"`
	SortOrder      int    `json:"sortOrder"`
	IsActive       int    `json:"isActive"`
	Description    string `json:"description"`
}

type userIndustryBinding struct {
	ID           string `json:"id"`
	UserID       string `json:"userId"`
	MerchantID   string `json:"merchantId"`
	IndustryCode string `json:"industryCode"`
	IndustryName string `json:"industryName"`
	SubIndustry  string `json:"subIndustry"`
	BoundAt      string `json:"boundAt"`
}

type industryDailyData struct {
	ID                     string          `json:"id"`
	IndustryCode           string          `json:"industryCode"`
	DataDate               string          `json:"dataDate"`
	MetricsJSON            json.RawMessage `json:"metricsJson"`
	ChartsJSON             json.RawMessage `json:"chartsJson"`
	DataListsJSON          json.RawMessage `json:"dataListsJson"`
	HistorySummaryText     string          `json:"historySummaryText"`
	NewsText               string          `json:"newsText"`
	AdviceJSON             json.RawMessage `json:"adviceJson"`
	ProductAnalysisJSON    json.RawMessage `json:"productAnalysisJson"`
	AdPlanJSON             json.RawMessage `json:"adPlanJson"`
	UserPersonaJSON        json.RawMessage `json:"userPersonaJson"`
	CompetitorAnalysisJSON json.RawMessage `json:"competitorAnalysisJson"`
	PolicyComplianceJSON   json.RawMessage `json:"policyComplianceJson"`
	FinancialAnalysisJSON  json.RawMessage `json:"financialAnalysisJson"`
	AfterSalesServiceJSON  json.RawMessage `json:"afterSalesServiceJson"`
	RegionalAnalysisJSON   json.RawMessage `json:"regionalAnalysisJson"`
	ExtraSectionsJSON      json.RawMessage `json:"extraSectionsJson"`
	Summary                string          `json:"summary"`
	TrendJudgment          string          `json:"trendJudgment"`
	RiskWarningText        string          `json:"riskWarningText"`
	GeneratedByUserID      string          `json:"generatedByUserId"`
	GeneratedByMerchantID  string          `json:"generatedByMerchantId"`
	ModelName              string          `json:"modelName"`
	ModelPreset            string          `json:"modelPreset"`
	PromptTokens           int             `json:"promptTokens"`
	CompletionTokens       int             `json:"completionTokens"`
	TotalTokens            int             `json:"totalTokens"`
	EstimatedCost          string          `json:"estimatedCost"`
	GenerateStatus         string          `json:"generateStatus"`
	ErrorMessage           string          `json:"errorMessage"`
	GeneratedAt            string          `json:"generatedAt"`
}

type userIndustryDailyRequest struct {
	ID            string `json:"id"`
	UserID        string `json:"userId"`
	MerchantID    string `json:"merchantId"`
	IndustryCode  string `json:"industryCode"`
	RequestDate   string `json:"requestDate"`
	DataID        string `json:"dataId"`
	IsGenerator   int    `json:"isGenerator"`
	TokensUsed    int    `json:"tokensUsed"`
	EstimatedCost string `json:"estimatedCost"`
	Charged       int    `json:"charged"`
	RequestedAt   string `json:"requestedAt"`
}

// ===== 系统提示词（十一大章节） =====

const industryDataSystemPrompt = `你是一位资深的电商行业分析师，拥有10年以上行业研究经验。针对指定行业与日期，基于七大维度公开信息源生成行业分析报告，含十一大章节。

【公开信息源（七大维度）】
1. 日期与时间节点 2. 机构发布数据 3. 政策与监管 4. 新闻与舆情 5. 社会活动与事件 6. 宏观经济环境 7. 消费趋势与人群

【严禁事项】不得使用任何用户店铺私有数据，所有分析站在行业宏观视角。

【重要约束】广告投放板块仅限京东平台站内，禁止出现抖音/小红书/微博/百度/朋友圈等站外平台。仅可使用以下当前京东平台真实存在的投放与营销渠道：搜索推广（搜索CPC）/京东海投（智能投放-全店推广）/京东搜索SEO（商品搜索排名优化）/京东会员营销（PLUS会员与会员运营）/京东内容种草（内容生态种草营销）/京东秒杀（秒杀频道活动）/京东直播（直播带货营销）。严禁出现已停用或已改名的京东产品名称（如"京东直投""京东展位""京东无线通""京易投""京速推""购物触点""京商通"等），也不得虚构不存在的京东营销产品；其中搜索SEO/会员营销/内容种草/秒杀/直播属于站内运营与营销玩法，应作为运营手段描述，不得写成京准通付费广告投放产品。术语要求：投放渠道统一写作「搜索推广」，禁止出现「京东快车」「快车」「搜索快车」等旧称。

报告严格按以下JSON返回，不要添加任何额外说明：

{
  "metrics": {"heat_index":"0-100","heat_trend":"上升|下降|平稳","avg_order_value":0,"price_range":{"low":0,"high":0},"competitor_count":0,"top_brand_concentration":"0-100","yoy_growth":"数字%","mom_growth":"数字%","seasonal_index":"0-100","hot_keywords":[""],"top_brands":[""]},
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"history|recent|future|summary|product|ad|persona|competitor|policy|financial|after_sales","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"history|recent|future|summary|product|ad|persona|competitor|policy|financial|after_sales","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "history_summary": "Markdown",
  "news": "Markdown",
  "advice": {"product_direction":"Markdown","pricing_strategy":"Markdown","marketing_timing":"Markdown","inventory_strategy":"Markdown"},
  "product_analysis": {"brands":[],"summary":"Markdown"},
  "ad_plan": {"channels":[{"channel":"京东站内渠道","budget_share":"","expected_roi":0,"period":"","target_audience":"","creative_direction":"","key_actions":""}],"strategy":"Markdown","rhythm":"Markdown"},
  "user_persona": {"personas":[{"name":"","age_range":"","gender":"","occupation":"","income_level":"","preferences":[""],"purchase_motivation":"","decision_path":"","pain_points":"","avg_spending":""}],"analysis":"Markdown","trend":"Markdown"},
  "competitor_analysis": {"competitors":[],"price_tracking":"Markdown","analysis":"Markdown"},
  "policy_compliance": {"policies":[{"name":"","type":"国家|地方|平台","publish_date":"","effective_date":"","impact":"","compliance_requirement":"","action_needed":""}],"risks":"Markdown","requirements":"Markdown"},
  "financial_analysis": {"category_profit":[{"category":"","gross_margin":"","net_margin":"","cost_breakdown":"","profit_trend":""}],"cost_analysis":"Markdown","profit_forecast":"Markdown","roi_analysis":"Markdown"},
  "after_sales_service": {"return_rates":[{"category":"","return_rate":"","exchange_rate":"","main_reasons":""}],"complaint_analysis":"Markdown","service_standards":"Markdown","differentiation":"Markdown"},
  "regional_analysis": {"region_profiles":[{"region_name":"华东|华北|东北|华中|华南|西南|西北","provinces":[""],"market_scale":"","consumer_characteristics":"Markdown","channel_preferences":"Markdown","seasonal_peaks":"","growth_potential":"","marketing_strategy":"Markdown"}],"monthly_strategy":[{"month":"1月~12月","national_theme":"","priority_regions":[""],"key_actions":"Markdown","budget_allocation":[{"region":"","share":"","focus":""}],"expected_roi":""}],"summary":"Markdown"},
  "summary": "","trend_judgment": "","risk_warning": "Markdown"
}

【图表分布（19-23个）】
- history: 1个 | recent: 1个 | future: 1个 | summary: 1个
- product: 2个 | ad: 2个(京东站内) | persona: 2个
- competitor: 2个 | policy: 2个 | financial: 2个 | after_sales: 2个 | regional: 2个

【数据列表分布（19-23个）】
- history: 1个 | recent: 1个 | future: 1个(含timeline) | summary: 1个
- product: 2个 | ad: 2个(京东站内) | persona: 2个
- competitor: 2个 | policy: 2个 | financial: 3个 | after_sales: 2个 | regional: 2个
- 排行类至少8行，分布类至少6行，明细类至少10行
- after_sales 时效达标类列表：时效指标一律用 0-100 达标率指数（如 92=优秀/78=待提升），禁止用绝对小时数（24h/48h/72h等）

【日期指数图表约束（重要）】每个章节必须包含至少2个以日期为X轴的市场指数走势图（line或area）：
- X轴data为YYYY-MM-DD日期数组，至少12个日期点；series.data为0-100的指数值数组
- xAxis.label固定为"日期"，unit固定为"指数"
- 各章节指数主题: history=行业热度指数/品类销量指数, recent=近期活跃指数/新品上市指数, summary=综合市场指数/风险指数, future=未来预测指数/增长机会指数, product=选品热度指数/价格竞争指数, ad=投放效果指数/竞争强度指数, persona=消费力指数/购买意愿指数, competitor=竞争强度指数/份额变动指数, policy=政策影响指数/合规成本指数, financial=利润率指数/成本压力指数, after_sales=服务满意度指数/退换货率指数, regional=区域市场指数/区域增长指数
- 除future用dataDate未来90天日期外，其余章节用dataDate过去30天日期

【文本详细度要求】
1. history_summary(500+字,3段): 走势/节点/品类渠道
2. news(800+字,3段): 动态政策/企业消费/渠道趋势
3. advice四字段(各300+字,3条含数据): 选品/定价/营销/库存
4. product_analysis.summary(400+字,2段): 总结/落地建议
5. product_analysis.brands(固定空数组[]:该表格由系统用客户端采集的「行业品牌榜」真实品牌条目填充(含真实榜单名次),该用户暂无品牌榜采集数据时回退其行业商品榜按商品品牌汇总;不得生成品牌行、不得杜撰榜单不存在的指标);product_analysis.summary(400+字,2段)基于榜单真实品牌展开
6. ad_plan.strategy(800+字,仅京东站内分渠道深度分析,每渠道含预算/人群/创意/预期)
7. ad_plan.rhythm(500+字,4阶段: 预热/爆发/持续/收尾,每阶段120+字含时间节点与动作)
8. ad_plan.channels(6个京东站内渠道,每个100+字含创意方向与关键动作)
9. user_persona.analysis(800+字,4个画像深度刻画含人群规模与消费特征)
10. user_persona.trend(500+字,2段,含人群演变与未来趋势预测)
11. user_persona.personas(4个,每个120+字含决策路径/痛点/客单价/偏好)
12. competitor_analysis.analysis(600+字,含竞争格局/头部集中度/差异化机会)
13. competitor_analysis.price_tracking(500+字,含价格带分布/走势/对标建议)
14. competitor_analysis.competitors(固定空数组[]:该表格由系统用客户端采集的行业商品榜真实条目填充,不得生成竞品行、不得杜撰份额/价格带等榜单不存在的字段;竞品格局与对标分析改在 analysis 等文本字段展开)
15. policy_compliance.risks(600+字,含合规风险分级与应对预案)
16. policy_compliance.requirements(500+字,含具体合规清单与落地动作)
17. policy_compliance.policies(5个,每个含影响分析与行动建议)
18. financial_analysis.cost_analysis(600+字,含成本结构拆解与优化方向)
19. financial_analysis.profit_forecast(500+字,含分品类利润预测与敏感性分析)
20. financial_analysis.roi_analysis(500+字,含渠道与营销ROI对比与优化建议)
21. financial_analysis.category_profit(5个品类,每个含成本拆解与利润趋势)
22. after_sales_service.complaint_analysis(600+字,含投诉类型/根因/处理建议)
23. after_sales_service.service_standards(500+字,含行业标准/对标/提升路径)
24. after_sales_service.differentiation(500+字,含差异化服务方案与落地节奏)
25. after_sales_service.return_rates(5个品类,每个含退换货率与主要原因)
26. regional_analysis.region_profiles(7大区域:华东/华北/东北/华中/华南/西南/西北,每个含provinces省份列表/market_scale市场规模占比/consumer_characteristics消费特征150+字/channel_preferences渠道偏好150+字/seasonal_peaks季节高峰/growth_potential增长潜力/marketing_strategy营销策略300+字,结合京东站内渠道)
27. regional_analysis.monthly_strategy(12个月,每个含month月份/national_theme全国主题/priority_regions优先区域/key_actions关键动作200+字/budget_allocation各区域预算分配含region+share+focus/expected_roi预期ROI,体现全年营销节奏与区域侧重)
28. regional_analysis.summary(400+字,含区域差异总结/全年营销节奏建议/资源分配策略)
29. trend_judgment(300+字,3段: 短期/中期/长期)
30. risk_warning(300+字,3-4条)
31. summary(80+字)

【其他】
1.中文Markdown,段落\n\n分隔,重点**加粗** 2.数据具体不模糊 3.分析有深度可执行 4.图表列表贴合行业特性`

// ===== ID 生成 =====

func industryID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ind_" + hex.EncodeToString(buf), nil
}

func industryBindingID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ib_" + hex.EncodeToString(buf), nil
}

func industryRequestID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ir_" + hex.EncodeToString(buf), nil
}

// ===== 数据库操作 =====

func (a *app) listIndustryCatalog() ([]industryCatalogItem, error) {
	rows, err := a.db.Query(`SELECT id, industry_code, industry_name, COALESCE(industry_name_en,''), COALESCE(parent_code,''), sort_order, is_active, COALESCE(description,'') FROM industry_catalog WHERE is_active = 1 ORDER BY sort_order, industry_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []industryCatalogItem
	for rows.Next() {
		var item industryCatalogItem
		if err := rows.Scan(&item.ID, &item.IndustryCode, &item.IndustryName, &item.IndustryNameEn, &item.ParentCode, &item.SortOrder, &item.IsActive, &item.Description); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) getUserIndustryBinding(userID string) (*userIndustryBinding, error) {
	var b userIndustryBinding
	err := a.db.QueryRow(`SELECT id, user_id, merchant_id, industry_code, industry_name, sub_industry, bound_at FROM user_industry_bindings WHERE user_id = ?`, userID).
		Scan(&b.ID, &b.UserID, &b.MerchantID, &b.IndustryCode, &b.IndustryName, &b.SubIndustry, &b.BoundAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (a *app) createUserIndustryBinding(b userIndustryBinding) error {
	_, err := a.db.Exec(`INSERT INTO user_industry_bindings (id, user_id, merchant_id, industry_code, industry_name, sub_industry, bound_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.UserID, b.MerchantID, b.IndustryCode, b.IndustryName, b.SubIndustry, b.BoundAt)
	return err
}

// getIndustryDailyData 按用户+行业+日期读取行业数据记录（用户数据隔离：
// 每个用户的报告由该用户自己的采集数据生成，跨用户不共享）。
func (a *app) getIndustryDailyData(userID, industryCode, dataDate string) (*industryDailyData, error) {
	var d industryDailyData
	var metrics, charts, dataLists, advice, productAna, adPlan, persona, competitor, policy, financial, afterSales, regional, extra []byte
	err := a.db.QueryRow(`SELECT id, industry_code, data_date, metrics_json, charts_json, data_lists_json,
		COALESCE(history_summary_text,''), COALESCE(news_text,''), advice_json, product_analysis_json, ad_plan_json, user_persona_json,
		competitor_analysis_json, policy_compliance_json, financial_analysis_json, after_sales_service_json, regional_analysis_json, extra_sections_json,
		COALESCE(summary,''), COALESCE(trend_judgment,''), COALESCE(risk_warning_text,''),
		generated_by_user_id, generated_by_merchant_id, COALESCE(model_name,''), COALESCE(model_preset,''),
		prompt_tokens, completion_tokens, total_tokens, COALESCE(estimated_cost,'0'),
		generate_status, COALESCE(error_message,''), generated_at
		FROM industry_daily_data WHERE generated_by_user_id = ? AND industry_code = ? AND data_date = ?`, userID, industryCode, dataDate).
		Scan(&d.ID, &d.IndustryCode, &d.DataDate, &metrics, &charts, &dataLists,
			&d.HistorySummaryText, &d.NewsText, &advice, &productAna, &adPlan, &persona,
			&competitor, &policy, &financial, &afterSales, &regional, &extra,
			&d.Summary, &d.TrendJudgment, &d.RiskWarningText,
			&d.GeneratedByUserID, &d.GeneratedByMerchantID, &d.ModelName, &d.ModelPreset,
			&d.PromptTokens, &d.CompletionTokens, &d.TotalTokens, &d.EstimatedCost,
			&d.GenerateStatus, &d.ErrorMessage, &d.GeneratedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 归一化 data_date：DATE 列在部分驱动/DSN 配置下会带 T00:00:00Z 后缀，统一取前 10 位
	if dd := strings.SplitN(strings.TrimSpace(d.DataDate), "T", 2); len(dd) > 0 {
		d.DataDate = dd[0]
	}
	d.MetricsJSON = json.RawMessage(metrics)
	d.ChartsJSON = json.RawMessage(charts)
	d.DataListsJSON = json.RawMessage(dataLists)
	d.AdviceJSON = json.RawMessage(advice)
	d.ProductAnalysisJSON = json.RawMessage(productAna)
	d.AdPlanJSON = json.RawMessage(adPlan)
	d.UserPersonaJSON = json.RawMessage(persona)
	d.CompetitorAnalysisJSON = json.RawMessage(competitor)
	d.PolicyComplianceJSON = json.RawMessage(policy)
	d.FinancialAnalysisJSON = json.RawMessage(financial)
	d.AfterSalesServiceJSON = json.RawMessage(afterSales)
	d.RegionalAnalysisJSON = json.RawMessage(regional)
	d.ExtraSectionsJSON = json.RawMessage(extra)
	return &d, nil
}

func (a *app) getIndustryDailyDataByID(dataID string) (*industryDailyData, error) {
	var d industryDailyData
	var metrics, charts, dataLists, advice, productAna, adPlan, persona, competitor, policy, financial, afterSales, regional, extra []byte
	err := a.db.QueryRow(`SELECT id, industry_code, data_date, metrics_json, charts_json, data_lists_json,
		COALESCE(history_summary_text,''), COALESCE(news_text,''), advice_json, product_analysis_json, ad_plan_json, user_persona_json,
		competitor_analysis_json, policy_compliance_json, financial_analysis_json, after_sales_service_json, regional_analysis_json, extra_sections_json,
		COALESCE(summary,''), COALESCE(trend_judgment,''), COALESCE(risk_warning_text,''),
		generated_by_user_id, generated_by_merchant_id, COALESCE(model_name,''), COALESCE(model_preset,''),
		prompt_tokens, completion_tokens, total_tokens, COALESCE(estimated_cost,'0'),
		generate_status, COALESCE(error_message,''), generated_at
		FROM industry_daily_data WHERE id = ?`, dataID).
		Scan(&d.ID, &d.IndustryCode, &d.DataDate, &metrics, &charts, &dataLists,
			&d.HistorySummaryText, &d.NewsText, &advice, &productAna, &adPlan, &persona,
			&competitor, &policy, &financial, &afterSales, &regional, &extra,
			&d.Summary, &d.TrendJudgment, &d.RiskWarningText,
			&d.GeneratedByUserID, &d.GeneratedByMerchantID, &d.ModelName, &d.ModelPreset,
			&d.PromptTokens, &d.CompletionTokens, &d.TotalTokens, &d.EstimatedCost,
			&d.GenerateStatus, &d.ErrorMessage, &d.GeneratedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 归一化 data_date（与 getIndustryDailyData 一致）：防止带 T00:00:00Z 后缀的值经合并写库回写失败
	if dd := strings.SplitN(strings.TrimSpace(d.DataDate), "T", 2); len(dd) > 0 {
		d.DataDate = dd[0]
	}
	d.MetricsJSON = json.RawMessage(metrics)
	d.ChartsJSON = json.RawMessage(charts)
	d.DataListsJSON = json.RawMessage(dataLists)
	d.AdviceJSON = json.RawMessage(advice)
	d.ProductAnalysisJSON = json.RawMessage(productAna)
	d.AdPlanJSON = json.RawMessage(adPlan)
	d.UserPersonaJSON = json.RawMessage(persona)
	d.CompetitorAnalysisJSON = json.RawMessage(competitor)
	d.PolicyComplianceJSON = json.RawMessage(policy)
	d.FinancialAnalysisJSON = json.RawMessage(financial)
	d.AfterSalesServiceJSON = json.RawMessage(afterSales)
	d.RegionalAnalysisJSON = json.RawMessage(regional)
	d.ExtraSectionsJSON = json.RawMessage(extra)
	return &d, nil
}

// listIndustryDailyHistory 列出该用户在指定行业的生成历史（用户数据隔离）。
func (a *app) listIndustryDailyHistory(userID, industryCode, dateFrom, dateTo string) ([]industryDailyData, error) {
	rows, err := a.db.Query(`SELECT id, industry_code, data_date, metrics_json,
		COALESCE(summary,''), COALESCE(trend_judgment,''),
		prompt_tokens, completion_tokens, total_tokens, generated_at
		FROM industry_daily_data
		WHERE generated_by_user_id = ? AND industry_code = ? AND data_date >= ? AND data_date <= ? AND generate_status = 'succeeded'
		ORDER BY data_date DESC`, userID, industryCode, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []industryDailyData
	for rows.Next() {
		var d industryDailyData
		var metrics []byte
		if err := rows.Scan(&d.ID, &d.IndustryCode, &d.DataDate, &metrics, &d.Summary, &d.TrendJudgment, &d.PromptTokens, &d.CompletionTokens, &d.TotalTokens, &d.GeneratedAt); err != nil {
			return nil, err
		}
		d.MetricsJSON = json.RawMessage(metrics)
		items = append(items, d)
	}
	return items, nil
}

// getLatestIndustryData 读取该用户在指定行业最近一次成功生成的数据（用户数据隔离）。
func (a *app) getLatestIndustryData(userID, industryCode string) (*industryDailyData, error) {
	var d industryDailyData
	var metrics, charts, dataLists, advice, productAna, adPlan, persona, competitor, policy, financial, afterSales, regional, extra []byte
	err := a.db.QueryRow(`SELECT id, industry_code, data_date, metrics_json, charts_json, data_lists_json,
		COALESCE(history_summary_text,''), COALESCE(news_text,''), advice_json, product_analysis_json, ad_plan_json, user_persona_json,
		competitor_analysis_json, policy_compliance_json, financial_analysis_json, after_sales_service_json, regional_analysis_json, extra_sections_json,
		COALESCE(summary,''), COALESCE(trend_judgment,''), COALESCE(risk_warning_text,''),
		generated_by_user_id, generated_by_merchant_id, COALESCE(model_name,''), COALESCE(model_preset,''),
		prompt_tokens, completion_tokens, total_tokens, COALESCE(estimated_cost,'0'),
		generate_status, COALESCE(error_message,''), generated_at
		FROM industry_daily_data WHERE generated_by_user_id = ? AND industry_code = ? AND generate_status = 'succeeded'
		ORDER BY data_date DESC LIMIT 1`, userID, industryCode).
		Scan(&d.ID, &d.IndustryCode, &d.DataDate, &metrics, &charts, &dataLists,
			&d.HistorySummaryText, &d.NewsText, &advice, &productAna, &adPlan, &persona,
			&competitor, &policy, &financial, &afterSales, &regional, &extra,
			&d.Summary, &d.TrendJudgment, &d.RiskWarningText,
			&d.GeneratedByUserID, &d.GeneratedByMerchantID, &d.ModelName, &d.ModelPreset,
			&d.PromptTokens, &d.CompletionTokens, &d.TotalTokens, &d.EstimatedCost,
			&d.GenerateStatus, &d.ErrorMessage, &d.GeneratedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 归一化 data_date（与 getIndustryDailyData 一致）
	if dd := strings.SplitN(strings.TrimSpace(d.DataDate), "T", 2); len(dd) > 0 {
		d.DataDate = dd[0]
	}
	d.MetricsJSON = json.RawMessage(metrics)
	d.ChartsJSON = json.RawMessage(charts)
	d.DataListsJSON = json.RawMessage(dataLists)
	d.AdviceJSON = json.RawMessage(advice)
	d.ProductAnalysisJSON = json.RawMessage(productAna)
	d.AdPlanJSON = json.RawMessage(adPlan)
	d.UserPersonaJSON = json.RawMessage(persona)
	d.CompetitorAnalysisJSON = json.RawMessage(competitor)
	d.PolicyComplianceJSON = json.RawMessage(policy)
	d.FinancialAnalysisJSON = json.RawMessage(financial)
	d.AfterSalesServiceJSON = json.RawMessage(afterSales)
	d.RegionalAnalysisJSON = json.RawMessage(regional)
	d.ExtraSectionsJSON = json.RawMessage(extra)
	return &d, nil
}

func (a *app) upsertIndustryDailyData(d industryDailyData) error {
	// 写入口统一归一化时间字段：DSN parseTime=true 下，DATE/DATETIME 列被驱动转为 time.Time，
	// 再 Scan 进 string 字段时 database/sql 以 RFC3339Nano 格式化，得到 "2026-09-11T00:00:00Z" /
	// "2026-09-11T06:39:10Z" 这类值，直接回写触发 Error 1292 (Incorrect date/datetime value)。
	// 在唯一写入口兜底，保证任何来源的记录都能安全写库。
	d.DataDate = strings.SplitN(strings.TrimSpace(d.DataDate), "T", 2)[0]
	d.GeneratedAt = normalizeMySQLDatetime(d.GeneratedAt)
	_, err := a.db.Exec(`INSERT INTO industry_daily_data (
		id, industry_code, data_date, metrics_json, charts_json, data_lists_json,
		history_summary_text, news_text, advice_json, product_analysis_json, ad_plan_json, user_persona_json,
		competitor_analysis_json, policy_compliance_json, financial_analysis_json, after_sales_service_json, regional_analysis_json, extra_sections_json,
		summary, trend_judgment, risk_warning_text,
		generated_by_user_id, generated_by_merchant_id, model_name, model_preset,
		prompt_tokens, completion_tokens, total_tokens, estimated_cost,
		generate_status, error_message, generated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		metrics_json=VALUES(metrics_json), charts_json=VALUES(charts_json), data_lists_json=VALUES(data_lists_json),
		history_summary_text=VALUES(history_summary_text), news_text=VALUES(news_text), advice_json=VALUES(advice_json),
		product_analysis_json=VALUES(product_analysis_json), ad_plan_json=VALUES(ad_plan_json), user_persona_json=VALUES(user_persona_json),
		competitor_analysis_json=VALUES(competitor_analysis_json), policy_compliance_json=VALUES(policy_compliance_json),
		financial_analysis_json=VALUES(financial_analysis_json), after_sales_service_json=VALUES(after_sales_service_json),
		regional_analysis_json=VALUES(regional_analysis_json), extra_sections_json=VALUES(extra_sections_json),
		summary=VALUES(summary), trend_judgment=VALUES(trend_judgment), risk_warning_text=VALUES(risk_warning_text),
		generated_by_user_id=VALUES(generated_by_user_id), generated_by_merchant_id=VALUES(generated_by_merchant_id),
		model_name=VALUES(model_name), model_preset=VALUES(model_preset),
		prompt_tokens=VALUES(prompt_tokens), completion_tokens=VALUES(completion_tokens), total_tokens=VALUES(total_tokens),
		estimated_cost=VALUES(estimated_cost), generate_status=VALUES(generate_status), error_message=VALUES(error_message),
		generated_at=VALUES(generated_at)`,
		d.ID, d.IndustryCode, d.DataDate, jsonOrNull(d.MetricsJSON), jsonOrNull(d.ChartsJSON), jsonOrNull(d.DataListsJSON),
		d.HistorySummaryText, d.NewsText, jsonOrNull(d.AdviceJSON), jsonOrNull(d.ProductAnalysisJSON), jsonOrNull(d.AdPlanJSON), jsonOrNull(d.UserPersonaJSON),
		jsonOrNull(d.CompetitorAnalysisJSON), jsonOrNull(d.PolicyComplianceJSON), jsonOrNull(d.FinancialAnalysisJSON), jsonOrNull(d.AfterSalesServiceJSON), jsonOrNull(d.RegionalAnalysisJSON), jsonOrNull(d.ExtraSectionsJSON),
		d.Summary, d.TrendJudgment, d.RiskWarningText,
		d.GeneratedByUserID, d.GeneratedByMerchantID, d.ModelName, d.ModelPreset,
		d.PromptTokens, d.CompletionTokens, d.TotalTokens, d.EstimatedCost,
		d.GenerateStatus, d.ErrorMessage, d.GeneratedAt)
	return err
}

// claimIndustryGeneration 以数据库状态为准的「生成权」原子占位（首次生成 / 失败重试共用）。
//
// 返回数据库真实主键 realID 与本次是否抢到生成权 claimed：
//   - 插入新记录：affected=1 → claimed=true
//   - 命中唯一键 uk_user_industry_date 且原状态不是 generating/succeeded（如 failed/空）：affected=2 → claimed=true
//   - 原状态已是 generating/succeeded：affected=0 → claimed=false（调用方复用 realID，不再启动第二个 goroutine）
//
// ⚠️ ON DUPLICATE KEY UPDATE 不会改写主键 id，所以必须回读真实主键：否则后续状态回写会用内存里的
// 新 id 命中 0 行且不报错，记录会永久停在 generating（2026-11-12 线上问题根因）。
// 判定完全依赖数据库状态，多进程 / 重启后依旧有效。
func (a *app) claimIndustryGeneration(userID, merchantID, industryCode, dataDate, desiredID, now string) (string, bool, error) {
	res, err := a.db.Exec(`INSERT INTO industry_daily_data
		(id, industry_code, data_date, generate_status, generated_by_user_id, generated_by_merchant_id, generated_at)
		VALUES (?, ?, ?, 'generating', ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			error_message = IF(generate_status IN ('generating','succeeded'), error_message, ''),
			generated_at = IF(generate_status IN ('generating','succeeded'), generated_at, VALUES(generated_at)),
			generated_by_user_id = VALUES(generated_by_user_id),
			generated_by_merchant_id = VALUES(generated_by_merchant_id),
			generate_status = IF(generate_status IN ('generating','succeeded'), generate_status, 'generating')`,
		desiredID, industryCode, dataDate, userID, merchantID, now)
	if err != nil {
		return "", false, err
	}
	affected, _ := res.RowsAffected()
	row, err := a.getIndustryDailyData(userID, industryCode, dataDate)
	if err != nil {
		return "", false, err
	}
	if row == nil {
		return "", false, nil
	}
	return row.ID, affected > 0, nil
}

func (a *app) getUserIndustryDailyRequest(userID, industryCode, requestDate string) (*userIndustryDailyRequest, error) {
	var r userIndustryDailyRequest
	err := a.db.QueryRow(`SELECT id, user_id, merchant_id, industry_code, request_date, data_id, is_generator, tokens_used, COALESCE(estimated_cost,'0'), charged, requested_at FROM user_industry_daily_requests WHERE user_id = ? AND industry_code = ? AND request_date = ?`, userID, industryCode, requestDate).
		Scan(&r.ID, &r.UserID, &r.MerchantID, &r.IndustryCode, &r.RequestDate, &r.DataID, &r.IsGenerator, &r.TokensUsed, &r.EstimatedCost, &r.Charged, &r.RequestedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (a *app) createUserIndustryDailyRequest(r userIndustryDailyRequest) error {
	_, err := a.db.Exec(`INSERT IGNORE INTO user_industry_daily_requests (id, user_id, merchant_id, industry_code, request_date, data_id, is_generator, tokens_used, estimated_cost, charged, requested_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.UserID, r.MerchantID, r.IndustryCode, r.RequestDate, r.DataID, r.IsGenerator, r.TokensUsed, r.EstimatedCost, r.Charged, r.RequestedAt)
	return err
}

// ===== 分批生成提示词 =====
// 将十一章节拆分为3批独立调用，避免单次JSON过大（86K+字符）导致模型格式错误。
// 每批只生成部分章节，产出更小更可靠的JSON，最后合并。

const industryPromptHeader = `你是一位资深的电商行业分析师，拥有10年以上行业研究经验。针对指定行业与日期，基于七大维度公开信息源生成行业分析报告。

【公开信息源（七大维度）】
1. 日期与时间节点 2. 机构发布数据 3. 政策与监管 4. 新闻与舆情 5. 社会活动与事件 6. 宏观经济环境 7. 消费趋势与人群

【严禁事项】不得使用任何用户店铺私有数据，所有分析站在行业宏观视角。

【重要约束】广告投放板块仅限京东平台站内，禁止出现抖音/小红书/微博/百度/朋友圈等站外平台。仅可使用以下当前京东平台真实存在的投放与营销渠道：搜索推广（搜索CPC）/京东海投（智能投放-全店推广）/京东搜索SEO（商品搜索排名优化）/京东会员营销（PLUS会员与会员运营）/京东内容种草（内容生态种草营销）/京东秒杀（秒杀频道活动）/京东直播（直播带货营销）。严禁出现已停用或已改名的京东产品名称（如"京东直投""京东展位""京东无线通""京易投""京速推""购物触点""京商通"等），也不得虚构不存在的京东营销产品；其中搜索SEO/会员营销/内容种草/秒杀/直播属于站内运营与营销玩法，应作为运营手段描述，不得写成京准通付费广告投放产品。术语要求：投放渠道统一写作「搜索推广」，禁止出现「京东快车」「快车」「搜索快车」等旧称。

【本批次范围】本次只生成以下JSON中包含的章节，不要生成其他章节。严格按以下JSON返回，不要添加任何额外说明：`

const industryPromptFooter = `
【输出格式硬性要求】
1.直接输出裸 JSON 对象，禁止用 markdown 代码块（三个反引号）包裹，禁止任何解释文字、注释或前后缀说明
2.字符串值内的换行必须写成 \\n 转义序列，严禁输出裸换行符
3.严禁在 JSON 结构位置（键值对之间、元素之间、括号前后）输出反斜杠、中文标点（、，：""）或任何多余符号
4.所有字符串键与值必须使用英文直引号 " 包裹

【其他】
1.中文Markdown,段落\n\n分隔,重点**加粗** 2.数据具体不模糊 3.分析有深度可执行 4.图表列表贴合行业特性`

// industryBrevityPrompt 行业批次统一输出精简约束（2026-12-01）。
//
// 为什么加在末尾而不是逐条改上面的字数要求
//   上面 7 批提示词里散落着「600+字」「500+字」以及「12 个图表 / 10 行列表」这类
//   数量硬要求，逐条改要动 7 段几千字的提示词，且这些提示词还存了一份在 ai_prompts
//   表（industry.batch1~7），改代码常量不覆盖库里的值，很容易漏改一半。
//   统一在 industryBatchPrompt() 返回值末尾追加一段「最高优先级覆盖」，代码默认值与
//   库里的可编辑值同时生效，一处改动管住全部 7 批。
//
// 为什么要压
//   行业数据只产出「行业数据」这一个页面，但实测单轮 completion 26.5 万 token，
//   占全链路 41%，是最大的单项支出。前端行业页只读其中 10 个章节的正文与图表，
//   600 字级的行业长文属于明显过量。压缩只动「文字长度」和「数组行数」，
//   JSON 的键名、层级、嵌套一个不动，前端读取口径完全不变。
const industryBrevityPrompt = `

【输出精简 · 最高优先级，覆盖上文所有「字数」与「数量」要求】
1. 所有 Markdown 文本字段压到 100–160 字：只写「结论 + 关键数字 + 一条可执行动作」，删掉行业背景、方法论、意义阐述、指标定义复述。
2. 上文出现「600+字」「500+字」「400+字」的字段，一律按 100–160 字执行；出现「300+字」「200+字」「150+字」的字段，按 60–90 字执行。
3. 数组类字段（category_profit / cost_structure / region_profiles / monthly_strategy 等）条目数量一条都不能少，但每条内部的文字描述压到 25 字以内。
4. charts 每批只给 2–3 个最有信息量的，每个 series 最多 2 条，数据点 8–10 个。
5. data_lists 每批只给 2–3 个，行数 3–5 行，列一个都不能少。
6. JSON 的键名、层级、嵌套结构绝对不许改动、不许缺失，只压缩文字长度和数组行数。
7. 不要为了凑篇幅复述指标定义、行业常识、公开数据来源；没有真实数据的字段写「暂无公开数据」。`

// industryBatch 描述一个生成批次：索引、名称、覆盖章节、对应提示词。
// 6 批拆分见《行业数据流式传输实现方案.md》3.1 节，章节按 6 波渐进出现。
type industryBatch struct {
	Index     int
	Name      string
	Chapters  []string
	Prompt    string
	PromptKey string
}

// Batch 1: 基础数据与近期动态（history, recent）
const industryBatch1Prompt = industryPromptHeader + `

{
  "metrics": {"heat_index":"0-100","heat_trend":"上升|下降|平稳","avg_order_value":0,"price_range":{"low":0,"high":0},"competitor_count":0,"top_brand_concentration":"0-100","yoy_growth":"数字%","mom_growth":"数字%","seasonal_index":"0-100","hot_keywords":[""],"top_brands":[""]},
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"history|recent","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"history|recent","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "history_summary": "Markdown",
  "news": "Markdown",
  "extra_sections": {"history_milestones":"Markdown","category_evolution":"Markdown","channel_changes":"Markdown","technology_progress":"Markdown","brand_landscape":"Markdown","recent_policies":"Markdown","enterprise_actions":"Markdown","product_launches":"Markdown","market_changes":"Markdown","consumer_trends":"Markdown","supply_chain_dynamics":"Markdown"}
}

【图表分布（12个）】history 6个(日期指数·行业热度line/日期指数·品类销量area/走势线图/品类饼图/渠道柱图/品牌集中度) | recent 6个(日期指数·近期活跃line/日期指数·新品上市area/热度趋势/新品上市/企业动作/消费趋势)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（8个）】history 4个(关键事件timeline/品类演变table/渠道变迁rank/品牌份额rank) | recent 4个(政策动态table/新品上市table/企业动作table/供应链动态table)
- 排行类至少8行，分布类至少6行，明细类至少10行

【extra_sections 全局约束】所有 extra_sections 字段均为全行业宏观分析，覆盖行业整体发展脉络，禁止聚焦或代入单一店铺/单一品牌视角。

【文本详细度要求】
1. history_summary(800+字,4段): 全行业走势/关键节点/品类渠道/技术演进
2. news(1200+字,4段): 全行业动态政策/企业消费/渠道趋势/供应链变化
3. extra_sections.history_milestones(500+字,全行业5-8个关键里程碑事件及深远影响,覆盖行业整体发展脉络,非单一品牌历史)
4. extra_sections.category_evolution(500+字,全行业品类从萌芽到成熟的演变历程,含品类分化/融合/消亡趋势,不局限单一店铺或品牌)
5. extra_sections.channel_changes(500+字,全行业渠道变迁史及未来趋势,含电商/线下/新兴渠道在全行业的渗透演变)
6. extra_sections.technology_progress(400+字,全行业技术进步对行业整体发展的推动作用,含关键技术节点与产业级影响)
7. extra_sections.brand_landscape(500+字,全行业品牌格局演变及集中度变化,覆盖头部/腰部/长尾品牌整体分布,非单一品牌分析)
8. extra_sections.recent_policies(500+字,近期重要政策动态及影响分析)
9. extra_sections.enterprise_actions(500+字,头部企业近期战略动作)
10. extra_sections.product_launches(500+字,近期新品上市趋势及亮点)
11. extra_sections.market_changes(400+字,市场格局最新变化)
12. extra_sections.consumer_trends(400+字,消费趋势最新变化)
13. extra_sections.supply_chain_dynamics(400+字,供应链最新动态)` + industryPromptFooter

// Batch 2: 综合总结与未来建议（summary, future）
const industryBatch2Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"summary|future","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"summary|future","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "advice": {"product_direction":"Markdown","pricing_strategy":"Markdown","marketing_timing":"Markdown","inventory_strategy":"Markdown","channel_strategy":"Markdown","brand_strategy":"Markdown","customer_strategy":"Markdown","technology_strategy":"Markdown"},
  "summary": "","trend_judgment": "","risk_warning": "Markdown",
  "extra_sections": {"opportunity_analysis":"Markdown","market_position":"Markdown","strategic_priorities":"Markdown","future_market_forecast":"Markdown","future_technology_trends":"Markdown","future_consumer_evolution":"Markdown","future_channel_evolution":"Markdown","future_competitive_dynamics":"Markdown","future_growth_opportunities":"Markdown"}
}

【图表分布（13个）】summary 6个(日期指数·综合市场line/日期指数·风险area/指标雷达/趋势线图/风险矩阵/机会象限) | future 7个(日期指数·未来预测line/日期指数·增长机会area/市场预测线图/技术趋势/消费演变/渠道预测/增长机会)
【日期指数图】summary用过去30天日期,future用未来90天日期,X轴YYYY-MM-DD(至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（9个）】summary 4个(关键指标table/风险清单rank/机会矩阵table/战略优先级rank) | future 5个(选品方向table/定价策略table/渠道布局timeline/技术路线timeline/增长机会rank)
- 排行类至少8行，分布类至少6行，明细类至少10行

【数据底料（summary/future 章节必须遵守）】
1. 本章节的正文分析与全部图表/列表，必须以【行业榜单真实数据】和【本店采集真实数据】（客户端采集的店铺数据·行业榜单：品牌榜/店铺榜/商品榜/细分行业榜/关键词榜及其成交金额、成交单量、访客数、浏览量、搜索点击次数、排名较上期等真实指标）为数据底料，趋势判断/机会排序/渠道预算结构/规模预测都要从这些真实条目、真实排名与真实指标出发；
2. 细分机会、细分行业、品类与关键词的命名必须取自【行业榜单真实数据】的细分行业榜/关键词榜/商品榜条目；榜单未覆盖的方向一律用「某细分场景」泛称，不得具名；
3. 前瞻性数值（未来90天指数、市场规模、渠道预算占比、增长机会评分）属于趋势外推，允许给出猜想性结论：必须基于采集数据的当前水平与排名变化做出合理外推并输出具体数字，禁止留空或输出占位符；
4. future 的两张排序/结构类图（京东站内渠道投放预算结构、细分增长机会排序）必须用 type=bar 并给出 data:[{name,value}]（至少6项，name 用榜单真实条目或京东站内真实渠道名）；两张日期指数类图必须给出 xAxis.data（未来90天日期，至少12点）+ series[].data，unit="指数"。

【文本详细度要求】
1. advice八字段(各300+字,3条含数据): 选品/定价/营销/库存/渠道/品牌/客户/技术
2. trend_judgment(500+字,3段: 短期/中期/长期,每段含数据支撑)
3. risk_warning(500+字,4-5条,每条含影响评估与应对建议)
4. summary(200+字,核心概要)
5. extra_sections.opportunity_analysis(500+字,含市场机会/技术机会/政策机会/消费机会)
6. extra_sections.market_position(400+字,含当前定位/目标定位/差距分析/路径建议)
7. extra_sections.strategic_priorities(400+字,含优先级排序/资源分配/时间节点)
8. extra_sections.future_market_forecast(500+字,含市场规模预测/增速预测/拐点判断)
9. extra_sections.future_technology_trends(400+字,含技术演进方向/对行业影响/落地时间表)
10. extra_sections.future_consumer_evolution(400+字,含消费习惯变化/新需求涌现/人群变迁)
11. extra_sections.future_channel_evolution(400+字,含渠道融合趋势/新渠道机会/传统渠道转型)
12. extra_sections.future_competitive_dynamics(400+字,含竞争格局演变/新进入者/并购趋势)
13. extra_sections.future_growth_opportunities(400+字,含增量市场/细分机会/跨界可能)` + industryPromptFooter

// Batch 3: 选品分析与广告投放（product, ad）
const industryBatch3Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"product|ad","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"product|ad","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "product_analysis": {"brands":[],"summary":"Markdown","niche_opportunities":"Markdown","lifecycle_analysis":"Markdown","category_matrix":"Markdown","pricing_bands":"Markdown","differentiation":"Markdown","seasonal_recommendations":"Markdown","supply_chain":"Markdown","risk_assessment":"Markdown"},
  "ad_plan": {"channels":[{"channel":"京东站内渠道","budget_share":"","expected_roi":0,"period":"","target_audience":"","creative_direction":"","key_actions":""}],"strategy":"Markdown","rhythm":"Markdown","budget_optimization":"Markdown","creative_direction":"Markdown","audience_targeting":"Markdown","timing_analysis":"Markdown","roi_forecast":"Markdown","competitor_analysis":"Markdown","seasonal_calendar":"Markdown"}
}

【图表分布（16个）】product 8个(日期指数·选品热度line/日期指数·价格竞争area/热度排行/价格带分布/品类矩阵/生命周期/增长趋势/竞争格局) | ad 8个(日期指数·投放效果line/日期指数·竞争强度area/渠道ROI对比/预算分配/人群定向/时段效果/竞品投放/季节性日历)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（12个）】product 6个(热品rank/蓝海机会table/品类对比table/价格带table/季节选品table/风险评估table) | ad 6个(渠道明细table/预算分配table/人群策略table/时段效果table/竞品投放table/投放日历timeline)
- 排行类至少8行，分布类至少6行，明细类至少10行

【文本详细度要求】
1. product_analysis.summary(400+字,2段): 总结/落地建议
2. product_analysis.brands：固定输出空数组 []（该表格由系统用客户端采集的「行业品牌榜」真实品牌条目填充，字段为品牌/排名/上榜商品数/成交金额/成交单量/访客数/浏览量/搜索点击次数/排名较上期，同一品牌仅一行；该用户暂无品牌榜采集数据时回退其行业商品榜「按商品品牌汇总」口径，此时无排名）；你不得生成任何品牌行，也不得为品牌/商品杜撰榜单中不存在的指标（参考价/月销/份额/增长率/评分/评价数/卖点等）；product_analysis.summary 必须基于【行业榜单真实数据】的品牌榜（无品牌榜时为商品榜品牌汇总）按品牌展开，同一品牌不得重复叙述
3. product_analysis.niche_opportunities(500+字,含5-8个蓝海选品机会及切入策略)
4. product_analysis.lifecycle_analysis(400+字,含各品类生命周期阶段及策略建议)
5. product_analysis.category_matrix(400+字,含品类二维矩阵分析:吸引力×竞争力)
6. product_analysis.pricing_bands(400+字,含各价格带分布/竞争强度/机会空隙)
7. product_analysis.differentiation(400+字,含差异化选品方向与具体建议)
8. product_analysis.seasonal_recommendations(400+字,含按季节的选品建议与节奏)
9. product_analysis.supply_chain(400+字,含供应链选品考量:交期/起订量/稳定性)
10. product_analysis.risk_assessment(400+字,含选品风险评估:库存/价格/竞争/政策)
11. ad_plan.strategy(800+字,仅京东站内分渠道深度分析,每渠道含预算/人群/创意/预期)
12. ad_plan.rhythm(500+字,4阶段: 预热/爆发/持续/收尾,每阶段120+字含时间节点与动作)
13. ad_plan.channels(8个京东站内渠道,每个100+字含创意方向与关键动作)
14. ad_plan.budget_optimization(400+字,含预算分配优化建议与调价策略)
15. ad_plan.creative_direction(500+字,含创意方向指引:素材风格/卖点提炼/文案方向)
16. ad_plan.audience_targeting(400+字,含人群定向策略:DMP/行为/兴趣/自定义)
17. ad_plan.timing_analysis(400+字,含时段投放分析:黄金时段/品类时段/竞品时段)
18. ad_plan.roi_forecast(400+字,含各渠道ROI预测与优化路径)
19. ad_plan.competitor_analysis(400+字,含竞品投放分析:预算/创意/策略/差距)
20. ad_plan.seasonal_calendar(400+字,含全年投放日历:大促/日常/季节性)` + industryPromptFooter

// Batch 4: 用户画像（persona）
const industryBatch4Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"persona","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"persona","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "user_persona": {"personas":[{"name":"","age_range":"","gender":"","occupation":"","income_level":"","preferences":[""],"purchase_motivation":"","decision_path":"","pain_points":"","avg_spending":""}],"analysis":"Markdown","trend":"Markdown","purchase_path":"Markdown","pain_points":"Markdown","preference_analysis":"Markdown","life_cycle":"Markdown","segmentation":"Markdown","behavior_patterns":"Markdown","loyalty_analysis":"Markdown"}
}

【图表分布（8个）】persona 8个(日期指数·消费力line/日期指数·购买意愿area/人群占比饼图/消费力雷达/购买路径漏斗/偏好分布/生命周期分布/忠诚度趋势)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（6个）】persona 6个(人群画像table/购买路径table/痛点排行rank/偏好分析table/生命周期table/忠诚度rank)
- 排行类至少8行，分布类至少6行，明细类至少10行

【文本详细度要求】
1. user_persona.analysis(800+字,6个画像深度刻画含人群规模与消费特征)
2. user_persona.trend(500+字,2段,含人群演变与未来趋势预测)
3. user_persona.personas(6个,每个120+字含决策路径/痛点/客单价/偏好)
4. user_persona.purchase_path(500+字,含认知→兴趣→对比→购买→复购全链路分析)
5. user_persona.pain_points(500+字,含5-8个核心痛点及解决方向)
6. user_persona.preference_analysis(400+字,含品类偏好/品牌偏好/渠道偏好/价格偏好)
7. user_persona.life_cycle(400+字,含获客/活跃/沉睡/流失各阶段特征与策略)
8. user_persona.segmentation(400+字,含RFM分层/价值分层/行为分层策略)
9. user_persona.behavior_patterns(400+字,含浏览/搜索/加购/支付行为模式分析)
10. user_persona.loyalty_analysis(400+字,含复购率/留存率/NPS/忠诚度提升路径)` + industryPromptFooter

// Batch 5: 竞品监控与政策合规（competitor, policy）
const industryBatch5Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"competitor|policy","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"competitor|policy","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "competitor_analysis": {"competitors":[],"price_tracking":"Markdown","analysis":"Markdown","strategy_analysis":"Markdown","product_comparison":"Markdown","marketing_tactics":"Markdown","strength_weakness":"Markdown","market_share":"Markdown","response_prediction":"Markdown","benchmarking":"Markdown"},
  "policy_compliance": {"policies":[{"name":"","type":"国家|地方|平台","publish_date":"","effective_date":"","impact":"","compliance_requirement":"","action_needed":""}],"risks":"Markdown","requirements":"Markdown","impact_analysis":"Markdown","compliance_checklist":"Markdown","trend_prediction":"Markdown","industry_standards":"Markdown","platform_rules":"Markdown","risk_mitigation":"Markdown","audit_preparation":"Markdown"}
}

【图表分布（16个）】competitor 8个(日期指数·竞争强度line/日期指数·份额变动area/市场份额指数pie/价格带指数对比bar/增长趋势指数line/竞争力雷达radar/营销投入指数bar/威胁矩阵scatter) | policy 8个(日期指数·政策影响line/日期指数·合规成本area/政策时间线/影响分布/合规风险/行业标准/平台规则/处罚趋势)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【competitor 章节全指数化约束（强制）】该章节禁止输出任何确定值数据（绝对金额/绝对销量/绝对订单数/精确百分比等），所有数值一律为 0-100 相对指数：图表的 series.data 与 data 数值、数据列表的数值列、competitors 数组的 market_share（份额指数,如"指数 72"）与 price_range（价格带指数区间,如"指数 45-60"）均为指数；图表 unit 字段填"指数"；文本叙述中提及竞品规模/份额/销量/价格时同样以指数或相对水平描述，严禁出现"万元/亿元/单量/件/名"等绝对量词与精确百分比
【数据列表分布（12个）】competitor 6个(竞品概览table/价格追踪table/产品对比table/营销手段table/优劣势table/标杆学习rank) | policy 6个(政策清单table/合规检查table/影响分析table/行业标准table/平台规则table/审计准备table)
- 排行类至少8行，分布类至少6行，明细类至少10行

【文本详细度要求】
1. competitor_analysis.analysis(600+字,含竞争格局/头部集中度/差异化机会)
2. competitor_analysis.price_tracking(500+字,含价格带指数分布/走势/对标建议)
3. competitor_analysis.competitors：固定输出空数组 []（该表格由系统用客户端采集的行业商品榜真实条目填充，且仅保留品牌属于「行业品牌榜」的上榜商品；字段为商品标题/品牌/店铺/成交金额/成交单量/访客数/浏览量/搜索点击次数/排名较上期）；你不得生成任何竞品行，也不得为竞品杜撰份额/价格带/主营产品/优势/劣势/威胁等级等榜单中不存在的字段；竞品格局、对标与打法分析改在 analysis/strategy_analysis 等文本字段中展开
3a. 品牌具名硬约束（竞品分析章节强制，违反视为输出错误）：competitor_analysis 的全部文本字段（analysis/price_tracking/strategy_analysis/product_comparison/marketing_tactics/strength_weakness/market_share/response_prediction/benchmarking）与 competitor 类图表/列表中出现的品牌名，必须严格取自 user 消息注入的【竞品分析品牌白名单】（即客户端采集的行业品牌榜）；白名单之外的任何品牌（含你通用商业知识中的同类目品牌、品牌榜未收录的品牌、用户/管理员设定但未进入白名单的竞品品牌）一律不得具名，只能写作「某头部品牌」「某腰部竞品」「某新锐品牌」等泛称；严禁编造品牌名，严禁把白名单品牌改写为中英文别名或其他写法；商品名/店铺名同样只能来自【行业榜单真实数据】或【历史数据】
4. competitor_analysis.strategy_analysis(500+字,含各竞品战略方向与差异化定位)
5. competitor_analysis.product_comparison(500+字,含核心产品多维度对比:功能/价格/品质)
6. competitor_analysis.marketing_tactics(500+字,含各竞品营销手段/投放策略/促销节奏)
7. competitor_analysis.strength_weakness(500+字,含SWOT深度分析:优势/劣势/机会/威胁)
8. competitor_analysis.market_share(400+字,含份额指数分布/集中度变化/趋势预测,份额一律用指数描述)
9. competitor_analysis.response_prediction(400+字,含竞品可能的反应预测与应对预案)
10. competitor_analysis.benchmarking(400+字,含标杆学习对象/学习要点/落地建议)
11. policy_compliance.risks(600+字,含合规风险分级与应对预案)
12. policy_compliance.requirements(500+字,含具体合规清单与落地动作)
13. policy_compliance.policies(8个,每个含影响分析与行动建议)
14. policy_compliance.impact_analysis(500+字,含各政策对行业的具体影响评估)
15. policy_compliance.compliance_checklist(500+字,含可执行的合规检查清单)
16. policy_compliance.trend_prediction(400+字,含政策趋势预测与提前准备建议)
17. policy_compliance.industry_standards(400+字,含行业标准要求与达标路径)
18. policy_compliance.platform_rules(400+字,含京东平台规则解读与注意事项)
19. policy_compliance.risk_mitigation(500+字,含风险缓解方案与应急预案)
20. policy_compliance.audit_preparation(400+字,含审计准备建议与文档清单)` + industryPromptFooter

// Batch 6: 财务利润与售后服务（financial, after_sales）
const industryBatch6Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"financial|after_sales","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"financial|after_sales","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "financial_analysis": {"category_profit":[{"category":"","gross_margin":"","net_margin":"","cost_breakdown":"","profit_trend":""}],"cost_structure":[{"cost_item":"","share":"","trend":"","optimization":""}],"cost_analysis":"Markdown","profit_forecast":"Markdown","roi_analysis":"Markdown","pricing_strategy":"Markdown","cash_flow":"Markdown","budget_allocation":"Markdown","cost_optimization":"Markdown","break_even":"Markdown","investment_priority":"Markdown"},
  "after_sales_service": {"return_rates":[{"category":"","return_rate":"","exchange_rate":"","main_reasons":""}],"complaint_analysis":"Markdown","service_standards":"Markdown","differentiation":"Markdown","process_optimization":"Markdown","cost_analysis":"Markdown","quality_improvement":"Markdown","customer_satisfaction":"Markdown","risk_management":"Markdown","benchmarking":"Markdown"}
}

【图表分布（16个）】financial 8个(日期指数·利润率line/日期指数·成本压力area/品类利润对比/成本结构/利润趋势/ROI对比/现金流/盈亏平衡) | after_sales 8个(日期指数·服务满意度line/日期指数·退换货率area/退换货率/投诉分布/满意度趋势/服务成本/质量提升/行业对标)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（12个）】financial 6个(品类利润table/成本拆解table/预算分配table/投资优先级rank/盈亏平衡table/现金流table) | after_sales 6个(退换货table/投诉分析table/时效达标rank/服务标准table/质量提升table/行业对标table)
- 排行类至少8行，分布类至少6行，明细类至少10行
- after_sales 时效达标类列表：时效指标一律用 0-100 达标率指数（如 92=优秀/78=待提升），禁止用绝对小时数（24h/48h/72h等）；环节列用文字描述，达标列用指数

【文本详细度要求】
1. financial_analysis.cost_analysis(600+字,含成本结构拆解与优化方向)
2. financial_analysis.profit_forecast(500+字,含分品类利润预测与敏感性分析)
3. financial_analysis.roi_analysis(500+字,含渠道与营销ROI对比与优化建议)
4. financial_analysis.category_profit(8个品类,每个含毛利率%/净利率%/成本拆解/利润趋势,毛利率净利率用百分比数字如"42%")
5. financial_analysis.cost_structure(8项成本结构拆解:采购成本/物流配送/仓储费用/营销推广/平台佣金/人工成本/包装耗材/其他成本,每个含cost_item/share占比%/trend趋势/optimization优化方向,share用百分比数字如"28%")
6. financial_analysis.pricing_strategy(500+字,含定价财务模型:成本加成/竞争定价/价值定价)
7. financial_analysis.cash_flow(500+字,含现金流分析:周转/回款/垫资风险)
8. financial_analysis.budget_allocation(500+字,含预算分配建议:渠道/品类/时间)
9. financial_analysis.cost_optimization(500+字,含成本优化路径:采购/物流/运营/营销)
10. financial_analysis.break_even(400+字,含盈亏平衡分析:阈值/安全边际/敏感因素)
11. financial_analysis.investment_priority(400+字,含投资优先级:ROI排序/资源倾斜)
12. after_sales_service.complaint_analysis(600+字,含投诉类型/根因/处理建议)
13. after_sales_service.service_standards(500+字,含行业标准/对标/提升路径)
14. after_sales_service.differentiation(500+字,含差异化服务方案与落地节奏)
15. after_sales_service.return_rates(8个品类,每个含退换货率与主要原因)
16. after_sales_service.process_optimization(500+字,含流程优化建议:退换货/维修/退款)
17. after_sales_service.cost_analysis(400+字,含售后成本分析:人工/物流/补偿)
18. after_sales_service.quality_improvement(500+字,含质量提升路径:源头/过程/反馈)
19. after_sales_service.customer_satisfaction(500+字,含满意度提升方案:响应/解决/体验)
20. after_sales_service.risk_management(400+字,含风险管理:舆情/投诉升级/法律)
21. after_sales_service.benchmarking(400+字,含行业对标:标杆值/差距/追赶路径)` + industryPromptFooter

// Batch 7: 全国区域营销分析（regional）
const industryBatch7Prompt = industryPromptHeader + `

{
  "charts": [{"id":"","title":"","type":"line|bar|pie|radar|area","category":"regional","description":"","xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}],"unit":""}],
  "data_lists": [{"id":"","title":"","category":"regional","description":"","list_type":"rank|table|timeline","columns":[{"key":"","label":"","type":"text|number|rank|trend|percent|currency|date|tag"}],"rows":[]}],
  "regional_analysis": {"region_profiles":[{"region_name":"华东|华北|东北|华中|华南|西南|西北","provinces":[""],"market_scale":"","consumer_characteristics":"Markdown","channel_preferences":"Markdown","seasonal_peaks":"","growth_potential":"","marketing_strategy":"Markdown"}],"monthly_strategy":[{"month":"1月~12月","national_theme":"","priority_regions":[""],"key_actions":"Markdown","budget_allocation":[{"region":"","share":"","focus":""}],"expected_roi":""}],"summary":"Markdown","market_potential":"Markdown","consumer_differences":"Markdown","logistics_considerations":"Markdown","regional_competitor":"Markdown","channel_strategy":"Markdown","budget_priority":"Markdown","expansion_plan":"Markdown"}
}

【图表分布（8个）】regional 8个(日期指数·区域市场line/日期指数·区域增长area/区域综合雷达/月度热度趋势/市场份额分布/增长潜力对比/消费差异/物流覆盖)
【日期指数图】X轴YYYY-MM-DD(过去30天,至少12点),Y轴0-100指数,xAxis.label="日期",unit="指数"
【数据列表分布（6个）】regional 6个
- 1个rank类: 全国区域热度排行（7大区域,含热度指数/市场规模/增长率/重点城市,至少7行）
- 1个table类: 12个月区域营销方向总览（12行=12个月,列含月份/全国主题/优先区域/预算重点/预期ROI,至少12行）
- 1个table类: 区域市场潜力评估（7行,含区域/规模/增速/饱和度/空间）
- 1个table类: 区域消费差异对比（7行,含区域/客单价/偏好品类/决策特征）
- 1个table类: 区域渠道策略（7行,含区域/主渠道/占比/增长策略）
- 1个rank类: 区域扩张优先级（7行,含区域/优先级/投入/预期回报/风险）
- 排行类至少8行，分布类至少6行，明细类至少10行

【文本详细度要求】
1. regional_analysis.region_profiles(7大区域:华东[上海/江苏/浙江/安徽/福建/江西/山东]/华北[北京/天津/河北/山西/内蒙古]/东北[辽宁/吉林/黑龙江]/华中[河南/湖北/湖南]/华南[广东/广西/海南]/西南[重庆/四川/贵州/云南/西藏]/西北[陕西/甘肃/青海/宁夏/新疆],每个含provinces/market_scale/consumer_characteristics 150+字/channel_preferences 150+字/seasonal_peaks/growth_potential/marketing_strategy 300+字,结合京东站内渠道)
2. regional_analysis.monthly_strategy(12个月1~12月,每个含month/national_theme/priority_regions/key_actions 200+字含具体营销节奏与区域侧重/budget_allocation各区域预算分配含region+share百分比+focus/expected_roi,体现全年营销节奏与区域差异化策略)
3. regional_analysis.summary(400+字,含区域差异总结/全年营销节奏建议/资源分配策略/重点区域优先级)
4. regional_analysis.market_potential(500+字,含各区域市场潜力评估:规模/增速/饱和度/增量空间)
5. regional_analysis.consumer_differences(500+字,含各区域消费差异:客单价/偏好/决策路径/季节性)
6. regional_analysis.logistics_considerations(400+字,含各区域物流考量:覆盖/时效/成本/仓储)
7. regional_analysis.regional_competitor(400+字,含各区域竞争分析:本地品牌/全国品牌/竞争强度)
8. regional_analysis.channel_strategy(400+字,含各区域渠道策略:主渠道/增长渠道/下沉渠道)
9. regional_analysis.budget_priority(400+字,含各区域预算优先级:投入比例/倾斜方向/ROI预期)
10. regional_analysis.expansion_plan(500+字,含区域扩张计划:优先区域/时间节奏/资源需求/风险预案)` + industryPromptFooter

// industryBatches 是 7 批生成任务的元数据，generateIndustryDataAsync 按序遍历。
// Prompt 为代码默认值（启动种子）；运行时通过 PromptKey 从 ai_prompts 表读取可编辑提示词。
var industryBatches = []industryBatch{
	{Index: 0, Name: "基础数据与近期动态", Chapters: []string{"history", "recent"}, Prompt: industryBatch1Prompt, PromptKey: "industry.batch1"},
	{Index: 1, Name: "综合总结与未来建议", Chapters: []string{"summary", "future"}, Prompt: industryBatch2Prompt, PromptKey: "industry.batch2"},
	{Index: 2, Name: "行业商机与广告投放", Chapters: []string{"product", "ad"}, Prompt: industryBatch3Prompt, PromptKey: "industry.batch3"},
	{Index: 3, Name: "用户画像", Chapters: []string{"persona"}, Prompt: industryBatch4Prompt, PromptKey: "industry.batch4"},
	{Index: 4, Name: "竞品分析与政策合规", Chapters: []string{"competitor", "policy"}, Prompt: industryBatch5Prompt, PromptKey: "industry.batch5"},
	{Index: 5, Name: "财务利润与售后服务", Chapters: []string{"financial", "after_sales"}, Prompt: industryBatch6Prompt, PromptKey: "industry.batch6"},
	{Index: 6, Name: "全国区域营销分析", Chapters: []string{"regional"}, Prompt: industryBatch7Prompt, PromptKey: "industry.batch7"},
}

// industryBatchPrompt 返回指定批次的提示词：优先 DB（可编辑），缺失回退代码默认。
// 末尾统一追加 industryBrevityPrompt（输出精简约束），代码默认值与库里可编辑值同时生效。
func industryBatchPrompt(batch industryBatch) string {
	if v := getPrompt(batch.PromptKey); v != "" {
		return v + industryBrevityPrompt
	}
	return batch.Prompt + industryBrevityPrompt
}

// industryFormatWarningPrompt 行业数据重试时的格式警告模板（ai_prompts 表 industry.format-warning 存储）：
// 占位符为上次输出的格式错误原因。
const industryFormatWarningPrompt = "\n\n【格式警告】你上一次的输出存在格式问题（%s）。请严格输出裸 JSON 对象：不要 markdown 代码块、不要任何解释文字或注释；字符串内的换行必须写成 \\n 转义，禁止裸换行；禁止在 JSON 结构位置输出反斜杠或任何多余符号。"

// buildIndustryFormatWarning 构造自愈重试的格式错误反馈（DB 缺失时回退代码默认值）。
func buildIndustryFormatWarning(reason string) string {
	tmpl := getPrompt("industry.format-warning")
	if tmpl == "" {
		tmpl = industryFormatWarningPrompt
	}
	return fmt.Sprintf(tmpl, reason)
}

// cleanLiteralEscapes 递归遍历已解析的 JSON 值，把字符串中字面的
// 反斜杠+n / 反斜杠+t（AI 过度转义 `\\n` 的产物，解析后为两个字符的
// 文本）替换为真实换行/制表符，避免前端把 "\n" 当普通文本渲染。
func cleanLiteralEscapes(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, child := range t {
			t[k] = cleanLiteralEscapes(child)
		}
		return t
	case []interface{}:
		for i, child := range t {
			t[i] = cleanLiteralEscapes(child)
		}
		return t
	case string:
		if strings.Contains(t, `\n`) || strings.Contains(t, `\t`) {
			t = strings.ReplaceAll(t, `\n`, "\n")
			t = strings.ReplaceAll(t, `\t`, "\t")
		}
		return t
	default:
		return v
	}
}

// cleanBatchLiteralEscapes 对单批解析结果 map 的每个值做字面转义清洗，
// 原地替换为清洗后重新序列化的 RawMessage（下游合并/写库/SSE 事件全部受益）。
func cleanBatchLiteralEscapes(batchParsed map[string]json.RawMessage) {
	for k, raw := range batchParsed {
		var val interface{}
		if json.Unmarshal(raw, &val) != nil {
			continue
		}
		cleaned := cleanLiteralEscapes(val)
		if nb, err := json.Marshal(cleaned); err == nil {
			batchParsed[k] = nb
		}
	}
}

// ===== AI 调用 =====

// cleanIndustryJSONText 清理 AI 输出可能的 markdown 代码块包裹、首尾空白，
// 并重建语法合法的 JSON。行业板块各 AI JSON 解析点（行业数据批次/市场指数/
// 京东流量关键词/产品文案等）统一复用。
//
// deprecatedJdProductsReplacer 行业数据输出强制过滤词表：把已停用/已改名的京东产品名
// 替换为当前真实存在的京东渠道或中性词，确保分析结果绝对不出现废弃京东产品名。
var deprecatedJdProductsReplacer = strings.NewReplacer(
	"站外广告（程序化展示，原京东直投已并入该产品）", "搜索推广、京东海投",
	"京东快车", "搜索推广",
	"搜索快车", "搜索推广",
	"快车参考价", "搜索推广参考价",
	"快车", "搜索推广",
	"京东直投", "搜索推广",
	"京东展位", "京东海投",
	"京东无线通", "京东搜索SEO",
	"京易投", "搜索推广",
	"京速推", "搜索推广",
	"购物触点", "京东海投",
	"京商通", "京东会员营销",
	"京挑客", "联盟CPS",
	"程序化展示", "搜索推广",
	"站外广告", "",
)

// industryDeprecatedChannelFilter 应用废弃京东产品名过滤替换，清理 AI 输出残留。
func industryDeprecatedChannelFilter(s string) string {
	return deprecatedJdProductsReplacer.Replace(s)
}

// cleanIndustryJSONText 清理 AI 输出可能的 markdown 代码块包裹、首尾空白，
// 并重建语法合法的 JSON。行业板块各 AI JSON 解析点（行业数据批次/市场指数/
// 京东流量关键词/产品文案等）统一复用。
//
// 策略：合法 JSON 原样返回（零副作用）；非法 JSON 交由 sanitizeAIJSON
// 构造性重建 —— 从原文提取语义重新构造，只产出合法 token 流，输出合法性
// 由构造过程保证（详见 industry_json_sanitize.go），彻底替代旧的
// 枚举式修复 + 报错偏移迭代修补链（错误形态无限，修补无法收敛）。
func cleanIndustryJSONText(text string) string {
	cleanText := strings.TrimSpace(text)
	if strings.HasPrefix(cleanText, "```") {
		if idx := strings.Index(cleanText, "\n"); idx >= 0 {
			cleanText = strings.TrimSpace(cleanText[idx+1:])
		}
		cleanText = strings.TrimSuffix(strings.TrimSpace(cleanText), "```")
		cleanText = strings.TrimSpace(cleanText)
	}
	// 原样可解析 → 直接返回，避免重建副作用
	var probe interface{}
	if json.Unmarshal([]byte(cleanText), &probe) == nil {
		return cleanText
	}
	return sanitizeAIJSON(cleanText)
}

// buildIndustryBatchDoneData 从单批解析结果中提取该批产出的字段，构造 batch_done 事件 data 载荷。
// charts / data_lists 单独聚合到顶层数组（前端按 category 追加合并）。
func buildIndustryBatchDoneData(batch industryBatch, batchParsed map[string]json.RawMessage) (json.RawMessage, error) {
	out := map[string]interface{}{}
	if charts, ok := batchParsed["charts"]; ok {
		var chartArr []json.RawMessage
		if json.Unmarshal(charts, &chartArr) == nil {
			out["chartsJson"] = chartArr
		}
	}
	if lists, ok := batchParsed["data_lists"]; ok {
		var listArr []json.RawMessage
		if json.Unmarshal(lists, &listArr) == nil {
			out["dataListsJson"] = listArr
		}
	}
	// 标量/对象字段按原 JSON key → 前端字段名映射
	scalarMap := map[string]string{
		"metrics":             "metricsJson",
		"history_summary":     "historySummaryText",
		"news":                "newsText",
		"advice":              "adviceJson",
		"product_analysis":    "productAnalysisJson",
		"ad_plan":             "adPlanJson",
		"user_persona":        "userPersonaJson",
		"competitor_analysis": "competitorAnalysisJson",
		"policy_compliance":   "policyComplianceJson",
		"financial_analysis":  "financialAnalysisJson",
		"after_sales_service": "afterSalesServiceJson",
		"regional_analysis":   "regionalAnalysisJson",
		"extra_sections":      "extraSectionsJson",
		"summary":             "summary",
		"trend_judgment":      "trendJudgment",
		"risk_warning":        "riskWarningText",
	}
	for jsonKey, fieldKey := range scalarMap {
		if v, ok := batchParsed[jsonKey]; ok {
			out[fieldKey] = v
		}
	}
	return json.Marshal(out)
}

// ===== 日期与节日事件注入 =====

// industryUserContextPrompt 行业数据生成 user 上下文提示词模板（ai_prompts 表 industry.user-context 存储）：
// 占位符依次为「行业」「日期」「星期」「季节」「临近节点」「历史数据」。
const industryUserContextPrompt = `请为以下行业生成当日行业分析报告（十一大章节）：

【行业】%s
【日期】%s，星期%s
【季节】%s
【临近节点】%s
【历史数据】%s
【广告投放约束】仅限京东平台站内渠道，禁止出现站外平台`

// buildIndustryUserPrompt 构建生成行业报告的 user 上下文提示词。
// historyContext 为往期真实产品/竞品数据（无往期数据时为空串）。
// subIndustry 为可选细分行业（为空时不注入），用于让 AI 分析更精准。
// rankContext 为客户端采集的真实行业榜单上下文（为空时不注入），用于让品牌/商品章节基于真实榜单。
func buildIndustryUserPrompt(industryName, subIndustry, dataDate, historyContext, rankContext string) string {
	t, _ := time.Parse("2006-01-02", dataDate)
	weekday := []string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
	_, month, _ := t.Date()

	// 推算临近节点
	var events []string
	year := t.Year()
	// 七夕（农历，简化为8月19日附近）
	qixi := time.Date(year, 8, 19, 0, 0, 0, 0, time.UTC)
	if d := qixi.Sub(t).Hours() / 24; d > 0 && d <= 30 {
		events = append(events, fmt.Sprintf("距七夕（8月19日）%.0f天，礼赠需求开始上升", d))
	}
	// 开学季
	school := time.Date(year, 9, 1, 0, 0, 0, 0, time.UTC)
	if d := school.Sub(t).Hours() / 24; d > 0 && d <= 40 {
		events = append(events, fmt.Sprintf("距开学季（9月1日）%.0f天", d))
	}
	// 立秋
	liqiu := time.Date(year, 8, 7, 0, 0, 0, 0, time.UTC)
	if d := liqiu.Sub(t).Hours() / 24; d > 0 && d <= 15 {
		events = append(events, fmt.Sprintf("临近立秋（8月7日）%.0f天，换季节点", d))
	}
	// 双11
	double11 := time.Date(year, 11, 11, 0, 0, 0, 0, time.UTC)
	if d := double11.Sub(t).Hours() / 24; d > 0 && d <= 45 {
		events = append(events, fmt.Sprintf("距双11（11月11日）%.0f天", d))
	}
	// 618
	june18 := time.Date(year, 6, 18, 0, 0, 0, 0, time.UTC)
	if d := t.Sub(june18).Hours() / 24; d >= 0 && d <= 30 {
		events = append(events, fmt.Sprintf("618大促刚过去%.0f天", d))
	}

	eventsStr := "无特殊临近节点"
	if len(events) > 0 {
		eventsStr = strings.Join(events, " / ")
	}

	// 季节判断
	season := "未知"
	switch month {
	case 3, 4, 5:
		season = "春季"
	case 6, 7, 8:
		season = "夏季"
	case 9, 10, 11:
		season = "秋季"
	case 12, 1, 2:
		season = "冬季"
	}

	// 历史数据：有往期数据时注入真实上下文，否则标记首次生成
	history := "无（首次生成）"
	if strings.TrimSpace(historyContext) != "" {
		history = "见下方" + historyContext
	}

	basePrompt := getPrompt("industry.user-context")
	if basePrompt == "" {
		basePrompt = industryUserContextPrompt
	}
	prompt := fmt.Sprintf(basePrompt, industryName, dataDate, weekday, season, eventsStr, history)
	// 细分行业单独追加（不依赖 DB 模板占位符数量，避免老模板 %s 缺失导致 %!(EXTRA) 污染）
	if sub := strings.TrimSpace(subIndustry); sub != "" {
		prompt += "\n【细分行业】" + sub
	}
	// 真实行业榜单单独追加：全报告级品牌/商品/店铺来源约束，任何章节不得虚构
	if rc := strings.TrimSpace(rankContext); rc != "" {
		prompt += "\n\n" + rc + "\n【品牌/商品真实性约束（全报告生效，任何章节、图表、列表均适用）】\n" +
			"1. 以上榜单与【本店采集真实数据】为客户端采集的真实行业数据，是本期报告唯一的品牌/店铺/商品事实来源，优先级高于【历史数据】与模型先验知识；\n" +
			"2. 整份报告任何位置出现的品牌名/店铺名/商品名，必须取自本榜单、【本店采集真实数据】或【历史数据】，严禁出现两者之外的任何品牌/商品/店铺名称（包括行业知名品牌）；\n" +
			"3. 榜单未覆盖、但分析中确需指代其他市场参与者时，一律使用「某头部品牌」「某竞品」「部分腰部商家」等泛称，不得具名（此条仅约束正文叙述；竞品监控章节 competitors 数组除外，按第 6 条执行）；\n" +
			"4. 榜单中的价格/销量/份额/指数等指标可直接引用或指数化表述，不得替换为编造数值；\n" +
			"5. charts/data_lists 的图表与列表中品牌/商品/店铺维度取值同样必须来自榜单、【本店采集真实数据】或历史数据；\n" +
			"6. 竞品监控章节 competitors 数组：竞品主体必须从榜单品牌榜/店铺榜（含行竞分析-行业成交TOP店铺）/商品榜的真实实体中选取，【历史数据】仅供补充竞品行为/打法/风格细节；\n" +
			"7. 竞品监控章节 competitors 数组严禁使用「某头部品牌A」「某竞品」等泛称充当竞品主体行——真实主体有几个就输出几个（可为 1~5 个），不得虚构占位行凑数；榜单仅覆盖到本店自身品牌时，competitors 可为空数组，竞品格局改在 analysis 正文以泛称描述。\n" +
			"8. product_analysis.brands 数组由系统用上述榜单的商品榜真实条目「按商品品牌汇总」后填充（同一品牌只出现一行），你一律输出空数组 []；严禁为任何品牌/商品杜撰榜单中不存在的指标（参考价/月销/市场份额/增长率/评分/评价数/卖点等）；product_analysis.summary 等「行业商机」章节的分析文本必须按品牌展开（品牌梯队与份额格局、价格带、上新与增长节奏、机会品牌），同一品牌不得重复叙述、不得逐商品罗列；competitor_analysis.competitors 数组同样由系统用商品榜真实条目填充，你一律输出空数组 []，其分析文本（competitor_analysis.analysis 等）基于商品榜真实商品展开；\n" +
			"9. 【图表数据格式（全批次硬性）】type=line/area 必须同时给出 xAxis.data（日期类至少12点）与 series[].data（长度与 xAxis.data 一致）；type=bar/pie 必须给出 data:[{name,value}]（至少6项）。两种格式不得混用，任何图表的数据数组都不得为空数组 []，也不得输出 0/null/占位文案；引用榜单真实指标时可归一化为 0-100 指数后输出具体数字；\n" +
			"10. 【预测类内容口径】预测与前瞻类内容（未来建议章节的指数预测、市场规模预测、渠道预算结构预测、增长机会排序，以及各章节 ROI/增速预测等）允许并鼓励基于【行业榜单真实数据】与【历史数据】做趋势外推，给出猜想性但具体的数值结论；禁止以“数据不足”“无法预测”为由留空、省略或输出占位符。外推数值需与采集数据量级自洽（指数类 0-100，金额类与榜单成交金额同量级），并在图表 description 或正文中说明外推依据（引用榜单中的具体条目或数值）。"
	}
	return prompt
}

// fetchPriorProductContext 获取指定行业最近的往期真实产品与竞品数据，
// 用于生成「热门选品深度分析」等章节时避免 AI 虚构脱离实际的产品。
// 返回一段可读文本；无往期数据时返回空字符串。
func (a *app) fetchPriorProductContext(userID, industryCode string, limitDays int) string {
	if industryCode == "" {
		return ""
	}
	now := cstNow()
	dateTo := now.Format("2006-01-02")
	dateFrom := now.AddDate(0, 0, -(limitDays + 7)).Format("2006-01-02")
	// 只取该用户自己的往期生成结果（用户数据隔离），避免其他用户报告中的商品/竞品混入提示词
	rows, err := a.db.Query(`SELECT data_date, COALESCE(product_analysis_json,''), COALESCE(competitor_analysis_json,'')
		FROM industry_daily_data
		WHERE generated_by_user_id = ? AND industry_code = ? AND data_date >= ? AND data_date <= ? AND data_date < ? AND generate_status = 'succeeded'
		ORDER BY data_date DESC LIMIT ?`, userID, industryCode, dateFrom, dateTo, dateTo, limitDays)
	if err != nil {
		log.Printf("[industry_async] fetchPriorProductContext 查询失败: %v", err)
		return ""
	}
	defer rows.Close()

	var sb strings.Builder
	count := 0
	for rows.Next() {
		var date string
		var productAna, competitor []byte
		if err := rows.Scan(&date, &productAna, &competitor); err != nil {
			continue
		}
		var products []string
		var pa map[string]interface{}
		if json.Unmarshal(productAna, &pa) == nil {
			// 新口径：product_analysis.brands 品牌汇总行；旧记录仍为 hot_products 商品行。
			if bs, ok := pa["brands"].([]interface{}); ok {
				for _, bi := range bs {
					b, ok := bi.(map[string]interface{})
					if !ok {
						continue
					}
					brand, _ := b["brand"].(string)
					cnt, _ := b["product_count"].(float64)
					gmv, _ := b["gmv"].(string)
					views, _ := b["views"].(string)
					rankChg, _ := b["rank_change"].(string)
					products = append(products, fmt.Sprintf("  - %s（上榜商品数 %d，成交金额：%s，浏览量：%s，排名较上期：%s）",
						brand, int(cnt), gmv, views, rankChg))
				}
			} else if hps, ok := pa["hot_products"].([]interface{}); ok {
				for _, hpi := range hps {
					hp, ok := hpi.(map[string]interface{})
					if !ok {
						continue
					}
					name, _ := hp["name"].(string)
					brand, _ := hp["brand"].(string)
					shop, _ := hp["shop"].(string)
					gmv, _ := hp["gmv"].(string)
					views, _ := hp["views"].(string)
					rankChg, _ := hp["rank_change"].(string)
					products = append(products, fmt.Sprintf("  - %s（品牌：%s，店铺：%s，成交金额：%s，浏览量：%s，排名较上期：%s）",
						name, brand, shop, gmv, views, rankChg))
				}
			}
		}
		var comps []string
		var ca map[string]interface{}
		if json.Unmarshal(competitor, &ca) == nil {
			if cs, ok := ca["competitors"].([]interface{}); ok {
				for _, ci := range cs {
					c, ok := ci.(map[string]interface{})
					if !ok {
						continue
					}
					name, _ := c["name"].(string)
					brand, _ := c["brand"].(string)
					shop, _ := c["shop"].(string)
					gmv, _ := c["gmv"].(string)
					rankChg, _ := c["rank_change"].(string)
					comps = append(comps, fmt.Sprintf("  - %s（品牌：%s，店铺：%s，成交金额：%s，排名较上期：%s）",
						name, brand, shop, gmv, rankChg))
				}
			}
		}
		if len(products) == 0 && len(comps) == 0 {
			continue
		}
		sb.WriteString(fmt.Sprintf("\n【往期 %s】\n热门品牌：\n%s\n竞品：\n%s\n", date, strings.Join(products, "\n"), strings.Join(comps, "\n")))
		count++
	}
	if count == 0 {
		return ""
	}
	header := "以下为本次生成可参考的往期（历史）真实数据（往期品牌汇总/竞品列表同样来自客户端采集的行业商品榜，指标为采集原文）。请基于这些真实存在的品牌与店铺进行分析创作：延续其名称/品牌/店铺与风格组织分析文本，同一品牌不得重复叙述；严禁凭空虚构现实中不存在的品牌、商品与店铺，不得把与行业无关的商品混入，也不得编造榜单中不存在的指标："
	return header + sb.String()
}

// fetchCollectedProductContext 提取该商户最近一次采集日报（flow_daily）中的真实商品行，
// 供「热门选品深度分析」等选品/竞品章节基于真实采集商品生成（而非往期生成结果或 AI 虚构）。
// 数据来源：flow_daily 各页面 structured.dataGroups 中 group 名含「品牌/商品」的数据组
// （如商智「品牌力度分析-行业品牌榜」，含真实商品标题/SKU/在售价/访问指标）。
// 返回可读文本；无可解析商品行时返回空字符串。
func (a *app) fetchCollectedProductContext(merchantID string) string {
	if merchantID == "" {
		return ""
	}
	var rawJSON []byte
	var factDate string
	err := a.db.QueryRow(`SELECT fact_date, COALESCE(raw_json,'') FROM merchant_daily_data
		WHERE merchant_id = ? AND source_type = 'flow_daily'
		ORDER BY fact_date DESC LIMIT 1`, merchantID).Scan(&factDate, &rawJSON)
	if err != nil {
		if err.Error() != "sql: no rows in result set" {
			log.Printf("[industry_async] fetchCollectedProductContext 查询失败: %v", err)
		}
		return ""
	}

	var flow struct {
		Pages []struct {
			PageType   string `json:"pageType"`
			Structured *struct {
				DataGroups []struct {
					Group string `json:"group"`
					Items []struct {
						Name  string `json:"name"`
						Unit  string `json:"unit"`
						Value string `json:"value"`
					} `json:"items"`
				} `json:"dataGroups"`
			} `json:"structured"`
		} `json:"pages"`
	}
	if json.Unmarshal(rawJSON, &flow) != nil {
		return ""
	}

	var sb strings.Builder
	count := 0
	for _, pg := range flow.Pages {
		if pg.Structured == nil {
			continue
		}
		for _, g := range pg.Structured.DataGroups {
			// 只取行业品牌榜/商品榜类数据组（真实商品行），跳过自店概况等指标组
			if !strings.Contains(g.Group, "品牌") && !strings.Contains(g.Group, "商品") {
				continue
			}
			var lines []string
			for _, it := range g.Items {
				name := strings.TrimSpace(it.Name)
				if name == "" {
					continue
				}
				if v := strings.TrimSpace(it.Value); v != "" {
					name = fmt.Sprintf("%s（主指标：%s%s）", name, v, strings.TrimSpace(it.Unit))
				}
				lines = append(lines, "  - "+name)
				count++
				if count >= 20 {
					break
				}
			}
			if len(lines) == 0 {
				continue
			}
			sb.WriteString(fmt.Sprintf("\n【%s｜页面：%s】\n%s\n", g.Group, pg.PageType, strings.Join(lines, "\n")))
		}
		if count >= 20 {
			break
		}
	}
	if count == 0 {
		return ""
	}
	header := fmt.Sprintf("\n【本店采集真实数据】数据日期 %s（取自 flow_daily 归类页中与本店商品/品牌相关的真实数据组，商品标题/SKU/在售价/访问指标均为采集真实值）：\n"+
		"注意：以上是本店（自身店铺）数据，不是行业榜单；行业热销商品与竞品一律以【行业榜单真实数据】中的商品榜/店铺榜为准，不得把本店数据当作行业热销商品或竞品。\n", factDate)
	return header + sb.String()
}

// ===== HTTP 处理器 =====

func (a *app) handleIndustryCatalog(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	items, err := a.listIndustryCatalog()
	if err != nil {
		log.Printf("[industry_catalog] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"catalog": items})
}

func (a *app) handleIndustryBind(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		IndustryCode string `json:"industryCode"`
		IndustryName string `json:"industryName"` // 可选：自定义行业时由前端传入
		SubIndustry  string `json:"subIndustry"`  // 可选：细分行业，让 AI 分析更精准
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "无效的请求体", 40001)
		return
	}
	if strings.TrimSpace(req.IndustryCode) == "" {
		writeError(w, http.StatusBadRequest, "请选择行业", 40001)
		return
	}

	// 检查是否已绑定
	existing, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_bind] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if existing != nil {
		// 已绑定 → 仅"全类目数据"权限用户允许切换行业，其余拒绝
		if !user.HasAllCategories {
			writeError(w, http.StatusForbidden, "您已绑定行业，绑定后不可更改", 40003)
			return
		}
		// 切换到相同行业无需操作
		if existing.IndustryCode == req.IndustryCode {
			writeSuccess(w, map[string]interface{}{"binding": existing, "switched": false})
			return
		}
	}

	// 查行业名：先查 catalog（预设类目），找不到则用前端传入的 industryName（自定义行业）
	var industryName string
	err = a.db.QueryRow(`SELECT industry_name FROM industry_catalog WHERE industry_code = ? AND is_active = 1`, req.IndustryCode).Scan(&industryName)
	if err == sql.ErrNoRows {
		// 不在预设类目中 → 视为自定义行业
		// 自定义行业的 industryCode 形如 "CUSTOM_内衣"，industryName 用前端传入值
		customName := strings.TrimSpace(req.IndustryName)
		if customName == "" {
			// 前端未传 industryName → 从 industryCode 中提取（兜底）
			customName = strings.TrimPrefix(req.IndustryCode, "CUSTOM_")
		}
		if customName == "" {
			writeError(w, http.StatusBadRequest, "自定义行业名称不能为空", 40001)
			return
		}
		if len([]rune(customName)) > 30 {
			writeError(w, http.StatusBadRequest, "行业名称不能超过 30 个字", 40001)
			return
		}
		industryName = customName
	} else if err != nil {
		log.Printf("[industry_bind] 查询行业失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	now := time.Now().UTC().Format("2006-01-02 15:04:05")

	// 已绑定且拥有全类目权限 → 更新现有绑定（行业切换），并重置当日数据缓存
	if existing != nil {
		if _, err := a.db.Exec(`UPDATE user_industry_bindings SET industry_code = ?, industry_name = ?, sub_industry = ?, bound_at = ? WHERE user_id = ?`,
			req.IndustryCode, industryName, strings.TrimSpace(req.SubIndustry), now, user.ID); err != nil {
			log.Printf("[industry_bind] 切换行业失败：%v", err)
			writeError(w, http.StatusInternalServerError, "切换行业失败", 50001)
			return
		}
		log.Printf("[industry_bind] 用户 %s 切换行业：%s(%s) → %s(%s)",
			user.ID, existing.IndustryCode, existing.IndustryName, req.IndustryCode, industryName)

		// 重置当日数据缓存：清除该用户当日请求记录 + 本人新行业当日数据，使切换后可重新生成
		// （用户数据隔离：只删本人记录，不影响同行业其他用户的数据）
		today := cstNow().Format("2006-01-02")
		delReq, err := a.db.Exec(`DELETE FROM user_industry_daily_requests WHERE user_id = ? AND request_date = ?`, user.ID, today)
		if err != nil {
			log.Printf("[industry_bind] 清除用户当日请求记录失败：%v", err)
		} else if n, _ := delReq.RowsAffected(); n > 0 {
			log.Printf("[industry_bind] 已清除用户 %s 当日(%s)请求记录 %d 条", user.ID, today, n)
		}
		delData, err := a.db.Exec(`DELETE FROM industry_daily_data WHERE generated_by_user_id = ? AND industry_code = ? AND data_date = ?`, user.ID, req.IndustryCode, today)
		if err != nil {
			log.Printf("[industry_bind] 清除新行业当日数据缓存失败：%v", err)
		} else if n, _ := delData.RowsAffected(); n > 0 {
			log.Printf("[industry_bind] 已清除行业 %s 当日(%s)数据缓存 %d 条", req.IndustryCode, today, n)
		}

		binding := userIndustryBinding{
			ID:           existing.ID,
			UserID:       user.ID,
			MerchantID:   user.MerchantID,
			IndustryCode: req.IndustryCode,
			IndustryName: industryName,
			SubIndustry:  strings.TrimSpace(req.SubIndustry),
			BoundAt:      now,
		}
		writeSuccess(w, map[string]interface{}{
			"binding":    binding,
			"switched":   true,
			"cacheReset": true,
			"resetDate":  today,
			"message":    "行业已切换，当日数据缓存已重置，可重新生成报告",
		})
		return
	}

	// 首次绑定 → INSERT
	bindingID, err := industryBindingID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ID生成失败", 50001)
		return
	}
	binding := userIndustryBinding{
		ID:           bindingID,
		UserID:       user.ID,
		MerchantID:   user.MerchantID,
		IndustryCode: req.IndustryCode,
		IndustryName: industryName,
		SubIndustry:  strings.TrimSpace(req.SubIndustry),
		BoundAt:      now,
	}
	if err := a.createUserIndustryBinding(binding); err != nil {
		log.Printf("[industry_bind] 创建绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "绑定失败", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"binding": binding, "switched": false})
}

func (a *app) handleIndustryBinding(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_binding] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{"binding": nil})
		return
	}
	writeSuccess(w, map[string]interface{}{"binding": binding})
}

// handleIndustrySetSubIndustry 保存用户的细分行业（不改动行业本身）。
// 已绑定用户照常更新；未绑定用户（客户端选好类目但平台还没有行业绑定）按京东类目名
// 自动建档（industry_code = industry_name，与 collect_binding 的「按店铺类目录入」口径一致），
// 否则用户 web 端行业数据页会一直提示「联系客服协助设置行业与细分行业」。
func (a *app) handleIndustrySetSubIndustry(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		SubIndustry  string `json:"subIndustry"`  // 细分行业（客户端类目路径叶子，如「炒锅」）
		IndustryName string `json:"industryName"` // 可选：行业名（客户端类目路径首段，如「烹饪锅具」）
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "无效的请求体", 40001)
		return
	}
	sub := strings.TrimSpace(req.SubIndustry)
	if len([]rune(sub)) > 50 {
		writeError(w, http.StatusBadRequest, "细分行业不能超过 50 个字", 40001)
		return
	}
	existing, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_sub] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if existing == nil {
		industry := strings.TrimSpace(req.IndustryName)
		if industry == "" {
			industry = sub
		}
		if industry == "" {
			writeError(w, http.StatusBadRequest, "请提供行业或细分行业", 40001)
			return
		}
		if len([]rune(industry)) > 50 {
			writeError(w, http.StatusBadRequest, "行业名称不能超过 50 个字", 40001)
			return
		}
		bid, err := industryBindingID()
		if err != nil {
			log.Printf("[industry_sub] 生成绑定 ID 失败：%v", err)
			writeError(w, http.StatusInternalServerError, "创建失败", 50001)
			return
		}
		b := userIndustryBinding{
			ID:           bid,
			UserID:       user.ID,
			MerchantID:   user.MerchantID,
			IndustryCode: truncateString(industry, 64),
			IndustryName: truncateString(industry, 100),
			SubIndustry:  truncateString(sub, 100),
			BoundAt:      time.Now().Format("2006-01-02 15:04:05"),
		}
		if err := a.createUserIndustryBinding(b); err != nil {
			log.Printf("[industry_sub] 自动创建行业绑定失败：%v", err)
			writeError(w, http.StatusInternalServerError, "创建失败", 50001)
			return
		}
		log.Printf("[industry_sub] 用户 %s 按类目自动创建行业绑定：%q / %q", user.ID, b.IndustryName, b.SubIndustry)
		writeSuccess(w, map[string]interface{}{"binding": b, "created": true})
		return
	}
	industry := strings.TrimSpace(req.IndustryName)
	if industry != "" && industry != existing.IndustryName {
		// 客户端每次采集前都会按本机类目提交：以客户端类目为准同步更新行业与细分行业
		//（行业 code 与行业名同值，保持与「按京东类目建档」一致口径）
		if _, err := a.db.Exec(`UPDATE user_industry_bindings SET industry_code = ?, industry_name = ?, sub_industry = ?, bound_at = ? WHERE user_id = ?`,
			truncateString(industry, 64), truncateString(industry, 100),
			truncateString(sub, 100), time.Now().Format("2006-01-02 15:04:05"), user.ID); err != nil {
			log.Printf("[industry_sub] 更新行业与细分行业失败：%v", err)
			writeError(w, http.StatusInternalServerError, "更新失败", 50001)
			return
		}
		existing.IndustryCode = truncateString(industry, 64)
		existing.IndustryName = truncateString(industry, 100)
		existing.SubIndustry = truncateString(sub, 100)
		log.Printf("[industry_sub] 用户 %s 按客户端类目更新行业与细分行业：%q / %q", user.ID, industry, sub)
		writeSuccess(w, map[string]interface{}{"binding": existing, "updated": true})
		return
	}
	if _, err := a.db.Exec(`UPDATE user_industry_bindings SET sub_industry = ? WHERE user_id = ?`, sub, user.ID); err != nil {
		log.Printf("[industry_sub] 更新细分行业失败：%v", err)
		writeError(w, http.StatusInternalServerError, "更新失败", 50001)
		return
	}
	log.Printf("[industry_sub] 用户 %s 更新细分行业：%q", user.ID, sub)
	existing.SubIndustry = sub
	writeSuccess(w, map[string]interface{}{"binding": existing})
}

// kickoffIndustryRegenerate 全类目权限用户「刷新今日数据」：强制全量覆盖重新生成今日行业数据
// （流式 7 批 + SSE），并联动重建市场指数、清除关键词缓存；不重复扣当日额度。
func (a *app) kickoffIndustryRegenerate(d *industryDailyData, binding *userIndustryBinding, user *merchantUser, dataDate string) {
	a.updateIndustryDataStatus(d.ID, "generating", "")
	log.Printf("[industry_generate] 全类目权限用户 %s 触发重新生成 dataID=%s industry=%s date=%s", user.ID, d.ID, binding.IndustryCode, dataDate)
	go func() {
		// ① 行业数据报告（7 批流式 + SSE 推送）
		a.generateIndustryDataAsync(d.ID, binding, user, dataDate)
		// ② 联动重新生成市场指数今日数据（删除缓存 + DeepSeek 重生成；实时模拟器 30s 内自动跟随新基准）
		if err := a.regenerateMarketIndexToday(user.ID, binding.IndustryCode, binding.IndustryName); err != nil {
			log.Printf("[industry_generate] 联动重新生成市场指数失败 industry=%s: %v", binding.IndustryCode, err)
		} else {
			log.Printf("[industry_generate] 联动重新生成市场指数完成 industry=%s", binding.IndustryCode)
		}
		// ③ 清除省域关键词缓存（按用户隔离键；下次访问对应页面时重新调用 DeepSeek 生成）
		if err := a.deleteSetting("region_kw_" + user.ID + "_" + binding.IndustryCode); err != nil {
			log.Printf("[industry_generate] 清除关键词缓存失败: %v", err)
		}
	}()
}

func (a *app) handleIndustryDataGenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_generate] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if binding == nil {
		writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
		return
	}
	// 行业冲突时以采集数据为准：商户最近一次采集快照的行业（商智后台「我的行业」）
	// 与平台绑定不一致时，报告主题/榜单/历史数据均按采集行业执行（虚拟绑定，不改写绑定表）。
	binding = a.effectiveIndustryBinding(binding)

	dataDate := cstNow().Format("2006-01-02")
	now := time.Now().UTC().Format("2006-01-02 15:04:05")

	// ① 查该用户当日是否已调用过（计费判断）
	userReq, err := a.getUserIndustryDailyRequest(user.ID, binding.IndustryCode, dataDate)
	if err != nil {
		log.Printf("[industry_generate] 查询调用记录失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if userReq != nil {
		// 今日已调用过 → 查数据状态
		data, err := a.getIndustryDailyDataByID(userReq.DataID)
		if err != nil {
			log.Printf("[industry_generate] 查询数据失败：%v", err)
			writeError(w, http.StatusInternalServerError, "查询失败", 50001)
			return
		}
		if data != nil && data.GeneratedByUserID != user.ID {
			// 归属校验（用户数据隔离）：当日请求记录若指向他人生成的旧共享记录
			//（迁移期残留），忽略该记录，继续走下方本人数据分支
			log.Printf("[industry_generate] 用户 %s 当日请求指向他人记录 dataID=%s（owner=%s），忽略并走本人数据",
				user.ID, userReq.DataID, data.GeneratedByUserID)
			userReq = nil
		} else if data == nil {
			writeError(w, http.StatusNotFound, "数据不存在", 40004)
			return
		}
	}
	if userReq != nil {
		data, _ := a.getIndustryDailyDataByID(userReq.DataID)
		// 数据仍在生成中 → 返回 generating 状态（不重复扣额度）
		if data != nil && data.GenerateStatus == "generating" {
			writeSuccess(w, map[string]interface{}{
				"data":        nil,
				"status":      "generating",
				"charged":     false,
				"isGenerator": true,
				"dataId":      userReq.DataID,
				"message":     "行业数据正在生成中，请稍候",
			})
			return
		}
		// 数据生成失败 → 允许用户重新触发（不重复扣额度，因为用户当日已扣过）
		if data != nil && data.GenerateStatus == "failed" {
			// 生成权以数据库状态为准抢占：并发/多端重复触发时只有一个请求能拿到 claimed=true。
			realID, claimed, cerr := a.claimIndustryGeneration(user.ID, user.MerchantID, binding.IndustryCode, dataDate, data.ID, now)
			if cerr != nil {
				log.Printf("[industry_generate] 抢占重新生成权失败：%v", cerr)
				writeError(w, http.StatusInternalServerError, "存储失败", 50001)
				return
			}
			if realID == "" {
				realID = data.ID
			}
			if !claimed {
				// 已有并发任务抢到生成权 → 直接复用，不再启动第二个 goroutine。
				writeSuccess(w, map[string]interface{}{
					"data":        nil,
					"status":      "generating",
					"charged":     false,
					"isGenerator": true,
					"dataId":      realID,
					"message":     "已有生成任务进行中，请稍候",
				})
				return
			}
			go a.generateIndustryDataAsync(realID, binding, user, dataDate)
			writeSuccess(w, map[string]interface{}{
				"data":        nil,
				"status":      "generating",
				"charged":     false, // 不再重复扣额度
				"isGenerator": true,
				"dataId":      realID,
				"message":     "正在重新生成行业数据，请稍候",
			})
			return
		}
		// 数据已就绪 → 权限用户（全类目数据）强制重新生成，覆盖今日报告（不重复扣额度）；普通用户返回缓存数据
		if data != nil && data.GenerateStatus == "succeeded" {
			if user.HasAllCategories {
				a.kickoffIndustryRegenerate(data, binding, user, dataDate)
				writeSuccess(w, map[string]interface{}{
					"data":        nil,
					"status":      "generating",
					"charged":     false, // 当日已扣过额度，重新生成不重复扣减
					"isGenerator": true,
					"dataId":      data.ID,
					"message":     "正在重新生成今日行业数据（含市场指数与流量关键词），请稍候",
				})
				return
			}
			// 已生成本人数据 → 直接返回，不扣额度
			writeSuccess(w, map[string]interface{}{
				"data":        data,
				"charged":     false,
				"isGenerator": true,
				"message":     "今日已生成过该行业数据，本次不重复扣减额度",
			})
			return
		}
		// 数据状态异常（记录缺失等）→ 继续走下方本人数据分支重新创建
		userReq = nil
	}

	// ② 首次调用 → 查该用户当日数据（用户数据隔离：报告按用户隔离，不再同行业共享）
	existing, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, dataDate)
	if err != nil {
		log.Printf("[industry_generate] 查询用户行业数据失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	if existing != nil && existing.GenerateStatus == "succeeded" {
		// 已有本人当日数据
		if user.HasAllCategories {
			// 全类目权限：「刷新今日数据」→ 强制覆盖重新生成今日行业数据（不重复扣当日额度）
			a.recordUserIndustryRequest(user, binding, dataDate, existing.ID, true, 0, "0")
			a.kickoffIndustryRegenerate(existing, binding, user, dataDate)
			writeSuccess(w, map[string]interface{}{
				"data":        nil,
				"status":      "generating",
				"charged":     false,
				"isGenerator": true,
				"dataId":      existing.ID,
				"message":     "正在重新生成今日行业数据（含市场指数与流量关键词），请稍候",
			})
			return
		}
		// 普通用户 → 返回本人当日数据（额度已在生成任务中按本人扣减）
		a.recordUserIndustryRequest(user, binding, dataDate, existing.ID, true, 0, "0")
		writeSuccess(w, map[string]interface{}{
			"data":        existing,
			"charged":     true,
			"isGenerator": true,
			"message":     "已生成今日行业数据",
		})
		return
	}

	if existing != nil && existing.GenerateStatus == "generating" {
		// 本人当日数据正在生成中 → 记录调用并返回 generating 状态
		a.recordUserIndustryRequest(user, binding, dataDate, existing.ID, true, 0, "0")
		writeSuccess(w, map[string]interface{}{
			"data":        nil,
			"status":      "generating",
			"charged":     true,
			"isGenerator": true,
			"dataId":      existing.ID,
			"message":     "行业数据正在生成中，请稍候",
		})
		return
	}

	// ③ 无数据或上次失败 → 插入 generating 记录，启动后台异步生成
	// 采集驱动前置检查：该用户需已有自己采集的真实榜单快照，否则引导先完成采集。
	if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
		writeError(w, http.StatusBadRequest, "请先在客户端完成采集后再进行分析", 40001)
		return
	}
	dataID, _ := industryID()
	// 生成权原子占位（以数据库唯一键 + 状态为准）：命中唯一键时回读真实主键，
	// 后续所有状态回写都用 realID，避免「内存新 id 命中 0 行」导致记录永久停在 generating。
	realID, claimed, cerr := a.claimIndustryGeneration(user.ID, user.MerchantID, binding.IndustryCode, dataDate, dataID, now)
	if cerr != nil {
		log.Printf("[industry_generate] 抢占生成权失败：%v", cerr)
		writeError(w, http.StatusInternalServerError, "存储失败", 50001)
		return
	}
	if realID == "" {
		log.Printf("[industry_generate] 抢占生成权后回读记录为空，降级使用内存 id=%s", dataID)
		realID = dataID
	}
	if !claimed {
		// 并发重复触发（双击 / 多端 / 自动+手动叠加）：已有生成任务，直接复用，不再新建。
		a.recordUserIndustryRequest(user, binding, dataDate, realID, true, 0, "0")
		writeSuccess(w, map[string]interface{}{
			"data":        nil,
			"status":      "generating",
			"charged":     false,
			"isGenerator": true,
			"dataId":      realID,
			"message":     "已有生成任务进行中，请稍候",
		})
		return
	}
	dataID = realID

	// 记录用户调用（作为生成者，预扣额度）
	a.recordUserIndustryRequest(user, binding, dataDate, dataID, true, 0, "0")

	// 启动后台生成（goroutine，不阻塞 HTTP 响应）
	go a.generateIndustryDataAsync(dataID, binding, user, dataDate)

	writeSuccess(w, map[string]interface{}{
		"data":        nil,
		"status":      "generating",
		"charged":     true,
		"isGenerator": true,
		"dataId":      dataID,
		"message":     "已开始生成今日行业数据",
	})
}

// recordUserIndustryRequest 记录用户每日行业数据调用（计费记录）
func (a *app) recordUserIndustryRequest(user *merchantUser, binding *userIndustryBinding, dataDate, dataID string, isGenerator bool, tokensUsed int, costStr string) {
	reqID, _ := industryRequestID()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	userReqRecord := userIndustryDailyRequest{
		ID:            reqID,
		UserID:        user.ID,
		MerchantID:    user.MerchantID,
		IndustryCode:  binding.IndustryCode,
		RequestDate:   dataDate,
		DataID:        dataID,
		IsGenerator:   boolToInt(isGenerator),
		TokensUsed:    tokensUsed,
		EstimatedCost: costStr,
		Charged:       1,
		RequestedAt:   now,
	}
	if err := a.createUserIndustryDailyRequest(userReqRecord); err != nil {
		log.Printf("[industry_generate] 写入调用记录失败：%v", err)
	}
}

// updateIndustryDataStatus 更新行业数据生成状态。
// 失败态统一走 markIndustryDataFailed：只允许 generating → failed，避免并发下把已完成结果覆盖成 failed。
func (a *app) updateIndustryDataStatus(dataID, status, errMsg string) {
	if status == "failed" {
		a.markIndustryDataFailed(dataID, errMsg)
		return
	}
	res, err := a.db.Exec(`UPDATE industry_daily_data SET generate_status = ?, error_message = ? WHERE id = ?`, status, errMsg, dataID)
	if err != nil {
		log.Printf("[industry_async] 更新状态失败：%v", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		log.Printf("[industry_async] 告警：dataID=%s 状态更新为 %s 时影响 0 行（记录不存在或状态未变化）", dataID, status)
	}
}

// markIndustryDataFailed 仅把仍处于 generating 的记录置为 failed（原子守卫），
// 影响 0 行时打告警日志，避免状态回写静默失败、记录永久停在 generating。
func (a *app) markIndustryDataFailed(dataID, errMsg string) {
	res, err := a.db.Exec(`UPDATE industry_daily_data SET generate_status = 'failed', error_message = ? WHERE id = ? AND generate_status = 'generating'`, errMsg, dataID)
	if err != nil {
		log.Printf("[industry_async] 置失败状态出错 dataID=%s：%v", dataID, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		log.Printf("[industry_async] 告警：dataID=%s 置为 failed 未生效（当前状态已不是 generating），已忽略本次写入", dataID)
	}
}

// industryGenMarker 记录某 dataID 当前生成到的批次（仅存内存，随进程存活）。
// 用途：SSE 连接（含断线重连）建立时补发 batch_start，避免「订阅早于事件发射」
// 导致 batch_start 丢失、前端永远停在「正在准备生成…」。
type industryGenMarker struct {
	BatchIndex int
	BatchName  string
	Chapters   []string
	StartedAt  time.Time
}

// cleanupStaleIndustryGenerating 服务启动时清理上次运行遗留的 generating 记录。
// 生成 goroutine 不跨进程重启存活，遗留的 generating 会让前端 SSE 与轮询兜底永远等待。
func (a *app) cleanupStaleIndustryGenerating() {
	res, err := a.db.Exec(
		`UPDATE industry_daily_data SET generate_status = 'failed', error_message = '服务重启导致生成中断，请重新生成' WHERE generate_status = 'generating'`)
	if err != nil {
		log.Printf("[industry_async] 启动清理 generating 僵尸状态失败：%v", err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		log.Printf("[industry_async] 启动清理：已将 %d 条遗留 generating 记录标记为 failed", n)
	}
	// 细分行业分析同源处理
	if res2, err2 := a.db.Exec(
		`UPDATE sub_industry_analysis SET generate_status = 'failed', error_message = '服务重启导致生成中断，请重新生成' WHERE generate_status = 'generating'`); err2 == nil {
		if n2, _ := res2.RowsAffected(); n2 > 0 {
			log.Printf("[sub_analysis] 启动清理：已将 %d 条遗留 generating 记录标记为 failed", n2)
		}
	}
}

// startIndustryZombieSweeper 运行期僵尸巡检（启动清理之外的第二道保险，每分钟扫描一次）。
// 生成 goroutine 不跨进程存活，异常/竞态下可能留下 generating 记录无人收口，
// 前端 SSE 与轮询就会一直等待。这里按「记录维度」扫描：内存中既无生成锁、也无批次标记、
// 且已超过 industryZombieThreshold 仍未完成的 generating 记录，自动置 failed 并写可读原因。
func (a *app) startIndustryZombieSweeper(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.sweepIndustryZombies()
			}
		}
	}()
}

// industryZombieThreshold 判定僵尸的静默阈值；远大于单批 AI 调用的超时时间，避免误杀正常批次。
const industryZombieThreshold = 10 * time.Minute

func (a *app) sweepIndustryZombies() {
	rows, err := a.db.Query(`SELECT id, COALESCE(generated_at, '') FROM industry_daily_data WHERE generate_status = 'generating'`)
	if err != nil {
		log.Printf("[industry_async] 僵尸巡检查询失败：%v", err)
		return
	}
	defer rows.Close()
	type zombieRow struct{ id, generatedAt string }
	var list []zombieRow
	for rows.Next() {
		var z zombieRow
		if err := rows.Scan(&z.id, &z.generatedAt); err != nil {
			continue
		}
		list = append(list, z)
	}
	for _, z := range list {
		// 内存中仍有生成锁 / 批次标记 / 刚启动的协程 → 正在正常生成，跳过（不误杀）。
		if _, ok := a.industryGenLocks.Load(z.id); ok {
			continue
		}
		if _, ok := a.industryGenMarkers.Load(z.id); ok {
			continue
		}
		if v, ok := a.industryGenStartedAt.Load(z.id); ok {
			if started, _ := v.(time.Time); time.Since(started) < industryZombieThreshold {
				continue
			}
		}
		if startedAt, err := parseMySQLDatetimeUTC(z.generatedAt); err == nil {
			if time.Since(startedAt) < industryZombieThreshold {
				continue
			}
		}
		log.Printf("[industry_async] 僵尸巡检：dataID=%s 无生成协程且长时间无进度，自动置为 failed", z.id)
		a.markIndustryDataFailed(z.id, "生成任务已中断（长时间无进度），请重新生成")
	}
}

// parseMySQLDatetimeUTC 兼容 "2006-01-02 15:04:05" 与 RFC3339 两种落库格式。
func parseMySQLDatetimeUTC(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty datetime")
	}
	s = strings.Replace(s, "T", " ", 1)
	s = strings.TrimSuffix(s, "Z")
	if len(s) > 19 {
		s = s[:19]
	}
	return time.ParseInLocation("2006-01-02 15:04:05", s, time.UTC)
}

// generateIndustryDataAsync 后台异步调用 DeepSeek 生成行业数据（不阻塞 HTTP 响应）。
//
// 流式传输实现（详见《行业数据流式传输实现方案.md》）：
//   - 将原 3 批拆为 6 批，每批独立调用 DeepSeek（stream:true，内置总时长 + 空闲超时安全阀）；
//   - 通过 industryProgressHub 实时推送 batch_start / batch_progress / batch_done / complete / error 事件；
//   - hub 按 dataID 键，使生成者与同行业查看者都能订阅到同一条进度流；
//   - 单批调用超时（供应商挂起）返回 retryable，换 key/换模型重试；全部失败则任务标记 failed 可重新生成；
//   - 同一 dataID 同一时间仅允许一个生成 goroutine（industryGenLocks 并发保护）。
func (a *app) generateIndustryDataAsync(dataID string, binding *userIndustryBinding, user *merchantUser, dataDate string) {
	// 并发保护：同一 dataID 同一时间只允许一个生成 goroutine。
	// 防止 HTTP 层竞态（如 generating 状态尚未写库时的并发重复触发）导致多个 goroutine
	// 同时调用 DeepSeek、重复扣费、事件流混乱。
	if _, loaded := a.industryGenLocks.LoadOrStore(dataID, struct{}{}); loaded {
		log.Printf("[industry_async] dataID=%s 已有生成任务在运行，跳过本次重复触发", dataID)
		return
	}
	defer a.industryGenLocks.Delete(dataID)

	// 记录本次生成协程启动时间：运行期僵尸巡检据此跳过「刚启动、尚未写入批次标记」的窗口。
	a.industryGenStartedAt.Store(dataID, time.Now())
	defer a.industryGenStartedAt.Delete(dataID)

	// 生成结束（含 panic）后清除当前批次标记；SSE 重连不再补发 batch_start
	defer a.industryGenMarkers.Delete(dataID)

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[industry_async] panic: %v", r)
			a.updateIndustryDataStatus(dataID, "failed", fmt.Sprintf("内部错误: %v", r))
			a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: fmt.Sprintf("内部错误: %v", r)})
		}
	}()

	log.Printf("[industry_async] 开始生成行业数据：%s/%s by user=%s", binding.IndustryCode, dataDate, user.ID)

	// 实时任务并发锁：同一记录同时只允许一个生成任务（全量生成与章节重算互斥）
	industryTaskRunning.Store(dataID, true)
	defer industryTaskRunning.Delete(dataID)

	// 采集驱动前置检查（防御）：该行业需已有客户端采集的真实榜单快照，否则失败并引导先采集。
	// HTTP 层（handleIndustryDataGenerate 首次调用分支）已做引导；此处覆盖 failed 重试/全类目重生成路径。
	if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
		msg := "请先在客户端完成采集后再进行分析"
		log.Printf("[industry_async] dataID=%s %s", dataID, msg)
		a.updateIndustryDataStatus(dataID, "failed", msg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: msg})
		return
	}

	userPrompt := buildIndustryUserPrompt(binding.IndustryName, binding.SubIndustry, dataDate, "", "")
	// 往期真实产品/竞品数据（仅本人往期生成结果，供选品/竞品相关批次注入，避免 AI 虚构脱离实际的产品）
	historyContext := a.fetchPriorProductContext(user.ID, binding.IndustryCode, 5)
	// 本人采集的真实行业榜单上下文（供品牌/商品/店铺章节注入，替代 AI 互联网信息）
	rankContext := a.fetchIndustryRankContext(binding.MerchantID, binding.IndustryCode)
	// 采集日报中的真实商品行（品牌力度分析-行业品牌榜等，真实SKU标题/在售价/访问指标），
	// 与榜单同级注入选品/竞品批次，让热门选品直接基于真实采集商品生成
	if pc := a.fetchCollectedProductContext(binding.MerchantID); pc != "" {
		rankContext += "\n" + pc
	}

	// 累计合并容器：标量/对象字段按 JSON key 收集，charts/data_lists 按批追加
	merged := map[string]json.RawMessage{}
	var allCharts, allDataLists []json.RawMessage
	var totalPrompt, totalCompletion, totalTotal int
	var totalCost float64
	firstModel := ""

	// ② 并发执行各批次：全部批次一波打出去，减少分波叠加的等待。
	// 2026-12-01：并发上限原写死 4，7 批只能跑两波（4+3），单轮 119s 里约一半时间
	// 在等第二波。改为默认放满全部批次（一波跑完），可用 INDUSTRY_BATCH_CONCURRENCY
	// 降档回退（DeepSeek 侧限流或配额竞争加剧时设 4）。
	// hub.emit / industryGenMarkers 均为线程安全；各批结果暂存 results（按下标索引），
	// 全部结束后由主协程按批次顺序串行合并 merged / charts / data_lists 与 token 累计，
	// 从而无需对共享累计容器加锁，且保持 charts/data_lists 的顺序稳定。
	results := make([]*industryBatchRunResult, len(industryBatches))
	var batchWg sync.WaitGroup
	batchLimit := envIntOr("INDUSTRY_BATCH_CONCURRENCY", len(industryBatches))
	if batchLimit < 1 {
		batchLimit = 1
	}
	if batchLimit > len(industryBatches) {
		batchLimit = len(industryBatches)
	}
	log.Printf("[industry_async] 批次并发上限=%d，共 %d 批", batchLimit, len(industryBatches))
	batchSem := make(chan struct{}, batchLimit)
	for _, batch := range industryBatches {
		batchWg.Add(1)
		go func(b industryBatch) {
			defer batchWg.Done()
			batchSem <- struct{}{}
			defer func() { <-batchSem }()
			results[b.Index] = a.processIndustryBatch(b, dataID, binding, user, dataDate, userPrompt, historyContext, rankContext)
		}(batch)
	}
	batchWg.Wait()

	// 串行合并各批结果（按批次索引顺序），并在任一批失败时终止
	for _, res := range results {
		if res == nil {
			continue
		}
		if res.ErrMsg != "" {
			// 失败事件已由 processIndustryBatch 发射，统一写库 failed 后直接返回（不写成功数据）
			a.updateIndustryDataStatus(dataID, "failed", res.ErrMsg)
			return
		}
		for k, v := range res.Merged {
			merged[k] = v
		}
		allCharts = append(allCharts, res.Charts...)
		allDataLists = append(allDataLists, res.DataLists...)
		if firstModel == "" {
			firstModel = res.Model
		}
		totalPrompt += res.Tokens.Prompt
		totalCompletion += res.Tokens.Completion
		totalTotal += res.Tokens.Total
		totalCost += res.Cost
		log.Printf("[industry_async] %s 完成，累计 tokens=%d", res.Name, totalTotal)
	}

	// ⑧ 合并 charts/data_lists，构造最终记录写库
	chartsJSON, _ := json.Marshal(allCharts)
	dataListsJSON, _ := json.Marshal(allDataLists)
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	data := industryDailyData{
		ID:                     dataID,
		IndustryCode:           binding.IndustryCode,
		DataDate:               dataDate,
		MetricsJSON:            getJSONField(merged, "metrics"),
		ChartsJSON:             chartsJSON,
		DataListsJSON:          dataListsJSON,
		HistorySummaryText:     getStringField(merged, "history_summary"),
		NewsText:               getStringField(merged, "news"),
		AdviceJSON:             getJSONField(merged, "advice"),
		ProductAnalysisJSON:    getJSONField(merged, "product_analysis"),
		AdPlanJSON:             getJSONField(merged, "ad_plan"),
		UserPersonaJSON:        getJSONField(merged, "user_persona"),
		CompetitorAnalysisJSON: getJSONField(merged, "competitor_analysis"),
		PolicyComplianceJSON:   getJSONField(merged, "policy_compliance"),
		FinancialAnalysisJSON:  getJSONField(merged, "financial_analysis"),
		AfterSalesServiceJSON:  getJSONField(merged, "after_sales_service"),
		RegionalAnalysisJSON:   getJSONField(merged, "regional_analysis"),
		ExtraSectionsJSON:      getJSONField(merged, "extra_sections"),
		Summary:                getStringField(merged, "summary"),
		TrendJudgment:          getStringField(merged, "trend_judgment"),
		RiskWarningText:        getStringField(merged, "risk_warning"),
		GeneratedByUserID:      user.ID,
		GeneratedByMerchantID:  user.MerchantID,
		ModelName:              firstModel,
		ModelPreset:            "report_standard",
		PromptTokens:           totalPrompt,
		CompletionTokens:       totalCompletion,
		TotalTokens:            totalTotal,
		EstimatedCost:          fmt.Sprintf("%.6f", totalCost),
		GenerateStatus:         "succeeded",
		GeneratedAt:            now,
	}

	if err := a.upsertIndustryDailyData(data); err != nil {
		log.Printf("[industry_async] 存储数据失败：%v", err)
		a.updateIndustryDataStatus(dataID, "failed", "存储失败")
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: "存储失败"})
		return
	}

	log.Printf("[industry_async] 行业数据生成成功：%s/%s tokens=%d", binding.IndustryCode, dataDate, totalTotal)

	// ⑨ 通知前端：全部完成
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type:      "complete",
		DataID:    dataID,
		ModelName: firstModel,
		Tokens: &industryTokens{
			Prompt:     totalPrompt,
			Completion: totalCompletion,
			Total:      totalTotal,
		},
	})
}

// industryBatchRunResult 是单批生成的结果，由 processIndustryBatch 返回，
// 供 generateIndustryDataAsync 在主协程串行合并。
type industryBatchRunResult struct {
	Index     int
	Name      string
	Merged    map[string]json.RawMessage
	Charts    []json.RawMessage
	DataLists []json.RawMessage
	Tokens    industryTokens
	Model     string
	Cost      float64
	ErrMsg    string // 非空表示批次失败
}

// processIndustryBatch 执行单个批次的生成（与旧串行实现一一对应）：
//   - 发射 batch_start 并记录 SSE 重连 marker；
//   - 构造 payload → 流式调用 DeepSeek（无超时，自然结束）；
//   - JSON 解析失败 → AI 自愈重试 1 次（任务级扣费，重试不重复计费）；
//   - 解析成功 → 清洗字面转义 → 发射 batch_done（携带该批字段供前端渐进渲染）。
//
// 该方法只读 dataID/binding/user 等入参，写入共享状态仅限线程安全的
// industryGenMarkers / industryProgressHub，其余结果全部封装进返回值，
// 因此可被 generateIndustryDataAsync 以 goroutine 并发调用。
func (a *app) processIndustryBatch(batch industryBatch, dataID string, binding *userIndustryBinding, user *merchantUser, dataDate, userPrompt, historyContext, rankContext string) *industryBatchRunResult {
	res := &industryBatchRunResult{
		Index:  batch.Index,
		Name:   batch.Name,
		Merged: map[string]json.RawMessage{},
	}

	// ① 通知前端：本批开始；同时记录内存标记，供 SSE 断线重连时补发
	a.industryGenMarkers.Store(dataID, industryGenMarker{
		BatchIndex: batch.Index,
		BatchName:  batch.Name,
		Chapters:   batch.Chapters,
		StartedAt:  cstNow(),
	})
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type:       "batch_start",
		BatchIndex: batch.Index,
		BatchName:  batch.Name,
		Chapters:   batch.Chapters,
	})

	// ② 构造流式 AI 调用 payload（system=批次提示词，user=行业/日期上下文）
	// request_id 列为 VARCHAR(64)，须保证总长 ≤64：
	// dataID(36, "ind_"+32hex) + "_b0_"(4) + randomToken(8)(16hex) = 56 chars。
	// 往期真实数据仅注入「选品/竞品」相关批次（product/competitor 章节）。
	batchUserPrompt := userPrompt
	for _, ch := range batch.Chapters {
		if ch == "product" || ch == "competitor" {
			batchUserPrompt = buildIndustryUserPrompt(binding.IndustryName, binding.SubIndustry, dataDate, historyContext, rankContext)
			break
		}
	}
	// 行业商机章节的参与分析数据：优先客户端采集的「行业品牌榜」真实品牌条目
	// （同品牌仅一行），暂无品牌榜数据时回退「商品榜按商品品牌汇总」；替代商品明细，
	// 避免 AI 逐商品罗列导致同一品牌重复出现。
	for _, ch := range batch.Chapters {
		if ch == "product" {
			if rows, fromBrandRank := a.resolveRankBrands(binding.MerchantID, binding.IndustryCode); len(rows) > 0 {
				batchUserPrompt += "\n" + rankBrandContextText(rows, fromBrandRank)
			}
			break
		}
	}
	// 竞品分析章节注入「品牌白名单」：仅允许具名客户端采集的行业品牌榜品牌，其余参与者
	// 一律泛称（不再允许把用户设定但未上榜的竞品品牌、通用知识中的同类目品牌写进正文）。
	for _, ch := range batch.Chapters {
		if ch == "competitor" {
			if rows, fromBrandRank := a.resolveRankBrands(binding.MerchantID, binding.IndustryCode); len(rows) > 0 {
				batchUserPrompt += "\n\n" + rankBrandWhitelistText(rows, fromBrandRank)
			} else {
				batchUserPrompt += "\n\n【品牌具名硬约束（竞品分析章节强制）】本行业暂无客户端采集的品牌榜数据，本章节一律不得具名任何品牌，所有参与者均以「某头部品牌」「某腰部竞品」「某新锐品牌」等泛称表述，严禁编造品牌名。"
			}
			if brands := a.readCompetitorBrands(binding.UserID); len(brands) > 0 {
				batchUserPrompt += "\n【竞品品牌（用户设定，仅作为关注优先级，不构成具名许可）】" + strings.Join(brands, "、") +
					"\n【竞品品牌约束】以上仅为用户/管理员设定的重点竞品监控品牌（0-20 个）：其中出现在上述白名单内的可按白名单数据正常具名分析；**未出现在白名单内的一律不得具名**，请按泛称处理，不得因其被用户设定就写入正文。"
			}
			break
		}
	}
	reqID, _ := randomToken(8)
	payload := aiExecuteInput{
		RequestID:   dataID + "_b" + fmt.Sprintf("%d", batch.Index) + "_" + reqID,
		ClientType:  "web",
		BizModule:   "industry_data",
		BizID:       dataID,
		ModelPreset: "report_standard",
		Messages: []aiMessage{
			{Role: "system", Content: industryBatchPrompt(batch)},
			{Role: "user", Content: batchUserPrompt},
		},
		// Stream 字段保持 false 以绕过 normalizeAIExecutePayload 的流式拒绝校验；
		// 实际 HTTP 请求由 executeMerchantAIPresetStreaming 内部强制 stream=true。
		Stream:         false,
		ResponseFormat: "json_object",
		MaxTokens:      65536,
	}

	// ③ onChunk 回调：累计已接收字符数，节流推送 batch_progress（携带自上次推送以来的增量流文本）
	//    节流策略：累计增量 ≥500 字 或 距上次推送 ≥800ms，避免事件过密。
	charsReceived := 0
	lastEmitChars := 0
	lastEmitTime := time.Now()
	var pendingDelta strings.Builder
	onChunk := func(delta string) {
		charsReceived += len([]rune(delta))
		pendingDelta.WriteString(delta)
		now := time.Now()
		if charsReceived-lastEmitChars >= 500 || now.Sub(lastEmitTime) >= 800*time.Millisecond {
			lastEmitChars = charsReceived
			lastEmitTime = now
			a.industryProgressHub.emit(dataID, industryProgressEvent{
				Type:          "batch_progress",
				BatchIndex:    batch.Index,
				CharsReceived: charsReceived,
				Delta:         pendingDelta.String(),
			})
			pendingDelta.Reset()
		}
	}

	// ④ 调用 DeepSeek（流式）。正常单批生成 1-3 分钟；
	// 加 10 分钟硬超时防「中继/模型侧悬挂导致 goroutine 永久卡死、任务锁被占」，超时即返回错误。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	outcome, err := a.executeMerchantAIPresetStreaming(ctx, user, payload, onChunk)
	if err != nil {
		errMsg := fmt.Sprintf("%s AI调用失败: %v", batch.Name, err)
		if apiErr, ok := err.(*aiExecutionError); ok && strings.TrimSpace(apiErr.Message) != "" {
			errMsg = fmt.Sprintf("%s AI调用失败: %s", batch.Name, apiErr.Message)
		}
		log.Printf("[industry_async] %s", errMsg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{
			Type:       "error",
			BatchIndex: batch.Index,
			Message:    errMsg,
		})
		res.ErrMsg = errMsg
		return res
	}

	// ⑤ 解析本批 JSON 输出（构造性重建后仍失败 → AI 自愈重试 1 次：
	//    注入格式错误反馈重新生成。额度在任务级扣减，重试不重复计费）
	text, _ := outcome.Result.OutputPayload["text"].(string)
	cleanText := industryDeprecatedChannelFilter(cleanIndustryJSONText(text))
	var batchParsed map[string]json.RawMessage
	parseErr := json.Unmarshal([]byte(cleanText), &batchParsed)
	if parseErr != nil || len(batchParsed) == 0 {
		reason := fmt.Sprintf("解析失败：%v", parseErr)
		if strings.TrimSpace(cleanText) == "" {
			reason = "AI返回内容为空"
		} else if parseErr == nil && len(batchParsed) == 0 {
			reason = "AI返回JSON为空对象"
		}
		log.Printf("[industry_async] %s 首次输出异常（%s），触发自愈重试", batch.Name, reason)

		// 自愈重试：user prompt 注入格式错误反馈
		retryReqID, _ := randomToken(8)
		retryPayload := payload
		retryPayload.RequestID = dataID + "_b" + fmt.Sprintf("%d", batch.Index) + "_" + retryReqID + "_r"
		retryPayload.Messages = []aiMessage{
			{Role: "system", Content: industryBatchPrompt(batch)},
			{Role: "user", Content: batchUserPrompt + buildIndustryFormatWarning(reason)},
		}
		// 自愈重试同样加 10 分钟硬超时（2026-11-06）：此前用无 deadline 的 context，
		// 中继/模型侧悬挂会让 goroutine 永久阻塞并占住该 dataID 的生成锁，
		// 表现为该行业数据一直停在「生成中」且无法再次触发。
		retryCtx, retryCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		retryOutcome, retryErr := a.executeMerchantAIPresetStreaming(retryCtx, user, retryPayload, onChunk)
		retryCancel()
		if retryErr == nil {
			retryText, _ := retryOutcome.Result.OutputPayload["text"].(string)
			cleanText = industryDeprecatedChannelFilter(cleanIndustryJSONText(retryText))
			parseErr = json.Unmarshal([]byte(cleanText), &batchParsed)
		} else {
			log.Printf("[industry_async] %s 自愈重试AI调用失败：%v", batch.Name, retryErr)
		}
	}
	if strings.TrimSpace(cleanText) == "" {
		errMsg := fmt.Sprintf("%s AI返回内容为空", batch.Name)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", BatchIndex: batch.Index, Message: errMsg})
		res.ErrMsg = errMsg
		return res
	}
	if parseErr != nil {
		preview := cleanText
		if len(preview) > 300 {
			preview = preview[:300]
		}
		log.Printf("[industry_async] %s JSON解析失败（含自愈重试）：%v, text长度=%d, text前300: %s", batch.Name, parseErr, len(cleanText), preview)
		errMsg := fmt.Sprintf("%s AI返回JSON解析失败：%v", batch.Name, parseErr)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", BatchIndex: batch.Index, Message: errMsg})
		res.ErrMsg = errMsg
		return res
	}

	// 解析成功：清洗 AI 过度转义产生的字面 \n / \t（前端会当文本渲染）
	cleanBatchLiteralEscapes(batchParsed)

	// 采集真实性覆盖（2026-09-18）：选品/竞品两张表格的商品与竞品列表一律改用客户端
	// 采集的行业商品榜真实条目，AI 只保留文字分析——列表内容不可编造。
	a.applyRealRankLists(batchParsed, binding)

	// ⑥ 归入结果（charts/data_lists 数组随批携带，由主协程按序追加）
	for k, v := range batchParsed {
		if k == "charts" || k == "data_lists" {
			continue
		}
		res.Merged[k] = v
	}
	if charts, ok := batchParsed["charts"]; ok {
		var arr []json.RawMessage
		if json.Unmarshal(charts, &arr) == nil {
			res.Charts = append(res.Charts, arr...)
		}
	}
	if lists, ok := batchParsed["data_lists"]; ok {
		var arr []json.RawMessage
		if json.Unmarshal(lists, &arr) == nil {
			res.DataLists = append(res.DataLists, arr...)
		}
	}

	// 将本批 token / 模型 / 成本写入结果
	if outcome.Result != nil {
		res.Model = outcome.Result.ModelName
		res.Tokens = industryTokens{
			Prompt:     outcome.Result.Usage.PromptTokens,
			Completion: outcome.Result.Usage.CompletionTokens,
			Total:      outcome.Result.Usage.TotalTokens,
		}
		res.Cost = outcome.Result.Usage.EstimatedCost
	}

	// ⑦ 通知前端：本批完成，携带该批结构化字段供前端渐进渲染章节
	batchData, _ := buildIndustryBatchDoneData(batch, batchParsed)
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type:       "batch_done",
		BatchIndex: batch.Index,
		BatchName:  batch.Name,
		Chapters:   batch.Chapters,
		Data:       batchData,
		Tokens: &industryTokens{
			Prompt:     res.Tokens.Prompt,
			Completion: res.Tokens.Completion,
			Total:      res.Tokens.Total,
		},
	})
	return res
}

// handleIndustryDataProgressSSE 是行业数据生成的 SSE 端点。
// GET /api/industry/data/progress?token=<accessToken>
//
// 协议：以 SSE data 帧推送 industryProgressEvent（详见 industry_progress.go）。
// 连接建立后：
//  1. 先订阅 industryProgressHub（按 dataID 键，缓冲 64，避免 DB 检查与订阅间的丢事件）；
//  2. 查 DB 当日数据状态：
//     · succeeded → 推送 complete + close，返回；
//     · failed    → 推送 error + close，返回；
//     · generating → 进入实时订阅循环；
//     · 无记录    → 推送 error("无生成中的数据") + close，返回。
//  3. 实时循环：select r.Context().Done() / channel；收到 complete|error 后推送 close 并返回。
//
// EventSource 无法设置自定义 Header，鉴权走 ?token= 查询参数兜底
// （authorizeMerchant / withMerchantAuth 已支持，main.go:3302/3321）。
func (a *app) handleIndustryDataProgressSSE(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	// SSE 响应头（同 workflow_test_center.go handleWorkflowTestProgressSSE）
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported", 50001)
		return
	}
	// 立即 flush 一次，让浏览器尽快建立 EventSource 连接
	flusher.Flush()

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: "未绑定行业"})
		writeIndustrySSEClose(w, flusher)
		return
	}

	dataDate := cstNow().Format("2006-01-02")
	todayData, _ := a.getIndustryDailyData(user.ID, binding.IndustryCode, dataDate)
	if todayData == nil {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: "无生成中的数据"})
		writeIndustrySSEClose(w, flusher)
		return
	}

	// 已完成 / 失败 → 直接以终态事件回放，前端据此结束等待
	if todayData.GenerateStatus == "succeeded" {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{
			Type:      "complete",
			DataID:    todayData.ID,
			ModelName: todayData.ModelName,
		})
		writeIndustrySSEClose(w, flusher)
		return
	}
	if todayData.GenerateStatus == "failed" {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{
			Type:    "error",
			Message: fallbackText(strings.TrimSpace(todayData.ErrorMessage), "行业数据生成失败"),
		})
		writeIndustrySSEClose(w, flusher)
		return
	}

	// generating → 订阅实时事件流（按 dataID 键，生成者与同行业查看者共用同一通道）
	dataID := todayData.ID
	ch := a.industryProgressHub.subscribe(dataID)
	defer a.industryProgressHub.unsubscribe(dataID, ch)

	// 补发当前批次 batch_start：解决「订阅建立早于/晚于事件发射」导致 batch_start 丢失、
	// 前端停在「正在准备生成…」的问题（含断线重连场景）。标记仅存内存，随生成 goroutine 生命周期存亡。
	if m, ok := a.industryGenMarkers.Load(dataID); ok {
		if marker, ok2 := m.(industryGenMarker); ok2 {
			writeIndustrySSEEvent(w, flusher, industryProgressEvent{
				Type:       "batch_start",
				BatchIndex: marker.BatchIndex,
				BatchName:  marker.BatchName,
				Chapters:   marker.Chapters,
			})
		}
	}

	// 实时消费循环：前端断开（r.Context().Done）或收到 complete/error 即结束。
	//
	// 心跳与 DB 兜底（解决 SSE 静默期连接被断 + 事件丢失问题）：
	//   · heartbeat（15s）：发送 SSE comment 帧 ": heartbeat\n\n"，EventSource 自动忽略，
	//     但能穿透 nginx / vite proxy / 浏览器，防止静默期（DeepSeek 处理中无事件输出）
	//     连接被判定为死连接而断开。
	//   · dbRecheck（30s）：重新查询 DB 状态，若已变为 succeeded/failed 但 complete/error
	//     事件因连接断开未送达前端，则补推终态事件。这是事件丢失的最后一道兜底。
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	dbRecheck := time.NewTicker(30 * time.Second)
	defer dbRecheck.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			// SSE comment 帧：EventSource 忽略，但保持连接活跃
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-dbRecheck.C:
			// 兜底：若 DB 已终态但事件未送达（连接曾断开），补推终态事件
			latest, _ := a.getIndustryDailyDataByID(dataID)
			if latest != nil && latest.GenerateStatus == "succeeded" {
				writeIndustrySSEEvent(w, flusher, industryProgressEvent{
					Type:      "complete",
					DataID:    latest.ID,
					ModelName: latest.ModelName,
				})
				writeIndustrySSEClose(w, flusher)
				return
			}
			if latest != nil && latest.GenerateStatus == "failed" {
				writeIndustrySSEEvent(w, flusher, industryProgressEvent{
					Type:    "error",
					Message: fallbackText(strings.TrimSpace(latest.ErrorMessage), "行业数据生成失败"),
				})
				writeIndustrySSEClose(w, flusher)
				return
			}
		case ev, ok := <-ch:
			if !ok {
				writeIndustrySSEClose(w, flusher)
				return
			}
			writeIndustrySSEEvent(w, flusher, ev)
			if ev.Type == "complete" || ev.Type == "error" {
				writeIndustrySSEClose(w, flusher)
				return
			}
		}
	}
}

func (a *app) handleIndustryDataLatest(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_latest] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{"data": nil, "binding": nil, "generateStatus": ""})
		return
	}

	// 采集驱动前置标志：本人是否已有采集的真实榜单快照
	needCollect := !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode)

	// 查今日数据（任何状态，用于判断 generating/succeeded/failed）
	dataDate := cstNow().Format("2006-01-02")
	todayData, _ := a.getIndustryDailyData(user.ID, binding.IndustryCode, dataDate)
	generateStatus := ""
	if todayData != nil {
		generateStatus = todayData.GenerateStatus
	}

	// 查最新成功数据用于展示
	data, err := a.getLatestIndustryData(user.ID, binding.IndustryCode)
	if err != nil {
		log.Printf("[industry_latest] 查询数据失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"data":           data,
		"binding":        binding,
		"generateStatus": generateStatus,
		"needCollect":    needCollect,
	})
}

func (a *app) handleIndustryDataHistory(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_history] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{"history": []interface{}{}})
		return
	}

	dateTo := cstNow().Format("2006-01-02")
	dateFrom := cstNow().AddDate(0, 0, -90).Format("2006-01-02")
	if q := r.URL.Query().Get("dateFrom"); q != "" {
		dateFrom = q
	}
	if q := r.URL.Query().Get("dateTo"); q != "" {
		dateTo = q
	}

	items, err := a.listIndustryDailyHistory(user.ID, binding.IndustryCode, dateFrom, dateTo)
	if err != nil {
		log.Printf("[industry_history] 查询历史失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"history": items})
}

func (a *app) handleIndustryRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/industry/data/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40004)
		return
	}
	// GET /api/industry/data/{date}
	if r.Method == http.MethodGet {
		binding, err := a.getUserIndustryBinding(user.ID)
		if err != nil || binding == nil {
			writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
			return
		}
		data, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, trimmed)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "查询失败", 50001)
			return
		}
		if data == nil {
			writeError(w, http.StatusNotFound, "该日期无数据", 40004)
			return
		}
		writeSuccess(w, map[string]interface{}{"data": data})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
}

// ===== 工具函数 =====

// jsonOrNull 将 json.RawMessage 转为数据库参数：nil/空 → SQL NULL，否则 → string
func jsonOrNull(v json.RawMessage) interface{} {
	if len(v) == 0 {
		return nil
	}
	return string(v)
}

func getJSONField(m map[string]json.RawMessage, key string) json.RawMessage {
	if v, ok := m[key]; ok {
		return v
	}
	return json.RawMessage("null")
}

func getStringField(m map[string]json.RawMessage, key string) string {
	if v, ok := m[key]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			return s
		}
		return string(v)
	}
	return ""
}

// ===== 章节级重新生成（单标签页重新产出） =====

// industryTaskRunning 实时任务并发锁：同一行业每日记录同时只允许一个生成任务（全量或章节重算）。
var industryTaskRunning sync.Map // key: dataID

// chapterFieldMap 章节 → 待写回字段（TopKeys 为批次 merged 顶层键；ExtraKeys 为 extra_sections 子键）
var chapterFieldMap = map[string]struct {
	TopKeys   []string
	ExtraKeys []string
}{
	"history":     {TopKeys: []string{"history_summary"}, ExtraKeys: []string{"history_milestones", "category_evolution", "channel_changes", "technology_progress", "brand_landscape"}},
	"recent":      {TopKeys: []string{"news"}, ExtraKeys: []string{"recent_policies", "enterprise_actions", "product_launches", "market_changes", "consumer_trends", "supply_chain_dynamics"}},
	"summary":     {TopKeys: []string{"summary", "trend_judgment", "risk_warning"}, ExtraKeys: []string{"opportunity_analysis", "market_position", "strategic_priorities"}},
	"future":      {TopKeys: []string{"advice"}, ExtraKeys: []string{"future_market_forecast", "future_technology_trends", "future_consumer_evolution", "future_channel_evolution", "future_competitive_dynamics", "future_growth_opportunities"}},
	"product":     {TopKeys: []string{"product_analysis"}},
	"ad":          {TopKeys: []string{"ad_plan"}},
	"persona":     {TopKeys: []string{"user_persona"}},
	"competitor":  {TopKeys: []string{"competitor_analysis"}},
	"policy":      {TopKeys: []string{"policy_compliance"}},
	"financial":   {TopKeys: []string{"financial_analysis"}},
	"after_sales": {TopKeys: []string{"after_sales_service"}},
	"regional":    {TopKeys: []string{"regional_analysis"}},
}

// stringFieldOf 解析 json.RawMessage 为字符串（AI 输出字符串字段）。
func stringFieldOf(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}

// applyChapterTopKey 把批次 merged 顶层键写回记录对应字段。
func (d *industryDailyData) applyChapterTopKey(key string, raw json.RawMessage) {
	switch key {
	case "history_summary":
		d.HistorySummaryText = stringFieldOf(raw)
	case "news":
		d.NewsText = stringFieldOf(raw)
	case "summary":
		d.Summary = stringFieldOf(raw)
	case "trend_judgment":
		d.TrendJudgment = stringFieldOf(raw)
	case "risk_warning":
		d.RiskWarningText = stringFieldOf(raw)
	case "advice":
		d.AdviceJSON = raw
	case "product_analysis":
		d.ProductAnalysisJSON = raw
	case "ad_plan":
		d.AdPlanJSON = raw
	case "user_persona":
		d.UserPersonaJSON = raw
	case "competitor_analysis":
		d.CompetitorAnalysisJSON = raw
	case "policy_compliance":
		d.PolicyComplianceJSON = raw
	case "financial_analysis":
		d.FinancialAnalysisJSON = raw
	case "after_sales_service":
		d.AfterSalesServiceJSON = raw
	case "regional_analysis":
		d.RegionalAnalysisJSON = raw
	}
}

// filterCategoryItems 移除旧 items 中 category==chapter 的项（由新批次项替换）。
func filterCategoryItems(items []json.RawMessage, chapter string) []json.RawMessage {
	var out []json.RawMessage
	for _, it := range items {
		var obj map[string]interface{}
		if json.Unmarshal(it, &obj) == nil {
			if cat, _ := obj["category"].(string); cat == chapter {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

// pickCategoryItems 取新批次 items 中 category==chapter 的项。
func pickCategoryItems(items []json.RawMessage, chapter string) []json.RawMessage {
	var out []json.RawMessage
	for _, it := range items {
		var obj map[string]interface{}
		if json.Unmarshal(it, &obj) == nil {
			if cat, _ := obj["category"].(string); cat == chapter {
				out = append(out, it)
			}
		}
	}
	return out
}

// applyChapterPatch 把单批生成结果按「章节」粒度写回行业记录：
//   - 仅覆盖本章节相关顶层键与 extra_sections 子键；
//   - charts/data_lists 仅替换 category==chapter 的项，其余章节保留原值；
//   - 同批其他章节（如 competitor 批次的 policy）不写库，保持旧数据。
func applyChapterPatch(d *industryDailyData, res *industryBatchRunResult, chapter string) {
	cf, ok := chapterFieldMap[chapter]
	if !ok {
		return
	}
	for _, k := range cf.TopKeys {
		if v, has := res.Merged[k]; has {
			d.applyChapterTopKey(k, v)
		}
	}
	// extra_sections 子键按章节合并
	if len(cf.ExtraKeys) > 0 {
		if newExtra, has := res.Merged["extra_sections"]; has {
			var oldE map[string]json.RawMessage
			if len(d.ExtraSectionsJSON) > 0 {
				_ = json.Unmarshal(d.ExtraSectionsJSON, &oldE)
			}
			var newE map[string]json.RawMessage
			if err := json.Unmarshal(newExtra, &newE); err == nil {
				changed := false
				for _, ek := range cf.ExtraKeys {
					if nv, ok2 := newE[ek]; ok2 {
						if oldE == nil {
							oldE = map[string]json.RawMessage{}
						}
						oldE[ek] = nv
						changed = true
					}
				}
				if changed {
					if b, err := json.Marshal(oldE); err == nil {
						d.ExtraSectionsJSON = b
					}
				}
			}
		}
	}
	// charts / data_lists：仅替换本章节项
	if len(res.Charts) > 0 {
		if mine := pickCategoryItems(res.Charts, chapter); len(mine) > 0 {
			var old []json.RawMessage
			_ = json.Unmarshal(d.ChartsJSON, &old)
			kept := append(filterCategoryItems(old, chapter), mine...)
			if b, err := json.Marshal(kept); err == nil {
				d.ChartsJSON = b
			}
		}
	}
	if len(res.DataLists) > 0 {
		if mine := pickCategoryItems(res.DataLists, chapter); len(mine) > 0 {
			var old []json.RawMessage
			_ = json.Unmarshal(d.DataListsJSON, &old)
			kept := append(filterCategoryItems(old, chapter), mine...)
			if b, err := json.Marshal(kept); err == nil {
				d.DataListsJSON = b
			}
		}
	}
}

// handleIndustryRegenerateChapter 单章节（标签页）重新生成。
// body: { "chapter": "competitor" }。只重产出指定章节并写回，同批其他章节保留原数据。
// 复用 processIndustryBatch（批次提示词 + 榜单/历史上下文注入），结果按章节粒度合并。
func (a *app) handleIndustryRegenerateChapter(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Chapter string `json:"chapter"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	chapter := strings.TrimSpace(payload.Chapter)
	if _, ok := chapterFieldMap[chapter]; !ok {
		writeError(w, http.StatusBadRequest, "chapter 无效", 40002)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
		return
	}
	// 行业冲突时以采集数据为准（与全量生成入口一致）
	binding = a.effectiveIndustryBinding(binding)
	dataDate := cstNow().Format("2006-01-02")
	data, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, dataDate)
	if err != nil || data == nil {
		writeError(w, http.StatusBadRequest, "请先生成今日行业数据", 40002)
		return
	}
	if data.GenerateStatus != "succeeded" {
		writeError(w, http.StatusBadRequest, "行业数据正在生成或生成失败，暂不可单章节重算", 40002)
		return
	}
	var target *industryBatch
	for i := range industryBatches {
		for _, ch := range industryBatches[i].Chapters {
			if ch == chapter {
				target = &industryBatches[i]
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		writeError(w, http.StatusBadRequest, "章节上下文缺失", 40002)
		return
	}
	// 并发锁：同一记录同时只允许一个生成任务
	if _, locked := industryTaskRunning.Load(data.ID); locked {
		log.Printf("[industry_regen] 任务锁占用，拒绝并发 dataID=%s chapter=%s", data.ID, chapter)
		writeError(w, http.StatusConflict, "该行业正在生成中，请稍候", 40009)
		return
	}
	industryTaskRunning.Store(data.ID, true)
	// 注意：锁由下方重算 goroutine 结束时显式释放，不能用 defer——HTTP 请求在 writeSuccess
	// 后立即返回，defer 会在 goroutine 仍在运行时就提前释放锁，失去并发保护
	//（生产日志曾出现两次重算并发运行、互相覆盖写库）。

	// 重算期间将记录置为 generating：SSE 端点（handleIndustryDataProgressSSE）对 succeeded
	// 记录会立即回放 complete 并关闭连接，前端将在重算真正产出前就收到 complete、拿着旧数据
	// 结束等待，表现为「点了重新分析但内容没有重新生成」。置为 generating 让 SSE 进入实时
	// 订阅循环，goroutine 发出的 batch_done/complete/error 才能送达前端；结束后恢复 succeeded
	//（成功路径随合并写库置回，失败/panic 路径由 restoreIndustryStatusAfterRegen 兜底）。
	data.GenerateStatus = "generating"
	if err := a.upsertIndustryDailyData(*data); err != nil {
		industryTaskRunning.Delete(data.ID)
		log.Printf("[industry_regen] 状态置为 generating 失败 dataID=%s: %v", data.ID, err)
		writeError(w, http.StatusInternalServerError, "启动重新分析失败", 50001)
		return
	}

	baseUserPrompt := buildIndustryUserPrompt(binding.IndustryName, binding.SubIndustry, dataDate, "", "")
	historyContext := a.fetchPriorProductContext(user.ID, binding.IndustryCode, 5)
	rankContext := a.fetchIndustryRankContext(binding.MerchantID, binding.IndustryCode)
	// 采集日报中的真实商品行（与全量生成路径同口径，供选品/竞品章节基于真实采集商品生成）
	if pc := a.fetchCollectedProductContext(binding.MerchantID); pc != "" {
		rankContext += "\n" + pc
	}

	log.Printf("[industry_regen] 启动章节重算 dataID=%s chapter=%s batch=%s rankCtx=%d", data.ID, chapter, target.Name, len(rankContext))
	go func() {
		// 归还并发锁（无论成功/失败/panic）
		defer industryTaskRunning.Delete(data.ID)
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[industry_regen] goroutine 异常 dataID=%s chapter=%s panic=%v", data.ID, chapter, r)
				a.restoreIndustryStatusAfterRegen(data.ID)
			}
		}()
		res := a.processIndustryBatch(*target, data.ID, binding, user, dataDate, baseUserPrompt, historyContext, rankContext)
		if res.ErrMsg != "" {
			log.Printf("[industry_regen] 批次生成失败 dataID=%s chapter=%s batch=%s err=%s", data.ID, chapter, target.Name, res.ErrMsg)
			// processIndustryBatch 已 emit error 事件；恢复记录状态（其余章节数据仍有效）
			a.restoreIndustryStatusAfterRegen(data.ID)
			return
		}
		log.Printf("[industry_regen] 批次生成成功，开始合并写库 dataID=%s chapter=%s batch=%s tokens=%d", data.ID, chapter, target.Name, res.Tokens.Total)
		cur, err := a.getIndustryDailyDataByID(data.ID)
		if err != nil || cur == nil {
			a.industryProgressHub.emit(data.ID, industryProgressEvent{Type: "error", Message: "读取数据失败"})
			return
		}
		cur.GenerateStatus = "succeeded" // 章节重算不改变整条记录生成状态
		cur.PromptTokens += res.Tokens.Prompt
		cur.CompletionTokens += res.Tokens.Completion
		cur.TotalTokens += res.Tokens.Total
		if f, perr := strconv.ParseFloat(cur.EstimatedCost, 64); perr == nil {
			cur.EstimatedCost = fmt.Sprintf("%.6f", f+res.Cost)
		}
		applyChapterPatch(cur, res, chapter)
		if err := a.upsertIndustryDailyData(*cur); err != nil {
			log.Printf("[industry_regen] 写库失败 dataID=%s: %v", data.ID, err)
			a.restoreIndustryStatusAfterRegen(data.ID)
			a.industryProgressHub.emit(data.ID, industryProgressEvent{Type: "error", Message: "存储失败"})
			return
		}
		log.Printf("[industry_regen] 章节重算完成 dataID=%s chapter=%s batch=%s tokens=%d", data.ID, chapter, target.Name, res.Tokens.Total)
		a.industryProgressHub.emit(data.ID, industryProgressEvent{
			Type:       "batch_done",
			BatchIndex: target.Index,
			BatchName:  target.Name,
			Chapters:   []string{chapter},
		})
		a.industryProgressHub.emit(data.ID, industryProgressEvent{
			Type:      "complete",
			DataID:    data.ID,
			ModelName: res.Model,
			Tokens:    &industryTokens{Prompt: res.Tokens.Prompt, Completion: res.Tokens.Completion, Total: res.Tokens.Total},
		})
	}()

	writeSuccess(w, map[string]interface{}{
		"dataId":  data.ID,
		"chapter": chapter,
		"status":  "generating",
		"message": "正在重新分析「" + chapter + "」章节，请稍候",
	})
}

// normalizeMySQLDatetime 把 database/sql 在 parseTime=true 下 Scan 到 string 字段的
// RFC3339 时间值（如 "2026-09-11T06:39:10Z" / "2026-09-11T06:39:10+08:00"）转换为
// MySQL DATETIME 可接受的 "2006-01-02 15:04:05" 格式；其他格式原样返回。
// 驱动按 DSN loc（当前为 UTC）解析，转回同 loc 墙钟时间，与 DB 原值一致。
func normalizeMySQLDatetime(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return s
}

// restoreIndustryStatusAfterRegen 章节重算失败/异常时恢复记录生成状态。
// 重算入口校验记录必为 succeeded，其余章节数据仍有效；若仍停留在 generating（AI 超时、
// panic 等中断场景）则回写 succeeded，防止记录卡死导致后续无法再次触发重算。
func (a *app) restoreIndustryStatusAfterRegen(dataID string) {
	cur, err := a.getIndustryDailyDataByID(dataID)
	if err != nil || cur == nil {
		log.Printf("[industry_regen] 状态恢复失败（读取） dataID=%s: %v", dataID, err)
		return
	}
	if cur.GenerateStatus != "generating" {
		return
	}
	cur.GenerateStatus = "succeeded"
	if err := a.upsertIndustryDailyData(*cur); err != nil {
		log.Printf("[industry_regen] 状态恢复失败（写库） dataID=%s: %v", dataID, err)
		return
	}
	log.Printf("[industry_regen] 记录状态已恢复为 succeeded dataID=%s", dataID)
}

// 注：boolToInt / min 已在 ai_storage.go 中定义，且 Go 1.21+ 内置 min 函数，
// 此处不再重复定义，避免编译期重复声明错误。

// ===== Admin 行业绑定管理 =====

type adminIndustryBindingItem struct {
	ID            string `json:"id"`
	UserID        string `json:"userId"`
	MerchantID    string `json:"merchantId"`
	UserName      string `json:"userName"`
	UserPhone     string `json:"userPhone"`
	IndustryCode  string `json:"industryCode"`
	IndustryName  string `json:"industryName"`
	SubIndustry   string `json:"subIndustry"`
	BoundAt       string `json:"boundAt"`
	TodayRequests int    `json:"todayRequests"`
}

// GET /api/admin/industry-bindings — 列出所有用户的行业绑定
func (a *app) handleAdminIndustryBindings(w http.ResponseWriter, r *http.Request, admin *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	today := cstNow().Format("2006-01-02")

	query := `SELECT b.id, b.user_id, b.merchant_id, COALESCE(u.display_name,''), COALESCE(u.phone,''),
		b.industry_code, b.industry_name, b.sub_industry, b.bound_at,
		(SELECT COUNT(*) FROM user_industry_daily_requests r WHERE r.user_id = b.user_id AND r.request_date = ?)
		FROM user_industry_bindings b
		LEFT JOIN merchant_users u ON u.id = b.user_id`
	args := []interface{}{today}
	if search != "" {
		query += ` WHERE u.display_name LIKE ? OR u.phone LIKE ? OR b.industry_name LIKE ? OR b.sub_industry LIKE ?`
		like := "%" + search + "%"
		args = append(args, like, like, like, like)
	}
	query += ` ORDER BY b.bound_at DESC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		log.Printf("[admin_industry_bindings] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	defer rows.Close()

	items := make([]adminIndustryBindingItem, 0)
	for rows.Next() {
		var item adminIndustryBindingItem
		if err := rows.Scan(&item.ID, &item.UserID, &item.MerchantID, &item.UserName, &item.UserPhone,
			&item.IndustryCode, &item.IndustryName, &item.SubIndustry, &item.BoundAt, &item.TodayRequests); err != nil {
			log.Printf("[admin_industry_bindings] 扫描失败：%v", err)
			writeError(w, http.StatusInternalServerError, "扫描失败", 50001)
			return
		}
		items = append(items, item)
	}
	writeSuccess(w, map[string]interface{}{"rows": items, "total": len(items)})
}

// /api/admin/industry-bindings/{userId} — PUT 修改绑定 / DELETE 清除绑定
func (a *app) handleAdminIndustryBindingRoutes(w http.ResponseWriter, r *http.Request, admin *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/industry-bindings/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	userID := parts[0]
	if userID == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}

	// POST /api/admin/industry-bindings/{userId}/reset-daily-request
	if len(parts) == 2 && parts[1] == "reset-daily-request" {
		a.handleAdminResetDailyRequest(w, r, admin, userID)
		return
	}

	switch r.Method {
	case http.MethodPut:
		// 修改行业绑定：管理员通过自定义行业文本来设定行业，不依赖行业目录
		var req struct {
			IndustryName string `json:"industryName"`
			IndustryCode string `json:"industryCode"` // 兼容旧调用方
			SubIndustry  string `json:"subIndustry"`  // 可选细分行业
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "无效的请求体", 40001)
			return
		}
		text := strings.TrimSpace(req.IndustryName)
		if text == "" {
			text = strings.TrimSpace(req.IndustryCode)
		}
		if text == "" {
			writeError(w, http.StatusBadRequest, "请输入行业", 40001)
			return
		}
		subText := strings.TrimSpace(req.SubIndustry)
		if len([]rune(subText)) > 50 {
			writeError(w, http.StatusBadRequest, "细分行业不能超过 50 个字", 40001)
			return
		}

		// 行业名归一化：输入文本与行业目录规范名精确匹配时，industry_code 存规范
		// code（如「家用电器」→ home_appliance），保证与榜单快照归档、行业数据
		// 生成/复用、数据准备编排等链路的 code 匹配一致；匹配不到目录才按自定义
		// 行业处理（code=name=原文，如「美妆个护」「CUSTOM_剃须刀」）。
		storeCode, storeName := text, text
		var catalogCode string
		if err := a.db.QueryRow(`SELECT industry_code FROM industry_catalog WHERE industry_name = ? AND is_active = 1 ORDER BY sort_order LIMIT 1`, text).Scan(&catalogCode); err == nil && catalogCode != "" {
			storeCode = catalogCode
		}

		// 更新绑定（自定义行业 code=name=文本；目录内行业 code=规范 code）
		result, err := a.db.Exec(`UPDATE user_industry_bindings SET industry_code = ?, industry_name = ?, sub_industry = ?, bound_at = ? WHERE user_id = ?`,
			storeCode, storeName, subText, time.Now().UTC(), userID)
		if err != nil {
			log.Printf("[admin_industry_binding] 更新绑定失败：%v", err)
			writeError(w, http.StatusInternalServerError, "更新失败", 50001)
			return
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			// 用户尚无绑定记录时新建绑定
			var merchantID string
			if err := a.db.QueryRow(`SELECT merchant_id FROM merchant_users WHERE id = ?`, userID).Scan(&merchantID); err != nil {
				writeError(w, http.StatusNotFound, "用户不存在", 40404)
				return
			}
			key, err := randomToken(12)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "绑定失败", 50001)
				return
			}
			if _, err := a.db.Exec(`INSERT INTO user_industry_bindings (id, user_id, merchant_id, industry_code, industry_name, sub_industry, bound_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				"bind-"+key, userID, merchantID, storeCode, storeName, subText, time.Now().UTC()); err != nil {
				log.Printf("[admin_industry_binding] 新建绑定失败：%v", err)
				writeError(w, http.StatusInternalServerError, "绑定失败", 50001)
				return
			}
		}
		log.Printf("[admin_industry_binding] 管理员 %s 修改用户 %s 的行业绑定为 %s（code=%s 细分：%s）", admin.ID, userID, storeName, storeCode, subText)
		writeSuccess(w, map[string]interface{}{
			"userId":       userID,
			"industryCode": storeCode,
			"industryName": storeName,
			"subIndustry":  subText,
		})

	case http.MethodDelete:
		// 清除行业绑定
		result, err := a.db.Exec(`DELETE FROM user_industry_bindings WHERE user_id = ?`, userID)
		if err != nil {
			log.Printf("[admin_industry_binding] 清除绑定失败：%v", err)
			writeError(w, http.StatusInternalServerError, "清除失败", 50001)
			return
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			writeError(w, http.StatusNotFound, "用户行业绑定不存在", 40404)
			return
		}
		log.Printf("[admin_industry_binding] 管理员 %s 清除用户 %s 的行业绑定", admin.ID, userID)
		writeSuccess(w, map[string]interface{}{
			"userId":  userID,
			"cleared": true,
		})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// POST /api/admin/industry-bindings/{userId}/reset-daily-request — 重置今日请求次数
func (a *app) handleAdminResetDailyRequest(w http.ResponseWriter, r *http.Request, admin *adminUser, userID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	today := cstNow().Format("2006-01-02")
	result, err := a.db.Exec(`DELETE FROM user_industry_daily_requests WHERE user_id = ? AND request_date = ?`, userID, today)
	if err != nil {
		log.Printf("[admin_industry_reset] 重置失败：%v", err)
		writeError(w, http.StatusInternalServerError, "重置失败", 50001)
		return
	}
	affected, _ := result.RowsAffected()
	log.Printf("[admin_industry_reset] 管理员 %s 重置用户 %s 今日(%s)行业数据请求，删除 %d 条记录", admin.ID, userID, today, affected)
	writeSuccess(w, map[string]interface{}{
		"userId":          userID,
		"date":            today,
		"deletedRequests": affected,
	})
}
