import { Footprints, Route, Clock, Brain } from "lucide-react";
import { AnalysisPage, type DimItem } from "@/components/AnalysisPanel";

export const USER_BEHAVIOR_DIMENSIONS: DimItem[] = [
  {
    code: "user-path", label: "用户路径分析", labelEn: "User Path",
    icon: Route, color: "blue",
    colorClass: "text-blue-400", bgClass: "bg-blue-500/10", borderClass: "border-blue-500/30",
    desc: "用户浏览路径、关键页面流转、入口与出口分析、路径优化建议",
    prompt: "请基于本店铺已录入的经营数据执行用户路径分析，覆盖用户浏览路径、关键页面流转、入口与出口分析、路径优化建议等维度，输出用户路径分析报告。",
  },
  {
    code: "page-dwell", label: "页面停留分析", labelEn: "Page Dwell",
    icon: Clock, color: "violet",
    colorClass: "text-violet-400", bgClass: "bg-violet-500/10", borderClass: "border-violet-500/30",
    desc: "页面停留时长、跳出率分析、高粘性页面特征、页面体验优化",
    prompt: "请基于本店铺已录入的经营数据执行页面停留分析，覆盖页面停留时长、跳出率分析、高粘性页面特征、页面体验优化等维度，输出页面停留分析报告。",
  },
  {
    code: "behavior-pattern", label: "行为模式识别", labelEn: "Patterns",
    icon: Brain, color: "teal",
    colorClass: "text-teal-400", bgClass: "bg-teal-500/10", borderClass: "border-teal-500/30",
    desc: "用户行为模式分类、高价值行为识别、行为时段规律、个性化运营建议",
    prompt: "请基于本店铺已录入的经营数据执行行为模式识别分析，覆盖用户行为模式分类、高价值行为识别、行为时段规律、个性化运营建议等维度，输出行为模式分析报告。",
  },
];

const UserBehavior = () => {
  return (
    <AnalysisPage
      dimensions={USER_BEHAVIOR_DIMENSIONS}
      title="用户行为分析"
      titleIcon={Footprints}
    />
  );
};

export default UserBehavior;
