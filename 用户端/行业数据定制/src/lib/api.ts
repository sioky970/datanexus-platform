/**
 * 行业数据后端 API 客户端
 *
 * 后端统一响应格式：{ code: 20000, msg: "ok", data: any }
 * 错误格式：{ code: <errorCode>, msg: "...", data: { traceId: "..." } }
 *
 * 开发期通过 Vite 代理 /industry-api → http://127.0.0.1:8082
 * 生产期通过 VITE_INDUSTRY_API_BASE 环境变量指向 nginx 反代端点
 */

// API 基础路径：开发期走 Vite 代理，生产期走环境变量配置的远程端点
const API_BASE =
  (import.meta.env.VITE_INDUSTRY_API_BASE as string | undefined) || "/industry-api"

// ── Token 存储 ──
const TOKEN_KEY = "industry-token"
const REFRESH_TOKEN_KEY = "industry-refresh-token"

export function getAuthToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function getRefreshToken(): string | null {
  return localStorage.getItem(REFRESH_TOKEN_KEY)
}

export function setTokens(token: string, refreshToken: string) {
  localStorage.setItem(TOKEN_KEY, token)
  localStorage.setItem(REFRESH_TOKEN_KEY, refreshToken)
}

export function clearTokens() {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(REFRESH_TOKEN_KEY)
}

// ── Token 刷新状态（防止并发刷新）──
let refreshPromise: Promise<boolean> | null = null

async function tryRefreshToken(): Promise<boolean> {
  if (refreshPromise) return refreshPromise
  const refreshToken = getRefreshToken()
  if (!refreshToken) {
    return false
  }

  refreshPromise = (async () => {
    try {
      const res = await fetch(`${API_BASE}/api/admin/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refreshToken }),
      })
      if (!res.ok) {
        return false
      }
      const j = await res.json()
      const data = j.data
      if (data?.token) {
        setTokens(data.token, data.refreshToken)
        return true
      }
      return false
    } catch {
      return false
    } finally {
      refreshPromise = null
    }
  })()

  return refreshPromise
}

/**
 * 发起带认证的 fetch 请求。
 * 自动附加 Authorization: Bearer <token> 头。
 * 遇到 401 时自动刷新 token 并重试一次。
 */
export async function apiFetch(
  url: string,
  init?: RequestInit
): Promise<Response> {
  const token = getAuthToken()
  const headers: Record<string, string> = {
    ...(init?.headers as Record<string, string> | undefined),
  }
  if (token) {
    headers["Authorization"] = `Bearer ${token}`
  }

  let res = await fetch(`${API_BASE}${url}`, {
    ...init,
    headers,
  })

  // 401 时尝试刷新 token 并重试
  if (res.status === 401) {
    const refreshed = await tryRefreshToken()
    if (refreshed) {
      const newToken = getAuthToken()
      if (newToken) {
        headers["Authorization"] = `Bearer ${newToken}`
      }
      res = await fetch(`${API_BASE}${url}`, {
        ...init,
        headers,
      })
    }
  }

  return res
}

/**
 * 发起带认证的 JSON fetch 请求，自动解析响应。
 * 业务错误（code !== 20000）时抛出 Error(msg)。
 */
export async function apiJSON<T = unknown>(
  url: string,
  init?: RequestInit
): Promise<T> {
  const res = await apiFetch(url, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers as Record<string, string> | undefined),
    },
  })

  const text = await res.text()
  if (!text) {
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    return null as unknown as T
  }

  let data: any
  try {
    data = JSON.parse(text)
  } catch {
    if (!res.ok) throw new Error(text)
    return text as unknown as T
  }

  if (!res.ok) {
    throw new Error(data?.msg || data?.message || `HTTP ${res.status}`)
  }

  // 后端统一格式 { code, msg, data }
  if (data && typeof data === "object" && "code" in data) {
    if (data.code !== 20000) {
      throw new Error(data.msg || data.message || `业务错误 ${data.code}`)
    }
    return data.data as T
  }

  return data as T
}

export { API_BASE }
