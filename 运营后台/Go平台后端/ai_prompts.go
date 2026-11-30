package main

import (
	"database/sql"
	"fmt"
	"log"
)

// ════════════════════════════════════════════════════════════════════════════════
// 提示词库（ai_prompts 表）
//
// 设计目标：将原本硬编码在 Go 源码中的 AI 提示词统一交由数据库存储，
// 业务上调整提示词只需直接 UPDATE ai_prompts 表对应 prompt_key 的 content 即可，
// 无需重新编译 / 部署后端。
//
// 工作机制：
//  1. 启动时 initPromptStore(db) 把本文件 promptDefaults（种子默认值）幂等写入
//     ai_prompts 表（仅插入缺失的 key，保留人工修改过的内容）。
//  2. 运行期 getPrompt(key) 优先读取 DB（is_active=1 且非空），DB 不可用或缺失时
//     回退到代码内默认值，保证任何情况下提示词都有值、不 panic。
//  3. 提示词读取不走长缓存：每次调用直接查 DB（AI 生成本身耗时数十秒，一次
//     SELECT 开销可忽略），因此 DB 改动可立即生效。
//
// 约定：
//  - prompt_key 命名：<category>.<业务标识>，如 report.overall-analysis、industry.batch1。
//  - 模板型提示词（含 %s / %d 等占位符）用 getPromptf(key, args...) 读取并格式化，
//    占位符顺序与代码中传参顺序一一对应。
// ════════════════════════════════════════════════════════════════════════════════

// promptCategory 提示词分类常量。
const (
	promptCategoryReport      = "report"       // 店铺数据分组 AI 分析报告（系统提示词 + 维度后缀 + 用户模板）
	promptCategoryIndustry    = "industry"     // 行业数据生成（十一大章节）
	promptCategoryProductCopy = "product_copy" // 产品文案营销方案
	promptCategoryMarketIndex = "market_index" // 市场指数生成
	promptCategoryCost        = "cost_analysis"
	promptCategoryIngestion   = "data_ingestion"
	promptCategoryPageLayout  = "page_layout"
	promptCategoryAiProcess   = "ai_processing" // AI 加工流水线
	promptCategoryWorkflow    = "workflow"      // 工作流默认节点提示词
	promptCategoryAssistant   = "assistant"     // 小程序 AI 经营助手
	// 内容生成流水线（2026-12-01）：按星图页面分组、一次产出该页全部章节
	promptCategoryContentPipeline = "content_pipeline"
)

// promptDefault 单个提示词种子条目。
type promptDefault struct {
	Key         string
	Category    string
	Description string
	Content     string
}

// promptsDB 包级数据库句柄，由 initPromptStore 在 main 启动时注入。
var promptsDB *sql.DB

