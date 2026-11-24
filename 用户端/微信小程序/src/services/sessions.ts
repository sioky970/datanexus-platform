import { readStorage, removeStorage, writeStorage } from '../utils/storage'

/**
 * AI 对话会话存储（本机多会话）
 *
 * 结构：
 * - 索引：assistant-sessions → ChatSessionMeta[]（标题、时间、消息数）
 * - 正文：assistant-session-<id> → ChatMessageRecord[]
 * - 当前会话：assistant-active-session → sessionId
 *
 * 旧版单会话数据（assistant-history）在首次初始化时自动迁移为一个会话，迁移后删除旧键。
 */

export type ChatRole = 'user' | 'assistant'

export interface ChatMessageRecord {
  id: string
  role: ChatRole
  content: string
  /** 本地提示（切换店铺等），不计入消息数、不参与上下文 */
  local?: boolean
  error?: boolean
  /** 可视化数据在本地的 id */
  vizId?: string
  /** 模型给出的推荐追问（仅最新一条回答展示） */
  suggestions?: string[]
}

export interface ChatSessionMeta {
  id: string
  title: string
  createdAt: number
  updatedAt: number
  messageCount: number
}

const INDEX_KEY = 'assistant-sessions'
const SESSION_PREFIX = 'assistant-session-'
const ACTIVE_KEY = 'assistant-active-session'
const LEGACY_HISTORY_KEY = 'assistant-history'
const MAX_SESSIONS = 30
const MAX_MESSAGES = 40
const DEFAULT_TITLE = '新对话'
const MAX_TITLE_LENGTH = 18

export function createSessionId(): string {
  return `s_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`
}

/** 会话标题取首条用户提问，超长截断 */
function deriveTitle(messages: ChatMessageRecord[]): string {
  const first = messages.find((item) => item.role === 'user' && !item.local && item.content.trim())
  if (!first) return DEFAULT_TITLE
  const text = first.content.replace(/\s+/g, ' ').trim()
  return text.length > MAX_TITLE_LENGTH ? `${text.slice(0, MAX_TITLE_LENGTH)}…` : text
}

function readIndex(): ChatSessionMeta[] {
  const list = readStorage<ChatSessionMeta[]>(INDEX_KEY)
  if (!Array.isArray(list)) return []
  return list.filter((item) => item && typeof item.id === 'string' && item.id)
}

function writeIndex(list: ChatSessionMeta[]): void {
  writeStorage(INDEX_KEY, list)
}

export function listSessions(): ChatSessionMeta[] {
  return readIndex().sort((a, b) => (b.updatedAt || 0) - (a.updatedAt || 0))
}

export function loadSessionMessages(id: string): ChatMessageRecord[] {
  if (!id) return []
  const saved = readStorage<ChatMessageRecord[]>(SESSION_PREFIX + id)
  if (!Array.isArray(saved)) return []
  return saved.filter((item) => item && (item.role === 'user' || item.role === 'assistant'))
}

/** 覆盖保存某会话消息，并同步索引（标题/时间/条数）；返回最新索引 */
export function saveSessionMessages(id: string, messages: ChatMessageRecord[]): ChatSessionMeta[] {
  if (!id) return listSessions()
  const trimmed = messages.slice(-MAX_MESSAGES)
  writeStorage(SESSION_PREFIX + id, trimmed)

  const now = Date.now()
  const messageCount = trimmed.filter((item) => !item.local).length
  const index = readIndex()
  const existing = index.find((item) => item.id === id)
  if (existing) {
    existing.title = deriveTitle(trimmed)
    existing.updatedAt = now
    existing.messageCount = messageCount
  } else {
    index.push({
      id,
      title: deriveTitle(trimmed),
      createdAt: now,
      updatedAt: now,
      messageCount,
    })
  }

  const sorted = index.sort((a, b) => (b.updatedAt || 0) - (a.updatedAt || 0))
  sorted.slice(MAX_SESSIONS).forEach((item) => removeStorage(SESSION_PREFIX + item.id))
  const kept = sorted.slice(0, MAX_SESSIONS)
  writeIndex(kept)
  return kept
}

export function deleteSession(id: string): ChatSessionMeta[] {
  if (!id) return listSessions()
  removeStorage(SESSION_PREFIX + id)
  const kept = readIndex().filter((item) => item.id !== id)
  writeIndex(kept)
  if (getActiveSessionId() === id) setActiveSessionId(kept[0]?.id || '')
  return kept.sort((a, b) => (b.updatedAt || 0) - (a.updatedAt || 0))
}

export function clearAllSessions(): void {
  readIndex().forEach((item) => removeStorage(SESSION_PREFIX + item.id))
  writeIndex([])
  setActiveSessionId('')
}

export function getActiveSessionId(): string {
  const id = readStorage<string>(ACTIVE_KEY)
  return typeof id === 'string' ? id : ''
}

export function setActiveSessionId(id: string): void {
  writeStorage(ACTIVE_KEY, id)
}

/**
 * 首页初始化：返回会话索引与当前会话 id；并把旧版单会话历史迁移为一条会话。
 */
export function ensureSessions(): { sessions: ChatSessionMeta[]; activeId: string } {
  let sessions = listSessions()

  if (!sessions.length) {
    const legacy = readStorage<ChatMessageRecord[]>(LEGACY_HISTORY_KEY)
    if (Array.isArray(legacy) && legacy.length) {
      const id = createSessionId()
      sessions = saveSessionMessages(id, legacy)
      removeStorage(LEGACY_HISTORY_KEY)
      setActiveSessionId(id)
      return { sessions, activeId: id }
    }
  }

  let activeId = getActiveSessionId()
  if (activeId && !sessions.some((item) => item.id === activeId)) {
    activeId = ''
  }
  if (!activeId && sessions.length) {
    activeId = sessions[0].id
    setActiveSessionId(activeId)
  }
  return { sessions, activeId }
}
