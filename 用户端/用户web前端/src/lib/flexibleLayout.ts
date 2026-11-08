/**
 * 灵活布局核心逻辑
 *
 * 将「用户级页面布局」（blocks + 数据绑定 binding）与「灵活入库数据」结合：
 * - buildAutoLayout：确定性规则，根据数据清单(inventory)自动生成布局（兜底/基础，零 AI 成本）。
 * - resolveBoundBlock：把带 binding 的布局块 + 灵活事实数据，解析为可渲染的具体 AIReportBlocks Block。
 *
 * AI 生成的布局与确定性布局共用同一套 binding 协议与渲染器。
 */

import type { Block, KpiItem } from "@/components/AIReportBlocks";

// ---- AI 报告输出结构（executeAnalysis 完成后持久化到 page_layouts）----
export interface ChartPayload {
  key: string;
  title: string;
  type: "line" | "bar" | "area";
  data: Array<Record<string, any>>;
  series: Array<{ key: string; name: string }>;
  xKey: string;
  span: number;
}

export interface AIOutput {
  markdown?: string;
  chartPayloads?: ChartPayload[];
  dimensionCode?: string;
  generatedAt?: string;
}

// ---- 数据绑定协议（与后端 AI 提示词约定一致）----
export interface DataBinding {
  source: "flexible_subject" | "fixed";
  subject?: string;
  metrics?: string[];
  metric?: string;
  dimension?: string;
  dimensions?: string[];
  xField?: string;
  chartHint?: string;
}

// 布局块 = 视觉块字段 + 可选 binding + 可选 aiOutput（AI 报告输出）
export type LayoutBlock = Record<string, any> & {
  type: string;
  binding?: DataBinding;
  aiOutput?: AIOutput;
};

export interface PageStyle {
  density?: "comfortable" | "compact";
  accent?: string;
  cardRadius?: "md" | "lg";
}

export interface PageLayout {
  blocks: LayoutBlock[];
  style?: PageStyle;
  version?: number;
}

// ---- 数据清单结构（对应后端 inventory 接口）----
export interface FlexibleSubjectInventory {
  subject: string;
  timeGranularity: string;
  rowCount: number;
  minDate: string;
  maxDate: string;
  dimensionKeys: string[];
  metricKeys: string[];
  summary: string;
}

export interface DataInventory {
  flexibleSubjects: FlexibleSubjectInventory[];
  fixedTypes: string[];
}

// ---- 灵活事实行（对应后端 flexible-facts/query 接口）----
export interface FlexRow {
  id?: string;
  dataSubject?: string;
  factDate?: string;
  timeGranularity?: string;
  dimensions?: Record<string, any>;
  metrics?: Record<string, any>;
  [k: string]: any;
}

// ---- 工具函数 ----
function num(v: any): number {
  if (v == null) return 0;
  const n = typeof v === "number" ? v : parseFloat(String(v).replace(/[,\s%¥]/g, ""));
  return isNaN(n) ? 0 : n;
}

export function formatMetric(v: number): string {
  if (Math.abs(v) >= 100000000) return (v / 100000000).toFixed(2) + "亿";
  if (Math.abs(v) >= 10000) return (v / 10000).toFixed(1) + "万";
  if (Number.isInteger(v)) return v.toLocaleString();
  return v.toLocaleString(undefined, { maximumFractionDigits: 2 });
}

// ---- 各类型 binding 解析为具体 Block ----

function resolveKpiGrid(block: LayoutBlock, rows: FlexRow[]): Block {
  const metrics: string[] = block.binding?.metrics ?? [];
  const items: KpiItem[] = metrics.map((m) => {
    const total = rows.reduce((s, r) => s + num(r.metrics?.[m]), 0);
    return { label: m, value: formatMetric(total) };
  });
  return { type: "kpi_grid", items };
}

function resolveLineChart(block: LayoutBlock, rows: FlexRow[]): Block {
  const metrics: string[] = block.binding?.metrics ?? [];
  const sorted = [...rows].sort((a, b) => (a.factDate || "").localeCompare(b.factDate || ""));
  const xAxis = sorted.map((r) => (r.factDate || "").slice(5).replace("-", "/"));
  const series = metrics.map((m) => ({
    name: m,
    data: sorted.map((r) => num(r.metrics?.[m])),
  }));
  return { type: "line_chart", title: block.title, xAxis, series };
}

function groupByDimension(rows: FlexRow[], dim: string, metric: string): Array<{ label: string; value: number }> {
  const map = new Map<string, number>();
  for (const r of rows) {
    const key = String(r.dimensions?.[dim] ?? "未知");
    map.set(key, (map.get(key) ?? 0) + num(r.metrics?.[metric]));
  }
  return Array.from(map.entries())
    .map(([label, value]) => ({ label, value }))
    .sort((a, b) => b.value - a.value)
    .slice(0, 12);
}

