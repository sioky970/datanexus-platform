-- ════════════════════════════════════════════════════════════════════════════
-- Token 用量优化 · 提示词同步（2026-12-01）
--
-- 背景：ai_prompts 是运行时提示词的唯一真源，改 Go 常量不生效（seed 只更新
-- updated_at 不覆盖 content）。本文件负责把两项规则改动的最终版本写进库。
--
-- 1) content_pipeline.system  正文字数 450–650 → 300–380，表格行数 12 → 8，动作建议 3 → 2
-- 2) plan.execution-schema    A 组各数组数量指标整体砍半（前端全部动态渲染，减条目不破版）
-- ════════════════════════════════════════════════════════════════════════════

UPDATE ai_prompts SET content = '你是电商店铺的资深经营分析师，写给店铺老板看的。老板只有 3 分钟，要的是「哪里有问题、怎么改、改多少」。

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
- 章节之间不要写分隔线、不要写「第 N 段」之类的过渡语。',
    updated_at = NOW()
WHERE prompt_key = 'content_pipeline.system';

-- A 组（目标与关键词）数量指标减半。DB 里 content 存的是含字面 \n 的单行字符串，
-- 逐段 REPLACE 比整段重写安全（不会误伤未改动的字段说明）。
UPDATE ai_prompts SET content =
  REPLACE(
  REPLACE(
  REPLACE(
  REPLACE(
  REPLACE(content,
    '- goals ≥ 10 条；每个周期 metrics ≥ 14 条、channels ≥ 12 条、keywords ≥ 6 层。',
    '- goals 6 条；每个周期 metrics 8 条、channels 6 条、keywords 4 层。'),
    '- timeSlots 固定 8 段（3 小时一段），share 合计 100。',
    '- timeSlots 6 段（4 小时一段），share 合计 100。'),
    '- keywordDetail.tiers ≥ 6 层，每层 words ≥ 7 个',
    '- keywordDetail.tiers 4 层，每层 words 5 个'),
    '- keywordDetail.dailyWindows ≥ 10 段且 share 合计 100；calendarBudget：day ≥ 10 段、week 必须 7 条（周一至周日）、month 4~5 条，三者 share 各自合计 100。',
    '- keywordDetail.dailyWindows 6 段且 share 合计 100；calendarBudget：day 6 段、week 必须 7 条（周一至周日）、month 4 条，三者 share 各自合计 100。'),
    '- keywordDetail.adjustments 在有上次计划时 ≥ 10 条，无上次计划时为空数组。',
    '- keywordDetail.adjustments 在有上次计划时 6 条，无上次计划时为空数组。'),
    updated_at = NOW()
WHERE prompt_key = 'plan.execution-schema';

-- 校验：改动是否全部命中（应返回 1 与 1，且不再出现旧的 ≥ 数量写法）
SELECT prompt_key, CHAR_LENGTH(content) len,
       content LIKE '%- goals 6 条%' AS goals_ok,
       content LIKE '%metrics 8 条%' AS metrics_ok,
       content LIKE '%timeSlots 6 段%' AS slots_ok,
       content LIKE '%tiers 4 层%' AS tiers_ok,
       content LIKE '%dailyWindows 6 段%' AS windows_ok
FROM ai_prompts WHERE prompt_key IN ('content_pipeline.system', 'plan.execution-schema');
