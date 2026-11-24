import { ScrollView, Text, View } from '@tarojs/components'
import { ReactNode, useMemo } from 'react'
import { parseMarkdown, MdBlock, MdInline } from '../../utils/markdown'
import './index.scss'

/**
 * AI 回答的 Markdown 渲染（Taro 组件树，不依赖 rich-text / 第三方库）
 *
 * 实现要点：
 * - 行内节点用普通函数返回 Text 数组（而不是自定义组件），确保 Taro 把每个 Text
 *   真正编译成 <text> 节点；若用组件包在 Text 内，微信渲染层会丢失 className 样式，
 *   表现就是「** 原样显示、没有加粗」。
 * - 块级容器统一用 View，行内 Text 作为其直接子节点，文字流与换行由 View 承担。
 * - 只用于 AI 回答气泡；用户输入仍按纯文本展示。
 */

function renderInlines(nodes: MdInline[]): ReactNode[] {
  return nodes.map((node, index) => {
    if (node.type === 'bold') {
      return (
        <Text key={index} className="md-strong">
          {node.value}
        </Text>
      )
    }
    if (node.type === 'italic') {
      return (
        <Text key={index} className="md-em">
          {node.value}
        </Text>
      )
    }
    if (node.type === 'code') {
      return (
        <Text key={index} className="md-code">
          {node.value}
        </Text>
      )
    }
    return <Text key={index}>{node.value}</Text>
  })
}

function renderBlock(block: MdBlock, index: number) {
  switch (block.type) {
    case 'heading':
      return (
        <View key={index} className={`md-heading md-heading--${block.level}`}>
          {renderInlines(block.inlines)}
        </View>
      )
    case 'paragraph':
      return (
        <View key={index} className="md-paragraph">
          {renderInlines(block.inlines)}
        </View>
      )
    case 'list':
      return (
        <View key={index} className="md-list">
          {block.items.map((item, itemIndex) => (
            <View key={itemIndex} className="md-list__item">
              <Text className="md-list__mark">{block.ordered ? `${itemIndex + 1}.` : '•'}</Text>
              <View className="md-list__body">{renderInlines(item)}</View>
            </View>
          ))}
        </View>
      )
    case 'quote':
      return (
        <View key={index} className="md-quote">
          {renderInlines(block.inlines)}
        </View>
      )
    case 'code':
      return (
        <View key={index} className="md-pre">
          <Text className="md-pre__text">{block.value}</Text>
        </View>
      )
    case 'divider':
      return <View key={index} className="md-divider" />
    case 'table':
      return (
        <ScrollView key={index} className="md-table__scroll" scrollX>
          <View className="md-table">
            <View className="md-table__row md-table__row--head">
              {block.header.map((cell, cellIndex) => (
                <View className="md-table__cell" key={`h-${cellIndex}`}>
                  {renderInlines(cell)}
                </View>
              ))}
            </View>
            {block.rows.map((row, rowIndex) => (
              <View className="md-table__row" key={`r-${rowIndex}`}>
                {row.map((cell, cellIndex) => (
                  <View className="md-table__cell" key={`c-${rowIndex}-${cellIndex}`}>
                    {renderInlines(cell)}
                  </View>
                ))}
              </View>
            ))}
          </View>
        </ScrollView>
      )
    default:
      return null
  }
}

export default function Markdown({ content }: { content: string }) {
  const blocks = useMemo(() => parseMarkdown(content), [content])
  if (!blocks.length) return null
  return <View className="md">{blocks.map((block, index) => renderBlock(block, index))}</View>
}
