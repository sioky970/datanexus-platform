// =====================================================================
// inspect-webview2.mjs · 运行中 Tauri WebView2 内容检查（内置浏览器调试）
// ---------------------------------------------------------------------
// 用途：附加到 Tauri 客户端里运行中的 WebView2（CDP 端点），提取页面内容
// 并落盘，供排查页面结构、适配采集脚本、以及 AI 助手读取分析。
//
// 为什么不用 Playwright 的 connectOverCDP：
//   Tauri 侧的 chromiumoxide 守护引擎已持有该 CDP 连接并绑定了自动化标签，
//   走 Playwright 接入会额外做 target 自动附加等动作，可能干扰既有绑定。
//   这里只用 Node 内置 WebSocket 直连页面 target，收发原生 CDP 命令。
//
// 精简 DOM 复用采集引擎的 DOM_XML_EXTRACT_JS（与本目录 engine/ 同步的同一份），
// 保证「看到的」与「采集链路提取的」一致。
//
// 用法：
//   node scripts/inspect-webview2.mjs targets
//   node scripts/inspect-webview2.mjs dump [name]
//   node scripts/inspect-webview2.mjs eval "<js 表达式>"
//
// 可选参数：
//   --port  <端口>       CDP 端口，默认 9223
//   --match <正则>       选择页面目标，默认匹配 jd.com
//   --out   <目录>       产物目录，默认本目录 .debug
//   --file  <路径>       eval 模式下从文件读取 JS 表达式（便于传长脚本）
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { DOM_XML_EXTRACT_JS } from '../engine/scripts.js';

const here = path.dirname(fileURLToPath(import.meta.url));
const sidecarDir = path.resolve(here, '..');

// ── 参数解析：命令 + 位置参数 + 「--key value」选项 ──
// 注意必须跳过选项的取值，否则 --match localhost 的 localhost 会被当成位置参数，
// 导致 eval 执行的是裸词 localhost（ReferenceError: Uncaught）。
const argv = process.argv.slice(2);
const OPTION_KEYS = new Set(['port', 'match', 'out', 'file']);
const opts = {};
const positional = [];
for (let i = 0; i < argv.length; i++) {
  const a = argv[i];
  if (a.startsWith('--')) {
    const key = a.slice(2);
    const val = argv[i + 1];
    if (OPTION_KEYS.has(key) && val !== undefined) {
      opts[key] = val;
      i += 1;
    } else {
      opts[key] = true;
    }
    continue;
  }
  positional.push(a);
}
const cmd = positional.length > 0 ? positional.shift() : 'dump';

const opt = (name, fallback) => (opts[name] !== undefined ? opts[name] : fallback);

const PORT = opt('port', process.env.CDP_PORT || '9223');
const MATCH = opt('match', 'jd\\.com');
const OUT = path.resolve(opt('out', path.join(sidecarDir, '.debug')));
const NAME = positional[0] || 'page';

// ── CDP 客户端 ──
async function listTargets() {
  let res;
  try {
    res = await fetch(`http://127.0.0.1:${PORT}/json/list`);
  } catch (e) {
    throw new Error(
      `无法连接 CDP 端点 http://127.0.0.1:${PORT}（${e.message}）。` +
        `请确认 Tauri 客户端正在运行（npm run tauri:dev），或改用 --port 指定端口。`,
    );
  }
  return res.json();
}

function pickTarget(targets) {
  const pages = targets.filter((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  if (pages.length === 0) throw new Error('没有可用的页面 target');
  const re = new RegExp(MATCH, 'i');
  return pages.find((t) => re.test(t.url)) || pages[0];
}

function connect(wsUrl) {
  const ws = new WebSocket(wsUrl);
  let seq = 0;
  const pending = new Map();

  ws.addEventListener('message', (ev) => {
    let msg;
    try {
      msg = JSON.parse(typeof ev.data === 'string' ? ev.data : ev.data.toString());
    } catch {
      return;
    }
    if (!msg.id || !pending.has(msg.id)) return;
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    if (msg.error) reject(new Error(JSON.stringify(msg.error)));
    else resolve(msg.result);
  });

  const ready = new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve, { once: true });
    ws.addEventListener('error', () => reject(new Error(`WebSocket 连接失败: ${wsUrl}`)), {
      once: true,
    });
  });

  const send = (method, params = {}) => {
    const id = ++seq;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params }));
      setTimeout(() => {
        if (pending.has(id)) {
          pending.delete(id);
          reject(new Error(`CDP ${method} 超时`));
        }
      }, 30000);
    });
  };

  return { ws, ready, send };
}

