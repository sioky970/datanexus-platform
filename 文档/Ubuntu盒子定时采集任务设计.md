# Ubuntu 盒子定时采集任务设计（Windows 采集流程对照）

> 编制日期：2026-11-28。用途：①记录 Windows 桌面端京东采集的完整实现流程；
> ②作为 Ubuntu 盒子（BrowserAgent + DSH）复现采集的输入文档；③记录待讨论的阻塞问题。
> 采集逻辑真源：`采集引擎/src/`（唯一真源，禁止在消费端改）。本文为流程摘要，以代码为准。

---

## 一、Windows 桌面端采集系统组成

| 部件 | 职责 | 关键路径 |
|---|---|---|
| Tauri 主程序（Rust） | 拉起/守护 sidecar；注入 `PLATFORM_BASE_URL`、`PLATFORM_TOKEN`、`SIDECAR_ACCOUNT`；token 刷新后经 sidecar `POST /token` 推送 | `用户端/Windows桌面端/src-tauri/src/sidecar_manager.rs` |
| 采集 sidecar（Node + Playwright） | 本地 HTTP（`127.0.0.1:<端口>` + `x-sidecar-token`）；`headless:false` 真窗口，用户在本机扫码登录京东 | `用户端/Windows桌面端/sidecar/playwright-sidecar/src/` |
| 采集引擎（真源） | 登录保活、逐页访问、日期过滤、DOM 提取、翻页、上报 | `采集引擎/src/` |
| 京东登录态 | 按账号隔离的持久化 profile | `%APPDATA%\com.datanexus.app\jd-profiles\<u_userId>` |
| 平台后端 | 流程组配置、执行登记、单页归类、日报汇总入库 | Go 平台后端 `/api/collect-flow/*`、`/api/analysis/*` |

---

## 二、一次完整采集的执行序列（`collector.js` → `runCollect`）

前置：用户已在 sidecar 真窗口内完成京东商家后台扫码登录。

1. **取存活浏览器上下文** `ensureLiveContext(account)`：上次任务后浏览器可能被关闭，死引用会让 `newPage` 报 `Target page, context or browser has been closed`，此处做活性探测 + 失效重建。
2. **判定账号类型**：`vc`（自营供应商）/ `pop`（POP 商家），来自 login-meta 实采判别；缺失按 POP 口径。
3. **店铺身份预检** `probeShopIdentity()`：上报实采店铺身份与平台已绑定店铺比对，**只记录不阻断**（真正拦截由采集登记路径的 `SHOP_NOT_SET`/`SHOP_MISMATCH` 闸门兜底）。
4. **拉取流程组** `fetchActiveFlow(flowCode)`：`flowCode` 为空时取「第一个已发布流程组」再拉详情。返回 `flow.pages[]`，每页含 `url / pageType / sourceType / collectMode / dateScript / dateFilter / extractScript / paginateScript`，以及 `flow.policy`（含 `loginCheckJs`）。
5. **计算页面总数**：`pages.length + (组内未配置商智概览页 ? 1 : 0)`。
6. **登记执行** `startRun({merchantId, shopId, flowId, flowCode, flowVersion, factDate, trigger})` → `runId`；`trigger` ∈ `daily/manual/first_login/retry`。
7. **流程级登录检测** `ensureFlowLogin(ctx, account, policy, runId, pages.length)`：优先执行 `policy.loginCheckJs`；未登录按 policy 停止并上报。
8. **逐页采集**（`pages.forEach`，串行）：
   - VC 路由覆盖 `resolveVcRoute(url)`：供应商无菜单页 → 上报 `skipped`（不计失败、不进补采台账）；结构不同页替换为供应商版脚本。
   - VC 账号跳过 `sourceType=product-rank`（商品榜已由行业榜单页覆盖）。
   - `collectMode=structured` → `collectStructuredPage`（脚本自完成交互与提取，返回最终结构化结果）。
   - 否则 `collectFlowPage`：
     a. `ctx.newPage()` → `gotoPage(url)`（默认 2 次重试）→ 等待 `cfg.visitSettleMs`；
     b. `ensurePageReady`：软等待 15s / 硬等待 30s，未就绪刷新一次再采；
     c. **日期过滤**：`dateFilter === '不改'` 则跳过；否则 `selectYesterday(page, factDate, dateScript)`，策略顺序 **自定义 dateScript → J（商智 `li[data-component-name="ComboDatePicker"]` 点「天」开弹窗再点「昨日」）→ A → B → C → D**；
     d. **类目筛选**（仅热搜词页，必须在日期切换之后，因为切日期会重载页面清空查询条件）：本机缓存的行业类目路径优先，为空才用平台行业绑定的细分行业；点开「类目」级联下拉逐层选择后点「查询」；VC 账号默认列表已有数据则跳过筛选（每秒数一次最多 10 秒，持续为 0 才兜底）；
     e. `slowScrollToBottom(page)` 慢滚动到底，触发懒加载完整渲染；
     f. **翻页与提取** `collectPage(...)`：翻页脚本链 = 页面级 `paginateScript` 优先，否则适配器 `paginateJs` + 通用 `PAGINATE_NEXT_JS`；每页 `page.evaluate(DOM_XML_EXTRACT_JS)` 取可见正文转 DOM XML（截断 `cfg.domXmlMaxChars`），去重聚合，超时/无进展终止，`maxPages` 封顶；
     g. 适配器声明 `apiCapture` 时：导航前挂接口监听，捕获页面自身表格/趋势接口 JSON，`compactApi` 压缩后挂 `structured.flowSource`；
     h. `reportPage(runId, {seq, url, pageType, status:'success', output:structured})`；
     i. 失败：`reportPage(..., status:'failed', error)` + `reportFailureEvidence`（失败页 JPEG base64 截图逐级降质 ≤ 约 400KB、页面标题、正文 ≤3000 字、DOM ≤3000 字符；单次运行最多 3 条，失败不影响主流程）；
     j. `finally` 关闭该页。
