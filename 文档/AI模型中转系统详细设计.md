# 数联千机 · AI模型中转系统详细设计

> 本文档定义平台统一的 AI 模型中转系统，覆盖客户端统一接入、服务端代理调用、Token 消耗监控、成本核算、配额控制、审计追踪与模型治理。后续涉及 AI 请求入口、模型调用、费用统计、用量管理、限流与安全控制时，均以本文档为准。

---

## 1. 设计目标

- 所有用户侧 AI 请求必须先到达平台服务器，再由服务器统一中转到外部模型服务。
- 统一监控用户、商户、店铺、客户端维度的 Token 消耗与成本。
- 支持按模型、业务模块、工作流节点核算用量与费用。
- 支持流量治理、配额控制、限流熔断、审计追踪和后续模型切换。
- 为工作流系统提供稳定的模型执行基础设施。

---

## 2. 适用范围

统一纳入 AI 模型中转系统的客户端：

- iOS
- Android
- 小程序
- Windows 客户端
- H5 / Web
- 运营管理后台内部 AI 工具

统一纳入中转的业务调用：

- AI 分析报告
- 聊天 / 问答
- 智能总结
- 文档解析
- 工作流中的模型节点
- 工单辅助总结
- 运营后台 AI 辅助工具
- 服务端文件加工 / 多阶段加工任务

禁止以下模式：

- 客户端直接调用外部模型 API
- 将第三方模型密钥下发到客户端
- 绕过平台计量体系直接请求模型

---

## 3. 核心业务价值

- 统一控制用户 AI 成本，便于运营管理部门做套餐、额度、费用与利润管理。
- 为商户提供可审计的 AI 用量数据，支持月度汇总与异常告警。
- 支持不同业务模块共用同一套模型基础设施，避免重复接入。
- 为 Agent 技术部设计的工作流提供统一执行引擎与模型调用节点。

---

## 4. 总体架构

```text
客户端（iOS / Android / 小程序 / Windows / H5）
    -> 平台业务 API
    -> AI模型中转系统
    -> 模型适配层
    -> 外部模型服务
    -> 返回平台
    -> 平台记录用量 / 成本 / 日志 / 审计
    -> 回传客户端
```

---

## 5. 设计原则

- 所有 AI 请求都必须经过服务端鉴权。
- 所有 AI 请求都必须产生调用记录。
- 所有 AI 响应都必须可关联到业务对象。
- 所有 Token 消耗都必须可回溯到：
  - 用户
  - 商户
  - 店铺
  - 业务模块
  - 工作流
  - 具体节点
- 所有模型路由都由服务端控制，客户端不感知供应商细节。

---

## 6. 统一请求模型

### 6.1 统一请求字段

- `request_id`
- `client_type`
- `user_id`
- `merchant_id`
- `shop_id`
- `biz_module`
- `biz_id`
- `workflow_id`
- `workflow_run_id`
- `node_id`
- `model_preset`
- `input_payload`
- `stream`

### 6.2 统一响应字段

- `request_id`
- `status`
- `output_payload`
- `model_name`
- `prompt_tokens`
- `completion_tokens`
- `total_tokens`
- `estimated_cost`
- `latency_ms`

### 6.3 服务端加工任务模式

- 客户端可以只提交：
  - 请求说明
  - 文本内容
  - 文件引用或直接上传的文件
- 平台服务器负责：
  - 读取对象存储中的文件
  - 提取可解析文本内容
  - 组织多阶段 Prompt
  - 分阶段调用大模型
  - 对中间结果进行二次或 N 次加工
  - 仅把最终结果回传客户端
- 客户端不负责拼接最终 Prompt，也不负责直接调用多轮模型。

---

## 7. 客户端接入策略

### 7.1 客户端职责

- 发起业务请求
- 展示流式结果
- 透传当前业务上下文
- 不直接感知真实模型密钥
- 使用已登录后的平台 `Access Token / Session Token` 调用平台 AI 接口
- 不持有任何第三方模型供应商密钥

### 7.2 服务端职责

- 鉴权
- 参数校验
- 模型路由
- 内容预处理
- 调用外部模型
- 统计 Token 与成本
- 记录审计日志
- 返回统一结果
- 独占保存第三方模型密钥，并禁止将其下发到客户端或前端页面

### 7.3 鉴权凭证策略

- 默认不为客户端单独签发“第三方模型调用密钥”。
- 客户端调用 `POST /api/ai/execute`、`POST /api/ai/stream` 时，直接使用登录后获得的平台 `token` 作为鉴权凭证。
- 平台服务端基于登录态识别：
  - `user_id`
  - `merchant_id`
  - `shop_id`
  - `role_code`
  - 套餐 / 配额 / 权限范围
