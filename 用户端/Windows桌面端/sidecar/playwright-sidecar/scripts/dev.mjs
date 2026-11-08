// =====================================================================
// dev.mjs · sidecar 开发启动器
// ---------------------------------------------------------------------
// 目标：改采集逻辑时**完全不需要编译 Rust**。
//   1) 先同步采集引擎真源（采集引擎/src → 本目录 engine/）
//   2) 以 `node --watch` 启动 sidecar：改 sidecar/ 或 engine/ 下任何
//      JS 文件自动重启（秒级）
//   3) 监听采集引擎真源变更，改动后自动重新同步并触发 restart
//
// 固定开发端口与 token，便于用浏览器 / curl / drive.mjs 直接访问：
//   端口  19222（可用 DEV_PORT 覆盖）
//   token dev-local-token（可用 DEV_TOKEN 覆盖）
//   SIDECAR_DEV=1 → 注册 /browser/* 内置浏览器调试接口（生产不注册）
//
// 用法：npm run dev
// =====================================================================

import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const sidecarDir = path.resolve(here, '..');
const engineSrc = path.resolve(sidecarDir, '..', '..', '..', '..', '采集引擎', 'src');

const DEV_PORT = String(process.env.DEV_PORT || 19222);
const DEV_TOKEN = process.env.DEV_TOKEN || 'dev-local-token';
const DEBUG_DIR = process.env.SIDECAR_DEBUG_DIR || path.join(sidecarDir, '.debug');

function runSync(reason) {
  console.log(`[dev] 同步采集引擎真源（${reason}）…`);
  const r = spawnSync(process.execPath, [path.join(here, 'sync-engine.mjs')], { stdio: 'inherit' });
  if (r.status !== 0) {
    console.error('[dev] 采集引擎同步失败');
    return false;
  }
  return true;
}

if (!runSync('启动前')) process.exit(1);

const env = {
  ...process.env,
  SIDECAR_DEV: '1',
  SIDECAR_PORT: DEV_PORT,
  SIDECAR_TOKEN: DEV_TOKEN,
  SIDECAR_DEBUG_DIR: DEBUG_DIR,
  PROFILES_DIR: process.env.PROFILES_DIR || path.join(DEBUG_DIR, 'profiles'),
};

console.log('');
console.log(`[dev] sidecar 开发模式已配置`);
console.log(`[dev]   地址      http://127.0.0.1:${DEV_PORT}`);
console.log(`[dev]   token     ${DEV_TOKEN}（请求头 x-sidecar-token）`);
console.log(`[dev]   调试接口  /browser/*  例：http://127.0.0.1:${DEV_PORT}/browser/status`);
console.log(`[dev]   产物目录  ${DEBUG_DIR}`);
console.log(`[dev]   登录态    ${env.PROFILES_DIR}`);
console.log(`[dev] 改 sidecar/ 或 采集引擎/ 下代码会自动重启；Rust 无需编译`);
console.log('');

// 真源变更 → 自动重新同步（随之触发 --watch 重启）
let syncTimer = null;
try {
  fs.watch(engineSrc, { recursive: true }, () => {
    if (syncTimer) clearTimeout(syncTimer);
    syncTimer = setTimeout(() => runSync('真源变更'), 300);
  });
} catch (e) {
  console.warn(`[dev] 无法监听采集引擎真源（${e.message}），改动后请手动执行 npm run sync`);
}

const child = spawn(process.execPath, ['--watch', 'src/main.js'], {
  cwd: sidecarDir,
  env,
  stdio: 'inherit',
});

child.on('exit', (code) => {
  process.exit(code ?? 0);
});

for (const sig of ['SIGINT', 'SIGTERM']) {
  process.on(sig, () => child.kill(sig));
}
