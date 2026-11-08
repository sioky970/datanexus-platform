// =====================================================================
// browser.js · 内置浏览器调试通道（仅在 SIDECAR_DEV=1 时注册）
// ---------------------------------------------------------------------
// 直接复用采集引擎的京东会话与调试能力，与本账号登录会话共用同一个
// persistent context（不会争抢 profile 目录锁）：
//   jdlogin.js  → startLogin / pollLoginStatus / navigateDebug /
//                 screenshotDebug / clickDebug / controlDebug / logout
//   sessions.js → getSession
//   scripts.js  → DOM_XML_EXTRACT_JS（精简 DOM 提取）
//   datepicker.js → selectYesterday（日期过滤：选择「昨日」口径，含商智日期控件策略）
//
// 引擎模块在此**惰性加载**：未安装 Playwright 时 sidecar 仍能正常启动，
// 只在真正调用浏览器接口时报出明确错误。
//
// 调试产物统一落盘到 cfg.debugDir（默认 <sidecar>/.debug），供人工与
// AI 助手直接读取：shot-*.jpg / dom-*.txt / text-*.txt / eval-*.json
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { cfg } from './config.js';
import { logInfo, logWarn } from './log.js';

let engine = null;

/** 惰性加载引擎模块（会间接引入 Playwright） */
async function loadEngine() {
  if (!engine) {
    const [jdlogin, sessions, scripts, datepicker, util] = await Promise.all([
      import('../engine/jdlogin.js'),
      import('../engine/sessions.js'),
      import('../engine/scripts.js'),
      import('../engine/datepicker.js'),
      import('../engine/util.js'),
    ]);
    engine = { jdlogin, sessions, scripts, datepicker, util };
    logInfo('[browser] 采集引擎已加载（含 Playwright）');
  }
  return engine;
}

const account = () => cfg.jdAccount;

/** 文件名清洗：仅保留安全字符，避免路径注入 */
function safeName(raw, fallback) {
  const s = String(raw || '')
    .trim()
    .replace(/[^A-Za-z0-9._-]/g, '_')
    .slice(0, 60);
  return s || fallback;
}

/** 落盘调试产物，返回 { path, bytes } */
function saveArtifact(name, ext, data, encoding) {
  fs.mkdirSync(cfg.debugDir, { recursive: true });
  const file = path.join(cfg.debugDir, `${safeName(name, 'artifact')}.${ext}`);
  fs.writeFileSync(file, data, encoding);
  return { path: file, bytes: fs.statSync(file).size };
}

/** 时间戳后缀，避免同名覆盖 */
function stamp() {
  const d = new Date();
  const p = (n) => String(n).padStart(2, '0');
  return `${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`;
}

/** 取当前调试 tab（引擎的 s.debugPage），不存在则给出可操作的提示 */
async function requireDebugPage() {
  const { jdlogin } = await loadEngine();
  const s = jdlogin.getLoginSession(account());
  const page = s && s.debugPage;
  if (!page || page.isClosed()) {
    throw new Error(
      '尚无调试页面：请先 POST /browser/goto {url} 打开页面；若未登录请先 POST /browser/login',
    );
  }
  return page;
}

/** 截图结果按需落盘，避免大 base64 走 HTTP 响应体（引擎截图输出为 JPEG 字节） */
function resolveShot(png, save, name) {
  if (!png) return { png: null, saved: null };
  if (!save) return { png, saved: null };
  const saved = saveArtifact(name || `shot-${stamp()}`, 'jpg', Buffer.from(png, 'base64'));
  return { png: null, saved };
}

/**
 * 处理 /browser/* 路由。命中返回 true，未命中返回 false。
 * @param {{route:string, url:URL, body:object, req:any, res:any, sendJson:Function}} ctx
 */
