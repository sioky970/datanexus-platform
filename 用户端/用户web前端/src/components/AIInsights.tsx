import { Sparkles, TrendingDown, AlertCircle, Lightbulb, ChevronRight, ArrowUpRight } from "lucide-react";

interface AIInsightsProps {
  compact?: boolean;
}

const insights = [
  {
    type: "saving",
    icon: "TrendingDown",
    title: "订阅费用优化",
    titleEn: "Cut subscription costs",
    desc: "您有 7 个活跃订阅，每月共计 $127。AI 检测到 2 个未使用的订阅。",
    impact: "每月节省 $42",
    color: "success",
    badge: "快速优化",
  },
  {
    type: "alert",
    icon: "AlertCircle",
    title: "异常消费警示",
    titleEn: "Unusual spending pattern",
    desc: "本周餐饮支出比过3个月均値高出 34%，请注意预算控制。",
    impact: "超出均値 +$89",
    color: "warning",
    badge: "预警",
  },
  {
    type: "tip",
    icon: "Lightbulb",
    title: "储蓄收益提升",
    titleEn: "Optimize your savings rate",
    desc: "将 $500/月转入高收益储蓄账户（年利 4.9%），每年可多赚 $245。",
    impact: "每年+$245",
    color: "info",
    badge: "机会",
  },
  {
    type: "saving",
    icon: "ArrowUpRight",
    title: "投资执行建议",
    titleEn: "Investment opportunity",
    desc: "根据您的现金流，建议每月额外投入 $300 用于退休目标。",
    impact: "2031年达标",
    color: "primary",
    badge: "目标",
  },
];

const iconMap: Record<string, React.FC<{ size?: number; className?: string }>> = {
  TrendingDown,
  AlertCircle,
  Lightbulb,
  ArrowUpRight,
};

const colorMap: Record<string, string> = {
  success: "bg-success/10 text-success",
  warning: "bg-warning/10 text-warning",
  info: "bg-info/10 text-info",
  primary: "bg-primary/10 text-primary",
};

const badgeColorMap: Record<string, string> = {
  success: "bg-success/10 text-success",
  warning: "bg-warning/10 text-warning",
  info: "bg-info/10 text-info",
  primary: "bg-secondary text-accent-foreground",
};

const AIInsights = ({ compact = false }: AIInsightsProps) => {
  const displayInsights = compact ? insights.slice(0, 2) : insights;

  return (
    <div data-cmp="AIInsights" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2">
          <div className="w-7 h-7 rounded-lg gradient-primary flex items-center justify-center">
            <Sparkles size={14} className="text-primary-foreground" />
          </div>
          <div>
            <h3 className="text-sm font-semibold text-foreground">AI 智能洞察</h3>
            <p className="text-xs text-muted-foreground">AI Insights · 为您专属定制</p>
          </div>
        </div>
        <span className="text-xs text-primary font-medium px-2 py-0.5 rounded-full bg-secondary">
          {insights.length} 条新建议
        </span>
      </div>

      <div className="space-y-3">
        {displayInsights.map((insight, i) => {
          const Icon = iconMap[insight.icon];
          return (
            <div
              key={i}
              className="flex items-start gap-3 p-3 rounded-xl bg-muted hover:bg-accent/50 transition-colors cursor-pointer group"
            >
              <div className={`w-8 h-8 rounded-lg flex items-center justify-center flex-shrink-0 ${colorMap[insight.color]}`}>
                {Icon && <Icon size={15} />}
              </div>
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2 mb-0.5">
                  <span className="text-xs font-semibold text-foreground">{insight.title}</span>
                  <span className="text-[11.5px] opacity-50 text-muted-foreground">{(insight as {titleEn?: string}).titleEn}</span>
                  <span className={`text-xs px-1.5 py-0.5 rounded-full font-medium ${badgeColorMap[insight.color]}`}>
                    {insight.badge}
                  </span>
                </div>
                <p className="text-xs text-muted-foreground leading-relaxed line-clamp-2">{insight.desc}</p>
                <span className={`text-xs font-semibold mt-1 inline-block ${
                  insight.color === "warning" ? "text-warning" : insight.color === "success" ? "text-success" : "text-primary"
                }`}>
                  {insight.impact}
                </span>
              </div>
              <ChevronRight size={14} className="text-muted-foreground flex-shrink-0 mt-1 group-hover:text-primary transition-colors" />
            </div>
          );
        })}
      </div>

      {compact && (
        <button className="w-full mt-3 text-xs text-primary font-medium py-2 rounded-xl hover:bg-accent transition-colors">
          查看全部建议 →
        </button>
      )}
    </div>
  );
};

export default AIInsights;
