# 数联千机 · Linux 采集执行盒子系统详细设计

> 文档性质：系统设计稿（只写设计）。本轮**不修改任何代码、不部署、不触碰生产环境**。
> 上游依据：[Linux 采集盒子方案可行性评估](./Linux采集盒子方案可行性评估.md)（2026-11-17）。
> 需求前提（已由用户确认）：x64 + Ubuntu 盒子；**一机多号、不设账号数量硬上限**；扫码授权 → 商户认领 → 持续运维；采集与执行**全局串行**；执行含广告计划创建、标题/描述/主图修改、关键词出价与策略、推广时间等**写操作**；盒子同时承担**边缘计算**（本地 OCR、文本解析、后续可选的轻量化小模型）。
> 读者：技术决策、产品、后端/客户端/引擎研发、运维。
> 评估日期：2026-11-17。
> **修订记录**：2026-11-17 增补第 8 章「边缘计算层」，并对 §0、§1、§2.1、§5、§6.4、§7.1、§7.3、§9、§10.3、§11.4、§12 做配套修订（修订点汇总见 §8.10）。

---

## 0. 结论与关键取舍（先给判断）

**总体判断：系统可分五层落地——设备与环境、平台鉴权、串行调度、执行层、边缘计算层。其中执行层是唯一需要从零建设的核心，也是风险最高、必须先在最受控环境验证的一层；边缘计算层是算力供给层，不新增业务主体，但会改变资源调度模型（第 8 章）。**

已核实事实（本仓库可查）：

- 现有采集是「单客户端」形态：sidecar 只监听 `127.0.0.1`，由 Tauri 主程序持有生命周期并注入**商户 token**；采集引擎是唯一真源；上报走 `merchant` 通道且服务端从 token 解析归属（AGENTS.md「采集引擎统一约定」）。
- 平台已有采集控制面：`collect-flow/active`、`collect-schedule`、`collect-flow-runs`（`trigger` 含 `daily/manual/first_login/retry`）、`retry-pending`、`client/heartbeat`、`client/logs`；**没有** WebSocket / SSE 服务端实现。
- 现有登录能力可复用：二维码是 DOM 截图转 base64（`jdlogin.js:215-222`），profile 按账号隔离（`profile.js`），登录失效自动产码路径引用了已删除的 `scheduler.js`/`registry.js`（`jdlogin.js:1606-1627`）——做无人值守执行前必须先修。
- AGENTS.md 现行明文「**不引入 RPA 自动运营（改价 / 回评）**」，与本方案的写操作需求直接冲突；本文第 10 节给出待确认的替换条款原文。
- 本地 OCR 的代码与模型**已存在但未启用**：`Cargo.toml:52` 依赖 `ppocr-rs`，全仓库无调用点；模型在 `src-tauri/resources/ocr/`（**29.8MB**），但 `tauri.conf.json` 的 `bundle.resources` 与 `prepare-package.mjs` 均未包含它。服务端 `/api/analysis/ocr-analyze` 实际是 **AI 归类**（vision/text 模型），不是文字识别（第 8.2 节）。

**六项核心取舍**

| # | 取舍 | 选择 | 理由 |
|---|---|---|---|
| 1 | 账号数量 | **产品不设硬上限**，只设资源与风险软阈值（磁盘/CPU/账号数告警，不阻断） | 满足业务要求；同时把「关联判定」风险显式暴露给运营，而不是假装不存在 |
| 2 | 盒子身份 | 盒子**只持有设备凭据**，不落任何商户 token/refresh token | 一机多号 = 多商户共用设备，存商户密钥即等于跨租户密钥泄露 |
| 3 | 数据上报 | 新增 `device` 通道：设备凭据 + `env_id`，服务端解析 `env→claim→user` | 保留「服务端解析归属、不信任 body」的安全口径，同时不把商户密钥放上盒子 |
| 4 | 指令形态 | **期望状态（desired state）+ 任务租约**为主，长连接只做「有新任务」通知 | 断电/断网/重放都能收敛；纯命令式下发在离线场景必然产生「玄学重放」 |
| 5 | 执行代码位置 | 新建**执行引擎真源**（与采集引擎平级），采集引擎作为被依赖的浏览器/登录底座 | 不污染采集真源，也不让 Windows 客户端阶段无处复用 |
| 6 | 边缘算力 | 只做**确定性解析 + 短输出推理**；浏览器优先、模型让路；权威解析与写操作授权仍在服务端与人（第 8 章） | 本地模型不可审计；一台盒子的内存同时供给 Chromium、OCR 与模型时，OOM 的代价是整机不可用 |

**需要拍板的关键点（详见第 12.3 节）**

1. 是否接受「多账号同一设备/IP 存在不可消除的关联风险」，以及是否允许设置**软性默认阈值**（如单盒 5 个账号触发告警）。
2. 写操作是否**优先走京东官方开放平台 API**（若可用），UI 自动化只作兜底——这是降低风控风险的最大杠杆，但需要外部事实确认。
3. R3（预算/大额出价）是否允许「商户单方确认即执行」，还是必须叠加我方运营二次确认。
4. 认领冲突（一个京东账号的多个店铺分属不同商户）时的裁决规则。
5. 账号被京东处置时的责任划分与赔偿口径（合同层面）。
6. 盒子归属与授权模型：我方租赁还是客户自购？多商户共用一台盒子时由谁发放设备授权。
7. AGENTS.md 两条修订条款是否按第 10 节原文生效。
8. **硬件档位**：最低可用 16GB / 推荐 32GB 是否作为采购口径，是否配 NPU（详见 8.7）。
9. **本地算力计费**：是否收费、按什么单位、超额降级还是拒绝（详见 8.6）。
10. **小模型是否首期范围**（先 OCR + 解析，还是同步投入小模型）与**本地 OCR 是否可替代服务端归类**（详见 12.3 第 9、11 条）。

---

## 1. 范围、术语与证据分级

**范围**：盒子（设备/环境）、平台鉴权、串行调度、执行层、**边缘计算层（本地 OCR / 文本解析 / 轻量化小模型 / 资源感知调度）**、本地常驻程序、与现有代码衔接、规则修订、风险与分级路径。

**不在范围**：具体页面选择器取值、UI 视觉稿、部署脚本、代码实现、模型训练与微调、硬件采购与报价。

**证据分级**：

- 【已核实】仓库代码/配置/现行文档可直接确认（附路径）。
- 【推断】基于已核实事实 + 通用工程判断，未在本仓库验证。
- 【待验证】必须由外部事实支撑（京东风控/审核规则、官方 API 能力、硬件报价、合同口径）。

**术语**

| 术语 | 含义 |
|---|---|
| 设备（Device） | 一台盒子，出厂唯一 `device_id`，持有设备私钥 |
| 环境（Environment） | **一个京东账号在该设备上的隔离运行空间**（profile + 浏览器上下文 + 数据 + 日志） |
| 京东账号（JD Account） | 平台侧对某个京东登录身份的登记（脱敏展示），不存密码 |
| 认领（Claim） | 商户基于店铺归属，把一个京东账号纳入自己的运维范围；同一账号同时只有一个有效认领 |
| 任务（Task） | 一次原子业务动作（如「改标题」），由若干步骤组成 |
| 步骤（Step） | 执行层最小可留痕单元（如「填标题输入框」「点击提交」） |
| 风险级（R0–R3） | 任务的风险分级，决定是否可自动执行 |
| 边缘任务（Edge Job） | 在盒子本地执行的 OCR / 解析 / 模型请求，与业务任务（采集、执行）共用资源令牌，但**不计入写操作授权链** |
| 解析规则包（Parse Rule） | 声明式 JSON DSL + 测试样例，服务端发布、盒子只读，本地与服务端共用一套语义 |
| 模型包（Model Bundle） | 量化模型权重 + tokenizer + manifest（签名 + 分块哈希），按设备 cohort 灰度下发 |
| 接管（Takeover） | 任务暂停后由人（商户或我方运维）查看现场并继续/中止 |

---

## 2. 总体架构

### 2.1 拓扑

```
┌──────────────────────────── 平台侧（Go 平台后端 + MySQL + MinIO） ────────────────────────────┐
│  商户后台（认领 / 任务确认 / 证据查看 / 边缘用量）  管理后台（设备 / 环境 / 选择器 / 规则包 / 模型 / 熔断）│
│        │                                              │                                      │
│        └──────────────┬───────────────────────────────┘                                      │
│                 API 层：鉴权（user/claim）、任务、证据、设备、审计、边缘任务/结果                │
│                 调度层：任务编排、优先级、限速、时间窗、租约、去重、资源画像                      │
│                 通道层：device 通道（设备凭据）/ merchant 通道（Windows 客户端保持不变）        │
│                 权威层：页面归类（ocr_analyze）、指标映射与汇总（ocr_summary）、规则复算          │
└───────────────────────────────▲──────────────────────────────┬───────────────────────────────┘
                  出站长连接/长轮询（443）│                      │ 数据/证据/文本上传（HTTPS）
┌───────────────────────────────┴──────────────────────────────▼───────────────────────────────┐
│                         客户侧盒子（Ubuntu，systemd 常驻 datanexus-agent）                     │
│  设备身份 │ 任务租约与本地队列(WAL) │ 资源感知调度器 │ 环境管理器 │ 执行引擎 │ 采集适配器        │
│                                      │        资源令牌/配额（8.5）                              │
│        ┌─────────────────────────────┴──────────────┐                                        │
│        │ 环境 A（profile/上下文/日志隔离） 环境 B ... │ ← 同一时刻仅一个浏览器活跃，优先级最高   │
│        └─────────────────────────────┬──────────────┘                                        │
│                    Chromium（Playwright，逐环境独立进程组）                                   │
│  边缘计算（与浏览器互斥，见 8.4.4）:  datanexus-ocr（Rust+ORT CPU） │ datanexus-model（可选）    │
└──────────────────────────────────────────────────────────────────────────────────────────────┘
```

### 2.2 与现有两条业务线的边界

【已核实】仓库分「AI 平台」（`用户端/用户web前端` + `运营后台/Go平台后端`）与「行业平台」（`用户端/行业数据定制` + `运营后台/行业数据后端`）。本设计**只落在 AI 平台**，复用其用户/店铺/采集流程表；不触碰行业平台库与接口。

【已核实】采集引擎真源在 `采集引擎/`，客户端 sidecar 是消费端。本设计**不修改采集真源里的采集逻辑**；执行能力放在新真源（第 9.3 节）。

---

## 3. 账号与环境模型

### 3.1 实体关系

```
devices 1 ── n device_envs n ── 1 jd_accounts 1 ── n jd_account_claims n ── 1 merchant_users(users)
                      │                                    │
                      └── n exec_tasks ── n exec_task_steps ── n exec_evidence
```

- **设备**：物理盒子，归属于我方资产；一机可承载多账号。
- **环境**：`设备 × 京东账号` 的运行实例，是隔离的最小单位。
- **京东账号**：跨设备唯一（同一京东身份只登记一次）；历史上可能在多台设备各自有环境。
- **认领**：商户对「京东账号」的经营权声明；**同一时刻仅一个有效认领**；历史认领保留时间片。
- **任务**：必须同时带 `device_id`、`env_id`、`jd_account_id`、`claim_id`（创建时快照），保证「换商户后历史不串」。

### 3.2 表设计（核心字段，MySQL 5.7）

> 命名沿用现有前缀风格（`u_` / `cf_` / `ppp_`），新 ID 前缀见括号。所有表带 `created_at / updated_at`；软删除用状态位，不物理删除历史。

**`devices`（`dev_`）**

| 字段 | 说明 |
|---|---|
| id | 主键 |
| serial_no | 出厂序列号，唯一 |
| model / os_version / agent_version | 资产与版本 |
| public_key | 设备公钥（Ed25519），用于请求签名 |
| status | `provisioning / active / disabled / retired` |
| last_seen_at / last_ip / clock_skew_ms | 运维观测 |
| disk_free_mb / mem_used_mb / load1 | 容量与负载 |
| enrolled_at / retired_at | 生命周期 |

**`jd_accounts`（`ja_`）**

| 字段 | 说明 |
|---|---|
| id | 主键 |
| jd_login_masked | 脱敏登录名（如 `jd_****1234`），用于人工核对 |
| jd_login_hash | 归一化后的哈希，唯一，用于去重 |
| shop_ids | JSON：该账号可访问的店铺 ID（来自商智身份识别） |
| primary_shop_id | 主店（认领裁决用） |
| status | `pending_claim / claimed / suspended / retired` |
| first_seen_env_id | 首次登记来源环境 |
| active_claim_key | **可空唯一列**：有效认领时 = `ja_xxx`，否则 NULL（MySQL 唯一索引允许多 NULL） |

**`jd_account_claims`（`clm_`）**

