// =====================================================================
// jdlogin.js 京东扫码登录（按账号会话）
// ---------------------------------------------------------------------
// Playwright persistent context 打开京东商家后台登录页（passport），提取
// 二维码 base64；商家用京东 App 扫码后轮询登录态，成功即落盘到
// /data/profiles/<账号>/login-meta.json。
//
// 会话管理已收敛到 sessions.js 的 Map<account, JdSession>：每个账号独立
// context/状态机/二维码监控/保活定时器，支撑多商家并行。本模块所有对外
// 函数均接收 account；未显式传入时回退 activeAccount()（兼容管理后台不
// 传账号的调试/单账号场景）。
// =====================================================================

import fs from 'node:fs';
import { execFileSync } from 'node:child_process';
import { chromium } from 'playwright';
import { cfg } from './config.js';
import { runtime } from './state.js';
import { ensureSession, getSession, resetSession, allSessions, touchSession } from './sessions.js';
import { sleep, logInfo, logWarn, logError, logSuccess } from './util.js';
import { accountDir, writeLoginMeta, readLoginMeta, assertValidAccount, removeAccountDir } from './profile.js';
import { drawLoginGuide, clearLoginGuide } from './login_guide.js';

// ── 浏览器指纹 ──
// UA 中的 Chrome 主版本必须与 Playwright 内置 Chromium 主版本一致：版本不符
// （例如 UA 声明 126 而实际内核是 136）本身就是可被识别的自动化/代理特征。
// 升级 playwright 依赖时须同步更新此处（当前 1.52.0 → Chromium 136）。
const CHROMIUM_MAJOR = 136;
const BROWSER_UA =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) ' +
  `Chrome/${CHROMIUM_MAJOR}.0.0.0 Safari/537.36`;

// 抹除 navigator.webdriver 自动化标记。
// 必须在**每一条**创建 context 的路径上调用：此前只挂在扫码登录路径，
// 空闲休眠 / 崩溃后由 ensureDebugCtx 重建的采集 context 会丢掉该抹除。
async function applyStealth(ctx) {
  await ctx
    .addInitScript(() => {
      Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
    })
    .catch((e) => logWarn(`[jdlogin] webdriver 抹除脚本注入失败: ${e.message}`));
}

// 登录检测 JS（页面出现扫码/密码登录表单或停留在 passport 即视为未登录）
const LOGIN_CHECK_JS = `(function(){
  const b=(document.body.innerText||'').trim();
  const K=['手机扫码安全登录','密码登录','短信登录','账号登录','安全登录'];
  for(const k of K){ if(b.includes(k)) return k; }
  const h=location.href||'';
  if(h.includes('passport.jd.com')||h.includes('/login')) return 'login_page';
  return '';
})()`;

// 默认活跃账号：jd 兼容态（管理端未显式传账号时的回退）
export function activeAccount() {
  const s = getSession('__active__');
  return (s && s.account) || cfg.platformUsername || '';
}

function sessOf(account) {
  const key = String(account || activeAccount());
  return ensureSession(key === '__active__' ? key : key);
}

// 供采集执行器按账号取登录 context
export function loginContext(account) {
  const s = sessOf(account);
  return s.ctx || null;
}

export function getLoginSession(account) {
  return getSession(String(account || activeAccount()));
}

// 登录页/登录态域判断：兼容 passport.jd.com（老登录）与 passport.shop.jd.com（商家登录）
function isAuthPageUrl(url) {
  const u = (url || '').toLowerCase();
  return u.includes('passport.jd.com') || u.includes('passport.shop.jd.com') || u.includes('/login');
}

// 确保登录宿主页（passport.shop.jd.com）已打开在登录页，用于取码与过期刷新。
async function ensureLoginHostPage(s) {
  if (!s.ctx) throw new Error('尚未发起扫码登录');
  if (s.loginTab && !s.loginTab.isClosed() && isAuthPageUrl(s.loginTab.url())) return s.loginTab;
  if (!s.loginTab || s.loginTab.isClosed()) {
    s.loginTab = await s.ctx.newPage();
  }
  try {
    await s.loginTab.goto(cfg.jdLoginUrl, { waitUntil: 'domcontentloaded', timeout: 45000 });
  } catch (e) {
    // 失败即置位：登录页都打不开时不能继续取码，否则会进入「取不到码 → 判过期 →
    // 再取码」的 4 秒死循环，前端只会看到二维码一直空白（状态却仍是 waiting_scan）。
    s.lastError = `登录页加载失败: ${e.message}`;
    if (s.state === 'waiting_scan' || s.state === 'scanned') s.state = 'failed';
    logError(`[jdlogin] ${s.lastError}`);
    throw new Error(s.lastError);
  }
  await sleep(1200);
  await ensureQrView(s);
  return s.loginTab;
}

// 切换到扫码登录视图（京东登录页改版：默认密码/短信登录，二维码需点击
// 「扫码icon」才显示）。幂等：已显示 img[alt="二维码"] 则直接返回。
async function ensureQrView(s) {
  const tab = s.loginTab;
  if (!tab || tab.isClosed()) return;
  // 已能看到二维码则无需切换
  if (await tab.locator('img[alt="二维码"]').first().isVisible().catch(() => false)) return;
  try {
    const icon = tab
      .locator('img[alt="扫码icon"], img[src*="qrcode"], [class*="qr-scan"], [class*="tab"]:has-text("扫码")')
      .first();
    if (await icon.count()) {
      await icon.click({ timeout: 3000 }).catch(() => {});
    } else {
      // 退一步：按可见文案「扫码」点击
      await tab
        .locator('text=扫码')
        .first()
        .click({ timeout: 3000 })
        .catch(() => {});
    }
    await sleep(1500);
    if (!(await tab.locator('img[alt="二维码"]').first().isVisible().catch(() => false))) {
      logWarn('[jdlogin] 登录页未自动显示二维码，可能需手动点击「扫码」');
    }
  } catch (e) {
    logWarn(`[jdlogin] 切换到扫码视图失败: ${e.message}`);
  }
}

// 检测登录宿主页二维码是否已过期（双通道判过期）。
export async function isQrExpired(account) {
  const s = sessOf(account);
  // ① 时间兜底主判过期
  if (s.qrTimestamp && Date.now() - s.qrTimestamp > cfg.qrMaxAgeMs) return true;
  // ② DOM 判定：仅当「过期」出现在**专用过期节点**且可见时才算过期。
  // 改版京麦登录页内嵌一个恒为「二维码已过期」但 display:none 的隐藏蒙层
  // 模板，其文案会随 textContent 冒泡到容器（如 .qrcode-box），因此不能
  // 扫容器整体文本，必须只看 mask/tip/expire 这类过期提示节点本身可见性。
  if (!s.loginTab || s.loginTab.isClosed()) return false;
  try {
    return await s.loginTab.evaluate(() => {
      const visible = (el) => {
        if (!el) return false;
        const cs = getComputedStyle(el);
        if (cs.display === 'none' || cs.visibility === 'hidden' || Number(cs.opacity) === 0) return false;
        const r = el.getBoundingClientRect();
        return r.width > 0 && r.height > 0;
      };
      // 过期覆盖层：二维码失效时京东会显示 .mask 盖住二维码（含「已过期」文案）
      const mask = document.querySelector(
        '.qrcode-box .mask, .qrcode-scan .mask, .qr-content .mask, .mask-expired, .mask',
      );
      if (mask && visible(mask) && (mask.textContent || '').includes('已过期')) return true;
      // 兜底：可见的过期提示专用节点（tip / expire 文案），排除容器冒泡文本
      const tips = document.querySelectorAll(
        '[class*="tip"], [class*="expire"], [class*="expired"], [class*="refresh"]',
      );
      for (const t of tips) {
        if (!visible(t)) continue;
        const s = (t.textContent || '').trim();
        if (s.includes('二维码已过期') || s === '已过期') return true;
      }
      return false;
    });
  } catch (e) {
    return false;
  }
}

// 在登录宿主页点击刷新二维码，重新生成新码。
async function clickQrRefresh(s) {
  if (!s.loginTab || s.loginTab.isClosed()) return false;
  const clicked = await s.loginTab.evaluate(() => {
    let el = document.querySelector('button.refresh, .refresh-btn, [class*="refresh"] button');
    if (el) { el.click(); return true; }
    // 可见的「已过期」蒙层（点击后刷新换码）
    const vis = (e) => {
      if (!e) return false;
      const cs = getComputedStyle(e);
      if (cs.display === 'none' || cs.visibility === 'hidden') return false;
      const r = e.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    };
    const mask = document.querySelector('.qrcode-box .mask, .qrcode-scan .mask, .mask');
    if (mask && vis(mask) && (mask.textContent || '').includes('已过期')) { mask.click(); return true; }
    return false;
  });
  if (!clicked) {
    // 改版京麦登录页：无显式刷新按钮，二维码 src 带 _timeStr 时间戳参数，
    // 重置 src 强制重新拉取新码
    try {
      const swapped = await s.loginTab.evaluate(() => {
        const img = document.querySelector('img[alt="二维码"]');
        if (!img) return false;
        const src = img.getAttribute('src') || '';
        const clean = src.replace(/[?&]_timeStr=[^&]*/, '');
        const sep = clean.includes('?') ? '&' : '?';
        img.src = clean + sep + '_timeStr=' + Date.now().toString(16) + Math.random().toString(16).slice(2);
        return true;
      });
      await sleep(1200);
      return swapped;
    } catch (e) {
      logWarn(`[jdlogin] 强制刷新二维码失败: ${e.message}`);
      return false;
    }
  }
  await sleep(1500);
  return true;
}

// 从登录宿主页获取当前二维码图片（base64）：优先 DOM 截取，失败回退新接口 qrcode_show.action
async function captureQrFromLoginPage(s) {
  if (!s.loginTab || s.loginTab.isClosed()) return null;
  try {
    const img = s.loginTab
      .locator('.qrcode-scan .qrcode > img[alt="二维码"], img[alt="二维码"]')
      .first();
    await img.waitFor({ state: 'attached', timeout: 6000 });
    await img.waitFor({ state: 'visible', timeout: 3000 }).catch(() => {});
    if (await img.isVisible()) {
      const shot = await img.screenshot({ type: 'png' });
      if (shot && shot.length > 100) return shot.toString('base64');
    }
  } catch (e) {
    logWarn(`[jdlogin] DOM 取码失败，回退到二维码接口: ${e.message}`);
  }
  try {
    const url = cfg.jdQrApiUrl + '?_timeStr=' + Date.now().toString(16) + Math.random().toString(16).slice(2);
    const b64 = await s.loginTab.evaluate(async (u) => {
      const r = await fetch(u, { credentials: 'include', cache: 'no-store' });
      if (!r.ok) return '';
      const buf = new Uint8Array(await r.arrayBuffer());
      let bin = '';
      for (let i = 0; i < buf.length; i += 0x8000) {
        bin += String.fromCharCode.apply(null, buf.subarray(i, i + 0x8000));
      }
      return btoa(bin);
    }, url);
    if (b64 && b64.length > 100) return b64;
  } catch (e) {
    logWarn(`[jdlogin] 二维码接口取码失败: ${e.message}`);
  }
  return null;
}

// 京东登录凭证 cookie 判定：旧版 pt_key / 新版 thor（京麦工作台登录）。
// 京麦改版后扫码登录不再种 pt_key，而是种 thor（含 pin/pinId 等），
// 因此「已登录」判断必须两个名字都认，否则状态永远停在 scanned。
function hasJdLoginCookie(cookies) {
  return cookies.some((c) => (c.name === 'pt_key' || c.name === 'thor') && c.value);
}

