/**
 * SolutionPlan —— 执行方案页（solution-execution）
 *
 * 口径：分析方案 = 原因侧；执行方案 = 结果侧。
 * 本页只呈现执行结果（动作 / 数值 / 时间 / 责任 / 验收），不阐述原因，避免与分析报告冲突。
 *
 * 数据：GET /api/operation-plans/latest 拉取最新一版（日 / 周 / 月 / 季度 四周期齐备）。
 * 触发：统一由顶部「一键生成全部」生成（全部分析报告完成后串行产出执行方案，共用每日一次额度）；
 *       本页不再提供独立生成入口（2026-11-04）。
 * 回执：取消人工录入，改为用新一轮采集数据自动对比上期目标完成度，作为下一版方案的调整依据。
 */

import { useState, useEffect, useRef, useCallback, type ReactNode } from "react";
import {
  ResponsiveContainer,
  LineChart as RLineChart,
  Line,
  BarChart,
  Bar,
  PieChart,
  Pie,
  Cell,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ReferenceLine,
} from "recharts";
import {
  ClipboardCheck,
  Target,
  Gift,
  Store,
  Key,
  Clock,
  LayoutList,
  Activity,
  AlertTriangle,
  ShieldCheck,
  CalendarRange,
  Flag,
  Compass,
  CheckCircle2,
  ChevronRight,
  Sparkles,
  History,
  CircleDot,
  ArrowUp,
  Lightbulb,
  Gauge,
  Loader2,
  X,
  TrendingUp,
} from "lucide-react";
import logoHorizontal from "../assets/logo-horizontal.png";
import { apiJSON } from "@/lib/api-fetch";
import { formatDateTime } from "@/lib/date-format";

// ═══════════════════════════════════════════════════════════════
// 莫兰迪明亮系色板（本模块独立主题）
// ═══════════════════════════════════════════════════════════════

const C = {
  bg: "#F4F2ED",
  card: "#FFFFFF",
  cardAlt: "#FBFAF6",
  border: "#E6E1D6",
  ink: "#3F4441",
  inkSoft: "#6E756F",
  inkFaint: "#9AA098",
  sage: "#7C8F72",
  sageSoft: "#E5EADF",
  blue: "#7E93A8",
  blueSoft: "#E2E9EE",
  mauve: "#A293AC",
  mauveSoft: "#EAE4ED",
  camel: "#B3A284",
  camelSoft: "#F0EADC",
  clay: "#BC8F84",
  claySoft: "#F4E6E1",
};

const PAGE_STYLE = `
  @keyframes sp-page-enter {
    from { opacity: 0; transform: translateY(8px); }
    to { opacity: 1; transform: translateY(0); }
  }
  @keyframes sp-card-enter {
    from { opacity: 0; transform: translateY(10px) scale(.995); }
    to { opacity: 1; transform: none; }
  }
  @keyframes sp-fade-in {
    from { opacity: 0; }
    to { opacity: 1; }
  }
  .sp-page-enter { animation: sp-page-enter 0.3s ease both; }
  .sp-card {
    position: relative;
    overflow: hidden;
    isolation: isolate;
    transition: transform .22s cubic-bezier(.22,.61,.36,1), box-shadow .22s ease, border-color .22s ease;
    box-shadow: inset 0 1px 0 rgba(255,255,255,.92), 0 1px 2px rgba(63,68,65,.05);
    animation: sp-card-enter .42s cubic-bezier(.22,.61,.36,1) both;
  }
  .sp-card::before {
    content: "";
    position: absolute;
    left: 0; top: 14px; bottom: 14px;
    width: 3px;
    border-radius: 0 3px 3px 0;
    background: transparent;
    transition: top .22s ease, bottom .22s ease, opacity .22s ease;
    z-index: 2;
  }
  .sp-card::after {
    content: "";
    position: absolute;
    inset: 0;
    pointer-events: none;
    background: linear-gradient(152deg, rgba(255,255,255,.72) 0%, rgba(255,255,255,0) 46%, rgba(240,236,226,.28) 100%);
    z-index: 0;
  }
  .sp-card > * { position: relative; z-index: 1; }
  .sp-card:hover {
    transform: translateY(-2px);
    box-shadow: inset 0 1px 0 rgba(255,255,255,.95), 0 16px 32px -22px rgba(63,68,65,.55);
    border-color: #D7D1C3 !important;
  }
  .sp-card:hover::before { top: 9px; bottom: 9px; }
  .sp-card:hover::after { background: linear-gradient(152deg, rgba(255,255,255,.86) 0%, rgba(255,255,255,0) 50%, rgba(236,232,222,.3) 100%); }
  .sp-accent-sage::before { background: #7C8F72; }
  .sp-accent-blue::before { background: #7E93A8; }
  .sp-accent-mauve::before { background: #A293AC; }
  .sp-accent-camel::before { background: #B3A284; }
  .sp-accent-clay::before { background: #BC8F84; }
  .sp-card-flat { animation: none; }
  .sp-card-flat:hover { transform: none; box-shadow: inset 0 1px 0 rgba(255,255,255,.92), 0 1px 2px rgba(63,68,65,.05); }
  .sp-num { font-variant-numeric: tabular-nums; letter-spacing: -0.02em; }
  .sp-row { transition: background .18s ease, box-shadow .18s ease; }
  .sp-row:hover { background: #FAF8F2; box-shadow: inset 3px 0 0 #7C8F72; }
  .sp-chip { transition: transform .18s ease, background .18s ease; }
  .sp-card:hover .sp-chip { transform: translateY(-1px); }
  .sp-expand { transition: max-height .28s ease, opacity .2s ease; }
  .sp-link {
    position: relative;
  }
  .sp-link::after {
    content: "";
    position: absolute; left: 0; bottom: -3px; height: 1px; width: 0;
    background: currentColor; opacity: .5; transition: width .22s ease;
  }
  .sp-link:hover::after { width: 100%; }
`;

// ═══════════════════════════════════════════════════════════════
// 时间维度（日 / 周 / 月 / 季度）
// ═══════════════════════════════════════════════════════════════

type TimeRange = "day" | "week" | "month" | "quarter";

const RANGE_LEVEL: Record<TimeRange, number> = { day: 0, week: 1, month: 2, quarter: 3 };

const TIME_RANGES: { key: TimeRange; label: string; labelEn: string }[] = [
  { key: "day", label: "日", labelEn: "1D" },
  { key: "week", label: "周", labelEn: "1W" },
  { key: "month", label: "月", labelEn: "1M" },
  { key: "quarter", label: "季度", labelEn: "1Q" },
];

const RANGE_META: Record<TimeRange, { title: string; desc: string }> = {
  day: { title: "日度经营执行方案", desc: "当日核心动作与执行节奏安排，按日复盘、次日校准。" },
  week: { title: "周度经营执行方案", desc: "按周初 / 周中 / 周末三段推进，周度复盘并迁移预算。" },
  month: { title: "月度经营执行方案", desc: "按周推进的完整月度闭环，覆盖目标、行动计划与复盘机制。" },
  quarter: { title: "季度经营执行方案", desc: "月度结构 × 月份里程碑，按 3 个月度阶段推进并滚动微调。" },
};

// ═══════════════════════════════════════════════════════════════
// 接口数据模型（宽松解析，后端字段缺失时前端兜底）
// ═══════════════════════════════════════════════════════════════

type Dict = Record<string, any>;

interface PlanGoal {
  label?: string;
  labelEn?: string;
  baseline?: string;
  target?: string;
  direction?: "up" | "down";
}

interface TargetPayload {
  scope?: string;
  metrics?: Dict[];
  channels?: Dict[];
  keywordBudget?: string;
  keywords?: Dict[];
  festivals?: Dict[];
  festivalHint?: string;
}

interface KeywordWord {
  word?: string;
  /** catalog=直接取自采集清单；derived=基于采集词受控拓展（2026-11-03） */
  source?: string;
  parentKeyword?: string;
  bid?: string;
  budgetShare?: string;
  expectedClicks?: string;
  expectedROI?: string;
  adjust?: string;
}

interface KeywordTier {
  tier?: string;
  tierEn?: string;
  budgetShare?: string;
  matchType?: string;
  words?: KeywordWord[];
}

interface KeywordDetail {
  tiers?: KeywordTier[];
  dailyWindows?: Dict[];
  adjustments?: Dict[];
}

interface ExecPlan {
  planNo?: string;
  generatedAt?: string;
  status?: string;
  summary?: string;
  version?: number;
  periodKey?: string;
  shopName?: string;
  reportCount?: number;
  hasCollectedData?: boolean;
  goals?: PlanGoal[];
  targets?: Partial<Record<TimeRange, TargetPayload>>;
  timeSlots?: Dict[];
  keywordDetail?: KeywordDetail;
  diagnosis?: { problems?: Dict[]; opportunities?: Dict[] };
  strategies?: Dict[];
  actionPhases?: Partial<Record<TimeRange, Dict[]>>;
  kpis?: Dict[];
  risks?: Dict[];
  /** 进攻防守表：进攻项 / 防守项 / 每日盯盘 / 胜负判定 */
  offenseDefense?: OffenseDefensePayload;
  review?: Dict[];
  receiptRequirements?: Dict[];
  adjustmentNote?: string;
  /** 四周期趋势序列：历史点取自采集库，未来点取自本周期目标（实线 / 虚线） */
  trends?: Partial<Record<TimeRange, TrendPayload>>;
  /** 四周期专属章节：每个周期各自生成 summary / diagnosis / strategies / kpis / offenseDefense / review */
  periods?: Partial<Record<TimeRange, PeriodPayload>>;
  /** 上期方案与新采集数据的达成对比（自动回执） */
  autoReceipt?: AutoReceiptPayload;
  /** 全章节图表数据（后端按章节生成，前端逐章渲染） */
  charts?: ExecChart[];
}

/** 单周期专属章节（2026-11-12：后端按周期分别生成，切换周期时内容随周期变化） */
interface PeriodPayload {
  summary?: string;
  diagnosis?: { problems?: Dict[]; opportunities?: Dict[] };
  strategies?: Dict[];
  kpis?: Dict[];
  offenseDefense?: OffenseDefensePayload;
  review?: Dict[];
}

interface AutoReceiptItem {
  period?: string;
  periodLabel?: string;
  metric?: string;
  unit?: string;
  target?: number;
  actual?: number;
  completion?: number;
  status?: string;
  window?: string;
}

interface AutoReceiptPayload {
  planId?: string;
  version?: number;
  generatedAt?: string;
  compareAt?: string;
  overallCompletion?: number;
  summary?: string;
  items?: AutoReceiptItem[];
}

interface ExecChart {
  section?: string;
  key?: string;
  title?: string;
  type?: string;
  xKey?: string;
  unit?: string;
  insight?: string;
  series?: Dict[];
  data?: Dict[];
}

interface OffenseItem {
  target?: string;
  metric?: string;
  baseline?: string;
  goal?: string;
  gap?: string;
  actions?: string[];
  owner?: string;
  deadline?: string;
  budget?: string;
  checkPoint?: string;
}

interface DefenseItem {
  target?: string;
  metric?: string;
  baseline?: string;
  floor?: string;
  trigger?: string;
  actions?: string[];
  owner?: string;
  deadline?: string;
  checkPoint?: string;
}

interface OffenseBoardItem {
  metric?: string;
  offenseLine?: string;
  defenseLine?: string;
  frequency?: string;
  trigger?: string;
}

interface OffenseScoreItem {
  period?: string;
  offenseRule?: string;
  defenseRule?: string;
  action?: string;
}

interface OffenseDefensePayload {
  summary?: string;
  offense?: OffenseItem[];
  defense?: DefenseItem[];
  dailyBoard?: OffenseBoardItem[];
  scoring?: OffenseScoreItem[];
}

interface TrendPoint {
  label?: string;
  /** 已发生的实际值（实线） */
  actual?: number | null;
  /** 预期达成值（虚线） */
  target?: number | null;
}

interface TrendMetric {
  key?: string;
  label?: string;
  unit?: string;
  baseline?: number;
  targetValue?: number;
  points?: TrendPoint[];
}

interface TrendPayload {
  grain?: string;
  hasHistory?: boolean;
  metrics?: TrendMetric[];
}

interface PlanLatestResponse {
  found: boolean;
  planId?: string;
  version?: number;
  status?: string;
  plan?: ExecPlan;
  shopId?: string;
}

interface ShopItem {
  id: string;
  shopName: string;
}

// ═══════════════════════════════════════════════════════════════
// 分维度章节编排（2026-10-21）
// 日 / 周 / 月 / 季度 使用不同的章节列表与不同标题，导航与页面结构随周期变化。
// ═══════════════════════════════════════════════════════════════

type SectionKey =
  | "overview"
  | "targets"
  | "trend"
  | "keywords"
  | "diagnosis"
  | "strategy"
  | "actions"
  | "kpi"
  | "offenseDefense"
  | "review";

interface ExecSectionDef {
  key: SectionKey;
  id: string;
  label: string;
  labelEn: string;
  icon: typeof Flag;
}

const SECTION_DEFS: Record<SectionKey, ExecSectionDef> = {
  overview: { key: "overview", id: "sp-overview", label: "方案总览", labelEn: "Overview", icon: Flag },
  targets: { key: "targets", id: "sp-targets", label: "当前计划目标值", labelEn: "Targets", icon: Target },
  trend: { key: "trend", id: "sp-trend", label: "达成趋势", labelEn: "Trend", icon: TrendingUp },
  keywords: { key: "keywords", id: "sp-keywords", label: "关键词投放", labelEn: "Keyword Ads", icon: Key },
  diagnosis: { key: "diagnosis", id: "sp-diagnosis", label: "执行核对", labelEn: "Checklist", icon: Activity },
  strategy: { key: "strategy", id: "sp-strategy", label: "执行策略", labelEn: "Strategy", icon: Compass },
  actions: { key: "actions", id: "sp-actions", label: "行动计划", labelEn: "Action Plan", icon: CalendarRange },
  kpi: { key: "kpi", id: "sp-kpi", label: "关键指标", labelEn: "KPI", icon: Gauge },
  offenseDefense: { key: "offenseDefense", id: "sp-offense-defense", label: "进攻防守表", labelEn: "Offense & Defense", icon: ShieldCheck },
  review: { key: "review", id: "sp-review", label: "复盘机制", labelEn: "Review", icon: History },
};