function resolveBarChart(block: LayoutBlock, rows: FlexRow[]): Block {
  const dim = block.binding?.dimension ?? block.binding?.dimensions?.[0] ?? "";
  const metric = block.binding?.metric ?? block.binding?.metrics?.[0] ?? "";
  const items = groupByDimension(rows, dim, metric);
  return { type: "bar_chart", title: block.title, items };
}

function resolveDonutChart(block: LayoutBlock, rows: FlexRow[]): Block {
  const dim = block.binding?.dimension ?? block.binding?.dimensions?.[0] ?? "";
  const metric = block.binding?.metric ?? block.binding?.metrics?.[0] ?? "";
  const items = groupByDimension(rows, dim, metric);
  return { type: "donut_chart", title: block.title, items };
}

function resolveTable(block: LayoutBlock, rows: FlexRow[]): Block {
  const dims: string[] = block.binding?.dimensions ?? [];
  const mets: string[] = block.binding?.metrics ?? [];
  const headers = [...dims, ...mets];
  const tableRows = rows.slice(0, 50).map((r) => [
    ...dims.map((d) => String(r.dimensions?.[d] ?? "")),
    ...mets.map((m) => {
      const v = r.metrics?.[m];
      return v == null ? "" : String(v);
    }),
  ]);
  return { type: "table", title: block.title, headers, rows: tableRows, footer: `共 ${rows.length} 行` };
}

/**
 * 把带 binding 的布局块解析为可渲染的具体 Block。
 * 返回 null 表示数据不足、应跳过该块。
 */
export function resolveBoundBlock(block: LayoutBlock, rows: FlexRow[]): Block | null {
  if (!rows || rows.length === 0) {
    // 无数据时仅保留结构性块，数据块跳过
    return null;
  }
  switch (block.type) {
    case "kpi_grid":
      return resolveKpiGrid(block, rows);
    case "line_chart":
      return resolveLineChart(block, rows);
    case "bar_chart":
      return resolveBarChart(block, rows);
    case "donut_chart":
      return resolveDonutChart(block, rows);
    case "table":
      return resolveTable(block, rows);
    case "ai_report":
      // AI 报告块：aiOutput 已在 LayoutBlock 中携带，resolveBoundBlock 返回 block 本身
      // 渲染器（FlexibleLayoutView）负责解释 aiOutput 并渲染 markdown + 图表
      return block as unknown as Block;
    default:
      return null;
  }
}

// ---- 确定性自动布局（兜底/基础）----

/**
 * 根据数据清单自动生成布局：每个主题 → section + kpi_grid + (时序→line_chart / 分类→bar_chart) + table。
 * 零 AI 成本，保证任意灵活数据都能被可视化；不同用户主题不同 → 页面组件不同。
 */
export function buildAutoLayout(inventory: DataInventory | null): PageLayout {
  const subjects = inventory?.flexibleSubjects ?? [];
  const blocks: LayoutBlock[] = [];
  if (subjects.length === 0) {
    return { blocks: [], style: { density: "comfortable", accent: "primary", cardRadius: "lg" } };
  }
  blocks.push({
    type: "hero",
    title: "我的数据看板",
    subtitle: "根据您上传的数据自动生成，每个店铺各不相同",
    tags: subjects.map((s) => s.subject),
  });
  for (const s of subjects) {
    blocks.push({ type: "section", title: s.subject, subtitle: s.summary || undefined });
    const metricKeys = s.metricKeys ?? [];
    const dimensionKeys = s.dimensionKeys ?? [];
    if (metricKeys.length > 0) {
      blocks.push({
        type: "kpi_grid",
        binding: { source: "flexible_subject", subject: s.subject, metrics: metricKeys.slice(0, 4) },
      });
    }
    const hasTime = !!s.timeGranularity && s.timeGranularity !== "none" && !!s.minDate;
    if (hasTime && metricKeys.length > 0) {
      blocks.push({
        type: "line_chart",
        title: `${s.subject} 趋势`,
        binding: { source: "flexible_subject", subject: s.subject, metrics: metricKeys.slice(0, 3), xField: "日期" },
      });
    } else if (dimensionKeys.length > 0 && metricKeys.length > 0) {
      blocks.push({
        type: "bar_chart",
        title: `${s.subject} 对比`,
        binding: { source: "flexible_subject", subject: s.subject, metric: metricKeys[0], dimension: dimensionKeys[0] },
      });
    }
    if (dimensionKeys.length > 0 || metricKeys.length > 0) {
      blocks.push({
        type: "table",
        title: `${s.subject} 明细`,
        binding: { source: "flexible_subject", subject: s.subject, dimensions: dimensionKeys.slice(0, 4), metrics: metricKeys.slice(0, 4) },
      });
    }
  }
  return { blocks, style: { density: "comfortable", accent: "primary", cardRadius: "lg" }, version: 1 };
}
