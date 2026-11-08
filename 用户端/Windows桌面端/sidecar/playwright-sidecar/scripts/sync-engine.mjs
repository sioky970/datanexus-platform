// =====================================================================
// sync-engine.mjs · 客户端 sidecar 侧的采集引擎同步入口
// ---------------------------------------------------------------------
// 真源：仓库根 `采集引擎/src`
// 本目录内的 `engine/` 为同步生成的副本（⚠️ 勿手改），由真源的
// `采集引擎/scripts/sync-engine.mjs` 统一分发。
//
// 用法：
//   npm run sync             # 同步
//   npm run sync -- --check  # 仅校验一致性
// =====================================================================

import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));

// scripts → playwright-sidecar → sidecar → Windows桌面端 → 用户端 → 仓库根
const repoRoot = path.resolve(here, '..', '..', '..', '..', '..');
const syncScript = path.join(repoRoot, '采集引擎', 'scripts', 'sync-engine.mjs');

const result = spawnSync(process.execPath, [syncScript, ...process.argv.slice(2)], {
  stdio: 'inherit',
});

process.exit(result.status ?? 1);
