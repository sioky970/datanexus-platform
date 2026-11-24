# 京策云图 · 微信小程序（Datum Nebula）

> Taro 4.3.3 + React 18.3.1 + TypeScript 5 / 仅编译微信小程序（weapp）
> 工程实现依据：`文档/微信小程序技术准备方案.md`（以下简称「技术方案」）

## 1. 定位与当前状态

- 定位：**看数据 + 轻操作**。采集与执行任务仍在 Windows 桌面端完成，小程序不承载 Playwright。
- 当前版本 `V1-20261119-F002`：骨架链路的**视觉层已重做**（深浅色跟随系统、默认浅色），目标是跑通「构建 → 导入开发者工具 → 上传体验版」链路。
- 已具备：登录态恢复、微信登录、首次绑定（手机号快速验证 / 账号密码兜底）、首页、我的、关于、隐私政策、分包图表运行时。
- 尚未具备：具体业务页面与业务接口（业务方未提供范围，**未虚构任何业务页面**）、真实后端 `/api/wx/*`、正式图表库。

## 2. 环境要求

| 项 | 要求 |
|---|---|
| Node.js | >= 18（本机 Node 24 实测构建通过） |
| 包管理 | npm（仓库内使用 npm，锁定 `package-lock.json`） |
| 微信开发者工具 | 稳定版，基础库 >= 3.0（`project.config.json` 默认 `libVersion: 3.5.7`） |
| 小程序 AppID | `wx06dfeaa617f111d2` |

> **AppSecret 不入库**：仓库与小程序产物中不得出现 AppSecret。后端换取 `access_token` 时只从服务端环境变量 `WX_APP_SECRET` 读取（读取逻辑放服务端配置层），AppID 由 `WX_APP_ID` 提供。

## 3. 目录结构

```
用户端/微信小程序/
├── config/
│   ├── index.ts          # Taro 编译配置（designWidth 750 / 分包 / sitemap 拷贝）
│   ├── env.ts            # 环境变量解析（WX_API_BASE / WX_USE_MOCK）
│   ├── dev.ts            # 开发环境：注入 API_BASE，默认开启 mock
│   └── prod.ts           # 生产构建：注入 API_BASE，默认关闭 mock
├── src/
│   ├── app.config.ts     # 页面注册、tabBar、分包、preloadRule
│   ├── app.tsx / app.scss
│   ├── pages/            # 主包：launch / bind / home / mine
│   ├── package-report/   # 分包：图表运行时（Canvas 2D）+ 验证页
│   ├── package-industry/ # 分包：行业数据（占位，待业务确认）
│   ├── package-misc/     # 分包：关于 / 隐私政策
│   ├── services/         # request（请求层）/ auth（登录绑定）/ mock（mock 层）/ api-error
│   ├── stores/session.ts # Zustand 会话（token / refreshToken / user）
│   ├── utils/            # storage（datanexus-wx- 前缀）/ format
│   ├── config/version.ts # 版本号与构建环境
│   ├── sitemap.json
│   └── ...
├── types/global.d.ts     # Taro 与 defineConstants 全局类型
├── project.config.json   # miniprogramRoot: "dist/"
├── tsconfig.json / babel.config.js / package.json
└── README.md
```

## 4. 本地开发与构建

```powershell
cd 用户端\微信小程序
npm install

# 开发（watch 编译到 dist/，改代码后开发者工具自动刷新）
npm run dev:weapp

# 生产构建（上传/体验版用这一步产物）
npm run build:weapp

# 类型校验
npm run typecheck
```

产物目录：`dist/`（`project.config.json` 的 `miniprogramRoot` 指向此处）。

## 5. 导入微信开发者工具并上传体验版

1. 先执行 `npm run build:weapp`，确认 `dist/` 有产物（`app.json`、`pages/`、`package-*`）。
2. 打开微信开发者工具 → **导入项目**：
   - 目录：选择 `用户端\微信小程序`（**不是** `dist/`）
   - AppID：填 `wx06dfeaa617f111d2`（与 `project.config.json` 的 `appid` 保持一致）
   - 后端服务：不使用云开发
