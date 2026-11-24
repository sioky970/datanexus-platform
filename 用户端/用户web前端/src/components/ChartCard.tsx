/**
 * 通用图表卡片（Recharts 唯一渲染入口）
 *
 * - 支持折线 / 柱状 / 面积 / 饼图，多序列自动配色，百分比类指标自动走右轴；
 * - 所有入参都会先经 `normalizeChart` 容错归一化（字段缺失、类型不一致、字符串数值均可渲染）；
 * - 数据完全缺失时使用示例节点渲染，并在标题旁标注「示例数据」，避免出现空白图表；
 * - `plain` 模式用于嵌入 Markdown 报告正文（不叠加第二层卡片边框）。
 */

import { useMemo } from "react";
import {
  LineChart, Line, BarChart, Bar, AreaChart, Area,
  PieChart, Pie, Cell,
  XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, Legend,
} from "recharts";
import { normalizeChart, type ChartPayload } from "@/lib/chart-contract";
import { DataHint } from "@/components/DataHint";

export const CHART_COLORS = [
  "#6366f1", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6",
  "#06b6d4", "#ec4899", "#84cc16", "#f97316", "#14b8a6",
];

const TICK = { fontSize: 10.5, fill: "var(--muted-foreground)" };
const AXIS_LINE = { stroke: "var(--border)" };
const TOOLTIP_STYLE = {
  background: "var(--popover)",
  border: "1px solid var(--border)",
  borderRadius: "8px",
  fontSize: 12.5,
};
const TOOLTIP_LABEL_STYLE = { color: "var(--muted-foreground)" };

export const ChartCard = ({ chart: raw, plain = false }: { chart: ChartPayload; plain?: boolean }) => {
  const chart = useMemo(() => normalizeChart(raw), [raw]);
  if (!chart) return null;

  const colSpan = chart.span === 6 ? "lg:col-span-6" : "lg:col-span-12";
  const hasRight = chart.series.some((s) => s.axis === "right");
  const unitOf = (name: string) => chart.series.find((s) => s.name === name)?.unit ?? "";
  const tooltipFormatter = (value: any, name: any) => {
    const unit = unitOf(String(name));
    return [`${value}${unit}`, name];
  };
  const heading = (
    <div className="flex items-center gap-2 mb-3 flex-wrap">
      <h4 className="text-xs font-bold text-foreground">{chart.title}</h4>
      {chart.simulated && (
        <span className="px-1.5 py-0.5 rounded text-[10.5px] font-semibold border border-amber-500/30 bg-amber-500/10 text-amber-400">
          示例数据
        </span>
      )}
    </div>
  );

  const body = (
    <>
      {heading}
      <ResponsiveContainer width="100%" height={chart.type === "pie" ? 240 : 220}>
        {chart.type === "pie" ? (
          <PieChart>
            <Tooltip contentStyle={TOOLTIP_STYLE} labelStyle={TOOLTIP_LABEL_STYLE} formatter={tooltipFormatter} />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            <Pie
              data={chart.data}
              dataKey={chart.series[0].key}
              nameKey={chart.xKey}
              cx="50%"
              cy="50%"
              innerRadius={45}
              outerRadius={82}
              paddingAngle={2}
            >
              {chart.data.map((_, i) => (
                <Cell key={i} fill={CHART_COLORS[i % CHART_COLORS.length]} />
              ))}
            </Pie>
          </PieChart>
        ) : chart.type === "bar" ? (
          <BarChart data={chart.data} margin={{ top: 5, right: hasRight ? 6 : 10, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
            <XAxis dataKey={chart.xKey} tick={TICK} tickLine={false} axisLine={AXIS_LINE} minTickGap={6} interval="preserveStartEnd" />
            <YAxis yAxisId="left" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={46} />
            {hasRight && <YAxis yAxisId="right" orientation="right" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={40} />}
            <Tooltip contentStyle={TOOLTIP_STYLE} labelStyle={TOOLTIP_LABEL_STYLE} formatter={tooltipFormatter} />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            {chart.series.map((s, i) => (
              <Bar
                key={s.key}
                yAxisId={s.axis === "right" ? "right" : "left"}
                dataKey={s.key}
                name={s.name}
                fill={CHART_COLORS[i % CHART_COLORS.length]}
                radius={[3, 3, 0, 0]}
              />
            ))}
          </BarChart>
        ) : chart.type === "area" ? (
          <AreaChart data={chart.data} margin={{ top: 5, right: hasRight ? 6 : 10, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
            <XAxis dataKey={chart.xKey} tick={TICK} tickLine={false} axisLine={AXIS_LINE} minTickGap={6} interval="preserveStartEnd" />
            <YAxis yAxisId="left" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={46} />
            {hasRight && <YAxis yAxisId="right" orientation="right" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={40} />}
            <Tooltip contentStyle={TOOLTIP_STYLE} labelStyle={TOOLTIP_LABEL_STYLE} formatter={tooltipFormatter} />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            {chart.series.map((s, i) => (
              <Area
                key={s.key}
                yAxisId={s.axis === "right" ? "right" : "left"}
                type="monotone"
                dataKey={s.key}
                name={s.name}
                stroke={CHART_COLORS[i % CHART_COLORS.length]}
                fill={CHART_COLORS[i % CHART_COLORS.length]}
                fillOpacity={0.18}
                strokeWidth={2}
              />
            ))}
          </AreaChart>
        ) : (
          <LineChart data={chart.data} margin={{ top: 5, right: hasRight ? 6 : 10, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
            <XAxis dataKey={chart.xKey} tick={TICK} tickLine={false} axisLine={AXIS_LINE} minTickGap={6} interval="preserveStartEnd" />
            <YAxis yAxisId="left" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={46} />
            {hasRight && <YAxis yAxisId="right" orientation="right" tick={TICK} tickLine={false} axisLine={AXIS_LINE} width={40} />}
            <Tooltip contentStyle={TOOLTIP_STYLE} labelStyle={TOOLTIP_LABEL_STYLE} formatter={tooltipFormatter} />
            <Legend wrapperStyle={{ fontSize: 11.5 }} />
            {chart.series.map((s, i) => (
              <Line
                key={s.key}
                yAxisId={s.axis === "right" ? "right" : "left"}
                type="monotone"
                dataKey={s.key}
                name={s.name}
                stroke={CHART_COLORS[i % CHART_COLORS.length]}
                strokeWidth={2}
                dot={{ r: 2, fill: CHART_COLORS[i % CHART_COLORS.length] }}
                activeDot={{ r: 4 }}
                connectNulls
              />
            ))}
          </LineChart>
        )}
      </ResponsiveContainer>
    </>
  );

  if (plain) {
    return (
      <DataHint>
        <div className="my-3 rounded-xl border border-border/50 bg-muted/10 p-3">{body}</div>
      </DataHint>
    );
  }
  return (
    <DataHint className={colSpan}>
      <div className={`rounded-2xl border border-border bg-card p-4 ${colSpan}`}>{body}</div>
    </DataHint>
  );
};
