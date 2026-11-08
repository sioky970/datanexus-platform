# Go 平台后端

当前目录提供管理后台首批联调所需的 Go 后端后端服务，当前已完成首批 MySQL 持久化接入，包含以下接口：

- `POST /api/user/login`
- `POST /api/user/logout`
- `POST /api/user/info`
- `POST /api/user/menu`
- `POST /api/admin/auth/login`
- `POST /api/admin/auth/logout`
- `POST /api/admin/auth/refresh`
- `GET /api/admin/auth/menu`
- `PATCH /api/admin/auth/profile`
- `POST /api/admin/auth/change-password`
- `GET /api/admin/auth/sessions`
- `POST /api/admin/auth/sessions/:sessionId/revoke`
- `GET /api/admin/auth/me`
- `GET /api/admin/auth/permissions`
- `GET /api/admin/audit-logs`
- `GET /api/admin/users`
- `POST /api/admin/users`
- `PATCH /api/admin/users/:id`
- `GET /api/admin/merchants`
- `GET /api/admin/merchants` 支持按 `status`、`keyword`、`shopId` 筛选
- `GET /api/admin/dashboard/overview` 支持按 `shopId` 获取店铺作用域的后台总览
- `GET /api/admin/merchants/:id`
- `PATCH /api/admin/merchants/:id`
- `GET /api/admin/shops`
- `GET /api/admin/shops/:id`
- `PATCH /api/admin/shops/:id`
- `GET /api/admin/dashboard/overview`
- `GET /api/admin/files`
- `POST /api/admin/files/status`

后台文件中心补充：
- `GET /api/admin/files` 支持按 `status`、`merchantId`、`shopId`、`bizModule`、`keyword` 过滤
- `GET /api/admin/tickets`
- `GET /api/admin/tickets/:id`
- `GET /api/admin/tickets/statistics`
- `GET /api/admin/tickets/sla`
- `POST /api/admin/tickets/:id/accept`
- `POST /api/admin/tickets/:id/assign`
- `POST /api/admin/tickets/:id/reply`
- `POST /api/admin/tickets/:id/status`
- `POST /api/admin/tickets/:id/close`
- `POST /api/admin/tickets/:id/internal-note`
- `GET /api/admin/workflows`
- `GET /api/admin/workflows/:id`
- `GET /api/admin/workflows/:id/versions`
- `GET /api/admin/workflows` 的指标卡和治理区块已改为基于工作流、版本和近 7 天运行记录的真实聚合，不再返回固定演示数据
- `POST /api/admin/workflows/:id/versions`
- `POST /api/admin/workflows/versions/:id/review`
- `POST /api/admin/workflows/versions/:id/test`
- `POST /api/admin/workflows/versions/:id/publish`
- `POST /api/admin/workflows/versions/:id/rollback`
- `POST /api/auth/login`
- `POST /api/auth/logout`
- `POST /api/auth/refresh`
- `GET /api/auth/me`
- `GET /api/auth/permissions`
- `POST /api/auth/forgot-password`
- `POST /api/auth/reset-password`
- `GET /api/shops`
- `POST /api/shops`
- `PATCH /api/shops/:id`
- `GET /api/plans/current`
- `GET /api/ai-quota/me`
- `GET /api/ai-quota/me` 支持按 `shopId` 查询店铺级额度规则与额度账户
- `GET /api/ai-billing/summary`
- `GET /api/ai-billing/details`
- `GET /api/ai-billing/summary` 支持按 `shopId` 筛选
- `GET /api/ai-billing/details` 支持按 `shopId`、`bizModule`、`modelName` 筛选
- `POST /api/ai/execute`
- `POST /api/ai/process`
- `POST /api/ai/process/upload`
- `POST /api/analysis/report`
- `POST /api/analysis/report/upload`
- `POST /api/analysis/ad`
- `POST /api/analysis/ad/upload`
- `GET /api/analysis/entries`
- `POST /api/analysis/entries/:entryCode/execute`
- `POST /api/analysis/entries/:entryCode/upload`
- `POST /api/workflows/execute`
- `GET /api/workflows/runs/:id`
- `GET /api/workflows/runs/:id/nodes`
- `GET /api/data-ingestion/jobs`
- `GET /api/data-ingestion/jobs` 支持按 `shopId`、`status`、`sourceType` 筛选
- `POST /api/data-ingestion/jobs`
- `GET /api/data-ingestion/jobs/:id`
- `POST /api/data-ingestion/jobs/:id/upload`
- `POST /api/data-ingestion/jobs/:id/parse`
- `POST /api/data-ingestion/jobs/:id/curate`
- `GET /api/data-ingestion/jobs/:id/issues`
- `GET /api/data-ingestion/facts`
- `GET /api/data-ingestion/facts` 支持按 `shopId`、`jobId`、`factType` 筛选
- `GET /api/ai/requests/:requestId`
- `GET /api/ai/usage/me`
- `GET /api/ai/usage/merchant`
- `GET /api/ai/usage/me`、`GET /api/ai/usage/merchant` 支持按 `shopId` 筛选
- `POST /api/files/upload`
- `GET /api/files/:id`
- `GET /api/files/:id/preview`
- `GET /api/files/:id/download`
- `POST /api/files/:id/bind`