3. 本地调试：在「详情 → 本地设置」勾选**「不校验合法域名、web-view（业务域名）、TLS 版本以及 HTTPS 证书」**（仅限本地；真机 / 体验版必须走已配置域名）。
4. 开发期使用 `npm run dev:weapp` 保持 watch；上传前建议执行一次 `npm run build:weapp`（生产构建、mock 默认关闭）。
5. 上传：开发者工具右上角 **上传** → 填写版本号（与 `src/config/version.ts` 的 `APP_VERSION` 一致）与项目备注。
6. 在微信公众平台 → **管理 → 版本管理**：
   - 「开发版本」可**设为体验版**，并添加体验成员微信；
   - 需正式发布时再「提交审核」。

> 体验版与真机**不会**豁免域名校验，需先完成第 11 节的服务器域名配置。

### 5.1 命令行上传（miniprogram-ci）

**① 生成上传密钥**

微信公众平台 → **管理 → 开发管理 → 开发设置 → 小程序代码上传** → 生成「**小程序代码上传密钥**」并下载 `.key` 文件。密钥只展示/下载一次，下载后请立刻转移到**仓库之外**保存（示例位置：`C:\Users\<用户名>\.datanexus-secrets\private.wx06dfeaa617f111d2.key`）。仓库已用 `.gitignore` 兜底忽略 `*.key` / `private.*` / `*.pem`。

**② IP 白名单**

同一页面「小程序代码上传」→ **IP 白名单**，把执行上传的机器（或 CI Runner）的**公网出口 IP** 加入白名单；密钥与 IP 是绑定的，换机器上传前先加白名单。建议保留「上传代码时需要 IP 白名单」为开启状态。

**③ 配置环境变量并上传**

私钥路径**只**从环境变量 `WX_UPLOAD_KEY_PATH` 读取，脚本不接受命令行传入路径，也不会打印路径或密钥内容。

```powershell
cd 用户端\微信小程序
npm run build:weapp                                   # 先产出最新生产构建

$env:WX_UPLOAD_KEY_PATH="C:\Users\97066\.datanexus-secrets\private.wx06dfeaa617f111d2.key"
npm run upload -- --version V1-20261120-F003 --desc "绑定页重做" --robot 1
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--version` | `src/config/version.ts` 的 `APP_VERSION` | 上传版本号；脚本会校验 `dist/` 中确实包含该版本号，不一致直接终止 |
| `--desc` | `命令行上传` | 后台「开发版本」备注 |
| `--robot` | `1` | 机器人编号 1–30，多人并行上传时用不同编号区分 |

脚本行为：只上传 `project.config.json` 的 `miniprogramRoot`（即 `dist/`）；沿用 `project.config.json` 的编译设置；失败时输出微信返回的原始 `errcode` / `errmsg`，**不自动重试**（IP 白名单、密钥失效类错误重试无意义）。

常见错误：`40164` = 调用 IP 不在白名单；`40001` / 私钥相关报错 = 密钥不匹配或已失效，需重新生成密钥。

**④ 查看与发布**

上传成功后，在微信公众平台 → **管理 → 版本管理 → 开发版本**可看到对应版本号与备注，设为体验版或提交审核。

## 6. 环境变量与 Mock 开关

| 变量 | 默认值 | 说明 |
|---|---|---|
| `WX_API_BASE` | `https://api.datanexus-agent.com` | 接口基地址，编译期注入为常量 `WX_API_BASE`，业务代码禁止硬编码域名 |
| `WX_USE_MOCK` | 开发 `true` / 生产 `false` | 是否启用登录绑定 mock 层 |

```powershell
# 开发期关闭 mock，直连真实后端
$env:WX_USE_MOCK="false"; npm run dev:weapp

# 构建开启 mock 的调试包（仅内部联调用，禁止提审）
$env:WX_USE_MOCK="true"; npm run build:weapp
```

