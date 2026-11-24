/** 接口响应信封：与 Go 平台后端保持一致，成功码是 20000（不是 0） */
export interface ApiEnvelope<T = unknown> {
  code: number
  msg: string
  data: T
  traceId?: string
}

export const API_SUCCESS_CODE = 20000

/** 业务错误码（与技术方案 2.8 一致；后端实现时应统一登记） */
export const ApiCode = {
  JSON_PARSE_FAILED: 40001,
  PARAM_MISSING: 40002,
  BAD_CREDENTIALS: 40011,
  WX_CODE_INVALID: 40101,
  BIND_TICKET_INVALID: 40102,
  PHONE_VERIFY_FAILED: 40103,
  ACCOUNT_EXPIRED: 40312,
  ACCOUNT_DISABLED: 40313,
  ACCOUNT_NOT_FOUND: 40401,
  WX_ALREADY_BOUND: 40901,
  PHONE_MULTI_MATCH: 40902,
  ACCOUNT_ALREADY_BOUND: 40903,
  TOO_FREQUENT: 42901,
  INTERNAL_ERROR: 50001,
  /** 客户端本地错误（非后端返回）：网络异常 */
  NETWORK_ERROR: -1,
  /** 客户端本地错误（非后端返回）：响应格式非法 */
  BAD_RESPONSE: -2,
} as const

/** 统一的接口错误对象，页面按 code 分支处理，不依赖 msg 文案 */
export class ApiError extends Error {
  readonly code: number
  readonly httpStatus: number
  readonly traceId?: string

  constructor(code: number, message: string, httpStatus = 0, traceId?: string) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.httpStatus = httpStatus
    this.traceId = traceId
  }
}

const CODE_MESSAGES: Record<number, string> = {
  [ApiCode.JSON_PARSE_FAILED]: '请求参数格式有误',
  [ApiCode.PARAM_MISSING]: '缺少必要参数',
  [ApiCode.BAD_CREDENTIALS]: '账号或密码不正确',
  [ApiCode.WX_CODE_INVALID]: '微信登录凭证已失效，请重试',
  [ApiCode.BIND_TICKET_INVALID]: '绑定凭证已过期，请重新登录',
  [ApiCode.PHONE_VERIFY_FAILED]: '手机号验证失败，请重试或改用账号密码绑定',
  [ApiCode.ACCOUNT_EXPIRED]: '账号已到期，请联系管理员',
  [ApiCode.ACCOUNT_DISABLED]: '账号已停用，请联系管理员',
  [ApiCode.ACCOUNT_NOT_FOUND]: '未找到对应账号，请使用账号密码绑定或联系管理员',
  [ApiCode.WX_ALREADY_BOUND]: '当前微信已绑定其他账号，请先解绑或联系管理员',
  [ApiCode.PHONE_MULTI_MATCH]: '该手机号匹配到多个账号，请使用账号密码绑定',
  [ApiCode.ACCOUNT_ALREADY_BOUND]: '该账号已绑定其他微信，请先解绑旧微信',
  [ApiCode.TOO_FREQUENT]: '操作过于频繁，请稍后再试',
  [ApiCode.INTERNAL_ERROR]: '服务暂时不可用，请稍后重试',
  [ApiCode.NETWORK_ERROR]: '网络连接异常，请检查网络后重试',
  [ApiCode.BAD_RESPONSE]: '服务响应异常，请稍后重试',
}

/** 把任意异常归一为可展示的文案；后端 5xx 时附带 traceId 便于客服排查 */
export function resolveErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const base = CODE_MESSAGES[error.code] || error.message || '请求失败'
    return error.traceId ? `${base}（追踪号 ${error.traceId}）` : base
  }
  if (error instanceof Error && error.message) return error.message
  return '请求失败，请稍后重试'
}