文件上传/绑定补充：
- `POST /api/files/upload` 支持附带 `shopId` 表单字段
- `POST /api/files/:id/bind` 支持附带 `shopId` JSON 字段
- `GET /api/tickets`
- `POST /api/tickets`
- `GET /api/tickets/:id`
- `POST /api/tickets/:id/draft`
- `POST /api/tickets/:id/messages`
- `POST /api/tickets/:id/confirm`
- `POST /api/tickets/:id/reopen`
- `POST /api/tickets/:id/urge`

工单补充：
- `POST /api/tickets` 支持附带 `shopId`
- `GET /api/tickets` 支持按 `shopId` 筛选
- `GET /api/admin/tickets` 支持按 `shopId` 筛选
- `GET /api/admin/tickets/statistics` 支持按 `shopId` 筛选
- `GET /api/admin/tickets/sla` 支持按 `shopId` 筛选
- `GET /api/admin/tickets` 的指标、风险和备注区块已改为基于当前筛选条件的真实聚合，不再返回固定演示数据
- `GET /api/admin/files/:id`
- `GET /api/admin/files/:id/logs`
- `GET /api/admin/files/:id/lifecycle-logs`
- `GET /api/admin/files/:id/preview`
- `GET /api/admin/files/:id/download`
- `POST /api/admin/files/:id/status`
- `GET /api/admin/ai/requests`
- `GET /api/admin/ai/requests` 支持按 `keyword`、`status`、`bizModule`、`shopId` 筛选
- `GET /api/admin/ai/usage/statistics`
- `GET /api/admin/ai/usage/statistics` 支持按 `shopId` 筛选
- `GET /api/admin/ai/providers/runtime`
- `GET /api/admin/ai/risk-policy`
- `GET /api/admin/ai/risk-policy/history`
- `POST /api/admin/ai/risk-policy`
- `GET /api/admin/ai/models`
- `POST /api/admin/ai/models`
- `PATCH /api/admin/ai/models/:id`
- `GET /api/admin/ai/presets`
- `POST /api/admin/ai/presets`
- `PATCH /api/admin/ai/presets/:id`
- `GET /api/admin/ai/quotas`
- `POST /api/admin/ai/quotas`
- `POST /api/admin/ai-quotas/adjust`
- `GET /api/admin/ai/preset-access`
- `POST /api/admin/ai/preset-access`
- `GET /api/admin/plans`
- `POST /api/admin/plans`
- `PATCH /api/admin/plans/:id`
- `GET /api/admin/merchant-plans`
- `POST /api/admin/merchant-plans`
- `GET /api/admin/ai-billing/statistics`
- `GET /api/admin/ai-billing/statistics` 支持按 `shopId` 筛选
- `GET /api/admin/ai-budgets`
- `GET /api/admin/ai-budgets` 支持附带 `shopId`，会按店铺预算规则快捷过滤
- `POST /api/admin/ai-budgets`
- `PATCH /api/admin/ai-budgets/:id`
- `GET /api/admin/ai-budget-alerts`
- `GET /api/admin/ai-budget-alerts` 支持附带 `shopId`，会按店铺预算告警快捷过滤
- `GET /api/admin/workflows/runs`
- `GET /api/admin/workflows/runs` 支持按 `status`、`workflowId`、`shopId` 筛选
- `GET /api/admin/workflows/runs/:id`
- `GET /api/admin/data-ingestion/jobs`
- `GET /api/admin/data-ingestion/jobs` 支持按 `merchantId`、`shopId`、`status`、`sourceType` 筛选
- `GET /api/admin/data-field-mappings`
- `POST /api/admin/data-field-mappings`
- `PATCH /api/admin/data-field-mappings/:id`
- `GET /api/admin/analysis/entries`
- `POST /api/admin/analysis/entries`
- `GET /api/admin/analysis/entries/:id`
- `PATCH /api/admin/analysis/entries/:id`
- `POST /api/admin/analysis/entries/:id/status`
- `POST /api/admin/analysis/entries/:id/delete`
- `GET /api/admin/analysis/entry-options/workflows`
- `GET /api/admin/analysis/entry-options/workflows/:workflowId/versions`
- `GET /health`

## 语言环境

- 推荐 Go 版本：`1.25+`
- 当前 `go.mod` 基线：`go 1.25.0`
- Windows 本机如刚通过安装器安装 Go，但当前终端还未刷新 `PATH`，请优先使用仓库脚本而不是直接敲 `go`

### Windows 本机

```powershell
cd e:\项目\DataNexus\运营后台\Go平台后端
powershell -ExecutionPolicy Bypass -File .\scripts\go-local.ps1 version
powershell -ExecutionPolicy Bypass -File .\scripts\go-local.ps1 env
powershell -ExecutionPolicy Bypass -File .\scripts\go-local.ps1 gopls
powershell -ExecutionPolicy Bypass -File .\scripts\go-local.ps1 build
```

`go-local.ps1` 会优先从当前 `PATH` 查找 `go`，若未刷新则回退到 `C:\Program Files\Go\bin\go.exe`，同时补齐当前会话的 `GOPATH` 与 `GOBIN` 路径。

### 服务器

