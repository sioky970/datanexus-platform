/**
 * 通用页面加载动画组件
 *
 * 统一风格：旋转图标 + 进度条 + 文字提示
 * 纯前端视觉反馈，不阻塞后端数据请求
 */

import { Loader2 } from "lucide-react";

interface PageLoadingProps {
  /** 加载提示文字 */
  text?: string;
  /** 图标颜色类，如 "text-primary" */
  iconColorClass?: string;
  /** 图标背景类，如 "bg-primary/10" */
  iconBgClass?: string;
  /** 进度条宽度百分比（用于动画效果） */
  progressWidth?: number;
}

export default function PageLoading({
  text = "加载中...",
  iconColorClass = "text-primary",
  iconBgClass = "bg-primary/10",
  progressWidth = 40,
}: PageLoadingProps) {
  return (
    <div className="flex flex-col items-center justify-center h-full py-16">
      <div className={`w-14 h-14 rounded-2xl ${iconBgClass} flex items-center justify-center mb-4`}>
        <Loader2 size={26} className={`${iconColorClass} animate-spin`} />
      </div>
      <p className="text-sm font-medium text-muted-foreground mb-4">{text}</p>
      <div className="w-48 h-1 rounded-full bg-muted overflow-hidden">
        <div
          className="h-full bg-primary rounded-full animate-pulse"
          style={{ width: `${progressWidth}%` }}
        />
      </div>
    </div>
  );
}