// promptDefaults 全部提示词的种子默认值（内容来自既有常量，保证迁移后行为一致）。
var promptDefaults = []promptDefault{
	// ── report：AI 分析报告维度系统提示词 ──────────────────────────────
	{Key: "report.overall-analysis", Category: promptCategoryReport, Description: "销售总览-整体经营分析", Content: overallAnalysisPrompt},
	{Key: "report.product-analysis", Category: promptCategoryReport, Description: "商品分析-商品结构分析", Content: productAnalysisPrompt},
	{Key: "report.traffic-analysis", Category: promptCategoryReport, Description: "流量分析-流量运营分析", Content: trafficAnalysisPrompt},
	{Key: "report.keyword-analysis", Category: promptCategoryReport, Description: "关键词分析-搜索关键词策略", Content: keywordAnalysisPrompt},
	{Key: "report.daily-summary", Category: promptCategoryReport, Description: "销售总览-经营日报", Content: dailySummaryPrompt},
	{Key: "report.weekly-summary", Category: promptCategoryReport, Description: "销售总览-经营周报", Content: weeklySummaryPrompt},
	{Key: "report.monthly-summary", Category: promptCategoryReport, Description: "销售总览-经营月报", Content: monthlySummaryPrompt},
	{Key: "report.operation-planning", Category: promptCategoryReport, Description: "销售总览-未来运营计划", Content: operationPlanningPrompt},
	{Key: "report.ad-analysis", Category: promptCategoryReport, Description: "广告分析-投放优化", Content: adAnalysisPrompt},
	{Key: "report.customer-analysis", Category: promptCategoryReport, Description: "客户分析-客户运营", Content: customerAnalysisPrompt},
	{Key: "report.sales-trend-diagnosis", Category: promptCategoryReport, Description: "销售分析-销售趋势诊断", Content: salesTrendDiagnosisPrompt},
	{Key: "report.peak-valley-analysis", Category: promptCategoryReport, Description: "销售分析-销售峰谷分析", Content: peakValleyAnalysisPrompt},
	{Key: "report.anomaly-detection", Category: promptCategoryReport, Description: "销售分析-数据异常检测", Content: anomalyDetectionPrompt},
	{Key: "report.promotion-effectiveness", Category: promptCategoryReport, Description: "营销分析-促销效果评估", Content: promotionEffectivenessPrompt},
	{Key: "report.sales-forecast", Category: promptCategoryReport, Description: "销售分析-销售预测", Content: salesForecastPrompt},
	{Key: "report.campaign-analysis", Category: promptCategoryReport, Description: "营销分析-活动运营效果", Content: campaignAnalysisPrompt},
	{Key: "report.ad-spend-analysis", Category: promptCategoryReport, Description: "广告分析-广告花费分析", Content: adSpendAnalysisPrompt},
	{Key: "report.coupon-analysis", Category: promptCategoryReport, Description: "营销分析-优惠券运营", Content: couponAnalysisPrompt},
	{Key: "report.marketing-roi", Category: promptCategoryReport, Description: "营销分析-营销ROI", Content: marketingRoiPrompt},
	{Key: "report.brand-promotion", Category: promptCategoryReport, Description: "营销分析-品牌推广效果", Content: brandPromotionPrompt},
	{Key: "report.revenue-composition", Category: promptCategoryReport, Description: "收入分析-收入结构", Content: revenueCompositionPrompt},
	{Key: "report.revenue-forecast", Category: promptCategoryReport, Description: "收入分析-收入预测", Content: revenueForecastPrompt},
	{Key: "report.profit-analysis", Category: promptCategoryReport, Description: "收入分析-利润分析", Content: profitAnalysisPrompt},
	{Key: "report.order-trends", Category: promptCategoryReport, Description: "订单分析-订单趋势", Content: orderTrendsPrompt},
	{Key: "report.avg-order-value", Category: promptCategoryReport, Description: "订单分析-客单价", Content: avgOrderValuePrompt},
	{Key: "report.return-analysis", Category: promptCategoryReport, Description: "订单分析-退货分析", Content: returnAnalysisPrompt},
	{Key: "report.traffic-quality-score", Category: promptCategoryReport, Description: "流量质量-流量质量评分", Content: trafficQualityScorePrompt},
	{Key: "report.traffic-efficiency", Category: promptCategoryReport, Description: "流量质量-流量效率", Content: trafficEfficiencyPrompt},
	{Key: "report.traffic-cost", Category: promptCategoryReport, Description: "流量质量-流量成本", Content: trafficCostPrompt},
	{Key: "report.channel-efficiency", Category: promptCategoryReport, Description: "渠道对比-渠道效率", Content: channelEfficiencyPrompt},
	{Key: "report.channel-roi", Category: promptCategoryReport, Description: "渠道对比-渠道ROI", Content: channelRoiPrompt},
	{Key: "report.channel-strategy", Category: promptCategoryReport, Description: "渠道对比-渠道策略", Content: channelStrategyPrompt},
	{Key: "report.channel-analysis", Category: promptCategoryReport, Description: "渠道分析-渠道分析报告", Content: channelAnalysisPrompt},
	{Key: "report.industry-keyword-analysis", Category: promptCategoryReport, Description: "关键词分析-行业热搜词分析报告", Content: industryKeywordAnalysisPrompt},
	{Key: "report.funnel-diagnosis", Category: promptCategoryReport, Description: "转化分析-转化漏斗诊断", Content: funnelDiagnosisPrompt},
	{Key: "report.conversion-bottleneck", Category: promptCategoryReport, Description: "转化分析-转化瓶颈", Content: conversionBottleneckPrompt},
	{Key: "report.conversion-optimization", Category: promptCategoryReport, Description: "转化分析-转化优化", Content: conversionOptimizationPrompt},
	{Key: "report.user-path", Category: promptCategoryReport, Description: "用户行为-用户路径", Content: userPathPrompt},
	{Key: "report.page-dwell", Category: promptCategoryReport, Description: "用户行为-页面停留", Content: pageDwellPrompt},
	{Key: "report.behavior-pattern", Category: promptCategoryReport, Description: "用户行为-行为模式", Content: behaviorPatternPrompt},
	{Key: "report.search-trend-diagnosis", Category: promptCategoryReport, Description: "搜索流量-搜索趋势诊断", Content: searchTrendDiagnosisPrompt},
	{Key: "report.search-traffic-composition", Category: promptCategoryReport, Description: "搜索流量-流量来源构成", Content: searchTrafficCompositionPrompt},
	{Key: "report.search-traffic-forecast", Category: promptCategoryReport, Description: "搜索流量-搜索流量预测", Content: searchTrafficForecastPrompt},
	{Key: "report.search-conversion-analysis", Category: promptCategoryReport, Description: "搜索流量-搜索转化分析", Content: searchConversionAnalysisPrompt},
	{Key: "report.search-bounce-analysis", Category: promptCategoryReport, Description: "搜索流量-搜索跳出分析", Content: searchBounceAnalysisPrompt},
	{Key: "report.search-intent-matching", Category: promptCategoryReport, Description: "搜索流量-搜索意图匹配", Content: searchIntentMatchingPrompt},
	{Key: "report.keyword-roi-analysis", Category: promptCategoryReport, Description: "关键词价值-关键词ROI", Content: keywordRoiAnalysisPrompt},
	{Key: "report.keyword-competition", Category: promptCategoryReport, Description: "关键词价值-关键词竞争", Content: keywordCompetitionPrompt},
	{Key: "report.long-tail-keywords", Category: promptCategoryReport, Description: "关键词价值-长尾关键词", Content: longTailKeywordsPrompt},
	{Key: "report.keyword-product-suggestion", Category: promptCategoryReport, Description: "关键词策略-关键词选品建议", Content: keywordProductSuggestionPrompt},
	{Key: "report.keyword-bidding-strategy", Category: promptCategoryReport, Description: "关键词策略-关键词出价策略", Content: keywordBiddingStrategyPrompt},
	{Key: "report.keyword-combo-optimization", Category: promptCategoryReport, Description: "关键词策略-关键词组合优化", Content: keywordComboOptimizationPrompt},
	{Key: "report.default", Category: promptCategoryReport, Description: "兜底通用经营分析", Content: defaultAnalysisPrompt},

	// ── report：维度后缀提示词（追加到 user prompt 的维度专属指令）──────
	{Key: "report.overall-analysis.suffix", Category: promptCategoryReport, Description: "销售总览-整体经营分析-维度指令", Content: overallAnalysisSuffix},
	{Key: "report.product-analysis.suffix", Category: promptCategoryReport, Description: "商品分析-商品结构分析-维度指令", Content: productAnalysisSuffix},
	{Key: "report.traffic-analysis.suffix", Category: promptCategoryReport, Description: "流量分析-流量运营分析-维度指令", Content: trafficAnalysisSuffix},
	{Key: "report.keyword-analysis.suffix", Category: promptCategoryReport, Description: "关键词分析-搜索关键词策略-维度指令", Content: keywordAnalysisSuffix},
	{Key: "report.daily-summary.suffix", Category: promptCategoryReport, Description: "销售总览-经营日报-维度指令", Content: dailySummarySuffix},
	{Key: "report.weekly-summary.suffix", Category: promptCategoryReport, Description: "销售总览-经营周报-维度指令", Content: weeklySummarySuffix},
	{Key: "report.monthly-summary.suffix", Category: promptCategoryReport, Description: "销售总览-经营月报-维度指令", Content: monthlySummarySuffix},
	{Key: "report.operation-planning.suffix", Category: promptCategoryReport, Description: "销售总览-未来运营计划-维度指令", Content: operationPlanningSuffix},
	{Key: "report.ad-analysis.suffix", Category: promptCategoryReport, Description: "广告分析-投放优化-维度指令", Content: adAnalysisSuffix},
	{Key: "report.customer-analysis.suffix", Category: promptCategoryReport, Description: "客户分析-客户运营-维度指令", Content: customerAnalysisSuffix},
	{Key: "report.sales-trend-diagnosis.suffix", Category: promptCategoryReport, Description: "销售分析-销售趋势诊断-维度指令", Content: salesTrendDiagnosisSuffix},
	{Key: "report.peak-valley-analysis.suffix", Category: promptCategoryReport, Description: "销售分析-销售峰谷分析-维度指令", Content: peakValleyAnalysisSuffix},
	{Key: "report.anomaly-detection.suffix", Category: promptCategoryReport, Description: "销售分析-数据异常检测-维度指令", Content: anomalyDetectionSuffix},
	{Key: "report.promotion-effectiveness.suffix", Category: promptCategoryReport, Description: "营销分析-促销效果评估-维度指令", Content: promotionEffectivenessSuffix},
	{Key: "report.sales-forecast.suffix", Category: promptCategoryReport, Description: "销售分析-销售预测-维度指令", Content: salesForecastSuffix},
	{Key: "report.campaign-analysis.suffix", Category: promptCategoryReport, Description: "营销分析-活动运营效果-维度指令", Content: campaignAnalysisSuffix},
	{Key: "report.ad-spend-analysis.suffix", Category: promptCategoryReport, Description: "广告分析-广告花费分析-维度指令", Content: adSpendAnalysisSuffix},
	{Key: "report.coupon-analysis.suffix", Category: promptCategoryReport, Description: "营销分析-优惠券运营-维度指令", Content: couponAnalysisSuffix},
	{Key: "report.marketing-roi.suffix", Category: promptCategoryReport, Description: "营销分析-营销ROI-维度指令", Content: marketingRoiSuffix},
	{Key: "report.brand-promotion.suffix", Category: promptCategoryReport, Description: "营销分析-品牌推广效果-维度指令", Content: brandPromotionSuffix},
	{Key: "report.revenue-composition.suffix", Category: promptCategoryReport, Description: "收入分析-收入结构-维度指令", Content: revenueCompositionSuffix},
	{Key: "report.revenue-forecast.suffix", Category: promptCategoryReport, Description: "收入分析-收入预测-维度指令", Content: revenueForecastSuffix},
	{Key: "report.profit-analysis.suffix", Category: promptCategoryReport, Description: "收入分析-利润分析-维度指令", Content: profitAnalysisSuffix},
	{Key: "report.order-trends.suffix", Category: promptCategoryReport, Description: "订单分析-订单趋势-维度指令", Content: orderTrendsSuffix},
	{Key: "report.avg-order-value.suffix", Category: promptCategoryReport, Description: "订单分析-客单价-维度指令", Content: avgOrderValueSuffix},
	{Key: "report.return-analysis.suffix", Category: promptCategoryReport, Description: "订单分析-退货分析-维度指令", Content: returnAnalysisSuffix},
	{Key: "report.traffic-quality-score.suffix", Category: promptCategoryReport, Description: "流量质量-流量质量评分-维度指令", Content: trafficQualityScoreSuffix},
	{Key: "report.traffic-efficiency.suffix", Category: promptCategoryReport, Description: "流量质量-流量效率-维度指令", Content: trafficEfficiencySuffix},
	{Key: "report.traffic-cost.suffix", Category: promptCategoryReport, Description: "流量质量-流量成本-维度指令", Content: trafficCostSuffix},
	{Key: "report.channel-efficiency.suffix", Category: promptCategoryReport, Description: "渠道对比-渠道效率-维度指令", Content: channelEfficiencySuffix},
	{Key: "report.channel-roi.suffix", Category: promptCategoryReport, Description: "渠道对比-渠道ROI-维度指令", Content: channelRoiSuffix},
	{Key: "report.channel-strategy.suffix", Category: promptCategoryReport, Description: "渠道对比-渠道策略-维度指令", Content: channelStrategySuffix},
	{Key: "report.channel-analysis.suffix", Category: promptCategoryReport, Description: "渠道分析-渠道分析报告-维度指令", Content: channelAnalysisSuffix},
	{Key: "report.industry-keyword-analysis.suffix", Category: promptCategoryReport, Description: "关键词分析-行业热搜词分析报告-维度指令", Content: industryKeywordAnalysisSuffix},
	{Key: "report.funnel-diagnosis.suffix", Category: promptCategoryReport, Description: "转化分析-转化漏斗诊断-维度指令", Content: funnelDiagnosisSuffix},
	{Key: "report.conversion-bottleneck.suffix", Category: promptCategoryReport, Description: "转化分析-转化瓶颈-维度指令", Content: conversionBottleneckSuffix},
	{Key: "report.conversion-optimization.suffix", Category: promptCategoryReport, Description: "转化分析-转化优化-维度指令", Content: conversionOptimizationSuffix},
	{Key: "report.user-path.suffix", Category: promptCategoryReport, Description: "用户行为-用户路径-维度指令", Content: userPathSuffix},
	{Key: "report.page-dwell.suffix", Category: promptCategoryReport, Description: "用户行为-页面停留-维度指令", Content: pageDwellSuffix},
	{Key: "report.behavior-pattern.suffix", Category: promptCategoryReport, Description: "用户行为-行为模式-维度指令", Content: behaviorPatternSuffix},
	{Key: "report.search-trend-diagnosis.suffix", Category: promptCategoryReport, Description: "搜索流量-搜索趋势诊断-维度指令", Content: searchTrendDiagnosisSuffix},
	{Key: "report.search-traffic-composition.suffix", Category: promptCategoryReport, Description: "搜索流量-流量来源构成-维度指令", Content: searchTrafficCompositionSuffix},
	{Key: "report.search-traffic-forecast.suffix", Category: promptCategoryReport, Description: "搜索流量-搜索流量预测-维度指令", Content: searchTrafficForecastSuffix},
	{Key: "report.search-conversion-analysis.suffix", Category: promptCategoryReport, Description: "搜索流量-搜索转化分析-维度指令", Content: searchConversionAnalysisSuffix},
	{Key: "report.search-bounce-analysis.suffix", Category: promptCategoryReport, Description: "搜索流量-搜索跳出分析-维度指令", Content: searchBounceAnalysisSuffix},
	{Key: "report.search-intent-matching.suffix", Category: promptCategoryReport, Description: "搜索流量-搜索意图匹配-维度指令", Content: searchIntentMatchingSuffix},
	{Key: "report.keyword-roi-analysis.suffix", Category: promptCategoryReport, Description: "关键词价值-关键词ROI-维度指令", Content: keywordRoiAnalysisSuffix},
	{Key: "report.keyword-competition.suffix", Category: promptCategoryReport, Description: "关键词价值-关键词竞争-维度指令", Content: keywordCompetitionSuffix},
	{Key: "report.long-tail-keywords.suffix", Category: promptCategoryReport, Description: "关键词价值-长尾关键词-维度指令", Content: longTailKeywordsSuffix},
	{Key: "report.keyword-product-suggestion.suffix", Category: promptCategoryReport, Description: "关键词策略-关键词选品建议-维度指令", Content: keywordProductSuggestionSuffix},
	{Key: "report.keyword-bidding-strategy.suffix", Category: promptCategoryReport, Description: "关键词策略-关键词出价策略-维度指令", Content: keywordBiddingStrategySuffix},
	{Key: "report.keyword-combo-optimization.suffix", Category: promptCategoryReport, Description: "关键词策略-关键词组合优化-维度指令", Content: keywordComboOptimizationSuffix},
	{Key: "report.default.suffix", Category: promptCategoryReport, Description: "兜底通用经营分析-维度指令", Content: defaultAnalysisSuffix},

	// ── report：用户提示词基础模板（含占位符，getReportUserPrompt 使用）──
	{Key: "report.user-base", Category: promptCategoryReport, Description: "AI 分析报告用户提示词基础模板", Content: reportUserBaseTemplate},
	{Key: "report.format-rules", Category: promptCategoryReport, Description: "报告排版规范（已并入各维度系统提示词，此处供参考）", Content: reportFormatRules},

	// ── industry：行业数据生成（十一大章节） ────────────────────────────
	{Key: "industry.system", Category: promptCategoryIndustry, Description: "行业数据-总系统提示词（供参考）", Content: industryDataSystemPrompt},
	{Key: "industry.batch1", Category: promptCategoryIndustry, Description: "行业数据-批次1 基础数据与近期动态", Content: industryBatch1Prompt},
	{Key: "industry.batch2", Category: promptCategoryIndustry, Description: "行业数据-批次2 综合总结与未来建议", Content: industryBatch2Prompt},
	{Key: "industry.batch3", Category: promptCategoryIndustry, Description: "行业数据-批次3 选品分析与广告投放", Content: industryBatch3Prompt},
	{Key: "industry.batch4", Category: promptCategoryIndustry, Description: "行业数据-批次4 用户画像", Content: industryBatch4Prompt},
	{Key: "industry.batch5", Category: promptCategoryIndustry, Description: "行业数据-批次5 竞品分析与政策合规", Content: industryBatch5Prompt},
	{Key: "industry.batch6", Category: promptCategoryIndustry, Description: "行业数据-批次6 财务利润与售后服务", Content: industryBatch6Prompt},
	{Key: "industry.batch7", Category: promptCategoryIndustry, Description: "行业数据-批次7 全国区域营销分析", Content: industryBatch7Prompt},
	{Key: "industry.user-context", Category: promptCategoryIndustry, Description: "行业数据-用户上下文提示词模板（占位符: 行业/日期/星期/季节/临近节点/历史数据）", Content: industryUserContextPrompt},
	{Key: "industry.format-warning", Category: promptCategoryIndustry, Description: "行业数据-重试格式警告模板（占位符: 格式错误原因）", Content: industryFormatWarningPrompt},

	// ── product_copy：产品文案营销方案 ──────────────────────────────────
	{Key: "product_copy.system-fresh-food", Category: promptCategoryProductCopy, Description: "产品文案-大闸蟹/生鲜水产系统提示词", Content: productCopySystemPromptFreshFood},
	{Key: "product_copy.system-generic", Category: promptCategoryProductCopy, Description: "产品文案-通用电商系统提示词", Content: productCopySystemPromptGeneric},
	{Key: "product_copy.system-template", Category: promptCategoryProductCopy, Description: "产品文案-指定行业系统提示词模板（占位符: 类目名/子类目列表）", Content: productCopySystemPromptTemplate},
	{Key: "product_copy.system-region-keywords", Category: promptCategoryProductCopy, Description: "产品文案-省域搜索关键词生成系统提示词", Content: productCopyRegionKeywordsSystemPrompt},
	{Key: "product_copy.user-region-keywords", Category: promptCategoryProductCopy, Description: "产品文案-省域搜索关键词生成用户提示词模板（占位符: 行业名称/省份列表）", Content: productCopyRegionKeywordsUserPrompt},
	{Key: "product_copy.user-requirements", Category: promptCategoryProductCopy, Description: "产品文案-用户提示词生成要求模板（占位符: 品牌名/SKU数等）", Content: productCopyUserRequirementsTemplate},

	// ── market_index：市场指数生成 ──────────────────────────────────────
	{Key: "market_index.system-fresh-food", Category: promptCategoryMarketIndex, Description: "市场指数-大闸蟹行业系统提示词", Content: marketIndexFreshFoodPrompt},
	{Key: "market_index.system-template", Category: promptCategoryMarketIndex, Description: "市场指数-指定行业系统提示词模板（占位符: 行业名/类目列表/行业名/类目列表）", Content: marketIndexSystemTemplate},
	{Key: "market_index.user-daily-fresh", Category: promptCategoryMarketIndex, Description: "市场指数-单日生成用户提示词（大闸蟹）（占位符: 日期/昨日参考/日期）", Content: marketIndexUserDailyFresh},
	{Key: "market_index.user-daily-generic", Category: promptCategoryMarketIndex, Description: "市场指数-单日生成用户提示词（通用）（占位符: 日期/昨日参考/行业名/日期/领涨类目）", Content: marketIndexUserDailyGeneric},
	{Key: "market_index.user-month-fresh", Category: promptCategoryMarketIndex, Description: "市场指数-单月生成用户提示词（大闸蟹）（占位符: 年/月名/首日/末日/日期前缀）", Content: marketIndexUserMonthFresh},
	{Key: "market_index.user-month-generic", Category: promptCategoryMarketIndex, Description: "市场指数-单月生成用户提示词（通用）（占位符见 buildMonthPrompt）", Content: marketIndexUserMonthGeneric},

	// ── cost_analysis：成本分析 ─────────────────────────────────────────
	{Key: "cost_analysis.system", Category: promptCategoryCost, Description: "成本分析-系统提示词", Content: costAnalysisSystemPrompt},
	{Key: "cost_analysis.user-upload", Category: promptCategoryCost, Description: "成本分析-文件上传解析用户提示词模板（占位符: 文件名/文件内容）", Content: costAnalysisUserUpload},
	{Key: "cost_analysis.user-json", Category: promptCategoryCost, Description: "成本分析-JSON数据解析用户提示词模板（占位符: 文件名/表头/数据行）", Content: costAnalysisUserJSON},

	// ── data_ingestion：灵活数据入库 ────────────────────────────────────
	{Key: "data_ingestion.flexible-facts", Category: promptCategoryIngestion, Description: "灵活数据入库-结构化提取提示词", Content: flexibleFactsExtractionPrompt},

	// ── page_layout：数据看板布局生成 ───────────────────────────────────
	{Key: "page_layout.system", Category: promptCategoryPageLayout, Description: "数据看板-布局生成系统提示词", Content: pageLayoutGenerationPrompt},

	// 注：jd_traffic 热搜关键词已改为完全使用商家后台采集数据（jd_traffic.go jdCollectedHotKeywords），
	// 原 AI 生成提示词（jd_traffic.system-keywords / user-keywords）已随生成链路一并移除。

	// ── ai_processing：AI 加工流水线 ────────────────────────────────────
	{Key: "ai_processing.stage-analysis", Category: promptCategoryAiProcess, Description: "AI加工-分析阶段默认指令", Content: aiProcessingStageAnalysisInstruction},
	{Key: "ai_processing.stage-finalize", Category: promptCategoryAiProcess, Description: "AI加工-收尾阶段默认指令", Content: aiProcessingStageFinalizeInstruction},
	{Key: "ai_processing.stage-header", Category: promptCategoryAiProcess, Description: "AI加工-阶段提示词头部", Content: aiProcessingStagePromptHeader},
	{Key: "ai_processing.stage-fallback", Category: promptCategoryAiProcess, Description: "AI加工-阶段指令兜底", Content: aiProcessingStageFallbackInstruction},

	// ── workflow：工作流默认节点提示词 ──────────────────────────────────
	{Key: "workflow.node-summary", Category: promptCategoryWorkflow, Description: "工作流-总结节点默认提示词", Content: workflowNodeSummaryPrompt},
	{Key: "workflow.node-extract", Category: promptCategoryWorkflow, Description: "工作流-信息抽取节点默认提示词", Content: workflowNodeExtractPrompt},
	{Key: "workflow.node-classify", Category: promptCategoryWorkflow, Description: "工作流-分类节点默认提示词", Content: workflowNodeClassifyPrompt},
	{Key: "workflow.node-reason", Category: promptCategoryWorkflow, Description: "工作流-推理节点默认提示词", Content: workflowNodeReasonPrompt},
	{Key: "workflow.node-generate", Category: promptCategoryWorkflow, Description: "工作流-生成节点默认提示词", Content: workflowNodeGeneratePrompt},
	{Key: "workflow.curation-system", Category: promptCategoryWorkflow, Description: "工作流-数据治理节点默认系统提示词", Content: workflowCurationSystemPrompt},
	{Key: "workflow.curation-instruction", Category: promptCategoryWorkflow, Description: "工作流-数据治理节点默认指令", Content: workflowCurationInstruction},
	{Key: "workflow.curation-schema", Category: promptCategoryWorkflow, Description: "工作流-数据治理节点输出JSON schema", Content: workflowCurationSchema},
	{Key: "workflow.chart-system", Category: promptCategoryWorkflow, Description: "工作流-图表设计节点默认系统提示词", Content: workflowChartSystemPrompt},
	{Key: "workflow.chart-instruction", Category: promptCategoryWorkflow, Description: "工作流-图表设计节点默认指令", Content: workflowChartInstruction},
	{Key: "workflow.chart-schema", Category: promptCategoryWorkflow, Description: "工作流-图表设计节点输出JSON schema", Content: workflowChartSchema},
	{Key: "workflow.test-run-default", Category: promptCategoryWorkflow, Description: "工作流-测试运行默认执行提示词", Content: workflowTestRunDefaultPrompt},

	// ── plan：执行方案 AI 工作流提示词组（2026-10-21）──────────────────────
	{Key: "plan.execution-system", Category: promptCategoryWorkflow, Description: "执行方案-系统提示词（只输出结果、禁止解释原因）", Content: executionPlanSystemPrompt},
	{Key: "plan.execution-schema", Category: promptCategoryWorkflow, Description: "执行方案-输出 JSON 结构说明（A 组：目标与关键词）", Content: executionPlanSchemaPrompt},
	{Key: "plan.execution-part2-schema", Category: promptCategoryWorkflow, Description: "执行方案-输出 JSON 结构说明（B 组：行动计划与运营保障，已由单周期 schema 取代）", Content: executionPlanPart2SchemaPrompt},
	{Key: "plan.execution-period-schema", Category: promptCategoryWorkflow, Description: "执行方案-输出 JSON 结构说明（单周期：日/周/月/季度各调用一次）", Content: executionPlanPeriodSchemaPrompt},
	{Key: "plan.execution-support-schema", Category: promptCategoryWorkflow, Description: "执行方案-输出 JSON 结构说明（回执要求与调整说明）", Content: executionPlanSupportSchemaPrompt},
	{Key: "plan.execution-user", Category: promptCategoryWorkflow, Description: "执行方案-用户提示词模板（{{name}} 占位）", Content: executionPlanUserPrompt},
	{Key: "plan.execution-autoreceipt", Category: promptCategoryWorkflow, Description: "执行方案-上期达成对比（新采集数据自动回执）使用说明", Content: executionPlanAutoReceiptInstruction},
	{Key: "plan.execution-chart-schema", Category: promptCategoryWorkflow, Description: "执行方案-全章节图表数据结构说明（C 组）", Content: executionPlanChartSchemaPrompt},

	// ── assistant：小程序 AI 经营助手（2026-11-20）────────────────────────
	{Key: "assistant.system", Category: promptCategoryAssistant, Description: "小程序AI经营助手-系统提示词（身份/数据/风格约束）", Content: wxAssistantDefaultSystemPrompt},

	// ── content_pipeline：星图页面内容生成（2026-12-01）──────────────────
	// 改提示词无需重新编译：直接 UPDATE ai_prompts.content 即生效（getPrompt 每次直查 DB）。
	{Key: "content_pipeline.system", Category: promptCategoryContentPipeline, Description: "内容生成-系统提示词（写作规范 + 精简30% + JSON 输出协议）", Content: contentPipelineSystemPrompt},
	{Key: "content_pipeline.page", Category: promptCategoryContentPipeline, Description: "内容生成-页面任务提示词模板（占位符：星域序号/星域名/页面名/章节数/章节清单/章节数）", Content: contentPipelinePageUserPromptTemplate},
}