- 当前服务工作目录：`/www/wwwroot/datanexus-platform-go/src`
- 当前 systemd 服务：`datanexus-platform-go`
- 当前服务二进制：`/www/wwwroot/datanexus-platform-go/bin/datanexus-platform-backend`
- 当前 MinIO 服务：`minio-datanexus`
- 当前 MinIO 数据盘挂载点：`/data`
- 当前 MinIO 主存储目录：`/data/minio`

如需同步代码并完成编译部署：

```powershell
cd e:\项目\DataNexus\运营后台\Go平台后端
powershell -ExecutionPolicy Bypass -File .\scripts\deploy-server.ps1
```

该脚本会自动：

- `scp` 同步核心源码到服务器
- 在服务器执行 `go build`
- 重启 `datanexus-platform-go`
- 校验 `http://127.0.0.1:8080/health`

## 本地运行

```powershell
cd e:\项目\DataNexus\运营后台\Go平台后端
powershell -ExecutionPolicy Bypass -File .\scripts\go-local.ps1 run
```

默认监听 `:8080`，也可以通过环境变量 `PORT` 覆盖。

## 认证说明

- 管理后台保留兼容接口 `POST /api/user/login`、`POST /api/user/logout`、`POST /api/user/info`，同时新增标准化后台认证接口 `/api/admin/auth/*`
- 商家侧已提供 `POST /api/auth/login`、`POST /api/auth/logout`、`POST /api/auth/refresh`、`GET /api/auth/me`、`GET /api/auth/permissions`
- 登录响应现统一返回 `token`、`refreshToken`、`tokenType`、`expiresAt`、`refreshExpiresAt`、用户基础资料与权限列表
- Access Token 当前默认有效期为 `2` 小时
- Refresh Token 当前默认有效期为 `15` 天
- 密码校验已切换为 `bcrypt`；历史明文种子账号会在首次成功登录后自动升级为哈希存储
- 商家侧已提供 `forgot-password / reset-password` 基础能力；MVP 阶段直接返回重置 token，后续再接入短信、邮件或通知系统
- 商家侧已补齐店铺绑定基础接口：`GET /api/shops`、`POST /api/shops`、`PATCH /api/shops/:id`
- 店铺绑定默认按当前生效套餐中的 `maxShopCount` 做数量校验；若商户尚未配置套餐，则默认允许绑定 `1` 个店铺
- `GET /api/shops` 会同时返回店铺列表、当前套餐信息和绑定数量摘要，便于商家端直接渲染店铺管理页
- 当前 AI 执行、工作流执行、固定分析入口、动态业务入口与运营数据入库等带 `shopId` 的商家请求，都会先校验该店铺是否属于当前商户且处于 `active + bound` 状态
- 管理后台已提供“我的会话”能力：`GET /api/admin/auth/sessions` 查看当前账号全部会话，`POST /api/admin/auth/sessions/:sessionId/revoke` 可主动吊销指定会话
- 管理后台已提供“管理员自助资料/改密”能力：`PATCH /api/admin/auth/profile`、`POST /api/admin/auth/change-password`
- 管理后台已提供菜单/路由权限返回：兼容 `POST /api/user/menu`，同时新增 `GET /api/admin/auth/menu`
- 管理后台已提供管理员账号管理：`GET /api/admin/users`、`POST /api/admin/users`、`PATCH /api/admin/users/:id`
- 管理后台已提供审计日志查询：`GET /api/admin/audit-logs`
- 当前后台管理员角色固定为 `super_admin`、`ai_engineer`、`finance`；其中管理员账号新增与编辑仅允许具备 `user.manage` 的角色操作
- 当前后台核心接口已挂上角色权限：
- `dashboard.view`：后台总览
- `merchant.view / merchant.manage`：商户主体、店铺列表与店铺状态治理
- `ai.view / ai.manage / quota.view / quota.manage`：AI 请求、模型、预设、额度规则、额度调整与统计
- `billing.view / billing.manage`：套餐、商户套餐、AI 账本统计与预算治理
- `file.view / file.manage`：后台文件列表、详情、状态变更
- `ticket.view / ticket.manage`：工单查看与处理
- `workflow.view / workflow.manage`：工作流、运行记录、业务入口与绑定治理
- `analysis.view / analysis.manage`：数据入库任务与字段映射治理
- `audit.view`：后台审计日志查看
- 当前已写入后台审计日志的关键动作包括：管理员登录、登出、个人资料修改、个人密码修改、会话吊销、管理员账号创建、管理员账号更新、AI 模型创建/修改、AI 预设创建/修改、AI 配额规则创建、AI 预设访问规则创建、套餐创建/修改、商户套餐开通、预算规则创建/修改、额度账户调整
- 当前后台已补齐商户主体与店铺基础可见能力：`GET /api/admin/merchants`、`GET /api/admin/merchants/:id`、`GET /api/admin/shops`
- 后台 `GET /api/admin/merchants` 已支持附带 `shopId` 反查所属商户，便于从店铺上下文快速定位商户主体
- 后台 `GET /api/admin/dashboard/overview` 已改为真实聚合接口：指标卡、待办、风险和趋势会基于商户/店铺、工单、AI 请求、预算告警、数据入库与工作流运行实时汇总，并支持按 `shopId` 作用域查看
- 后台 `GET /api/admin/workflows` 已改为真实聚合首屏：工作流总数、待发布版本、测试中版本和失败告警会基于当前筛选条件实时汇总
- 后台 `GET /api/admin/workflows` 的列表行 `version / runtime / status` 已切到真实运行态来源：版本优先取测试中/待发布/已发布版本，最近运行时间来自 `workflow_runs`，状态由版本阶段与近 7 天失败率联合推导
- 后台 `GET /api/admin/workflows/:id` 的顶部 `version / runtime / status` 摘要也已切到同一套真实口径，保证详情页与列表页展示一致
- 当前后台已支持 `PATCH /api/admin/merchants/:id` 更新商户名称、状态与联系人信息，并同步商家账号里的 `merchant_name`
- 当前后台已支持 `PATCH /api/admin/shops/:id` 修改店铺名称、类型、启停状态与绑定状态，并写入后台审计日志
- 当前已补齐计费与额度 MVP：
- 商家侧可查询当前套餐、额度规则/额度账户、AI 账单汇总与明细
- 商家侧 `GET /api/ai-quota/me` 已支持按 `shopId` 返回店铺级 `quotaRules` / `shopAccounts`，便于按店铺复核额度消耗
- 管理后台可管理套餐定义、商户套餐绑定、预算规则，并查看 AI 账本统计
- 后台 `GET /api/admin/ai-billing/statistics` 已支持按 `shopId` 聚合汇总、模型维度、业务维度和最近账本记录，便于按店铺核对 AI 成本
- AI 请求成功后会自动写入 `ai_billing_ledger`，用于财务侧对账、成本汇总和后续预算预警
- AI 请求成功后会按命中的 `ai_quota_rules` 自动初始化并扣减 `ai_quota_accounts`，同时写入 `ai_quota_transactions`
- AI 请求成功后的额度扣减已支持 `shop` 作用域规则，店铺级额度账户会随店铺请求自动初始化并累计
- 预算规则会按当前累计成本与 `warnThresholds` 自动判断阈值，命中后写入 `ai_budget_alerts`
- 财务侧可通过 `GET /api/admin/ai-budget-alerts` 查询预算告警，商家侧可通过 `GET /api/ai-quota/me`、`GET /api/ai-billing/summary` 复核额度与成本变化
- 商家当前采用包月收费，Token 成本由平台承担；商家 Token 使用量需要记录，但不会因为消耗过多而直接中断 AI 请求
- Token 超阈值后的处理以平台侧风控为主，例如切换更低成本模型、增加排队/延迟；这类风控不再等价于“商家额度用尽”
- 后台 `GET /api/admin/ai/usage/statistics` 已扩展为平台 AI 中控台统计：返回今日/月度请求量、Token、成本、按业务/Provider/模型聚合，以及当前平台风控决策快照
- 商家侧 `GET /api/ai/usage/me`、`GET /api/ai/usage/merchant` 已支持按 `shopId` 汇总店铺维度的 AI 用量与日统计明细
- 后台 `GET /api/admin/ai/providers/runtime` 可查看真实 Provider 运行时就绪状态、Base URL、超时、Key 是否已配置，以及可选的余额环境变量快照
- 后台 `GET /api/admin/ai/risk-policy` / `POST /api/admin/ai/risk-policy` 可查看和更新平台风控策略；运行时优先读取数据库中的策略，未配置时再回落到环境变量
- 后台 `GET /api/admin/ai/risk-policy` 已补充页面首屏聚合数据：当前策略、可选低成本模型、当前风险决策、使用快照、运行时摘要、历史预览和筛选选项
- 后台 `GET /api/admin/ai/risk-policy/history` 可查看平台风控策略变更历史，底层复用后台审计日志，保留操作者、时间和变更明细
- 后台 `GET /api/admin/ai/risk-policy/history` 已支持 `page`、`pageSize`、`actorUserId`、`actorKeyword`、`targetId`、`startAt`、`endAt`，并返回 `pagination`
- 风控历史记录已返回结构化 `changes` 数组，前端可直接展示字段标签、旧值、新值，无需再解析审计明细 JSON

