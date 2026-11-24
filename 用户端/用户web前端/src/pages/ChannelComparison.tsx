import { GitCompare, BarChart3, TrendingUp, Lightbulb } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const CHANNEL_COMPARISON_DIMENSIONS: DimItem[] = [
  {
    code: "channel-efficiency", label: "渠道效率对比", labelEn: "Efficiency",
    icon: BarChart3, color: "blue",
    colorClass: "text-blue-400", bgClass: "bg-blue-500/10", borderClass: "border-blue-500/30",
    desc: "各渠道流量效率横评、CTR/转化率/UV价值排名、效率趋势对比",
    prompt: "请基于本店铺已录入的经营数据执行渠道效率对比分析，覆盖各渠道流量效率横评、CTR/转化率/UV价值排名、效率趋势对比等维度，输出渠道效率对比报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "channel-roi", label: "渠道ROI分析", labelEn: "Channel ROI",
    icon: TrendingUp, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "各渠道投入产出比、渠道ROI趋势、渠道边际效益与预算分配",
    prompt: "请基于本店铺已录入的经营数据执行渠道ROI分析，覆盖各渠道投入产出比、渠道ROI趋势、渠道边际效益与预算分配等维度，输出渠道ROI分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
    hidden: true, // 2026-11-11 广告投放相关板块隐藏（保留配置，置 false 即可恢复）
  },
  {
    code: "channel-strategy", label: "渠道策略优化", labelEn: "Strategy",
    icon: Lightbulb, color: "violet",
    colorClass: "text-violet-400", bgClass: "bg-violet-500/10", borderClass: "border-violet-500/30",
    desc: "渠道组合优化、渠道拓展方向、低效渠道诊断与渠道运营策略建议",
    prompt: "请基于本店铺已录入的经营数据执行渠道策略优化分析，覆盖渠道组合优化、渠道拓展方向、低效渠道诊断与渠道运营策略建议等维度，输出渠道策略优化报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const ChannelComparison = () => {
  return (
    <AnalysisPage
      dimensions={CHANNEL_COMPARISON_DIMENSIONS}
      title="渠道对比分析"
      titleIcon={GitCompare}
      pageKey="channel-comparison"
    />
  );
};

export default ChannelComparison;
