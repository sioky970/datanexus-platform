# 数联千机 · AI分析报告系统详细设计

> 本文档定义平台围绕京东经营数据生成 AI 分析报表与运营工作计划的完整方案。当前基线已从“本地采集后直接出报告”调整为“用户主动上传资料，经平台识别与用户确认后，写入用户专属数据单元，再生成固定章节报表与固定工作计划”。后续涉及 AI 分析报表、用户经营数据底料、上传识别确认、快照回退、报表工作流、工作计划工作流等开发或重构时，均以本文档为准。

---

## 1. 设计目标

- 围绕京东经营场景构建统一的 AI 分析报表系统，不再扩展淘宝、天猫、拼多多等平台。
- 将用户主动上传的多模态经营资料转化为结构化、可确认、可追溯、可复用的数据底料。
- 为每个用户建立独立的经营数据单元，持续沉淀可用于后续分析与调用的标准数据。
- 输出固定章节框架的分析报表，确保内容稳定、可比较、可执行。
- 输出固定工作计划产物，帮助商家将诊断结果直接转化为执行动作。
- 支持快照保留与回退，降低误上传、误识别、误确认带来的经营风险。

---

## 2. 业务定位

AI 分析报表系统负责完成如下业务闭环：

```text
用户主动上传经营资料
    -> 平台解析与识别
    -> 返回识别结果供用户确认
    -> 写入用户专属数据单元
    -> 生成本次更新快照
    -> 触发 AI 分析报表工作流
    -> 触发 AI 运营计划工作流
    -> 输出固定章节报表 + 总结模块 + 执行计划
    -> 将结果继续沉淀为后续 AI 调用底料
```

本系统输出的最终目标不是“写一篇报告”，而是：

- 发现问题
- 解释原因
- 给出建议
- 标注优先级
- 形成可执行待办清单
- 为后续持续分析与计划生成沉淀数据底料

---

## 3. 当前业务基线

### 3.1 主体与范围

- 平台统一以 `user_id` 作为唯一业务主体。
- `用户 = 商户 = 店铺集合`，不再额外设计独立商户主体层。
- AI 分析报表当前仅面向京东经营数据。
- `summary_report` 不再作为独立报告类型存在，而是任何报告详情页中的最后一层总结模块。

### 3.2 报表内容原则

- 店铺分析与成本分析均采用固定章节框架，不允许按行业动态增减章节。
- 每个章节必须包含：
  - 数据依据
  - 原因解释
  - 动作建议
- 图表区属于报告内容协议的一部分，不是纯前端展示辅助。
- 报表整体定位为“可执行待办清单”，不是偏阅读型长文。
- 历史报告对比当前阶段允许弱化；若无历史数据，可直接取消该板块。

### 3.3 数据来源原则

- 默认主模式为用户主动上传，不再以本地自动采集作为报表生成主入口。
- 上传资料允许多种形式共存，由平台统一接入并识别。
- 用户确认前，识别结果不得直接写入稳定经营底料。

---

## 4. 用户专属数据单元

### 4.1 定义

每个用户都必须拥有独立的经营数据单元，用于长期存储该用户的：

- 原始上传资料
- 识别结果
- 用户确认后的标准经营数据
- AI 分析结果
- AI 工作计划结果
- 数据完整度提示
- 快照历史与回退记录

该数据单元是后续 AI 分析、工作流执行、历史对比、质量评估、知识沉淀的统一底座。

### 4.2 能力要求

- 按 `user_id` 隔离
- 支持按店铺聚合
- 支持日粒度数据存储
- 支持历史日期补录
- 支持空值字段
- 支持字段完整度分析
- 支持长期缺失字段提示
- 支持近期至少 10 次更新快照保留
- 支持基于快照回退

### 4.3 不允许的设计

- 不允许把“是否进入分析”建立在用户是否一次性提供完整全量数据之上。
- 不允许用户确认前直接污染稳定数据底料。
- 不允许只保留最终结果，不保留原始资料与版本历史。

---

## 5. 固定电商运营数据模板

### 5.1 设计原则

- 模板由平台预置，优先定义完整经营结构，再兼容用户数据缺口。
- 所有模板字段允许空值。
- 最小时间粒度为“日”。
- 允许用户补录历史数据。
- 模板既服务报表生成，也服务后续 AI 工作计划、知识沉淀和运营提示。

### 5.2 模板分域

#### 5.2.1 基础主体域

- `user_id`
- `shop_id`
- `shop_name`
- `shop_type`
- `industry_category`
- `brand_name`
- `operate_mode`
- `biz_date`
- `data_source_type`
- `data_confidence`

#### 5.2.2 销售经营域

- `gross_sales_amount`
- `paid_order_count`
- `paid_buyer_count`
- `average_order_value`
- `refund_amount`
- `refund_order_count`
- `net_sales_amount`
- `gross_profit_amount`
- `gross_profit_margin`

#### 5.2.3 流量域

- `visitor_count`
- `visit_count`
- `new_visitor_count`
- `returning_visitor_count`
- `organic_traffic`
- `paid_traffic`
- `campaign_traffic`
- `offsite_traffic`
- `live_traffic`
- `content_traffic`

#### 5.2.4 转化漏斗域

- `product_exposure_count`
- `product_click_count`
- `detail_page_visitor_count`
- `add_to_cart_user_count`
- `favorite_user_count`
- `place_order_user_count`
- `paid_user_count`
- `ctr`
- `add_to_cart_rate`
- `place_order_rate`
- `payment_conversion_rate`

#### 5.2.5 商品与 SKU 域

- `product_count`
- `active_product_count`
- `selling_product_count`
- `sku_count`
- `sku_sell_through_rate`
- `hot_product_count`
- `slow_moving_product_count`
- `out_of_stock_product_count`
- `price_band`
- `core_product_contribution_rate`

#### 5.2.6 广告投放域

- `ad_cost`
- `ad_sales_amount`
- `ad_order_count`
- `ad_roi`
- `ad_ctr`
- `ad_cvr`
- `ad_cpc`
- `ad_cpm`
- `ad_new_customer_count`
- `ad_add_to_cart_count`
- `ad_favorite_count`

#### 5.2.7 搜索与关键词域

- `keyword`
- `keyword_exposure_count`
- `keyword_click_count`
- `keyword_cost`
- `keyword_order_count`
- `keyword_sales_amount`
- `keyword_rank`
- `search_conversion_rate`
- `search_funnel_health_score`

#### 5.2.8 评价口碑域

- `shop_rating`
- `product_rating`
- `positive_review_count`
- `neutral_review_count`
- `negative_review_count`
- `review_total_count`
- `followup_review_count`
- `negative_review_rate`
- `negative_keyword_tags`
- `reputation_risk_tags`

#### 5.2.9 成本利润域

- `platform_service_fee`
- `commission_cost`
- `shipping_cost`
- `warehouse_cost`
- `packing_cost`
- `labor_cost`
- `after_sales_cost`
- `refund_loss_cost`
- `other_operation_cost`
- `total_cost`
- `net_profit_amount`
- `net_profit_margin`

#### 5.2.10 市场与竞品域

- `market_size`
- `market_growth_rate`
- `industry_avg_ctr`
- `industry_avg_cvr`
- `industry_avg_roi`
- `competitor_count`
- `competitor_price_band`
- `competitor_rating`
- `competitor_sales_trend`
- `market_opportunity_tags`

#### 5.2.11 活动与经营日历域

- `campaign_type`
- `campaign_name`
- `campaign_status`
- `campaign_traffic`
- `campaign_sales_amount`
- `campaign_roi`
- `festival_tag`
- `weekend_tag`
- `payday_tag`
- `big_promotion_tag`

#### 5.2.12 数据质量与提示域

- `coverage_day_count`
- `missing_field_list`
- `long_term_missing_field_list`
- `abnormal_field_list`
- `inferred_field_list`
- `user_confirmation_status`
- `latest_snapshot_id`
- `latest_updated_at`

### 5.3 空值处理规则

- 成本、人力、运费、仓储等字段长期缺失时允许为空，但必须记录在缺失提示中。
- 空值字段进入 AI 分析前必须被标注为“缺失”，不能伪造为 `0`。
- 推断值、OCR 值、自然语言抽取值必须记录来源与置信度。

---

## 6. 上传资料接入与识别确认

### 6.1 支持的上传方式

- 自然语言描述
- Excel 表格
- TXT 文档
- DOC / DOCX 文档
- PDF 文档
- 业务截图

### 6.2 上传后的标准流程

```text
用户提交资料
    -> 原始资料入库
    -> 文件解析 / OCR / 文本抽取
    -> 结构识别与经营信息抽取
    -> 生成待确认结果
    -> 用户确认 / 修正 / 删除
    -> 写入标准经营数据
    -> 生成快照
    -> 触发报表与计划工作流
```

