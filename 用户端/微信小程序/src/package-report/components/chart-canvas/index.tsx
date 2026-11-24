import { useEffect, useState } from 'react'
import { Canvas, Text, View } from '@tarojs/components'
import Taro from '@tarojs/taro'
import './index.scss'

/**
 * 图表运行时（分包 package-report 专用）
 *
 * 说明：
 * - 小程序无 DOM / SVG，图表统一定位为 Canvas 2D（type="2d"）
 * - 该组件只允许出现在分包，主包不得引入任何图表依赖（技术方案 4.3 / 5.3）
 * - 一期用自绘 Canvas 打通渲染链路；正式接入图表库时替换本组件内部实现，
 *   对外仍保持 { categories, series } 数据契约（与 web 端 chart-contract 对齐）
 * - 数值为 null 的点表示缺失：折线断开，不参与坐标轴极值计算
 */

export interface ChartSeries {
  name: string
  data: Array<number | null>
  color?: string
}

export interface ChartData {
  categories: string[]
  series: ChartSeries[]
}

interface ChartCanvasProps {
  chartId: string
  /** 折线/柱状数据；饼图时可省略 */
  data?: ChartData
  type?: 'line' | 'bar' | 'pie'
  /** 饼图数据（type='pie' 时必传） */
  items?: Array<{ name: string; value: number }>
  height?: number
}

type ChartTheme = 'light' | 'dark'

/** 与 app.scss 的 --dn-chart-* 变量同值；Canvas 绘制无法读取 CSS 变量，故在此维护常量 */
const THEME_COLORS: Record<ChartTheme, { series: string[]; grid: string; axisText: string }> = {
  light: {
    series: ['#b3202a', '#9a7418', '#2f6f5e', '#3a5a8c'],
    grid: 'rgba(23, 24, 28, 0.1)',
    axisText: '#6e7076',
  },
  dark: {
    series: ['#e0535c', '#d8b45c', '#5fbfa0', '#7fa0d0'],
    grid: 'rgba(242, 243, 245, 0.12)',
    axisText: '#93989f',
  },
}

const PADDING = { top: 16, right: 16, bottom: 30, left: 44 }

function detectTheme(): ChartTheme {
  try {
    return Taro.getSystemInfoSync().theme === 'dark' ? 'dark' : 'light'
  } catch {
    return 'light'
  }
}

function pickSeries(data: ChartData): ChartSeries[] {
  // 过滤整列无效（全为 null）的序列，避免占位列被当成真实数据渲染
  return data.series.filter((item) => item.data.some((value) => typeof value === 'number' && Number.isFinite(value)))
}

function computeRange(series: ChartSeries[]): { min: number; max: number } {
  const values: number[] = []
  series.forEach((item) => {
    item.data.forEach((value) => {
      if (typeof value === 'number' && Number.isFinite(value)) values.push(value)
    })
  })
  if (!values.length) return { min: 0, max: 1 }
  const min = Math.min(...values)
  const max = Math.max(...values)
  if (min === max) return { min: min - 1, max: max + 1 }
  return { min, max }
}

function drawChart(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  data: ChartData,
  type: 'line' | 'bar',
  theme: ChartTheme,
): void {
  const palette = THEME_COLORS[theme]
  const series = pickSeries(data)
  const plotWidth = width - PADDING.left - PADDING.right
  const plotHeight = height - PADDING.top - PADDING.bottom
  const categories = data.categories || []

  ctx.clearRect(0, 0, width, height)
  if (!series.length || !categories.length || plotWidth <= 0 || plotHeight <= 0) return

  const { min, max } = computeRange(series)

  const scaleY = (value: number) => PADDING.top + plotHeight - ((value - min) / (max - min)) * plotHeight
  const stepX = plotWidth / Math.max(categories.length - 1, 1)
  const scaleX = (index: number) =>
    type === 'bar' ? PADDING.left + (plotWidth / categories.length) * (index + 0.5) : PADDING.left + index * stepX

  // 网格与 Y 轴刻度（配色随系统深浅色）
  ctx.strokeStyle = palette.grid
  ctx.fillStyle = palette.axisText
  ctx.lineWidth = 1
  ctx.font = '10px sans-serif'
  ctx.textAlign = 'right'
  ctx.textBaseline = 'middle'
  for (let i = 0; i <= 4; i += 1) {
    const y = PADDING.top + (plotHeight / 4) * i
    ctx.beginPath()
    ctx.moveTo(PADDING.left, y)
    ctx.lineTo(width - PADDING.right, y)
    ctx.stroke()

    const value = max - ((max - min) / 4) * i
    ctx.fillText(String(Math.round(value * 100) / 100), PADDING.left - 8, y)
  }

  // X 轴标签（数量过多时抽稀）
  ctx.textAlign = 'center'
  ctx.textBaseline = 'top'
  const labelStep = Math.ceil(categories.length / 6)
  categories.forEach((label, index) => {
    if (index % labelStep !== 0 && index !== categories.length - 1) return
    ctx.fillText(String(label), scaleX(index), height - PADDING.bottom + 10)
  })

  if (type === 'bar') {
    const groupWidth = plotWidth / categories.length
    const barWidth = Math.max(groupWidth / (series.length + 1), 4)
    series.forEach((item, seriesIndex) => {
      ctx.fillStyle = item.color || palette.series[seriesIndex % palette.series.length]
      item.data.forEach((value, index) => {
        if (typeof value !== 'number' || !Number.isFinite(value)) return
        const x = PADDING.left + groupWidth * index + groupWidth / 2 + (seriesIndex - (series.length - 1) / 2) * barWidth
        const y = scaleY(value)
        ctx.fillRect(x - barWidth / 2, y, barWidth, PADDING.top + plotHeight - y)
      })
    })
    return
  }

  series.forEach((item, seriesIndex) => {
    ctx.strokeStyle = item.color || palette.series[seriesIndex % palette.series.length]
    ctx.lineWidth = 2
    ctx.beginPath()
    let started = false
    item.data.forEach((value, index) => {
      if (typeof value !== 'number' || !Number.isFinite(value)) {
        started = false
        return
      }
      const x = scaleX(index)
      const y = scaleY(value)
      if (!started) {
        ctx.moveTo(x, y)
        started = true
      } else {
        ctx.lineTo(x, y)
      }
    })
    ctx.stroke()
  })
}

