import { Crosshair, Funnel, AlertTriangle, Rocket } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const CONVERSION_DIMENSIONS: DimItem[] = [
  {
    code: "funnel-diagnosis", label: "转化漏斗诊断", labelEn: "Funnel",
    icon: Funnel, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "漏斗各环节转化率、漏斗健康度评估、漏斗趋势分析与对标",
    prompt: "请基于本店铺已录入的经营数据执行转化漏斗诊断，覆盖漏斗各环节转化率、漏斗健康度评估、漏斗趋势分析与对标等维度，输出转化漏斗诊断报告。",
  },
  {
    code: "conversion-bottleneck", label: "转化率瓶颈", labelEn: "Bottleneck",
    icon: AlertTriangle, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "转化率瓶颈识别、流失环节定位、瓶颈根因分析与影响评估",
    prompt: "请基于本店铺已录入的经营数据执行转化率瓶颈分析，覆盖转化率瓶颈识别、流失环节定位、瓶颈根因分析与影响评估等维度，输出转化率瓶颈分析报告。",
  },
  {
    code: "conversion-optimization", label: "转化优化策略", labelEn: "Optimization",
    icon: Rocket, color: "emerald",
    colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30",
    desc: "转化率提升策略、A/B测试方向、各环节优化建议与预期效果",
    prompt: "请基于本店铺已录入的经营数据执行转化优化策略分析，覆盖转化率提升策略、A/B测试方向、各环节优化建议与预期效果等维度，输出转化优化策略报告。",
  },
];

const ConversionAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={CONVERSION_DIMENSIONS}
      title="转化分析"
      titleIcon={Crosshair}
      pageKey="conversion-analysis"
    />
  );
};

export default ConversionAnalysis;
