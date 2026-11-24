import { readStorage, storageKeys, writeStorage } from '../../utils/storage'
import { API_SUCCESS_CODE, ApiCode } from '../api-error'
import type { MockRequestInput, MockResponse } from './types'

/**
 * 登录 / 绑定 mock 层
 *
 * 开关：编译期常量 WX_USE_MOCK（来自 config/dev.ts / config/prod.ts 的 defineConstants）
 * - 开发模式默认开启；生产构建默认关闭
 * - 只接管登录绑定相关路径，其余路径一律透传给真实后端
 *
 * 用途：后端 /api/wx/auth/* 尚未实现时，让「启动 → 登录 → 绑定 → 首页」链路可在开发者工具里跑通。
 */

interface MockBinding {
  userId: string
  merchantId: string
  merchantName: string
  displayName: string
  phone: string
  pageIds: string[]
  boundAt: string
  source: 'phone' | 'account'
  username: string
}

interface MockState {
  openid: string
  binding: MockBinding | null
}

const MOCK_TICKET = 'mock-bind-ticket'
const MOCK_OPENID = 'mock_openid_datanexus'
const MOCK_DELAY = 180
const ACCESS_TTL = 2 * 60 * 60 * 1000
const REFRESH_TTL = 15 * 24 * 60 * 60 * 1000

const DEFAULT_BINDING: MockBinding = {
  userId: 'u_mock_demo',
  merchantId: 'm_mock_demo',
  merchantName: '演示商户（Mock）',
  displayName: '演示账号',
  phone: '13800000000',
  pageIds: ['page.home', 'page.mine'],
  boundAt: new Date().toISOString(),
  source: 'phone',
  username: 'demo',
}

export function isMockEnabled(): boolean {
  return typeof WX_USE_MOCK !== 'undefined' && WX_USE_MOCK === true
}

function readState(): MockState {
  const saved = readStorage<MockState>(storageKeys.mockState)
  if (saved && saved.openid) return saved
  return { openid: MOCK_OPENID, binding: null }
}

function writeState(state: MockState): void {
  writeStorage(storageKeys.mockState, state)
}

function ok(data: unknown): MockResponse {
  return { statusCode: 200, data: { code: API_SUCCESS_CODE, msg: 'ok', data } }
}

function fail(httpStatus: number, code: number, msg: string): MockResponse {
  return { statusCode: httpStatus, data: { code, msg, data: null } }
}

function maskPhone(phone: string): string {
  if (!phone || phone.length < 7) return phone
  return `${phone.slice(0, 3)}****${phone.slice(-4)}`
}

function buildSession(binding: MockBinding) {
  const now = Date.now()
  return {
    bound: true,
    token: `mock-access-${now}`,
    refreshToken: `mock-refresh-${now}`,
    expiresAt: new Date(now + ACCESS_TTL).toISOString(),
    refreshExpiresAt: new Date(now + REFRESH_TTL).toISOString(),
    client: 'miniprogram',
    user: {
      id: binding.userId,
      merchantId: binding.merchantId,
      merchantName: binding.merchantName,
      displayName: binding.displayName,
      pageIds: binding.pageIds,
    },
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

/** 命中 mock 时返回响应；未命中返回 null，由请求层继续走真实网络 */
export async function dispatchMock(input: MockRequestInput): Promise<MockResponse | null> {
  // 双重保障：即使被误引入，生产构建（WX_USE_MOCK=false）也不会接管任何请求
  if (!isMockEnabled()) return null

  const { method, path, data = {} } = input
  const key = `${method.toUpperCase()} ${path.split('?')[0]}`

  if (!isMockKey(key)) return null
  await sleep(MOCK_DELAY)

  const state = readState()

  switch (key) {
    case 'POST /api/wx/auth/login': {
      if (!data.code) return fail(400, ApiCode.PARAM_MISSING, '缺少 code')
      if (state.binding) return ok(buildSession(state.binding))
      return ok({ bound: false, bindTicket: MOCK_TICKET, ticketExpiresIn: 300 })
    }

    case 'POST /api/wx/auth/bind-phone': {
      if (!data.bindTicket || data.bindTicket !== MOCK_TICKET) {
        return fail(401, ApiCode.BIND_TICKET_INVALID, 'bindTicket 无效或已过期')
      }
      if (!data.phoneCode) {
        return fail(401, ApiCode.PHONE_VERIFY_FAILED, '缺少 phoneCode')
      }
      const binding: MockBinding = {
        ...DEFAULT_BINDING,
        phone: DEFAULT_BINDING.phone,
        source: 'phone',
        boundAt: new Date().toISOString(),
      }
      writeState({ ...state, binding })
      return ok(buildSession(binding))
    }

    case 'POST /api/wx/auth/bind-account': {
      if (!data.bindTicket || data.bindTicket !== MOCK_TICKET) {
        return fail(401, ApiCode.BIND_TICKET_INVALID, 'bindTicket 无效或已过期')
      }
      if (!data.username || !data.password) {
        return fail(400, ApiCode.PARAM_MISSING, '账号和密码不能为空')
      }
      if (String(data.password).length < 6) {
        return fail(400, ApiCode.BAD_CREDENTIALS, '账号或密码不正确')
      }
      const binding: MockBinding = {
        ...DEFAULT_BINDING,
        username: String(data.username),
        source: 'account',
        boundAt: new Date().toISOString(),
      }
      writeState({ ...state, binding })
      return ok(buildSession(binding))
    }

    case 'GET /api/wx/auth/binding': {
      if (!state.binding) return ok({ bound: false })
      return ok({
        bound: true,
        phoneMasked: maskPhone(state.binding.phone),
        boundAt: state.binding.boundAt,
        source: state.binding.source,
        status: 'active',
      })
    }

    case 'POST /api/wx/auth/unbind': {
      writeState({ ...state, binding: null })
      return ok({ message: 'unbound' })
    }

    case 'POST /api/auth/refresh': {
      if (!data.refreshToken || !String(data.refreshToken).startsWith('mock-refresh-')) {
        return fail(401, ApiCode.WX_CODE_INVALID, 'refreshToken 已失效')
      }
      if (!state.binding) return fail(401, ApiCode.BIND_TICKET_INVALID, '未绑定账号')
      return ok(buildSession(state.binding))
    }

    case 'GET /api/auth/me': {
      if (!state.binding) return fail(401, ApiCode.WX_CODE_INVALID, '未登录')
      return ok({
        user: {
          id: state.binding.userId,
          merchantId: state.binding.merchantId,
          merchantName: state.binding.merchantName,
          displayName: state.binding.displayName,
          pageIds: state.binding.pageIds,
        },
      })
    }

    case 'POST /api/auth/logout': {
      return ok({ message: 'ok' })
    }

    default:
      return null
  }
}

function isMockKey(key: string): boolean {
  return MOCK_KEYS.has(key)
}

const MOCK_KEYS = new Set([
  'POST /api/wx/auth/login',
  'POST /api/wx/auth/bind-phone',
  'POST /api/wx/auth/bind-account',
  'GET /api/wx/auth/binding',
  'POST /api/wx/auth/unbind',
  'POST /api/auth/refresh',
  'GET /api/auth/me',
  'POST /api/auth/logout',
])