### 6.3 自然语言输入处理

类似“今天我的人力成本 152 元”的输入，必须先转换为待确认结构，而不是直接入库：

- 识别数据域：`labor_cost`
- 识别日期：`today`
- 识别数值：`152`
- 识别币种：`CNY`
- 记录来源：`natural_language`
- 记录置信度

用户确认后，方可进入稳定数据底料。

### 6.4 识别确认页要求

识别确认页至少应展示：

- 本次上传原始资料列表
- 识别出的可用经营信息
- 字段名 / 数值 / 日期 / 来源 / 置信度
- 系统推断说明
- 用户可编辑的最终确认值
- 冲突提示和缺失提示

用户可执行操作：

- 确认本次识别结果
- 修改识别结果
- 删除错误识别项
- 补充未识别字段
- 放弃本次写入

### 6.5 原始层与标准层隔离

系统必须明确区分三层数据：

- 原始上传资料
- 识别中间结果
- 用户确认后的标准经营数据

仅第三层可作为稳定分析底料参与后续工作流。

---

## 7. 数据完整度提示机制

### 7.1 目标

系统不仅要存数据，还要持续提示用户“哪些经营数据长期缺失、哪些数据可信度不足、哪些数据值得补录”。

### 7.2 提示类型

- `missing_field`
  - 例如：连续 30 天缺少人力成本数据
- `weak_confidence`
  - 例如：本次运费数据来源于截图 OCR，建议复核
- `historical_gap`
  - 例如：广告数据仅覆盖近 7 天，建议补充近 30 天历史
- `conflict_warning`
  - 例如：净利润与成本分项不一致，建议检查

### 7.3 触发规则

- 连续缺失某关键字段达到阈值时生成长期缺失提示
- 同日期多来源字段冲突时生成冲突提示
- 识别置信度低于阈值时生成弱可信提示
- 历史覆盖不足时生成补录提示

这些提示也属于用户专属数据单元的一部分。

---

## 8. 快照与回退机制

### 8.1 快照目标

每次用户确认写入经营数据后，系统必须保留本次更新快照，以支持误操作回退与版本追踪。

### 8.2 快照内容

每次快照至少保存：

- 快照编号
- `user_id`
- `shop_id`
- 上传批次 ID
- 原始资料清单
- 识别结果摘要
- 用户最终确认结果
- 变更前摘要
- 变更后摘要
- 影响日期范围
- 生成时间
- 操作人

### 8.3 保留规则

- 至少保留近期 10 次快照
- 允许按配置保留更多历史快照
- 快照应支持按时间、上传批次、店铺筛选

### 8.4 回退规则

- 回退以快照为单位执行
- 回退的是标准经营数据状态，而不是仅回退文件
- 回退前应生成新的回退操作快照
- 回退后应重新标记受影响的报表与计划为“需重生成”

---

## 9. 报表与计划类型

### 9.1 固定报表类型

当前固定报表类型仅保留两类：

- `cost_analysis_report`
- `shop_operation_report`

### 9.2 固定计划类型

当前固定工作计划类型仅保留两类：

- `internal_operation_plan`
- `ad_operation_plan`

### 9.3 总结模块

`summary_module` 为报告详情页的内嵌总结模块，不作为独立报告类型存储。

总结模块必须输出：

- `P0 立即处理`
- `P1 本周推进`
- `P2 持续优化`

每条总结动作必须包含：

- 问题标题
- 数据依据
- 原因解释
- 执行动作
- 预期效果
- 建议周期

---

## 10. 成本分析报表

### 10.1 定位

成本分析报表用于从利润视角识别经营成本结构问题、异常消耗和降本机会，最终输出可执行的降本待办清单。

### 10.2 固定章节框架

1. 总成本与净利润概览
2. 广告成本分析
3. 平台服务费与佣金分析
4. 运费与物流成本分析
5. 仓储与包材成本分析
6. 人力成本分析
7. 售后与退款损失分析
8. 单品 / SKU 成本贡献分析
9. 渠道 / 活动成本贡献分析
10. 成本异常与降本待办清单

### 10.3 每章节强制结构

每个章节必须输出：

- 数据依据
- 原因解释
- 动作建议

### 10.4 章节输入重点

- 各类成本分项
- 销售额与利润口径
- 广告花费与投产
- 活动消耗
- 退款与售后损失
- SKU 级成本贡献

---

## 11. 店铺数据报表

### 11.1 定位

店铺数据报表用于从店铺经营全局出发，结合行业数据、市场维度数据与内部计算结果，识别当前经营问题和增长机会。

### 11.2 固定章节框架

1. 店铺经营总览与健康度评分
2. 销售与利润趋势分析
3. 流量结构与渠道质量分析
4. 转化漏斗与成交效率分析
5. 商品与 SKU 结构分析
6. 口碑评分与售后风险分析
7. 行业对标与市场机会分析
8. 竞品位置判断
9. 重点问题清单
10. 优先级待办清单

### 11.3 每章节强制结构

每个章节必须输出：

- 数据依据
- 原因解释
- 动作建议

### 11.4 输入重点

- 店内经营数据
- 行业均值
- 市场维度数据
- 竞品数据
- 平台计算指标
- 历史对比数据（若存在）

---

## 12. 工作计划工作流

### 12.1 内部运营计划 `internal_operation_plan`

定位：输出店铺内部经营调整计划，帮助商家组织未来周期内的运营动作。

建议固定输出内容：

- 商品调整方案
- 标题 / 主图 / 详情页优化计划
- 活动参与方案
- 价格带调整建议
- 上新与下架计划
- 库存与缺货风险处理方案
- 评价治理计划
- 客服与售后跟进计划
- 店铺首页与承接页调整建议
- 每周执行节奏表

### 12.2 广告运营计划 `ad_operation_plan`

定位：输出未来一个经营周期内的广告投放执行计划。

建议固定输出内容：

- 投放目标分层
- 预算总盘子与日预算分配
- 渠道 / 计划 / 单元调整方案
- 关键词增删投策略
- 创意优化计划
- 时段投放计划
- 地域投放计划
- SKU 重点投放方案
- 拉新 / 收割 / 防守策略
- 异常消耗监控与止损规则

---

## 13. 工作流执行流程

### 13.1 报表工作流总流程

```text
用户确认写入经营数据
    -> 更新用户专属数据单元
    -> 生成快照
    -> 数据完整度校验
    -> 选择报表工作流
    -> 加载固定章节框架
    -> 聚合标准经营底料
    -> 聚合行业 / 市场 / 竞品上下文
    -> 调用 AI 模型中转
    -> 分章节生成内容
    -> 生成图表协议
    -> 生成总结模块
    -> 存储报表结果
    -> 推送前端状态更新
```

### 13.2 计划工作流总流程

```text
报表生成完成
    -> 读取报表章节结果
    -> 汇总关键问题与目标
    -> 选择计划工作流
    -> 生成内部运营计划 / 广告运营计划
    -> 生成执行优先级与周期建议
    -> 写入计划产物
```

### 13.3 状态模型

- `pending`
- `queued`
- `running`
- `streaming`
- `success`
- `failed`
- `cancelled`

### 13.4 说明

- `streaming` 仅表示内容正在流式返回，不代表全部章节已成功。
- 单章节失败不应阻断整个报表骨架。
- 总结模块必须基于已成功章节生成；如果章节不足，需明确标注数据不足。

---

## 14. Prompt 与 AI 输出原则

### 14.1 Prompt 基本原则

- 系统角色清晰：京东经营分析专家、京东成本分析专家、京东广告运营专家。
- 输入使用结构化经营摘要，不直接依赖原始上传文本。
- 输出必须围绕“可执行待办清单”组织。
- 每章节必须回填数据依据、原因解释、动作建议。
- 历史对比为可选增强块，不得作为唯一前提。

### 14.2 Prompt 输入组成

- 用户与店铺背景
- 日期范围
- 标准经营数据摘要
- 数据缺失与提示信息
- 行业与市场上下文
- 报表类型或计划类型
- 固定章节框架
- 图表输出要求
- 总结模块输出要求

### 14.3 输出风格要求

- 使用轻量 Markdown
- 关键数据可加粗
- 支持列表与表格
- 避免空泛形容词
- 必须给出明确动作建议
- 优先输出任务化、执行化表达

---

## 15. 报告内容协议

### 15.1 整体结构

每份报表的协议必须至少包含：

- `report_meta`
- `overview_cards`
- `chart_schema_list`
- `sections`
- `summary_module`

### 15.2 `report_meta`

- `report_id`
- `report_type`
- `user_id`
- `shop_id`
- `biz_date_range`
- `status`
- `data_snapshot_id`
- `generated_at`
- `model_name`

### 15.3 `overview_cards`

