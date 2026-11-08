// =====================================================================
// server.js · sidecar 本地 HTTP 服务（仅监听 127.0.0.1）
// ---------------------------------------------------------------------
// 与 Tauri 主程序的通信契约（阶段 1）：
//   GET  /health            免鉴权，启动探活与安装包自检
//   GET  /status            鉴权，运行状态
//   GET  /logs?tail=200     鉴权，内存日志环
//   POST /run               鉴权，触发采集（异步；轮询 /run/status 取进度与结果）
//   GET  /run/status        鉴权，采集运行状态（busy / 引擎进度 / 最近一次结果）
//   POST /jd/login          鉴权，发起京东扫码登录（真窗口；登录态与 WebView2 隔离）
//   GET  /jd/login-status   鉴权，轮询京东扫码登录结果
//   GET  /jd/status         鉴权，京东会话/登录态状态
//   POST /category/probe    鉴权，触发商智类目（品类）枚举（异步；轮询 /category/status）
//   GET  /category/status   鉴权，类目枚举状态（state/permission/level1/level2/level3）
//   POST /token             鉴权，推送最新平台商户 token（主程序刷新后调用）
//   POST /shutdown          鉴权，优雅退出
//
// 开发模式（SIDECAR_DEV=1）额外注册内置浏览器调试通道 /browser/*（见 browser.js）：
//   GET  /browser/status            会话/登录态/调试页状态
//   POST /browser/login             发起真窗口扫码登录
//   GET  /browser/login-status      轮询登录状态机
//   POST /browser/goto {url}        打开页面（可 ?save=1 落盘截图）
//   GET  /browser/shot              截当前调试页
//   GET  /browser/dom              精简 DOM（?save=1 落盘 txt）
//   GET  /browser/text              页面可见文本
//   GET  /browser/tabs              标签页列表
//   POST /browser/eval {script}     执行任意 JS
//   POST /browser/click {x,y}       坐标点击
//   POST /browser/control {action}  back / forward / reload
//   POST /browser/close             关闭会话并清理 profile
//
// 除 /health 外所有接口必须携带请求头 `x-sidecar-token`，其值为主程序
// 生成并注入的 SIDECAR_TOKEN，用于防止本机其他程序调用。
// 采集引擎在**实际调用时才惰性加载**，避免未安装 Playwright 时 sidecar 无法启动。
// =====================================================================

import http from 'node:http';
import { cfg, APP_VERSION } from './config.js';
import { handleBrowserRequest } from './browser.js';
import { logError, logInfo, logSuccess, logWarn, tailLogs } from './log.js';

const state = {
  startedAt: new Date().toISOString(),
  busy: false,
  jobsAccepted: 0,
  lastRun: null,
};

// 行业类目人工引导的取消标记（POST /jd/industry-category/cancel 置位）
let cancelIndustryCategoryGuide = false;
// 客户端「我已选好并点击查询」的强制完成标记（POST /jd/industry-category/force 置位）
let forceIndustryCategoryConfirm = false;

function sendJson(res, code, body) {
  const text = JSON.stringify(body);
  res.writeHead(code, {
    'content-type': 'application/json; charset=utf-8',
    'content-length': Buffer.byteLength(text),
    'cache-control': 'no-store',
  });
  res.end(text);
}

