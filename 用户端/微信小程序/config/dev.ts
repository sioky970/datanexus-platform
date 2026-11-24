import path from 'node:path'
import { resolveApiBase, resolveUseMock } from './env'

// 开发环境：默认指向生产接口域（需在开发者工具勾选「不校验合法域名」），并默认启用 mock 登录层
export default {
  alias: {
    // 开发构建引入真实 mock 实现
    '@mock': path.resolve(__dirname, '../src/services/mock/wx-auth-mock'),
  },
  defineConstants: {
    WX_API_BASE: JSON.stringify(resolveApiBase()),
    WX_USE_MOCK: JSON.stringify(resolveUseMock(true)),
    WX_BUILD_ENV: JSON.stringify('development'),
  },
}
