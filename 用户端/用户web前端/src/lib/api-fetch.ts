/**
 * 带认证的 fetch 辅助函数
 *
 * 自动从 localStorage 读取 datanexus-token 并附加 Authorization: Bearer <token> 头。
 * Go 后端 withMerchantAuth 中间件要求所有受保护路由携带此头。
 * 当 token 过期时自动使用 refreshToken 刷新并重试请求。
 */

import { APP_BASE, withApiPrefix } from "./build-env";

export function getAuthToken(): string | null {
  return localStorage.getItem("datanexus-token");
}

export function getRefreshToken(): string | null {
  return localStorage.getItem("datanexus-refresh-token");
}

export function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = { ...extra };
  const token = getAuthToken();
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

// ── Token 刷新失败时清理凭证并跳转登录 ──
function clearAuthAndRedirect() {
  localStorage.removeItem("datanexus-token");
  localStorage.removeItem("datanexus-refresh-token");
  localStorage.removeItem("datanexus-user");
  // 跳转必须带部署基路径：测试版在 /test/ 下，写死 /login 会把人踢到正式站。
  const loginPath = `${APP_BASE.replace(/\/+$/, "")}/login`;
  if (typeof window !== "undefined" && window.location.pathname !== loginPath) {
    window.location.href = loginPath;
  }
}

// ── Token 刷新状态（防止并发刷新）──
let refreshPromise: Promise<boolean> | null = null;

async function tryRefreshToken(): Promise<boolean> {
  if (refreshPromise) return refreshPromise;
  const refreshToken = getRefreshToken();
  if (!refreshToken) {
    clearAuthAndRedirect();
    return false;
  }

  refreshPromise = (async () => {
    try {
      const res = await fetch(withApiPrefix("/api/auth/refresh"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refreshToken }),
        credentials: "include",
      });
      if (!res.ok) {
        clearAuthAndRedirect();
        return false;
      }
      const j = await res.json();
      // Go 后端格式 { code, msg, data: { token, refreshToken } }
      const data = j.data || j.result || j;
      if (data?.token) {
        localStorage.setItem("datanexus-token", data.token);
        if (data.refreshToken) {
          localStorage.setItem("datanexus-refresh-token", data.refreshToken);
        }
        return true;
      }
      clearAuthAndRedirect();
      return false;
    } catch {
      clearAuthAndRedirect();
      return false;
    } finally {
      refreshPromise = null;
    }
  })();

  return refreshPromise;
}

/**
 * 发起带认证的 fetch 请求。
 * 用法与原生 fetch 相同，但自动附加 Authorization 头和 credentials。
 * 遇到 401 时自动刷新 token 并重试一次。
 */
export async function apiFetch(
  url: string,
  init?: RequestInit
): Promise<Response> {
  const headers = authHeaders(
    init?.headers as Record<string, string> | undefined
  );
  let res = await fetch(withApiPrefix(url), {
    ...init,
    headers,
    credentials: "include",
  });

  // 401 时尝试刷新 token 并重试
  if (res.status === 401) {
    const refreshed = await tryRefreshToken();
    if (refreshed) {
      const newHeaders = authHeaders(
        init?.headers as Record<string, string> | undefined
      );
      res = await fetch(withApiPrefix(url), {
        ...init,
        headers: newHeaders,
        credentials: "include",
      });
    }
  }

  return res;
}

/**
 * 发起带认证的 JSON fetch 请求，自动解析响应 JSON。
 * Go 后端统一响应格式：{ code: number, msg: string, data: any }
 *
 * 并发去重：/app 容器同时挂载多个子页面，每个页面各自调用 useOperationData，
 * 会在同一时刻对同一 URL 发起大量重复 GET。此处对「飞行中」的相同 GET 请求
 * 共享同一个 Promise，将重复请求合并为一次（仅去重并发，不做持久缓存，写操作不去重）。
 */
const inflightGets = new Map<string, Promise<unknown>>();

export async function apiJSON<T = unknown>(
  url: string,
  init?: RequestInit,
  options?: { timeoutMs?: number }
): Promise<T> {
  const method = (init?.method || "GET").toUpperCase();
  if (method === "GET") {
    const existing = inflightGets.get(url);
    if (existing) return existing as Promise<T>;
    const promise = apiJSONInternal<T>(url, init, options?.timeoutMs).finally(() => {
      inflightGets.delete(url);
    });
    inflightGets.set(url, promise);
    return promise;
  }
  return apiJSONInternal<T>(url, init, options?.timeoutMs);
}

