# AGENTS.md · 数联千机（DataNexus）

> 本文件供 AI 编码助手在本仓库工作时参考。请在动手改动前先通读，避免重复造轮子或破坏跨模块约定。
> **详细方案一律放 `文档/`**：本文件只保留高层约束、目录说明与文档索引（2026-10-14 精简整理，已剔除全部已作废的历史约定）。

---

## 1. 项目定位

面向京东电商商家的 AI 赋能平台。根目录下分为 **`用户端/`** 与 **`运营后台/`** 两个一级子目录，子模块名**不使用数字前缀**。

| 模块 | 目录 | 说明 |
|---|---|---|
| Windows 桌面端 | `用户端/Windows桌面端/` | Tauri 2 客户端；内置 Playwright sidecar 自动获取京东店铺数据并上传平台入库——**当前唯一采集通道** |
| 采集引擎（真源） | `采集引擎/` | Node ESM 包 `datanexus-collect-engine`；两端共用的采集实现，**唯一真源，禁止在消费端直接修改** |
| 用户 web 前端 | `用户端/用户web前端/` | 客户前台操作入口（落地页 + 登录 + 业务应用） |
| 行业数据定制桌面端 | `用户端/行业数据定制/` | 独立业务线（行业平台）前端，配套 `运营后台/行业数据后端/` |
| Go 平台后端 | `运营后台/Go平台后端/` | 主平台后端（Go，`:8080`） |
| 管理后台前端 | `运营后台/管理后台前端/` | 内部运营管理端（Vue 3 + Arco Design Pro） |
| 行业数据后端 | `运营后台/行业数据后端/` | 独立业务线（行业平台）后端（Go，`:8082`） |
| 品牌资源 / 文档 | `品牌资源/`、`文档/` | logo 等设计资产（**只读**）；设计与计划文档 |

> **内部开发名称约定（2026-08）**：本仓库包含两套独立的前后端配套项目，沟通、文档、提交信息统一使用：
>
> | 内部名称 | 简称 | 前端 | 后端 |
> |---|---|---|---|
> | **AI 分析项目** | **AI 平台** | `用户端/用户web前端/` | `运营后台/Go平台后端/` |
> | **行业数据定制项目** | **行业平台** | `用户端/行业数据定制/` | `运营后台/行业数据后端/` |
>
> 两套项目**前后端各自独立配套、互不混用**：AI 平台前端只请求 Go 平台后端（`/api/...`），行业平台前端只请求行业数据后端（经 `:8082` 或 nginx 反代）。功能可在两套后端间复刻，但**不得跨后端代理或混用密钥/库表/命令通道**。

### 现行业务约定

> **账号与用户数据模型（2026-06）**：平台统一以 **用户** 为唯一业务主体，`用户 = 商户 = 店铺集合`；数据库建模、接口命名、页面交互、统计口径、权限判断一律围绕 `user_id` 展开。每个商户**只有一个登录账号**，不存在子账号 / 成员账号 / 多账号协作 / 成员角色分配——禁止引入 `merchant_admin` / `merchant_operator` / `merchant_viewer`、成员管理、`user_shop_permissions` 一类多账号设计，也不要再新增「用户标签 / 商户标签 / 店铺标签」治理页来重建旧多主体模型。资料默认由用户在客户端自行维护并同步，管理后台只做展示、检索、核对与异常排查。
>
> **用户行业绑定（2026-08-22）**：行业数据功能支持「**行业 + 细分行业**」两级参数，让 AI 生成行业数据更精准。独立表 `user_industry_bindings`，一个用户一条绑定（`user_id` UNIQUE），含 `sub_industry VARCHAR(100) NOT NULL DEFAULT ''`（空 = 未设置；老库由 `storage.go` 的 `addColumnIfMissing` 启动时自动补列）。**双端可设置**：用户侧 `用户端/用户web前端/src/pages/IndustryData.tsx`；管理后台 `运营后台/管理后台前端/arco-design-pro-vite/src/views/admin/merchant/list.vue`（行业列编辑抽屉）——二者写同一 `sub_industry` 字段。接口：用户侧 `POST /api/industry/bind`（body `{industryCode, industryName?, subIndustry?}`）；管理后台 `PUT /api/admin/industry-bindings/{userId}`。AI 侧在 `industry_data.go` 的 `buildIndustryUserPrompt` 末尾单独追加「【细分行业】」段落（不依赖模板占位符数，避免 `%!(EXTRA)` 报错）。
>
> **页面权限套餐（2026-08-21）**：模型为「**套餐 = 页面访问权限组**」。独立建表 `page_permission_plans`（`id` 前缀 `ppp_`，`page_ids` 存 JSON），**不复用** AI 额度套餐 `plan_definitions` / `merchant_plans`；`merchant_users` 追加 `page_perm_plan_id`（空 = 未绑定）。页面权限目录来自 `pagePermissionCatalog()`（`page_permissions.go`，叶子节点即可授权）。更换套餐时以套餐 `page_ids` **全量覆盖**该用户 `user_page_permissions`（复用 `saveUserPageIDs`）；解除套餐仅解绑、不改动已配置权限。套餐更换与手动配置**双通道并存**、互不覆盖；套餐删除前须无用户绑定，停用套餐可解绑但不允许继续绑定新用户。