Mock 层（`src/services/mock/wx-auth-mock.ts`）：

- 只接管 `POST /api/wx/auth/login`、`bind-phone`、`bind-account`、`GET /api/wx/auth/binding`、`POST /api/wx/auth/unbind`、`POST /api/auth/refresh`、`GET /api/auth/me`、`POST /api/auth/logout`；其余路径透传真实后端。
- 首次 `login` 返回 `bound:false + bindTicket`，绑定成功后返回会话；绑定状态存在本地存储 `datanexus-wx-mock-state`，**清除开发者工具缓存即重置**。
- 构建期的 `@mock` alias 决定引入哪个实现：开发构建 → `wx-auth-mock.ts`（真实 mock），生产构建 → `wx-auth-mock.noop.ts`（恒返回 null）。因此**生产产物中不含 mock 票据、演示账号等任何 mock 数据**，`WX_USE_MOCK=false` 也不会发起 mock 鉴权。

## 7. 请求层约定（`src/services/request.ts`）

1. 响应信封 `{ code, msg, data }`，**成功码 20000**（不是 0）。业务失败按 `code` 分支，不依赖 `msg` 文案。
2. 鉴权头 `Authorization: Bearer <token>`；小程序无 Cookie，不使用 `Set-Cookie`。
3. 超时显式设置 **15s**（`DEFAULT_TIMEOUT`），不依赖默认 60s。
4. `401` 触发**单飞刷新**（并发请求只发一次 `/api/auth/refresh`），刷新成功后自动重放原请求一次；刷新失败抛错，由启动页重新静默登录或进入绑定页。
5. 重试：GET 网络错误重试 1 次；写操作（POST/PUT/DELETE）不自动重试，需要幂等时传 `idempotencyKey`（透传 `Idempotency-Key` 头）。
6. 日志只输出 `method / path / status / code / traceId`，**不输出 token、openid、完整手机号**。
7. 本地存储统一前缀 `datanexus-wx-`，禁止存明文手机号与 `session_key`。

错误码定义见 `src/services/api-error.ts`（与技术方案 2.8 对齐）：`40101` code 失效、`40102` bindTicket 失效、`40103` 手机号验证失败、`40312` 账号到期、`40313` 账号停用、`40401` 未找到账号、`40901/40902/40903` 绑定冲突、`42901` 频控。

## 8. 登录与绑定链路

```
启动页(pages/launch)
  ├─ 本地 access 可用 → GET /api/auth/me 校验 → 首页
  ├─ access 过期、refresh 可用 → POST /api/auth/refresh → 首页
  └─ 都不行 → wx.login → POST /api/wx/auth/login
        ├─ bound=true → 写会话 → 首页
        └─ bound=false → 携带 bindTicket 进入绑定页(pages/bind)
              ├─ 手机号快速验证（button open-type="getPhoneNumber" → e.detail.code）
              └─ 账号密码兜底 → 绑定成功直接返回完整会话 → 首页
```

- 绑定是一次性的：绑定后再次登录只认 `openid`，不再重复验证手机号（控制手机号验证费用）。
- 「我的」页支持**退出登录**（保留绑定）与**解绑微信**（后端需同时吊销该用户全部 `client='miniprogram'` 会话）。
- 小程序页面禁止使用 `window.confirm / alert / prompt`，统一用页面内弹层或 `Taro.showModal`（与仓库客户端约定一致）。

## 9. 后端接口契约（已由 Go 平台后端实现，见 `运营后台/Go平台后端/wx_auth.go`）