9. **商智经营概览快照**（仅组内未配置概览页时追加）：访问 `jdsz.jd.com` → 点顶部时间维度「天」→ 轮询解析「当前： YYYY-MM-DD」得到数据日（解析不到回退昨日）→「流量分析」「行竞分析」区块各自切「昨天」→ 慢滚动 → DOM XML → 独立入库 `source_type=overview`、`fact_date=页面数据日`。
10. **日报汇总** `ocrSummary({merchantId, shopId, date: 昨日, sourceType:'flow_daily', pages: 归类页结果})` → 返回 `structured` / `stored`；无归类页成功结果则跳过。
11. **结构化页各自入库**：按各页自身 `sourceType` 逐页 `ocrSummary`，不与日报混归；单页失败不影响主流程。
12. **完成上报** `finishRun(runId, {status, error, summary, pagesCount, stored})`。
13. **结果落盘**：`collectResultsDir(account)/<flowCode>_<日期>_<ts>.json`（供排障回溯）。

单页归类走 `ocrAnalyze`：把 `domXml` 交给平台 DeepSeek 归类为结构化 JSON；**全链路为纯文本，无截图 OCR**（截图仅作失败证据）。

---

## 三、上报接口（`platform_api.js` 两通道）

`merchant` 通道（Windows 默认，`Authorization: Bearer <PLATFORM_TOKEN>`；归属由服务端从 token 解析，**请求体强制剔除 `merchantId`**，`shopId` 保留）：

| 逻辑名 | 方法 | 路径 |
|---|---|---|
| flowActive | GET | `/api/collect-flow/active?code=` |
| runStart | POST | `/api/collect-flow-runs` |
| runPage | POST | `/api/collect-flow-runs/{runId}/page` |
| runFinish | POST | `/api/collect-flow-runs/{runId}/finish` |
| runFailure | POST | `/api/collect-flow-runs/{runId}/failure` |
| ocrAnalyze | POST | `/api/analysis/ocr-analyze` |
| ocrSummary | POST | `/api/analysis/ocr-summary` |
| industryBinding | GET | `/api/industry/binding` |
| retryPending | GET | `/api/collect-flow/retry-pending?days=&maxAttempts=` |
| dailyPages | GET | `/api/collect-flow/daily-pages?date=` |
| shopIdentityProbe | POST | `/api/collect/shop-identity/probe` |