- 只有在后续需要独立的 AI 长连接会话时，才允许额外签发平台内部短期票据；该票据也只能用于访问平台 AI 网关，不能等价于第三方模型密钥。

---

## 8. 业务模块分类

建议至少区分以下 `biz_module`：

- `ai_report`
- `chat`
- `workflow`
- `ticket_assistant`
- `ops_assistant`
- `document_analysis`

用途：

- 成本拆分
- 用量统计
- 权限控制
- 配额控制

---

## 9. 模型治理体系

### 9.1 模型配置层

- 模型供应商
- 模型名称
- 单价配置
- 最大上下文
- 是否支持流式
- 是否支持函数调用
- 是否支持结构化输出
- 是否启用

当前工程建议的供应商配置方式：

- 每条模型配置记录携带 `provider_code + model_name`
- 服务端按 `provider_code` 读取对应环境变量
- 推荐环境变量命名：
  - `AI_PROVIDER_<PROVIDER_CODE>_BASE_URL`
  - `AI_PROVIDER_<PROVIDER_CODE>_API_KEY`
  - `AI_PROVIDER_<PROVIDER_CODE>_TIMEOUT_MS`
- 示例：
  - `AI_PROVIDER_DEEPSEEK_API_KEY`
  - `AI_PROVIDER_OPENAI_API_KEY`
  - `AI_PROVIDER_SILICONFLOW_API_KEY`
  - `AI_PROVIDER_OPENROUTER_API_KEY`

### 9.2 模型预设层

用于按业务配置不同调用策略，例如：

- `report_standard`
- `workflow_reasoning`
- `chat_fast`
- `summary_low_cost`

每个预设可定义：

- 默认模型
- 温度
- 最大 token
- 超时
- 重试次数
- 是否允许回退模型

### 9.3 路由策略

- 按业务模块路由
- 按套餐等级路由
- 按是否高优先级任务路由
- 按成本策略路由
- 按模型健康状态路由
- 按默认模型失败后切换到 `fallback_model_name`

---

## 10. Token 计量与成本核算

### 10.1 计量维度

- 用户维度
- 商户维度
- 店铺维度
- 客户端维度
- 模型维度
- 业务模块维度
- 工作流维度
- 节点维度

### 10.2 成本字段

- `prompt_tokens`
- `completion_tokens`
- `total_tokens`
- `input_unit_price`
- `output_unit_price`
- `estimated_cost`
- `settlement_cost`

### 10.3 汇总用途

- 用户侧套餐额度展示
- 商户月度 AI 成本分析
- 运营部门利润分析
- 异常消耗预警
- 特定行业工作流成本比较

---

## 11. 配额与限流

### 11.1 配额控制

可按以下维度配置：

- 每用户日额度
- 每商户月额度
- 每工作流单次最大调用次数
- 每节点最大 token 限额
- 高成本模型使用白名单

### 11.4 权限控制

- AI 能力默认受 `RBAC + 数据范围 + 预设访问规则` 三层控制。
- 至少需要支持以下控制维度：
  - 商家角色是否允许调用 AI
  - 商家角色允许使用哪些 `model_preset`
  - 指定商户是否允许使用高成本预设
  - 指定用户是否允许额外开放某个预设
- 推荐单独维护 `ai_preset_access_rules` 一类规则表，由服务端在执行前统一判定。

### 11.2 限流控制

- 每用户每分钟请求数
- 每商户并发请求数
- 每客户端并发流式连接数
- 每模型实例并发上限

### 11.3 超限处理

- 拒绝请求
- 自动降级低成本模型
- 进入排队
- 通知商户管理员

---

## 12. 审计与可观测性

### 12.1 必须记录

- 请求时间
- 调用人
- 商户 / 店铺
- 业务模块
- 工作流与节点
- 模型名称
- Token 用量
- 成本
- 响应耗时
- 成功 / 失败状态
- 错误信息

### 12.2 监控指标

- 每分钟请求量
- 平均响应时长
- 模型失败率
- 每模型成本趋势
- 高消耗商户排行
- 高消耗工作流排行

---

## 13. 数据模型设计

### 13.1 `ai_requests`

- `id`
- `request_id`
- `client_type`
- `user_id`
- `merchant_id`
- `shop_id`
- `biz_module`
- `biz_id`
- `workflow_id`
- `workflow_run_id`
- `node_id`
- `model_preset`
- `model_name`
- `status`
- `stream`
- `started_at`
- `finished_at`
- `latency_ms`
- `error_message`
- `created_at`

