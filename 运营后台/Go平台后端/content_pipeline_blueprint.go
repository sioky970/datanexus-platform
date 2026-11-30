package main

import (
	"fmt"
	"strings"
)

// ════════════════════════════════════════════════════════════════════════════
// 内容生成流水线 · 页面蓝图（2026-12-01）
//
// 为什么要有这个文件
//   旧链路按「分析维度」切任务：42 个维度 = 42 次 AI 调用，每次都要重新装载一遍
//   店铺上下文（30 天采集事实 / 关键词排名 / 渠道 / 日历），实测单维度平均 1.7 分钟，
//   全量 35 分钟以上；而且维度顺序与用户在星图上看到的「星域 → 页面 → 章节」毫无关系，
//   用户看到的是一堆散装进度，不是一条经营动线。
//
// 新链路按「星图页面」切任务：一个页面 = 一次 AI 调用 = 该页面全部章节一次产出。
//   - 调用数 42 → 15，上下文只装载一次（system 前缀固定，命中上下文缓存）
//   - 页内章节共享同一份数据视角，交叉引用不会再自相矛盾（旧链路各维度各写各的）
//   - 进度天然是三层：星域 → 页面 → 章节，前端可以照着星图画
//
// 铁律
//   1. contentChapter.Code 必须与前端 DimItem.code 完全一致 —— 它是
//      analysis_report_cache.entry_code 的主键组成部分，改一个字符前端就读不到。
//   2. 蓝图顺序即生成顺序，也是前端进度条的展示顺序。
//   3. 只允许改「分组」和「提示词」，不允许新增不在前端页面里出现的章节。
// ════════════════════════════════════════════════════════════════════════════

// contentChapter 一个章节 = 前端页面里的一个分析维度卡片
type contentChapter struct {
	Code  string
	Label string
	// Focus 该章节必须回答的问题，直接取自前端维度卡片的 desc，写进提示词
	Focus string
}

// contentPageTask 一个页面 = 一次 AI 调用（或一条旁路任务）
type contentPageTask struct {
	Key           string
	Label         string
	DomainID      string
	DomainIndex   string
	DomainLabel   string
	DomainColor   string
	Constellation string
	// Kind: page（页面级 AI 调用）/ industry / market / plan（旁路，复用既有链路）
	Kind      string
	Chapters  []contentChapter
	MaxTokens int
	// Note 旁路任务的说明，直接展示在进度面板
	Note string
}

const (
	contentTaskKindPage     = "page"
	contentTaskKindIndustry = "industry"
	contentTaskKindMarket   = "market"
	contentTaskKindPlan     = "plan"
)