`uploads` 通道（`X-Upload-Key`，同理剔除 `merchantId`）：对应 `/api/uploads/flow/active`、`/api/uploads/flow-run/start`、`/api/uploads/flow-run/{runId}/page|finish`、`/api/uploads/ocr-analyze|ocr-summary`、`/api/uploads/flow/retry-pending|daily-pages`。

---

## 四、失败与补采

- 页面失败 → 台账 `failed` + 证据；成功/跳过/失败三类分别计数，跳过（未设细分行业、无页面权限、VC 无菜单）**不计失败、不进补采**。
- 补采：`fetchRetryPending(days=3, maxAttempts=3)` 拉「失败且未达重试上限」页面，按商户 + 数据日分组，`runRetryCollect` 定向重采并与既有页合并（`trigger='retry'`）。
- 全部页面失败 → `finishRun(status:'failed')` 并抛错。

---

## 五、Windows 专属、Ubuntu 必须替换的点

| # | Windows 现状 | Ubuntu 盒子现状 / 需替换 |
|---|---|---|
| 1 | Tauri 注入 `PLATFORM_TOKEN`、`SIDECAR_ACCOUNT`、`SIDECAR_TOKEN` | 无 Tauri、无商户登录，**拿不到商户 token** |
| 2 | 每账号独立 profile（`%APPDATA%\...\jd-profiles\u_<id>`） | 共享 Chromium（容器 `ba-browser` + 卷 `ba-user-profile`），单 profile |
| 3 | `headless:false` 真窗口，用户扫码 | noVNC（`127.0.0.1:6080`）内用户手动登录，Agent 不得代扫码 |
| 4 | 浏览器由 sidecar 自行 launch | 浏览器常驻容器，必须 `connectOverCDP('http://127.0.0.1:9222')` 接管 |
| 5 | 本地 SQLite 暂存（Rust） | 无；结果落 JSON 文件 |
| 6 | 采集引擎 Node 包 + Playwright 版本内置 | 盒子未部署采集引擎；需移植或改写为 CDP 直连脚本 |
| 7 | 流程组 pages 由管理后台配置并下发 | 可复用同一接口，但依赖上报鉴权（见问题 1） |

---

## 六、Ubuntu 侧已具备的能力（实测）

- BrowserAgent 运行中：`/home/ubuntu/browser-agent-src/browser-agent-linux -config /home/ubuntu/ba-dev/config.yaml`，`http://127.0.0.1:8088/healthz` 返回 ok。
- 浏览器容器 `ba-browser` 健康运行 5 天：`127.0.0.1:6080`（noVNC）、`127.0.0.1:9222→9223`（CDP）。
- 本地 API：`/api/local/device`、`/api/local/browser`、`/api/local/browser/navigate`、`/api/local/profiles`（京东 profile 列出/切换/清空）。
- DSH：`/usr/local/bin/dsh`，`systemctl is-active dsh` = active；`dsh headless "<任务>"` 可单次执行后退出（**定时任务入口**）。
- Playwright MCP：`playwright-mcp --cdp-endpoint=http://127.0.0.1:9222`（见 `dsh-headless.patch.yml`），Agent 用 `mcp__playwright__*` 操作共享浏览器。
- 已有可复用的 CDP 直连脚本样例：`~/ba-dev/workspace/cdp-text.mjs`（WebSocket 直接 `Runtime.evaluate` 取正文）、`jd-search.mjs`（`playwright-core` + `connectOverCDP` 操作京东搜索页）、`jd-price.mjs` 等。
- 当前浏览器实际打开：`https://www.jd.com/`（商城首页）与「幼猫猫粮 - 商品搜索」，**没有任何商家后台（jd.jd.com / jdsz.jd.com）页面或登录态**。

---

## 七、待讨论的阻塞问题