export async function handleBrowserRequest({ route, url, body, res, sendJson }) {
  const save = url.searchParams.get('save') === '1' || body.save === true;
  const name = url.searchParams.get('name') || body.name;

  // ── 会话与登录 ──
  if (route === 'GET /browser/status') {
    const { sessions } = await loadEngine();
    const s = sessions.getSession(account());
    let debugUrl = null;
    try {
      if (s && s.debugPage && !s.debugPage.isClosed()) debugUrl = s.debugPage.url();
    } catch {
      debugUrl = null;
    }
    return (
      sendJson(res, 200, {
        ok: true,
        data: {
          account: account(),
          launchMode: cfg.headless ? 'headless' : 'headed',
          profilesDir: cfg.profilesDir,
          debugDir: cfg.debugDir,
          launched: !!(s && s.ctx),
          loginState: (s && s.state) || 'none',
          qrReady: !!(s && s.qrBase64),
          shopId: (s && s.shopId) || '',
          merchantId: (s && s.merchantId) || '',
          shopName: (s && s.shopName) || '',
          debugUrl,
          lastError: (s && s.lastError) || '',
        },
      }),
      true
    );
  }

  if (route === 'POST /browser/login') {
    const { jdlogin } = await loadEngine();
    logInfo(`[browser] 发起京东扫码登录，账号=${account()}（真窗口已弹出，请在窗口中扫码）`);
    const r = await jdlogin.startLogin(account());
    return sendJson(res, 200, { ok: true, data: { state: r.state, qrReady: !!r.qrBase64 } }), true;
  }

  if (route === 'GET /browser/login-status') {
    const { jdlogin } = await loadEngine();
    const r = await jdlogin.pollLoginStatus(account());
    return sendJson(res, 200, { ok: true, data: r }), true;
  }

  if (route === 'POST /browser/close') {
    const { jdlogin } = await loadEngine();
    await jdlogin.logout(account());
    logInfo('[browser] 已关闭浏览器会话并清理登录态 profile');
    return sendJson(res, 200, { ok: true }), true;
  }

  // ── 导航与查看 ──
  if (route === 'POST /browser/goto') {
    if (!body.url) {
      return sendJson(res, 400, { ok: false, error: '缺少 url' }), true;
    }
    const { jdlogin } = await loadEngine();
    const r = await jdlogin.navigateDebug(account(), body.url);
    const { png, saved } = resolveShot(r.png, save, name || `shot-${stamp()}`);
    return (
      sendJson(res, 200, { ok: true, data: { url: r.url, title: r.title, png, saved } }),
      true
    );
  }

  if (route === 'GET /browser/shot') {
    const { jdlogin } = await loadEngine();
    const r = await jdlogin.screenshotDebug(account());
    const { png, saved } = resolveShot(r.png, save, name || `shot-${stamp()}`);
    return sendJson(res, 200, { ok: true, data: { active: r.active, png, saved } }), true;
  }

  if (route === 'GET /browser/dom') {
    const page = await requireDebugPage();
    const { scripts } = await loadEngine();
    const dom = await page.evaluate(scripts.DOM_XML_EXTRACT_JS);
    const payload = { url: page.url(), chars: String(dom || '').length };
    if (save) {
      payload.saved = saveArtifact(name || `dom-${stamp()}`, 'txt', String(dom || ''), 'utf8');
      payload.dom = null;
    } else {
      payload.dom = dom;
    }
    return sendJson(res, 200, { ok: true, data: payload }), true;
  }

  if (route === 'GET /browser/text') {
    const page = await requireDebugPage();
    let text = '';
    let mode = 'smart';
    let extra = {};
    // 默认智能提取（噪声剪枝 + 视觉行重建 + 表格键值化）；?raw=1 回退原始 innerText
    if (url.searchParams.get('raw') === '1') {
      mode = 'raw';
      text = await page.evaluate('document.body ? document.body.innerText : ""');
    } else {
      try {
        const { scripts } = await loadEngine();
        const d = await page.evaluate(scripts.SMART_TEXT_EXTRACT_JS);
        text = (d && d.text) || '';
        mode = (d && d.mode) || 'smart';
        extra = {
          root: (d && d.root) || '',
          lines: (d && d.lines) || 0,
          tables: (d && d.tables) || 0,
        };
      } catch (e) {
        mode = 'raw-fallback';
        text = await page.evaluate('document.body ? document.body.innerText : ""');
      }
    }
    if (save) {
      const saved = saveArtifact(name || `text-${stamp()}`, 'txt', String(text || ''), 'utf8');
      return (
        sendJson(res, 200, {
          ok: true,
          data: { url: page.url(), mode, saved, text: null },
        }),
        true
      );
    }
    return (
      sendJson(res, 200, {
        ok: true,
        data: { url: page.url(), mode, ...extra, chars: String(text || '').length, text },
      }),
      true
    );
  }

  // ── 日期过滤（「采集流程编辑器」第 2 环节）──
  // 在**当前已打开页面**上选择目标日期（默认昨日），复用采集引擎的 selectYesterday：
  // 自定义 dateScript 优先，否则按 A→J(商智日期控件)→B→C→D 策略兜底。
  if (route === 'POST /browser/date-filter') {
    const page = await requireDebugPage();
    const { datepicker, util, jdlogin } = await loadEngine();
    const target = String(body.date || '').trim() || util.yesterdayCst();
    const dateScript = String(body.dateScript || '');
    const result = await datepicker.selectYesterday(page, target, dateScript);
    logInfo(`[browser] 日期过滤：目标 ${target} → ${result || '(未执行任何策略)'}`);
    // 交回切换后的截图，供「采集流程编辑器」可视化确认日期已生效（与 goto 同口径）
    const shot = await jdlogin.screenshotDebug(account());
    const { png, saved } = resolveShot(shot.png, save, name || `date-${stamp()}`);
    return (
      sendJson(res, 200, {
        ok: true,
        data: {
          url: page.url(),
          date: target,
          applied: !!result,
          result: result || '页面未命中任何日期选择策略（可能页面无日期控件或已是目标日期）',
          png,
          saved,
        },
      }),
      true
    );
  }

  if (route === 'GET /browser/tabs') {
    const { jdlogin, sessions } = await loadEngine();
    const s = sessions.getSession(account());
    const tabs = [];
    if (s && s.ctx) {
      for (const p of s.ctx.pages()) {
        tabs.push({ url: p.url(), closed: p.isClosed() });
      }
    }
    return sendJson(res, 200, { ok: true, data: { count: tabs.length, tabs } }), true;
  }

  // ── 交互 ──
  if (route === 'POST /browser/eval') {
    if (!body.script) {
      return sendJson(res, 400, { ok: false, error: '缺少 script' }), true;
    }
    const page = await requireDebugPage();
    const result = await page.evaluate(body.script);
    const payload = { url: page.url(), result };
    if (save) {
      payload.saved = saveArtifact(
        name || `eval-${stamp()}`,
        'json',
        JSON.stringify({ url: payload.url, result }, null, 2),
        'utf8',
      );
    }
    return sendJson(res, 200, { ok: true, data: payload }), true;
  }

  if (route === 'POST /browser/click') {
    if (typeof body.x !== 'number' || typeof body.y !== 'number') {
      return sendJson(res, 400, { ok: false, error: '缺少 x / y（视口像素坐标）' }), true;
    }
    const { jdlogin } = await loadEngine();
    const r = await jdlogin.clickDebug(account(), body.x, body.y);
    const { png, saved } = resolveShot(r.png, save, name || `shot-${stamp()}`);
    return sendJson(res, 200, { ok: true, data: { url: r.url, title: r.title, png, saved } }), true;
  }

  if (route === 'POST /browser/control') {
    if (!body.action) {
      return sendJson(res, 400, { ok: false, error: '缺少 action（back / forward / reload）' }), true;
    }
    const { jdlogin } = await loadEngine();
    const r = await jdlogin.controlDebug(account(), body.action);
    const { png, saved } = resolveShot(r.png, save, name || `shot-${stamp()}`);
    return sendJson(res, 200, { ok: true, data: { url: r.url, title: r.title, png, saved } }), true;
  }

  if (route.startsWith('GET /browser/') || route.startsWith('POST /browser/')) {
    logWarn(`[browser] 未知调试路由 ${route}`);
    return sendJson(res, 404, { ok: false, error: `未知调试路由: ${route}` }), true;
  }

  return false;
}