### 13.2 `ai_request_usage`

- `id`
- `request_id`
- `prompt_tokens`
- `completion_tokens`
- `total_tokens`
- `input_unit_price`
- `output_unit_price`
- `estimated_cost`
- `settlement_cost`
- `created_at`

### 13.3 `ai_model_configs`

- `id`
- `provider_code`
- `model_name`
- `display_name`
- `input_unit_price`
- `output_unit_price`
- `max_context_tokens`
- `supports_stream`
- `supports_tools`
- `is_active`
- `created_at`
- `updated_at`

### 13.4 `ai_model_presets`

- `id`
- `preset_code`
- `preset_name`
- `default_model_name`
- `temperature`
- `max_tokens`
- `timeout_ms`
- `retry_limit`
- `fallback_model_name`
- `is_active`
- `created_at`
- `updated_at`

### 13.5 `ai_usage_daily_stats`

- `id`
- `stat_date`
- `merchant_id`
- `shop_id`
- `user_id`
- `biz_module`
- `model_name`
- `request_count`
- `total_tokens`
- `total_cost`
- `created_at`

### 13.6 `ai_quota_rules`

- `id`
- `scope_type`
- `scope_id`
- `biz_module`
- `daily_request_limit`
- `daily_token_limit`
- `monthly_cost_limit`
- `is_active`
- `created_at`

### 13.7 `ai_preset_access_rules`

- `id`
- `subject_type`
- `subject_code`
- `preset_code`
- `effect`
- `created_at`

说明：

- `subject_type` 可取：
  - `merchant_role`
  - `merchant`
  - `merchant_user`
  - `admin_role`
- `effect` 可取：
  - `allow`
  - `deny`

---

## 14. 接口设计

### 14.1 统一中转入口

- `POST /api/ai/execute`
- `POST /api/ai/stream`

### 14.2 查询接口

- `GET /api/ai/requests/:requestId`
- `GET /api/ai/usage/me`
- `GET /api/ai/usage/merchant`

### 14.3 管理后台

- `GET /api/admin/ai/requests`
- `GET /api/admin/ai/usage/statistics`
- `GET /api/admin/ai/models`
- `POST /api/admin/ai/models`
- `PATCH /api/admin/ai/models/:id`
- `GET /api/admin/ai/presets`
- `POST /api/admin/ai/presets`
- `PATCH /api/admin/ai/presets/:id`
- `GET /api/admin/ai/quotas`
- `POST /api/admin/ai/quotas`
- `GET /api/admin/ai/preset-access`
- `POST /api/admin/ai/preset-access`

---

## 15. 与工作流系统的关系

- 工作流系统的模型节点必须通过 AI 模型中转系统执行。
- 工作流执行时每个节点都应记录独立请求与用量。
- 工作流成本统计应基于中转系统记录进行汇总。
- Agent 技术部设计的工作流模型策略应通过模型预设统一管理，而不是在节点中硬编码密钥与供应商。

---

## 16. 与运营管理后台的关系

运营后台需要具备以下能力：

- 查看用户 / 商户 AI 用量
- 查看模型成本与利润估算
- 查看高消耗账号与高风险调用
- 配置模型与预设
- 配置配额与限流
- 审查工作流调用成本

新增后台角色：

- `agent_engineering`
  - Agent 技术部角色
  - 可查看工作流模型调用细节
  - 可配置模型预设
  - 可评估工作流节点成本
  - 可审查特定行业专属工作流的模型策略

---

## 17. 安全要求

- 模型密钥仅保存在服务端。
- 敏感提示词与内部策略不下发客户端。
- 中转日志支持脱敏。
- 高成本模型调用必须支持白名单或专属权限。
- 对异常高消耗行为进行预警与自动限流。
- 客户端登录后仅持有平台登录 `token`，不得持有第三方模型供应商密钥。

---

## 18. MVP 范围

第一阶段：

- 统一 AI 中转入口
- 统一 Token 计量
- 商户 / 用户 / 模块维度成本统计
- 基础模型配置与预设
- 配额与限流基础能力
- 工作流节点接入中转

第二阶段：

- 模型回退与多模型路由
- 成本预警
- 预算控制
- 模型健康度面板
- 行业工作流成本分析

---

## 19. 开发使用说明

涉及以下场景时必须优先阅读本文：

- 客户端 AI 请求接入
- 服务端模型调用代理
- Token 计量与成本核算
- 配额 / 限流 / 预算控制
- 工作流模型节点设计
- 管理后台 AI 用量管理

如与历史规划文档冲突，以 `AGENTS.md` 与本文档最新约定为准。