> **采集引擎统一约定（2026-09-27，最高优先级）**：采集技术路线统一为 **Node.js + Playwright**，采用「**单一引擎真源 + 多端消费**」架构。
> - **真源**：顶层 `采集引擎/`（Node ESM 包 `datanexus-collect-engine`），存放两端共用实现（`collector` / `scripts` / `datepicker` / `jdlogin` / `profile` / `sessions` / `report` / `platform` / `platform_api` / `util` / `state` / `config` 等）。**采集逻辑只允许在真源处修改**；消费端内的同名文件是同步生成的副本，带「自动生成，勿改」头注释。
> - **消费端**：客户端采集 sidecar `用户端/Windows桌面端/sidecar/playwright-sidecar/`（Windows 原生，`headless:false` 真窗口，用户在本机完成京东扫码登录）。`scripts/sync-engine.mjs` 在构建/启动前把真源同步到消费端 `engine/`。
>   ⚠️ 客户端 sidecar **不得放回 `src-tauri/` 内**：`tauri dev` 监听整个 `src-tauri` 树，任何改动都会触发 Rust 全量重编译并重启应用（实测约 45 秒/次，`.taurignore` 在该版本不生效）。sidecar 自身热重启由 `scripts/dev.mjs`（`node --watch`）负责。
>   ⚠️ 发布包另有一份**手工同步**的副本 `用户端/Windows桌面端/src-tauri/resources/playwright-sidecar/`（`engine/` + `src/`，经 `tauri.conf.json` bundle.resources 打进安装包）——改 sidecar `src/` 或引擎后，需连同这份一起更新，否则发布版是旧代码。
>   ⚠️ **不可与 `tauri dev` 并发执行 `tauri build`**（2026-10-18 实测）：该副本位于 `src-tauri` 内，`prepare-package.mjs` 会向其写入 `node_modules` 等数千文件，而 `tauri dev` 监听整个 `src-tauri` 树 → 触发连环「Rebuilding application」（实测把运行中的应用反复重启、并互相争抢 cargo 锁）。打包前先停掉 dev 客户端。
> - **客户端 sidecar 形态**：Tauri 主程序负责生命周期（spawn / 健康检查 / 崩溃重启 / 退出清理），经本地 HTTP（仅监听 `127.0.0.1`，端口由主程序控制 + `x-sidecar-token` 校验）下发任务并转发日志；Rust 层保留本地 SQLite 暂存与平台上传能力，但**浏览器与采集动作全部在 sidecar 内完成**，Rust 侧不再驱动浏览器。
> - **内置浏览器方案已拆除（2026-09-30）**：已移除「Tauri 内置 WebView2 + chromiumoxide/CDP(9223)」整条链路（`browser_manager.rs` / `webview2_debug.rs` / `collect_script.rs` / `collect_flow.rs` 及 `browser_*` / `guard_*` / `platform_collect_script_*` / `platform_screenshot_*` / `platform_ocr_collect` 等命令与前端调试页均已删除）。采集唯一路径为 sidecar 的 Playwright Chromium；京东扫码**必须**在该独立真窗口完成（登录态 profile `%APPDATA%\com.datanexus.app\jd-profiles\<u_userId>`）。登录入口为常驻接口 `POST /jd/login` / `GET /jd/login-status` / `GET /jd/status`，经 Rust `sidecar_jd_login` / `sidecar_jd_status` 代理，UI 入口为 `SidecarPanel` 的「登录京东」。
> - **离线随包分发（2026-09-30）**：Playwright Chromium（仅 chromium，不含 headless_shell/ffmpeg）、Node 运行时（`node.exe`）、sidecar 程序由 `scripts/prepare-package.mjs` 在 `tauri build` 前复制进 `src-tauri/resources/`，经 `tauri.conf.json` bundle.resources 打进 NSIS 安装包。安装后 `sidecar_manager.rs` 注入 `PLAYWRIGHT_BROWSERS_PATH` 并以内置 `node.exe`（`resolve_node_bin` 优先 resources/node）启动 sidecar——**装完即用、离线可采集**。
>   **架构取舍（不可兼得）**：Playwright 无法把页面渲染进 Tauri 的 webview，「页面内嵌于客户端窗口」与「使用 Playwright 引擎」只能择一。当前选择 Playwright，浏览器以独立真窗口呈现。
> - **细分行业选择（2026-09-28，客户端）**：行业榜单类页面用 `{{subIndustry}}` 做商智品类筛选，未设置会被跳过。客户端支持**首次绑定行业 + 设置细分行业**：
>   - **细分行业**：复用同一份真源 `采集引擎/src/category_probe.js`（遍历商智「行业大盘」页类目级联），由 sidecar 常驻接口 `POST /category/probe` + `GET /category/status` 暴露，经 Rust `sidecar_category_probe` / `sidecar_category_status` 代理。
>   - **行业**：取自平台行业目录 `GET /api/industry/catalog`（保证 `industryCode` 是正规目录项），经 Rust `platform_industry_catalog` 代理；首次绑定走 `POST /api/industry/bind`（`platform_bind_industry`），已绑定时只更新细分行业走 `POST /api/industry/sub-industry`（`platform_set_sub_industry`）。
>   - UI 为 `SubIndustryPicker`（挂在「一键数据获取」页，正式用户可见）。⚠️ 品类名必须取自实采值——脚本按「品类筛选命中绑定细分行业」判定，手填名称对不上同样会被跳过；⚠️ 平台规则「行业绑定后不可自助更改」（仅「全类目数据」权限可切换），首次绑定需选准。
> - **上报通道（多通道）**：引擎一律经 `platform_api.channelRequest` 访问平台，通道由 `cfg.reportChannel` 选择，差异收敛为**路径 / 鉴权头 / 请求体归属**三个维度：
>   | 通道 | 消费端 | 路径前缀 | 鉴权 | 归属来源 |
>   |---|---|---|---|---|
>   | `merchant`（默认） | Windows 客户端 | `/api/collect-flow/*`、`/api/analysis/*` | 商户 token | **服务端从 token 解析**，通道层剔除请求体 `merchantId` |
>   | `uploads` | 上传密钥通道 | `/api/uploads/*` | `X-Upload-Key` | 密钥锁定 |
>   - `merchant` 通道必须保留「剔除请求体 merchantId」逻辑，否则等于允许客户端伪造归属。
>   - **采集引擎真源内不得出现具体接口路径字符串**，只允许使用逻辑接口名（`flowActive` / `runStart` / `runPage` / `runFinish` / `ocrAnalyze` / `ocrSummary` / `industryBinding` / `retryPending` / `dailyPages`）。
>   - 客户端由 Tauri 主程序注入 `PLATFORM_BASE_URL` / `PLATFORM_TOKEN` / `SIDECAR_ACCOUNT`（`u_<userId>`，用于隔离京东 profile）；token 刷新后经 sidecar `POST /token` 推送。
>   - ⚠️ **平台 `/api/auth/refresh` 轮换时只作废旧 `refresh_token`，必须保留旧 access token 至其自身过期（不得整行吊销）**（`handleMerchantRefresh` 调 `invalidateMerchantRefreshToken`）。原因：采集过程中客户端会周期性刷新，若整行吊销，sidecar/引擎手里**仍在使用的**旧 access token 会瞬间失效——实测表现为跑到最后一步入库报 `/api/analysis/ocr-summary 失败: token expired`（2026-10-18 定位并修复，后端 B007）。
>   - ⚠️ sidecar 覆盖引擎配置必须**就地改写引擎导出的 `cfg` 对象**（`Object.assign(engineCfg, {...})`），用 `{ ...engineCfg }` 展开只会改副本、引擎读不到。
> - **保留不变**：采集范围仍限于京东商家后台（**不扩展**淘宝 / 天猫 / 拼多多）；**不引入 RPA 自动运营（改价 / 回评）**；客户端保留本机 IP 与本机登录态这一风控优势，**不得把客户端采集经服务器中转**。