统一响应信封：`{ "code": 20000, "msg": "ok", "data": {...} }`；`5xxxx` 错误需带 `traceId`。

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| POST | `/api/wx/auth/login` | 无 | `wx.login` code 换 openid；已绑定返回会话，未绑定返回 bindTicket |
| POST | `/api/wx/auth/bind-phone` | bindTicket | 手机号快速验证并自动绑定 |
| POST | `/api/wx/auth/bind-account` | bindTicket | 账号密码兜底绑定 |
| GET | `/api/wx/auth/binding` | Bearer | 绑定状态（脱敏手机号、绑定时间、来源） |
| POST | `/api/wx/auth/unbind` | Bearer | 解绑当前微信并吊销小程序会话 |
| POST | `/api/wx/auth/review-login` | 无（白名单 openid） | 审核专用：白名单 openid 进入演示账号 |
| POST | `/api/auth/refresh` | 无 | **复用**主平台刷新，需从旧会话继承 `client` |
| POST | `/api/auth/logout` | Bearer | **复用**，作废当前 access |
| GET | `/api/auth/me` | Bearer | **复用**，返回当前用户 |

**1）`POST /api/wx/auth/login`**

```json
// 请求
{ "code": "wx.login 返回的 code" }

// 已绑定
{
  "code": 20000, "msg": "ok",
  "data": {
    "bound": true,
    "token": "******",
    "refreshToken": "******",
    "expiresAt": "2026-11-19T18:00:00+08:00",
    "refreshExpiresAt": "2026-12-04T16:00:00+08:00",
    "client": "miniprogram",
    "user": {
      "id": "u_xxx", "merchantId": "m_xxx", "merchantName": "示例商户",
      "displayName": "张三", "pageIds": ["page.home", "page.report"]
    }
  }
}

// 未绑定
{ "code": 20000, "msg": "ok", "data": { "bound": false, "bindTicket": "******", "ticketExpiresIn": 300 } }
```

**2）`POST /api/wx/auth/bind-phone`**：`{ "bindTicket": "******", "phoneCode": "getPhoneNumber 回调 e.detail.code" }` → 成功响应同「已绑定」。
- 手机号在 `merchant_users.phone` 中匹配不到账号（`40401`）或多账号冲突（`40902`）时，**前端不按错误处理**：自动切到「账号密码」页签并展示引导提示（「该手机号未关联平台账号，请继续输入平台账号和密码完成绑定」），沿用原 `bindTicket` 直接提交，无需重新进入小程序。
**3）`POST /api/wx/auth/bind-account`**：`{ "bindTicket": "******", "username": "账号", "password": "******" }` → 成功响应同「已绑定」；密码错误返回 `40011`。
**4）`GET /api/wx/auth/binding`**：

```json
{ "code": 20000, "msg": "ok",
  "data": { "bound": true, "phoneMasked": "138****0000", "boundAt": "2026-11-19T16:00:00+08:00", "source": "phone", "status": "active" } }
```

**5）`POST /api/wx/auth/unbind`**：请求体 `{}`；成功 `{ "code": 20000, "data": { "message": "unbound" } }`。
**6）`POST /api/wx/auth/review-login`**：`{ "code": "wx.login code", "reviewCode": "可选" }`，仅白名单 openid 生效；非白名单不得泄露白名单信息。
**7）`GET /api/auth/me`**：`data.user` 字段与上面 `user` 一致（当前实现兼容 `data.user` 与扁平结构）。

### 后端改造清单

1. 新增表 `wx_miniprogram_bindings`（`id` 前缀 `wxb_`，`open_id` 唯一键，`user_id` + `status` 索引）——字段定义见技术方案 2.5。
2. `merchant_sessions` 增加 `client VARCHAR(32) NOT NULL DEFAULT 'web'` 与索引 `(user_id, client)`，经 `addColumnIfMissing` 自动补列。
3. 环境变量：`WX_APP_ID`、`WX_APP_SECRET`（**仅服务器**）、`WX_REVIEW_OPENIDS`（审核白名单，逗号分隔）、`WX_REVIEW_USERNAME`（审核号绑定的演示账号用户名，默认 `demo`）。
4. `jscode2session` / `getuserphonenumber` 一律在服务端调用；`session_key` 不落库、不返回、不打印。
5. 手机号归一化后仅匹配 `status='active'` 账号，且必须**恰好 1 个**；多匹配返回 `40902`，不得猜测。
6. 绑定写入使用事务 + 唯一键兜底；解绑在同一事务内吊销该用户全部 `client='miniprogram'` 会话。
7. 登录 / 绑定接口按 IP + openid 限流（建议 10 次/分钟，超限 `42901`）。