用于展示本次报表的关键摘要指标，例如：

- 总销售额
- 总成本
- 净利润
- 流量
- 转化率
- ROI
- 店铺健康度评分

### 15.4 `chart_schema_list`

图表区属于协议层内容，每个图表至少应包含：

- `chart_code`
- `chart_title`
- `chart_type`
- `data_source_code`
- `dimension_fields`
- `metric_fields`
- `display_hint`
- `section_code`

### 15.5 `sections`

每个章节至少包含：

- `section_code`
- `title`
- `summary`
- `data_evidence`
- `reason_analysis`
- `action_recommendations`
- `content_markdown`
- `related_chart_codes`
- `sort_order`
- `status`

### 15.6 `summary_module`

总结模块至少包含：

- `p0_actions`
- `p1_actions`
- `p2_actions`
- `global_risk_summary`
- `global_opportunity_summary`

---

## 16. 报表输出 JSON 协议

### 16.1 协议目标

报表输出协议用于约束服务端、工作流节点、前端详情页、导出能力之间的统一数据结构。前端不得依赖自由文本自行猜测图表、章节或总结结构，必须优先消费协议字段。

### 16.2 顶层对象

```json
{
  "report_meta": {},
  "overview_cards": [],
  "chart_schema_list": [],
  "sections": [],
  "summary_module": {},
  "related_plan_refs": [],
  "data_quality_prompts": [],
  "source_snapshot": {}
}
```

### 16.3 字段说明

#### 16.3.1 `report_meta`

```json
{
  "report_id": "rpt_20260620_001",
  "report_type": "shop_operation_report",
  "user_id": "u_10001",
  "shop_id": "shop_jd_9001",
  "report_title": "京东店铺经营分析报表",
  "biz_date_range": {
    "start_date": "2026-05-21",
    "end_date": "2026-06-20"
  },
  "status": "success",
  "data_snapshot_id": "snap_20260620_003",
  "generated_at": "2026-06-20T16:20:00Z",
  "model_name": "deepseek-v3",
  "has_history_compare": false
}
```

#### 16.3.2 `overview_cards`

```json
[
  {
    "card_code": "net_profit",
    "card_title": "净利润",
    "value": "12852.30",
    "unit": "CNY",
    "trend": "down",
    "trend_value": "-8.6%",
    "highlight_level": "warning"
  }
]
```

#### 16.3.3 `chart_schema_list`

```json
[
  {
    "chart_code": "traffic_trend",
    "chart_title": "流量趋势",
    "chart_type": "line",
    "section_code": "traffic_quality",
    "data_source_code": "daily_shop_metrics",
    "dimension_fields": ["biz_date"],
    "metric_fields": ["visitor_count", "paid_traffic", "organic_traffic"],
    "display_hint": "按日期展示近30天流量变化"
  }
]
```

#### 16.3.4 `sections`

```json
[
  {
    "section_code": "traffic_quality",
    "title": "流量结构与渠道质量分析",
    "summary": "近 30 天店铺流量增长主要来自付费渠道，但自然流量下降明显。",
    "data_evidence": [
      {
        "label": "自然流量",
        "value": "18230",
        "unit": "uv",
        "compare_text": "较上周期下降 12.4%"
      }
    ],
    "reason_analysis": [
      "搜索曝光下降导致自然流量承接不足",
      "活动结束后站内推荐流量回落"
    ],
    "action_recommendations": [
      {
        "priority": "P1",
        "title": "补强自然流量承接",
        "action": "优先优化核心商品标题与主图，并恢复近 14 天搜索关键词监控",
        "expected_result": "提升自然流量占比并降低对付费流量依赖",
        "execution_cycle": "7天"
      }
    ],
    "content_markdown": "### 渠道判断\n\n近30天**自然流量**下降，当前增长主要由**付费流量**驱动。",
    "related_chart_codes": ["traffic_trend"],
    "sort_order": 3,
    "status": "success"
  }
]
```

#### 16.3.5 `summary_module`

```json
{
  "global_risk_summary": "当前店铺主要风险集中在利润下滑、自然流量承压与售后成本偏高。",
  "global_opportunity_summary": "若优化商品结构与广告预算配置，预计 2-4 周内可改善流量质量和利润率。",
  "p0_actions": [
    {
      "title": "立即排查高退款 SKU",
      "data_evidence": "退款损失占销售额 6.2%",
      "reason_analysis": "高退款商品集中在 3 个核心 SKU",
      "execution_action": "24 小时内完成高退款商品原因排查与页面修正",
      "expected_result": "降低退款损失并控制售后成本",
      "execution_cycle": "24小时"
    }
  ],
  "p1_actions": [],
  "p2_actions": []
}
```

#### 16.3.6 `related_plan_refs`

```json
[
  {
    "plan_id": "plan_20260620_001",
    "plan_type": "internal_operation_plan",
    "plan_title": "店铺内部运营计划",
    "status": "success"
  }
]
```

#### 16.3.7 `data_quality_prompts`

```json
[
  {
    "prompt_type": "missing_field",
    "prompt_level": "warning",
    "prompt_content": "连续 30 天缺少人力成本数据，建议补充上传。"
  }
]
```

#### 16.3.8 `source_snapshot`

```json
{
  "snapshot_id": "snap_20260620_003",
  "upload_batch_id": "upl_20260620_007",
  "confirmed_at": "2026-06-20T15:58:00Z",
  "rollback_allowed": true
}
```

### 16.4 前端消费规则

- 详情页卡片区只读 `overview_cards`
- 图表区只读 `chart_schema_list`
- 正文区只读 `sections`
- 总结区只读 `summary_module`
- 关联计划区只读 `related_plan_refs`
- 数据提示区只读 `data_quality_prompts`
- 快照信息区只读 `source_snapshot`

---

## 17. 工作计划输出 JSON 协议

### 17.1 协议目标

工作计划输出协议用于统一 AI 生成的内部运营计划与广告运营计划结构，确保前端可以直接渲染计划卡片、时间节奏、执行清单与负责人分配，而不是解析自由文本。

### 17.2 顶层对象

```json
{
  "plan_meta": {},
  "plan_objectives": [],
  "priority_actions": [],
  "timeline_blocks": [],
  "execution_items": [],
  "risks_and_watchpoints": [],
  "resource_requirements": [],
  "expected_results": []
}
```

### 17.3 字段说明

#### 17.3.1 `plan_meta`

```json
{
  "plan_id": "plan_20260620_001",
  "plan_type": "internal_operation_plan",
  "user_id": "u_10001",
  "shop_id": "shop_jd_9001",
  "plan_title": "店铺内部运营计划",
  "source_report_id": "rpt_20260620_001",
  "plan_period": {
    "start_date": "2026-06-21",
    "end_date": "2026-07-20"
  },
  "status": "success",
  "generated_at": "2026-06-20T16:32:00Z"
}
```

#### 17.3.2 `plan_objectives`

```json
[
  {
    "objective_code": "improve_profit_margin",
    "title": "提升净利率",
    "description": "在控制广告浪费和退款损失的前提下提升店铺净利润。",
    "priority": "P0"
  }
]
```

#### 17.3.3 `priority_actions`

```json
[
  {
    "priority": "P0",
    "title": "处理高退款商品",
    "reason": "退款损失持续侵蚀利润",
    "expected_result": "7天内将退款损失率降至 4% 以下"
  }
]
```

#### 17.3.4 `timeline_blocks`

```json
[
  {
    "block_code": "week_1",
    "title": "第 1 周执行重点",
    "start_date": "2026-06-21",
    "end_date": "2026-06-27",
    "focus": "高退款 SKU 修正与投放止损"
  }
]
```

#### 17.3.5 `execution_items`

```json
[
  {
    "item_id": "task_001",
    "module": "product_operation",
    "title": "调整 3 个高退款 SKU 详情页承诺文案",
    "data_evidence": "3 个 SKU 退款率超过 11%",
    "reason_analysis": "页面承诺与到货体验不一致",
    "action_detail": "修正文案、补充尺寸提示、增加售后说明",
    "owner_role": "店铺运营",
    "priority": "P0",
    "planned_start_date": "2026-06-21",
    "planned_end_date": "2026-06-23",
    "expected_result": "降低退款率并减少售后咨询",
    "risk_level": "high",
    "status": "pending"
  }
]
```

#### 17.3.6 `risks_and_watchpoints`

```json
[
  {
    "risk_code": "budget_overrun",
    "title": "广告预算超支风险",
    "watch_metric": "ad_cost",
    "watch_rule": "单日广告花费超过日预算 120%",
    "suggested_response": "自动进入人工复核并暂停高损耗计划"
  }
]
```

#### 17.3.7 `resource_requirements`

