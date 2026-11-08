// =====================================================================
// sessions.js 按账号浏览器会话注册表
// ---------------------------------------------------------------------
// 将原先 jdlogin.js 的模块级单例（ctx/loginTab/debugPage/jd 状态机）
// 收敛为「账号 → 会话」映射，支撑多商家并行采集。每个账号拥有独立
// Playwright persistent context 与独立登录状态机。profile 目录天然按
// 账号隔离（profile.js），此注册表在进程内维持其活跃会话。
// =====================================================================

const SESSIONS = new Map(); // account(String) -> JdSession

// 采集并发上限（同账号一次仅一任务；跨账号最多并行数）
export const MAX_PARALLEL = Math.max(1, Number(process.env.COLLECT_PARALLEL || 3));

export class JdSession {
  constructor(account) {
    this.account = String(account);
    // 浏览器会话
    this.ctx = null; // Playwright persistent context
    this.loginTab = null; // 登录页 tab
    this.debugPage = null; // 调试 tab
    this.ctxLaunching = null; // 并发拉起 context 的防抖
    this.qrMonitorTimer = null; // 二维码监控定时器
    this.keepAliveTimer = null; // 登录态保活定时器
    this.loginBusy = false; // 扫码登录发起锁（防止并发重复冷启动）
    // 会话级串行锁：同一账号的 context 操作（冷启动/取码刷新/身份提取/休眠/登出）
    // 必须串行，并发会导致 context 被关闭、页面被顶掉等竞态（见 runExclusive）
    this.sessionQueue = null; // Promise 链尾（null = 空闲）
    this.busyLabel = ''; // 当前排队/执行中的操作名（诊断与日志用）
    this.ctxCloseFailed = false; // 上次 ctx.close() 是否失败（失败则下次启动前清理残留浏览器进程）
    // 二维码刷新退避（避免取码失败后每 4s 重复拉码的死循环）
    this.qrRefreshFailCount = 0;
    this.qrRefreshBackoffUntil = 0;
    // 登录状态机（原 state.js jd.*）
    this.state = 'none';
    this.qrBase64 = '';
    this.qrTimestamp = 0;
    this.scannedAt = null;
    this.loginAt = null;
    this.shopId = '';
    this.merchantId = ''; // 商家ID（venderId 体系，finishLogin 从京麦店铺信息页提取）
    this.shopName = ''; // 店铺名称（京麦店铺信息页提取，前置校验通过后同步平台）
    this.companyName = ''; // 公司主体名称（同上）
    // 类目枚举（商智行业大盘/行业榜单页下拉遍历）：{ state, startedAt, finishedAt, permission, level1, level2, level3, tree, diag, error, source }
    // 供「扫码登录后绑定数据源」流程取店铺可选行业 / 细分行业（三级类目）
    this.enrich = null;
    this.lastError = '';
    // 店铺身份提取失败原因（fetchShopIdentity 未取到任何字段时写入；供前端显式提示，
    // 不再静默留空——见 memory：店铺名称/商家ID 缺失问题）
    this.identityError = '';
    // 采集元信息
    this.lastRun = null; // 本账号最近一次采集结果摘要
    this.lastCollectDate = ''; // YYYY-MM-DD，用于「本日是否已采集」
    this.lastCollectAt = ''; // 最近一次采集完成时刻 YYYY-MM-DD HH:mm:ss（东八区，前端展示用）
    // 空闲休眠（浏览器进程保持治理）
    this.lastActivityAt = Date.now(); // 最近一次会话活动（采集/登录/调试/保活），空闲休眠计时基准
    this.hibernatedAt = null; // 浏览器进程休眠时间 ISO 串（null=活跃或未启动）；profile 登录态不受影响
  }
}

export function ensureSession(account) {
  const key = String(account);
  if (!SESSIONS.has(key)) {
    SESSIONS.set(key, new JdSession(key));
  }
  return SESSIONS.get(key);
}

export function getSession(account) {
  return SESSIONS.get(String(account)) || null;
}

export function removeSession(account) {
  SESSIONS.delete(String(account));
}

export function allSessions() {
  return Array.from(SESSIONS.values());
}

// 重置单个会话到初始态（保留 account），返回同一实例
export function resetSession(account) {
  const s = ensureSession(account);
  const keep = {
    account: s.account,
    lastRun: s.lastRun,
    lastCollectDate: s.lastCollectDate,
    lastCollectAt: s.lastCollectAt,
  };
  // 复用实例，仅重置登录态与会话引用
  s.ctx = null;
  s.loginTab = null;
  s.debugPage = null;
  s.ctxLaunching = null;
  s.qrMonitorTimer = null;
  s.keepAliveTimer = null;
  s.loginBusy = false;
  // 注意：sessionQueue/busyLabel 属于会话串行锁，可能正被本次调用的持有者使用，
  // 不在 resetSession 中重置（否则会破坏串行化）。
  s.qrRefreshFailCount = 0;
  s.qrRefreshBackoffUntil = 0;
  s.state = 'none';
  s.qrBase64 = '';
  s.qrTimestamp = 0;
  s.scannedAt = null;
  s.loginAt = null;
  s.shopId = '';
  s.merchantId = '';
  s.shopName = '';
  s.companyName = '';
  s.enrich = null;
  s.lastError = '';
  s.identityError = '';
  s.lastRun = keep.lastRun;
  s.lastCollectDate = keep.lastCollectDate;
  s.lastCollectAt = keep.lastCollectAt;
  // 重置即活动（重新扫码登录是显式用户动作），休眠标记一并清除
  s.lastActivityAt = Date.now();
  s.hibernatedAt = null;
  return s;
}

// 触碰会话活动时间戳（采集/登录/调试/保活等任何真实浏览器活动时调用），
// 同时清除休眠标记（唤醒路径：ensureLiveContext 重建 context 后即视为活跃）。
export function touchSession(account) {
  const s = getSession(String(account));
  if (s) {
    s.lastActivityAt = Date.now();
    s.hibernatedAt = null;
  }
}