// =====================================================================
// sync-engine.mjs · 采集引擎真源同步
// ---------------------------------------------------------------------
// 真源：采集引擎/src/*.js（采集逻辑只允许在此处修改）
// 消费端：把真源覆盖式同步到各消费端 engine/ 目录，副本带「自动生成」头注释
//   用户端/Windows桌面端/sidecar/playwright-sidecar/engine （客户端，真窗口）
//
// 用法：
//   node 采集引擎/scripts/sync-engine.mjs           # 执行同步
//   node 采集引擎/scripts/sync-engine.mjs --check   # 仅校验一致性（不一致退出码 1）
//
// ⚠️ 消费端 engine/ 为生成物，手改会被下次同步覆盖。约定见 AGENTS.md
//    「采集引擎统一约定（2026-09-27）」。
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const engineRoot = path.resolve(here, '..');
const repoRoot = path.resolve(engineRoot, '..');
const srcDir = path.join(engineRoot, 'src');

const CONSUMERS = [
  {
    name: 'Windows客户端 sidecar',
    dir: path.join(repoRoot, '用户端', 'Windows桌面端', 'sidecar', 'playwright-sidecar', 'engine'),
  },
];

const banner = (file) =>
  '// ⚠️ 自动生成，请勿手改。\n' +
  `// 真源：采集引擎/src/${file}\n` +
  '// 修改请改真源后执行：node 采集引擎/scripts/sync-engine.mjs\n';

const checkMode = process.argv.includes('--check');

if (!fs.existsSync(srcDir)) {
  console.error(`[sync-engine] 真源目录不存在：${srcDir}`);
  process.exit(1);
}

const files = fs
  .readdirSync(srcDir)
  .filter((f) => f.endsWith('.js'))
  .sort();

if (files.length === 0) {
  console.error(`[sync-engine] 真源目录为空：${srcDir}`);
  process.exit(1);
}

const sources = new Map(
  files.map((f) => [f, banner(f) + fs.readFileSync(path.join(srcDir, f), 'utf8')]),
);

let driftCount = 0;

for (const consumer of CONSUMERS) {
  if (checkMode) {
    const present = fs.existsSync(consumer.dir) ? fs.readdirSync(consumer.dir) : [];
    for (const [file, content] of sources) {
      const target = path.join(consumer.dir, file);
      const actual = fs.existsSync(target) ? fs.readFileSync(target, 'utf8') : null;
      if (actual !== content) {
        console.error(`[sync-engine] 不一致：${consumer.name} → ${file}`);
        driftCount += 1;
      }
    }
    for (const extra of present) {
      if (extra.endsWith('.js') && !sources.has(extra)) {
        console.error(`[sync-engine] 多余旧文件：${consumer.name} → ${extra}`);
        driftCount += 1;
      }
    }
    continue;
  }

  fs.mkdirSync(consumer.dir, { recursive: true });

  // 清理已从真源移除的旧文件，避免消费端残留已删除模块
  for (const existing of fs.readdirSync(consumer.dir)) {
    if (existing.endsWith('.js') && !sources.has(existing)) {
      fs.rmSync(path.join(consumer.dir, existing));
      console.log(`[sync-engine] 移除旧文件：${consumer.name} → ${existing}`);
    }
  }

  for (const [file, content] of sources) {
    fs.writeFileSync(path.join(consumer.dir, file), content, 'utf8');
  }

  console.log(
    `[sync-engine] ${consumer.name}：已同步 ${sources.size} 个文件 → ${path.relative(repoRoot, consumer.dir)}`,
  );
}

if (checkMode) {
  if (driftCount === 0) {
    console.log('[sync-engine] 校验通过：所有消费端与真源一致');
  } else {
    console.error(`[sync-engine] 校验失败：共 ${driftCount} 处不一致，请执行 node 采集引擎/scripts/sync-engine.mjs`);
    process.exit(1);
  }
}