```json
[
  {
    "resource_type": "labor",
    "title": "需要 1 名运营人员执行商品页调整",
    "description": "预计投入 2 人天完成首批页面修改"
  }
]
```

#### 17.3.8 `expected_results`

```json
[
  {
    "metric_code": "net_profit_margin",
    "metric_title": "净利率",
    "expected_change": "+2.0%",
    "evaluation_cycle": "30天"
  }
]
```

### 17.4 计划类型差异

#### 17.4.1 `internal_operation_plan`

`execution_items.module` 优先使用以下值：

- `product_operation`
- `price_operation`
- `campaign_operation`
- `inventory_operation`
- `reputation_operation`
- `customer_service_operation`
- `page_operation`

#### 17.4.2 `ad_operation_plan`

`execution_items.module` 优先使用以下值：

- `budget_control`
- `channel_strategy`
- `keyword_strategy`
- `creative_strategy`
- `time_strategy`
- `region_strategy`
- `sku_delivery_strategy`
- `risk_stoploss`

### 17.5 前端消费规则

- 目标卡片区读取 `plan_objectives`
- 优先级区读取 `priority_actions`
- 周期排期区读取 `timeline_blocks`
- 执行清单区读取 `execution_items`
- 风险区读取 `risks_and_watchpoints`
- 资源要求区读取 `resource_requirements`
- 结果预期区读取 `expected_results`

---

## 18. 前端展示要求

### 18.1 页面能力

- 报表列表
- 报表详情
- 成本分析 / 店铺数据报表切换
- 图表联动
- 章节级流式输出
- 总结模块展示
- 工作计划展示
- 快照来源展示
- 数据缺失提示展示

### 18.2 详情页结构

详情页应按以下顺序展示：

1. 报表头部信息
2. 关键概览卡片
3. 图表区
4. 固定章节内容
5. 总结模块
6. 关联工作计划
7. 数据完整度提示
8. 快照来源与回退入口

### 18.3 历史对比块

- 有历史数据时显示
- 无历史数据时隐藏
- 不允许因无历史数据导致报表失败

---

## 19. 数据模型建议

### 19.1 `user_operation_data_units`

用于标识用户专属数据单元：

- `id`
- `user_id`
- `default_shop_id`
- `status`
- `latest_snapshot_id`
- `created_at`
- `updated_at`

### 19.2 `user_operation_data_records`

用于存储日粒度标准经营数据：

- `id`
- `user_id`
- `shop_id`
- `biz_date`
- `domain_code`
- `metric_code`
- `metric_value`
- `value_type`
- `source_type`
- `source_asset_id`
- `confidence_score`
- `snapshot_id`
- `created_at`
- `updated_at`

### 19.3 `user_operation_data_prompts`

用于存储数据完整度提示：

- `id`
- `user_id`
- `shop_id`
- `prompt_type`
- `prompt_level`
- `prompt_content`
- `related_metric_codes`
- `effective_from`
- `effective_to`
- `created_at`

### 19.4 `operation_data_snapshots`

用于保存每次用户确认后的经营数据快照：

- `id`
- `user_id`
- `shop_id`
- `upload_batch_id`
- `snapshot_type`
- `before_summary_json`
- `after_summary_json`
- `change_set_json`
- `created_by`
- `created_at`

### 19.5 `operation_upload_batches`

用于保存上传批次：

- `id`
- `user_id`
- `shop_id`
- `upload_source_type`
- `status`
- `asset_count`
- `recognized_summary_json`
- `confirmed_summary_json`
- `created_at`
- `confirmed_at`

### 19.6 `analysis_tasks`

- `id`
- `user_id`
- `shop_id`
- `task_type`
- `status`
- `source_snapshot_id`
- `model_name`
- `started_at`
- `finished_at`
- `error_message`
- `created_at`

### 19.7 `reports`

- `id`
- `user_id`
- `shop_id`
- `report_type`
- `status`
- `report_meta_json`
- `overview_cards_json`
- `chart_schema_json`
- `sections_json`
- `summary_module_json`
- `source_snapshot_id`
- `source_task_id`
- `generated_at`
- `created_at`
- `updated_at`

### 19.8 `operation_plans`

- `id`
- `user_id`
- `shop_id`
- `plan_type`
- `status`
- `source_report_id`
- `plan_content_json`
- `generated_at`
- `created_at`
- `updated_at`

### 19.9 `report_feedback`

- `id`
- `report_id`
- `user_id`
- `feedback_type`
- `comment`
- `created_at`

---

## 20. 接口设计

### 20.1 上传与识别

- `POST /api/operation-data/uploads`
- `GET /api/operation-data/uploads/:batchId`
- `POST /api/operation-data/uploads/:batchId/confirm`
- `POST /api/operation-data/uploads/:batchId/reject`

### 20.2 用户经营数据

- `GET /api/operation-data/records`
- `POST /api/operation-data/records/manual`
- `GET /api/operation-data/prompts`
- `GET /api/operation-data/snapshots`
- `POST /api/operation-data/snapshots/:id/rollback`

### 20.3 报表任务

- `POST /api/analysis/tasks`
- `GET /api/analysis/tasks/:id`
- `POST /api/analysis/tasks/:id/cancel`

### 20.4 报表查询

- `GET /api/reports`
- `GET /api/reports/:id`
- `GET /api/reports/:id/summary-module`
- `GET /api/reports/:id/plans`

### 20.5 工作计划

- `GET /api/operation-plans`
- `GET /api/operation-plans/:id`

### 20.6 流式输出

- `GET /api/events/analysis_progress`
- `GET /api/events/report_stream/:reportId`

### 20.7 统一响应约定

除流式接口外，普通接口统一使用如下响应结构：

成功：

```json
{
  "code": "OK",
  "message": "success",
  "data": {}
}
```

失败：

```json
{
  "code": "INVALID_UPLOAD_CONTENT",
  "message": "未识别到可确认的经营数据",
  "details": {
    "batch_id": "upl_20260620_007"
  }
}
```

### 20.8 上传资料接口示例

#### 20.8.1 `POST /api/operation-data/uploads`

用途：创建一次上传批次，接收文本、文件、截图等资料，并返回识别结果摘要供用户确认。

请求示例：

```json
{
  "shop_id": "shop_jd_9001",
  "upload_source_type": "mixed",
  "text_inputs": [
    {
      "text": "今天我的人力成本 152 元"
    }
  ],
  "asset_ids": [
    "asset_excel_001",
    "asset_image_003"
  ],
  "biz_date_hint": "2026-06-20"
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "upload_batch_id": "upl_20260620_007",
    "status": "recognized_pending_confirm",
    "recognized_summary": {
      "recognized_record_count": 8,
      "high_confidence_count": 5,
      "medium_confidence_count": 2,
      "low_confidence_count": 1
    },
    "recognized_items": [
      {
        "item_id": "rec_001",
        "metric_code": "labor_cost",
        "metric_title": "人力成本",
        "biz_date": "2026-06-20",
        "value": "152",
        "unit": "CNY",
        "source_type": "natural_language",
        "confidence_score": 0.97,
        "needs_user_confirm": true
      }
    ],
    "data_quality_prompts": [
      {
        "prompt_type": "missing_field",
        "prompt_level": "warning",
        "prompt_content": "连续 30 天缺少人力成本数据，建议确认本次识别结果后继续补充历史数据。"
      }
    ]
  }
}
```

#### 20.8.2 `GET /api/operation-data/uploads/:batchId`