| 字段 | 说明 |
|---|---|
| id / jd_account_id / user_id | 主体 |
| status | `pending / active / released / rejected` |
| evidence | JSON：店铺匹配证据（`shops.user_id` 与 `shop_ids` 交集） |
| active_key | 可空唯一列（同 `active_claim_key` 机制） |
| approved_by / approved_at / released_at / release_reason | 审核与解绑 |

**`device_envs`（`env_`）**

| 字段 | 说明 |
|---|---|
| id / device_id / jd_account_id | 主体 |
| profile_key | 磁盘目录名（随机 UUID，**不含登录名**） |
| status | `provisioning / active / degraded / locked / retired` |
| login_state | `logged_in / expired / needs_verify / logged_out` |
| browser_version / last_login_ok_at / last_verified_at | 运行观测 |
| disk_mb | profile 占用 |
| active_env_key | 可空唯一列：`device_id:jd_account_id`，避免同设备重复环境 |

**`device_grants`（`dgr_`）**：解决「一台盒子被多个商户共用」时**谁能在这台盒子上接入账号、下发任务**的问题。

| 字段 | 说明 |
|---|---|
| id / device_id / user_id | 主体 |
| scope | `bind_account / run_task / view_diag`（可组合，最小权限） |
| status | `active / revoked / expired` |
| granted_by / granted_at / expires_at / revoke_reason | 授权链 |
| active_grant_key | 可空唯一列：`device_id:user_id`，避免重复授权 |

> 设备归属：`devices.owner_type = platform(我方租赁) / customer(客户自购)`。`platform` 设备由管理员发放 `device_grants`；`customer` 设备自动给归属商户一条全量 grant。**无 grant 的商户既不能在这台盒子上扫码接号，也不能下发任务。**

**`exec_tasks`（`etk_`）**

| 字段 | 说明 |
|---|---|
| id / device_id / env_id / jd_account_id / claim_id | 归属（claim_id 为创建时快照） |
| owner_user_id | 冗余记录，便于按商户查询与审计 |
| type | `ad_create / ad_budget / ad_bid / ad_strategy / ad_schedule / item_title / item_desc / item_image / item_price?(禁用) / ...` |
| payload | JSON（输入参数 + 期望值） |
| risk_level | `R0 / R1 / R2 / R3` |
| auth_mode | `auto / confirm / dual_confirm`（受风险下限约束，见 6.4） |
| status | `queued / waiting_confirm / leased / running / verifying / submitted_pending_review / needs_human / succeeded / failed / rolled_back / rollback_failed / canceled / expired` |
| idempotency_key | 幂等键（见 5.5） |
| priority / not_before / expires_at / attempt | 调度 |
| lease_owner / lease_until | 租约 |
| created_by / confirmed_by / started_at / finished_at | 审计 |

**`exec_task_steps`（`est_`）**：`task_id / seq / action / selector_profile_id / selector_version / params / before_value / after_value / status / error_code / retry_count / started_at / finished_at / evidence_id`。

**`exec_evidence`（`sev_`）**：`task_id / step_id / kind(screenshot|dom|receipt|network) / object_key(MinIO) / sha256 / bytes / created_at`。私有桶，按 `jd_account_id + claim_id` 前缀存。

**`exec_verifications`**：审核类改动的复查任务（`task_id / check_at / result / detail`），用于「提交后待审核」闭环。

**`selector_profiles`**：`page_key / version / selectors JSON / status(draft|canary|active|deprecated) / success_rate / last_verified_at / author`。

**`device_commands`（`cmd_`）**：`cmd_id / device_id / type / payload / state / expires_at / ack_at`，唯一 `(device_id, cmd_id)`。

**`audit_logs`**：追加写，哈希链；记录「谁（商户/设备/运维）× 对什么（账号/环境/任务）× 做了什么 × 前值哈希 → 后值哈希」。

### 3.3 生命周期状态机

```
[扫码授权]  环境创建(provisioning) → 扫码成功 → jd_accounts(pending_claim) + env(active)
     │
     ▼
[平台认领]  商户提交认领 → 店铺归属校验 → active（写入 active_claim_key）
     │                          └─ 冲突/无交集 → pending 或 rejected（不泄露对方信息）
     ▼
[持续运维]  调度器派发任务 → 执行/留痕 → 数据按 claim_id 归档
     │
     ├─ 商户解绑 → claim=released，任务取消，历史数据冻结（原商户仍可见自己时间片）
     ├─ 设备下线 → env=retired，profile 安全擦除（覆写/删除），审计留痕
     └─ 账号异常 → jd_accounts=suspended，暂停该环境全部任务，保留证据
```

规则：

- **未认领的账号不产出业务数据**：仅允许做身份识别与登录维持；采集/执行结果保留 7 天后自动清理【设计决策】。
- **认领释放后**：新商户只能看到自己认领期内的数据；旧商户只能看到旧时间片；管理员可跨片查看但必须留审计。
- **环境销毁**：删除 profile 目录前先 `chmod 000` + 覆写关键文件 + 删除；同时删除本地临时目录、下载目录、截图缓存。
- **一个账号可有多台设备的环境**（如换机），但同一时刻只允许一台处于 `active` 承接受控任务（其余 `locked`），避免并发登录争抢。

### 3.4 环境级隔离边界（任何一项都不得跨环境可见）

| 资源 | 隔离手段 | 验收方式 |
|---|---|---|
| profile / cookie / localStorage / IndexedDB | 每环境独立目录 `envs/<env_id>/profile`，权限 0700，属主专用系统用户；目录名随机，不含登录名 | 交叉读取测试：A 环境进程无法读到 B 目录（OS 权限 + 代码路径断言） |
| 浏览器上下文 | 每环境独立 Chromium 进程组 + 独立 `--user-data-dir`；**禁止**跨环境复用 context/page | 进程树检查：同一时刻活跃进程组只属一个 env |
| 页面数据 / 缓存 / 下载 | 每环境独立 temp/download 目录，任务结束清理；不落全局共享目录 | 任务产物清单核对，无跨 env 路径 |
| 执行记录 | 所有行强制 `env_id + jd_account_id + claim_id`；DAO 层统一注入过滤条件 | 越权查询测试（A 商户 token 查 B 任务 → 403/404） |
| 证据文件 | MinIO key 前缀 `evidence/<jd_account_id>/<claim_id>/<task_id>/`；私有桶 + 短时签名 URL | 用 A 的签名 URL 访问 B 证据 → 403 |
| 日志 | 结构化日志强制带 `env_id`；远程日志查询按 claim 过滤；本地文件按 env 分文件 | 日志检索越权测试 |
| 内存状态 | 调度器/执行器所有会话对象以 `env_id` 为键；环境切换时释放并清空 | 单元测试 + 内存快照抽查 |
| 密钥 | 每环境不落任何平台密钥；设备私钥仅守护进程可读（0600） | 磁盘扫描：环境中无 `token/refresh` 明文 |

【推断】这套隔离能防「代码/运维层面的串数据」，**防不住**「京东从网络与设备层面把多个账号关联起来」——后者是第 11 节的风险，不是隔离设计能解决的。

### 3.5 设备使用权与账号接入入口

一机多号意味着「一台设备上有多个商户的环境」，因此必须先回答「谁有权在这台盒子上接号」。

| 环节 | 规则 |
|---|---|
| 授权 | 商户必须持有该设备 `active` 的 `device_grants`（`scope` 至少含 `bind_account` 才能接号，含 `run_task` 才能下发任务）；管理员可随时吊销 |
| 发起接入 | 商户在「我的设备」页选择已授权设备 → 平台下发一次性 `env.provision` 指令 → 盒子进入**配对模式**（限时 10 分钟，仅该商户可见二维码） |
| 扫码 | 商户用手机扫码；二维码 base64 经平台中转给该商户（不广播、不落日志明文）；同一设备同一时刻只允许一个配对会话 |
| 登记 | 登录成功后盒子上报脱敏身份 + 店铺列表 → 平台创建 `jd_accounts(pending_claim)`，并给发起者一条 `pending` 认领 |
| 认领确认 | 仍需店铺归属校验（4.2）；校验不通过则保持 `pending`，由管理员裁决，**不自动转给发起者** |
| 账号列表可见性 | 商户只能看到自己 `grant` 设备上**自己已认领**的环境；看不到同设备上其他商户的环境数量、登录名或状态 |
| 解绑/回收 | 商户解绑 claim 后环境保留（其他商户不受影响），该账号回到未认领；管理员可 `retire` 环境并擦除 profile |
| 重复扫码 | 按 `jd_login_hash` 命中已有账号：不新建账号；新环境初始 `locked`，提示「该账号已在其它设备活跃」，需先停用旧环境或走换机流程 |
| 设备转移 | 换机时通过「环境导出/导入」迁移，但必须在目标设备重新完成一次登录验证；旧环境置 `retired` 并擦除 |

【设计决策】配对模式默认**不常开**：只有收到带 `provision` scope 的短时指令才启动，超时自动关闭；端口只在对局域网开放期间绑定，且只暴露固定动作（显示二维码 / 状态 / 取消）。

---

## 4. 平台侧按账号鉴权

### 4.1 三类主体

| 主体 | 凭据 | 能做什么 | 不能做什么 |
|---|---|---|---|
| 商户用户 | 现有商户 access token | 在**已授权设备**上接号；认领/解绑；创建任务、确认、查看自己 claim 的数据与证据、接管 | 看其他商户的账号/任务/证据；未授权设备上接号；直接调用设备接口 |
| 设备（盒子） | `device_id` + Ed25519 请求签名（时间戳 + nonce + body hash） | 注册环境、拉任务、上报步骤/证据/结果、心跳、日志 | 读取商户资料；指定任务归属；跨设备操作 |
| 运维管理员 | 管理后台账号 | 设备/环境/选择器/熔断/审计 | 无审计的静默操作（所有动作留痕） |

**盒子不持有商户密钥（硬边界）**：

- 盒子不存 merchant access/refresh token，也不存商户密码。
- 每个任务随租约下发**短时任务凭证**（task capability，JWT，10 分钟，绑定 `task_id + env_id + jd_account_id + claim_id + scopes`），仅能用于该任务的证据/结果上传；任务结束即失效。
- 采集类任务同样走任务凭证，不使用商户 token。**Windows 现有客户端继续用 merchant 通道，不受影响。**

### 4.2 权限判定落点

| 接口（草案） | 判定 | 失败返回 |
|---|---|---|
| `GET /api/exec/devices` | 仅返回当前用户持有 `active` grant 的设备摘要 | 空结果 |
| `POST /api/exec/devices/{id}/provision` | `device_grants` 有效且含 `bind_account`；同设备无其他进行中的配对会话 | `403 DEVICE_NOT_GRANTED` / `409 PAIRING_BUSY` |
| `POST /api/exec/accounts/{id}/claim` | 商户 token → `user_id`；校验该账号环境所在设备的 grant；校验 `jd_accounts.shop_ids` 与 `shops.user_id` 有交集；无其他 active claim | `403 CLAIM_CONFLICT` / `422 SHOP_NOT_BOUND` |
| `POST /api/exec/tasks` | `canOperate(user_id, jd_account_id)`：存在 `status='active'` 且 `user_id` 匹配的 claim；页面权限套餐含执行模块 | `403 ACCOUNT_NOT_CLAIMED` / `403 NO_PAGE_PERMISSION` |
| `POST /api/exec/tasks/{id}/confirm` | 同上 + 任务 `owner_user_id` 匹配 + 状态为 `waiting_confirm` | `403 FORBIDDEN` / `409 INVALID_STATE` |
| `GET /api/exec/tasks` | 服务端按 claim 过滤，**不接受** body 里的 `user_id`/`jd_account_id` 作为归属依据 | 自动降级为空结果，不报错泄露存在性 |
| `GET /api/exec/evidence/{id}` | 证据行的 `claim_id` 必须属于当前用户有效/历史 claim | `404`（不返回 403，避免探测） |
| 设备侧上报 | 设备签名有效 + `env.device_id == device_id` + 任务租约属于该设备 | `401/409`，并写审计 |

**判定实现要点**

1. 归属一律**从凭据推导**：商户从 token，设备从签名 + 租约；请求体中的归属字段只用于校验一致性，不参与授权。
2. 认领用**行锁 + 可空唯一列**双保险（MySQL 5.7 无部分索引）：`SELECT ... FOR UPDATE` on `jd_accounts`，再写 `active_claim_key`，冲突直接失败。
3. 失败信息**不泄露对方主体**：不返回「已被 XX 商户认领」，只返回冲突码。
4. 解绑与任务竞态：解绑前先取消该 claim 下所有未终态任务；执行中的任务允许到「安全点」（提交前/后），随后停止，并记录取消原因。
5. 所有鉴权失败写 `audit_logs`（主体、对象、原因码），供事后排查。

### 4.3 数据可见性模型

- 所有采集/执行数据追加 `jd_account_id + claim_id` 两列。
- 商户查询：`claim_id ∈ 自己历史 claim 集合`。
- 账号换商户后：旧数据不迁移、不共享；新商户看不到旧时间片。
- 管理员跨租户查询必须显式勾选理由并留审计。