// 二维码过期自动刷新 + 扫码登录态自动推进：waiting_scan/scanned 期间每 4s 检测。
function startQrMonitor(s) {
  if (s.qrMonitorTimer) return;
  s.qrMonitorTimer = setInterval(async () => {
    if (!s.ctx) return;
    if (s.state !== 'waiting_scan' && s.state !== 'scanned') return;
    try {
      if (s.loginTab) {
        const cookies = await s.ctx.cookies();
        const hasLogin = hasJdLoginCookie(cookies);
        const url = s.loginTab.url() || '';
        if (!hasLogin && s.state === 'waiting_scan') {
          const bodyText = await s.loginTab.evaluate(() => (document.body.innerText || '').slice(0, 200)).catch(() => '');
          if (bodyText.includes('扫码成功') || bodyText.includes('已扫描')) {
            s.scannedAt = new Date().toISOString();
            s.state = 'scanned';
          }
        }
        if (hasLogin && !isAuthPageUrl(url)) {
          await finishLogin(s);
        }
      }
    } catch (e) {
      const msg = String((e && e.message) || '');
      // 浏览器/context 被外部关闭（进程被杀、OOM、系统重启）：置位并停表，
      // 否则每 4s 都会抛一次同样的异常，日志被刷爆且状态永远停在 waiting_scan。
      if (/has been closed|Target closed|browser has been closed/i.test(msg)) {
        s.lastError = `浏览器会话已关闭: ${msg}`;
        if (s.state === 'waiting_scan' || s.state === 'scanned') s.state = 'failed';
        stopQrMonitor(s);
        logError(`[jdlogin] ${s.lastError}，已停止二维码监控`);
        return;
      }
      logWarn(`[jdlogin] 状态推进异常: ${msg}`);
    }
    if (s.state === 'logged_in' || s.state === 'failed') {
      stopQrMonitor(s);
      return;
    }
    // 二维码过期处理：**不自动点刷新换码**（2026-09-30 修）。
    // 实测京麦登录页的隐藏「二维码已过期」蒙层存在可见性误判路径，此前每 4s 轮询触发
    // 自动刷新，导致用户扫码时二维码一直在换、无法完成登录。改为：
    //   - 还在等待扫码：仅记录低噪声日志（30s 最多一次），保持二维码稳定；
    //   - 若用户确实遇到过期码，登录页自带「点击刷新」按钮，由用户手动换码（不再打断扫码）。
    if (await isQrExpired(s.account)) {
      if (Date.now() - (s.qrExpiredWarnedAt || 0) > 30000) {
        s.qrExpiredWarnedAt = Date.now();
        logWarn(
          '[jdlogin] 检测到二维码已过期，不自动刷新（避免频繁换码打断扫码）；' +
            '如需换码请在登录页点击刷新按钮',
        );
      }
    }
  }, 4000);
}
function stopQrMonitor(s) {
  if (s.qrMonitorTimer) {
    clearInterval(s.qrMonitorTimer);
    s.qrMonitorTimer = null;
  }
}

// 会话级串行锁：同一账号的 context 操作必须串行执行。
// 背景（实测）：扫码登录冷启动会 closeContext + 重新 launchPersistentContext，
// 若此时身份提取/回填/休眠/登出并发操作同一 ctx，会出现「context 被关闭」「页面被
// 顶掉」「登出删 profile 后仍被写回」等竞态。改为排队而非拒绝：后台任务（回填/休眠）
// 排在前台操作（扫码/取码）之后执行即可，不产生额外失败路径。
function runExclusive(s, label, fn) {
  const prev = s.sessionQueue || Promise.resolve();
  let release;
  s.sessionQueue = new Promise((resolve) => {
    release = resolve;
  });
  return prev
    .catch(() => {})
    .then(async () => {
      const prevLabel = s.busyLabel;
      s.busyLabel = label;
      try {
        return await fn();
      } finally {
        s.busyLabel = prevLabel;
        release();
      }
    });
}

// 清理占住指定 profile 目录的残留 Chromium 进程，返回被终止的 pid 列表。
// 背景：closeContext 中 ctx.close() 失败被吞掉时，Playwright 侧视为已关闭，但
// Chromium 进程可能仍存活并持有该 user-data-dir 的 profile 锁；此时再次
// launchPersistentContext 会启动失败/挂起，或两个进程同时写同一 profile 导致登录态
// 损坏（用户观感是「点重新获取二维码没反应」）。按 --user-data-dir 精确定位残留进程
// 并终止，保证「一个用户一个环境」而不是并列出第二个环境。
function killStaleProfileProcesses(dir) {
  if (process.platform === 'win32') return killStaleProfileProcessesWin(dir);
  const escaped = String(dir).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  // 尾部边界（空白/行尾）必需：否则 /data/profiles/u_ab 会误匹配 u_abc 的进程
  const re = new RegExp(`--user-data-dir=${escaped}(?:\\s|$)`);
  let out = '';
  try {
    out = execFileSync('ps', ['-eo', 'pid,args'], { encoding: 'utf8', maxBuffer: 8 * 1024 * 1024 });
  } catch (e) {
    logWarn(`[jdlogin] 残留浏览器进程扫描失败: ${e.message}`);
    return [];
  }
  const pids = [];
  for (const line of out.split('\n')) {
    if (!re.test(line)) continue;
    const m = line.trim().match(/^(\d+)\s/);
    if (!m) continue;
    const pid = Number(m[1]);
    if (pid === process.pid) continue;
    pids.push(pid);
  }
  for (const pid of pids) {
    try {
      process.kill(pid, 'SIGKILL');
    } catch (e) {
      /* 进程已退出或无权终止，忽略 */
    }
  }
  if (pids.length) {
    logWarn(`[jdlogin] 检测到 ${pids.length} 个残留浏览器进程占住 profile ${dir}，已强制终止 (pid=${pids.join(',')})`);
  }
  return pids;
}

// Windows 下的残留进程清理。
// 用 PowerShell CIM 按命令行里的 `--user-data-dir=<dir>` **精确匹配**目标 profile，
// 只终止持有该 profile 的 Chromium。
// ⚠️ 刻意不用 `taskkill /IM chrome.exe`：那会连用户自己正在用的 Chrome 一起杀掉
//    （历史客户端实现即有此问题），在桌面场景下不可接受。
function killStaleProfileProcessesWin(dir) {
  const marker = `--user-data-dir=${dir}`;
  // 单引号字符串只需转义单引号；$ 在单引号内是字面量，无需额外处理
  const script =
    `$m = '${marker.replace(/'/g, "''")}'; ` +
    'Get-CimInstance Win32_Process | ' +
    'Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf($m) -ge 0 } | ' +
    'ForEach-Object { $_.ProcessId }';
  let out = '';
  try {
    out = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', script], {
      encoding: 'utf8',
      maxBuffer: 8 * 1024 * 1024,
      timeout: 20000,
    });
  } catch (e) {
    logWarn(`[jdlogin] 残留浏览器进程扫描失败(win32): ${e.message}`);
    return [];
  }
  const pids = [];
  for (const line of out.split(/\r?\n/)) {
    const m = line.trim().match(/^(\d+)$/);
    if (!m) continue;
    const pid = Number(m[1]);
    if (pid === process.pid) continue;
    pids.push(pid);
  }
  for (const pid of pids) {
    try {
      process.kill(pid, 'SIGKILL');
    } catch (e) {
      /* 进程已退出或无权终止，忽略 */
    }
  }
  if (pids.length) {
    logWarn(
      `[jdlogin] 检测到 ${pids.length} 个残留浏览器进程占住 profile ${dir}，已强制终止 (pid=${pids.join(',')})`,
    );
  }
  return pids;
}

// 启动持久化 context（带残留进程清理与一次重试）。
// 首次启动失败最常见的原因就是上一个 Chromium 仍占着该 profile 目录锁，故清掉残留
// 进程后重试一次；若清理后仍失败则原样抛出，避免把「环境未释放」暴露给用户。
async function launchPersistentContextSafe(dir, opts, label) {
  try {
    return await chromium.launchPersistentContext(dir, opts);
  } catch (e) {
    logWarn(`[jdlogin] ${label} 启动浏览器失败，清理残留进程后重试: ${e.message}`);
    const killed = killStaleProfileProcesses(dir);
    if (!killed.length) throw e;
    await sleep(1500);
    return await chromium.launchPersistentContext(dir, opts);
  }
}

// 启动扫码登录：打开商家后台登录宿主页建立会话，并通过新接口获取二维码。
export async function startLogin(account) {
  if (!account) throw new Error('缺少账号标识 account');
  const s = ensureSession(account);
  return runExclusive(s, '扫码登录', () => startLoginInner(s));
}

// 确保已登录：优先复用磁盘持久化登录态（免扫码免打扰），仅会话真正失效时才转扫码。
// 背景（2026-10-01）：此前登录入口无条件 closeContext + resetSession + 弹码，
// 磁盘里仍有效的登录态被白白丢弃，用户每次点「登录京东」都被要求重新扫码。
// 现语义：登录态有效 → 静默复用并走扫码登录同款复核+身份提取链路；失效 → 自动转扫码。
export async function ensureLogin(account) {
  if (!account) throw new Error('缺少账号标识 account');
  const s = ensureSession(account);
  if (s.state === 'logged_in' && s.ctx) return { state: s.state, reused: true };
  return runExclusive(s, '登录态校验', async () => {
    if (s.state === 'logged_in' && s.ctx) return { state: s.state, reused: true };
    // 扫码流程进行中：尊重现有状态机，不叠加第二个登录流程
    if (s.state === 'waiting_scan' || s.state === 'scanned') {
      return { state: s.state, qrBase64: s.qrBase64 || '' };
    }
    await ensureLiveContext(account);
    startKeepAliveJob(account);
    // 页面级登录检测（与采集/保活同口径）：打开商家后台首页，命中登录表单特征即失效
    const page = await s.ctx.newPage();
    let valid = false;
    try {
      await page.goto(cfg.jdHome, { waitUntil: 'domcontentloaded', timeout: 45000 });
      await sleep(1500);
      valid = !(await page.evaluate(LOGIN_CHECK_JS).catch(() => '检测异常'));
    } catch (e) {
      logWarn(`[jdlogin] 登录态校验导航失败: ${e.message}`);
    }
    if (!valid) {
      await page.close().catch(() => {});
      logWarn(`[jdlogin] 磁盘登录态已失效，转扫码登录（account=${account}）`);
      return startLoginInner(s);
    }
    // 登录态有效：把校验页接管为 loginTab，复用登录复核 + 店铺身份提取（与扫码登录后完全同构）
    s.loginTab = page;
    await finishLoginInner(s);
    if (s.state !== 'logged_in') {
      s.loginTab = null;
      await page.close().catch(() => {});
      return startLoginInner(s);
    }
    logInfo(`[jdlogin] 磁盘登录态有效，免扫码复用（account=${account}）`);
    return {
      state: s.state,
      reused: true,
      shopName: s.shopName || '',
      merchantId: s.merchantId || '',
    };
  });
}

