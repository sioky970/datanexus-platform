// =====================================================================
// drive.mjs · 内置浏览器命令行驱动（调试用）
// ---------------------------------------------------------------------
// 包装 sidecar 的 /browser/* 调试接口，把截图 / DOM / 文本落盘到
// .debug/，方便人工与 AI 助手直接读取文件（无需解析 base64）。
//
// 前置：先起开发模式 sidecar —— `npm run dev`（固定 :19222）
//
// 用法：
//   node scripts/drive.mjs status
//   node scripts/drive.mjs login                发起真窗口扫码登录
//   node scripts/drive.mjs wait                 轮询登录状态直到成功/超时
//   node scripts/drive.mjs goto <url>           打开页面
//   node scripts/drive.mjs shot  [name]         截当前调试页
//   node scripts/drive.mjs dom   [name]         精简 DOM → .debug/dom-<name>.txt
//   node scripts/drive.mjs text  [name]         可见文本 → .debug/text-<name>.txt
//   node scripts/drive.mjs tabs                 标签页列表
//   node scripts/drive.mjs eval  "<js>"         执行任意 JS（可加 --save [name]）
//   node scripts/drive.mjs eval  --file <path>  从文件读取 JS 表达式（长脚本用）
//   node scripts/drive.mjs click <x> <y>
//   node scripts/drive.mjs control <back|forward|reload>
//   node scripts/drive.mjs logs  [tail]
//   node scripts/drive.mjs close
//
// 端口/token 可用环境变量覆盖：DEV_PORT / DEV_TOKEN（或 SIDECAR_PORT / SIDECAR_TOKEN）
// =====================================================================

import fs from 'node:fs';
const BASE = `http://127.0.0.1:${process.env.DEV_PORT || process.env.SIDECAR_PORT || 19222}`;
const TOKEN = process.env.DEV_TOKEN || process.env.SIDECAR_TOKEN || 'dev-local-token';