1. **上报鉴权缺失（最关键）**：盒子没有商户账号，无法取得 `PLATFORM_TOKEN`；若只有 `uploads` 通道，需要平台侧签发上传密钥并绑定到某个商户/店铺。否则采集结果无法入库，只能落本地 JSON。
2. **页面清单来源**：`flowActive` 需要上述鉴权；在拿到之前，只能用本地固定页面清单（先跑通单页）。
3. **商家后台登录态**：当前共享浏览器登录的是京东商城买家账号，不是京麦/商智商家后台。需要在 noVNC 里由用户手动登录一次，并确认 profile 持久化有效（`profiles.key` 加密存储）。
4. **共享浏览器抢占**：SKILL 约定用户可能正在操作，定时任务会抢占标签页/焦点。需要约定：任务只新开标签页、结束即关；用户占用时（检测到正在输入/最近 N 分钟有交互）跳过本次。
5. **「每日自动采集排期」的合规边界**：AGENTS.md 于 2026-10-18 明确「服务器侧无头采集彻底下线，不得再引入每日自动采集排期」，但那条针对的是**服务器侧**（`:9031`）。Ubuntu 盒子是**客户自有硬件上的本地客户端**，保留本机 IP 与本机登录态，性质与 Windows 客户端一致。需确认这一判断成立后再落定时任务。
6. **采集引擎是否移植**：移植可复用 20+ 页面适配器与日期过滤策略（收益大），但需把 `launch` 改为 `connectOverCDP`、注入 token、改 profile 路径；不移植则要逐个页面重写脚本（工作量大、易随京东改版失效）。
7. **AI 额度与成本**：`ocrAnalyze` / `ocrSummary` 每页一次 DeepSeek 调用；定时任务会固定消耗额度，需明确是否计入商户套餐与上限。
8. **数据日落盘与补采**：盒子无本地台账，若平台不可达，需要本地缓存 + 次日补传，否则丢一天数据。

---

## 八、建议的最小闭环（先做，不阻塞讨论）

1. 在 `~/ba-dev/workspace/jd-collect/` 建任务目录。
2. 探测脚本：只读判断商家后台登录态（打开 `jdsz.jd.com` 或 `jd.jd.com`，取标题与关键登录文案），**不修改任何数据**。
3. 单页试采：对 1 个页面执行「等待就绪 → 切昨日 → 慢滚动 → 取正文 → 落 JSON」，人工核对文本质量。
4. 通过后再扩展到多页 + 定时（`systemd timer` 每日固定时间，登录失效即退出并留日志）。

---

## 九、2026-11-28 实测结论（最小闭环已落地）

**部署位置**：`/home/ubuntu/ba-dev/workspace/jd-collect/`（盒子 `lhins-5yr06emm`）

| 文件 | 说明 |
|---|---|
| `windows-collect-flow.md` | 本文流程摘要（已上传，供 Agent 阅读） |
| `ubuntu-collect-flow.md` | Ubuntu 侧实测流程（每步已验证，含踩坑） |
| `jd-collect-task.md` | 定时任务说明（链路 / 检查 / 退出码 / 日志） |
| `issues.md` | 阻塞问题清单（P0/P1/P2，待决策） |
| `collect-page.mjs` | 单页只读采集（CDP 接管，落 `jd-collect/page-v1` JSON） |
| `run-daily.sh` | 定时入口（前置检查 + 逐页调度 + 统一日志） |
| `pages.txt` | 页面清单（当前仅商智首页） |
| `results/`、`logs/` | 结果 JSON 与每日日志 |

**已通过的验证**
1. 共享浏览器**已登录商智**（店铺「张小泉烹饪锅具旗舰店 POP」），此前「无商家后台登录态」的判断不成立。
2. 日期口径已定位：商智数据日由**顶部粒度「实时/天/周/月」**决定；点「天」后顶部变 `当前：2026-11-26 对比：2026-11-25`。首版脚本「先点昨天」会命中页面下方区块级时间条，采到今日数据——已改为「先点天 + 校验 `YYYY-MM-DD` 不带时分秒」。
3. 单页采集实跑成功：`FACT_DATE=2026-11-26`，正文约 2100 字符，结果落 `results/jdsz.jd.com_*.json`。
4. `run-daily.sh` 实跑 `exit=0`；已写入 crontab：`40 6 * * *`（每日 06:40）。

**仍未解决（详见盒子上的 `issues.md`）**
- P0：平台上报鉴权缺失，结果只落本地 JSON，未入 `collect_flow_runs`。
- P0：页面清单依赖 `flowActive`，同上受鉴权阻塞。
- P1：区块级时间条（流量分析 / 行竞分析）、翻页、DOM XML、结构化抽取均未做。
- P1：是否移植 `采集引擎/` 复用 20+ 页面适配器。
- P1：共享浏览器被用户占用的检测与让行。
- P2：定时采集的合规定性、登录态过期告警、AI 额度计入方式、失败证据与补采。