> **服务器无头采集彻底下线（2026-10-18，最高优先级）**：服务器侧无头浏览器采集（原 `运营后台/无头浏览器采集服务/`，Node + Playwright，`:9031`）已**彻底删除**，**不得再引入任何「服务器侧浏览器采集 / 多账户采集服务器 / 接主协议 / 每日自动采集排期」设计**。同步移除项：Go 后端全部 `/api/admin/headless-collect/*`、`/api/admin/headless-collector/*`、`/api/admin/collect/{server,status,config,register,heartbeat,needs-login,template,meter,auto-schedule,auto-done,account,shop-info}` 路由，以及 `headless_collector.go` / `headless_collect_admin.go` / `headless_collector_auto.go` / `headless_collector_user.go` / `collector_registry.go` / `ai_delegation.go`；用户侧 `/api/collect/{environment,login/qr,login/status,login/refresh,logout,run,auto,auto/status}`；管理后台「服务器浏览器调试」页与 `headless-collector.ts`；采集引擎 `headless` 上报通道（默认通道改为 `merchant`）。**必须保留**：`/api/uploads/*` 与 `/api/collect-flow/*` 共用的核心 handler（`collect_flows.go` / `collect_page_runs.go` / `ocr_*.go`），以及 `/api/collect/binding/context|confirm`——后者已降级为**不依赖服务端浏览器**（登录身份返回「未知」、类目枚举 `state=none`、不再基于实采身份阻断绑定）。客户端采集预检的实采店铺身份上报走 **`POST /api/collect/shop-identity/probe`**（`collect_binding.go`）：按 token 解析归属、与已绑定店铺（`shops.id` / `jd_shop_id`）比对，返回 `{bound, comparable, consistent, expectedShopId}`——**只记录与回告，不阻断采集**；平台侧无京东店铺ID 时视为**不可比对**（`comparable=false` 且 `consistent=true`，不误报），真正的拦截由采集登记路径的店铺有效性闸门（`platformShopValid` / `SHOP_NOT_SET`）兜底。`collector_servers` / `collect_scripts` / `collect_script_runs` 表与 `merchant_users` 的 `collect_auto_*` / `unlimited_collect` 列**保留为死字段**（不删表删列、不再读写）。「删除用户 / 重置数据」的「正在采集」判定改为查库 `collect_flow_runs.status='running'`，不再调用采集服务。

> **客户端浏览器开发模式约定（2026-10-10）**：Windows 桌面端开发期支持把 UI 跑在**真实浏览器**中调试（DevTools / 自动化更顺手），**打包发布仍使用 Tauri UI**。机制：`npm run dev:browser`（vite `--mode browserdev`，端口 1520）经 vite alias 把 `@tauri-apps/*` 重定向到 `src/lib/devbridge/*` shim，`invoke()` 经 `/__bridge` 代理到 Rust 侧开发桥 `src-tauri/src/dev_bridge.rs`（仅 debug 构建，`127.0.0.1:19223`），复用**完整命令分发**——与打包版执行同一份 `#[tauri::command]` 实现，**禁止为浏览器模式另写命令逻辑**。事件经 SSE（`/__bridge/events`）转发（名单见 `dev_bridge.rs` 的 `FORWARD_EVENTS`，新增事件需登记）。使用前提：`tauri dev` 需同时运行（作为本地能力宿主）；浏览器模式下 `plugin-updater.check()` 恒为 null。

> **采集组客户端直管约定（2026-10-10，含 2026-10-14 更新）**：客户端「采集流程编辑器」为**采集组三级结构**（选组 → 组内 URL 清单 → 单 URL **六阶段**可视化）。**URL 不落本地 SQLite**（`flow_editor_urls` 表与 `flow_url_*` 命令已删除），组数据直存平台 `collect_flow_groups`。接口（`collect_flows.go`，动作式，与客户端 `get_json/post_json` 对齐）：`GET /api/collect-flow/groups`、`GET .../groups/detail?id=`、`POST .../groups/{create|update|copy|delete}`；客户端命令在 `collect_groups.rs`。口径：允许保存空 URL 组（`validateClientFlowPages` 放宽），新建组 flowCode 自动生成（`cf_` 前缀）；保存/改名后组回**草稿态**，发布仍走管理后台。
> - **六阶段流水线**：访问 URL → **日期过滤** → 采集组件文本 → 过滤纯文本 → 大模型总结 → 总结入库，对应 Rust 命令 `flow_stage_visit` / `flow_stage_datefilter` / `flow_stage_extract` / `flow_stage_filter` / `flow_stage_summarize` / `flow_stage_upload`（`flow_editor.rs`）。
> - **日期过滤（2026-10-14）**：复用引擎真源 `采集引擎/src/datepicker.js`（从 `collector.js` 抽取，sidecar 与生产链路共用同一实现），由 sidecar 常驻路由 `POST /browser/date-filter` 暴露（返回切换后截图）。策略顺序 **J（商智日期控件）→ A → B → C → D**：J 先点商智粒度标签「天」（`li[data-component-name="ComboDatePicker"]`）打开日期弹窗再点「昨日」，且**只认日期控件**（非商智页面为空操作）——商智页面上「昨日」字样大量出现在图例/表格/对比文案中，先跑通用文本点击会**假命中**（实测踩到，故 J 必须排在 A 之前）。新建/编辑 URL 表单含「日期过滤」字段（默认 = 采集前自动切「昨日」；「不改日期」= 保持页面默认口径），随组下发到引擎（`collectFlowPage` 按 `dateFilter` 决定是否执行）。
> - **URL 数据直存平台**：多设备编辑同一套采集组实时一致，未保存改动有标记、可一键放弃。

