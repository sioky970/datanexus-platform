import { useState } from "react";
import { DataHint } from "@/components/DataHint";
import { ChartCard } from "@/components/ChartCard";
import { chartFromTable } from "@/lib/chart-contract";
import {
  TrendingUp, TrendingDown, Minus, CheckCircle2, AlertCircle, Info,
  ShieldAlert, Clock, Sparkles, Quote, ChevronDown, ChevronRight,
} from "lucide-react";

// ==================== Block 类型定义 ====================

export type BlockColor = "primary" | "emerald" | "amber" | "red" | "blue" | "purple" | "pink" | "teal";

export interface KpiItem {
  label: string;
  value: string;
  delta?: string;
  trend?: "up" | "down" | "flat";
  hint?: string;
  color?: BlockColor;
}

export type Block =
  | { type: "hero"; title: string; subtitle?: string; tags?: string[]; color?: BlockColor }
  | { type: "section"; title: string; subtitle?: string }
  | { type: "kpi_grid"; items: KpiItem[] }
  | { type: "callout"; level?: "info" | "success" | "warning" | "danger"; title: string; desc?: string }
  | { type: "list"; style?: "check" | "dot" | "number"; title?: string; items: Array<{ title: string; desc?: string; color?: BlockColor }> }
  | { type: "table"; title?: string; headers: string[]; rows: string[][]; footer?: string }
  | { type: "bar_chart"; title?: string; items: Array<{ label: string; value: number; color?: BlockColor }> }
  | { type: "line_chart"; title?: string; xAxis: string[]; series: Array<{ name: string; data: number[]; color?: BlockColor }> }
  | { type: "donut_chart"; title?: string; items: Array<{ label: string; value: number; color?: BlockColor }> }
  | { type: "progress"; title?: string; items: Array<{ label: string; value: number; max?: number; color?: BlockColor; hint?: string }> }
  | { type: "comparison"; title?: string; left: { title: string; desc?: string; tag?: string; color?: BlockColor }; right: { title: string; desc?: string; tag?: string; color?: BlockColor } }
  | { type: "timeline"; title?: string; items: Array<{ time?: string; title: string; desc?: string; color?: BlockColor }> }
  | { type: "tags"; title?: string; items: Array<{ label: string; weight?: number; color?: BlockColor }> }
  | { type: "quote"; text: string; author?: string }
  | { type: "markdown"; content: string };

export interface BlockReport {
  blocks?: Block[];
}

// ==================== 颜色工具 ====================

const COLOR_CLASS: Record<BlockColor, { text: string; bg: string; bgSoft: string; border: string; hex: string }> = {
  primary: { text: "text-primary", bg: "bg-primary", bgSoft: "bg-primary/10", border: "border-primary/30", hex: "var(--primary, #6366f1)" },
  emerald: { text: "text-emerald-400", bg: "bg-emerald-500", bgSoft: "bg-emerald-500/10", border: "border-emerald-500/30", hex: "#10b981" },
  amber: { text: "text-amber-400", bg: "bg-amber-500", bgSoft: "bg-amber-500/10", border: "border-amber-500/30", hex: "#f59e0b" },
  red: { text: "text-red-400", bg: "bg-red-500", bgSoft: "bg-red-500/10", border: "border-red-500/30", hex: "#ef4444" },
  blue: { text: "text-blue-400", bg: "bg-blue-500", bgSoft: "bg-blue-500/10", border: "border-blue-500/30", hex: "#3b82f6" },
  purple: { text: "text-purple-400", bg: "bg-purple-500", bgSoft: "bg-purple-500/10", border: "border-purple-500/30", hex: "#a855f7" },
  pink: { text: "text-pink-400", bg: "bg-pink-500", bgSoft: "bg-pink-500/10", border: "border-pink-500/30", hex: "#ec4899" },
  teal: { text: "text-teal-400", bg: "bg-teal-500", bgSoft: "bg-teal-500/10", border: "border-teal-500/30", hex: "#14b8a6" },
};

const CYCLE: BlockColor[] = ["primary", "emerald", "amber", "blue", "purple", "pink", "teal", "red"];
const pickColor = (c: BlockColor | undefined, idx = 0): BlockColor => c || CYCLE[idx % CYCLE.length];

