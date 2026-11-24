import type { MockRequestInput, MockResponse } from './types'

/**
 * 生产构建空实现（由 config/prod.ts 的 alias 替换 ./wx-auth-mock）
 * 作用：确保 mock 数据、mock 票据与演示账号不会被打进正式产物。
 */
export async function dispatchMock(_input: MockRequestInput): Promise<MockResponse | null> {
  return null
}
