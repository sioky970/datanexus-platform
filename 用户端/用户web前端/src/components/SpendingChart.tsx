import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";
import { BarChart2 } from "lucide-react";
import { DailyDataForChart } from "../hooks/useShopData";
import { DataHint } from "@/components/DataHint";

interface SpendingChartProps {
  isDark?: boolean;
  chartData?: DailyDataForChart[];
  loading?: boolean;
}

const CustomTooltip = ({ active, payload, label }: {
  active?: boolean;
  payload?: Array<{ value: number; color: string; name: string }>;
  label?: string;
}) => {
  if (active && payload && payload.length) {
    return (
      <div className="bg-card border border-border rounded-xl p-3 shadow-card">
        <p className="text-xs font-semibold text-foreground mb-2">{label}</p>
        {payload.map((entry, i) => (
          <div key={i} className="flex items-center gap-2 text-xs">
            <span className="w-2 h-2 rounded-full" style={{ background: entry.color }} />
            <span className="text-muted-foreground">{entry.name}:</span>
            <span className="font-semibold text-foreground">
              {entry.name === "成交额" ? `¥${entry.value.toLocaleString()}` : entry.value}
            </span>
          </div>
        ))}
      </div>
    );
  }
  return null;
};

const SpendingChart = ({ isDark = false, chartData = [], loading = false }: SpendingChartProps) => {
  const gridColor = isDark ? "rgba(30,41,59,1)" : "rgba(226,232,240,1)";
  const axisColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)";

  const isEmpty = !loading && chartData.length === 0;

  return (
    <DataHint>
    <div data-cmp="SpendingChart" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-5">
        <div>
          <h3 className="text-sm font-semibold text-foreground">月销售额趋势</h3>
          <p className="text-xs text-muted-foreground mt-0.5">历史数据快照 · Monthly Sales Trend</p>
        </div>
        <div className="flex items-center gap-4">
          <div className="flex items-center gap-1.5">
            <span className="w-2.5 h-2.5 rounded-full bg-primary" />
            <span className="text-xs text-muted-foreground">成交额</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className="w-2.5 h-2.5 rounded-full bg-success" />
            <span className="text-xs text-muted-foreground">订单量</span>
          </div>
        </div>
      </div>

      {/* 加载中 */}
      {loading && (
        <div className="h-[220px] flex items-center justify-center">
          <div className="text-xs text-muted-foreground animate-pulse">加载中...</div>
        </div>
      )}

      {/* 空状态 */}
      {isEmpty && (
        <div className="h-[220px] flex flex-col items-center justify-center gap-3">
          <BarChart2 size={32} className="text-muted-foreground/30" />
          <p className="text-xs text-muted-foreground">暂无历史数据</p>
          <p className="text-[11.5px] text-muted-foreground/60">资料确认入库后自动更新趋势图 · Auto-updates after ingestion</p>
        </div>
      )}

      {/* 图表 */}
      {!loading && !isEmpty && (
        <ResponsiveContainer width="100%" height={220}>
          <AreaChart data={chartData} margin={{ top: 5, right: 5, left: -10, bottom: 0 }}>
            <defs>
              <linearGradient id="colorSales" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="rgba(79,70,229,1)" stopOpacity={0.25} />
                <stop offset="95%" stopColor="rgba(79,70,229,1)" stopOpacity={0} />
              </linearGradient>
              <linearGradient id="colorOrders" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="rgba(16,185,129,1)" stopOpacity={0.2} />
                <stop offset="95%" stopColor="rgba(16,185,129,1)" stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 3" stroke={gridColor} />
            <XAxis dataKey="date" tick={{ fontSize: 12.5, fill: axisColor }} axisLine={false} tickLine={false} />
            <YAxis yAxisId="left" tick={{ fontSize: 12.5, fill: axisColor }} axisLine={false} tickLine={false}
              tickFormatter={(v) => v >= 1000 ? `${(v / 1000).toFixed(1)}k` : `${v}`} />
            <YAxis yAxisId="right" orientation="right" tick={{ fontSize: 12.5, fill: axisColor }}
              axisLine={false} tickLine={false} />
            <Tooltip content={<CustomTooltip />} />
            <Area yAxisId="left" type="monotone" dataKey="salesAmount" name="成交额"
              stroke="rgba(79,70,229,1)" strokeWidth={2.5} fill="url(#colorSales)"
              dot={false} activeDot={{ r: 5 }} />
            <Area yAxisId="right" type="monotone" dataKey="orderCount" name="订单量"
              stroke="rgba(16,185,129,1)" strokeWidth={2} fill="url(#colorOrders)"
              dot={false} activeDot={{ r: 4 }} />
          </AreaChart>
        </ResponsiveContainer>
      )}
    </div>
    </DataHint>
  );
};

export default SpendingChart;
