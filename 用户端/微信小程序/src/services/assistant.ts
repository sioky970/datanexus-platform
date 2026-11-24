import { get, post, refreshAccessToken, API_BASE } from './request'
import { currentAccessToken } from '../stores/session'

/**
 * 小程序 AI 经营助手服务
 *
 * - 上下文：GET /api/wx/assistant/context（可切换店铺 / 行业 / 数据覆盖）
 * - 对话：POST /api/wx/assistant/chat（SSE 流式，服务端返回纯 ASCII JSON，便于按字节切行）
 * - 鉴权与主平台一致：Authorization: Bearer <token>；401 时单飞刷新后重试一次
 *
 * 说明：流式请求需要底层 RequestTask.onChunkReceived，因此直接使用 wx.request；
 * 本项目仅编译微信小程序（weapp），不涉及多端。
 */

declare const wx: any

export interface AssistantShop {
  id: string
  jdShopId?: string
  name: string
  status?: string
  bindStatus?: string
}

export interface AssistantContext {
  activeShopId: string
  primaryShopId: string
  shops: AssistantShop[]
  industryName: string
  subIndustry: string
  dataDate: string
  hasData: boolean
}

export interface AssistantMessage {
  role: 'user' | 'assistant'
  content: string
}

export interface AssistantStreamHandlers {
  onStart?: (requestId: string) => void
  onDelta: (text: string) => void
  /** suggestions 由后端在 done 事件中下发（模型漏输出时后端会补齐） */
  onDone: (suggestions: string[]) => void
  onError: (message: string) => void
}

export interface AssistantStreamHandle {
  abort: () => void
}

const CHAT_PATH = '/api/wx/assistant/chat'
const CHAT_TIMEOUT = 120_000
const SSE_SEPARATOR = '\n\n'

interface ChatPayload {
  shopId?: string
  messages: AssistantMessage[]
}

interface SSEEvent {
  type?: string
  content?: string
  message?: string
  requestId?: string
  suggestions?: string[]
}

function normalizeSuggestions(list: unknown): string[] {
  if (!Array.isArray(list)) return []
  return list
    .filter((item): item is string => typeof item === 'string' && item.trim().length > 0)
    .map((item) => item.trim())
    .slice(0, 3)
}

export function fetchAssistantContext(): Promise<AssistantContext> {
  return get<AssistantContext>('/api/wx/assistant/context')
}

export interface AssistantTopic {
  text: string
  level: 'basic' | 'advanced'
}

/**
 * 新建对话时生成 3 个话题：2 个延续历史关注点（basic）+ 1 个拓展（advanced）。
 * interests 传最近几条用户提问，后端据此让模型承上启下。
 */
export function fetchAssistantTopics(interests: string[]): Promise<AssistantTopic[]> {
  return post<{ topics: AssistantTopic[] }>('/api/wx/assistant/topics', {
    interests: interests.slice(0, 8),
  }).then((result) => {
    const list = Array.isArray(result?.topics) ? result.topics : []
    return list
      .filter((item) => item && typeof item.text === 'string' && item.text.trim())
      .map((item) => ({
        text: item.text.trim(),
        level: item.level === 'advanced' ? ('advanced' as const) : ('basic' as const),
      }))
      .slice(0, 3)
  })
}

/** 增量 UTF-8 解码：SSE 正文为 ASCII，错误响应可能是中文，需要兼容跨 chunk 截断 */
function createUtf8Decoder(): (buffer: ArrayBuffer) => string {
  let carry: number[] = []
  return (buffer: ArrayBuffer): string => {
    const incoming = Array.from(new Uint8Array(buffer))
    const bytes = carry.length > 0 ? carry.concat(incoming) : incoming
    carry = []
    let output = ''
    let index = 0
    while (index < bytes.length) {
      const first = bytes[index]
      if (first < 0x80) {
        output += String.fromCharCode(first)
        index += 1
        continue
      }
      let need = 0
      let codePoint = 0
      if ((first & 0xe0) === 0xc0) {
        need = 1
        codePoint = first & 0x1f
      } else if ((first & 0xf0) === 0xe0) {
        need = 2
        codePoint = first & 0x0f
      } else if ((first & 0xf8) === 0xf0) {
        need = 3
        codePoint = first & 0x07
      } else {
        index += 1
        continue
      }
      if (index + need >= bytes.length) {
        carry = bytes.slice(index)
        break
      }
      for (let offset = 1; offset <= need; offset += 1) {
        codePoint = (codePoint << 6) | (bytes[index + offset] & 0x3f)
      }
      output += String.fromCodePoint(codePoint)
      index += need + 1
    }
    return output
  }
}