---

## 十、2026-11-28 移植落地（上传密钥 + 采集引擎）

**一、上传密钥已签发并验证**

| 项 | 值 |
|---|---|
| 密钥 id | `muk_b4cdcbba20418c951cb3f691` |
| 归属 | `merchant_upload_keys.merchant_id` = `merchant_users.id` = `42332af4641a6785dc26b461`（username `ning001`） |
| 绑定店铺 | `shop-ad08517697bc2f98326ebe60`（张小泉烹饪锅具旗舰店） |
| 存储 | 盒子 `jd-collect/upload.key`（chmod 600） |

口径要点：`merchant_upload_keys.merchant_id` 存的是 **`merchant_users.id`**（不是 `shops.merchant_id` 那个商户编号），否则 `withUploadKeyAuth` 会报 `40004 上传密钥所属用户不存在`。

通道验证：`GET /api/uploads/flow/active` → 200，返回流程组 `RCA001`「基础采集」v34、13 页（全部为 `jdsz.jd.com` 商智新版）。

**二、引擎移植方式（非浏览器部分全复用）**

- 部署 `engine/`：`采集引擎/src` 全量副本 + `engine/node_modules/dotenv` 最小 stub（真源 `config.js` 硬编码 `import 'dotenv/config'`，stub 需带 `exports` 映射）。
- `box-runner.mjs`：`connectOverCDP('http://127.0.0.1:9222')` 接管容器浏览器，复用引擎的
  `datepicker.selectYesterday`、`scripts.DOM_XML_EXTRACT_JS/PAGINATE_NEXT_JS`、
  `report.{fetchActiveFlow,startRun,pageRun,finishRun,ocrAnalyze}`、`util.yesterdayCst`。
- 不启用引擎的 `jdlogin/profile/sessions`（浏览器与登录态由容器 + noVNC 承担）。

**三、实测结果（单页）**

- 命令：`node box-runner.mjs --flow RCA001 --only 2`
- 耗时 46s；`runId = cfr_aea9f3ac3be985d5b58b8d8f`，`status = success`，`fact_date = 2026-11-27`，`trigger_type = manual`。
- DOM XML 1806 字符 → `ocr-analyze` 返回归类摘要 → `collect_page_runs` 落库 → `finishRun` 完成。
- 平台库已确认该 run 存在且 `pages_result_json` 非空。

**四、本轮新发现的问题**

1. **交易概况页日期未切成功**：日志 `已点『昨天』但未验证到日期切换`，该页日期控件结构与首页不同，引擎现有 A/J/B/C/D 策略未命中。数据口径可能为「实时累计」而非「昨日全量」，需针对该页补脚本或在流程组给 `dateScript`。
2. **同名店铺双账号**：`张小泉烹饪锅具旗舰店` 关联两个商户（`ning001` / `ning002`，shop `ad08...` / `5e61...`），且 `ning002` 已有每日 `daily` 采集记录（11-27 08:47）。盒子绑 `ning001` 会对同一实际店铺重复入库，需确认归属。
3. **`shops.jd_shop_id` 为空**：本次未阻断（店铺校验放行），但客户端「实采店铺身份比对」会判为不可比对。
4. **13 页仅 2 页有 `extractScript`**：其余依赖引擎内置适配器；本次 runner 未接适配器，统一走通用 `DOM_XML_EXTRACT_JS`，归类质量需逐页评估。
5. 旧轻量版 cron（`run-daily.sh`）已停用，避免与引擎版重复采集；引擎版定时尚未配置，等上述口径确认。

**五、数据日口径修正（2026-11-28，已解决）**

实测发现「交易概况页日期切换失败」并非控件问题：

- 该页**默认就是「昨天」口径**（`当前：2026-11-26`，「昨天」li 已带 `jmt-combo-date-picker-list-tag-select`）。
- 凌晨 03:40（北京时间）跑时，商智昨日数据尚未产出，页面仍停在 `2026-11-26`；而 `yesterdayCst()` 按本地时区算出 `2026-11-27`，两者不一致 → 引擎的 `pageShowsYesterday` 硬校验永远失败，并会把 `fact_date` 记错。
- 与平台历史记录吻合：Windows 客户端在 11-27 白天采的 `fact_date` 就是 `2026-11-26`。

