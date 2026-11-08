/**
 * DynamicChart —— 行业数据动态图表渲染组件
 *
 * 根据 DeepSeek 返回的 charts_json 协议动态渲染 5 种图表类型：
 * line / bar / pie / radar / area
 * 图表主题、维度均由后端按行业特性生成，前端不硬编码任何主题。
 */

import {
  LineChart, Line, BarChart, Bar, PieChart, Pie, Cell,
  RadarChart, Radar, PolarGrid, PolarAngleAxis, PolarRadiusAxis,
  AreaChart, Area, XAxis, YAxis, CartesianGrid, Tooltip,
  ResponsiveContainer, Legend,
} from "recharts";
import type { IndustryChart } from "@/lib/industry-api";
import { DataHint } from "@/components/DataHint";

interface DynamicChartProps {
  chart: IndustryChart;
  isDark?: boolean;
}

const CHART_COLORS = [
  "rgba(99,102,241,1)", "rgba(16,185,129,1)", "rgba(245,158,11,1)",
  "rgba(239,68,68,1)", "rgba(168,85,247,1)", "rgba(59,130,246,1)",
  "rgba(236,72,153,1)", "rgba(20,184,166,1)", "rgba(234,179,8,1)",
  "rgba(244,114,182,1)",
];

const axisColor = "rgba(148,163,184,0.6)";
const gridColor = "rgba(148,163,184,0.15)";

function ChartTooltip({ active, payload, label }: {
  active?: boolean;
  payload?: Array<{ name?: string; value?: number | string; color?: string }>;
  label?: string;
}) {
  if (!active || !payload?.length) return null;
  return (
    <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs min-w-[130px]">
      {label && <p className="font-semibold text-foreground mb-1.5 truncate max-w-[200px]">{label}</p>}
      {payload.map((e, i) => (
        <div key={i} className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-1.5">
            {e.color && <span className="w-2 h-2 rounded-full" style={{ background: e.color }} />}
            <span className="text-muted-foreground">{e.name}</span>
          </div>
          <span className="font-semibold text-foreground">{typeof e.value === "number" ? e.value.toLocaleString() : e.value}</span>
        </div>
      ))}
    </div>
  );
}