async function startLoginInner(s) {
  await closeContext(s);
  resetSession(s.account); // 清登录态（保留 lastRun/lastCollectDate）
  s.state = 'waiting_scan';

  const dir = accountDir(s.account);
  fs.mkdirSync(dir, { recursive: true });

  logInfo(`[jdlogin] 启动京东扫码登录 account=${s.account} headless=${runtime.headless}`);
  const launchOpts = {
    headless: runtime.headless,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    userAgent: BROWSER_UA,
    viewport: { width: 1440, height: 900 },
    args: ['--disable-blink-features=AutomationControlled'],
  };
  if (!runtime.headless && process.platform === 'linux') {
    launchOpts.env = { ...process.env, DISPLAY: ':99' };
  }
  s.ctx = await launchPersistentContextSafe(dir, launchOpts, `账号 ${s.account}`);
  s.ctxCloseFailed = false;
  await applyStealth(s.ctx);
  touchSession(s.account); // 扫码登录即活动：重置空闲计时（resetSession 已清休眠标记，此处再保险）

  s.loginTab = await ensureLoginHostPage(s);
  startQrMonitor(s);
  await refreshQrInner(s);
  return { state: s.state, qrBase64: s.qrBase64 };
}

// 刷新二维码：检测过期则点击刷新按钮换新码，再从登录宿主页截取当前二维码图片。
export async function refreshQr(account, forceRefresh = false) {
  const s = sessOf(account);
  return runExclusive(s, '二维码刷新', () => refreshQrInner(s, forceRefresh));
}

// refreshQr 的无锁内层实现（startLogin 已持锁，直接调用避免自锁死锁）
async function refreshQrInner(s, forceRefresh = false) {
  await ensureLoginHostPage(s);
  if (forceRefresh || (await isQrExpired(s.account))) {
    await clickQrRefresh(s);
  }
  const b64 = await captureQrFromLoginPage(s);
  if (!b64) throw new Error('未能从登录宿主页获取二维码图片，请检查登录页结构');
  s.qrBase64 = b64;
  s.qrTimestamp = Date.now();
  // 登录页绘制扫码指引（遮罩 + 二维码挖洞 + 箭头气泡），登录成功后清理
  await drawLoginGuide(s.loginTab).catch(() => {});
  return { state: s.state, qrBase64: s.qrBase64 };
}

// 轮询登录状态：识别「扫码成功」与登录成功（pt_key cookie + 离开 passport）。
export async function pollLoginStatus(account) {
  const s = sessOf(account);
  if (!s.ctx || !s.loginTab) return { state: s.state };
  if (s.state === 'logged_in') return { state: s.state };
  const page = s.loginTab;
  try {
    const cookies = await s.ctx.cookies();
    const hasLogin = hasJdLoginCookie(cookies);
    const url = page.url() || '';
    if (!hasLogin && s.state === 'waiting_scan') {
      const bodyText = await page.evaluate(() => (document.body.innerText || '').slice(0, 200)).catch(() => '');
      if (bodyText.includes('扫码成功') || bodyText.includes('已扫描')) {
        s.scannedAt = new Date().toISOString();
        s.state = 'scanned';
      }
    }
    if (hasLogin && !isAuthPageUrl(url)) {
      await finishLogin(s);
    }
  } catch (e) {
    logWarn(`[jdlogin] 轮询异常: ${e.message}`);
  }
  // lastError/identityError 一并回传：前端据此区分「等待扫码 / 登录失败原因 /
  // 已登录但店铺身份提取失败」，不再只靠 state 猜。
  return { state: s.state, qrBase64: s.qrBase64, lastError: s.lastError || '', identityError: s.identityError || '' };
}

// 从商智「个人中心-基本资料页」读取当前店铺身份（店铺ID/商家ID，纯数字）。
// 与历史客户端 verify_shop_identity 同源同口径（browser_manager.rs，2026-08-28 实测）：
//   身份组件为 table.content-body-shop-summary（主文档非 iframe），店铺ID 单元格位于
//   第二个 tr 的首个 td，单元格内两个 <p>：第一个为标签「店铺ID」，第二个为值（如 763322）。
//   页面无独立「商家ID」字段，店铺ID 即商户身份标识。
// SPA 渲染可能较慢：最多重试 3 次；提取策略：①精确 DOM 定位 ②全文正则兜底 ③递归扫描同源 iframe。
// 注意：不可使用右上角悬浮菜单提取（下拉菜单需鼠标悬浮才渲染 DOM，登录复核流程无法触发，
// 旧实现因此始终返回 null —— 2026-09-13 排障确认所有账号 login-meta.shopId 均为空串）。
// 商智「个人中心-基本资料页」身份提取脚本：店铺ID / 商家ID / 店铺名称。
// 与历史客户端 verify_shop_identity 同源同口径（browser_manager.rs，2026-08-28 实测）：
//   身份表格为 table.content-body-shop-summary（主文档非 iframe），单元格内两个 <p>：
//   第一个为标签「店铺ID」，第二个为值（如 763322）。
// 店铺名称组件为指向店铺首页的链接（2026-11-05 实测）：
//   <a href="//mall.jd.com/index-98687417.html" title="张小泉烹饪锅具旗舰店">…</a>
// title 属性即店铺名称，href 路径内含数字店铺ID（仅作兜底，不覆盖表格里的店铺ID）。
// SPA 渲染可能较慢：最多重试 3 次；提取策略：①精确 DOM 定位 ②全文正则兜底 ③递归扫描同源 iframe。
// 注意：不可使用右上角悬浮菜单提取（下拉菜单需鼠标悬浮才渲染 DOM，登录复核流程无法触发，
// 旧实现因此始终返回 null —— 2026-09-13 排障确认所有账号 login-meta.shopId 均为空串）。
const SHOP_IDENTITY_EXTRACT_JS = `(function() {
  const result = { shopId: '', merchantId: '', shopName: '', companyName: '' };
  const clean = (s) => (s || '').replace(/\\s+/g, ' ').trim();
  const scan = (doc) => {
    try {
      // ① 店铺名称组件：指向 mall.jd.com 店铺首页的链接（title 优先，文本兜底）。
      //    链接路径中的数字ID仅作店铺ID兜底，不得覆盖页面「店铺ID」字段。
      const shopLinks = doc.querySelectorAll('a[href*="mall.jd.com/index-"]');
      let linkShopId = '';
      for (let i = 0; i < shopLinks.length; i++) {
        const a = shopLinks[i];
        const href = a.getAttribute('href') || '';
        if (!result.shopName) {
          const name = clean(a.getAttribute('title')) || clean(a.textContent);
          if (name) result.shopName = name;
        }
        if (!linkShopId) {
          const m = href.match(/mall\\.jd\\.com\\/index-(\\d+)\\.html/i);
          if (m) linkShopId = m[1];
        }
        if (result.shopName && linkShopId) break;
      }
      const tables = doc.querySelectorAll('table.content-body-shop-summary');
      for (let i = 0; i < tables.length; i++) {
        const trs = tables[i].querySelectorAll('tr');
        for (let j = 0; j < trs.length; j++) {
          const tds = trs[j].querySelectorAll('td');
          for (let k = 0; k < tds.length; k++) {
            const ps = tds[k].querySelectorAll('p');
            if (ps.length >= 2) {
              const label = (ps[0].textContent || '').replace(/\\s+/g, '');
              const value = (ps[1].textContent || '').trim();
              if (!result.shopId && /店铺(?:ID|编号)/.test(label) && /^\\d{4,}$/.test(value)) {
                result.shopId = value;
              }
              if (!result.merchantId && /(?:商家|商户)(?:ID|编号)/.test(label) && /^\\d{4,}$/.test(value)) {
                result.merchantId = value;
              }
              if (!result.shopName && label === '店铺名称' && value) {
                result.shopName = value;
              }
            }
          }
        }
      }
      const text = (doc.body && doc.body.innerText) || '';
      if (text) {
        if (!result.shopId) {
          const m = text.match(/店铺\\s*(?:ID|编号)\\s*[：:]?\\s*(\\d{4,})/);
          if (m) result.shopId = m[1];
        }
        if (!result.merchantId) {
          const m = text.match(/(?:商家|商户)\\s*(?:ID|编号)\\s*[：:]?\\s*(\\d{4,})/);
          if (m) result.merchantId = m[1];
        }
      }
      if (!result.shopId && linkShopId) result.shopId = linkShopId;
      const frames = doc.querySelectorAll('iframe');
      for (let i = 0; i < frames.length; i++) {
        try {
          const d = frames[i].contentDocument;
          if (d && d.body) scan(d);
        } catch (e) {}
      }
    } catch (e) {}
  };
  scan(document);
  return JSON.stringify(result);
})()`;

// 京麦「店铺信息」页（shop.jd.com/jdm/seller/shop/information）身份提取脚本：
//   POP 店铺与自营供应商账号均可用（不依赖商智旧版权限，2026-09-13 kaifa002 供应商身份实证）。
//   信息块结构固定：<div class="cq-shop-info__bottom--item"> 内 .item-label（标签）+ .item-value .content（值），
//   取「商家ID」（venderId 体系，POP 与自营各一个唯一值）、「店铺名称」「公司名称」。
const JDM_SHOP_INFO_EXTRACT_JS = `(function() {
  const result = { shopId: '', merchantId: '', shopName: '', companyName: '' };
  const items = document.querySelectorAll('div.cq-shop-info__bottom--item');
  for (let i = 0; i < items.length; i++) {
    const label = items[i].querySelector('.item-label');
    const value = items[i].querySelector('.item-value .content') || items[i].querySelector('.item-value');
    const lt = label ? (label.textContent || '').trim() : '';
    const vt = value ? (value.textContent || '').trim() : '';
    if (!result.merchantId && lt === '商家ID' && /^\\d{4,}$/.test(vt)) result.merchantId = vt;
    if (!result.shopName && lt === '店铺名称') result.shopName = vt;
    if (!result.companyName && lt === '公司名称') result.companyName = vt;
  }
  // 兜底：悬浮店铺卡（京麦右上角常驻渲染结构 shop-menu-shop-cardV1__textItem）
  if (!result.merchantId) {
    const spans = document.querySelectorAll('.shop-menu-shop-cardV1__textItem');
    for (let i = 0; i < spans.length; i++) {
      const t = (spans[i].textContent || '').replace(/\\s+/g, '');
      const m = t.match(/^商家ID：?(\\d{4,})$/);
      if (m) { result.merchantId = m[1]; break; }
    }
  }
  return JSON.stringify(result);
})()`;

const EMPTY_IDENTITY = { shopId: '', merchantId: '', shopName: '', companyName: '', error: '' };

// 占位符防护：商智/京麦页面字段无值时渲染「-」「—」，不得当作真实店铺名/ID 落盘
//（历史问题：提取脚本把占位符「-」写成 shopName，前端显示店铺名称为「-」）
function identityValue(v) {
  const t = String(v || '').trim();
  return /^[-—–\s]+$/.test(t) ? '' : t;
}