---

## 5. 串行调度器

> **修订（2026-11-17，边缘计算层增补）**：本节的原口径是「单队列 + 全局并发 1」。引入 CPU/内存密集型的边缘任务后，口径修订为：**业务任务（采集 / 执行）仍单队列、浏览器并发 1 且优先级最高；边缘任务（OCR / 解析 / 模型）进入受资源配额约束的低优先级通道，默认与浏览器任务互斥。** 资源模型、配额算法、抢占与 OOM 防护见 §8.5；本节以下规则（状态机、限速、时间窗、WAL、租约、幂等）继续适用于全部任务。

### 5.1 队列模型

**一条设备级串行队列**，采集与写操作共用；服务端是权威队列，盒子本地只保留「已租约任务」与 WAL 日志。

```
queued → waiting_confirm → leased → running → verifying → (succeeded | submitted_pending_review | needs_human | failed)
                                                   └→ rolled_back / rollback_failed
```

- 设备**浏览器任务全局并发 = 1**（可配置，默认 1，不随账号数放大）。**修订**：边缘任务不受此约束，但受 §8.5 的资源配额约束，默认 `cpu_task_concurrency = 1` 且与浏览器任务互斥。
- 单账号天然串行（同一环境同一时刻只允许一个 leased 任务）。
- 一个任务在 `running` 时，其他账号任务只能排队——这是「一机多号」最主要的体验代价，需在 UI 明示预计等待时间。

### 5.2 优先级与公平性

| 维度 | 规则 |
|---|---|
| 优先级 | P0 人工紧急/接管恢复 > P1 商户手动任务 > P2 定时写操作 > P3 采集/巡检 > **P4 边缘批处理（夜间 OCR 补算、模型批处理）** |
| 公平 | 账号级 **Deficit Round Robin**：按账号轮转取任务，避免某商户长期霸占；连续让出的账号获得权重补偿。**修订**：计费单位由「每任务 1 次」改为「按资源成本 `cost ≈ cpu_weight × 预计时长`」，避免大模型任务以 1 次代价长期占位（§8.5.2） |
| 防饿死 | 等待超过阈值（如 2 小时）自动提升一档；仍无法执行则告警 |
| 同账号内 | 按 `priority, not_before, created_at` 排序；同一目标（如同一商品标题）合并/串行，禁止并发改同一字段 |

### 5.3 限速、上限与时间窗

| 控制项 | 默认建议（可配） | 说明 |
|---|---|---|
| 单账号写操作 | ≤ 20 次/日、≤ 5 次/小时 | 与任务类型再叠加细项（出价改动 ≤ 10 次/日） |
| 单账号读操作 | ≤ 500 页/日 | 采集与巡检 |
| 单设备写操作 | ≤ 60 次/日（所有账号合计） | 防风控与资源保护 |
| 步骤间隔 | 3–8 秒随机 + 页面就绪等待 | 【推断】拟人化节奏，降低自动化特征；不承诺规避检测 |
| 时间窗 | 08:00–22:00（`Asia/Shanghai`，按账号） | 深夜禁止写操作；紧急任务需显式 `override_window` + 商户确认 + 审计 |
| 金额上限 | 单任务 / 单日 / 单月三级 | 见 6.4 与 11.3 |
| **边缘批处理窗** | 01:00–06:00 | **修订**：OCR 补算与模型批处理只在此窗口执行，与写操作时间窗天然错峰（§8.5.2） |
| **边缘资源上限** | `memory_headroom ≥ 1GB`、`cpu_oversubscribe ≤ 1.2`（仅解析类） | **修订**：任何时刻不得挤占浏览器任务所需内存，详见 §8.5.3 |

### 5.4 断电与重启后的队列恢复

1. 本地 WAL：每个**改写步骤提交前**写一条 intent（`task_id, step_seq, action, target, before_hash, at`），提交后写 outcome。
2. 重启后对 `running` 任务一律进入 `reconcile`：
   - 读页面当前值 → 与 `before_value` / `after_value` 比对；
   - 未变更 → 允许**一次**安全重试；
   - 已变更且符合期望 → 标记该步成功，继续后续；
   - 无法判定 → `needs_human`，附现场证据，**禁止盲目重试写操作**。
3. 租约：默认 120s，心跳续租 30s；租约过期后服务端不直接重派写任务，先置 `needs_human` 或等待设备对账上报。
4. 设备离线期间**不执行任何新写任务**（可继续本地已完成的上传重试）；恢复后先对账再拉新任务。
5. **修订（边缘计算层）**：边缘任务（OCR / 解析 / 模型）允许离线执行，但结果先入本地队列、联网后补报；重启后 `preempted` / `queued` 的边缘任务按 WAL 恢复，`running` 的边缘任务一律作废重跑（幂等，不产生副作用），不做「续跑」。模型下载与规则包更新的断点状态同样写 WAL（见 8.4.3）。

### 5.5 幂等与重复下发

- `idempotency_key = sha256(owner_user_id | jd_account_id | type | target_id | payload_version | 期望值摘要)`。
- 服务端唯一索引：`(env_id, idempotency_key, active_flag)`；重复创建返回已有任务（`200 + existing_task_id`），不新建。
- 重复投递同一 `cmd_id`：盒子本地表 `(cmd_id)` 去重，直接回 ack，不再执行。
- 任务重试次数按类型限制：读任务可重试 3 次；写任务最多 1 次「对账后重试」，之后必须人工。

---

## 6. 执行层设计（重点）

### 6.1 任务与步骤模型

任务模板（`task_templates`）定义：`type / version / risk_level / preconditions / steps[] / postconditions / rollback_plan / caps`。

步骤动作集（设计层枚举）：

| action | 用途 | 是否改写 | 必留痕 |
|---|---|---|---|
| `open` / `navigate` | 打开目标页 | 否 | URL |
| `wait_ready` | 等待关键元素/网络空闲 | 否 | 耗时 |
| `read` | 读取当前值 | 否 | 值 + 截图 |
| `click` / `select` / `fill` | 表单交互 | 否（中间态） | 元素 + 值 |
| `upload` | 上传图片 | 是 | 文件哈希 + 截图 |
| `submit` | 提交保存/发布 | **是** | 提交回执 + 截图 |
| `assert` | 断言改后值 | 否 | 值 |
| `await_review` | 进入审核等待 | 是（异步） | 状态 + 复查计划 |

任务 JSON（设计示例，非最终 schema）：

```json
{
  "type": "item_title",
  "risk_level": "R2",
  "auth_mode": "confirm",
  "target": {"shop_id": "10001234", "item_id": "10098765"},
  "payload": {"new_title": "…", "expected_old_title": "…"},
  "preconditions": [{"check": "login_state", "expect": "logged_in"}, {"check": "shop_match"}],
  "steps": [
    {"seq": 1, "action": "open", "page": "item_edit"},
    {"seq": 2, "action": "read", "field": "title", "save_as": "before_value"},
    {"seq": 3, "action": "assert", "field": "title", "equals": "$payload.expected_old_title"},
    {"seq": 4, "action": "fill", "field": "title", "value": "$payload.new_title"},
    {"seq": 5, "action": "submit"},
    {"seq": 6, "action": "assert", "field": "title", "equals": "$payload.new_title"},
    {"seq": 7, "action": "await_review"}
  ],
  "rollback": [{"action": "fill", "field": "title", "value": "$before_value"}, {"action": "submit"}]
}
```

**设计原则**：先读后写、写前断言、写后回读；任何前置断言不通过，**在改动发生前**终止。

### 6.2 选择器版本化与自愈

- 以「页面 + 语义字段」为键（`page_key = item_edit.title`），而不是裸 CSS。
- 每个键维护**有序候选列表**：`aria/role → 稳定 data-* → 语义文本 → CSS 路径`；命中即用。
- 版本化：`selector_profiles.version`，状态 `draft → canary（单环境）→ active`；每次变更记录作者、原因、成功率。
- 健康度：按步骤统计命中率/耗时/失败码；连续 N 次失败自动降级并告警。
- **自愈只在读操作自动生效**；写操作的自愈候选必须人工确认后才能进 `active`（避免「猜错元素导致改错字段」）。
- 页面改版后的处理：失败快速前置（`assert` 失败即停），产出 DOM 快照，交人工修选择器；**不允许**「模糊匹配兜底后继续提交」。

### 6.3 改前值 / 改后值 / 证据

每个改写步骤必须落：

| 项 | 内容 |
|---|---|
| before_value | 规范化后的当前值（文本/数值/图片哈希/选中项） |
| expected_value | 任务期望值 |
| after_value | 提交后回读值 |
| receipt | 平台返回的成功提示/跳转 URL/状态码 |
| screenshot | 元素截图 + 整页截图（提交前后各一张） |
| dom_snapshot | 脱敏 DOM（剔除 cookie、token、隐藏字段中的敏感值） |
| context | URL、选择器版本、步骤序号、耗时、agent 版本 |

存储：MinIO 私有桶，键前缀按 `jd_account_id/claim_id/task_id`；默认保留 90 天（写操作）/ 30 天（读操作），可按合同调整。

### 6.4 授权分级（R0–R3）

| 级别 | 典型任务 | 默认执行方式 | 硬约束 |
|---|---|---|---|
| R0 只读 | 采集、巡检、读取当前值 | 自动 | 无需确认 |
| R1 低风险写 | 推广时段调整、出价小幅调整（≤5% 且 ≤ 金额上限）、暂停计划 | 自动或确认（可按账号配置） | 超出幅度自动升级为 R3 |
| R2 中风险写 | 标题、描述、主图、关键词策略、创建**无预算**计划 | **默认人工确认** | 确认页必须展示改前/改后 diff；审核类需跟踪结果 |
| R3 资金类 | 预算调整、含预算的新建计划、大额出价（>5% 或超上限） | **强制双重确认**（商户 + 我方运营，可配置） | **不得配置为全自动**；单/日/月金额上限；失败不自动重试 |

补充规则：

- `auth_mode` 可配置，但**不得低于风险下限**（R2 最低 `confirm`，R3 最低 `dual_confirm`）。
- **修订（2026-11-17，边缘计算层）**：边缘算力（本地 OCR / 解析 / 小模型）**不得作为 R1–R3 的授权依据**。模型输出只能作为 payload 的建议值，必须由人确认或由服务端确定性规则判定；任何「模型认为可以执行」的结论都不构成放行条件（详见 8.1 硬边界 1、8.8 风险表第 1 行）。
- 同一账号连续失败 2 次 → 自动暂停写操作 24 小时（熔断），只保留 R0。
- 新账号前 7 天只允许 R1 及以下（爬坡期）【设计建议】。
- 商品**售价**修改不在本方案范围，仍按 AGENTS 禁令处理（第 10 节保留）。

### 6.5 半途失败矩阵（必须覆盖真实情况）

| 断点 | 现场判定 | 处理 | 是否自动重试 |
|---|---|---|---|
| 打开页面后、提交前崩溃 | 页面未提交，值未变 | 重新打开 → 断言 before → 从头执行 | 允许 1 次 |
| 点击提交后、回读前崩溃 | 未知是否生效 | 重新打开目标页 → 回读；等于新值=成功；等于旧值=重试；其他=人工 | 对账后至多 1 次 |
| 提交超时/网关错误 | 未知 | 同上，以回读为准 | 同上 |
| 多步骤部分生效（如改了 3 个字段中的 1 个） | 逐字段回读 | 能补齐则补齐（幂等）；不能则按 rollback_plan 逆序回滚；仍不行 → 人工 | 否 |
| 提交后进入审核 | 已提交成功 | 置 `submitted_pending_review`，按计划复查；审核驳回 → 人工 | 否 |
| 登录失效 | 页面跳登录 | 立即停止写操作，保留现场；重登后需重新断言 before 再决定 | 否 |
| 选择器失效 | 元素找不到 | 前置失败即停，产出 DOM，降级选择器健康度 | 否 |
| 设备断电/重启 | 见 5.4 | 对账后再决策 | 视对账结果 |
| 回滚失败 | 回读仍不符 | `rollback_failed` → 熔断该账号后续写任务，人工介入 | 否 |

**红线**：任何「不确定是否已生效」的写操作，**不得**直接重放；必须先读后判。

### 6.6 补偿与回滚

- 模板必须声明 `reversible` 与 `rollback_plan`；未声明回滚的写任务，默认视为「不可逆」，需要 R2/R3 确认。
- 回滚执行顺序：**逆序**；每步回滚后必须回读校验，校验通过才记为 `rolled_back`。
- 不可逆清单（设计层明确写死，不靠口头约定）：
  1. 已提交并审核通过的标题/描述/主图（可再改，但会触发新一轮审核，不视为「回滚成功」）；
  2. 已消耗的广告预算（只能止损，不可追回）；
  3. 已发布并被平台抓取的页面内容；
  4. 已删除且平台不提供恢复的计划/素材。
