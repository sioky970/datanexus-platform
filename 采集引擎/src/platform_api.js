// =====================================================================
// platform_api.js 平台后端请求客户端（多通道）
// ---------------------------------------------------------------------
// 采集引擎消费端对接平台后端的通道（服务器无头采集通道已下线）：
//
//   1) merchant —— Windows 客户端
//      商户 token 通道 /api/collect-flow/* 与 /api/analysis/*
//      归属由**服务端从 token 解析**，请求体不得携带 merchantId
//
//   2) uploads —— 上传密钥通道
//      X-Upload-Key 归属锁定
//
// 通道由 cfg.reportChannel 选择，默认 merchant。
//
// ⚠️ 通道差异是三个维度，不能只做路径前缀替换：
//    ① 路径（含个别接口的查询参数形式不同，如 industryBinding）
//    ② 鉴权头（商户 token vs 上传密钥）
//    ③ 请求体归属字段（两条通道均必须剔除 merchantId，避免客户端伪造归属）
//
// serverApiRequest 为服务器侧专用（历史接主注册/心跳等）保留原样，不参与通道切换。
// =====================================================================

import { cfg } from './config.js';
import { registry } from './state.js';
import { isTransientHttpError, sleep } from './util.js';

// ── 商户 token（Windows 客户端通道） ──
// 由启动环境注入（PLATFORM_TOKEN），或在 Rust 侧刷新后经 setMerchantToken 推送；
// 引擎自身不做商户登录，避免在客户端保存账号密码。
let merchantTokenValue = '';

/** 推送最新的商户 token（Rust 侧刷新后调用） */
export function setMerchantToken(token) {
  merchantTokenValue = String(token || '').trim();
}

/** 当前商户 token */
export function getMerchantToken() {
  return merchantTokenValue || String(process.env.PLATFORM_TOKEN || '').trim();
}

// ── 通道定义 ──
// path 各构造器统一接收一个 args 对象（{query, runId, merchantId, date}）
const CHANNELS = {
  merchant: {
    name: 'merchant',
    path: {
      flowActive: ({ query = '' }) => `/api/collect-flow/active${query}`,
      runStart: () => '/api/collect-flow-runs',
      runPage: ({ runId }) => `/api/collect-flow-runs/${runId}/page`,
      runFinish: ({ runId }) => `/api/collect-flow-runs/${runId}/finish`,
      ocrAnalyze: () => '/api/analysis/ocr-analyze',
      ocrSummary: () => '/api/analysis/ocr-summary',
      // 商户通道由 token 解析用户，不带 merchantId 查询参数
      industryBinding: () => '/api/industry/binding',
      // 采集失败证据（失败页截图 / 页面摘录）上报（2026-11-04）
      runFailure: ({ runId }) => `/api/collect-flow-runs/${encodeURIComponent(runId)}/failure`,
      retryPending: ({ days, maxAttempts }) =>
        `/api/collect-flow/retry-pending?days=${encodeURIComponent(days)}&maxAttempts=${encodeURIComponent(maxAttempts)}`,
      dailyPages: ({ date }) => `/api/collect-flow/daily-pages?date=${encodeURIComponent(date)}`,
      shopIdentityProbe: () => '/api/collect/shop-identity/probe',
    },
    authHeaders() {
      const token = getMerchantToken();
      if (!token) {
        throw new Error('缺少商户 token（PLATFORM_TOKEN），无法访问平台商户接口');
      }
      return { Authorization: `Bearer ${token}` };
    },
    // 归属由服务端从 token 解析：必须剔除 merchantId，避免客户端伪造归属。
    // shopId 保留（单用户在平台可绑定多个店铺，归属店铺需显式指定）。
    scopeBody(body) {
      const out = {};
      for (const [k, v] of Object.entries(body || {})) {
        if (k === 'merchantId') continue;
        out[k] = v;
      }
      return out;
    },
    tokenMissingHint: '缺少商户 token',
  },

  // 上传密钥通道：归属由 X-Upload-Key 锁定
  uploads: {
    name: 'uploads',
    path: {
      flowActive: ({ query = '' }) => `/api/uploads/flow/active${query}`,
      runStart: () => '/api/uploads/flow-run/start',
      runPage: ({ runId }) => `/api/uploads/flow-run/${runId}/page`,
      runFinish: ({ runId }) => `/api/uploads/flow-run/${runId}/finish`,
      ocrAnalyze: () => '/api/uploads/ocr-analyze',
      ocrSummary: () => '/api/uploads/ocr-summary',
      industryBinding: () => '/api/industry/binding',
      retryPending: ({ days, maxAttempts }) =>
        `/api/uploads/flow/retry-pending?days=${encodeURIComponent(days)}&maxAttempts=${encodeURIComponent(maxAttempts)}`,
      dailyPages: ({ date }) => `/api/uploads/flow/daily-pages?date=${encodeURIComponent(date)}`,
      shopIdentityProbe: () => '/api/uploads/shop-identity/probe',
    },
    authHeaders() {
      const key = String(process.env.UPLOAD_KEY || '').trim();
      if (!key) throw new Error('缺少上传密钥（UPLOAD_KEY）');
      return { 'X-Upload-Key': key };
    },
    scopeBody(body) {
      const out = {};
      for (const [k, v] of Object.entries(body || {})) {
        if (k === 'merchantId') continue;
        out[k] = v;
      }
      return out;
    },
    tokenMissingHint: '缺少上传密钥',
  },
};