// 身份提取：返回 EMPTY_IDENTITY 结构，未取到任何字段时在 error 写入失败原因
// （页面特征 + 是否落到登录页），供前端显式提示，不再静默留空。
// 采集顺序：① 京麦店铺信息页（不依赖商智权限，POP/自营通用）→
//          ② 商智基本资料页（补店铺名称/店铺ID；京麦页实测只给商家ID、不渲染店铺名称，
//             旧实现在拿到 merchantId 后提前返回，导致 shopName 为空）。
async function fetchShopIdentity(page) {
  const notes = [];
  const identity = { ...EMPTY_IDENTITY };
  const merge = (r) => {
    if (!identity.shopId) identity.shopId = identityValue(r.shopId);
    if (!identity.merchantId) identity.merchantId = identityValue(r.merchantId);
    if (!identity.shopName) identity.shopName = identityValue(r.shopName);
    if (!identity.companyName) identity.companyName = identityValue(r.companyName);
  };
  // ① 京麦店铺信息页
  const goto1 = await page
    .goto('https://shop.jd.com/jdm/seller/shop/information', {
      waitUntil: 'domcontentloaded',
      timeout: 45000,
    })
    .then(() => '')
    .catch((e) => e.message);
  if (goto1) notes.push(`京麦店铺信息页加载失败(${goto1})`);
  for (let i = 0; i < 3; i++) {
    await sleep(2500);
    const raw = await page
      .evaluate(JDM_SHOP_INFO_EXTRACT_JS)
      .catch(() => JSON.stringify(EMPTY_IDENTITY));
    try {
      merge(JSON.parse(raw));
      if (identity.shopName && (identity.shopId || identity.merchantId)) break;
    } catch {
      /* 解析失败进入下一轮重试 */
    }
    await sleep(1500);
  }
  // ② 商智基本资料页：京麦缺店铺名称（或店铺ID）时继续访问并合并字段。
  //    该页店铺名称组件为指向 mall.jd.com 店铺首页的链接，title 即名称。
  if (!identity.shopName || (!identity.shopId && !identity.merchantId)) {
    if (!identity.shopName) notes.push('京麦店铺信息页未取到店铺名称');
    const goto2 = await page
      .goto('https://sz.jd.com/sz/view/personalCenter/basicInfor.html', {
        waitUntil: 'domcontentloaded',
        timeout: 45000,
      })
      .then(() => '')
      .catch((e) => e.message);
    if (goto2) notes.push(`商智基本资料页加载失败(${goto2})`);
    for (let i = 0; i < 3; i++) {
      await sleep(2500);
      const raw = await page
        .evaluate(SHOP_IDENTITY_EXTRACT_JS)
        .catch(() => JSON.stringify({ shopId: '', merchantId: '', shopName: '' }));
      try {
        merge(JSON.parse(raw));
        if (identity.shopName) break;
      } catch {
        /* 解析失败进入下一轮重试 */
      }
      await sleep(1500);
    }
  }
  if (identity.shopId || identity.merchantId || identity.shopName) {
    return { ...identity, error: '' };
  }
  // 两次访问均未取到任何字段：区分「登录态失效」与「页面改版/加载超时」
  const finalUrl = (() => {
    try {
      return page.url() || '';
    } catch (e) {
      return '';
    }
  })();
  const loginLost = /passport\.jd\.com|passport\.shop\.jd\.com|\/login/i.test(finalUrl);
  const reason = loginLost
    ? '京东登录态已失效（页面被重定向到登录页），请重新扫码登录'
    : '未从京麦店铺信息页/商智基本资料页提取到店铺名称与店铺ID，疑似页面改版或加载超时，请稍后重试或联系客服核对';
  const err = notes.length ? `${reason}（${notes.join('；')}）` : reason;
  if (loginLost) {
    return { ...EMPTY_IDENTITY, error: err, loginLost: true };
  }
  return { ...EMPTY_IDENTITY, error: err };
}

// ---- 账号类型判别（自营供应商 VC / POP 商家）------------------------------
// 约定（2026-09-23 用户指定）：判别标识取「③ 京麦首页」与「② 商智顶栏身份 chip」
// 两处页面文本。实测两账号互斥且稳定：
//   自营供应商（VC）：京麦首页含「供应商」标识（label.user-belong-type，仅 1 处；
//                     POP 首页该文案为 0 处）、商智顶栏 chip 为「<登录名> 供应商」；
//   POP 商家：京麦/商智正文均无「供应商」，chip 为「<店铺名> POP」。
// 判定顺序：先「供应商」（VC 专有，误报风险最低），再「POP」；两页合并时同向取同向，
// 冲突时以商智（②，数据来源页）为准。
const JDM_HOME_URL = 'https://shop.jd.com/jdm/home';
const SZ_HOME_URL = 'https://jdsz.jd.com/szweb/view/index/home.html';
// 商智「行业大盘」页：类目/品类控件默认值 = 店铺自身类目（无需任何输入即可读到，
// 2026-09-23 实测：自营=电脑、办公 > 办公设备 > 塑封机/塑封膜；POP=个护健康 > 按摩器）
const SZ_INDUSTRY_SUMMARY_URL = 'https://jdsz.jd.com/szweb/view/industry/industrySummary.html';
// 自营店铺清单页（京麦「店铺 → 供应商资质 → 自营店铺」；列表在
// seller-v10.shop.jd.com 的 iframe 内，表格列：店铺编号/店铺名称/主营类目/店铺类型/店铺状态）
const VC_SHOPS_URL = 'https://shop.jd.com/jdm/legacy/seller-v10.shop.jd.com/vendor-shop/self-shop/manage';
const VC_SHOPS_FRAME_MATCH = 'self-shop/manage';

// 页面身份文本提取：先定向节点（京麦身份标签 / 店铺卡 / 用户区），再全文兜底
const ACCOUNT_TYPE_TEXT_JS = `(function(){
  const clean=(s)=>(s||'').replace(/\\s+/g,' ').trim();
  const sels=['label[class*="user-belong-type"]','[class*="user-belong-type"]','[class*="shop-menu-shop-card"]','[class*="shop__detail-inform"]','[class*="user-info"]','[class*="userInfo"]','[class*="account"]','header'];
  for(let i=0;i<sels.length;i++){
    let el=null;
    try{ el=document.querySelector(sels[i]); }catch(e){ continue; }
    if(!el) continue;
    const t=clean(el.textContent);
    if(t && (t.indexOf('供应商')>=0 || t.indexOf('POP')>=0)) return JSON.stringify({text:t.slice(0,160),where:sels[i]});
  }
  const body=clean((document.body&&document.body.innerText)||'');
  const m=body.match(/[^\\s]{0,12}(供应商|POP)/);
  return JSON.stringify({text:m?m[0]:'',where:'body-scan'});
})()`;

// 自营店铺清单提取（在 iframe 内执行）：仅接受首列为纯数字店铺编号的行
const VC_SHOPS_EXTRACT_JS = `(function(){
  const clean=(s)=>(s||'').replace(/\\s+/g,' ').trim();
  const shops=[]; const seen={};
  Array.from(document.querySelectorAll('table tr')).forEach(function(tr){
    const cells=Array.from(tr.cells||[]).map(function(c){return clean(c.textContent);});
    if(cells.length<3) return;
    const id=cells[0];
    if(!/^\\d{6,}$/.test(id)) return;
    if(seen[id]) return; seen[id]=1;
    shops.push({id:id,name:cells[1]||'',category:cells[2]||'',type:cells[3]||'',status:cells[4]||''});
  });
  return JSON.stringify({shops:shops,url:location.href});
})()`;

// 文本 → 账号类型（'' 表示本页无法判定）
function classifyAccountType(text) {
  const t = String(text || '');
  if (t.indexOf('供应商') >= 0) return 'vc';
  if (t.indexOf('POP') >= 0) return 'pop';
  return '';
}

// 合并两页判定：同向 → 同向；任一有值另一未知 → 取有值；冲突 → 以商智（szType）为准
function mergeAccountType(jdmType, szType) {
  if (jdmType && szType) return jdmType === szType ? jdmType : szType;
  return jdmType || szType || 'unknown';
}

// 打开指定页面并提取身份文本（SPA 渲染慢，最多重试 3 次）
async function probeAccountTypeText(page, url, label) {
  const out = { type: '', text: '', where: '', url: '' };
  try {
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 45000 });
  } catch (e) {
    out.where = `goto-fail:${e.message}`;
    return out;
  }
  await sleep(6000);
  for (let i = 0; i < 3; i++) {
    let r = null;
    try {
      r = JSON.parse(await page.evaluate(ACCOUNT_TYPE_TEXT_JS));
    } catch (e) {
      r = null;
    }
    if (r) {
      out.text = r.text || '';
      out.where = r.where || '';
      out.url = page.url() || '';
      out.type = classifyAccountType(out.text);
      if (out.type) return out;
    }
    await sleep(2000);
  }
  logWarn(`[jdlogin] 账号类型判别：${label} 页面未命中「供应商/POP」标识（where=${out.where}）`);
  return out;
}

// 店铺自身类目（品类）提取：行业大盘页类目控件的默认值即店铺自身类目，
// 无需任何输入。优先「表单项 label 含 品类/类目」的控件值，再兜底扫描含层级分隔符的
// 可见下拉文本；自营版控件为 tag 式多选（jmt-multi-selector），此处一并对齐。
const SHOP_CATEGORY_EXTRACT_JS = `(function(){
  const clean=(s)=>(s||'').replace(/\\s+/g,' ').trim();
  const vis=(el)=>{
    if(!el||el.nodeType!==1) return false;
    const r=el.getBoundingClientRect();
    if(!r||(r.width<=0&&r.height<=0)) return false;
    const st=getComputedStyle(el);
    return st.display!=='none'&&st.visibility!=='hidden'&&parseFloat(st.opacity||'1')>0;
  };
  for (const it of Array.from(document.querySelectorAll('.jmt--form-item'))) {
    const lab = it.querySelector('.jmt--form-item-label-wrapper') || it;
    const t = clean(lab.textContent);
    if (t.indexOf('品类') < 0 && t.indexOf('类目') < 0) continue;
    const sel = Array.from(it.querySelectorAll('.jmt-selector')).filter(vis)[0];
    if (sel) { const v = clean(sel.textContent); if (v && v !== '全部') return JSON.stringify({path:v, where:'form-item-selector'}); }
    const tags = Array.from(it.querySelectorAll('.jmt-tag-v2-tag-span')).map((x)=>clean(x.textContent)).filter(Boolean);
    if (tags.length) return JSON.stringify({path: tags.join(' > '), where:'form-item-tags'});
  }
  for (const sel of Array.from(document.querySelectorAll('.jmt-selector')).filter(vis)) {
    const v = clean(sel.textContent);
    if (v && v.indexOf('>') >= 0 && v !== '全部') return JSON.stringify({path:v, where:'selector-scan'});
  }
  return JSON.stringify({path:'', where:'not-found'});
})()`;

// 读取店铺自身类目（品类）；未命中返回空串（不阻断判别流程）
async function probeShopCategory(page) {
  try {
    await page.goto(SZ_INDUSTRY_SUMMARY_URL, { waitUntil: 'domcontentloaded', timeout: 45000 });
  } catch (e) {
    logWarn(`[jdlogin] 店铺类目页加载失败: ${e.message}`);
    return { path: '', where: `goto-fail:${e.message}` };
  }
  for (let i = 0; i < 4; i++) {
    await sleep(i === 0 ? 8000 : 3000);
    try {
      const r = JSON.parse(await page.evaluate(SHOP_CATEGORY_EXTRACT_JS));
      if (r && r.path) return { path: String(r.path).slice(0, 200), where: r.where || '' };
    } catch (e) {
      /* 页面未就绪，继续重试 */
    }
  }
  return { path: '', where: 'not-found' };
}

// 枚举 VC 自营店铺清单（页面表格：店铺编号/店铺名称/主营类目/店铺类型/店铺状态）
async function fetchVcShopList(page) {
  let loadErr = '';
  try {
    await page.goto(VC_SHOPS_URL, { waitUntil: 'domcontentloaded', timeout: 45000 });
  } catch (e) {
    loadErr = `自营店铺页加载失败(${e.message})`;
  }
  for (let i = 0; i < 4; i++) {
    await sleep(3000);
    let frames = [];
    try {
      frames = page.frames().filter((f) => String(f.url() || '').includes(VC_SHOPS_FRAME_MATCH));
    } catch (e) {
      frames = [];
    }
    for (const f of (frames.length ? frames : [page])) {
      try {
        const parsed = JSON.parse(await f.evaluate(VC_SHOPS_EXTRACT_JS));
        if (parsed && Array.isArray(parsed.shops) && parsed.shops.length) {
          return { list: parsed.shops.slice(0, 50), error: '' };
        }
      } catch (e) {
        /* 帧未就绪，继续重试 */
      }
    }
  }
  return { list: [], error: loadErr || '未从自营店铺管理页（vendor-shop/self-shop/manage）解析到店铺清单' };
}

