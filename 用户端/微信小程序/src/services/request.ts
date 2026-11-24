import Taro from '@tarojs/taro'
import { API_SUCCESS_CODE, ApiCode, ApiEnvelope, ApiError } from './api-error'
import { dispatchMock } from '@mock'
import { currentAccessToken, useSessionStore } from '../stores/session'

/**
 * 统一请求层
 *
 * 约定（与技术方案第 1.5 / 3.7 节一致）：
 * - baseURL 来自编译期常量 WX_API_BASE（默认 https://api.datanexus-agent.com），业务代码不得硬编码域名
 * - 鉴权头 Authorization: Bearer <token>；小程序无 Cookie，不依赖 Set-Cookie
 * - 响应信封 { code, msg, data }，成功码 20000
 * - 超时 15s；GET 网络错误重试 1 次；写操作不自动重试
 * - 401 触发一次「单飞」刷新，刷新失败交由调用方进入绑定 / 重新登录
 * - 日志只输出 method / path / status / code / traceId，禁止输出 token、openid、完整手机号
 */

export const API_BASE: string = WX_API_BASE

const DEFAULT_TIMEOUT = 15_000
const RETRY_DELAY = 300

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE'

export interface RequestOptions {
  path: string
  method?: HttpMethod
  data?: Record<string, any> | any
  /** 是否携带令牌，默认 true（登录、刷新接口需显式传 false） */
  auth?: boolean
  /** 失败重试次数；默认 GET 为 1，其余为 0 */
  retry?: number
  timeout?: number
  /** 写操作幂等键，存在时透传 Idempotency-Key 头 */
  idempotencyKey?: string
}

interface RawResponse {
  statusCode: number
  data: any
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function buildHeader(options: RequestOptions): Record<string, string> {
  const header: Record<string, string> = {
    'Content-Type': 'application/json',
  }
  if (options.auth !== false) {
    const token = currentAccessToken()
    if (token) header.Authorization = `Bearer ${token}`
  }
  if (options.idempotencyKey) {
    header['Idempotency-Key'] = options.idempotencyKey
  }
  return header
}

function normalizeEnvelope(payload: any): ApiEnvelope | null {
  if (!payload || typeof payload !== 'object') return null
  if (typeof payload.code !== 'number') return null
  return payload as ApiEnvelope
}

function logRequest(method: string, path: string, statusCode: number, code?: number, traceId?: string): void {
  const trace = traceId ? ` trace=${traceId}` : ''
  console.log(`[wx-api] ${method} ${path} -> ${statusCode} code=${code ?? '-'}${trace}`)
}

async function send(options: RequestOptions): Promise<RawResponse> {
  const method = options.method ?? 'GET'

  // mock 层只在开关打开时接管已声明的登录绑定路径
  const mocked = await dispatchMock({ method, path: options.path, data: options.data })
  if (mocked) {
    logRequest(method, options.path, mocked.statusCode, (mocked.data as ApiEnvelope)?.code)
    return mocked
  }

  const res = await Taro.request({
    url: `${API_BASE}${options.path}`,
    method,
    data: options.data,
    header: buildHeader(options),
    timeout: options.timeout ?? DEFAULT_TIMEOUT,
  })

  const envelope = normalizeEnvelope(res.data)
  logRequest(method, options.path, res.statusCode, envelope?.code, envelope?.traceId)
  return { statusCode: res.statusCode, data: res.data }
}

let refreshPromise: Promise<boolean> | null = null

/** 单飞刷新：并发 401 只会触发一次 /api/auth/refresh */
export function refreshAccessToken(): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = doRefresh().finally(() => {
      refreshPromise = null
    })
  }
  return refreshPromise
}

async function doRefresh(): Promise<boolean> {
  const { refreshToken } = useSessionStore.getState()
  if (!refreshToken) return false

  try {
    const res = await send({
      path: '/api/auth/refresh',
      method: 'POST',
      data: { refreshToken },
      auth: false,
    })
    const envelope = normalizeEnvelope(res.data)
    if (res.statusCode !== 200 || !envelope || envelope.code !== API_SUCCESS_CODE) return false

    const payload = envelope.data as Record<string, any>
    if (!payload?.token) return false

    useSessionStore.getState().setSession({
      token: payload.token,
      refreshToken: payload.refreshToken,
      expiresAt: payload.expiresAt,
      refreshExpiresAt: payload.refreshExpiresAt,
      user: payload.user,
    })
    return true
  } catch {
    return false
  }
}

/**
 * 发起请求并返回信封中的 data。
 * 业务错误统一抛 ApiError，调用方使用 resolveErrorMessage 展示。
 */
export async function request<T = unknown>(options: RequestOptions): Promise<T> {
  const method = options.method ?? 'GET'
  const maxRetry = options.retry ?? (method === 'GET' ? 1 : 0)

  let attempt = 0
  let refreshed = false

  for (;;) {
    let res: RawResponse
    try {
      res = await send(options)
    } catch {
      if (attempt < maxRetry) {
        attempt += 1
        await sleep(RETRY_DELAY)
        continue
      }
      throw new ApiError(ApiCode.NETWORK_ERROR, '网络连接异常', 0)
    }

    const envelope = normalizeEnvelope(res.data)

    if (res.statusCode === 401) {
      if (options.auth !== false && !refreshed) {
        const okRefresh = await refreshAccessToken()
        if (okRefresh) {
          refreshed = true
          continue
        }
      }
      throw new ApiError(
        envelope?.code ?? ApiCode.WX_CODE_INVALID,
        envelope?.msg || '登录状态已失效',
        res.statusCode,
        envelope?.traceId,
      )
    }

    if (res.statusCode >= 500) {
      throw new ApiError(
        envelope?.code ?? ApiCode.INTERNAL_ERROR,
        envelope?.msg || '服务暂时不可用',
        res.statusCode,
        envelope?.traceId,
      )
    }

    if (!envelope) {
      throw new ApiError(ApiCode.BAD_RESPONSE, '服务响应异常', res.statusCode)
    }

    if (envelope.code !== API_SUCCESS_CODE) {
      throw new ApiError(envelope.code, envelope.msg || '请求失败', res.statusCode, envelope.traceId)
    }

    return envelope.data as T
  }
}

export function get<T = unknown>(path: string, options: Omit<RequestOptions, 'path' | 'method'> = {}): Promise<T> {
  return request<T>({ ...options, path, method: 'GET' })
}

export function post<T = unknown>(
  path: string,
  data?: Record<string, any>,
  options: Omit<RequestOptions, 'path' | 'method' | 'data'> = {},
): Promise<T> {
  return request<T>({ ...options, path, method: 'POST', data })
}