/** 每个时间维度的章节清单：日不看长期策略，季度突出月度里程碑 */
const SECTIONS_BY_RANGE: Record<TimeRange, SectionKey[]> = {
  day: ["overview", "targets", "trend", "keywords", "actions", "kpi", "offenseDefense", "review"],
  week: ["overview", "targets", "trend", "keywords", "diagnosis", "strategy", "actions", "kpi", "offenseDefense", "review"],
  month: ["overview", "targets", "trend", "keywords", "diagnosis", "strategy", "actions", "kpi", "offenseDefense", "review"],
  quarter: ["overview", "targets", "trend", "keywords", "strategy", "actions", "kpi", "offenseDefense", "review"],
};

/** 隐藏章节：后端照常生成并返回，前端不展示（恢复时清空本数组即可） */
const HIDDEN_SECTION_KEYS: SectionKey[] = ["keywords"];

function visibleSectionKeys(range: TimeRange): SectionKey[] {
  return SECTIONS_BY_RANGE[range].filter((key) => !HIDDEN_SECTION_KEYS.includes(key));
}

/** 同一章节在不同维度下的标题不同，导航列表随维度重排 */
const SECTION_LABELS: Record<SectionKey, Partial<Record<TimeRange, string>>> = {
  overview: { day: "当日概览", week: "本周概览", month: "方案总览", quarter: "季度概览" },
  targets: { day: "当日目标", week: "本周目标", month: "本月目标", quarter: "季度目标" },
  trend: { day: "7 日走势", week: "周度走势", month: "月度走势", quarter: "季度走势" },
  keywords: { day: "今日关键词投放", week: "本周关键词投放", month: "关键词投放", quarter: "季度关键词结构" },
  diagnosis: { day: "执行核对", week: "执行核对", month: "执行核对", quarter: "执行核对" },
  strategy: { day: "执行策略", week: "执行策略", month: "执行策略", quarter: "季度策略" },
  actions: { day: "当日动作清单", week: "三阶段推进", month: "行动计划", quarter: "月度里程碑" },
  kpi: { day: "当日指标看板", week: "周度指标", month: "关键指标", quarter: "季度指标" },
  offenseDefense: { day: "今日攻防表", week: "本周攻防表", month: "本月攻防表", quarter: "季度攻防表" },
  review: { day: "当日复盘", week: "周度复盘", month: "复盘机制", quarter: "季度复盘" },
};

function sectionsOf(range: TimeRange): ExecSectionDef[] {
  return visibleSectionKeys(range).map((key) => {
    const def = SECTION_DEFS[key];
    return { ...def, label: SECTION_LABELS[key][range] ?? def.label };
  });
}

function hasSection(range: TimeRange, key: SectionKey): boolean {
  return visibleSectionKeys(range).includes(key);
}

function sectionNo(range: TimeRange, key: SectionKey): string {
  // 按可见章节顺位编号，隐藏章节不会留下空号
  const index = visibleSectionKeys(range).indexOf(key);
  return String(index + 1).padStart(2, "0");
}

/** 章节图表：按 section 过滤，逐章渲染（bar / line / pie） */
const EXEC_CHART_COLORS = [C.sage, C.mauve, C.camel, C.blue, "#8FA37E", "#B08968"];