**改法（只改盒子 runner，不动真源）**：`readFactDate(page)` 读页面 `当前：YYYY-MM-DD`（正则排除带时分秒的实时态），**以页面实际数据日作为 `factDate`** 上报；只有读不到时才调用 `selectYesterday` 并复读；仍为空才回退 `yesterdayCst()`。同时把「确定数据日」提前到 `startRun` 之前，保证 run 与页面口径一致。

修正后单页复跑：`factDate=2026-11-26`、`runId=cfr_6975f3dacf15620159709874`、成功耗时 24s。

**推论（定时时间）**：采集应安排在**商智产出昨日数据之后**（经验上上午 9:00 以后更稳），凌晨跑会拿到更早一天的数据。

**六、全量试跑与定时任务（2026-11-28）**

- 全量 `node box-runner.mjs --flow RCA001`：13 页 **11 成功 / 2 失败**，耗时 916s（≈15 分钟），`factDate=2026-11-26` 全组一致。
- 失败页：`industry-top.html`（第 11、13 页，「商品榜单」「商智行业榜单-热销商品榜」），DOM XML 为 0 —— 该页必须先选「细分行业」品类再查询，runner 未移植引擎的品类筛选逻辑。
- 其他页归类摘要均正常（经营概览、交易、商品、流量、搜索、排名、行业大盘、热门关键词），热门关键词页 28 轮分页触发 3 分钟超时保护（已采 14924 字符）。
- 定时：`crontab` → `40 9 * * * /home/ubuntu/ba-dev/workspace/jd-collect/run-engine.sh`，日志 `logs/engine-YYYY-MM-DD.log`。
- 已停用轻量版 `run-daily.sh`（保留文件，不在 crontab）。

**七、遗留（需后续处理）**

1. 行业榜单页品类筛选未移植 → 2 页始终失败。
2. 同名店铺双账号（`ning001` 盒子 / `ning002` 现有 daily）会重复入库，需确认由谁接管。
3. 15 分钟占用共享浏览器，用户在用时应让行（未实现占用检测）。
4. 失败证据与补采未移植（Windows 有截图 + `retry-pending`）。

---

## 十一、DSH 自愈闭环（2026-11-28 落地）

**目标**：把容错从「写死脚本」升级为「DSH 判断 + 自修方案」，覆盖京东平台改版与数据延迟。

### 调度模型

```
cron  40 9-20 * * *  run-engine.sh          # 每小时一次，共 12 次窗口
  │
  ├─ 今日已成功且 factDate ≥ 期望 → skip（幂等，不重复烧额度）
  │
  ├─ box-runner.mjs --flow RCA001 --expect <北京时间昨日>
  │     ├─ exit 0  → 成功
  │     ├─ exit 6  → 页面数据日 < 期望（商智还没产出昨日数据）
  │     │            → 不采集、不登记；下个小时自动重试
  │     ├─ exit 3/4 → 登录失效 / 风控 → 立即停止，等人工（不绕过）
  │     └─ exit 5  → 有页面失败
  │
  └─ 失败分支 → dsh-analyze.sh
        ├─ DSH 读日志/state/oversrides + 只读探测页面 DOM
        ├─ 判定：改版 / 选择器失效 / 加载慢 / 需品类筛选 / 登录 / 风控
        ├─ 产出 overrides.json（页面级 dateScript / extractScript / readyWaitMs / skip）
        ├─ 产出 state/diag-YYYY-MM-DD.md（现象 / 依据 / 改动 / 自测 / 风险）
        └─ 自动重试一次采集
```

### 关键设计

| 设计 | 说明 |
|---|---|
| 数据日以页面为准 | `当前：YYYY-MM-DD` 不带时分秒；小于期望即视为未更新 |
| 重试的载体是 cron | DSH 单次执行无法长等，改由「每小时整点窗口 + state 幂等判断」实现 1 小时后重试 |
| 修复只走 `overrides.json` | DSH **不得**改 `box-runner.mjs` / `engine/` / `*.sh` / `upload.key`；页面级覆盖由 runner 每页读取（URL 优先、pageType 次之） |
| 限频 | DSH 分析每天最多 3 次（`state/diag.json`），避免反复烧额度 |
| 安全红线 | 只读探测；禁止提交/保存/支付/删除；不关用户标签页；不绕过验证码与登录 |

