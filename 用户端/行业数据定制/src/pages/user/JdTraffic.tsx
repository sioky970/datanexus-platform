import { Fragment, useEffect, useMemo, useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  ComposedChart,
  Area,
  Line,
  LineChart,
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
  RefreshCw,
  Loader2,
  Eye,
  Users,
  Wallet,
  ShoppingCart,
  Heart,
  Search,
  Activity,
  Clock,
  MousePointerClick,
  TrendingUp,
  TrendingDown,
  Minus,
  Smartphone,
  Monitor,
  Tablet,
  Globe,
  MapPin,
  Flame,
  Info,
} from "lucide-react"

import {
  fetchJdTraffic,
  fetchJdTrafficLive,
  type JdTrafficLive,
} from "@/lib/jd-traffic"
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

// ── 工具函数 ──

function formatInt(n: number | undefined | null): string {
  if (n == null || n <= 0) return "—"
  return Math.round(n).toLocaleString("zh-CN")
}

function formatGmv(wan: number | undefined | null): string {
  if (!wan || wan <= 0) return "—"
  return `${wan.toLocaleString("zh-CN", {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  })} 万元`
}

function formatRate(rate: number | undefined | null): string {
  if (rate == null || rate <= 0) return "—"
  return `${rate.toFixed(2)}%`
}

function formatDuration(sec: number | undefined | null): string {
  if (!sec || sec <= 0) return "—"
  const m = Math.floor(sec / 60)
  const s = Math.round(sec % 60)
  return m > 0 ? `${m}分${s}秒` : `${s}秒`
}

