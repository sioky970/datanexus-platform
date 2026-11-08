import { Activity, PieChart, Target } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const SEARCH_TRAFFIC_DIMENSIONS: DimItem[] = [
  {
    code: "search-trend-diagnosis", label: "搜索流量趋势诊断", labelEn: "Trend",
    icon: Activity, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "搜索曝光量变化趋势、搜索流量周期性规律、流量增长与衰退信号分析",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索流量趋势诊断，覆盖搜索曝光量变化趋势、搜索流量周期性规律、流量增长与衰退信号分析等维度，输出搜索流量趋势诊断报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "search-traffic-composition", label: "搜索流量构成", labelEn: "Composition",
    icon: PieChart, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "各关键词流量贡献度、品牌词与通用词占比、搜索流量来源结构分析",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索流量构成分析，覆盖各关键词流量贡献度、品牌词与通用词占比、搜索流量来源结构分析等维度，输出搜索流量构成分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "search-traffic-forecast", label: "搜索流量预测", labelEn: "Forecast",
    icon: Target, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "基于历史趋势的搜索流量预测、旺季流量预估、流量波动风险预警",
    prompt: "请基于本店铺已录入的搜索流量数据执行搜索流量预测，覆盖基于历史趋势的搜索流量预测、旺季流量预估、流量波动风险预警等维度，输出搜索流量预测报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const SearchTrafficAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={SEARCH_TRAFFIC_DIMENSIONS}
      title="搜索流量分析"
      titleIcon={Activity}
    />
  );
};

export default SearchTrafficAnalysis;
