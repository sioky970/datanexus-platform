/**
 * MarketIndex —— 市场指数监控页面
 *
 * 从行业数据定制桌面端复刻，适配用户 web 前端的布局与组件体系。
 * 沿用主平台 token，无需单独登录。
 */

import { useEffect, useMemo, useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  ComposedChart,
  Line,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
  ReferenceLine,
} from "recharts"
import {
  TrendingUp,
  TrendingDown,
  Minus,
  RefreshCw,
  Loader2,
  CalendarDays,
  BarChart3,
  Wallet,
  ShoppingCart,
  Users,
  Percent,
  Gauge,
  Trophy,
  Tag,
} from "lucide-react"

import {
  fetchMarketIndex,
  fetchMarketIndexLive,
  regenerateMarketIndex,
  type LiveMarketData,
  type MarketIndexRow,
  type MarketIndexData,
} from "@/lib/market-index-api"
import { fetchUserPermissions } from "@/lib/industry-api"
import { toast } from "sonner"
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
import { useSectionScroll } from "@/hooks/useSectionScroll"

// ── 类目配置 ──

type CategoryKey = "overall" | "fresh" | "crab" | "voucher" | "package"

// 默认子类目标签（生鲜行业回退基线）
const defaultSubCategories = ["生鲜水产", "礼券现货类", "礼券预售类", "现货礼包"]

// 颜色固定（槽位稳定），标签由 subCategories 动态决定
const categoryColors: Record<CategoryKey, string> = {
  overall: "#6366f1",
  fresh: "#06b6d4",
  crab: "#f59e0b",
  voucher: "#ec4899",
  package: "#10b981",
}

// buildCategoryConfig 按后端返回的 subCategories 构造类目配置。
// subCategories[0..3] 对应 fresh/crab/voucher/package 槽位；overall 固定为「综合指数」。
function buildCategoryConfig(subCats?: string[]): Record<CategoryKey, { label: string; color: string }> {
  const cats = subCats && subCats.length >= 4 ? subCats : defaultSubCategories
  return {
    overall: { label: "综合指数", color: categoryColors.overall },
    fresh: { label: cats[0], color: categoryColors.fresh },
    crab: { label: cats[1], color: categoryColors.crab },
    voucher: { label: cats[2], color: categoryColors.voucher },
    package: { label: cats[3], color: categoryColors.package },
  }
}

// ── CST 日期（用于 queryKey，避免海外/非东八区客户端日期与后端错位）──

function cstToday(): string {
  try {
    return new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Shanghai" }) // "YYYY-MM-DD"
  } catch {
    // 兜底：浏览器不支持 timeZone 时用本地日期
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
  }
}

// ── 工具函数 ──

function shortDate(dateStr: string): string {
  return `${dateStr.slice(5, 7)}/${dateStr.slice(8, 10)}`
}

function getTrendIcon(trend: string) {
  if (trend === "up")
    return <TrendingUp className="size-4 text-emerald-500" />
  if (trend === "down")
    return <TrendingDown className="size-4 text-red-500" />
  return <Minus className="size-4 text-muted-foreground" />
}

function getChangeRateColor(rate: number): string {
  if (rate > 0) return "text-emerald-500"
  if (rate < 0) return "text-red-500"
  return "text-muted-foreground"
}

/**
 * 月度客单价环比（%）：当月每日平均客单价均值 vs 上月均值。
 * 数据源为市场指数推算的每日 avgPrice 序列；任一月无有效数据时返回 null。
 */
function calcMonthlyPriceChange(
  rows: { date: string; avgPrice: number }[] | undefined,
  today: string
): number | null {
  if (!rows?.length || !today) return null
  const [y, m] = today.split("-").map(Number)
  if (!y || !m) return null
  const curYM = `${y}-${String(m).padStart(2, "0")}`
  const prevY = m === 1 ? y - 1 : y
  const prevYM = `${prevY}-${String(m === 1 ? 12 : m - 1).padStart(2, "0")}`
  let curSum = 0
  let curN = 0
  let prevSum = 0
  let prevN = 0
  for (const r of rows) {
    if (!r || !(r.avgPrice > 0)) continue
    const ym = r.date.slice(0, 7)
    if (ym === curYM) {
      curSum += r.avgPrice
      curN++
    } else if (ym === prevYM) {
      prevSum += r.avgPrice
      prevN++
    }
  }
  if (!curN || !prevN) return null
  return ((curSum / curN - prevSum / prevN) / (prevSum / prevN)) * 100
}

