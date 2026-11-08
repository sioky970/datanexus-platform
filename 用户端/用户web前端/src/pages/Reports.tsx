import { useState, useEffect, useCallback, useRef } from "react";
import {
  BarChart3, Package, TrendingUp, Search, Compass,
  FileText, CalendarDays, CalendarRange,
  Play, RefreshCw, Loader2, AlertTriangle, CheckCircle2,
  TrendingDown, Minus, ChevronDown, ChevronRight,
  Sparkles, Target, ShieldAlert, Lightbulb, AlertCircle,
  Download, Copy, Clock, Users,
} from "lucide-react";
import {
  LineChart, Line, BarChart, Bar, XAxis, YAxis, Tooltip,
  ResponsiveContainer, CartesianGrid, Legend,
} from "recharts";
import { apiJSON } from "@/lib/api-fetch";
import { ANALYSIS_DATA_CHANGED_EVENT, ANALYSIS_REANALYZE_DONE_EVENT } from "@/hooks/useOperationData";
import PageLoading from "@/components/PageLoading";
import { sanitizeReportMarkdown } from "@/components/AnalysisPanel";
import {
  executeAnalysis,
  fetchReportDetail,
  fetchLatestReport,
  fetchAllLatestReports,
  fetchRunningEntries,
  extractReportId,
  extractMarkdownFromOutput,
  type LatestReport,
} from "@/lib/report-api";
import { formatDateTime } from "@/lib/date-format";
import { runWithConcurrency } from "@/lib/concurrency";
import type {
  WorkflowRunDetail,
  ReportDetailResponse,
  ReportSection,
  OverviewCard,
  SummaryModule,
  SummaryAction,
  DataEvidence,
  ActionRecommendation,
} from "@/types/report";
import { DataHint } from "@/components/DataHint";

// ──────────────────────────────────────────────────────────────
// 维度配置
// ──────────────────────────────────────────────────────────────
interface DimItem {
  code: string;
  label: string;
  labelEn: string;
  icon: typeof BarChart3;
  color: string;
  colorClass: string;
  bgClass: string;
  borderClass: string;
  desc: string;
  prompt: string;
}

export const DIMENSIONS: DimItem[] = [
  {
    code: "overall-analysis", label: "总体分析", labelEn: "Overall",
    icon: BarChart3, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "店铺经营全局概览：销售额、流量、转化、商品、口碑等多维度综合诊断",
    prompt: "请基于本店铺已录入的经营数据执行总体分析，覆盖销售额、流量、转化率、商品表现、口碑等核心维度，输出综合诊断报告。",
  },
  {
    code: "product-analysis", label: "商品分析", labelEn: "Product",
    icon: Package, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "商品结构、爆款与滞销品、SKU 贡献度、价格带分布等商品维度深度分析",
    prompt: "请基于本店铺已录入的经营数据执行商品分析，聚焦商品结构、爆款与滞销品、SKU 贡献度、价格带分布等维度，输出深度分析报告。",
  },
  {
    code: "traffic-analysis", label: "流量分析", labelEn: "Traffic",
    icon: TrendingUp, color: "blue",
    colorClass: "text-blue-400", bgClass: "bg-blue-500/10", borderClass: "border-blue-500/30",
    desc: "流量渠道结构、来源质量、搜索漏斗、推荐与外部引流等流量维度分析",
    prompt: "请基于本店铺已录入的经营数据执行流量分析，覆盖流量渠道结构、来源质量、搜索漏斗、推荐与外部引流等维度，输出流量分析报告。",
  },
  {
    code: "keyword-analysis", label: "关键词分析", labelEn: "Keyword",
    icon: Search, color: "purple",
    colorClass: "text-purple-400", bgClass: "bg-purple-500/10", borderClass: "border-purple-500/30",
    desc: "搜索关键词排名、曝光、点击、转化效率及投放建议等关键词维度分析",
    prompt: "请基于本店铺已录入的经营数据执行关键词分析，聚焦搜索关键词排名、曝光、点击、转化效率及投放建议等维度，输出关键词分析报告。",
  },
  {
    code: "operation-planning", label: "未来运营规划", labelEn: "Planning",
    icon: Compass, color: "teal",
    colorClass: "text-teal-400", bgClass: "bg-teal-500/10", borderClass: "border-teal-500/30",
    desc: "基于当前经营数据生成未来运营行动计划，包含商品调整、广告优化、活动参与等",
    prompt: "请基于本店铺已录入的经营数据生成未来运营规划，包含商品调整、广告优化、活动参与等具体行动计划。",
  },
  {
    code: "daily-summary", label: "日报总结", labelEn: "Daily",
    icon: FileText, color: "rose",
    colorClass: "text-rose-400", bgClass: "bg-rose-500/10", borderClass: "border-rose-500/30",
    desc: "当日经营数据汇总与 AI 诊断，快速识别当日异常与机会",
    prompt: "请基于本店铺今日经营数据生成日报总结，汇总核心指标，识别当日异常与机会。",
  },
  {
    code: "weekly-summary", label: "周报总结", labelEn: "Weekly",
    icon: CalendarDays, color: "cyan",
    colorClass: "text-cyan-400", bgClass: "bg-cyan-500/10", borderClass: "border-cyan-500/30",
    desc: "本周经营数据趋势分析与环比诊断，输出本周重点问题与下周建议",
    prompt: "请基于本店铺本周经营数据生成周报总结，分析趋势与环比变化，输出本周重点问题与下周建议。",
  },
  {
    code: "monthly-summary", label: "月报总结", labelEn: "Monthly",
    icon: CalendarRange, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "本月经营数据全量复盘，月度趋势、同比环比、月度待办清单与下月规划建议",
    prompt: "请基于本店铺本月经营数据生成月报总结，包含月度趋势、同比环比、月度待办清单与下月规划建议。",
  },
  {
    code: "customer-analysis", label: "客户分析", labelEn: "Customer",
    icon: Users, color: "pink",
    colorClass: "text-pink-400", bgClass: "bg-pink-500/10", borderClass: "border-pink-500/30",
    desc: "客户分层、RFM 模型、复购分析、客户生命周期价值与流失预警",
    prompt: "请基于本店铺订单数据执行客户分析，聚焦客户分层、复购率、客户生命周期价值、流失预警等维度，输出客户分析报告。",
  },
];

// ──────────────────────────────────────────────────────────────
// 图表渲染
// ──────────────────────────────────────────────────────────────
interface ChartPayload {
  key: string;
  title: string;
  type: "line" | "bar" | "area";
  data: Array<Record<string, any>>;
  series: Array<{ key: string; name: string }>;
  xKey: string;
  span: number;
}