## 环境变量

启动前需要提供以下 MySQL 环境变量：

```bash
PORT=8080
MYSQL_HOST=127.0.0.1
MYSQL_PORT=3306
MYSQL_DATABASE=datanexus_platform
MYSQL_USER=datanexus_app
MYSQL_PASSWORD=your-password
```

对象存储启用时，再补充：

```bash
MINIO_ENDPOINT=127.0.0.1:9000
MINIO_ACCESS_KEY=your-access-key
MINIO_SECRET_KEY=your-secret-key
MINIO_BUCKET=datanexus-files
MINIO_USE_SSL=false
```

AI 中转启用时，再补充：

```bash
AI_RELAY_BASE_URL=https://api.deepseek.com/v1
AI_RELAY_API_KEY=your-ai-relay-key
AI_RELAY_TIMEOUT_MS=60000

AI_PROVIDER_DEEPSEEK_BASE_URL=https://api.deepseek.com/v1
AI_PROVIDER_DEEPSEEK_API_KEY=your-deepseek-key
AI_PROVIDER_DEEPSEEK_TIMEOUT_MS=60000

AI_PROVIDER_OPENAI_BASE_URL=https://api.openai.com/v1
AI_PROVIDER_OPENAI_API_KEY=your-openai-key
AI_PROVIDER_OPENAI_TIMEOUT_MS=60000

AI_PROVIDER_SILICONFLOW_BASE_URL=https://api.siliconflow.cn/v1
AI_PROVIDER_SILICONFLOW_API_KEY=your-siliconflow-key
AI_PROVIDER_SILICONFLOW_TIMEOUT_MS=60000

AI_PROVIDER_OPENROUTER_BASE_URL=https://openrouter.ai/api/v1
AI_PROVIDER_OPENROUTER_API_KEY=your-openrouter-key
AI_PROVIDER_OPENROUTER_TIMEOUT_MS=60000
AI_PROVIDER_OPENROUTER_HTTP_REFERER=https://www.datanexus-agent.com
AI_PROVIDER_OPENROUTER_APP_TITLE=DataNexus

AI_PLATFORM_TOKEN_SOFT_LIMIT=10000000
AI_PLATFORM_TOKEN_CRITICAL_LIMIT=20000000
AI_PLATFORM_MONTHLY_COST_SOFT_LIMIT=3000
AI_PLATFORM_MONTHLY_COST_CRITICAL_LIMIT=5000
AI_PLATFORM_RISK_DELAY_MS=1500
AI_PLATFORM_LOW_COST_MODEL=deepseek-chat

AI_PROVIDER_DEEPSEEK_TOKEN_BALANCE=
AI_PROVIDER_DEEPSEEK_CREDIT_BALANCE=
AI_PROVIDER_DEEPSEEK_BALANCE_UPDATED_AT=
```

