import { useState, useMemo, useEffect, useCallback } from "react";
import {
  PieChart, Pie, Cell, BarChart, Bar,
  XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer,
} from "recharts";
import { RefreshCw, AlertCircle, ArrowLeftRight, History, Sparkles, Loader2, FileText, Route } from "lucide-react";
import { useOperationData, metricNum } from "@/hooks/useOperationData";
import { useFlowDaily } from "@/hooks/useFlowDaily";
import { useSectionScroll } from "@/hooks/useSectionScroll";
import { flowGroupItems, flowNum } from "@/lib/flowMetric";
import DateRangeSelector from "@/components/DateRangeSelector";
import type { DateRange } from "@/components/DateRangeSelector";
import EmptyDataGuide from "@/components/EmptyDataGuide";
import PageLoading from "@/components/PageLoading";
import { DataHint } from "@/components/DataHint";
import { renderMarkdown, type DimItem } from "@/components/AnalysisPanel";
import { executeAnalysis, fetchLatestReport, extractMarkdownFromOutput, resolveReportShopId } from "@/lib/report-api";
import { formatDateTime } from "@/lib/date-format";
interface Props { isDark?: boolean; onNavigate?: (page: string) => void; }

// ── 渠道分析维度：接入统一分析流程（ANALYSIS_PAGE_REGISTRY） ──
export const CHANNEL_ANALYSIS_DIMENSIONS: DimItem[] = [
  {
    code: "channel-analysis",
    label: "渠道分析",
    labelEn: "Channel Analysis",
    icon: Route,
    color: "indigo",
    colorClass: "text-indigo-400",
    bgClass: "bg-indigo-500/10",
    borderClass: "border-indigo-500/30",
    desc: "渠道流量结构、效率横评、机会诊断、成交贡献与优化行动清单",
    prompt:
      "请基于本店铺已录入的经营数据执行渠道分析，覆盖渠道流量结构与入口格局、核心渠道效率横评、高价值渠道机会诊断、渠道成交贡献结构、广告渠道投放效率、渠道协同与流量承接、渠道优化行动清单等维度，输出渠道分析报告（不少于 3000 字）。所有绝对量指标（引入商详浏览量、引入商详访客数、引入成交单量、引入成交商品件数、引入成交SKU件数、引入成交金额）一律以指数呈现：同一指标内数值最高的渠道=100，其余按比例折算取整（最低 1），严禁在正文、表格与图表中输出任何绝对数值；比率类指标（访客-成交转化率、浏览-成交转化率、UV 价值、客单价）保留原值百分比；占比与环比可正常输出。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const REANALYZE_DIM = CHANNEL_ANALYSIS_DIMENSIONS[0];

const CHART_COLORS = ["#6366f1", "#10b981", "#f59e0b", "#ef4444", "#a855f7", "#94a3b8", "#3b82f6", "#ec4899"];

// ── 单页长滚动章节（左侧目录 / 窄屏章节条共用同一份顺序）──
const CHANNEL_SECTIONS = [
  { key: "mix", label: "渠道结构", labelEn: "Channel Mix" },
  { key: "ads", label: "广告渠道", labelEn: "Ad Channels" },
  { key: "report", label: "AI 分析报告", labelEn: "AI Report" },
] as const;

const ChartTooltip = ({ active, payload, label }: { active?: boolean; payload?: Array<{ name: string; value: number; color: string }>; label?: string }) => {
  if (!active || !payload?.length) return null;
  return (
    <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs min-w-[140px]">
      <p className="font-semibold text-foreground mb-1.5 truncate">{label}</p>
      {payload.map((e, i) => (
        <div key={i} className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-1.5"><span className="w-2 h-2 rounded-full" style={{ background: e.color }} /><span className="text-muted-foreground">{e.name}</span></div>
          <span className="font-semibold text-foreground">{e.value.toLocaleString()}</span>
        </div>
      ))}
    </div>
  );
};

// ── 商智「流量来源」页（view-flow，sourceType=flow-source）采集的渠道结构 ──
// 该页是渠道构成的唯一权威来源：item.name 形如「渠道-指标」，
// 如 站内场域-引入商详访客数 / 搜索-引入成交金额 / 推荐-UV价值。
const SRC_PAGE_RE = /流量来源|flow-source|view-flow/i;
/** 一级小计渠道：站内场域 = 其子渠道之和，与子渠道同时计入会重复计数 */
const SRC_AGG_CHANNELS = ["站内场域", "站外渠道"];
const SRC_METRICS = ["引入商详浏览量", "引入商详访客数", "引入成交客户数", "引入成交金额", "访客-成交转化率", "UV价值"];

// ── 剔除渠道（2026-09-20 用户约定）──
// 「全域联动流量」是商智「流量来源」页的站内联动口径，与站内场域子渠道重复计数，
// 本页所有图/表与分析口径一律不展示、不计入（其下级渠道随父渠道一并剔除）。
const EXCLUDED_CHANNELS = ["全域联动流量"];
const isExcludedChannel = (name?: string | null, parent?: string | null) =>
  EXCLUDED_CHANNELS.includes(String(name || "").trim()) || EXCLUDED_CHANNELS.includes(String(parent || "").trim());
/** 「父渠道/本渠道」层级表达：任一段命中剔除渠道即视为剔除（兼容「渠道-指标」条目） */
const isExcludedChannelPath = (path?: string | null) =>
  String(path || "").split("/").some(seg => {
    const s = seg.trim();
    const dash = s.indexOf("-");
    return EXCLUDED_CHANNELS.includes(dash > 0 ? s.slice(0, dash).trim() : s);
  });

// ── 指数口径（2026-09-20 用户约定）──
// 绝对量指标（浏览量/访客数/成交单量/件数/成交金额）一律以指数呈现：同一指标内数值最高的
// 渠道 = 100，其余按比例折算取整（最低 1）；页面不再展示任何绝对数值。
// 比率类（转化率、UV价值、客单价）保留原始百分比，占比与环比为相对值可正常展示。
const IDX_100 = 100;
const toIdx = (v: number | null | undefined, base: number) => {
  if (v === null || v === undefined || !Number.isFinite(v) || v <= 0 || base <= 0) return null;
  return Math.max(1, Math.round((v / base) * IDX_100));
};

// ── 「流量来源」页接口旁路捕获的权威渠道结构（采集服务 compactFlowSourceCaptures 产出）──
// 挂在 rawJson.pages[].structured.flowSource：含子级渠道层级（level/parent）与全部 10 项
// 指标（metrics）、环比（compare = 环比增长率小数）、对比期值（compareValue）。
interface FlowSrcChannel {
  code: string;
  name: string;
  level: number;
  parent: string;
  metrics: Record<string, number | null>;
  compare: Record<string, number | null>;
  compareValue?: Record<string, number | null>;
}
interface FlowSrcData {
  date: string;
  channels: FlowSrcChannel[];
}

interface ChannelRow {
  name: string;
  /** 图表权重：浏览量优先，缺失时退化为访客数（内部计算用，页面不展示绝对值） */
  value: number;
  /** 引入商详浏览量（旧口径数据无此列） */
  pv: number;
  /** 引入商详访客数 */
  visitors: number;
  sales: number;
  /** 占比 %：本页按浏览量重算，无浏览量时按访客数重算 */
  pct: number;
  /** 浏览（访客）指数：同指标最高渠道=100 */
  valueIdx: number;
}

/** 解析「渠道-指标」条目为 渠道 → { 指标: 数值 } */
function parseFlowSourceChannels(items: { name?: string; value?: unknown }[]) {
  const map = new Map<string, Record<string, number>>();
  items.forEach(it => {
    const name = String(it.name || "").trim();
    if (!name || name.includes("环比")) return;
    const sep = name.indexOf("-");
    if (sep <= 0) return;
    const ch = name.slice(0, sep).trim();
    const metric = name.slice(sep + 1).trim();
    if (!ch || !SRC_METRICS.includes(metric)) return;
    // 剔除渠道（含「父渠道/本渠道」层级表达中的任一段）
    if (isExcludedChannelPath(ch)) return;
    const m = map.get(ch) || {};
    m[metric] = flowNum(it.value);
    map.set(ch, m);
  });
  return map;
}

const ChannelAnalysis = ({ isDark = false, onNavigate }: Props) => {
  const [dateRange, setDateRange] = useState<DateRange | null>(null);
  const [reportMarkdown, setReportMarkdown] = useState("");
  const [reportAt, setReportAt] = useState("");
  const [analyzing, setAnalyzing] = useState(false);
  const [analyzeErr, setAnalyzeErr] = useState("");
  // 店铺ID：先取本地缓存，挂载后以服务端 /api/shops 为准重新解析并写回缓存，
  // 避免上次缓存的店铺ID 串号/过期导致分析请求被拒（店铺ID 仅在采集前核对一次）
  const [shopId, setShopId] = useState(() => localStorage.getItem("datanexus-report-shopId") || "");
  useEffect(() => {
    let alive = true;
    resolveReportShopId().then((id) => { if (alive && id) setShopId(id); }).catch(() => {});
    return () => { alive = false; };
  }, []);
  const {
    trafficChannelSummary, trafficChannelDaily, adChannelRows,
    loading, reload,
  } = useOperationData(dateRange);

  // 采集流程组汇总报告（flow_daily）作为每日数据源，优先于 facts
  const flow = useFlowDaily(dateRange);
  const fd = flow.latest;
  const hasFlow = flow.found && !!fd;

  // 页面数据日期：渠道结构优先取 flow_daily 采集日（同页采集的权威来源），
  // 无 flow_daily 时回退经营数据 facts 中最新 factDate，用于标明「这是哪一天的数据」。
  const dataDate = useMemo(() => {
    if (fd?.date) return fd.date;
    const dates = trafficChannelSummary.map(r => r.factDate || "").filter(Boolean).sort();
    return dates.length > 0 ? dates[dates.length - 1] : "";
  }, [fd, trafficChannelSummary]);

  // 章节清单：广告渠道无记录时不占章节（目录与章节流共用同一份顺序）
  const sections = useMemo(
    () => CHANNEL_SECTIONS.filter(s => adChannelRows.length > 0 || s.key !== "ads"),
    [adChannelRows.length],
  );

  // 单页长滚动：整页唯一的滚动容器 + 章节高亮/跳转
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(sections.length, {
    offset: 88,
    ready: !loading && !flow.loading,
  });

  const gridColor = isDark ? "rgba(30,41,59,1)" : "rgba(226,232,240,1)";
  const axisColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)";

  // 首次挂载恢复上次生成的渠道分析报告（后端报告缓存）
  useEffect(() => {
    if (!shopId) return;
    let alive = true;
    fetchLatestReport(REANALYZE_DIM.code, shopId).then(res => {
      if (!alive || !res?.found || !res.reportMarkdown) return;
      setReportMarkdown(res.reportMarkdown);
      setReportAt(res.generatedAt || "");
    });
    return () => { alive = false; };
  }, [shopId]);

  const handleReanalyze = useCallback(async () => {
    if (analyzing) return;
    if (!shopId) { setAnalyzeErr("请先在任一分析页面选择店铺后再重新分析"); return; }
    setAnalyzing(true);
    setAnalyzeErr("");
    try {
      const run = await executeAnalysis(REANALYZE_DIM.code, shopId, REANALYZE_DIM.prompt);
      const md = extractMarkdownFromOutput(run.outputJson);
      if (!md) throw new Error(run.errorMessage || "工作流未返回报告内容");
      setReportMarkdown(md);
      setReportAt(run.finishedAt || new Date().toISOString());
    } catch (e: any) {
      setAnalyzeErr(typeof e === "string" ? e : e?.message || "分析执行失败");
    } finally {
      setAnalyzing(false);
    }
  }, [analyzing, shopId]);

  // 商智「流量来源」页接口旁路捕获的权威渠道结构（含子级渠道 / 全部指标 / 环比 / 分时趋势）
  const flowSource = useMemo<FlowSrcData | null>(() => {
    if (!fd) return null;
    for (const p of fd.rawJson?.pages || []) {
      const text = [p.pageType, p.sourceType, p.pageUrl].join(" ");
      if (!SRC_PAGE_RE.test(text)) continue;
      const fs = (p.structured as any)?.flowSource as FlowSrcData | undefined;
      if (fs && Array.isArray(fs.channels) && fs.channels.length > 0) return fs;
    }
    return null;
  }, [fd]);

  // 商智「流量来源」页（view-flow）采集的渠道结构：接口捕获优先，其次页内 DOM 归类，回退 summary 的「流量来源结构」组
  const flowSrcChannels = useMemo(() => {
    const merge = (target: Map<string, Record<string, number>>, src: Map<string, Record<string, number>>) => {
      src.forEach((m, ch) => target.set(ch, { ...(target.get(ch) || {}), ...m }));
    };
    const out = new Map<string, Record<string, number>>();
    // 0) 权威口径：接口捕获结构（DOM 归类只产出拍平的「渠道-指标」条目，缺层级与多项指标）
    if (flowSource) {
      flowSource.channels.forEach(c => {
        if (isExcludedChannel(c.name, c.parent)) return;
        const m: Record<string, number> = {};
        Object.entries(c.metrics || {}).forEach(([k, v]) => { if (typeof v === "number" && Number.isFinite(v)) m[k] = v; });
        if (Object.keys(m).length > 0) out.set(c.name, m);
      });
      if (out.size > 0) return out;
    }
    if (!fd) return out;
    (fd.rawJson?.pages || []).forEach(p => {
      const text = [p.pageType, p.sourceType, p.pageUrl].join(" ");
      if (!SRC_PAGE_RE.test(text)) return;
      (p.structured?.dataGroups || []).forEach(g => merge(out, parseFlowSourceChannels(g.items || [])));
    });
    if (out.size === 0) {
      (fd.summaryJson?.structured?.dataGroups || []).forEach(g => {
        if (!/流量来源结构|流量结构分析/.test(g.group || "")) return;
        merge(out, parseFlowSourceChannels(g.items || []));
      });
    }
    return out;
  }, [fd, flowSource]);

  // 渠道明细（接口口径）：按父/子层级排序，子渠道缩进；占比按叶子渠道浏览量重算
  const flowSrcRows = useMemo(() => {
    const chs = (flowSource?.channels || []).filter(c => !isExcludedChannel(c.name, c.parent));
    if (chs.length === 0) return [] as (FlowSrcChannel & { isParent: boolean; share: number | null })[];
    const hasChild = new Set<string>();
    chs.forEach(c => { if (c.parent) hasChild.add(c.parent); });
    const ordered: FlowSrcChannel[] = [];
    const seen = new Set<string>();
    chs.forEach(c => {
      if (c.parent && chs.some(x => x.name === c.parent)) return; // 子渠道随父渠道输出
      if (seen.has(c.name)) return;
      seen.add(c.name);
      ordered.push(c);
      chs.filter(x => x.parent === c.name).forEach(k => { if (!seen.has(k.name)) { seen.add(k.name); ordered.push(k); } });
    });
    chs.forEach(c => { if (!seen.has(c.name)) { seen.add(c.name); ordered.push(c); } });
    const leafPv = ordered.filter(c => !hasChild.has(c.name))
      .reduce((s, c) => s + (c.metrics?.["引入商详浏览量"] || 0), 0);
    return ordered.map(c => {
      const isParent = hasChild.has(c.name);
      const pv = c.metrics?.["引入商详浏览量"] || 0;
      return { ...c, isParent, share: !isParent && leafPv > 0 && pv > 0 ? (pv / leafPv) * 100 : null };
    });
  }, [flowSource]);

  // 是否采用「流量来源」页口径（有浏览量绝对值 → 占比按浏览量重算，图表主口径为浏览量）
  const pvWeighted = flowSrcChannels.size > 0;

  // 兜底口径：其他页/历史采集的「渠道｜指标名」格式（如 搜索｜引入商详访客数）
  const parseChannelItem = (raw: string, value: unknown) => {
    const parts = String(raw || "").split("｜");
    const chName = (parts[0] || "").trim() || "未知";
    let visitors = 0;
    let sales = 0;
    let pct = 0;
    const kv: Record<string, string> = {};
    let hasKv = false;
    parts.slice(1).forEach(p => {
      const idx = p.indexOf(":");
      if (idx > 0) { kv[p.slice(0, idx).trim()] = p.slice(idx + 1).trim(); hasKv = true; }
    });
    if (hasKv) {
      // 旧格式：指标 KV 都在 name 里
      visitors = flowNum(kv["引入商详访客数"]);
      sales = flowNum(kv["引入成交金额"]);
      pct = flowNum(kv["占比"]);
    } else if (parts.length >= 2) {
      // 新格式：name 第二段为指标名，数值取 item.value；环比/占比类为衍生指标
      const metric = (parts[1] || "").trim();
      const v = flowNum(value);
      if (metric.includes("引入商详访客数") && !/环比|占比/.test(metric)) visitors = v;
      else if (metric.includes("引入成交金额") && !/环比|占比/.test(metric)) sales = v;
      else if (/^占比$/.test(metric)) pct = v;
    }
    return { chName, visitors, sales, pct };
  };

  const channelPie = useMemo<ChannelRow[]>(() => {
    // 1) 权威口径：商智「流量来源」页采集的渠道结构（无官方占比列 → 按浏览量重算）
    if (flowSrcChannels.size > 0) {
      const all: ChannelRow[] = Array.from(flowSrcChannels.entries())
        .filter(([name]) => !isExcludedChannelPath(name))
        .map(([name, m]) => {
          const pv = m["引入商详浏览量"] || 0;
          const visitors = m["引入商详访客数"] || 0;
          return { name, value: pv > 0 ? pv : visitors, pv, visitors, sales: m["引入成交金额"] || 0, pct: 0, valueIdx: 0 };
        });
      // 有子渠道的一级渠道是小计（如「站内场域」= 其子渠道之和），与子渠道同时计入会重复计数；
      // 接口口径按实际父子关系判定，「站外渠道」等无子渠道的小计仍保留（避免丢掉站外流量）
      const parentNames = new Set(flowSrcRows.filter(r => r.isParent).map(r => r.name));
      const leaves = parentNames.size > 0
        ? all.filter(r => !parentNames.has(r.name))
        : all.filter(r => !SRC_AGG_CHANNELS.includes(r.name));
      const rows = (leaves.length > 0 ? leaves : all).filter(r => r.value > 0 || r.sales > 0);
      if (rows.length > 0) {
        const total = rows.reduce((s, r) => s + r.value, 0);
        const maxV = Math.max(0, ...rows.map(r => r.value));
        return rows.map(r => ({
          ...r,
          pct: total > 0 ? (r.value / total) * 100 : 0,
          // 绝对量一律转指数：浏览（访客）指数最高渠道 = 100
          valueIdx: toIdx(r.value, maxV) ?? 0,
        })).sort((a, b) => b.value - a.value || b.visitors - a.visitors);
      }
    }
    // 2) 兜底：其他页/历史采集的「渠道｜指标名」格式 → facts 渠道汇总
    let rows: ChannelRow[] = [];
    if (hasFlow) {
      const map = new Map<string, { visitors: number; sales: number; pct: number }>();
      flowGroupItems(fd, "渠道").forEach(it => {
        const { chName, visitors, sales, pct } = parseChannelItem(String(it.name || ""), it.value);
        if (isExcludedChannelPath(chName)) return;
        if (visitors <= 0 && sales <= 0 && pct <= 0) return;
        const prev = map.get(chName) || { visitors: 0, sales: 0, pct: 0 };
        map.set(chName, {
          visitors: prev.visitors + visitors,
          sales: prev.sales + sales,
          pct: Math.max(prev.pct, pct),
        });
      });
      rows = Array.from(map.entries()).map(([name, v]) => ({
        name, value: v.visitors, pv: 0, visitors: v.visitors, sales: v.sales, pct: v.pct, valueIdx: 0,
      }));
    }
    if (rows.length === 0) {
      const agg = new Map<string, number>();
      if (trafficChannelSummary.length > 0) {
        trafficChannelSummary.forEach(r => {
          const ch = r.channel || "未知";
          agg.set(ch, (agg.get(ch) || 0) + metricNum(r, "引入商详访客数"));
        });
      } else {
        trafficChannelDaily.forEach(r => {
          const ch = r.channelL1 || "未知";
          agg.set(ch, (agg.get(ch) || 0) + metricNum(r, "引入商详访客数"));
        });
      }
      agg.forEach((v, name) => { if (v > 0 && !isExcludedChannelPath(name)) rows.push({ name, value: v, pv: 0, visitors: v, sales: 0, pct: 0, valueIdx: 0 }); });
    }
    const maxV = Math.max(0, ...rows.map(r => r.value));
    return rows.map(r => ({
      ...r,
      valueIdx: toIdx(r.value, maxV) ?? 0,
    })).sort((a, b) => (b.pct || 0) - (a.pct || 0) || b.value - a.value);
  }, [flowSrcChannels, flowSrcRows, hasFlow, fd, trafficChannelSummary, trafficChannelDaily]);

  // 横向条形图：仅展示有绝对值（浏览量/访客数）的渠道
  const barData = channelPie.filter(r => r.value > 0).slice(0, 10);

  // 图表权重合计（流量来源页口径下即浏览量合计，占比分母）
  const totalWeight = channelPie.reduce((s, r) => s + r.value, 0);

  // 饼图数据：占比取渠道自身占比（流量来源页按浏览量重算；旧口径数据自带官方占比）；
  // 渠道无占比时按捕获子集重算。子集占比合计不足 100% 时
  // 补一片灰色「其他渠道」，保证扇区角度与商智报告一致。
  const pieItems = useMemo(() => channelPie.map(r => ({
    ...r,
    piePct: r.pct > 0 ? r.pct : (totalWeight > 0 ? (r.value / totalWeight) * 100 : 0),
  })), [channelPie, totalWeight]);
  const piePctSum = pieItems.reduce((s, r) => s + r.piePct, 0);
  const pieData = useMemo(() => (
    piePctSum > 0 && piePctSum < 99
      ? [...pieItems, { name: "未采集渠道", value: 0, sales: 0, pct: 0, piePct: 100 - piePctSum, blank: true }]
      : pieItems
  ), [pieItems, piePctSum]);

  const fmtPct = (v: number) => (v > 0 ? (Number.isInteger(v) ? `${v}%` : `${v.toFixed(2).replace(/0+$/, "").replace(/\.$/, "")}%`) : "—");

  if ((loading || flow.loading) && !flow.found && trafficChannelDaily.length === 0 && trafficChannelSummary.length === 0) {
    return <PageLoading text="加载渠道数据中..." iconColorClass="text-indigo-400" iconBgClass="bg-indigo-500/10" progressWidth={45} />;
  }

  if (!loading && !flow.loading && !flow.found && trafficChannelDaily.length === 0 && trafficChannelSummary.length === 0) {
    return <EmptyDataGuide isDark={isDark} title="暂无渠道数据" description="数据由系统自动采集。请下载并安装桌面客户端，登录京东后一键采集，采集结果自动同步到平台后展示。" onReload={reload} />;
  }

  return (
    <div ref={containerRef} className={`dnx-scroll-root h-full overflow-y-auto ${isDark ? "bg-slate-950" : "bg-slate-50"}`}>
      <div className="mx-auto w-full max-w-[1600px] px-4 sm:px-6 pb-24 pt-4">
        {flow.fallbackDate && <div className={`flex items-center gap-2 px-4 py-3 rounded-xl text-sm ${isDark ? "bg-sky-900/30 text-sky-400 border border-sky-800" : "bg-sky-50 text-sky-700 border border-sky-200"}`}><History size={16} />当前时间范围内暂无采集记录，展示最近一次采集（{flow.fallbackDate}）的数据</div>}
        <div className="mb-4 mt-2 flex items-center justify-between gap-3">
          <div>
            <h2 className={`text-lg font-bold ${isDark ? "text-white" : "text-slate-900"}`}>渠道分析</h2>
            <p className={`text-xs mt-0.5 ${isDark ? "text-slate-400" : "text-slate-500"}`}>
              {dataDate ? `数据日期：${dataDate}` : "暂无数据"}
            </p>
          </div>
          <div className="flex items-center gap-3">
            <DateRangeSelector isDark={isDark} onChange={setDateRange} />
            <button onClick={() => { reload(); flow.reload(); }} disabled={loading || flow.loading} className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50 ${isDark ? "bg-slate-800 text-slate-300 hover:bg-slate-700" : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50"}`}><RefreshCw size={13} className={(loading || flow.loading) ? "animate-spin" : ""} />刷新</button>
          </div>
        </div>

        {/* 窄屏：吸顶横向章节条 */}
        <div className="dnx-mobile-nav lg:hidden">
          <div className="dnx-mobile-nav-track">
            {sections.map((s, i) => (
              <button key={s.key} onClick={() => scrollTo(i)} className={`dnx-mobile-nav-chip ${activeIndex === i ? "is-active" : ""}`}>
                <span className="dnx-nav-dot" />
                {s.label}
              </button>
            ))}
          </div>
        </div>

        <div className="lg:flex lg:gap-8">
          {/* 桌面：左侧目录吸顶 */}
          <aside className="hidden lg:block w-52 flex-shrink-0">
            <div className="dnx-section-nav pt-4">
              <div className="mb-3 flex items-center gap-2 px-1.5">
                <Route size={14} className="text-indigo-400" />
                <span className="text-xs font-bold text-foreground">渠道分析</span>
              </div>
              <div className="mb-3 px-1.5 text-[10.5px] text-muted-foreground">
                {dataDate ? `数据日期 ${dataDate}` : "暂无数据"}
              </div>
              <nav className="space-y-1">
                {sections.map((s, i) => (
                  <button key={s.key} onClick={() => scrollTo(i)} className={`dnx-nav-item ${activeIndex === i ? "is-active" : ""}`}>
                    <span className="dnx-nav-dot" />
                    <span className="dnx-nav-index">{String(i + 1).padStart(2, "0")}</span>
                    <span className="dnx-nav-label">{s.label}</span>
                  </button>
                ))}
              </nav>
            </div>
          </aside>

          {/* 章节流：单页连续长滚动 */}
          <div className="min-w-0 flex-1">
            {sections.map((s, i) => (
              <section key={s.key} ref={register(i)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <div className="mb-3 flex items-center gap-2 text-[10.5px] tracking-wider text-muted-foreground">
                  <span className="font-mono">{String(i + 1).padStart(2, "0")}</span>
                  <span className="font-semibold text-foreground/80">{s.label}</span>
                  <span className="h-px flex-1 bg-border" />
                  <span className="uppercase">{s.labelEn}</span>
                </div>

                {s.key === "mix" && (
                  <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                    {/* Large Pie */}
                    <DataHint className="lg:col-span-1">
                    <div className={`lg:col-span-1 rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                      <h3 className={`text-sm font-semibold mb-3 ${isDark ? "text-white" : "text-slate-900"}`}>{pvWeighted ? "浏览渠道占比" : "访客渠道占比"}</h3>
                      {pieItems.length > 0 ? (
                        <div className="flex flex-col items-center">
                          <ResponsiveContainer width="100%" height={220}>
                            <PieChart>
                              <Pie data={pieData} cx="50%" cy="50%" innerRadius={50} outerRadius={90} paddingAngle={3} dataKey="piePct"
                                label={({ name, percent }: any) => {
                                  const pct = percent || 0;
                                  return pct >= 0.06 ? `${name} ${Math.round(pct * 100)}%` : "";
                                }} labelLine={false} style={{ fontSize: 11.5 }}>
                                {pieData.map((d: any, i: number) => <Cell key={i} fill={(d as any).blank ? "#94a3b8" : CHART_COLORS[i % CHART_COLORS.length]} />)}
                              </Pie>
                              <Tooltip content={({ active, payload }: any) => {
                                if (!active || !payload?.length) return null;
                                const d = payload[0].payload;
                                return <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs"><p className="font-semibold">{d.name}</p><p className="text-muted-foreground">{pvWeighted ? "浏览" : "访客"}占比 {fmtPct(d.piePct)}{d.valueIdx > 0 ? ` · ${pvWeighted ? "浏览" : "访客"}指数 ${d.valueIdx}` : ""}</p></div>;
                              }} />
                            </PieChart>
                          </ResponsiveContainer>
                          <div className="w-full mt-3 space-y-1.5">
                            {pieItems.map((c, i) => {
                              const pct = c.pct > 0 ? c.pct : (totalWeight > 0 ? Math.round((c.value / totalWeight) * 100) : 0);
                              return (
                                <div key={i} className="flex items-center justify-between text-xs">
                                  <div className="flex items-center gap-1.5"><span className="w-2.5 h-2.5 rounded-full" style={{ background: CHART_COLORS[i % CHART_COLORS.length] }} /><span className="text-muted-foreground">{c.name}</span></div>
                                  <div className="flex items-center gap-2"><span className={`text-[11.5px] px-1.5 py-0.5 rounded ${isDark ? "bg-slate-800 text-slate-400" : "bg-slate-100 text-slate-500"}`} title={pvWeighted ? "渠道浏览量占比（按采集渠道重算）" : "商智官方渠道占比（分母含全部渠道）"}>{fmtPct(pct)}</span>{c.valueIdx > 0 && <span className="text-[11.5px] text-muted-foreground" title={`${pvWeighted ? "引入商详浏览量" : "引入商详访客数"}指数（最高渠道=100）`}>{pvWeighted ? "浏览" : "访客"}指数 {c.valueIdx}</span>}</div>
                                </div>
                              );
                            })}
                          </div>
                        </div>
                      ) : <div className="h-[220px] flex items-center justify-center text-xs text-muted-foreground">暂无渠道数据</div>}
                    </div>
                    </DataHint>

                    {/* Horizontal Bar */}
                    <DataHint className="lg:col-span-2">
                    <div className={`lg:col-span-2 rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                      <h3 className={`text-sm font-semibold mb-4 ${isDark ? "text-white" : "text-slate-900"}`}>{pvWeighted ? "各渠道浏览量指数对比" : "各渠道访客量指数对比"}</h3>
                      {barData.length > 0 ? (
                        <ResponsiveContainer width="100%" height={320}>
                          <BarChart data={barData} layout="vertical" margin={{ left: 0, right: 16, top: 0, bottom: 0 }}>
                            <CartesianGrid strokeDasharray="3 3" stroke={gridColor} horizontal={false} />
                            <XAxis type="number" domain={[0, IDX_100]} tick={{ fill: axisColor, fontSize: 12.5 }} axisLine={false} tickLine={false} />
                            <YAxis type="category" dataKey="name" tick={{ fill: axisColor, fontSize: 12.5 }} axisLine={false} tickLine={false} width={130} />
                            <Tooltip content={<ChartTooltip />} cursor={{ fill: isDark ? "rgba(30,41,59,0.5)" : "rgba(241,245,249,0.5)" }} />
                            <Bar dataKey="valueIdx" name={pvWeighted ? "浏览量指数" : "访客量指数"} radius={[0, 4, 4, 0]}>
                              {barData.map((_, i) => <Cell key={i} fill={CHART_COLORS[i % CHART_COLORS.length]} />)}
                            </Bar>
                          </BarChart>
                        </ResponsiveContainer>
                      ) : <div className="h-[320px] flex items-center justify-center text-xs text-muted-foreground">暂无数据</div>}
                    </div>
                    </DataHint>
                  </div>
                )}

                {s.key === "ads" && (
                  <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                    <h3 className={`text-sm font-semibold mb-3 ${isDark ? "text-white" : "text-slate-900"}`}>广告渠道专区</h3>
                    <p className={`text-xs mb-3 ${isDark ? "text-slate-500" : "text-slate-400"}`}>共 {adChannelRows.length} 条广告相关渠道记录</p>
                    <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                      {(() => {
                        const adChannels = new Map<string, number>();
                        adChannelRows.forEach(r => {
                          const ch = r.channelL1 || "未知";
                          adChannels.set(ch, (adChannels.get(ch) || 0) + metricNum(r, "引入商详访客数"));
                        });
                        const entries = Array.from(adChannels.entries()).sort((a, b) => b[1] - a[1]).slice(0, 4);
                        const sumAd = entries.reduce((s, [, v]) => s + v, 0);
                        return entries.map(([ch, v], i) => (
                          <div key={i} className={`rounded-xl border p-3 ${isDark ? "bg-slate-800/50 border-slate-700" : "bg-slate-50 border-slate-200"}`}>
                            <div className="text-xs text-muted-foreground mb-1">{ch}</div>
                            <div className="text-lg font-bold text-foreground">{sumAd > 0 ? `${Math.round((v / sumAd) * 100)}%` : "—"}</div>
                            <div className="text-[11.5px] text-muted-foreground">访客占比</div>
                          </div>
                        ));
                      })()}
                    </div>
                  </div>
                )}

                {s.key === "report" && (
                  <div className={`rounded-2xl border ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
                    <div className={`p-4 sm:p-5 border-b flex items-center justify-between ${isDark ? "border-slate-800" : "border-slate-200"}`}>
                      <div className="flex items-center gap-2">
                        <FileText size={15} className="text-indigo-400" />
                        <h3 className={`text-sm font-semibold ${isDark ? "text-white" : "text-slate-900"}`}>渠道分析报告</h3>
                      </div>
                      {reportAt && <span className={`text-[12.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>生成于 {formatDateTime(reportAt)}</span>}
                    </div>
                    <div className="p-4 sm:p-6">
                      {analyzeErr && <div className="mb-3 flex items-center gap-2 text-xs text-rose-400"><AlertCircle size={13} />{analyzeErr}</div>}
                      {reportMarkdown ? renderMarkdown(reportMarkdown) : (
                        <div className="text-center py-12">
                          <Sparkles size={20} className="text-muted-foreground mx-auto mb-2" />
                          <p className="text-xs text-muted-foreground">暂无渠道分析报告，请使用顶部「一键生成全部」生成（每日一次）</p>
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </section>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
};

export default ChannelAnalysis;
