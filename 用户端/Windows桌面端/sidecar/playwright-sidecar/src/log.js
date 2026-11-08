// =====================================================================
// log.js · sidecar 日志（内存环 + stdout）
// ---------------------------------------------------------------------
// 日志同时写入内存环（供 Tauri 主程序经 /logs 拉取）与 stdout
// （由 Rust 侧捕获落盘），保持与服务器采集服务一致的输出风格。
// =====================================================================

const MAX_LOGS = 500;
const ring = [];

function pad(n, w = 2) {
  return String(n).padStart(w, '0');
}

function stamp() {
  const d = new Date();
  return (
    `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
    `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
  );
}

function push(level, message) {
  const line = `[${stamp()}] ${level.padEnd(6)} ${message}`;
  ring.push(line);
  if (ring.length > MAX_LOGS) {
    ring.splice(0, ring.length - MAX_LOGS);
  }
  // eslint-disable-next-line no-console
  console.log(line);
}

export function logInfo(message) {
  push('INFO', message);
}

export function logWarn(message) {
  push('WARN', message);
}

export function logError(message) {
  push('ERROR', message);
}

export function logSuccess(message) {
  push('SUCCESS', message);
}

/** 取最近 tail 条日志（默认全部，上限 MAX_LOGS） */
export function tailLogs(tail = MAX_LOGS) {
  const n = Number.isFinite(tail) && tail > 0 ? Math.min(tail, ring.length) : ring.length;
  return ring.slice(ring.length - n);
}