function formatMerchants(n: number | undefined | null): string {
  if (!n || n <= 0) return "—"
  return `${n.toLocaleString("zh-CN")} 家`
}

function formatRate(rate: number | undefined | null): string {
  if (rate == null || rate <= 0) return "—"
  return `${rate.toFixed(2)}%`
}

// 趋势值展示：正数绿色↑ / 负数红色↓ / 0 灰色→
function renderTrendValue(trend: number | undefined | null) {
  if (trend == null) return <span className="text-muted-foreground">—</span>
  if (trend > 0) {
    return (
      <span className="text-emerald-500">
        ↑+{trend.toFixed(1)}%
      </span>
    )
  }
  if (trend < 0) {
    return (
      <span className="text-red-500">
        ↓{trend.toFixed(1)}%
      </span>
    )
  }
  return (
    <span className="text-muted-foreground">
      →0.0%
    </span>
  )
}

// ── 数字动效 Hook ──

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

function CardLoading() {
  return (
    <div className="flex items-center gap-2 text-muted-foreground">
      <Loader2 className="size-5 animate-spin" />
      <span className="text-sm">加载中…</span>
    </div>
  )
}

// ── 图表数据转换 ──

function buildChartData(
  rows: MarketIndexRow[],
  category: CategoryKey
): Array<{ shortDate: string; historical: number | null; predicted: number | null }> {
  return rows.map((r, i) => {
    const isLastBeforePredicted =
      !r.isPredicted &&
      i + 1 < rows.length &&
      rows[i + 1].isPredicted
    const val = r[category]
    return {
      shortDate: shortDate(r.date),
      historical: r.isPredicted ? null : val,
      predicted: r.isPredicted
        ? val
        : isLastBeforePredicted
          ? val
          : null,
    }
  })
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
          {entry.name}: {entry.value?.toFixed(1)}
        </p>
      ))}
    </div>
  )
}

// ── 页面章节（单页长滚动 + 左侧目录）──