> **客户端 UI 禁用原生阻塞对话框（2026-10-10）**：`window.confirm / alert / prompt` 会**阻塞 webview 主线程**，浏览器开发模式下会卡死 dev bridge 与自动化会话（已实证两次连环超时）。需要确认/提示时统一使用页面内非阻塞弹窗（参考 `FlowEditor.tsx` 的 `ConfirmDialog` / `GroupFormModal`），新页面不得引入原生对话框。

> **行业数据后端独立业务线约定（2026-08）**：`运营后台/行业数据后端/` 是**独立于主平台之外的专供业务线**（SKU 排名检测 + 行业数据统计分析查看），**不复用主平台业务库表、不依赖主平台命令通道、不走 `POST /api/cmd/:name` 协议**。与主平台的资源共享边界固定为两条：①**共用同一 MySQL 实例**，但使用独立数据库 `datanexus_industry`；②**共用 DeepSeek API 与 flash 模型配额**。后端 Go 1.25 + `net/http` + `go-sql-driver/mysql`，端口 `:8082`，systemd 服务名 `datanexus-industry-go`，生产路径 `/www/wwwroot/datanexus-industry-go`，部署脚本 `scripts/deploy-server.ps1`；前端 `用户端/行业数据定制/`（Tauri 2 + React 19，dev 端口 `1421`，identifier `com.datanexus.industry-custom`）。**前端 Tauri 命令仅承载本地窗口能力，业务数据一律走 Go 后端 HTTP API，不得绕过后端直连 DeepSeek 或 MySQL**。该业务线与主平台完全独立：不合并路由、不共享组件目录、不互相同步。开发前优先阅读 `运营后台/行业数据后端/README.md` 与 `用户端/行业数据定制/README.md`。

> **文档分层约定**：每个业务/系统/专题模块的详细设计稿独立存放在 `文档/`；`AGENTS.md` 只保留高层约束、目录说明与导航引用。AI 仅在「开发该模块」或「使用该模块」时再按路径读取对应文档，以节省上下文。
> - **总入口**：`文档/00-阅读导航.md`（阅读顺序）、`文档/当前基线与历史文档说明.md`（当前基线 vs 历史）、`文档/当前开发进度.md`、`文档/开发测试阶段运行设计.md`（联调方式 / 环境边界 / SSH 运维）
> - **采集引擎与浏览器自动化选型（现行有效，2026-09-27 起）**：`文档/浏览器自动化与数据采集引擎重构建议.md`、`文档/Playwright桌面端Sidecar落地方案.md`
> - **历史文档（仅供回溯，不作为现行设计）**：`文档/京东数据采集系统详细设计.md`、`文档/京东采集命令协议与Sidecar接口规范.md`、`文档/Playwright采集任务状态机与错误恢复规范.md`、`文档/服务器无头浏览器采集服务多账户与密钥体系详细设计.md`（服务器无头采集已于 2026-10-18 彻底下线，仅供回溯）
> - **其他专题**（按需读取）：认证与账号 / AI分析报告 / AI模型中转 / AI数据底座与知识库 / 运营数据精简入库 / 训练样本与评测 / 套餐计费与AI额度 / 文件上传与附件 / 数据库模型与迁移规范 / 工作流系统 / 月度经营工作计划工作流设计规范 / 通知消息 / 工单系统 / 发布签名与自动更新配置 —— 均在 `文档/` 同名文档。

---

## 2. 仓库结构与职责

```
数联千机/
├── 用户端/                              面向商家与用户的客户端
│   ├── Windows桌面端/                   Tauri 2 + React 19 + Rust（✅ 开发中，Playwright sidecar 自动采集）
│   │   ├── src/                         React 前端（页面/组件/hooks；含 src/lib/devbridge/* 浏览器开发模式 shim）
│   │   ├── src-tauri/
│   │   │   ├── src/                     Rust：lib.rs(命令注册) / db.rs / sidecar_manager.rs / flow_editor.rs / collect_groups.rs / dev_bridge.rs
│   │   │   └── resources/               发布随包资源（browser/ node/ playwright-sidecar/，由 prepare-package.mjs 生成）
│   │   └── sidecar/playwright-sidecar/  Node + Playwright 采集 sidecar（src 为自有代码；engine/ 由 sync-engine 同步生成）
│   │                                    ⚠️ 刻意放在 src-tauri 之外，避免改采集脚本触发 Rust 全量重建
│   ├── 用户web前端/                     React 19 + Vite 7（主力 · 客户前台操作入口）
│   │   ├── src/pages/                   落地页 / 登录 / 业务应用（指数·流量·关键词·商品文案·SKU 监控等）
│   │   └── src/lib/                     API 封装（按业务域分文件）/ tauri-shim（历史遗留，见第 5 节）
│   └── 行业数据定制/                    独立业务线前端 · Tauri 2 + React 19（dev 1421）
│       ├── src/pages/{admin,user}/      管理端与用户端业务页面
│       └── src-tauri/                   Rust：lib.rs（仅本地窗口能力）/ main.rs + tauri.conf.json（identifier com.datanexus.industry-custom）
│
├── 运营后台/                            服务端 + 运维
│   ├── Go平台后端/                      主平台后端（Go，:8080；systemd datanexus-platform-go）
│   ├── 管理后台前端/arco-design-pro-vite 内部运营管理端（Vue 3 + Arco Design Pro，dev 5180）
│   └── 行业数据后端/                    独立业务线后端（Go 1.25，:8082；systemd datanexus-industry-go）
│                                        （原「无头浏览器采集服务/」已于 2026-10-18 彻底删除）
│
├── 采集引擎/                            两端共用的采集引擎真源（Node ESM 包 datanexus-collect-engine）
│   ├── src/                             collector / scripts / datepicker / jdlogin / profile / report / platform 等
│   └── scripts/sync-engine.mjs          把真源同步到各消费端 engine/ 目录
│
├── 品牌资源/                            logo/图标（只读）
└── 文档/                                架构 / 专题详细设计 / 计划 / 运维记录
```