const CHART_COLORS = ["#6366f1", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6"];

const ChartCard = ({ chart }: { chart: ChartPayload }) => {
  const colSpan = chart.span === 6 ? "lg:col-span-6" : "lg:col-span-12";
  return (
    <DataHint className={colSpan}>
    <div className={`rounded-2xl border border-border bg-card p-4 ${colSpan}`}>
      <h4 className="text-xs font-bold text-foreground mb-3">{chart.title}</h4>
      <ResponsiveContainer width="100%" height={220}>
        {chart.type === "bar" ? (
          <BarChart data={chart.data} margin={{ top: 5, right: 10, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
            <XAxis dataKey={chart.xKey} tick={{ fontSize: 10.5, fill: "var(--muted-foreground)" }} tickLine={false} axisLine={{ stroke: "var(--border)" }} />
            <YAxis tick={{ fontSize: 10.5, fill: "var(--muted-foreground)" }} tickLine={false} axisLine={{ stroke: "var(--border)" }} />
            <Tooltip
              contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: "8px", fontSize: 12.5 }}
              labelStyle={{ color: "var(--muted-foreground)" }}
            />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            {chart.series.map((s, i) => (
              <Bar key={s.key} dataKey={s.key} name={s.name} fill={CHART_COLORS[i % CHART_COLORS.length]} radius={[3, 3, 0, 0]} />
            ))}
          </BarChart>
        ) : (
          <LineChart data={chart.data} margin={{ top: 5, right: 10, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
            <XAxis dataKey={chart.xKey} tick={{ fontSize: 10.5, fill: "var(--muted-foreground)" }} tickLine={false} axisLine={{ stroke: "var(--border)" }} />
            <YAxis tick={{ fontSize: 10.5, fill: "var(--muted-foreground)" }} tickLine={false} axisLine={{ stroke: "var(--border)" }} />
            <Tooltip
              contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: "8px", fontSize: 12.5 }}
              labelStyle={{ color: "var(--muted-foreground)" }}
            />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            {chart.series.map((s, i) => (
              <Line
                key={s.key}
                type="monotone"
                dataKey={s.key}
                name={s.name}
                stroke={CHART_COLORS[i % CHART_COLORS.length]}
                strokeWidth={2}
                dot={{ r: 2, fill: CHART_COLORS[i % CHART_COLORS.length] }}
                activeDot={{ r: 4 }}
              />
            ))}
          </LineChart>
        )}
      </ResponsiveContainer>
    </div>
    </DataHint>
  );
};

const extractChartPayloads = (outputJson: Record<string, unknown> | undefined | null): ChartPayload[] => {
  if (!outputJson) return [];
  const candidates = [
    outputJson.chartPayloads,
    (outputJson.finalOutput as Record<string, unknown>)?.chartPayloads,
  ];
  for (const c of candidates) {
    if (Array.isArray(c) && c.length > 0) return c as ChartPayload[];
  }
  return [];
};

// ──────────────────────────────────────────────────────────────
// Markdown 轻量渲染
// ──────────────────────────────────────────────────────────────
const renderInline = (text: string): React.ReactNode => {
  // 支持 **加粗**、`代码`、[链接](url)
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)]+\))/g);
  return parts.map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**")) {
      return <strong key={i} className="font-semibold text-foreground">{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("`") && part.endsWith("`")) {
      return <code key={i} className="px-1 py-0.5 rounded bg-muted text-[12.5px] text-primary font-mono">{part.slice(1, -1)}</code>;
    }
    const linkMatch = part.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
    if (linkMatch) {
      return <a key={i} href={linkMatch[2]} target="_blank" rel="noopener noreferrer" className="text-primary underline hover:opacity-80">{linkMatch[1]}</a>;
    }
    return part;
  });
};

