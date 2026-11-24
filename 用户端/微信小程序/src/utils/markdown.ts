/**
 * 轻量 Markdown 解析器（小程序端自研，无第三方依赖）
 *
 * 支持范围按 AI 回答的实际需要裁剪：
 * - 块级：标题（# ~ ######，渲染时收敛为 3 级）、段落、有序/无序列表、引用、代码块、分割线、表格
 * - 行内：加粗（** / __）、斜体（* / _）、行内代码（`）
 *
 * 说明：不引用外部库，避免主包体积增长；产出的 token 交由 components/markdown 渲染。
 */

export interface MdInline {
  type: 'text' | 'bold' | 'italic' | 'code'
  value: string
}

export type MdBlock =
  | { type: 'heading'; level: number; inlines: MdInline[] }
  | { type: 'paragraph'; inlines: MdInline[] }
  | { type: 'list'; ordered: boolean; items: MdInline[][] }
  | { type: 'quote'; inlines: MdInline[] }
  | { type: 'code'; value: string }
  | { type: 'divider' }
  | { type: 'table'; header: MdInline[][]; rows: MdInline[][][] }

const MAX_TABLE_COLUMNS = 6
const MAX_TABLE_ROWS = 12

const HEADING_PATTERN = /^\s{0,3}(#{1,6})\s+(.*)$/
const UL_PATTERN = /^\s{0,3}[-*+]\s+(.*)$/
const OL_PATTERN = /^\s{0,3}\d+[.)]\s+(.*)$/
const QUOTE_PATTERN = /^\s{0,3}>\s?(.*)$/
const DIVIDER_PATTERN = /^\s{0,3}([-*_])\1{2,}\s*$/
const TABLE_ROW_PATTERN = /^\s*\|.*\|\s*$/
const TABLE_DIVIDER_PATTERN = /^\s*\|[\s:|-]+\|\s*$/
const FENCE_PATTERN = /^\s*```/

/** 行内解析：只做单层配对，AI 回答里极少出现嵌套强调 */
export function parseInline(text: string): MdInline[] {
  const source = text || ''
  const nodes: MdInline[] = []
  // 正则在使用处创建，避免模块级带 g 标志的共享状态在并发解析时互相干扰
  const pattern = /(\*\*[^*\n]+\*\*|__[^_\n]+__|`[^`\n]+`|\*[^*\n]+\*|_[^_\n]+_)/g
  let lastIndex = 0
  let match: RegExpExecArray | null = null

  while ((match = pattern.exec(source)) !== null) {
    if (match.index > lastIndex) {
      nodes.push({ type: 'text', value: source.slice(lastIndex, match.index) })
    }
    const token = match[0]
    if (token.startsWith('**') || token.startsWith('__')) {
      nodes.push({ type: 'bold', value: token.slice(2, -2) })
    } else if (token.startsWith('`')) {
      nodes.push({ type: 'code', value: token.slice(1, -1) })
    } else {
      nodes.push({ type: 'italic', value: token.slice(1, -1) })
    }
    lastIndex = match.index + token.length
  }

  if (lastIndex < source.length) {
    nodes.push({ type: 'text', value: source.slice(lastIndex) })
  }
  return nodes.length ? nodes : [{ type: 'text', value: source }]
}

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  return trimmed.split('|').map((cell) => cell.trim())
}

function isBlockStart(line: string): boolean {
  return (
    FENCE_PATTERN.test(line) ||
    HEADING_PATTERN.test(line) ||
    UL_PATTERN.test(line) ||
    OL_PATTERN.test(line) ||
    QUOTE_PATTERN.test(line) ||
    DIVIDER_PATTERN.test(line) ||
    TABLE_ROW_PATTERN.test(line)
  )
}

export function parseMarkdown(source: string): MdBlock[] {
  const lines = (source || '').replace(/\r\n?/g, '\n').split('\n')
  const blocks: MdBlock[] = []
  let index = 0

  while (index < lines.length) {
    const line = lines[index]
    if (!line.trim()) {
      index += 1
      continue
    }

    // 代码块
    if (FENCE_PATTERN.test(line)) {
      const body: string[] = []
      index += 1
      while (index < lines.length && !FENCE_PATTERN.test(lines[index])) {
        body.push(lines[index])
        index += 1
      }
      if (index < lines.length) index += 1
      blocks.push({ type: 'code', value: body.join('\n') })
      continue
    }

    // 分割线
    if (DIVIDER_PATTERN.test(line)) {
      blocks.push({ type: 'divider' })
      index += 1
      continue
    }

    // 标题
    const heading = line.match(HEADING_PATTERN)
    if (heading) {
      blocks.push({
        type: 'heading',
        level: Math.min(heading[1].length, 3),
        inlines: parseInline(heading[2].trim()),
      })
      index += 1
      continue
    }

    // 表格（需要紧跟一行分隔行）
    if (
      TABLE_ROW_PATTERN.test(line) &&
      index + 1 < lines.length &&
      TABLE_DIVIDER_PATTERN.test(lines[index + 1])
    ) {
      const headerCells = splitTableRow(line).slice(0, MAX_TABLE_COLUMNS)
      index += 2
      const rows: MdInline[][][] = []
      while (index < lines.length && TABLE_ROW_PATTERN.test(lines[index]) && rows.length < MAX_TABLE_ROWS) {
        const cells = splitTableRow(lines[index]).slice(0, headerCells.length)
        rows.push(cells.map((cell) => parseInline(cell)))
        index += 1
      }
      if (headerCells.length >= 2) {
        blocks.push({
          type: 'table',
          header: headerCells.map((cell) => parseInline(cell)),
          rows,
        })
      }
      continue
    }

    // 引用
    if (QUOTE_PATTERN.test(line)) {
      const quoteLines: string[] = []
      while (index < lines.length) {
        const quoted = lines[index].match(QUOTE_PATTERN)
        if (!quoted) break
        quoteLines.push(quoted[1])
        index += 1
      }
      blocks.push({ type: 'quote', inlines: parseInline(quoteLines.join(' ').trim()) })
      continue
    }

    // 列表（连续同类型项合并为一个列表）
    const ulMatch = line.match(UL_PATTERN)
    const olMatch = ulMatch ? null : line.match(OL_PATTERN)
    if (ulMatch || olMatch) {
      const ordered = Boolean(olMatch)
      const pattern = ordered ? OL_PATTERN : UL_PATTERN
      const items: MdInline[][] = []
      while (index < lines.length) {
        const item = lines[index].match(pattern)
        if (!item) break
        items.push(parseInline(item[1].trim()))
        index += 1
      }
      blocks.push({ type: 'list', ordered, items })
      continue
    }

    // 段落：合并连续普通行
    const paragraph: string[] = []
    while (index < lines.length && lines[index].trim() && !isBlockStart(lines[index])) {
      paragraph.push(lines[index].trim())
      index += 1
    }
    if (paragraph.length) {
      blocks.push({ type: 'paragraph', inlines: parseInline(paragraph.join(' ')) })
    } else {
      // 兜底：当前行被判定为块起始但未被任何分支消费，直接跳过避免死循环
      index += 1
    }
  }

  return blocks
}
