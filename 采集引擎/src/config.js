// =====================================================================
// config.js 采集服务配置
// ---------------------------------------------------------------------
// 所有配置统一从环境变量读取（服务器 .env 注入），默认值适配 Docker 运行。
// APP_VERSION 为本服务版本台账（发布时更新，遵循 V<大版本>-YYYYMMDD-BNNN）。
// =====================================================================

import 'dotenv/config';

export const APP_VERSION = 'V1-20260924-B002';

export const cfg = {
  // 服务端口（host 网络模式下监听 127.0.0.1）
  port: Number(process.env.PORT || 9031),
  // 平台后端地址
  platformBase: process.env.PLATFORM_BASE_URL || 'http://127.0.0.1:8080',
  // 上报通道：merchant=Windows 客户端（商户 token，归属由服务端解析，生产基线）
  //           uploads =上传密钥通道（X-Upload-Key）
  reportChannel: process.env.REPORT_CHANNEL || 'merchant',
  // 商家平台登录账密
  platformUsername: process.env.PLATFORM_USERNAME || '',
  platformPassword: process.env.PLATFORM_PASSWORD || '',
  // 管理后台 admin 账密（用于经 admin 受信任写库接口把采集数据归属到目标用户）
  adminUsername: process.env.ADMIN_USERNAME || '',
  adminPassword: process.env.ADMIN_PASSWORD || '',
  // 京东登录态 profile 根目录
  profilesDir: process.env.PROFILES_DIR || '/data/profiles',
  // 接主注册表状态落盘文件（持久化 serverApiKey 等，容器重启不丢）
  registryStateFile:
    process.env.REGISTRY_STATE_FILE ||
    `${process.env.PROFILES_DIR || '/data/profiles'}/.registry/state.json`,
  // 管理后台经 Go 后端代理访问本服务的校验 token
  collectorToken: process.env.COLLECTOR_API_TOKEN || '',
  // 无头模式；false 时走 xvfb 真头（兜底风控）
  headless: String(process.env.HEADLESS || 'true') !== 'false',
  // 采集流程组 code（空 = 取第一个已发布）
  flowCode: process.env.FLOW_CODE || '',
  // 接主注册：一次性 provision token（空 = 单服务器独立运行，不接主）
  provisionToken: process.env.PROVISION_TOKEN || '',
  serverId: process.env.SERVER_ID || '',
  baseUrl: process.env.BASE_URL || '',

  // 京东登录相关：商家后台（shop.jd.com）扫码登录宿主页 + 登录二维码获取接口（新接口）
  // 二维码接口 GET qrcode_show.action?_timeStr=<随机串> 直接返回二维码图片流（410x410 PNG），
  // 由浏览器代理实证确认，无需二次请求。登录宿主页负责建立会话，用户扫码后自动完成登录跳转。
  jdLoginUrl:
    'https://passport.shop.jd.com/login/index.action/jdm?ReturnUrl=' +
    encodeURIComponent('https://shop.jd.com'),
  jdQrApiUrl: 'https://passport.shop.jd.com/login/json/qrcode_show.action',
  jdHome: 'https://sz.jd.com/szweb/sz/view/index/home.html',
  // 京麦商家后台首页（旧版登录跳转落点；快照采集已由经营概览替代，仅作登录引导地址）
  jdShopHome: 'https://shop.jd.com/jdm/home',
  // 商智新版经营概览（jdsz.jd.com）：主采集成功路径末尾附加采集，点「天」取最近
  // 一天数据（页面自落地最近完整数据日），独立入库 source_type=overview
  jdszOverview: 'https://jdsz.jd.com/szweb/view/index/home.html',
  // 商智「行业大盘」页（jdsz.jd.com/.../industrySummary.html）：类目/品类控件为
  // 标准级联（`.jmt-cascader-dropdown-lists`，自营身份标签为「品类」、POP 为「类目」），
  // hover 可逐级展开一级→二级→三级 → 作为类目枚举的**首选**探测页（完整三级遍历）。
  jdszIndustrySummaryUrl:
    process.env.JDSZ_INDUSTRY_SUMMARY_URL ||
    'https://jdsz.jd.com/szweb/view/industry/industrySummary.html',
  // 商智行业榜单页（jdsz.jd.com）：**回退**探测页。该页在自营（VC）身份下类目控件为
  // 自绘面板（brand-bs-ind-category-field__panel，仅渲染当前选中路径）→ 无法遍历三级，
  // 故仅在行业大盘页控件缺失/展开失败时回退，且回退路径只取两列。
  // 该页依赖商智「行业数据」权限，无权限账号仅渲染订购引导 → 枚举判定无权限。
  jdszIndustryTop:
    process.env.JDSZ_INDUSTRY_TOP_URL ||
    'https://jdsz.jd.com/szweb/view/industry/industry-top.html',
  // 类目枚举参数：渲染等待 / 总时限 / 逐项间隔 / 各级类目遍历上限
  categoryProbeWaitMs: Number(process.env.CATEGORY_PROBE_WAIT_MS || 10000),
  // 总时限：完整三级遍历节点数可达数千，耗时可达数分钟；接口为异步受理 + 前端轮询，
  // 故上限放宽到 15 分钟（不影响前端体验），仍保留兜底防任务卡死。
  categoryProbeTimeoutMs: Number(process.env.CATEGORY_PROBE_TIMEOUT_MS || 900000),
  categoryProbeStepSettleMs: Number(process.env.CATEGORY_PROBE_STEP_MS || 800),
  // hover 展开子列后的等待：比逐步 settle 短，用于完整遍历提速（选项数为数百量级）
  categoryProbeHoverSettleMs: Number(process.env.CATEGORY_PROBE_HOVER_MS || 400),
  categoryProbeMaxLevel1: Number(process.env.CATEGORY_PROBE_MAX_LEVEL1 || 60),
  categoryProbeMaxLevel2: Number(process.env.CATEGORY_PROBE_MAX_LEVEL2 || 300),
  categoryProbeMaxLevel3: Number(process.env.CATEGORY_PROBE_MAX_LEVEL3 || 3000),
  // 类目枚举结果缓存有效期（0 = 永久），默认 24h
  categoryCacheTtlMs: Number(process.env.CATEGORY_CACHE_TTL_MS || 24 * 60 * 60 * 1000),
  // 扫码轮询参数
  qrPollIntervalMs: 2000,
  qrPollTimeoutMs: 180000,
  // 二维码有效期（ms）：时间兜底判过期。因登录页可能不渲染 DOM「已过期」容器，
  // 超过该时长即视为过期由监控自动换码（京东扫码码约 5 分钟有效，取 180s 提前刷新）
  qrMaxAgeMs: 180000,

  // 采集执行参数（移植客户端 collect_flow.rs 常量）
  maxPages: 100, // 单页分页上限
  pageCollectTimeoutMs: 180000, // 单页采集总时限（ms）：防异常页面无限分页把任务卡在「采集中」
  domXmlMaxChars: 100000, // DOM XML 聚合上限
  slowScrollStep: 1000, // 慢滚动每步像素
  slowScrollMaxSteps: 120, // 慢滚动最大步数
  visitSettleMs: 1500, // 页面访问后等待初始渲染（商智新版异步渲染较慢）
  paginateSettleMs: 1200, // 翻页后等待（数据懒加载需更久）
  classifySettleMs: 2600, // 单页滚动后等待（核心指标表格为异步渲染，250ms 时仍在骨架）
  tokenRetryLimit: 3, // 上报瞬时错误重试次数

  // 浏览器空闲休眠：每账号浏览器进程（独立 cookie 环境）在无运行/排队任务且
  // 空闲超过该时长后自动关闭，释放内存（每账号进程组约 200-400MB，账号数增长
  // 后常驻开销不可忽视）。profile 目录中 cookie/localStorage 已由 persistent
  // context 落盘，休眠不影响登录态；下次采集/登录任务自动唤醒重建 context。
  // 0 = 禁用休眠（兜底开关）。
  idleHibernateMs: Number(process.env.IDLE_HIBERNATE_MS || 15 * 60 * 1000),
};