当前服务器部署说明：

- `datanexus-platform-go` 通过 systemd 启动
- systemd drop-in 已挂载 `EnvironmentFile=/opt/datanexus/env/platform-go.env`
- 如果 `POST /api/ai/execute` 或工作流中的 AI 节点返回 `502` 且提示某个 provider 未配置 `API_KEY`，优先检查这份 env 文件是否缺少对应 `AI_PROVIDER_*_API_KEY`
- 当前服务即使能通过 `/health`，也不代表 AI 中转可用；AI 能力仍依赖 provider 环境变量完整配置
- 如需核对真实 Provider 是否具备联调条件，可直接调用 `GET /api/admin/ai/providers/runtime` 查看各 Provider 的缺失项
- 如需调整平台 Token/成本风控阈值，优先通过后台 `POST /api/admin/ai/risk-policy` 更新数据库策略，避免频繁改动服务器环境变量

AI 中转鉴权约定：

- 客户端只使用登录后拿到的平台 `token` 调用 `/api/ai/*`
- 客户端不下发也不缓存任何第三方模型密钥
- `AI_RELAY_API_KEY` 仅允许保存在服务器环境变量，由 Go 后端在服务端读取
- AI 执行前服务端会继续校验商家角色、额度规则和预设访问权限
- 当前已支持按 `provider_code` 动态选择不同供应商与密钥，并支持 `preset.fallback_model_name` 回退模型
- 当前已支持“服务端 AI 加工任务”模式：客户端只提交请求、文本内容和文件，平台服务器负责读取文件、分阶段调用模型、进行二次或多次加工，并将最终结果下发客户端
- 当前商家侧 AI 请求在模型调用成功后，会优先保证结果返回；额度扣减、预算告警、统计聚合等内部治理链路按最佳努力执行，不反向中断用户请求
- 当平台月度 Token 或成本达到阈值时，服务端会输出软风控决策，并可按环境变量优先切换到 `AI_PLATFORM_LOW_COST_MODEL`、追加 `AI_PLATFORM_RISK_DELAY_MS` 延迟
- 当后台已配置平台风控策略时，运行时将优先采用数据库中的 `tokenSoftLimit / tokenCriticalLimit / monthlyCostSoftLimit / monthlyCostCriticalLimit / riskDelayMs / lowCostModelName`

服务端 AI 加工任务接口：

- `POST /api/ai/process`
  - JSON 请求
  - 适合先上传文件到 `/api/files/upload`，再通过 `fileIds` 引用已有文件
- `POST /api/ai/process/upload`
  - `multipart/form-data`
  - 适合在一次请求里直接上传文件并触发平台服务器加工

`/api/ai/process` 请求体示例：

```json
{
  "jobName": "店铺周报加工",
  "bizModule": "document_analysis",
  "bizId": "weekly-report-001",
  "modelPreset": "report_standard",
  "prompt": "请根据附件整理经营周报并输出最终结论。",
  "fileIds": ["file_xxx", "file_yyy"],
  "contentBlocks": [
    {
      "name": "补充说明",
      "content": "重点关注退款率、广告投入和库存风险。"
    }
  ],
  "processingStages": [
    {
      "name": "analysis",
      "modelPreset": "report_standard",
      "instruction": "先提炼关键数据、风险点和中间分析。"
    },
    {
      "name": "finalize",
      "modelPreset": "report_standard",
      "instruction": "基于上一阶段结果输出可直接展示给客户端的最终报告。"
    }
  ]
}
```

当前文件处理说明：

- 平台服务器会直接从对象存储读取用户上传的文件
- 当前首版已支持直接抽取 `txt`、`log`、`md`、`csv`、`json` 等文本类文件内容
- 对暂未支持正文解析的文件类型，当前会先将文件元信息纳入服务端加工上下文

工作流执行底座接口：

- `POST /api/workflows/execute`
  - 商家登录后调用
  - 第一版要求显式传 `workflowId` 或 `workflowVersionId`
  - 当前只执行已发布版本
