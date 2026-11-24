/**
 * JdTraffic —— 京东单日流量分布页面
 *
 * 从行业数据定制桌面端复刻，适配用户 web 前端的布局与组件体系。
 * 按用户绑定行业隔离数据：fresh_food 沿用大闸蟹专属关键词/类目，
 * 其他行业走通用季节因子 + 行业名派生关键词。
 *
 * 三态 UI：加载中 / 加载失败 / 未绑定行业 / 数据就绪。
 * 实时卡片由 5s 轮询驱动，累计型指标日内单调上扬、跨日归零；
 * 瞬时型指标反映当前时段状态、跨日保留连续。
 */

import { useEffect, useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  ComposedChart,
  Area,
  Line,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
  ReferenceLine,
  Cell,
} from "recharts"
import {
  Loader2,
  Eye,
  Users,
  ShoppingCart,
  Heart,
  Search,
  Activity,
  Clock,
  MousePointerClick,
  TrendingUp,
  TrendingDown,
  Smartphone,
  Monitor,
  Tablet,
  Globe,
  MapPin,
  Sparkles,
  Info,
  BarChart3,
} from "lucide-react"

import {
  fetchJdTraffic,
  fetchJdTrafficLive,
  regenerateJdTraffic,
  type JdTrafficLive,
} from "@/lib/jd-traffic-api"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { cn } from "@/lib/utils"
import { DataHint } from "@/components/DataHint"
import { formatDateTimeLiteral } from "@/lib/date-format"
import { useSectionScroll } from "@/hooks/useSectionScroll"

// ── 工具函数 ──

function formatInt(n: number | undefined | null): string {
  if (n == null || n <= 0) return "—"
  return Math.round(n).toLocaleString("zh-CN")
}

function formatRate(rate: number | undefined | null): string {
  if (rate == null || rate <= 0) return "—"
  return `${rate.toFixed(2)}%`
}

// ── 趋势展示（正数绿色↑，负数红色↓，零灰色→）──

function TrendDisplay({
  value,
  className,
}: {
  value: number
  className?: string
}) {
  if (value > 0) {
    return (
      <span className={cn("text-emerald-500 tabular-nums", className)}>
        ↑+{value.toFixed(1)}%
      </span>
    )
  }
  if (value < 0) {
    return (
      <span className={cn("text-red-500 tabular-nums", className)}>
        ↓{value.toFixed(1)}%
      </span>
    )
  }
  return (
    <span className={cn("text-muted-foreground tabular-nums", className)}>
      →0.0%
    </span>
  )
}

function formatDuration(sec: number | undefined | null): string {
  if (!sec || sec <= 0) return "—"
  const m = Math.floor(sec / 60)
  const s = Math.round(sec % 60)
  return m > 0 ? `${m}分${s}秒` : `${s}秒`
}

// ── 数字动效 Hook（与 MarketIndex 一致的 easeOutExpo 平滑过渡）──

function useAnimatedNumber(target: number, duration = 900) {
  const [value, setValue] = useState(target)
  const valueRef = useRef(target)
  const rafRef = useRef(0)

  useEffect(() => {
    const from = valueRef.current
    if (from === target) return
    const start = performance.now()
    cancelAnimationFrame(rafRef.current)

    const tick = (now: number) => {
      const elapsed = now - start
      const t = Math.min(elapsed / duration, 1)
      const eased = t === 1 ? 1 : 1 - Math.pow(2, -10 * t)
      const next = from + (target - from) * eased
      valueRef.current = next
      setValue(next)
      if (t < 1) {
        rafRef.current = requestAnimationFrame(tick)
      }
    }
    rafRef.current = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafRef.current)
  }, [target, duration])

  return value
}

// ── LIVE 徽标 ──

function LiveBadge() {
  return (
    <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11.5px] font-medium text-emerald-500">
      <span className="relative flex size-1.5">
        <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-500 opacity-75" />
        <span className="relative inline-flex size-1.5 rounded-full bg-emerald-500" />
      </span>
      LIVE
    </span>
  )
}

// ── 卡片内联加载状态 ──
// 后端未返回数据时，卡片内显示加载动画，不再显示占位值
function CardLoading() {
  return (
    <div className="flex items-center gap-2 text-muted-foreground">
      <Loader2 className="size-5 animate-spin" />
      <span className="text-sm">加载中…</span>
    </div>
  )
}

