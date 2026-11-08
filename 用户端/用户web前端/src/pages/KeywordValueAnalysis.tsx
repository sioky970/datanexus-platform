import { Gem, DollarSign, Shield, Sparkles } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const KEYWORD_VALUE_DIMENSIONS: DimItem[] = [
  {
    code: "keyword-roi-analysis", label: "关键词ROI分析", labelEn: "ROI",
    icon: DollarSign, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "各关键词投入产出比评估、高ROI关键词识别、低效关键词淘汰建议",
    prompt: "请基于本店铺已录入的搜索流量数据执行关键词ROI分析，覆盖各关键词投入产出比评估、高ROI关键词识别、低效关键词淘汰建议等维度，输出关键词ROI分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "keyword-competition", label: "关键词竞争度分析", labelEn: "Competition",
    icon: Shield, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "关键词竞争激烈度评估、竞争优势关键词识别、竞争突围机会分析",
    prompt: "请基于本店铺已录入的搜索流量数据执行关键词竞争度分析，覆盖关键词竞争激烈度评估、竞争优势关键词识别、竞争突围机会分析等维度，输出关键词竞争度分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "long-tail-keywords", label: "长尾关键词挖掘", labelEn: "Long Tail",
    icon: Sparkles, color: "violet",
    colorClass: "text-violet-400", bgClass: "bg-violet-500/10", borderClass: "border-violet-500/30",
    desc: "长尾关键词潜力挖掘、低竞争高转化词识别、长尾词扩展方向建议",
    prompt: "请基于本店铺已录入的搜索流量数据执行长尾关键词挖掘分析，覆盖长尾关键词潜力挖掘、低竞争高转化词识别、长尾词扩展方向建议等维度，输出长尾关键词挖掘报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const KeywordValueAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={KEYWORD_VALUE_DIMENSIONS}
      title="关键词价值分析"
      titleIcon={Gem}
    />
  );
};

export default KeywordValueAnalysis;
