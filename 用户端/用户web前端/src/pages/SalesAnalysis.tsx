import { TrendingUp, Activity, AlertTriangle, Target } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const SALES_DIMENSIONS: DimItem[] = [
  {
    code: "sales-trend-diagnosis", label: "销售趋势诊断", labelEn: "Sales Trend",
    icon: TrendingUp, color: "indigo",
    colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30",
    desc: "日/周/月销售趋势、增长率、环比同比、季节性模式识别",
    prompt: "请基于本店铺已录入的经营数据执行销售趋势诊断，覆盖日/周/月销售趋势、增长率、环比同比、季节性模式识别等维度，输出销售趋势分析报告。",
  },
  {
    code: "peak-valley-analysis", label: "峰谷分析", labelEn: "Peak & Valley",
    icon: Activity, color: "amber",
    colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30",
    desc: "销售高峰/低谷时段、高峰驱动因素、品类与高峰关联",
    prompt: "请基于本店铺已录入的经营数据执行峰谷分析，聚焦销售高峰/低谷时段、高峰驱动因素、品类与高峰关联等维度，输出峰谷分析报告。",
  },
  {
    code: "anomaly-detection", label: "异常波动检测", labelEn: "Anomaly Detection",
    icon: AlertTriangle, color: "red",
    colorClass: "text-red-400", bgClass: "bg-red-500/10", borderClass: "border-red-500/30",
    desc: "异常波动识别、根因分析、对整体影响评估、恢复建议",
    prompt: "请基于本店铺已录入的经营数据执行异常波动检测，识别异常波动、根因分析、对整体影响评估、恢复建议等，输出异常波动检测报告。",
  },
  {
    code: "sales-forecast", label: "销售预测", labelEn: "Forecast",
    icon: Target, color: "cyan",
    colorClass: "text-cyan-400", bgClass: "bg-cyan-500/10", borderClass: "border-cyan-500/30",
    desc: "短期预测、置信区间、关键假设、风险提示",
    prompt: "请基于本店铺已录入的经营数据执行销售预测，包含短期预测、置信区间、关键假设、风险提示等，输出销售预测报告。",
  },
];

const SalesAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={SALES_DIMENSIONS}
      title="销售分析"
      titleIcon={TrendingUp}
      pageKey="sales-analysis"
    />
  );
};

export default SalesAnalysis;