**跨模块对应关系**
- 采集能力以本文件「采集引擎统一约定（2026-09-27）」为最高优先级：客户端采用 Node + Playwright sidecar，`采集引擎/` 为唯一真源；**采集逻辑改动必须落在真源**并执行同步。
- 用户 web 前端与主平台后端以 **Go 平台后端 HTTP API（`/api/...`）** 通信；`invoke()` / `POST /api/cmd/:name` 属已废弃旧通道，仅剩个别页面残留调用（见第 5 节「通信约定」），**不得作为新开发基线**。
- 认证与账号、用户行业绑定以本文件「账号与用户数据模型」「用户行业绑定」约定为最高优先级。
- AI 分析报告 / AI 模型中转 / AI 数据底座与知识库 / 运营数据精简入库 / 训练样本与评测 / 套餐计费与AI额度 / 文件上传与附件 / 数据库模型与迁移规范 / 工作流系统 / 通知消息 / 工单系统：均以 `文档/` 下同名专题文档为准。
- 设计类开发/测试阶段的环境边界以 `文档/开发测试阶段运行设计.md` 为准。

---

## 3. 技术栈速查

### Windows 桌面端（`用户端/Windows桌面端`）
- **框架**：Tauri 2 / React 19 / TypeScript / Vite 7
- **UI**：Tailwind CSS 4（`@tailwindcss/vite`）+ shadcn/ui（Radix UI primitives）
- **图表**：Recharts；**图标**：lucide-react（vite 按使用扫描注入 `unplugin-auto-import`）
- **数据**：`@tanstack/react-query`，路由 `react-router-dom@7`
- **Rust 关键依赖**：`tokio`、`rusqlite(bundled)`、`reqwest(rustls)`、`tauri-plugin-shell`（sidecar 启停）
- **采集 sidecar**：`sidecar/playwright-sidecar/`（Node + Playwright，`headless:false` 真窗口），随 NSIS 安装包分发（Node 运行时 + Chromium）；采集引擎代码由 `采集引擎/` 同步而来，**不在本目录改采集逻辑**
- **OCR**：纯 Rust `ppocr-rs`（模型在 `src-tauri/resources/ocr/`）；历史 Python OCR sidecar 已废弃
- **打包**：NSIS；`scripts/prepare-package.mjs` 在 `tauri build` 前把 sidecar 程序、Node 运行时、Playwright Chromium 拷入 `src-tauri/resources/`
- **窗口标题**：「京策云图  Datum Nebula」 / identifier `com.datanexus.app`

### 采集引擎（`采集引擎/`，真源）
- **定位**：客户端采集 sidecar 专用的采集实现（唯一消费端），**唯一真源**；消费端 `engine/` 为同步副本
- **栈**：Node.js（`>=20`，ESM）+ Playwright（版本须与镜像内置版本一致）
- **内容**：`collector`（采集执行器）/ `scripts`（页面 JS 常量）/ `datepicker`（日期过滤，选「昨日」）/ `jdlogin`（京东扫码登录 + 保活）/ `profile`（按账号 profile 目录）/ `sessions` / `report`（上报 flow-run / ocr-analyze / ocr-summary）/ `platform` + `platform_api`（平台鉴权）/ `util` / `state` / `config`
- **同步**：`scripts/sync-engine.mjs` 把 `src/` 同步到客户端消费端 `engine/`（副本带「自动生成，勿改」头注释）
- **运行模式**：仅客户端一种——`HEADLESS=false`（Playwright 真窗口，用户在本机完成京东扫码），登录态 profile 落本地目录（`%APPDATA%\com.datanexus.app\jd-profiles\<u_userId>`）

### 用户 web 前端（`用户端/用户web前端`，主力 · 客户前台操作入口）
- **框架**：React 19 / TypeScript / Vite 7；**UI**：Tailwind CSS 4 + shadcn/ui；**图表**：Recharts；**图标**：lucide-react
- **数据**：`@tanstack/react-query`，路由 `react-router-dom@7`
- **路由**：`/` 主页落地页 · `/login` 用户登录 · `/app` 业务应用（指数 / 流量 / 关键词 / 转化 / 渠道 / 交易 / 商品文案 / SKU 监控 / AI 报告 / 设置等）
- **后端对接**：`src/lib/*.ts` 按业务域封装，统一走 Go 平台后端 `/api/...`
- dev server 端口 `5173`；`/api` 代理目标为 `VITE_API_TARGET`，默认 `https://www.datanexus-agent.com`（如需直连后端可用环境变量覆盖）

### 管理后台前端（`运营后台/管理后台前端/arco-design-pro-vite`）
- **框架**：Vue 3 + Arco Design Pro（Vite）；dev 端口 `5180`
- **部署**：构建产物为静态站点，生产由 nginx 在**主站路径 `https://www.datanexus-agent.com/admin/`** 提供（**管理后台唯一入口**；`admin.datanexus-agent.com` 子域无 DNS 记录、已废弃，不再使用）
- **职责**：用户 / 商户 / 页面权限套餐 / 行业绑定 / 采集流程组发布 / 工作流测试中心等内部运营能力

### Go 平台后端（`运营后台/Go平台后端`）
- **栈**：Go（标准库 `net/http`），端口 `:8080`
- **部署**：systemd 服务 `datanexus-platform-go`，生产路径 `/www/wwwroot/datanexus-platform-go`；环境变量经 `/opt/datanexus/env/platform-go.env`（含 MySQL / MinIO / DeepSeek）
- **职责**：主平台 API（`/api/...`）、商户与账号、行业数据、市场指数、AI 模型中转与额度、采集流程组与入库链路
- **版本号**：`main.go` 的 `appVersion` 常量，`GET /health` 返回 `{status:"ok", version:"<版本号>"}`