const renderMarkdown = (text: string): React.ReactNode[] => {
  const lines = sanitizeReportMarkdown(text).split("\n");
  const nodes: React.ReactNode[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === "") { nodes.push(<div key={i} className="h-2.5" />); i++; continue; }
    // 分隔线
    if (/^---+$/.test(line.trim())) { nodes.push(<hr key={i} className="border-border my-4" />); i++; continue; }
    // 引用块
    if (line.startsWith("> ")) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].startsWith("> ")) {
        quoteLines.push(lines[i].slice(2));
        i++;
      }
      nodes.push(
        <blockquote key={`bq${i}`} className="border-l-2 border-primary/40 pl-3 py-1.5 my-2 bg-primary/5 rounded-r text-[14px] text-foreground/80 leading-relaxed">
          {quoteLines.map((q, qi) => <p key={qi}>{renderInline(q)}</p>)}
        </blockquote>
      );
      continue;
    }
    // 表格
    if (line.startsWith("|")) {
      const tableRows: string[][] = [];
      while (i < lines.length && lines[i].startsWith("|")) {
        const cells = lines[i].split("|").filter((_, ci) => ci !== 0).map(c => c.trim());
        tableRows.push(cells);
        i++;
      }
      const filtered = tableRows.filter(r => !r.every(c => /^[-:]+$/.test(c)));
      nodes.push(
        <DataHint key={`t${i}`}>
        <div key={`t${i}`} className="overflow-x-auto my-3 rounded-lg border border-border/60">
          <table className="w-full text-[12.5px] border-collapse">
            <thead>
              <tr className="bg-muted/50 border-b border-border">
                {filtered[0]?.map((h, hi) => (
                  <th key={hi} className="text-left py-2 px-3 font-semibold text-foreground">{renderInline(h)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {filtered.slice(1).map((row, ri) => (
                <tr key={ri} className="border-b border-border/30 hover:bg-muted/20 transition-colors">
                  {row.map((cell, ci) => (
                    <td key={ci} className="py-2 px-3 text-foreground/85">{renderInline(cell)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        </DataHint>
      );
      continue;
    }
    // 有序列表
    if (/^\d+\./.test(line.trim())) {
      const listItems: string[] = [];
      while (i < lines.length && /^\d+\./.test(lines[i].trim())) {
        listItems.push(lines[i].trim().replace(/^\d+\.\s*/, ""));
        i++;
      }
      nodes.push(
        <ol key={`ol${i}`} className="space-y-1.5 my-2">
          {listItems.map((item, ii) => (
            <li key={ii} className="flex items-start gap-2 text-[14px] text-foreground leading-relaxed">
              <span className="flex-shrink-0 w-4 h-4 rounded-full bg-primary/15 text-primary text-[11.5px] font-bold flex items-center justify-center mt-0.5">{ii + 1}</span>
              <span className="flex-1">{renderInline(item)}</span>
            </li>
          ))}
        </ol>
      );
      continue;
    }
    // 无序列表
    if (/^[-*]/.test(line.trim())) {
      const listItems: string[] = [];
      while (i < lines.length && /^[-*]/.test(lines[i].trim())) {
        listItems.push(lines[i].trim().replace(/^[-*]\s*/, ""));
        i++;
      }
      nodes.push(
        <ul key={`ul${i}`} className="space-y-1.5 my-2">
          {listItems.map((item, ii) => (
            <li key={ii} className="flex items-start gap-2 text-[14px] text-foreground leading-relaxed">
              <span className="mt-1.5 w-1.5 h-1.5 rounded-full bg-primary/50 flex-shrink-0" />
              <span className="flex-1">{renderInline(item)}</span>
            </li>
          ))}
        </ul>
      );
      continue;
    }
    // 三级标题
    if (line.startsWith("### ")) {
      nodes.push(<h4 key={i} className="text-[15px] font-bold text-foreground mt-4 mb-1.5 flex items-center gap-1.5"><span className="w-1 h-3.5 rounded-full bg-primary/50" />{line.slice(4)}</h4>);
      i++; continue;
    }
    // 二级标题
    if (line.startsWith("## ")) {
      nodes.push(<h3 key={i} className="text-sm font-bold text-foreground mt-5 mb-2.5 flex items-center gap-2 pb-1.5 border-b border-border/50"><span className="w-1.5 h-4 rounded-sm bg-primary" />{line.slice(3)}</h3>);
      i++; continue;
    }
    // 一级标题
    if (line.startsWith("# ")) {
      nodes.push(<h2 key={i} className="text-base font-bold text-foreground mt-5 mb-3">{line.slice(2)}</h2>);
      i++; continue;
    }
    // 普通段落
    nodes.push(<p key={i} className="text-[14px] text-foreground/85 leading-[1.8] my-1">{renderInline(line)}</p>);
    i++;
  }
  return nodes;
};

// ──────────────────────────────────────────────────────────────
// 概览卡片
// ──────────────────────────────────────────────────────────────
const OverviewCardsView = ({ cards }: { cards?: OverviewCard[] }) => {
  if (!cards || cards.length === 0) return null;
  return (
    <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
      {cards.map((c, i) => {
        const isWarning = c.highlight_level === "warning" || c.highlight_level === "danger";
        const isPositive = c.highlight_level === "positive" || c.highlight_level === "good";
        return (
          <div key={i} className={`rounded-xl border p-3 transition-colors ${
            isWarning ? "border-amber-500/30 bg-amber-500/5"
            : isPositive ? "border-emerald-500/30 bg-emerald-500/5"
            : "border-border bg-card"
          }`}>
            <div className="text-[11.5px] text-muted-foreground mb-1 truncate" title={c.card_title}>{c.card_title}</div>
            <div className="text-lg font-bold text-foreground truncate">
              {c.value}{c.unit && <span className="text-[11.5px] text-muted-foreground ml-0.5">{c.unit}</span>}
            </div>
            {(c.trend || c.trend_value) && (
              <div className="flex items-center gap-1 mt-1">
                {c.trend === "up" && <TrendingUp size={11} className="text-emerald-400" />}
                {c.trend === "down" && <TrendingDown size={11} className="text-red-400" />}
                {c.trend === "flat" && <Minus size={11} className="text-muted-foreground" />}
                {c.trend_value && (
                  <span className={`text-[11.5px] font-semibold ${
                    c.trend === "up" ? "text-emerald-400" : c.trend === "down" ? "text-red-400" : "text-muted-foreground"
                  }`}>{c.trend_value}</span>
                )}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
};

// ──────────────────────────────────────────────────────────────
// 章节卡片
// ──────────────────────────────────────────────────────────────
const SectionCard = ({ section }: { section: ReportSection }) => {
  const [expanded, setExpanded] = useState(true);
  const [showMarkdown, setShowMarkdown] = useState(false);
  const hasEvidence = section.data_evidence && section.data_evidence.length > 0;
  const hasReasons = section.reason_analysis && section.reason_analysis.length > 0;
  const hasActions = section.action_recommendations && section.action_recommendations.length > 0;
  const hasMarkdown = !!section.content_markdown;
  const isFailed = section.status === "failed";

  return (
    <div className={`rounded-2xl border overflow-hidden ${
      isFailed ? "border-red-500/30 bg-red-500/5" : "border-border bg-card"
    }`}>
      <div
        className="flex items-center gap-3 px-4 py-3 cursor-pointer hover:bg-muted/20 transition-colors"
        onClick={() => setExpanded(v => !v)}
      >
        <div className={`w-7 h-7 rounded-lg flex items-center justify-center ${isFailed ? "bg-red-500/15" : "bg-primary/10"}`}>
          {isFailed ? <AlertTriangle size={13} className="text-red-400" /> : <Sparkles size={13} className="text-primary" />}
        </div>
        <div className="flex-1 min-w-0">
          <p className="text-xs font-semibold text-foreground">{section.title}</p>
          {section.summary && <p className="text-[11.5px] text-muted-foreground mt-0.5 line-clamp-1">{section.summary}</p>}
        </div>
        {expanded ? <ChevronDown size={14} className="text-muted-foreground" /> : <ChevronRight size={14} className="text-muted-foreground" />}
      </div>

      {expanded && (
        <div className="px-4 py-3 border-t border-border/50 space-y-3">
          {/* 摘要 */}
          {section.summary && (
            <p className="text-[14px] text-foreground/90 leading-relaxed">{renderInline(section.summary)}</p>
          )}

          {/* 数据依据 */}
          {hasEvidence && (
            <div>
              <div className="flex items-center gap-1.5 mb-1.5">
                <BarChart3 size={11} className="text-blue-400" />
                <span className="text-[11.5px] font-semibold text-muted-foreground uppercase tracking-wide">数据依据</span>
              </div>
              <div className="grid grid-cols-2 lg:grid-cols-3 gap-2">
                {section.data_evidence!.map((ev: DataEvidence, i) => (
                  <div key={i} className="rounded-lg bg-muted/40 px-2.5 py-1.5">
                    <div className="text-[11.5px] text-muted-foreground">{ev.label}</div>
                    <div className="text-xs font-semibold text-foreground">
                      {ev.value}{ev.unit && <span className="text-[11.5px] text-muted-foreground ml-0.5">{ev.unit}</span>}
                    </div>
                    {ev.compare_text && <div className="text-[11.5px] text-muted-foreground mt-0.5">{ev.compare_text}</div>}
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* 原因分析 */}
          {hasReasons && (
            <div>
              <div className="flex items-center gap-1.5 mb-1.5">
                <Lightbulb size={11} className="text-amber-400" />
                <span className="text-[11.5px] font-semibold text-muted-foreground uppercase tracking-wide">原因分析</span>
              </div>
              <ul className="space-y-1">
                {section.reason_analysis!.map((r, i) => (
                  <li key={i} className="flex items-start gap-1.5 text-[12.5px] text-foreground/85 leading-relaxed">
                    <span className="text-amber-400 mt-0.5">·</span>
                    <span>{r}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {/* 行动建议 */}
          {hasActions && (
            <div>
              <div className="flex items-center gap-1.5 mb-1.5">
                <Target size={11} className="text-primary" />
                <span className="text-[11.5px] font-semibold text-muted-foreground uppercase tracking-wide">行动建议</span>
              </div>
              <div className="space-y-1.5">
                {section.action_recommendations!.map((a: ActionRecommendation, i) => {
                  const pBg = a.priority === "P0" ? "bg-red-500/10 text-red-400 border-red-500/30"
                    : a.priority === "P1" ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : "bg-emerald-500/10 text-emerald-400 border-emerald-500/30";
                  return (
                    <div key={i} className={`rounded-lg border p-2.5 ${pBg}`}>
                      <div className="flex items-center gap-1.5 mb-1">
                        <span className={`px-1.5 py-0.5 rounded text-[10.5px] font-bold border ${pBg}`}>{a.priority}</span>
                        <span className="text-xs font-semibold text-foreground flex-1">{a.title}</span>
                      </div>
                      <p className="text-[12.5px] text-foreground/80 leading-relaxed">{a.action}</p>
                      {a.expected_result && <p className="text-[11.5px] text-muted-foreground mt-1">预期：{a.expected_result}</p>}
                      {a.execution_cycle && <p className="text-[11.5px] text-muted-foreground">周期：{a.execution_cycle}</p>}
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {/* Markdown 原文 */}
          {hasMarkdown && (
            <div>
              <button
                onClick={() => setShowMarkdown(!showMarkdown)}
                className="flex items-center gap-1 text-[11.5px] text-muted-foreground hover:text-foreground transition-colors"
              >
                {showMarkdown ? <ChevronDown size={10} /> : <ChevronRight size={10} />}
                {showMarkdown ? "收起原文" : "展开原文"}
              </button>
              {showMarkdown && (
                <div className="mt-2 rounded-lg bg-muted/30 p-3 space-y-0.5">
                  {renderMarkdown(section.content_markdown!)}
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

// ──────────────────────────────────────────────────────────────
// 总结模块
// ──────────────────────────────────────────────────────────────
const PriorityColumn = ({
  title, actions, color,
}: {
  title: string;
  actions?: SummaryAction[];
  color: { bg: string; text: string; border: string; dot: string };
}) => {
  const list = actions ?? [];
  return (
    <div className={`rounded-xl border ${color.border} ${color.bg} p-3`}>
      <div className="flex items-center gap-2 mb-2">
        <span className={`w-2 h-2 rounded-full ${color.dot}`} />
        <span className="text-xs font-bold text-foreground">{title}</span>
        <span className="text-[11.5px] text-muted-foreground">({list.length})</span>
      </div>
      <div className="space-y-2">
        {list.length === 0 ? (
          <p className="text-[11.5px] text-muted-foreground italic">暂无</p>
        ) : list.map((a, i) => (
          <div key={i} className="rounded-lg bg-card/60 border border-border/40 p-2.5">
            <p className="text-xs font-semibold text-foreground mb-1">{a.title}</p>
            {a.data_evidence && <p className="text-[11.5px] text-muted-foreground mb-0.5">依据：{a.data_evidence}</p>}
            {a.reason_analysis && <p className="text-[11.5px] text-muted-foreground mb-0.5">原因：{a.reason_analysis}</p>}
            <p className="text-[12.5px] text-foreground/85 leading-relaxed">{a.execution_action}</p>
            {a.expected_result && <p className="text-[11.5px] text-emerald-400 mt-1">预期：{a.expected_result}</p>}
            {a.execution_cycle && <p className="text-[11.5px] text-muted-foreground">周期：{a.execution_cycle}</p>}
          </div>
        ))}
      </div>
    </div>
  );
};

const SummaryModuleView = ({ summary }: { summary: SummaryModule }) => {
  const hasP0 = summary.p0_actions && summary.p0_actions.length > 0;
  const hasP1 = summary.p1_actions && summary.p1_actions.length > 0;
  const hasP2 = summary.p2_actions && summary.p2_actions.length > 0;
  const hasGlobal = summary.global_risk_summary || summary.global_opportunity_summary;
  if (!hasP0 && !hasP1 && !hasP2 && !hasGlobal) return null;

  return (
    <div className="rounded-2xl border border-border bg-card p-4 space-y-3">
      <div className="flex items-center gap-2">
        <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-violet-500 to-fuchsia-500 flex items-center justify-center">
          <ClipboardIcon />
        </div>
        <span className="text-xs font-bold text-foreground">总结模块</span>
        <span className="text-[11.5px] text-muted-foreground">Summary Module</span>
      </div>

      {hasGlobal && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-2">
          {summary.global_risk_summary && (
            <div className="rounded-lg bg-red-500/5 border border-red-500/20 p-2.5">
              <div className="flex items-center gap-1.5 mb-1">
                <ShieldAlert size={11} className="text-red-400" />
                <span className="text-[11.5px] font-semibold text-red-400">全局风险</span>
              </div>
              <p className="text-[12.5px] text-foreground/85 leading-relaxed">{summary.global_risk_summary}</p>
            </div>
          )}
          {summary.global_opportunity_summary && (
            <div className="rounded-lg bg-emerald-500/5 border border-emerald-500/20 p-2.5">
              <div className="flex items-center gap-1.5 mb-1">
                <TrendingUp size={11} className="text-emerald-400" />
                <span className="text-[11.5px] font-semibold text-emerald-400">全局机会</span>
              </div>
              <p className="text-[12.5px] text-foreground/85 leading-relaxed">{summary.global_opportunity_summary}</p>
            </div>
          )}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
        <PriorityColumn title="P0 立即处理" actions={summary.p0_actions}
          color={{ bg: "bg-red-500/5", text: "text-red-400", border: "border-red-500/20", dot: "bg-red-400" }} />
        <PriorityColumn title="P1 本周推进" actions={summary.p1_actions}
          color={{ bg: "bg-amber-500/5", text: "text-amber-400", border: "border-amber-500/20", dot: "bg-amber-400" }} />
        <PriorityColumn title="P2 持续优化" actions={summary.p2_actions}
          color={{ bg: "bg-emerald-500/5", text: "text-emerald-400", border: "border-emerald-500/20", dot: "bg-emerald-400" }} />
      </div>
    </div>
  );
};

const ClipboardIcon = () => (
  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
    <rect x="8" y="2" width="8" height="4" rx="1" ry="1" />
    <path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2" />
  </svg>
);

// ──────────────────────────────────────────────────────────────
// 维度分析面板
// ──────────────────────────────────────────────────────────────
type AnalysisStatus = "idle" | "loading" | "running" | "success" | "error";

interface DimState {
  status: AnalysisStatus;
  runDetail: WorkflowRunDetail | null;
  reportDetail: ReportDetailResponse | null;
  markdown: string;
  error: string;
  generatedAt: string;
  charts: ChartPayload[];
}

const initialState: DimState = {
  status: "idle",
  runDetail: null,
  reportDetail: null,
  markdown: "",
  error: "",
  generatedAt: "",
  charts: [],
};

const DimensionPanel = ({
  dimension, shopId, cachedReport, isRunning, onReportGenerated, onAnalysisStart, onAnalysisEnd,
}: {
  dimension: DimItem;
  shopId: string;
  cachedReport: LatestReport | null | undefined;
  isRunning: boolean;
  onReportGenerated: (code: string, data: { markdown: string; charts: ChartPayload[]; generatedAt: string }) => void;
  onAnalysisStart: (code: string) => void;
  onAnalysisEnd: (code: string) => void;
}) => {
  const [state, setState] = useState<DimState>(() =>
    isRunning ? { ...initialState, status: "running" as const } : initialState,
  );
  const [elapsed, setElapsed] = useState(0);
  const mountedRef = useRef(true);
  const startTimeRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 跨页面运行中（后端 workflow_runs.status='running'）：本页感知不到的生成也进入 running 视图，
  // 显示「正在生成中」与已用时；生成结束后由父级刷新缓存，cachedReport 的 effect 会切回 success。
  useEffect(() => {
    if (!isRunning) return;
    setState((prev) =>
      prev.status === "idle" || prev.status === "error" ? { ...prev, status: "running" as const } : prev,
    );
  }, [isRunning]);

  // 计时器：分析中时每秒更新已用时
  useEffect(() => {
    if (state.status !== "running") {
      setElapsed(0);
      return;
    }
    startTimeRef.current = Date.now();
    const timer = setInterval(() => {
      const sec = Math.floor((Date.now() - startTimeRef.current) / 1000);
      setElapsed(sec);
      // 超过 90 秒自动尝试获取最新报告
      if (sec >= 90) {
        fetchLatestReport(dimension.code, shopId).then((latest) => {
          if (latest?.found && latest.reportMarkdown && mountedRef.current) {
            const charts: ChartPayload[] = Array.isArray(latest.chartPayloads)
              ? (latest.chartPayloads as ChartPayload[])
              : [];
            setState({
              status: "success",
              runDetail: null,
              reportDetail: null,
              markdown: latest.reportMarkdown,
              error: "",
              generatedAt: latest.generatedAt || "",
              charts,
            });
            onReportGenerated(dimension.code, { markdown: latest.reportMarkdown, charts, generatedAt: latest.generatedAt || "" });
          }
        }).catch(() => {});
      }
    }, 1000);
    return () => clearInterval(timer);
  }, [state.status, dimension.code, shopId, onReportGenerated]);

  // 手动查看最新报告
  const handleCheckLatest = useCallback(async () => {
    const latest = await fetchLatestReport(dimension.code, shopId);
    if (latest?.found && latest.reportMarkdown && mountedRef.current) {
      const charts: ChartPayload[] = Array.isArray(latest.chartPayloads)
        ? (latest.chartPayloads as ChartPayload[])
        : [];
      setState({
        status: "success",
        runDetail: null,
        reportDetail: null,
        markdown: latest.reportMarkdown,
        error: "",
        generatedAt: latest.generatedAt || "",
        charts,
      });
      onReportGenerated(dimension.code, { markdown: latest.reportMarkdown, charts, generatedAt: latest.generatedAt || "" });
    }
  }, [dimension.code, shopId, onReportGenerated]);

  // 当预取数据到达时，直接同步到本地状态
  useEffect(() => {
    // 正在分析中时不覆盖 running 状态（分析完成后 isRunning 变 false 会重新触发）
    if (isRunning) return;
    if (cachedReport === undefined) {
      // 还在预取中
      setState({ ...initialState, status: "loading" });
      return;
    }
    if (cachedReport === null || !cachedReport.found) {
      setState({ ...initialState, status: "idle" });
      return;
    }
    const charts: ChartPayload[] = Array.isArray(cachedReport.chartPayloads)
      ? (cachedReport.chartPayloads as ChartPayload[])
      : [];
    setState({
      status: "success",
      runDetail: null,
      reportDetail: null,
      markdown: cachedReport.reportMarkdown || "",
      error: "",
      generatedAt: cachedReport.generatedAt || "",
      charts,
    });
  }, [cachedReport, isRunning]);

  // 同步父组件的运行状态（切换回正在分析的维度时恢复 running 状态）
  useEffect(() => {
    if (isRunning && state.status !== "running") {
      setState({ ...initialState, status: "running" });
    }
  }, [isRunning]);

  const handleExecute = useCallback(async () => {
    if (!shopId || isRunning) return;
    setState({ ...initialState, status: "running" });
    onAnalysisStart(dimension.code);
    try {
      const run = await executeAnalysis(dimension.code, shopId, dimension.prompt);

      // 尝试从输出中获取报告 ID
      const reportId = extractReportId(run.outputJson);
      let report: ReportDetailResponse | null = null;
      if (reportId) {
        report = await fetchReportDetail(reportId);
      }

      // 尝试从输出中获取 Markdown
      const md = extractMarkdownFromOutput(run.outputJson);
      const charts = extractChartPayloads(run.outputJson);
      const generatedAt = run.finishedAt || new Date().toISOString();

      // 无论组件是否仍然挂载，都通知父组件更新缓存
      // 这样即使用户已切换到其他维度，生成的报告也不会丢失
      onReportGenerated(dimension.code, { markdown: md, charts, generatedAt });

      if (!mountedRef.current) return;
      setState({
        status: "success",
        runDetail: run,
        reportDetail: report,
        markdown: md,
        error: "",
        generatedAt,
        charts,
      });
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "分析执行失败";
      if (!mountedRef.current) {
        // 组件已卸载，仅恢复 idle 状态（下次挂载时不会显示错误）
        return;
      }
      setState({ ...initialState, status: "error", error: msg });
    } finally {
      onAnalysisEnd(dimension.code);
    }
  }, [dimension.code, shopId, isRunning, onAnalysisStart, onAnalysisEnd]);

  const handleCopy = async () => {
    let text = "";
    if (state.reportDetail) {
      const r = state.reportDetail;
      text = `# ${r.report_meta.report_title || dimension.label}\n\n`;
      if (r.overview_cards?.length) {
        text += "## 概览\n";
        r.overview_cards.forEach(c => { text += `- ${c.card_title}: ${c.value}${c.unit || ""} ${c.trend_value || ""}\n`; });
        text += "\n";
      }
      r.sections?.forEach(s => {
        text += `## ${s.title}\n${s.summary || ""}\n\n`;
        if (s.content_markdown) text += s.content_markdown + "\n\n";
      });
      const sm = r.summary_module;
      if (sm.p0_actions?.length || sm.p1_actions?.length || sm.p2_actions?.length) {
        text += "## 总结\n";
        sm.p0_actions?.forEach(a => { text += `- [P0] ${a.title}: ${a.execution_action}\n`; });
        sm.p1_actions?.forEach(a => { text += `- [P1] ${a.title}: ${a.execution_action}\n`; });
        sm.p2_actions?.forEach(a => { text += `- [P2] ${a.title}: ${a.execution_action}\n`; });
      }
    } else if (state.markdown) {
      text = state.markdown;
    }
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
    } catch { /* ignore */ }
  };

  const handleExport = () => {
    let text = "";
    if (state.reportDetail) {
      const r = state.reportDetail;
      text = `# ${r.report_meta.report_title || dimension.label}\n\n`;
      r.sections?.forEach(s => {
        text += `## ${s.title}\n${s.content_markdown || s.summary || ""}\n\n`;
      });
    } else if (state.markdown) {
      text = state.markdown;
    }
    if (!text) return;
    const blob = new Blob([text], { type: "text/markdown;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${dimension.label}_${new Date().toISOString().slice(0, 10)}.md`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  const { status, reportDetail, markdown, error, runDetail, generatedAt, charts } = state;
  const Icon = dimension.icon;

  // ── Loading 状态（切换标签页时加载缓存） ──
  if (status === "loading") {
    return (
      <div className="flex flex-col items-center justify-center h-full py-16">
        <div className={`w-14 h-14 rounded-2xl ${dimension.bgClass} flex items-center justify-center mb-4`}>
          <Loader2 size={26} className={`${dimension.colorClass} animate-spin`} />
        </div>
        <h3 className="text-sm font-bold text-foreground mb-1">{dimension.label}</h3>
        <p className="text-[11.5px] text-muted-foreground mb-4">加载中...</p>
        <div className="w-48 h-1 rounded-full bg-muted overflow-hidden">
          <div className="h-full bg-primary rounded-full animate-pulse" style={{ width: "40%" }} />
        </div>
      </div>
    );
  }

  // ── Idle 状态 ──
  if (status === "idle") {
    return (
      <div className="flex flex-col items-center justify-center h-full py-16">
        <div className={`w-14 h-14 rounded-2xl ${dimension.bgClass} flex items-center justify-center mb-4`}>
          <Icon size={26} className={dimension.colorClass} />
        </div>
        <h3 className="text-sm font-bold text-foreground mb-1">{dimension.label}</h3>
        <p className="text-[11.5px] text-muted-foreground mb-1">{dimension.labelEn}</p>
        <p className="text-xs text-muted-foreground text-center max-w-md leading-relaxed mb-5">{dimension.desc}</p>
        <button
          onClick={handleExecute}
          disabled={!shopId || isRunning}
          className="flex items-center gap-2 px-5 py-2.5 text-xs font-semibold rounded-xl bg-primary text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
        >
          <Play size={14} />
          {isRunning ? "正在生成中..." : "生成分析"}
        </button>
        {isRunning && (
          <p className="text-[11.5px] text-primary mt-2">该维度正在生成中，请切换回该维度查看进度</p>
        )}
        {!shopId && (
          <p className="text-[11.5px] text-muted-foreground mt-2">请先登录并绑定店铺</p>
        )}
      </div>
    );
  }

  // ── Running 状态 ──
  if (status === "running") {
    return (
      <div className="flex flex-col items-center justify-center h-full py-16">
        <div className={`w-14 h-14 rounded-2xl ${dimension.bgClass} flex items-center justify-center mb-4`}>
          <Loader2 size={26} className={`${dimension.colorClass} animate-spin`} />
        </div>
        <h3 className="text-sm font-bold text-foreground mb-1">{dimension.label} · 正在生成中</h3>
        <p className="text-[11.5px] text-muted-foreground mb-4">正在执行分析工作流，请稍候...（已用时 {elapsed} 秒）</p>
        <div className="w-48 h-1 rounded-full bg-muted overflow-hidden">
          <div className="h-full bg-primary rounded-full animate-pulse" style={{ width: "60%" }} />
        </div>
        <p className="text-[11.5px] text-muted-foreground mt-3">工作流执行可能需要 1-3 分钟</p>
        {elapsed >= 60 && (
          <button
            onClick={handleCheckLatest}
            className="mt-3 flex items-center gap-1.5 px-3 py-1.5 text-[11.5px] font-medium rounded-lg border border-border hover:bg-muted transition-colors text-primary"
          >
            <RefreshCw size={11} />
            查看最新报告
          </button>
        )}
      </div>
    );
  }

  // ── Error 状态 ──
  if (status === "error") {
    return (
      <div className="flex flex-col items-center justify-center h-full py-16">
        <div className="w-14 h-14 rounded-2xl bg-red-500/10 flex items-center justify-center mb-4">
          <AlertTriangle size={26} className="text-red-400" />
        </div>
        <h3 className="text-sm font-bold text-foreground mb-1">分析失败</h3>
        <p className="text-xs text-red-400 text-center max-w-md leading-relaxed mb-4">{error}</p>
        <button
          onClick={handleExecute}
          disabled={isRunning}
          className="flex items-center gap-2 px-4 py-2 text-xs font-medium rounded-xl border border-border hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
        >
          <RefreshCw size={12} />
          {isRunning ? "正在生成中..." : "重试"}
        </button>
      </div>
    );
  }

  // ── Success 状态 ──
  const report = reportDetail;
  const sections = report?.sections ?? [];
  const overviewCards = report?.overview_cards;
  const summaryModule = report?.summary_module;
  const hasSummary = summaryModule && (summaryModule.p0_actions?.length || summaryModule.p1_actions?.length || summaryModule.p2_actions?.length || summaryModule.global_risk_summary || summaryModule.global_opportunity_summary);

  return (
    <div className="space-y-4 pb-4">
      {/* 头部操作栏 */}
      <div className="flex items-center justify-between flex-wrap gap-2">
        <div className="flex items-center gap-2.5">
          <div className={`w-8 h-8 rounded-lg ${dimension.bgClass} flex items-center justify-center`}>
            <Icon size={15} className={dimension.colorClass} />
          </div>
          <div>
            <p className="text-xs font-bold text-foreground">{dimension.label}</p>
            <div className="flex items-center gap-1.5 text-[11.5px] text-muted-foreground mt-0.5">
              <CheckCircle2 size={9} className="text-emerald-400" />
              <span>分析完成</span>
              {generatedAt && (
                <>
                  <span>·</span>
                  <Clock size={9} />
                  <span>{formatDateTime(generatedAt)}</span>
                </>
              )}
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={handleExecute}
            disabled={isRunning}
            className="flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <RefreshCw size={11} />
            {isRunning ? "分析中..." : "重新分析"}
          </button>
          {(report || markdown || charts.length > 0) && (
            <>
              <button
                onClick={handleCopy}
                className="flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors"
              >
                <Copy size={11} />
                复制
              </button>
              <button
                onClick={handleExport}
                className="flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors"
              >
                <Download size={11} />
                导出
              </button>
            </>
          )}
        </div>
      </div>

      {/* 报告内容 */}
      {report ? (
        <>
          {/* 概览卡片 */}
          {overviewCards && overviewCards.length > 0 && (
            <OverviewCardsView cards={overviewCards} />
          )}

          {/* 数据质量提示 */}
          {report.data_quality_prompts && report.data_quality_prompts.length > 0 && (
            <div className="rounded-xl border border-amber-500/20 bg-amber-500/5 p-3">
              <div className="flex items-center gap-1.5 mb-1.5">
                <AlertCircle size={12} className="text-amber-400" />
                <span className="text-[11.5px] font-semibold text-amber-400">数据质量提示</span>
              </div>
              <ul className="space-y-0.5">
                {report.data_quality_prompts.map((p, i) => (
                  <li key={i} className="text-[12.5px] text-foreground/80 flex gap-1.5">
                    <span className="text-amber-400">·</span>
                    <span>{p.prompt_content}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {/* 分析章节 */}
          {sections.length > 0 ? (
            <div className="space-y-2.5">
              {sections.map((s, i) => <SectionCard key={i} section={s} />)}
            </div>
          ) : (
            <div className="text-center py-8 text-xs text-muted-foreground">
              本次分析未返回章节内容
            </div>
          )}

          {/* 总结模块 */}
          {hasSummary && <SummaryModuleView summary={summaryModule!} />}
        </>
      ) : (markdown || charts.length > 0) ? (
        <>
          {charts.length > 0 && (
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 mb-3">
              {charts.map((chart) => (
                <ChartCard key={chart.key} chart={chart} />
              ))}
            </div>
          )}
          {markdown && (
            <div className="rounded-2xl border border-border bg-card p-5 sm:p-6">
              {renderMarkdown(markdown)}
            </div>
          )}
        </>
      ) : (
        <div className="rounded-2xl border border-border bg-card p-4 text-center">
          <AlertCircle size={20} className="text-muted-foreground mx-auto mb-2" />
          <p className="text-xs text-muted-foreground">工作流已执行完成，但未返回可展示的报告内容</p>
          {runDetail?.errorMessage && (
            <p className="text-[11.5px] text-red-400 mt-1">{runDetail.errorMessage}</p>
          )}
        </div>
      )}
    </div>
  );
};

// ──────────────────────────────────────────────────────────────
// 主组件
// ──────────────────────────────────────────────────────────────
interface ReportsProps {
  isDark?: boolean;
}

interface ShopItem {
  id: string;
  shopName: string;
}

const Reports = ({ isDark = false }: ReportsProps) => {
  const [activeDimension, setActiveDimension] = useState(0);
  const [shops, setShops] = useState<ShopItem[]>([]);
  const [selectedShopId, setSelectedShopId] = useState(() => localStorage.getItem("datanexus-report-shopId") || "");
  const [loading, setLoading] = useState(!localStorage.getItem("datanexus-report-shopId"));
  // 预取缓存：undefined=请求中, null=无缓存, LatestReport=有缓存
  const [reportCache, setReportCache] = useState<Record<string, LatestReport | null | undefined>>({});

  // 数据更新标记：上传新数据后置为 true，提示报告可能过期；全局重新分析完成后清除
  const [dataStale, setDataStale] = useState(false);
  useEffect(() => {
    const onDataUploaded = () => setDataStale(true);
    const onReanalyzeDone = () => setDataStale(false);
    window.addEventListener(ANALYSIS_DATA_CHANGED_EVENT, onDataUploaded);
    window.addEventListener(ANALYSIS_REANALYZE_DONE_EVENT, onReanalyzeDone);
    return () => {
      window.removeEventListener(ANALYSIS_DATA_CHANGED_EVENT, onDataUploaded);
      window.removeEventListener(ANALYSIS_REANALYZE_DONE_EVENT, onReanalyzeDone);
    };
  }, []);

  // 并行加载：shopId 已知时，同时请求 shop 列表 + 批量报告缓存
  useEffect(() => {
    let cancelled = false;
    const cachedShopId = localStorage.getItem("datanexus-report-shopId") || "";

    // 1. 请求 shop 列表（用于验证/更新 shopId）
    const shopsPromise = apiJSON<{ rows?: ShopItem[]; merchantId?: string }>("/api/shops").then((data) => {
      if (cancelled) return;
      const list = data.rows ?? [];
      setShops(list);
      if (list.length > 0) {
        const validId = list.find((s) => s.id === cachedShopId)?.id || list[0].id;
        localStorage.setItem("datanexus-report-shopId", validId);
        setSelectedShopId(validId);
      }
    }).catch(() => {}).finally(() => {
      if (!cancelled) setLoading(false);
    });

    // 2. 如果已有缓存 shopId，立即并行请求批量报告（不等 shop 列表返回）
    if (cachedShopId) {
      const initial: Record<string, LatestReport | null | undefined> = {};
      for (const d of DIMENSIONS) initial[d.code] = undefined;
      setReportCache(initial);
      fetchAllLatestReports(cachedShopId).then((allReports) => {
        if (cancelled) return;
        const updated: Record<string, LatestReport | null | undefined> = {};
        for (const d of DIMENSIONS) {
          updated[d.code] = allReports[d.code] ?? null;
        }
        setReportCache(updated);
      });
    }

    return () => { cancelled = true; };
  }, []);

  // 当 shopId 变化（且不是初始缓存值）时，重新批量请求报告缓存
  const shopIdFromApiRef = useRef(false);
  useEffect(() => {
    if (!selectedShopId) return;
    // 跳过首次（已在上面的 useEffect 中处理）
    if (!shopIdFromApiRef.current) {
      shopIdFromApiRef.current = true;
      return;
    }
    const initial: Record<string, LatestReport | null | undefined> = {};
    for (const d of DIMENSIONS) initial[d.code] = undefined;
    setReportCache(initial);
    let cancelled = false;
    fetchAllLatestReports(selectedShopId).then((allReports) => {
      if (cancelled) return;
      const updated: Record<string, LatestReport | null | undefined> = {};
      for (const d of DIMENSIONS) {
        updated[d.code] = allReports[d.code] ?? null;
      }
      setReportCache(updated);
    });
    return () => { cancelled = true; };
  }, [selectedShopId]);

  const handleReportGenerated = useCallback((code: string, data: { markdown: string; charts: ChartPayload[]; generatedAt: string }) => {
    setReportCache((prev) => ({
      ...prev,
      [code]: {
        found: true,
        entryCode: code,
        reportMarkdown: data.markdown,
        chartPayloads: data.charts,
        generatedAt: data.generatedAt,
      },
    }));
  }, []);

  // 追踪正在分析中的维度（防止切换维度后重复提交）
  const [runningSet, setRunningSet] = useState<Set<string>>(new Set());
  const handleAnalysisStart = useCallback((code: string) => {
    setRunningSet((prev) => new Set(prev).add(code));
  }, []);
  const handleAnalysisEnd = useCallback((code: string) => {
    setRunningSet((prev) => {
      const next = new Set(prev);
      next.delete(code);
      return next;
    });
  }, []);

  // ── 「正在生成中」统一口径（跨页面）──
  // 本页 runningSet 只记录本页发起过的任务；在其它分析页/后台触发的生成它感知不到，
  // 页面上就没有「正在生成中」的呈现。因此轮询后端（workflow_runs.status='running'）作为统一来源。
  const [runningFromApi, setRunningFromApi] = useState<Record<string, number>>({});
  const prevRunningCodesRef = useRef<Set<string>>(new Set());
  useEffect(() => {
    if (!selectedShopId) return;
    let cancelled = false;
    const tick = () => {
      fetchRunningEntries(selectedShopId).then((rows) => {
        if (cancelled) return;
        const next: Record<string, number> = {};
        for (const row of rows) next[row.entryCode] = row.elapsedSec ?? 0;
        setRunningFromApi(next);
        const prevCodes = prevRunningCodesRef.current;
        const nextCodes = new Set(Object.keys(next));
        const finished = [...prevCodes].filter((c) => !nextCodes.has(c));
        prevRunningCodesRef.current = nextCodes;
        if (finished.length > 0) {
          // 有维度生成完成 → 拉取最新缓存，使报告内容即时可见
          fetchAllLatestReports(selectedShopId).then((allReports) => {
            if (cancelled) return;
            const updated: Record<string, LatestReport | null | undefined> = {};
            for (const d of DIMENSIONS) updated[d.code] = allReports[d.code] ?? null;
            setReportCache(updated);
          });
        }
      });
    };
    tick();
    const timer = setInterval(tick, 6000);
    return () => { cancelled = true; clearInterval(timer); };
  }, [selectedShopId]);

  const isDimRunning = useCallback(
    (code: string) => runningSet.has(code) || runningFromApi[code] !== undefined,
    [runningSet, runningFromApi],
  );

  // ── 进入页面自动补齐缺失维度 ──
  // 与各分析页（AnalysisPage）口径一致：只补「从未生成」的维度，已有报告一律跳过，
  // 避免重复消耗 AI 额度；同一店铺在同一页面实例内只自动触发一次；
  // 必须等报告缓存拉回（各维度不再是 undefined）后再判断，避免把「加载中」误判为缺失。
  const autoGenShopRef = useRef<string | null>(null);
  const autoBatchRunningRef = useRef(false);
  useEffect(() => {
    if (loading || !selectedShopId) return;
    if (autoGenShopRef.current === selectedShopId) return;
    if (!DIMENSIONS.every((d) => reportCache[d.code] !== undefined)) return;
    autoGenShopRef.current = selectedShopId; // 同一店铺只尝试一次
    const missing = DIMENSIONS.filter((d) => !reportCache[d.code]?.found);
    if (missing.length === 0 || autoBatchRunningRef.current) return;
    autoBatchRunningRef.current = true;
    (async () => {
      try {
        // 并发补齐：最多 10 个维度同时请求大模型，缩短整套分析方案的总生成时间
        await runWithConcurrency(missing, 10, async (dimDef) => {
          handleAnalysisStart(dimDef.code); // 左侧列表即刻显示「生成中」，可随时切过去看进度
          try {
            const run = await executeAnalysis(dimDef.code, selectedShopId, dimDef.prompt);
            // 报告与图表以平台侧缓存为准（工作流成功时已落库），使图表不丢失
            const latest = await fetchLatestReport(dimDef.code, selectedShopId);
            if (latest?.found) {
              setReportCache((prev) => ({ ...prev, [dimDef.code]: latest }));
            } else {
              setReportCache((prev) => ({
                ...prev,
                [dimDef.code]: {
                  found: true,
                  entryCode: dimDef.code,
                  reportMarkdown: extractMarkdownFromOutput(run.outputJson),
                  chartPayloads: [],
                  generatedAt: run.finishedAt || new Date().toISOString(),
                },
              }));
            }
          } catch (e) {
            console.warn(`[Reports] 自动生成维度「${dimDef.label}」失败:`, e);
          } finally {
            handleAnalysisEnd(dimDef.code);
          }
        });
      } finally {
        autoBatchRunningRef.current = false;
      }
    })();
  }, [loading, selectedShopId, reportCache, handleAnalysisStart, handleAnalysisEnd]);

  const dim = DIMENSIONS[activeDimension];

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* 数据更新提示条：上传新数据后提示报告可能过期 */}
      {dataStale && (
        <div className="flex items-center gap-2 px-4 py-2 border-b border-amber-500/30 bg-amber-500/10 text-amber-400 text-[12.5px] flex-shrink-0">
          <AlertTriangle size={13} className="flex-shrink-0" />
          <span className="leading-relaxed">检测到新数据上传，已有报告可能基于旧数据。请在各维度点击「重新分析」，或使用顶部「重新分析」按钮基于最新数据更新报告。</span>
        </div>
      )}
      <div className="flex flex-1 min-h-0 overflow-hidden">
      {/* 左侧维度栏 */}
      <div className="w-44 flex-shrink-0 border-r border-border bg-card/50 overflow-y-auto scrollbar-thin">
        <div className="p-3">
          <div className="flex items-center gap-2 mb-3 px-1">
            <BarChart3 size={14} className="text-primary" />
            <span className="text-xs font-bold text-foreground">分析报告</span>
          </div>
          <div className="space-y-1">
            {DIMENSIONS.map((d, i) => {
              const Icon = d.icon;
              const active = i === activeDimension;
              return (
                <button
                  key={d.code}
                  onClick={() => setActiveDimension(i)}
                  title={isDimRunning(d.code) ? `${d.label} · 正在生成中` : d.label}
                  className={`w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-[12.5px] font-medium transition-all ${
                    active
                      ? `${d.bgClass} ${d.colorClass} border ${d.borderClass}`
                      : "text-muted-foreground hover:bg-muted/50 hover:text-foreground border border-transparent"
                  }`}
                >
                  <Icon size={13} className={active ? d.colorClass : ""} />
                  <span className="flex-1 text-left truncate">{d.label}</span>
                  {isDimRunning(d.code) && (
                    <span className="flex items-center gap-0.5 flex-shrink-0 text-[10.5px] text-primary">
                      <Loader2 size={10} className="animate-spin" />
                      生成中
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* 右侧内容区 */}
      <div className="flex-1 overflow-y-auto scrollbar-thin p-5">
        {loading ? (
          <PageLoading text="正在加载分析报告..." iconColorClass="text-primary" iconBgClass="bg-primary/10" progressWidth={40} />
        ) : (
          <DimensionPanel
            key={dim.code}
            dimension={dim}
            shopId={selectedShopId}
            cachedReport={reportCache[dim.code]}
            isRunning={isDimRunning(dim.code)}
            onReportGenerated={handleReportGenerated}
            onAnalysisStart={handleAnalysisStart}
            onAnalysisEnd={handleAnalysisEnd}
          />
        )}
      </div>
      </div>
    </div>
  );
};

export default Reports;