// ── 自定义 Tooltip ──

interface ChartTooltipProps {
  active?: boolean
  payload?: Array<{ value: number; name: string; color: string }>
  label?: string
}

function ChartTooltip({ active, payload, label }: ChartTooltipProps) {
  if (!active || !payload || payload.length === 0) return null
  return (
    <div className="border bg-popover text-popover-foreground rounded-lg px-3 py-2 shadow-md">
      <p className="text-muted-foreground mb-1 text-xs">{label}</p>
      {payload.map((entry, i) => (
        <p key={i} className="text-sm font-medium" style={{ color: entry.color }}>
          {entry.name}: {entry.value?.toLocaleString("zh-CN")}
        </p>
      ))}
    </div>
  )
}

// ── 转化漏斗 ──

const FUNNEL_COLORS = ["#6366f1", "#8b5cf6", "#ec4899", "#f59e0b", "#10b981"]

function FunnelChart({
  data,
}: {
  data: Array<{ stage: string; name: string; value: number; rate: number }>
}) {
  if (!data || data.length === 0) return null
  const max = data[0].value || 1
  return (
    <div className="space-y-2">
      {data.map((item, i) => {
        const pct = (item.value / max) * 100
        return (
          <div key={item.stage} className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium">{item.name}</span>
              <span className="text-muted-foreground tabular-nums">
                {formatInt(item.value)} · {item.rate.toFixed(2)}%
              </span>
            </div>
            <div className="bg-muted h-7 w-full overflow-hidden rounded-md">
              <div
                className="flex h-full items-center justify-end rounded-md px-2 text-[11.5px] font-medium text-white transition-all duration-700"
                style={{
                  width: `${pct}%`,
                  backgroundColor: FUNNEL_COLORS[i % FUNNEL_COLORS.length],
                }}
              >
                {pct > 15 && item.rate.toFixed(1) + "%"}
              </div>
            </div>
          </div>
        )
      })}
    </div>
  )
}

// ── 页面章节（单页长滚动 + 左侧目录）──

const SECTIONS = [
  { key: "core", label: "实时核心指标", labelEn: "Realtime Core" },
  { key: "behavior", label: "用户行为指标", labelEn: "User Behavior" },
  { key: "trend", label: "24 小时流量曲线", labelEn: "24H Traffic" },
  { key: "detail", label: "近期数据明细", labelEn: "Daily Detail" },
  { key: "channels", label: "渠道与转化", labelEn: "Channels" },
  { key: "geo", label: "地域与全量摘要", labelEn: "Geo & Totals" },
] as const

function SectionHead({ index, labelEn }: { index: number; labelEn: string }) {
  return (
    <div className="text-muted-foreground mb-3 flex items-center gap-2 text-[10.5px] tracking-wider uppercase">
      <span className="font-mono">{String(index).padStart(2, "0")}</span>
      <span className="bg-border h-px flex-1" />
      <span>{labelEn}</span>
    </div>
  )
}

// ── 主组件 ──

interface JdTrafficPageProps {
  isDark?: boolean
}

