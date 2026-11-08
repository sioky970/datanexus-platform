import { TrendingUp, TrendingDown, ShoppingBag, Package, BarChart2, Star, Calendar } from "lucide-react";

export interface OverviewKpi {
  monthSales?: string;
  salesChg?: string;
  orderCount?: string;
  convRate?: string;
  starRating?: string;
  shopLevel?: string;
  industry?: string;
  yearSales?: string;
}

interface OverviewCardsProps {
  kpi?: OverviewKpi | null;
  loading?: boolean;
}

// 解析环比字符串是否为正（如 "+12.5%" true，"-3%" false）
const isPositive = (chg: string) => chg === "—" || !chg.startsWith("-");

// 占位符：数据未到时显示 fallback
const ph = (v: string | undefined | null, fallback = "—") =>
  v && v !== "—" && v !== "" ? v : fallback;

const OverviewCards = ({ kpi, loading = false }: OverviewCardsProps) => {
  const skeleton = loading || !kpi;

  const cards = [
    {
      label: "月至今成交额",
      labelEn: "Month Sales",
      value: skeleton ? "—" : `¥${ph(kpi?.monthSales)}`,
      change: skeleton ? "—" : ph(kpi?.salesChg, "暂无"),
      positive: !skeleton && isPositive(kpi?.salesChg ?? ""),
      sub: "月至今累计 · Monthly Accumulated",
      icon: ShoppingBag,
      gradient: "gradient-primary",
      textLight: true,
      isAlert: false,
    },
    {
      label: "订单量",
      labelEn: "Order Count",
      value: skeleton ? "—" : ph(kpi?.orderCount),
      change: "—",
      positive: true,
      sub: "月至今订单数 · Orders This Month",
      icon: Package,
      gradient: "gradient-success",
      textLight: true,
      isAlert: false,
    },
    {
      label: "转化率",
      labelEn: "Conv. Rate",
      value: skeleton ? "—" : ph(kpi?.convRate),
      change: "—",
      positive: true,
      sub: "访客转订单率 · Visitor-to-Order",
      icon: BarChart2,
      gradient: "",
      textLight: false,
      isAlert: false,
    },
    {
      label: "店铺星级 / 等级",
      labelEn: "Store Level",
      value: skeleton ? "—" : ph(kpi?.starRating, "未知"),
      change: skeleton ? "—" : ph(kpi?.shopLevel, "—"),
      positive: true,
      sub: skeleton ? "—" : ph(kpi?.industry, "行业未知"),
      icon: Star,
      gradient: "",
      textLight: false,
      isAlert: false,
    },
    {
      label: "年至今成交",
      labelEn: "Year Sales",
      value: skeleton ? "—" : `¥${ph(kpi?.yearSales)}`,
      change: "—",
      positive: true,
      sub: "年度累计成交额 · Year-to-Date",
      icon: Calendar,
      gradient: "",
      textLight: false,
      isAlert: false,
    },
  ];

  return (
    <div data-cmp="OverviewCards" className="flex gap-4 flex-wrap">
      {cards.map((card, i) => {
        const Icon = card.icon;
        return (
          <div
            key={i}
            className={`flex-1 min-w-[180px] rounded-2xl p-5 card-hover cursor-default ${
              card.gradient ? `${card.gradient} shadow-custom` : "bg-card border border-border shadow-card"
            } ${skeleton ? "animate-pulse" : ""}`}
          >
            <div className="flex items-start justify-between mb-3">
              <div className={`w-10 h-10 rounded-xl flex items-center justify-center ${
                card.textLight ? "bg-primary-foreground/20" : card.isAlert ? "bg-warning/10" : "bg-primary/10"
              }`}>
                <Icon size={18} className={card.textLight ? "text-primary-foreground" : card.isAlert ? "text-warning" : "text-primary"} />
              </div>
              <span className={`text-xs px-2 py-1 rounded-full font-medium flex items-center gap-1 ${
                card.positive
                  ? card.textLight
                    ? "bg-primary-foreground/20 text-primary-foreground"
                    : "bg-success/10 text-success"
                  : card.textLight
                  ? "bg-destructive/20 text-primary-foreground"
                  : card.isAlert
                  ? "bg-warning/10 text-warning"
                  : "bg-destructive/10 text-destructive"
              }`}>
                {card.positive ? <TrendingUp size={10} /> : <TrendingDown size={10} />}
                {card.change}
              </span>
            </div>
            <div className={`text-2xl font-bold mb-0.5 ${
              card.textLight ? "text-primary-foreground" : "text-foreground"
            }`}>{card.value}</div>
            <div className={`text-xs font-medium mb-0.5 ${
              card.textLight ? "text-primary-foreground/80" : "text-foreground"
            }`}>
              <div>{card.label}</div>
              <div className="text-[11.5px] font-normal opacity-60">{card.labelEn}</div>
            </div>
            <div className={`text-xs ${
              card.textLight ? "text-primary-foreground/60" : "text-muted-foreground"
            }`}>{card.sub}</div>
          </div>
        );
      })}
    </div>
  );
};

export default OverviewCards;