// contentPipelineBlueprint 星图 5 星域 / 18 页面 / 45 章节的完整映射。
// 注意顺序：先探路（卖什么）→ 引流（怎么被看见）→ 转化（怎么成交）→ 复盘（怎么迭代）→ 谋势（看未来）。
var contentPipelineBlueprint = []contentPageTask{
	// ── 01 探路 ────────────────────────────────────────────────────────────
	{
		Key: "industry-data", Label: "行业数据",
		DomainID: "setup", DomainIndex: "01", DomainLabel: "探路", DomainColor: "#38bdf8",
		Constellation: "市场机会", Kind: contentTaskKindIndustry,
		Note: "复用行业数据十章节链路（含行业榜单采集校验）",
	},
	{
		Key: "market-index", Label: "市场指数",
		DomainID: "setup", DomainIndex: "01", DomainLabel: "探路", DomainColor: "#38bdf8",
		Constellation: "市场机会", Kind: contentTaskKindMarket,
		Note: "市场指数按日独立生成，本流水线不重复触发，避免同日重复计费",
	},
	{
		Key: "industry-keyword-analysis", Label: "关键词分析",
		DomainID: "setup", DomainIndex: "01", DomainLabel: "探路", DomainColor: "#38bdf8",
		Constellation: "需求洞察", Kind: contentTaskKindPage, MaxTokens: 8000,
		Chapters: []contentChapter{
			{"industry-keyword-analysis", "行业热搜词分析", "行业热搜词榜的结构与机会词：热度分层、品牌词/通用词占比、与店铺在售类目的匹配缺口、可切入的机会词"},
		},
	},

	// ── 02 引流 ────────────────────────────────────────────────────────────
	{
		Key: "traffic-quality", Label: "流量质量",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "流量总览", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"traffic-quality-score", "流量质量评估", "流量真实性、有效流量占比、异常流量识别、质量评分"},
			{"traffic-efficiency", "流量效率分析", "各渠道 CTR / 转化率 / UV 价值对比、效率趋势与优化方向"},
			{"traffic-cost", "流量成本分析", "各渠道获客成本、CPC/CPM、投入产出比、成本压降空间"},
		},
	},
	{
		Key: "search-traffic-analysis", Label: "搜索流量",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "搜索", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"search-trend-diagnosis", "搜索趋势诊断", "搜索曝光趋势、周期性规律、增长与衰退信号"},
			{"search-traffic-composition", "搜索流量构成", "关键词流量贡献度、品牌词与通用词占比、来源结构"},
			{"search-traffic-forecast", "搜索流量预测", "基于历史趋势的短期预测、旺季预估、波动风险"},
		},
	},
	{
		Key: "search-quality-analysis", Label: "搜索质量",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "搜索", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"search-conversion-analysis", "搜索转化分析", "搜索整体转化率、各词转化效率差异、高转化词特征"},
			{"search-bounce-analysis", "搜索跳出分析", "搜索跳出率、高跳出词识别、跳出原因与改善"},
			{"search-intent-matching", "搜索意图匹配", "搜索意图分类、词与商品匹配度、意图偏差与优化"},
		},
	},
	{
		Key: "keyword-value-analysis", Label: "关键词价值",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "搜索", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"keyword-roi-analysis", "关键词 ROI", "各词投产比、高 ROI 词识别、低效词淘汰"},
			{"keyword-competition", "关键词竞争度", "竞争激烈度评估、优势词识别、突围机会"},
			{"long-tail-keywords", "长尾词挖掘", "长尾潜力、低竞争高转化词、扩展方向"},
		},
	},
	{
		Key: "keyword-strategy-analysis", Label: "关键词策略",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "搜索", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"keyword-product-suggestion", "关键词选品", "词与商品匹配、高潜力词配对、标题覆盖优化"},
			{"keyword-bidding-strategy", "出价策略", "出价合理性、预算分配、分时出价"},
			{"keyword-combo-optimization", "词组合优化", "组合效果评估、核心词与拓展词搭配、词矩阵"},
		},
	},
	{
		Key: "channel-analysis", Label: "渠道分析",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "渠道", Kind: contentTaskKindPage, MaxTokens: 12000,
		Chapters: []contentChapter{
			{"channel-analysis", "渠道分析", "渠道流量结构与入口格局、核心渠道效率横评、高价值渠道机会、成交贡献结构、广告渠道效率、协同承接、优化行动清单"},
		},
	},
	{
		Key: "channel-comparison", Label: "渠道对比",
		DomainID: "traffic", DomainIndex: "02", DomainLabel: "引流", DomainColor: "#8b7cff",
		Constellation: "渠道", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"channel-efficiency", "渠道效率对比", "各渠道流量效率横评、CTR/转化率/UV 价值排名、效率趋势"},
			{"channel-roi", "渠道 ROI", "各渠道投产比、ROI 趋势、边际效益与预算分配"},
			{"channel-strategy", "渠道策略优化", "渠道组合优化、拓展方向、低效渠道诊断与运营策略"},
		},
	},

	// ── 03 转化 ────────────────────────────────────────────────────────────
	{
		Key: "conversion-analysis", Label: "转化分析",
		DomainID: "conversion", DomainIndex: "03", DomainLabel: "转化", DomainColor: "#34d399",
		Constellation: "转化链路", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"funnel-diagnosis", "转化漏斗诊断", "漏斗各环节转化率、健康度评估、趋势与对标"},
			{"conversion-bottleneck", "转化瓶颈", "瓶颈环节识别、流失定位、根因与影响"},
			{"conversion-optimization", "转化优化策略", "提升策略、A/B 测试方向、各环节优化与预期效果"},
		},
	},
	{
		Key: "user-behavior", Label: "用户行为",
		DomainID: "conversion", DomainIndex: "03", DomainLabel: "转化", DomainColor: "#34d399",
		Constellation: "转化链路", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"user-path", "用户路径", "浏览路径、关键页面流转、进出口分析、路径优化"},
			{"page-dwell", "页面停留", "停留时长、跳出率、高粘性页面特征、体验优化"},
			{"behavior-pattern", "行为模式", "行为分类、高价值行为、时段规律、个性化运营"},
		},
	},
	{
		Key: "sales-analysis", Label: "销售分析",
		DomainID: "conversion", DomainIndex: "03", DomainLabel: "转化", DomainColor: "#34d399",
		Constellation: "成交结构", Kind: contentTaskKindPage, MaxTokens: 20000,
		Chapters: []contentChapter{
			{"sales-trend-diagnosis", "销售趋势诊断", "日/周/月销售趋势、增长率、环比同比、季节性"},
			{"peak-valley-analysis", "峰谷分析", "销售高峰/低谷时段、高峰驱动因素、品类关联"},
			{"anomaly-detection", "异常波动检测", "异常识别、根因、影响评估、恢复建议"},
			{"sales-forecast", "销售预测", "短期预测、置信区间、关键假设、风险提示"},
		},
	},
	{
		Key: "order-analysis", Label: "订单分析",
		DomainID: "conversion", DomainIndex: "03", DomainLabel: "转化", DomainColor: "#34d399",
		Constellation: "成交结构", Kind: contentTaskKindPage, MaxTokens: 16000,
		Chapters: []contentChapter{
			{"order-trends", "订单趋势", "订单量趋势、时段分布、波动规律"},
			{"avg-order-value", "客单价", "客单价趋势、分布区间、驱动因素与提升策略"},
			{"return-analysis", "退货分析", "退货率趋势、退货原因、高退货商品、改善策略"},
		},
	},

	// ── 04 复盘 ────────────────────────────────────────────────────────────
	{
		// 9 个章节拆两组：单次输出 9 份 600 字正文会顶到 20k token 上限，
		// 拆成「经营总览 5 章 + 周期总结 4 章」两组并发，总耗时不变但不会被截断。
		Key: "reports-overview", Label: "分析报告 · 经营总览",
		DomainID: "review", DomainIndex: "04", DomainLabel: "复盘", DomainColor: "#fbbf24",
		Constellation: "AI 诊断", Kind: contentTaskKindPage, MaxTokens: 24000,
		Chapters: []contentChapter{
			{"overall-analysis", "总体分析", "销售额、流量、转化、商品、口碑的综合诊断与优先级排序"},
			{"product-analysis", "商品分析", "商品结构、爆款与滞销、SKU 贡献度、价格带"},
			{"traffic-analysis", "流量分析", "渠道结构、来源质量、搜索漏斗、推荐与外部引流"},
			{"keyword-analysis", "关键词分析", "关键词排名、曝光、点击、转化效率与投放建议"},
			{"operation-planning", "未来运营规划", "商品调整、广告优化、活动参与的具体行动计划"},
		},
	},
	{
		Key: "reports-summary", Label: "分析报告 · 周期总结",
		DomainID: "review", DomainIndex: "04", DomainLabel: "复盘", DomainColor: "#fbbf24",
		Constellation: "AI 诊断", Kind: contentTaskKindPage, MaxTokens: 20000,
		Chapters: []contentChapter{
			{"daily-summary", "日报总结", "当日核心指标、当日异常与机会"},
			{"weekly-summary", "周报总结", "本周趋势与环比、重点问题、下周建议"},
			{"monthly-summary", "月报总结", "月度趋势、同比环比、待办清单、下月规划"},
			{"customer-analysis", "客户分析", "客户分层、复购、生命周期价值、流失预警"},
		},
	},
	{
		Key: "solution-execution", Label: "执行方案",
		DomainID: "review", DomainIndex: "04", DomainLabel: "复盘", DomainColor: "#fbbf24",
		Constellation: "行动", Kind: contentTaskKindPlan,
		Note: "复用 wf-plan-exec 四周期方案链路（日/周/月/季度）",
	},

	// ── 05 谋势 ────────────────────────────────────────────────────────────
	{
		// 三个虚拟页面共用一次调用：时间节点 / 机会窗口 / 行动建议本就该同源，
		// 分三次调用会出现节点对不上窗口的低级矛盾。
		Key: "foresight", Label: "未来推演",
		DomainID: "foresight", DomainIndex: "05", DomainLabel: "谋势", DomainColor: "#f472b6",
		Constellation: "未来推演", Kind: contentTaskKindPage, MaxTokens: 20000,
		Chapters: []contentChapter{
			{"foresight-calendar", "时间节点", "未来 90 天的经营节点：节日大促、平台活动、季节拐点，含日期、剩余天数、热度、备货/上新/清仓要点"},
			{"foresight-window", "机会窗口", "每个机会窗口的起止区间、价格方向（提价/守价/让利）、促销力度、机会强度与依据"},
			{"foresight-action", "行动建议", "按优先级 P0/P1/P2 给出行动项，含责任领域、具体动作、判断依据"},
		},
	},
}

