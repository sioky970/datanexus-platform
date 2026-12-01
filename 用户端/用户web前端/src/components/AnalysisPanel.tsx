import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import {
  BarChart3, TrendingUp, TrendingDown, Minus,
  Play, RefreshCw, Loader2, AlertTriangle, CheckCircle2,
  Sparkles, Target, ShieldAlert, Lightbulb, AlertCircle,
  Download, Copy, Clock, ChevronDown, ChevronRight,
  Zap, Layers,
} from "lucide-react";
import {
  executeAnalysis,
  fetchReportDetail,
  fetchLatestReport,
  extractReportId,
  extractMarkdownFromOutput,
  savePageLayout,
  type LatestReport,
} from "@/lib/report-api";
import { formatDateTime } from "@/lib/date-format";
import { runWithConcurrency } from "@/lib/concurrency";
import { ANALYSIS_DATA_CHANGED_EVENT, ANALYSIS_REANALYZE_DONE_EVENT } from "@/hooks/useOperationData";
import { useLiveReports } from "@/hooks/useLiveReports";
import { useSectionScroll } from "@/hooks/useSectionScroll";
import PageLoading from "@/components/PageLoading";
import { ChartCard } from "@/components/ChartCard";
import { ReportTableBlock } from "@/components/ReportTableBlock";
import type { ChartPayload } from "@/lib/chart-contract";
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

// ──────────────────────────────────────────────────────────────
// 类型导出
// ──────────────────────────────────────────────────────────────
export interface DimItem {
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
  /** 隐藏维度：仍保留配置与提示词，仅不在前端展示 / 不参与批量生成 */
  hidden?: boolean;
}

// 图表数据结构与渲染统一收敛到 @/lib/chart-contract + @/components/ChartCard
export type { ChartPayload };
export { ChartCard };
export { CHART_COLORS } from "@/components/ChartCard";

export type AnalysisStatus = "idle" | "loading" | "running" | "success" | "error";

export interface DimState {
  status: AnalysisStatus;
  runDetail: WorkflowRunDetail | null;
  reportDetail: ReportDetailResponse | null;
  markdown: string;
  error: string;
  generatedAt: string;
  charts: ChartPayload[];
}

export const initialDimState: DimState = {
  status: "idle",
  runDetail: null,
  reportDetail: null,
  markdown: "",
  error: "",
  generatedAt: "",
  charts: [],
};

