// =====================================================================
// util.js 通用工具
// ---------------------------------------------------------------------
// 昨日 CST、延时、日志（内存环 + 控制台）与瞬时错误判定。
// =====================================================================

// 东八区昨日日期 YYYY-MM-DD
export function yesterdayCst() {
  const now = new Date(Date.now() + 8 * 3600 * 1000);
  // 东八区日期字符串
  const y = new Date(now.getTime() - 86400000);
  return y.toISOString().slice(0, 10);
}

// 东八区今日日期 YYYY-MM-DD（京麦首页实时快照等当日数据入库用）
export function todayCst() {
  const now = new Date(Date.now() + 8 * 3600 * 1000);
  return now.toISOString().slice(0, 10);
}

// 东八区当前日期时间 YYYY-MM-DD HH:mm:ss（最近采集完成时刻等前端展示用）
export function cstDateTime() {
  return new Date(Date.now() + 8 * 3600 * 1000).toISOString().slice(0, 19).replace('T', ' ');
}

export function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// 判断是否为可重试的瞬时传输/解码错误（移植 collect_flow.rs is_transient_http_error）
export function isTransientHttpError(e) {
  const low = String(e || '').toLowerCase();
  return [
    'timed out',
    'timeout',
    'decoding response',
    '解析响应失败',
    'error sending request',
    'connection',
    'reset',
    'eof',
    'econnreset',
    'broken pipe',
    'network error',
    'fetch failed',
    'undici',
  ].some((k) => low.includes(k));
}

// 判定错误是否含「token 校验失败/登录过期」语义（触发重登重试）
export function isTokenError(e) {
  const s = String(e || '');
  return s.includes('token') || s.includes('登录') || s.includes('过期') || s.includes('会话');
}

// 日志环：内存保留最近 max 条，供管理后台 /logs 轮询
const logRing = [];
const RING_MAX = 500;

// 日志时间统一用本机时区（2026-11-08）：此前用 toISOString() 输出 UTC，
// 与 sidecar 自身的本地时间日志混排会出现 8 小时跳变，排查时极易误判。
function localTs(d = new Date()) {
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

export function log(level, message) {
  const entry = {
    ts: localTs(),
    level,
    message: String(message),
  };
  logRing.push(entry);
  if (logRing.length > RING_MAX) logRing.splice(0, logRing.length - RING_MAX);
  const tag = level === 'error' ? 'ERROR' : level === 'warn' ? 'WARN ' : level === 'success' ? ' OK  ' : 'INFO ';
  // eslint-disable-next-line no-console
  console.log(`[${entry.ts}] ${tag} ${entry.message}`);
  return entry;
}

export const logInfo = (m) => log('info', m);
export const logWarn = (m) => log('warn', m);
export const logError = (m) => log('error', m);
export const logSuccess = (m) => log('success', m);

export function tailLogs(n) {
  return logRing.slice(-Math.max(1, Math.min(n || 200, RING_MAX)));
}

// 清空日志环：采集成功后及时清理（2026-09-16），成功日志无排查价值；
// 失败日志保留供排查，由调用方在清理后补写一条确认条目。
export function clearLogs() {
  logRing.length = 0;
}