/** 当前上报通道（由 cfg.reportChannel 决定） */
export function currentChannel() {
  const name = String(cfg.reportChannel || 'merchant');
  const ch = CHANNELS[name];
  if (!ch) throw new Error(`未知上报通道: ${name}（可选 merchant / uploads）`);
  return ch;
}

/**
 * 按逻辑接口名发起平台请求（自动应用当前通道的路径 / 鉴权 / 归属规则）。
 *
 * @param {string} pathKey 逻辑接口名，见 CHANNELS[*].path
 * @param {object} opts
 *   method      HTTP 方法
 *   body        请求体对象（会经通道 scopeBody 处理）
 *   scope       归属信息 {merchantId, shopId}（当前通道均不写入请求体：归属由服务端从 token 解析 / 上传密钥锁定）
 *   args        路径构造参数 {query, runId, merchantId, date}
 *   timeoutMs   超时（默认 30s；视觉/长文本归类放宽到 5 分钟）
 *   retries     瞬时错误重试次数（默认取 cfg.tokenRetryLimit）
 */
export async function channelRequest(
  pathKey,
  { method = 'GET', body, scope, args = {}, timeoutMs = 30000, retries } = {},
) {
  const ch = currentChannel();
  const build = ch.path[pathKey];
  if (!build) throw new Error(`通道 ${ch.name} 不支持接口 ${pathKey}`);

  const path = build(args);
  const headers = { 'Content-Type': 'application/json', ...ch.authHeaders() };
  const payload = body === undefined ? undefined : JSON.stringify(ch.scopeBody(body, scope));
  const base = registry.platformBase || cfg.platformBase;

  const limit = Math.max(1, Number(retries ?? cfg.tokenRetryLimit ?? 1) || 1);
  let lastErr = null;

  for (let attempt = 1; attempt <= limit; attempt++) {
    try {
      const resp = await fetch(base + path, {
        method,
        headers,
        body: payload,
        signal: AbortSignal.timeout(timeoutMs),
      });
      const json = await resp.json().catch(() => null);
      if (!json || json.code !== 20000) {
        const msg = (json && (json.msg || json.error)) || `HTTP ${resp.status}`;
        const err = new Error(`${path} 失败: ${msg}`);
        err.status = resp.status;
        err.channel = ch.name;
        // 鉴权失败不重试：需要消费端刷新 token（客户端为 Rust 侧，服务端为重新注册）
        err.authFailed = resp.status === 401 || resp.status === 403;
        throw err;
      }
      return json.data;
    } catch (e) {
      lastErr = e;
      if (e.authFailed) break;
      if (attempt >= limit) break;
      if (!isTransientHttpError(e.message || '')) break;
      // 瞬时错误退避重试（600ms×次数），与旧 Rust 客户端 post_with_retry 一致
      await sleep(600 * attempt);
    }
  }
  throw lastErr;
}

// =====================================================================
// 以下为服务器侧专用（serverApiRequest）—— 自由路径 + serverApiKey，
// 仅供 scheduler 的排期/心跳/接主注册等服务器自身功能使用，不参与通道切换。
// =====================================================================

/** 用注册时签发的 serverApiKey 调用平台 serverApiKey 自鉴权接口（自动解平台协议 {code,msg,data}） */
export async function serverApiRequest(path, { method = 'GET', body, timeoutMs = 30000 } = {}) {
  if (!registry.serverApiKey) {
    throw new Error('未注册接主（缺少 serverApiKey），无法访问平台自鉴权接口');
  }
  const resp = await fetch((registry.platformBase || cfg.platformBase) + path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${registry.serverApiKey}`,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(timeoutMs),
  });
  const json = await resp.json().catch(() => null);
  if (!json || json.code !== 20000) {
    const msg = (json && (json.msg || json.error)) || `HTTP ${resp.status}`;
    throw new Error(`${path} 失败: ${msg}`);
  }
  return json.data;
}