- 对不可逆项：任务确认页必须**显式二次提示**，并要求勾选「已知不可逆」。
- 回滚失败率纳入验收指标（第 11.4 节）。

### 6.7 人工接管

三种接管入口：

| 入口 | 使用者 | 能力 | 安全要求 |
|---|---|---|---|
| 商户后台接管 | 商户 | 查看步骤时间线、改前/改后、截图；选择「重试本步 / 跳过 / 中止 / 标记人工完成」 | 仅限自己 claim 的任务 |
| 运维远程接管 | 我方运维 | 实时截图流（2s/帧）+ 受控点击/输入（经签名指令下发） | 需工单授权 + 全程录屏/审计；`eval` 永不开放 |
| 现场接管（带屏 SKU） | 客户现场人员 | 本地 kiosk 页面查看与确认 | 仅限本机 |

接管后状态：`needs_human → running`（继续）或 `canceled`（中止）。接管过程的所有操作进审计。

### 6.8 审核类改动的闭环

标题/描述/主图等改动提交后可能进入平台审核，**「提交成功」不等于「业务生效」**：

1. 任务置 `submitted_pending_review`，记录提交回执与预计审核时长【待验证】。
2. `exec_verifications` 生成复查任务（如 T+2h / T+24h 各一次），读取审核状态。
3. 通过 → `succeeded`；驳回 → `needs_human`（附驳回原因截图与证据），可选择按驳回意见重提（新任务，走新确认）。
4. 审核期间同一目标字段**加锁**，禁止并发修改。

---

## 7. 本地常驻程序

### 7.1 进程模型与 systemd

```
systemd
├── datanexus-agent.service        常驻主进程（Node 20，ESM）
│     ├── 设备身份 / 云通道客户端（WSS + 长轮询兜底）
│     ├── 调度器（业务任务串行 + 边缘任务配额，租约，WAL）
│     ├── 环境管理器（profile / 生命周期 / 资源）
│     ├── 执行引擎（步骤执行、证据、对账）
│     ├── 采集适配器（复用 采集引擎）
│     ├── 边缘任务客户端（向 ocr / model 下单，持有资源令牌）
│     ├── 本地 API（127.0.0.1 + 每启动随机 token）
│     └── 子进程：Chromium（每环境独立进程组，最多 1 个活跃）
├── datanexus-ocr.service         新增：本地 OCR 常驻（Rust + ONNX Runtime CPU，Unix socket）
├── datanexus-model.service       新增（可选）：小模型运行时（cgroup 限额，空闲自动卸载）
├── datanexus-pair.service         仅配网期临时开启（局域网配对页，超时自动关）
└── datanexus-ota.timer            OTA 检查与安装（默认每日一次 + 手动触发）
```

- 专用系统用户 `datanexus`（无 sudo、无登录 shell）；`/var/lib/datanexus` 0700。
- 若采用有头模式：`xvfb.service` 作为依赖，`DISPLAY` 由配置注入（**必须**修掉引擎硬编码 `:99` 的问题）。
- **修订（边缘计算层）**：新增两个边缘单元，均为**可选依赖**——未安装时 agent 自动降级为「上云识别/不启用模型」，不得因此阻塞采集与执行（见 8.2.4 的 A/C 档）。

### 7.2 浏览器生命周期

| 事件 | 行为 |
|---|---|
| 任务开始 | 懒启动该环境 Chromium（persistent context），加载 profile |
| 空闲 | 默认 15 分钟关闭浏览器（保留 profile），释放内存 |
| 长任务 | 最大存活 6 小时，超时优雅关闭并重启（防内存泄漏） |
| 崩溃 | 3 次内重启（退避 2/5/10s）；超过则 env=`degraded`，告警 |
| 环境切换 | 关闭当前浏览器 → 清 page/cache → 启动下一个（全局并发 1） |
| 设备关机 | `SIGTERM` → 关闭浏览器 → flush profile → 退出（systemd `TimeoutStopSec`） |
| 僵尸清理 | 启动时按 `--user-data-dir` 精确清理残留进程（引擎已有 Linux `ps` 分支可复用） |

### 7.3 看门狗与自恢复

- systemd `WatchdogSec=60` + agent 内部 `sd_notify` 心跳；卡死自动重启。
- 内部健康检查：事件循环延迟、Chromium 响应（CDP `/json/version`）、磁盘水位、时钟偏差。
- **修订（边缘计算层）**：追加 `MemAvailable`、OCR socket 可用性、`datanexus-model` 加载状态与 cgroup 水位（`memory.current` vs `memory.max`）；任一项越线时按 §8.5.3 的 memguard 顺序卸载模型 → 关空闲浏览器 → 暂停准入。
- 连续 N 次启动失败 → 进入「安全模式」：只启动本地 API + 日志上报，等待远程指令。
- 磁盘水位 > 85%：停止启动新任务、清理过期证据与截图、告警。
- 时钟偏差 > 60s：拒绝执行写任务（避免日期/时段判断错误）。

### 7.4 日志与远程排障

- 结构化 JSON 日志：`ts, level, env_id, task_id, step_seq, event, code, msg`；journald + 本地滚动文件（单文件 50MB × 5）。
- 上报：批量 `POST /api/device/logs`（沿用现有 `client/logs` 的队列与失败重入队思路）。
- 远程排障指令（出站，无入站端口）：
  - `diag.logs`（时间范围 + env 过滤）
  - `diag.snapshot`（当前任务现场：截图 + DOM + 步骤表）
  - `diag.restart`（重启 agent / 浏览器）
  - `diag.selfcheck`（依赖库、字体、磁盘、时钟、网络）
- 一键诊断包：日志 + 配置（脱敏）+ 最近 3 个任务证据清单 + 依赖版本，上传 MinIO 供工单引用。
- **禁止**：把 sidecar 的 `eval`/任意点击暴露到网络；局域网配对页只提供固定动作（显示二维码、状态、触发一次自检）。

### 7.5 OTA 与回滚

- 发布物：`releases/<version>/`（agent + 引擎 + 选择器配置），`current` 为符号链接；保留最近 2 个版本。
- 清单：签名 manifest（Ed25519）+ 每个产物 sha256；盒子校验后才安装。
- 流程：下载到 staging → 校验 → 冒烟（`/health`、引擎自检、一次 R0 页面加载）→ 切换软链 → 重启 → 健康检查 60s → 失败自动切回上一版本。
- 灰度：按设备 cohort（内部 → 试点客户 → 全量）；服务端用 `min_agent_version` 门控任务下发。
- 断电保护：切换采用「先写新软链再原子 rename」，避免半更新状态；systemd 启动时校验软链有效性。
- 回滚保留数据：profile 与证据不随版本回滚（只回滚程序），避免用户登录态丢失。

### 7.6 开机自启与无人值守

- BIOS：来电自启（Power On after AC Loss）必须在出厂镜像中开启并写入资产检查项。
- systemd：`network-online.target` 之后启动；NTP 同步完成前不执行写任务。
- 首次开机：进入配网模式（有线优先 / 可选 Wi-Fi），局域网配对页有效期 30 分钟，超时关闭。
- 无人值守前提：登录态维持、二维码兜底（掉登录时平台告警 + 可选带屏展示）、OTA 可回滚、看门狗可自愈。
- **必须先修**：`jdlogin.js` 登录失效路径引用已删除的 `scheduler.js`/`registry.js`，否则「掉登录」后不会自动出码（第 9.5 节）。

---

## 8. 边缘计算层（2026-11-17 增补）

> **本章性质**：在原「设备与环境 / 平台鉴权 / 串行调度 / 执行层」四层之上，增补**算力供给层**。需求前提：盒子除采集与执行外，还承担**本地 OCR、文本解析、后续可选的轻量化小模型**。
> **与既有章节的关系**：本章**不新增业务主体、不改变归属与鉴权**（第 3、4 章不变）；只改变**资源调度模型**（修订 §5）、**本地进程模型**（修订 §7）与**授权依据边界**（补充 §6.4）。所有修订点集中在 8.10 汇总，正文相应位置同步标注。

### 8.0 结论与关键取舍

**判断：边缘计算层应当建，但必须限定为「确定性解析 + 短输出推理」，并接受「浏览器优先、模型让路」的资源次序。** 它能拿到的收益是：整页截图不必逐张上云、低延迟、断网可用、云端 AI 调用量与带宽下降；它带来的新风险是：多了一处「本地结论」可能与云端漂移，以及 CPU/内存与 Chromium 争抢导致采集超时或 OOM。

| # | 取舍 | 选择 | 理由 |
|---|---|---|---|
| 1 | 边缘职责 | 只做**确定性解析**与**短输出推理**；权威结构化结论、金额与风险判定、写操作授权仍在服务端与人 | 本地模型不可审计、不可回归复现，不能作为资金/审核类决策依据 |
| 2 | OCR 形态 | 独立常驻进程（Rust + ONNX Runtime CPU EP），**不塞进** Node agent 或 Chromium 进程 | 原生库崩溃不拖垮采集；避免 Node 侧加载 ONNX |
| 3 | 解析权责 | 本地产出「候选结构化」，服务端用**同一规则包复算**，一致才作为权威入库 | 漂移必须可被服务端独立发现与复现，而不是靠信任盒子 |
| 4 | 资源次序 | 浏览器任务仍全局串行且**优先级最高**；CPU 任务按配额受限并发，模型加载与 Chromium **互斥** | 一台盒子内存有限，OOM 的代价是整个环境不可用与登录态损坏 |
| 5 | 计费 | 本地算力**不计云端 AI 额度**，独立计量（是否收费、按什么单位收费待产品拍板） | 本地推理边际成本是电费与硬件折旧，不是 token，混进 `ai_quota_*` 会让 AI 账目失去成本语义 |

**本章需要拍板的点**（并入 §12.3）：硬件档位（16GB 还是 32GB，是否配 NPU）、小模型是否作为首期范围、计费模式与超额行为、本地 OCR 结果是否允许替代服务端归类。

### 8.1 职责边界

| 能力 | 运行位置 | 产出 | 权威性 |
|---|---|---|---|
| 页面采集（读） | 盒子 Chromium（既有采集引擎） | 页面文本 / 截图 | 以页面为准 |
| 页面写操作 | 盒子 Chromium（执行引擎） | 改动 + 证据 | 以回读为准（§6.3） |
| 图片 → 文本行 | 盒子本地 OCR | `lines[{text,box,score}]` | 识别结果，允许有错 |
| 文本 → 字段/表格 | 盒子本地解析 | 候选结构化 + 异常标记 | **候选**，服务端复算后才有权威性 |
| 页面归类 / 指标映射 / 汇总 | 服务端（`ocr_analyze` / `ocr_summary`，DeepSeek） | 入库结构化数据 | **权威** |
| 分类 / 抽取建议 / 短摘要 | 盒子本地小模型（可选） | 建议值、标签 | 仅建议，不得直接驱动写操作 |
| AI 报告 / 长文本 | 服务端 DeepSeek | 报告 | **权威** |

**硬边界（设计写死）**：

1. 本地模型输出**不得**触发 R1 及以上写操作；只能作为 payload 的建议值，仍须按 §6.4 走确认/双重确认。
2. 本地 OCR 与解析产物**不得**作为唯一数据来源入库；入库前必须经服务端复算或标记 `origin=device_local` 并进入复核队列（8.3）。
3. 本地**不得跨环境聚合**：OCR/解析结果按 `env_id` 隔离，禁止建立「全机知识库」或跨账号缓存。
4. 本地**不替代**长文本生成：AI 报告、经营分析仍走服务端模型与额度。
5. 本地中间产物（截图、识别文本、模型输入）**默认 24 小时清理**，不长期留存（合规）。

### 8.2 本地 OCR

#### 8.2.1 现状（已核实）

- `用户端/Windows桌面端/src-tauri/Cargo.toml:52` 依赖 `ppocr-rs = "0.7.3"`，但全仓库**无调用点**；`lib.rs:159-177` 仅有为链接而存在的 DML/CoreML no-op stub（注释说明运行时只用 CPU EP）。
- 模型文件在 `src-tauri/resources/ocr/`：`det.onnx` 9.9MB + `rec.onnx` 21.2MB + `rec_inference.yml` 0.15MB + `dict.txt` 0.09MB，合计 **29.8MB**。
- `tauri.conf.json` 的 `bundle.resources` 只列 `vc_redist.x64.exe` / `browser` / `node` / `playwright-sidecar`，`resources/ocr` **未随包分发**；`scripts/prepare-package.mjs` 也未复制 OCR 资源。
- 服务端链路（已核实）：`ocr_analysis.go` 的 `/api/analysis/ocr-analyze` 用 `deepseek-v4-flash-vision-exp`（传图）或 `deepseek-v4-flash`（传 DOM/文本）做**归类**，`ocr_summary.go` 做汇总入库——即「服务端 OCR」实际是**AI 归类**，不是文字识别。

