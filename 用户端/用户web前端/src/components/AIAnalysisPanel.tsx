import { useState } from "react";
import {
  Sparkles, ChevronDown, ChevronUp, AlertTriangle,
  TrendingUp, Lightbulb, CheckCircle2, Clock,
} from "lucide-react";

// AI 分析结论类型
type InsightLevel = "critical" | "warning" | "opportunity" | "positive";

interface AIInsight {
  id: number;
  level: InsightLevel;
  title: string;
  titleEn: string;
  summary: string;
  detail: string;
  suggestion: string;
  module: string;
  time: string;
  read: boolean;
}

const insights: AIInsight[] = [
  {
    id: 1,
    level: "critical",
    title: "物流时效下滑，差评风险升高",
    titleEn: "Logistics Delay Risk",
    summary: "近3天平均发货时效延长至52小时，超出行业均值36%",
    detail: "检测到近3天订单平均发货周期为52h，高于平台要求24h标准，京东物流评分从4.8降至4.2。若持续恶化，将影响搜索排名权重。",
    suggestion: "建议立即排查仓储备货量，针对热销SKU（SKU-A001、SKU-B003）提前补货，并开启\"京东极速达\"服务提升时效评分。",
    module: "物流分析",
    time: "5分钟前",
    read: false,
  },
  {
    id: 2,
    level: "opportunity",
    title: "搜索词\"蓝牙耳机降噪\"流量上涨",
    titleEn: "Keyword Opportunity",
    summary: "该词近7天搜索量环比增长68%，当前竞品坑位稀少",
    detail: "\"蓝牙耳机降噪\"本周搜索量达42万次，环比+68%，行业前3名竞品均未进行直通车投放。您的SKU-A001与该词匹配度达91%。",
    suggestion: "建议立即对SKU-A001追加该关键词直通车出价，预计每日可增加800-1200次精准曝光，预估ROI可达4.2x。",
    module: "搜索运营",
    time: "32分钟前",
    read: false,
  },
  {
    id: 3,
    level: "warning",
    title: "广告预算利用率偏低",
    titleEn: "Budget Underutilization",
    summary: "直通车今日日预算消耗仅61%，存在流量浪费",
    detail: "3个活跃广告计划中，有2个计划因出价竞争力不足导致预算未耗尽，合计剩余预算¥1,840。高峰时段（20:00-22:00）出价低于行业均值23%。",
    suggestion: "建议在晚间高峰时段将出价系数调高至1.2-1.3，或开启智能出价模式，可提升日预算消耗率至90%以上。",
    module: "广告优化",
    time: "1小时前",
    read: true,
  },
  {
    id: 4,
    level: "positive",
    title: "商品评分持续提升，优势显现",
    titleEn: "Rating Improvement",
    summary: "本月商品综合评分4.87，超行业均值0.31分",
    detail: "用户好评率92.3%，其中\"音质清晰\"\"佩戴舒适\"关键词高频出现，买家秀UGC内容增长34%。评分优势正在转化为搜索排名提升。",
    suggestion: "可将好评截图制作成主图/详情页素材，强化\"高评价\"卖点，同时通过店铺动态发布用户案例，进一步扩大口碑效应。",
    module: "口碑管理",
    time: "3小时前",
    read: true,
  },
  {
    id: 5,
    level: "warning",
    title: "竞品近期降价，价格优势减弱",
    titleEn: "Competitor Price Alert",
    summary: "主要竞品SKU降价12%，您的价格差距缩至¥8",
    detail: "监测到竞品店铺「音魔旗舰店」将对标产品从¥299降至¥263，与您的¥271仅差¥8。该竞品近7天销量环比增长21%。",
    suggestion: "建议结合成本核算，考虑跟进至¥259-¥265区间，或通过赠品策略（如耳机收纳包）提升性价比感知，无需直接降价。",
    module: "竞品分析",
    time: "今日 09:15",
    read: false,
  },
];

const levelConfig: Record<InsightLevel, { icon: React.ElementType; color: string; bg: string; badge: string; label: string }> = {
  critical:    { icon: AlertTriangle, color: "text-destructive",    bg: "bg-destructive/10",   badge: "border-destructive/40",  label: "紧急" },
  warning:     { icon: AlertTriangle, color: "text-warning",        bg: "bg-warning/10",       badge: "border-warning/40",      label: "注意" },
  opportunity: { icon: TrendingUp,    color: "text-primary",        bg: "bg-primary/10",       badge: "border-primary/40",      label: "机会" },
  positive:    { icon: CheckCircle2,  color: "text-success",        bg: "bg-success/10",       badge: "border-success/40",      label: "正向" },
};

