import path from 'node:path'
import { resolveApiBase, resolveUseMock } from './env'

// 生产构建：接口指向 https://api.datanexus-agent.com，默认关闭 mock（真机与体验版必须走真实接口）
export default {
  alias: {
    // 生产构建用空实现替换 mock：产物中不包含 mock 数据、票据与演示账号
    '@mock': path.resolve(__dirname, '../src/services/mock/wx-auth-mock.noop'),
  },
  defineConstants: {
    WX_API_BASE: JSON.stringify(resolveApiBase()),
    WX_USE_MOCK: JSON.stringify(resolveUseMock(false)),
    WX_BUILD_ENV: JSON.stringify('production'),
  },
}
