import Taro from '@tarojs/taro'
import { ApiCode, ApiError } from './api-error'
import { refreshAccessToken, request } from './request'
import {
  hasUsableAccessToken,
  hasUsableRefreshToken,
  SessionUser,
  useSessionStore,
} from '../stores/session'

/**
 * 登录 / 绑定服务
 *
 * 后端接口契约（Go 平台后端，尚未实现，详见 README「后端接口契约」）：
 * - POST /api/wx/auth/login        { code }                       → 已绑定返回会话；未绑定返回 { bound:false, bindTicket }
 * - POST /api/wx/auth/bind-phone   { bindTicket, phoneCode }      → 会话
 * - POST /api/wx/auth/bind-account { bindTicket, username, password } → 会话
 * - GET  /api/wx/auth/binding      Bearer                          → 绑定状态（脱敏手机号）
 * - POST /api/wx/auth/unbind       Bearer                          → 解绑并吊销小程序会话
 * - POST /api/auth/refresh         { refreshToken }                → 复用主平台刷新
 * - GET  /api/auth/me              Bearer                          → 当前用户
 * - POST /api/auth/logout          Bearer                          → 作废当前 access
 */

export interface WxLoginPayload {
  bound: boolean
  token?: string
  refreshToken?: string
  expiresAt?: string
  refreshExpiresAt?: string
  client?: string
  bindTicket?: string
  ticketExpiresIn?: number
  user?: Partial<SessionUser> & { name?: string }
}

export interface BindingInfo {
  bound: boolean
  phoneMasked?: string
  boundAt?: string
  source?: 'phone' | 'account' | 'admin' | 'review'
  status?: string
}

export type BootstrapResult =
  | { status: 'ready' }
  | { status: 'unbound'; bindTicket: string }
  | { status: 'loggedout' }

/** 手动退出标记：置位后冷启动不再静默登录，需用户主动「微信一键登录」恢复 */
const MANUAL_LOGOUT_KEY = 'wx-manual-logout'

function hasManualLogoutFlag(): boolean {
  try {
    return Boolean(Taro.getStorageSync(MANUAL_LOGOUT_KEY))
  } catch {
    return false
  }
}

function setManualLogoutFlag(): void {
  try {
    Taro.setStorageSync(MANUAL_LOGOUT_KEY, 1)
  } catch {
    // 存储异常不阻断退出
  }
}

export function clearManualLogoutFlag(): void {
  try {
    Taro.removeStorageSync(MANUAL_LOGOUT_KEY)
  } catch {
    // 忽略
  }
}

export function getWxLoginCode(): Promise<string> {
  return new Promise((resolve, reject) => {
    Taro.login({
      success: (res) => {
        if (res.code) resolve(res.code)
        else reject(new ApiError(ApiCode.WX_CODE_INVALID, '未获取到微信登录凭证'))
      },
      fail: () => reject(new ApiError(ApiCode.WX_CODE_INVALID, '微信登录失败，请重试')),
    })
  })
}

function normalizeUser(raw?: (Partial<SessionUser> & { name?: string }) | null): SessionUser | null {
  if (!raw) return null
  return {
    id: raw.id ?? '',
    merchantId: raw.merchantId ?? '',
    merchantName: raw.merchantName ?? '',
    displayName: raw.displayName ?? raw.name ?? '',
    pageIds: Array.isArray(raw.pageIds) ? raw.pageIds : [],
  }
}

/** 登录成功：写入本地会话；同时清除手动退出标记 */
export function applyLoginPayload(payload: WxLoginPayload): void {
  if (!payload?.token) return
  clearManualLogoutFlag()
  useSessionStore.getState().setSession({
    token: payload.token,
    refreshToken: payload.refreshToken,
    expiresAt: payload.expiresAt,
    refreshExpiresAt: payload.refreshExpiresAt,
    user: normalizeUser(payload.user),
  })
}

/** wx.login → /api/wx/auth/login */
export async function loginWithWxCode(): Promise<WxLoginPayload> {
  const code = await getWxLoginCode()
  return request<WxLoginPayload>({
    path: '/api/wx/auth/login',
    method: 'POST',
    data: { code },
    auth: false,
    retry: 0,
  })
}

/** 手机号快速验证绑定：phoneCode 来自 button open-type="getPhoneNumber" 的 e.detail.code */
export async function bindByPhone(bindTicket: string, phoneCode: string): Promise<WxLoginPayload> {
  const payload = await request<WxLoginPayload>({
    path: '/api/wx/auth/bind-phone',
    method: 'POST',
    data: { bindTicket, phoneCode },
    auth: false,
    retry: 0,
  })
  if (!payload?.token) throw new ApiError(ApiCode.BAD_RESPONSE, '绑定响应缺少令牌')
  applyLoginPayload(payload)
  return payload
}