- `GET /api/workflows/runs/:id`
  - 查询当前商家的单次工作流运行详情
- `GET /api/workflows/runs/:id/nodes`
  - 查询该次运行的节点级执行日志
- `GET /api/admin/workflows/runs`
  - 后台查看工作流运行列表，可按 `status` / `workflowId` / `shopId` 过滤
- `GET /api/admin/workflows/runs/:id`
  - 后台查看工作流运行详情及节点日志

运营数据精简入库 MVP 接口：

- `POST /api/data-ingestion/jobs`
  - 商家创建一个入库任务
  - 可直接传已有 `fileIds`
- `POST /api/data-ingestion/jobs/:id/upload`
  - 给指定任务追加上传原始文件
- `POST /api/data-ingestion/jobs/:id/parse`
  - 执行原始文件解析，当前首版支持 `csv`、`json`、`txt/log/md`
- `POST /api/data-ingestion/jobs/:id/curate`
  - 基于字段映射把解析结果转成标准事实层记录
- `GET /api/data-ingestion/jobs`
  - 查询当前商家的入库任务列表，可按 `shopId` / `status` / `sourceType` 过滤
- `GET /api/data-ingestion/jobs/:id`
  - 查询入库任务详情，返回任务、文件、解析结果、质量问题、事实记录
- `GET /api/data-ingestion/jobs/:id/issues`
  - 查询任务级数据质量问题
- `GET /api/data-ingestion/facts`
  - 查询当前商家的精简事实记录，可按 `shopId` / `jobId` / `factType` 过滤
- `GET /api/admin/data-ingestion/jobs`
  - 后台查看全局入库任务列表，可按 `merchantId` / `shopId` / `status` / `sourceType` 过滤
- `GET /api/admin/data-field-mappings`
  - 后台查看字段映射配置
- `POST /api/admin/data-field-mappings`
  - 后台新增字段映射
- `PATCH /api/admin/data-field-mappings/:id`
  - 后台修改字段映射

当前首版精简入库说明：

- 目标是承接 Windows 桌面端采集结果上传后的平台侧治理，不负责桌面端浏览器采集执行
- 解析结果会写入 `data_parse_results`
- 精简事实会写入 `data_curation_records`
- 数据质量问题会写入 `data_quality_issues`
- 当前默认提供 `common`、`report_analysis`、`ad_analysis` 三类基础字段映射种子

`/api/workflows/execute` 请求体示例：

```json
{
  "workflowId": "wf-1",
  "bizModule": "report_generation",
  "bizId": "report-20260614-001",
  "shopId": "shop-demo-001",
  "title": "商品分析工作流执行",
  "prompt": "请生成本次工作流的结构化输出。",
  "fileIds": [],
  "contentBlocks": [
    {
      "name": "补充上下文",
      "content": "关注退款率、广告转化和库存风险。"
    }
  ],
  "input": {
    "scene": "demo"
  }
}
```

当前工作流执行说明：

- 当前 MVP 使用 `workflow_versions.definition_json` 作为执行快照
- 当前兼容两种定义方式：
  - 仅提供 `nodes` 时，运行时会按节点顺序自动补齐串行边
  - 同时提供 `nodes + edges` 时，运行时按显式边定义执行
- `condition` 节点已支持基于 `edges[].conditionExpr` 进行条件选路，支持 `==`、`!=`、`>`、`>=`、`<`、`<=` 以及 `default`
- 当前支持的内置节点包括：
  - `start`
  - `end`
  - `merge`
  - `delay`
  - `load_context`
  - `load_shop_data`
  - `load_collect_task`
  - `load_ticket_context`
  - `load_report_history`
  - `load_curated_facts`
  - `validate_input`
  - `skill_data_curator`
  - `skill_trend_scorer`
  - `skill_calendar_reasoner`
  - `skill_ad_planner`
  - `skill_goods_optimizer`
  - `skill_visualization_planner`
  - `skill_monthly_plan_synthesizer`
  - `parse_document`
  - `generate_chart_payload`
  - `calculate_metrics`
  - `format_markdown`
  - `validate_output`
  - `condition`
- 其中：
  - `load_shop_data` 已按 `merchant_id + shop_id` 聚合最近 30 天工作流运行、AI 加工和工单统计
  - `load_collect_task` 已按节点配置或 `bizId=dij-*` 读取真实入库任务上下文，支持 `jobId`、`shopId`、`sourceType` 自动匹配最近任务
  - `load_ticket_context` 已按当前商家权限读取真实工单、公开消息和状态流转日志
  - `load_report_history` 已按当前商家、店铺、业务模块聚合最近成功的工作流结果和 AI 加工结果，并输出 `historyText`
  - `load_curated_facts` 已按节点配置读取 `data_curation_records`，支持 `factType`、`shopId`、`days`、`limit`、`minQualityScore`
  - `validate_input` 已支持月度经营规划场景的基础输入校验，会检查 `shopId`、`planDays` 与源数据存在性
  - `skill_data_curator` 已支持汇总 `load_collect_task`、`load_curated_facts` 等上游节点结果，生成统一 `normalizedFacts`
  - `skill_trend_scorer` 已支持基于标准化经营事实计算趋势评分、营收曲线、风险点与机会点
  - `skill_calendar_reasoner` 已支持基于未来日期、周末、月初月中、月末保利润期与内置促销节点识别高潜力日、防御日和日历因子
  - `skill_ad_planner` 已支持基于趋势评分与日历因子生成未来每日广告投放计划，输出策略类型、预算建议、投放时段与目标
  - `skill_goods_optimizer` 已支持基于趋势、重点日期与经营事实生成商品标题、描述、主图与详情页优化任务
  - `skill_visualization_planner` 已支持基于趋势、广告计划与商品优化建议生成前端大屏 `dashboardSchema`
  - `skill_monthly_plan_synthesizer` 已支持汇总 `adPlan`、`goodsOptimizationPlan` 与 `dashboardSchema`，生成完整月度经营工作计划结果