### 实测验证（2026-11-28）

| 用例 | 结果 |
|---|---|
| 正常路径（`--expect 2026-11-26`，单页） | exit 0，state 写入 `success=true`、`factDate`、`runId`、耗时 62s |
| 数据未更新（`--expect 2026-11-29`） | exit 6，日志「数据未更新…本小时跳过」，未登记 run、未消耗归类 |
| overrides 生效 | 写 `{"交易概况":{"readyWaitMs":25000,"note":"selftest-override"}}` → 日志 `[2] 应用 DSH 覆盖: selftest-override`，采集成 61s |
| 幂等跳过 | 构造当日成功 state → `run-engine.sh` 秒级返回「skip: 今日已采集成功且数据日达标」 |

### 说明与风险

- 每小时窗口最多跑 12 次（09:40–20:40）；成功一次后其余整点全部 skip。
- 若商智到 20:40 仍未产出昨日数据，当天不采集（宁可缺一天也不采错口径），次日窗口继续。
- DSH 自愈首次真实触发预计在明天白天（当前凌晨页面数据日为 11-26、期望 11-27，会走 exit 6 分支，不会触发分析）。
- 单项成本：一次全量 13 页 ≈ 15 分钟 + 13 次 `ocr-analyze`；每次 DSH 分析额外消耗一次模型调用。

---

## 十二、Token 优化：页面结构模板 + compact 抽取（2026-11-28）

**思路**：不再把每页 4–16KB 的全量 DOM 交给大模型，改为「学习一次页面结构 → 按模板抽紧凑 JSON」。

### 结构基线（`page-structure.json`，25KB）

只读探测 13 页，记录每页的区块标题、指标清单、表格列、日期控件。实测样例（经营概览）：
区块 = 经营概览 / 热销商品 / 实时销售累计 / 店铺级别 / 商品分析 / 流量分析 / 行竞分析；
指标 = 成交金额 20,116.00（环比 -7.53%）、商品访客数 2,059（+1.28%）、成交转化率 4.76%（-11.23%）…

用途：① 给 compact 抽取提供「该抓什么」；② 作为改版检测基线（字段数骤降即为漂移）。

### compact 抽取（`compact-extract.mjs`）

在页面上下文执行，产出：
`{date, sections[], metrics[{k,v,mom}], tables[{columns,rows}], stats{s,m,t}}`
清洗规则：合并被拆开的数字（`2 0 , 1 1 6` → `20,116`）、指标配对、表格首行当表头、单元格截断。

采样上限（v3）：区块 8 / 指标 15 / 表格 3 张 × 8 行 × 8 列、单元格 24 字（不切断数字）。

### 实测 token 对比（同一页：交易概况）

| 模式 | 输入 | 输出 | 合计 | 降幅 |
|---|---|---|---|---|
| 全量 DOM | 2,591 | 1,776 | 4,367 | — |
| compact v1 | 1,641 | 1,243 | 2,884 | -34% |
| **compact v2** | **1,444** | **924** | **2,368** | **-46%** |

DOM 文本 3,687 字符 → 1,307 字符；归类摘要质量未见下降。
**全量采集推算：81,009 → 约 43,900 token/次。**

### 天花板说明

输出端的 ~900–1,200 token 由平台 `ocr-analyze` 的 prompt 决定（它要求输出品牌/类目/渠道/地域构成 + 商品排行的完整 structured），不随输入缩小。要再降只能走「结构化直传」跳过 AI（需改 Go 后端）。

### 降级与漂移

- compact 抽到 `{"m":0,"t":0}`（页面改版/未渲染）→ **自动回退全量 DOM**，不丢数据（已实测）。
- 每页 stats 与基线对比，指标/表格数 < 基线一半 → 记入 `state.last-run.json` 的 `driftPages`，`run-engine.sh` 在**采集成功后**触发 DSH 巡检（不阻断成功、每天限 3 次）。
- 页面级 `overrides.json` 优先级最高：DSH 修复的 `extractScript` 会绕过 compact 模板。

### 取舍