## 9.1 AI 经营助手（2026-11-20）

首页即「AI 经营助手」：豆包式对话界面，服务端使用平台已配置的 DeepSeek 密钥，**小程序不接触任何供应商密钥**。

- **对外身份**：统一回答为「京策云图AI混合模型」，系统提示词禁止暴露 DeepSeek 等底层供应商（`ai_prompts.assistant.system`，后端 `wx_assistant.go` 提供默认值）。
- **数据依据**：仅使用当前登录用户自己的真实数据拼装上下文——店铺基本信息、行业/细分行业、`shop_operational_daily` 近 30 天核心指标（成交金额/单量/客单价/转化率/访客/曝光）、近 7 天渠道、行业榜单与行业分析摘要、最近报告/执行方案标题。严禁编造数值或京东不存在的功能（缺失时的处理见下条）。
- **店铺切换**：默认主店铺；`GET /api/wx/assistant/context` 返回该商户 `active + bound` 店铺列表，可在首页顶部切换。
- **多会话（往期对话）**：首页顶部「记录」打开往期对话抽屉，抽屉内可切换、删除单个会话、清空全部；「＋」直接新建对话。每个会话最多 40 条消息，最多保留 30 个会话，标题取首条用户提问（超长截断）。存储键：索引 `datanexus-wx-assistant-sessions`、正文 `datanexus-wx-assistant-session-<id>`、当前会话 `datanexus-wx-assistant-active-session`；旧版单会话 `assistant-history` 首次启动自动迁移为一个会话。所有记录只存本机，清缓存即清空。
- **回答格式（强约束）**：一律按「**分析结论 + 落地产出**」组织——一句话结论（≤100 字）+ 第二部分产出/数据 + 三个推荐追问。产出型问题（长尾词、标题、卖点、文案、货品清单、方案）必须直接生成可复制使用的清单并用 **表格** 展示，用户未指定数量时默认 5 条，不能只给方法论；分析型问题用折线/柱状/饼图。总结可使用 Markdown（加粗、不超过 3 条的短列表），禁止标题/表格/代码块；所有数字类信息只在数据块中出现。前端由 `src/components/markdown` 自研渲染器解析，不引入任何第三方 Markdown 库；用户输入仍按纯文本展示。
- **思考过程演绎**：发送后先在气泡内模拟 5 步思考（理解问题 → 检索店铺经营数据 → 核对行业大盘与竞品 → 指标推演与归因 → 组织结论与落地方案），当前步闪烁、已完成步打勾；约 2.1 秒走完后折叠为「已完成思考 · 5 步」，点击可展开回看。思考结束才开始正文逐字播放，所以完整回答的演绎节奏为「思考 ~2s + 正文 7–10s」。
- **逐字演绎（7–10 秒）**：后端仍按真实流式返回，前端把「可见文本」排队播放——整段回答按 7–10 秒目标节奏逐字上屏（短回答按最大间隔自然加快）；viz/sugg 数据块不参与播放，避免用户干等一串 JSON；播放期间保持「停止」可用，停止会立即补齐剩余内容并收尾。
- **智能话题**：每次新建对话调用 `POST /api/wx/assistant/topics`，由模型基于用户近期关注点生成 3 个话题——**2 个延续历史方向（入门深度）+ 1 个相关拓展（进阶，界面带「进阶」标签）**；首次使用无历史时按电商通用方向生成。生成中显示占位骨架，失败时前后端各有兜底话题，不阻塞对话。
- **语音输入（微信式切换）**：输入栏左侧为模式切换图标——文字模式显示语音图标，点击切换到语音模式；语音模式下输入框替换为「按住 说话」按钮，同时图标变为键盘图标，点击切回文字模式。按住「按住 说话」开始录音并弹出居中浮层：跳动的声波 + 录音计时 + 「松开发送，上滑取消」；手指上移超过 60px 进入取消态（按钮与浮层变红、提示「松开取消」），松开即取消；录音中按钮文案变为「松开发送」。识别成功直接作为提问发送（正在回答时先填入输入框）。使用微信官方「同声传译」插件（`WechatSI`，provider `wx069ba97219f66d99`，版本 `0.3.5`），**需先在小程序后台「设置 - 第三方设置 - 插件管理」添加该插件**。录音需 `scope.record` 授权，拒绝时以悬浮 toast 提示去设置开启；回答生成中按钮禁用。
- **推荐追问**：模型应在回答末尾输出 sugg 数据块；后端会在 `done` 事件中统一下发 `suggestions`——若模型漏输出或解析不足 3 条，**后端会补一次轻量生成**，前端再兜底一组通用问题，因此每条回答都会有 3 个可点击追问。三个问题按固定方向生成：① 对上轮回答的深挖追问；② 相关话题的另一个侧面；③ 用户可能感兴趣的延伸话题。仅**最新一条回答**下展示；点击即作为新提问发送。历史消息保留但不再展示。
- **数据按需使用**：后端按最近几条用户提问做关键词判断，**不需要本店数据时不注入数据上下文**（省 token，也避免模型围绕无关数据作答）；数据整体为空或部分缺失时，只回答有支撑的部分，不再强制输出「暂无数据」模板话术，只有问题本身必须依赖本店数据时才用一句话提示采集。
- **可视化查看**：带数据块的回答在气泡内显示「查看数据图表」入口，点击进入分包页 `package-report/pages/assistant-viz/index`；视图数据按 id 存本地（最多保留 20 组），消息记录只存 `vizId`，避免历史膨胀。图表运行时（Canvas 2D）只存在于该分包，主包不引任何图表依赖。