用途：查询上传批次详情，供识别确认页初始化。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "upload_batch_id": "upl_20260620_007",
    "shop_id": "shop_jd_9001",
    "status": "recognized_pending_confirm",
    "assets": [
      {
        "asset_id": "asset_excel_001",
        "asset_name": "6月经营数据.xlsx",
        "asset_type": "excel"
      }
    ],
    "recognized_items": [
      {
        "item_id": "rec_001",
        "domain_code": "cost_profit",
        "metric_code": "labor_cost",
        "metric_title": "人力成本",
        "biz_date": "2026-06-20",
        "value": "152",
        "unit": "CNY",
        "source_type": "natural_language",
        "source_asset_id": null,
        "confidence_score": 0.97,
        "inferred": false,
        "needs_user_confirm": true
      }
    ],
    "conflict_items": [],
    "data_quality_prompts": [
      {
        "prompt_type": "historical_gap",
        "prompt_level": "info",
        "prompt_content": "当前仅覆盖 1 天人力成本数据，建议补录历史数据以提升分析准确度。"
      }
    ]
  }
}
```

### 20.9 上传确认与驳回接口示例

#### 20.9.1 `POST /api/operation-data/uploads/:batchId/confirm`

用途：用户确认识别结果并写入标准经营数据，同时生成快照。

请求示例：

```json
{
  "confirmed_items": [
    {
      "item_id": "rec_001",
      "metric_code": "labor_cost",
      "biz_date": "2026-06-20",
      "value": "152",
      "unit": "CNY"
    }
  ],
  "modified_items": [
    {
      "item_id": "rec_005",
      "metric_code": "shipping_cost",
      "biz_date": "2026-06-20",
      "value": "310.50",
      "unit": "CNY"
    }
  ],
  "deleted_item_ids": [
    "rec_009"
  ],
  "manual_added_items": [
    {
      "metric_code": "warehouse_cost",
      "metric_title": "仓储成本",
      "biz_date": "2026-06-20",
      "value": "88",
      "unit": "CNY",
      "source_type": "manual_fill"
    }
  ],
  "confirmation_note": "已核对成本项，确认写入"
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "upload_batch_id": "upl_20260620_007",
    "status": "confirmed",
    "snapshot_id": "snap_20260620_003",
    "written_record_count": 9,
    "affected_date_range": {
      "start_date": "2026-06-20",
      "end_date": "2026-06-20"
    },
    "next_actions": [
      {
        "action": "create_analysis_task",
        "supported_task_types": [
          "cost_analysis_report",
          "shop_operation_report"
        ]
      }
    ]
  }
}
```

#### 20.9.2 `POST /api/operation-data/uploads/:batchId/reject`

用途：放弃本次识别结果，不写入标准经营数据。

请求示例：

```json
{
  "reason_code": "recognition_incorrect",
  "reason_text": "截图识别偏差较大，稍后重新上传"
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "upload_batch_id": "upl_20260620_007",
    "status": "rejected"
  }
}
```

### 20.10 用户经营数据接口示例

#### 20.10.1 `POST /api/operation-data/records/manual`

用途：用户直接手工补录某条日粒度经营数据。

请求示例：

```json
{
  "shop_id": "shop_jd_9001",
  "records": [
    {
      "biz_date": "2026-06-19",
      "domain_code": "cost_profit",
      "metric_code": "labor_cost",
      "metric_value": "168",
      "unit": "CNY",
      "source_type": "manual_fill"
    }
  ]
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "written_record_count": 1,
    "snapshot_id": "snap_20260620_004"
  }
}
```

#### 20.10.2 `GET /api/operation-data/snapshots`

用途：查询当前用户近期快照历史。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "rows": [
      {
        "snapshot_id": "snap_20260620_004",
        "shop_id": "shop_jd_9001",
        "upload_batch_id": null,
        "snapshot_type": "manual_update",
        "created_at": "2026-06-20T16:40:00Z",
        "change_summary": "新增 1 条人力成本记录",
        "rollback_allowed": true
      }
    ],
    "total": 12
  }
}
```

#### 20.10.3 `POST /api/operation-data/snapshots/:id/rollback`

用途：将标准经营数据回退到某次快照前状态。

请求示例：

```json
{
  "rollback_reason": "误把 6 月 19 日人力成本填成了日薪总额",
  "operator_confirmed": true
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "rolled_back_from_snapshot_id": "snap_20260620_004",
    "new_snapshot_id": "snap_20260620_005",
    "affected_report_ids": [
      "rpt_20260620_001"
    ],
    "affected_plan_ids": [
      "plan_20260620_001"
    ],
    "regeneration_required": true
  }
}
```

### 20.11 报表任务接口示例

#### 20.11.1 `POST /api/analysis/tasks`

用途：基于某个数据快照创建报表分析任务。

请求示例：

```json
{
  "shop_id": "shop_jd_9001",
  "task_type": "shop_operation_report",
  "source_snapshot_id": "snap_20260620_003",
  "biz_date_range": {
    "start_date": "2026-05-21",
    "end_date": "2026-06-20"
  },
  "options": {
    "include_history_compare": false,
    "generate_related_plan": true
  }
}
```

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "task_id": "task_20260620_001",
    "status": "queued",
    "report_type": "shop_operation_report",
    "source_snapshot_id": "snap_20260620_003"
  }
}
```

#### 20.11.2 `GET /api/analysis/tasks/:id`

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "task_id": "task_20260620_001",
    "status": "streaming",
    "report_id": "rpt_20260620_001",
    "current_stage": "generating_sections",
    "current_section_code": "traffic_quality",
    "progress_percent": 62
  }
}
```

### 20.12 报表详情接口示例

#### 20.12.1 `GET /api/reports/:id`

用途：查询报表详情页完整渲染数据。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "report_meta": {
      "report_id": "rpt_20260620_001",
      "report_type": "shop_operation_report",
      "user_id": "u_10001",
      "shop_id": "shop_jd_9001",
      "report_title": "京东店铺经营分析报表",
      "status": "success",
      "data_snapshot_id": "snap_20260620_003",
      "generated_at": "2026-06-20T16:20:00Z",
      "has_history_compare": false
    },
    "overview_cards": [
      {
        "card_code": "net_profit",
        "card_title": "净利润",
        "value": "12852.30",
        "unit": "CNY",
        "trend": "down",
        "trend_value": "-8.6%",
        "highlight_level": "warning"
      }
    ],
    "chart_schema_list": [
      {
        "chart_code": "traffic_trend",
        "chart_title": "流量趋势",
        "chart_type": "line",
        "section_code": "traffic_quality",
        "data_source_code": "daily_shop_metrics",
        "dimension_fields": [
          "biz_date"
        ],
        "metric_fields": [
          "visitor_count",
          "paid_traffic",
          "organic_traffic"
        ],
        "display_hint": "按日期展示近30天流量变化"
      }
    ],
    "sections": [
      {
        "section_code": "traffic_quality",
        "title": "流量结构与渠道质量分析",
        "summary": "近 30 天店铺流量增长主要来自付费渠道，但自然流量下降明显。",
        "data_evidence": [
          {
            "label": "自然流量",
            "value": "18230",
            "unit": "uv",
            "compare_text": "较上周期下降 12.4%"
          }
        ],
        "reason_analysis": [
          "搜索曝光下降导致自然流量承接不足"
        ],
        "action_recommendations": [
          {
            "priority": "P1",
            "title": "补强自然流量承接",
            "action": "优化核心商品标题与主图",
            "expected_result": "提升自然流量占比",
            "execution_cycle": "7天"
          }
        ],
        "content_markdown": "### 渠道判断\n\n近30天**自然流量**下降。",
        "related_chart_codes": [
          "traffic_trend"
        ],
        "sort_order": 3,
        "status": "success"
      }
    ],
    "summary_module": {
      "global_risk_summary": "当前主要风险集中在利润下滑与自然流量承压。",
      "global_opportunity_summary": "若优化商品结构与预算分配，预计 2-4 周内改善利润率。",
      "p0_actions": [],
      "p1_actions": [],
      "p2_actions": []
    },
    "related_plan_refs": [
      {
        "plan_id": "plan_20260620_001",
        "plan_type": "internal_operation_plan",
        "plan_title": "店铺内部运营计划",
        "status": "success"
      }
    ],
    "data_quality_prompts": [
      {
        "prompt_type": "missing_field",
        "prompt_level": "warning",
        "prompt_content": "连续 30 天缺少人力成本数据，建议补充上传。"
      }
    ],
    "source_snapshot": {
      "snapshot_id": "snap_20260620_003",
      "upload_batch_id": "upl_20260620_007",
      "confirmed_at": "2026-06-20T15:58:00Z",
      "rollback_allowed": true
    }
  }
}
```

#### 20.12.2 `GET /api/reports/:id/summary-module`

用途：支持详情页单独刷新总结模块。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "report_id": "rpt_20260620_001",
    "summary_module": {
      "global_risk_summary": "当前主要风险集中在利润下滑与自然流量承压。",
      "global_opportunity_summary": "若优化商品结构与预算分配，预计 2-4 周内改善利润率。",
      "p0_actions": [],
      "p1_actions": [],
      "p2_actions": []
    }
  }
}
```

#### 20.12.3 `GET /api/reports/:id/plans`