async function api(method, path, body) {
  let res;
  try {
    res = await fetch(BASE + path, {
      method,
      headers: {
        'x-sidecar-token': TOKEN,
        ...(body ? { 'content-type': 'application/json' } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
  } catch (e) {
    console.error(`[drive] 无法连接 sidecar（${BASE}）：${e.message}`);
    console.error('[drive] 请先在另一个终端执行：npm run dev');
    process.exit(1);
  }
  const text = await res.text();
  let json;
  try {
    json = JSON.parse(text);
  } catch {
    json = { raw: text };
  }
  if (!res.ok || json.ok === false) {
    console.error(`[drive] ${method} ${path} 失败（HTTP ${res.status}）：${json.error || text}`);
    process.exit(1);
  }
  return json.data !== undefined ? json.data : json;
}

function printSaved(saved) {
  if (saved) console.log(`[drive] 已落盘: ${saved.path}（${saved.bytes} 字节）`);
}

/** 产物文件名按命令类型加前缀命名空间，避免 text/dom 同名互相覆盖 */
function artifactName(prefix, raw) {
  const safe = String(raw || '')
    .trim()
    .replace(/[^A-Za-z0-9._-]/g, '_');
  return safe ? `${prefix}-${safe}` : `${prefix}-${Date.now()}`;
}

const [cmd = 'status', ...args] = process.argv.slice(2);

switch (cmd) {
  case 'status': {
    const d = await api('GET', '/browser/status');
    console.log(JSON.stringify(d, null, 2));
    break;
  }

  case 'login': {
    const d = await api('POST', '/browser/login');
    console.log(`[drive] 已发起扫码登录：state=${d.state}`);
    console.log('[drive] 京东登录窗口已弹出，请在窗口中扫码；扫描完成后执行 drive.mjs wait 查看结果');
    break;
  }

  case 'wait': {
    const deadline = Date.now() + 180000;
    let last = '';
    while (Date.now() < deadline) {
      const d = await api('GET', '/browser/login-status');
      const state = d.state || d.loginState || '';
      if (state !== last) {
        console.log(`[drive] 登录状态: ${state}`);
        last = state;
      }
      if (state === 'logged_in') {
        console.log(`[drive] 登录成功：shopId=${d.shopId || ''} shopName=${d.shopName || ''}`);
        process.exit(0);
      }
      if (state === 'failed' || state === 'expired') {
        console.error(`[drive] 登录失败/过期：${d.lastError || state}`);
        process.exit(1);
      }
      await new Promise((r) => setTimeout(r, 2000));
    }
    console.error('[drive] 等待登录超时（180s）');
    process.exit(1);
  }

  case 'goto': {
    const url = args[0];
    if (!url) {
      console.error('[drive] 用法: drive.mjs goto <url>');
      process.exit(1);
    }
    const name = artifactName('goto', args[1]);
    const d = await api('POST', `/browser/goto?save=1&name=${encodeURIComponent(name)}`, { url });
    console.log(`[drive] 已打开: ${d.url}`);
    console.log(`[drive] 标题: ${d.title || '(空)'}`);
    printSaved(d.saved);
    break;
  }

  case 'shot': {
    const name = artifactName('shot', args[0]);
    const d = await api('GET', `/browser/shot?save=1&name=${encodeURIComponent(name)}`);
    if (!d.active) console.log('[drive] 当前无调试页（先执行 goto）');
    printSaved(d.saved);
    break;
  }

  case 'dom': {
    const name = artifactName('dom', args[0]);
    const d = await api('GET', `/browser/dom?save=1&name=${encodeURIComponent(name)}`);
    console.log(`[drive] 页面: ${d.url}`);
    console.log(`[drive] 精简 DOM 字符数: ${d.chars}`);
    printSaved(d.saved);
    break;
  }

  case 'text': {
    const name = artifactName('text', args[0]);
    const d = await api('GET', `/browser/text?save=1&name=${encodeURIComponent(name)}`);
    console.log(`[drive] 页面: ${d.url}`);
    printSaved(d.saved);
    break;
  }

  case 'tabs': {
    const d = await api('GET', '/browser/tabs');
    console.log(`[drive] 共 ${d.count} 个标签页`);
    d.tabs.forEach((t, i) => console.log(`  [${i}] ${t.url}`));
    break;
  }

  case 'eval': {
    const fileIdx = args.indexOf('--file');
    const script =
      fileIdx >= 0
        ? args[fileIdx + 1]
          ? fs.readFileSync(args[fileIdx + 1], 'utf8')
          : null
        : args[0] && !args[0].startsWith('--')
          ? args[0]
          : null;
    if (!script) {
      console.error('[drive] 用法: drive.mjs eval "<js 表达式>"  或  eval --file <路径>  [--save [name]]');
      process.exit(1);
    }
    const saveIdx = args.indexOf('--save');
    const saveName = saveIdx >= 0 ? artifactName('eval', args[saveIdx + 1]) : null;
    const path = saveName
      ? `/browser/eval?save=1&name=${encodeURIComponent(saveName)}`
      : '/browser/eval';
    const d = await api('POST', path, { script });
    console.log(JSON.stringify(d.result, null, 2));
    printSaved(d.saved);
    break;
  }

  case 'click': {
    const x = Number(args[0]);
    const y = Number(args[1]);
    if (!Number.isFinite(x) || !Number.isFinite(y)) {
      console.error('[drive] 用法: drive.mjs click <x> <y>');
      process.exit(1);
    }
    const d = await api('POST', `/browser/click?save=1&name=${encodeURIComponent(artifactName('click', null))}`, { x, y });
    console.log(`[drive] 点击后: ${d.url}`);
    printSaved(d.saved);
    break;
  }

  case 'control': {
    const action = args[0];
    if (!['back', 'forward', 'reload'].includes(action)) {
      console.error('[drive] 用法: drive.mjs control <back|forward|reload>');
      process.exit(1);
    }
    const d = await api('POST', `/browser/control?save=1&name=${encodeURIComponent(artifactName(action, null))}`, { action });
    console.log(`[drive] ${action} 后: ${d.url}`);
    printSaved(d.saved);
    break;
  }

  case 'logs': {
    const tail = Number(args[0] || 100);
    const res = await fetch(`${BASE}/logs?tail=${tail}`, { headers: { 'x-sidecar-token': TOKEN } });
    const json = await res.json();
    (json.data || []).forEach((line) => console.log(line));
    break;
  }

  case 'close': {
    await api('POST', '/browser/close');
    console.log('[drive] 已关闭浏览器会话');
    break;
  }

  default:
    console.error(`[drive] 未知命令: ${cmd}`);
    console.error('[drive] 可用: status login wait goto shot dom text tabs eval click control logs close');
    process.exit(1);
}



