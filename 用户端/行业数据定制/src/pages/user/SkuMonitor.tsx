import { useState, useEffect, useCallback, useRef } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
  ReferenceLine,
} from "recharts"
import {
  Loader2,
  Sparkles,
  Eye,
  Trash2,
  RefreshCw,
  Plus,
  ExternalLink,
  Info,
  TrendingUp,
  TrendingDown,
  Minus,
  Activity,
  Search,
  Zap,
  Target,
} from "lucide-react"
import { toast } from "sonner"

import {
  fetchSkuMonitorList,
  fetchSkuMonitorData,
  fetchSkuMonitorLive,
  addSkuMonitor,
  deleteSkuMonitor,
  refreshSkuTitle,
  type SkuMonitorItem,
  type SkuMonitorDataPoint,
  type SkuMonitorLiveItem,
} from "@/lib/sku-monitor"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"

// ── 颜色常量 ──

const METRIC_COLORS = {
  competition: "#ef4444", // 红
  search: "#3b82f6", // 蓝
  traffic: "#f59e0b", // 琥珀
}

const METRIC_LABELS = {
  competition: "竞争指数",
  search: "搜索曝光",
  traffic: "流量指数",
}

// ── 工具函数 ──

/** 格式化时间轴标签 */
function formatTimeAxis(recordedAt: string): string {
  // recordedAt 格式: "2026-08-03 15:04:05"，1 小时范围只显示 HH:MM
  const parts = recordedAt.split(" ")
  const time = parts[1] || ""
  return time.substring(0, 5)
}

/** 竞争指数等级 */
function getIndexLevel(value: number): { label: string; color: string } {
  if (value >= 80) return { label: "极强", color: "text-red-400" }
  if (value >= 65) return { label: "较强", color: "text-orange-400" }
  if (value >= 50) return { label: "中等", color: "text-amber-400" }
  if (value >= 35) return { label: "偏弱", color: "text-yellow-400" }
  return { label: "较弱", color: "text-blue-400" }
}

/** 趋势箭头 */
function TrendIcon({ prev, curr }: { prev: number; curr: number }) {
  const diff = curr - prev
  if (Math.abs(diff) < 0.3) {
    return <Minus className="size-3 text-muted-foreground" />
  }
  if (diff > 0) {
    return <TrendingUp className="size-3 text-emerald-400" />
  }
  return <TrendingDown className="size-3 text-red-400" />
}

// ── 加载中卡片 ──

function CardLoading({ label }: { label: string }) {
  return (
    <div className="flex items-center gap-2 rounded-lg border border-border/50 bg-muted/30 px-3 py-2">
      <Loader2 className="size-3 animate-spin text-muted-foreground" />
      <span className="text-[11px] text-muted-foreground">{label}</span>
    </div>
  )
}

// ── 实时指数小卡片 ──

function IndexCard({
  icon: Icon,
  label,
  value,
  color,
  liveLoaded,
}: {
  icon: typeof Activity
  label: string
  value: number
  color: string
  liveLoaded: boolean
}) {
  return (
    <div className="rounded-lg border bg-card p-3">
      <div className="flex items-center gap-1.5">
        <Icon className={cn("size-3.5", color)} />
        <span className="text-[11px] text-muted-foreground">{label}</span>
      </div>
      {liveLoaded ? (
        <div className={cn("mt-1 text-xl font-bold tabular-nums", color)}>
          {value.toFixed(1)}
        </div>
      ) : (
        <div className="mt-1">
          <CardLoading label="加载中…" />
        </div>
      )}
    </div>
  )
}

// ── 主组件 ──