#### 8.2.2 落位与接口

- **独立进程** `datanexus-ocr`（Rust 二进制，`ppocr-rs` + ONNX Runtime CPU EP），由 systemd 单元 `datanexus-ocr.service` 常驻，受 `MemoryMax` 约束（见 8.5.3）。
- 通信走**本地 Unix domain socket**（`/run/datanexus/ocr.sock`，权限 0600，属主 `datanexus`），不占 TCP 端口、不暴露到网络。
- 接口（本地，设计层）：

| 动作 | 入参 | 出参 |
|---|---|---|
| `POST /ocr` | `{image_ref 或 image_b64, mode: det+rec, lang: ch}` | `{lines:[{text,box,score}], model_version, elapsed_ms}` |
| `GET /health` | — | `{ok, model_loaded, mem_rss_mb}` |
| `GET /models` | — | 已加载模型与版本 |

- 图片以**文件路径**为主（agent 与 OCR 同机，避免 base64 大块拷贝）；跨进程只传路径 + 尺寸 + 哈希。
- 崩溃隔离：OCR 进程退出不影响 agent 与 Chromium；agent 侧按 §7.3 的退避策略重启，连续 3 次失败则该能力降级为 `unavailable`，任务回退到「上云识别」路径。

#### 8.2.3 触发方式（三种）

| 方式 | 触发点 | 用途 | 优先级 |
|---|---|---|---|
| 内联 | 采集流水线每页产出截图后立即识别 | 替代逐张 `imageBase64` 上云 | P3（可被抢占） |
| 校验 | 写操作 `submit` 后回读关键区域（审核状态、预算数字） | 快速发现异常并留证 | P1（不可抢占，见 8.5.3） |
| 补算 | 夜间 `01:00–06:00` 批量处理已上传截图 | 补历史数据、做双端比对 | P4（最低） |

调用链（固定）：采集/执行引擎 → **agent 内部边缘客户端**（持资源令牌、判定准入）→ `ocr.sock`。引擎**不得**直连 OCR socket，否则会绕过配额与互斥判定；Windows 客户端阶段由 agent（Tauri/Rust 侧）承担同一角色，保证调用语义一致。

#### 8.2.4 与服务端 OCR 链路并存（不冲突）

现有链路必须保持可用（Windows 客户端仍在用），盒子按三档路由：

| 档 | 条件 | 行为 | 服务端角色 |
|---|---|---|---|
| A（默认） | 常规采集 | 本地只做「图 → 文本行」，归类仍调 `ocr-analyze` 的**文本分支**（传 `texts`，不传 `imageBase64`） | 归类 + 入库（权威） |
| B（省额度） | 台账类固定版式页面，且规则包 `active` | 本地 OCR + 本地确定性解析直接产出结构化；服务端只做**抽样复算**，不调模型 | 复算 + 抽检 |
| C（离线降级） | 断网 / 服务端不可用 | 本地产出缓存为 `pending_review`，联网后上传并标 `origin=device_local` | 必复核后才入库 |

- **冲突裁决**：同页两档结果不一致时**一律以服务端为准**，并写 `parse_mismatch` 事件进入漂移监控（8.3）。
- **不改变现有语义**：`ocr_analyze` / `ocr_summary` 的请求/响应结构不变；只是 `imageBase64` 的使用频率下降。Windows 客户端行为零改动。

#### 8.2.5 Linux 依赖与体积

| 项 | 体积（估算/实测） | 说明 |
|---|---|---|
| `det.onnx` + `rec.onnx` + yml + dict | **29.8MB（已核实）** | 直接复用现有模型，不重训 |
| ONNX Runtime（CPU）动态库 | 10–15MB【估算】 | 需与 `ppocr-rs` 要求的 ORT 版本匹配；Linux 侧无 DML/CoreML stub 问题 |
| `datanexus-ocr` 二进制 | 5–10MB【估算】 | Rust 静态链接优先，减少系统依赖 |
| 系统库 | — | `libgomp1`、`libstdc++6`；与 Chromium 的依赖集重叠 |
| 中文字体（可选） | ~20MB | 仅当需要「截图文字渲染比对」时安装 Noto CJK；OCR 本身不需要 |

- 合计增量 **约 45–60MB**，远小于 Chromium（332MB）与 Node（88MB，均已核实）。
- 【推断】`ppocr-rs` 在 Linux x86_64 上可用，但本仓库从未在 Linux 编译过，需 E1 阶段实测（见 8.8）。

### 8.3 文本解析（本地确定性 / 服务端权威）

#### 8.3.1 分工

| 环节 | 本地承担 | 服务端保留 |
|---|---|---|
| 字段对齐 | label → value（按坐标/顺序/词典） | 指标归属到业务字段 |
| 表格抽取 | 行列切分、合并单元格兜底 | 跨页合并、口径换算 |
| 清洗 | 千分位、单位、百分比、日期归一、全半角 | 业务口径修正（如「昨日」对账日期） |
| 去重 | 同页重复行、重复表头 | 跨页/跨期去重 |
| 异常值 | **只标记**（越界、类型不符、环比超阈值） | 判定是否作废、是否告警 |
| 归类语义 | 不承担 | 承担（`ocr_analyze`） |

#### 8.3.2 防漂移机制（五条，缺一不可）

1. **规则单一来源**：解析规则包 `parse_rules` 是**声明式 JSON DSL**（字段路径 + 归一化函数名 + 约束），只允许白名单函数（`trim / to_number / to_percent / to_date / strip_unit` 等），**不允许写脚本**。规则由服务端维护、随 OTA 下发，盒子只读、不本地改。DSL 两端各实现解释器，因此必须配第 2 条的交叉测试。
2. **共用测试样例**：每条规则必须携带 `fixtures`（脱敏页面文本 + 期望结构化），盒子侧与服务端 CI 同跑；无 fixture 的规则**不允许**从 `canary` 升 `active`。
3. **版本号对齐**：每条本地结果上报版本三元组 `rule_version + parser_version + ocr_model_version`；服务端复算时版本不一致直接判「不可比」，不产生漂移告警（避免版本升级期误报）。
4. **回归校验**：服务端对本地结果做抽样复算（默认 5%），并对**金额 / 库存 / 转化率 / 预算**等关键字段做 100% 复算；不一致率超阈值（默认 0.5%）→ 该规则置 `suspect`、本地解析降级 A 档并告警。
5. **不一致处置**：写 `parse_mismatches`（规则键、版本、字段、本地值哈希、服务端值哈希、样例引用），三档处置：
   - 字段级：**以服务端为准**入库，本地值仅留档；
   - 规则级：同一规则连续 3 次不一致 → 停止本地解析该规则，回退服务端归类；
   - 任务级：若不一致字段被用作写操作前置断言（如改价前读当前预算）→ 任务立即 `needs_human`，禁止继续（呼应 §6.5「不确定不重放」）。

#### 8.3.3 与选择器版本化的类比

解析规则包与 §6.2 的 `selector_profiles` 采用同一形态：`draft → canary（单设备）→ active`，带成功率/不一致率指标、作者与变更原因；区别是解析规则的「自愈」**不存在**——规则只能人工发布，不允许运行时自动改写。

### 8.4 轻量化小模型（纯 CPU、4bit）

#### 8.4.1 可行性判断依据

判定标准不是参数量，而是**输出长度与容错度**：

| 任务 | 是否可行 | 约束 |
|---|---|---|
| 分类（页面类型 / 异常类型 / 意图） | ✅ | 输出 ≤16 token |
| 字段抽取（结构化 JSON） | ✅ | 输出 ≤200 token，必须带 schema 约束解码 |
| 短摘要（≤150 字） | ✅ | 输入 ≤2k token |
| 文案候选打分 / 重排 | ✅ | 不生成正文 |
| 长文报告、多轮对话 | ❌ | 交给服务端 DeepSeek |
| 数值计算 / 金额核算 | ❌ | 数值只能来自解析结果，模型算数不可信 |
| 图片理解 | ❌ | CPU 上不可行；由 OCR 替代 |

【推断】上述为通用工程判断，**未在目标硬件实测**；必须先做 8.8 的 E1 基准再定档。

#### 8.4.2 规格矩阵（内存 × NPU）

> 表中「能做什么」均为**估算**，前提是 4bit 量化、CPU 推理、短输出；实际吞吐需实测。

| 内存 | 无 NPU（CPU only） | 有 NPU（≥10 TOPS 且 Ubuntu 驱动/运行时可用） |
|---|---|---|
| 8GB | 0.5B–1.5B 分类/抽取可用（短输入、≤64 token 输出）；**与 Chromium 不可同时常驻**，只能二选一 | 1–3B 分类/抽取可用，可与 OCR 共存；仍不建议「浏览器 + 模型」并发 |
| 16GB | 1.5B–3B 短输出稳定；OCR 可常驻；Chromium 活跃时模型需卸载（8.5.3） | 3–7B 短输出可用，延迟受 NPU 内存带宽限制 |
| 32GB | 3B–7B 短输出稳定；可与 OCR + Chromium 共存（仍需限并发） | 7B–8B 短输出可用；可做多候选重排 |

#### 8.4.3 分发与更新

- **与 agent 版本解耦**：`models/<model_key>/<version>/{model.gguf, tokenizer/*, manifest.json}`，与 `releases/` 平级，`current` 软链。
- **体积（估算）**：0.5B 4bit ≈ 0.4GB；1.5B ≈ 1.0GB；3B ≈ 2.0GB；7B ≈ 4.5GB（含 tokenizer/元数据）。
- **增量下载**：按 64MB 分块，服务端提供块级清单（`blocks[]` + sha256），客户端只拉缺失块；模型更新只在后台低峰进行，不阻塞任务。
- **校验**：manifest 用与 §7.5 相同的 Ed25519 发布密钥签名 + 逐块 sha256 + 加载前整体校验。
- **断电续传**：写 `.part` + `blocks.done` 位图，重启后断点续传；整包校验失败重下（最多 2 次）后置 `model_unavailable` 并降级（不循环重试）。
- **灰度**：`desired-state` 下发 `model_binding`（按设备 cohort 绑不同版本），支持一键回退上一版本。

#### 8.4.4 与浏览器争抢内存的互斥策略

- 模型常驻进程 `datanexus-model`：独立 systemd 单元 + cgroup `MemoryHigh/MemoryMax`；空闲 `model_idle_unload_sec`（默认 600s）后卸载权重、只留进程壳。
- **硬规则（顺序不可颠倒）**：启动 Chromium 前，若 `MemAvailable < 模型常驻峰值 × 1.3` → 先卸载模型（等待卸载完成）再启动浏览器；**模型任务不得让浏览器排队**（浏览器优先）。
- **不并发**：模型任务与浏览器任务默认不同时执行；确需并发时由配额判定（8.5.2）显式放行，且必须通过压力测试。
- 每次加载/卸载写 `edge_events`（内存快照、耗时、触发原因），用于 OOM 复盘与容量规划。

### 8.5 资源感知调度（重点）

> **修订**：§5 原「设备全局并发 = 1」的表述，在引入 CPU/内存密集型任务后不再完整。修订为：**浏览器任务仍全局串行（并发 1），且默认与非浏览器 CPU 任务互斥；CPU 任务在配额允许时可受限并发。** §5 其余规则（DRR、限速、时间窗、租约、幂等）继续有效。

#### 8.5.1 资源模型

```
device_capacity = {
  cpu_cores,            # 物理核
  mem_total_mb,
  mem_reserved_mb: 1024,  # 系统 + agent + OCR 常驻
  disk_free_mb,
  npu: {present, tops, runtime}
}
allocation = { cpu_weight, mem_mb, browser_active, model_loaded }
```

任务资源画像 `resource_profile` **写进任务定义**（不靠运行时猜），字段：`cpu_weight / mem_peak_mb / io_class / needs_browser / preemptible`。

| 任务类 | cpu_weight | mem_peak_mb（估算） | 需浏览器 | 可抢占 |
|---|---|---|---|---|
| 采集 / 执行（单环境 Chromium） | 2 | 1200–2000 | 是 | 采集可（未到写步）；执行**不可** |
| 本地 OCR（单页） | 2 | 400–800 | 否 | 是 |
| 批量 OCR（夜间） | 2 | 同单页（串行） | 否 | 是 |
| 文本解析 | 1 | 100–200 | 否 | 是 |
| 小模型 1.5B 4bit | 4 | 2200–3000 | 否 | 是（按请求） |
| 小模型 3B 4bit | 6 | 3500–4500 | 否 | 是（按请求） |
| 小模型 7B 4bit | 8 | 6000–8000 | 否 | 是（按请求） |

> 实际取值 = 实测峰值 × 安全系数（默认 1.3），由 E1/E2 基准回填；上表为初始估算。

#### 8.5.2 配额与准入算法（方向）