用途：查询与当前报表关联的工作计划列表。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "report_id": "rpt_20260620_001",
    "plans": [
      {
        "plan_id": "plan_20260620_001",
        "plan_type": "internal_operation_plan",
        "plan_title": "店铺内部运营计划",
        "status": "success"
      },
      {
        "plan_id": "plan_20260620_002",
        "plan_type": "ad_operation_plan",
        "plan_title": "广告运营计划",
        "status": "success"
      }
    ]
  }
}
```

### 20.13 工作计划详情接口示例

#### 20.13.1 `GET /api/operation-plans/:id`

用途：查询单个工作计划详情。

响应示例：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "plan_meta": {
      "plan_id": "plan_20260620_001",
      "plan_type": "internal_operation_plan",
      "user_id": "u_10001",
      "shop_id": "shop_jd_9001",
      "plan_title": "店铺内部运营计划",
      "source_report_id": "rpt_20260620_001",
      "status": "success",
      "generated_at": "2026-06-20T16:32:00Z"
    },
    "plan_objectives": [
      {
        "objective_code": "improve_profit_margin",
        "title": "提升净利率",
        "description": "在控制广告浪费和退款损失的前提下提升店铺净利润。",
        "priority": "P0"
      }
    ],
    "priority_actions": [
      {
        "priority": "P0",
        "title": "处理高退款商品",
        "reason": "退款损失持续侵蚀利润",
        "expected_result": "7天内将退款损失率降至 4% 以下"
      }
    ],
    "timeline_blocks": [
      {
        "block_code": "week_1",
        "title": "第 1 周执行重点",
        "start_date": "2026-06-21",
        "end_date": "2026-06-27",
        "focus": "高退款 SKU 修正与投放止损"
      }
    ],
    "execution_items": [
      {
        "item_id": "task_001",
        "module": "product_operation",
        "title": "调整 3 个高退款 SKU 详情页承诺文案",
        "data_evidence": "3 个 SKU 退款率超过 11%",
        "reason_analysis": "页面承诺与到货体验不一致",
        "action_detail": "修正文案、补充尺寸提示、增加售后说明",
        "owner_role": "店铺运营",
        "priority": "P0",
        "planned_start_date": "2026-06-21",
        "planned_end_date": "2026-06-23",
        "expected_result": "降低退款率并减少售后咨询",
        "risk_level": "high",
        "status": "pending"
      }
    ],
    "risks_and_watchpoints": [
      {
        "risk_code": "budget_overrun",
        "title": "广告预算超支风险",
        "watch_metric": "ad_cost",
        "watch_rule": "单日广告花费超过日预算 120%",
        "suggested_response": "自动进入人工复核并暂停高损耗计划"
      }
    ],
    "resource_requirements": [
      {
        "resource_type": "labor",
        "title": "需要 1 名运营人员执行商品页调整",
        "description": "预计投入 2 人天完成首批页面修改"
      }
    ],
    "expected_results": [
      {
        "metric_code": "net_profit_margin",
        "metric_title": "净利率",
        "expected_change": "+2.0%",
        "evaluation_cycle": "30天"
      }
    ]
  }
}
```

### 20.14 SSE 流式事件示例

#### 20.14.1 `GET /api/events/analysis_progress`

事件示例：

```text
event: analysis_progress
data: {"task_id":"task_20260620_001","status":"running","current_stage":"loading_snapshot","progress_percent":18}

event: analysis_progress
data: {"task_id":"task_20260620_001","status":"streaming","current_stage":"generating_sections","current_section_code":"traffic_quality","progress_percent":62}
```

#### 20.14.2 `GET /api/events/report_stream/:reportId`

事件示例：

```text
event: report_section_chunk
data: {"report_id":"rpt_20260620_001","section_code":"traffic_quality","chunk_index":1,"chunk_text":"### 渠道判断"}

event: report_section_done
data: {"report_id":"rpt_20260620_001","section_code":"traffic_quality","status":"success"}
```

---

## 21. Go Struct 与 TypeScript Interface 草案

### 21.1 使用范围

本节用于给后端 Go 平台服务和前端 TypeScript API 层提供统一类型草案。目标不是一次性覆盖所有实现细节，而是先锁定最核心的公共对象，避免后端字段、前端字段、文档协议三套命名长期漂移。

### 21.2 Go 类型草案

建议放置位置：

- 后端公共 DTO：`运营后台/Go平台后端/internal/dto/analysis_report.go`
- 或按模块拆分到 `internal/dto/operation_data.go`、`internal/dto/report.go`、`internal/dto/plan.go`

#### 21.2.1 通用响应

```go
package dto

type APIResponse[T any] struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data,omitempty"`
}

type APIErrorResponse struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}
```

#### 21.2.2 上传识别对象

```go
package dto

type OperationDataUploadRequest struct {
	ShopID           string               `json:"shop_id"`
	UploadSourceType string               `json:"upload_source_type"`
	TextInputs       []TextInputPayload   `json:"text_inputs,omitempty"`
	AssetIDs         []string             `json:"asset_ids,omitempty"`
	BizDateHint      string               `json:"biz_date_hint,omitempty"`
}

type TextInputPayload struct {
	Text string `json:"text"`
}

type RecognizedItemDTO struct {
	ItemID            string   `json:"item_id"`
	DomainCode        string   `json:"domain_code,omitempty"`
	MetricCode        string   `json:"metric_code"`
	MetricTitle       string   `json:"metric_title"`
	BizDate           string   `json:"biz_date"`
	Value             string   `json:"value"`
	Unit              string   `json:"unit,omitempty"`
	SourceType        string   `json:"source_type"`
	SourceAssetID     *string  `json:"source_asset_id,omitempty"`
	ConfidenceScore   float64  `json:"confidence_score"`
	Inferred          bool     `json:"inferred"`
	NeedsUserConfirm  bool     `json:"needs_user_confirm"`
}

type DataQualityPromptDTO struct {
	PromptType    string `json:"prompt_type"`
	PromptLevel   string `json:"prompt_level"`
	PromptContent string `json:"prompt_content"`
}

type OperationDataUploadResponse struct {
	UploadBatchID      string                 `json:"upload_batch_id"`
	Status             string                 `json:"status"`
	RecognizedSummary  map[string]any         `json:"recognized_summary,omitempty"`
	RecognizedItems    []RecognizedItemDTO    `json:"recognized_items"`
	DataQualityPrompts []DataQualityPromptDTO `json:"data_quality_prompts,omitempty"`
}
```

#### 21.2.3 上传确认与快照回退对象

```go
package dto

type ConfirmedItemPayload struct {
	ItemID     string `json:"item_id,omitempty"`
	MetricCode string `json:"metric_code"`
	BizDate    string `json:"biz_date"`
	Value      string `json:"value"`
	Unit       string `json:"unit,omitempty"`
}

type ManualAddedItemPayload struct {
	MetricCode  string `json:"metric_code"`
	MetricTitle string `json:"metric_title"`
	BizDate     string `json:"biz_date"`
	Value       string `json:"value"`
	Unit        string `json:"unit,omitempty"`
	SourceType  string `json:"source_type"`
}

type ConfirmUploadBatchRequest struct {
	ConfirmedItems   []ConfirmedItemPayload  `json:"confirmed_items,omitempty"`
	ModifiedItems    []ConfirmedItemPayload  `json:"modified_items,omitempty"`
	DeletedItemIDs   []string                `json:"deleted_item_ids,omitempty"`
	ManualAddedItems []ManualAddedItemPayload `json:"manual_added_items,omitempty"`
	ConfirmationNote string                  `json:"confirmation_note,omitempty"`
}

type ConfirmUploadBatchResponse struct {
	UploadBatchID      string         `json:"upload_batch_id"`
	Status             string         `json:"status"`
	SnapshotID         string         `json:"snapshot_id"`
	WrittenRecordCount int            `json:"written_record_count"`
	AffectedDateRange  DateRangeDTO   `json:"affected_date_range"`
	NextActions        []NextActionDTO `json:"next_actions,omitempty"`
}

type NextActionDTO struct {
	Action             string   `json:"action"`
	SupportedTaskTypes []string `json:"supported_task_types,omitempty"`
}

type RollbackSnapshotRequest struct {
	RollbackReason    string `json:"rollback_reason"`
	OperatorConfirmed bool   `json:"operator_confirmed"`
}

type RollbackSnapshotResponse struct {
	RolledBackFromSnapshotID string   `json:"rolled_back_from_snapshot_id"`
	NewSnapshotID            string   `json:"new_snapshot_id"`
	AffectedReportIDs        []string `json:"affected_report_ids,omitempty"`
	AffectedPlanIDs          []string `json:"affected_plan_ids,omitempty"`
	RegenerationRequired     bool     `json:"regeneration_required"`
}
```

#### 21.2.4 报表详情对象

```go
package dto

type DateRangeDTO struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type ReportMetaDTO struct {
	ReportID          string       `json:"report_id"`
	ReportType        string       `json:"report_type"`
	UserID            string       `json:"user_id"`
	ShopID            string       `json:"shop_id"`
	ReportTitle       string       `json:"report_title,omitempty"`
	BizDateRange      DateRangeDTO `json:"biz_date_range,omitempty"`
	Status            string       `json:"status"`
	DataSnapshotID    string       `json:"data_snapshot_id"`
	GeneratedAt       string       `json:"generated_at"`
	ModelName         string       `json:"model_name,omitempty"`
	HasHistoryCompare bool         `json:"has_history_compare"`
}