export default function JdTraffic({}: JdTrafficPageProps) {
  const [liveData, setLiveData] = useState<JdTrafficLive | null>(null)
  // 「重新分析」按钮状态：AI 重新生成当日流量分布（DeepSeek，按行业+日期缓存）
  const [isRegenerating, setIsRegenerating] = useState(false)
  const [regenError, setRegenError] = useState<string | null>(null)

  const { data, isLoading, isError, refetch, error } = useQuery({
    queryKey: ["jd-traffic"],
    queryFn: fetchJdTraffic,
    staleTime: 5 * 60 * 1000,
    retry: false,
    refetchOnWindowFocus: false,
  })

  const status = data?.status
  const isNoBinding = !data?.binding || status === "no_binding"

  // 「重新分析」：调用后台 AI 生成接口重新生成当日流量分布，完成后刷新页面数据
  const handleRegenerate = async () => {
    if (isRegenerating) return
    setIsRegenerating(true)
    setRegenError(null)
    try {
      await regenerateJdTraffic()
      await refetch()
    } catch (err) {
      setRegenError(
        err instanceof Error ? err.message : "AI 重新分析失败，请稍后重试"
      )
    } finally {
      setIsRegenerating(false)
    }
  }

  // 实时数据轮询：仅在已绑定行业时启动（未绑定不轮询）
  useEffect(() => {
    if (isNoBinding) {
      setLiveData(null)
      return
    }
    let active = true
    const poll = async () => {
      try {
        const live = await fetchJdTrafficLive()
        if (active && live.loaded) {
          setLiveData(live)
        }
      } catch (err) {
        console.error("Failed to fetch jd-traffic live:", err)
      }
    }
    poll()
    const interval = setInterval(poll, 5000)
    return () => {
      active = false
      clearInterval(interval)
    }
  }, [isNoBinding, data?.binding?.industryCode])

  const isLive = !!liveData?.loaded

  // 动效目标值：仅使用实时数据，不再回退到日全量数据（避免显示日全量作为占位值）
  const pvTarget = liveData?.todayPV ?? 0
  const uvTarget = liveData?.todayUV ?? 0
  const gmvTrend = liveData?.gmvTrend ?? 0
  const ordersTarget = liveData?.todayOrders ?? 0
  const cartTarget = liveData?.todayAddCart ?? 0
  const onlineTarget = liveData?.onlineVisitors ?? 0
  const convTarget = liveData?.conversionRate ?? 0
  const hotnessTarget = liveData?.searchHotness ?? 0

  // 7 个数字动效 hook（必须无条件调用；成交趋势为环比%不参与动效）
  const animPv = useAnimatedNumber(pvTarget)
  const animUv = useAnimatedNumber(uvTarget)
  const animOrders = useAnimatedNumber(ordersTarget)
  const animCart = useAnimatedNumber(cartTarget)
  const animOnline = useAnimatedNumber(onlineTarget)
  const animConv = useAnimatedNumber(convTarget)
  const animHotness = useAnimatedNumber(hotnessTarget)

  // 单页长滚动：滚动容器 + 章节注册 + 目录高亮
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(
    SECTIONS.length,
    {
      offset: 88,
      ready: !isLoading && !isError && !isNoBinding && !!data,
    }
  )

  // 24h 图表数据
  const hoursData = (data?.hours ?? []).map((h) => ({
    ...h,
    label: `${String(h.hour).padStart(2, "0")}:00`,
  }))

  // 流量来源图表数据
  const sourcesData = data?.sources ?? []

  // 类目对比图表数据
  const categoriesData = (data?.categories ?? []).map((c) => ({
    name: c.name,
    pv: c.pv,
    uv: c.uv,
    pct: c.pct,
  }))

  // 类目名称列表（用于描述文案）
  const categoryNames = (data?.categories ?? []).map((c) => c.name).join(" / ")

  // 设备图标映射
  const deviceIcons: Record<string, typeof Smartphone> = {
    移动端: Smartphone,
    PC端: Monitor,
    平板: Tablet,
  }

  return (
    <div
      ref={containerRef}
      className="dnx-scroll-root h-full overflow-y-auto scrollbar-thin"
    >
      <div className="mx-auto w-full max-w-[1440px] px-4 pt-4 pb-24 lg:px-8">
      {/* 顶栏 */}
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">单日流量分布（京东）</h2>
          <p className="text-muted-foreground text-xs">
            JD Traffic · {data?.industryName ? `${data.industryName} · ` : ""}京东平台 24 小时流量实时监控
          </p>
        </div>
        <div className="flex items-center gap-3">
          {data && !isNoBinding && (
            <Badge variant="outline" className="text-xs">
              {data.date} · 当前 {String(data.currentHour).padStart(2, "0")}:00
            </Badge>
          )}
          {data?.aiGeneratedAt && (
            <Badge
              variant="outline"
              className="gap-1 border-amber-500/40 text-xs text-amber-400"
              title={`AI 重新分析生成于 ${formatDateTimeLiteral(data.aiGeneratedAt)}`}
            >
              <Sparkles className="size-3" />
              AI 分析 {formatDateTimeLiteral(data.aiGeneratedAt)}
            </Badge>
          )}
          {regenError && (
            <span
              className="max-w-[260px] truncate text-xs text-rose-400"
              title={regenError}
            >
              {regenError}
            </span>
          )}
        </div>
      </div>

      {isLoading ? (
        <Card>
          <CardContent className="flex items-center justify-center py-20">
            <Loader2 className="text-muted-foreground size-8 animate-spin" />
            <span className="text-muted-foreground ml-3">加载中…</span>
          </CardContent>
        </Card>
      ) : isError ? (
        <Card>
          <CardContent className="flex flex-col items-center justify-center py-20">
            <p className="text-muted-foreground">数据加载失败</p>
            <p className="text-muted-foreground mt-1 max-w-md text-center text-xs">
              {error instanceof Error ? error.message : "请稍后重试"}
            </p>
            <Button
              variant="outline"
              size="sm"
              className="mt-3"
              onClick={() => refetch()}
            >
              重试
            </Button>
          </CardContent>
        </Card>
      ) : isNoBinding ? (
        /* 未绑定行业提示 */
        <Card>
          <CardContent className="flex flex-col items-center justify-center py-20">
            <BarChart3 className="text-muted-foreground mb-3 size-12" />
            <p className="text-base font-medium">请先绑定行业</p>
            <p className="text-muted-foreground mt-2 max-w-md text-center text-xs">
              京东流量数据按行业隔离展示，未绑定行业时无法查看数据。请前往「行业数据」页面绑定您的经营行业后再回来查看。
            </p>
          </CardContent>
        </Card>
      ) : !data ? null : (
        <>
          {/* 窄屏：吸顶横向章节条 */}
          <div className="dnx-mobile-nav lg:hidden">
            <div className="dnx-mobile-nav-track">
              {SECTIONS.map((s, i) => (
                <button
                  key={s.key}
                  onClick={() => scrollTo(i)}
                  className={`dnx-mobile-nav-chip ${activeIndex === i ? "is-active" : ""}`}
                >
                  <span className="dnx-nav-dot" />
                  {s.label}
                </button>
              ))}
            </div>
          </div>

          <div className="lg:flex lg:gap-8">
            {/* 桌面：左侧目录吸顶 */}
            <aside className="hidden w-52 flex-shrink-0 lg:block">
              <div className="dnx-section-nav pt-2">
                <div className="mb-3 flex items-center gap-2 px-1.5">
                  <BarChart3 size={14} className="text-primary" />
                  <span className="text-foreground text-xs font-bold">单日流量分布</span>
                </div>
                <div className="text-muted-foreground mb-3 px-1.5 text-[10.5px]">
                  {data.date}
                  {data.industryName ? ` · ${data.industryName}` : ""}
                </div>
                <nav className="space-y-1">
                  {SECTIONS.map((s, i) => (
                    <button
                      key={s.key}
                      onClick={() => scrollTo(i)}
                      className={`dnx-nav-item ${activeIndex === i ? "is-active" : ""}`}
                    >
                      <span className="dnx-nav-dot" />
                      <span className="dnx-nav-index">{String(i + 1).padStart(2, "0")}</span>
                      <span className="dnx-nav-label">{s.label}</span>
                    </button>
                  ))}
                </nav>
              </div>
            </aside>

            {/* 章节流 */}
            <div className="min-w-0 flex-1">
              <section ref={register(0)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={1} labelEn={SECTIONS[0].labelEn} />
          {/* 实时核心指标卡片 */}
          <div>
            <div className="mb-3 flex items-center gap-2">
              <h3 className="text-sm font-semibold">实时核心指标</h3>
              {isLive && <LiveBadge />}
              <span className="text-muted-foreground text-xs">
                累计型指标日内单调上扬 · 瞬时型指标实时浮动
              </span>
            </div>
            <div className="mb-3 flex items-start gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2">
              <Info className="mt-0.5 size-3.5 shrink-0 text-amber-600 dark:text-amber-500" />
              <p className="text-xs text-amber-800 dark:text-amber-200">
                本页数据由平台基于<span className="font-medium">行业大数据模型推演生成</span>，仅用于功能展示与经营参考，<span className="font-medium">不代表任何真实数据</span>。当前实时数据展示为<span className="font-medium">昨日此时至当前时间的 24 小时滚动窗口</span>数据，非自然日（0 点起）统计口径。累计型指标在该窗口内单调上扬，瞬时型指标反映当前时段实时状态。
              </p>
            </div>
            <DataHint className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {/* 今日 PV */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">今日页面浏览量</p>
                    <Eye className="size-4 text-indigo-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-indigo-500">
                        {formatInt(animPv)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">PV · 累计型</p>
                </CardContent>
              </Card>

              {/* 今日 UV */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">今日独立访客</p>
                    <Users className="size-4 text-cyan-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-cyan-500">
                        {formatInt(animUv)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">UV · 累计型</p>
                </CardContent>
              </Card>

              {/* 成交趋势 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">成交趋势</p>
                    <TrendingUp className="size-4 text-amber-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <TrendDisplay value={gmvTrend} className="text-3xl font-bold" />
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">Trend · 环比</p>
                </CardContent>
              </Card>

              {/* 今日订单 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">今日订单量</p>
                    <ShoppingCart className="size-4 text-emerald-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-emerald-500">
                        {formatInt(animOrders)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">Orders · 累计型</p>
                </CardContent>
              </Card>

              {/* 今日加购 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">今日加购数</p>
                    <ShoppingCart className="size-4 text-violet-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-violet-500">
                        {formatInt(animCart)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">AddCart · 累计型</p>
                </CardContent>
              </Card>

              {/* 在线访客 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">当前在线访客</p>
                    <Activity className="size-4 text-rose-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-rose-500">
                        {formatInt(animOnline)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">Online · 瞬时型</p>
                </CardContent>
              </Card>

              {/* 转化率 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">实时转化率</p>
                    <MousePointerClick className="size-4 text-pink-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-pink-500">
                        {formatRate(animConv)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">CVR · 瞬时型</p>
                </CardContent>
              </Card>

              {/* 搜索热度 */}
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">搜索热度指数</p>
                    <Search className="size-4 text-orange-500" />
                  </div>
                  <div className="mt-2">
                    {isLive ? (
                      <div className="text-3xl font-bold tabular-nums text-orange-500">
                        {animHotness.toFixed(1)}
                      </div>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">Hotness · 瞬时型</p>
                </CardContent>
              </Card>
            </DataHint>
          </div>
              </section>

              <section ref={register(1)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={2} labelEn={SECTIONS[1].labelEn} />
          {/* 瞬时型辅助指标 */}
          <div>
            <div className="mb-3 flex items-center gap-2">
              <h3 className="text-sm font-semibold">实时用户行为指标</h3>
              {isLive && <LiveBadge />}
            </div>
            {isLive ? (
              <DataHint className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">平均会话时长</p>
                      <Clock className="size-4 text-blue-500" />
                    </div>
                    <div className="mt-2 text-2xl font-bold tabular-nums text-blue-500">
                      {formatDuration(liveData?.avgSessionDuration)}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">跳出率</p>
                      <TrendingDown className="size-4 text-yellow-500" />
                    </div>
                    <div className="mt-2 text-2xl font-bold tabular-nums text-yellow-500">
                      {formatRate(liveData?.bounceRate)}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">人均页面数</p>
                      <Eye className="size-4 text-teal-500" />
                    </div>
                    <div className="mt-2 text-2xl font-bold tabular-nums text-teal-500">
                      {liveData?.pagePerVisitor?.toFixed(2) ?? "—"}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">今日收藏数</p>
                      <Heart className="size-4 text-red-400" />
                    </div>
                    <div className="mt-2 text-2xl font-bold tabular-nums text-red-400">
                      {formatInt(liveData?.todayFav)}
                    </div>
                  </CardContent>
                </Card>
              </DataHint>
            ) : (
              <Card>
                <CardContent className="flex items-center justify-center py-10">
                  <CardLoading />
                </CardContent>
              </Card>
            )}
          </div>
              </section>

              <section ref={register(2)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={3} labelEn={SECTIONS[2].labelEn} />
          {/* 24 小时流量分布曲线 */}
          <DataHint>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">24 小时流量分布曲线</CardTitle>
              <CardDescription>
                实线区域为已过时段实际值，虚线为未来时段预测值；红色参考线为当前时刻
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={360}>
                <ComposedChart data={hoursData}>
                  <defs>
                    <linearGradient id="pvGrad" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#6366f1" stopOpacity={0.3} />
                      <stop offset="95%" stopColor="#6366f1" stopOpacity={0} />
                    </linearGradient>
                    <linearGradient id="uvGrad" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#06b6d4" stopOpacity={0.25} />
                      <stop offset="95%" stopColor="#06b6d4" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                  <XAxis
                    dataKey="label"
                    tick={{ fontSize: 11.5, fill: "#999" }}
                    interval={1}
                  />
                  <YAxis
                    yAxisId="left"
                    tick={{ fontSize: 12.5, fill: "#999" }}
                    tickFormatter={(v) => `${(v / 10000).toFixed(0)}万`}
                  />
                  <YAxis
                    yAxisId="right"
                    orientation="right"
                    tick={{ fontSize: 12.5, fill: "#999" }}
                    tickFormatter={(v) => v.toFixed(0)}
                  />
                  <Tooltip content={<ChartTooltip />} />
                  <Legend />
                  <Area
                    yAxisId="left"
                    type="monotone"
                    dataKey="pv"
                    name="PV 浏览量"
                    stroke="#6366f1"
                    strokeWidth={2}
                    fill="url(#pvGrad)"
                  />
                  <Area
                    yAxisId="left"
                    type="monotone"
                    dataKey="uv"
                    name="UV 访客数"
                    stroke="#06b6d4"
                    strokeWidth={2}
                    fill="url(#uvGrad)"
                  />
                  <Line
                    yAxisId="right"
                    type="monotone"
                    dataKey="gmvIndex"
                    name="成交指数"
                    stroke="#f59e0b"
                    strokeWidth={2}
                    dot={false}
                  />
                  {data.currentHour >= 0 && (
                    <ReferenceLine
                      x={`${String(data.currentHour).padStart(2, "0")}:00`}
                      yAxisId="left"
                      stroke="#ef4444"
                      strokeWidth={1}
                      label={{
                        value: "现在",
                        position: "top",
                        fill: "#ef4444",
                        fontSize: 12.5,
                      }}
                    />
                  )}
                </ComposedChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>
          </DataHint>
              </section>

              <section ref={register(3)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={4} labelEn={SECTIONS[3].labelEn} />
          {/* 近期数据明细（过去 7 天，不含今日） */}
          <Card>
            <CardHeader>
              <CardTitle className="text-base">近期数据明细</CardTitle>
              <CardDescription>过去 7 天每日流量汇总 · 不含今日与未来预测</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="text-center">日期</TableHead>
                    <TableHead className="text-center">星期</TableHead>
                    <TableHead className="text-right">PV</TableHead>
                    <TableHead className="text-right">UV</TableHead>
                    <TableHead className="text-right">访客数</TableHead>
                    <TableHead className="text-right">成交趋势</TableHead>
                    <TableHead className="text-right">订单</TableHead>
                    <TableHead className="text-right">加购</TableHead>
                    <TableHead className="text-right">转化率</TableHead>
                    <TableHead className="text-right">季节因子</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(data.recentDays ?? []).map((d) => (
                    <TableRow key={d.date}>
                      <TableCell className="text-center font-mono text-xs font-medium">
                        {d.date}
                      </TableCell>
                      <TableCell className="text-center text-xs text-muted-foreground">
                        {d.weekday}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatInt(d.pv)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums text-cyan-400">
                        {formatInt(d.uv)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatInt(d.visitors)}
                      </TableCell>
                      <TableCell className="text-right">
                        <TrendDisplay value={d.gmvTrend} />
                      </TableCell>
                      <TableCell className="text-right tabular-nums text-emerald-400">
                        {formatInt(d.orders)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums text-violet-400">
                        {formatInt(d.addCart)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums text-pink-400">
                        {d.conversionRate.toFixed(2)}%
                      </TableCell>
                      <TableCell className="text-right tabular-nums text-xs">
                        {d.seasonFactor.toFixed(1)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
              </section>

              <section ref={register(4)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={5} labelEn={SECTIONS[4].labelEn} />
          {/* 流量来源 + 设备分布 */}
          <div className="grid gap-6 lg:grid-cols-2">
            <DataHint>
            <Card>
              <CardHeader>
                <CardTitle className="text-base">流量来源分布</CardTitle>
                <CardDescription>六大渠道占比</CardDescription>
              </CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={260}>
                  <BarChart data={sourcesData} layout="vertical">
                    <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                    <XAxis
                      type="number"
                      tick={{ fontSize: 12.5, fill: "#999" }}
                      tickFormatter={(v) => `${v}%`}
                    />
                    <YAxis
                      type="category"
                      dataKey="name"
                      tick={{ fontSize: 12.5, fill: "#ccc" }}
                      width={80}
                    />
                    <Tooltip
                      formatter={(v: number) => `${v.toFixed(2)}%`}
                      contentStyle={{
                        backgroundColor: "#1e1e2e",
                        border: "1px solid #333",
                        borderRadius: "8px",
                      }}
                    />
                    <Bar dataKey="pct" name="占比" radius={[0, 4, 4, 0]}>
                      {sourcesData.map((_, i) => (
                        <Cell key={i} fill={FUNNEL_COLORS[i % FUNNEL_COLORS.length]} />
                      ))}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
            </DataHint>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">设备分布</CardTitle>
                <CardDescription>访客终端类型占比</CardDescription>
              </CardHeader>
              <CardContent>
                <div className="grid grid-cols-3 gap-4">
                  {(data.devices ?? []).map((d) => {
                    const Icon = deviceIcons[d.name] || Monitor
                    return (
                      <div
                        key={d.name}
                        className="flex flex-col items-center rounded-lg border p-4"
                      >
                        <Icon className="mb-2 size-8 text-primary" />
                        <span className="text-sm font-medium">{d.name}</span>
                        <span className="text-2xl font-bold tabular-nums">
                          {d.pct.toFixed(1)}%
                        </span>
                      </div>
                    )
                  })}
                </div>
                <div className="mt-4 space-y-2">
                  {(data.devices ?? []).map((d) => (
                    <div key={d.name} className="space-y-1">
                      <div className="flex justify-between text-xs">
                        <span>{d.name}</span>
                        <span className="tabular-nums">{d.pct.toFixed(2)}%</span>
                      </div>
                      <div className="bg-muted h-2 w-full overflow-hidden rounded-full">
                        <div
                          className="h-full rounded-full bg-primary transition-all duration-700"
                          style={{ width: `${d.pct}%` }}
                        />
                      </div>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>
          </div>

          {/* 转化漏斗 + 新老访客 */}
          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle className="text-base">转化漏斗</CardTitle>
                <CardDescription>曝光 → 点击 → 加购 → 下单 → 支付</CardDescription>
              </CardHeader>
              <CardContent>
                <FunnelChart data={data.funnel ?? []} />
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">新老访客构成</CardTitle>
                <CardDescription>当日独立访客的新老占比</CardDescription>
              </CardHeader>
              <CardContent>
                <div className="flex items-center justify-center gap-8">
                  <div className="flex flex-col items-center">
                    <div className="relative size-32">
                      <svg className="size-full -rotate-90" viewBox="0 0 100 100">
                        <circle
                          cx="50"
                          cy="50"
                          r="40"
                          fill="none"
                          stroke="#1e1e2e"
                          strokeWidth="12"
                        />
                        <circle
                          cx="50"
                          cy="50"
                          r="40"
                          fill="none"
                          stroke="#06b6d4"
                          strokeWidth="12"
                          strokeDasharray={`${
                            (data.visitorType?.newPct ?? 0) * 2.51
                          } 999`}
                          strokeLinecap="round"
                        />
                      </svg>
                      <div className="absolute inset-0 flex flex-col items-center justify-center">
                        <span className="text-xl font-bold">
                          {data.visitorType?.newPct?.toFixed(0) ?? 0}%
                        </span>
                        <span className="text-[11.5px] text-muted-foreground">新访客</span>
                      </div>
                    </div>
                    <span className="mt-2 text-xs text-cyan-400">
                      {formatInt(data.visitorType?.newCount)} 人
                    </span>
                  </div>
                  <div className="flex flex-col items-center">
                    <div className="relative size-32">
                      <svg className="size-full -rotate-90" viewBox="0 0 100 100">
                        <circle
                          cx="50"
                          cy="50"
                          r="40"
                          fill="none"
                          stroke="#1e1e2e"
                          strokeWidth="12"
                        />
                        <circle
                          cx="50"
                          cy="50"
                          r="40"
                          fill="none"
                          stroke="#f59e0b"
                          strokeWidth="12"
                          strokeDasharray={`${
                            (data.visitorType?.returningPct ?? 0) * 2.51
                          } 999`}
                          strokeLinecap="round"
                        />
                      </svg>
                      <div className="absolute inset-0 flex flex-col items-center justify-center">
                        <span className="text-xl font-bold">
                          {data.visitorType?.returningPct?.toFixed(0) ?? 0}%
                        </span>
                        <span className="text-[11.5px] text-muted-foreground">老访客</span>
                      </div>
                    </div>
                    <span className="mt-2 text-xs text-amber-400">
                      {formatInt(data.visitorType?.returningCount)} 人
                    </span>
                  </div>
                </div>
              </CardContent>
            </Card>
          </div>

          {/* 类目流量对比 */}
          <DataHint>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">细分类目流量对比</CardTitle>
              <CardDescription>
                {categoryNames ? `${categoryNames} 的 PV 与 UV 对比` : "细分类目 PV 与 UV 对比"}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={280}>
                <BarChart data={categoriesData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                  <XAxis
                    dataKey="name"
                    tick={{ fontSize: 12.5, fill: "#ccc" }}
                  />
                  <YAxis
                    tick={{ fontSize: 12.5, fill: "#999" }}
                    tickFormatter={(v) => `${(v / 10000).toFixed(0)}万`}
                  />
                  <Tooltip content={<ChartTooltip />} />
                  <Legend />
                  <Bar dataKey="pv" name="PV" fill="#6366f1" radius={[4, 4, 0, 0]} />
                  <Bar dataKey="uv" name="UV" fill="#06b6d4" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>
          </DataHint>
              </section>

              {/* 热搜关键词模块已独立为「关键词分析」页（行业数据分组，?page=industry-keyword-analysis），此处不再展示 */}

              <section ref={register(5)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={6} labelEn={SECTIONS[5].labelEn} />
          {/* 地域分布 TOP 10 */}
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <MapPin className="size-4 text-blue-500" />
                <CardTitle className="text-base">地域分布 TOP 10</CardTitle>
              </div>
              <CardDescription>访客 UV 地域占比排行</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="text-center">排名</TableHead>
                    <TableHead>省份</TableHead>
                    <TableHead className="text-right">UV</TableHead>
                    <TableHead className="text-right">占比</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(data.regions ?? []).map((reg) => (
                    <TableRow key={reg.rank}>
                      <TableCell className="text-center">
                        <Badge
                          variant={reg.rank <= 3 ? "default" : "secondary"}
                          className="size-6 justify-center p-0 text-[11.5px]"
                        >
                          {reg.rank}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-medium">{reg.region}</TableCell>
                      <TableCell className="text-right tabular-nums text-cyan-400">
                        {formatInt(reg.uv)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {reg.pct.toFixed(2)}%
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          {/* 当日全量口径摘要 */}
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Globe className="size-4 text-primary" />
                <CardTitle className="text-base">当日全量口径摘要</CardTitle>
              </div>
              <CardDescription>
                基于季节因子 {data.dailyTotals.seasonFactor.toFixed(1)} 计算
              </CardDescription>
            </CardHeader>
            <CardContent>
              <DataHint className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总 PV</p>
                  <p className="text-lg font-bold tabular-nums text-indigo-400">
                    {formatInt(data.dailyTotals.pv)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总 UV</p>
                  <p className="text-lg font-bold tabular-nums text-cyan-400">
                    {formatInt(data.dailyTotals.uv)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总访客数</p>
                  <p className="text-lg font-bold tabular-nums">
                    {formatInt(data.dailyTotals.visitors)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">成交趋势</p>
                  <TrendDisplay value={data.gmvTrend} className="text-lg font-bold" />
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总订单</p>
                  <p className="text-lg font-bold tabular-nums text-emerald-400">
                    {formatInt(data.dailyTotals.orders)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总加购</p>
                  <p className="text-lg font-bold tabular-nums text-violet-400">
                    {formatInt(data.dailyTotals.addCart)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总收藏</p>
                  <p className="text-lg font-bold tabular-nums text-red-400">
                    {formatInt(data.dailyTotals.fav)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">总搜索</p>
                  <p className="text-lg font-bold tabular-nums text-orange-400">
                    {formatInt(data.dailyTotals.search)}
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">客单价</p>
                  <p className="text-lg font-bold tabular-nums">
                    {data.dailyTotals.avgPrice.toFixed(1)} 元
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">转化率</p>
                  <p className="text-lg font-bold tabular-nums text-pink-400">
                    {data.dailyTotals.conversionRate.toFixed(2)}%
                  </p>
                </div>
                <div className="space-y-1">
                  <p className="text-muted-foreground text-xs">季节因子</p>
                  <p className="text-lg font-bold tabular-nums">
                    {data.dailyTotals.seasonFactor.toFixed(1)}
                  </p>
                </div>
              </DataHint>
            </CardContent>
          </Card>
              </section>
            </div>
          </div>
        </>
      )}
      </div>
    </div>
  )
}