viz 数据块协议（`src/services/viz.ts` 解析并做字段校验，非法视图直接丢弃）：

````
```viz
{"views":[
  {"type":"line","title":"最近7天成交金额","unit":"元","categories":["11-14","11-15"],"series":[{"name":"成交金额","data":[12000,15200]}]},
  {"type":"bar","title":"渠道对比","categories":["搜索","推荐"],"series":[{"name":"访客","data":[1200,860]}]},
  {"type":"pie","title":"流量来源占比","unit":"%","items":[{"name":"搜索","value":35},{"name":"推荐","value":28}]},
  {"type":"table","title":"渠道明细","columns":["渠道","访客数","成交金额"],"rows":[["搜索","1200","3.2万"]]}
]}
```
````

- 上限：3 个视图、折线/柱状最多 4 条系列与 31 个分类、饼图 2–12 项、表格最多 6 列 12 行。
- 流式过程中未闭合的数据块只剥离不解析，避免半截 JSON 造成图表抖动；`done` 时再统一解析并落本地。

接口（统一 Bearer 鉴权，信封 `{code,msg,data}`）：

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| GET | `/api/wx/assistant/context` | 商户 token | 返回 `activeShopId / shops[] / industryName / subIndustry / dataDate / hasData` |
| POST | `/api/wx/assistant/chat` | 商户 token + 套餐生效 | 请求 `{ shopId?, messages:[{role,content}] }`，SSE 流式返回 |

SSE 事件（正文为标准 UTF-8 JSON；小程序按增量 UTF-8 解码，已处理跨 chunk 截断的多字节字符）：

```
data: {"type":"start","requestId":"req_xxx"}
data: {"type":"delta","content":"近 7 天..."}
data: {"type":"done","requestId":"req_xxx"}
data: {"type":"error","message":"AI 服务暂时不可用，请稍后重试"}
```

约束：最多 12 条历史、单条 2000 字、总长 12000 字；单用户 8 次/分钟；使用 `chat_fast` 预设（`deepseek-v4-flash`），回答上限 2400 tokens（含 viz 数据块）。