type OverviewCardDTO struct {
	CardCode       string `json:"card_code"`
	CardTitle      string `json:"card_title"`
	Value          string `json:"value"`
	Unit           string `json:"unit,omitempty"`
	Trend          string `json:"trend,omitempty"`
	TrendValue     string `json:"trend_value,omitempty"`
	HighlightLevel string `json:"highlight_level,omitempty"`
}

type ChartSchemaDTO struct {
	ChartCode       string   `json:"chart_code"`
	ChartTitle      string   `json:"chart_title"`
	ChartType       string   `json:"chart_type"`
	SectionCode     string   `json:"section_code"`
	DataSourceCode  string   `json:"data_source_code"`
	DimensionFields []string `json:"dimension_fields,omitempty"`
	MetricFields    []string `json:"metric_fields,omitempty"`
	DisplayHint     string   `json:"display_hint,omitempty"`
}

type DataEvidenceDTO struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Unit        string `json:"unit,omitempty"`
	CompareText string `json:"compare_text,omitempty"`
}

type ActionRecommendationDTO struct {
	Priority       string `json:"priority"`
	Title          string `json:"title"`
	Action         string `json:"action"`
	ExpectedResult string `json:"expected_result,omitempty"`
	ExecutionCycle string `json:"execution_cycle,omitempty"`
}

type ReportSectionDTO struct {
	SectionCode           string                    `json:"section_code"`
	Title                 string                    `json:"title"`
	Summary               string                    `json:"summary,omitempty"`
	DataEvidence          []DataEvidenceDTO         `json:"data_evidence,omitempty"`
	ReasonAnalysis        []string                  `json:"reason_analysis,omitempty"`
	ActionRecommendations []ActionRecommendationDTO `json:"action_recommendations,omitempty"`
	ContentMarkdown       string                    `json:"content_markdown,omitempty"`
	RelatedChartCodes     []string                  `json:"related_chart_codes,omitempty"`
	SortOrder             int                       `json:"sort_order"`
	Status                string                    `json:"status"`
}

type SummaryActionDTO struct {
	Title           string `json:"title"`
	DataEvidence    string `json:"data_evidence,omitempty"`
	ReasonAnalysis  string `json:"reason_analysis,omitempty"`
	ExecutionAction string `json:"execution_action"`
	ExpectedResult  string `json:"expected_result,omitempty"`
	ExecutionCycle  string `json:"execution_cycle,omitempty"`
}

type SummaryModuleDTO struct {
	GlobalRiskSummary        string             `json:"global_risk_summary,omitempty"`
	GlobalOpportunitySummary string             `json:"global_opportunity_summary,omitempty"`
	P0Actions                []SummaryActionDTO `json:"p0_actions,omitempty"`
	P1Actions                []SummaryActionDTO `json:"p1_actions,omitempty"`
	P2Actions                []SummaryActionDTO `json:"p2_actions,omitempty"`
}

type RelatedPlanRefDTO struct {
	PlanID    string `json:"plan_id"`
	PlanType  string `json:"plan_type"`
	PlanTitle string `json:"plan_title"`
	Status    string `json:"status"`
}

type SourceSnapshotDTO struct {
	SnapshotID      string `json:"snapshot_id"`
	UploadBatchID   string `json:"upload_batch_id,omitempty"`
	ConfirmedAt     string `json:"confirmed_at,omitempty"`
	RollbackAllowed bool   `json:"rollback_allowed"`
}

type ReportDetailResponse struct {
	ReportMeta         ReportMetaDTO          `json:"report_meta"`
	OverviewCards      []OverviewCardDTO      `json:"overview_cards,omitempty"`
	ChartSchemaList    []ChartSchemaDTO       `json:"chart_schema_list,omitempty"`
	Sections           []ReportSectionDTO     `json:"sections,omitempty"`
	SummaryModule      SummaryModuleDTO       `json:"summary_module"`
	RelatedPlanRefs    []RelatedPlanRefDTO    `json:"related_plan_refs,omitempty"`
	DataQualityPrompts []DataQualityPromptDTO `json:"data_quality_prompts,omitempty"`
	SourceSnapshot     SourceSnapshotDTO      `json:"source_snapshot"`
}
```

#### 21.2.5 工作计划详情对象

```go
package dto

type PlanMetaDTO struct {
	PlanID         string       `json:"plan_id"`
	PlanType       string       `json:"plan_type"`
	UserID         string       `json:"user_id"`
	ShopID         string       `json:"shop_id"`
	PlanTitle      string       `json:"plan_title"`
	SourceReportID string       `json:"source_report_id,omitempty"`
	PlanPeriod     DateRangeDTO `json:"plan_period,omitempty"`
	Status         string       `json:"status"`
	GeneratedAt    string       `json:"generated_at"`
}

type PlanObjectiveDTO struct {
	ObjectiveCode string `json:"objective_code"`
	Title         string `json:"title"`
	Description   string `json:"description,omitempty"`
	Priority      string `json:"priority"`
}

type PriorityActionDTO struct {
	Priority       string `json:"priority"`
	Title          string `json:"title"`
	Reason         string `json:"reason,omitempty"`
	ExpectedResult string `json:"expected_result,omitempty"`
}

