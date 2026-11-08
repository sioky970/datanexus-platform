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
  Flame,
  Trophy,
  Tag,
} from "lucide-react"

import {
  fetchMarketIndex,
  fetchMarketIndexLive,
  type LiveMarketData,
  type MarketIndexRow,
} from "@/lib/market-index"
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

// ── 类目配置 ──

type CategoryKey = "overall" | "fresh" | "crab" | "voucher" | "package"

const categoryConfig: Record<
  CategoryKey,
  { label: string; color: string }
> = {
  overall: { label: "综合指数", color: "#6366f1" },
  fresh: { label: "生鲜水产", color: "#06b6d4" },
  crab: { label: "大闸蟹生鲜类", color: "#f59e0b" },
  voucher: { label: "礼券", color: "#ec4899" },
  package: { label: "礼包", color: "#10b981" },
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

// 成交额格式化：统一展示「万元 + 1 位小数 + 千分位」，保留精度不转亿元
function formatGmv(wan: number | undefined | null): string {
  if (!wan || wan <= 0) return "—"
  return `${wan.toLocaleString("zh-CN", {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  })} 万元`
}

// 订单量格式化：万单
function formatOrders(wan: number | undefined | null): string {
  if (!wan || wan <= 0) return "—"
  return `${wan.toFixed(1)} 万单`
}

// 价格格式化：元（1 位小数）
function formatPrice(yuan: number | undefined | null): string {
  if (!yuan || yuan <= 0) return "—"
  return `${yuan.toFixed(1)} 元`
}

// 商家数格式化
function formatMerchants(n: number | undefined | null): string {
  if (!n || n <= 0) return "—"
  return `${n.toLocaleString("zh-CN")} 家`
}

// 转化率格式化
function formatRate(rate: number | undefined | null): string {
  if (rate == null || rate <= 0) return "—"
  return `${rate.toFixed(2)}%`
}

// ── 数字动效 Hook ──
//
// 当 target 变化时，用 requestAnimationFrame 在 duration 内从当前值平滑过渡到 target。
// 缓动函数 easeOutExpo，让数字「跳到接近目标后慢慢落定」，类似电商可视化后台的滚动效果。
function useAnimatedNumber(target: number, duration = 900) {
  const [value, setValue] = useState(target)
  const valueRef = useRef(target)
  const rafRef = useRef(0)

  useEffect(() => {
    const from = valueRef.current
    // 目标与当前相同（或都是 0）则不启动动画
    if (from === target) return
    const start = performance.now()
    cancelAnimationFrame(rafRef.current)

    const tick = (now: number) => {
      const elapsed = now - start
      const t = Math.min(elapsed / duration, 1)
      // easeOutExpo：前段快、后段慢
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
    <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-500">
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

// ── 主组件 ──

export function MarketIndex() {
  const [selectedCategory, setSelectedCategory] =
    useState<CategoryKey>("overall")
  const [liveData, setLiveData] = useState<LiveMarketData | null>(null)

  const { data, isLoading, isError, refetch, isFetching } = useQuery({
    queryKey: ["market-index"],
    queryFn: fetchMarketIndex,
    staleTime: 5 * 60 * 1000,
  })

  // 实时数据轮询：5s 拉取一次今日实时数据，驱动卡片数字动效。
  // 后端每 5s 推进偏移量（成交额/订单单调上扬，转化率/客单价/商家数浮动）。
  useEffect(() => {
    if (!data) return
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
  }, [data])

  const todayIndex = data?.todayIndex

  // 今日基础数据可用性：后端未返回今日数据时不显示占位值
  const hasTodayIndex = !!todayIndex && typeof todayIndex.overall === "number"

  // 动效目标值：仅使用实时数据，不再回退到今日基础数据（避免显示日全量作为占位值）
  const gmvTarget = liveData?.totalGmv ?? 0
  const ordersTarget = liveData?.orderCount ?? 0
  const priceTarget = liveData?.avgPrice ?? 0
  const merchTarget = liveData?.activeMerchants ?? 0
  const convTarget = liveData?.conversionRate ?? 0

  // 5 个数字动效 hook（必须无条件调用）
  const animatedGmv = useAnimatedNumber(gmvTarget)
  const animatedOrders = useAnimatedNumber(ordersTarget)
  const animatedPrice = useAnimatedNumber(priceTarget)
  const animatedMerch = useAnimatedNumber(merchTarget)
  const animatedConv = useAnimatedNumber(convTarget)

  const isLive = !!liveData?.loaded

  const mainChartData = useMemo(
    () => (data?.rows ? buildChartData(data.rows, "overall") : []),
    [data]
  )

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
    // 以今日为中心取 14 天（前 7 + 今日 + 后 6），避免落到年末预测数据
    let todayIdx = rows.findIndex((r) => r.date === data.today)
    if (todayIdx === -1) {
      // 今日无记录时，取最接近且不晚于今日的位置
      todayIdx = rows.length - 1
      for (let i = 0; i < rows.length; i++) {
        if (rows[i].date <= data.today) todayIdx = i
        else break
      }
    }
    const start = Math.max(0, todayIdx - 7)
    const end = Math.min(rows.length, todayIdx + 7) // 含今日后 6 天
    return rows.slice(start, end).reverse()
  }, [data])

  const stats = data?.stats

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">市场指数监控</h1>
            <p className="text-muted-foreground text-xs">
              Market Index · 大闸蟹电商趋势指数
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => refetch()}
            disabled={isFetching}
          >
            {isFetching ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            刷新
          </Button>
        </div>
      </header>

      <div className="space-y-6 p-6">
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
        ) : !data || data.rows.length === 0 ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <BarChart3 className="text-muted-foreground mb-3 size-12" />
              <p className="text-muted-foreground">
                暂无指数数据
              </p>
              <p className="text-muted-foreground mt-1 text-xs">
                请联系管理员触发生成
              </p>
            </CardContent>
          </Card>
        ) : (
          <>
            {/* 今日核心指标 */}
            <div>
              <div className="mb-3 flex items-center gap-2">
                <h3 className="text-sm font-semibold">今日核心指标</h3>
                {isLive && <LiveBadge />}
              </div>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        今日综合指数
                      </p>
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
                      <p className="text-muted-foreground text-xs">
                        全市场总成交额
                      </p>
                      <Wallet className="text-amber-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      {isLive ? (
                        <span className="text-3xl font-bold tabular-nums text-amber-500">
                          {formatGmv(animatedGmv)}
                        </span>
                      ) : (
                        <CardLoading />
                      )}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">
                      四大类目合计 GMV
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        今日订单量
                      </p>
                      <ShoppingCart className="text-cyan-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      {isLive ? (
                        <span className="text-3xl font-bold tabular-nums text-cyan-500">
                          {formatOrders(animatedOrders)}
                        </span>
                      ) : (
                        <CardLoading />
                      )}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">
                      全市场下单总量
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        今日领涨类目
                      </p>
                      <Flame className="text-rose-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      {hasTodayIndex ? (
                        <span className="text-2xl font-bold text-rose-500">
                          {todayIndex?.hotCategory || "—"}
                        </span>
                      ) : (
                        <CardLoading />
                      )}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">
                      当日最热细分类目
                    </p>
                  </CardContent>
                </Card>
              </div>
            </div>

            {/* 今日多维数据 */}
            <div>
              <div className="mb-3 flex items-center gap-2">
                <h3 className="text-sm font-semibold">今日多维数据</h3>
                {isLive && <LiveBadge />}
              </div>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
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
                    <p className="text-muted-foreground mt-1 text-xs">
                      较昨日综合指数变化
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        平均客单价
                      </p>
                      <Tag className="text-indigo-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      {isLive ? (
                        <span className="text-3xl font-bold tabular-nums text-indigo-500">
                          {formatPrice(animatedPrice)}
                        </span>
                      ) : (
                        <CardLoading />
                      )}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">
                      全市场平均订单金额
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        活跃商家数
                      </p>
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
                    <p className="text-muted-foreground mt-1 text-xs">
                      当日有成交的商家
                    </p>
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
                    <p className="text-muted-foreground mt-1 text-xs">
                      访客到下单的转化比
                    </p>
                  </CardContent>
                </Card>
              </div>
            </div>

            {/* 年度统计 */}
            <div>
              <h3 className="mb-3 text-sm font-semibold">年度统计</h3>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        年度累计成交额
                      </p>
                      <Wallet className="text-amber-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      <span className="text-2xl font-bold text-amber-500">
                        {formatGmv(stats?.totalGmv)}
                      </span>
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">
                      日均 {formatGmv(stats?.avgDailyGmv)}
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">
                        年度峰值指数
                      </p>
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
                      <p className="text-muted-foreground text-xs">
                        年度均值
                      </p>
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
                      <p className="text-muted-foreground text-xs">
                        成交额峰值日
                      </p>
                      <Wallet className="text-rose-500 size-4" />
                    </div>
                    <div className="mt-2 flex items-baseline gap-1">
                      <span className="text-2xl font-bold text-rose-500">
                        {formatGmv(stats?.peakGmv)}
                      </span>
                    </div>
                    <p className="text-muted-foreground mt-1 flex items-center gap-1 text-xs">
                      <CalendarDays className="size-3" />
                      {stats?.peakGmvDate || "—"}
                    </p>
                  </CardContent>
                </Card>
              </div>
            </div>

            {/* 主图表：年度综合指数曲线 */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base">
                  年度电商指数曲线
                </CardTitle>
                <CardDescription>
                  实线为历史 / 实时指数，虚线为预测指数
                </CardDescription>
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
                      tick={{ fontSize: 11, fill: "#999" }}
                      interval={29}
                    />
                    <YAxis
                      domain={[0, 100]}
                      tick={{ fontSize: 11, fill: "#999" }}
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
                          fontSize: 11,
                        }}
                      />
                    )}
                  </ComposedChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>

            {/* 类目对比图 */}
            <Card>
              <CardHeader>
                <div className="flex items-center justify-between">
                  <div>
                    <CardTitle className="text-base">类目指数对比</CardTitle>
                    <CardDescription>
                      切换类目查看不同细分的指数趋势
                    </CardDescription>
                  </div>
                  <div className="flex gap-1">
                    {(Object.keys(categoryConfig) as CategoryKey[]).map(
                      (key) => (
                        <Button
                          key={key}
                          variant={
                            selectedCategory === key
                              ? "default"
                              : "outline"
                          }
                          size="sm"
                          onClick={() => setSelectedCategory(key)}
                        >
                          {categoryConfig[key].label}
                        </Button>
                      )
                    )}
                  </div>
                </div>
              </CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={300}>
                  <ComposedChart data={categoryChartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                    <XAxis
                      dataKey="shortDate"
                      tick={{ fontSize: 11, fill: "#999" }}
                      interval={29}
                    />
                    <YAxis
                      domain={[0, 100]}
                      tick={{ fontSize: 11, fill: "#999" }}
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

            {/* 数据表 */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base">近期数据明细</CardTitle>
                <CardDescription>今日前后 14 天指数数据</CardDescription>
              </CardHeader>
              <CardContent>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>日期</TableHead>
                      <TableHead className="text-right">综合</TableHead>
                      <TableHead className="text-right">生鲜水产</TableHead>
                      <TableHead className="text-right">大闸蟹生鲜类</TableHead>
                      <TableHead className="text-right">礼券</TableHead>
                      <TableHead className="text-right">礼包</TableHead>
                      <TableHead className="text-center">趋势</TableHead>
                      <TableHead className="text-right">环比</TableHead>
                      <TableHead className="text-center">类型</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {recentRows.map((row) => (
                      <TableRow key={row.date}>
                        <TableCell className="font-mono text-xs">
                          {row.date}
                        </TableCell>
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
                        <TableCell className="text-center">
                          <Badge
                            variant={row.isPredicted ? "secondary" : "outline"}
                            className="text-[10px]"
                          >
                            {row.isPredicted ? "预测" : "实际"}
                          </Badge>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>
          </>
        )}
      </div>
    </div>
  )
}