/** 饼图分类色（最多 12 项，与系列色分开以提升区分度） */
const PIE_COLORS: Record<ChartTheme, string[]> = {
  light: ['#b3202a', '#c9722a', '#9a7418', '#6f8a2f', '#2f6f5e', '#2f7d8c', '#3a5a8c', '#6b4c8c', '#a3457e', '#8c5a3a', '#5f6b78', '#94794a'],
  dark: ['#e0535c', '#e39a5c', '#d8b45c', '#a8c070', '#5fbfa0', '#5fb0c0', '#7fa0d0', '#b08fd0', '#d078b0', '#c8956f', '#9aa6b2', '#c4ab7a'],
}

/** 饼图：左侧饼盘 + 右侧图例；图例文案按可用宽度截断，适配窄屏 */
function drawPie(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  items: Array<{ name: string; value: number }>,
  theme: ChartTheme,
): void {
  const palette = THEME_COLORS[theme]
  const colors = PIE_COLORS[theme]
  const list = items.filter((item) => typeof item.value === 'number' && Number.isFinite(item.value) && item.value > 0)
  const total = list.reduce((sum, item) => sum + item.value, 0)

  ctx.clearRect(0, 0, width, height)
  if (!list.length || total <= 0) return

  const radius = Math.min((height - 16) / 2, width * 0.26, 82)
  const cx = 12 + radius
  const cy = height / 2

  let angleStart = -Math.PI / 2
  list.forEach((item, index) => {
    const angle = (item.value / total) * Math.PI * 2
    ctx.beginPath()
    ctx.moveTo(cx, cy)
    ctx.arc(cx, cy, radius, angleStart, angleStart + angle)
    ctx.closePath()
    ctx.fillStyle = colors[index % colors.length]
    ctx.fill()
    angleStart += angle
  })

  const legendX = cx + radius + 16
  const maxWidth = width - legendX - 8
  if (maxWidth < 40) return

  const lineHeight = Math.min(22, (height - 8) / list.length)
  const startY = cy - (list.length * lineHeight) / 2 + lineHeight / 2
  ctx.font = '11px sans-serif'
  ctx.textAlign = 'left'
  ctx.textBaseline = 'middle'

  list.forEach((item, index) => {
    const y = startY + index * lineHeight
    ctx.fillStyle = colors[index % colors.length]
    ctx.fillRect(legendX, y - 4, 8, 8)

    const percent = ((item.value / total) * 100).toFixed(1)
    let label = `${item.name} ${percent}%`
    if (ctx.measureText(label).width > maxWidth) {
      while (label.length > 4 && ctx.measureText(`${label}…`).width > maxWidth) {
        label = label.slice(0, -1)
      }
      label = `${label}…`
    }
    ctx.fillStyle = palette.axisText
    ctx.fillText(label, legendX + 14, y)
  })
}

const EMPTY_CHART: ChartData = { categories: [], series: [] }

export default function ChartCanvas({ chartId, data, type = 'line', items, height = 420 }: ChartCanvasProps) {
  const isPie = type === 'pie'
  const hasData = isPie ? (items?.length ?? 0) >= 2 : pickSeries(data ?? EMPTY_CHART).length > 0
  const [theme, setTheme] = useState<ChartTheme>(detectTheme)

  // 系统深浅色切换时重绘，保证网格与系列色跟随主题
  useEffect(() => {
    const handleThemeChange = (res: { theme: 'light' | 'dark' }) => {
      setTheme(res.theme === 'dark' ? 'dark' : 'light')
    }
    Taro.onThemeChange(handleThemeChange)
    return () => {
      Taro.offThemeChange(handleThemeChange)
    }
  }, [])

  useEffect(() => {
    if (!hasData) return

    const timer = setTimeout(() => {
      const query = Taro.createSelectorQuery()
      query
        .select(`#${chartId}`)
        .fields({ node: true, size: true } as any)
        .exec((res: any[]) => {
          const info = res?.[0]
          const canvas = info?.node
          if (!canvas || !info.width) return

          const dpr = Taro.getSystemInfoSync().pixelRatio || 2
          canvas.width = info.width * dpr
          canvas.height = info.height * dpr

          const ctx = canvas.getContext('2d') as CanvasRenderingContext2D
          if (!ctx) return
          ctx.scale(dpr, dpr)
          if (isPie) {
            drawPie(ctx, info.width, info.height, items || [], theme)
          } else {
            drawChart(ctx, info.width, info.height, data ?? EMPTY_CHART, type as 'line' | 'bar', theme)
          }
        })
    }, 50)

    return () => clearTimeout(timer)
  }, [chartId, data, items, type, theme, hasData, isPie])

  return (
    <View className="chart">
      {hasData ? (
        <Canvas
          className="chart__canvas"
          type="2d"
          id={chartId}
          canvasId={chartId}
          style={{ height: `${height}rpx` }}
        />
      ) : (
        <View className="chart__empty" style={{ height: `${height}rpx` }}>
          <Text>暂无有效数据</Text>
        </View>
      )}
    </View>
  )
}
