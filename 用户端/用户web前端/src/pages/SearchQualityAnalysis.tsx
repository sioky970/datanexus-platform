import { Target, TrendingUp, Crosshair } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const SEARCH_QUALITY_DIMENSIONS: DimItem[] = [
  {
    code: "search-conversion-analysis", label: "搜索转化分析", labelEn: "Conversion",
    icon: TrendingUp, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "搜索流量整体转化率、各关键词转化效率差异、高转化关键词特征分析",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索转化分析，覆盖搜索流量整体转化率、各关键词转化效率差异、高转化关键词特征分析等维度，输出搜索转化分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "search-bounce-analysis", label: "搜索跳出分析", labelEn: "Bounce",
    icon: Target, color: "red",
    colorClass: "text-red-400", bgClass: "bg-red-500/10", borderClass: "border-red-500/30",
    desc: "搜索流量跳出率分析、高跳出关键词识别、跳出原因诊断与改善建议",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索跳出分析，覆盖搜索流量跳出率分析、高跳出关键词识别、跳出原因诊断与改善建议等维度，输出搜索跳出分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "search-intent-matching", label: "搜索意图匹配", labelEn: "Intent Match",
    icon: Crosshair, color: "teal",
    colorClass: "text-teal-400", bgClass: "bg-teal-500/10", borderClass: "border-teal-500/30",
    desc: "用户搜索意图分类、关键词与商品匹配度、意图偏差识别与优化方向",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索意图匹配分析，覆盖用户搜索意图分类、关键词与商品匹配度、意图偏差识别与优化方向等维度，输出搜索意图匹配分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const SearchQualityAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={SEARCH_QUALITY_DIMENSIONS}
      title="搜索质量分析"
      titleIcon={Target}
    />
  );
};

export default SearchQualityAnalysis;
