// =====================================================================
// main.js · 客户端采集 sidecar 入口
// ---------------------------------------------------------------------
// 由 Tauri 主程序以子进程方式拉起，注入 SIDECAR_PORT / SIDECAR_TOKEN /
// PROFILES_DIR 等环境变量；启动完成后向 stdout 输出握手行：
//   SIDECAR_READY {"port":<实际端口>,"version":"<版本>","pid":<pid>}
// 主程序据此获知实际监听端口（SIDECAR_PORT 为 0 时由系统分配）。
// =====================================================================

import { cfg, APP_VERSION } from './config.js';
import { createServer } from './server.js';
import { logError, logInfo } from './log.js';
// 引擎的浏览器运行模式来自 state.js 的 runtime（服务器侧可经 /mode 运行时切换）；
// 客户端固定真窗口——在拉起任何浏览器之前先置位，保证扫码登录窗口可见。
import { runtime } from '../engine/state.js';

runtime.headless = cfg.headless;

if (!cfg.token) {
  logError('缺少 SIDECAR_TOKEN：sidecar 必须由 Tauri 主程序拉起并注入本地鉴权 token');
  process.exit(1);
}

const server = createServer({ onShutdown: shutdown });

server.listen(cfg.sidecarPort, '127.0.0.1', () => {
  const { port } = server.address();
  logInfo(`采集 sidecar 已启动 v${APP_VERSION}，监听 127.0.0.1:${port}（${cfg.headless ? '无头' : '真窗口'}模式）`);
  logInfo(`京东登录态目录: ${cfg.profilesDir}`);
  if (cfg.dev) {
    logInfo(`开发模式已开启：内置浏览器调试接口 /browser/* 可用，产物目录 ${cfg.debugDir}`);
  }
  process.stdout.write(
    `SIDECAR_READY ${JSON.stringify({ port, version: APP_VERSION, pid: process.pid })}\n`,
  );
});

server.on('error', (e) => {
  logError(`sidecar 启动失败: ${e.message}`);
  process.exit(1);
});

let closing = false;

function shutdown() {
  if (closing) return;
  closing = true;
  logInfo('sidecar 正在关闭…');
  server.close(() => process.exit(0));
  // 兜底：3s 内未完成关闭则强制退出
  setTimeout(() => process.exit(0), 3000).unref();
}

process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);
