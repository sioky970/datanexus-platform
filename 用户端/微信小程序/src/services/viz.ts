import { readStorage, removeStorage, writeStorage } from '../utils/storage'

/**
 * AI 回答中的可视化数据（viz 协议）
 *
 * 后端系统提示词约束模型输出「一段话总结 + 一个 viz 数据块」。本文件负责：
 * - 从流式文本中剥离 viz 代码块（流式中未闭合时只保留总结）
 * - 校验并规整视图数据（非法视图直接丢弃，不影响正文展示）
 * - 按 id 落本地存储，供分包可视化页读取
 *
 * 协议见《小程序 AI 经营助手》README 9.1 节。
 */

export interface VizSeries {
  name: string
  data: Array<number | null>
}

export interface VizChartView {
  type: 'line' | 'bar'
  title: string
  unit?: string
  categories: string[]
  series: VizSeries[]
}

export interface VizPieView {
  type: 'pie'
  title: string
  unit?: string
  items: Array<{ name: string; value: number }>
}

export interface VizTableView {
  type: 'table'
  title: string
  columns: string[]
  rows: string[][]
}

export type VizView = VizChartView | VizPieView | VizTableView

const MAX_VIEWS = 3
const MAX_CATEGORIES = 31
const MAX_SERIES = 4
const MAX_PIE_ITEMS = 12
const MAX_TABLE_COLUMNS = 6
const MAX_TABLE_ROWS = 12

const VIZ_KEY_PREFIX = 'assistant-viz-'
const VIZ_INDEX_KEY = 'assistant-viz-index'
const VIZ_KEEP = 20

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function toText(value: unknown): string {
  if (typeof value === 'string') return value.trim()
  if (typeof value === 'number' && Number.isFinite(value)) return String(value)
  return ''
}

function normalizeChartView(raw: any): VizChartView | null {
  const categories = Array.isArray(raw?.categories)
    ? raw.categories.slice(0, MAX_CATEGORIES).map(toText)
    : []
  if (!categories.length) return null

  const series: VizSeries[] = []
  if (Array.isArray(raw?.series)) {
    raw.series.slice(0, MAX_SERIES).forEach((item: any) => {
      if (!Array.isArray(item?.data)) return
      const data = categories.map((_: string, index: number) => {
        const value = item.data[index]
        return isFiniteNumber(value) ? Math.round(value * 100) / 100 : null
      })
      if (!data.some((value) => value !== null)) return
      series.push({ name: toText(item.name) || '数值', data })
    })
  }
  if (!series.length) return null

  return {
    type: raw.type === 'bar' ? 'bar' : 'line',
    title: toText(raw.title) || '数据趋势',
    unit: toText(raw.unit) || undefined,
    categories,
    series,
  }
}

function normalizePieView(raw: any): VizPieView | null {
  if (!Array.isArray(raw?.items)) return null
  const items: Array<{ name: string; value: number }> = []
  raw.items.slice(0, MAX_PIE_ITEMS).forEach((item: any) => {
    const value = item?.value
    if (!isFiniteNumber(value) || value <= 0) return
    const name = toText(item.name)
    if (!name) return
    items.push({ name, value: Math.round(value * 100) / 100 })
  })
  if (items.length < 2) return null
  return {
    type: 'pie',
    title: toText(raw.title) || '构成占比',
    unit: toText(raw.unit) || undefined,
    items,
  }
}

function normalizeTableView(raw: any): VizTableView | null {
  const columns = Array.isArray(raw?.columns)
    ? raw.columns.slice(0, MAX_TABLE_COLUMNS).map(toText).filter(Boolean)
    : []
  if (columns.length < 2) return null

  const rows: string[][] = []
  if (Array.isArray(raw?.rows)) {
    raw.rows.slice(0, MAX_TABLE_ROWS).forEach((row: any) => {
      if (!Array.isArray(row)) return
      const cells = columns.map((_: string, index: number) => toText(row[index]))
      if (!cells.some(Boolean)) return
      rows.push(cells)
    })
  }
  if (!rows.length) return null

  return {
    type: 'table',
    title: toText(raw.title) || '数据明细',
    columns,
    rows,
  }
}

function normalizeViews(payload: any): VizView[] {
  const list = Array.isArray(payload?.views) ? payload.views : []
  const views: VizView[] = []
  for (const raw of list) {
    if (views.length >= MAX_VIEWS) break
    if (!raw || typeof raw !== 'object') continue
    let view: VizView | null = null
    if (raw.type === 'pie') view = normalizePieView(raw)
    else if (raw.type === 'table') view = normalizeTableView(raw)
    else if (raw.type === 'line' || raw.type === 'bar') view = normalizeChartView(raw)
    if (view) views.push(view)
  }
  return views
}

