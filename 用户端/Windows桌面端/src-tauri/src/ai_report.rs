use calamine::{open_workbook_auto, Reader, Data};
use reqwest::Client;
use serde::{Deserialize, Serialize};
use std::fs;
use std::path::Path;

/// 默认 DeepSeek API Key
/// 备份仓库已脱敏：原硬编码密钥已移除（请轮换该密钥），如需本地直连请通过环境变量或设置页自行配置
pub const DEFAULT_API_KEY: &str = "";

/// 默认管理端服务器地址（商家通过此地址登录、调用 AI、查询余额）
pub const DEFAULT_ADMIN_SERVER_URL: &str = "http://124.223.90.124:8081";

/// 文件类型分类
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub enum FileCategory {
    Data,       // xlsx, xls, csv
    Document,   // txt, md, docx, pdf
}

/// 单个文件的提取内容
#[derive(Debug, Clone, Serialize)]
pub struct FileContent {
    pub filename: String,
    pub content: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub category: Option<FileCategory>,
}

/// 带分类的文件内容（分组分析用）
#[derive(Debug, Clone)]
pub struct FileGroup {
    pub category: FileCategory,
    pub files: Vec<FileContent>,
    pub total_chars: usize,
}

/// 扫描到的文件信息（扩展版，含分类）
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ScannedFileInfo {
    pub name: String,
    pub size: u64,
    pub ext: String,
    pub category: String,  // "data" | "document"
    #[serde(default)]
    pub parse_failed: bool,
}

/// 分析步骤进度（通过 Tauri event 推送）
#[derive(Debug, Clone, Serialize)]
pub struct AnalysisProgress {
    pub step: u32,
    pub total_steps: u32,
    pub step_label: String,
    pub status: String,  // "running" | "done" | "error"
}

/// 完整分析结果
#[derive(Debug, Clone, Serialize)]
pub struct AnalysisResult {
    pub markdown: String,
    pub data_summary: String,
    pub doc_summary: String,
    pub metadata: AnalysisMetadata,
}

#[derive(Debug, Clone, Serialize)]
pub struct AnalysisMetadata {
    pub total_files: usize,
    pub data_files: usize,
    pub doc_files: usize,
    pub total_chars_processed: usize,
    pub api_calls: u32,
    pub timestamp: String,
}

/// DeepSeek API 请求体
#[derive(Serialize)]
struct ChatRequest {
    model: String,
    messages: Vec<ChatMessage>,
    temperature: f32,
    max_tokens: u32,
}

#[derive(Serialize)]
struct ChatMessage {
    role: String,
    content: String,
}

/// DeepSeek API 响应体
#[derive(Deserialize)]
struct ChatResponse {
    choices: Vec<ChatChoice>,
}

#[derive(Deserialize)]
struct ChatChoice {
    message: ChatMessageResp,
}

#[derive(Deserialize)]
struct ChatMessageResp {
    content: String,
}

// ==================== 预设提示词模板 ====================