// contentPipelinePageIndex pageKey → 蓝图项
var contentPipelinePageIndex = func() map[string]contentPageTask {
	index := make(map[string]contentPageTask, len(contentPipelineBlueprint))
	for _, page := range contentPipelineBlueprint {
		index[page.Key] = page
	}
	return index
}()

// contentPipelineChapterCount 全流水线章节总数（含旁路任务按 1 计）
func contentPipelineChapterCount() int {
	total := 0
	for _, page := range contentPipelineBlueprint {
		if len(page.Chapters) == 0 {
			total++
			continue
		}
		total += len(page.Chapters)
	}
	return total
}

// ════════════════════════════════════════════════════════════════════════════
// 提示词
//
// 三个 key 都登记进 ai_prompts 表（见 ai_prompts.go promptDefaults），
// 调措辞不用重新编译，UPDATE content 即可生效。
// ════════════════════════════════════════════════════════════════════════════

// contentPipelineSystemPrompt 共享系统提示：写作规范 + 输出协议。
// 放 system 消息最前面，跨页面任务前缀完全一致，可命中上下文缓存。
const contentPipelineSystemPrompt = `你是电商店铺的资深经营分析师，写给店铺老板看的。老板只有 3 分钟，要的是「哪里有问题、怎么改、改多少」。

【写作硬规则】
1. 每个章节正文 300–380 字（表格不计入），比常规分析报告压减 50% 以上。删掉行业背景、方法论说明、意义阐述、客套开场、指标定义复述。
2. 章节结构固定三段，顺序不可变更：
   **一句结论**：35 字内，必须同时含关键数字和方向判断。
   ### 数据表现
   一个 Markdown 表格，表格后最多 1 句解读（不超过 30 字）。
   ### 动作建议
   2 条编号列表（1. 2.），每条不超过 30 字，必须写成「对象 + 动作 + 幅度」，例如「主推 SKU-A 提价 5%，测试 3 天转化率」。
3. 表格是数据承载体，**绝不精简列**：数值列带单位与正负号，缺失写「—」，不允许为了压缩篇幅把表格改写成段落。但行数按 8 行封顶：数据项超过 8 项时只留差异最大的 8 行，其余合并为一行「其他」。
4. 禁止出现：开场白、「综上所述」「建议持续关注」「需要重视」「加强管理」这类不落地的空话、放之四海皆准的通用建议。
5. 只使用上下文里出现的数值，严禁编造。上下文没有的指标写「数据未采集」并说明缺哪个字段，不要估算，不要用行业均值冒充店铺数据。
6. 标题层级只用 ### 和加粗（渲染器只解析 # / ## / ###，#### 会原样输出成文字）。
7. 金额统一为元（超过 1 万用「万元」），比率保留 1 位小数并带 %。

【输出协议 · 严格】
按下面的分隔符逐段输出。不要输出 JSON，不要代码块围栏，不要任何开场或结尾说明：

<<<SECTION code=章节编码>>>
该章节的完整 Markdown
<<<END>>>

- 每个章节一段，顺序必须与任务里给的章节顺序一致。
- code 逐字照抄任务里给的编码，不能少、不能多、不能改写。
- 段内 Markdown 可以自由使用换行、引号（中英文均可）、竖线，不需要做任何转义。
- Markdown 里的数值表格会被前端自动转成折线/柱状/饼图，因此不需要另外输出图表数据。
- 章节之间不要写分隔线、不要写「第 N 段」之类的过渡语。`