准入判定 `admit(task)`，全部通过才派发，否则排队（不是拒绝）：

1. **内存硬闸门**：`mem_total − mem_reserved − allocated_mem − task.mem_peak ≥ 0`。
2. **浏览器互斥**：`task.needs_browser` 且模型已加载 → 先按 8.4.4 卸载；`!task.needs_browser` 且 `browser_active` 且剩余内存不足 → 排队到浏览器空闲回收（§7.2 的 15 分钟）。
3. **CPU**：`allocated_cpu_weight + task.cpu_weight ≤ cpu_cores × cpu_oversubscribe`（默认 1.0；仅对解析类允许 1.2）。
4. **磁盘**：`disk_free > 2GB` 且证据/模型缓存未超配额（§7.3 的 85% 水位规则沿用）。
5. **优先级**：`P0 > P1 > P2 > P3 > P4`（§5.2 增加 P4 = 夜间批处理）；P0 可抢占（8.5.3）。
6. **时间窗**：写操作仍限 08:00–22:00；OCR 补算与模型批处理限 01:00–06:00；两者不重叠，天然错峰。

公平性：DRR 由「按任务数计费」改为**按资源成本计费**（`deficit -= task.cost`，`cost ≈ cpu_weight × 预计时长`），避免大模型任务以 1 个任务的代价长期霸占队列。

#### 8.5.3 抢占与恢复语义

| 类别 | 任务 | 语义 |
|---|---|---|
| 可抢占 | 批量 OCR、解析、模型批处理、未到写步的采集 | 协作式让出（检查点），状态 `preempted` + 保留 `progress`，回队列头部并保留 DRR 补偿 |
| **不可抢占** | 写操作从首次 `fill/upload` 到 `submit`+回读完成、审核复查提交、资金类任务 | 不中断；宁可让 P0 等待，也不制造 §6.5 的不确定态 |

- **抢占方式**：只允许**协作式中断**（任务在检查点调用 `checkpoint()` 主动让出），**禁止 SIGKILL**（避免截图/文件半写）。
- **检查点粒度**：OCR 按页、解析按记录块（默认 200 条）、模型按单次请求（重跑幂等）。
- **恢复**：恢复时重新走 `admit()`，不保证立即执行；连续被抢占 3 次 → 降优先级一档并告警（防饿死）。
- **OOM 防护四层**：
  1. cgroup：`datanexus-model.service` 设 `MemoryMax`（8GB 机 3G / 16GB 机 6G / 32GB 机 12G）、`datanexus-ocr.service` 设 1G；
  2. Chromium 进程组设 `MemoryHigh`（**不设** `MemoryMax`，避免内核杀进程导致登录态损坏）；
  3. agent `memguard`：每 2s 采样，`MemAvailable < mem_reserved` 持续 30s → 卸载模型 → 关闭空闲浏览器 → 暂停新准入 → 告警；
  4. `oom_score_adj`：模型进程 −200（保护），Chromium 环境进程 +500（先牺牲，但受 `MemoryHigh` 软限约束）。
- **单任务硬超时**：`max_task_wall_sec`（默认 1800s），超时进入 `needs_human`（写任务）或 `failed`（读任务），不无限占用资源。

#### 8.5.4 默认配置（随 OTA 下发，可远程覆盖）

```toml
[scheduler]
browser_concurrency       = 1
cpu_task_concurrency      = 1        # 非浏览器 CPU 任务并发上限
cpu_oversubscribe         = 1.0      # 仅解析类可放宽到 1.2
mem_safety_factor         = 1.3
mem_headroom_mb           = 1024
preempt_enabled           = true
preempt_only_for          = ["P0"]
model_idle_unload_sec     = 600
max_task_wall_sec         = 1800
batch_window              = "01:00-06:00"
write_window              = "08:00-22:00"
```

### 8.6 计费口径

**已核实**：云端 AI 计量在 `ai_relay.go` 的 `checkAIQuota` 链路（`ai_quota_rules` → `ai_quota_accounts` → `ai_quota_transactions`，按 `BizModule` 扣减）；本地 OCR/解析/小模型**不经过该链路**，因此天然不消耗 AI 额度。

**设计**：

- 新增独立计量表 `edge_usage`：`device_id / env_id / claim_id / kind(ocr|parse|model) / units / duration_ms / ts`。
  - `units` 口径建议：OCR = 页数；parse = 记录条数；model = 请求数（`tokens_in/out` 仅作容量分析，**不作计费单位**）。
- 与现有套餐的衔接点（只写衔接，不定价）：`merchant_plans` / `page_permission_plans` 是权益来源；`edge_usage` 是计量来源；两者通过 `claim → user` 关联出「某商户本月边缘算力用量」。
- 三种候选口径（**需产品拍板**，本文不预设）：
  1. 含在页面/执行套餐内，按设备数或账号数打包（实现最简，重度用户可能成本倒挂）；
  2. 独立「边缘算力包」，按万次 OCR / 千次模型请求计量，超额降级（模型排队降为 P4 或禁用模型）；
  3. 混合：基础包含量 + 超出按量。
- **硬约束**：无论采用哪种口径，**不得**把本地算力写入 `ai_quota_accounts` / `ai_quota_transactions`（会破坏「云端 token 成本」语义）。若产品要求统一额度视图，只做**只读汇总展示**，底层账本分开。
- 超额行为必须显式定义（降级 or 拒绝），且**不得**因计费超额影响采集与执行主链路（采集是既有付费能力）。

### 8.7 硬件规格建议

负载构成（均为**估算**，待 E1/E2 实测修正）：单环境 Chromium 峰值 1.2–2.0GB；OCR 常驻 0.4–0.8GB；解析 <0.2GB；小模型见 8.4.2；系统 + agent 约 0.8–1.2GB。

| 档位 | 规格 | 能支撑的形态 | 为什么 |
|---|---|---|---|
| **最低可用** | 4C8T / **16GB** / 256GB SSD / 无 NPU | 多账号采集 + 执行（串行）+ 本地 OCR + 解析；小模型仅 0.5B–1.5B，且必须与浏览器互斥 | 8GB 在「Chromium 1.5G + OCR 0.6G + 系统 1G」后余量不足 1.3 安全系数，模型加载几乎必然触发卸载/排队；16GB 才留出可用余量 |
| **推荐** | 8C16T / **32GB** / 512GB SSD / 可选 NPU（≥10 TOPS，Ubuntu 驱动可用） | 上述 + 3B–7B 短输出模型常驻 + 夜间批量 OCR + 5–10 个账号 | 32GB 才能让「浏览器 + OCR + 3B 模型」共存；8 核保证 CPU 推理时浏览器仍可用；512GB 承载 profile（0.3–1GB/账号）+ 模型（≤5GB）+ 证据缓存 |

补充：

- 无风扇/低功耗机型不适合 7B 常驻（持续推理降频，实际吞吐远低于标称）。
- 若首期**不做小模型**，16GB 档即可满足「采集 + OCR + 解析」，不必为 NPU 付费。
- NPU 的收益取决于 Ubuntu 侧驱动与推理运行时成熟度【待验证】；在验证前，NPU 只能作为「推荐档可选」，不能写进最低规格。
- 硬件价格与 BOM 需采购侧报价，本文不给金额。

### 8.8 风险与验证

| 新增风险 | 影响 | 缓解 | 最小验证动作 |
|---|---|---|---|
| 模型误判影响写操作决策 | 改错标题/出价/预算 | 模型输出只作建议，不进入授权链（8.1）；关键字段必须来自解析 | 用 50 条历史任务回放，统计「模型建议 vs 人工最终值」一致率；<90% 则禁止模型参与 R1+ 建议 |
| 本地解析与服务端不一致 | 口径漂移、报表错误 | 8.3 五条机制 + 抽样复算 + 不一致率熔断 | 同一批 200 页样例双端解析逐字段比对，不一致率必须为 0 才允许规则转 `active` |
| CPU 抢占导致采集超时 | 采集失败率上升、任务超时 | 浏览器优先、不可抢占窗口、cgroup 限额、夜间批处理 | 在 16GB 机器上并发「Chromium 采集 + 3B 模型」，记录采集 P95 耗时与失败率，回归须 ≤ +10% |
| 模型加载 OOM | 整机环境不可用 | 8.4.4 互斥 + 8.5.3 cgroup/memguard | 连续 20 次「卸载模型 → 启动浏览器 → 加载模型」切换，0 次全局 OOM |
| 模型/规则包体积与更新失败 | 设备可用性、版本碎片 | 分块 + 签名 + 断点续传 + 回退 | 断网/断电各 5 次续传测试；校验失败必须回退上一版本且不循环重试 |
| 本地留存敏感数据 | 合规风险 | 24h 清理、按 env 隔离、目录 0700 | 任务结束后磁盘扫描：env 临时目录无残留截图/文本 |
| 本地算力被滥用 | 安全与合规 | 只跑签名包、无 shell、模型进程只读挂载、禁出外网 | 渗透检查：无法经本地 API 执行任意命令 |

**分阶段（与 §11.4 的 S1–S7 并行推进，不改变主路径）**

| 阶段 | 范围 | 验收标准 |
|---|---|---|
| E1 | 现有 Windows 客户端启用 `ppocr-rs` + 规则解析，服务端复算 | 200 页双端一致率 100%；OCR 单页 P95 < 1.5s【估算目标】；模型体积/依赖清单确认 |
| E2 | 盒子（16GB）接 OCR + 解析，纳入串行队列 | 7 天零 OOM；采集耗时回归 ≤ +10%；不一致率 < 0.5% |
| E3 | 盒子（32GB）接 1.5B/3B 短输出模型，仅做分类/抽取建议 | 建议采纳率 ≥90%；**写操作零次**由模型直接触发 |

### 8.9 数据模型与接口（增补）

**表（沿用 §3.2 前缀风格）**

| 表 | 前缀 | 关键字段 |
|---|---|---|
| `edge_jobs` | `edj_` | `device_id / env_id / jd_account_id / claim_id / kind / payload_ref / status / progress / priority / resource_profile / preempted_count / error_code` |
| `edge_results` | `edr_` | `job_id / kind / payload(本地结论) / rule_version / parser_version / ocr_model_version / model_key / model_version / confidence / origin / verified_by_server` |
| `parse_rules` | `prs_` | `key / version / dsl / fixtures_ref / status(draft、canary、active、suspect、deprecated) / mismatch_rate` |
| `parse_mismatches` | `pmm_` | `rule_key / rule_version / field / local_value_hash / server_value_hash / sample_ref / resolution` |
| `edge_models` | `edm_` | `model_key / version / quant / size_bytes / sha256 / min_mem_mb / chunks / status` |
| `edge_usage` | `edu_` | `device_id / env_id / claim_id / kind / units / duration_ms / ts` |
| `edge_events` | `eev_` | `device_id / kind(model_load、model_unload、oom_guard、preempt) / mem_snapshot / duration_ms / reason / ts` |

**接口与错误码**：边缘相关接口（`/api/device/edge/*`、`/api/admin/parse-rules/*`、`/api/admin/edge/*`、`/api/exec/edge/usage`）与 6 个新错误码已并入 §12.1 / §12.2，本节不重复列写。

### 8.10 对既有章节的修订点（汇总）

| 位置 | 原表述 | 修订 | 状态 |
|---|---|---|---|
| §0 | 系统分四层落地 | 增补「边缘计算层」为第五层（算力供给，不改权责） | 已改 |
| §1 | 范围与术语 | 范围纳入边缘计算层；新增「边缘任务 / 解析规则包 / 模型包」术语 | 已改 |
| §2.1 | 盒子拓扑只列采集/执行 | 增加 OCR / 解析 / 模型 worker 与资源配额 | 已改 |
| §5.1 | 设备全局并发 = 1 | 浏览器并发 1 不变；CPU 任务受限并发，默认与浏览器互斥 | 已改 |
| §5.2 | DRR 按任务计费 | 改为按资源成本计费，新增 P4 夜间批处理 | 已改 |
| §5.3 | 时间窗只覆盖写/读 | 新增边缘批处理窗（01:00–06:00）与边缘资源上限 | 已改 |
| §5.4 | 断电恢复只覆盖业务任务 | 补边缘任务恢复语义（作废重跑，不做续跑） | 已改 |
| §6.4 | 授权只看任务风险 | 补「模型输出不得作为授权依据」 | 已改 |
| §7.1 | 仅 agent + Chromium | 增 `datanexus-ocr.service` / `datanexus-model.service` | 已改 |
| §7.3 | 健康检查项 | 增 `MemAvailable`、cgroup 水位、模型加载状态 | 已改 |
| §9.2 / §9.3 | 新建项与真源树 | 增「边缘引擎」真源（Rust：OCR / 解析 / 模型运行时） | 已改 |
| §10.3 | 需同步修订文档清单 | 增边缘计算相关文档行 | 已改 |
| §11.4 | S1–S7 主路径 | 增「E1–E3 并行轨」引用（见 8.8） | 已改 |
| §12.1 / §12.2 / §12.3 | 接口 / 错误码 / 待验证 | 增边缘接口、错误码与待拍板项 | 已改 |

