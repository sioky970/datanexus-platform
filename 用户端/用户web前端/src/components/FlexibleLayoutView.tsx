/**
 * 灵活布局渲染器
 *
 * 接收「页面布局 blocks」（可含数据绑定 binding）+ 已取好的灵活事实数据，
 * 把带 binding 的块解析为具体 AIReportBlocks Block 后统一渲染；
 * 无 binding 的结构性块（hero/section/callout/markdown 等）直接渲染。
 * ai_report 类型的块携带 aiOutput（markdown + chartPayloads），直接渲染 AI 分析结果。
 */

import { renderBlock, type Block } from "@/components/AIReportBlocks";
import { resolveBoundBlock, type FlexRow, type LayoutBlock, type PageStyle } from "@/lib/flexibleLayout";
import { ChartCard, renderMarkdown } from "@/components/AnalysisPanel";
import type { ChartPayload } from "@/lib/flexibleLayout";

interface FlexibleLayoutViewProps {
  blocks: LayoutBlock[];
  factsBySubject: Record<string, FlexRow[]>;
  style?: PageStyle;
}

// 渲染 AI 报告块（markdown + 图表）
function renderAIReportBlock(block: LayoutBlock) {
  const ai = block.aiOutput;
  if (!ai) return null;
  return (
    <div className="space-y-4">
      {ai.chartPayloads && ai.chartPayloads.length > 0 && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-3">
          {ai.chartPayloads.map((chart: ChartPayload) => (
            <ChartCard key={chart.key} chart={chart} />
          ))}
        </div>
      )}
      {ai.markdown && (
        <div className="rounded-2xl border border-border bg-card p-5 sm:p-6">
          {renderMarkdown(ai.markdown)}
        </div>
      )}
    </div>
  );
}

export function FlexibleLayoutView({ blocks, factsBySubject }: FlexibleLayoutViewProps) {
  const rendered: (Block | React.ReactNode)[] = [];
  for (const b of blocks) {
    if (b.type === "ai_report") {
      // AI 报告块：直接渲染 markdown + 图表
      rendered.push(renderAIReportBlock(b));
    } else if (b.binding && b.binding.source === "flexible_subject") {
      const rows = factsBySubject[b.binding.subject ?? ""] ?? [];
      const concrete = resolveBoundBlock(b, rows);
      if (concrete) rendered.push(concrete);
    } else {
      // 结构性块：AI/自动布局产出的视觉块，直接按 Block 渲染
      rendered.push(b as unknown as Block);
    }
  }
  if (rendered.length === 0) return null;
  return <div className="space-y-4">{(rendered as React.ReactNode[]).map((b, i) => {
    if (typeof b === "object" && b !== null && "type" in b) {
      return renderBlock(b as unknown as Block, i);
    }
    return b;
  })}</div>;
}

export default FlexibleLayoutView;