function SectionCharts({ charts, section, compact = false }: { charts?: ExecChart[]; section: string; compact?: boolean }) {
  const items = list<ExecChart>(charts).filter(
    (chart) => text(chart.section) === section && !isAdContent(text(chart.title), text(chart.insight)),
  );
  if (items.length === 0) return null;
  return (
    <div className={`${compact ? "mb-3" : "mb-4"} grid grid-cols-1 gap-3 ${items.length > 1 ? "lg:grid-cols-2" : ""}`}>
      {items.map((chart, index) => {
        const type = text(chart.type, "bar");
        const data = list<Dict>(chart.data);
        const series = list<Dict>(chart.series);
        const xKey = text(chart.xKey, "name");
        return (
          <div key={`${text(chart.key, String(index))}-${index}`} className="sp-card sp-accent-camel rounded-2xl p-3.5" style={{ background: C.card, border: `1px solid ${C.border}` }}>
            <div className="flex items-baseline justify-between gap-2">
              <h4 className="text-xs font-bold" style={{ color: C.ink }}>{text(chart.title, "图表")}</h4>
              {text(chart.unit) ? <span className="text-[11.5px] shrink-0" style={{ color: C.inkFaint }}>{text(chart.unit)}</span> : null}
            </div>
            {text(chart.insight) ? <p className="text-[11.5px] mt-1 mb-2 leading-relaxed" style={{ color: C.inkSoft }}>{text(chart.insight)}</p> : null}
            <ResponsiveContainer width="100%" height={180}>
              {type === "pie" ? (
                <PieChart>
                  <Pie data={data} dataKey="value" nameKey="name" innerRadius={38} outerRadius={68} paddingAngle={2}>
                    {data.map((_, cellIndex) => (
                      <Cell key={cellIndex} fill={EXEC_CHART_COLORS[cellIndex % EXEC_CHART_COLORS.length]} />
                    ))}
                  </Pie>
                  <Tooltip contentStyle={{ background: "#FFFFFF", border: `1px solid ${C.border}`, borderRadius: 8, fontSize: 12.5 }} />
                  <Legend wrapperStyle={{ fontSize: 11.5 }} />
                </PieChart>
              ) : type === "line" ? (
                <RLineChart data={data} margin={{ top: 5, right: 10, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={C.border} />
                  <XAxis dataKey={xKey} tick={{ fontSize: 10.5, fill: C.inkFaint }} tickLine={false} axisLine={{ stroke: C.border }} />
                  <YAxis tick={{ fontSize: 10.5, fill: C.inkFaint }} tickLine={false} axisLine={{ stroke: C.border }} width={44} />
                  <Tooltip contentStyle={{ background: "#FFFFFF", border: `1px solid ${C.border}`, borderRadius: 8, fontSize: 12.5 }} />
                  <Legend wrapperStyle={{ fontSize: 11.5 }} />
                  {series.map((item, seriesIndex) => (
                    <Line key={text(item.key, String(seriesIndex))} type="monotone" dataKey={text(item.key)} name={text(item.name, text(item.key))} stroke={EXEC_CHART_COLORS[seriesIndex % EXEC_CHART_COLORS.length]} strokeWidth={2} dot={{ r: 2 }} />
                  ))}
                </RLineChart>
              ) : (
                <BarChart data={data} margin={{ top: 5, right: 10, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={C.border} />
                  <XAxis dataKey={xKey} tick={{ fontSize: 10.5, fill: C.inkFaint }} tickLine={false} axisLine={{ stroke: C.border }} interval={0} />
                  <YAxis tick={{ fontSize: 10.5, fill: C.inkFaint }} tickLine={false} axisLine={{ stroke: C.border }} width={44} />
                  <Tooltip contentStyle={{ background: "#FFFFFF", border: `1px solid ${C.border}`, borderRadius: 8, fontSize: 12.5 }} />
                  {series.length > 1 ? <Legend wrapperStyle={{ fontSize: 11.5 }} /> : null}
                  {series.map((item, seriesIndex) => (
                    <Bar key={text(item.key, String(seriesIndex))} dataKey={text(item.key)} name={text(item.name, text(item.key))} fill={EXEC_CHART_COLORS[seriesIndex % EXEC_CHART_COLORS.length]} radius={[3, 3, 0, 0]} />
                  ))}
                </BarChart>
              )}
            </ResponsiveContainer>
          </div>
        );
      })}
    </div>
  );
}

/** 上期目标达成对比（自动回执）：完成度进度条 + 状态色 */
function AutoReceiptBlock({ receipt }: { receipt?: AutoReceiptPayload }) {
  if (!receipt) return null;
  const items = list<AutoReceiptItem>(receipt.items).filter((item) => !isAdContent(text(item.metric)));
  if (items.length === 0) return null;
  const rate = typeof receipt.overallCompletion === "number" ? receipt.overallCompletion : 0;
  const statusStyle = (status: string) =>
    status === "达成" ? { bg: C.sageSoft, fg: C.sage }
      : status === "接近达成" ? { bg: C.camelSoft, fg: "#96794F" }
      : status === "部分达成" ? { bg: C.blueSoft, fg: C.blue }
      : status === "进行中" ? { bg: C.blueSoft, fg: C.blue }
      : status === "参考" ? { bg: C.cardAlt, fg: C.inkFaint }
      : { bg: C.claySoft, fg: C.clay };
  return (
    <div className="sp-card sp-accent-sage mb-4 rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
      <div className="flex flex-wrap items-center gap-2">
        <div
          className="relative flex h-12 w-12 shrink-0 items-center justify-center rounded-full"
          style={{ background: `conic-gradient(${rate >= 100 ? C.sage : rate >= 60 ? C.camel : C.clay} ${Math.min(360, rate * 3.6)}deg, rgba(63,68,65,.08) 0deg)` }}
        >
          <span className="flex h-9 w-9 items-center justify-center rounded-full" style={{ background: C.card, border: `1px solid ${C.border}` }}>
            <b className="sp-num text-[12.5px]" style={{ color: rate >= 100 ? C.sage : rate >= 60 ? "#96794F" : C.clay }}>{Math.round(rate)}%</b>
          </span>
        </div>
        <div className="min-w-0">
          <span className="block text-xs font-bold" style={{ color: C.ink }}>上次计划目标达成</span>
          <span className="block text-[11.5px] mt-0.5" style={{ color: C.inkFaint }}>
            对比 {formatDateTime(text(receipt.compareAt))} 采集数据 · 上次计划（{formatDateTime(text(receipt.generatedAt))}）
          </span>
        </div>
        <span className="ml-auto rounded-full px-3 py-1 text-[12.5px] font-bold" style={{ background: rate >= 100 ? C.sageSoft : rate >= 60 ? C.camelSoft : C.claySoft, color: rate >= 100 ? C.sage : rate >= 60 ? "#96794F" : C.clay }}>
          整体完成度 {rate}%
        </span>
      </div>
      <div className="mt-3 grid grid-cols-1 gap-2 md:grid-cols-2">
        {items.map((item, index) => {
          const style = statusStyle(text(item.status));
          const completion = Math.max(0, Math.round(item.completion ?? 0));
          return (
            <div key={`${text(item.period)}-${text(item.metric)}-${index}`} className="sp-row rounded-xl px-3 py-2" style={{ background: C.cardAlt }}>
              <div className="flex items-center gap-2 text-[12.5px]">
                <span className="font-semibold" style={{ color: C.ink }}>{text(item.periodLabel)}口径 · {text(item.metric)}</span>
                <span className="rounded-full px-2 py-0.5 text-[11.5px] font-bold" style={{ background: style.bg, color: style.fg }}>{text(item.status)}</span>
                <span className="ml-auto font-bold tabular-nums" style={{ color: style.fg }}>{completion}%</span>
              </div>
            <div className="mt-1.5 h-1.5 rounded-full overflow-hidden" style={{ background: C.border }}>
              <div className="h-full rounded-full transition-all duration-700 ease-out" style={{ width: `${Math.min(100, completion)}%`, background: style.fg }} />
            </div>
              <p className="mt-1 text-[11.5px]" style={{ color: C.inkFaint }}>
                目标 {formatChartValue(item.target)} {text(item.unit)} · 实际 {formatChartValue(item.actual)} {text(item.unit)} · {text(item.window)}
              </p>
            </div>
          );
        })}
      </div>
    </div>
  );
}

function formatChartValue(value?: number): string {
  if (typeof value !== "number" || !Number.isFinite(value)) return "—";
  if (Math.abs(value) >= 100000000) return `${(value / 100000000).toFixed(2)} 亿`;
  if (Math.abs(value) >= 10000) return `${(value / 10000).toFixed(1)} 万`;
  if (Math.abs(value) >= 100) return value.toFixed(0);
  return value.toFixed(1);
}

/** 进攻防守表：总方针 + 进攻清单 + 防守清单 + 每日盯盘阈值 + 胜负判定 */
function OffenseDefenseBlock({ data }: { data?: OffenseDefensePayload }) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  if (!data) return <EmptyBlock hint="当前计划未包含进攻防守表。" />;
  const offense = list<OffenseItem>(data.offense)
    .filter((item) => !isAdContent(text(item.target), text(item.metric), text(item.budget)));
  const defense = list<DefenseItem>(data.defense)
    .filter((item) => !isAdContent(text(item.target), text(item.metric)));
  const board = list<OffenseBoardItem>(data.dailyBoard)
    .filter((item) => !isAdContent(text(item.metric)));
  const scoring = list<OffenseScoreItem>(data.scoring)
    .filter((item) => !isAdContent(text(item.offenseRule), text(item.defenseRule), text(item.action)));
  if (offense.length === 0 && defense.length === 0) {
    return <EmptyBlock hint="当前计划未包含进攻防守表。" />;
  }
  const renderActions = (actions: string[] | undefined, key: string) => {
    const all = filterAdStrings(actions);
    if (all.length === 0) return null;
    const open = !!expanded[key];
    const visible = open ? all : all.slice(0, 2);
    return (
      <>
        <ul className="mt-2 space-y-1">
          {visible.map((action, actionIndex) => (
            <li key={actionIndex} className="sp-expand rounded-lg px-2.5 py-1.5 text-[12.5px] leading-relaxed" style={{ background: C.cardAlt, color: C.inkSoft }}>{action}</li>
          ))}
        </ul>
        {all.length > 2 ? (
          <button
            onClick={() => setExpanded((prev) => ({ ...prev, [key]: !prev[key] }))}
            className="mt-1.5 inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11.5px] font-semibold transition-colors"
            style={{ color: C.sage, background: C.sageSoft }}
          >
            <ChevronRight size={10} style={{ transform: open ? "rotate(90deg)" : "none", transition: "transform .2s ease" }} />
            {open ? "收起动作" : `展开全部 ${all.length} 条动作`}
          </button>
        ) : null}
      </>
    );
  };
  return (
    <div className="space-y-4">
      {/* ① 总方针 */}
      {text(data.summary) ? (
        <div className="sp-card rounded-2xl p-4" style={{ background: C.sageSoft, border: `1px solid ${C.border}` }}>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-bold" style={{ color: "#55654B" }}>当前计划攻防方针</span>
            <span className="rounded-full px-2.5 py-0.5 text-[11.5px] font-bold" style={{ background: C.sage, color: "#FFFFFF" }}>进攻 {offense.length} 项</span>
            <span className="rounded-full px-2.5 py-0.5 text-[11.5px] font-bold" style={{ background: C.clay, color: "#FFFFFF" }}>防守 {defense.length} 项</span>
          </div>
          <p className="mt-2 text-sm font-semibold leading-relaxed" style={{ color: "#55654B" }}>{text(data.summary)}</p>
        </div>
      ) : null}

      {/* ② 进攻清单 / ③ 防守清单 */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <div>
          <div className="mb-2 flex items-center gap-2">
            <ArrowUp size={13} style={{ color: C.sage }} />
            <span className="text-xs font-bold" style={{ color: C.ink }}>进攻项（抢增量）</span>
            <span className="text-[11.5px]" style={{ color: C.inkFaint }}>共 {offense.length} 条</span>
          </div>
          <div className="space-y-2.5">
            {offense.map((item, index) => (
              <div key={text(item.target) + index} className="sp-card sp-accent-sage rounded-2xl p-3.5" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                  <span className="text-sm font-bold" style={{ color: C.ink }}>{text(item.target)}</span>
                  <span className="rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: C.sageSoft, color: C.sage }}>{text(item.metric)}</span>
                  <span className="ml-auto text-[11.5px]" style={{ color: C.inkFaint }}>{text(item.owner)} · {text(item.deadline)}</span>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-2 text-[12.5px]">
                  <span style={{ color: C.inkFaint }}>基线 <b style={{ color: C.inkSoft }}>{text(item.baseline, "基线待回填")}</b></span>
                  <ChevronRight size={11} style={{ color: C.inkFaint }} />
                  <span style={{ color: C.inkFaint }}>目标 <b style={{ color: C.sage }}>{text(item.goal)}</b></span>
                  {text(item.gap) ? <span className="rounded-full px-2 py-0.5 text-[11.5px]" style={{ background: C.camelSoft, color: "#96794F" }}>需增量 {text(item.gap)}</span> : null}
                  {text(item.budget) ? <span className="rounded-full px-2 py-0.5 text-[11.5px]" style={{ background: C.blueSoft, color: C.blue }}>{text(item.budget)}</span> : null}
                </div>
                <ul className="mt-2 space-y-1">
                  {renderActions(item.actions, `${text(item.target)}-${index}`)}
                </ul>
                {text(item.checkPoint) ? <p className="mt-2 text-[11.5px]" style={{ color: C.inkFaint }}>验收：{text(item.checkPoint)}</p> : null}
              </div>
            ))}
          </div>
        </div>

        <div>
          <div className="mb-2 flex items-center gap-2">
            <ShieldCheck size={13} style={{ color: C.clay }} />
            <span className="text-xs font-bold" style={{ color: C.ink }}>防守项（守基本盘）</span>
            <span className="text-[11.5px]" style={{ color: C.inkFaint }}>共 {defense.length} 条</span>
          </div>
          <div className="space-y-2.5">
            {defense.map((item, index) => (
              <div key={text(item.target) + index} className="sp-card sp-accent-clay rounded-2xl p-3.5" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                  <span className="text-sm font-bold" style={{ color: C.ink }}>{text(item.target)}</span>
                  <span className="rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: C.claySoft, color: C.clay }}>{text(item.metric)}</span>
                  <span className="ml-auto text-[11.5px]" style={{ color: C.inkFaint }}>{text(item.owner)} · {text(item.deadline)}</span>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-2 text-[12.5px]">
                  <span style={{ color: C.inkFaint }}>当前 <b style={{ color: C.inkSoft }}>{text(item.baseline, "基线待回填")}</b></span>
                  <ChevronRight size={11} style={{ color: C.inkFaint }} />
                  <span style={{ color: C.inkFaint }}>下限 <b style={{ color: C.clay }}>{text(item.floor)}</b></span>
                </div>
                {text(item.trigger) ? (
                  <p className="mt-1.5 rounded-lg px-2.5 py-1.5 text-[11.5px] leading-relaxed" style={{ background: C.claySoft, color: C.inkSoft }}>触发条件：{text(item.trigger)}</p>
                ) : null}
                <ul className="mt-2 space-y-1">
                  {renderActions(item.actions, `${text(item.target)}-${index}`)}
                </ul>
                {text(item.checkPoint) ? <p className="mt-2 text-[11.5px]" style={{ color: C.inkFaint }}>验收：{text(item.checkPoint)}</p> : null}
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* ④ 每日盯盘阈值 */}
      {board.length > 0 ? (
        <div className="sp-card sp-card-flat rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
          <div className="px-4 py-2.5 flex items-center gap-2" style={{ borderBottom: `1px solid ${C.border}` }}>
            <CircleDot size={13} style={{ color: C.blue }} />
            <span className="text-xs font-bold" style={{ color: C.ink }}>每日盯盘阈值</span>
            <span className="text-[11.5px]" style={{ color: C.inkFaint }}>进攻线与防守线 · 共 {board.length} 项</span>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-[12.5px]">
              <thead>
                <tr style={{ background: C.cardAlt }}>
                  {["指标", "进攻线", "防守线", "监控频次", "跌破处置"].map((head) => (
                    <th key={head} className="px-3 py-2 text-left font-semibold whitespace-nowrap" style={{ color: C.inkSoft }}>{head}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {board.map((item, index) => (
                  <tr key={text(item.metric) + index} style={{ borderTop: `1px solid ${C.border}` }}>
                    <td className="px-3 py-2 font-semibold whitespace-nowrap" style={{ color: C.ink }}>{text(item.metric)}</td>
                    <td className="px-3 py-2 whitespace-nowrap" style={{ color: C.sage }}>{text(item.offenseLine)}</td>
                    <td className="px-3 py-2 whitespace-nowrap" style={{ color: C.clay }}>{text(item.defenseLine)}</td>
                    <td className="px-3 py-2 whitespace-nowrap" style={{ color: C.inkFaint }}>{text(item.frequency)}</td>
                    <td className="px-3 py-2 leading-relaxed" style={{ color: C.inkSoft }}>{text(item.trigger)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}

      {/* ⑤ 胜负判定 */}
      {scoring.length > 0 ? (
        <div className="sp-card sp-card-flat rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
          <div className="px-4 py-2.5 flex items-center gap-2" style={{ borderBottom: `1px solid ${C.border}` }}>
            <ClipboardCheck size={13} style={{ color: C.camel }} />
            <span className="text-xs font-bold" style={{ color: C.ink }}>攻防胜负判定</span>
            <span className="text-[11.5px]" style={{ color: C.inkFaint }}>按周期结算 · 共 {scoring.length} 条</span>
          </div>
          <div className="grid grid-cols-1 gap-3 p-3 md:grid-cols-2 xl:grid-cols-3">
            {scoring.map((item, index) => (
              <div key={text(item.period) + index} className="sp-card sp-accent-camel rounded-xl p-3" style={{ background: C.cardAlt }}>
                <span className="inline-block rounded-full px-2.5 py-0.5 text-[11.5px] font-bold" style={{ background: C.camelSoft, color: "#96794F" }}>{text(item.period)}</span>
                <p className="mt-1.5 text-[12.5px] leading-relaxed" style={{ color: C.sage }}>进攻：{text(item.offenseRule)}</p>
                <p className="text-[12.5px] leading-relaxed" style={{ color: C.clay }}>防守：{text(item.defenseRule)}</p>
                <p className="mt-1 text-[11.5px] leading-relaxed" style={{ color: C.inkFaint }}>处置：{text(item.action)}</p>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}

const DIM_STYLES = [
  { bg: C.blueSoft, fg: C.blue },
  { bg: C.sageSoft, fg: C.sage },
  { bg: C.mauveSoft, fg: C.mauve },
  { bg: C.camelSoft, fg: C.camel },
];

const LEVEL_STYLES: Record<string, { bg: string; fg: string }> = {
  "高": { bg: C.claySoft, fg: C.clay },
  "中": { bg: C.camelSoft, fg: "#96794F" },
  "低": { bg: C.sageSoft, fg: C.sage },
};

const SLOT_LEVEL_STYLES: Record<string, { bg: string; fg: string }> = {
  "高": { bg: C.sageSoft, fg: C.sage },
  "中": { bg: C.camelSoft, fg: "#96794F" },
  "低": { bg: C.blueSoft, fg: C.blue },
};

function text(value: unknown, fallback = ""): string {
  if (value === null || value === undefined) return fallback;
  const out = String(value).trim();
  return out || fallback;
}

function list<T = Dict>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : [];
}

// ──────────────────────────────────────────────────────────────
// 关键词广告内容过滤（2026-11-12）：后端照常生成并返回，前端不展示。
// 「关键词投放」整章已由 HIDDEN_SECTION_KEYS 隐藏；此处处理其余章节里零散出现的投放/出价/词层条目。
// 恢复：把 AD_CONTENT_RE 改为 null 即可。
// ──────────────────────────────────────────────────────────────
const AD_CONTENT_RE: RegExp | null =
  /关键词|主推词|品牌词|品类精准词|长尾词|竞品词|搜索推广|付费推广|京东快车|京准通|搜索广告|付费点击|推广费|推广花费|出价|词层|卡位|抢位|CPC/i;

function isAdContent(...values: unknown[]): boolean {
  if (!AD_CONTENT_RE) return false;
  return values.some((value) => typeof value === "string" && AD_CONTENT_RE.test(value));
}

function filterAdStrings(items: unknown): string[] {
  return list<string>(items).filter((item) => !isAdContent(item));
}

/** 按句过滤摘要里的关键词广告描述 */
function filterAdSentences(value: string): string {
  if (!value) return value;
  const parts = value.match(/[^。；;\n]+[。；;]?/g) ?? [];
  return parts.filter((part) => !isAdContent(part)).join("").trim();
}

function shareNumber(value: unknown): number {
  const num = typeof value === "number" ? value : parseFloat(String(value ?? "").replace("%", ""));
  return Number.isFinite(num) ? num : 0;
}

/** 执行方案板块容器 */
function ExecSection({
  id,
  no,
  icon,
  title,
  titleEn,
  refCb,
  children,
}: {
  id: string;
  no: string;
  icon: React.ReactNode;
  title: string;
  titleEn: string;
  refCb: (el: HTMLElement | null) => void;
  children: React.ReactNode;
}) {
  return (
    <section id={id} ref={refCb} className="scroll-mt-6">
      <div className="mb-4">
        <div className="flex items-center gap-3">
          <span
            className="relative flex h-10 w-10 items-center justify-center rounded-2xl shrink-0 sp-chip"
            style={{
              background: `linear-gradient(145deg, #FFFFFF 0%, ${C.sageSoft} 150%)`,
              color: C.sage,
              border: `1px solid ${C.border}`,
              boxShadow: "inset 0 1px 0 #FFFFFF, 0 6px 14px -10px rgba(63,68,65,.45)",
            }}
          >
            {icon}
            <span className="absolute -right-0.5 -top-0.5 h-1.5 w-1.5 rounded-full" style={{ background: C.sage }} />
          </span>
          <div className="min-w-0">
            <div className="flex items-baseline gap-2">
              <span className="sp-num rounded-md px-1.5 py-0.5 text-[12.5px] font-bold" style={{ background: C.sageSoft, color: C.sage }}>
                {no}
              </span>
              <h2 className="truncate text-lg font-bold leading-tight" style={{ color: C.ink }}>{title}</h2>
            </div>
            <p className="mt-1 text-[11.5px] uppercase tracking-[0.18em]" style={{ color: C.inkFaint }}>{titleEn}</p>
          </div>
          <span className="ml-2 h-px flex-1" style={{ background: `linear-gradient(90deg, ${C.border} 0%, rgba(230,225,214,.2) 100%)` }} />
        </div>
      </div>
      {children}
    </section>
  );
}

/** 空板块提示 */
function EmptyBlock({ hint }: { hint: string }) {
  return (
    <div className="rounded-2xl px-4 py-6 text-center text-xs" style={{ background: C.card, border: `1px dashed ${C.border}`, color: C.inkFaint }}>
      {hint}
    </div>
  );
}

// ═══════════════════════════════════════════════════════════════
// 达成趋势（实际实线 / 预期虚线）
// 数值均来自后端：历史点 = 采集入库聚合，未来点 = 本版周期目标。
// ═══════════════════════════════════════════════════════════════

function formatTrendValue(value: number, unit: string): string {
  if (!Number.isFinite(value)) return "—";
  const body =
    Math.abs(value) >= 10000
      ? `${(value / 10000).toFixed(1)}万`
      : Math.abs(value) >= 1000
        ? Math.round(value).toLocaleString()
        : Math.abs(value) >= 100
          ? Math.round(value).toString()
          : value.toFixed(2).replace(/\.?0+$/, "");
  return unit === "%" ? `${body}%` : `${body}${unit ? ` ${unit}` : ""}`;
}

/** 从「15,812.91 元」「+8%」等文案中取数值（仅用于历史方案的图表兜底） */
function numberFromText(value: unknown): number {
  const raw = text(value).replace(/,/g, "");
  const matched = raw.match(/-?\d+(\.\d+)?/);
  return matched ? parseFloat(matched[0]) : 0;
}

/** 趋势缺失时，用本期「基线 → 目标」两点兜底，保证图表始终能看到预期值 */
function fallbackTrendMetrics(metrics: Dict[], unitFallback = ""): TrendMetric[] {
  const out: TrendMetric[] = [];
  for (const metric of metrics.slice(0, 3)) {
    let baseline = shareNumber(metric.numericBaseline);
    if (baseline <= 0) baseline = numberFromText(metric.baseline);
    let target = shareNumber(metric.numericTarget);
    if (target <= 0) {
      const rawTarget = text(metric.target);
      const parsed = numberFromText(rawTarget);
      if (parsed > 0) {
        target = rawTarget.includes("%") && baseline > 0 ? baseline * (1 + parsed / 100) : parsed;
      }
    }
    if (baseline <= 0 && target <= 0) continue;
    const points: TrendPoint[] = [];
    if (baseline > 0) points.push({ label: "基线", actual: baseline, target: baseline });
    if (target > 0) points.push({ label: "当前计划目标", target });
    out.push({
      key: text(metric.label),
      label: text(metric.label, "指标"),
      unit: text(metric.unit, unitFallback),
      baseline,
      targetValue: target,
      points,
    });
  }
  return out;
}

// ═══════════════════════════════════════════════════════════════
// 四周期目标柱状图（方案总览）
// 数据来自 targets.day/week/month/quarter 的 metrics（numericBaseline/numericTarget），
// 顶部标签切换指标维度，柱状图对比「基线 → 目标」在日/周/月/季度的取值。
// ═══════════════════════════════════════════════════════════════

const TARGET_RANGE_ORDER: TimeRange[] = ["day", "week", "month", "quarter"];
const TARGET_RANGE_SHORT: Record<TimeRange, string> = { day: "日", week: "周", month: "月", quarter: "季度" };

interface TargetBarMetric {
  label: string;
  labelEn: string;
  unit: string;
  rows: { period: string; 基线: number | null; 目标: number | null }[];
}

/** 数值优先取 numericTarget/numericBaseline，缺失时从文案解析；「基线待回填」视为无数据 */
function targetNumber(value: unknown, fallbackText: unknown): number | null {
  const num = shareNumber(value);
  if (num > 0) return num;
  const raw = text(fallbackText);
  if (!raw || raw.includes("待回填")) return null;
  const parsed = numberFromText(raw);
  return parsed > 0 ? parsed : null;
}

function buildTargetBarMetrics(exec: Dict): TargetBarMetric[] {
  const order: string[] = [];
  const map = new Map<string, TargetBarMetric>();
  for (const r of TARGET_RANGE_ORDER) {
    const items = list<Dict>(exec.targets?.[r]?.metrics)
      .filter((item) => !isAdContent(text(item.label), text(item.labelEn)));
    for (const item of items) {
      const label = text(item.label);
      if (!label) continue;
      let entry = map.get(label);
      if (!entry) {
        entry = { label, labelEn: text(item.labelEn), unit: text(item.unit), rows: [] };
        map.set(label, entry);
        order.push(label);
      }
      if (!entry.unit) entry.unit = text(item.unit);
      if (!entry.labelEn) entry.labelEn = text(item.labelEn);
      entry.rows.push({
        period: TARGET_RANGE_SHORT[r],
        基线: targetNumber(item.numericBaseline, item.baseline),
        目标: targetNumber(item.numericTarget, item.target),
      });
    }
  }
  // 固定输出四个周期，缺失周期留空柱
  return order.map((label) => {
    const entry = map.get(label)!;
    const rows = TARGET_RANGE_ORDER.map((r) => {
      const short = TARGET_RANGE_SHORT[r];
      return entry.rows.find((row) => row.period === short) ?? { period: short, 基线: null, 目标: null };
    });
    return { ...entry, rows };
  });
}

function TargetBarsBlock({ exec }: { exec: Dict }) {
  const metrics = buildTargetBarMetrics(exec);
  const [active, setActive] = useState(0);

  if (metrics.length === 0) {
    return <EmptyBlock hint="当前计划未给出四周期目标值。" />;
  }
  const metric = metrics[Math.min(active, metrics.length - 1)];
  const unit = metric.unit;

  return (
    <div className="sp-card sp-accent-sage rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
      {/* 维度标签：点击切换指标 */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="inline-flex max-w-full flex-nowrap items-center gap-1 overflow-x-auto rounded-xl p-1" style={{ background: C.cardAlt, border: `1px solid ${C.border}` }}>
          {metrics.map((item, index) => {
            const on = index === Math.min(active, metrics.length - 1);
            return (
              <button
                key={`${item.label}-${index}`}
                onClick={() => setActive(index)}
                className="shrink-0 whitespace-nowrap rounded-lg px-2.5 py-1 text-[12.5px] font-semibold transition-colors"
                style={{ background: on ? C.sage : "transparent", color: on ? "#FFFFFF" : C.inkSoft }}
              >
                {item.label}
              </button>
            );
          })}
        </div>
        <div className="ml-auto flex items-center gap-3 text-[12.5px]" style={{ color: C.inkFaint }}>
          <span className="inline-flex items-center gap-1">
            <span className="inline-block h-2.5 w-2.5 rounded-sm" style={{ background: C.blue }} /> 基线
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="inline-block h-2.5 w-2.5 rounded-sm" style={{ background: C.sage }} /> 目标
          </span>
        </div>
      </div>

      <p className="mt-3 flex flex-wrap items-baseline gap-2">
        <span className="text-base font-bold" style={{ color: C.ink }}>{metric.label}</span>
        <span className="text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{metric.labelEn}</span>
        {unit ? (
          <span className="rounded-full px-2 py-0.5 text-[11.5px] font-bold" style={{ background: C.sageSoft, color: C.sage }}>
            单位：{unit}
          </span>
        ) : null}
      </p>

      <div className="mt-2 h-[280px] w-full">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={metric.rows} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
            <XAxis dataKey="period" tick={{ fontSize: 12, fill: "var(--muted-foreground)" }} axisLine={false} tickLine={false} />
            <YAxis
              tick={{ fontSize: 12, fill: "var(--muted-foreground)" }}
              axisLine={false}
              tickLine={false}
              width={64}
              tickFormatter={(value: number) => formatTrendValue(Number(value), unit).replace(` ${unit}`, "").replace(unit, "")}
            />
            <Tooltip
              cursor={{ fill: "var(--accent)", opacity: 0.35 }}
              contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: 12, fontSize: 12 }}
              labelStyle={{ color: "var(--muted-foreground)", fontSize: 12 }}
              formatter={(value: any, name: any) => [formatTrendValue(Number(value), unit), name]}
            />
            <Legend wrapperStyle={{ fontSize: 12 }} />
            <Bar dataKey="基线" fill={C.blue} radius={[4, 4, 0, 0]} maxBarSize={46} />
            <Bar dataKey="目标" fill={C.sage} radius={[4, 4, 0, 0]} maxBarSize={46} />
          </BarChart>
        </ResponsiveContainer>
      </div>

      <p className="mt-1 text-[11.5px]" style={{ color: C.inkFaint }}>
        四周期目标对比；缺失周期（无目标值或基线待回填）不显示柱体。
      </p>
    </div>
  );
}

function TrendPanel({ range, metrics }: { range: TimeRange; metrics: TrendMetric[] }) {
  const [active, setActive] = useState(0);
  useEffect(() => {
    setActive(0);
  }, [range, metrics.length]);

  if (metrics.length === 0) {
    return <EmptyBlock hint="暂无趋势数据：完成一次采集入库后，本板块会显示实际（实线）与预期达成（虚线）的走势对比。" />;
  }

  const metric = metrics[Math.min(active, metrics.length - 1)];
  const points = list<TrendPoint>(metric.points);
  const actuals = points.map((point) => (typeof point.actual === "number" ? Number(point.actual) : null)).filter((value): value is number => value !== null);
  const baseline = typeof metric.baseline === "number" && metric.baseline > 0 ? metric.baseline : actuals.length > 0 ? actuals[actuals.length - 1] : 0;
  const targetValue = typeof metric.targetValue === "number" ? metric.targetValue : 0;
  const delta = baseline > 0 && targetValue > 0 ? ((targetValue - baseline) / baseline) * 100 : null;
  const unit = text(metric.unit);
  const aggregate = range !== "day";
  const remaining = targetValue > 0 && baseline > 0 ? targetValue - baseline : 0;
  const data = points.map((point) => ({
    label: text(point.label),
    实际: typeof point.actual === "number" ? Number(point.actual) : null,
    预期: typeof point.target === "number" ? Number(point.target) : null,
  }));

  return (
    <div className="sp-card sp-accent-sage rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
      <div className="flex flex-wrap items-center gap-2">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-lg p-0.5" style={{ background: C.cardAlt, border: `1px solid ${C.border}` }}>
          {metrics.map((item, index) => {
            const on = index === Math.min(active, metrics.length - 1);
            return (
              <button
                key={`${text(item.key)}-${index}`}
                onClick={() => setActive(index)}
                className="rounded-md px-2.5 py-1 text-[12.5px] font-semibold transition-colors"
                style={{ background: on ? C.sage : "transparent", color: on ? "#FFFFFF" : C.inkSoft }}
              >
                {text(item.label, "指标")}
              </button>
            );
          })}
        </div>
        <div className="ml-auto flex items-center gap-3 text-[12.5px]" style={{ color: C.inkFaint }}>
          <span className="inline-flex items-center gap-1">
            <span className="inline-block h-0.5 w-4 rounded-full" style={{ background: C.sage }} /> 实际
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="inline-block h-0.5 w-4 rounded-full" style={{ background: `repeating-linear-gradient(90deg, ${C.mauve} 0 5px, transparent 5px 8px)` }} /> 预期
          </span>
        </div>
      </div>

      <div className="mt-3 grid grid-cols-2 gap-3 md:grid-cols-4">
        <div className="rounded-xl px-3 py-2" style={{ background: C.cardAlt }}>
          <p className="text-[11.5px]" style={{ color: C.inkFaint }}>{aggregate ? "当前累计（最新区间）" : "周期起点（最新实际）"}</p>
          <p className="mt-0.5 text-sm font-bold tabular-nums" style={{ color: C.ink }}>{baseline > 0 ? formatTrendValue(baseline, unit) : "基线待回填"}</p>
        </div>
        <div className="rounded-xl px-3 py-2" style={{ background: C.sageSoft }}>
          <p className="text-[11.5px]" style={{ color: "#7C8B6E" }}>本周期目标</p>
          <p className="mt-0.5 text-sm font-bold tabular-nums" style={{ color: C.sage }}>{targetValue > 0 ? formatTrendValue(targetValue, unit) : "未给出目标"}</p>
        </div>
        <div className="rounded-xl px-3 py-2" style={{ background: C.mauveSoft }}>
          <p className="text-[11.5px]" style={{ color: C.mauve }}>{aggregate ? "剩余需达成" : "预期变动"}</p>
          <p className="mt-0.5 text-sm font-bold tabular-nums" style={{ color: C.mauve }}>
            {aggregate
              ? remaining > 0
                ? formatTrendValue(remaining, unit)
                : targetValue > 0
                  ? "已达成"
                  : "—"
              : delta === null
                ? "—"
                : `${delta >= 0 ? "+" : ""}${delta.toFixed(1)}%`}
          </p>
        </div>
        <div className="rounded-xl px-3 py-2" style={{ background: C.cardAlt }}>
          <p className="text-[11.5px]" style={{ color: C.inkFaint }}>粒度</p>
          <p className="mt-0.5 text-sm font-bold" style={{ color: C.ink }}>
            {{ day: "按日", week: "按周", month: "按月", quarter: "按季度" }[range]}
          </p>
        </div>
      </div>

      <div className="mt-3 h-56 w-full">
        <ResponsiveContainer width="100%" height="100%">
          <RLineChart data={data} margin={{ top: 10, right: 18, bottom: 0, left: 0 }}>
            <CartesianGrid strokeDasharray="3 3" stroke={C.border} vertical={false} />
            <XAxis dataKey="label" tick={{ fontSize: 11.5, fill: C.inkFaint }} axisLine={{ stroke: C.border }} tickLine={false} />
            <YAxis
              tick={{ fontSize: 11.5, fill: C.inkFaint }}
              axisLine={false}
              tickLine={false}
              width={56}
              tickFormatter={(value) => formatTrendValue(Number(value), unit).replace(` ${unit}`, "")}
            />
            <Tooltip
              contentStyle={{ background: "#FFFFFF", border: `1px solid ${C.border}`, borderRadius: 10, fontSize: 12.5, color: C.ink }}
              formatter={(value: any) => formatTrendValue(Number(value), unit)}
            />
            <Legend wrapperStyle={{ fontSize: 12.5, paddingTop: 4 }} />
            {baseline > 0 ? (
              <ReferenceLine
                y={baseline}
                stroke={C.inkFaint}
                strokeDasharray="3 3"
                label={{ value: "周期起点", position: "insideTopRight", fontSize: 11.5, fill: C.inkFaint }}
              />
            ) : null}
            <Line type="monotone" dataKey="实际" stroke={C.sage} strokeWidth={2} dot={{ r: 3, fill: C.sage }} activeDot={{ r: 4 }} connectNulls={false} />
            <Line type="monotone" dataKey="预期" stroke={C.mauve} strokeWidth={2} strokeDasharray="6 4" dot={{ r: 3, fill: C.mauve }} activeDot={{ r: 4 }} connectNulls={false} />
          </RLineChart>
        </ResponsiveContainer>
      </div>
      <p className="mt-2 text-[12.5px] leading-relaxed" style={{ color: C.inkFaint }}>
        实线为采集入库的实际值，虚线为本周期目标值的预期达成路径；无采集数据时仅呈现目标端点。
      </p>
    </div>
  );
}

// ═══════════════════════════════════════════════════════════════
// 关键词投放预算占比（日 / 周 / 月）
// 数据优先级：方案编排 calendarBudget[周期] → 日=分时投放窗口 → 分层预算占比
// ═══════════════════════════════════════════════════════════════

const CHART_COLORS = [C.sage, C.blue, C.mauve, C.camel, C.clay, "#9DAB90", "#A8B8C4", "#C4B6C9"];

interface BudgetSlice {
  label: string;
  share: number;
}

interface BudgetSource {
  slices: BudgetSlice[];
  source: string;
}

function resolveBudgetSlices(
  period: "day" | "week" | "month",
  detail: Dict | undefined,
  tiers: Dict[],
  timeSlots: Dict[],
  dailyWindows: Dict[]
): BudgetSource {
  const calendar = (detail?.calendarBudget ?? {}) as Dict;
  const planned = list<Dict>(calendar[period]);
  if (planned.length > 0) {
    return {
      slices: planned.map((item, index) => ({
        label: text(item.label ?? item.slot, `阶段 ${index + 1}`),
        share: shareNumber(item.share),
      })),
      source: "方案编排分配",
    };
  }
  if (period === "day") {
    const windows = dailyWindows.length > 0 ? dailyWindows : timeSlots;
    if (windows.length > 0) {
      return {
        slices: windows.map((item) => ({ label: text(item.slot), share: shareNumber(item.share) })),
        source: "分时投放窗口",
      };
    }
  }
  if (tiers.length > 0) {
    return {
      slices: tiers.map((item) => ({ label: text(item.tier), share: shareNumber(item.budgetShare) })),
      source: "关键词分层占比",
    };
  }
  return { slices: [], source: "" };
}

function KeywordBudgetPanel({
  detail,
  tiers,
  timeSlots,
  dailyWindows,
  budgetText,
}: {
  detail: Dict | undefined;
  tiers: Dict[];
  timeSlots: Dict[];
  dailyWindows: Dict[];
  budgetText: string;
}) {
  const [period, setPeriod] = useState<"day" | "week" | "month">("day");
  const periods: { key: "day" | "week" | "month"; label: string; labelEn: string }[] = [
    { key: "day", label: "每日", labelEn: "Daily" },
    { key: "week", label: "每周", labelEn: "Weekly" },
    { key: "month", label: "每月", labelEn: "Monthly" },
  ];

  const { slices, source } = resolveBudgetSlices(period, detail, tiers, timeSlots, dailyWindows);
  const total = slices.reduce((sum, item) => sum + item.share, 0);
  const data = slices.map((item, index) => ({ name: item.label, 占比: item.share, fill: CHART_COLORS[index % CHART_COLORS.length] }));
  const tierSlices = tiers
    .map((item, index) => ({ label: text(item.tier, `层 ${index + 1}`), share: shareNumber(item.budgetShare), color: CHART_COLORS[index % CHART_COLORS.length] }))
    .filter((item) => item.share > 0);

  return (
    <div className="sp-card sp-accent-mauve rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs font-bold" style={{ color: C.ink }}>关键词投放预算占比</span>
        <div className="inline-flex items-center gap-0.5 rounded-lg p-0.5" style={{ background: C.cardAlt, border: `1px solid ${C.border}` }}>
          {periods.map((item) => {
            const on = item.key === period;
            return (
              <button
                key={item.key}
                onClick={() => setPeriod(item.key)}
                className="rounded-md px-2.5 py-1 text-[12.5px] font-semibold transition-colors"
                style={{ background: on ? C.sage : "transparent", color: on ? "#FFFFFF" : C.inkSoft }}
              >
                {item.label}
                <span className="ml-1 text-[10.5px]" style={{ color: on ? "rgba(255,255,255,0.8)" : C.inkFaint }}>{item.labelEn}</span>
              </button>
            );
          })}
        </div>
        <span className="ml-auto text-[12.5px]" style={{ color: C.inkFaint }}>
          {budgetText ? `周期预算：${budgetText}` : "周期预算：基线待回填"}
        </span>
      </div>

      {slices.length === 0 ? (
        <div className="mt-3">
          <EmptyBlock hint="当前计划未给出该周期的预算分配。使用顶部「一键生成全部」后，会按「日 / 周 / 月」输出预算占比编排。" />
        </div>
      ) : (
        <>
          <div className="mt-2 flex items-center gap-2 text-[12.5px]" style={{ color: C.inkFaint }}>
            <span>口径：{source}</span>
            <span className="rounded-full px-2 py-0.5 font-semibold" style={{ background: total === 100 ? C.sageSoft : C.claySoft, color: total === 100 ? C.sage : C.clay }}>
              合计 {total.toFixed(0)}%
            </span>
          </div>
          <div className="mt-2 h-52 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={data} margin={{ top: 8, right: 12, bottom: 0, left: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke={C.border} vertical={false} />
                <XAxis dataKey="name" tick={{ fontSize: 11.5, fill: C.inkFaint }} axisLine={{ stroke: C.border }} tickLine={false} interval={0} angle={data.length > 6 ? -18 : 0} textAnchor={data.length > 6 ? "end" : "middle"} height={data.length > 6 ? 40 : 24} />
                <YAxis tick={{ fontSize: 11.5, fill: C.inkFaint }} axisLine={false} tickLine={false} width={38} tickFormatter={(value) => `${value}%`} />
                <Tooltip
                  contentStyle={{ background: "#FFFFFF", border: `1px solid ${C.border}`, borderRadius: 10, fontSize: 12.5, color: C.ink }}
                  formatter={(value: any) => `${Number(value).toFixed(0)}%`}
                />
                <Bar dataKey="占比" radius={[4, 4, 0, 0]} maxBarSize={38}>
                  {data.map((item, index) => (
                    <Cell key={`${item.name}-${index}`} fill={item.fill} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </div>
        </>
      )}

      {tierSlices.length > 0 ? (
        <div className="mt-3">
          <p className="text-[12.5px] font-semibold" style={{ color: C.inkSoft }}>分层预算占比</p>
          <div className="mt-1.5 flex h-2.5 w-full overflow-hidden rounded-full" style={{ background: C.bg }}>
            {tierSlices.map((item) => (
              <span key={item.label} style={{ width: `${Math.min(100, Math.max(0, item.share))}%`, background: item.color }} />
            ))}
          </div>
          <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1">
            {tierSlices.map((item) => (
              <span key={item.label} className="inline-flex items-center gap-1 text-[12.5px]" style={{ color: C.inkSoft }}>
                <span className="inline-block h-2 w-2 rounded-sm" style={{ background: item.color }} />
                {item.label} {item.share.toFixed(0)}%
              </span>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}

// ═══════════════════════════════════════════════════════════════
// 全屏外壳
// ═══════════════════════════════════════════════════════════════

function SolutionShell({
  onBack,
  range,
  onRangeChange,
  actions,
  children,
}: {
  onBack?: () => void;
  range: TimeRange;
  onRangeChange: (r: TimeRange) => void;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="sp-page-enter h-screen w-full overflow-hidden flex flex-col" style={{ background: C.bg, color: C.ink }}>
      <style>{PAGE_STYLE}</style>

      <header className="shrink-0 relative flex items-center h-14 px-4" style={{ background: C.card, borderBottom: `1px solid ${C.border}` }}>
        <button
          onClick={() => onBack?.()}
          title="返回分析方案"
          className="flex items-center gap-2 min-w-0 rounded-lg px-1.5 py-1 transition-colors hover:bg-[#F1EEE8]"
        >
          <img src={logoHorizontal} alt="京策云图 DataNexus" className="h-8 w-auto shrink-0 object-contain" draggable={false} />
          <span className="hidden sm:inline text-[12.5px]" style={{ color: C.inkFaint }}>经营方案 · Business Plan</span>
        </button>

        {/* 时间维度切换：日 / 周 / 月 / 季度 */}
        <div className="ml-auto inline-flex items-center gap-0.5 rounded-lg p-0.5" style={{ background: C.sageSoft, border: `1px solid ${C.border}` }}>
          {TIME_RANGES.map((tr) => {
            const active = tr.key === range;
            return (
              <button
                key={tr.key}
                onClick={() => onRangeChange(tr.key)}
                title={`${tr.label}维度`}
                className="inline-flex items-center gap-1 rounded-md px-2.5 py-1.5 leading-none transition-colors hover:bg-white/70"
                style={{ background: active ? C.sage : undefined, color: active ? "#FFFFFF" : C.inkSoft, border: "1px solid transparent" }}
              >
                <span className="text-xs font-semibold">{tr.label}</span>
                <span className="text-[10.5px] tracking-wide" style={{ color: active ? "rgba(255,255,255,0.85)" : C.inkFaint }}>{tr.labelEn}</span>
              </button>
            );
          })}
        </div>

        <div className="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 inline-flex items-center gap-1 rounded-xl p-1" style={{ background: "#F1EEE8", border: `1px solid ${C.border}` }}>
          <button
            onClick={() => onBack?.()}
            title="返回主应用（分析方案）"
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-xs font-semibold transition-colors hover:text-[#3F4441]"
            style={{ background: "transparent", color: C.inkSoft, border: "1px solid transparent" }}
          >
            <LayoutList size={13} />
            分析方案
          </button>
          <button
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-xs font-semibold cursor-default"
            style={{ background: "#FFFFFF", color: C.sage, border: `1px solid ${C.sage}`, boxShadow: "0 1px 3px rgba(63,68,65,0.10)" }}
          >
            <ClipboardCheck size={13} />
            执行方案
          </button>
        </div>

        {actions ? <div className="ml-3 flex items-center gap-2">{actions}</div> : null}
      </header>

      <div className="flex-1 min-h-0 flex overflow-hidden">{children}</div>
    </div>
  );
}

// ═══════════════════════════════════════════════════════════════
// 执行方案主页面
// ═══════════════════════════════════════════════════════════════

export function SolutionExecution({ onBack }: { onBack?: () => void }) {
  const [activeId, setActiveId] = useState(SECTION_DEFS.overview.id);
  const [range, setRange] = useState<TimeRange>("month");
  const [picked, setPicked] = useState<string[]>([]);
  const [shops, setShops] = useState<ShopItem[]>([]);
  const [shopId, setShopId] = useState(() => localStorage.getItem("datanexus-plan-shopId") || localStorage.getItem("datanexus-report-shopId") || "");
  const [plan, setPlan] = useState<ExecPlan | null>(null);
  const [planId, setPlanId] = useState("");
  const [, setVersion] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const scrollRef = useRef<HTMLDivElement>(null);
  const navRef = useRef<HTMLElement>(null);
  const sectionRefs = useRef<Record<string, HTMLElement>>({});
  const lockSpyUntil = useRef(0);

  // ── 店铺列表 ───────────────────────────────────────────────
  useEffect(() => {
    let cancelled = false;
    apiJSON<{ rows?: ShopItem[] }>("/api/shops")
      .then((data) => {
        if (cancelled) return;
        const rows = data?.rows ?? [];
        setShops(rows);
        if (rows.length > 0) {
          const matched = rows.find((item) => item.id === shopId)?.id || rows[0].id;
          if (matched !== shopId) {
            setShopId(matched);
            localStorage.setItem("datanexus-plan-shopId", matched);
          }
        }
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => { cancelled = true; };
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  // ── 拉取最新方案 ───────────────────────────────────────────
  const loadPlan = useCallback(async (targetShopId: string, silent = false) => {
    if (!targetShopId) return;
    if (!silent) setLoading(true);
    try {
      const data = await apiJSON<PlanLatestResponse>(`/api/operation-plans/latest?shopId=${encodeURIComponent(targetShopId)}`);
      if (data?.found && data.plan) {
        setPlan(data.plan);
        setPlanId(data.planId || "");
        setVersion(data.version ?? data.plan.version ?? 0);
        setError("");
      } else {
        setPlan(null);
        setPlanId("");
        setVersion(0);
      }
    } catch (err: any) {
      if (!silent) setError(err?.message || "读取执行方案失败");
    } finally {
      if (!silent) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!shopId) return;
    loadPlan(shopId);
  }, [shopId, loadPlan]);

  // 自动刷新：顶部「一键生成全部」产出报告与执行方案后，本页无需手动刷新
  useEffect(() => {
    if (!shopId) return;
    const timer = setInterval(() => { loadPlan(shopId, true); }, 20000);
    return () => clearInterval(timer);
  }, [shopId, loadPlan]);

  // ── 滚动跟随：按容器滚动位置实时计算当前章节 ────────────────
  // 说明（2026-10-21）：原 IntersectionObserver 仅在挂载时绑定一次，方案尚未加载、
  // 或切换时间维度导致章节增删后都不会重新绑定，导航焦点因此不随动。
  // 改为在 scroll 事件里按「章节顶部是否已越过容器顶部阈值」计算，随内容与维度变化重绑。
  useEffect(() => {
    const container = scrollRef.current;
    if (!container) return;
    const ids = sectionsOf(range).map((section) => section.id);
    let frame = 0;

    const update = () => {
      frame = 0;
      if (Date.now() < lockSpyUntil.current) return;
      const threshold = container.getBoundingClientRect().top + 120;
      let current = ids[0] ?? "";
      for (const id of ids) {
        const el = sectionRefs.current[id];
        if (!el) continue;
        if (el.getBoundingClientRect().top <= threshold) current = id;
      }
      // 触底时锁定最后一章，避免最后一段内容较短而无法高亮
      if (container.scrollTop + container.clientHeight >= container.scrollHeight - 4) {
        current = ids[ids.length - 1] ?? current;
      }
      if (!current) return;
      setActiveId((prev) => (prev === current ? prev : current));
    };

    const onScroll = () => {
      if (frame) return;
      frame = window.requestAnimationFrame(update);
    };

    container.addEventListener("scroll", onScroll, { passive: true });
    // 内容（方案加载 / 维度切换 / 章节增删）渲染完成后再校准一次
    const timer = window.setTimeout(update, 80);
    return () => {
      container.removeEventListener("scroll", onScroll);
      if (frame) window.cancelAnimationFrame(frame);
      window.clearTimeout(timer);
    };
  }, [range, plan, planId]);

  const scrollToSection = useCallback((id: string) => {
    const container = scrollRef.current;
    const el = sectionRefs.current[id];
    if (!container || !el) return;
    // 平滑滚动期间暂停跟随计算，滚动结束后再交还给滚动监听
    lockSpyUntil.current = Date.now() + 900;
    const top = el.getBoundingClientRect().top - container.getBoundingClientRect().top + container.scrollTop - 20;
    container.scrollTo({ top, behavior: "smooth" });
    setActiveId(id);
  }, []);

  // 章节焦点变化时，让左侧导航同步滚动到可见位置（章节多于一屏时仍能看到当前焦点）
  useEffect(() => {
    const nav = navRef.current;
    if (!nav) return;
    const button = nav.querySelector<HTMLElement>(`[data-nav-id="${activeId}"]`);
    button?.scrollIntoView({ block: "nearest" });
  }, [activeId]);

  const handleRange = useCallback((next: TimeRange) => {
    setRange(next);
    setPicked([]);
    // 切换维度后章节清单与顺序都变化，回到该维度的首个章节，避免停留在不存在的位置
    setActiveId(SECTION_DEFS.overview.id);
    const container = scrollRef.current;
    if (container) container.scrollTo({ top: 0, behavior: "smooth" });
  }, []);

  const toggleFestival = useCallback((name: string) => {
    setPicked((prev) => (prev.includes(name) ? prev.filter((item) => item !== name) : [...prev, name]));
  }, []);

  const exec = plan || {};
  // 未完成数据采集、也没有分析报告时：执行方案页不展示任何方案信息（2026-11-01）
  const hasPlanInputs = !!plan && (plan.hasCollectedData !== false || (plan.reportCount ?? 0) > 0);
  if (!hasPlanInputs && !loading) {
    return (
      <div className="h-screen w-full flex flex-col" style={{ background: C.bg }}>
        {/* 仅保留返回入口，不渲染方案标题、导航、空状态或任何占位数据 */}
        <header className="h-14 shrink-0 flex items-center px-4" style={{ background: C.card, borderBottom: `1px solid ${C.border}` }}>
          <button
            onClick={() => onBack?.()}
            title="返回分析方案"
            className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs font-semibold transition-colors hover:bg-[#F1EEE8]"
            style={{ color: C.inkSoft }}
          >
            <LayoutList size={13} />
            分析方案
          </button>
        </header>
        <div className="flex-1" />
      </div>
    );
  }

  const level = RANGE_LEVEL[range];
  const targets = exec.targets?.[range] ?? {};
  // 关键词广告内容过滤：整章已被隐藏，其余章节里零散的投放/出价/词层条目也一并过滤
  const phases = list<Dict>(exec.actionPhases?.[range])
    .map((phase): Dict => ({ ...phase, tasks: filterAdStrings(phase.tasks) }))
    .filter((phase) => list<string>(phase.tasks).length > 0);
  const metrics = list<Dict>(targets.metrics)
    .filter((metric) => !isAdContent(text(metric.label), text(metric.labelEn)));
  const channels = list<Dict>(targets.channels)
    .filter((channel) => !isAdContent(text(channel.channel), text(channel.channelEn)));
  const festivals = list<Dict>(targets.festivals)
    .filter((festival) => !isAdContent(text(festival.festival), text(festival.theme)));
  const keywordTiers = list<Dict>(targets.keywords);
  const timeSlots = list<Dict>(exec.timeSlots);
  const slotMax = Math.max(1, ...timeSlots.map((slot) => shareNumber(slot.share)));
  const keywordDetail = exec.keywordDetail ?? {};
  const detailTiers = list<KeywordTier>(keywordDetail.tiers);
  const dailyWindows = list<Dict>(keywordDetail.dailyWindows);
  const adjustments = list<Dict>(keywordDetail.adjustments);
  // 周期性章节：新方案按 periods[range] 取本周期专属内容，旧方案（无 periods）回退到顶层扁平字段
  const periodPayload = (exec.periods?.[range] ?? {}) as Dict;
  const periodDiagnosis = (periodPayload.diagnosis ?? exec.diagnosis) as ExecPlan["diagnosis"];
  const problems = list<Dict>(periodDiagnosis?.problems)
    .filter((item) => !isAdContent(text(item.title), text(item.execPoint || item.desc)));
  const opportunities = list<Dict>(periodDiagnosis?.opportunities)
    .filter((item) => !isAdContent(text(item.title), text(item.execPoint || item.desc)));
  const strategies = list<Dict>(periodPayload.strategies ?? exec.strategies)
    .map((strategy): Dict => ({
      ...strategy,
      points: list<unknown>(strategy.points)
        .filter((point) => !isAdContent(typeof point === "string" ? point : text((point as Dict)?.text))),
    }))
    .filter((strategy) => !isAdContent(text(strategy.title), text(strategy.desc)) && list<Dict>(strategy.points).length > 0);
  const kpis = list<Dict>(periodPayload.kpis ?? exec.kpis).filter((kpi) => !isAdContent(text(kpi.name)));
  const reviews = list<Dict>(periodPayload.review ?? exec.review)
    .map((review): Dict => ({ ...review, items: filterAdStrings(review.items) }))
    .filter((review) => list<string>(review.items).length > 0);
  const offenseDefenseData = (periodPayload.offenseDefense ?? exec.offenseDefense) as ExecPlan["offenseDefense"];
  const summaryText = filterAdSentences(text(periodPayload.summary ?? exec.summary));
  // 达成趋势：优先使用后端按粒度的聚合序列，缺失时降级为「基线 → 本期目标」两点
  const backendTrendMetrics = list<TrendMetric>(exec.trends?.[range]?.metrics)
    .filter((metric) => !isAdContent(text(metric.label)));
  const trendMetrics: TrendMetric[] =
    backendTrendMetrics.length > 0 ? backendTrendMetrics : fallbackTrendMetrics(metrics);

  return (
    <SolutionShell
      onBack={onBack}
      range={range}
      onRangeChange={handleRange}
    >
      {/* 左侧锚点导航 */}
      <aside className="hidden lg:flex w-56 shrink-0 flex-col overflow-y-auto scrollbar-thin" style={{ borderRight: `1px solid ${C.border}`, background: C.cardAlt }}>
        <div className="px-4 pt-5 pb-3">
          <div className="flex items-center gap-2">
            <ClipboardCheck size={15} style={{ color: C.sage }} />
            <p className="text-sm font-bold" style={{ color: C.ink }}>执行方案</p>
          </div>
          <p className="text-[11.5px] mt-0.5" style={{ color: C.inkFaint }}>Execution Plan</p>
        </div>
        <nav ref={navRef} className="flex-1 space-y-0.5 px-2 pb-4 overflow-y-auto scrollbar-thin">
          {sectionsOf(range).map((section, index) => {
            const Icon = section.icon;
            const active = activeId === section.id;
            return (
              <button
                key={section.id}
                data-nav-id={section.id}
                aria-current={active ? "true" : undefined}
                onClick={() => scrollToSection(section.id)}
                className="flex w-full items-center gap-2.5 rounded-xl px-3 py-2.5 text-left text-xs transition-colors duration-150"
                style={{ background: active ? C.sageSoft : "transparent", color: active ? C.sage : C.inkSoft, fontWeight: active ? 700 : 400 }}
              >
                <span className="w-3.5 text-center text-[11.5px] tabular-nums" style={{ color: active ? C.sage : C.inkFaint }}>{index + 1}</span>
                <Icon size={14} style={{ color: active ? C.sage : C.inkFaint }} />
                <span className="flex-1">{section.label}</span>
                {active && <ChevronRight size={12} style={{ color: C.sage }} />}
              </button>
            );
          })}
        </nav>
        <div className="px-4 py-3 text-[11.5px] leading-relaxed" style={{ borderTop: `1px solid ${C.border}`, color: C.inkFaint }}>
          分析方案生成完成后自动生成执行方案；
          <br />每次回执提交后按回执微调当前计划。
        </div>
      </aside>

      {/* 右侧内容 */}
      <div ref={scrollRef} className="flex-1 min-w-0 overflow-y-auto scrollbar-thin">
        <div className="mx-auto max-w-4xl px-6 py-8 space-y-12">
          {/* 文档头 */}
          <div style={{ borderBottom: `1px solid ${C.border}` }} className="pb-6">
            {shops.length > 1 ? (
              <div className="flex items-center gap-2 flex-wrap">
                <select
                  value={shopId}
                  onChange={(event) => {
                    setShopId(event.target.value);
                    localStorage.setItem("datanexus-plan-shopId", event.target.value);
                  }}
                  className="ml-auto rounded-lg px-2 py-1 text-[12.5px] outline-none"
                  style={{ border: `1px solid ${C.border}`, background: C.card, color: C.inkSoft }}
                >
                  {shops.map((shop) => (
                    <option key={shop.id} value={shop.id}>{shop.shopName || shop.id}</option>
                  ))}
                </select>
              </div>
            ) : null}
            <h1 className="mt-3 text-2xl font-bold" style={{ color: C.ink }}>{RANGE_META[range].title}</h1>
            <p className="mt-2 text-sm leading-relaxed" style={{ color: C.inkSoft }}>{RANGE_META[range].desc}</p>
            {plan ? (
              <p className="mt-2 text-[12.5px]" style={{ color: C.inkFaint }}>
                {text(exec.planNo, "EP")} · {formatDateTime(text(exec.generatedAt))} 生成 · 店铺：{text(exec.shopName, "—")} · 已读取分析报告 {exec.reportCount ?? 0} / 9
                {exec.hasCollectedData === false ? " · 暂无采集数据，数值以「基线待回填」呈现" : ""}
              </p>
            ) : null}
            {error ? (
              <div className="mt-3 flex items-center gap-2 rounded-xl px-3.5 py-2.5" style={{ background: C.claySoft, border: `1px solid ${C.clay}` }}>
                <AlertTriangle size={14} style={{ color: C.clay, flexShrink: 0 }} />
                <p className="flex-1 text-[12.5px] leading-relaxed" style={{ color: C.ink }}>{error}</p>
                <button onClick={() => setError("")} className="shrink-0 rounded-lg p-1 hover:opacity-70" aria-label="关闭提示" style={{ color: C.inkSoft }}>
                  <X size={13} />
                </button>
              </div>
            ) : null}

            {/* 小屏横向锚点 */}
            <div className="lg:hidden mt-4 -mx-1 flex gap-2 overflow-x-auto pb-1" style={{ scrollbarWidth: "none" }}>
              {sectionsOf(range).map((section, index) => (
                <button
                  key={section.id}
                  onClick={() => scrollToSection(section.id)}
                  className="shrink-0 rounded-full px-3 py-1.5 text-xs font-medium transition-colors"
                  style={{ background: activeId === section.id ? C.sage : C.card, color: activeId === section.id ? "#FFFFFF" : C.inkSoft, border: `1px solid ${C.border}` }}
                >
                  {index + 1}. {section.label}
                </button>
              ))}
            </div>
          </div>

          {/* 无方案：空状态 */}
          {!plan ? (
            <div className="rounded-2xl px-6 py-16 text-center" style={{ background: C.card, border: `1px dashed ${C.border}` }}>
              {loading ? (
                <>
                  <Loader2 size={30} className="mx-auto animate-spin" style={{ color: C.sage }} />
                  <p className="mt-4 text-sm font-bold" style={{ color: C.ink }}>正在读取执行方案…</p>
                  <p className="mt-1 text-xs" style={{ color: C.inkFaint }}>
                    工作流正在汇总采集数据、分析方向、节日日历与上次计划。
                  </p>
                </>
              ) : (
                <>
                  <Sparkles size={30} className="mx-auto" style={{ color: C.sage }} />
                  <p className="mt-4 text-sm font-bold" style={{ color: C.ink }}>暂无执行方案</p>
                  <p className="mt-1 text-xs leading-relaxed" style={{ color: C.inkFaint }}>
                    请使用顶部「一键生成全部」生成（全部分析报告完成后会同步产出执行方案，每日一次）。
                  </p>
                </>
              )}
            </div>
          ) : (
            <>
              {/* 01 方案总览 */}
              <ExecSection id="sp-overview" refCb={(el) => { sectionRefs.current["sp-overview"] = el; }} no={sectionNo(range, "overview")} icon={<Flag size={16} />} title={SECTION_LABELS.overview[range] ?? "方案总览"} titleEn="Overview">
                <SectionCharts charts={exec.charts} section="overview" />
                {summaryText ? (
                  <div className="mb-4 rounded-2xl px-4 py-3 text-sm font-semibold" style={{ background: C.sageSoft, color: "#55654B" }}>
                    {summaryText}
                  </div>
                ) : null}
                {/* 四周期目标：标签切换指标维度 + 柱状图对比（原目标卡片网格已替换） */}
                <TargetBarsBlock exec={exec} />
                {text(targets.festivalHint, "") ? null : null}
              </ExecSection>

              {/* 02 当前计划目标值 */}
              <ExecSection id="sp-targets" refCb={(el) => { sectionRefs.current["sp-targets"] = el; }} no={sectionNo(range, "targets")} icon={<Target size={16} />} title={SECTION_LABELS.targets[range] ?? "当前计划目标值"} titleEn="Targets">
                <AutoReceiptBlock receipt={exec.autoReceipt} />
                <SectionCharts charts={exec.charts} section="targets" />
                <div className="mb-4 flex flex-wrap items-center gap-2 rounded-xl px-4 py-2.5 text-xs" style={{ background: C.blueSoft, color: C.blue }}>
                  <span className="font-bold">目标周期：</span>
                  <span>{text(targets.scope, "本周期")}</span>
                  <span className="ml-auto">当前维度 · {RANGE_META[range].title}</span>
                </div>

                {/* 目标卡片网格已取消（四周期目标统一在「方案总览」柱状图呈现） */}
                <p className="mt-6 mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.blue }}>
                  <Store size={14} />
                  渠道流量加量计划
                </p>
                {channels.length === 0 ? (
                  <EmptyBlock hint="本周期暂无渠道加量安排。" />
                ) : (
                  <div className="space-y-2.5">
                    {channels.map((channel) => (
                      <div key={text(channel.channel)} className="sp-card sp-accent-blue flex items-center gap-3 rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                        <div className="min-w-0 flex-1">
                          <p className="text-sm font-bold" style={{ color: C.ink }}>
                            {text(channel.channel)}
                            <span className="ml-2 text-[11.5px] font-normal uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(channel.channelEn)}</span>
                          </p>
                          <p className="mt-1 text-xs leading-relaxed" style={{ color: C.inkSoft }}>{text(channel.action)}</p>
                        </div>
                        <span className="shrink-0 rounded-full px-2.5 py-1 text-[12.5px] font-semibold tabular-nums" style={{ background: C.blueSoft, color: C.blue }}>
                          计划占比 {text(channel.share, "—")}
                        </span>
                      </div>
                    ))}
                  </div>
                )}

                <p className="mt-6 mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.mauve }}>
                  <Gift size={14} />
                  节日营销方案
                  <span className="font-normal" style={{ color: C.inkFaint }}>（可多选 · 选中项并入行动计划排期）</span>
                </p>
                {festivals.length === 0 ? (
                  <EmptyBlock hint="本周期无覆盖的节日 / 大促节点。" />
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    {festivals.map((festival) => {
                      const name = text(festival.festival);
                      const on = picked.includes(name);
                      return (
                        <button
                          key={name}
                          type="button"
                          onClick={() => toggleFestival(name)}
                          className="rounded-2xl p-4 text-left transition-colors"
                          style={{ background: on ? C.mauveSoft : C.card, border: `1px solid ${on ? C.mauve : C.border}` }}
                        >
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-bold" style={{ color: C.ink }}>{name}</span>
                            <span className="rounded-full px-2 py-0.5 text-[11.5px] font-medium" style={{ background: C.camelSoft, color: "#96794F" }}>{text(festival.window)}</span>
                            <span className="ml-auto flex h-5 w-5 shrink-0 items-center justify-center rounded-full" style={{ background: on ? C.mauve : "transparent", border: `1px solid ${on ? C.mauve : C.border}` }}>
                              {on && <CheckCircle2 size={12} style={{ color: "#FFFFFF" }} />}
                            </span>
                          </div>
                          <p className="mt-2 text-xs font-semibold" style={{ color: C.mauve }}>{text(festival.theme)}</p>
                          <ul className="mt-2 space-y-1.5">
                            {filterAdStrings(festival.highlights).map((item) => (
                              <li key={item} className="flex items-start gap-2 text-xs" style={{ color: C.inkSoft }}>
                                <CheckCircle2 size={12} className="mt-0.5 shrink-0" style={{ color: C.mauve }} />
                                <span>{item}</span>
                              </li>
                            ))}
                          </ul>
                        </button>
                      );
                    })}
                  </div>
                )}
                <div className="mt-3 rounded-xl px-4 py-3 text-xs leading-relaxed" style={{ background: picked.length > 0 ? C.sageSoft : C.cardAlt, color: picked.length > 0 ? "#55654B" : C.inkFaint }}>
                  {picked.length > 0 ? (
                    <><span className="font-bold">已选 {picked.length} 个节点方案：</span>{picked.join("、")}　—　已并入「行动计划」优先排期</>
                  ) : (
                    text(targets.festivalHint, "节点方案可多选，选中项并入「行动计划」优先排期。")
                  )}
                </div>
              </ExecSection>

              {/* 达成趋势：实际（实线）→ 预期（虚线） */}
              <ExecSection
                id="sp-trend"
                refCb={(el) => { sectionRefs.current["sp-trend"] = el; }}
                no={sectionNo(range, "trend")}
                icon={<TrendingUp size={16} />}
                title={SECTION_LABELS.trend[range] ?? "达成趋势"}
                titleEn="Actual vs Expected"
              >
                <div className="mb-3 flex flex-wrap items-center gap-2 rounded-xl px-4 py-2.5 text-xs" style={{ background: C.cardAlt, color: C.inkSoft, border: `1px solid ${C.border}` }}>
                  <span className="font-bold" style={{ color: C.ink }}>口径：</span>
                  <span>历史点取自采集入库的实际数据，未来点取自{text(targets.scope, "本周期")}的目标值</span>
                  <span className="ml-auto rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: C.mauveSoft, color: C.mauve }}>
                    虚线 = 预期达成
                  </span>
                </div>
                <TrendPanel range={range} metrics={trendMetrics} />
              </ExecSection>

              {/* 03 关键词投放（关键词广告内容：后端照常输出，前端隐藏不展示） */}
              {hasSection(range, "keywords") ? (
              <ExecSection id="sp-keywords" refCb={(el) => { sectionRefs.current["sp-keywords"] = el; }} no={sectionNo(range, "keywords")} icon={<Key size={16} />} title={SECTION_LABELS.keywords[range] ?? "关键词投放"} titleEn="Keyword Ads">
                <SectionCharts charts={exec.charts} section="keywords" />
                <div className="mb-4 flex flex-wrap items-center gap-2 rounded-xl px-4 py-2.5 text-xs" style={{ background: C.sageSoft, color: "#55654B" }}>
                  <span className="font-bold">当前计划关键词投流预算：</span>
                  <span className="font-semibold tabular-nums">{text(targets.keywordBudget, "基线待回填")}</span>
                  <span className="ml-auto">按「{RANGE_META[range].title}」周期计</span>
                </div>

                {/* 预算占比图表：日 / 周 / 月 */}
                <div className="mb-5">
                  <KeywordBudgetPanel
                    detail={keywordDetail}
                    tiers={detailTiers.length > 0 ? detailTiers : keywordTiers}
                    timeSlots={timeSlots}
                    dailyWindows={dailyWindows}
                    budgetText={text(targets.keywordBudget)}
                  />
                </div>

                {/* A. 分层投放（周期口径） */}
                <p className="mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.camel }}>
                  <Key size={14} />
                  投放关键词分层
                  <span className="font-normal" style={{ color: C.inkFaint }}>（层级 / 词量 / 匹配方式 / 出价 / 预算占比 / 预期卡位）</span>
                </p>
                {keywordTiers.length === 0 ? (
                  <EmptyBlock hint="本周期暂无关键词分层方案。" />
                ) : (
                  <div className="sp-card sp-card-flat rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                    <table className="w-full text-xs">
                      <thead>
                        <tr style={{ background: C.cardAlt, color: C.inkSoft }}>
                          <th className="px-4 py-3 text-left font-semibold">投放层级（词量）</th>
                          <th className="px-4 py-3 text-left font-semibold">匹配方式</th>
                          <th className="px-4 py-3 text-left font-semibold">出价策略</th>
                          <th className="px-4 py-3 text-left font-semibold">预算占比</th>
                          <th className="px-4 py-3 text-left font-semibold">预期卡位</th>
                        </tr>
                      </thead>
                      <tbody>
                        {keywordTiers.map((tier, index) => {
                          const style = DIM_STYLES[index % DIM_STYLES.length];
                          return (
                            <tr key={text(tier.tier)} className="sp-row" style={{ borderTop: `1px solid ${C.border}` }}>
                              <td className="px-4 py-3">
                                <div className="flex items-center gap-2">
                                  <span className="font-semibold" style={{ color: C.ink }}>{text(tier.tier)}</span>
                                  <span className="rounded-md px-1.5 py-0.5 text-[11.5px] font-semibold tabular-nums" style={{ background: style.bg, color: style.fg }}>{text(tier.count, "—")}</span>
                                </div>
                                <p className="mt-0.5 text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(tier.tierEn)}</p>
                              </td>
                              <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(tier.matchType)}</td>
                              <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(tier.bid)}</td>
                              <td className="px-4 py-3 font-semibold tabular-nums" style={{ color: C.sage }}>{text(tier.budgetShare)}</td>
                              <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(tier.expect)}</td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                )}

                {/* B. 逐词执行明细 */}
                <p className="mt-6 mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.mauve }}>
                  <TrendingUp size={14} />
                  逐词执行明细
                  <span className="font-normal" style={{ color: C.inkFaint }}>（主推词 / 品牌词 / 品类精准词 / 长尾词 / 竞品词，逐词出价区间 · 层内预算占比 · 预计点击 · 预计 ROI）</span>
                </p>
                {detailTiers.length === 0 ? (
                  <EmptyBlock hint="当前计划未给出逐词明细。" />
                ) : (
                  <div className="space-y-3">
                    {detailTiers.map((tier, index) => {
                      const style = DIM_STYLES[index % DIM_STYLES.length];
                      return (
                        <div key={text(tier.tier) + index} className="sp-card sp-accent-camel rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                          <div className="flex flex-wrap items-center gap-2 px-4 py-3" style={{ background: C.cardAlt }}>
                            <span className="text-sm font-bold" style={{ color: C.ink }}>{text(tier.tier)}</span>
                            <span className="text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(tier.tierEn)}</span>
                            <span className="rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: style.bg, color: style.fg }}>匹配 {text(tier.matchType, "—")}</span>
                            <span className="ml-auto rounded-full px-2.5 py-1 text-[12.5px] font-bold tabular-nums" style={{ background: C.sageSoft, color: C.sage }}>
                              预算占比 {text(tier.budgetShare, "—")}
                            </span>
                          </div>
                          <table className="w-full text-xs">
                            <thead>
                              <tr style={{ color: C.inkFaint }}>
                                <th className="px-4 py-2 text-left font-semibold">关键词</th>
                                <th className="px-4 py-2 text-left font-semibold">出价区间</th>
                                <th className="px-4 py-2 text-left font-semibold">层内预算</th>
                                <th className="px-4 py-2 text-left font-semibold">预期点击</th>
                                <th className="px-4 py-2 text-left font-semibold">预期 ROI</th>
                                <th className="px-4 py-2 text-left font-semibold">较上版</th>
                              </tr>
                            </thead>
                            <tbody>
                              {list<KeywordWord>(tier.words).map((word, wordIndex) => (
                                <tr key={text(word.word) + wordIndex} className="sp-row" style={{ borderTop: `1px solid ${C.border}` }}>
                                  <td className="px-4 py-2.5 font-semibold" style={{ color: C.ink }}>
                                    {text(word.word)}
                                    {word.source === "derived" && (
                                      <span
                                        title={word.parentKeyword ? `拓展自采集词：${word.parentKeyword}` : "基于采集词受控拓展"}
                                        className="ml-1.5 inline-block rounded px-1 py-0.5 align-middle text-[10.5px] font-medium"
                                        style={{ background: C.mauveSoft, color: "#7E6E8C" }}
                                      >
                                        拓展
                                      </span>
                                    )}
                                  </td>
                                  <td className="px-4 py-2.5" style={{ color: C.inkSoft }}>{text(word.bid, "—")}</td>
                                  <td className="px-4 py-2.5 tabular-nums" style={{ color: C.inkSoft }}>{text(word.budgetShare, "—")}</td>
                                  <td className="px-4 py-2.5 tabular-nums" style={{ color: C.inkSoft }}>{text(word.expectedClicks, "—")}</td>
                                  <td className="px-4 py-2.5 tabular-nums" style={{ color: C.inkSoft }}>{text(word.expectedROI, "—")}</td>
                                  <td className="px-4 py-2.5">
                                    <span className="rounded-md px-1.5 py-0.5 text-[11.5px] font-semibold" style={{ background: C.camelSoft, color: "#96794F" }}>
                                      {text(word.adjust, "维持")}
                                    </span>
                                  </td>
                                </tr>
                              ))}
                              {list<KeywordWord>(tier.words).length === 0 ? (
                                <tr><td colSpan={6} className="px-4 py-3 text-[12.5px]" style={{ color: C.inkFaint }}>该层暂未给出具体词。</td></tr>
                              ) : null}
                            </tbody>
                          </table>
                        </div>
                      );
                    })}
                  </div>
                )}

                {/* C. 每日分时投放 */}
                <p className="mt-6 mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.blue }}>
                  <Clock size={14} />
                  关键词投流 · 每日分时投放
                  <span className="font-normal" style={{ color: C.inkFaint }}>（计划预算占比，周期内每个投放日适用）</span>
                </p>
                <div className="space-y-3 rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                  {(dailyWindows.length > 0 ? dailyWindows : timeSlots).map((slot, index) => {
                    const levelKey = text(slot.level, "中");
                    const style = SLOT_LEVEL_STYLES[levelKey] ?? SLOT_LEVEL_STYLES["中"];
                    const share = shareNumber(slot.share);
                    return (
                      <div key={text(slot.slot) + index}>
                        <div className="flex items-center gap-2 text-xs">
                          <span className="w-[104px] shrink-0 font-semibold tabular-nums" style={{ color: C.ink }}>{text(slot.slot)}</span>
                          <span className="shrink-0 rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: style.bg, color: style.fg }}>
                            {levelKey}强度
                          </span>
                          <span className="ml-auto shrink-0 font-bold tabular-nums" style={{ color: style.fg }}>{share}%</span>
                        </div>
                        <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full" style={{ background: C.bg }}>
                          <div className="h-full rounded-full" style={{ width: `${(share / slotMax) * 100}%`, background: style.fg }} />
                        </div>
                        <p className="mt-1 text-[12.5px] leading-relaxed" style={{ color: C.inkSoft }}>
                          {text(slot.bidPolicy) ? <span className="font-semibold" style={{ color: C.ink }}>出价：{text(slot.bidPolicy)}　</span> : null}
                          {text(slot.action || slot.note)}
                        </p>
                      </div>
                    );
                  })}
                </div>
                <p className="mt-3 text-[12.5px] leading-relaxed" style={{ color: C.inkFaint }}>
                  占比为投放计划的预设节奏，不代表对实际流量分布的结论；执行中按各时段真实转化表现滚动校准后再回写当前计划。
                </p>

                {/* D. 相对上次计划的调整 */}
                <p className="mt-6 mb-2 flex items-center gap-1.5 text-xs font-bold" style={{ color: C.camel }}>
                  <History size={14} />
                  相对上次计划的关键词微调
                  <span className="font-normal" style={{ color: C.inkFaint }}>（只列调整事实，不做原因说明）</span>
                </p>
                {adjustments.length === 0 ? (
                  <EmptyBlock hint="首个计划，暂无上次计划可对比的调整项。" />
                ) : (
                  <div className="sp-card sp-card-flat rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                    <table className="w-full text-xs">
                      <thead>
                        <tr style={{ background: C.cardAlt, color: C.inkSoft }}>
                          <th className="px-4 py-3 text-left font-semibold">调整对象</th>
                          <th className="px-4 py-3 text-left font-semibold">调整动作</th>
                          <th className="px-4 py-3 text-left font-semibold">上次计划</th>
                          <th className="px-4 py-3 text-left font-semibold">当前计划</th>
                          <th className="px-4 py-3 text-left font-semibold">生效日</th>
                        </tr>
                      </thead>
                      <tbody>
                        {adjustments.map((item, index) => (
                          <tr key={text(item.target) + index} style={{ borderTop: `1px solid ${C.border}` }}>
                            <td className="px-4 py-3 font-semibold" style={{ color: C.ink }}>{text(item.target)}</td>
                            <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(item.change)}</td>
                            <td className="px-4 py-3 tabular-nums" style={{ color: C.inkFaint }}>{text(item.from, "—")}</td>
                            <td className="px-4 py-3 font-semibold tabular-nums" style={{ color: C.sage }}>{text(item.to, "—")}</td>
                            <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(item.applyFrom, "—")}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </ExecSection>
              ) : null}

              {/* 执行核对（只列执行前置事项，不阐述原因）：日在「当日动作清单」中直接体现，不单列章节 */}
              {hasSection(range, "diagnosis") ? (
              <ExecSection id="sp-diagnosis" refCb={(el) => { sectionRefs.current["sp-diagnosis"] = el; }} no={sectionNo(range, "diagnosis")} icon={<Activity size={16} />} title={SECTION_LABELS.diagnosis[range] ?? "执行核对"} titleEn="Checklist">
                <SectionCharts charts={exec.charts} section="diagnosis" />
                <div className="space-y-3">
                  {problems.length === 0 ? (
                    <EmptyBlock hint="本周期无执行前置核对项。" />
                  ) : (
                    problems.map((problem, index) => {
                      const style = LEVEL_STYLES[text(problem.level, "中")] ?? LEVEL_STYLES["中"];
                      return (
                        <div key={text(problem.title) + index} className="sp-card sp-accent-clay rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                          <div className="flex items-center gap-2.5">
                            <AlertTriangle size={14} style={{ color: style.fg }} />
                            <span className="text-sm font-bold" style={{ color: C.ink }}>{text(problem.title)}</span>
                            <span className="ml-auto rounded-full px-2 py-0.5 text-[12.5px] font-semibold shrink-0" style={{ background: style.bg, color: style.fg }}>
                              优先级 {text(problem.level, "中")}
                            </span>
                          </div>
                          <p className="mt-2 text-xs leading-relaxed pl-[26px]" style={{ color: C.inkSoft }}>
                            {text(problem.execPoint || problem.desc, "按当前计划动作清单执行")}
                          </p>
                        </div>
                      );
                    })
                  )}
                </div>
                <p className="mt-4 mb-2 text-xs font-bold flex items-center gap-1.5" style={{ color: C.camel }}>
                  <Lightbulb size={14} />
                  可直接执行的抓手
                </p>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  {opportunities.length === 0 ? (
                    <div className="md:col-span-2"><EmptyBlock hint="本周期无额外抓手。" /></div>
                  ) : (
                    opportunities.map((item, index) => (
                      <div key={text(item.title) + index} className="rounded-xl p-4" style={{ background: C.camelSoft }}>
                        <p className="text-sm font-bold" style={{ color: "#7A6642" }}>{text(item.title)}</p>
                        <p className="mt-1.5 text-xs leading-relaxed" style={{ color: "#96794F" }}>{text(item.execPoint || item.desc)}</p>
                      </div>
                    ))
                  )}
                </div>
              </ExecSection>
              ) : null}

              {/* 执行策略 */}
              {hasSection(range, "strategy") ? (
              <ExecSection id="sp-strategy" refCb={(el) => { sectionRefs.current["sp-strategy"] = el; }} no={sectionNo(range, "strategy")} icon={<Compass size={16} />} title={SECTION_LABELS.strategy[range] ?? "执行策略"} titleEn="Strategy">
                <SectionCharts charts={exec.charts} section="strategy" />
                {strategies.length === 0 ? (
                  <EmptyBlock hint="本周期暂无执行策略。" />
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    {strategies.map((strategy, index) => {
                      const style = DIM_STYLES[(index + 1) % DIM_STYLES.length];
                      return (
                        <div key={text(strategy.no) + index} className="sp-card sp-accent-mauve rounded-2xl p-5" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                          <div className="flex items-center gap-3">
                            <span className="flex h-9 w-9 items-center justify-center rounded-xl text-sm font-bold" style={{ background: style.bg, color: style.fg }}>
                              {text(strategy.no, `S${index + 1}`)}
                            </span>
                            <div>
                              <p className="text-sm font-bold" style={{ color: C.ink }}>{text(strategy.title)}</p>
                              <p className="text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(strategy.titleEn)}</p>
                            </div>
                          </div>
                          {text(strategy.desc) ? <p className="mt-3 text-xs leading-relaxed" style={{ color: C.inkSoft }}>{text(strategy.desc)}</p> : null}
                          <ul className="mt-3 space-y-1.5">
                            {list<Dict>(strategy.points).map((point, pointIndex) => (
                              <li key={pointIndex} className="flex items-start gap-2 text-xs" style={{ color: C.inkSoft }}>
                                <CheckCircle2 size={13} className="mt-0.5 shrink-0" style={{ color: style.fg }} />
                                <span>{text(point.text, typeof point === "string" ? String(point) : "")}</span>
                              </li>
                            ))}
                          </ul>
                        </div>
                      );
                    })}
                  </div>
                )}
              </ExecSection>
              ) : null}

              {/* 行动计划：日=单列清单 / 周=三段列阵 / 月=时间线 / 季度=月度里程碑列阵 */}
              <ExecSection id="sp-actions" refCb={(el) => { sectionRefs.current["sp-actions"] = el; }} no={sectionNo(range, "actions")} icon={<CalendarRange size={16} />} title={SECTION_LABELS.actions[range] ?? "行动计划"} titleEn="Action Plan">
                <SectionCharts charts={exec.charts} section="actions" compact />
                {phases.length === 0 ? (
                  <EmptyBlock hint="本周期暂无行动计划。" />
                ) : range === "month" ? (
                  <div className="relative pl-6">
                    <span className="absolute left-[7px] top-2 bottom-2 w-px" style={{ background: C.border }} />
                    <div className="space-y-6">
                      {phases.map((phase, index) => (
                        <div key={text(phase.phase) + index} className="relative">
                          <span className="absolute -left-6 top-1.5 flex h-4 w-4 items-center justify-center rounded-full" style={{ background: C.sage, boxShadow: `0 0 0 3px ${C.bg}` }}>
                            <span className="h-1.5 w-1.5 rounded-full bg-white" />
                          </span>
                          <div className="flex items-baseline gap-2.5 flex-wrap">
                            <span className="text-sm font-bold" style={{ color: C.ink }}>{text(phase.phase)}</span>
                            <span className="text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(phase.phaseEn)}</span>
                            <span className="rounded-full px-2.5 py-0.5 text-[12.5px] font-semibold" style={{ background: DIM_STYLES[index % DIM_STYLES.length].bg, color: DIM_STYLES[index % DIM_STYLES.length].fg }}>
                              {text(phase.theme)}
                            </span>
                            {picked.length > 0 && index === 0 ? (
                              <span className="rounded-full px-2 py-0.5 text-[11.5px] font-semibold" style={{ background: C.mauveSoft, color: C.mauve }}>
                                含已选 {picked.length} 个节点
                              </span>
                            ) : null}
                          </div>
                          <ul className="mt-2.5 space-y-1.5 rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                            {list<string>(phase.tasks).map((task, taskIndex) => (
                              <li key={task + taskIndex} className="flex items-start gap-2.5 text-xs" style={{ color: C.inkSoft }}>
                                <span className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded text-[10.5px] font-bold tabular-nums" style={{ background: C.sageSoft, color: C.sage }}>
                                  {taskIndex + 1}
                                </span>
                                <span>{task}</span>
                              </li>
                            ))}
                          </ul>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : (
                  <div className={range === "day" ? "grid grid-cols-1 gap-3" : "grid grid-cols-1 gap-4 md:grid-cols-3"}>
                    {phases.map((phase, index) => {
                      const style = DIM_STYLES[index % DIM_STYLES.length];
                      return (
                        <div key={text(phase.phase) + index} className="sp-card sp-accent-sage flex flex-col overflow-hidden rounded-2xl" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                          <div className="px-4 py-3" style={{ background: style.bg }}>
                            <div className="flex items-center gap-2">
                              <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-white text-[11.5px] font-bold tabular-nums" style={{ color: style.fg }}>
                                {index + 1}
                              </span>
                              <p className="text-sm font-bold" style={{ color: C.ink }}>{text(phase.phase)}</p>
                              {picked.length > 0 && index === 0 ? (
                                <span className="ml-auto rounded-full px-1.5 py-0.5 text-[11.5px] font-semibold" style={{ background: "#FFFFFF", color: C.mauve }}>
                                  含 {picked.length} 节点
                                </span>
                              ) : null}
                            </div>
                            <p className="mt-1 text-[12.5px] font-semibold" style={{ color: style.fg }}>{text(phase.theme)}</p>
                          </div>
                          <ul className="flex-1 space-y-1.5 p-4">
                            {list<string>(phase.tasks).map((task, taskIndex) => (
                              <li key={task + taskIndex} className="flex items-start gap-2 text-xs" style={{ color: C.inkSoft }}>
                                <span className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded text-[10.5px] font-bold tabular-nums" style={{ background: C.cardAlt, color: style.fg }}>
                                  {taskIndex + 1}
                                </span>
                                <span>{task}</span>
                              </li>
                            ))}
                          </ul>
                        </div>
                      );
                    })}
                  </div>
                )}
                {range === "quarter" ? (
                  <p className="mt-3 text-[12.5px]" style={{ color: C.inkFaint }}>
                    季度维度按 3 个月度里程碑推进；每月里程碑内的周动作随月度方案滚动细化。
                  </p>
                ) : null}
              </ExecSection>

              {/* 07 关键指标 */}
              <ExecSection id="sp-kpi" refCb={(el) => { sectionRefs.current["sp-kpi"] = el; }} no={sectionNo(range, "kpi")} icon={<Gauge size={16} />} title={SECTION_LABELS.kpi[range] ?? "关键指标"} titleEn="Key Metrics">
                <SectionCharts charts={exec.charts} section="kpi" />
                {kpis.length === 0 ? (
                  <EmptyBlock hint="本周期暂无关键指标。" />
                ) : (
                  <div className="sp-card sp-card-flat rounded-2xl overflow-hidden" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                    <table className="w-full text-xs">
                      <thead>
                        <tr style={{ background: C.cardAlt, color: C.inkSoft }}>
                          <th className="px-4 py-3 text-left font-semibold">指标</th>
                          <th className="px-4 py-3 text-left font-semibold">基线</th>
                          <th className="px-4 py-3 text-left font-semibold">阶段目标</th>
                          <th className="px-4 py-3 text-left font-semibold">监测频率</th>
                          <th className="px-4 py-3 text-left font-semibold">责任角色</th>
                        </tr>
                      </thead>
                      <tbody>
                        {kpis.map((kpi, index) => (
                          <tr key={text(kpi.name) + index} className="sp-row" style={{ borderTop: `1px solid ${C.border}` }}>
                            <td className="px-4 py-3 font-semibold" style={{ color: C.ink }}>{text(kpi.name)}</td>
                            <td className="px-4 py-3" style={{ color: C.inkFaint }}>{text(kpi.baseline, "基线待回填")}</td>
                            <td className="px-4 py-3 font-medium" style={{ color: C.sage }}>{text(kpi.target)}</td>
                            <td className="px-4 py-3">
                              <span className="rounded-md px-2 py-0.5 text-[12.5px]" style={{ background: DIM_STYLES[index % DIM_STYLES.length].bg, color: DIM_STYLES[index % DIM_STYLES.length].fg }}>
                                {text(kpi.freq)}
                              </span>
                            </td>
                            <td className="px-4 py-3" style={{ color: C.inkSoft }}>{text(kpi.owner)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
                <p className="mt-3 text-[12.5px]" style={{ color: C.inkFaint }}>
                  基线值随采集入库自动回填；指标进度可在「分析报告」「报告历史」页对照核查。
                </p>
              </ExecSection>

              {/* 08 进攻防守表（替代原风险与应对） */}
              <ExecSection id="sp-offense-defense" refCb={(el) => { sectionRefs.current["sp-offense-defense"] = el; }} no={sectionNo(range, "offenseDefense")} icon={<ShieldCheck size={16} />} title={SECTION_LABELS.offenseDefense[range] ?? "进攻防守表"} titleEn="Offense & Defense">
                <SectionCharts charts={exec.charts} section="offenseDefense" />
                <OffenseDefenseBlock data={offenseDefenseData} />
              </ExecSection>

              {/* 09 复盘机制 */}
              <ExecSection id="sp-review" refCb={(el) => { sectionRefs.current["sp-review"] = el; }} no={sectionNo(range, "review")} icon={<History size={16} />} title={SECTION_LABELS.review[range] ?? "复盘机制"} titleEn="Review Loop">
                <SectionCharts charts={exec.charts} section="review" compact />
                {reviews.length === 0 ? (
                  <EmptyBlock hint="本周期暂无复盘安排。" />
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                    {reviews.map((review, index) => {
                      const style = DIM_STYLES[(index + 2) % DIM_STYLES.length];
                      return (
                        <div key={text(review.cadence) + index} className="sp-card sp-accent-blue rounded-2xl p-4" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                          <div className="flex items-center gap-2.5">
                            <span className="flex h-8 w-8 items-center justify-center rounded-lg" style={{ background: style.bg }}>
                              <CircleDot size={15} style={{ color: style.fg }} />
                            </span>
                            <div>
                              <p className="text-sm font-bold" style={{ color: C.ink }}>{text(review.cadence)}复盘</p>
                              <p className="text-[11.5px] uppercase tracking-wider" style={{ color: C.inkFaint }}>{text(review.cadenceEn)}</p>
                            </div>
                          </div>
                          <ul className="mt-3 space-y-1.5">
                            {list<string>(review.items).map((item) => (
                              <li key={item} className="flex items-start gap-2 text-xs" style={{ color: C.inkSoft }}>
                                <CheckCircle2 size={13} className="mt-0.5 shrink-0" style={{ color: style.fg }} />
                                <span>{item}</span>
                              </li>
                            ))}
                          </ul>
                        </div>
                      );
                    })}
                  </div>
                )}

                <div className="mt-4 rounded-2xl px-5 py-4 flex flex-wrap items-center gap-x-2 gap-y-2" style={{ background: C.sageSoft }}>
                  <span className="text-xs font-bold mr-1" style={{ color: "#55654B" }}>执行闭环</span>
                  {["数据采集", "自动诊断", "方案校准", "行动落地", "回执复盘"].map((step, index, arr) => (
                    <span key={step} className="inline-flex items-center gap-2">
                      <span className="rounded-full bg-white px-3 py-1 text-xs font-medium" style={{ color: C.sage, border: `1px solid ${C.border}` }}>{step}</span>
                      {index < arr.length - 1 && <ChevronRight size={13} style={{ color: "#9DAB90" }} />}
                    </span>
                  ))}
                  <span className="text-xs ml-1" style={{ color: "#7C8B6E" }}>↻ 滚动进入下一周期</span>
                </div>

                {/* 自动回执说明 */}
                <div className="sp-card sp-card-flat sp-accent-sage mt-4 rounded-2xl px-4 py-3 text-xs" style={{ background: C.card, border: `1px solid ${C.border}` }}>
                  <div className="flex items-center gap-2">
                    <ClipboardCheck size={13} style={{ color: C.sage }} />
                    <span className="font-bold" style={{ color: C.ink }}>自动回执</span>
                    <span className="ml-auto" style={{ color: C.inkFaint }}>
                      {exec.autoReceipt ? `已对比上次计划目标 · 整体完成度 ${exec.autoReceipt.overallCompletion ?? 0}%` : "首个计划，暂无上次计划可对比"}
                    </span>
                  </div>
                  <p className="mt-1.5 leading-relaxed" style={{ color: C.inkSoft }}>
                    每轮方案生成前，平台自动用新采集数据对比上次计划目标完成度并据此调整；无需人工录入回执。
                  </p>
                </div>
              </ExecSection>

              {/* 文档脚注 */}
              <div className="pb-4 pt-2 text-center">
                <p className="text-xs" style={{ color: C.inkFaint }}>
                  {text(exec.planNo, "EP")} · {RANGE_META[range].title} · 方案由平台基于店铺入库数据、分析方向与节日日历生成
                </p>
              </div>
            </>
          )}
        </div>
      </div>
    </SolutionShell>
  );
}
