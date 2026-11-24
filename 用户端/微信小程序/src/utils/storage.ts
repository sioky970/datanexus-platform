import Taro from '@tarojs/taro'

/**
 * 本地存储封装
 * - 统一前缀，避免与宿主小程序其他 key 冲突
 * - 禁止存放明文手机号 / session_key（见技术方案 2.9）
 */
const STORAGE_PREFIX = 'datanexus-wx-'

export const storageKeys = {
  session: 'session',
  mockState: 'mock-state',
  assistantHistory: 'assistant-history',
} as const

export function readStorage<T>(key: string): T | null {
  try {
    const raw = Taro.getStorageSync(STORAGE_PREFIX + key)
    if (!raw) return null
    if (typeof raw === 'string') {
      return JSON.parse(raw) as T
    }
    return raw as T
  } catch {
    return null
  }
}

export function writeStorage<T>(key: string, value: T): void {
  try {
    Taro.setStorageSync(STORAGE_PREFIX + key, JSON.stringify(value))
  } catch {
    // 存储失败不阻断主流程（例如存储配额已满）
  }
}

export function removeStorage(key: string): void {
  try {
    Taro.removeStorageSync(STORAGE_PREFIX + key)
  } catch {
    // ignore
  }
}