const SECTIONS = [
  { key: "core", label: "今日核心指标", labelEn: "Today Core" },
  { key: "multi", label: "今日多维数据", labelEn: "Multi Metrics" },
  { key: "yearly", label: "年度统计", labelEn: "Yearly Stats" },
  { key: "curve", label: "年度指数曲线", labelEn: "Annual Curve" },
  { key: "category", label: "类目指数对比", labelEn: "Category" },
  { key: "detail", label: "近期数据明细", labelEn: "Daily Detail" },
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

interface MarketIndexPageProps {
  isDark?: boolean
}

export default function MarketIndex({}: MarketIndexPageProps) {
  const [liveData, setLiveData] = useState<LiveMarketData | null>(null)
  const [hasAllCategories, setHasAllCategories] = useState(false)
  const [isRegenerating, setIsRegenerating] = useState(false)

  // 获取用户权限（判断是否拥有「全类目数据」权限）
  useEffect(() => {
    fetchUserPermissions()
      .then((perms) => {
        setHasAllCategories(perms.hasAllCategories)
      })
      .catch(() => {
        setHasAllCategories(false)
      })
  }, [])

  // 用 CST 日期做 cache key：跨日 = 新 key → 自动重取；当日内 staleTime 24h 不重复请求
  const todayKey = cstToday()
  const { data, isLoading, isError, refetch, isFetching, error } = useQuery({
    queryKey: ["market-index", todayKey],
    queryFn: fetchMarketIndex,
    staleTime: 24 * 60 * 60 * 1000, // 24h：当日内不重复请求（手动「刷新」按钮仍可强制 refetch）
    retry: false,
    refetchOnWindowFocus: false,
    // 生成中时每 8 秒轮询，直到 status === "ready"
    refetchInterval: (query) => {
      const st = query.state.data?.status
      return st === "generating" ? 8000 : false
    },
  })

  // 刷新处理：权限用户调用大模型重新生成并覆盖今日报告，普通用户仅刷新缓存
  const handleRefresh = async () => {
    if (hasAllCategories) {
      try {
        setIsRegenerating(true)
        await regenerateMarketIndex()
        toast.success("今日市场指数已重新生成")
        // 重新生成后强制刷新缓存以获取最新数据
        await refetch()
      } catch (error) {
        toast.error("重新生成失败: " + (error as Error).message)
      } finally {
        setIsRegenerating(false)
      }
    } else {
      refetch()
    }
  }

  const status = data?.status
  const isReady = status === "ready"
  const isGenerating = status === "generating"
  const isNoBinding = !data?.binding || status === "no_binding"

  // 动态类目配置（颜色固定，标签来自 subCategories）
  const categoryConfig = useMemo(
    () => buildCategoryConfig(data?.subCategories),
    [data?.subCategories]
  )

  // 实时数据轮询：仅在 ready 状态下启动（生成中 / 未绑定不轮询）
  useEffect(() => {
    if (!isReady) {
      setLiveData(null)
      return
    }
    let active = true
    const poll = async () => {
      try {
        const live = await fetchMarketIndexLive()
        if (active && live.loaded) {
          setLiveData(live)
        }
      } catch (err) {
        console.error("Failed to fetch live data:", err)
      }
    }
    poll()
    const interval = setInterval(poll, 5000)
    return () => {
      active = false
      clearInterval(interval)
    }
  }, [isReady, data?.binding?.industryCode])

  const todayIndex = data?.todayIndex
  const hasTodayIndex = !!todayIndex && typeof todayIndex.overall === "number"

  const gmvTrend = liveData?.gmvTrend ?? 0
  const orderTrend = liveData?.orderTrend ?? 0
  const merchTarget = liveData?.activeMerchants ?? 0
  const convTarget = liveData?.conversionRate ?? 0

  const animatedMerch = useAnimatedNumber(merchTarget)
  const animatedConv = useAnimatedNumber(convTarget)

  // 月度客单价环比（本月每日均价均值 vs 上月，%）
  const monthlyPriceChange = useMemo(
    () => calcMonthlyPriceChange(data?.rows, data?.today ?? ""),
    [data]
  )

  const isLive = !!liveData?.loaded

  const mainChartData = useMemo(
    () => (data?.rows ? buildChartData(data.rows, "overall") : []),
    [data]
  )

  const [selectedCategory, setSelectedCategory] = useState<CategoryKey>("overall")

  const categoryChartData = useMemo(
    () =>
      data?.rows
        ? buildChartData(data.rows, selectedCategory)
        : [],
    [data, selectedCategory]
  )

  const recentRows = useMemo(() => {
    if (!data?.rows || data.rows.length === 0) return []
    const rows = data.rows
    let todayIdx = rows.findIndex((r) => r.date === data.today)
    if (todayIdx === -1) {
      // 无今日行时取第一个预测行/未来日期行之前，避免明细表混入预测数据
      todayIdx = rows.findIndex((r) => r.isPredicted || r.date > (data.today ?? ""))
      if (todayIdx === -1) todayIdx = rows.length
    }
    const start = Math.max(0, todayIdx - 7)
    return rows.slice(start, todayIdx).reverse()
  }, [data])

  const stats = data?.stats

  // 单页长滚动：滚动容器 + 章节注册 + 目录高亮
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(
    SECTIONS.length,
    {
      offset: 88,
      ready: !isLoading && !isError && !isNoBinding && !!data,
    }
  )

  // 今日综合指数相对年度均值的百分比位置（用于「较年度均值」指标卡）
  const vsYearAvg =
    hasTodayIndex && stats?.avg && stats.avg > 0
      ? ((todayIndex!.overall - stats.avg) / stats.avg) * 100
      : null

  return (
    <div
      ref={containerRef}
      className="dnx-scroll-root h-full overflow-y-auto scrollbar-thin"
    >
      <div className="mx-auto w-full max-w-[1440px] px-4 pt-4 pb-24 lg:px-8">
      {/* 顶栏 */}
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">市场指数监控</h2>
          <p className="text-muted-foreground text-xs">Market Index</p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={handleRefresh}
          disabled={isFetching || isRegenerating}
        >
          {isRegenerating || isFetching ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <RefreshCw className="size-4" />
          )}
          {hasAllCategories ? "重新生成" : "刷新"}
        </Button>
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
              市场指数按行业隔离展示，未绑定行业时无法查看数据。请前往「行业数据」页面绑定您的经营行业后再回来查看。
            </p>
          </CardContent>
        </Card>
      ) : (
        <>
          {/* 生成中提示条（全局状态） */}
          {isGenerating && (
            <div className="mb-4 flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-4 py-2.5">
              <Loader2 className="size-4 animate-spin text-amber-500" />
              <span className="text-sm text-amber-600 dark:text-amber-400">
                {data?.message || `正在生成今日 ${data?.industryName || ""} 市场指数，请稍候…`}
              </span>
            </div>
          )}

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
                  <span className="text-foreground text-xs font-bold">市场指数监控</span>
                </div>
                <div className="text-muted-foreground mb-3 px-1.5 text-[10.5px]">
                  {data?.today ?? ""}
                  {data?.industryName ? ` · ${data.industryName}` : ""}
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
          {/* 今日核心指标 */}
          <div>
            <div className="mb-3 flex items-center gap-2">
              <h3 className="text-sm font-semibold">今日核心指标</h3>
              {isLive && <LiveBadge />}
            </div>
            <DataHint className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">今日综合指数</p>
                    <BarChart3 className="text-primary size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-2">
                    {hasTodayIndex ? (
                      <>
                        <span className="text-3xl font-bold tabular-nums">
                          {todayIndex?.overall?.toFixed(1)}
                        </span>
                        {getTrendIcon(todayIndex!.trend)}
                      </>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 line-clamp-2 text-xs">
                    {hasTodayIndex ? todayIndex?.summary || "暂无分析" : "等待后端返回数据…"}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">成交趋势</p>
                    <Wallet className="text-amber-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {isLive ? (
                      <span className="text-3xl font-bold tabular-nums">
                        {renderTrendValue(gmvTrend)}
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">较昨日成交环比变化</p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">订单趋势</p>
                    <ShoppingCart className="text-cyan-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {isLive ? (
                      <span className="text-3xl font-bold tabular-nums">
                        {renderTrendValue(orderTrend)}
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">较昨日订单环比变化</p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">较年度均值</p>
                    <Gauge className="text-rose-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {vsYearAvg != null ? (
                      <span
                        className={cn(
                          "text-3xl font-bold tabular-nums",
                          getChangeRateColor(vsYearAvg)
                        )}
                      >
                        {vsYearAvg > 0 ? "+" : ""}
                        {vsYearAvg.toFixed(1)}%
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    今日指数相对年度均值
                    {stats?.avg ? `（均值 ${stats.avg.toFixed(1)}）` : ""}
                  </p>
                </CardContent>
              </Card>
            </DataHint>
          </div>
              </section>

              <section ref={register(1)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={2} labelEn={SECTIONS[1].labelEn} />
          {/* 今日多维数据 */}
          <div>
            <div className="mb-3 flex items-center gap-2">
              <h3 className="text-sm font-semibold">今日多维数据</h3>
              {isLive && <LiveBadge />}
            </div>
            <DataHint className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">环比变化</p>
                    <TrendingUp className="text-muted-foreground size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {hasTodayIndex ? (
                      <span
                        className={cn(
                          "text-3xl font-bold tabular-nums",
                          getChangeRateColor(todayIndex?.changeRate ?? 0)
                        )}
                      >
                        {todayIndex?.changeRate > 0 ? "+" : ""}
                        {todayIndex?.changeRate?.toFixed(1) ?? "—"}%
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">较昨日综合指数变化</p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">月度客单价变化</p>
                    <Tag className="text-indigo-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {monthlyPriceChange != null ? (
                      <span
                        className={cn(
                          "text-3xl font-bold tabular-nums",
                          getChangeRateColor(monthlyPriceChange)
                        )}
                      >
                        {monthlyPriceChange > 0 ? "+" : ""}
                        {monthlyPriceChange.toFixed(1)}%
                      </span>
                    ) : (
                      <span className="text-3xl font-bold tabular-nums text-muted-foreground">—</span>
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    {monthlyPriceChange != null
                      ? "本月均价较上月均值（指数推算，仅供参考）"
                      : "暂无上月对比数据"}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">活跃商家数</p>
                    <Users className="text-emerald-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {isLive ? (
                      <span className="text-3xl font-bold tabular-nums text-emerald-500">
                        {formatMerchants(Math.round(animatedMerch))}
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">当日有成交的商家</p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">转化率</p>
                    <Percent className="text-violet-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    {isLive ? (
                      <span className="text-3xl font-bold tabular-nums text-violet-500">
                        {formatRate(animatedConv)}
                      </span>
                    ) : (
                      <CardLoading />
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">访客到下单的转化比</p>
                </CardContent>
              </Card>
            </DataHint>
          </div>
              </section>

              <section ref={register(2)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={3} labelEn={SECTIONS[2].labelEn} />
          {/* 年度统计 */}
          <div>
            <h3 className="mb-3 text-sm font-semibold">年度统计</h3>
            <DataHint className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">年度指数最低</p>
                    <TrendingDown className="text-rose-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-bold text-rose-500">
                      {stats?.yearLow?.toFixed(1) ?? "—"}
                    </span>
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    年内指数最低值
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">年度峰值指数</p>
                    <Trophy className="text-yellow-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-bold">
                      {stats?.yearHigh?.toFixed(1) ?? "—"}
                    </span>
                  </div>
                  <p className="text-muted-foreground mt-1 flex items-center gap-1 text-xs">
                    <CalendarDays className="size-3" />
                    {stats?.peakDate || "—"}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">年度均值</p>
                    <BarChart3 className="text-primary size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-bold">
                      {stats?.avg?.toFixed(1) ?? "—"}
                    </span>
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    共 {stats?.totalDays ?? 0} 天数据
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="pt-6">
                  <div className="flex items-center justify-between">
                    <p className="text-muted-foreground text-xs">年度指数波动</p>
                    <BarChart3 className="text-violet-500 size-4" />
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-bold text-violet-500">
                      {stats?.yearHigh != null && stats?.yearLow != null
                        ? (stats.yearHigh - stats.yearLow).toFixed(1)
                        : "—"}
                    </span>
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    峰值与最低值之差
                  </p>
                </CardContent>
              </Card>
            </DataHint>
          </div>
              </section>

              <section ref={register(3)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={4} labelEn={SECTIONS[3].labelEn} />
          {/* 主图表：年度综合指数曲线 */}
          <DataHint>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">年度电商指数曲线</CardTitle>
              <CardDescription>实线为历史 / 实时指数，虚线为预测指数</CardDescription>
            </CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={400}>
                <ComposedChart data={mainChartData}>
                  <defs>
                    <linearGradient id="histGrad" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#6366f1" stopOpacity={0.3} />
                      <stop offset="95%" stopColor="#6366f1" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                  <XAxis
                    dataKey="shortDate"
                    tick={{ fontSize: 12.5, fill: "#999" }}
                    interval={29}
                  />
                  <YAxis
                    domain={[0, 100]}
                    tick={{ fontSize: 12.5, fill: "#999" }}
                  />
                  <Tooltip content={<ChartTooltip />} />
                  <Legend />
                  <Area
                    type="monotone"
                    dataKey="historical"
                    name="历史指数"
                    stroke="#6366f1"
                    strokeWidth={2}
                    fill="url(#histGrad)"
                    connectNulls={false}
                  />
                  <Line
                    type="monotone"
                    dataKey="predicted"
                    name="预测指数"
                    stroke="#f59e0b"
                    strokeWidth={2}
                    strokeDasharray="6 4"
                    dot={false}
                    connectNulls={false}
                  />
                  {data?.today && (
                    <ReferenceLine
                      x={shortDate(data.today)}
                      stroke="#ef4444"
                      strokeWidth={1}
                      label={{
                        value: "今日",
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

              <section ref={register(4)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={5} labelEn={SECTIONS[4].labelEn} />
          {/* 类目对比图 */}
          <DataHint>
          <Card>
            <CardHeader>
              <div className="flex items-center justify-between">
                <div>
                  <CardTitle className="text-base">类目指数对比</CardTitle>
                  <CardDescription>切换类目查看不同细分的指数趋势</CardDescription>
                </div>
                <div className="flex flex-wrap gap-1">
                  {(Object.keys(categoryConfig) as CategoryKey[]).map((key) => (
                    <Button
                      key={key}
                      variant={selectedCategory === key ? "default" : "outline"}
                      size="sm"
                      onClick={() => setSelectedCategory(key)}
                    >
                      {categoryConfig[key].label}
                    </Button>
                  ))}
                </div>
              </div>
            </CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={300}>
                <ComposedChart data={categoryChartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                  <XAxis
                    dataKey="shortDate"
                    tick={{ fontSize: 12.5, fill: "#999" }}
                    interval={29}
                  />
                  <YAxis
                    domain={[0, 100]}
                    tick={{ fontSize: 12.5, fill: "#999" }}
                  />
                  <Tooltip content={<ChartTooltip />} />
                  <Legend />
                  <Line
                    type="monotone"
                    dataKey="historical"
                    name="历史"
                    stroke={categoryConfig[selectedCategory].color}
                    strokeWidth={2}
                    dot={false}
                    connectNulls={false}
                  />
                  <Line
                    type="monotone"
                    dataKey="predicted"
                    name="预测"
                    stroke={categoryConfig[selectedCategory].color}
                    strokeWidth={2}
                    strokeDasharray="6 4"
                    dot={false}
                    connectNulls={false}
                    opacity={0.6}
                  />
                </ComposedChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>
          </DataHint>
              </section>

              <section ref={register(5)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <SectionHead index={6} labelEn={SECTIONS[5].labelEn} />
          {/* 数据表 */}
          <Card>
            <CardHeader>
              <CardTitle className="text-base">近期数据明细</CardTitle>
              <CardDescription>过去 7 天指数数据 · 不含今日与未来预测</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>日期</TableHead>
                    <TableHead className="text-right">综合</TableHead>
                    <TableHead className="text-right">{categoryConfig.fresh.label}</TableHead>
                    <TableHead className="text-right">{categoryConfig.crab.label}</TableHead>
                    <TableHead className="text-right">{categoryConfig.voucher.label}</TableHead>
                    <TableHead className="text-right">{categoryConfig.package.label}</TableHead>
                    <TableHead className="text-center">趋势</TableHead>
                    <TableHead className="text-right">环比</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {recentRows.map((row) => (
                    <TableRow key={row.date}>
                      <TableCell className="font-mono text-xs">{row.date}</TableCell>
                      <TableCell className="text-right font-semibold">
                        {row.overall.toFixed(1)}
                      </TableCell>
                      <TableCell className="text-right text-cyan-400">
                        {row.fresh.toFixed(1)}
                      </TableCell>
                      <TableCell className="text-right text-amber-400">
                        {row.crab.toFixed(1)}
                      </TableCell>
                      <TableCell className="text-right text-pink-400">
                        {row.voucher.toFixed(1)}
                      </TableCell>
                      <TableCell className="text-right text-emerald-400">
                        {row.package.toFixed(1)}
                      </TableCell>
                      <TableCell className="text-center">
                        {getTrendIcon(row.trend)}
                      </TableCell>
                      <TableCell
                        className={cn(
                          "text-right text-xs",
                          getChangeRateColor(row.changeRate)
                        )}
                      >
                        {row.changeRate > 0 ? "+" : ""}
                        {row.changeRate.toFixed(1)}%
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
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
