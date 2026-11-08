import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  Cell,
} from "recharts";
import { DataHint } from "@/components/DataHint";

interface SavingsChartProps {
  isDark?: boolean;
}

// 模拟8个月广告费用数据
const adData = [
  { month: "9月", 直通车: 8200, 展示广告: 3400, 店铺推广: 1200 },
  { month: "10月", 直通车: 9500, 展示广告: 4100, 店铺推广: 1800 },
  { month: "11月", 直通车: 12800, 展示广告: 5600, 店铺推广: 2400 },
  { month: "12月", 直通车: 18400, 展示广告: 7200, 店铺推广: 3600 },
  { month: "1月", 直通车: 11200, 展示广告: 4800, 店铺推广: 2100 },
  { month: "2月", 直通车: 9800, 展示广告: 3900, 店铺推广: 1500 },
  { month: "3月", 直通车: 14600, 展示广告: 6200, 店铺推广: 2800 },
  { month: "4月", 直通车: 16200, 展示广告: 6900, 店铺推广: 3200 },
];

const CustomTooltip = ({ active, payload, label }: {
  active?: boolean;
  payload?: Array<{ value: number; name: string; color: string }>;
  label?: string;
}) => {
  if (active && payload && payload.length) {
    const total = payload.reduce((s, p) => s + p.value, 0);
    return (
      <div className="bg-card border border-border rounded-xl p-3 shadow-card">
        <p className="text-xs font-semibold text-foreground mb-2">{label}</p>
        {payload.map((entry, i) => (
          <div key={i} className="flex items-center gap-2 text-xs">
            <span className="w-2 h-2 rounded-full flex-shrink-0" style={{ background: entry.color }} />
            <span className="text-muted-foreground">{entry.name}:</span>
            <span className="font-semibold text-foreground">¥{entry.value.toLocaleString()}</span>
          </div>
        ))}
        <div className="border-t border-border mt-2 pt-2 flex justify-between text-xs">
          <span className="text-muted-foreground">总计</span>
          <span className="font-bold text-foreground">¥{total.toLocaleString()}</span>
        </div>
      </div>
    );
  }
  return null;
};

const SavingsChart = ({ isDark = false }: SavingsChartProps) => {
  const gridColor = isDark ? "rgba(30,41,59,1)" : "rgba(226,232,240,1)";
  const axisColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)";

  return (
    <DataHint>
    <div data-cmp="SavingsChart" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-5">
        <div>
          <h3 className="text-sm font-semibold text-foreground">广告费用支出统计</h3>
          <p className="text-xs text-muted-foreground mt-0.5">近8个月广告投放费用 · Ad Spend Overview</p>
        </div>
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5">
            <span className="w-2.5 h-2.5 rounded-sm" style={{ background: 'rgba(79,70,229,1)' }} />
            <span className="text-xs text-muted-foreground">直通车</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className="w-2.5 h-2.5 rounded-sm" style={{ background: 'rgba(16,185,129,1)' }} />
            <span className="text-xs text-muted-foreground">展示</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className="w-2.5 h-2.5 rounded-sm" style={{ background: 'rgba(245,158,11,1)' }} />
            <span className="text-xs text-muted-foreground">店铺</span>
          </div>
        </div>
      </div>
      <ResponsiveContainer width="100%" height={200}>
        <BarChart data={adData} margin={{ top: 5, right: 5, left: -10, bottom: 0 }} barGap={2} barCategoryGap="25%">
          <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
          <XAxis dataKey="month" tick={{ fontSize: 12.5, fill: axisColor }} axisLine={false} tickLine={false} />
          <YAxis tick={{ fontSize: 12.5, fill: axisColor }} axisLine={false} tickLine={false} tickFormatter={(v) => `¥${(v / 1000).toFixed(0)}k`} />
          <Tooltip content={<CustomTooltip />} />
          <Bar dataKey="直通车" fill="rgba(79,70,229,1)" radius={[4, 4, 0, 0]} maxBarSize={18} />
          <Bar dataKey="展示广告" fill="rgba(16,185,129,1)" radius={[4, 4, 0, 0]} maxBarSize={18} />
          <Bar dataKey="店铺推广" fill="rgba(245,158,11,1)" radius={[4, 4, 0, 0]} maxBarSize={18} />
        </BarChart>
      </ResponsiveContainer>
    </div>
    </DataHint>
  );
};

export default SavingsChart;
