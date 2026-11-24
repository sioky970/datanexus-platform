import { create } from 'zustand'
import { readStorage, removeStorage, storageKeys, writeStorage } from '../utils/storage'

/** 会话用户信息（与 Go 平台后端 /api/wx/auth/* 返回的 user 字段对应） */
export interface SessionUser {
  id: string
  merchantId: string
  merchantName: string
  displayName: string
  pageIds: string[]
}

/** 登录 / 刷新接口返回的会话载荷 */
export interface SessionPayload {
  token: string
  refreshToken?: string
  /** ISO 时间字符串或毫秒时间戳 */
  expiresAt?: string | number
  refreshExpiresAt?: string | number
  user?: SessionUser | null
}

interface PersistedSession {
  token: string
  refreshToken: string
  expiresAt: number
  refreshExpiresAt: number
  user: SessionUser | null
}

interface SessionState extends PersistedSession {
  hydrated: boolean
  hydrate: () => void
  setSession: (payload: SessionPayload) => void
  setUser: (user: SessionUser | null) => void
  clear: () => void
}

function toTimestamp(value?: string | number): number {
  if (!value) return 0
  if (typeof value === 'number') return value
  const parsed = Date.parse(value)
  return Number.isNaN(parsed) ? 0 : parsed
}

const EMPTY: PersistedSession = {
  token: '',
  refreshToken: '',
  expiresAt: 0,
  refreshExpiresAt: 0,
  user: null,
}

function persist(state: PersistedSession): void {
  writeStorage<PersistedSession>(storageKeys.session, state)
}

export const useSessionStore = create<SessionState>((set, get) => ({
  ...EMPTY,
  hydrated: false,

  hydrate: () => {
    if (get().hydrated) return
    const saved = readStorage<PersistedSession>(storageKeys.session)
    set({ ...EMPTY, ...(saved || {}), hydrated: true })
  },

  setSession: (payload) => {
    const current = get()
    const next: PersistedSession = {
      token: payload.token,
      refreshToken: payload.refreshToken ?? current.refreshToken,
      expiresAt: toTimestamp(payload.expiresAt) || current.expiresAt,
      refreshExpiresAt: toTimestamp(payload.refreshExpiresAt) || current.refreshExpiresAt,
      user: payload.user === undefined ? current.user : payload.user,
    }
    persist(next)
    set({ ...next, hydrated: true })
  },

  setUser: (user) => {
    const current = get()
    const next: PersistedSession = {
      token: current.token,
      refreshToken: current.refreshToken,
      expiresAt: current.expiresAt,
      refreshExpiresAt: current.refreshExpiresAt,
      user,
    }
    persist(next)
    set({ user })
  },

  clear: () => {
    removeStorage(storageKeys.session)
    set({ ...EMPTY, hydrated: true })
  },
}))

/** access token 是否仍可用（预留 60s 提前量，避免临界过期） */
export function hasUsableAccessToken(): boolean {
  const { token, expiresAt } = useSessionStore.getState()
  return Boolean(token) && expiresAt > Date.now() + 60_000
}

/** refresh token 是否仍可用 */
export function hasUsableRefreshToken(): boolean {
  const { refreshToken, refreshExpiresAt } = useSessionStore.getState()
  return Boolean(refreshToken) && refreshExpiresAt > Date.now()
}

export function currentAccessToken(): string {
  return useSessionStore.getState().token
}