### 行业数据定制桌面端（`用户端/行业数据定制`，独立业务线前端）
- **框架**：Tauri 2 / React 19 / TypeScript / Vite 7；Tailwind CSS 4 + shadcn/ui；Recharts + lucide-react；`@tanstack/react-query` + `react-router-dom@7`
- **Rust 依赖**：`tauri 2` / `serde` / `serde_json` / `log` / `tauri-plugin-dialog` / `tauri-plugin-opener` / `tauri-plugin-single-instance`
- **dev 端口**：`1421`（`strictPort: true`，与主平台桌面端 `1420` 隔离）；**identifier**：`com.datanexus.industry-custom`；**窗口标题**：「行业数据定制  DataNexus」
- **已有页面**：`src/pages/user/*`（登录 / 概览 / 市场指数 / 京东流量 / 广告计划 / 商品文案 / SKU 监控）与 `src/pages/admin/*`（登录 / 概览 / 用户），配 `layouts/AdminLayout`、`layouts/UserLayout`、`RequireAuth`
- **通信约定**：Tauri `invoke` 仅承载本地窗口/系统能力；**业务数据一律走行业数据后端 HTTP API**（开发期 `http://127.0.0.1:8082/api/...`，生产期经 nginx 反代端点），**不得**复用主平台 web 前端通道，**不得**绕过后端直连 DeepSeek 或 MySQL
- **打包**：NSIS（`tauri.conf.json` → `bundle.targets`）

### 行业数据后端（`运营后台/行业数据后端`，独立业务线后端）
- **栈**：Go 1.25 + 标准库 `net/http` + `github.com/go-sql-driver/mysql`（不引入 Gin/Echo，保持轻量）
- **模块名**：`datanexus-industry`；**端口**：`:8082`（主平台 Go 后端 `:8080`）
- **数据库**：共用 MySQL 实例，独立库 `datanexus_industry`；表结构由 `storage.go` 的 `ensureSchema` 自动创建（`CREATE TABLE IF NOT EXISTS`），当前表：`industry_custom_configs`、`industry_custom_data`
- **AI 资源**：复用主平台同一 DeepSeek 密钥与 flash 模型路由，不另立密钥
- **部署**：systemd `datanexus-industry-go`，生产路径 `/www/wwwroot/datanexus-industry-go`，脚本 `scripts/deploy-server.ps1`
- **环境变量**：`PORT` / `MYSQL_HOST` / `MYSQL_PORT` / `MYSQL_USER` / `MYSQL_PASSWORD` / `MYSQL_DATABASE`（默认 `datanexus_industry`）
- **版本号**：`main.go` 的 `appVersion` 常量，`GET /health` 返回 `{status:"ok", version:"<版本号>"}`

### 生产服务器（2026-10-14 迁移后）
- **新机**：`43.161.240.172`（Ubuntu，SSH 别名 `datanexus-new`，用户 `ubuntu`），承担 nginx + MySQL 5.7 + MinIO + Go 平台后端(`:8080`) + 行业数据后端(`:8082`) + 客户端更新下载站
- **旧机**：`43.255.28.190`（`datanexus-server`）**已停用**，仅作回滚备份保留
- **服务名**：`nginx` / `mysqld` / `minio-datanexus` / `datanexus-platform-go` / `datanexus-industry-go`
- 服务器凭据、SSH 脚本、一次性部署脚本**不得长期留在仓库**；密钥类配置只放服务器侧 `/opt/datanexus/env/*.env`

---

## 4. 常用命令（PowerShell；用 `;` 而非 `&&`）

```powershell
# 用户 web 前端（主力 · 客户前台操作入口）
cd 用户端\用户web前端;       npm install; npm run dev      # 端口 5173

# 管理后台前端（Vue 3 + Arco Design Pro）
cd 运营后台\管理后台前端\arco-design-pro-vite; npm install; npm run dev  # 端口 5180

# 桌面端（Playwright sidecar 自动采集）
cd 用户端\Windows桌面端;    npm install; npm run tauri:dev  # 前端 1420 + Tauri 窗口 + sidecar

# 桌面端「浏览器开发模式」：UI 跑在浏览器里（需先/同时跑 tauri:dev 作为能力宿主）
cd 用户端\Windows桌面端;    npm run dev:browser              # 浏览器 UI http://localhost:1520（开发桥 127.0.0.1:19223）

# 采集引擎真源改动后，同步到各消费端 engine/ 目录
cd 采集引擎;                node scripts/sync-engine.mjs
cd 采集引擎;                node scripts/sync-engine.mjs --check   # 仅校验一致性

# 客户端 sidecar 独立开发（热重启；固定 http://127.0.0.1:19222，token dev-local-token，产物落 sidecar/.debug/）
cd 用户端\Windows桌面端\sidecar\playwright-sidecar; npm run dev
#   另一终端驱动内置浏览器（截图 / DOM 落到 .debug/，供人工与 AI 读取）
node scripts/drive.mjs goto <url>
node scripts/drive.mjs shot <name>    # → .debug/shot-<name>.jpg
node scripts/drive.mjs dom  <name>    # → .debug/dom-<name>.txt
node scripts/drive.mjs status | login | wait | text | eval "<js>" | logs | close

# 行业数据后端（独立业务线 · 端口 8082）
cd 运营后台\行业数据后端;   Copy-Item .env.example .env; go run .
cd 运营后台\行业数据后端;   .\scripts\deploy-server.ps1     # 部署到服务器（构建 + 重启 systemd + 健康检查）

# 行业数据定制桌面端（独立业务线前端 · dev 端口 1421）
cd 用户端\行业数据定制;     npm install; npm run tauri:dev
cd 用户端\行业数据定制;     npm run tauri:build             # 生成 NSIS 安装包
```

### 前端开发服务单实例运行规定

> **强制规定**：前端开发服务进程在同一时间只能保持一个实例运行，禁止重复多次启动多个相同或不同的前端开发服务进程。

- **启动前检查**：启动任何前端开发服务（`npm run dev` / `npm run dev:browser` / `npm run tauri:dev`）之前，**必须先检查**是否已有实例在运行（`netstat -ano | findstr "LISTENING" | findstr "5173 5180 1420 1421 1520"` 或 `Get-CimInstance Win32_Process -Filter "name='node.exe'"`）。
- **先停后启**：已有实例运行时，**必须先终止旧进程**（`taskkill /PID <pid> /F`）再启动新的。
- **每个项目最多一个实例**：`用户web前端`、`管理后台前端`、`Windows桌面端`、`行业数据定制` 各自同一时间最多一个 dev server。
- **跨项目也需克制**：只启动当前实际需要的项目，禁止一次性全量启动“留备用”。

### 前端开发与发布流程

> **核心原则**：前端开发以**本地开发服务测试为主**，确认版本稳定且需要更新后，再构建并上传到生产服务器。

