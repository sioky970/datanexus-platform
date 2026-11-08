import { Package, TrendingUp, Zap, Star, Tag, BarChart2 } from "lucide-react";

interface BudgetProgressProps {
  compact?: boolean;
}

// 商品SKU投流数据：已消耗 vs 日预算
const skuBudgets = [
  { sku: "无线耳机 Pro", skuCode: "SKU-A001", spent: 8640, daily: 10000, iconName: "Zap", color: "primary" },
  { sku: "智能手表 S2", skuCode: "SKU-B012", spent: 6200, daily: 7000, iconName: "Star", color: "success" },
  { sku: "蓝牙音箱", skuCode: "SKU-C034", spent: 4980, daily: 5000, iconName: "TrendingUp", color: "warning" },
  { sku: "加湿器全效版", skuCode: "SKU-D056", spent: 2100, daily: 3000, iconName: "Package", color: "info" },
  { sku: "柄式吸尘器", skuCode: "SKU-E078", spent: 3800, daily: 3500, iconName: "BarChart2", color: "destructive" },
  { sku: "志式霍血器", skuCode: "SKU-F090", spent: 1200, daily: 2000, iconName: "Tag", color: "primary" },
];

const iconMap: Record<string, React.FC<{ size?: number; className?: string }>> = {
  Package, TrendingUp, Zap, Star, Tag, BarChart2,
};

const colorBar: Record<string, string> = {
  primary: "bg-primary",
  success: "bg-success",
  warning: "bg-warning",
  info: "bg-info",
  destructive: "bg-destructive",
};

const colorBg: Record<string, string> = {
  primary: "bg-primary/10",
  success: "bg-success/10",
  warning: "bg-warning/10",
  info: "bg-info/10",
  destructive: "bg-destructive/10",
};

const colorText: Record<string, string> = {
  primary: "text-primary",
  success: "text-success",
  warning: "text-warning",
  info: "text-info",
  destructive: "text-destructive",
};

const BudgetProgress = ({ compact = false }: BudgetProgressProps) => {
  const displayed = compact ? skuBudgets.slice(0, 4) : skuBudgets;

  return (
    <div data-cmp="BudgetProgress" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-4">
        <div>
          <h3 className="text-sm font-semibold text-foreground">SKU投流预算执行</h3>
          <p className="text-xs text-muted-foreground mt-0.5">今日各SKU投流消耗 · Ad Budget Progress</p>
        </div>
        <button className="text-xs text-primary font-medium hover:underline">管理投流</button>
      </div>
      <div className="space-y-3">
        {displayed.map((b, i) => {
          const Icon = iconMap[b.iconName];
          const pct = Math.min((b.spent / b.daily) * 100, 100);
          const over = b.spent > b.daily;
          const barColor = over ? "bg-destructive" : pct > 85 ? "bg-warning" : colorBar[b.color];
          return (
            <div key={i}>
              <div className="flex items-center gap-2 mb-1.5">
                <div className={`w-7 h-7 rounded-lg flex items-center justify-center flex-shrink-0 ${colorBg[b.color]}`}>
                  {Icon && <Icon size={13} className={colorText[b.color]} />}
                </div>
                <div className="flex-1 flex items-center justify-between min-w-0">
                  <span className="text-xs font-medium text-foreground truncate">
                    {b.sku}
                    <span className="text-[11.5px] opacity-50 ml-1">{b.skuCode}</span>
                  </span>
                  <div className="flex items-center gap-1 flex-shrink-0">
                    <span className={`text-xs font-semibold ${over ? "text-destructive" : pct > 85 ? "text-warning" : "text-foreground"}`}>
                      ¥{b.spent.toLocaleString()}
                    </span>
                    <span className="text-xs text-muted-foreground">/ ¥{b.daily.toLocaleString()}</span>
                  </div>
                </div>
              </div>
              <div className="h-1.5 rounded-full bg-border overflow-hidden ml-9">
                <div
                  className={`h-full rounded-full transition-all duration-500 ${barColor}`}
                  style={{ width: `${pct}%` }}
                />
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};

export default BudgetProgress;