function readEnvelopeMessage(raw: string): string {
  const text = raw.trim()
  if (!text) return ''
  try {
    const payload = JSON.parse(text)
    if (payload && typeof payload.msg === 'string') return payload.msg
  } catch {
    // 非 JSON（例如网关错误页）
  }
  return ''
}

/**
 * 发起流式对话。返回句柄可主动中断（例如用户点「停止」或离开页面）。
 */
export function streamAssistantChat(
  payload: ChatPayload,
  handlers: AssistantStreamHandlers,
): AssistantStreamHandle {
  let task: any = null
  let aborted = false
  let refreshed = false
  let started = false
  let finished = false
  const decode = createUtf8Decoder()
  let textBuffer = ''
  let rawBuffer = ''

  const finishOnce = (): boolean => {
    if (finished) return false
    finished = true
    return true
  }

  const emitEvents = (chunkText: string): void => {
    textBuffer += chunkText
    const blocks = textBuffer.split(SSE_SEPARATOR)
    textBuffer = blocks.pop() ?? ''
    for (const block of blocks) {
      for (const line of block.split('\n')) {
        const trimmed = line.trim()
        if (!trimmed.startsWith('data:')) continue
        const jsonText = trimmed.slice(5).trim()
        if (!jsonText) continue
        let event: SSEEvent | null = null
        try {
          event = JSON.parse(jsonText) as SSEEvent
        } catch {
          continue
        }
        if (!event) continue
        if (event.type === 'start') {
          started = true
          handlers.onStart?.(event.requestId || '')
        } else if (event.type === 'delta') {
          if (event.content) handlers.onDelta(event.content)
        } else if (event.type === 'done') {
          if (finishOnce()) handlers.onDone(normalizeSuggestions(event.suggestions))
        } else if (event.type === 'error') {
          if (finishOnce()) handlers.onError(event.message || 'AI 服务暂时不可用，请稍后重试')
        }
      }
    }
  }

  const start = (): void => {
    if (aborted) return
    textBuffer = ''
    rawBuffer = ''
    started = false
    finished = false

    const token = currentAccessToken()
    const header: Record<string, string> = { 'Content-Type': 'application/json' }
    if (token) header.Authorization = `Bearer ${token}`

    task = wx.request({
      url: `${API_BASE}${CHAT_PATH}`,
      method: 'POST',
      header,
      data: JSON.stringify({ shopId: payload.shopId || undefined, messages: payload.messages }),
      timeout: CHAT_TIMEOUT,
      enableChunked: true,
      responseType: 'arraybuffer',
      success: (response: any) => {
        if (aborted) return
        const statusCode = Number(response?.statusCode || 0)
        if (statusCode === 401 && !refreshed) {
          refreshed = true
          refreshAccessToken()
            .then((ok) => {
              if (aborted) return
              if (ok) {
                start()
              } else if (finishOnce()) {
                handlers.onError('登录状态已失效，请重新进入小程序')
              }
            })
            .catch(() => {
              if (finishOnce()) handlers.onError('登录状态已失效，请重新进入小程序')
            })
          return
        }
        if (statusCode >= 400) {
          let raw = rawBuffer
          if (!raw && response?.data) {
            try {
              raw =
                response.data instanceof ArrayBuffer
                  ? createUtf8Decoder()(response.data)
                  : String(response.data)
            } catch {
              raw = ''
            }
          }
          if (finishOnce()) {
            handlers.onError(readEnvelopeMessage(raw) || 'AI 服务暂时不可用，请稍后重试')
          }
          return
        }
        // 流未以 done 事件收尾时（网络提前断开），给出可重试提示
        if (!started) {
          if (finishOnce()) handlers.onError('AI 服务未返回内容，请稍后重试')
          return
        }
        if (!finished) {
          if (finishOnce()) handlers.onDone([])
        }
      },
      fail: () => {
        if (aborted || finished) return
        if (finishOnce()) handlers.onError('网络连接异常，请检查网络后重试')
      },
    })

    if (task && typeof task.onChunkReceived === 'function') {
      task.onChunkReceived((chunk: { data: ArrayBuffer }) => {
        if (aborted) return
        const text = decode(chunk.data)
        if (!text) return
        rawBuffer += text
        emitEvents(text)
      })
    }
  }

  start()

  return {
    abort: () => {
      aborted = true
      if (task && typeof task.abort === 'function') {
        try {
          task.abort()
        } catch {
          // ignore
        }
      }
    },
  }
}