// ApiError 带 code 的业务错误（套餐有效期闭环 2026-09-16）：message 不变，
// 调用方可凭 code 精确处理（如 40310 无生效套餐 / 40311 套餐已到期）。
export class ApiError extends Error {
  code?: number;
  status?: number;
  constructor(message: string, code?: number, status?: number) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

async function apiJSONInternal<T = unknown>(
  url: string,
  init?: RequestInit,
  timeoutMs?: number
): Promise<T> {
  // 超时保护：慢接口不再让调用方 loading 永久挂起（默认不设超时，按调用方传入）
  const controller = timeoutMs ? new AbortController() : null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  if (controller && timeoutMs) {
    timer = setTimeout(() => controller.abort(), timeoutMs);
  }
  const externalSignal = init?.signal;
  const onExternalAbort = () => controller?.abort();
  if (controller && externalSignal) externalSignal.addEventListener("abort", onExternalAbort);

  let res: Response;
  let text = "";
  try {
    res = await apiFetch(url, {
      ...init,
      signal: controller ? controller.signal : init?.signal,
      headers: {
        "Content-Type": "application/json",
        ...(init?.headers as Record<string, string> | undefined),
      },
    });
    text = await res.text();
  } catch (e: any) {
    if (controller?.signal.aborted) {
      throw new ApiError(timeoutMs ? "请求超时，请稍后重试" : "请求已取消");
    }
    throw e;
  } finally {
    if (timer) clearTimeout(timer);
    if (controller && externalSignal) externalSignal.removeEventListener("abort", onExternalAbort);
  }
  if (!text) {
    if (!res.ok) throw new ApiError(`HTTP ${res.status}`, undefined, res.status);
    return null as unknown as T;
  }
  let data: any;
  try {
    data = JSON.parse(text);
  } catch {
    if (!res.ok) throw new Error(text);
    return text as unknown as T;
  }
  if (!res.ok) {
    throw new ApiError(
      data?.msg || data?.message || `HTTP ${res.status}`,
      data?.code,
      res.status
    );
  }
  // Go 后端统一格式 { code, msg, data }
  if (data && typeof data === "object" && "code" in data) {
    if (data.code !== 20000) {
      throw new ApiError(
        data.msg || data.message || `业务错误 ${data.code}`,
        data.code
      );
    }
    return data.data as T;
  }
  // 兼容旧格式 { result } / { __error }
  if (data && typeof data === "object" && "__error" in data) {
    throw data.__error;
  }
  if (data && typeof data === "object" && "result" in data) {
    return data.result as T;
  }
  return data as T;
}

/**
 * 拉取最新页面授权集合（GET /api/auth/me）并同步到 localStorage。
 *
 * 页面授权在登录时写入 localStorage（datanexus-page-ids），管理员后续在
 * 管理后台配置/放开权限后，已登录会话无法感知。此函数用于关键时点
 * （如店铺采集数据入库后）主动同步一次，让导航栏即时反映最新授权。
 *
 * 返回最新 pageIds 数组；接口失败或格式异常返回 null（调用方保持现状）。
 */
export async function refreshPageIds(): Promise<string[] | null> {
  try {
    const data = await apiJSON<{ pageIds?: string[]; primaryShopId?: string; user?: { primaryShopId?: string } }>("/api/auth/me");
    if (Array.isArray(data?.pageIds)) {
      localStorage.setItem("datanexus-page-ids", JSON.stringify(data.pageIds));
      // 同步绑定店铺 ID 缓存（采集/分析数据入库与查询均按该口径，
      // 管理后台改绑后旧缓存 shop-xxx 会查不到新口径数据）
      const primaryShopId = data?.primaryShopId ?? data?.user?.primaryShopId;
      if (typeof primaryShopId === "string" && primaryShopId) {
        localStorage.setItem("datanexus_shop_id", primaryShopId);
      }
      return data.pageIds;
    }
  } catch {
    // 静默失败：保持现有授权不变
  }
  return null;
}
