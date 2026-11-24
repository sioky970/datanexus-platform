/** mock 层公共类型：同时供真实 mock 与生产构建的空实现使用（仅类型，编译后无运行时代码） */

export interface MockRequestInput {
  method: string
  path: string
  data?: Record<string, any>
}

export interface MockResponse {
  statusCode: number
  data: unknown
}
