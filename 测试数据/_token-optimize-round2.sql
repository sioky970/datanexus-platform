-- ════════════════════════════════════════════════════════════════════════════
-- Token 用量优化 · 第二轮（2026-12-01）
--
-- 首轮实测（单轮全量 398,382 token：行业 93,835 / 页面 142,909 / 方案 161,638）：
-- 页面与行业已达标，方案几乎没降 —— 因为方案 7 次调用里 A 组（目标与关键词）
-- 单次就吃 10,977 completion，是四个周期之和的两倍。继续压 A 组的数组条目数。
--
-- 用 @c 变量逐条 REPLACE，避免多层嵌套括号写错（上一次就是少一个右括号整条失败）。
-- ════════════════════════════════════════════════════════════════════════════

SET @c = (SELECT content FROM ai_prompts WHERE prompt_key = 'plan.execution-schema');

SET @c = REPLACE(@c,
  '- goals 6 条；每个周期 metrics 8 条、channels 6 条、keywords 4 层。',
  '- goals 4 条；每个周期 metrics 5 条、channels 4 条、keywords 4 层。');

SET @c = REPLACE(@c,
  '- timeSlots 6 段（4 小时一段），share 合计 100。',
  '- timeSlots 5 段（4~5 小时一段），share 合计 100。');

SET @c = REPLACE(@c,
  '- keywordDetail.tiers 4 层，每层 words 5 个',
  '- keywordDetail.tiers 4 层，每层 words 4 个');

SET @c = REPLACE(@c,
  '- keywordDetail.dailyWindows 6 段且 share 合计 100；calendarBudget：day 6 段、week 必须 7 条（周一至周日）、month 4 条，三者 share 各自合计 100。',
  '- keywordDetail.dailyWindows 4 段且 share 合计 100；calendarBudget：day 4 段、week 必须 7 条（周一至周日）、month 4 条，三者 share 各自合计 100。');

SET @c = REPLACE(@c,
  '- keywordDetail.adjustments 在有上次计划时 6 条，无上次计划时为空数组。',
  '- keywordDetail.adjustments 在有上次计划时 4 条，无上次计划时为空数组。');

SET @c = REPLACE(@c,
  '每个 metrics 条目必须写全 baseline / numericBaseline / target / numericTarget / unit / delta；',
  '每个 metrics 条目必须写全 baseline / numericBaseline / target / numericTarget / unit / delta；metrics 只保留决策最相关的 5 个指标（成交金额 / 访客数 / 转化率 / 客单价 / 关键词 ROI）；');

SET @c = REPLACE(@c,
  '任何数组不得为空数组（除 adjustments 无上次计划）。',
  '任何数组不得为空数组（除 adjustments 无上次计划）。条目数按下限给全即可，不得为凑数填充同义重复条目。');

UPDATE ai_prompts SET content = @c, updated_at = NOW()
WHERE prompt_key = 'plan.execution-schema';

SELECT prompt_key, CHAR_LENGTH(content) len,
       content LIKE '%- goals 4 条%' AS goals_ok,
       content LIKE '%metrics 5 条%' AS metrics_ok,
       content LIKE '%timeSlots 5 段%' AS slots_ok,
       content LIKE '%words 4 个%' AS words_ok,
       content LIKE '%dailyWindows 4 段%' AS windows_ok,
       content LIKE '%adjustments 在有上次计划时 4 条%' AS adj_ok,
       content LIKE '%决策最相关的 5 个指标%' AS note_ok
FROM ai_prompts WHERE prompt_key = 'plan.execution-schema';