const AIAnalysisPanel = () => {
  const [expandedId, setExpandedId] = useState<number | null>(1);
  const [filter, setFilter] = useState<InsightLevel | "all">("all");

  const unreadCount = insights.filter(i => !i.read).length;
  const filtered = filter === "all" ? insights : insights.filter(i => i.level === filter);

  const filterBtns: Array<{ key: InsightLevel | "all"; label: string }> = [
    { key: "all", label: "全部" },
    { key: "critical", label: "紧急" },
    { key: "opportunity", label: "机会" },
    { key: "warning", label: "注意" },
    { key: "positive", label: "正向" },
  ];

  return (
    <div data-cmp="AIAnalysisPanel" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      {/* Header */}
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-xl bg-primary/10 flex items-center justify-center">
            <Sparkles size={15} className="text-primary" />
          </div>
          <div>
            <h3 className="text-sm font-semibold text-foreground">AI 智能分析</h3>
            <p className="text-xs text-muted-foreground">数据驱动洞察 · AI-Powered Insights</p>
          </div>
        </div>
        {unreadCount > 0 && (
          <span className="text-xs bg-destructive text-destructive-foreground font-bold px-2 py-0.5 rounded-full">
            {unreadCount} 条未读
          </span>
        )}
      </div>

      {/* Filter tabs */}
      <div className="flex gap-1.5 mb-4 flex-wrap">
        {filterBtns.map(btn => (
          <button
            key={btn.key}
            onClick={() => setFilter(btn.key)}
            className={`px-2.5 py-1 rounded-lg text-[12.5px] font-medium transition-colors ${
              filter === btn.key
                ? "bg-primary text-primary-foreground"
                : "text-muted-foreground hover:bg-muted bg-muted/50 border border-border"
            }`}
          >
            {btn.label}
            {btn.key !== "all" && (
              <span className="ml-1 opacity-60">
                {insights.filter(i => i.level === btn.key).length}
              </span>
            )}
          </button>
        ))}
      </div>

      {/* Insight cards */}
      <div className="space-y-2">
        {filtered.map(item => {
          const cfg = levelConfig[item.level];
          const Icon = cfg.icon;
          const isExpanded = expandedId === item.id;
          return (
            <div
              key={item.id}
              className={`rounded-xl border transition-all duration-200 overflow-hidden ${cfg.badge} ${
                isExpanded ? "border-opacity-60" : "border-border"
              }`}
            >
              {/* Card header */}
              <button
                className="w-full flex items-start gap-3 p-3 text-left hover:bg-muted/30 transition-colors"
                onClick={() => setExpandedId(isExpanded ? null : item.id)}
              >
                <div className={`w-7 h-7 rounded-lg flex-shrink-0 flex items-center justify-center mt-0.5 ${cfg.bg}`}>
                  <Icon size={13} className={cfg.color} />
                </div>
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2 mb-0.5">
                    <span className={`text-[11.5px] font-medium px-1.5 py-0.5 rounded-md ${cfg.bg} ${cfg.color}`}>
                      {cfg.label}
                    </span>
                    <span className="text-[11.5px] text-muted-foreground">{item.module}</span>
                    {!item.read && (
                      <span className="w-1.5 h-1.5 rounded-full bg-destructive flex-shrink-0" />
                    )}
                  </div>
                  <p className="text-xs font-medium text-foreground leading-snug">{item.title}</p>
                  <p className="text-[11.5px] text-muted-foreground mt-0.5 leading-relaxed">{item.summary}</p>
                </div>
                <div className="flex flex-col items-end gap-1 flex-shrink-0 ml-1">
                  <div className="flex items-center gap-1 text-[11.5px] text-muted-foreground">
                    <Clock size={9} />
                    {item.time}
                  </div>
                  {isExpanded
                    ? <ChevronUp size={13} className="text-muted-foreground" />
                    : <ChevronDown size={13} className="text-muted-foreground" />
                  }
                </div>
              </button>

              {/* Expanded detail */}
              {isExpanded && (
                <div className="px-3 pb-3 border-t border-border/50">
                  <div className="mt-2.5 space-y-2.5">
                    <div className={`rounded-lg p-2.5 ${cfg.bg}`}>
                      <p className="text-[11.5px] font-semibold text-muted-foreground mb-1">数据详情 · Detail</p>
                      <p className="text-xs text-foreground leading-relaxed">{item.detail}</p>
                    </div>
                    <div className="rounded-lg p-2.5 bg-muted/50">
                      <div className="flex items-center gap-1.5 mb-1">
                        <Lightbulb size={11} className="text-warning" />
                        <p className="text-[11.5px] font-semibold text-muted-foreground">AI 改进建议 · Suggestion</p>
                      </div>
                      <p className="text-xs text-foreground leading-relaxed">{item.suggestion}</p>
                    </div>
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>

      {/* Footer */}
      <div className="mt-4 pt-3 border-t border-border flex items-center justify-between">
        <span className="text-[11.5px] text-muted-foreground">由 AI 引擎自动分析生成 · Auto-generated</span>
        <button className="text-[12.5px] text-primary hover:underline font-medium">查看完整报告</button>
      </div>
    </div>
  );
};

export default AIAnalysisPanel;