export const extractChartPayloads = (outputJson: Record<string, unknown> | undefined | null): ChartPayload[] => {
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
// 报告正文清洗（2026-09-16 用户约定）
// ① 所有 blockquote（> 引用块）一律不显示——元信息声明段落（数据说明/主体确认等）
//    及其各类变体全部过滤；② 内部数据表名（flow_daily 等）替换为自然语言；
// ③ 修复 *文字：** 混乱星号为 **文字：**。
// 说明：后端提示词已同步禁止（治本），本函数兜底清理存量报告的展示。
// ──────────────────────────────────────────────────────────────
// 行首（可带 0-3 个混乱星号）即为元信息声明的行，整行删除
const META_LINE_RE = /^\s*\*{0,3}\s*(?:数据基础说明|数据说明|数据范围|报告范围|数据口径说明|店铺身份|本店身份|主体确认|身份锚点确认|数据成熟度声明)\s*[：*]/;
const INTERNAL_TABLE_RE = /\b(?:flow_daily|transaction_daily|product_daily|traffic_core_daily|traffic_channel_daily|traffic_channel_summary|product_spu|product_sku|search_keyword_rank\w*)\b/g;
// 无意义表格分隔行：不含 | 、由多段 :---/---:/--- 以空白组成（伪表格残留，渲染为噪音文本）
const FAKE_TABLE_SEP_RE = /^\s*:?-{3,}:?(?:[\s\t]+:?-{3,}:?)+\s*$/;
// AI 在数据缺失时习惯用「—」「-」「N/A」等占位符填单元格（2026-11-09 用户要求：全站分析内容
// 一律不出现占位数据）。处理方式：占位单元格清空 → 整列无数据的列删除 → 整行无数据的行删除 →
// 删完只剩名称列则整表省略；正文中「标签：—」这类行同样省略。
const PLACEHOLDER_VALUE_RE = /^(?:—+|–+|－+|-{1,3}|\/{1,2}|N\/A|n\/a|NA|暂无数据|暂无|无数据|无|空|未知|待补充)$/;
const TABLE_SEP_CELL_RE = /^:?-{2,}:?$/;
const LABEL_PLACEHOLDER_LINE_RE = /^\s*(?:[-*]\s+)?(?:\*\*)?[^：:*|\n]{1,24}(?:\*\*)?\s*[：:]\s*(?:\*\*)?(?:—+|–+|－+|-{1,2}|N\/A|n\/a|\/)(?:\*\*)?\s*$/;

const isPlaceholderCell = (cell: string): boolean => {
  const v = cell.replace(/\*\*/g, "").trim();
  return v === "" || PLACEHOLDER_VALUE_RE.test(v);
};

/** 单个值是否为占位数据（供概览卡片、复制/导出等非表格场景复用） */
export const isPlaceholderValue = isPlaceholderCell;

// 清洗一个连续 Markdown 表格块：清空占位单元格，删除全空列与全空行
const stripPlaceholderTable = (block: string[]): string[] => {
  const parsed = block.map((line) => {
    const parts = line.split("|");
    const cells = parts.slice(1).map((c) => c.trim());
    if (cells.length > 0 && cells[cells.length - 1] === "") cells.pop();
    return cells;
  });
  if (parsed.length === 0) return block;
  const sepIndex = parsed.findIndex((cells) => cells.length > 0 && cells.every((c) => TABLE_SEP_CELL_RE.test(c)));
  const headerIndex = sepIndex > 0 ? sepIndex - 1 : 0;
  const dataIndexes = parsed.map((_, i) => i).filter((i) => i !== sepIndex && i !== headerIndex);
  const colCount = Math.max(...parsed.map((r) => r.length));
  const keep = Array.from({ length: colCount }, (_, ci) =>
    ci === 0 ? true : dataIndexes.some((ri) => !isPlaceholderCell(parsed[ri][ci] ?? "")),
  );
  if (keep.filter(Boolean).length <= 1) return []; // 只剩名称列（或全部为空）→ 整表省略
  const project = (cells: string[]) =>
    cells.map((c, ci) => (keep[ci] ? c : "")).filter((_, ci) => keep[ci]);
  const out: string[] = [];
  parsed.forEach((cells, i) => {
    if (i === sepIndex) {
      out.push("| " + keep.filter(Boolean).map(() => "---").join(" | ") + " |");
      return;
    }
    if (i === headerIndex) {
      out.push("| " + project(cells).join(" | ") + " |");
      return;
    }
    const projected = project(cells.map((c, ci) => (ci === 0 ? c : isPlaceholderCell(c) ? "" : c)));
    if (!projected.some((c, ci) => ci > 0 && c !== "")) return; // 整行无数据 → 删除该行
    out.push("| " + projected.join(" | ") + " |");
  });
  return out;
};

// ──────────────────────────────────────────────────────────────
// 广告/推广板块隐藏（2026-11-11 用户要求：只隐藏不删除，恢复时清空本列表即可）
// 命中标题的整节（含其下所有子标题）不在前端渲染，已生成的存量报告同样生效；
// 隐藏后会重新顺位重排章节编号（一、二、三… / 3.1 / 3.2.2）。
// ──────────────────────────────────────────────────────────────
const HIDDEN_REPORT_SECTION_TITLES: RegExp[] = [
  /^付费推广策略/,          // 运营规划 · 3.2.2
  /^预算需求/,              // 运营规划 · 5.1
  /^广告渠道投放效率/,      // 渠道分析 · 五
  /^各渠道成本分析/,        // 流量成本分析 · 二
  /^流量成本优化策略/,      // 流量成本分析 · 四
  /^渠道权重调整方案/,      // 渠道策略优化 · 2.2
  /^低效渠道诊断/,          // 渠道策略优化 · 四
  /^各渠道专属运营策略/,    // 渠道策略优化 · 5.1
];

const CN_ORDINALS = [
  "一", "二", "三", "四", "五", "六", "七", "八", "九", "十",
  "十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
];

const parseReportHeading = (line: string): { level: number; raw: string; title: string } | null => {
  const m = line.match(/^(#{1,6})\s+(.*)$/);
  if (!m) return null;
  const raw = m[2].trim();
  const title = raw
    .replace(/^[一二三四五六七八九十百]+、\s*/, "")
    .replace(/^\d+(?:\.\d+)*[.、]?\s*/, "");
  return { level: m[1].length, raw, title };
};

/** 删除命中隐藏清单的章节（含全部子标题） */
const hideReportSections = (lines: string[]): string[] => {
  const out: string[] = [];
  let i = 0;
  while (i < lines.length) {
    const heading = parseReportHeading(lines[i]);
    if (heading && HIDDEN_REPORT_SECTION_TITLES.some((re) => re.test(heading.title))) {
      i++;
      while (i < lines.length) {
        const next = parseReportHeading(lines[i]);
        if (next && next.level <= heading.level) break;
        i++;
      }
      continue;
    }
    out.push(lines[i]);
    i++;
  }
  return out;
};

/** 章节编号顺位重排：一、二、三… → 3.1 → 3.2.2 */
const renumberReportSections = (lines: string[]): string[] => {
  // 仅对完整报告重排（首节为「一、」）；单章节片段不重排，避免把「六、」误改为「一、」
  const isFullReport = lines.some((line) => {
    const heading = parseReportHeading(line);
    return heading?.level === 2 && /^一、/.test(heading.raw);
  });
  if (!isFullReport) return lines;
  let top = 0;
  let sub = 0;
  let deep = 0;
  return lines.map((line) => {
    const heading = parseReportHeading(line);
    const prefix = line.match(/^(#{1,6})\s+/)?.[1];
    if (!heading || !prefix) return line;
    if (heading.level === 2) {
      top += 1;
      sub = 0;
      deep = 0;
      if (!/^[一二三四五六七八九十百]+、/.test(heading.raw)) return line;
      return `${prefix} ${CN_ORDINALS[top - 1] ?? top}、${heading.title}`;
    }
    if (heading.level === 3) {
      if (top <= 0 || !/^\d+\.\d+(\s|$)/.test(heading.raw)) return line;
      sub += 1;
      deep = 0;
      return `${prefix} ${top}.${sub} ${heading.title}`;
    }
    if (heading.level === 4) {
      if (top <= 0 || sub <= 0 || !/^\d+\.\d+\.\d+(\s|$)/.test(heading.raw)) return line;
      deep += 1;
      return `${prefix} ${top}.${sub}.${deep} ${heading.title}`;
    }
    return line;
  });
};

export const sanitizeReportMarkdown = (text: string): string => {
  if (!text) return text;
  const lines = text.split("\n");
  const kept: string[] = [];
  let i = 0;
  while (i < lines.length) {
    if (lines[i].startsWith(">")) { i++; continue; } // 所有引用块一律不显示
    if (META_LINE_RE.test(lines[i])) { i++; continue; }
    if (lines[i].includes("无该项数据")) { i++; continue; } // 数据缺失行（表格行/正文行）省略不显示
    if (!lines[i].includes("|") && FAKE_TABLE_SEP_RE.test(lines[i])) { i++; continue; } // 无意义分隔行
    kept.push(lines[i]);
    i++;
  }
  // ② 占位数据清理：表格内「—」等占位单元格/全空列/全空行，以及「标签：—」型正文行
  const cleaned: string[] = [];
  for (let j = 0; j < kept.length; j++) {
    if (kept[j].startsWith("|")) {
      const block: string[] = [];
      while (j < kept.length && kept[j].startsWith("|")) {
        block.push(kept[j]);
        j++;
      }
      cleaned.push(...stripPlaceholderTable(block));
      j--; // 补偿 for 循环自增
      continue;
    }
    if (LABEL_PLACEHOLDER_LINE_RE.test(kept[j])) continue;
    cleaned.push(kept[j]);
  }
  let s = renumberReportSections(hideReportSections(cleaned)).join("\n");
  s = s.replace(INTERNAL_TABLE_RE, "店铺历史经营数据");
  // 剥离 AI 误输出的 HTML 标签（如 <span style="color:red">-43.36%</span>），仅保留其内文本
  s = s.replace(/<\/?[a-zA-Z][a-zA-Z0-9]*(?:\s[^<>]*)?\/?>/g, "");
  s = s.replace(/(?<!\*)\*([^*\n]{1,40})：\*\*(?!\*)/g, "**$1：**");
  return s;
};

// Markdown 渲染
// ──────────────────────────────────────────────────────────────
const renderInline = (text: string): React.ReactNode => {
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

export const renderMarkdown = (text: string): React.ReactNode[] => {
  const lines = sanitizeReportMarkdown(text).split("\n");
  const nodes: React.ReactNode[] = [];
  // 记录最近的标题，作为紧随其后数据表的图表标题（如「1.1 核心销售指标趋势」）
  let lastHeading = "";
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === "") { nodes.push(<div key={i} className="h-2.5" />); i++; continue; }
    if (/^---+$/.test(line.trim())) { nodes.push(<hr key={i} className="border-border my-4" />); i++; continue; }
    if (line.startsWith("> ")) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].startsWith("> ")) { quoteLines.push(lines[i].slice(2)); i++; }
      nodes.push(
        <blockquote key={`bq${i}`} className="border-l-2 border-primary/40 pl-3 py-1.5 my-2 bg-primary/5 rounded-r text-[14px] text-foreground/80 leading-relaxed">
          {quoteLines.map((q, qi) => <p key={qi}>{renderInline(q)}</p>)}
        </blockquote>
      );
      continue;
    }
    if (line.startsWith("|")) {
      const tableRows: string[][] = [];
      while (i < lines.length && lines[i].startsWith("|")) {
        const cells = lines[i].split("|").filter((_, ci) => ci !== 0).map(c => c.trim());
        tableRows.push(cells);
        i++;
      }
      // 丢弃分隔行（拆分后末尾常带一个空单元格，故允许空串）与全空行
      const filtered = tableRows.filter(r => !r.every(c => /^[-:—–]*$/.test(c)));
      // 数据表 → 图表（折线 / 柱状 / 饼图）；纯文字表格仍按表格渲染
      nodes.push(
        <ReportTableBlock key={`t${i}`} rows={filtered} title={lastHeading} keySeed={`md-${i}`} />
      );
      continue;
    }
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
    if (line.startsWith("### ")) {
      lastHeading = line.slice(4).trim();
      nodes.push(<h4 key={i} className="text-[15px] font-bold text-foreground mt-4 mb-1.5 flex items-center gap-1.5"><span className="w-1 h-3.5 rounded-full bg-primary/50" />{line.slice(4)}</h4>);
      i++; continue;
    }
    if (line.startsWith("## ")) {
      lastHeading = line.slice(3).trim();
      nodes.push(<h3 key={i} className="text-sm font-bold text-foreground mt-5 mb-2.5 flex items-center gap-2 pb-1.5 border-b border-border/50"><span className="w-1.5 h-4 rounded-sm bg-primary" />{line.slice(3)}</h3>);
      i++; continue;
    }
    if (line.startsWith("# ")) {
      lastHeading = line.slice(2).trim();
      nodes.push(<h2 key={i} className="text-base font-bold text-foreground mt-5 mb-3">{line.slice(2)}</h2>);
      i++; continue;
    }
    nodes.push(<p key={i} className="text-[14px] text-foreground/85 leading-[1.8] my-1">{renderInline(line)}</p>);
    i++;
  }
  return nodes;
};

// ──────────────────────────────────────────────────────────────
// 概览卡片
// ──────────────────────────────────────────────────────────────
export const OverviewCardsView = ({ cards }: { cards?: OverviewCard[] }) => {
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
export const SectionCard = ({ section }: { section: ReportSection }) => {
  const [expanded, setExpanded] = useState(true);
  const [showMarkdown, setShowMarkdown] = useState(false);
  const hasEvidence = section.data_evidence && section.data_evidence.length > 0;
  const hasReasons = section.reason_analysis && section.reason_analysis.length > 0;
  const hasActions = section.action_recommendations && section.action_recommendations.length > 0;
  const hasMarkdown = !!section.content_markdown;
  const isFailed = section.status === "failed";

  return (
    // data-ai-section：星图「章节 AI 问答」把这张卡片识别为可独立选中的二级章节容器
    // （卡片标题是样式化 <p> 而非 h2/h3，靠标题切分识别不到）
    <div
      data-ai-section=""
      className={`rounded-2xl border overflow-hidden ${
        isFailed ? "border-red-500/30 bg-red-500/5" : "border-border bg-card"
      }`}
    >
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
          {section.summary && (
            <p className="text-[14px] text-foreground/90 leading-relaxed">{renderInline(section.summary)}</p>
          )}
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

export const SummaryModuleView = ({ summary }: { summary: SummaryModule }) => {
  const hasP0 = summary.p0_actions && summary.p0_actions.length > 0;
  const hasP1 = summary.p1_actions && summary.p1_actions.length > 0;
  const hasP2 = summary.p2_actions && summary.p2_actions.length > 0;
  const hasGlobal = summary.global_risk_summary || summary.global_opportunity_summary;
  if (!hasP0 && !hasP1 && !hasP2 && !hasGlobal) return null;

  return (
    <div className="rounded-2xl border border-border bg-card p-4 space-y-3">
      <div className="flex items-center gap-2">
        <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-violet-500 to-fuchsia-500 flex items-center justify-center">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <rect x="8" y="2" width="8" height="4" rx="1" ry="1" />
            <path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2" />
          </svg>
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

// ──────────────────────────────────────────────────────────────
// 维度分析面板
// ──────────────────────────────────────────────────────────────
export const DimensionPanel = ({
  dimension, shopId, cachedReport, isRunning, onReportGenerated, onAnalysisStart, onAnalysisEnd, pageKey,
}: {
  dimension: DimItem;
  shopId: string;
  cachedReport: LatestReport | null | undefined;
  isRunning: boolean;
  onReportGenerated: (code: string, data: { markdown: string; charts: ChartPayload[]; generatedAt: string }) => void;
  onAnalysisStart: (code: string) => void;
  onAnalysisEnd: (code: string) => void;
  pageKey?: string;
}) => {
  const [state, setState] = useState<DimState>(() =>
    isRunning ? { ...initialDimState, status: "running" as const } : initialDimState,
  );
  const [elapsed, setElapsed] = useState(0);
  const mountedRef = useRef(true);
  const startTimeRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  useEffect(() => {
    if (state.status !== "running") {
      setElapsed(0);
      return;
    }
    startTimeRef.current = Date.now();
    const timer = setInterval(() => {
      const sec = Math.floor((Date.now() - startTimeRef.current) / 1000);
      setElapsed(sec);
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

  useEffect(() => {
    if (isRunning) return;
    if (cachedReport === undefined) {
      setState({ ...initialDimState, status: "loading" });
      return;
    }
    if (cachedReport === null || !cachedReport.found) {
      setState({ ...initialDimState, status: "idle" });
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

  useEffect(() => {
    if (isRunning && state.status !== "running") {
      setState({ ...initialDimState, status: "running" });
    }
  }, [isRunning]);

  const handleExecute = useCallback(async () => {
    if (!shopId || isRunning) return;
    setState({ ...initialDimState, status: "running" });
    onAnalysisStart(dimension.code);
    try {
      const run = await executeAnalysis(dimension.code, shopId, dimension.prompt);
      const reportId = extractReportId(run.outputJson);
      let report: ReportDetailResponse | null = null;
      if (reportId) {
        report = await fetchReportDetail(reportId);
      }
      const md = extractMarkdownFromOutput(run.outputJson);
      const charts = extractChartPayloads(run.outputJson);
      const generatedAt = run.finishedAt || new Date().toISOString();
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
      // 持久化到页面布局（使刷新后可复用，不重复调用 AI）
      if (pageKey && shopId && md) {
        savePageLayout(pageKey, shopId, md, charts as Array<Record<string, any>>, dimension.code, generatedAt);
      }
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "分析执行失败";
      if (!mountedRef.current) return;
      setState({ ...initialDimState, status: "error", error: msg });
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
        r.overview_cards.forEach(c => {
          if (isPlaceholderCell(String(c.value ?? ""))) return; // 占位数据不进入复制内容
          const trend = isPlaceholderCell(String(c.trend_value ?? "")) ? "" : (c.trend_value || "");
          text += `- ${c.card_title}: ${c.value}${c.unit || ""} ${trend}\n`;
        });
        text += "\n";
      }
      r.sections?.forEach(s => {
        const body = sanitizeReportMarkdown(s.content_markdown || "");
        const summary = sanitizeReportMarkdown(s.summary || "");
        text += `## ${s.title}\n${summary}\n\n`;
        if (body) text += body + "\n\n";
      });
      const sm = r.summary_module;
      if (sm.p0_actions?.length || sm.p1_actions?.length || sm.p2_actions?.length) {
        text += "## 总结\n";
        sm.p0_actions?.forEach(a => { text += `- [P0] ${a.title}: ${a.execution_action}\n`; });
        sm.p1_actions?.forEach(a => { text += `- [P1] ${a.title}: ${a.execution_action}\n`; });
        sm.p2_actions?.forEach(a => { text += `- [P2] ${a.title}: ${a.execution_action}\n`; });
      }
    } else if (state.markdown) {
      text = sanitizeReportMarkdown(state.markdown);
    }
    if (!text) return;
    try { await navigator.clipboard.writeText(text); } catch { /* ignore */ }
  };

  const handleExport = () => {
    let text = "";
    if (state.reportDetail) {
      const r = state.reportDetail;
      text = `# ${r.report_meta.report_title || dimension.label}\n\n`;
      r.sections?.forEach(s => {
        text += `## ${s.title}\n${sanitizeReportMarkdown(s.content_markdown || s.summary || "")}\n\n`;
      });
    } else if (state.markdown) {
      text = sanitizeReportMarkdown(state.markdown);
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
          {isRunning ? "分析中..." : "生成分析"}
        </button>
        {isRunning && (
          <p className="text-[11.5px] text-primary mt-2">该维度正在分析中，请切换回该维度查看进度</p>
        )}
        {!shopId && (
          <p className="text-[11.5px] text-muted-foreground mt-2">请先登录并绑定店铺</p>
        )}
      </div>
    );
  }

  if (status === "running") {
    return (
      <div className="flex flex-col items-center justify-center h-full py-16">
        <div className={`w-14 h-14 rounded-2xl ${dimension.bgClass} flex items-center justify-center mb-4`}>
          <Loader2 size={26} className={`${dimension.colorClass} animate-spin`} />
        </div>
        <h3 className="text-sm font-bold text-foreground mb-1">{dimension.label} - 分析中</h3>
        <p className="text-[11.5px] text-muted-foreground mb-4">正在执行工作流，请稍候...（已用时 {elapsed} 秒）</p>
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
          {isRunning ? "分析中..." : "重试"}
        </button>
      </div>
    );
  }

  // Success
  const report = reportDetail;
  const sections = report?.sections ?? [];
  // 概览卡片同样不展示占位数据（如「—」），值为空的卡片直接不渲染
  const overviewCards = report?.overview_cards?.filter(c => !isPlaceholderValue(String(c.value ?? "")));
  const summaryModule = report?.summary_module;
  const hasSummary = summaryModule && (summaryModule.p0_actions?.length || summaryModule.p1_actions?.length || summaryModule.p2_actions?.length || summaryModule.global_risk_summary || summaryModule.global_opportunity_summary);

  return (
    <div key={generatedAt} className="space-y-4 pb-4 fade-in-up">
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
          {(report || markdown || charts.length > 0) && (
            <>
              <button onClick={handleCopy} className="flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors">
                <Copy size={11} />复制
              </button>
              <button onClick={handleExport} className="flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors">
                <Download size={11} />导出
              </button>
            </>
          )}
        </div>
      </div>

      {report ? (
        <>
          {overviewCards && overviewCards.length > 0 && <OverviewCardsView cards={overviewCards} />}
          {report.data_quality_prompts && report.data_quality_prompts.length > 0 && (
            <div className="rounded-xl border border-amber-500/20 bg-amber-500/5 p-3">
              <div className="flex items-center gap-1.5 mb-1.5">
                <AlertCircle size={12} className="text-amber-400" />
                <span className="text-[11.5px] font-semibold text-amber-400">数据质量提示</span>
              </div>
              <ul className="space-y-0.5">
                {report.data_quality_prompts.map((p, i) => (
                  <li key={i} className="text-[12.5px] text-foreground/80 flex gap-1.5">
                    <span className="text-amber-400">·</span><span>{p.prompt_content}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
          {sections.length > 0 ? (
            <div className="space-y-2.5">{sections.map((s, i) => <SectionCard key={i} section={s} />)}</div>
          ) : (
            <div className="text-center py-8 text-xs text-muted-foreground">本次分析未返回章节内容</div>
          )}
          {hasSummary && <SummaryModuleView summary={summaryModule!} />}
        </>
      ) : (markdown || charts.length > 0) ? (
        <>
          {charts.length > 0 && (
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 mb-3">
              {charts.map((chart) => <ChartCard key={chart.key} chart={chart} />)}
            </div>
          )}
          {markdown && (
            <div className="rounded-2xl border border-border bg-card p-5 sm:p-6">{renderMarkdown(markdown)}</div>
          )}
        </>
      ) : (
        <div className="rounded-2xl border border-border bg-card p-4 text-center">
          <AlertCircle size={20} className="text-muted-foreground mx-auto mb-2" />
          <p className="text-xs text-muted-foreground">工作流已执行完成，但未返回可展示的报告内容</p>
          {runDetail?.errorMessage && <p className="text-[11.5px] text-red-400 mt-1">{runDetail.errorMessage}</p>}
        </div>
      )}
    </div>
  );
};

// ──────────────────────────────────────────────────────────────
// 通用 AnalysisPage 组件（左侧维度栏 + 右侧面板）
// ──────────────────────────────────────────────────────────────
export interface AnalysisPageProps {
  dimensions: DimItem[];
  title: string;
  titleIcon: typeof BarChart3;
  /** 页面标识，对应 merchant_page_layouts.page_key，用于持久化 AI 分析结果 */
  pageKey?: string;
}

interface ShopItem {
  id: string;
  shopName: string;
}

// 批量生成状态
interface BatchGenerateState {
  isGenerating: boolean;
  completedCount: number;
  totalCount: number;
  currentDimension: string;
  isRegenerate: boolean;
}

export const AnalysisPage = ({ dimensions: dimensionsRaw, title, titleIcon: TitleIcon, pageKey }: AnalysisPageProps) => {
  // 隐藏维度（如渠道ROI分析）仍保留在页面配置中，但不展示、不参与批量生成
  const dimensions = useMemo(() => dimensionsRaw.filter((d) => !d.hidden), [dimensionsRaw]);
  const [shops, setShops] = useState<ShopItem[]>([]);
  const [selectedShopId, setSelectedShopId] = useState(() => localStorage.getItem("datanexus-report-shopId") || "");
  const [loading, setLoading] = useState(!localStorage.getItem("datanexus-report-shopId"));
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(dimensions.length, {
    offset: 88,
    ready: !loading,
  });
  const [reportCache, setReportCache] = useState<Record<string, LatestReport | null | undefined>>({});
  const [runningSet, setRunningSet] = useState<Set<string>>(new Set());
  const [batchGenerate, setBatchGenerate] = useState<BatchGenerateState>({
    isGenerating: false,
    completedCount: 0,
    totalCount: 0,
    currentDimension: "",
    isRegenerate: false,
  });
  const batchAbortRef = useRef(false);

  // 数据更新标记：上传新数据后置为 true，提示已有报告可能过期；
  // 本页重新生成全部 / 全局重新分析完成 后清除。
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

  // 报告拉取统一收口到下方 selectedShopId effect，以「上次已拉取的店铺 id」去重。
  // ⚠️ 历史缺陷（2026-10-18）：旧实现用 shopIdFromApiRef 把 selectedShopId 的首次
  // 变化直接跳过——当 localStorage 无 datanexus-report-shopId（如换域名 jingceyuntu.com
  // 重新登录）时，挂载阶段不会拉报告，/api/shops 返回后的首次 setSelectedShopId 又被
  // 跳过，reportCache 永远为 undefined，所有维度卡片永远「加载中」。
  const lastFetchedShopRef = useRef<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const cachedShopId = localStorage.getItem("datanexus-report-shopId") || "";

    import("@/lib/api-fetch").then(({ apiJSON }) =>
      apiJSON<{ rows?: ShopItem[]; merchantId?: string }>("/api/shops").then((data) => {
        if (cancelled) return;
        const list = data.rows ?? [];
        setShops(list);
        if (list.length > 0) {
          const validId = list.find((s) => s.id === cachedShopId)?.id || list[0].id;
          localStorage.setItem("datanexus-report-shopId", validId);
          // 与当前值相同则 React 自动 bail out，下方 effect 不会重跑（无双拉）
          setSelectedShopId(validId);
        } else {
          // 无任何店铺：没有可拉取的报告，直接落「未生成」态，避免卡片永远转圈
          const nulls: Record<string, LatestReport | null | undefined> = {};
          for (const d of dimensions) nulls[d.code] = null;
          setReportCache(nulls);
        }
      }).catch(() => {
        // 店铺列表失败（含 401）：同样落「未生成」态，不让加载态挂死
        if (cancelled) return;
        const nulls: Record<string, LatestReport | null | undefined> = {};
        for (const d of dimensions) nulls[d.code] = null;
        setReportCache(nulls);
      }).finally(() => {
        if (!cancelled) setLoading(false);
      })
    );

    return () => { cancelled = true; };
  }, []);

  useEffect(() => {
    if (!selectedShopId) return;
    if (lastFetchedShopRef.current === selectedShopId) return; // 同一店铺不重复拉取
    lastFetchedShopRef.current = selectedShopId;
    const initial: Record<string, LatestReport | null | undefined> = {};
    for (const d of dimensions) initial[d.code] = undefined;
    setReportCache(initial);
    let cancelled = false;
    import("@/lib/report-api").then(({ fetchAllLatestReports }) =>
      fetchAllLatestReports(selectedShopId).then((allReports) => {
        if (cancelled) return;
        const updated: Record<string, LatestReport | null | undefined> = {};
        for (const d of dimensions) {
          updated[d.code] = allReports[d.code] ?? null;
        }
        setReportCache(updated);
      })
    );
    return () => { cancelled = true; };
  }, [selectedShopId]);

  // ── 无刷新自动同步（2026-11-10）──
  // 分析在其它页面 / 后台完成后，后端会写入最新报告缓存；这里周期性拉取并与当前缓存比对，
  // 只有内容真正变化时才回填对应维度 —— 页面不刷新即平滑展示最新分析结果。
  const reportCacheRef = useRef(reportCache);
  reportCacheRef.current = reportCache;

  const handleLiveReportUpdate = useCallback((changed: Record<string, LatestReport>) => {
    setReportCache((prev) => ({ ...prev, ...changed }));
    setDataStale(false); // 已同步到最新报告，旧的「数据已更新」提示可清除
  }, []);

  const { updatedCodes, lastSyncedAt } = useLiveReports({
    shopId: selectedShopId,
    codes: dimensions.map((d) => d.code),
    cacheRef: reportCacheRef,
    onUpdate: handleLiveReportUpdate,
    enabled: !loading,
  });

  const updatedLabels = updatedCodes
    .map((code) => dimensions.find((d) => d.code === code)?.label || "")
    .filter(Boolean);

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

  // 一键生成全部
  const handleGenerateAll = useCallback(async (forceRegenerate = false) => {
    if (!selectedShopId || batchGenerate.isGenerating) return;
    batchAbortRef.current = false;
    setBatchGenerate({
      isGenerating: true,
      completedCount: 0,
      totalCount: dimensions.length,
      currentDimension: dimensions[0]?.label || "",
      isRegenerate: forceRegenerate,
    });

    let successCount = 0;
    // 并发生成：每个维度独立请求大模型，最多 10 个同时进行（缩短批量生成总耗时）
    await runWithConcurrency(dimensions, 10, async (dim) => {
      if (batchAbortRef.current) return;
      setBatchGenerate(prev => ({
        ...prev,
        currentDimension: dim.label,
      }));

      // 跳过已有报告的维度（除非是强制重新生成）
      const cached = reportCache[dim.code];
      if (!forceRegenerate && cached?.found) {
        successCount++;
        setBatchGenerate(prev => ({
          ...prev,
          completedCount: prev.completedCount + 1,
        }));
        return;
      }

      handleAnalysisStart(dim.code);
      try {
        const run = await executeAnalysis(dim.code, selectedShopId, dim.prompt);
        const reportId = extractReportId(run.outputJson);
        let report: ReportDetailResponse | null = null;
        if (reportId) {
          report = await fetchReportDetail(reportId);
        }
        const md = extractMarkdownFromOutput(run.outputJson);
        const charts = extractChartPayloads(run.outputJson);
        const generatedAt = run.finishedAt || new Date().toISOString();

        // 更新缓存
        setReportCache(prev => ({
          ...prev,
          [dim.code]: {
            found: true,
            entryCode: dim.code,
            reportMarkdown: md,
            chartPayloads: charts,
            generatedAt,
          },
        }));
        successCount++;

        // 持久化到页面布局（使刷新后可复用，不重复调用 AI）
        if (pageKey && selectedShopId && md) {
          savePageLayout(pageKey, selectedShopId, md, charts as Array<Record<string, any>>, dim.code, generatedAt);
        }
      } catch (e) {
        console.warn(`[AnalysisPage] 维度 ${dim.label} 分析失败:`, e);
        setReportCache(prev => ({
          ...prev,
          [dim.code]: null,
        }));
      } finally {
        handleAnalysisEnd(dim.code);
        setBatchGenerate(prev => ({
          ...prev,
          completedCount: prev.completedCount + 1,
        }));
      }
    });

    // 全部重新生成完成（未被中止）后，清除「数据已更新」标记
    if (!batchAbortRef.current) {
      setDataStale(false);
    }
    setBatchGenerate(prev => ({
      ...prev,
      isGenerating: false,
    }));
  }, [selectedShopId, dimensions, batchGenerate.isGenerating, reportCache, handleAnalysisStart, handleAnalysisEnd, setDataStale]);

  // 停止批量生成
  const handleStopBatchGenerate = useCallback(() => {
    batchAbortRef.current = true;
  }, []);

  // 进入页面自动补齐缺失维度（打开即自动生成，无需手动点击）：
  //  - 只补「从未生成」的维度，已有报告一律跳过，避免重复消耗 AI 额度；
  //  - 同一店铺在同一页面实例内只自动触发一次（ref 去重）；切换店铺后可对新店铺再触发；
  //  - 必须等报告缓存拉取完成（各维度不再是 undefined）后再判断，避免把「加载中」误判为缺失。
  const autoGenShopRef = useRef<string | null>(null);
  useEffect(() => {
    if (loading || !selectedShopId) return;
    if (autoGenShopRef.current === selectedShopId) return;
    if (!dimensions.every((d) => reportCache[d.code] !== undefined)) return;
    autoGenShopRef.current = selectedShopId; // 无论是否有缺失，同一店铺只尝试一次
    const hasMissing = dimensions.some((d) => !reportCache[d.code]?.found);
    if (!hasMissing || batchGenerate.isGenerating) return;
    void handleGenerateAll(false);
  }, [loading, selectedShopId, reportCache, dimensions, batchGenerate.isGenerating, handleGenerateAll]);

  // 计算已有报告的数量
  const generatedCount = dimensions.filter(d => reportCache[d.code]?.found).length;
  const hasAllGenerated = generatedCount === dimensions.length && dimensions.length > 0;

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* 自动同步提示条：后端推送新分析结果后短暂提示（无需刷新页面） */}
      {updatedCodes.length > 0 && (
        <div className="flex items-center gap-2 px-4 py-2 border-b border-emerald-500/30 bg-emerald-500/10 text-emerald-400 text-[12.5px] flex-shrink-0 fade-in-up">
          <Sparkles size={13} className="flex-shrink-0" />
          <span className="leading-relaxed">
            已自动载入最新分析结果{updatedLabels.length > 0 ? `（${updatedLabels.join("、")}）` : ""}，无需刷新页面。
          </span>
        </div>
      )}
      {/* 数据更新提示条：上传新数据后提示报告可能过期 */}
      {dataStale && (
        <div className="flex items-center gap-2 px-4 py-2 border-b border-amber-500/30 bg-amber-500/10 text-amber-400 text-[12.5px] flex-shrink-0">
          <AlertTriangle size={13} className="flex-shrink-0" />
          <span className="leading-relaxed">检测到新数据上传，已有报告可能基于旧数据。请使用顶部「一键生成全部」基于最新数据更新报告（每日一次）。</span>
        </div>
      )}

      {/* 单页连续长滚动：所有章节纵向排布，左侧目录吸顶跟随；窄屏退化为顶部横向章节条 */}
      <div ref={containerRef} className="dnx-scroll-root flex-1 min-h-0 overflow-y-auto scrollbar-thin">
        {loading ? (
          <PageLoading text={`正在加载${title}...`} iconColorClass="text-primary" iconBgClass="bg-primary/10" progressWidth={40} />
        ) : (
          <div className="mx-auto w-full max-w-[1440px] px-4 pb-24 pt-4 lg:px-8">
            {/* 窄屏：吸顶横向章节条 */}
            <div className="dnx-mobile-nav lg:hidden">
              <div className="dnx-mobile-nav-track">
                {dimensions.map((d, i) => (
                  <button
                    key={d.code}
                    onClick={() => scrollTo(i)}
                    className={`dnx-mobile-nav-chip ${activeIndex === i ? "is-active" : ""}`}
                  >
                    {runningSet.has(d.code) ? (
                      <Loader2 size={11} className="animate-spin" />
                    ) : (
                      <span className="dnx-nav-dot" />
                    )}
                    {d.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="lg:flex lg:gap-8">
              {/* 桌面：左侧目录吸顶 */}
              <aside className="hidden lg:block w-52 flex-shrink-0">
                <div className="dnx-section-nav pt-4">
                  <div className="mb-3 flex items-center gap-2 px-1.5">
                    <TitleIcon size={14} className="text-primary" />
                    <span className="text-xs font-bold text-foreground">{title}</span>
                  </div>
                  <div className="mb-1 px-1.5 text-[10.5px] text-muted-foreground">
                    {generatedCount}/{dimensions.length} 已生成
                  </div>
                  {lastSyncedAt && (
                    <div className="mb-3 px-1.5 text-[10.5px] text-muted-foreground/60">
                      已同步 {formatDateTime(lastSyncedAt)}
                    </div>
                  )}
                  <nav className="space-y-1">
                    {dimensions.map((d, i) => {
                      const isGenerated = !!reportCache[d.code]?.found;
                      const isRunning = runningSet.has(d.code);
                      return (
                        <button
                          key={d.code}
                          onClick={() => scrollTo(i)}
                          className={`dnx-nav-item ${activeIndex === i ? "is-active" : ""}`}
                        >
                          <span className="dnx-nav-dot" />
                          <span className="dnx-nav-index">{String(i + 1).padStart(2, "0")}</span>
                          <span className="dnx-nav-label">{d.label}</span>
                          {isRunning ? (
                            <Loader2 size={10} className="animate-spin text-primary" />
                          ) : isGenerated ? (
                            <span className="dnx-nav-state bg-emerald-400" />
                          ) : null}
                        </button>
                      );
                    })}
                  </nav>
                </div>
              </aside>

              {/* 章节流：每章一个完整分析面板 */}
              <div className="min-w-0 flex-1">
                {dimensions.map((d, i) => (
                  <section key={d.code} ref={register(i)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                    <div className="mb-3 flex items-center gap-2 text-[10.5px] uppercase tracking-wider text-muted-foreground">
                      <span className="font-mono">{String(i + 1).padStart(2, "0")}</span>
                      <span className="h-px flex-1 bg-border" />
                      <span>{d.labelEn}</span>
                    </div>
                    <DimensionPanel
                      dimension={d}
                      shopId={selectedShopId}
                      cachedReport={reportCache[d.code]}
                      isRunning={runningSet.has(d.code)}
                      onReportGenerated={handleReportGenerated}
                      onAnalysisStart={handleAnalysisStart}
                      onAnalysisEnd={handleAnalysisEnd}
                      pageKey={pageKey}
                    />
                  </section>
                ))}
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
