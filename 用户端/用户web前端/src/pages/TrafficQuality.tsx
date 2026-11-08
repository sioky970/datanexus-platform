import { Gauge, Shield, Zap, Wallet } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const TRAFFIC_QUALITY_DIMENSIONS: DimItem[] = [
  {
    code: "traffic-quality-score", label: "流量质量评估", labelEn: "Quality Score",
    icon: Shield, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "流量真实性评估、有效流量占比、异常流量识别、流量质量评分",
    prompt: "请基于本店铺已录入的经营数据执行流量质量评估，覆盖流量真实性评估、有效流量占比、异常流量识别、流量质量评分等维度，输出流量质量评估报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "traffic-efficiency", label: "流量效率分析", labelEn: "Efficiency",
    icon: Zap, color: "teal",
    colorClass: "text-teal-400", bgClass: "bg-teal-500/10", borderClass: "border-teal-500/30",
    desc: "各渠道CTR、转化率、UV价值对比、流量效率趋势与优化方向",
    prompt: "请基于本店铺已录入的经营数据执行流量效率分析，覆盖各渠道CTR、转化率、UV价值对比、流量效率趋势与优化方向等维度，输出流量效率分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "traffic-cost", label: "流量成本分析", labelEn: "Cost",
    icon: Wallet, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "各渠道获客成本、CPC/CPM 分析、流量投入产出比、成本优化建议",
    prompt: "请基于本店铺已录入的经营数据执行流量成本分析，覆盖各渠道获客成本、CPC/CPM分析、流量投入产出比、成本优化建议等维度，输出流量成本分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const TrafficQuality = () => {
  return (
    <AnalysisPage
      dimensions={TRAFFIC_QUALITY_DIMENSIONS}
      title="流量质量分析"
      titleIcon={Gauge}
      pageKey="traffic-quality"
    />
  );
};

export default TrafficQuality;
