import { ClipboardList, BarChart3, CreditCard, RotateCcw } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const ORDER_DIMENSIONS: DimItem[] = [
  {
    code: "order-trends", label: "订单趋势分析", labelEn: "Order Trends",
    icon: BarChart3, color: "blue",
    colorClass: "text-blue-400", bgClass: "bg-blue-500/10", borderClass: "border-blue-500/30",
    desc: "订单量趋势、订单时段分布、订单波动规律与预测",
    prompt: "请基于本店铺已录入的经营数据执行订单趋势分析，覆盖订单量趋势、订单时段分布、订单波动规律与预测等维度，输出订单趋势分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "avg-order-value", label: "客单价分析", labelEn: "AOV Analysis",
    icon: CreditCard, color: "violet",
    colorClass: "text-violet-400", bgClass: "bg-violet-500/10", borderClass: "border-violet-500/30",
    desc: "客单价趋势、客单价分布区间、客单价驱动因素与提升策略",
    prompt: "请基于本店铺已录入的经营数据执行客单价分析，覆盖客单价趋势、客单价分布区间、客单价驱动因素与提升策略等维度，输出客单价分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
  {
    code: "return-analysis", label: "退货分析", labelEn: "Returns",
    icon: RotateCcw, color: "red",
    colorClass: "text-red-400", bgClass: "bg-red-500/10", borderClass: "border-red-500/30",
    desc: "退货率趋势、退货原因分析、高退货商品识别、退货改善策略",
    prompt: "请基于本店铺已录入的经营数据执行退货分析，覆盖退货率趋势、退货原因分析、高退货商品识别、退货改善策略等维度，输出退货分析报告。分析完成后，在报告末尾必须包含一个「总体小结」部分，总结本报告的核心发现与关键建议。",
  },
];

const OrderAnalysis = () => {
  return (
    <AnalysisPage
      dimensions={ORDER_DIMENSIONS}
      title="订单分析"
      titleIcon={ClipboardList}
      pageKey="order-analysis"
    />
  );
};

export default OrderAnalysis;