// 判别实现（无锁内层，调用方需已持会话锁）
async function detectAccountTypeInner(s) {
  const out = { accountType: 'unknown', shops: [], evidence: '', error: '', shopCategoryPath: '' };
  const ctx = await ensureLoginContext(s.account);
  const page = await ctx.newPage();
  try {
    const a = await probeAccountTypeText(page, JDM_HOME_URL, '京麦首页');
    const b = await probeAccountTypeText(page, SZ_HOME_URL, '商智首页');
    out.accountType = mergeAccountType(a.type, b.type);
    out.evidence = `jdm:${a.type || 'unknown'}|sz:${b.type || 'unknown'}`;
    if (out.accountType === 'vc') {
      const shops = await fetchVcShopList(page);
      out.shops = shops.list;
      out.error = shops.error;
    }
    // 店铺自身类目（品类）：平台未设置行业/细分行业时，经用户同意可直接录入
    const cat = await probeShopCategory(page);
    out.shopCategoryPath = cat.path;
    out.shopCategorySource = cat.where || '';
  } catch (e) {
    out.error = e.message;
  } finally {
    await page.close().catch(() => {});
  }
  const meta = readLoginMeta(s.account) || {};
  writeLoginMeta(s.account, {
    ...meta,
    accountType: out.accountType,
    shops: out.shops,
    accountTypeEvidence: out.evidence,
    accountTypeAt: new Date().toISOString(),
    accountTypeError: out.error || '',
    shopCategoryPath: out.shopCategoryPath || '',
    shopCategorySource: out.shopCategorySource || '',
    shopCategoryAt: new Date().toISOString(),
  });
  s.accountType = out.accountType;
  s.shops = out.shops;
  s.shopCategoryPath = out.shopCategoryPath || '';
  logInfo(
    `[jdlogin] 账号类型判别 account=${s.account} → ${out.accountType}` +
      (out.shops.length ? `（自营店铺 ${out.shops.length} 家：${out.shops.map((x) => `${x.name}(${x.id})`).join('、')}）` : '') +
      `；店铺类目（品类）=${out.shopCategoryPath || '未取到'}` +
      (out.error ? `；店铺清单异常：${out.error}` : ''),
  );
  return out;
}

// 判别账号类型（公开入口，含会话锁与内存轮询状态），结果写入 login-meta.json
export async function detectAccountType(account, opts = {}) {
  const acc = String(account || '').trim() || activeAccount();
  const s = sessOf(acc);
  return runExclusive(s, '账号类型判别', () => runAccountTypeProbe(s, opts));
}

// 判别 + 轮询状态维护（/env/account-type 异步受理后由前端轮询状态接口）
const accountTypeProbeMap = new Map(); // account -> { state, startedAt, finishedAt, accountType, shops, error }

async function runAccountTypeProbe(s, opts = {}) {
  const startedAt = new Date().toISOString();
  accountTypeProbeMap.set(s.account, { state: 'running', startedAt, finishedAt: '', accountType: '', shops: [], error: '' });
  try {
    const out = await detectAccountTypeInner(s);
    accountTypeProbeMap.set(s.account, {
      state: out.error && !out.shops.length && out.accountType === 'vc' ? 'failed' : 'done',
      startedAt,
      finishedAt: new Date().toISOString(),
      accountType: out.accountType,
      shops: out.shops,
      shopCategoryPath: out.shopCategoryPath || '',
      error: out.error || '',
    });
    return out;
  } catch (e) {
    accountTypeProbeMap.set(s.account, {
      state: 'failed',
      startedAt,
      finishedAt: new Date().toISOString(),
      accountType: '',
      shops: [],
      error: e.message,
    });
    throw e;
  }
}

// 异步受理「账号类型判别」（同 /env/enrich 模式）：立即返回受理态，前端轮询状态接口
export function startAccountTypeProbe(account, opts = {}) {
  const acc = String(account || '').trim() || activeAccount();
  if (!acc) throw new Error('缺少账号标识 account');
  const cur = accountTypeProbeMap.get(acc);
  if (cur && cur.state === 'running') return { accepted: true, busy: true, state: cur };
  const s = sessOf(acc);
  // 已判别且非强制刷新：直接返回既有结果（省一次浏览器往返）。
  // 店铺类目（品类）为空时仍需重判——它是「平台未设行业 → 经同意直接录入」的数据来源。
  const meta = readLoginMeta(acc) || {};
  const cachedOk =
    String(meta.accountType || '').trim() &&
    (meta.accountType !== 'vc' || (meta.shops || []).length) &&
    String(meta.shopCategoryPath || '').trim();
  if (!opts.force && cachedOk) {
    const cached = {
      state: 'done',
      startedAt: meta.accountTypeAt || '',
      finishedAt: meta.accountTypeAt || '',
      accountType: meta.accountType,
      shops: meta.shops || [],
      shopCategoryPath: meta.shopCategoryPath || '',
      error: '',
      cached: true,
    };
    accountTypeProbeMap.set(acc, cached);
    return { accepted: true, state: cached };
  }
  detectAccountType(acc, opts).catch((e) => logError(`[jdlogin] 异步账号类型判别失败 account=${acc}: ${e.message}`));
  return { accepted: true, state: accountTypeProbeMap.get(acc) || { state: 'running' } };
}

// 查询账号类型判别进度/结果（无记录时回落 login-meta 已落盘值）
export function getAccountTypeProbeState(account) {
  const acc = String(account || '').trim() || activeAccount();
  const cur = accountTypeProbeMap.get(acc);
  if (cur) return cur;
  const meta = readLoginMeta(acc) || {};
  if (String(meta.accountType || '').trim()) {
    return {
      state: 'done',
      startedAt: meta.accountTypeAt || '',
      finishedAt: meta.accountTypeAt || '',
      accountType: meta.accountType,
      shops: meta.shops || [],
      shopCategoryPath: meta.shopCategoryPath || '',
      error: meta.accountTypeError || '',
      cached: true,
    };
  }
  return { state: 'none', startedAt: '', finishedAt: '', accountType: '', shops: [], shopCategoryPath: '', error: '' };
}

// 存量账号补齐判别结果（登录态有效但 meta 缺 accountType / 店铺类目）：供绑定页/采前校验调用
export async function ensureAccountType(account, opts = {}) {
  const acc = String(account || '').trim();
  const meta = readLoginMeta(acc) || {};
  const hasType = String(meta.accountType || '').trim();
  const hasShops = meta.accountType !== 'vc' || (meta.shops || []).length > 0;
  const hasCategory = String(meta.shopCategoryPath || '').trim();
  if (!opts.force && hasType && hasShops && hasCategory) {
    return { accountType: meta.accountType, shops: meta.shops || [], shopCategoryPath: meta.shopCategoryPath || '', cached: true, error: '' };
  }
  const s = sessOf(acc);
  if (!meta.ok || (s.state !== 'logged_in' && s.state !== 'none')) {
    return { accountType: meta.accountType || '', shops: meta.shops || [], shopCategoryPath: meta.shopCategoryPath || '', cached: true, error: '未登录或登录态处于中间态' };
  }
  const { isAccountBusy } = await import('./scheduler.js');
  if (isAccountBusy(acc)) {
    return { accountType: meta.accountType || '', shops: meta.shops || [], shopCategoryPath: meta.shopCategoryPath || '', cached: true, error: '该账号采集中，暂不判别' };
  }
  const out = await detectAccountType(acc, opts);
  return { accountType: out.accountType, shops: out.shops, shopCategoryPath: out.shopCategoryPath || '', cached: false, error: out.error || '' };
}

// 登录成功复核：访问商家后台首页确认非登录页，写入 login-meta.json。
async function finishLogin(s) {
  return runExclusive(s, '登录复核', () => finishLoginInner(s));
}

async function finishLoginInner(s) {
  // 幂等：二维码监控与前端轮询可能同时推进登录，串行锁保证排队，此处再挡一次重复复核
  if (s.state === 'logged_in') return;
  try {
    await s.loginTab.waitForURL((u) => !isAuthPageUrl(u), { timeout: 20000 }).catch(() => {});
    await s.loginTab.goto(cfg.jdHome, { waitUntil: 'domcontentloaded', timeout: 45000 }).catch(() => {});
    await sleep(2000);
    const kw = await s.loginTab.evaluate(LOGIN_CHECK_JS).catch(() => '');
    if (kw) {
      s.state = 'failed';
      s.lastError = `登录复核发现仍处于登录页(${kw})`;
      logError(`[jdlogin] ${s.lastError}`);
      return;
    }
    s.state = 'logged_in';
    s.loginAt = new Date().toISOString();
    await clearLoginGuide(s.loginTab).catch(() => {});
    const identity = await fetchShopIdentity(s.loginTab);
    if (identity.error) {
      // 身份提取失败原因落会话与 meta，前端据 identityError 显式提示（不再静默留空）
      s.identityError = identity.error;
      logWarn(`[jdlogin] 账号 ${s.account} 店铺身份提取未取到：${identity.error}`);
      if (identity.loginLost) {
        s.state = 'failed';
        s.lastError = identity.error;
      }
    } else {
      s.identityError = '';
    }
    s.shopId = identity.shopId;
    s.merchantId = identity.merchantId;
    s.shopName = identity.shopName || '';
    s.companyName = identity.companyName || '';
    // 账号类型判别（③ 京麦首页 + ② 商智顶栏 chip）+ VC 自营店铺清单：
    // 失败不阻断登录（仅落 accountTypeError，绑定页据此提示「稍后重试刷新」）
    let accountType = '';
    let shops = [];
    let accountTypeError = '';
    let accountTypeEvidence = '';
    let shopCategoryPath = '';
    let shopCategorySource = '';
    try {
      const at = await runAccountTypeProbe(s);
      accountType = at.accountType;
      shops = at.shops || [];
      accountTypeError = at.error || '';
      accountTypeEvidence = at.evidence || '';
      shopCategoryPath = at.shopCategoryPath || '';
      shopCategorySource = at.shopCategorySource || '';
    } catch (e) {
      accountTypeError = e.message;
      logWarn(`[jdlogin] 账号 ${s.account} 账号类型判别失败（不阻断登录）：${e.message}`);
    }
    writeLoginMeta(s.account, {
      loginAt: s.loginAt,
      // ok = 京东登录态是否有效。身份提取失败但登录态有效时仍为 true（附 identityError），
      // 仅「页面被重定向回登录页」才判 false，避免把登录失效伪装成已登录。
      ok: s.state !== 'failed',
      state: s.state,
      shopId: s.shopId,
      merchantId: s.merchantId,
      shopName: s.shopName,
      companyName: s.companyName,
      identityError: s.identityError,
      accountType,
      shops,
      accountTypeEvidence,
      accountTypeAt: new Date().toISOString(),
      accountTypeError,
      shopCategoryPath,
      shopCategorySource,
      shopCategoryAt: new Date().toISOString(),
    });
    if (s.state === 'failed') {
      stopQrMonitor(s);
      return;
    }
    touchSession(s.account); // 登录成功即活动
    startKeepAliveJob(s.account); // 登录成功后注册 24h 登录态保活
    logSuccess(
      `[jdlogin] 京东登录成功 account=${s.account}` +
        (s.shopId ? ` shopId=${s.shopId}` : '（未取到店铺ID）') +
        (s.merchantId ? ` merchantId=${s.merchantId}` : ''),
    );
    // 约定（2026-09-15）：登录不再自动触发采集与报告重新分析。
    // 采集仅由「每日自动采集排期」与「用户手动触发」发起；采集入库后由
    // Go 后端编排器自动重新生成经营数据（触发点 A），无需登录侧参与。
  } catch (e) {
    s.state = 'failed';
    s.lastError = e.message;
    logError(`[jdlogin] 登录复核失败: ${e.message}`);
  }
}