const TrendArrow = ({ trend }: { trend?: string }) => {
  if (trend === "up") return <TrendingUp size={11} className="text-emerald-400" />;
  if (trend === "down") return <TrendingDown size={11} className="text-red-400" />;
  return <Minus size={11} className="text-muted-foreground" />;
};

// ==================== 单个 Block 渲染器 ====================

const HeroBlock = ({ b }: { b: Extract<Block, { type: "hero" }> }) => {
  const c = COLOR_CLASS[pickColor(b.color)];
  return (
    <div className={`relative overflow-hidden rounded-2xl border ${c.border} ${c.bgSoft} p-6`}>
      <div className={`absolute -top-10 -right-10 w-40 h-40 ${c.bg} opacity-10 rounded-full blur-3xl`} />
      <div className="relative">
        <div className="flex items-center gap-2 mb-2">
          <Sparkles size={14} className={c.text} />
          <span className={`text-[11.5px] font-semibold ${c.text} tracking-widest uppercase`}>AI Report</span>
        </div>
        <h1 className="text-xl font-bold text-foreground mb-1.5">{b.title}</h1>
        {b.subtitle && <p className="text-xs text-muted-foreground leading-relaxed">{b.subtitle}</p>}
        {b.tags && b.tags.length > 0 && (
          <div className="flex flex-wrap gap-1.5 mt-3">
            {b.tags.map((t: any, i) => {
              // 防御：AI 可能返回 {label, weight, color} 对象，需要提取为字符串
              const label = typeof t === "string" ? t : (t?.label ?? t?.title ?? t?.text ?? "");
              if (!label) return null;
              return (
                <span key={i} className={`px-2 py-0.5 rounded-md text-[11.5px] font-medium ${c.bgSoft} ${c.text} border ${c.border}`}>{String(label)}</span>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};

const SectionBlock = ({ b }: { b: Extract<Block, { type: "section" }> }) => (
  <div className="pt-2">
    <h2 className="text-sm font-bold text-foreground border-l-2 border-primary pl-2.5">{b.title}</h2>
    {b.subtitle && <p className="text-[12.5px] text-muted-foreground mt-1 pl-3">{b.subtitle}</p>}
  </div>
);

const KpiGridBlock = ({ b }: { b: Extract<Block, { type: "kpi_grid" }> }) => (
  <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
    {b.items.map((k, i) => {
      const c = COLOR_CLASS[pickColor(k.color, i)];
      return (
        <div key={i} className={`relative overflow-hidden rounded-xl border ${c.border} bg-card p-3 hover:shadow-md transition-shadow`}>
          <div className={`absolute top-0 left-0 w-1 h-full ${c.bg}`} />
          <div className="text-[11.5px] text-muted-foreground mb-1 truncate" title={k.label}>{k.label}</div>
          <div className="text-lg font-bold text-foreground truncate" title={k.value}>{k.value}</div>
          <div className="flex items-center gap-1 mt-1 min-h-[14px]">
            {k.delta && (
              <span className={`flex items-center gap-0.5 text-[11.5px] font-semibold ${k.trend === "up" ? "text-emerald-400" : k.trend === "down" ? "text-red-400" : "text-muted-foreground"}`}>
                <TrendArrow trend={k.trend} />
                {k.delta}
              </span>
            )}
            {k.hint && <span className="text-[11.5px] text-muted-foreground truncate">{k.hint}</span>}
          </div>
        </div>
      );
    })}
  </div>
);

const CalloutBlock = ({ b }: { b: Extract<Block, { type: "callout" }> }) => {
  const map = {
    info: { c: COLOR_CLASS.blue, Icon: Info },
    success: { c: COLOR_CLASS.emerald, Icon: CheckCircle2 },
    warning: { c: COLOR_CLASS.amber, Icon: AlertCircle },
    danger: { c: COLOR_CLASS.red, Icon: ShieldAlert },
  } as const;
  const { c, Icon } = map[b.level || "info"];
  return (
    <div className={`flex gap-3 rounded-xl border ${c.border} ${c.bgSoft} p-4`}>
      <Icon size={16} className={`${c.text} flex-shrink-0 mt-0.5`} />
      <div className="flex-1">
        <div className="text-xs font-semibold text-foreground mb-0.5">{b.title}</div>
        {b.desc && <div className="text-[12.5px] text-muted-foreground leading-relaxed">{b.desc}</div>}
      </div>
    </div>
  );
};

const ListBlock = ({ b }: { b: Extract<Block, { type: "list" }> }) => (
  <div className="rounded-xl border border-border bg-card p-4">
    {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
    <div className="space-y-2">
      {b.items.map((it: any, i) => {
        const c = COLOR_CLASS[pickColor(it.color, i)];
        const title = it.title ?? it.label ?? it.text ?? "";
        if (!title) return null;
        return (
          <div key={i} className="flex gap-2.5">
            <div className={`flex-shrink-0 w-5 h-5 rounded-md ${c.bgSoft} ${c.text} flex items-center justify-center text-[11.5px] font-bold`}>
              {b.style === "number" ? i + 1 : b.style === "check" ? "✓" : "•"}
            </div>
            <div className="flex-1">
              <div className="text-xs font-semibold text-foreground">{String(title)}</div>
              {it.desc && <div className="text-[12.5px] text-muted-foreground leading-relaxed mt-0.5">{String(it.desc)}</div>}
            </div>
          </div>
        );
      })}
    </div>
  </div>
);

const TableBlock = ({ b }: { b: Extract<Block, { type: "table" }> }) => {
  // 数值型表格自动转图表（折线 / 柱状 / 饼图），纯文字表格仍按表格展示
  const chart = chartFromTable([b.headers, ...b.rows], b.title);
  if (chart) return <ChartCard chart={chart} />;
  return (
  <DataHint>
  <div className="rounded-xl border border-border bg-card overflow-hidden">
    {b.title && <div className="px-4 py-2.5 text-xs font-bold text-foreground border-b border-border bg-muted/30">{b.title}</div>}
    <div className="overflow-x-auto">
      <table className="w-full text-xs">
        <thead>
          <tr className="bg-muted/40">
            {b.headers.map((h, i) => (
              <th key={i} className="px-3 py-2 text-left font-semibold text-foreground/80 border-b border-border">{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {b.rows.map((row, i) => (
            <tr key={i} className="hover:bg-muted/20 transition-colors">
              {row.map((cell, j) => (
                <td key={j} className="px-3 py-2 text-foreground/85 border-b border-border/40">{cell}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
    {b.footer && <div className="px-4 py-2 text-[11.5px] text-muted-foreground border-t border-border bg-muted/20">{b.footer}</div>}
  </div>
  </DataHint>
  );
};

const BarChartBlock = ({ b }: { b: Extract<Block, { type: "bar_chart" }> }) => {
  const max = Math.max(...b.items.map((i) => i.value), 1);
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
      <div className="space-y-2">
        {b.items.map((it, i) => {
          const c = COLOR_CLASS[pickColor(it.color, i)];
          const pct = (it.value / max) * 100;
          return (
            <div key={i}>
              <div className="flex items-center justify-between text-[12.5px] mb-1">
                <span className="text-foreground/85 truncate flex-1">{it.label}</span>
                <span className={`font-semibold ${c.text} ml-2`}>{it.value.toLocaleString()}</span>
              </div>
              <div className="h-2 rounded-full bg-muted overflow-hidden">
                <div className={`h-full ${c.bg} rounded-full transition-all duration-700`} style={{ width: `${pct}%` }} />
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};

const LineChartBlock = ({ b }: { b: Extract<Block, { type: "line_chart" }> }) => {
  const W = 600, H = 180, PL = 36, PR = 12, PT = 12, PB = 24;
  const allVals = b.series.flatMap((s) => s.data);
  const maxV = Math.max(...allVals, 1);
  const minV = Math.min(...allVals, 0);
  const range = maxV - minV || 1;
  const xStep = (W - PL - PR) / Math.max(b.xAxis.length - 1, 1);
  const yScale = (v: number) => H - PB - ((v - minV) / range) * (H - PT - PB);

  return (
    <div className="rounded-xl border border-border bg-card p-4">
      {b.title && <div className="text-xs font-bold text-foreground mb-2">{b.title}</div>}
      <div className="flex flex-wrap gap-3 mb-2">
        {b.series.map((s, i) => {
          const c = COLOR_CLASS[pickColor(s.color, i)];
          return (
            <div key={i} className="flex items-center gap-1.5">
              <span className={`w-2.5 h-2.5 rounded-sm ${c.bg}`} />
              <span className="text-[11.5px] text-muted-foreground">{s.name}</span>
            </div>
          );
        })}
      </div>
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-auto">
        {/* 网格线 */}
        {[0, 0.25, 0.5, 0.75, 1].map((p, i) => (
          <line key={i} x1={PL} x2={W - PR} y1={PT + p * (H - PT - PB)} y2={PT + p * (H - PT - PB)} stroke="currentColor" strokeWidth={0.5} className="text-border" />
        ))}
        {/* Y 轴标签 */}
        {[0, 0.5, 1].map((p, i) => (
          <text key={i} x={PL - 4} y={PT + p * (H - PT - PB) + 3} textAnchor="end" fontSize={9} fill="currentColor" className="text-muted-foreground">
            {Math.round(maxV - p * range).toLocaleString()}
          </text>
        ))}
        {/* X 轴标签 */}
        {b.xAxis.map((x, i) => (
          <text key={i} x={PL + i * xStep} y={H - 6} textAnchor="middle" fontSize={9} fill="currentColor" className="text-muted-foreground">{x}</text>
        ))}
        {/* 折线 */}
        {b.series.map((s, si) => {
          const c = COLOR_CLASS[pickColor(s.color, si)];
          const pts = s.data.map((v, i) => `${PL + i * xStep},${yScale(v)}`).join(" ");
          return (
            <g key={si}>
              <polyline points={pts} fill="none" stroke={c.hex} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
              {s.data.map((v, i) => (
                <circle key={i} cx={PL + i * xStep} cy={yScale(v)} r={2.5} fill={c.hex} />
              ))}
            </g>
          );
        })}
      </svg>
    </div>
  );
};

const DonutChartBlock = ({ b }: { b: Extract<Block, { type: "donut_chart" }> }) => {
  const total = b.items.reduce((s, i) => s + i.value, 0) || 1;
  const r = 60, cx = 80, cy = 80, sw = 22;
  const C = 2 * Math.PI * r;
  let acc = 0;
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
      <div className="flex items-center gap-5 flex-wrap">
        <svg width={160} height={160} viewBox="0 0 160 160" className="flex-shrink-0">
          <circle cx={cx} cy={cy} r={r} fill="none" stroke="currentColor" strokeWidth={sw} className="text-muted/30" />
          {b.items.map((it, i) => {
            const c = COLOR_CLASS[pickColor(it.color, i)];
            const pct = it.value / total;
            const dash = pct * C;
            const offset = -acc * C;
            acc += pct;
            return (
              <circle key={i} cx={cx} cy={cy} r={r} fill="none" stroke={c.hex} strokeWidth={sw}
                strokeDasharray={`${dash} ${C - dash}`} strokeDashoffset={offset}
                transform={`rotate(-90 ${cx} ${cy})`} />
            );
          })}
          <text x={cx} y={cy - 4} textAnchor="middle" fontSize={11} className="text-muted-foreground" fill="currentColor">合计</text>
          <text x={cx} y={cy + 12} textAnchor="middle" fontSize={16} fontWeight="bold" className="text-foreground" fill="currentColor">{total.toLocaleString()}</text>
        </svg>
        <div className="flex-1 min-w-[140px] space-y-1.5">
          {b.items.map((it, i) => {
            const c = COLOR_CLASS[pickColor(it.color, i)];
            const pct = ((it.value / total) * 100).toFixed(1);
            return (
              <div key={i} className="flex items-center gap-2 text-[12.5px]">
                <span className={`w-2.5 h-2.5 rounded-sm ${c.bg} flex-shrink-0`} />
                <span className="text-foreground/85 flex-1 truncate">{it.label}</span>
                <span className={`font-semibold ${c.text}`}>{pct}%</span>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};

const ProgressBlock = ({ b }: { b: Extract<Block, { type: "progress" }> }) => (
  <div className="rounded-xl border border-border bg-card p-4">
    {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
    <div className="space-y-3">
      {b.items.map((it, i) => {
        const c = COLOR_CLASS[pickColor(it.color, i)];
        const max = it.max || 100;
        const pct = Math.min(100, (it.value / max) * 100);
        return (
          <div key={i}>
            <div className="flex items-center justify-between text-[12.5px] mb-1">
              <span className="text-foreground/85">{it.label}</span>
              <div className="flex items-center gap-2">
                {it.hint && <span className="text-[11.5px] text-muted-foreground">{it.hint}</span>}
                <span className={`font-semibold ${c.text}`}>{it.value}{it.max ? `/${it.max}` : "%"}</span>
              </div>
            </div>
            <div className="h-1.5 rounded-full bg-muted overflow-hidden">
              <div className={`h-full ${c.bg} rounded-full transition-all duration-700`} style={{ width: `${pct}%` }} />
            </div>
          </div>
        );
      })}
    </div>
  </div>
);

const ComparisonBlock = ({ b }: { b: Extract<Block, { type: "comparison" }> }) => {
  const cl = COLOR_CLASS[pickColor(b.left.color, 0)];
  const cr = COLOR_CLASS[pickColor(b.right.color, 1)];
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      {b.title && <div className="text-xs font-bold text-foreground mb-3 text-center">{b.title}</div>}
      <div className="grid grid-cols-2 gap-3 relative">
        <div className={`rounded-lg border ${cl.border} ${cl.bgSoft} p-3`}>
          {b.left.tag && <div className={`text-[10.5px] font-bold ${cl.text} uppercase mb-1`}>{b.left.tag}</div>}
          <div className="text-sm font-bold text-foreground mb-1">{b.left.title}</div>
          {b.left.desc && <div className="text-[12.5px] text-muted-foreground leading-relaxed">{b.left.desc}</div>}
        </div>
        <div className={`rounded-lg border ${cr.border} ${cr.bgSoft} p-3`}>
          {b.right.tag && <div className={`text-[10.5px] font-bold ${cr.text} uppercase mb-1`}>{b.right.tag}</div>}
          <div className="text-sm font-bold text-foreground mb-1">{b.right.title}</div>
          {b.right.desc && <div className="text-[12.5px] text-muted-foreground leading-relaxed">{b.right.desc}</div>}
        </div>
        <div className="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 w-7 h-7 rounded-full bg-card border border-border flex items-center justify-center text-[11.5px] font-bold text-muted-foreground">VS</div>
      </div>
    </div>
  );
};

const TimelineBlock = ({ b }: { b: Extract<Block, { type: "timeline" }> }) => (
  <div className="rounded-xl border border-border bg-card p-4">
    {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
    <div className="relative pl-5">
      <div className="absolute left-1.5 top-1 bottom-1 w-px bg-border" />
      <div className="space-y-3">
        {b.items.map((it, i) => {
          const c = COLOR_CLASS[pickColor(it.color, i)];
          return (
            <div key={i} className="relative">
              <div className={`absolute -left-[18px] top-1 w-2.5 h-2.5 rounded-full ${c.bg} ring-2 ring-card`} />
              {it.time && <div className="flex items-center gap-1 text-[11.5px] text-muted-foreground mb-0.5">
                <Clock size={9} />{it.time}
              </div>}
              <div className="text-xs font-semibold text-foreground">{it.title}</div>
              {it.desc && <div className="text-[12.5px] text-muted-foreground leading-relaxed mt-0.5">{it.desc}</div>}
            </div>
          );
        })}
      </div>
    </div>
  </div>
);

const TagsBlock = ({ b }: { b: Extract<Block, { type: "tags" }> }) => (
  <div className="rounded-xl border border-border bg-card p-4">
    {b.title && <div className="text-xs font-bold text-foreground mb-3">{b.title}</div>}
    <div className="flex flex-wrap gap-1.5">
      {b.items.map((it, i) => {
        const c = COLOR_CLASS[pickColor(it.color, i)];
        const w = it.weight || 1;
        const size = w >= 3 ? "text-sm px-3 py-1.5" : w >= 2 ? "text-xs px-2.5 py-1" : "text-[12.5px] px-2 py-0.5";
        return (
          <span key={i} className={`${size} rounded-lg ${c.bgSoft} ${c.text} border ${c.border} font-medium`}>{it.label}</span>
        );
      })}
    </div>
  </div>
);

const QuoteBlock = ({ b }: { b: Extract<Block, { type: "quote" }> }) => (
  <div className="rounded-xl border-l-4 border-primary bg-primary/5 p-4">
    <div className="flex gap-3">
      <Quote size={16} className="text-primary flex-shrink-0" />
      <div className="flex-1">
        <p className="text-sm text-foreground leading-relaxed italic">{b.text}</p>
        {b.author && <p className="text-[12.5px] text-muted-foreground mt-2">— {b.author}</p>}
      </div>
    </div>
  </div>
);

const MarkdownBlock = ({ b }: { b: Extract<Block, { type: "markdown" }> }) => {
  const lines = b.content.split("\n");
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      {lines.map((line, i) => {
        if (line.startsWith("### ")) return <h3 key={i} className="text-sm font-bold text-foreground mt-3 mb-1">{line.slice(4)}</h3>;
        if (line.startsWith("## ")) return <h2 key={i} className="text-base font-bold text-foreground mt-3 mb-1.5">{line.slice(3)}</h2>;
        if (line.startsWith("- ") || line.startsWith("* ")) return <p key={i} className="text-xs text-foreground/85 leading-relaxed pl-3 my-0.5">• {line.slice(2)}</p>;
        if (!line.trim()) return <div key={i} className="h-2" />;
        return <p key={i} className="text-xs text-foreground/85 leading-relaxed my-0.5">{line}</p>;
      })}
    </div>
  );
};

// ==================== 主渲染器 ====================

export function renderBlock(b: Block, key: number) {
  switch (b.type) {
    case "hero": return <HeroBlock key={key} b={b} />;
    case "section": return <SectionBlock key={key} b={b} />;
    case "kpi_grid": return <KpiGridBlock key={key} b={b} />;
    case "callout": return <CalloutBlock key={key} b={b} />;
    case "list": return <ListBlock key={key} b={b} />;
    case "table": return <TableBlock key={key} b={b} />;
    case "bar_chart": return <BarChartBlock key={key} b={b} />;
    case "line_chart": return <LineChartBlock key={key} b={b} />;
    case "donut_chart": return <DonutChartBlock key={key} b={b} />;
    case "progress": return <ProgressBlock key={key} b={b} />;
    case "comparison": return <ComparisonBlock key={key} b={b} />;
    case "timeline": return <TimelineBlock key={key} b={b} />;
    case "tags": return <TagsBlock key={key} b={b} />;
    case "quote": return <QuoteBlock key={key} b={b} />;
    case "markdown": return <MarkdownBlock key={key} b={b} />;
    default: return null;
  }
}

export const BlockReportView = ({ blocks, rawMarkdown }: { blocks: Block[]; rawMarkdown?: string }) => {
  const [showRaw, setShowRaw] = useState(false);
  return (
    <div className="space-y-4">
      {blocks.map((b, i) => renderBlock(b, i))}
      {rawMarkdown && rawMarkdown.trim() && (
        <div className="rounded-xl border border-border bg-card overflow-hidden">
          <button onClick={() => setShowRaw(!showRaw)} className="w-full flex items-center gap-2 px-4 py-2.5 hover:bg-muted/40 transition-colors">
            {showRaw ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
            <span className="text-xs font-medium text-muted-foreground">原始 Markdown 报告</span>
            <span className="text-[11.5px] text-muted-foreground/60 ml-auto">{showRaw ? "收起" : "展开"}</span>
          </button>
          {showRaw && <div className="px-4 py-3 border-t border-border whitespace-pre-wrap text-xs text-foreground/85 leading-relaxed">{rawMarkdown}</div>}
        </div>
      )}
    </div>
  );
};

// ==================== 解析器 ====================

export function parseBlocksReport(text: string): { blocks: Block[] | null; markdown: string } {
  if (!text) return { blocks: null, markdown: "" };
  const re = /```json\s*([\s\S]*?)```/i;
  const m = text.match(re);
  if (!m) return { blocks: null, markdown: text };
  try {
    const data = JSON.parse(m[1].trim());
    const markdown = text.replace(re, "").trim();
    if (Array.isArray(data?.blocks) && data.blocks.length > 0) {
      return { blocks: data.blocks as Block[], markdown };
    }
    return { blocks: null, markdown: text };
  } catch {
    return { blocks: null, markdown: text };
  }
}