- **本地优先**：改动先在本地 `npm run dev` 完成开发与验证（确认功能正常、样式正确、无控制台报错）。
- **禁止频繁上传**：不要每改一行就上传；完成一个完整功能单元或修复一个确认的 bug 后再构建上传。
- **构建与上传**：执行 `npm run build` 生成 `dist/`，再通过部署脚本或 SCP 上传到生产服务器对应目录。
- **上传前自检**：确认 `dist/` 完整、构建无报错、本地已验证。
- **生产环境只放产物**：生产服务器只存放构建后的静态文件，不放源码、不运行 `npm run dev`。

### 版本号与发布提交规范

> **强制规定**：每次向前端或后端生产服务器发布新版本时，必须分配版本号并记录在代码与界面中，禁止无版本号直接部署。**本仓库不使用 Git 管理（2026-08 约定）**：部署流程不含提交与打 tag，版本追溯以代码中的版本记录（前端 `config/version.ts` 的 `RELEASE_NOTES`、后端 `appVersion` 常量）与应用内展示为准。

**版本号格式**：`V<大版本>-YYYYMMDD-XNNN`

| 段 | 含义 | 示例 |
|---|---|---|
| `V<大版本>` | 大版本号，`V` + 数字，从 `V1` 起；重大架构升级或里程碑时递增 | `V1` |
| `YYYYMMDD` | 发布日期 | `20260625` |
| `X` | 发布类型：`F`=前端 / 桌面端客户端 / `B`=后端 / `A`=全栈 | `F` |
| `NNN` | 当日同类型序号，3 位，从 `001` 起 | `001` |

**大版本号递增**：由项目负责人统一决定，不随日常发布自动递增；当前为 `V1`，变更后当日序号从 `001` 重新计数。

**发布流程**：①本地验证通过 → `npm run build` / 编译无报错；②分配版本号（检查当日同类型序号递增）；③更新版本号记录（前端须在 `config/version.ts` 的 `RELEASE_NOTES` 头部追加）；④上传产物；⑤生产环境验证。

### 版本号记录与展示

- **前端**：集中文件 `用户端/用户web前端/src/config/version.ts`，导出 `APP_VERSION` 与 `BACKEND_VERSION`；**禁止在其他文件硬编码版本号**。展示位置：落地页 Footer、业务应用侧边栏底部、设置页「关于与更新」。
- **后端**：`运营后台/Go平台后端/main.go` 的 `appVersion` 常量，`GET /health` 返回；行业数据后端同理（`main.go` 的 `appVersion`）。
- **全栈发布**：前后端均使用 `A` 类型版本号并保持一致（如 `V1-20260625-A001`）。

---

## 5. 代码与协作约定

### 命名/结构
- 根目录严格分为 **`用户端/`** 与 **`运营后台/`** 两层；子模块名禁止再加数字前缀。
- 新增源码模块必须明确归属：面向商家/终端用户的客户端放 `用户端/`，服务端、运维、内部管理放 `运营后台/`。
- 模块详细设计文档统一放 `文档/`；`AGENTS.md` 仅记录入口、约束与引用路径，不承载长篇方案正文。
- React 组件：`PascalCase.tsx`；hooks `useXxx.ts`；工具 `kebab-case.ts`。
- Rust 模块：`snake_case.rs`；Tauri 命令注册集中在 `src-tauri/src/lib.rs` 末尾的 `invoke_handler!`。
- 平台后端新设计默认按 **Go 主技术栈**；若能力明确属于桌面端本地文件处理、OCR 或采集 sidecar，则按各自最合适的技术栈独立演进（采集 sidecar = Node + Playwright；OCR = 纯 Rust `ppocr-rs`）。

### UI 约定
- 中英双语标题：中文主标题在上，英文副标题在下（更小字号）。
- 用户 web 前端深色模式由 `App.tsx` 根据 `location.pathname` 控制：`/app` 与 `/login` 深色，落地页 `/` 浅色；`Index.tsx` 中 `IS_DARK = true` 为业务应用内部传递的固定标志。
- 图表默认 Recharts；图标默认 lucide-react；不要引入额外图表库。
- Tailwind v4，使用 `@tailwindcss/vite` 插件而非 `tailwind.config.js`。

### TypeScript / ESM
- 桌面端 / web 前端 / 后端均 `"type": "module"`。
- 后端 import 路径必须带 `.js` 后缀（ESM 解析）。
- 路径别名：`@/` → `src/`。

### 通信约定
- **当前主通道**：用户 web 前端 ⇄ Go 平台后端 HTTP API（`/api/...`，封装在各业务域 `src/lib/*.ts`）；桌面端 ⇄ 本地 sidecar HTTP（`127.0.0.1:<动态端口>`，`x-sidecar-token`）；行业平台前端 ⇄ 行业数据后端 HTTP API（`:8082`）。
- **历史遗留通道（勿作新基线）**：`invoke()` → `POST /api/cmd/:name` 属已废弃的旧 Web 后端通道；`用户端/用户web前端` 中 `tauri-shim.ts` 与 vite alias 仍在，但仅剩 `DrawingTest.tsx` / `Settings.tsx` / `Index.tsx` 少量残留调用（新页面一律不再使用）。
- 管理后台工作流测试中心：可前端直接读取的文件类型（Excel、txt、md、csv、json、log）优先在前端整合为结构化 JSON 文本后提交 `/ocr-result`（`engine_type = client_json` + `raw_blocks[]`，每个文件默认一条原始块）；图片、PDF、Word 等不可结构化读取的资料走真实 OCR 或人工录入路径。
- Go 后端接收上述大 JSON 原始块时须兼容大字段存储：正式基线以 `workflow_test_ocr_blocks.text_content = LONGTEXT` 为准；旧库未迁移时可做压缩兼容，但不得以「压缩兜底」替代正式迁移。