// 确保账号店铺身份可用（采集前置校验的补提取通道）：
// login-meta 已有 shopId/merchantId 时直接返回；缺失时（存量账号在旧版本登录、
// 旧提取方案从未成功落盘）唤醒浏览器访问商智基本资料页补提取并回写 login-meta。
// 返回 { shopId, merchantId }（取不到均为空串，由调用方决定阻断/放行）。
export async function ensureShopId(account) {
  const meta = readLoginMeta(account) || {};
  const metaShopId = String(meta.shopId || '').trim();
  const metaMerchantId = String(meta.merchantId || '').trim();
  if (metaShopId || metaMerchantId) {
    return { shopId: metaShopId, merchantId: metaMerchantId };
  }
  const s = sessOf(account);
  if (!meta.ok || (s.state !== 'logged_in' && s.state !== 'none')) {
    return { shopId: '', merchantId: '' };
  }
  return runExclusive(s, '店铺身份补提取', async () => {
    try {
      const ctx = await ensureLoginContext(account);
      const page = await ctx.newPage();
      const identity = await fetchShopIdentity(page);
      await page.close().catch(() => {});
      if (identity.error) {
        s.identityError = identity.error;
        logWarn(`[jdlogin] 账号 ${account} 补提取店铺身份未取到：${identity.error}`);
      }
      if (identity.shopId || identity.merchantId) {
        writeLoginMeta(account, {
          ...meta,
          shopId: identity.shopId,
          merchantId: identity.merchantId,
          shopName: identity.shopName || meta.shopName || '',
          companyName: identity.companyName || meta.companyName || '',
          identityError: '',
        });
        const cur = sessOf(account);
        cur.shopId = identity.shopId;
        cur.merchantId = identity.merchantId;
        cur.shopName = identity.shopName || '';
        cur.companyName = identity.companyName || '';
        cur.identityError = '';
        touchSession(account);
        logInfo(
          `[jdlogin] 账号 ${account} 补提取店铺身份：` +
            `shopId=${identity.shopId || '-'} merchantId=${identity.merchantId || '-'}` +
            ` shopName=${identity.shopName || '-'} companyName=${identity.companyName || '-'}`,
        );
      } else if (identity.error) {
        writeLoginMeta(account, { ...meta, identityError: identity.error });
      }
      return identity;
    } catch (e) {
      logWarn(`[jdlogin] 账号 ${account} 补提取店铺身份失败: ${e.message}`);
      return { shopId: '', merchantId: '' };
    }
  });
}

// 采集前身份刷新（2026-11-05）：采集前校验发现店铺身份字段不完整（缺店铺名称，
// 或会话/磁盘均无店铺ID与商家ID）时，主动唤醒浏览器重新走一遍登录复核与身份提取，
// 与 /jd/login 同一套实现（复用磁盘登录态，失效才转扫码）。
export async function refreshShopIdentity(account) {
  const acc = assertValidAccount(String(account || '').trim());
  const s = ensureSession(acc);
  // 扫码流程进行中：不叠加第二次提取，直接返回当前状态
  if (s.state === 'waiting_scan' || s.state === 'scanned') {
    return {
      state: s.state,
      shopId: s.shopId || '',
      merchantId: s.merchantId || '',
      shopName: s.shopName || '',
      companyName: s.companyName || '',
      identityError: s.identityError || '',
    };
  }
  // 进程重启后会话为空（state=none）：先走登录校验，复用磁盘登录态并完整提取身份
  if (s.state !== 'logged_in') {
    await ensureLogin(acc).catch((e) => logWarn(`[jdlogin] 账号 ${acc} 身份刷新前登录校验失败: ${e.message}`));
    const cur = ensureSession(acc);
    return {
      state: cur.state,
      shopId: cur.shopId || '',
      merchantId: cur.merchantId || '',
      shopName: cur.shopName || '',
      companyName: cur.companyName || '',
      identityError: cur.identityError || '',
    };
  }
  // 已登录但身份字段不完整（存量 meta 缺店铺名称 / 商智页未渲染店铺ID）：现场重新提取
  return runExclusive(s, '店铺身份刷新', async () => {
    try {
      const ctx = await ensureLoginContext(acc);
      const page = await ctx.newPage();
      const identity = await fetchShopIdentity(page);
      await page.close().catch(() => {});
      const meta = readLoginMeta(acc) || {};
      s.identityError = identity.error || '';
      if (identity.shopId || identity.merchantId || identity.shopName) {
        writeLoginMeta(acc, {
          ...meta,
          shopId: identity.shopId || meta.shopId || '',
          merchantId: identity.merchantId || meta.merchantId || '',
          shopName: identity.shopName || meta.shopName || '',
          companyName: identity.companyName || meta.companyName || '',
          identityError: identity.error || '',
        });
        s.shopId = identity.shopId || s.shopId;
        s.merchantId = identity.merchantId || s.merchantId;
        s.shopName = identity.shopName || s.shopName;
        s.companyName = identity.companyName || s.companyName;
        touchSession(acc);
        logInfo(
          `[jdlogin] 账号 ${acc} 刷新店铺身份：` +
            `shopId=${s.shopId || '-'} merchantId=${s.merchantId || '-'} shopName=${s.shopName || '-'}`,
        );
      } else if (identity.error) {
        writeLoginMeta(acc, { ...meta, identityError: identity.error });
        logWarn(`[jdlogin] 账号 ${acc} 刷新店铺身份未取到：${identity.error}`);
      }
    } catch (e) {
      s.identityError = e.message;
      logWarn(`[jdlogin] 账号 ${acc} 刷新店铺身份失败: ${e.message}`);
    }
    return {
      state: s.state,
      shopId: s.shopId || '',
      merchantId: s.merchantId || '',
      shopName: s.shopName || '',
      companyName: s.companyName || '',
      identityError: s.identityError || '',
    };
  });
}

// 当前实采店铺身份（M1-3 随预检上报用）：会话优先 → login-meta 持久化值，
// 两者皆无店铺ID/商家ID时回退 ensureShopId 现场补提取（内部会把全量身份
// 写回 meta）。返回 {shopId,merchantId,shopName,companyName,accountType,shops}；
// 不唤醒浏览器的读取路径不抛错（失败字段留空，由调用方告警降级）。
export async function currentShopIdentity(account) {
  const acc = String(account || '').trim();
  const meta = readLoginMeta(acc) || {};
  const s = sessOf(acc);
  const pick = (sessVal, metaVal) => String(sessVal || '').trim() || String(metaVal || '').trim();
  let identity = {
    shopId: pick(s.shopId, meta.shopId),
    merchantId: pick(s.merchantId, meta.merchantId),
    shopName: pick(s.shopName, meta.shopName),
    companyName: pick(s.companyName, meta.companyName),
    accountType: String(meta.accountType || '').trim(),
    shops: Array.isArray(meta.shops) ? meta.shops : [],
  };
  if (!identity.shopId && !identity.merchantId && (meta.ok || s.state === 'logged_in')) {
    const extra = await ensureShopId(acc).catch(() => ({ shopId: '', merchantId: '' }));
    identity.shopId = String(extra.shopId || '').trim();
    identity.merchantId = String(extra.merchantId || '').trim();
    // 补提取可能同时带出店铺名/公司名（finishLogin/补提取会写回 meta），重新读取
    const fresh = readLoginMeta(acc) || {};
    identity.shopName = identity.shopName || String(fresh.shopName || '').trim();
    identity.companyName = identity.companyName || String(fresh.companyName || '').trim();
    identity.accountType = identity.accountType || String(fresh.accountType || '').trim();
    if (!identity.shops.length && Array.isArray(fresh.shops)) identity.shops = fresh.shops;
  }
  return identity;
}

// 存量账号店铺名称回填：login-meta 已 ok 但缺 shopName（旧版本登录落盘的元信息）
// 时，唤醒浏览器访问京麦店铺信息页补提取并回写 login-meta / 会话。
// 供 /env/create 后异步触发（不阻塞响应，登录页前端轮询补拉展示）；
// 采集运行中跳过避免 context 争用；成功一次后 meta 持久化，后续调用幂等跳过。
const backfillInFlight = new Set();

export async function backfillShopName(account) {
  const acc = String(account || '').trim();
  if (!acc || backfillInFlight.has(acc)) return;
  const meta = readLoginMeta(acc) || {};
  if (!meta.ok || String(meta.shopName || '').trim()) return; // 未登录或已有名称：无需回填
  const s = sessOf(acc);
  if (s.state !== 'logged_in' && s.state !== 'none') return; // 扫码/过期等中间态不回填
  const { isAccountBusy } = await import('./scheduler.js');
  if (isAccountBusy(acc)) return; // 采集任务运行中，避免 context 争用
  backfillInFlight.add(acc);
  try {
    return await runExclusive(s, '店铺名称回填', async () => {
      const ctx = await ensureLoginContext(acc);
      const page = await ctx.newPage();
      const identity = await fetchShopIdentity(page);
      await page.close().catch(() => {});
      if (identity.error) {
        s.identityError = identity.error;
        logWarn(`[jdlogin] 账号 ${acc} 回填店铺身份未取到：${identity.error}`);
      }
      if (identity.shopName || identity.merchantId || identity.shopId) {
        writeLoginMeta(acc, {
          ...meta,
          shopId: identity.shopId || meta.shopId || '',
          merchantId: identity.merchantId || meta.merchantId || '',
          shopName: identity.shopName || meta.shopName || '',
          companyName: identity.companyName || meta.companyName || '',
          identityError: '',
        });
        const cur = sessOf(acc);
        cur.shopId = identity.shopId || cur.shopId;
        cur.merchantId = identity.merchantId || cur.merchantId;
        cur.shopName = identity.shopName || cur.shopName;
        cur.companyName = identity.companyName || cur.companyName;
        cur.identityError = '';
        touchSession(acc);
        logInfo(
          `[jdlogin] 账号 ${acc} 回填店铺身份：` +
            `shopId=${identity.shopId || '-'} merchantId=${identity.merchantId || '-'}` +
            ` shopName=${identity.shopName || '-'} companyName=${identity.companyName || '-'}`,
        );
      } else if (identity.error) {
        writeLoginMeta(acc, { ...meta, identityError: identity.error });
      }
    });
  } catch (e) {
    logWarn(`[jdlogin] 账号 ${acc} 回填店铺名称失败: ${e.message}`);
  } finally {
    backfillInFlight.delete(acc);
  }
}

// 退出登录：关闭 context + 删除 profile。
export async function logout(account) {
  const s = sessOf(account);
  // 串行化：等正在执行的取码/回填/身份提取结束后再删 profile，
  // 否则删完目录仍有并发任务把 meta/profile 写回，登出形同失效。
  return runExclusive(s, '退出登录', async () => {
    const acc = s.account;
    stopQrMonitor(s);
    await closeContext(s);
    resetSession(acc);
    if (acc) {
      removeAccountDir(acc);
      logInfo(`[jdlogin] 已退出京东登录并清理 profile: ${acc}`);
    }
    return { state: s.state };
  });
}