export default function DynamicChart({ chart }: DynamicChartProps) {
  // 饼图：使用 chart.data [{name, value}]
  if (chart.type === "pie" && chart.data?.length) {
    const pieData = chart.data.map((d) => ({ name: d.name, value: Number(d.value) || 0 }));
    return (
      <DataHint>
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <h4 className="text-sm font-semibold text-foreground mb-1">{chart.title}</h4>
          {chart.description && <p className="text-xs text-muted-foreground mb-3">{chart.description}</p>}
          <ResponsiveContainer width="100%" height={280}>
            <PieChart>
              <Pie data={pieData} dataKey="value" nameKey="name" cx="50%" cy="50%" outerRadius={90} label>
                {pieData.map((_, i) => (
                  <Cell key={i} fill={CHART_COLORS[i % CHART_COLORS.length]} />
                ))}
              </Pie>
              <Tooltip content={<ChartTooltip />} />
              <Legend wrapperStyle={{ fontSize: 14 }} />
            </PieChart>
          </ResponsiveContainer>
        </div>
      </DataHint>
    );
  }

  // line / bar / area / radar：使用 chart.xAxis.data + chart.series
  const xData = chart.xAxis?.data ?? [];
  const series = chart.series ?? [];

  // 雷达图：支持两种数据格式
  // 格式A：xAxis.data + series（标准笛卡尔结构）
  // 格式B：data: [{name, value}]（DeepSeek 对雷达图常返回此格式，需兼容）
  if (chart.type === "radar") {
    let radarData: Record<string, unknown>[];
    let radarSeries: { name: string; data?: number[] }[];
    if (xData.length && series.length) {
      radarData = xData.map((label, i) => {
        const obj: Record<string, unknown> = { dimension: label };
        series.forEach((s) => { obj[s.name] = Number(s.data?.[i] ?? 0); });
        return obj;
      });
      radarSeries = series;
    } else if (chart.data?.length) {
      const seriesName = chart.unit ? `数值（${chart.unit}）` : "数值";
      radarData = chart.data.map((d) => ({ dimension: d.name, [seriesName]: Number(d.value) || 0 }));
      radarSeries = [{ name: seriesName, data: chart.data.map((d) => Number(d.value) || 0) }];
    } else {
      return null; // 无数据不渲染
    }
    return (
      <DataHint>
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <h4 className="text-sm font-semibold text-foreground mb-1">{chart.title}</h4>
          {chart.description && <p className="text-xs text-muted-foreground mb-3">{chart.description}</p>}
          <ResponsiveContainer width="100%" height={300}>
            <RadarChart data={radarData}>
              <PolarGrid stroke={gridColor} />
              <PolarAngleAxis dataKey="dimension" tick={{ fill: axisColor, fontSize: 12.5 }} />
              <PolarRadiusAxis tick={{ fill: axisColor, fontSize: 11.5 }} />
              {radarSeries.map((s, i) => (
                <Radar key={s.name} name={s.name} dataKey={s.name}
                  stroke={CHART_COLORS[i % CHART_COLORS.length]}
                  fill={CHART_COLORS[i % CHART_COLORS.length]}
                  fillOpacity={0.3} />
              ))}
              <Tooltip content={<ChartTooltip />} />
              <Legend wrapperStyle={{ fontSize: 14 }} />
            </RadarChart>
          </ResponsiveContainer>
        </div>
      </DataHint>
    );
  }

  // line / bar / area 通用笛卡尔坐标系图表
  // 兼容 AI 只给 data:[{name,value}]（未给 xAxis + series）的单一序列结构。
  // 后端提示词已要求 bar/pie 用 data[]、line/area 用 xAxis+series，但历史数据中
  // 仍有 bar/line/area 只带 data[] 的情况，此时若不回退会渲染成空白图表。
  const flatData = chart.data ?? [];
  const useFlatData = !xData.length && !series.length && flatData.length > 0;
  const cartLabels = useFlatData ? flatData.map((d) => String(d.name ?? "")) : xData;
  const effectiveSeries: { name: string; data: number[] }[] = useFlatData
    ? [{ name: chart.unit ? `数值（${chart.unit}）` : "数值", data: flatData.map((d) => Number(d.value) || 0) }]
    : series;

  const cartData = cartLabels.map((label, i) => {
    const obj: Record<string, unknown> = { name: label };
    effectiveSeries.forEach((s) => { obj[s.name] = Number(s.data?.[i] ?? 0); });
    return obj;
  });

  const ChartWrapper = chart.type === "bar" ? BarChart
    : chart.type === "area" ? AreaChart
    : LineChart;

  return (
    <DataHint>
      <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
        <h4 className="text-sm font-semibold text-foreground mb-1">{chart.title}</h4>
        {chart.description && <p className="text-xs text-muted-foreground mb-3">{chart.description}</p>}
        <ResponsiveContainer width="100%" height={280}>
          <ChartWrapper data={cartData} margin={{ top: 8, right: 16, left: 0, bottom: 8 }}>
            <CartesianGrid strokeDasharray="3 3" stroke={gridColor} />
            <XAxis dataKey="name" tick={{ fill: axisColor, fontSize: 12.5 }} />
            <YAxis tick={{ fill: axisColor, fontSize: 12.5 }} />
            <Tooltip content={<ChartTooltip />} />
            <Legend wrapperStyle={{ fontSize: 14 }} />
            {effectiveSeries.map((s, i) => {
              const color = CHART_COLORS[i % CHART_COLORS.length];
              if (chart.type === "bar") {
                return <Bar key={s.name} dataKey={s.name} fill={color} radius={[4, 4, 0, 0]} />;
              }
              if (chart.type === "area") {
                return (
                  <Area key={s.name} type="monotone" dataKey={s.name}
                    stroke={color} fill={color} fillOpacity={0.2} strokeWidth={2} />
                );
              }
              return (
                <Line key={s.name} type="monotone" dataKey={s.name}
                  stroke={color} strokeWidth={2} dot={{ r: 3 }} />
              );
            })}
          </ChartWrapper>
        </ResponsiveContainer>
        {chart.unit && <p className="text-[11.5px] text-muted-foreground mt-2">单位：{chart.unit}</p>}
      </div>
    </DataHint>
  );
}