> **Nginx**：`/api/wx/assistant/chat` 为 SSE，需关闭代理缓冲（后端已返回 `X-Accel-Buffering: no`；若前缀统一开启 `proxy_buffering on`，请为该路径单独配置 `proxy_buffering off`）。

> **本地联调**：小程序默认请求生产 API。后端未部署该接口前可用 `$env:WX_API_BASE="http://127.0.0.1:端口"; npm run dev:weapp` 指向本地桩/本地后端，并在开发者工具勾选「不校验合法域名」。

## 10. 分包与体积（实测，`npm run build:weapp`）

| 包 | 内容 | 实测体积 |
|---|---|---|
| 主包 | launch / bind / home（AI 助手对话 + viz 协议解析）/ mine、流式对话服务、请求层、Zustand、基础样式、主 logo 四档（96/160/256/320）、tabBar 图标 | **446.7 KB** |
| `package-report` | 图表运行时（Canvas 2D）+ 验证页 + AI 可视化详情页（折线/柱状/饼图/明细表格） | 7.0 KB |
| `package-industry` | 行业数据占位页（待业务确认） | 1.5 KB |
| `package-misc` | 关于 / 隐私政策 | 8.2 KB |
| 整包 | 主包 + 全部分包 | **463.4 KB** |

> 上表数字为 F003 生产构建实测；F004 新增的 viz 解析（纯 TS）与可视化详情页均为自绘 Canvas，不引入任何第三方图表库，发布构建时复核后更新。

- 上表为**生产构建**实测值；生产产物体积略小于开发构建（生产构建用空实现替换 mock，见下）。
- 主 logo 更换为品牌云纹图形（V1-20261120 起）后，主包由 487.0 KB 降至 429.4 KB（−57.6 KB），主要来自按用途分档 + 调色板压缩。
- AI 经营助手（2026-11-20）新增首页对话界面与流式请求服务，主包 +17.3 KB。

- 主包目标 < 1.5MB（硬上限 2MB），当前约 447KB，余量充足。
- 图表运行时只存在于 `package-report`，主包不引入任何图表库；`app.config.ts` 已配置首页 Wi-Fi 空闲预下载 `package-report`。
- 后续接入 ECharts 裁剪版 + `ec-canvas` 时替换 `package-report/components/chart-canvas` 内部实现，**仍保持 `{ categories, series }` 数据契约**，并保持只在该分包内引用。

### 10.1 深浅色与视觉资产

- **跟随系统，默认浅色**：`app.json` 开启 `darkmode: true` 并设 `themeLocation: "theme.json"`，窗口底色 / 导航栏 / tabBar 用 `@变量` 引用 `src/theme.json` 的 `light` / `dark` 两组值——这部分在 JS 执行前生效，首屏不会闪白；页面样式侧在 `src/app.scss` 里以 `page` 上的 CSS 变量为唯一色源，`@media (prefers-color-scheme: dark)` 覆盖同名变量。系统无偏好时媒体查询不命中，走浅色。
- **CSS 变量**：`--dn-bg` / `--dn-surface` / `--dn-line` / `--dn-text` / `--dn-muted` / `--dn-brand` / `--dn-gold` / `--dn-chart-1..4` 等，页面样式只允许引用变量，禁止硬编码色值。
- **Logo 资产**（原图为透明背景 PNG，因此不转 JPG，避免深浅色下出现白底方块；已按用途分档并逐档压缩）：

主 logo 为品牌云纹图形（源图 314×222，透明底）。源图宽度有限，**最大只输出到 320px 宽**，不做更高档插值放大；若后续需要应用图标 / 分享图，需提供更高分辨率源图后再补档。

| 文件 | 尺寸 | 体积 | 使用位置 |
|---|---|---|---|
| `src/assets/logo/logo-320.png` | 320×208 | 27.3 KB | 启动页（展示 200×130rpx） |
| `src/assets/logo/logo-256.png` | 256×166 | 18.6 KB | 关于页（展示 168×109rpx） |
| `src/assets/logo/logo-160.png` | 160×104 | 8.3 KB | 绑定页（96×62rpx）/ 我的头像（96×62rpx） |
| `src/assets/logo/logo-96.png` | 96×62 | 3.9 KB | 首页品牌标（展示 72×47rpx） |
| `src/assets/tabbar/tab-*.png` | 81×81 | 2.5–2.9 KB | tabBar 原生图标（未选中 / 选中各一套） |