/** 在目标页面执行表达式并返回 JSON 结果 */
async function evaluate(send, expression) {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) {
    const detail =
      (r.exceptionDetails.exception && r.exceptionDetails.exception.description) ||
      r.exceptionDetails.text ||
      '未知异常';
    throw new Error(`页面执行异常: ${detail}`);
  }
  return r.result.value;
}

function writeArtifact(suffix, ext, data, encoding) {
  fs.mkdirSync(OUT, { recursive: true });
  const file = path.join(OUT, `webview2-${NAME}-${suffix}.${ext}`);
  fs.writeFileSync(file, data, encoding);
  return { path: file, bytes: fs.statSync(file).size };
}

// ── 主流程 ──
const targets = await listTargets();

if (cmd === 'targets') {
  targets.forEach((t, i) => {
    if (t.type !== 'page') return;
    console.log(`[${i}] ${t.title || '(无标题)'}`);
    console.log(`     ${t.url}`);
  });
  process.exit(0);
}

const target = pickTarget(targets);
console.log(`[inspect] 目标: ${target.url}`);
const { ws, ready, send } = connect(target.webSocketDebuggerUrl);
await ready;

if (cmd === 'eval') {
  const exprFile = opt('file', null);
  const expr = exprFile ? fs.readFileSync(exprFile, 'utf8') : positional[0];
  if (!expr) {
    console.error('[inspect] 用法: inspect-webview2.mjs eval "<js 表达式>"  或  eval --file <路径>');
    process.exit(1);
  }
  const value = await evaluate(send, expr);
  console.log(typeof value === 'string' ? value : JSON.stringify(value, null, 2));
  ws.close();
  process.exit(0);
}

if (cmd !== 'dump') {
  console.error(`[inspect] 未知命令: ${cmd}（可用 targets / dump / eval）`);
  process.exit(1);
}

// dump：元信息 + 可见文本 + 精简 DOM + 结构线索 + 截图
const meta = JSON.parse(
  await evaluate(
    send,
    `JSON.stringify({
      url: location.href,
      title: document.title,
      ready: document.readyState,
      htmlChars: document.documentElement.outerHTML.length,
      text: document.body ? document.body.innerText : ""
    })`,
  ),
);
console.log(
  JSON.stringify(
    {
      url: meta.url,
      title: meta.title,
      ready: meta.ready,
      htmlChars: meta.htmlChars,
      textChars: (meta.text || '').length,
    },
    null,
    2,
  ),
);
console.log(`[inspect] ${JSON.stringify(writeArtifact('text', 'txt', meta.text || '', 'utf8'))}`);

const dom = String((await evaluate(send, DOM_XML_EXTRACT_JS)) || '');
console.log(`[inspect] 精简 DOM 字符数: ${dom.length}`);
console.log(`[inspect] ${JSON.stringify(writeArtifact('dom', 'txt', dom, 'utf8'))}`);

const structure = await evaluate(
  send,
  `JSON.stringify({
    inputs: [...document.querySelectorAll('input')].map(i => ({type: i.type, name: i.name, id: i.id, placeholder: i.placeholder})).slice(0, 30),
    buttons: [...document.querySelectorAll('button,a')].map(b => (b.innerText||'').trim()).filter(Boolean).slice(0, 60),
    iframes: [...document.querySelectorAll('iframe')].map(f => f.src),
    injected: ['__dn_banner__','__dn_dev_bar__','__dn_dev_chip__'].filter(id => document.getElementById(id)),
    textNodes: (() => {
      const hits = [];
      const walk = (el) => {
        for (const n of el.childNodes) {
          if (n.nodeType === 3) {
            const t = (n.textContent||'').trim();
            if (t && t.length <= 12) hits.push({ t, parent: n.parentElement ? n.parentElement.tagName + '.' + (n.parentElement.className||'') : '' });
          } else if (n.nodeType === 1) walk(n);
        }
      };
      walk(document.body);
      return hits.slice(0, 80);
    })()
  }, null, 1)`,
);
console.log(`[inspect] ${JSON.stringify(writeArtifact('structure', 'json', structure, 'utf8'))}`);

const shot = await send('Page.captureScreenshot', { format: 'jpeg', quality: 70 });
console.log(
  `[inspect] ${JSON.stringify(writeArtifact('shot', 'jpg', Buffer.from(shot.data, 'base64')))}`,
);

ws.close();
process.exit(0);

