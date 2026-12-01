/**
 * KeywordAnalysis —— 关键词分析页面（行业数据分组）
 *
 * 数据来源：商家后台采集的「行业热搜词榜」（/api/jd-traffic/hot-keywords，
 * 从京东流量页热搜词模块迁移而来，该模块已从京东流量页移除）。
 * 指标口径与后端 jd_traffic.go 一致：真实采集值原样展示，
 * 页面未取到的指标（含点击人数为 0）由后端做确定性模拟填充，刷新稳定。
 *
 * 页面能力：
 *   1. 热搜词榜明细（搜索/点击/点击率/成交/搜索推广参考价 + AI 机会点）
 *   2. 关键词分析：热度分层、点击承接效率、成交贡献与机会词分级
 *   3. AI 关键词分析报告（维度 industry-keyword-analysis，一键分析已纳入）
 */

import { useState, useMemo, useEffect, useCallback } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  BarChart, Bar, XAxis, YAxis, CartesianGrid, Tooltip,
  PieChart, Pie, Cell, ResponsiveContainer,
} from "recharts"
import {
  Flame, Sparkles, Loader2, RefreshCw, AlertCircle, FileText, Search, MousePointerClick, TrendingUp, Coins, Download,
} from "lucide-react"

import {
  fetchJdHotKeywords,
  fetchJdKeywordInsights,
  type JdCollectedKeyword,
} from "@/lib/jd-traffic-api"
import {
  Card, CardContent, CardDescription, CardHeader, CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table"
import { cn } from "@/lib/utils"
import { DataHint } from "@/components/DataHint"
import { renderMarkdown, type DimItem } from "@/components/AnalysisPanel"
import { executeAnalysis, fetchLatestReport, extractMarkdownFromOutput, resolveReportShopId } from "@/lib/report-api"
import { formatDateTime } from "@/lib/date-format"
import { fetchClientVersion } from "@/lib/client-api"
import { useSectionScroll } from "@/hooks/useSectionScroll"

// ── 页面章节（单页长滚动 + 左侧目录）──

const SECTIONS = [
  { key: "overview", label: "概览指标", labelEn: "Overview" },
  { key: "layers", label: "热度分层", labelEn: "Layers" },
  { key: "top", label: "搜索热度 TOP 10", labelEn: "Top Search" },
  { key: "table", label: "热搜词明细", labelEn: "Ranking" },
  { key: "report", label: "AI 分析报告", labelEn: "AI Report" },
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

interface Props {
  isDark?: boolean
  onNavigate?: (page: string) => void
}

// ── 分析维度：接入统一分析流程（ANALYSIS_PAGE_REGISTRY，一键分析可覆盖） ──
export const KEYWORD_ANALYSIS_DIMENSIONS: DimItem[] = [
  {
    code: "industry-keyword-analysis",
    label: "关键词分析",
    labelEn: "Keyword Analysis",
    icon: Flame,
    color: "rose",
    colorClass: "text-rose-400",
    bgClass: "bg-rose-500/10",
    borderClass: "border-rose-500/30",
    desc: "行业热搜词榜热度分层、点击承接效率诊断、词价值分级与投放建议",
    prompt:
      "请基于已采集的店铺数据·行业热搜词榜执行关键词分析，覆盖榜单总览、需求结构、搜索热度与点击承接效率诊断、成交转化与词价值分级、搜索推广出价与投放策略、标题与主图承接优化建议、风险与监控建议等维度，输出关键词分析报告（不少于 3000 字）。全文统一使用「搜索推广」表述，禁止出现「京东快车」「快车」等旧称。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
]

const REANALYZE_DIM = KEYWORD_ANALYSIS_DIMENSIONS[0]

const CHART_COLORS = ["#f43f5e", "#f59e0b", "#0ea5e9", "#10b981", "#a855f7", "#94a3b8"]

// 机会点标签配色（受控词表，与后端 kwInsightTags 对齐）
const KW_TAG_STYLES: Record<string, string> = {
  建议抢位: "border-emerald-500/40 bg-emerald-500/10 text-emerald-400",
  优化承接: "border-amber-500/40 bg-amber-500/10 text-amber-400",
  低价捡漏: "border-sky-500/40 bg-sky-500/10 text-sky-400",
  持续观察: "border-muted-foreground/30 bg-muted/50 text-muted-foreground",
  竞争激烈: "border-rose-500/40 bg-rose-500/10 text-rose-400",
}

const KW_TAG_COLORS: Record<string, string> = {
  建议抢位: "#10b981",
  优化承接: "#f59e0b",
  低价捡漏: "#0ea5e9",
  持续观察: "#94a3b8",
  竞争激烈: "#f43f5e",
}

// ── 指标解析（商智展示口径：区间串 / 千分位 / 万单位 / % 后缀 / ￥前缀） ──

/** 解析单个数值串（去 ￥ , % 与「万」单位） */
function kwUnit(x: string): number {
  const t = String(x || "").replace(/[￥,%\s]/g, "")
  if (!t) return 0
  const n = parseFloat(t)
  if (Number.isNaN(n)) return 0
  return /万/.test(t) ? n * 10000 : n
}

/** 解析区间串为区间中值（无区间时取单值）；不可解析返回 0 */
export function kwNum(s: string): number {
  const parts = String(s || "").split("~")
  const vals = parts.map(kwUnit).filter((v) => v > 0)
  if (vals.length === 0) return 0
  return vals.reduce((a, b) => a + b, 0) / vals.length
}

const fmtWan = (v: number) =>
  v >= 10000 ? (v / 10000).toFixed(1) + "万" : Math.round(v).toLocaleString("zh-CN")

// 热度分层（按搜索人数中值）
type KwTier = "头部词" | "腰部词" | "长尾词"
function kwTierOf(searchN: number): KwTier {
  if (searchN >= 10000) return "头部词"
  if (searchN >= 3000) return "腰部词"
  return "长尾词"
}
const TIER_ORDER: KwTier[] = ["头部词", "腰部词", "长尾词"]

interface KwRow extends JdCollectedKeyword {
  searchN: number
  clickN: number
  ctrN: number
  gmvN: number
  priceN: number
  tier: KwTier
  /** 点击承接效率 = 点击人数中值 / 搜索人数中值 */
  ctrImplied: number
}

const ChartTooltip = ({ active, payload, label }: { active?: boolean; payload?: Array<{ name: string; value: number; color: string }>; label?: string }) => {
  if (!active || !payload?.length) return null
  return (
    <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs min-w-[140px]">
      <p className="font-semibold text-foreground mb-1.5 truncate">{label}</p>
      {payload.map((e, i) => (
        <div key={i} className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-1.5"><span className="w-2 h-2 rounded-full" style={{ background: e.color }} /><span className="text-muted-foreground">{e.name}</span></div>
          <span className="font-semibold text-foreground">{fmtWan(e.value)}</span>
        </div>
      ))}
    </div>
  )
}

const KeywordAnalysis = ({ isDark = false }: Props) => {
  const [reportMarkdown, setReportMarkdown] = useState("")
  const [reportAt, setReportAt] = useState("")
  const [analyzing, setAnalyzing] = useState(false)
  const [analyzeErr, setAnalyzeErr] = useState("")
  // 店铺ID：先取本地缓存，挂载后以服务端 /api/shops 为准重新解析并写回缓存，
  // 避免上次缓存的店铺ID 串号/过期导致分析请求被拒（店铺ID 仅在采集前核对一次）
  const [shopId, setShopId] = useState(() => localStorage.getItem("datanexus-report-shopId") || "")
  // 客户端下载地址（空态引导「下载客户端采集」用）
  const [clientDownload, setClientDownload] = useState("")
  useEffect(() => {
    let alive = true
    fetchClientVersion()
      .then((v) => { if (alive) setClientDownload(v?.downloadUrl || "") })
      .catch(() => {})
    return () => { alive = false }
  }, [])
  useEffect(() => {
    let alive = true
    resolveReportShopId().then((id) => { if (alive && id) setShopId(id) }).catch(() => {})
    return () => { alive = false }
  }, [])

  const {
    data, isLoading, isError, refetch, isFetching,
  } = useQuery({
    queryKey: ["jd-hot-keywords"],
    queryFn: fetchJdHotKeywords,
    staleTime: 5 * 60 * 1000,
    retry: false,
    refetchOnWindowFocus: false,
  })

  const items = useMemo(() => data?.items ?? [], [data])

  // 机会点列：AI 批量生成（后端按采集日缓存），有采集数据时异步加载，不阻塞表格首屏
  const insightsQuery = useQuery({
    queryKey: ["jd-traffic-kw-insights", data?.date],
    queryFn: fetchJdKeywordInsights,
    enabled: items.length > 0,
    staleTime: 10 * 60 * 1000,
    retry: 1,
    refetchOnWindowFocus: false,
  })
  const insightByRank = new Map<number, { tag: string; insight: string }>()
  for (const it of insightsQuery.data?.items ?? []) insightByRank.set(it.rank, it)

  // 首次挂载恢复上次生成的关键词分析报告（后端报告缓存）
  useEffect(() => {
    if (!shopId) return
    let alive = true
    fetchLatestReport(REANALYZE_DIM.code, shopId).then((res) => {
      if (!alive || !res?.found || !res.reportMarkdown) return
      setReportMarkdown(res.reportMarkdown)
      setReportAt(res.generatedAt || "")
    })
    return () => { alive = false }
  }, [shopId])

  const handleReanalyze = useCallback(async () => {
    if (analyzing) return
    if (!shopId) { setAnalyzeErr("请先在任一分析页面选择店铺后再重新分析"); return }
    setAnalyzing(true)
    setAnalyzeErr("")
    try {
      const run = await executeAnalysis(REANALYZE_DIM.code, shopId, REANALYZE_DIM.prompt)
      const md = extractMarkdownFromOutput(run.outputJson)
      if (!md) throw new Error(run.errorMessage || "工作流未返回报告内容")
      setReportMarkdown(md)
      setReportAt(run.finishedAt || new Date().toISOString())
    } catch (e: any) {
      setAnalyzeErr(typeof e === "string" ? e : e?.message || "分析执行失败")
    } finally {
      setAnalyzing(false)
    }
  }, [analyzing, shopId])

  // ── 页面侧关键词分析（全部由采集指标派生，不含 AI 生成内容） ──
  const rows = useMemo<KwRow[]>(() => items.map((k) => {
    const searchN = kwNum(k.searchUsers)
    const clickN = kwNum(k.clickUsers)
    return {
      ...k,
      searchN,
      clickN,
      ctrN: kwNum(k.clickRate),
      gmvN: kwNum(k.gmvAmount),
      priceN: kwNum(k.fastCarPrice),
      tier: kwTierOf(searchN),
      ctrImplied: searchN > 0 ? (clickN / searchN) * 100 : 0,
    }
  }), [items])

  const overview = useMemo(() => {
    const withCtr = rows.filter((r) => r.ctrN > 0)
    return {
      total: rows.length,
      avgCtr: withCtr.length > 0 ? withCtr.reduce((s, r) => s + r.ctrN, 0) / withCtr.length : 0,
      totalGmv: rows.reduce((s, r) => s + r.gmvN, 0),
      totalSearch: rows.reduce((s, r) => s + r.searchN, 0),
    }
  }, [rows])

  // 热度分层：各层词数 + 层内平均点击率（点击承接效率对比）
  const tiers = useMemo(() => TIER_ORDER.map((tier) => {
    const list = rows.filter((r) => r.tier === tier)
    const withCtr = list.filter((r) => r.ctrN > 0)
    return {
      tier,
      count: list.length,
      avgCtr: withCtr.length > 0 ? withCtr.reduce((s, r) => s + r.ctrN, 0) / withCtr.length : 0,
      gmv: list.reduce((s, r) => s + r.gmvN, 0),
    }
  }), [rows])

  // 机会词分级（AI 机会点标签分布）
  const tagDist = useMemo(() => {
    const map = new Map<string, number>()
    for (const it of insightsQuery.data?.items ?? []) {
      map.set(it.tag, (map.get(it.tag) || 0) + 1)
    }
    return Array.from(map.entries()).map(([name, value]) => ({ name, value }))
      .sort((a, b) => b.value - a.value)
  }, [insightsQuery.data])

  const topSearch = useMemo(
    () => [...rows].sort((a, b) => b.searchN - a.searchN).slice(0, 10)
      .map((r) => ({ name: r.word, value: Math.round(r.searchN) })),
    [rows]
  )

  const gridColor = isDark ? "rgba(30,41,59,1)" : "rgba(226,232,240,1)"
  const axisColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)"

  const kwDate = data?.date || ""
  const industryLabel = [data?.industryName, data?.subIndustry].filter(Boolean).join(" · ")

  // 机会点单元格：桌面表格与窄屏卡片共用，避免两处渲染逻辑不一致
  const renderInsight = (rank: number) => {
    const ins = insightByRank.get(rank)
    if (insightsQuery.isLoading) {
      return (
        <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />分析中…
        </span>
      )
    }
    if (!ins) return <span className="text-xs text-muted-foreground/60">—</span>
    return (
      <div className="flex flex-col items-start gap-1">
        <Badge variant="outline" className={cn("shrink-0 border px-1.5 py-0 text-[11.5px] leading-4", KW_TAG_STYLES[ins.tag] ?? KW_TAG_STYLES["持续观察"])}>
          {ins.tag}
        </Badge>
        <span className="text-xs leading-5 text-foreground/80 break-words">{ins.insight}</span>
      </div>
    )
  }

  // 章节：无采集数据时只保留「概览（空态）」与「AI 报告」两章，避免目录指向空章节
  const hasRows = rows.length > 0
  const sections: ReadonlyArray<{ key: string; label: string; labelEn: string }> = hasRows
    ? SECTIONS
    : [SECTIONS[0], SECTIONS[4]]
  const reportIndex = sections.length - 1

  // 单页长滚动：滚动容器 + 章节注册 + 目录高亮
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(
    sections.length,
    { offset: 88, ready: !isLoading }
  )

  return (
    <div ref={containerRef} className={`dnx-scroll-root h-full overflow-y-auto ${isDark ? "bg-slate-950" : "bg-slate-50"}`}>
      <div className="mx-auto w-full max-w-[1440px] px-4 pt-4 pb-24 lg:px-8">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className={`text-lg font-bold ${isDark ? "text-white" : "text-slate-900"}`}>关键词分析</h2>
            <p className={`text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>
              店铺数据·行业热搜词榜
              {industryLabel ? ` · ${industryLabel}` : ""}
              {kwDate ? ` · 采集于 ${kwDate}` : ""}
            </p>
          </div>
          <div className="flex items-center gap-3">
            <button
              onClick={handleReanalyze}
              disabled={analyzing}
              title="使用 AI 重新生成关键词分析报告"
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50 bg-rose-600 text-white hover:bg-rose-500"
            >
              {analyzing ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
              {analyzing ? "AI 分析中…" : "重新分析"}
            </button>
            <button
              onClick={() => refetch()}
              disabled={isFetching}
              className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50 ${isDark ? "bg-slate-800 text-slate-300 hover:bg-slate-700" : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50"}`}
            >
              <RefreshCw size={13} className={isFetching ? "animate-spin" : ""} />刷新
            </button>
          </div>
        </div>

        {isError && (
          <div className="mb-4 flex items-center gap-2 rounded-xl border border-rose-500/30 bg-rose-500/5 px-4 py-3 text-xs text-rose-400">
            <AlertCircle size={14} />热搜词数据加载失败，请稍后重试
          </div>
        )}

        {isLoading ? (
          <div className={`rounded-2xl border p-12 text-center text-xs text-muted-foreground ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <Loader2 className="size-5 animate-spin mx-auto mb-2 text-rose-400" />
            加载行业热搜词数据中…
          </div>
        ) : (
          <>
            {/* 窄屏：吸顶横向章节条 */}
            <div className="dnx-mobile-nav lg:hidden">
              <div className="dnx-mobile-nav-track">
                {sections.map((s, i) => (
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
                    <Flame size={14} className="text-rose-400" />
                    <span className={`text-xs font-bold ${isDark ? "text-white" : "text-slate-900"}`}>关键词分析</span>
                  </div>
                  <div className={`mb-3 px-1.5 text-[10.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>
                    {kwDate ? `采集于 ${kwDate}` : "行业热搜词榜"}
                  </div>
                  <nav className="space-y-1">
                    {sections.map((s, i) => (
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
                  {rows.length === 0 ? (
          <div className={`rounded-2xl border p-12 text-center ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <Flame className="size-8 text-muted-foreground/40 mx-auto mb-2" />
            <div className="text-sm font-medium mb-1">暂无热搜词数据</div>
            <div className="max-w-md mx-auto text-xs text-muted-foreground">
              热搜关键词来自桌面客户端采集。请下载并安装客户端，登录京东并设置细分行业后一键采集，此处将展示您细分行业的真实热搜词榜单。
            </div>
            {clientDownload ? (
              <a
                href={clientDownload}
                className="mt-4 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-rose-600 text-white hover:bg-rose-500"
              >
                <Download className="size-3.5" />
                下载客户端采集
              </a>
            ) : null}
          </div>
                  ) : (
                    <>
            {/* 概览指标 */}
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
              {[
                { icon: Flame, label: "上榜关键词", value: `${overview.total} 个`, color: "text-rose-400" },
                { icon: Search, label: "搜索人数合计", value: fmtWan(overview.totalSearch), color: "text-amber-400" },
                { icon: MousePointerClick, label: "平均点击率", value: overview.avgCtr > 0 ? `${overview.avgCtr.toFixed(2)}%` : "—", color: "text-emerald-400" },
                { icon: Coins, label: "成交金额合计", value: overview.totalGmv > 0 ? `￥${fmtWan(overview.totalGmv)}` : "—", color: "text-sky-400" },
              ].map((m, i) => (
                <div key={i} className={`rounded-2xl border p-4 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                  <div className="flex items-center gap-2 mb-1">
                    <m.icon className={`size-4 ${m.color}`} />
                    <span className="text-xs text-muted-foreground">{m.label}</span>
                  </div>
                  <div className={`text-xl font-bold tabular-nums ${isDark ? "text-white" : "text-slate-900"}`}>{m.value}</div>
                </div>
              ))}
            </div>

                    </>
                  )}
                </section>

                {hasRows && (
                  <>
                    <section ref={register(1)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                      <SectionHead index={2} labelEn={SECTIONS[1].labelEn} />
            {/* 热度分层 + 机会词分级 */}
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
              <DataHint className="lg:col-span-2">
                <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                  <h3 className={`text-sm font-semibold mb-3 ${isDark ? "text-white" : "text-slate-900"}`}>热度分层与点击承接</h3>
                  <div className="space-y-3">
                    {tiers.map((t, i) => (
                      <div key={t.tier} className={`rounded-xl border p-3 ${isDark ? "bg-slate-800/50 border-slate-700" : "bg-slate-50 border-slate-200"}`}>
                        <div className="flex items-center justify-between mb-1.5">
                          <div className="flex items-center gap-2">
                            <span className="w-2.5 h-2.5 rounded-full" style={{ background: CHART_COLORS[i % CHART_COLORS.length] }} />
                            <span className="text-xs font-medium text-foreground">{t.tier}</span>
                            <span className="text-[11.5px] text-muted-foreground">
                              {t.tier === "头部词" ? "搜索人数 ≥ 1万" : t.tier === "腰部词" ? "搜索人数 3,000~1万" : "搜索人数 < 3,000"}
                            </span>
                          </div>
                          <span className="text-xs tabular-nums text-foreground">{t.count} 个词</span>
                        </div>
                        <div className="flex items-center gap-4 text-[12.5px] text-muted-foreground">
                          <span>平均点击率 <span className="tabular-nums text-emerald-400">{t.avgCtr > 0 ? `${t.avgCtr.toFixed(2)}%` : "—"}</span></span>
                          <span>成交金额 <span className="tabular-nums text-sky-400">{t.gmv > 0 ? `￥${fmtWan(t.gmv)}` : "—"}</span></span>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </DataHint>

              <DataHint className="lg:col-span-1">
                <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                  <div className="flex items-center gap-2 mb-3">
                    <Sparkles className="size-3.5 text-violet-400" />
                    <h3 className={`text-sm font-semibold ${isDark ? "text-white" : "text-slate-900"}`}>机会词分级</h3>
                  </div>
                  {insightsQuery.isLoading ? (
                    <div className="h-[200px] flex items-center justify-center text-xs text-muted-foreground">
                      <Loader2 className="size-4 animate-spin mr-2" />机会点分析中…
                    </div>
                  ) : tagDist.length === 0 ? (
                    <div className="h-[200px] flex items-center justify-center text-xs text-muted-foreground">暂无机会点数据</div>
                  ) : (
                    <>
                      <ResponsiveContainer width="100%" height={200}>
                        <PieChart>
                          <Pie data={tagDist} cx="50%" cy="50%" innerRadius={45} outerRadius={80} paddingAngle={3} dataKey="value"
                            label={({ name, percent }: any) => ((percent || 0) >= 0.08 ? `${name} ${Math.round((percent || 0) * 100)}%` : "")}
                            labelLine={false} style={{ fontSize: 11.5 }}>
                            {tagDist.map((d, i) => <Cell key={i} fill={KW_TAG_COLORS[d.name] ?? CHART_COLORS[i % CHART_COLORS.length]} />)}
                          </Pie>
                          <Tooltip content={({ active, payload }: any) => {
                            if (!active || !payload?.length) return null
                            const d = payload[0].payload
                            return <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs"><p className="font-semibold">{d.name}</p><p className="text-muted-foreground">{d.value} 个关键词</p></div>
                          }} />
                        </PieChart>
                      </ResponsiveContainer>
                      <div className="mt-3 space-y-1.5">
                        {tagDist.map((t, i) => (
                          <div key={i} className="flex items-center justify-between text-xs">
                            <div className="flex items-center gap-1.5">
                              <span className="w-2.5 h-2.5 rounded-full" style={{ background: KW_TAG_COLORS[t.name] ?? CHART_COLORS[i % CHART_COLORS.length] }} />
                              <span className="text-muted-foreground">{t.name}</span>
                            </div>
                            <span className="tabular-nums text-foreground">{t.value}</span>
                          </div>
                        ))}
                      </div>
                    </>
                  )}
                </div>
              </DataHint>
            </div>

                    </section>

                    <section ref={register(2)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                      <SectionHead index={3} labelEn={SECTIONS[2].labelEn} />
            {/* 搜索热度 TOP10 */}
            <DataHint>
              <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                <h3 className={`text-sm font-semibold mb-4 ${isDark ? "text-white" : "text-slate-900"}`}>搜索热度 TOP 10 关键词</h3>
                <ResponsiveContainer width="100%" height={320}>
                  <BarChart data={topSearch} layout="vertical" margin={{ left: 0, right: 16, top: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} horizontal={false} />
                    <XAxis type="number" tick={{ fill: axisColor, fontSize: 12.5 }} axisLine={false} tickLine={false} tickFormatter={fmtWan} />
                    <YAxis
                      type="category"
                      dataKey="name"
                      tick={{ fill: axisColor, fontSize: 12.5 }}
                      axisLine={false}
                      tickLine={false}
                      width={150}
                      tickFormatter={(value: string) => (value.length > 16 ? `${value.slice(0, 16)}…` : value)}
                    />
                    <Tooltip content={<ChartTooltip />} cursor={{ fill: isDark ? "rgba(30,41,59,0.5)" : "rgba(241,245,249,0.5)" }} />
                    <Bar dataKey="value" name="搜索人数" radius={[0, 4, 4, 0]}>
                      {topSearch.map((_, i) => <Cell key={i} fill={CHART_COLORS[i % CHART_COLORS.length]} />)}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </DataHint>

                    </section>

                    <section ref={register(3)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                      <SectionHead index={4} labelEn={SECTIONS[3].labelEn} />
            {/* 热搜词明细 */}
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Flame className="size-4 text-rose-500" />
                  <CardTitle className="text-base">
                    行业热搜关键词榜
                    {kwDate ? <span className="ml-2 text-xs font-normal text-muted-foreground">采集于 {kwDate}</span> : null}
                  </CardTitle>
                </div>
                <CardDescription>
                  店铺数据·行业热搜词榜 · 细分行业真实采集数据（页面未取到的指标为按排名补全的参考值）
                </CardDescription>
              </CardHeader>
              <CardContent>
                {/* 窄屏：卡片列表，避免 9 列表格在 390px 下横向溢出、右侧机会点被裁掉 */}
                <div className="lg:hidden max-h-[520px] overflow-y-auto divide-y divide-border/60">
                  {rows.map((kw, i) => (
                    <div key={`m-${kw.rank}-${kw.word}-${i}`} className="space-y-2 py-3 first:pt-0 last:pb-0">
                      <div className="flex items-center gap-2">
                        <Badge variant={kw.rank <= 3 ? "default" : "secondary"} className="size-6 shrink-0 justify-center p-0 text-[11.5px]">
                          {kw.rank}
                        </Badge>
                        <span className="text-xs font-semibold text-foreground break-words">{kw.word}</span>
                        <span className="ml-auto shrink-0 text-[11px] text-muted-foreground">{kw.tier}</span>
                      </div>
                      <div className="grid grid-cols-2 gap-x-3 gap-y-1 text-[11.5px]">
                        {[
                          { label: "搜索人数", value: kw.searchUsers, cls: "text-amber-400" },
                          { label: "点击人数", value: kw.clickUsers, cls: "text-foreground" },
                          { label: "点击率", value: kw.clickRate, cls: "text-emerald-400" },
                          { label: "成交金额", value: kw.gmvAmount, cls: "text-rose-400" },
                          { label: "搜索推广参考价", value: kw.fastCarPrice, cls: "text-muted-foreground" },
                        ].map((m) => (
                          <div key={m.label} className="flex items-baseline justify-between gap-2">
                            <span className="shrink-0 text-muted-foreground">{m.label}</span>
                            <span className={cn("font-mono tabular-nums", m.cls)}>{m.value || "—"}</span>
                          </div>
                        ))}
                      </div>
                      {renderInsight(kw.rank)}
                    </div>
                  ))}
                </div>

                <div className="hidden lg:block max-h-[520px] overflow-y-auto">
                  <Table className="table-fixed min-w-[960px] text-xs">
                    <colgroup>
                      <col style={{ width: "5%" }} />
                      <col style={{ width: "12%" }} />
                      <col style={{ width: "8%" }} />
                      <col style={{ width: "9.5%" }} />
                      <col style={{ width: "9.5%" }} />
                      <col style={{ width: "8%" }} />
                      <col style={{ width: "9.5%" }} />
                      <col style={{ width: "9.5%" }} />
                      <col style={{ width: "29%" }} />
                    </colgroup>
                    <TableHeader>
                      <TableRow className="sticky top-0 z-10 bg-background">
                        <TableHead className="text-center">排名</TableHead>
                        <TableHead>关键词</TableHead>
                        <TableHead className="text-center">热度分层</TableHead>
                        <TableHead className="text-right">搜索人数</TableHead>
                        <TableHead className="text-right">点击人数</TableHead>
                        <TableHead className="text-right">点击率</TableHead>
                        <TableHead className="text-right">成交金额</TableHead>
                        <TableHead className="text-right">搜索推广参考价</TableHead>
                        <TableHead>
                          <span className="inline-flex items-center gap-1">
                            <Sparkles className="size-3.5 text-violet-400" />
                            机会点
                          </span>
                        </TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {rows.map((kw, i) => (
                        <TableRow key={`${kw.rank}-${kw.word}-${i}`} className="hover:bg-muted/50">
                          <TableCell className="text-center">
                            <Badge variant={kw.rank <= 3 ? "default" : "secondary"} className="size-6 justify-center p-0 text-[11.5px]">
                              {kw.rank}
                            </Badge>
                          </TableCell>
                          <TableCell className="font-medium whitespace-normal break-words">{kw.word}</TableCell>
                          <TableCell className="text-center">
                            <span className="text-[11.5px] text-muted-foreground">{kw.tier}</span>
                          </TableCell>
                          <TableCell className="text-right tabular-nums text-amber-400">{kw.searchUsers || "—"}</TableCell>
                          <TableCell className="text-right tabular-nums">{kw.clickUsers || "—"}</TableCell>
                          <TableCell className="text-right tabular-nums text-emerald-400">{kw.clickRate || "—"}</TableCell>
                          <TableCell className="text-right tabular-nums text-rose-400">{kw.gmvAmount || "—"}</TableCell>
                          <TableCell className="text-right tabular-nums text-muted-foreground">{kw.fastCarPrice || "—"}</TableCell>
                          <TableCell className="align-top whitespace-normal">
                            {renderInsight(kw.rank)}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              </CardContent>
            </Card>
                    </section>
                  </>
                )}

                {/* AI 关键词分析报告 */}
                <section ref={register(reportIndex)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                  <SectionHead index={reportIndex + 1} labelEn={SECTIONS[4].labelEn} />
        <div className={`rounded-2xl border ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
          <div className={`p-4 sm:p-5 border-b flex items-center justify-between ${isDark ? "border-slate-800" : "border-slate-200"}`}>
            <div className="flex items-center gap-2">
              <FileText size={15} className="text-rose-400" />
              <h3 className={`text-sm font-semibold ${isDark ? "text-white" : "text-slate-900"}`}>关键词分析报告</h3>
              <span className={`text-[11.5px] px-1.5 py-0.5 rounded ${isDark ? "bg-rose-900/40 text-rose-300" : "bg-rose-50 text-rose-600"}`}>AI 生成</span>
              <span className={`inline-flex items-center gap-1 text-[11.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>
                <TrendingUp size={11} />基于行业热搜词榜
              </span>
            </div>
            {reportAt && <span className={`text-[12.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>生成于 {formatDateTime(reportAt)}</span>}
          </div>
          <div className="p-4 sm:p-6">
            {analyzeErr && <div className="mb-3 flex items-center gap-2 text-xs text-rose-400"><AlertCircle size={13} />{analyzeErr}</div>}
            {reportMarkdown ? renderMarkdown(reportMarkdown) : (
              <div className="text-center py-12">
                <Sparkles size={20} className="text-muted-foreground mx-auto mb-2" />
                <p className="text-xs text-muted-foreground">暂无关键词分析报告，点击右上角「重新分析」生成</p>
              </div>
            )}
          </div>
        </div>
                </section>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  )
}

export default KeywordAnalysis