type TimelineBlockDTO struct {
	BlockCode string `json:"block_code"`
	Title     string `json:"title"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Focus     string `json:"focus,omitempty"`
}

type ExecutionItemDTO struct {
	ItemID            string `json:"item_id"`
	Module            string `json:"module"`
	Title             string `json:"title"`
	DataEvidence      string `json:"data_evidence,omitempty"`
	ReasonAnalysis    string `json:"reason_analysis,omitempty"`
	ActionDetail      string `json:"action_detail"`
	OwnerRole         string `json:"owner_role,omitempty"`
	Priority          string `json:"priority"`
	PlannedStartDate  string `json:"planned_start_date,omitempty"`
	PlannedEndDate    string `json:"planned_end_date,omitempty"`
	ExpectedResult    string `json:"expected_result,omitempty"`
	RiskLevel         string `json:"risk_level,omitempty"`
	Status            string `json:"status"`
}

type RiskWatchDTO struct {
	RiskCode          string `json:"risk_code"`
	Title             string `json:"title"`
	WatchMetric       string `json:"watch_metric,omitempty"`
	WatchRule         string `json:"watch_rule,omitempty"`
	SuggestedResponse string `json:"suggested_response,omitempty"`
}

type ResourceRequirementDTO struct {
	ResourceType string `json:"resource_type"`
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
}

type ExpectedResultDTO struct {
	MetricCode      string `json:"metric_code"`
	MetricTitle     string `json:"metric_title"`
	ExpectedChange  string `json:"expected_change,omitempty"`
	EvaluationCycle string `json:"evaluation_cycle,omitempty"`
}

type OperationPlanDetailResponse struct {
	PlanMeta           PlanMetaDTO               `json:"plan_meta"`
	PlanObjectives     []PlanObjectiveDTO        `json:"plan_objectives,omitempty"`
	PriorityActions    []PriorityActionDTO       `json:"priority_actions,omitempty"`
	TimelineBlocks     []TimelineBlockDTO        `json:"timeline_blocks,omitempty"`
	ExecutionItems     []ExecutionItemDTO        `json:"execution_items,omitempty"`
	RisksAndWatchpoints []RiskWatchDTO           `json:"risks_and_watchpoints,omitempty"`
	ResourceRequirements []ResourceRequirementDTO `json:"resource_requirements,omitempty"`
	ExpectedResults    []ExpectedResultDTO       `json:"expected_results,omitempty"`
}
```

### 21.3 TypeScript 类型草案

建议放置位置：

- 管理后台前端：`运营后台/管理后台前端/arco-design-pro-vite/src/api/types/analysis-report.ts`
- 若后续用户端 H5 也需消费，可再抽到共享类型目录

#### 21.3.1 通用响应

```ts
export interface ApiResponse<T> {
  code: string;
  message: string;
  data: T;
}

export interface ApiErrorResponse {
  code: string;
  message: string;
  details?: Record<string, unknown>;
}
```

#### 21.3.2 上传识别类型

```ts
export interface TextInputPayload {
  text: string;
}

export interface OperationDataUploadRequest {
  shop_id: string;
  upload_source_type: string;
  text_inputs?: TextInputPayload[];
  asset_ids?: string[];
  biz_date_hint?: string;
}

export interface RecognizedItem {
  item_id: string;
  domain_code?: string;
  metric_code: string;
  metric_title: string;
  biz_date: string;
  value: string;
  unit?: string;
  source_type: string;
  source_asset_id?: string | null;
  confidence_score: number;
  inferred: boolean;
  needs_user_confirm: boolean;
}

export interface DataQualityPrompt {
  prompt_type: string;
  prompt_level: string;
  prompt_content: string;
}

export interface OperationDataUploadResponse {
  upload_batch_id: string;
  status: string;
  recognized_summary?: Record<string, unknown>;
  recognized_items: RecognizedItem[];
  data_quality_prompts?: DataQualityPrompt[];
}
```

#### 21.3.3 上传确认与快照回退类型

```ts
export interface ConfirmedItemPayload {
  item_id?: string;
  metric_code: string;
  biz_date: string;
  value: string;
  unit?: string;
}

export interface ManualAddedItemPayload {
  metric_code: string;
  metric_title: string;
  biz_date: string;
  value: string;
  unit?: string;
  source_type: string;
}

export interface ConfirmUploadBatchRequest {
  confirmed_items?: ConfirmedItemPayload[];
  modified_items?: ConfirmedItemPayload[];
  deleted_item_ids?: string[];
  manual_added_items?: ManualAddedItemPayload[];
  confirmation_note?: string;
}

export interface DateRange {
  start_date: string;
  end_date: string;
}

export interface NextAction {
  action: string;
  supported_task_types?: string[];
}

export interface ConfirmUploadBatchResponse {
  upload_batch_id: string;
  status: string;
  snapshot_id: string;
  written_record_count: number;
  affected_date_range: DateRange;
  next_actions?: NextAction[];
}

export interface RollbackSnapshotRequest {
  rollback_reason: string;
  operator_confirmed: boolean;
}

export interface RollbackSnapshotResponse {
  rolled_back_from_snapshot_id: string;
  new_snapshot_id: string;
  affected_report_ids?: string[];
  affected_plan_ids?: string[];
  regeneration_required: boolean;
}
```

#### 21.3.4 报表详情类型

```ts
export interface ReportMeta {
  report_id: string;
  report_type: string;
  user_id: string;
  shop_id: string;
  report_title?: string;
  biz_date_range?: DateRange;
  status: string;
  data_snapshot_id: string;
  generated_at: string;
  model_name?: string;
  has_history_compare: boolean;
}

export interface OverviewCard {
  card_code: string;
  card_title: string;
  value: string;
  unit?: string;
  trend?: string;
  trend_value?: string;
  highlight_level?: string;
}

export interface ChartSchema {
  chart_code: string;
  chart_title: string;
  chart_type: string;
  section_code: string;
  data_source_code: string;
  dimension_fields?: string[];
  metric_fields?: string[];
  display_hint?: string;
}

export interface DataEvidence {
  label: string;
  value: string;
  unit?: string;
  compare_text?: string;
}

export interface ActionRecommendation {
  priority: string;
  title: string;
  action: string;
  expected_result?: string;
  execution_cycle?: string;
}

export interface ReportSection {
  section_code: string;
  title: string;
  summary?: string;
  data_evidence?: DataEvidence[];
  reason_analysis?: string[];
  action_recommendations?: ActionRecommendation[];
  content_markdown?: string;
  related_chart_codes?: string[];
  sort_order: number;
  status: string;
}

export interface SummaryAction {
  title: string;
  data_evidence?: string;
  reason_analysis?: string;
  execution_action: string;
  expected_result?: string;
  execution_cycle?: string;
}

export interface SummaryModule {
  global_risk_summary?: string;
  global_opportunity_summary?: string;
  p0_actions?: SummaryAction[];
  p1_actions?: SummaryAction[];
  p2_actions?: SummaryAction[];
}

export interface RelatedPlanRef {
  plan_id: string;
  plan_type: string;
  plan_title: string;
  status: string;
}

export interface SourceSnapshot {
  snapshot_id: string;
  upload_batch_id?: string;
  confirmed_at?: string;
  rollback_allowed: boolean;
}

export interface ReportDetailResponse {
  report_meta: ReportMeta;
  overview_cards?: OverviewCard[];
  chart_schema_list?: ChartSchema[];
  sections?: ReportSection[];
  summary_module: SummaryModule;
  related_plan_refs?: RelatedPlanRef[];
  data_quality_prompts?: DataQualityPrompt[];
  source_snapshot: SourceSnapshot;
}
```

#### 21.3.5 工作计划详情类型

```ts
export interface PlanMeta {
  plan_id: string;
  plan_type: string;
  user_id: string;
  shop_id: string;
  plan_title: string;
  source_report_id?: string;
  plan_period?: DateRange;
  status: string;
  generated_at: string;
}

export interface PlanObjective {
  objective_code: string;
  title: string;
  description?: string;
  priority: string;
}

export interface PriorityAction {
  priority: string;
  title: string;
  reason?: string;
  expected_result?: string;
}

export interface TimelineBlock {
  block_code: string;
  title: string;
  start_date: string;
  end_date: string;
  focus?: string;
}

export interface ExecutionItem {
  item_id: string;
  module: string;
  title: string;
  data_evidence?: string;
  reason_analysis?: string;
  action_detail: string;
  owner_role?: string;
  priority: string;
  planned_start_date?: string;
  planned_end_date?: string;
  expected_result?: string;
  risk_level?: string;
  status: string;
}

export interface RiskWatch {
  risk_code: string;
  title: string;
  watch_metric?: string;
  watch_rule?: string;
  suggested_response?: string;
}

export interface ResourceRequirement {
  resource_type: string;
  title: string;
  description?: string;
}

export interface ExpectedResult {
  metric_code: string;
  metric_title: string;
  expected_change?: string;
  evaluation_cycle?: string;
}

export interface OperationPlanDetailResponse {
  plan_meta: PlanMeta;
  plan_objectives?: PlanObjective[];
  priority_actions?: PriorityAction[];
  timeline_blocks?: TimelineBlock[];
  execution_items?: ExecutionItem[];
  risks_and_watchpoints?: RiskWatch[];
  resource_requirements?: ResourceRequirement[];
  expected_results?: ExpectedResult[];
}
```

### 21.4 实现建议

- Go 侧优先保证 JSON tag 与文档协议完全一致，不要先用驼峰后再做二次映射。
- TypeScript 侧 API 类型先保持下划线字段，避免请求层和页面层混用转换导致歧义。
- 如果前端页面层更适合驼峰，可在 `api -> model` 层做一次显式转换，但 `api/types` 必须与服务端契约保持一一对应。
- 报表详情、工作计划详情、上传识别确认这三类对象应优先抽为公共类型，避免页面各自拼字段。

---

## 22. 错误与降级策略

### 22.1 常见失败场景

- 上传资料解析失败
- OCR 识别不完整
- 用户长期缺少关键成本数据
- 模型调用超时
- 模型返回格式异常
- 流式输出中断
- 快照写入失败
- 报表保存失败

### 22.2 降级策略

- 资料识别不完整时，先返回可识别字段供用户确认
- 数据不足时，允许生成部分章节，但必须显式标注缺失影响
- 无历史数据时，隐藏历史对比块
- 单章节失败时，不阻断整个报表骨架
- 流式失败时，退回完整文本模式
- 计划生成失败时，不影响报表结果展示
- 回退失败时，保留原数据状态并返回明确错误信息

---

## 23. 质量评估指标

应持续跟踪：

- 上传识别成功率
- 用户确认通过率
- 识别后二次修改率
- 快照回退率
- 报表生成成功率
- 平均生成时长
- 平均首段返回时长
- 工作计划生成成功率
- 用户查看率
- 用户反馈率
- 缺失字段补录率

---

## 24. MVP 范围

### 24.1 第一阶段

- 用户主动上传资料
- 识别确认页
- 用户专属数据单元
- 日粒度标准经营数据入库
- 至少保留 10 次快照
- 成本分析报表
- 店铺数据报表
- 总结模块
- 内部运营计划
- 广告运营计划
- 数据完整度提示

### 24.2 第二阶段

- 历史对比增强
- 更多图表模板
- 快照差异可视化
- 报表导出
- 计划执行追踪
- 报表质量评分

---

## 25. 与其他模块关系

- 文件上传与附件系统：承接原始资料接入、文件生命周期与预览下载
- AI 数据底座与知识库系统：承接用户专属经营数据单元与长期底料沉淀
- 运营数据精简入库系统：承接标准经营数据模板与日粒度事实层入库
- AI 模型中转系统：承接所有模型调用、成本计量与审计
- 工作流系统：承接报表与运营计划的节点编排
- 月度经营工作计划工作流：作为内部运营计划与广告运营计划的重要约束参考
- 认证与账号系统：校验用户查看、回退、确认权限
- 通知消息系统：在报表或计划完成后推送消息
- 工单系统：用于识别失败、结果异常、回退异常等问题排障

---

## 26. 开发使用说明

涉及以下场景时必须优先阅读本文：

- AI 分析报表页开发
- 用户上传识别确认流程开发
- 用户经营数据底料设计
- 快照与回退功能开发
- 图表协议设计
- 报表与工作计划工作流开发
- Prompt 设计
- 报表与计划存储结构设计

如与历史规划文档冲突，以 `AGENTS.md` 与本文档最新约定为准。