- `llm_*` 与 `industry_custom` 节点现已复用统一 AI 中转链路，继续受模型预设、额度、访问控制、AI 请求审计与成本统计约束
- 若服务器未配置可用的 AI Provider 环境变量，或上游模型服务不可达，则相关工作流节点会按失败节点返回错误

固定分析入口：

- `POST /api/analysis/report`
  - 报表分析固定入口
  - 平台按 `biz_module=report_analysis`、`request_type=fixed_report_analysis` 自动匹配已发布工作流
- `POST /api/analysis/report/upload`
  - 一次请求直接上传文件并触发报表分析工作流
- `POST /api/analysis/ad`
  - 广告分析固定入口
  - 平台按 `biz_module=ad_analysis`、`request_type=fixed_ad_analysis` 自动匹配已发布工作流
- `POST /api/analysis/ad/upload`
  - 一次请求直接上传文件并触发广告分析工作流

说明：

- 客户端不需要知道 `workflowId`
- 客户端只需要调用固定业务接口并上传内容或文件
- 平台服务器会自动匹配对应已发布工作流、创建运行实例并返回结果

后台可配置业务入口：

- 平台已新增 `business_entries` 配置表
- 后台可以在线：
  - 新增业务入口
  - 修改业务入口
  - 启用/停用业务入口
  - 删除业务入口
  - 绑定工作流或工作流版本
- 商家端可以通过：
  - `GET /api/analysis/entries` 拉取当前可用业务入口列表
  - `POST /api/analysis/entries/:entryCode/execute` 执行动态业务入口
  - `POST /api/analysis/entries/:entryCode/upload` 直接上传文件并执行动态业务入口
- 后台绑定辅助接口：
  - `GET /api/admin/analysis/entry-options/workflows` 拉取可绑定工作流候选，同时返回当前已发布版本信息
  - `GET /api/admin/analysis/entry-options/workflows/:workflowId/versions` 拉取某个工作流的全部版本候选，便于后台选择绑定到指定版本
- 兼容保留：
  - `/api/analysis/report`
  - `/api/analysis/report/upload`
  - `/api/analysis/ad`
  - `/api/analysis/ad/upload`
  - 这些旧入口现在同样读取后台业务入口配置，后台停用后会同步失效
- 运行审计增强：
  - `workflow_runs` 已记录 `business_entry_id`、`business_entry_code`
  - 后台查询工作流运行列表和详情时，可以反查本次执行是由哪个业务入口触发

## MinIO 运维

- 当前对象存储 bucket：`datanexus-files`
- 当前数据库 `file_assets.storage_path` 保存的是对象 key，例如 `dev/ticket/merchant-1/.../file-xxx.txt`
- 当前磁盘真实目录由 MinIO 管理，主数据目录位于 `/data/minio`
- 历史旧目录 `/opt/datanexus/minio-data` 不再作为主存储路径，仅可作为迁移完成后的旧位置参考

如需安装 MinIO 定时备份任务：

```powershell
cd e:\项目\DataNexus\运营后台\Go平台后端
powershell -ExecutionPolicy Bypass -File .\scripts\install-minio-backup.ps1 -RunNow
```

该脚本会自动：

- 上传 `scripts/minio-backup.sh` 到服务器
- 安装 `datanexus-minio-backup.service`
- 安装 `datanexus-minio-backup.timer`
- 默认把备份写到 `/data/backups/minio`
- 默认保留最近 `7` 份快照
- 在 `/data/backups/minio/state/` 记录最近一次成功备份时间与快照路径

说明：

- 当前备份落在同一台服务器的同一块数据盘上，适合误删回滚和运维快照，不等于异机容灾
- 如果要做真正的灾备，下一步应把备份再镜像到第二台机器或云对象存储

如需安装 MinIO 定时巡检任务：

```powershell
cd e:\项目\DataNexus\运营后台\Go平台后端
powershell -ExecutionPolicy Bypass -File .\scripts\install-minio-monitor.ps1 -RunNow
```

该脚本会自动：

- 上传 `scripts/minio-monitor.sh` 到服务器
- 安装 `datanexus-minio-monitor.service`
- 安装 `datanexus-minio-monitor.timer`
- 默认按小时巡检 `minio-datanexus`
- 检查 `/minio/health/live`、`/data` 容量、最近成功备份时间、`current` 软链接一致性
- 将最新巡检结果写入 `/data/backups/minio/state/monitor-last-report.txt`

默认巡检阈值：

