/**
 * DataHint —— 数据/表格/图表统一悬浮提示
 *
 * 全站约定：所有承载数据的数据表格与图表容器，鼠标悬浮其上时
 * 统一显示「数据为市场公开，仅供分析参考」提示，用于风险与口径声明。
 *
 * 用法一（包裹容器整体，最常用）：
 *   <DataHint><div className="bg-card ...">...</div></DataHint>
 * 用法二（已有根元素需作为触发元素、不能再套一层 div 时）：
 *   直接使用 ui/tooltip 的 Tooltip / TooltipTrigger / TooltipContent，
 *   并把 DATA_DISCLAIMER 作为提示内容。
 */

import type { ReactNode } from "react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

/** 数据悬浮提示统一文案 */
export const DATA_DISCLAIMER = "数据为市场公开，仅供分析参考";

interface DataHintProps {
  children: ReactNode;
  /** 需要参与布局时透传给外层触发元素（如 h-[300px]、flex-1 等） */
  className?: string;
}

export function DataHint({ children, className }: DataHintProps) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <div className={cn(className)}>{children}</div>
      </TooltipTrigger>
      <TooltipContent side="top" sideOffset={8}>
        {DATA_DISCLAIMER}
      </TooltipContent>
    </Tooltip>
  );
}

export default DataHint;