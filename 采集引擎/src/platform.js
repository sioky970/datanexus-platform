// =====================================================================
// platform.js 平台后端客户端
// ---------------------------------------------------------------------
// 与 Go 平台后端（:8080）交互：商家账密登录、解包 {code,msg,data}、
// token 过期自动重登、瞬时错误重试。上报函数供 report.js / collector.js 使用。
// =====================================================================

import { cfg } from './config.js';
import { platform, admin } from './state.js';
import { isTransientHttpError, isTokenError, sleep, logInfo, logWarn, logError, logSuccess } from './util.js';

// 解包平台响应：{code,msg,data}；code!==20000 视为错误
export function unwrap(json, statusText) {
  if (!json || typeof json !== 'object' || json.code !== 20000) {
    const msg = (json && json.msg) || `平台返回异常(${statusText || ''})`;
    const err = new Error(msg);
    err.code = (json && json.code) || -1;
    throw err;
  }
  return json.data;
}

// 解包惯例统一；admin:true 时使用 admin token，否则使用商家 token
const tokenFor = (adminReq) => (adminReq ? admin : platform);

// 平台 HTTP 请求（自动带 token、解包、瞬时错误重试）。admin:true 走 admin 受信任接口
export async function platformRequest(path, { method = 'GET', body, retries = 3, admin: adminReq = false } = {}) {
  let lastErr;
  for (let attempt = 1; attempt <= retries; attempt++) {
    try {
      const t = tokenFor(adminReq).token;
      const headers = { 'Content-Type': 'application/json' };
      if (t) headers.Authorization = `Bearer ${t}`;
      const resp = await fetch(cfg.platformBase + path, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: AbortSignal.timeout(300000), // 长任务（汇总分析）允许 5 分钟
      });
      const json = await resp.json().catch(() => null);
      return unwrap(json, String(resp.status));
    } catch (e) {
      const transient = isTransientHttpError(e);
      const tokenIssue = isTokenError(e);
      if (tokenIssue) {
        logWarn(`[platform] ${path} token 校验失败，重新登录后重试: ${e.message}`);
        if (adminReq) {
          await ensureAdminToken(true);
        } else {
          await ensurePlatformToken(true);
        }
      } else if (!transient) {
        throw e;
      } else {
        lastErr = e;
        logWarn(`[platform] ${path} 瞬时错误（第 ${attempt} 次）: ${e.message}`);
        await sleep(600 * attempt);
      }
    }
  }
  throw lastErr || new Error(`platform request failed: ${path}`);
}

// 商家账密登录，换取 Bearer token；force=true 强制重登
export async function ensurePlatformToken(force = false) {
  if (!force && platform.token) return;
  if (!cfg.platformUsername || !cfg.platformPassword) {
    throw new Error('未配置 PLATFORM_USERNAME/PLATFORM_PASSWORD，无法获取平台 token');
  }
  logInfo('[platform] 正在登录平台获取 token...');
  const data = await platformRequest('/api/auth/login', {
    method: 'POST',
    body: { username: cfg.platformUsername, password: cfg.platformPassword },
    retries: 1,
  });
  platform.token = data.token;
  platform.user = data.user || null;
  platform.loginAt = new Date().toISOString();
  const shopId = (data.user && data.user.primaryShopId) || '';
  logSuccess(`[platform] 登录成功 user=${data.user?.id || ''} shopId=${shopId}`);
}

// admin 账密登录，换取 Bearer token；force=true 强制重登
export async function ensureAdminToken(force = false) {
  if (!force && admin.token) return;
  if (!cfg.adminUsername || !cfg.adminPassword) {
    throw new Error('未配置 ADMIN_USERNAME/ADMIN_PASSWORD，无法以 admin 身份归属采集数据');
  }
  logInfo('[platform] 正在登录 admin 获取受信任写库 token...');
  const data = await platformRequest('/api/admin/auth/login', {
    method: 'POST',
    body: { username: cfg.adminUsername, password: cfg.adminPassword },
    retries: 1,
  });
  admin.token = data.token;
  admin.user = data.user || null;
  admin.loginAt = new Date().toISOString();
  logSuccess(`[platform] admin 登录成功 id=${data.user?.id || data.user?.username || ''}`);
}

// 校验当前 token 是否有效（/api/auth/me），失效则自动重登
export async function verifyPlatformToken() {
  try {
    const me = await platformRequest('/api/auth/me');
    if (me && me.user) platform.user = me.user;
    return true;
  } catch (e) {
    logWarn(`[platform] token 校验失败: ${e.message}，重新登录`);
    try {
      await ensurePlatformToken(true);
      return true;
    } catch (e2) {
      logError(`[platform] 重新登录失败: ${e2.message}`);
      return false;
    }
  }
}