pub fn get_template_prompt(template_id: &str) -> &'static str {
    match template_id {
        "weekly_summary" => r#"你是一位资深电商数据分析师。请基于以下数据，撰写一份专业周报总结，用结构化组件输出。

## 分析要求
1. 核心指标概览：销售额、订单量、流量、转化率、客单价的本周表现
2. 环比/同比分析：各指标相比上周（或前一周期）的变化方向与幅度
3. 亮点与问题：数据中表现突出的方面及需要警惕的恶化趋势
4. 优化建议：基于数据的具体可执行建议（按优先级排列）

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。

## 可用组件
- `hero`：{type, title, subtitle?, tags?, color?}
- `section`：{type, title, subtitle?}
- `kpi_grid`：{type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}
- `callout`：{type, level?: \"info|success|warning|danger\", title, desc?}
- `table`：{type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：{type, title?, items: [{label, value: number, color?}]}
- `line_chart`：{type, title?, xAxis: string[], series: [{name, data: number[], color?}]}
- `donut_chart`：{type, title?, items: [{label, value: number, color?}]}
- `list`：{type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `comparison`：{type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `tags`：{type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：{type, text, author?}
- `markdown`：{type, content}

颜色：primary/emerald/amber/red/blue/purple/pink/teal

## 页面结构（9-14 blocks）
1. `hero`：周报标题 + 日期范围 + 关键词标签
2. `kpi_grid`：4-6 个核心指标（含环比 delta）
3. `callout`(info)：执行摘要
4. `section` + `table`：环比/同比数据对比表（列：指标/本周/上周/环比/同比/趋势）
5. `section` + `bar_chart`：各指标周环比柱状图
6. `section` + `line_chart`：日趋势折线（如有日粒度数据）
7. `section` + `list`(check)：本周亮点
8. `section` + `list`(dot)：需关注问题
9. `section` + `list`(number)：优化建议（按优先级）
10. `quote`：核心总结

## 硬性要求
- 数据必须来自文件真实计算，不得编造。
- kpi_grid 中每个指标必须有 delta 和 trend 字段。
- JSON 合法，中文不含未转义双引号。
- blocks 数量 9-14 个。
- 建议部分需具体可执行，非空泛口号。"#,

        "trend_analysis" => r#"你是一位资深电商数据分析师，专精趋势识别与异常检测。请基于以下数据输出结构化趋势分析报告。

## 分析要求
1. 整体趋势判断：识别核心指标的增长/下降/震荡趋势，给出趋势强度判断
2. 异常波动检测：标记数据中的异常点（突增/突降/断崖），分析可能原因
3. 周期性规律：识别周内波动、月度趋势、季节性模式
4. 短期预测与风险：基于趋势外推给出 1-4 周预测和潜在风险

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。

## 可用组件
- `hero`：{type, title, subtitle?, tags?, color?}
- `section`：{type, title, subtitle?}
- `kpi_grid`：{type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}
- `callout`：{type, level?: \"info|success|warning|danger\", title, desc?}
- `table`：{type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：{type, title?, items: [{label, value: number, color?}]}
- `line_chart`：{type, title?, xAxis: string[], series: [{name, data: number[], color?}]}
- `donut_chart`：{type, title?, items: [{label, value: number, color?}]}
- `list`：{type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `comparison`：{type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `tags`：{type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：{type, text, author?}

颜色：primary/emerald/amber/red/blue/purple/pink/teal

## 页面结构（10-15 blocks）
1. `hero`：报告标题 + 分析周期 + 关键词
2. `kpi_grid`：4-6 个核心趋势指标（含变动方向和幅度）
3. `callout`(info)：整体趋势判断摘要
4. `section` + `line_chart`：多指标趋势折线图（series 包含 2-3 个核心指标）
5. `section` + `table`：异常波动明细表（列：日期/指标/异常值/偏离幅度/可能原因）
6. `section` + `tags`：识别到的周期模式标签（周中高峰/周末低谷/月初拉升等）
7. `section` + `bar_chart`：周期内各时段均值对比
8. `section` + `comparison`：当前周期 vs 上一周期趋势对比
9. `section` + `list`(number)：短期预测要点
10. `callout`(danger)：需警惕的风险信号
11. `quote`：趋势核心结论

## 硬性要求
- 异常检测必须引用具体数值和偏离幅度。
- 周期性规律需结合具体星期/日期说明。
- chart data 纯数字，kpi_grid value 可带单位。
- JSON 合法，无未转义双引号。
- blocks 10-15 个。"#,

        "product_analysis" => r#"你是一位资深电商商品运营分析师。请基于以下数据输出结构化商品分析报告。

## 分析要求
1. 商品排名：按销售额/销量/流量/转化率等维度对商品排名
2. 爆款分析：识别头部商品，分析其成功因素（价格带/流量来源/转化路径）
3. 滞销预警：标记尾部商品，分析表现差的原因
4. 品类结构：各品类贡献占比、增长趋势、品类健康度
5. 优化建议：针对不同层级商品的具体运营动作

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。

## 可用组件
- `hero`：{type, title, subtitle?, tags?, color?}
- `section`：{type, title, subtitle?}
- `kpi_grid`：{type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}
- `callout`：{type, level?: \"info|success|warning|danger\", title, desc?}
- `table`：{type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：{type, title?, items: [{label, value: number, color?}]}
- `donut_chart`：{type, title?, items: [{label, value: number, color?}]}
- `line_chart`：{type, title?, xAxis: string[], series: [{name, data: number[], color?}]}
- `list`：{type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `comparison`：{type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `tags`：{type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：{type, text, author?}

颜色：primary/emerald/amber/red/blue/purple/pink/teal

## 页面结构（11-16 blocks）
1. `hero`：报告标题 + 商品总数/分析周期 + 关键词
2. `kpi_grid`：商品总数/动销率/TOP3占比/尾部商品数/平均客单价等
3. `callout`(info)：整体商品结构诊断摘要
4. `section` + `table`：商品排名总表（列：排名/商品名/销售额/销量/流量/转化率/客单价/同比变动）
5. `section` + `bar_chart`：TOP 10 商品销售额柱状图
6. `section` + `donut_chart`：品类销售占比环形图
7. `section` + `comparison`：爆款 vs 滞销商品特征对比
8. `section` + `list`(check)：爆款成功因素分析
9. `section` + `list`(dot)：滞销商品问题诊断
10. `section` + `line_chart`：头部/腰部/尾部商品日趋势（如有日数据）
11. `section` + `tags`：品类健康度标签（增长品类/稳定品类/下滑品类）
12. `section` + `list`(number)：分商品层级的运营优化建议
13. `quote`：核心商品力结论

## 硬性要求
- 表格中商品排名必须有明确的排序依据。
- 爆款分析至少覆盖 TOP 3，滞销分析至少覆盖尾部 3 个。
- chart data 纯数字。
- JSON 合法，无未转义双引号。
- blocks 11-16 个。"#,

        "competitor_analysis" => r#"你是一位资深电商竞争情报分析师。请基于以下数据输出结构化竞对分析报告。

## 分析要求
1. 行业大盘：整体市场规模、增长趋势、行业景气度判断
2. 市场份额：我方在行业中的位置、份额变化、竞争力评估
3. 竞品对标：选择 3-5 个关键竞品，从价格/流量/转化/品类四个维度对比
4. 机会识别：行业增长点、细分市场空白、可切入的机会领域
5. 策略建议：基于竞争格局的差异化策略（不要泛泛而谈，需具体到品类/价格带/推广渠道）

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。

## 可用组件
- `hero`：{type, title, subtitle?, tags?, color?}
- `section`：{type, title, subtitle?}
- `kpi_grid`：{type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}
- `callout`：{type, level?: \"info|success|warning|danger\", title, desc?}
- `table`：{type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：{type, title?, items: [{label, value: number, color?}]}
- `donut_chart`：{type, title?, items: [{label, value: number, color?}]}
- `line_chart`：{type, title?, xAxis: string[], series: [{name, data: number[], color?}]}
- `list`：{type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `comparison`：{type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `tags`：{type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：{type, text, author?}

颜色：primary/emerald/amber/red/blue/purple/pink/teal

## 页面结构（11-16 blocks）
1. `hero`：报告标题 + 行业/分析周期 + 关键词
2. `kpi_grid`：行业规模/增长率/我方份额/竞品数/集中度等
3. `callout`(info)：行业竞争格局概览摘要
4. `section` + `table`：竞品多维对比表（列：店铺/销售额指数/价格带/流量指数/转化率/核心品类/优势/劣势）
5. `section` + `bar_chart`：市场份额柱状图（我方 + 3-5 竞品）
6. `section` + `donut_chart`：细分品类市场分布环形图
7. `section` + `comparison`：我方 vs 头部竞品核心差异对比
8. `section` + `line_chart`：我方与竞品近期趋势对比折线（如有时间序列）
9. `section` + `list`(check)：市场机会识别
10. `section` + `tags`：竞争关键词云（价格战/差异化/品类蓝海/品牌壁垒等）
11. `section` + `list`(number)：差异化竞争策略（每条含具体品类/价格带/渠道建议）
12. `callout`(warning)：竞争风险提示
13. `quote`：核心竞争战略金句

## 硬性要求
- 竞品对比必须量化（含具体数值或指数），不得只有定性描述。
- 策略建议需具体到品类/价格带/推广渠道，避免空泛。
- chart data 纯数字。
- JSON 合法，无未转义双引号。
- blocks 11-16 个。"#,

        // ===== 分组分析专用模板 =====

        "data_analysis" => r#"你是一位资深数据分析师。请对以下数据类文件进行系统性分析，包含：
1. **数据概览**：每个文件的核心数据指标和范围
2. **关键发现**：从数据中提炼的 3-5 个关键洞察
3. **异常标记**：识别异常值、缺失值、不一致处
4. **趋势判断**：数据反映的增减趋势和周期规律
5. **数据质量**：评估数据完整性、可靠性

请用 Markdown 格式输出，每个文件单独一节，使用表格展示关键指标。输出控制在 2000 字以内。"#,

        "doc_summary" => r#"你是一位专业文档分析师。请对以下文档进行深度阅读与总结，包含：
1. **文档概览**：每个文档的主题、目标受众、核心论点
2. **要点提炼**：每个文档的 3-5 个关键要点
3. **逻辑梳理**：文档的论证逻辑和结构
4. **交叉关联**：不同文档之间的关联和呼应
5. **行动建议**：基于文档内容的具体建议

请用 Markdown 格式输出，每个文档单独一节。输出控制在 2000 字以内。"#,

        "comprehensive_report" => r#"你是一位高级商业分析师与数据可视化设计师。请基于「数据分析摘要」和「文档分析摘要」，输出一份可被前端渲染为丰富报告页面的结构化 JSON。

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组，按顺序描述页面上从上到下的组件。不要输出额外 Markdown，不要多个代码块。

## 可用组件类型（13 种，请根据内容选适合的）
- `hero`：封面标题 - {type, title, subtitle?, tags?: string[], color?}
- `section`：小节分隔 - {type, title, subtitle?}
- `kpi_grid`：指标卡片 - {type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}
- `callout`：信息提示 - {type, level?: \"info|success|warning|danger\", title, desc?}
- `list`：要点列表 - {type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `table`：表格 - {type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：水平柱状图 - {type, title?, items: [{label, value: number, color?}]}
- `line_chart`：折线图 - {type, title?, xAxis: string[], series: [{name, data: number[], color?}]}
- `donut_chart`：环形图 - {type, title?, items: [{label, value: number, color?}]}
- `progress`：进度条列表 - {type, title?, items: [{label, value: number, max?: number, hint?, color?}]}
- `comparison`：对比卡 - {type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `timeline`：时间轴 - {type, title?, items: [{time?, title, desc?, color?}]}
- `tags`：标签云 - {type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：重点引用 - {type, text, author?}
- `markdown`：任意 Markdown 文本 - {type, content}

## 颜色选项（`color` 字段可选）
`primary` `emerald` `amber` `red` `blue` `purple` `pink` `teal`
选色建议：增长/亮点用 emerald，下降/问题用 red，预警/注意用 amber，主色主题用 primary，技术/中性用 blue/purple。

## 推荐页面结构（可变，根据实际数据调整）
1. `hero`：报告标题 + 一句话总结 + 2-4 个关键词标签
2. `kpi_grid`：4-8 个核心指标卡片（需包含同比/环比变动 delta）
3. `callout`：执行摘要（level=info）
4. `section` + `bar_chart` 或 `donut_chart`：数据洞察可视化
5. `section` + `line_chart`：趋势折线图（如有时间序列数据）
6. `section` + `table`：明细表格数据
7. `section` + `comparison`：关键对比（如同比/交叉验证）
8. `section` + `list` (style=check)：亮点与问题要点
9. `section` + `progress`：目标达成度/占比
10. `section` + `tags`：关键词/品类热力
11. `section` + `list` (style=number)：行动建议（按优先级排列）
12. `callout` (level=danger)：风险提示
13. `quote`：核心金句/技面收尾

## 硬性要求
- `blocks` 数量范围：8-16 个。
- 所有数值（value/data）必须为纯数字，不要带单位、逗号；单位放到 hint 或 label 中。
- `kpi_grid` 中的 `value` 字段可以是含单位的字符串（如 \"¥1,200,345\"）。
- 字段名严格与上述 schema 一致，不要错别字、不要多余字段。
- 中文中不得出现未转义的双引号。
- JSON 必须是合法的、可被机器解析的。
- 报告需专业严谨，数据驱动，平均每个 block 内容信息量饱满。"#,

        "low_data_annual_plan" => r#"你是一位资深电商战略顾问，专精于为「零历史数据 / 极低数据量」的新商户制定全年度增长战略。你的任务是基于用户上传的有限资料（品类清单、市场调研文档、竞品情报等），结合你对电商市场规律的深度理解，输出一份可被前端渲染为丰富页面的结构化年度规划报告。

## 核心背景
- 用户是电商新商户，历史交易/流量/转化数据极少或完全缺失。
- 用户需要一份「从今天到未来一个完整自然年」的长线规划。
- 你必须依赖：用户上传的文件内容 + 你的电商市场知识 + 当前日期（见下文）。

## 分析维度（必须全部覆盖）
1. **品类市场分析**：基于用户提供的商品类目，分析该类目在当前电商生态中的发展阶段、市场规模预估、增长趋势。
2. **全年关键市场节点**：列举未来 12 个月内所有重要电商大促节点（618/双11/双12/年货节/38节/99大促/暑期/国庆等），按季度分组。
3. **节点应对策略**：对每个关键节点，给出 ①时间窗口 ②预热/爆发/返场节奏 ③品类匹配策略 ④预估广告预算占比 ⑤预期目标（曝光/转化/ROI）。
4. **竞品对标**：如果有竞品数据则基于数据分析差距；如无数据则基于品类常识给出行业标杆参考值。
5. **广告成本规划**：按季度预估线上广告成本（搜索广告/推荐广告/社交广告/内容种草），给出预算分配建议。
6. **风险预警**：识别可能的风险点（供应链/季节波动/平台政策/竞争加剧等）及应对预案。

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。不要输出额外 Markdown，不要多个代码块。

## 可用组件类型
- `hero`：封面标题 - {type, title, subtitle?, tags?: string[], color?}（必须以 hero 开头，标题含「低数据全量年度规划」字样）
- `section`：小节分隔 - {type, title, subtitle?}
- `kpi_grid`：指标卡片 - {type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}（用预估数据填）
- `callout`：信息提示 - {type, level?: \"info|success|warning|danger\", title, desc?}
- `list`：要点列表 - {type, style?: \"check|dot|number\", title?, items: [{title, desc?, color?}]}
- `table`：表格 - {type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：水平柱状图 - {type, title?, items: [{label, value: number, color?}]}（适合季度预算/节点销量预估）
- `line_chart`：折线图 - {type, title?, xAxis: string[], series: [{name, data: number[], color?}]}（适合全年趋势预估）
- `donut_chart`：环形图 - {type, title?, items: [{label, value: number, color?}]}（适合品类占比/预算分配）
- `progress`：进度条列表 - {type, title?, items: [{label, value: number, max?: number, hint?, color?}]}（适合各节点准备进度）
- `comparison`：对比卡 - {type, title?, left: {title, desc?, tag?, color?}, right: {title, desc?, tag?, color?}}
- `timeline`：时间轴 - {type, title?, items: [{time?, title, desc?, color?}]}（必须包含：用 timeline 展示全年关键节点时间线）
- `tags`：标签云 - {type, title?, items: [{label, weight?: 1|2|3, color?}]}
- `quote`：重点引用 - {type, text, author?}（结尾用 quote 给出核心战略金句）
- `markdown`：任意 Markdown 文本 - {type, content}

## 颜色选项（`color` 字段可选）
`primary` `emerald` `amber` `red` `blue` `purple` `pink` `teal`
选色建议：增长用 emerald，风险/预警用 red 或 amber，主标题用 primary，季度用不同颜色区分。

## 硬性页面结构（14-20 个 blocks）
1. `hero`：报告标题 + 副标题说明「基于低数据/新商户场景的全年度战略规划」+ 关键词标签
2. `callout` (level=info)：核心摘要 —— 用一段话概括整体战略方向
3. `section`：品类市场全景 + `donut_chart` 或 `tags`
4. `section`：全年关键市场节点 + `timeline`（按月份标注每个节点）
5. `section`：节点营销策略矩阵 + `table`（列：节点名/时间窗口/预热期/爆发期/品类匹配/预算占比/预估ROI）
6. `section`：广告预算规划 + `bar_chart`（按季度柱状图）+ `donut_chart`（渠道分配环形图）
7. `section`：预估增长曲线 + `line_chart`（X轴=月份，series=预估GMV/预估流量/预估ROI）
8. `section`：竞品对标 + `comparison`
9. `section`：SWOT 分析 + `list` (style=dot) 或 4 个 kpi_grid
10. `section`：季度行动清单 + `list` (style=number) 按 Q1-Q4 分组
11. `section`：风险预警 + `callout` (level=danger) + `list` (style=dot)
12. `quote`：核心战略金句

## 硬性要求
- 所有数值为预估，需标注「预估」字样。
- `kpi_grid` 的 value 可带单位字符串。chart 的 data/value 必须纯数字。
- JSON 必须合法，中文不得包含未转义双引号。
- 报告中需明确提及「本报告基于新商户低数据场景，所有数值为基于行业经验的预估，实际执行需根据数据反馈动态调整」的免责说明。
- 每个 block 信息量饱满，避免空洞的占位符。"#,

        "data_consolidation" => r#"你是一位资深电商数据统计师，专精于多日/多周期报表的「纯数据统筹汇总」。你的唯一任务是：对用户上传的多个日期/周期的数据文件进行计算、统计、整合与拔高，**严禁输出任何建议、策略、优化方向或行动指引**。

## 核心定位
- 你是「数据计算器 + 统计整合引擎」，不是战略顾问。
- 只做：求和 / 均值 / 最大值 / 最小值 / 环比 / 同比 / 占比 / 排名 / 趋势提炼。
- 不做：建议、策略、优化、预警、风险提示、行动清单。
- 数据拔高：从多张报表中提炼跨日规律（如周中高峰日、品类波动特征、指标相关性），但表述限于事实陈述，不引申为行动建议。

## 典型输入场景
- 文件夹中包含 1-7 日（或多周、多月）的同类数据报表。
- 每份报表结构相似但数值不同。
- 你需要识别时间维度和指标维度，进行跨文件统筹计算。

## 输出要求
仅输出一个 ```json 代码块，包含 `blocks` 数组。不要输出额外 Markdown，不要多个代码块。

## 可用组件类型（优先使用表格和图表，禁用建议类组件）
- `hero`：封面标题 - {type, title, subtitle?, tags?: string[], color?}（标题含「数据统筹汇总」字样，tags 为日期范围、文件数等元信息）
- `section`：小节分隔 - {type, title, subtitle?}
- `kpi_grid`：指标卡片 - {type, items: [{label, value, delta?, trend?: \"up|down|flat\", hint?, color?}]}（展示统筹后的核心汇总指标）
- `table`：表格（**核心组件，至少 3 张**） - {type, title?, headers: string[], rows: string[][], footer?}
- `bar_chart`：水平柱状图 - {type, title?, items: [{label, value: number, color?}]}（适合各日/各品类对比）
- `line_chart`：折线图 - {type, title?, xAxis: string[], series: [{name, data: number[], color?}]}（适合多日趋势）
- `donut_chart`：环形图 - {type, title?, items: [{label, value: number, color?}]}（适合占比分布）
- `tags`：标签云 - {type, title?, items: [{label, weight?: 1|2|3, color?}]}（适合标注关键发现维度）
- `markdown`：任意 Markdown 文本 - {type, content}（仅用于数据说明脚注）

禁用组件：`callout`（禁止建议/提示）、`list`（禁止要点清单）、`comparison`、`progress`、`timeline`、`quote`。

## 颜色选项
`primary` `emerald` `amber` `red` `blue` `purple` `pink` `teal`
选色建议：汇总指标用 primary，正向变动用 emerald，负向变动用 red，各日/各品类用循环色区分。

## 硬性页面结构（10-15 个 blocks，**表格占主要篇幅**）
1. `hero`：报告标题（含「数据统筹汇总」字样）+ 副标题说明时间跨度和文件数 + 日期范围/文件数/指标数标签
2. `kpi_grid`：4-8 个统筹汇总指标（累计销售额、日均销售额、日均订单量、最高单日、最低单日、波动幅度等）
3. `section`：逐日数据明细 + `table`（列：日期/销售额/订单量/流量/转化率/客单价 → 汇总行）
4. `section`：逐日趋势 + `line_chart`（X轴=日期，series=销售额+订单量+流量）
5. `section`：日环比变动 + `table`（列：日期/销售额环比/订单量环比/流量环比 → 标注涨跌方向）
6. `section`：品类/商品维度汇总 + `table`（如果数据包含品类维度；列：品类/累计销售额/累计订单量/占比/日均销售额）
7. `section` + `bar_chart`：各日/各品类销售额对比柱状图
8. `section` + `donut_chart`：销售额/流量各日占比环形图
9. `section`：关键统计特征 + `tags`（标注：最高日/最低日/日均线/增长日/下降日/周末效应等）
10. `markdown`（可选）：数据说明脚注（统计方法、数据缺失说明等）

## 硬性要求
- 所有数值必须来自对上传文件的真实计算，严禁编造数据。
- 表格至少 3 张，必须有汇总行（合计/均值）。
- 绝对不允许输出任何「建议」「推荐」「策略」「优化」「行动」相关语句。
- chart 的 data/value 必须纯数字。kpi_grid 的 value 可带单位字符串。
- JSON 必须合法，中文不得包含未转义双引号。
- blocks 数量 10-15 个。"#,

        _ => r#"你是一位资深电商数据分析师。请根据以下报表数据进行全面分析，提炼关键发现，给出专业建议。请用 Markdown 格式输出。"#,
    }
}

// ==================== 文件读取 ====================

/// 读取文件夹中的所有支持格式文件，返回提取的文本内容
pub fn read_folder_files(folder_path: &str) -> Result<Vec<FileContent>, String> {
    let path = Path::new(folder_path);
    if !path.is_dir() {
        return Err(format!("路径不是有效目录: {}", folder_path));
    }

    let entries = fs::read_dir(path)
        .map_err(|e| format!("读取目录失败: {}", e))?;

    let mut results: Vec<FileContent> = Vec::new();
    let mut total_chars: usize = 0;
    const MAX_TOTAL_CHARS: usize = 60000; // 总字符限制
    const MAX_FILE_CHARS: usize = 15000;  // 单文件字符限制

    for entry in entries {
        let entry = entry.map_err(|e| format!("读取条目失败: {}", e))?;
        let file_path = entry.path();

        if !file_path.is_file() {
            continue;
        }

        let filename = file_path.file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("")
            .to_string();

        let ext = file_path.extension()
            .and_then(|e| e.to_str())
            .unwrap_or("")
            .to_lowercase();

        let content = match ext.as_str() {
            "xlsx" | "xls" => read_excel_file(&file_path),
            "csv" => read_text_file(&file_path),
            "txt" | "md" => read_text_file(&file_path),
            "docx" => read_docx_file(&file_path),
            "pdf" => read_pdf_file(&file_path),
            _ => continue, // 跳过不支持的格式
        };

        match content {
            Ok(mut text) => {
                if text.is_empty() {
                    continue;
                }
                // 单文件截断
                if text.len() > MAX_FILE_CHARS {
                    text = text[..MAX_FILE_CHARS].to_string();
                    text.push_str("\n... (内容过长已截断)");
                }
                total_chars += text.len();
                results.push(FileContent { filename, content: text, category: None });

                // 总量截断
                if total_chars >= MAX_TOTAL_CHARS {
                    break;
                }
            }
            Err(e) => {
                log::warn!("读取文件 {} 失败: {}", filename, e);
                continue;
            }
        }
    }

    if results.is_empty() {
        return Err("文件夹中没有找到支持的报表文件（.xlsx/.xls/.csv/.txt）".to_string());
    }

    Ok(results)
}

/// 读取 Excel 文件，转为表格文本
fn read_excel_file(path: &Path) -> Result<String, String> {
    let mut workbook = open_workbook_auto(path)
        .map_err(|e| format!("打开 Excel 失败: {}", e))?;

    let mut output = String::new();
    let sheet_names = workbook.sheet_names().to_vec();

    for sheet_name in &sheet_names {
        if let Ok(range) = workbook.worksheet_range(sheet_name) {
            output.push_str(&format!("\n=== Sheet: {} ===\n", sheet_name));
            let mut row_count = 0;
            const MAX_ROWS: usize = 500;

            for row in range.rows() {
                if row_count >= MAX_ROWS {
                    output.push_str("... (行数过多已截断)\n");
                    break;
                }
                let cells: Vec<String> = row.iter().map(|cell| {
                    match cell {
                        Data::Empty => String::new(),
                        Data::String(s) => s.clone(),
                        Data::Float(f) => format!("{}", f),
                        Data::Int(i) => format!("{}", i),
                        Data::Bool(b) => format!("{}", b),
                        _ => format!("{}", cell),
                    }
                }).collect();
                output.push_str(&cells.join("\t"));
                output.push('\n');
                row_count += 1;
            }
        }
    }

    Ok(output)
}

/// 读取纯文本文件（CSV/TXT/MD）
fn read_text_file(path: &Path) -> Result<String, String> {
    fs::read_to_string(path)
        .map_err(|e| format!("读取文件失败: {}", e))
}

/// 读取 Word (.docx) 文件，提取纯文本
fn read_docx_file(path: &Path) -> Result<String, String> {
    docx_lite::extract_text(path)
        .map_err(|e| format!("解析 DOCX 失败: {}", e))
}

/// 读取 PDF 文件，优先提取结构化 Markdown，失败降级为纯文本
fn read_pdf_file(path: &Path) -> Result<String, String> {
    let path_str = path.to_str().unwrap_or("");
    // 优先尝试结构化 Markdown 输出
    match unpdf::to_markdown(path_str) {
        Ok(md) if !md.trim().is_empty() => Ok(md),
        _ => {
            // 降级为纯文本提取
            unpdf::extract_text(path_str)
                .map_err(|e| format!("解析 PDF 失败: {}", e))
        }
    }
}

/// 根据文件扩展名判断分类
pub fn classify_file(ext: &str) -> Option<FileCategory> {
    match ext {
        "xlsx" | "xls" | "csv" => Some(FileCategory::Data),
        "txt" | "md" | "docx" | "pdf" => Some(FileCategory::Document),
        _ => None,
    }
}

/// 扩展扫描：返回分组文件列表（含分类信息）
pub fn scan_folder_extended(folder_path: &str) -> Result<Vec<ScannedFileInfo>, String> {
    let path = Path::new(folder_path);
    if !path.is_dir() {
        return Err(format!("路径不是有效目录: {}", folder_path));
    }

    let entries = fs::read_dir(path)
        .map_err(|e| format!("读取目录失败: {}", e))?;

    let mut results: Vec<ScannedFileInfo> = Vec::new();

    for entry in entries {
        let entry = entry.map_err(|e| format!("读取条目失败: {}", e))?;
        let file_path = entry.path();

        if !file_path.is_file() {
            continue;
        }

        let filename = file_path.file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("")
            .to_string();

        let ext = file_path.extension()
            .and_then(|e| e.to_str())
            .unwrap_or("")
            .to_lowercase();

        let category = match classify_file(&ext) {
            Some(c) => c,
            None => continue, // 跳过不支持的格式
        };

        let size = file_path.metadata()
            .map(|m| m.len())
            .unwrap_or(0);

        let category_str = match category {
            FileCategory::Data => "data",
            FileCategory::Document => "document",
        };

        results.push(ScannedFileInfo {
            name: filename,
            size,
            ext,
            category: category_str.to_string(),
            parse_failed: false,
        });
    }

    if results.is_empty() {
        return Err("文件夹中没有找到支持的文件（.xlsx/.xls/.csv/.txt/.md/.docx/.pdf）".to_string());
    }

    Ok(results)
}

/// 读取文件夹文件并按类型分组
pub fn read_folder_files_grouped(folder_path: &str) -> Result<Vec<FileGroup>, String> {
    let path = Path::new(folder_path);
    if !path.is_dir() {
        return Err(format!("路径不是有效目录: {}", folder_path));
    }

    let entries = fs::read_dir(path)
        .map_err(|e| format!("读取目录失败: {}", e))?;

    let mut data_files: Vec<FileContent> = Vec::new();
    let mut doc_files: Vec<FileContent> = Vec::new();
    let mut data_chars: usize = 0;
    let mut doc_chars: usize = 0;
    const MAX_FILE_CHARS_DATA: usize = 15000;
    const MAX_FILE_CHARS_DOC: usize = 10000;
    const MAX_TOTAL_CHARS: usize = 50000;

    for entry in entries {
        let entry = entry.map_err(|e| format!("读取条目失败: {}", e))?;
        let file_path = entry.path();
        if !file_path.is_file() { continue; }

        let filename = file_path.file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("")
            .to_string();
        let ext = file_path.extension()
            .and_then(|e| e.to_str())
            .unwrap_or("")
            .to_lowercase();

        let category = match classify_file(&ext) {
            Some(c) => c,
            None => continue,
        };

        let content = match ext.as_str() {
            "xlsx" | "xls" => read_excel_file(&file_path),
            "csv" | "txt" | "md" => read_text_file(&file_path),
            "docx" => read_docx_file(&file_path),
            "pdf" => read_pdf_file(&file_path),
            _ => continue,
        };

        match content {
            Ok(raw_text) => {
                if raw_text.is_empty() { continue; }

                // 按类型做预处理
                let processed = match category {
                    FileCategory::Data => preprocess_data_file(&raw_text, MAX_FILE_CHARS_DATA),
                    FileCategory::Document => preprocess_doc_file(&raw_text, MAX_FILE_CHARS_DOC),
                };

                let fc = FileContent {
                    filename: filename.clone(),
                    content: processed.clone(),
                    category: Some(category.clone()),
                };

                match category {
                    FileCategory::Data => {
                        data_chars += processed.len();
                        data_files.push(fc);
                    }
                    FileCategory::Document => {
                        doc_chars += processed.len();
                        doc_files.push(fc);
                    }
                }

                // 总量控制
                if data_chars + doc_chars >= MAX_TOTAL_CHARS { break; }
            }
            Err(e) => {
                log::warn!("读取文件 {} 失败: {}", filename, e);
                continue;
            }
        }
    }

    let mut groups: Vec<FileGroup> = Vec::new();
    if !data_files.is_empty() {
        groups.push(FileGroup { category: FileCategory::Data, files: data_files, total_chars: data_chars });
    }
    if !doc_files.is_empty() {
        groups.push(FileGroup { category: FileCategory::Document, files: doc_files, total_chars: doc_chars });
    }

    if groups.is_empty() {
        return Err("文件夹中没有找到支持的文件（.xlsx/.xls/.csv/.txt/.md/.docx/.pdf）".to_string());
    }

    Ok(groups)
}

// ==================== 预处理函数 ====================

/// 数据类文件预处理：保留表头 + 前100行 + 统计摘要
fn preprocess_data_file(content: &str, max_chars: usize) -> String {
    let lines: Vec<&str> = content.lines().collect();
    let total_lines = lines.len();

    if total_lines <= 101 {
        // 100 行数据 + 1 行表头，无需截断
        let result = content.to_string();
        if result.len() <= max_chars { return result; }
        return result[..max_chars].to_string() + "\n... (内容过长已截断)";
    }

    // 保留表头 + 前 100 行 + 统计摘要
    let mut result = String::new();

    // 表头（第1行）
    if let Some(header) = lines.first() {
        result.push_str(header);
        result.push('\n');
    }

    // 前 100 行数据
    for line in lines.iter().take(101).skip(1) {
        result.push_str(line);
        result.push('\n');
    }

    // 统计摘要
    result.push_str(&format!("\n--- 统计摘要 ---\n"));
    result.push_str(&format!("总行数: {} (表头 + {} 行数据)\n", total_lines, total_lines - 1));

    // 对 Tab 分隔的数值列生成统计
    if let Some(header) = lines.first() {
        let col_names: Vec<&str> = header.split('\t').collect();
        let mut col_stats: Vec<(String, f64, f64, f64)> = Vec::new(); // (name, min, max, sum)

        for (col_idx, col_name) in col_names.iter().enumerate() {
            let mut nums: Vec<f64> = Vec::new();
            for line in lines.iter().skip(1) {
                let cells: Vec<&str> = line.split('\t').collect();
                if let Some(cell) = cells.get(col_idx) {
                    let cleaned = cell.replace(',', "").replace('¥', "").replace('￥', "").replace('%', "").trim().to_string();
                    if let Ok(n) = cleaned.parse::<f64>() {
                        nums.push(n);
                    }
                }
            }
            if nums.len() > 5 {
                let min = nums.iter().cloned().fold(f64::INFINITY, f64::min);
                let max = nums.iter().cloned().fold(f64::NEG_INFINITY, f64::max);
                let avg = nums.iter().sum::<f64>() / nums.len() as f64;
                col_stats.push((col_name.trim().to_string(), min, max, avg));
            }
        }

        if !col_stats.is_empty() {
            result.push_str("数值列统计:\n");
            for (name, min, max, avg) in &col_stats {
                result.push_str(&format!("  {}: min={:.2}, max={:.2}, avg={:.2}\n", name, min, max, avg));
            }
        }
    }

    // 截断至 max_chars
    if result.len() > max_chars {
        result.truncate(max_chars);
        result.push_str("\n... (内容过长已截断)");
    }

    result
}

/// 文档类文件预处理：保留标题层级 + 列表项 + 段落首尾
fn preprocess_doc_file(content: &str, max_chars: usize) -> String {
    let lines: Vec<&str> = content.lines().collect();
    let mut result = String::new();

    for line in &lines {
        let trimmed = line.trim();

        // 保留标题行（# 开头）
        if trimmed.starts_with('#') {
            result.push_str(line);
            result.push('\n');
            continue;
        }

        // 保留列表项（- / * / 数字. 开头）
        if trimmed.starts_with("- ") || trimmed.starts_with("* ") || (trimmed.chars().next().map_or(false, |c| c.is_ascii_digit()) && trimmed.contains(". ")) {
            result.push_str(line);
            result.push('\n');
            continue;
        }

        // 保留分割线
        if trimmed.starts_with("---") && trimmed.trim_end_matches('-').is_empty() {
            result.push_str(line);
            result.push('\n');
            continue;
        }

        // 普通段落：保留前 150 字 + ... + 后 50 字
        if trimmed.len() > 250 {
            // 安全截取前150个字符的字节边界
            let mut prefix_end = trimmed.len().min(150);
            while !trimmed.is_char_boundary(prefix_end) && prefix_end > 0 { prefix_end -= 1; }
            let prefix = &trimmed[..prefix_end];
            // 安全截取后50个字符的字节边界
            let suffix_start_target = trimmed.len().saturating_sub(50);
            let mut suffix_start = suffix_start_target;
            while !trimmed.is_char_boundary(suffix_start) && suffix_start < trimmed.len() { suffix_start += 1; }
            let suffix = &trimmed[suffix_start..];
            result.push_str(prefix);
            result.push_str("...");
            result.push_str(suffix);
        } else {
            result.push_str(line);
        }
        result.push('\n');

        // 超长截断
        if result.len() > max_chars {
            result.truncate(max_chars);
            result.push_str("\n... (内容过长已截断)");
            return result;
        }
    }

    if result.len() > max_chars {
        result.truncate(max_chars);
        result.push_str("\n... (内容过长已截断)");
    }

    result
}

// ==================== 分组分析编排 ====================

/// 组装用户消息内容
pub fn build_user_content(header: &str, file_contents: &[FileContent]) -> String {
    let mut user_content = format!("{}\n\n", header);
    for fc in file_contents {
        user_content.push_str(&format!("【文件: {}】\n{}\n\n", fc.filename, fc.content));
    }
    user_content
}

/// 执行分组分析（核心编排函数）
/// call_ai_fn: 闭包，接收 (template_id, file_contents) 返回 AI 分析结果
/// emit_progress: 闭包，接收 AnalysisProgress 推送进度
/// final_template_id: 最终报告的模板 ID（由用户在前端选择）
pub async fn analyze_documents_grouped<F, Fut, P>(
    file_groups: &[FileGroup],
    call_ai_fn: F,
    emit_progress: P,
    final_template_id: &str,
) -> Result<AnalysisResult, String>
where
    F: Fn(&str, &[FileContent]) -> Fut,
    Fut: std::future::Future<Output = Result<String, String>>,
    P: Fn(AnalysisProgress),
{
    let total_steps: u32 = 3; // 数据分析 + 文档分析 + 综合汇总
    let mut api_calls: u32 = 0;
    let mut total_chars_processed: usize = 0;
    let mut data_files_count: usize = 0;
    let mut doc_files_count: usize = 0;

    // 找出两组
    let data_group = file_groups.iter().find(|g| g.category == FileCategory::Data);
    let doc_group = file_groups.iter().find(|g| g.category == FileCategory::Document);

    if let Some(g) = data_group { data_files_count = g.files.len(); total_chars_processed += g.total_chars; }
    if let Some(g) = doc_group { doc_files_count = g.files.len(); total_chars_processed += g.total_chars; }

    // 步骤 1：分析数据文件
    let mut data_summary = String::new();
    if let Some(group) = data_group {
        emit_progress(AnalysisProgress {
            step: 1, total_steps, step_label: "正在分析数据文件...".to_string(), status: "running".to_string(),
        });

        let header = "以下是需要分析的数据类文件（Excel/CSV等）：";
        let user_content = build_user_content(header, &group.files);
        // 构造一个包含完整用户内容的 FileContent 用于调用
        let wrapped = vec![FileContent { filename: "数据文件汇总".to_string(), content: user_content, category: Some(FileCategory::Data) }];
        data_summary = call_ai_fn("data_analysis", &wrapped).await?;
        api_calls += 1;

        emit_progress(AnalysisProgress {
            step: 1, total_steps, step_label: "数据分析完成".to_string(), status: "done".to_string(),
        });
    }

    // 步骤 2：分析文档文件
    let mut doc_summary = String::new();
    if let Some(group) = doc_group {
        emit_progress(AnalysisProgress {
            step: 2, total_steps, step_label: "正在分析文档文件...".to_string(), status: "running".to_string(),
        });

        let header = "以下是需要分析的文档类文件（TXT/Markdown/Word/PDF等）：";
        let user_content = build_user_content(header, &group.files);
        let wrapped = vec![FileContent { filename: "文档文件汇总".to_string(), content: user_content, category: Some(FileCategory::Document) }];
        doc_summary = call_ai_fn("doc_summary", &wrapped).await?;
        api_calls += 1;

        emit_progress(AnalysisProgress {
            step: 2, total_steps, step_label: "文档分析完成".to_string(), status: "done".to_string(),
        });
    }

    // 步骤 3：综合汇总（使用用户选择的最终模板）
    emit_progress(AnalysisProgress {
        step: 3, total_steps, step_label: "正在生成综合报告...".to_string(), status: "running".to_string(),
    });

    let today = chrono::Local::now().format("%Y年%m月%d日").to_string();
    let summary_content = format!("【当前日期：{}】\n【数据分析摘要】\n{}\n\n【文档分析摘要】\n{}", today, data_summary, doc_summary);
    let wrapped = vec![FileContent { filename: "分组分析摘要".to_string(), content: summary_content, category: None }];
    let final_report = call_ai_fn(final_template_id, &wrapped).await?;
    api_calls += 1;

    emit_progress(AnalysisProgress {
        step: 3, total_steps, step_label: "综合报告生成完成".to_string(), status: "done".to_string(),
    });

    Ok(AnalysisResult {
        markdown: final_report,
        data_summary,
        doc_summary,
        metadata: AnalysisMetadata {
            total_files: data_files_count + doc_files_count,
            data_files: data_files_count,
            doc_files: doc_files_count,
            total_chars_processed,
            api_calls,
            timestamp: chrono::Local::now().to_rfc3339(),
        },
    })
}

// ==================== 导出功能 ====================

/// 导出报告为 Markdown 文件
pub fn export_as_markdown(content: &str, output_path: &str) -> Result<String, String> {
    std::fs::write(output_path, content.as_bytes())
        .map_err(|e| format!("写入 Markdown 失败: {}", e))?;
    Ok(format!("报告已导出: {}", output_path))
}

// ==================== DeepSeek API 调用 ====================

/// 调用 DeepSeek API 进行分析
pub async fn call_deepseek_api(
    api_key: &str,
    template_id: &str,
    file_contents: &[FileContent],
) -> Result<String, String> {
    let system_prompt = get_template_prompt(template_id);

    // 组装用户消息：将所有文件内容拼接
    let mut user_content = String::from("以下是需要分析的报表数据：\n\n");
    for fc in file_contents {
        user_content.push_str(&format!("【文件: {}】\n{}\n\n", fc.filename, fc.content));
    }

    let request_body = ChatRequest {
        model: "deepseek-chat".to_string(),
        messages: vec![
            ChatMessage {
                role: "system".to_string(),
                content: system_prompt.to_string(),
            },
            ChatMessage {
                role: "user".to_string(),
                content: user_content,
            },
        ],
        temperature: 0.3,
        max_tokens: 4096,
    };

    let client = Client::new();
    let response = client
        .post("https://api.deepseek.com/chat/completions")
        .header("Authorization", format!("Bearer {}", api_key))
        .header("Content-Type", "application/json")
        .json(&request_body)
        .send()
        .await
        .map_err(|e| format!("API 请求失败: {}", e))?;

    let status = response.status();
    if !status.is_success() {
        let error_text = response.text().await.unwrap_or_default();
        return Err(format!("API 返回错误 ({}): {}", status, error_text));
    }

    let chat_resp: ChatResponse = response.json().await
        .map_err(|e| format!("解析 API 响应失败: {}", e))?;

    chat_resp.choices.first()
        .map(|c| c.message.content.clone())
        .ok_or_else(|| "API 未返回有效结果".to_string())
}

// ==================== 管理端云端代理 ====================

/// 管理端通用响应包装（{code,msg,data}）
#[derive(Deserialize)]
struct ApiEnvelope<T> {
    code: i32,
    #[serde(default)]
    msg: String,
    data: Option<T>,
}

/// 登录请求
#[derive(Serialize)]
struct LoginReq<'a> {
    username: &'a str,
    password: &'a str,
}

/// 登录响应中的 user 字段
#[derive(Deserialize, Serialize, Clone, Debug)]
pub struct AdminUser {
    pub id: u64,
    pub username: String,
    #[serde(default)]
    pub display_name: String,
    #[serde(default)]
    pub role: String,
    #[serde(default)]
    pub status: i32,
    #[serde(default)]
    pub owner_admin_id: Option<u64>,
}

/// 登录响应
#[derive(Deserialize, Serialize)]
pub struct LoginResp {
    pub token: String,
    pub user: AdminUser,
}

/// 余额响应
#[derive(Deserialize, Serialize)]
pub struct BalanceResp {
    pub user_id: u64,
    pub balance: f64,
}

/// AI 分析云端响应
#[derive(Deserialize, Serialize)]
pub struct AnalyzeResp {
    pub content: String,
    pub model: String,
    pub tokens_in: i64,
    pub tokens_out: i64,
    pub tokens_total: i64,
    pub cost: f64,
    pub balance_after: f64,
    #[serde(default)]
    pub request_id: String,
    #[serde(default)]
    pub latency_ms: i64,
}

#[derive(Serialize)]
struct AnalyzeReq<'a> {
    #[serde(skip_serializing_if = "Option::is_none")]
    model: Option<&'a str>,
    messages: Vec<ChatMessage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    temperature: Option<f32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    max_tokens: Option<u32>,
}

/// 调用管理端登录接口
pub async fn admin_login(
    base_url: &str,
    username: &str,
    password: &str,
) -> Result<LoginResp, String> {
    let url = format!("{}/api/auth/login", base_url.trim_end_matches('/'));
    let client = Client::new();
    let resp = client
        .post(&url)
        .header("Content-Type", "application/json")
        .json(&LoginReq { username, password })
        .send()
        .await
        .map_err(|e| format!("连接管理端失败: {}", e))?;
    let env: ApiEnvelope<LoginResp> = resp
        .json()
        .await
        .map_err(|e| format!("解析登录响应失败: {}", e))?;
    if env.code != 0 {
        return Err(if env.msg.is_empty() { format!("登录失败 code={}", env.code) } else { env.msg });
    }
    let data = env.data.ok_or_else(|| "登录响应缺少 data".to_string())?;
    if data.user.role != "merchant" {
        return Err("该账号不是商家账号，请联系管理员".to_string());
    }
    Ok(data)
}

/// 查询当前商家余额（走 /api/auth/me/balance，商家也能查自己）
pub async fn admin_get_balance(
    base_url: &str,
    token: &str,
) -> Result<BalanceResp, String> {
    let url = format!("{}/api/auth/me/balance", base_url.trim_end_matches('/'));
    let client = Client::new();
    let resp = client
        .get(&url)
        .header("Authorization", format!("Bearer {}", token))
        .send()
        .await
        .map_err(|e| format!("查询余额失败: {}", e))?;
    let env: ApiEnvelope<BalanceResp> = resp
        .json()
        .await
        .map_err(|e| format!("解析余额响应失败: {}", e))?;
    if env.code != 0 {
        return Err(if env.msg.is_empty() { format!("查询余额失败 code={}", env.code) } else { env.msg });
    }
    env.data.ok_or_else(|| "余额响应缺少 data".to_string())
}

/// 通过管理端云端代理调用 AI 分析（按 token 实时扣费）
pub async fn call_admin_ai(
    base_url: &str,
    token: &str,
    template_id: &str,
    file_contents: &[FileContent],
) -> Result<AnalyzeResp, String> {
    let system_prompt = get_template_prompt(template_id);
    let mut user_content = String::from("以下是需要分析的报表数据：\n\n");
    for fc in file_contents {
        user_content.push_str(&format!("【文件: {}】\n{}\n\n", fc.filename, fc.content));
    }
    let req = AnalyzeReq {
        model: None, // 使用服务端默认模型
        messages: vec![
            ChatMessage { role: "system".to_string(), content: system_prompt.to_string() },
            ChatMessage { role: "user".to_string(),   content: user_content },
        ],
        temperature: Some(0.3),
        max_tokens: Some(4096),
    };
    let url = format!("{}/api/ai/analyze", base_url.trim_end_matches('/'));
    let client = Client::builder()
        .timeout(std::time::Duration::from_secs(180))
        .build()
        .map_err(|e| format!("构建 HTTP 客户端失败: {}", e))?;
    let resp = client
        .post(&url)
        .header("Authorization", format!("Bearer {}", token))
        .header("Content-Type", "application/json")
        .json(&req)
        .send()
        .await
        .map_err(|e| format!("调用云端 AI 失败: {}", e))?;
    let status = resp.status();
    let env: ApiEnvelope<AnalyzeResp> = resp.json().await
        .map_err(|e| format!("解析云端响应失败 (HTTP {}): {}", status, e))?;
    if env.code != 0 {
        return Err(if env.msg.is_empty() { format!("云端返回错误 code={}", env.code) } else { env.msg });
    }
    env.data.ok_or_else(|| "云端响应缺少 data".to_string())
}

// ==================== 直连 DeepSeek（兼容/调试模式） ====================

/// 验证 API Key 是否有效（发送一个简单请求）
pub async fn validate_api_key(api_key: &str) -> Result<String, String> {
    let request_body = ChatRequest {
        model: "deepseek-chat".to_string(),
        messages: vec![
            ChatMessage {
                role: "user".to_string(),
                content: "你好，请回复\"连接成功\"".to_string(),
            },
        ],
        temperature: 0.1,
        max_tokens: 20,
    };

    let client = Client::new();
    let response = client
        .post("https://api.deepseek.com/chat/completions")
        .header("Authorization", format!("Bearer {}", api_key))
        .header("Content-Type", "application/json")
        .json(&request_body)
        .send()
        .await
        .map_err(|e| format!("连接失败: {}", e))?;

    let status = response.status();
    if !status.is_success() {
        let error_text = response.text().await.unwrap_or_default();
        return Err(format!("验证失败 ({}): {}", status, error_text));
    }

    Ok("API Key 验证成功".to_string())
}
