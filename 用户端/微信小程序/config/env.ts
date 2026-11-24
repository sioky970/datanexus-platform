/**
 * 编译期环境变量解析（Node 侧执行，值经 defineConstants 注入小程序运行时）
 *
 * 支持的环境变量：
 * - WX_API_BASE  接口基地址，默认 https://api.datanexus-agent.com
 * - WX_USE_MOCK  是否启用 mock 登录层，开发模式默认 true，生产构建默认 false
 *
 * PowerShell 示例：$env:WX_USE_MOCK="false"; npm run build:weapp
 */

export const DEFAULT_API_BASE = 'https://api.datanexus-agent.com'

export function resolveApiBase(fallback: string = DEFAULT_API_BASE): string {
  const raw = process.env.WX_API_BASE
  const base = raw && raw.trim() ? raw.trim() : fallback
  return base.replace(/\/+$/, '')
}

export function resolveUseMock(fallback: boolean): boolean {
  const raw = process.env.WX_USE_MOCK
  if (raw === undefined || raw.trim() === '') return fallback
  return raw.trim() === 'true' || raw.trim() === '1'
}