/**
 * 清理正文中不应展示的残留：行尾未闭合的强调标记、多余空白。
 * 保留 Markdown 结构（标题/列表/加粗等），交由 components/markdown 渲染。
 */
function sanitizeSummary(text: string): string {
  return text
    .replace(/[*_`]{1,3}$/, '')
    .replace(/[ \t]{2,}/g, ' ')
    .replace(/\n{3,}/g, '\n\n')
    .trim()
}

export interface ParsedAssistantContent {
  /** 可直接展示的总结正文（已移除 viz/sugg 数据块，Markdown 由渲染组件解析） */
  text: string
  /** 可视化视图；流式未闭合或解析失败时为空 */
  views: VizView[]
  /** 模型给出的推荐追问（最多 3 条） */
  suggestions: string[]
}

function parseSuggestions(body: string): string[] {
  try {
    const payload = JSON.parse(body)
    const list = Array.isArray(payload)
      ? payload
      : Array.isArray((payload as any)?.suggestions)
        ? (payload as any).suggestions
        : []
    return list.map(toText).filter(Boolean).slice(0, 3)
  } catch {
    return []
  }
}

/**
 * 解析 AI 回答：剥离 viz / sugg 数据块，输出正文、图表视图与推荐追问。
 *
 * - 数据块可出现在任意位置，按语言标记分别处理
 * - 流式过程中未闭合的块只截断不解析，避免半截 JSON 造成抖动
 * - viz 块 JSON 非法时丢弃；json 块不含 views 时按普通内容保留，避免吞掉正文
 */
export function parseAssistantContent(raw: string): ParsedAssistantContent {
  const source = raw || ''
  const blockPattern = /```\s*(viz|sugg|json)\s*\n?([\s\S]*?)```/gi
  const blocks: Array<{ lang: string; body: string; raw: string; start: number; end: number }> = []

  let match: RegExpExecArray | null = null
  while ((match = blockPattern.exec(source)) !== null) {
    blocks.push({
      lang: (match[1] || '').toLowerCase(),
      body: (match[2] || '').trim(),
      raw: match[0],
      start: match.index,
      end: match.index + match[0].length,
    })
  }

  // 未闭合的数据块（流式中）：正文截止到块起点
  const lastEnd = blocks.length ? blocks[blocks.length - 1].end : 0
  const tail = source.slice(lastEnd)
  const openMatch = tail.match(/```\s*(?:viz|sugg|json)?/i)
  const limit = openMatch && openMatch.index !== undefined ? lastEnd + openMatch.index : source.length

  let text = ''
  let cursor = 0
  const views: VizView[] = []
  let suggestions: string[] = []

  for (const block of blocks) {
    if (block.start >= limit) break
    text += source.slice(cursor, Math.max(cursor, block.start))
    cursor = Math.min(block.end, limit)

    if (block.lang === 'sugg') {
      const parsed = parseSuggestions(block.body)
      if (parsed.length) suggestions = parsed
      continue
    }
    if (!block.body) continue

    let payload: any = null
    try {
      payload = JSON.parse(block.body)
    } catch {
      payload = null
    }
    if (payload && typeof payload === 'object' && Array.isArray(payload.views)) {
      views.push(...normalizeViews(payload))
    } else if (block.lang === 'json') {
      // 普通 JSON 代码块：保留原文，避免内容丢失
      text += block.raw
    }
  }
  text += source.slice(cursor, limit)

  return {
    text: sanitizeSummary(text),
    views: views.slice(0, MAX_VIEWS),
    suggestions,
  }
}

/** 把视图数据存到本地，返回可写入消息记录的 id（消息只存 id，避免历史体积膨胀） */
export function saveVizViews(views: VizView[]): string {
  if (!views.length) return ''
  const id = `v_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`
  writeStorage(VIZ_KEY_PREFIX + id, views)

  const index = readStorage<string[]>(VIZ_INDEX_KEY)
  const keep = [id, ...(Array.isArray(index) ? index : [])].slice(0, VIZ_KEEP)
  if (Array.isArray(index)) {
    index
      .filter((item) => !keep.includes(item))
      .forEach((item) => removeStorage(VIZ_KEY_PREFIX + item))
  }
  writeStorage(VIZ_INDEX_KEY, keep)
  return id
}

export function loadVizViews(id: string): VizView[] {
  if (!id) return []
  const saved = readStorage<VizView[]>(VIZ_KEY_PREFIX + id)
  return Array.isArray(saved) ? saved : []
}