// 登录状态导出 / 导入（跨设备迁移登录态，免重复扫码）
// ---------------------------------------------------------------------

// 导出当前账号登录态（Playwright storageState：cookies + 各 origin 的 localStorage）。
// 浏览器未运行时自动拉起：磁盘 profile 本身就是登录态来源，拉起后 storageState 即含全部凭证。
export async function exportJdState(account) {
  const acc = assertValidAccount(String(account || activeAccount()));
  const s = ensureSession(acc);
  if (!s.ctx) {
    logInfo(`[jdlogin] 导出登录态：浏览器未运行，自动拉起（account=${acc}）`);
    await ensureLoginContext(acc);
  }
  const state = await s.ctx.storageState();
  logInfo(
    `[jdlogin] 导出登录态（account=${acc}）：cookies=${state.cookies?.length || 0}，` +
      `origins=${state.origins?.length || 0}`,
  );
  return {
    type: 'dn-jd-login-state',
    version: 1,
    exportedAt: new Date().toISOString(),
    account: acc,
    state, // { cookies: [...], origins: [{ origin, localStorage: [{ name, value }] }] }
  };
}

// 导入登录态：把另一台设备导出的 storageState 注入本机持久化 context
// （cookies 直接 addCookies；origins 的 localStorage 逐域写入），随后打开京东首页
// 做页面级校验，命中登录态则复用 finishLoginInner 提取店铺身份（与免扫码复用同构）。
// 校验失败不自动弹扫码窗口，仅返回 loggedIn=false 由用户决定下一步。
export async function importJdState(account, payload) {
  if (!payload || payload.type !== 'dn-jd-login-state' || !payload.state) {
    throw new Error('文件格式不正确：不是本客户端导出的登录状态文件');
  }
  const state = payload.state;
  if (!Array.isArray(state.cookies)) {
    throw new Error('登录状态文件内容不完整（缺少 cookies）');
  }
  const acc = assertValidAccount(String(account || activeAccount()));
  const s = ensureSession(acc);
  return runExclusive(s, '登录态导入', async () => {
    await ensureLiveContext(acc);
    startKeepAliveJob(acc);
    try {
      if (state.cookies.length) await s.ctx.addCookies(state.cookies);
    } catch (e) {
      throw new Error(`写入 cookies 失败：${e.message}`);
    }
    // localStorage 必须在对应 origin 的页面上写入（逐域 best effort，失败跳过不阻断）
    let originsApplied = 0;
    for (const o of state.origins || []) {
      if (!o?.origin || !Array.isArray(o.localStorage) || !o.localStorage.length) continue;
      const page = await s.ctx.newPage();
      try {
        await page.goto(o.origin, { waitUntil: 'domcontentloaded', timeout: 30000 });
        await page.evaluate((items) => {
          for (const it of items) {
            try { localStorage.setItem(it.name, it.value); } catch {}
          }
        }, o.localStorage);
        originsApplied += 1;
      } catch (e) {
        logWarn(`[jdlogin] 导入 localStorage 跳过 ${o.origin}: ${e.message}`);
      } finally {
        await page.close().catch(() => {});
      }
    }
    logInfo(
      `[jdlogin] 导入登录态完成（account=${acc}）：cookies=${state.cookies.length}，origins=${originsApplied}`,
    );
    // 页面级校验（与 ensureLogin 同口径：打开商家后台首页，命中登录表单特征即失效）
    let valid = false;
    const page = await s.ctx.newPage();
    try {
      await page.goto(cfg.jdHome, { waitUntil: 'domcontentloaded', timeout: 45000 });
      await sleep(1500);
      valid = !(await page.evaluate(LOGIN_CHECK_JS).catch(() => '检测异常'));
    } catch (e) {
      logWarn(`[jdlogin] 导入后登录校验导航失败: ${e.message}`);
    }
    const base = {
      imported: true,
      cookies: state.cookies.length,
      origins: originsApplied,
    };
    if (valid) {
      // 登录态有效：复用登录复核 + 店铺身份提取（与免扫码复用完全同构）
      s.loginTab = page;
      try {
        await finishLoginInner(s);
      } catch (e) {
        logWarn(`[jdlogin] 导入后身份提取失败（登录态本身有效）: ${e.message}`);
      }
      if (s.state === 'logged_in') {
        return { ...base, loggedIn: true, shopName: s.shopName || '', merchantId: s.merchantId || '' };
      }
      s.loginTab = null;
    }
    await page.close().catch(() => {});
    return { ...base, loggedIn: false };
  });
}

// 切换当前环境（账号）：确保目标会话存在并激活，不关闭其它账号会话。
export async function switchAccount(account) {
  const safe = assertValidAccount(account);
  if (!loginContext(safe)) {
    // 仅首次访问建 profile 目录，不自动启动浏览器
    const dir = accountDir(safe);
    fs.mkdirSync(dir, { recursive: true });
  }
  const s = ensureSession(safe);
  const meta = readLoginMeta(safe) || {};
  const needsScan = !meta.ok;
  logInfo(
    `[jdlogin] 已激活环境 account=${safe}` +
      (needsScan ? '（无持久化登录态，需扫码）' : '（已具备持久化登录态，可直接采集）'),
  );
  return { state: s.state, account: safe, changed: false, needsScan };
}

// 兼容导出：全局忙判断钩子（管理端调试场景曾用）。改造后由 scheduler 判断，
// 这里保留空实现以免 server.js import 报错。
export function setBusyHook(/* fn */) {
  /* 兼容：已由 scheduler.isAccountBusy 替代 */
}

// 兼容导出：调试 tab 信息（管理端旧的 status 展示用，保留空结构）。
export function debugPageInfo() {
  return { active: false, url: '', title: '' };
}

// 兼容导出：无参保活（服务启动时为所有已登录会话统一注册保活定时器）。
// 修复说明：旧实现读 globalThis.__sessionsModule（从未被赋值）导致保活从未注册，
// 现直接遍历 sessions 注册表；空闲休眠后浏览器进程关闭，保活定时器随休眠清除，
// 唤醒（ensureLiveContext/ensureLoginContext 重建 context）时按需重注册。
export function startKeepAliveAll() {
  for (const s of allSessions()) {
    if (s.ctx && s.state === 'logged_in') startKeepAliveJob(s.account);
  }
}

// 登录态失效联动（relogin 最小闭环）：空闲态自动拉起登录页产码并上报。
// 幂等：仅在 logged_in/expired → expired 转变时产码上报一次。
export async function handleLoginExpired(account, reason = '') {
  const s = sessOf(account);
  s.state = 'expired';
  s.lastError = reason || '登录态已失效，需重新扫码';
  const { isAccountBusy } = await import('./scheduler.js');
  const busy = isAccountBusy(s.account);
  if (busy) {
    logWarn(`[jdlogin] ${s.lastError}（该账号采集中/排队中，不自动产码，仅标记失效）`);
  } else {
    try {
      logWarn(`[jdlogin] ${s.lastError}，空闲态自动拉起登录页产出二维码...`);
      const r = await startLogin(s.account);
      if (r.qrBase64) {
        s.state = 'waiting_scan';
        const { reportNeedsLogin } = await import('./registry.js');
        await reportNeedsLogin({ accountId: s.account, merchantId: s.account, reason, qrBase64: r.qrBase64 });
        return;
      }
    } catch (e) {
      logWarn(`[jdlogin] 自动产出二维码失败: ${e.message}`);
    }
  }
}

// 登录态保活：每 24h 静默访问商家后台首页复核；失效置 expired 提示重扫。
// 保活定时器随 context 生命周期：休眠时清除（hibernateSession），唤醒时重注册
//（ensureLoginContext），回调内 ctx 缺失时自跳过，三重防护避免空转。
export function startKeepAliveJob(account) {
  const s = sessOf(account);
  if (s.keepAliveTimer) return;
  s.keepAliveTimer = setInterval(async () => {
    if (!s.ctx || s.state !== 'logged_in') return;
    try {
      const page = await s.ctx.newPage();
      await page.goto(cfg.jdHome, { waitUntil: 'domcontentloaded', timeout: 45000 }).catch(() => {});
      await sleep(1500);
      const kw = await page.evaluate(LOGIN_CHECK_JS).catch(() => '');
      await page.close().catch(() => {});
      if (kw) {
        logWarn(`[jdlogin] 登录态已失效(${kw})，触发 relogin 联动`);
        await handleLoginExpired(s.account, `登录态已失效(${kw})，需重新扫码`);
      } else {
        touchSession(s.account); // 复核通过即活动：重置空闲计时
        logInfo('[jdlogin] 登录态保活复核通过');
      }
    } catch (e) {
      logWarn(`[jdlogin] 保活复核异常: ${e.message}`);
    }
  }, 24 * 3600 * 1000);
}

// 空闲休眠：关闭该账号浏览器进程释放内存；profile 目录（cookie/localStorage 已
// 落盘）与登录状态标记保留，下次采集/登录任务经 ensureLiveContext 自动唤醒重建。
// 仅在无任务且非扫码流程中被调度调用（见 scheduler.startHibernateSweeper）。
export async function hibernateSession(account) {
  const s = sessOf(account);
  if (!s || !s.ctx) return false;
  // 串行化：避免在扫码取码/身份提取进行中关闭 context（会造成取码失败与状态错乱）
  return runExclusive(s, '空闲休眠', async () => {
    try {
      if (s.keepAliveTimer) {
        clearInterval(s.keepAliveTimer);
        s.keepAliveTimer = null;
      }
      await closeContext(s);
      s.hibernatedAt = new Date().toISOString();
      logInfo(
        `[jdlogin] 账号 ${account} 浏览器空闲休眠：已关闭浏览器进程释放资源` +
          `（profile 登录态保留，空闲自 ${new Date(s.lastActivityAt).toISOString()} 起）`,
      );
      return true;
    } catch (e) {
      logWarn(`[jdlogin] 账号 ${account} 空闲休眠关闭浏览器异常: ${e.message}`);
      return false;
    }
  });
}

// 运行时切换浏览器模式：关闭全部会话 context 并复位登录状态（保留 profile 目录）。
export async function closeSessionForModeChange() {
  for (const s of allSessions()) {
    await runExclusive(s, '切换运行模式', async () => {
      stopQrMonitor(s);
      await closeContext(s);
      if (s.state !== 'none') {
        s.state = 'none';
        logInfo('[jdlogin] 已关闭浏览器会话并复位登录状态（切换运行模式后需重新扫码登录）');
      }
    });
  }
}

async function closeContext(s) {
  if (!s) return;
  try {
    if (s.loginTab && !s.loginTab.isClosed()) await s.loginTab.close();
  } catch (e) {}
  try {
    if (s.debugPage && !s.debugPage.isClosed()) await s.debugPage.close();
  } catch (e) {}
  try {
    if (s.ctx) await s.ctx.close();
  } catch (e) {
    // 不能静默：close 失败意味着 Chromium 进程可能仍持有 profile 目录锁，
    // 登记标记，由下次启动时的残留进程清理兜底（见 launchPersistentContextSafe）。
    s.ctxCloseFailed = true;
    logWarn(`[jdlogin] 账号 ${s.account} 关闭浏览器 context 异常（已登记，启动前将清理残留进程）: ${e.message}`);
  }
  s.ctx = null;
  s.loginTab = null;
  s.debugPage = null;
}