/** 账号密码兜底绑定 */
export async function bindByAccount(
  bindTicket: string,
  username: string,
  password: string,
): Promise<WxLoginPayload> {
  const payload = await request<WxLoginPayload>({
    path: '/api/wx/auth/bind-account',
    method: 'POST',
    data: { bindTicket, username, password },
    auth: false,
    retry: 0,
  })
  if (!payload?.token) throw new ApiError(ApiCode.BAD_RESPONSE, '绑定响应缺少令牌')
  applyLoginPayload(payload)
  return payload
}

export async function fetchBinding(): Promise<BindingInfo> {
  return request<BindingInfo>({ path: '/api/wx/auth/binding', method: 'GET' })
}

export async function fetchMe(): Promise<SessionUser | null> {
  const data = await request<any>({ path: '/api/auth/me', method: 'GET' })
  return normalizeUser(data?.user ?? data)
}

/** 用户自助解绑：后端会吊销该用户全部 client='miniprogram' 会话 */
export async function unbindCurrentWx(): Promise<void> {
  await request({ path: '/api/wx/auth/unbind', method: 'POST', data: {}, retry: 0 })
  useSessionStore.getState().clear()
}

export async function logout(): Promise<void> {
  // 先置退出标记再清会话：即使清理过程中被触发登录链路，也不会自动恢复会话
  setManualLogoutFlag()
  try {
    await request({ path: '/api/auth/logout', method: 'POST', data: {}, retry: 0 })
  } catch {
    // 退出登录以本地清理为准，网络失败不阻断
  }
  useSessionStore.getState().clear()
  // 清理完再置一次：防止退出请求触发 401 刷新链路时把标记清掉
  setManualLogoutFlag()
}

/**
 * 冷启动流程：
 * 1. 本地 access 可用 → /api/auth/me 校验
 * 2. access 过期但 refresh 可用 → 刷新
 * 3. 都不行 → 静默 wx.login，已绑定则直接进首页，未绑定返回 bindTicket 进入绑定页
 */
export async function bootstrapSession(): Promise<BootstrapResult> {
  useSessionStore.getState().hydrate()

  // 用户主动退出过：不尝试任何自动登录（校验 / 刷新 / 静默登录），直接进登录页
  if (hasManualLogoutFlag()) {
    useSessionStore.getState().clear()
    return { status: 'loggedout' }
  }

  if (hasUsableAccessToken()) {
    try {
      const user = await fetchMe()
      if (user) {
        useSessionStore.getState().setUser(user)
        return { status: 'ready' }
      }
    } catch {
      // 继续尝试刷新或静默登录
    }
  }

  if (hasUsableRefreshToken()) {
    const refreshed = await refreshAccessToken()
    if (refreshed) {
      try {
        const user = await fetchMe()
        if (user) useSessionStore.getState().setUser(user)
        return { status: 'ready' }
      } catch {
        // 继续走静默登录
      }
    }
  }

  useSessionStore.getState().clear()

  // 用户主动退出过：不再静默登录，交给启动页展示「微信一键登录」入口
  if (hasManualLogoutFlag()) {
    return { status: 'loggedout' }
  }

  const payload = await loginWithWxCode()
  if (payload.bound && payload.token) {
    applyLoginPayload(payload)
    return { status: 'ready' }
  }

  return { status: 'unbound', bindTicket: payload.bindTicket ?? '' }
}

/** 退出登录后的「微信一键登录」：清除手动退出标记并重新静默登录 */
export async function resumeLogin(): Promise<Exclude<BootstrapResult, { status: 'loggedout' }>> {
  clearManualLogoutFlag()
  const payload = await loginWithWxCode()
  if (payload.bound && payload.token) {
    applyLoginPayload(payload)
    return { status: 'ready' }
  }
  return { status: 'unbound', bindTicket: payload.bindTicket ?? '' }
}

/** 绑定页兜底：bindTicket 缺失或过期时，重新静默登录取新票据 */
export async function requestBindTicket(): Promise<Exclude<BootstrapResult, { status: 'loggedout' }>> {
  const payload = await loginWithWxCode()
  if (payload.bound && payload.token) {
    applyLoginPayload(payload)
    return { status: 'ready' }
  }
  return { status: 'unbound', bindTicket: payload.bindTicket ?? '' }
}