---

## 9. 与现有代码的衔接

### 9.1 可复用（不重写）

| 能力 | 位置 | 复用方式 |
|---|---|---|
| 采集执行器 / 页面脚本 / 日期过滤 | `采集引擎/src/{collector,scripts,datepicker}.js` | 作为依赖库调用；不改采集逻辑 |
| 扫码登录 / 保活 / profile | `采集引擎/src/{jdlogin,profile,sessions}.js` | 复用；执行层复用同一环境打开能力 |
| 类目探测 / 行业选择 | `采集引擎/src/{category_probe,industry_category,vc_pages}.js` | 复用 |
| 上报与平台鉴权 | `采集引擎/src/{platform,platform_api,report}.js` | 采集类任务复用；执行类新增上报适配 |
| sidecar 接口形态 | `用户端/Windows桌面端/sidecar/playwright-sidecar/src/server.js` | `/jd/*` `/browser/*` 语义沿用；新增 `/exec/*` |
| 生命周期参数 | `sidecar_manager.rs` | 就绪握手、探活、重启退避等参数直接沿用 |
| 心跳 / 日志 / 排期接口 | `client_sync.go`、`collect_flows.go` | 扩展设备维度字段，不重造 |
| 运行闸门 | `collect_page_runs.go` 的活跃窗口判定 | 执行任务复用同一「单账号活跃」思路 |

### 9.2 必须新建

| 模块 | 内容 | 归属 |
|---|---|---|
| 执行引擎 | 任务/步骤执行、选择器注册、证据、对账、回滚、审核复查 | **新真源**（见 9.3） |
| **边缘引擎** | **本地 OCR（Rust + `ppocr-rs`/ONNX Runtime）、规则解析 DSL 解释器、模型运行时与资源守卫** | **新真源**（见 9.3） |
| 调度器 | 设备级串行队列、DRR 公平、限速、时间窗、租约、幂等、**资源画像与配额准入** | 盒子 agent + 平台调度 |
| 本地常驻服务 | 设备身份、云通道、本地 API、看门狗、OTA | 盒子 agent |
| 平台设备域 | 设备注册/绑定、环境、认领、任务、证据、审计 | Go 平台后端 |
| **平台边缘域** | **规则包版本与灰度、模型包分发与签名、本地结果复算、漂移监控、边缘用量计量** | Go 平台后端 |
| 管理后台页面 | 设备/环境/认领/任务/选择器/**规则包/模型**/熔断 | 管理后台前端 |
| 商户端页面 | 认领、任务创建与确认、进度、接管入口、**边缘用量（只读）** | 用户 web 前端（执行模块） |

### 9.3 执行代码放在哪里（真源约束）

**决策：新建与 `采集引擎/` 平级的 `执行引擎/`（Node）与 `边缘引擎/`（Rust）作为各自唯一真源，采集引擎被它们依赖而不是被复制。**

```
采集引擎/                  # 既有真源：登录、profile、采集、上报
执行引擎/                  # 新真源：任务模板、步骤执行、选择器、证据、对账、回滚
  src/templates/           # 任务模板与风险级
  src/runner/              # 步骤执行器、断言、对账
  src/selectors/           # 选择器注册与健康度
  src/evidence/            # 截图/DOM/回执采集与脱敏
  src/rollback/            # 补偿与回滚
  scripts/sync-engine.mjs  # 同步到盒子 agent（未来也可同步到 Windows 客户端）
边缘引擎/                  # 新真源（Rust）：本地算力，不含业务写操作
  crates/ocr/              # ppocr-rs + ONNX Runtime CPU EP，Unix socket 服务
  crates/parser/           # 声明式规则 DSL 解释器（与服务端语义对齐）
  crates/model-runtime/    # 4bit 量化推理、内存守卫、按请求装载/卸载
  rules/                   # 规则包与 fixtures（由服务端发布，仓库内为测试基线）
  scripts/sync-engine.mjs  # 同步到盒子 agent 的 edge/ 目录
```

理由：

1. 采集真源的职责边界是「读」，把写操作塞进去会让采集回归测试无法覆盖写风险；把 Rust OCR 塞进 Node 真源同样会破坏构建链与依赖边界。
2. 执行能力将来也要在 Windows 客户端做阶段验证（第 11.4 节），必须有独立真源才能复用。
3. 与 AGENTS「真源唯一、消费端不改」的规则一致：新增两个真源 + 各自的同步脚本，而不是在消费端另写一套。
4. 边缘引擎不产出任何写操作，只产出「候选结构化 / 建议值」，因此可以独立灰度与回滚，不必与执行引擎同版本发布。

**共享底层**：浏览器启动、profile、登录、会话应由 `采集引擎` 导出为 API（如 `openEnvironment()`），执行引擎 import 使用；**禁止**复制一份 `jdlogin.js` 到执行引擎。

### 9.4 通道模型（新增第三通道）

| 通道 | 消费端 | 路径前缀 | 鉴权 | 归属来源 | 状态 |
|---|---|---|---|---|---|
| `merchant` | Windows 客户端 | `/api/collect-flow/*`、`/api/analysis/*` | 商户 token | 服务端从 token 解析 | 保持不变 |
| `uploads` | 上传密钥 | `/api/uploads/*` | `X-Upload-Key` | 密钥锁定 | 保持不变 |
| `device` | Linux 盒子 | `/api/device/*` | 设备签名 + 任务凭证 | `env → claim → user` 服务端解析 | **新增** |

`device` 通道硬规则：

- 请求体中的 `user_id`/`jd_account_id` 一律不参与授权，只做一致性校验。
- 采集与执行数据上传必须带 `env_id` + 任务凭证；无凭证的裸上报拒绝。
- 边缘计算的结果、用量与不一致上报同样**只走 `device` 通道**（`/api/device/edge/*`），不新增第四通道，也不得复用 `merchant` 通道（盒子不持有商户密钥）。
- 设备凭据泄露的影响面限制为「该设备」；支持一键吊销与重新注册。

### 9.5 需要同步修改的现有契约（设计层提示，不在本轮实施）

1. `jdlogin.js` 恢复/移除 `scheduler.js`、`registry.js` 依赖（否则无人值守掉登录不自愈）。
2. `DISPLAY=:99` 改为可配置（盒子可能用 `:0` 或无显示）。
3. sidecar 增加 `/exec/*` 接口（或由 agent 直接内置执行器，不经过 sidecar 进程）。
4. 引擎 `state.js` 的 `headless` 默认值与盒子配置显式对齐。
5. 采集上报增加 `env_id` 与 `claim_id` 归属字段（`device` 通道专用）。
6. **`ocr-analyze` 调用侧改为可传 `texts`**（本地 OCR 替代 `imageBase64` 时使用），服务端请求/响应结构保持兼容（见 8.2.4）。
7. **`tauri.conf.json` / `prepare-package.mjs` 的 OCR 资源清单**：Windows 侧若要启用本地 OCR，需把 `resources/ocr` 纳入 `bundle.resources`（当前未纳入，已核实）；盒子侧由边缘引擎的发布清单承载。

---

## 10. 规则修订建议（AGENTS.md 可替换原文，待确认）

> 本节只给出**可直接替换的条款原文**，本轮**不修改** `AGENTS.md`。

### 10.1 替换「保留不变」中关于 RPA 的句子

**原文（现行）**

> **保留不变**：采集范围仍限于京东商家后台（**不扩展**淘宝 / 天猫 / 拼多多）；**不引入 RPA 自动运营（改价 / 回评）**；客户端保留本机 IP 与本机登录态这一风控优势，**不得把客户端采集经服务器中转**。

**建议替换为**

> **保留不变**：采集范围仍限于京东商家后台（**不扩展**淘宝 / 天猫 / 拼多多）；客户端与客户侧设备保留本机 IP 与本机登录态这一风控优势，**不得把采集与执行经服务器中转**。
>
> **写操作分级授权约定（2026-11-17 修订，替代原「不引入 RPA 自动运营」表述，待确认后生效）**：允许在**客户侧设备**上对京东商家后台执行写操作，但必须同时满足：
> ① **风险分级**：R0 只读（采集 / 巡检）自动执行；R1 低风险写（推广时段、≤5% 且不超上限的出价调整、暂停计划）可自动或需确认；R2 中风险写（标题 / 描述 / 主图、关键词策略、无预算的新建计划）默认人工确认；R3 资金类（预算调整、含预算的新建计划、大额出价）**强制双重确认**，**不得配置为全自动**。
> ② **强制留痕**：每个改写步骤必须记录改前值、改后值、页面截图、DOM 快照与提交回执，按 `jd_account_id + claim_id` 隔离存储，写操作证据默认保留 90 天。
> ③ **失败即停**：不可逆步骤失败必须进入人工接管，**禁止自动重试写操作**；回滚必须回读校验，回滚失败即熔断该账号后续写任务。
> ④ **权限边界**：写操作只允许作用于客户已绑定店铺、且已被该商户认领的京东账号；服务端按 `user_id + jd_account_id + claim_id` 三重校验；客户侧设备不得持有商户密钥或刷新令牌。
> ⑤ **禁止项**：商品售价批量修改、批量刷改、跨账号复制指令执行、回评 / 刷单 / 虚假交易、绕过平台审核的规避性操作、在服务器侧运行浏览器或代持京东登录态。

### 10.2 新增「多账号承载边界」条款

> **多账号承载边界（2026-11-17 新增，待确认）**：允许**客户侧**采集 / 执行设备同时承载多个京东账号，不设账号数量硬上限；但必须满足：
> ① **一账号一环境**：独立 profile、独立浏览器上下文、独立页面数据 / 执行记录 / 日志，物理隔离，任一资源不得跨环境可见；
> ② **全局串行**：单设备同一时刻只执行一个任务，采集与写操作共用一条队列，默认并发 1；
> ③ **认领鉴权**：账号须由商户认领后方可下发指令与查看数据，跨商户不可见；解绑后按认领时间片隔离历史数据；
> ④ **禁止服务器承载**：不得在本方服务器上运行浏览器、代持登录态，或建设多账号采集农场；
> ⑤ **全程留痕**：设备注册、环境创建、认领、解绑、环境销毁均写审计日志。
> **仍禁止**：同一店铺被多个商户同时写操作、服务器侧多账户采集、回评 / 刷单 / 虚假交易。

### 10.3 其他需同步修订的文档位置

| 文档 | 位置 | 修订内容 |
|---|---|---|
| `AGENTS.md` | §1「采集引擎统一约定」最后一条 | 替换为 10.1、追加 10.2 |
| `AGENTS.md` | §1「上报通道（多通道）」表格 | 新增 `device` 行：路径 `/api/device/*`、设备签名 + 任务凭证、归属由 `env → claim` 服务端解析 |
| `AGENTS.md` | §1「采集引擎真源内不得出现具体接口路径字符串」 | 补充「执行引擎同受此约束，只允许逻辑接口名」 |
| `AGENTS.md` | §2「跨模块对应关系」 | 新增 `执行引擎/` 与 `边缘引擎/` 真源与消费端说明 |
| `AGENTS.md` | §3「技术栈速查」 | 新增「执行引擎」小节（Node + Playwright，复用采集底座）；新增「边缘引擎」小节（Rust：`ppocr-rs` + ONNX Runtime CPU / 规则解析 / 4bit 模型运行时） |
| `AGENTS.md` | §4「常用命令」 | 新增 `cd 执行引擎; node scripts/sync-engine.mjs`、`cd 边缘引擎; ./scripts/sync-engine.sh` |
| `AGENTS.md` | §7「当前开发状态」 | 新增盒子 / 执行层 / 边缘计算状态行 |
| `AGENTS.md` | §8 自检清单第 8 条 | 由「是否重新引入 RPA 自动运营（改价/回评）」改为「写操作是否按 R0–R3 授权、是否留痕、是否禁止自动重试与服务器承载」 |
| `AGENTS.md` | §8 自检清单（新增一条） | 「边缘解析产物是否上送服务端复算？本地模型输出是否被误用为写操作授权依据？」【待确认，与 10.1 条款一并生效】 |
| `AGENTS.md` | §1「OCR」口径 | 由「纯 Rust `ppocr-rs`（模型在 `src-tauri/resources/ocr/`）」补充「当前无调用点、未随包；盒子侧由边缘引擎承载，模型纳入发布清单与校验」 |
| `文档/Playwright桌面端Sidecar落地方案.md` | 新增章节 | 设备通道、执行层与 sidecar 的边界 |
| `文档/京东采集命令协议与Sidecar接口规范.md` | 文首 | 标注「历史协议」，新增 `device` 通道与执行任务章节（或另立新文档并互链） |
| `文档/发布签名与自动更新配置.md` | 新增章节 | Linux 盒子 OTA（A/B、签名 manifest、回滚）；模型包分块签名与断点续传 |
| `文档/开发测试阶段运行设计.md` | 新增章节 | 写操作验证环境、测试账号、风控观察口径；边缘解析双端比对环境 |
| `文档/AI模型中转系统详细设计.md`、`文档/套餐计费与AI额度系统详细设计.md` | 新增章节 | 边缘算力独立计量 `edge_usage`，明确「不计入 `ai_quota_*`」；计费口径待产品拍板 |
| `文档/AI数据底座与知识库系统详细设计.md` | 新增章节 | 本地解析结果的来源标记 `origin=device_local` 与复核状态 |
| `文档/运营数据精简入库系统详细设计.md` | 新增章节 | 入库前的服务端复算与 `parse_mismatch` 处置 |
| `文档/当前基线与历史文档说明.md`、`文档/00-阅读导航.md` | 索引 | 登记本文与可行性评估 |
| `文档/服务器无头浏览器采集服务多账户与密钥体系详细设计.md` | 文首 | 明确标注「历史、不可复用」，避免被误认为本方案依据 |

