import { PieChart, Pie, Cell, Tooltip, ResponsiveContainer } from "recharts";
import { DataHint } from "@/components/DataHint";

interface SpendingBreakdownProps {
  isDark?: boolean;
}

// 模拟店铺商品销售占比数据
const products = [
  { name: "无线耳机 Pro", nameEn: "TWS Earphones", value: 38400, color: "rgba(79,70,229,1)" },
  { name: "智能手表 S2", nameEn: "Smart Watch", value: 29600, color: "rgba(16,185,129,1)" },
  { name: "蓝牙音箱", nameEn: "BT Speaker", value: 18900, color: "rgba(245,158,11,1)" },
  { name: "加湿器全效版", nameEn: "Humidifier", value: 14200, color: "rgba(239,68,68,1)" },
  { name: "柄子腔找小工具", nameEn: "Portable Vacuum", value: 9800, color: "rgba(59,130,246,1)" },
  { name: "其他SKU", nameEn: "Others", value: 7100, color: "rgba(148,163,184,1)" },
];

const total = products.reduce((s, c) => s + c.value, 0);

const CustomTooltip = ({ active, payload }: {
  active?: boolean;
  payload?: Array<{ payload: { name: string; value: number } }>;
}) => {
  if (active && payload && payload.length) {
    const d = payload[0].payload;
    return (
      <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs">
        <p className="font-semibold text-foreground">{d.name}</p>
        <p className="text-muted-foreground">¥{d.value.toLocaleString()} ({((d.value / total) * 100).toFixed(1)}%)</p>
      </div>
    );
  }
  return null;
};

const SpendingBreakdown = ({ isDark = false }: SpendingBreakdownProps) => {
  return (
    <DataHint>
    <div data-cmp="SpendingBreakdown" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="mb-4">
        <h3 className="text-sm font-semibold text-foreground">店铺商品销售占比</h3>
        <p className="text-xs text-muted-foreground mt-0.5">本月各SKU销售额分布 · Product Sales Share</p>
      </div>
      <div className="flex items-center gap-4">
        <div className="flex-shrink-0" style={{ width: 130, height: 130 }}>
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie
                data={products}
                cx="50%"
                cy="50%"
                innerRadius={38}
                outerRadius={58}
                paddingAngle={3}
                dataKey="value"
              >
                {products.map((entry, index) => (
                  <Cell key={`cell-${index}`} fill={entry.color} />
                ))}
              </Pie>
              <Tooltip content={<CustomTooltip />} />
            </PieChart>
          </ResponsiveContainer>
        </div>
        <div className="flex-1 space-y-1.5">
          {products.map((cat, i) => (
            <div key={i} className="flex items-center justify-between">
              <div className="flex items-center gap-2 min-w-0">
                <span className="w-2 h-2 rounded-full flex-shrink-0" style={{ background: cat.color }} />
                <span className="text-xs text-muted-foreground truncate">{cat.name} <span className="opacity-50 text-[11.5px]">{cat.nameEn}</span></span>
              </div>
              <div className="flex items-center gap-2 flex-shrink-0">
                <span className="text-xs text-muted-foreground">{((cat.value / total) * 100).toFixed(0)}%</span>
                <span className="text-xs font-medium text-foreground w-16 text-right">¥{(cat.value / 1000).toFixed(1)}k</span>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
    </DataHint>
  );
};

export default SpendingBreakdown;