export function SkuMonitor() {
  const queryClient = useQueryClient()
  const [inputValue, setInputValue] = useState("")
  const [selectedSku, setSelectedSku] = useState<string | null>(null)
  const timeRange = 1 // 固定 1 小时周期
  const [liveData, setLiveData] = useState<SkuMonitorLiveItem[]>([])
  const [isLiveLoading, setIsLiveLoading] = useState(true)
  const liveTimerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  // ── 数据查询 ──

  const { data: listData, isLoading: listLoading } = useQuery({
    queryKey: ["sku-monitor-list"],
    queryFn: fetchSkuMonitorList,
    staleTime: 10 * 1000,
  })

  const { data: chartData, isLoading: chartLoading } = useQuery({
    queryKey: ["sku-monitor-data", selectedSku, timeRange],
    queryFn: () => fetchSkuMonitorData(selectedSku!, timeRange),
    enabled: !!selectedSku,
    staleTime: 10 * 1000,
    refetchInterval: 60 * 1000, // 每 1 分钟自动刷新，获取最新入库的数据点
  })

  // ── 实时数据轮询（指数每 1 分钟更新一次，30s 轮询足够）──

  const pollLive = useCallback(async () => {
    try {
      const resp = await fetchSkuMonitorLive()
      setLiveData(resp.items || [])
      setIsLiveLoading(false)
    } catch {
      // 静默失败，不打断用户
    }
  }, [])

  useEffect(() => {
    pollLive()
    liveTimerRef.current = setInterval(pollLive, 30000)
    return () => {
      if (liveTimerRef.current) clearInterval(liveTimerRef.current)
    }
  }, [pollLive])

  // 自动选中第一个 SKU
  useEffect(() => {
    if (!selectedSku && listData?.items && listData.items.length > 0) {
      setSelectedSku(listData.items[0].sku)
    }
  }, [listData, selectedSku])

  // ── 操作 ──

  const addMutation = useMutation({
    mutationFn: () => addSkuMonitor({ sku: inputValue.trim() }),
    onSuccess: (resp) => {
      toast.success(resp.titleFetched ? `已添加：${resp.productTitle}` : `已添加 SKU ${resp.sku}（标题抓取失败，使用占位）`)
      setInputValue("")
      queryClient.invalidateQueries({ queryKey: ["sku-monitor-list"] })
      pollLive()
      if (!selectedSku) setSelectedSku(resp.sku)
    },
    onError: (err: Error) => toast.error("添加失败：" + err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteSkuMonitor(id),
    onSuccess: () => {
      toast.success("已删除监控")
      queryClient.invalidateQueries({ queryKey: ["sku-monitor-list"] })
      pollLive()
    },
    onError: (err: Error) => toast.error("删除失败：" + err.message),
  })

  const refreshMutation = useMutation({
    mutationFn: (id: string) => refreshSkuTitle(id),
    onSuccess: (resp) => {
      toast.success(`标题已刷新：${resp.productTitle}`)
      queryClient.invalidateQueries({ queryKey: ["sku-monitor-list"] })
    },
    onError: (err: Error) => toast.error("刷新失败：" + err.message),
  })

  const handleAdd = () => {
    const trimmed = inputValue.trim()
    if (!trimmed) {
      toast.error("请输入 SKU 或商品链接")
      return
    }
    addMutation.mutate()
  }

  const handleDelete = (item: SkuMonitorItem) => {
    if (confirm(`确认删除监控「${item.productTitle || item.sku}」？`)) {
      deleteMutation.mutate(item.id)
      if (selectedSku === item.sku) {
        const remaining = listData?.items?.filter((i) => i.sku !== item.sku) || []
        setSelectedSku(remaining.length > 0 ? remaining[0].sku : null)
      }
    }
  }

  const items = listData?.items || []
  const liveMap = new Map(liveData.map((d) => [d.sku, d]))
  const selectedLive = selectedSku ? liveMap.get(selectedSku) : undefined
  const selectedListItem = items.find((i) => i.sku === selectedSku)
  const chartPoints: SkuMonitorDataPoint[] = chartData?.points || []

  // 选中 SKU 的前一个数据点（用于趋势判断）
  const prevPoint = chartPoints.length > 1
    ? chartPoints[chartPoints.length - 2]
    : undefined

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">SKU 监控</h1>
            <p className="text-muted-foreground text-xs">
              SKU Monitor · 京东商品竞争指数实时监控 · 标题自动抓取 · 折线图回溯
            </p>
          </div>
          {liveData.length > 0 && (
            <Badge variant="outline" className="gap-1.5 text-xs">
              <span className="relative flex size-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
              </span>
              LIVE · {liveData.length} 个SKU
            </Badge>
          )}
        </div>
      </header>

      <div className="space-y-6 p-6">
        {/* 功能说明 */}
        <div className="flex items-start gap-2 rounded-lg border border-cyan-500/30 bg-cyan-500/10 px-4 py-3">
          <Info className="mt-0.5 size-4 shrink-0 text-cyan-500" />
          <div className="text-xs leading-relaxed text-cyan-100">
            <span className="font-semibold">功能说明：</span>
            竞争走势代表搜索排名的综合计算指数。搜索曝光数是用户点击停留指数，流量指数是指多次搜索显示排名稳定性指数。
          </div>
        </div>

        {/* 添加 SKU */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Plus className="size-4 text-indigo-500" />
              <CardTitle className="text-base">添加 SKU 监控</CardTitle>
            </div>
          </CardHeader>
          <CardContent>
            <div className="flex items-center gap-2">
              <Input
                value={inputValue}
                onChange={(e) => setInputValue(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault()
                    handleAdd()
                  }
                }}
                placeholder="输入 SKU 编号或京东商品链接，如 100007455319 或 https://item.jd.com/100007455319.html"
                className="flex-1"
              />
              <Button size="sm" onClick={handleAdd} disabled={addMutation.isPending || !inputValue.trim()}>
                {addMutation.isPending ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    添加中…
                  </>
                ) : (
                  <>
                    <Plus className="size-4" />
                    添加监控
                  </>
                )}
              </Button>
            </div>
          </CardContent>
        </Card>

        {/* 主内容：列表 + 图表 */}
        {listLoading ? (
          <Card>
            <CardContent className="flex items-center justify-center py-20">
              <Loader2 className="text-muted-foreground size-8 animate-spin" />
              <span className="text-muted-foreground ml-3">加载中…</span>
            </CardContent>
          </Card>
        ) : items.length === 0 ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <Eye className="text-muted-foreground size-12" />
              <p className="text-muted-foreground mt-4 text-sm">尚未添加任何 SKU 监控</p>
              <p className="text-muted-foreground mt-1 text-xs">请在上方输入京东商品 SKU 或链接，开始监控竞争指数</p>
            </CardContent>
          </Card>
        ) : (
          <div className="grid gap-6 lg:grid-cols-[360px_1fr]">
            {/* 左：监控列表 */}
            <div className="space-y-3">
              <div className="flex items-center gap-2">
                <Eye className="size-4 text-indigo-500" />
                <span className="text-sm font-semibold">监控列表</span>
                <Badge variant="outline" className="text-[10px]">{items.length} 个</Badge>
              </div>
              <div className="space-y-2">
                {items.map((item) => {
                  const live = liveMap.get(item.sku)
                  const compIndex = live?.competitionIndex ?? item.competitionIndex
                  const level = getIndexLevel(compIndex)
                  const isSelected = selectedSku === item.sku
                  return (
                    <div
                      key={item.id}
                      className={cn(
                        "cursor-pointer rounded-lg border p-3 transition-colors",
                        isSelected
                          ? "border-primary/40 bg-primary/5"
                          : "hover:bg-muted/50"
                      )}
                      onClick={() => setSelectedSku(item.sku)}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1.5">
                            <span className="text-xs font-mono text-muted-foreground">{item.sku}</span>
                            <a
                              href={item.url}
                              target="_blank"
                              rel="noopener noreferrer"
                              onClick={(e) => e.stopPropagation()}
                              className="text-muted-foreground hover:text-primary"
                            >
                              <ExternalLink className="size-3" />
                            </a>
                          </div>
                          <p className="mt-0.5 line-clamp-2 text-xs leading-snug">
                            {item.productTitle || "标题未获取"}
                          </p>
                        </div>
                        <div className="flex shrink-0 flex-col items-end gap-1">
                          <div className={cn("text-lg font-bold tabular-nums", level.color)}>
                            {isLiveLoading ? "…" : compIndex.toFixed(1)}
                          </div>
                          <Badge variant="outline" className={cn("text-[9px]", level.color)}>
                            {level.label}
                          </Badge>
                        </div>
                      </div>
                      <div className="mt-2 flex items-center gap-2 border-t pt-2">
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-6 px-2 text-[10px]"
                          onClick={(e) => {
                            e.stopPropagation()
                            refreshMutation.mutate(item.id)
                          }}
                          disabled={refreshMutation.isPending}
                        >
                          <RefreshCw className={cn("size-3", refreshMutation.isPending && "animate-spin")} />
                          刷新标题
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-6 px-2 text-[10px] text-red-400 hover:text-red-500"
                          onClick={(e) => {
                            e.stopPropagation()
                            handleDelete(item)
                          }}
                          disabled={deleteMutation.isPending}
                        >
                          <Trash2 className="size-3" />
                          删除
                        </Button>
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>

            {/* 右：竞争指数走势图 */}
            <div className="space-y-4">
              {/* 时间范围选择 */}
              <div className="flex items-center gap-2">
                <Activity className="size-4 text-red-500" />
                <span className="text-sm font-semibold">竞争指数走势</span>
                {selectedListItem && (
                  <span className="text-xs text-muted-foreground">
                    · {selectedListItem.productTitle || selectedListItem.sku}
                  </span>
                )}
                <Badge variant="outline" className="ml-auto text-[11px]">
                  近 1 小时
                </Badge>
              </div>

              {/* 当前指数卡片 */}
              <div className="grid grid-cols-3 gap-3">
                <IndexCard
                  icon={Target}
                  label="竞争指数"
                  value={selectedLive?.competitionIndex ?? 0}
                  color="text-red-400"
                  liveLoaded={!isLiveLoading && !!selectedLive}
                />
                <IndexCard
                  icon={Search}
                  label="搜索曝光指数"
                  value={selectedLive?.searchIndex ?? 0}
                  color="text-blue-400"
                  liveLoaded={!isLiveLoading && !!selectedLive}
                />
                <IndexCard
                  icon={Zap}
                  label="流量指数"
                  value={selectedLive?.trafficIndex ?? 0}
                  color="text-amber-400"
                  liveLoaded={!isLiveLoading && !!selectedLive}
                />
              </div>

              {/* 折线图 */}
              <Card>
                <CardContent className="pt-6">
                  {chartLoading ? (
                    <div className="flex h-80 items-center justify-center">
                      <Loader2 className="text-muted-foreground size-8 animate-spin" />
                    </div>
                  ) : chartPoints.length === 0 ? (
                    <div className="flex h-80 flex-col items-center justify-center">
                      <Activity className="text-muted-foreground size-10" />
                      <p className="text-muted-foreground mt-3 text-sm">暂无数据</p>
                      <p className="text-muted-foreground mt-1 text-xs">请在左侧选择一个 SKU 查看竞争指数走势</p>
                    </div>
                  ) : (
                    <ResponsiveContainer width="100%" height={320}>
                      <LineChart data={chartPoints} margin={{ top: 5, right: 20, bottom: 5, left: 0 }}>
                        <CartesianGrid strokeDasharray="3 3" className="stroke-border" />
                        <XAxis
                          dataKey="recordedAt"
                          tickFormatter={(v) => formatTimeAxis(v)}
                          className="text-[10px]"
                          tick={{ fontSize: 10 }}
                          interval="preserveStartEnd"
                          minTickGap={30}
                        />
                        <YAxis domain={[0, 100]} className="text-[10px]" tick={{ fontSize: 10 }} />
                        <Tooltip
                          labelFormatter={(label) => `时间: ${label}`}
                          formatter={(value: number, name: string) => [
                            Number(value).toFixed(2),
                            METRIC_LABELS[name as keyof typeof METRIC_LABELS] || name,
                          ]}
                          contentStyle={{
                            backgroundColor: "hsl(var(--card))",
                            border: "1px solid hsl(var(--border))",
                            borderRadius: "8px",
                            fontSize: "12px",
                          }}
                        />
                        <Legend
                          formatter={(value) => METRIC_LABELS[value as keyof typeof METRIC_LABELS] || value}
                          wrapperStyle={{ fontSize: "11px" }}
                        />
                        <ReferenceLine y={50} stroke="hsl(var(--border))" strokeDasharray="5 5" label={{ value: "中线", fontSize: 10, fill: "hsl(var(--muted-foreground))" }} />
                        <Line
                          type="monotone"
                          dataKey="competitionIndex"
                          stroke={METRIC_COLORS.competition}
                          strokeWidth={2}
                          dot={false}
                          activeDot={{ r: 4 }}
                          name="competition"
                        />
                        <Line
                          type="monotone"
                          dataKey="searchIndex"
                          stroke={METRIC_COLORS.search}
                          strokeWidth={1.5}
                          dot={false}
                          activeDot={{ r: 3 }}
                          name="search"
                        />
                        <Line
                          type="monotone"
                          dataKey="trafficIndex"
                          stroke={METRIC_COLORS.traffic}
                          strokeWidth={1.5}
                          dot={false}
                          activeDot={{ r: 3 }}
                          name="traffic"
                        />
                      </LineChart>
                    </ResponsiveContainer>
                  )}
                </CardContent>
              </Card>

              {/* 趋势分析 */}
              {chartPoints.length >= 2 && prevPoint && (
                <Card>
                  <CardHeader>
                    <div className="flex items-center gap-2">
                      <TrendingUp className="size-4 text-indigo-500" />
                      <CardTitle className="text-sm">趋势分析</CardTitle>
                    </div>
                  </CardHeader>
                  <CardContent>
                    <div className="grid grid-cols-3 gap-3">
                      {(
                        [
                          { key: "competitionIndex", label: "竞争指数", color: "text-red-400" },
                          { key: "searchIndex", label: "搜索曝光", color: "text-blue-400" },
                          { key: "trafficIndex", label: "流量指数", color: "text-amber-400" },
                        ] as const
                      ).map((m) => {
                        const lastPoint = chartPoints[chartPoints.length - 1]
                        const prev = prevPoint[m.key]
                        const curr = lastPoint[m.key]
                        const diff = curr - prev
                        return (
                          <div key={m.key} className="rounded-lg border bg-card p-3">
                            <div className="flex items-center gap-1.5">
                              <TrendIcon prev={prev} curr={curr} />
                              <span className="text-[11px] text-muted-foreground">{m.label}</span>
                            </div>
                            <div className="mt-1 flex items-baseline gap-1">
                              <span className={cn("text-lg font-bold tabular-nums", m.color)}>
                                {curr.toFixed(1)}
                              </span>
                              {Math.abs(diff) >= 0.3 && (
                                <span className={cn("text-[10px]", diff > 0 ? "text-emerald-400" : "text-red-400")}>
                                  {diff > 0 ? "+" : ""}{diff.toFixed(1)}
                                </span>
                              )}
                            </div>
                          </div>
                        )
                      })}
                    </div>
                  </CardContent>
                </Card>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