### Cloudflare / 域名约定
- **双域名并存（2026-10-14 起）**：
  - `datanexus-agent.com` —— **平台与 API 主域名**：`www.datanexus-agent.com`（官网 / Web 入口 / `/admin/` / 客户端下载站 `/downloads/`）、`api.datanexus-agent.com`（平台后端 / API 网关）。
  - `jingceyuntu.com` —— **京策云图官网站点**（`jingceyuntu.com` / `www.jingceyuntu.com`）。
  - 两个 zone 均在 Cloudflare 管理，均为橙云代理回源新生产机 `43.161.240.172`。
  - **管理后台入口唯一为 `https://www.datanexus-agent.com/admin/`**（主站路径，由 nginx 提供静态资源）；`admin.datanexus-agent.com` 子域无 DNS 记录、已废弃，不要再引用该子域或为其添加解析。
- 涉及 SSL 证书、DNS 记录、Cloudflare 代理、回源配置时统一按 Cloudflare 方案处理；**源证书与私钥只存放在服务器本地，不进仓库**。
- **严禁**把 Cloudflare `API Token`、其他第三方密钥、Bearer Token、证书私钥明文写入仓库、`AGENTS.md`、脚本或提交记录。
- Cloudflare 运行时配置统一通过环境变量提供（服务器 `/opt/datanexus/env/cloudflare.env`）：`CF_ACCOUNT_ID` / `CF_API_TOKEN` / `CF_ZONE_NAME`。凭据只允许保存在：本机未提交的环境变量、服务器侧安全配置文件、后端配置表、CI/CD Secret。
- AI 助手处理 Cloudflare 相关开发与排障时默认使用上述域名与环境变量命名；发现缺失值应提示补充，而不是自行把密钥写回仓库。

---

## 6. 不要动 / 注意事项

- `用户端/Windows桌面端/src-tauri/target/`、`binaries/`、`gen/`、`temp_sz_download/`：构建产物，已 gitignore。
- `node_modules` / `dist` / `unpackage` / `*.log`：永远不要提交。
- `品牌资源/`：原始设计资产，不要删改，仅引用。
- 排障、部署、迁移过程中临时衍生的执行脚本，应在问题解决后及时清理；仅为一次性处理创建的 `.ps1` / `.sh` / `.bat` 不要长期留在仓库根目录。
- 通过 SSH 做服务器构建、部署、重启与排障时，不要把服务器凭据、SSH 脚本、一次性部署脚本长期保留在仓库中。
- 第三方密钥（DeepSeek API Key、Cloudflare Token 等）严禁硬编码；运行时读环境变量或服务器侧配置。
- **前端开发服务进程同一时间只能保持一个实例运行**（详见第 4 节）。
- 采集逻辑改动**只改 `采集引擎/` 真源**，改完必须执行 `sync-engine.mjs`，并同步 `src-tauri/resources/playwright-sidecar/`（发布随包副本）。

---

## 7. 当前开发状态

| 模块 | 状态 |
|---|---|
| 用户 web 前端（React 19，客户前台操作入口） | ✅ 主力客户端，落地页 + 登录 + 业务应用 |
| Windows 桌面端（Tauri 2 + React 19 + Rust） | ✅ 开发中；采集走 Playwright sidecar，客户端安装包已发布生产并全量验证 |
| Go 平台后端（`运营后台/Go平台后端/`） | ✅ 已上线生产（2026-10-14 迁至新生产机 `43.161.240.172`） |
| 管理后台前端（Vue 3 + Arco Design Pro） | 🟡 开发中 |
| 行业数据定制桌面端（独立业务线前端 · Tauri 2） | 🟡 已具备管理端/用户端业务页面与 HTTP 客户端，持续迭代 |
| 行业数据后端（独立业务线后端 · Go 1.25） | 🟡 已上线（`:8082`），业务接口按需推进 |
| 无头浏览器采集服务（`:9031`） | ❌ 已彻底下线（2026-10-18）：服务停用+禁用、代码/路由/管理页/引擎通道/服务目录全部删除 |

> 当前主力客户端为 `用户端/用户web前端/`（React），平台后端为 Go（`运营后台/Go平台后端/`），管理后台前端为 Vue 3 + Arco Design Pro。
> 行业数据业务线（`运营后台/行业数据后端/` + `用户端/行业数据定制/`）与主平台并行演进，仅共享 MySQL 实例（独立库 `datanexus_industry`）与 DeepSeek 配额。

---

## 8. 改动前自检清单

1. 改的是哪一端？用户 web 前端（主力客户端）/ 管理后台前端 / Windows 桌面端 / 行业平台（独立业务线）/ 采集引擎真源 —— 分别对应不同目录与后端。
2. 采集相关改动：是否改在 `采集引擎/` **真源**（而非消费端 `engine/` 副本）？是否执行了 `sync-engine.mjs`？是否同步了 `src-tauri/resources/playwright-sidecar/`？
3. 是否影响数据库表结构？是否补了迁移？（主平台 Go 后端 / 行业数据后端各自独立库）
4. 新增前端依赖，是否在对应项目的 `package.json` 中添加？
5. 引入外部 URL/Key？是否走环境变量或后端配置（严禁硬编码）？
6. SSE / 长任务接口，Nginx 配置是否需要 `proxy_buffering off`？
7. 是否为排障或一次性处理新建了临时脚本、测试文件、导出文件？是否已清理或移出仓库？
8. 是否误把采集能力扩展到淘宝 / 天猫 / 拼多多，或重新引入 RPA 自动运营（改价 / 回评）？（二者均**禁止**）
9. 启动前端开发服务前，是否已检查并终止已有实例？是否避免了同时运行多个 dev server？
10. 前端改动是否已在本地开发服务验证通过？是否避免了未经验证直接上传生产？
11. 发布到生产服务器前，是否已按 `V<大版本>-YYYYMMDD-XNNN` 分配版本号，并更新代码中的版本号记录（本仓库不使用 Git，无提交/tag 步骤）？
12. 若改的是行业数据独立业务线：后端是否避免了误用主平台 `invoke` / `POST /api/cmd/:name` 协议、避免写入主平台 `datanexus_*` 库、DeepSeek 调用是否复用主平台同一密钥与模型路由？前端是否避免了复用主平台 `tauri-shim.ts` 通道、避免绕过后端直连 DeepSeek/MySQL、避免与主平台桌面端共享 `src-tauri/` 代码或 identifier？
13. 客户端 UI 是否引入了 `window.confirm / alert / prompt`？（浏览器开发模式下会卡死，**禁止**）
14. 云资源类改动（DNS / 证书 / 回源）是否误把密钥写进了仓库或文档？
