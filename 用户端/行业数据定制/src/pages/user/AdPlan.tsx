import { useState, useMemo } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import {
  PieChart,
  Pie,
  Cell,
  BarChart,
  Bar,
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from "recharts"
import {
  RefreshCw,
  Loader2,
  Sparkles,
  Wallet,
  MousePointerClick,
  TrendingUp,
  Target,
  AlertTriangle,
  CheckCircle2,
  Clock,
  KeyRound,
  Megaphone,
  CalendarClock,
  History,
  GitCompare,
  ChevronDown,
  ChevronRight,
  X,
  Info,
  Gauge,
  Lightbulb,
} from "lucide-react"
import { toast } from "sonner"

import {
  fetchAdPlan,
  fetchAdPlanHistory,
  fetchAdPlanById,
  generateAdPlan,
  type AdPlan,
  type AdPlanHistoryItem,
  type ActionItem,
  type ExpectedMetrics,
} from "@/lib/ad-plan"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { cn } from "@/lib/utils"

// ── 颜色常量 ──

const PIE_COLORS = [
  "#6366f1", "#8b5cf6", "#ec4899", "#f59e0b", "#10b981",
  "#06b6d4", "#ef4444", "#84cc16", "#f97316", "#a855f7",
  "#14b8a6", "#eab308", "#3b82f6", "#f43f5e", "#22c55e",
]

const PRIORITY_COLORS: Record<string, string> = {
  高: "bg-red-500/15 text-red-500 border-red-500/30",
  中: "bg-amber-500/15 text-amber-500 border-amber-500/30",
  低: "bg-emerald-500/15 text-emerald-500 border-emerald-500/30",
}

// ── 工具函数 ──

/** 由总预算 + 百分比计算具体金额 */
function pctToAmount(totalBudget: number, pct: number | undefined | null): number {
  if (pct == null || isNaN(pct)) return 0
  return (totalBudget * pct) / 100
}

function formatMoney(n: number | undefined | null): string {
  if (n == null || isNaN(n) || n === 0) return "—"
  if (n >= 10000) {
    return `${(n / 10000).toFixed(2)} 万元`
  }
  return `${n.toLocaleString("zh-CN", { maximumFractionDigits: 2 })} 元`
}

function formatRate(rate: number | undefined | null): string {
  if (rate == null || isNaN(rate)) return "—"
  return `${rate.toFixed(2)}%`
}

function formatMultiplier(m: number | undefined | null): string {
  if (m == null || isNaN(m)) return "—"
  return `${m.toFixed(2)}x`
}

// ── 可展开区块 ──

function ExpandableSection({
  title,
  icon: Icon,
  iconColor,
  children,
  defaultOpen = true,
}: {
  title: string
  icon: typeof Wallet
  iconColor: string
  children: React.ReactNode
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  return (
    <Card>
      <button
        className="flex w-full items-center justify-between px-6 py-4 text-left"
        onClick={() => setOpen(!open)}
      >
        <div className="flex items-center gap-2">
          <Icon className={cn("size-4", iconColor)} />
          <span className="text-sm font-semibold">{title}</span>
        </div>
        {open ? (
          <ChevronDown className="text-muted-foreground size-4" />
        ) : (
          <ChevronRight className="text-muted-foreground size-4" />
        )}
      </button>
      {open && <div className="border-t px-6 py-4">{children}</div>}
    </Card>
  )
}

// ── 主组件 ──

export function AdPlan() {
  const queryClient = useQueryClient()
  const [totalBudget, setTotalBudget] = useState(10000)
  const [budgetInput, setBudgetInput] = useState("10000")
  const [isGenerating, setIsGenerating] = useState(false)
  const [showHistory, setShowHistory] = useState(false)
  const [viewingHistoryId, setViewingHistoryId] = useState<string | null>(null)
  const [compareMode, setCompareMode] = useState(false)
  const [compareIds, setCompareIds] = useState<string[]>([])

  // 今日计划（默认）
  const { data: todayData, isLoading, isError, refetch, isFetching } = useQuery({
    queryKey: ["ad-plan"],
    queryFn: fetchAdPlan,
    staleTime: 5 * 60 * 1000,
  })

  // 历史记录列表
  const { data: historyData, refetch: refetchHistory } = useQuery({
    queryKey: ["ad-plan-history"],
    queryFn: fetchAdPlanHistory,
    enabled: showHistory,
    staleTime: 30 * 1000,
  })

  // 查看指定历史计划
  const { data: historyPlanData, isLoading: isLoadingHistoryPlan } = useQuery({
    queryKey: ["ad-plan-by-id", viewingHistoryId],
    queryFn: () => fetchAdPlanById(viewingHistoryId!),
    enabled: !!viewingHistoryId,
    staleTime: 5 * 60 * 1000,
  })

  const generateMutation = useMutation({
    mutationFn: (budget: number) => generateAdPlan(budget),
    onMutate: () => {
      setIsGenerating(true)
    },
    onSuccess: (resp) => {
      queryClient.setQueryData(["ad-plan"], resp)
      queryClient.invalidateQueries({ queryKey: ["ad-plan-history"] })
      toast.success("搜索推广投放计划已生成")
    },
    onError: (err: Error) => {
      toast.error("生成失败：" + err.message)
    },
    onSettled: () => {
      setIsGenerating(false)
    },
  })

  const handleGenerate = () => {
    const budget = parseFloat(budgetInput)
    if (isNaN(budget) || budget <= 0) {
      toast.error("请输入有效的总预算金额")
      return
    }
    setTotalBudget(budget)
    generateMutation.mutate(budget)
  }

  const handleApplyBudget = () => {
    const budget = parseFloat(budgetInput)
    if (isNaN(budget) || budget <= 0) {
      toast.error("请输入有效的总预算金额")
      return
    }
    setTotalBudget(budget)
    toast.success(`已应用总预算 ${formatMoney(budget)}`)
  }

  // 决定当前展示的计划：历史查看 > 今日
  const currentData = viewingHistoryId ? historyPlanData : todayData
  const plan: AdPlan | undefined = currentData?.plan
  const hasPlan = currentData?.hasPlan ?? false

  const handleToggleCompare = (id: string) => {
    setCompareIds((prev) => {
      if (prev.includes(id)) {
        return prev.filter((x) => x !== id)
      }
      if (prev.length >= 2) {
        return [prev[1], id]
      }
      return [...prev, id]
    })
  }

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">广告直通车投放计划总结</h1>
            <p className="text-muted-foreground text-xs">
              Ad Plan · 搜索推广关键词投放策略 · 基于市场指数与京东流量数据
            </p>
          </div>
          <div className="flex items-center gap-3">
            {currentData && (
              <Badge variant="outline" className="text-xs">
                {currentData.date}
                {currentData.createdAt ? ` · ${currentData.createdAt}` : ""}
              </Badge>
            )}
            <Button
              variant={showHistory ? "default" : "outline"}
              size="sm"
              onClick={() => {
                setShowHistory(!showHistory)
                if (!showHistory) {
                  setViewingHistoryId(null)
                  refetchHistory()
                }
              }}
            >
              <History className="size-4" />
              历史记录
            </Button>
            {viewingHistoryId && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setViewingHistoryId(null)}
              >
                返回今日
              </Button>
            )}
            {!viewingHistoryId && (
              <Button
                size="sm"
                onClick={handleGenerate}
                disabled={isGenerating}
              >
                {isGenerating ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    AI 生成中…
                  </>
                ) : (
                  <>
                    <Sparkles className="size-4" />
                    {hasPlan ? "重新生成今日计划" : "生成今日计划"}
                  </>
                )}
              </Button>
            )}
          </div>
        </div>
      </header>

      <div className="space-y-6 p-6">
        {/* 统计口径说明 */}
        <div className="flex items-start gap-2 rounded-lg border border-cyan-500/30 bg-cyan-500/10 px-4 py-3">
          <Info className="mt-0.5 size-4 shrink-0 text-cyan-500" />
          <div className="text-xs leading-relaxed text-cyan-100">
            <span className="font-semibold">统计口径说明：</span>
            本页面仅生成「搜索推广」（搜索广告 CPC）的关键词投放计划，不涉及京挑客、京东直投、京东展位、购触点、京东海投等其他推广产品。
            所有预算分配以百分比形式展示，输入总预算后自动计算各关键词与时段的具体金额。
            每次生成均保存记录，可通过「历史记录」查看过往计划并对比差异。
          </div>
        </div>

        {/* 总预算输入栏 */}
        <Card>
          <CardContent className="pt-6">
            <div className="flex flex-wrap items-end gap-4">
              <div className="flex-1 min-w-[240px]">
                <label className="text-muted-foreground mb-1.5 block text-xs">
                  投放总预算（元）
                </label>
                <Input
                  type="number"
                  value={budgetInput}
                  onChange={(e) => setBudgetInput(e.target.value)}
                  placeholder="请输入总预算金额，例如 10000"
                  min={1}
                  disabled={isGenerating}
                />
              </div>
              <Button variant="outline" size="sm" onClick={handleApplyBudget}>
                <Wallet className="size-4" />
                应用预算
              </Button>
              <div className="text-xs text-muted-foreground">
                当前总预算：
                <span className="ml-1 text-base font-bold tabular-nums text-amber-500">
                  {formatMoney(totalBudget)}
                </span>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* 历史记录面板 */}
        {showHistory && (
          <HistoryPanel
            history={historyData?.history ?? []}
            isLoading={!historyData}
            total={historyData?.total ?? 0}
            viewingId={viewingHistoryId}
            onView={(id) => setViewingHistoryId(id)}
            compareMode={compareMode}
            compareIds={compareIds}
            onToggleCompare={handleToggleCompare}
            onToggleCompareMode={() => {
              setCompareMode(!compareMode)
              setCompareIds([])
            }}
          />
        )}

        {/* 对比视图 */}
        {compareMode && compareIds.length === 2 && (
          <CompareView
            ids={compareIds}
            totalBudget={totalBudget}
            onClose={() => {
              setCompareMode(false)
              setCompareIds([])
            }}
          />
        )}

        {/* 主内容 */}
        {compareMode && compareIds.length === 2 ? null : isLoading || (viewingHistoryId && isLoadingHistoryPlan) ? (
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
              <Button variant="outline" size="sm" className="mt-3" onClick={() => refetch()}>
                重试
              </Button>
            </CardContent>
          </Card>
        ) : isGenerating ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <div className="relative">
                <Loader2 className="text-primary size-12 animate-spin" />
                <Sparkles className="text-primary absolute inset-0 m-auto size-5" />
              </div>
              <p className="mt-4 text-sm font-medium">AI 正在生成搜索推广投放计划…</p>
              <p className="text-muted-foreground mt-1 text-xs">
                数据引擎 AI 正在分析市场指数与流量数据，预计 30-90 秒
              </p>
            </CardContent>
          </Card>
        ) : !hasPlan || !plan ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <Megaphone className="text-muted-foreground size-12" />
              <p className="text-muted-foreground mt-4 text-sm">
                {viewingHistoryId ? "该历史记录不存在或已删除" : "今日尚未生成广告投放计划"}
              </p>
              <p className="text-muted-foreground mt-1 text-xs">
                {viewingHistoryId
                  ? "请返回今日或选择其他历史记录"
                  : "点击「生成今日计划」，AI 将基于市场指数和京东流量数据生成搜索推广关键词投放策略"}
              </p>
              {!viewingHistoryId && (
                <Button className="mt-4" size="sm" onClick={handleGenerate} disabled={isGenerating}>
                  <Sparkles className="size-4" />
                  生成今日计划
                </Button>
              )}
            </CardContent>
          </Card>
        ) : (
          <AdPlanContent plan={plan} totalBudget={totalBudget} />
        )}
      </div>
    </div>
  )
}

