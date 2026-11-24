/**
 * 报告数据表渲染（2026-11-10）
 *
 * 报告正文里的 Markdown 表格默认视为「数据展示」：可数值化的表格自动转换为
 * 折线图 / 柱状图 / 饼图（见 `@/lib/chart-contract`），不再用文字表格铺数据；
 * 纯文字表格（行动清单 / 话术 / 分工等）仍按表格展示。
 */

import { ChartCard } from "@/components/ChartCard";
import { DataHint } from "@/components/DataHint";
import { chartFromTable } from "@/lib/chart-contract";

const renderInline = (text: string): React.ReactNode => {
  const parts = String(text ?? "").split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**")) {
      return <strong key={i} className="font-semibold text-foreground">{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("`") && part.endsWith("`")) {
      return <code key={i} className="px-1 py-0.5 rounded bg-muted text-[12.5px] text-primary font-mono">{part.slice(1, -1)}</code>;
    }
    return part;
  });
};

export function ReportTableBlock({
  rows,
  title,
  keySeed,
}: {
  rows: string[][];
  title?: string;
  keySeed?: string;
}) {
  const chart = chartFromTable(rows, title, keySeed);
  if (chart) return <ChartCard chart={chart} plain />;
  if (!rows || rows.length === 0) return null;

  return (
    <DataHint>
      <div className="overflow-x-auto my-3 rounded-lg border border-border/60">
        <table className="w-full text-[12.5px] border-collapse">
          <thead>
            <tr className="bg-muted/50 border-b border-border">
              {rows[0]?.map((h, hi) => (
                <th key={hi} className="text-left py-2 px-3 font-semibold text-foreground">{renderInline(h)}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.slice(1).map((row, ri) => (
              <tr key={ri} className="border-b border-border/30 hover:bg-muted/20 transition-colors">
                {row.map((cell, ci) => (
                  <td key={ci} className="py-2 px-3 text-foreground/85">{renderInline(cell)}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </DataHint>
  );
}