> 四档均为 256 色调色板 + 无缝抖动压缩（视觉无可辨色带），合计 58.1KB。展示尺寸与图片像素按 3 倍屏对齐（展示 rpx × 1.5 ≈ 图片像素宽），避免大图小用。

- **卡通形象资源（暂存，未打包）**：原红色云朵卡通吉祥物整套位图归档在 `src/assets/logo/mascot/`（`mascot-512` / `mascot-256` / `mascot-128` / `mascot-81`，512×512 透明底）。当前页面不再引用，Taro 不会打进产物；后续做 IP 形象、活动页、分享图时可直接复用（512 档为最高质量源，其余档由它等比缩放而来）。

- 81px 的写实图形在 tabBar 内不可辨识，故 tabBar 图标使用同品牌色系（未选中 `#8A8F99`、选中 `#B3202A`）绘制的线性 glyph；品牌标使用主 logo 位图。
- **UI 图标 = Ant Design Icons（MIT，阿里蚂蚁集团）**：SVG 素材库存于 `src/assets/icons/antd/{outlined,filled,twotone}`（848 个，未被 import 不进产物）；实际使用的 10 个图标由一次性脚本按品牌配色渲染为 base64 PNG，集中生成在 `src/styles/icons.scss`（`@use` 引入 `app.scss`，含 `prefers-color-scheme: dark` 深色变体）。用法：`<View className="dn-ic dn-ic-audio" />`，尺寸默认 32rpx，可用外层类覆写；可用类名：`audio / keyboard / send / caret-down / check / loading / bar-chart / right / right-muted / plus`。新增图标时从素材库选名后重跑渲染脚本（sharp 注入 fill 色）再生成。
- 图表运行时只存在于 `package-report`，主包不引入任何图表库；`app.config.ts` 已配置首页 Wi-Fi 空闲预下载 `package-report`。
- 后续接入 ECharts 裁剪版 + `ec-canvas` 时替换 `package-report/components/chart-canvas` 内部实现，**仍保持 `{ categories, series }` 数据契约**，并保持只在该分包内引用。

## 11. 上线前置（提审前必须完成）

1. 微信后台「开发 → 开发管理 → 服务器域名」分别登记：**request**（`https://api.datanexus-agent.com`）、**uploadFile**、**downloadFile**（图片 / MinIO / CDN 对外域名，需 HTTPS 且不能带端口）。
2. 确认 Cloudflare 未对 `api.datanexus-agent.com` 启用 Bot Fight / 托管挑战（微信 UA 命中挑战会返回非 JSON）。
3. 配好「用户隐私保护指引」：openid、手机号、设备与日志；隐私政策 URL 公网可访问（当前页内链接为 `https://www.datanexus-agent.com/privacy`）。
4. 审核 openid 白名单 + 演示账号 + 完整脱敏演示数据（自动绑定已有账号，审核员无法自助注册）。
5. 检查未完成入口已隐藏：`mine` 页的「图表运行时（开发验证）」仅在 mock 模式（开发构建）显示。
6. 更新 `src/config/version.ts` 的 `APP_VERSION` 与 `package.json` 版本后再上传。

## 12. 待业务方提供

| # | 待确认项 | 影响 |
|---|---|---|
| 1 | 小程序功能范围与页面清单 | 决定分包内容、业务接口与工作量 |
| 2 | 「轻操作」的具体写操作 | 是否需要幂等键、权限与审计 |
| 3 | 行业数据 / 市场指数是否纳入首版 | `package-industry` 是否本期落地 |
| 4 | 设计稿 / 视觉规范 | 首页与业务页 UI |
| 5 | 图片与附件对外域名 | `downloadFile` 域名登记 |
