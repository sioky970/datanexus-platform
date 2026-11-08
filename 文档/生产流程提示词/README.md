# 生产流程提示词 · 导出索引

> 导出时间：2026-11-08 08:46:03 UTC（北京时间 16:46）｜ 来源：生产服务器 43.161.240.172 的 MySQL 库（经 `/opt/datanexus/env/platform-go.env` 连接，凭据不入库）
> 提示词正文已按分类拆分为独立文件，可直接阅读 / diff。

## 数据库提示词（ai_prompts）

| 分类 | 条数 | 文件 |
|---|---|---|
| `ai_processing` | 4 | [01-数据库提示词/ai_processing.md](01-数据库提示词/ai_processing.md) |
| `cost_analysis` | 3 | [01-数据库提示词/cost_analysis.md](01-数据库提示词/cost_analysis.md) |
| `data_ingestion` | 1 | [01-数据库提示词/data_ingestion.md](01-数据库提示词/data_ingestion.md) |
| `industry` | 10 | [01-数据库提示词/industry.md](01-数据库提示词/industry.md) |
| `jd_traffic` | 2 | [01-数据库提示词/jd_traffic.md](01-数据库提示词/jd_traffic.md) |
| `market_index` | 6 | [01-数据库提示词/market_index.md](01-数据库提示词/market_index.md) |
| `page_layout` | 1 | [01-数据库提示词/page_layout.md](01-数据库提示词/page_layout.md) |
| `product_copy` | 6 | [01-数据库提示词/product_copy.md](01-数据库提示词/product_copy.md) |
| `report` | 114 | [01-数据库提示词/report.md](01-数据库提示词/report.md) |
| `workflow` | 18 | [01-数据库提示词/workflow.md](01-数据库提示词/workflow.md) |
| **合计** | **165** | |

## 其他来源

- [02-采集流程总结提示词.md](02-采集流程总结提示词.md) — `flow_summaries.prompt_text`，8 条
- [03-工作流节点模板.md](03-工作流节点模板.md) — `workflow_node_templates`，32 条
- [04-工作流清单.md](04-工作流清单.md) — `workflows`，9 条
- [05-通知消息模板.md](05-通知消息模板.md) — `notification_templates`，5 条
- [06-代码内提示词索引.md](06-代码内提示词索引.md) — Go 源码中的提示词常量索引（正文见 `运营后台/Go平台后端/`）

## 运行机制提示

- 后端启动时 `initPromptStore()` 会把代码内 `promptDefaults`（`ai_prompts.go`）**幂等**写入 `ai_prompts`，仅插入缺失 key，不覆盖人工修改。
- 运行期 `getPrompt(key)` 每次直读 DB（`is_active=1` 且非空），DB 缺失才回退代码常量。因此 **DB 内容才是线上真实生效值**，本目录导出的是 DB 现状。
- 模板型提示词使用 `%s/%d` 占位符，由 `getPromptf(key, args...)` 格式化后下发。

## 口径与差异说明

- 生产库 `ai_prompts` 共 **165** 条；代码 `promptDefaults` 种子 **157** 条，无「代码有、库中无」的 key。
- 以下 **8 条仅存在于数据库**（代码种子未登记，删除库记录后不会自动重建，改动前请留意）：
  `jd_traffic.system-keywords`、`jd_traffic.user-keywords`、`report.daily-operation-plan`、`report.fact-digest`、`report.monthly-operation-plan`、`report.plan-adjustment`、`report.plan-feedback-retrospective`、`report.weekly-operation-plan`。
- `flow_summaries` 的 8 条记录含 1 条历史测试数据（URL 为 `example.com/jd-flow-editor-e2e-test`），已如实导出。
- 本目录为**只读快照**，回滚提示词时按 `prompt_key` 直接 `UPDATE ai_prompts SET content=...` 即可生效（无需重启）。