---

## 11. 风险与分级落地

### 11.1 京东侧关联判定风险（一机多号的核心风险）

【推断】同一设备指纹 + 同一出口 IP 下的多个京东账号，本身就是一个强关联信号；即使 profile 物理隔离，也无法改变网络与硬件层面的共性。**这是本方案无法通过工程设计消除的残余风险。**

可做的缓解（不承诺规避）：

1. 任务全局串行 + 随机间隔，避免「多账号同时动作」的机器特征。
2. 每账号独立配额与时间窗错峰，避免同一分钟批量操作。
3. 禁止跨账号复制同一指令/同一文案（payload 级去重与差异提示）。
4. 单盒账号数软阈值告警（默认 5，可配，不阻断），超过时提示「建议拆机」。
5. 提供「按账号拆机迁移」能力：环境可导出到另一台盒子（需重新登录验证）。
6. 优先走官方开放平台 API（若可用），UI 自动化只做 API 未覆盖项【待验证】。

### 11.2 账号处置与责任划分

| 情形 | 检测 | 处置 | 责任建议 |
|---|---|---|---|
| 登录态失效 / 需二次验证 | 环境 `needs_verify` | 立即暂停该账号所有任务，保留现场证据，通知商户 | 工具提供方不承诺账号不受限；合同明确「客户授权操作」 |
| 平台警告 / 功能限制 | 页面文案识别 + 人工确认 | 熔断该账号 24h；输出证据包 | 按操作归属（谁确认谁负责）划分 |
| 账号被封禁 | 登录/后台不可用 | 停止该环境，保护证据，协助申诉 | 需法务与商务口径，建议单列条款 |
| 误改导致经营损失 | 任务证据 + diff | 回滚（若可逆）+ 人工处理 | R2/R3 均有人工确认记录，按确认链定责 |

### 11.3 资金类操作（广告预算）风控

- **强制双重确认**：商户确认 + 我方运营确认（可按客户白名单放宽为单确认，但不得自动）。
- **金额三级上限**：单任务 / 单日 / 单月；超限直接拒绝，不进入排队。
- **改前校验**：读取当前预算与余额；改后回读；差异超阈值立即熔断。
- **不可逆提示**：已消耗预算不可追回，确认页必须显式展示。
- **对账**：每日生成资金类操作台账（账号、任务、改前/改后、操作人、确认人），供财务核对。
- **紧急停止**：管理后台一键暂停某账号/某设备/全部资金类任务；在途任务到安全点停止。

### 11.4 分阶段路径与验收标准

> 原则：**先在 Windows 客户端验证写操作，再扩多账号，最后上盒子**；每一阶段不达标不进入下一阶段。

| 阶段 | 范围 | 周期（建议） | 验收标准（全部满足） |
|---|---|---|---|
| S1 | Windows 客户端，单账号，R1 写（推广时段、≤5% 出价） | 4 周 | 100 个任务成功率 ≥95%；0 次非预期改动；证据完整率 100%；无京东验证挑战；回滚演练通过 |
| S2 | 单账号，R2 写（标题/描述/主图）+ 审核闭环 | 4–6 周 | 50 个任务；审核状态可追踪率 100%；人工接管中位时长 <15 分钟；0 次未确认发布 |
| S3 | 单账号，R3（预算/大额出价）+ 双重确认 + 上限 | 4 周 | 20 个任务；0 次超限；资金台账与后台可对账；回滚/止损演练通过 |
| S4 | Windows 客户端**多账号（3 个）**同机串行 | 2–3 周 | 隔离测试 100% 通过；无跨账号数据可见；京东侧验证挑战不高于单账号基线 |
| S5 | Linux 盒子单账号（依赖可行性评估的 P0/P1 结论） | 3–4 周 | 7 天采集稳定；20 个写任务成功率 ≥95%；OTA 回滚演练通过 |
| S6 | 盒子多账号 + 云端下发，5 台/10 账号灰度 | 4–6 周 | 任务成功率 ≥95%；跨租户越权测试 0 失败；熔断 <60s 生效；单机资源稳定（CPU/内存/磁盘） |
| S7 | 规模化 | — | 按 S6 指标持续 4 周无回退 |

> **修订（2026-11-17，边缘计算层）**：边缘计算不进入上述主路径，作为**并行轨 E1–E3**推进（定义与验收见 §8.8）。约束：E2（盒子接 OCR + 解析）不得早于 S5；E3（小模型）不得早于 S6；边缘轨的任何阶段都不构成主路径的准入门槛，也不得因边缘任务导致 S1–S7 任一验收指标回退。

### 11.5 「不建议继续」判据

出现任一条，应停止扩量并回到上一阶段：

1. 任一账号因我方操作被平台处罚/限制（可归因）。
2. 出现跨环境/跨商户数据可见（哪怕一次）。
3. R3 任务发生任何一次未确认执行，或金额超限未被拦截。
4. 写任务成功率连续 2 周 <90%，或回滚失败率 >2%。
5. 选择器失效导致**改错字段**（而非仅失败）发生一次。
6. 京东侧验证挑战率随账号数线性上升，且拆机也无法缓解。
7. 官方 API 明确禁止此类自动化，或平台协议明令禁止。
8. 单盒多账号的边际成本（人力+风险）高于拆机成本。

---

## 12. 附录

### 12.1 接口草案（设计层，路径沿用现有 `/api` 风格）

| 方向 | 接口 | 说明 |
|---|---|---|
| 设备 | `POST /api/device/register` | 出厂注册，上传公钥 |
| 设备 | `POST /api/device/heartbeat` | 资源、版本、时钟偏差、环境状态摘要 |
| 设备 | `POST /api/device/provision/start` / `cancel` | 进入/退出配对模式（限时、单会话） |
| 设备 | `GET /api/device/desired-state` | 期望状态（启用账号、配额、时间窗、版本门控） |
| 设备 | `POST /api/device/envs` | 登记环境（账号脱敏信息 + 店铺列表） |
| 设备 | `POST /api/device/tasks/next?wait=25` | 长轮询取任务（WS 断线兜底） |
| 设备 | `POST /api/device/tasks/{id}/lease` / `renew` / `release` | 租约 |
| 设备 | `POST /api/device/tasks/{id}/steps` | 步骤进度与前后值 |
| 设备 | `POST /api/device/tasks/{id}/evidence` | 证据上传（任务凭证） |
| 设备 | `POST /api/device/tasks/{id}/finish` | 终态 + 对账结果 |
| 设备 | `POST /api/device/logs` | 日志批量 |
| 商户 | `GET /api/exec/devices` | 当前用户被授权使用的设备 |
| 商户 | `POST /api/exec/devices/{id}/provision` | 发起接号（进入配对模式，取二维码） |
| 商户 | `POST /api/exec/accounts/{id}/claim` / `release` | 认领 / 解绑 |
| 商户 | `POST /api/exec/tasks` / `GET /api/exec/tasks` | 创建 / 查询 |
| 商户 | `POST /api/exec/tasks/{id}/confirm` / `cancel` / `takeover` | 确认 / 取消 / 接管 |
| 商户 | `GET /api/exec/evidence/{id}` | 短时签名 URL |
| 管理 | `POST /api/admin/devices/{id}/disable` | 熔断设备 |
| 管理 | `POST /api/admin/accounts/{id}/suspend` | 暂停账号 |
| 管理 | `POST /api/admin/selectors/{key}/promote` | 选择器上线（含 canary 结果） |
| 设备（边缘） | `POST /api/device/edge/jobs/next?wait=25` | 按资源画像过滤取边缘任务 |
| 设备（边缘） | `POST /api/device/edge/jobs/{id}/progress` / `finish` | 进度/终态（含 `preempted`） |
| 设备（边缘） | `POST /api/device/edge/results` | 本地 OCR/解析/模型结果（必带 `rule_version + parser_version + ocr_model_version`） |
| 设备（边缘） | `POST /api/device/edge/mismatches` | 本地与服务端复算不一致上报 |
| 设备（边缘） | `GET /api/device/edge/models` | desired 模型绑定（含分块清单） |
| 设备（边缘） | `POST /api/device/edge/usage` | 边缘用量上报（批量） |
| 管理（边缘） | `POST /api/admin/parse-rules/{key}/promote` / `suspect` | 规则包灰度上线 / 标记可疑 |
| 管理（边缘） | `POST /api/admin/edge/models/{key}/publish` | 模型包发布与 cohort 绑定 |
| 管理（边缘） | `GET /api/admin/edge/mismatches` | 漂移监控看板数据 |
| 商户（边缘） | `GET /api/exec/edge/usage` | 本地算力用量（只读） |

### 12.2 状态码（业务错误码）

`ACCOUNT_NOT_CLAIMED` / `CLAIM_CONFLICT` / `SHOP_NOT_BOUND` / `NO_PAGE_PERMISSION` / `TASK_STATE_INVALID` / `LEASE_LOST` / `IDEMPOTENT_REPLAY` / `RISK_CONFIRM_REQUIRED` / `CAP_EXCEEDED` / `OUTSIDE_TIME_WINDOW` / `CLOCK_SKEW` / `SELECTOR_UNHEALTHY` / `NEEDS_HUMAN` / `ROLLBACK_FAILED` / **`EDGE_MODEL_UNAVAILABLE` / `EDGE_OOM_GUARD` / `EDGE_PREEMPTED` / `RULE_VERSION_MISMATCH` / `PARSE_MISMATCH` / `EDGE_RESOURCE_DENIED`**。

### 12.3 待验证 / 待拍板清单

**外部事实（待验证）**

1. 京东对「同设备多账号」的判定阈值与处置方式。
2. 广告（京准通）、商品（标题/主图/描述）是否有可用的官方开放平台 API 及授权门槛。
3. 标题/描述/主图的审核时长与驳回规则。
4. 商家后台页面结构与选择器稳定性、是否存在反自动化脚本。
5. 京东商家账号的并发登录/设备数量限制。
6. `ppocr-rs` + ONNX Runtime 在 Ubuntu x86_64 的编译/运行可用性与实际精度（仓库从未在 Linux 编译过）。
7. 目标硬件上 0.5B/1.5B/3B/7B 4bit 的实际内存峰值与吞吐（决定 8.4.2 矩阵是否成立）。
8. NPU 在 Ubuntu 下的驱动与推理运行时成熟度（决定能否写入推荐档）。

**需用户拍板**

1. 多账号软阈值默认值（建议 5，仅告警）。
2. R3 是否允许「商户单方确认」。
3. 认领冲突裁决规则（多店铺分属不同商户）。
4. 账号被处置的责任与赔偿口径。
5. 第 10 节两条 AGENTS 修订条款是否按原文生效。
6. 是否将「官方 API 优先」写入产品原则（会影响执行层投入方向）。
7. 设备归属与授权模型：盒子是我方租赁还是客户自购？多商户共用一台盒子时由谁发放 `device_grants`、是否允许跨主体共享同一台设备。
8. **硬件档位**：最低可用 16GB / 推荐 32GB 是否作为采购口径；是否接受「无 NPU 也能跑」的首期形态（见 8.7）。
9. **小模型是否首期范围**：先做 OCR + 解析（E1/E2），还是同步投入小模型（E3）。
10. **计费口径**：本地算力是否收费、按什么单位（页/记录/请求）、超额是降级还是拒绝（见 8.6）。
11. **本地 OCR 是否可替代服务端归类**：A 档（本地识别 + 云端归类）为默认，是否允许对固定版式页面直接走 B 档。

---

> 本文只做设计。进入实现前需要：① 第 10 节条款确认并更新 `AGENTS.md`；② 先修 `jdlogin.js` 的失效依赖；③ 按第 11.4 节从 S1 开始，不允许跳级直接做盒子多账号写操作；④ 边缘计算按 8.8 的 E1 起步，先验证 OCR 与解析的双端一致性，再谈小模型。