function getTrendIcon(trend: string) {
  if (trend === "up")
    return <TrendingUp className="size-3.5 text-emerald-500" />
  if (trend === "down")
    return <TrendingDown className="size-3.5 text-red-500" />
  return <Minus className="size-3.5 text-muted-foreground" />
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
                className="flex h-full items-center justify-end rounded-md px-2 text-[10px] font-medium text-white transition-all duration-700"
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

// ── 主组件 ──

export function JdTraffic() {
  const [liveData, setLiveData] = useState<JdTrafficLive | null>(null)
  const [expandedKwRank, setExpandedKwRank] = useState<number | null>(null)

  const { data, isLoading, isError, refetch, isFetching } = useQuery({
    queryKey: ["jd-traffic"],
    queryFn: fetchJdTraffic,
    staleTime: 5 * 60 * 1000,
  })

  // 实时数据轮询：5s 拉取一次，驱动卡片数字动效
  useEffect(() => {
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
  }, [])

  const isLive = !!liveData?.loaded

  // 动效目标值：仅使用实时数据，不再回退到日全量数据（避免显示日全量作为占位值）
  const pvTarget = liveData?.todayPV ?? 0
  const uvTarget = liveData?.todayUV ?? 0
  const gmvTarget = liveData?.todayGMV ?? 0
  const ordersTarget = liveData?.todayOrders ?? 0
  const cartTarget = liveData?.todayAddCart ?? 0
  const onlineTarget = liveData?.onlineVisitors ?? 0
  const convTarget = liveData?.conversionRate ?? 0
  const hotnessTarget = liveData?.searchHotness ?? 0

  // 8 个数字动效 hook（必须无条件调用）
  const animPv = useAnimatedNumber(pvTarget)
  const animUv = useAnimatedNumber(uvTarget)
  const animGmv = useAnimatedNumber(gmvTarget)
  const animOrders = useAnimatedNumber(ordersTarget)
  const animCart = useAnimatedNumber(cartTarget)
  const animOnline = useAnimatedNumber(onlineTarget)
  const animConv = useAnimatedNumber(convTarget)
  const animHotness = useAnimatedNumber(hotnessTarget)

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

  // 设备图标映射
  const deviceIcons: Record<string, typeof Smartphone> = {
    移动端: Smartphone,
    PC端: Monitor,
    平板: Tablet,
  }

  // 7 日日期标签（用于关键词走势图 X 轴）
  const trendDates = useMemo(() => {
    if (!data?.date) return []
    const today = new Date(data.date)
    return Array.from({ length: 7 }, (_, i) => {
      const d = new Date(today)
      d.setDate(d.getDate() - (6 - i))
      return `${d.getMonth() + 1}/${d.getDate()}`
    })
  }, [data?.date])

  // 关键词走势图数据
  const getKwTrendData = (trend7d: number[]) =>
    trend7d.map((val, i) => ({
      day: trendDates[i] ?? `D-${6 - i}`,
      index: val,
    }))

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">单日流量分布（京东）</h1>
            <p className="text-muted-foreground text-xs">
              JD Traffic · 京东平台 24 小时流量实时监控
            </p>
          </div>
          <div className="flex items-center gap-3">
            {data && (
              <Badge variant="outline" className="text-xs">
                {data.date} · 当前 {String(data.currentHour).padStart(2, "0")}:00
              </Badge>
            )}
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
        ) : !data ? null : (
          <>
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
                <Info className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
                <p className="text-xs text-amber-200">
                  当前实时数据展示为<span className="font-medium">昨日此时至当前时间的 24 小时滚动窗口</span>数据，非自然日（0 点起）统计口径。累计型指标在该窗口内单调上扬，瞬时型指标反映当前时段实时状态。
                </p>
              </div>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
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

                {/* 今日 GMV */}
                <Card>
                  <CardContent className="pt-6">
                    <div className="flex items-center justify-between">
                      <p className="text-muted-foreground text-xs">今日成交额</p>
                      <Wallet className="size-4 text-amber-500" />
                    </div>
                    <div className="mt-2">
                      {isLive ? (
                        <div className="text-3xl font-bold tabular-nums text-amber-500">
                          {formatGmv(animGmv)}
                        </div>
                      ) : (
                        <CardLoading />
                      )}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">GMV · 累计型</p>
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
              </div>
            </div>

            {/* 瞬时型辅助指标 */}
            <div>
              <div className="mb-3 flex items-center gap-2">
                <h3 className="text-sm font-semibold">实时用户行为指标</h3>
                {isLive && <LiveBadge />}
              </div>
              {isLive ? (
                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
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
                </div>
              ) : (
                <Card>
                  <CardContent className="flex items-center justify-center py-10">
                    <CardLoading />
                  </CardContent>
                </Card>
              )}
            </div>

            {/* 24 小时流量分布曲线 */}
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
                      tick={{ fontSize: 10, fill: "#999" }}
                      interval={1}
                    />
                    <YAxis
                      yAxisId="left"
                      tick={{ fontSize: 11, fill: "#999" }}
                      tickFormatter={(v) => `${(v / 10000).toFixed(0)}万`}
                    />
                    <YAxis
                      yAxisId="right"
                      orientation="right"
                      tick={{ fontSize: 11, fill: "#999" }}
                      tickFormatter={(v) => `${(v / 10000).toFixed(1)}万`}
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
                      dataKey="gmv"
                      name="GMV 成交额(万元)"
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
                          fontSize: 11,
                        }}
                      />
                    )}
                  </ComposedChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>

            {/* 24 小时明细表 */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base">24 小时流量明细</CardTitle>
                <CardDescription>逐小时展示 PV / UV / 访客 / GMV / 订单 / 转化率</CardDescription>
              </CardHeader>
              <CardContent>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="text-center">时段</TableHead>
                      <TableHead className="text-right">PV</TableHead>
                      <TableHead className="text-right">UV</TableHead>
                      <TableHead className="text-right">访客数</TableHead>
                      <TableHead className="text-right">GMV(万元)</TableHead>
                      <TableHead className="text-right">订单</TableHead>
                      <TableHead className="text-right">转化率</TableHead>
                      <TableHead className="text-center">状态</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {hoursData.map((h) => (
                      <TableRow
                        key={h.hour}
                        className={cn(h.hour === data.currentHour && "bg-primary/5")}
                      >
                        <TableCell className="text-center font-mono text-xs font-medium">
                          {h.label}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">
                          {formatInt(h.pv)}
                        </TableCell>
                        <TableCell className="text-right tabular-nums text-cyan-400">
                          {formatInt(h.uv)}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">
                          {formatInt(h.visitors)}
                        </TableCell>
                        <TableCell className="text-right tabular-nums text-amber-400">
                          {h.gmv.toFixed(1)}
                        </TableCell>
                        <TableCell className="text-right tabular-nums text-emerald-400">
                          {formatInt(h.orders)}
                        </TableCell>
                        <TableCell className="text-right tabular-nums text-pink-400">
                          {h.conversionRate.toFixed(2)}%
                        </TableCell>
                        <TableCell className="text-center">
                          <Badge
                            variant={h.isActual ? "default" : "secondary"}
                            className="text-[10px]"
                          >
                            {h.isActual ? "实际" : "预测"}
                          </Badge>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>

            {/* 流量来源 + 设备分布 */}
            <div className="grid gap-6 lg:grid-cols-2">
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
                        tick={{ fontSize: 11, fill: "#999" }}
                        tickFormatter={(v) => `${v}%`}
                      />
                      <YAxis
                        type="category"
                        dataKey="name"
                        tick={{ fontSize: 11, fill: "#ccc" }}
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
                          <span className="text-[10px] text-muted-foreground">新访客</span>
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
                          <span className="text-[10px] text-muted-foreground">老访客</span>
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
            <Card>
              <CardHeader>
                <CardTitle className="text-base">细分类目流量对比</CardTitle>
                <CardDescription>
                  生鲜水产 / 大闸蟹生鲜类 / 大闸蟹礼券 / 大闸蟹礼包 的 PV 与 UV 对比
                </CardDescription>
              </CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={280}>
                  <BarChart data={categoriesData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.3} />
                    <XAxis
                      dataKey="name"
                      tick={{ fontSize: 11, fill: "#ccc" }}
                    />
                    <YAxis
                      tick={{ fontSize: 11, fill: "#999" }}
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

            {/* 热搜关键词 TOP 50（可滚动，点击展开 7 日走势） */}
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Flame className="size-4 text-rose-500" />
                  <CardTitle className="text-base">热搜关键词 TOP 50</CardTitle>
                </div>
                <CardDescription>
                  京东站内搜索热度指数排行 · 含长尾词 · 点击关键词展开 7 日走势
                </CardDescription>
              </CardHeader>
              <CardContent>
                <div className="max-h-[520px] overflow-y-auto">
                  <Table>
                    <TableHeader>
                      <TableRow className="sticky top-0 z-10 bg-background">
                        <TableHead className="text-center">排名</TableHead>
                        <TableHead>关键词</TableHead>
                        <TableHead className="text-right">指数</TableHead>
                        <TableHead className="text-center">趋势</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {(data.keywords ?? []).map((kw) => (
                        <Fragment key={kw.rank}>
                          <TableRow
                            className="cursor-pointer hover:bg-muted/50"
                            onClick={() =>
                              setExpandedKwRank(
                                expandedKwRank === kw.rank ? null : kw.rank
                              )
                            }
                          >
                            <TableCell className="text-center">
                              <Badge
                                variant={kw.rank <= 3 ? "default" : "secondary"}
                                className="size-6 justify-center p-0 text-[10px]"
                              >
                                {kw.rank}
                              </Badge>
                            </TableCell>
                            <TableCell className="font-medium">{kw.word}</TableCell>
                            <TableCell className="text-right tabular-nums text-amber-400">
                              {kw.index.toFixed(1)}
                            </TableCell>
                            <TableCell className="text-center">
                              {getTrendIcon(kw.trend)}
                            </TableCell>
                          </TableRow>
                          {expandedKwRank === kw.rank && (
                            <TableRow className="bg-muted/20">
                              <TableCell colSpan={4} className="p-4">
                                <div className="mb-2 text-xs text-muted-foreground">
                                  「{kw.word}」7 日热度指数走势
                                </div>
                                <ResponsiveContainer width="100%" height={180}>
                                  <LineChart data={getKwTrendData(kw.trend7d)}>
                                    <CartesianGrid
                                      strokeDasharray="3 3"
                                      stroke="#333"
                                      opacity={0.2}
                                    />
                                    <XAxis
                                      dataKey="day"
                                      tick={{ fontSize: 11, fill: "#999" }}
                                    />
                                    <YAxis
                                      domain={[0, 100]}
                                      tick={{ fontSize: 11, fill: "#999" }}
                                    />
                                    <Tooltip
                                      contentStyle={{
                                        backgroundColor: "#1e1e2e",
                                        border: "1px solid #333",
                                        borderRadius: "8px",
                                      }}
                                      formatter={(v: number) => [
                                        `${v.toFixed(1)}`,
                                        "热度指数",
                                      ]}
                                    />
                                    <Line
                                      type="monotone"
                                      dataKey="index"
                                      name="热度指数"
                                      stroke="#f59e0b"
                                      strokeWidth={2}
                                      dot={{ r: 3, fill: "#f59e0b" }}
                                    />
                                  </LineChart>
                                </ResponsiveContainer>
                              </TableCell>
                            </TableRow>
                          )}
                        </Fragment>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              </CardContent>
            </Card>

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
                            className="size-6 justify-center p-0 text-[10px]"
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
                <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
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
                    <p className="text-muted-foreground text-xs">总 GMV</p>
                    <p className="text-lg font-bold tabular-nums text-amber-400">
                      {formatGmv(data.dailyTotals.gmv)}
                    </p>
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
                </div>
              </CardContent>
            </Card>
          </>
        )}
      </div>
    </div>
  )
}
