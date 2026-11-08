// =====================================================================
// prepare-package.mjs · Tauri 打包前置：把离线运行依赖装进 src-tauri/resources
// ---------------------------------------------------------------------
// 在 `tauri build`（beforeBuildCommand）时执行，将以下组件拷入安装包：
//   1) Playwright Chromium + winldd（只打包 chromium-* 与 winldd-*，不含 headless_shell/ffmpeg）
//   2) Node 运行时（官方 node.exe 单文件）
//   3) sidecar 程序（src + engine + node_modules）
// 安装后由 sidecar_manager 注入 PLAYWRIGHT_BROWSERS_PATH / DATANEXUS_NODE_BIN，
// 实现「装完即用、离线可采集」，不依赖用户机器上的 ms-playwright / node。
//
// 幂等：每次执行先清空目标目录再复制（打包机专用，dev 不受影响）。
// =====================================================================
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

const ROOT = path.resolve(import.meta.dirname, '..'); // 用户端/Windows桌面端
const RES = path.join(ROOT, 'src-tauri', 'resources');

function spawnSyncSafe(cmd, args) {
  const r = spawnSync(cmd, args, { stdio: 'inherit', shell: true });
  return { ok: r.status === 0 };
}

function log(msg) {
  console.log(`[prepare-package] ${msg}`);
}

function fail(msg) {
  console.error(`[prepare-package] 失败：${msg}`);
  process.exit(1);
}

function rmrf(dir) {
  fs.rmSync(dir, { recursive: true, force: true });
}

function copyDir(src, dest) {
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  fs.cpSync(src, dest, { recursive: true });
  const mb = (n) => `${(n / 1024 / 1024).toFixed(1)}MB`;
  let size = 0;
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else size += fs.statSync(p).size;
    }
  };
  walk(dest);
  log(`复制完成 ${src} → ${dest}（${mb(size)}）`);
}

// ── 1) Playwright Chromium ──────────────────────────────────────────
function findChromium() {
  const base = path.join(process.env.LOCALAPPDATA || '', 'ms-playwright');
  if (!fs.existsSync(base)) return null;
  for (const name of fs.readdirSync(base).sort().reverse()) {
    if (!name.startsWith('chromium-') || name.includes('headless')) continue;
    const dir = path.join(base, name);
    const win = path.join(dir, 'chrome-win', 'chrome.exe');
    const other = path.join(dir, 'chrome', 'chrome.exe');
    if (fs.existsSync(win) || fs.existsSync(other)) return { dir, name, win: fs.existsSync(win) ? win : other };
  }
  return null;
}

// Playwright 1.5x 在 Windows 启动浏览器前会校验依赖，需要同目录下的 winldd-<rev>；
// 打包时必须一并复制，否则注入 PLAYWRIGHT_BROWSERS_PATH 后启动会报 PrintDeps.exe 缺失。
function findWinldd() {
  const base = path.join(process.env.LOCALAPPDATA || '', 'ms-playwright');
  if (!fs.existsSync(base)) return null;
  for (const name of fs.readdirSync(base).sort().reverse()) {
    if (!name.startsWith('winldd-')) continue;
    return { dir: path.join(base, name), name };
  }
  return null;
}

// ── 2) Node 运行时 ──────────────────────────────────────────────────
function findNodeExe() {
  const candidates = [
    path.join(process.env.ProgramFiles || '', 'nodejs', 'node.exe'),
    path.join(process.env['ProgramFiles(x86)'] || '', 'nodejs', 'node.exe'),
  ];
  for (const c of candidates) if (fs.existsSync(c)) return c;
  const which = process.env.PATH.split(path.delimiter)
    .map((d) => path.join(d, 'node.exe'))
    .find((p) => fs.existsSync(p));
  return which || null;
}

// ── 主流程 ──────────────────────────────────────────────────────────
const chromium = findChromium();
if (!chromium) {
  // 本机没有 chromium-*：尝试按 Playwright 约定安装（离线失败时给出明确指引）
  log('本机未找到 Playwright Chromium，尝试自动安装…');
  const r = spawnSyncSafe('npx', ['playwright', 'install', 'chromium']);
  if (!r.ok) fail('自动安装 Chromium 失败，请先在 sidecar 目录执行 npm run install:browser');
  const again = findChromium();
  if (!again) fail('安装后仍未找到 Chromium 目录');
  Object.assign(chromium, again);
}
log(`Chromium：${chromium.dir}（${chromium.name}）`);

let winldd = findWinldd();
if (!winldd) {
  log('本机未找到 Playwright winldd，尝试自动安装…');
  const r = spawnSyncSafe('npx', ['playwright', 'install', 'winldd']);
  if (!r.ok) log('winldd 自动安装失败（打包后启动浏览器可能报 PrintDeps.exe 缺失）');
  winldd = findWinldd();
}
if (winldd) log(`winldd：${winldd.dir}（${winldd.name}）`);
else log('警告：缺少 winldd，安装包内 Playwright 启动可能失败，请执行 npx playwright install winldd');

const nodeExe = findNodeExe();
if (!nodeExe) fail('未找到 node.exe，请先安装 Node.js 或把 node.exe 放到 PATH');
log(`Node 运行时：${nodeExe}`);

const sidecarDir = path.join(ROOT, 'sidecar', 'playwright-sidecar');
if (!fs.existsSync(path.join(sidecarDir, 'src', 'main.js'))) {
  fail(`sidecar 目录缺失：${sidecarDir}`);
}

// 复制（幂等：先清后拷）；目标目录重建后保留 .gitkeep 占位，避免工作区变脏
function resetDir(dir) {
  rmrf(dir);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, '.gitkeep'), '# 占位：由 prepare-package.mjs 在 tauri build 前填充真实内容\n');
}
resetDir(path.join(RES, 'browser'));
resetDir(path.join(RES, 'node'));
resetDir(path.join(RES, 'playwright-sidecar'));
copyDir(chromium.dir, path.join(RES, 'browser', chromium.name));
if (winldd) copyDir(winldd.dir, path.join(RES, 'browser', winldd.name));
fs.copyFileSync(nodeExe, path.join(RES, 'node', 'node.exe'));
log(`复制完成 ${nodeExe} → resources/node/node.exe`);
copyDir(sidecarDir, path.join(RES, 'playwright-sidecar'));

log('全部就绪，可以开始 tauri build');