// ---------------------------------------------------------------------
// 浏览器调试能力（按当前活跃账号会话）
// ---------------------------------------------------------------------

// 当前应使用的 profile 目录：有活跃会话用其账号目录，否则回退 .debug。
function activeProfileDir(s) {
  return s.account && s.account !== '__active__' ? accountDir(s.account) : accountDir('.debug');
}

let ctxLaunching = null;
async function ensureDebugCtx(s) {
  if (s.ctx) return;
  if (!s.ctxLaunching) {
    s.ctxLaunching = (async () => {
      const dir = activeProfileDir(s);
      fs.mkdirSync(dir, { recursive: true });
      const opts = {
        headless: runtime.headless,
        locale: 'zh-CN',
        timezoneId: 'Asia/Shanghai',
        userAgent: BROWSER_UA,
        viewport: { width: 1440, height: 900 },
        args: ['--disable-blink-features=AutomationControlled'],
      };
      // 有头模式在 Linux 服务器上走 xvfb 虚拟显示（DISPLAY=:99）；
      // Windows 客户端无需该环境变量，注入反而多余（Chromium 会忽略，但保持语义清晰）。
      if (!runtime.headless && process.platform === 'linux') {
        opts.env = { ...process.env, DISPLAY: ':99' };
      }
      // 上次关闭失败时先清残留进程，避免 profile 目录锁被上一个 Chromium 占住
      if (s.ctxCloseFailed) killStaleProfileProcesses(dir);
      s.ctx = await launchPersistentContextSafe(dir, opts, `账号 ${s.account}（采集唤醒）`);
      s.ctxCloseFailed = false;
      s.debugPage = null;
      // 采集唤醒路径同样需要抹除 webdriver 标记（API 探测/采集页面会读取该属性）
      await applyStealth(s.ctx);
    })().finally(() => {
      s.ctxLaunching = null;
    });
  }
  await s.ctxLaunching;
}

// 供采集执行器按账号复用登录态；若会话未启动（或空闲休眠中）则自动拉起持久化 context。
export async function ensureLoginContext(account) {
  const s = sessOf(account);
  if (s.ctx) return s.ctx;
  if (s.hibernatedAt) {
    logInfo(`[jdlogin] 账号 ${account} 浏览器处于空闲休眠，唤醒重建持久化 context...`);
  } else {
    logInfo(`[jdlogin] 浏览器会话不存在，自动启动持久化 context（account=${s.account}）...`);
  }
  await ensureDebugCtx(s);
  touchSession(s.account); // 唤醒即活动：重置空闲计时、清除休眠标记
  startKeepAliveJob(s.account); // 保活定时器随 context 生命周期重注册
  return s.ctx;
}

// 采集入口专用：返回「存活」的浏览器 context。上一任务结束后浏览器可能已崩溃/
// 被杀（或长任务后 context 失联），会话里残留的已关闭 ctx 引用会让 newPage 直接
// 报 "Target page, context or browser has been closed"（实测连续两次手动采集时
// 出现过）。此处先做活性探测（试开空白页），失效则清掉引用并重建持久化 context。
export async function ensureLiveContext(account) {
  const s = sessOf(account);
  if (s.ctx) {
    try {
      const probe = await s.ctx.newPage();
      await probe.close().catch(() => {});
      touchSession(s.account); // 任务开始即活动：重置空闲计时
      return s.ctx;
    } catch (e) {
      logWarn(`[jdlogin] 账号 ${account} 浏览器会话已失效（${e.message}），重建会话...`);
      await closeContext(s);
    }
  }
  return ensureLoginContext(account);
}

async function shotDebug(s, page) {
  if (!page || page.isClosed()) return null;
  try {
    const buf = await page.screenshot({ type: 'jpeg', quality: 48 });
    return buf.toString('base64');
  } catch (e) {
    return null;
  }
}

// 全页渐进滚动扫描：触发 IntersectionObserver 懒加载（商智等后台页视口外板块滚到才挂载）。
// 策略：按 80% 视口步进下滚，每步等待内容增长（scrollHeight / innerText 任一增长即继续），
// 到底且连续 2 步无增长则提前结束；整体 20s 兜底、80 步上限；结束后回顶并等待内容再稳。
// 若 window 不可滚（sh<=ih，某些后台页用内部容器滚动），自动找最大可滚容器执行同样扫描。
export async function scrollPageForLazyLoad(page, opts = {}) {
  const maxMs = opts.maxMs || 20000;
  const stepMs = opts.stepMs || 350;
  const metric = () =>
    page
      .evaluate(() => {
        const d = document.scrollingElement || document.documentElement;
        return {
          sh: d ? d.scrollHeight : 0,
          y: d ? d.scrollTop : 0,
          ih: window.innerHeight,
          len: document.body ? document.body.innerText.length : 0,
        };
      })
      .catch(() => null);
  let m = await metric();
  if (!m || !m.sh) return { scrolled: false, steps: 0 };

  // window 可滚则滚 window；否则定位最大的内部滚动容器（只此一次判定）
  const useContainer = m.sh <= m.ih + 10;
  if (useContainer) {
    const found = await page
      .evaluate(() => {
        let best = null;
        let bestH = 0;
        for (const el of document.querySelectorAll('div,main,section')) {
          const st = getComputedStyle(el);
          if (
            (st.overflowY === 'auto' || st.overflowY === 'scroll') &&
            el.scrollHeight > el.clientHeight + 200 &&
            el.clientHeight > bestH
          ) {
            bestH = el.clientHeight;
            best = el;
          }
        }
        if (best) {
          window.__dnxScroller = best;
          return true;
        }
        return false;
      })
      .catch(() => false);
    if (!found) return { scrolled: false, steps: 0 };
  }

  const stepFn = useContainer
    ? () =>
        page
          .evaluate(() => {
            const el = window.__dnxScroller;
            if (!el) return false;
            el.scrollTop = el.scrollTop + Math.max(300, Math.floor(el.clientHeight * 0.8));
            return true;
          })
          .catch(() => false)
    : () =>
        page
          .evaluate(() => {
            const d = document.scrollingElement || document.documentElement;
            window.scrollTo(0, (d ? d.scrollTop : 0) + Math.max(300, Math.floor(window.innerHeight * 0.8)));
            return true;
          })
          .catch(() => false);

  const start = Date.now();
  let idleHits = 0;
  let steps = 0;
  while (Date.now() - start < maxMs) {
    steps++;
    if (steps > 80) break;
    await stepFn();
    await sleep(stepMs);
    const cur = await metric();
    if (!cur) break;
    const grew = cur.sh > m.sh + 2 || cur.len > m.len + 10;
    const atBottom = useContainer
      ? true
      : cur.y + cur.ih >= cur.sh - 4;
    if (!grew && atBottom) {
      idleHits++;
      if (idleHits >= 2) break;
    } else {
      idleHits = 0;
    }
    m = cur;
  }
  // 回顶：恢复视口初始状态（截图可见首屏），并给懒加载板块的异步渲染一点落地时间
  await page
    .evaluate(() => {
      const d = document.scrollingElement || document.documentElement;
      if (d) d.scrollTop = 0;
      const el = window.__dnxScroller;
      if (el) el.scrollTop = 0;
    })
    .catch(() => {});
  await sleep(400);
  return { scrolled: true, steps };
}

// 打开指定 URL 并返回画面（仅允许 http/https）——作用于当前活跃账号会话。
export async function navigateDebug(account, url) {
  if (!url || !/^https?:\/\//i.test(url)) throw new Error('仅支持 http / https 开头的 URL');
  const s = sessOf(account);
  await ensureDebugCtx(s);
  touchSession(s.account); // 管理端调试即活动：防止调试操作中被打入休眠
  try {
    if (s.debugPage && !s.debugPage.isClosed()) await s.debugPage.close();
  } catch (e) {}
  s.debugPage = await s.ctx.newPage();
  await s.debugPage.goto(url, { waitUntil: 'domcontentloaded', timeout: 45000 });
  // 等主资源加载完成（load 事件，15s 兜底跳过避免挂死）
  await s.debugPage.waitForLoadState('load', { timeout: 15000 }).catch(() => {});
  // 动态内容落地判定：innerText 长度连续 2 次采样（间隔 700ms）一致且非空才认为就绪；
  // 重动态页（京东等异步商品数据/懒加载）最长等 12s，静稳页约 1.4s 即通过
  {
    const settleStart = Date.now();
    let lastLen = -1;
    let stableHits = 0;
    while (Date.now() - settleStart < 12000) {
      await sleep(700);
      const len = await s.debugPage
        .evaluate(() => (document.body ? document.body.innerText.length : 0))
        .catch(() => 0);
      if (len > 0 && len === lastLen) {
        stableHits++;
        if (stableHits >= 2) break;
      } else {
        stableHits = 0;
        lastLen = len;
      }
    }
  }
  // 全页渐进滚动扫描：触发视口外懒加载板块挂载（商智 home 等），否则采集会缺尾部内容
  await scrollPageForLazyLoad(s.debugPage).catch(() => {});
  // 滚动后内容再稳：懒加载板块异步渲染，最长再等 6s
  {
    const settleStart = Date.now();
    let lastLen = -1;
    let stableHits = 0;
    while (Date.now() - settleStart < 6000) {
      await sleep(700);
      const len = await s.debugPage
        .evaluate(() => (document.body ? document.body.innerText.length : 0))
        .catch(() => 0);
      if (len > 0 && len === lastLen) {
        stableHits++;
        if (stableHits >= 2) break;
      } else {
        stableHits = 0;
        lastLen = len;
      }
    }
  }
  const pageUrl = s.debugPage.url();
  const title = await s.debugPage.title().catch(() => '');
  return { url: pageUrl, title, png: await shotDebug(s, s.debugPage) };
}

// 截取当前调试 tab 画面
export async function screenshotDebug(account) {
  const s = sessOf(account);
  if (!s.debugPage || s.debugPage.isClosed()) return { png: null, active: false };
  touchSession(s.account); // 调试查看即活动
  return { png: await shotDebug(s, s.debugPage), active: true };
}

// 在调试 tab 上同步点击（坐标为视口像素）
export async function clickDebug(account, x, y) {
  const s = sessOf(account);
  if (!s.debugPage || s.debugPage.isClosed()) {
    throw new Error('尚无调试页面，请先在「浏览器实时调试」输入 URL 访问');
  }
  touchSession(s.account); // 调试交互即活动
  await s.debugPage.mouse.click(x, y);
  await sleep(700);
  return await snapDebug(s);
}

// 调试 tab 执行浏览器控制动作：back / forward / reload
export async function controlDebug(account, action) {
  const s = sessOf(account);
  if (!s.debugPage || s.debugPage.isClosed()) {
    throw new Error('尚无调试页面，请先在「浏览器实时调试」输入 URL 访问');
  }
  const opts = { waitUntil: 'domcontentloaded', timeout: 45000 };
  if (action === 'back') {
    await s.debugPage.goBack(opts).catch(() => {});
  } else if (action === 'forward') {
    await s.debugPage.goForward(opts).catch(() => {});
  } else if (action === 'reload') {
    await s.debugPage.reload(opts);
  } else {
    throw new Error('不支持的控制动作: ' + action);
  }
  await sleep(700);
  return await snapDebug(s);
}

// 截取调试 tab 当前 URL + 标题 + 画面
async function snapDebug(s) {
  const pageUrl = s.debugPage.url();
  const title = await s.debugPage.title().catch(() => '');
  const png = await shotDebug(s, s.debugPage);
  return { url: pageUrl, title, png };
}