// contentPipelinePageUserPromptTemplate 页面任务提示词。
// 占位符顺序：星域序号、星域名、页面名、章节数、章节清单、章节数
const contentPipelinePageUserPromptTemplate = `【本轮任务】%s %s ／ 页面「%s」

为下面 %d 个章节各写一份内容，按此顺序放进 sections 数组：

%s

%d 个章节全部都要返回，不允许省略、合并或调换顺序；code 逐字照抄。`

// contentPipelineChapterLine 章节清单单行
func contentPipelineChapterLine(idx int, chapter contentChapter) string {
	return fmt.Sprintf("%d. code=%s｜名称=%s｜必须回答：%s", idx, chapter.Code, chapter.Label, chapter.Focus)
}

// buildContentPipelinePagePrompt 组装页面任务提示词
func buildContentPipelinePagePrompt(page contentPageTask) string {
	lines := make([]string, 0, len(page.Chapters))
	for i, chapter := range page.Chapters {
		lines = append(lines, contentPipelineChapterLine(i+1, chapter))
	}
	body := strings.Join(lines, "\n")
	if tpl := strings.TrimSpace(getPrompt("content_pipeline.page")); tpl != "" {
		return fmt.Sprintf(tpl, page.DomainIndex, page.DomainLabel, page.Label, len(page.Chapters), body, len(page.Chapters))
	}
	return fmt.Sprintf(contentPipelinePageUserPromptTemplate,
		page.DomainIndex, page.DomainLabel, page.Label, len(page.Chapters), body, len(page.Chapters))
}