// ── 历史记录面板 ──

function HistoryPanel({
  history,
  isLoading,
  total,
  viewingId,
  onView,
  compareMode,
  compareIds,
  onToggleCompare,
  onToggleCompareMode,
}: {
  history: AdPlanHistoryItem[]
  isLoading: boolean
  total: number
  viewingId: string | null
  onView: (id: string) => void
  compareMode: boolean
  compareIds: string[]
  onToggleCompare: (id: string) => void
  onToggleCompareMode: () => void
}) {
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <History className="size-4 text-indigo-500" />
            <CardTitle className="text-base">历史生成记录</CardTitle>
            <Badge variant="outline" className="text-xs">
              共 {total} 条
            </Badge>
          </div>
          <Button
            variant={compareMode ? "default" : "outline"}
            size="sm"
            onClick={onToggleCompareMode}
          >
            <GitCompare className="size-4" />
            {compareMode ? "退出对比" : "计划对比"}
          </Button>
        </div>
        <CardDescription>
          {compareMode
            ? "选择 2 条记录进行差异对比（已选 " + compareIds.length + "/2）"
            : "点击记录查看详情 · 按生成时间倒序排列"}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="text-muted-foreground size-6 animate-spin" />
          </div>
        ) : history.length === 0 ? (
          <div className="py-8 text-center text-sm text-muted-foreground">
            暂无历史记录
          </div>
        ) : (
          <div className="relative max-h-[400px] space-y-3 overflow-y-auto pr-2">
            {/* 时间轴竖线 */}
            <div className="absolute left-[7px] top-2 bottom-2 w-px bg-border" />
            {history.map((item) => {
              const isSelected = compareIds.includes(item.id)
              const isViewing = viewingId === item.id
              return (
                <div
                  key={item.id}
                  className={cn(
                    "relative flex items-start gap-3 rounded-lg border px-3 py-2.5 pl-8 transition-colors",
                    isViewing
                      ? "border-primary/40 bg-primary/5"
                      : isSelected
                        ? "border-amber-500/40 bg-amber-500/5"
                        : "hover:bg-muted/50"
                  )}
                >
                  {/* 时间轴圆点 */}
                  <div
                    className={cn(
                      "absolute left-[3px] top-3 size-3 rounded-full border-2",
                      isViewing
                        ? "border-primary bg-primary"
                        : isSelected
                          ? "border-amber-500 bg-amber-500"
                          : "border-muted-foreground bg-background"
                    )}
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-medium tabular-nums">
                        {item.createdAt}
                      </span>
                      <Badge variant="outline" className="text-[10px]">
                        {item.planDate}
                      </Badge>
                      <Badge variant="outline" className="text-[10px]">
                        {item.keywordCount} 词
                      </Badge>
                    </div>
                    <p className="mt-1 line-clamp-1 text-xs text-muted-foreground">
                      {item.summaryPreview || "（无摘要）"}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    {compareMode ? (
                      <Button
                        size="sm"
                        variant={isSelected ? "default" : "outline"}
                        className="h-7 px-2 text-xs"
                        onClick={() => onToggleCompare(item.id)}
                      >
                        {isSelected ? "已选" : "选择"}
                      </Button>
                    ) : (
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-7 px-2 text-xs"
                        onClick={() => onView(item.id)}
                      >
                        查看
                      </Button>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
}

// ── 对比视图 ──

function CompareView({
  ids,
  totalBudget,
  onClose,
}: {
  ids: string[]
  totalBudget: number
  onClose: () => void
}) {
  const { data: data1, isLoading: loading1 } = useQuery({
    queryKey: ["ad-plan-by-id", ids[0]],
    queryFn: () => fetchAdPlanById(ids[0]),
    staleTime: 5 * 60 * 1000,
  })
  const { data: data2, isLoading: loading2 } = useQuery({
    queryKey: ["ad-plan-by-id", ids[1]],
    queryFn: () => fetchAdPlanById(ids[1]),
    staleTime: 5 * 60 * 1000,
  })

  const plan1 = data1?.plan
  const plan2 = data2?.plan

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <GitCompare className="size-4 text-amber-500" />
            <CardTitle className="text-base">计划差异对比</CardTitle>
          </div>
          <Button variant="outline" size="sm" onClick={onClose}>
            <X className="size-4" />
            关闭对比
          </Button>
        </div>
        <CardDescription>
          {data1?.createdAt} vs {data2?.createdAt}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {loading1 || loading2 ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="text-muted-foreground size-6 animate-spin" />
          </div>
        ) : !plan1 || !plan2 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            无法加载对比数据
          </p>
        ) : (
          <div className="space-y-4">
            {/* 预期指标对比 */}
            <div>
              <h4 className="mb-2 text-sm font-semibold">预期核心指标对比</h4>
              <div className="overflow-x-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>指标</TableHead>
                      <TableHead className="text-right">计划 A</TableHead>
                      <TableHead className="text-right">计划 B</TableHead>
                      <TableHead className="text-right">差异</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {[
                      { label: "预期 CTR (%)", a: plan1.expectedMetrics?.expectedCTR, b: plan2.expectedMetrics?.expectedCTR },
                      { label: "预期 CVR (%)", a: plan1.expectedMetrics?.expectedCVR, b: plan2.expectedMetrics?.expectedCVR },
                      { label: "预期 ROI", a: plan1.expectedMetrics?.expectedROI, b: plan2.expectedMetrics?.expectedROI },
                      { label: "预期 CPA (元)", a: plan1.expectedMetrics?.expectedCPA, b: plan2.expectedMetrics?.expectedCPA },
                      { label: "预期 CPC (元)", a: plan1.expectedMetrics?.expectedCPC, b: plan2.expectedMetrics?.expectedCPC },
                    ].map((row) => {
                      const diff = (row.b ?? 0) - (row.a ?? 0)
                      return (
                        <TableRow key={row.label}>
                          <TableCell className="font-medium text-xs">{row.label}</TableCell>
                          <TableCell className="text-right tabular-nums text-xs">{row.a?.toFixed(2) ?? "—"}</TableCell>
                          <TableCell className="text-right tabular-nums text-xs">{row.b?.toFixed(2) ?? "—"}</TableCell>
                          <TableCell
                            className={cn(
                              "text-right tabular-nums text-xs font-medium",
                              diff > 0 ? "text-emerald-500" : diff < 0 ? "text-red-500" : ""
                            )}
                          >
                            {diff > 0 ? "+" : ""}{diff.toFixed(2)}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              </div>
            </div>

            {/* 关键词数量对比 */}
            <div>
              <h4 className="mb-2 text-sm font-semibold">关键词策略对比</h4>
              <div className="grid grid-cols-2 gap-4">
                <div className="rounded-lg border p-3">
                  <p className="text-xs text-muted-foreground">计划 A · 关键词数</p>
                  <p className="text-2xl font-bold tabular-nums text-indigo-500">
                    {plan1.keywordStrategy?.length ?? 0}
                  </p>
                  <div className="mt-2 flex flex-wrap gap-1">
                    {(plan1.keywordStrategy ?? []).slice(0, 8).map((kw, i) => (
                      <Badge key={i} variant="outline" className="text-[10px]">
                        {kw.keyword}
                      </Badge>
                    ))}
                    {(plan1.keywordStrategy?.length ?? 0) > 8 && (
                      <Badge variant="outline" className="text-[10px]">
                        +{(plan1.keywordStrategy?.length ?? 0) - 8}
                      </Badge>
                    )}
                  </div>
                </div>
                <div className="rounded-lg border p-3">
                  <p className="text-xs text-muted-foreground">计划 B · 关键词数</p>
                  <p className="text-2xl font-bold tabular-nums text-violet-500">
                    {plan2.keywordStrategy?.length ?? 0}
                  </p>
                  <div className="mt-2 flex flex-wrap gap-1">
                    {(plan2.keywordStrategy ?? []).slice(0, 8).map((kw, i) => (
                      <Badge key={i} variant="outline" className="text-[10px]">
                        {kw.keyword}
                      </Badge>
                    ))}
                    {(plan2.keywordStrategy?.length ?? 0) > 8 && (
                      <Badge variant="outline" className="text-[10px]">
                        +{(plan2.keywordStrategy?.length ?? 0) - 8}
                      </Badge>
                    )}
                  </div>
                </div>
              </div>
            </div>

            {/* 时段预算对比 */}
            <div>
              <h4 className="mb-2 text-sm font-semibold">时段预算分配对比</h4>
              <div className="overflow-x-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>时段</TableHead>
                      <TableHead className="text-right">计划 A 预算%</TableHead>
                      <TableHead className="text-right">计划 B 预算%</TableHead>
                      <TableHead className="text-right">差异</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(plan1.timeStrategy ?? []).map((t1, i) => {
                      const t2 = plan2.timeStrategy?.[i]
                      if (!t2) return null
                      const diff = (t2.budgetPct ?? 0) - (t1.budgetPct ?? 0)
                      return (
                        <TableRow key={i}>
                          <TableCell className="font-medium text-xs">{t1.hour}</TableCell>
                          <TableCell className="text-right tabular-nums text-xs">{t1.budgetPct?.toFixed(1)}%</TableCell>
                          <TableCell className="text-right tabular-nums text-xs">{t2.budgetPct?.toFixed(1)}%</TableCell>
                          <TableCell
                            className={cn(
                              "text-right tabular-nums text-xs font-medium",
                              diff > 0 ? "text-emerald-500" : diff < 0 ? "text-red-500" : ""
                            )}
                          >
                            {diff > 0 ? "+" : ""}{diff.toFixed(1)}%
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              </div>
            </div>

            {/* 摘要对比 */}
            <div className="grid grid-cols-2 gap-4">
              <div className="rounded-lg border p-3">
                <p className="mb-2 text-xs font-semibold text-indigo-500">计划 A 策略摘要</p>
                <p className="line-clamp-6 text-xs leading-relaxed text-muted-foreground">
                  {plan1.summary}
                </p>
              </div>
              <div className="rounded-lg border p-3">
                <p className="mb-2 text-xs font-semibold text-violet-500">计划 B 策略摘要</p>
                <p className="line-clamp-6 text-xs leading-relaxed text-muted-foreground">
                  {plan2.summary}
                </p>
              </div>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

// ── 计划内容展示 ──

function AdPlanContent({ plan, totalBudget }: { plan: AdPlan; totalBudget: number }) {
  // ── 归一化：兼容旧版格式（无 analysis / actionItems 为字符串 / 缺 optimizationTips）──
  const isOldFormat = !plan.analysis
  const analysis = plan.analysis ?? {
    marketEnvironment: "（此计划为旧版格式，暂无市场环境分析数据，建议重新生成获取完整分析）",
    keywordCompetition: "（暂无关键词竞争分析）",
    trafficDistribution: "（暂无流量分布分析）",
    budgetStrategy: "（暂无预算分配策略）",
    riskAssessment: "（暂无风险评估）",
  }
  const m = plan.expectedMetrics ?? ({} as ExpectedMetrics)
  const keywordStrategy = plan.keywordStrategy ?? []
  const timeStrategy = plan.timeStrategy ?? []
  const riskWarnings = plan.riskWarnings ?? []
  const optimizationTips = plan.optimizationTips ?? []
  // actionItems 旧版为 string[]，新版为 ActionItem[]；统一归一化
  const rawActions = (plan as unknown as Record<string, unknown>).actionItems
  const actionItems: ActionItem[] = Array.isArray(rawActions)
    ? rawActions.map((item, i) => {
        if (typeof item === "string") {
          return { time: `—`, action: item, priority: "中", detail: "", category: "通用", _i: i } as unknown as ActionItem
        }
        return item as ActionItem
      })
    : []

  // 关键词预算饼图数据
  const keywordPieData = useMemo(
    () =>
      keywordStrategy
        .map((kw) => ({
          name: kw.keyword,
          pct: kw.budgetPct ?? 0,
          amount: pctToAmount(totalBudget, kw.budgetPct),
        }))
        .sort((a, b) => b.pct - a.pct),
    [keywordStrategy, totalBudget]
  )

  // 时段策略折线图数据
  const timeChartData = useMemo(
    () =>
      timeStrategy.map((t) => ({
        hour: t.hour,
        bidMultiplier: t.bidMultiplier ?? 0,
        budgetPct: t.budgetPct ?? 0,
        amount: pctToAmount(totalBudget, t.budgetPct),
        reason: t.reason,
      })),
    [timeStrategy, totalBudget]
  )

  return (
    <>
      {/* 旧版格式提示 */}
      {isOldFormat && (
        <div className="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-4 py-3">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-500" />
          <div className="text-xs leading-relaxed text-amber-100">
            <span className="font-semibold">此计划为旧版格式：</span>
            部分详细分析模块（市场环境、关键词竞争、时段操作指令等）可能缺失。建议点击「重新生成今日计划」获取新版搜索推广关键词投放计划（含详细分析、时段操作指令、关键词出价策略等）。
          </div>
        </div>
      )}

      {/* 预期核心指标 */}
      <div>
        <div className="mb-3 flex items-center gap-2">
          <h3 className="text-sm font-semibold">预期核心指标</h3>
          <span className="text-muted-foreground text-xs">
            AI 预估今日搜索推广投放效果 · 基于总预算 {formatMoney(totalBudget)}
          </span>
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
          <MetricCard icon={Gauge} label="预期 CTR" value={formatRate(m.expectedCTR)} sub="点击率" color="text-indigo-500" />
          <MetricCard icon={Target} label="预期 CVR" value={formatRate(m.expectedCVR)} sub="转化率" color="text-emerald-500" />
          <MetricCard icon={TrendingUp} label="预期 ROI" value={m.expectedROI?.toFixed(2) ?? "—"} sub={`投入产出比 1:${m.expectedROI?.toFixed(2) ?? "—"}`} color="text-rose-500" />
          <MetricCard icon={Wallet} label="预期 CPC" value={`${m.expectedCPC?.toFixed(2) ?? "—"} 元`} sub="单次点击成本" color="text-amber-500" />
          <MetricCard icon={MousePointerClick} label="预期 CPA" value={`${m.expectedCPA?.toFixed(2) ?? "—"} 元`} sub="单次转化成本" color="text-cyan-500" />
        </div>
      </div>

      {/* AI 分析总结 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Sparkles className="size-4 text-violet-500" />
            <CardTitle className="text-base">AI 投放策略分析总结</CardTitle>
          </div>
          <CardDescription>
            基于当日市场指数、京东 24h 流量分布、热搜关键词 TOP50 等数据生成的搜索推广关键词投放策略（不少于 2000 字）
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-violet-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-violet-500" />
            <span>
              以下分析由数据引擎 AI 结合市场指数（综合指数/四类目指数/成交额/转化率/活跃商家）、京东流量数据（24h PV/UV/GMV 曲线/热搜关键词/流量来源/转化漏斗/设备分布）综合生成，
              涵盖市场环境判断、关键词选择逻辑、时段投放节奏、预算分配原则与预期效果评估。
            </span>
          </div>
          <div className="max-h-none whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">
            {plan.summary}
          </div>
        </CardContent>
      </Card>

      {/* 分析模块（5 个可展开区块） */}
      <div className="space-y-3">
        <h3 className="text-sm font-semibold">详细分析模块</h3>

        {/* 市场环境分析 */}
        <ExpandableSection title="市场环境分析" icon={TrendingUp} iconColor="text-indigo-500" defaultOpen>
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-indigo-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-indigo-500" />
              <span>
                本模块结合当日市场综合指数、生鲜水产/大闸蟹/礼券/礼包四类目指数、全市场总成交额、
                订单量、客单价、转化率、活跃商家数及近 7 天趋势，分析当日市场环境对搜索推广投放的影响。
              </span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[10px] text-indigo-400">综合指数</Badge>
              <Badge variant="outline" className="text-[10px] text-indigo-400">季节因子</Badge>
              <Badge variant="outline" className="text-[10px] text-indigo-400">GMV 趋势</Badge>
              <Badge variant="outline" className="text-[10px] text-indigo-400">活跃商家</Badge>
              <Badge variant="outline" className="text-[10px] text-indigo-400">领涨类目</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.marketEnvironment}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">分析要点：</span>
              市场环境分析帮助判断当日整体投放力度——旺季指数高时应加大预算抢量，淡季指数低时收缩预算保 ROI；
              关注领涨类目可指导关键词侧重方向（如礼券领涨则侧重礼券相关关键词）。
            </div>
          </div>
        </ExpandableSection>

        {/* 关键词竞争分析 */}
        <ExpandableSection title="关键词竞争分析" icon={KeyRound} iconColor="text-amber-500" defaultOpen>
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-amber-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
              <span>
                本模块结合京东热搜关键词 TOP50（含核心词、中尾词、长尾词）的热度指数与 7 日走势，
                分析各关键词的竞争激烈程度、CPC 出价空间、转化潜力，为关键词选择与出价策略提供依据。
              </span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[10px] text-amber-400">核心词竞争</Badge>
              <Badge variant="outline" className="text-[10px] text-amber-400">长尾词机会</Badge>
              <Badge variant="outline" className="text-[10px] text-amber-400">CPC 出价</Badge>
              <Badge variant="outline" className="text-[10px] text-amber-400">转化潜力</Badge>
              <Badge variant="outline" className="text-[10px] text-amber-400">7 日走势</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.keywordCompetition}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">分析要点：</span>
              核心词（如「大闸蟹礼券」「阳澄湖大闸蟹」）搜索量大但竞争激烈、CPC 高，适合主力投放但需控出价；
              长尾词（如「阳澄湖大闸蟹礼券兑换」「大闸蟹4两公蟹价格」）竞争小、CPC 低、转化率可能更高，建议占预算 20-30%。
              关注 7 日走势上升的词可提前布局。
            </div>
          </div>
        </ExpandableSection>

        {/* 流量分布分析 */}
        <ExpandableSection title="流量分布分析" icon={MousePointerClick} iconColor="text-cyan-500" defaultOpen>
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-cyan-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-cyan-500" />
              <span>
                本模块结合京东 24h 流量分布（PV/UV/GMV/转化率的时段曲线）、流量来源分布（自然搜索/付费广告/活动会场等）、
                设备分布（移动端/PC端/平板）、转化漏斗（曝光→点击→加购→下单→支付），分析各时段流量特征与投放节奏匹配策略。
              </span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[10px] text-cyan-400">24h 曲线</Badge>
              <Badge variant="outline" className="text-[10px] text-cyan-400">黄金时段</Badge>
              <Badge variant="outline" className="text-[10px] text-cyan-400">流量来源</Badge>
              <Badge variant="outline" className="text-[10px] text-cyan-400">设备分布</Badge>
              <Badge variant="outline" className="text-[10px] text-cyan-400">转化漏斗</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.trafficDistribution}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">分析要点：</span>
              京东流量呈典型电商日曲线——黄金时段 18-22 点（权重最高 0.075-0.080）、上午高峰 09-12 点、
              凌晨谷底 02-04 点（权重仅 0.006）。投放策略应与流量曲线匹配：黄金时段加价抢位、谷底时段降价维护。
              移动端占比约 68%，创意素材应优先适配移动端展示。
            </div>
          </div>
        </ExpandableSection>

        {/* 预算分配策略 */}
        <ExpandableSection title="预算分配策略" icon={Wallet} iconColor="text-emerald-500" defaultOpen>
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-emerald-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-emerald-500" />
              <span>
                本模块解释各关键词与各时段预算百分比的分配逻辑——为何核心词分配较高、长尾词如何补充、
                黄金时段预算为何集中、凌晨时段为何缩减。用户输入总预算后，平台按此百分比自动计算各部分具体金额。
              </span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[10px] text-emerald-400">关键词预算</Badge>
              <Badge variant="outline" className="text-[10px] text-emerald-400">时段预算</Badge>
              <Badge variant="outline" className="text-[10px] text-emerald-400">ROI 优先</Badge>
              <Badge variant="outline" className="text-[10px] text-emerald-400">预算节奏</Badge>
              <Badge variant="outline" className="text-[10px] text-emerald-400">总预算 {formatMoney(totalBudget)}</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.budgetStrategy}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">分析要点：</span>
              预算分配遵循「ROI 优先 + 流量匹配」原则：高转化核心词分配最多预算（单词 10-15%）、
              黄金时段 18-22 分配全天 25% 预算、凌晨 00-06 仅分配 5% 维护性投放。
              各关键词预算百分比之和接近 100%，各时段百分比之和等于 100%，确保预算不超支、不闲置。
            </div>
          </div>
        </ExpandableSection>

        {/* 风险评估与应对 */}
        <ExpandableSection title="风险评估与应对" icon={AlertTriangle} iconColor="text-rose-500" defaultOpen>
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-rose-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-rose-500" />
              <span>
                本模块识别当日投放可能面临的风险因素（旺季 CPC 上涨、预算消耗过快、创意审核延迟、竞品动态等），
                并给出应对预案。投放过程中应持续监控这些风险指标，及时调整策略。
              </span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[10px] text-rose-400">CPC 波动</Badge>
              <Badge variant="outline" className="text-[10px] text-rose-400">预算耗尽</Badge>
              <Badge variant="outline" className="text-[10px] text-rose-400">创意审核</Badge>
              <Badge variant="outline" className="text-[10px] text-rose-400">竞品动态</Badge>
              <Badge variant="outline" className="text-[10px] text-rose-400">ROI 下滑</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.riskAssessment}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">应对原则：</span>
              CPC 上涨超 30% 时启动备用关键词；预算消耗超全天 60% 且不到 18 点时降低长尾词出价；
              创意审核未过时启用备选创意；ROI 低于 2 时暂停该关键词并分析原因。每 2 小时巡检一次排名与消耗。
            </div>
          </div>
        </ExpandableSection>
      </div>

      {/* 关键词预算分配饼图 + 时段预算柱状图 */}
      <div className="grid gap-4 lg:grid-cols-2">
        {/* 关键词预算分配饼图 */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <KeyRound className="size-4 text-amber-500" />
              <CardTitle className="text-base">关键词预算分配</CardTitle>
            </div>
            <CardDescription>
              各关键词预算占比 · 总预算 {formatMoney(totalBudget)}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ResponsiveContainer width="100%" height={300}>
              <PieChart>
                <Pie
                  data={keywordPieData}
                  dataKey="pct"
                  nameKey="name"
                  cx="50%"
                  cy="50%"
                  outerRadius={90}
                  label={(entry: { name: string; pct: number }) =>
                    `${entry.name} ${entry.pct.toFixed(1)}%`
                  }
                  labelLine={false}
                >
                  {keywordPieData.map((_, i) => (
                    <Cell key={i} fill={PIE_COLORS[i % PIE_COLORS.length]} />
                  ))}
                </Pie>
                <Tooltip
                  content={({ active, payload }) => {
                    if (!active || !payload || payload.length === 0) return null
                    const item = payload[0].payload
                    return (
                      <div className="border bg-popover text-popover-foreground rounded-lg px-3 py-2 shadow-md">
                        <p className="text-sm font-medium">{item.name}</p>
                        <p className="text-muted-foreground text-xs">
                          {item.pct.toFixed(1)}% · {formatMoney(item.amount)}
                        </p>
                      </div>
                    )
                  }}
                />
              </PieChart>
            </ResponsiveContainer>
          </CardContent>
        </Card>

        {/* 时段预算分配柱状图 */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Clock className="size-4 text-cyan-500" />
              <CardTitle className="text-base">时段预算分配</CardTitle>
            </div>
            <CardDescription>
              各时段预算占比与具体金额 · 总预算 {formatMoney(totalBudget)}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ResponsiveContainer width="100%" height={300}>
              <BarChart data={timeChartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.2} />
                <XAxis dataKey="hour" tick={{ fontSize: 10, fill: "#999" }} angle={-15} textAnchor="end" height={50} />
                <YAxis yAxisId="left" tick={{ fontSize: 11, fill: "#999" }} />
                <YAxis yAxisId="right" orientation="right" tick={{ fontSize: 11, fill: "#999" }} />
                <Tooltip
                  content={({ active, payload, label }) => {
                    if (!active || !payload || payload.length === 0) return null
                    const item = payload[0].payload
                    return (
                      <div className="border bg-popover text-popover-foreground rounded-lg px-3 py-2 shadow-md">
                        <p className="text-sm font-medium">{label}</p>
                        <p className="text-xs text-amber-500">预算占比: {item.budgetPct?.toFixed(1)}%</p>
                        <p className="text-xs text-emerald-500">具体金额: {formatMoney(item.amount)}</p>
                        <p className="text-xs text-cyan-500">出价系数: {formatMultiplier(item.bidMultiplier)}</p>
                      </div>
                    )
                  }}
                />
                <Bar yAxisId="left" dataKey="budgetPct" name="预算占比(%)" fill="#f59e0b" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </CardContent>
        </Card>
      </div>

      {/* 时段出价策略折线图 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Clock className="size-4 text-cyan-500" />
            <CardTitle className="text-base">时段出价系数走势</CardTitle>
          </div>
          <CardDescription>
            出价系数与预算占比的时段分布 · 结合 24h 流量分布优化
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ResponsiveContainer width="100%" height={300}>
            <LineChart data={timeChartData}>
              <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.2} />
              <XAxis dataKey="hour" tick={{ fontSize: 10, fill: "#999" }} angle={-15} textAnchor="end" height={50} />
              <YAxis yAxisId="left" tick={{ fontSize: 11, fill: "#999" }} />
              <YAxis yAxisId="right" orientation="right" tick={{ fontSize: 11, fill: "#999" }} />
              <Tooltip
                content={({ active, payload, label }) => {
                  if (!active || !payload || payload.length === 0) return null
                  const item = payload[0].payload
                  return (
                    <div className="border bg-popover text-popover-foreground rounded-lg px-3 py-2 shadow-md">
                      <p className="text-sm font-medium">{label}</p>
                      <p className="text-xs text-cyan-500">出价系数: {formatMultiplier(item.bidMultiplier)}</p>
                      <p className="text-xs text-amber-500">预算占比: {item.budgetPct?.toFixed(1)}%</p>
                      <p className="text-muted-foreground mt-1 text-xs">{item.reason}</p>
                    </div>
                  )
                }}
              />
              <Legend wrapperStyle={{ fontSize: 12 }} />
              <Line yAxisId="left" type="monotone" dataKey="bidMultiplier" name="出价系数" stroke="#06b6d4" strokeWidth={2} dot={{ r: 4, fill: "#06b6d4" }} />
              <Line yAxisId="right" type="monotone" dataKey="budgetPct" name="预算占比(%)" stroke="#f59e0b" strokeWidth={2} dot={{ r: 4, fill: "#f59e0b" }} />
            </LineChart>
          </ResponsiveContainer>
        </CardContent>
      </Card>

      {/* 时段策略详情表 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Clock className="size-4 text-cyan-500" />
            <CardTitle className="text-base">时段投放策略详情</CardTitle>
          </div>
          <CardDescription>
            全天 7 个时段的具体操作指令 · 总预算 {formatMoney(totalBudget)}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-cyan-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-cyan-500" />
            <span>
              以下 7 个时段覆盖全天 24 小时，各时段预算百分比之和 = 100%。出价系数以基准出价为 1.0x，
              高峰时段上浮（最高 1.5x）、谷底时段下调（最低 0.5x）。每个时段附具体操作指令，按时间点执行。
            </span>
          </div>
          <div className="space-y-3">
            {timeStrategy.map((t, i) => (
              <div key={i} className="rounded-lg border bg-muted/30 p-4">
                <div className="mb-2 flex flex-wrap items-center gap-2">
                  <Badge className="bg-cyan-500/15 text-cyan-500 border-cyan-500/30">
                    {t.hour}
                  </Badge>
                  <Badge variant="outline" className="text-amber-500">
                    预算 {t.budgetPct?.toFixed(1)}% · {formatMoney(pctToAmount(totalBudget, t.budgetPct))}
                  </Badge>
                  <Badge variant="outline" className="text-cyan-500">
                    出价系数 {formatMultiplier(t.bidMultiplier)}
                  </Badge>
                </div>
                <p className="mb-2 text-xs font-medium text-foreground">
                  关键词侧重：{t.keywordFocus}
                </p>
                <p className="mb-3 text-xs leading-relaxed text-muted-foreground">
                  {t.reason}
                </p>
                <div>
                  <p className="mb-1.5 text-xs font-semibold text-foreground">操作指令：</p>
                  <div className="space-y-1">
                    {(t.operations ?? []).map((op, j) => (
                      <div key={j} className="flex items-start gap-2 text-xs">
                        <CheckCircle2 className="mt-0.5 size-3 shrink-0 text-emerald-500" />
                        <span className="leading-relaxed">{op}</span>
                      </div>
                    ))}
                  </div>
                </div>
                <div className="mt-2 border-t pt-2 text-[10px] text-muted-foreground/70">
                  <span className="font-semibold">执行提示：</span>
                  该时段预算 {formatMoney(pctToAmount(totalBudget, t.budgetPct))}，出价系数 {formatMultiplier(t.bidMultiplier)}。
                  按操作指令中的时间点逐项执行，重点关注排名变化与消耗速度。
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {/* 关键词投放策略详情 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <KeyRound className="size-4 text-amber-500" />
            <CardTitle className="text-base">关键词投放策略详情</CardTitle>
          </div>
          <CardDescription>
            结合热搜关键词 TOP50 数据推荐 · {keywordStrategy.length} 个关键词 · 总预算 {formatMoney(totalBudget)}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="space-y-3">
            {keywordStrategy.map((kw, i) => (
              <KeywordDetailCard key={i} kw={kw} index={i} totalBudget={totalBudget} />
            ))}
          </div>
        </CardContent>
      </Card>

      {/* 行动事项时间轴 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <CalendarClock className="size-4 text-indigo-500" />
            <CardTitle className="text-base">今日操作时间轴</CardTitle>
          </div>
          <CardDescription>
            按时间顺序执行的投放操作清单 · {actionItems.length} 个时间节点
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="relative space-y-3">
            <div className="absolute left-[11px] top-2 bottom-2 w-px bg-border" />
            {actionItems
              .slice()
              .sort((a, b) => a.time.localeCompare(b.time))
              .map((item, i) => (
                <div key={i} className="relative flex items-start gap-4 pl-8">
                  <div
                    className={cn(
                      "absolute left-[6px] top-1.5 size-3 rounded-full border-2",
                      PRIORITY_COLORS[item.priority]
                        ? "border-primary bg-primary"
                        : "border-muted-foreground bg-background"
                    )}
                  />
                  <div className="flex-1 rounded-lg border bg-muted/30 px-4 py-3">
                    <div className="mb-1 flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold tabular-nums text-indigo-500">
                        {item.time}
                      </span>
                      <span className="text-sm font-semibold">{item.action}</span>
                      <Badge
                        variant="outline"
                        className={cn("text-[10px]", PRIORITY_COLORS[item.priority] ?? "")}
                      >
                        {item.priority}
                      </Badge>
                      <Badge variant="outline" className="text-[10px] text-muted-foreground">
                        {item.category}
                      </Badge>
                    </div>
                    <p className="text-xs leading-relaxed text-muted-foreground">
                      {item.detail}
                    </p>
                  </div>
                </div>
              ))}
          </div>
        </CardContent>
      </Card>

      {/* 风险提示 + 优化建议 */}
      <div className="grid gap-4 lg:grid-cols-2">
        {/* 风险提示 */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <AlertTriangle className="size-4 text-rose-500" />
              <CardTitle className="text-base">风险提示</CardTitle>
            </div>
            <CardDescription>投放过程中需关注的风险因素</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="space-y-2">
              {riskWarnings.map((risk, i) => (
                <div
                  key={i}
                  className="flex items-start gap-2 rounded-md border border-amber-500/20 bg-amber-500/5 px-3 py-2"
                >
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-500" />
                  <span className="text-sm text-amber-200">{risk}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>

        {/* 优化建议 */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Lightbulb className="size-4 text-emerald-500" />
              <CardTitle className="text-base">优化建议</CardTitle>
            </div>
            <CardDescription>持续优化投放效果的策略建议</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="space-y-2">
              {optimizationTips.map((tip, i) => (
                <div
                  key={i}
                  className="flex items-start gap-2 rounded-md border border-emerald-500/20 bg-emerald-500/5 px-3 py-2"
                >
                  <Lightbulb className="mt-0.5 size-4 shrink-0 text-emerald-500" />
                  <span className="text-sm text-emerald-200">{tip}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* 预算分配进度条总览 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Wallet className="size-4 text-indigo-500" />
            <CardTitle className="text-base">关键词预算分配总览</CardTitle>
          </div>
          <CardDescription>
            总预算 {formatMoney(totalBudget)} · 各关键词占比与具体金额
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="space-y-3">
            {keywordPieData.map((item, i) => (
              <div key={i} className="space-y-1">
                <div className="flex items-center justify-between text-xs">
                  <span className="font-medium">{item.name}</span>
                  <span className="text-muted-foreground tabular-nums">
                    {formatMoney(item.amount)} · {item.pct.toFixed(1)}%
                  </span>
                </div>
                <div className="bg-muted h-2 w-full overflow-hidden rounded-full">
                  <div
                    className="h-full rounded-full transition-all duration-700"
                    style={{
                      width: `${Math.min(item.pct, 100)}%`,
                      backgroundColor: PIE_COLORS[i % PIE_COLORS.length],
                    }}
                  />
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </>
  )
}

// ── 指标卡片 ──

function MetricCard({
  icon: Icon,
  label,
  value,
  sub,
  color,
}: {
  icon: typeof Wallet
  label: string
  value: string
  sub?: string
  color: string
}) {
  return (
    <Card>
      <CardContent className="pt-6">
        <div className="flex items-center justify-between">
          <p className="text-muted-foreground text-xs">{label}</p>
          <Icon className={cn("size-4", color)} />
        </div>
        <div className={cn("mt-2 text-2xl font-bold tabular-nums", color)}>
          {value}
        </div>
        {sub && <p className="text-muted-foreground mt-1 text-xs">{sub}</p>}
      </CardContent>
    </Card>
  )
}

// ── 关键词详情卡片 ──

function KeywordDetailCard({
  kw,
  index,
  totalBudget,
}: {
  kw: AdPlan["keywordStrategy"][number]
  index: number
  totalBudget: number
}) {
  const [expanded, setExpanded] = useState(true)
  const amount = pctToAmount(totalBudget, kw.budgetPct)

  return (
    <div className="rounded-lg border bg-muted/30">
      <button
        className="flex w-full items-center justify-between px-4 py-3 text-left"
        onClick={() => setExpanded(!expanded)}
      >
        <div className="flex items-center gap-3">
          <div
            className="flex size-8 items-center justify-center rounded-lg text-xs font-bold text-white"
            style={{ backgroundColor: PIE_COLORS[index % PIE_COLORS.length] }}
          >
            {index + 1}
          </div>
          <div>
            <p className="text-sm font-semibold">{kw.keyword}</p>
            <p className="text-muted-foreground text-[10px]">
              {kw.matchType} · 优先级 {kw.priority}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-3">
          <div className="text-right">
            <p className="text-sm font-bold tabular-nums text-amber-500">
              {kw.budgetPct?.toFixed(1)}%
            </p>
            <p className="text-[10px] text-muted-foreground">{formatMoney(amount)}</p>
          </div>
          {expanded ? (
            <ChevronDown className="text-muted-foreground size-4" />
          ) : (
            <ChevronRight className="text-muted-foreground size-4" />
          )}
        </div>
      </button>
      {expanded && (
        <div className="space-y-3 border-t px-4 py-3">
          {/* 基本信息 */}
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
            <div>
              <p className="text-[10px] text-muted-foreground">预期排名</p>
              <p className="text-xs font-medium">{kw.expectedPosition || "—"}</p>
            </div>
            <div>
              <p className="text-[10px] text-muted-foreground">匹配方式</p>
              <p className="text-xs font-medium">{kw.matchType || "—"}</p>
            </div>
            <div>
              <p className="text-[10px] text-muted-foreground">优先级</p>
              <Badge variant="outline" className={cn("text-[10px]", PRIORITY_COLORS[kw.priority] ?? "")}>
                {kw.priority}
              </Badge>
            </div>
            <div>
              <p className="text-[10px] text-muted-foreground">预算</p>
              <p className="text-xs font-medium text-amber-500">
                {kw.budgetPct?.toFixed(1)}% · {formatMoney(amount)}
              </p>
            </div>
          </div>

          {/* 出价策略 */}
          <div className="rounded-md bg-muted/50 p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <p className="text-xs font-semibold text-foreground">出价策略</p>
              <span className="text-[10px] text-muted-foreground">· 基准出价与时段加价/降价系数</span>
            </div>
            <p className="text-xs leading-relaxed text-muted-foreground">{kw.bidStrategy || "—"}</p>
            <p className="mt-1.5 text-[10px] leading-relaxed text-muted-foreground/70">
              搜索推广采用 CPC 计费，出价策略决定广告排名与单次点击成本。阶梯出价可在高峰时段加价抢位、谷底时段降价控成本。
            </p>
          </div>

          {/* 匹配策略 */}
          <div className="rounded-md bg-muted/50 p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <p className="text-xs font-semibold text-foreground">匹配策略</p>
              <span className="text-[10px] text-muted-foreground">· 精确/短语/广泛匹配的组合方式</span>
            </div>
            <p className="text-xs leading-relaxed text-muted-foreground">{kw.matchStrategy || "—"}</p>
            <p className="mt-1.5 text-[10px] leading-relaxed text-muted-foreground/70">
              精确匹配流量最精准但覆盖窄，广泛匹配覆盖广但可能引入无效流量。通常以精确匹配为主、短语匹配为辅覆盖长尾。
            </p>
          </div>

          {/* 创意建议 */}
          <div className="rounded-md bg-muted/50 p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <p className="text-xs font-semibold text-foreground">创意建议</p>
              <span className="text-[10px] text-muted-foreground">· 广告标题与描述文案</span>
            </div>
            <p className="text-xs leading-relaxed text-muted-foreground">{kw.creative || "—"}</p>
            <p className="mt-1.5 text-[10px] leading-relaxed text-muted-foreground/70">
              创意标题最多 40 字，需突出核心卖点（认证、发货、保障等）。建议准备 2-3 套创意进行 A/B 测试，每周更换表现差的创意。
            </p>
          </div>

          {/* 负向关键词 */}
          {kw.negativeKeywords && (
            <div className="rounded-md bg-red-500/5 p-3">
              <div className="mb-1 flex items-center gap-1.5">
                <p className="text-xs font-semibold text-foreground">负向关键词</p>
                <span className="text-[10px] text-muted-foreground">· 屏蔽低质流量，避免无效消耗</span>
              </div>
              <div className="mb-2 flex flex-wrap gap-1">
                {kw.negativeKeywords.split(/[,，、]/).filter(Boolean).map((neg, j) => (
                  <Badge key={j} variant="outline" className="text-[10px] text-red-400 border-red-500/30">
                    {neg.trim()}
                  </Badge>
                ))}
              </div>
              <p className="text-[10px] leading-relaxed text-muted-foreground/70">
                负向关键词可屏蔽搜索意图不符的流量（如「便宜」「免费」「二手」），避免预算浪费在无转化可能的点击上。
              </p>
            </div>
          )}

          {/* 时段侧重 */}
          <div className="rounded-md bg-cyan-500/5 p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <p className="text-xs font-semibold text-foreground">时段侧重</p>
              <span className="text-[10px] text-muted-foreground">· 该关键词重点投放的时段</span>
            </div>
            <p className="text-xs leading-relaxed text-cyan-400">{kw.timeFocus || "—"}</p>
            <p className="mt-1.5 text-[10px] leading-relaxed text-muted-foreground/70">
              不同关键词的转化高峰时段不同——礼券类关键词在 09-12 和 18-22 转化高，鲜活类关键词在 09-11 和 14-17 转化高。
              按时段侧重分配出价系数可最大化 ROI。
            </p>
          </div>

          {/* 投放理由 */}
          <div className="rounded-md bg-indigo-500/5 p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <p className="text-xs font-semibold text-foreground">投放理由</p>
              <span className="text-[10px] text-muted-foreground">· 选择该关键词的依据</span>
            </div>
            <p className="text-xs leading-relaxed text-muted-foreground">{kw.reason || "—"}</p>
          </div>
        </div>
      )}
    </div>
  )
}