function readJsonBody(req, limit = 256 * 1024) {
  return new Promise((resolve, reject) => {
    let size = 0;
    const chunks = [];
    req.on('data', (chunk) => {
      size += chunk.length;
      if (size > limit) {
        reject(new Error('请求体过大'));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf8').trim();
      if (!raw) return resolve({});
      try {
        resolve(JSON.parse(raw));
      } catch {
        reject(new Error('请求体不是合法 JSON'));
      }
    });
    req.on('error', reject);
  });
}

export function createServer({ onShutdown } = {}) {
  return http.createServer(async (req, res) => {
    const url = new URL(req.url || '/', 'http://127.0.0.1');
    const route = `${req.method} ${url.pathname}`;

    // 免鉴权：仅暴露最少的探活信息
    if (route === 'GET /health') {
      return sendJson(res, 200, {
        status: 'ok',
        app: 'playwright-sidecar',
        version: APP_VERSION,
        pid: process.pid,
        headless: cfg.headless,
        profilesDir: cfg.profilesDir,
      });
    }

    const token = req.headers['x-sidecar-token'];
    if (!cfg.token || token !== cfg.token) {
      return sendJson(res, 401, { ok: false, error: 'unauthorized' });
    }

    try {
      // ── 京东登录（常驻，非 dev 也启用） ──
      // 采集引擎走 sidecar 自己的 Playwright Chromium，登录态与 WebView2 物理隔离。
      // 2026-10-01 起走 ensureLogin：优先复用磁盘持久化登录态（免扫码免打扰），
      // 仅登录态真正失效时才弹真窗口扫码，保证「一次扫码长期可用」。
      if (route === 'POST /jd/login') {
        const { ensureLogin } = await import('../engine/jdlogin.js');
        logInfo(`[jd] 发起京东登录（先校验复用磁盘登录态），账号=${cfg.jdAccount}`);
        const r = await ensureLogin(cfg.jdAccount);
        if (r.state === 'waiting_scan' || r.state === 'scanned') {
          logInfo('[jd] 登录态已失效或扫码流程进行中，真窗口二维码待扫');
        }
        return sendJson(res, 200, {
          ok: true,
          data: { state: r.state, reused: !!r.reused, qrReady: !!r.qrBase64, shopName: r.shopName || '' },
        });
      }
      if (route === 'GET /jd/login-status') {
        const { pollLoginStatus } = await import('../engine/jdlogin.js');
        const r = await pollLoginStatus(cfg.jdAccount);
        return sendJson(res, 200, { ok: true, data: r });
      }
      if (route === 'GET /jd/status') {
        const { getSession } = await import('../engine/sessions.js');
        const { readLoginMeta } = await import('../engine/profile.js');
        // 会话内存优先，磁盘 login-meta 兜底：sidecar 重启后会话为空，
        // 但登录态与已提取的店铺身份已落盘，不能因此误报「未登录/未取到店铺身份」。
        const snap = () => {
          const s = getSession(cfg.jdAccount);
          const meta = readLoginMeta(cfg.jdAccount) || {};
          return {
            account: cfg.jdAccount,
            launched: !!(s && s.ctx),
            loginState: (s && s.state) || 'none',
            qrReady: !!(s && s.qrBase64),
            shopId: String((s && s.shopId) || meta.shopId || ''),
            merchantId: String((s && s.merchantId) || meta.merchantId || ''),
            shopName: String((s && s.shopName) || meta.shopName || ''),
            lastError: (s && s.lastError) || '',
          };
        };
        const data = snap();
        // refresh=1（采集前校验专用）：店铺名称缺失，或店铺ID/商家ID 全缺时，
        // 主动唤醒浏览器重新走登录复核与身份提取（复用磁盘登录态，失效才转扫码）。
        if (url.searchParams.get('refresh') === '1' && (!data.shopName || (!data.shopId && !data.merchantId))) {
          const meta = readLoginMeta(cfg.jdAccount) || {};
          if (data.loginState === 'logged_in' || meta.ok) {
            const { refreshShopIdentity } = await import('../engine/jdlogin.js');
            await refreshShopIdentity(cfg.jdAccount).catch((e) =>
              logWarn(`[jd] 店铺身份刷新失败：${e.message}`),
            );
          }
        }
        return sendJson(res, 200, { ok: true, data: snap() });
      }

      // ── 行业榜单「类目」选择（本地缓存 + 浏览器人工引导，2026-11-01） ──
      // 行业榜单页不再套用行业绑定的细分行业：类目由用户在本机选择一次并缓存，
      // 后续采集直接沿用；缓存为空时客户端弹窗确认后调用 guide，在商智页面绘制
      // 文字 + 气泡指引，等用户选类目并点「查询」后落盘。
      if (route === 'GET /jd/industry-category') {
        const { readIndustryCategory } = await import('../engine/industry_category.js');
        const info = readIndustryCategory(cfg.jdAccount);
        return sendJson(res, 200, {
          ok: true,
          data: info
            ? { cached: true, category: info.category, categoryPath: info.categoryPath, savedAt: info.savedAt }
            : { cached: false, category: '', categoryPath: '', savedAt: '' },
        });
      }
      if (route === 'POST /jd/industry-category/guide') {
        let body = {};
        try {
          body = await readJsonBody(req);
        } catch (e) {
          return sendJson(res, 400, { ok: false, error: e.message });
        }
        const { ensureLoginContext, navigateDebug, getLoginSession } = await import('../engine/jdlogin.js');
        const inc = await import('../engine/industry_category.js');
        cancelIndustryCategoryGuide = false;
        forceIndustryCategoryConfirm = false;
        try {
          await ensureLoginContext(cfg.jdAccount);
          await navigateDebug(cfg.jdAccount, inc.INDUSTRY_TOP_URL);
          const s = getLoginSession(cfg.jdAccount);
          const page = s && s.debugPage;
          if (!page || page.isClosed()) throw new Error('浏览器页面未就绪，请稍后重试');
          logInfo('[industry-category] 已打开行业榜单页，等待用户选择类目并点击查询');
          const r = await inc.guideIndustryCategory(page, {
            timeoutMs: Number(body.timeoutMs || 300000),
            isCancelled: () => cancelIndustryCategoryGuide,
            shouldForce: () => forceIndustryCategoryConfirm,
          });
          forceIndustryCategoryConfirm = false;
          if (!r.ok) {
            const msg =
              r.reason === 'cancelled'
                ? '已取消类目选择'
                : r.reason === 'no_category'
                  ? '页面上还没有选择类目，请选择后再点「我已选好」'
                  : r.reason === 'timeout'
                    ? '等待类目选择超时，请重试'
                    : `未完成类目选择（${r.reason || 'unknown'}）`;
            return sendJson(res, 200, { ok: false, error: msg, data: r });
          }
          const saved = inc.writeIndustryCategory(cfg.jdAccount, r.category, r.categoryPath);
          logInfo(`[industry-category] 已保存行业榜单类目：${saved.categoryPath}`);
          return sendJson(res, 200, { ok: true, data: saved });
        } catch (e) {
          return sendJson(res, 400, { ok: false, error: e.message });
        }
      }
      if (route === 'POST /jd/industry-category/cancel') {
        cancelIndustryCategoryGuide = true;
        return sendJson(res, 200, { ok: true, data: { cancelled: true } });
      }
      if (route === 'POST /jd/industry-category/force') {
        forceIndustryCategoryConfirm = true;
        return sendJson(res, 200, { ok: true, data: { forced: true } });
      }

      // ── 登录状态导出 / 导入（跨设备迁移京东登录态，免重复扫码） ──
      // 导出：storageState（cookies + origins localStorage）打包为带版本标记的 JSON；
      // 导入：注入本机持久化 context 后页面级校验，命中登录态直接完成身份提取。
      if (route === 'GET /jd/session/export') {
        const { exportJdState } = await import('../engine/jdlogin.js');
        const r = await exportJdState(cfg.jdAccount);
        logInfo(`[jd] 登录态导出完成 account=${cfg.jdAccount}`);
        return sendJson(res, 200, { ok: true, data: r });
      }
      if (route === 'POST /jd/session/import') {
        const body = await readJsonBody(req);
        const { importJdState } = await import('../engine/jdlogin.js');
        logInfo(`[jd] 收到登录态导入请求 account=${cfg.jdAccount}`);
        const r = await importJdState(cfg.jdAccount, body);
        return sendJson(res, 200, { ok: true, data: r });
      }

      // ── 商智类目（品类）枚举：供客户端「细分行业选择」使用（常驻） ──
      // 复用采集引擎 category_probe.js（与服务端无头方案同一份真源）：
      // 遍历商智「行业大盘」页类目级联，取一级/二级/三级类目供用户级联选择。
      // 异步受理：完整三级遍历可达数分钟，调用方轮询 /category/status。
      if (route === 'POST /category/probe') {
        const body = await readJsonBody(req);
        const { startEnrich } = await import('../engine/category_probe.js');
        const r = startEnrich(cfg.jdAccount, { force: body.force === true });
        logInfo(
          `[category] 收到类目枚举请求 account=${cfg.jdAccount} force=${body.force === true}` +
            `${r.cached ? '（命中缓存）' : r.busy ? '（已有枚举在进行中）' : ''}`,
        );
        return sendJson(res, 200, { ok: true, data: r });
      }
      if (route === 'GET /category/status') {
        const { getEnrichState } = await import('../engine/category_probe.js');
        return sendJson(res, 200, { ok: true, data: getEnrichState(cfg.jdAccount) });
      }

      // 浏览器调试通道：/browser/* 完整能力仅开发模式（SIDECAR_DEV=1）时存在；
      // 「采集流程编辑器」所需的只读浏览 + 日期过滤常驻可用（2026-10-10 / 10-14）
      const readonlyBrowserRoutes = [
        'POST /browser/goto',
        'GET /browser/text',
        'GET /browser/shot',
        'POST /browser/date-filter',
      ];
      if ((cfg.dev || readonlyBrowserRoutes.includes(route)) && url.pathname.startsWith('/browser/')) {
        const body = req.method === 'POST' ? await readJsonBody(req) : {};
        const handled = await handleBrowserRequest({ route, url, body, res, sendJson });
        if (handled) return undefined;
      }

      if (route === 'GET /status') {
        return sendJson(res, 200, {
          ok: true,
          data: {
            ...state,
            version: APP_VERSION,
            pid: process.pid,
            uptimeSec: Math.floor(process.uptime()),
          },
        });
      }

      if (route === 'GET /logs') {
        const tail = Number(url.searchParams.get('tail') || 200);
        return sendJson(res, 200, { ok: true, data: tailLogs(tail) });
      }

      // 触发一次采集。异步执行：一次采集需数分钟，不能让 HTTP 请求挂住；
      // 调用方轮询 GET /run/status 获取进度与结果。
      if (route === 'POST /run') {
        const body = await readJsonBody(req);
        if (state.busy) {
          return sendJson(res, 409, { ok: false, error: '已有采集任务在执行中，请稍后再试' });
        }
        // 惰性加载引擎（会引入 Playwright）
        const [{ runCollect }, { getMerchantToken }] = await Promise.all([
          import('../engine/collector.js'),
          import('../engine/platform_api.js'),
        ]);
        if (!getMerchantToken()) {
          return sendJson(res, 401, {
            ok: false,
            error: '缺少平台商户 token，请先在客户端登录平台账号后再执行采集',
          });
        }

        const flowCode = String(body.flowCode || '');
        // 触发方式（2026-11-06）：定时自动采集为 daily，手动为 manual。
        // 平台据此区分两条通道——daily 不受「每日采集次数上限」限制。
        const trigger = body.trigger === 'daily' ? 'daily' : 'manual';
        const startedAt = Date.now();
        state.busy = true;
        state.jobsAccepted += 1;
        logInfo(`[run] 开始采集 flowCode=${flowCode || '默认'} trigger=${trigger} account=${cfg.jdAccount}`);

        // 归属（merchantId/shopId）在商户通道下由服务端从 token 解析，此处无需传
        runCollect(cfg.jdAccount, flowCode, {}, trigger)
          .then((result) => {
            state.lastRun = {
              ok: true,
              startedAt: new Date(startedAt).toISOString(),
              finishedAt: new Date().toISOString(),
              elapsedSec: Math.round((Date.now() - startedAt) / 1000),
              result,
            };
            logSuccess(
              `[run] 采集完成：成功 ${result.pageSuccess}/${result.pageTotal} 页，失败 ${result.pageFailed} 页`,
            );
          })
          .catch((e) => {
            state.lastRun = {
              ok: false,
              startedAt: new Date(startedAt).toISOString(),
              finishedAt: new Date().toISOString(),
              elapsedSec: Math.round((Date.now() - startedAt) / 1000),
              error: e.message,
            };
            logError(`[run] 采集失败: ${e.message}`);
          })
          .finally(() => {
            state.busy = false;
          });

        return sendJson(res, 200, { ok: true, data: { started: true, flowCode } });
      }

      // 采集运行状态：busy + 引擎内进度 + 最近一次结果
      if (route === 'GET /run/status') {
        let progress = null;
        try {
          const { getCollectProgress } = await import('../engine/collector.js');
          progress = getCollectProgress(cfg.jdAccount) || null;
        } catch {
          progress = null;
        }
        return sendJson(res, 200, {
          ok: true,
          data: { busy: state.busy, progress, lastRun: state.lastRun },
        });
      }

      // 平台商户 token 推送：Tauri 主程序刷新 token 后调用，使采集侧始终用最新凭据
      if (route === 'POST /token') {
        const body = await readJsonBody(req);
        const token = String(body.token || '').trim();
        if (!token) {
          return sendJson(res, 400, { ok: false, error: '缺少 token' });
        }
        const { setMerchantToken } = await import('../engine/platform_api.js');
        setMerchantToken(token);
        logInfo('[token] 已更新平台商户 token');
        return sendJson(res, 200, { ok: true });
      }

      if (route === 'POST /shutdown') {
        sendJson(res, 200, { ok: true });
        logInfo('收到主程序关闭指令，sidecar 即将退出');
        if (typeof onShutdown === 'function') setTimeout(onShutdown, 50);
        return undefined;
      }

      return sendJson(res, 404, { ok: false, error: 'not found' });
    } catch (e) {
      logWarn(`处理 ${route} 失败: ${e.message}`);
      return sendJson(res, 400, { ok: false, error: e.message });
    }
  });
}
