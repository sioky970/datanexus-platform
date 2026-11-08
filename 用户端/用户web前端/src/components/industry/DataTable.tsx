/**
 * DataTable —— 行业数据动态列表渲染组件
 *
 * 根据 DeepSeek 返回的 data_lists_json 协议动态渲染 3 种列表样式：
 * rank（排行榜）/ table（数据表格）/ timeline（时间线）
 * 列定义由后端按行业特性生成，前端按 columns[].type 渲染不同单元格样式。
 */

import { TrendingUp, TrendingDown, Minus } from "lucide-react";
import type { IndustryDataList, ColumnType } from "@/lib/industry-api";
import { DataHint } from "@/components/DataHint";

interface DataTableProps {
  list: IndustryDataList;
}

function renderCell(value: unknown, type: ColumnType, rowIndex: number) {
  // 兼容历史数据：字面 \n / \t（AI 过度转义产物）还原为真实控制符
  const str = value == null ? "" : String(value).replace(/\\n/g, "\n").replace(/\\t/g, "\t");
  switch (type) {
    case "rank":
      return (
        <span className={`inline-flex items-center justify-center w-6 h-6 rounded-full text-xs font-bold ${
          rowIndex < 3 ? "bg-indigo-500/20 text-indigo-400" : "bg-muted text-muted-foreground"
        }`}>
          {rowIndex + 1}
        </span>
      );
    case "number":
      return <span className="font-mono font-semibold text-foreground">{str}</span>;
    case "currency":
      return <span className="font-mono text-emerald-400">¥{str}</span>;
    case "percent":
      // 兼容数据已带 % 的情况（如 DeepSeek 返回 "30%"），避免渲染成 "30%%"
      return <span className="font-mono text-amber-400">{str.endsWith("%") ? str : `${str}%`}</span>;
    case "trend": {
      const lower = str.toLowerCase();
      const isUp = lower.includes("up") || lower.includes("升") || lower.includes("涨");
      const isDown = lower.includes("down") || lower.includes("降") || lower.includes("跌");
      const Icon = isUp ? TrendingUp : isDown ? TrendingDown : Minus;
      const color = isUp ? "text-emerald-400" : isDown ? "text-red-400" : "text-muted-foreground";
      return (
        <span className={`inline-flex items-center gap-1 ${color}`}>
          <Icon size={14} /> {str}
        </span>
      );
    }
    case "date":
      return <span className="text-muted-foreground text-xs">{str}</span>;
    case "tag":
      return (
        <span className="inline-flex items-center px-2 py-0.5 rounded-full text-[11.5px] bg-indigo-500/15 text-indigo-400 border border-indigo-500/20">
          {str}
        </span>
      );
    default:
      return <span className="text-foreground">{str}</span>;
  }
}

export default function DataTable({ list }: DataTableProps) {
  const { columns, rows, list_type, title, description } = list;

  if (!rows?.length) {
    return (
      <DataHint>
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <h4 className="text-sm font-semibold text-foreground mb-1">{title}</h4>
          <p className="text-xs text-muted-foreground">暂无数据</p>
        </div>
      </DataHint>
    );
  }

  // 时间线样式
  if (list_type === "timeline") {
    return (
      <DataHint>
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <h4 className="text-sm font-semibold text-foreground mb-1">{title}</h4>
          {description && <p className="text-xs text-muted-foreground mb-3">{description}</p>}
          <div className="space-y-3">
          {rows.map((row, i) => {
            const dateCol = columns[0]?.key;
            const contentCol = columns[1]?.key;
            return (
              <div key={i} className="flex gap-3">
                <div className="flex flex-col items-center">
                  <div className="w-2.5 h-2.5 rounded-full bg-indigo-500 mt-1.5" />
                  {i < rows.length - 1 && <div className="w-px flex-1 bg-border" />}
                </div>
                <div className="flex-1 pb-2">
                  <p className="text-xs text-muted-foreground mb-0.5">{String(row[dateCol] ?? "")}</p>
                  <p className="text-sm text-foreground">{String(row[contentCol] ?? "")}</p>
                </div>
              </div>
            );
          })}
          </div>
        </div>
      </DataHint>
    );
  }

  // 排行榜样式（rank）：排名序号 + 全部列（表格形式，高信息密度）
  if (list_type === "rank") {
    // 组件已自带 # 序号列；跳过数据列中的排名列（type=rank），避免出现两列重复序号
    const visibleCols = columns.filter((col) => col.type !== "rank");
    return (
      <DataHint>
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <h4 className="text-sm font-semibold text-foreground mb-1">{title}</h4>
          {description && <p className="text-xs text-muted-foreground mb-3">{description}</p>}
          <div className="overflow-x-auto">
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-center font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap w-10">#</th>
                {visibleCols.map((col) => (
                  <th key={col.key} className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">{col.label}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, i) => (
                <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors">
                  <td className="px-2 py-2.5 text-center">
                    <span className={`inline-flex items-center justify-center w-6 h-6 rounded-full text-xs font-bold ${
                      i < 3 ? "bg-gradient-to-br from-amber-500/30 to-orange-500/30 text-amber-400" : "bg-muted text-muted-foreground"
                    }`}>
                      {i + 1}
                    </span>
                  </td>
                  {visibleCols.map((col) => (
                    <td key={col.key} className="px-2 py-2.5 align-top">
                      {renderCell(row[col.key], col.type, i)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          </div>
        </div>
      </DataHint>
    );
  }

  // 标准表格样式（table）
  return (
    <DataHint>
      <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
        <h4 className="text-sm font-semibold text-foreground mb-1">{title}</h4>
        {description && <p className="text-xs text-muted-foreground mb-3">{description}</p>}
        <div className="overflow-x-auto">
          <table className="w-full text-xs">
            <thead>
              <tr className="border-b border-border">
                {columns.map((col) => (
                  <th key={col.key} className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">
                    {col.label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, i) => (
                <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors">
                  {columns.map((col) => (
                    <td key={col.key} className="px-2 py-2.5 align-top">
                      {renderCell(row[col.key], col.type, i)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </DataHint>
  );
}