- 备份最大允许陈旧时间：`30` 小时
- 数据盘告警阈值：`80%`
- 数据盘严重阈值：`90%`

常用运维检查：

```bash
sudo systemctl status minio-datanexus --no-pager -l
sudo systemctl status datanexus-minio-backup.timer --no-pager -l
sudo systemctl status datanexus-minio-monitor.timer --no-pager -l
sudo journalctl -u datanexus-minio-backup.service -n 50 --no-pager
sudo journalctl -u datanexus-minio-monitor.service -n 50 --no-pager
sudo cat /data/backups/minio/state/last-success.txt
sudo cat /data/backups/minio/state/last-success-path.txt
sudo cat /data/backups/minio/state/monitor-last-status.txt
sudo cat /data/backups/minio/state/monitor-last-report.txt
df -h /data
```

巡检结果说明：

- `monitor-last-status.txt` 仅保存最新状态：`ok` / `warn` / `critical`
- `monitor-last-report.txt` 保存最近一次完整巡检报告，便于快速排查
- 当 `minio-monitor.sh` 判断为 `critical` 时会返回非零退出码，`systemd` 会把该次巡检标记为失败
- 当巡检结果为 `warn` 时任务仍会成功退出，但报告中会保留告警项

服务启动时会自动：

- 检查并创建首批业务表
- 在空库时写入演示账号、工单和工作流种子数据
- 将登录会话、工单状态变更、内部备注持久化到 MySQL

## 演示账号

- `admin / admin`
- `service / service`

## 商家演示账号

- `merchant_owner / merchant_owner`
- `merchant_owner_b / merchant_owner_b`

## 说明

- 当前已完成管理后台首批真实联调的 MySQL 持久化，仪表盘与工单列表指标区已逐步切换为真实聚合数据。
- 当前已补齐工单受理、分派、回复、关闭、商家侧提单/补充/确认/重开/催办，以及工作流版本审查/测试/发布/回滚的后端接口。
- 当前已落地工单状态机基础约束，非法状态流转会返回业务错误而不是通用 500。
- 当前工单已支持店铺级归属：商家创建工单时可传 `shopId`，服务端会校验店铺归属并落库到 `tickets.shop_id`；商家补充消息和后台回复绑定附件时会继承工单的 `shopId`。
- 当前已拆分商家侧认证与后台认证：`/api/auth/*` 仅接受商家会话，`/api/admin/*` 与 `/api/user/*` 仅接受后台会话。
- 当前商家侧按“单商户单账号”模型维护，后端不再继续扩展子账号、成员账号与多角色协作模型。
- 当前已补齐商家店铺绑定最小闭环：支持店铺列表、店铺新增、店铺资料/绑定状态更新，并按套餐 `maxShopCount` 限制可绑定店铺数量。
- 当前已补齐附件最小闭环：商家可先上传文件拿到 `fileId`，再在工单 `attachments` 中引用该 `fileId`，服务端会自动绑定到工单并提供鉴权下载。
- 当前附件已支持店铺级归属：上传时可写入 `shopId`，后绑定时也可补传 `shopId`，服务端会校验该店铺是否属于当前商户且处于 `active + bound` 状态，并落库到 `file_assets.shop_id`。
- 当前后台文件中心已支持按 `merchantId / shopId / bizModule` 检索文件，并在列表返回 `shopId`，便于管理后台按商户、店铺和业务模块排查附件。
- 当前 AI 中转采用“登录 token 直连平台 AI 接口”的模式，客户端不持有第三方模型密钥；模型密钥仅保存在服务器环境变量。
- 当前工单详情接口保持 `attachments` 兼容字段，同时新增 `attachmentFiles` 结构化字段，便于前端直接展示文件名、大小、类型和下载地址。
- 当前消息回复也已支持 `attachments` 与 `attachmentFiles`，商家可只上传附件不写文字说明。
- 当前附件已支持 `/preview`，优先覆盖图片、PDF、txt、log、csv、md、json 的内联预览。
- 当前附件二进制已切换到 MinIO 对象存储，元数据在 MySQL `file_assets` / `file_asset_relations` / `file_access_logs` 中维护；历史 `local_fs` 记录也已迁移完成。
- 当前 MinIO 主存储已从系统盘切换到数据盘 `/dev/vdb -> /data/minio`，并通过 `/etc/fstab` 固化挂载。
- 当前后台已支持文件管理基础接口：文件列表、访问日志、归档与逻辑删除；被业务关系引用的文件会拒绝删除。
- 当前后台已支持文件生命周期日志查询与批量归档/恢复；批量删除遇到仍被引用的文件会整体拒绝。
- 当前附件下载与预览已做商户范围校验与访问审计，但批量上传、分片上传、转码缩略图仍未实现。
- 当前 MinIO 运维已补齐主存储数据盘、定时备份、备份成功状态记录与定时巡检脚本；异机容灾和告警通知仍待后续补充。
- 当前 AI 中转已具备模型、预设、套餐、账本、运行时记录、平台 Token 中控统计、后台可配置软风控决策与预算告警的基础闭环；商家侧采用包月模式，Token 成本治理转为平台计费中控视角，真实联调前仍需确认服务器已配置可用的 provider key。
- 正式版仍需继续补充商家端独立认证、角色权限拆分、附件元数据与上传链路、Redis 会话与 PostgreSQL AI 数据底座。