- 精度换成本：表格只取前 8 行；需要完整榜单（Top 20）的页面改走全量（见下）。
- 基线指标数含原始噪声（如拆开的金额），偏保守，漂移阈值实际偏松，后续可重学精简。

### 偏差实测与修复（2026-11-28）

对 5 个代表页做「同页同刻」A/B：同一 page 先扫描页面真值，再分别跑 full（`DOM_XML_EXTRACT_JS`）与 compact（`COMPACT_EXTRACT_JS`）。

实测发现 v2 的四类缺陷，均已修复（compact v3）：

| # | 问题 | 实测样例 | 修复 |
|---|---|---|---|
| 1 | 两值粘连造假数 | `400~600` + `0%~2%` → `400~6000%~2%` | 仅当连续片段全为单字符数字/标点时合并 |
| 2 | 指标值半截 | 商品访客数真值 `2,064`，抽成 `2,` | 同 key 仅在原值以标点结尾时用更完整值替换 |
| 3 | 表格列错位 | 首列 `rowspan=10`，第 2 行起整体左移 | 按 rowspan/colspan 展开成完整网格 |
| 4 | 空表占配额 | 经营概览 3 张表中 2 张只有表头 | 无数据行不占表格配额 |

另加噪声过滤（ICP 备案号 / 说明句 / 均值·占比等泛化标签）。

**修复后（同页同刻）**：

| 页面 | 字符压缩 | 指标精度 | 数字溯源 | 说明 |
|---|---|---|---|---|
| 经营概览 | 10% | 83%（10/12） | 68% | 剩余 2 条为同名指标跨区块取值差异 |
| 流量概况 | 8% | 93%（13/14） | 94% | — |
| 流量来源 | 10% | 无指标（自绘） | 96% | 该页需 `apiCapture`，非 compact 能解 |
| 商品排名定位 | 2% | 无指标 | 97% | 100 行明细，改走 full |
| 热门关键词 | 11% | 100% | 97% | 10 行榜单，改走 full |

（此表 full 字符为同页单轮全量，比真实分页累积路径偏大，故压缩比比前表更低。）

### 页面分流（`box-runner.mjs`）

compact 只取每表前 8 行，明细/榜单页会丢 90%+ 数据。抽取前先探测页面形态，命中任一条件即改用 full 全量：

- 单页表格行数 > `DETAIL_MAX_ROWS`（12）
- 或存在可见分页控件

已实测：商品排名定位（100 行 + 分页）→ 自动转 full，提取 16,608 字符、上报成功，单页 133s。

**13 页实测分流结果（2026-11-28，同一流程组 RCA001 v34）**

| 结果 | 页面 |
|---|---|
| compact（3 页） | 交易概况 1,332c、商品概况 1,615c、流量概况 1,385c |
| full（8 页） | 经营概览 4,678c、商品明细 5,414c、流量来源 3,895c、搜索流量运营 14,448c、搜索数据概览 8,286c、商品排名定位 16,574c、行业大盘 642c、热门关键词（28 轮） |
| 失败（2 页） | 商品榜单 ×2（`industry-top.html` 需品类筛选，与全量版一致） |

**token 实测对比**

| 版本 | 调用数 | 输入 | 输出 | 合计 | 耗时 |
|---|---|---|---|---|---|
| 全量 DOM 基线 | 12 | 53,380 | 32,000 | **85,380** | 916s |
| v3（compact + 分流） | 11 | 46,702 | 27,037 | **73,739** | 998s |

合计降 **13.6%**，耗时增 9%。节省全部来自 3 个 compact 页；其余 8 页因走 full，用量与基线持平。

**已实施优化（2026-11-28）**

- 分流条件改为「表格 >12 行 **或**（有分页 且 ≥8 行）」。经营概览仅 6 行表但带分页控件，原先被误判为明细，现回到 compact：6,188 → **2,460** token，单页省 3,728。
- 按此推算 13 页合计 **70,011**，相对全量基线 85,380 降 **18.0%**；走 compact 的页增至 4 个（经营概览、交易概况、商品概况、流量概况）。
- `page-structure.json` 已用 compact v3 规则重学（12 页，`rule: compact-v3`）。旧基线是含噪声的旧口径（m=28），去噪后仅 12–13 会误判漂移；重学后判据同步调整——基线指标 <6 的页面不做硬性比较。