// initPromptStore 初始化提示词存储：注入 DB 句柄并幂等写入种子数据。
func initPromptStore(db *sql.DB) {
	promptsDB = db
	seedPromptDefaults(db)
}

// seedPromptDefaults 幂等写入种子提示词：仅插入 ai_prompts 表不存在的 key，
// 保留用户已修改的内容；更新已存在记录的 updated_at 便于人工排查最近改动。
func seedPromptDefaults(db *sql.DB) {
	inserted, skipped := 0, 0
	for _, def := range promptDefaults {
		res, err := db.Exec(`INSERT INTO ai_prompts (prompt_key, category, content, description, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, NOW(), NOW())
			ON DUPLICATE KEY UPDATE updated_at = NOW()`,
			def.Key, def.Category, def.Content, def.Description)
		if err != nil {
			log.Printf("[ai_prompts] 种子写入失败 key=%s: %v", def.Key, err)
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			inserted++
		} else {
			skipped++
		}
	}
	log.Printf("[ai_prompts] 提示词种子初始化完成：新增 %d，已存在保留 %d，共 %d", inserted, skipped, len(promptDefaults))
}

// getPrompt 读取提示词：优先 DB（is_active=1 且非空），缺失/失败回退代码内默认值。
func getPrompt(key string) string {
	if promptsDB != nil {
		var content string
		var active int
		err := promptsDB.QueryRow(`SELECT content, is_active FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&content, &active)
		if err == nil && active == 1 && content != "" {
			return content
		}
	}
	for _, def := range promptDefaults {
		if def.Key == key {
			return def.Content
		}
	}
	return ""
}

// getPromptf 读取模板型提示词并应用格式化参数（占位符顺序与调用方传参一一对应）。
func getPromptf(key string, args ...interface{}) string {
	return fmt.Sprintf(getPrompt(key), args...)
}
