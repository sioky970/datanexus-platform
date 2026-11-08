// =====================================================================
// state.js 进程内存状态
// ---------------------------------------------------------------------
// 平台登录态（token/user）、京东登录会话状态机、采集任务互斥与最近一次
// 运行结果摘要。单账号 POC：一次仅维护一个京东登录会话、一个采集任务。
// =====================================================================

// 平台登录态：{ token, user, loginAt }，user 含 primaryShopId
export const platform = {
  token: null,
  user: null,
  loginAt: null,
};

// admin 登录态：{ token, user, loginAt }，用于经 admin 受信任接口把采集数据归属到目标用户
export const admin = {
  token: null,
  user: null,
  loginAt: null,
};

// 京东登录状态机：none / waiting_scan / scanned / logged_in / expired / failed
export const jd = {
  state: 'none', // 初始无会话
  account: '', // 当前登录账号标识（profile 目录名）
  qrBase64: '',
  scannedAt: null,
  loginAt: null,
  shopId: '', // 登录后从商家后台右上角悬浮窗「店铺信息」读取的店铺ID（venderId）
  lastError: '',
};

// 采集任务互斥：同一时间仅允许一个流程组执行
export const run = {
  running: false,
  lastRun: null, // { runId, flowCode, flowName, date, pageTotal, pageSuccess, pageFailed, stored, finishedAt, ok }
};

// 浏览器运行模式：headless=true 无头 / false 有头（xvfb 真头，风控兜底）。
// 初始值由 server.js 启动时从模式文件/环境变量注入，可运行时切换并持久化。
export const runtime = {
  headless: true,
};

// 接主注册表状态：provision → register 后持有 serverApiKey，此后每 60s 心跳。
// accounts 为平台绑定账户清单（各含 accountId/merchantId/shopId/loginState/needsLogin）。
export const registry = {
  serverId: '', // 由平台签发，持久化在 .env SERVER_ID
  collectorToken: '', // 平台→本服务代理鉴权 token
  serverApiKey: '', // 注册后平台签发（长期），落盘持久化（state.json）
  configVersion: 1,
  platformBase: '', // 主服务器平台地址（配置包下发）
  accounts: [],
  lastHeartbeatAt: null,
};

// 生成类 AI 下放配置（配置包下发）：{ baseUrl, apiKey, defaultModel }
export const deepseek = {
  baseUrl: '',
  apiKey: '',
  defaultModel: 'deepseek-chat',
};

// 生成类模板缓存（平台唯一权威，按 kind 缓存版本号，reload 时更新）
export const templates = {}; // { [kind]: { kind, version, modelName, systemPrompt, userPrompt, params, maxTokens, inputUnitPrice, outputUnitPrice, updatedAt } }

export function resetJdLogin() {
  jd.state = 'none';
  jd.account = '';
  jd.qrBase64 = '';
  jd.qrTimestamp = 0;
  jd.scannedAt = null;
  jd.loginAt = null;
  jd.shopId = '';
  jd.lastError = '';
}
