import { Compass, Lightbulb, DollarSign, Layers } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const KEYWORD_STRATEGY_DIMENSIONS: DimItem[] = [
  {
    code: "keyword-product-suggestion", label: "关键词选品建议", labelEn: "Product Match",
    icon: Lightbulb, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "关键词与商品匹配建议、高潜力商品关键词配对、商品关键词覆盖优化",
    prompt: "请基于本店铺已录入的搜索流量数据执行关键词选品建议分析，覆盖关键词与商品匹配建议、高潜力商品关键词配对、商品关键词覆盖优化等维度，输出关键词选品建议报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "keyword-bidding-strategy", label: "关键词出价策略", labelEn: "Bidding",
    icon: DollarSign, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "关键词出价合理性评估、预算分配优化、分时出价策略建议",
    prompt: "请基于本店铺已录入的搜索流量数据执行关键词出价策略分析，覆盖关键词出价合理性评估、预算分配优化、分时出价策略建议等维度，输出关键词出价策略报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "keyword-combo-optimization", label: "关键词组合优化", labelEn: "Combo Optimize",
    icon: Layers, color: "violet",
    colorClass: "text-violet-400", bgClass: "bg-violet-500/10", borderClass: "border-violet-500/30",
    desc: "关键词组合效果评估、核心词与拓展词搭配策略、关键词矩阵优化建议",
    prompt: "请基于本店铺已录入的搜索流量数据执行关键词组合优化分析，覆盖关键词组合效果评估、核心词与拓展词搭配策略、关键词矩阵优化建议等维度，输出关键词组合优化报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const KeywordStrategyAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={KEYWORD_STRATEGY_DIMENSIONS}
      title="关键词策略分析"
      titleIcon={Compass}
    />
  );
};

export default KeywordStrategyAnalysis;
