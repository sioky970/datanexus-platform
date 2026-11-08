/**
 * ResultSummary · 采集结果概览（成功/失败/跳过页数 + 耗时 + 数据日期）
 * 数据来自 sidecar /run/status 的 lastRun（Rust 代理 sidecar_run_status）。
 */
import { CheckCircle2, XCircle, SkipForward, Clock, CalendarDays } from "lucide-react";

export interface LastRunResult {
  ok?: boolean;
  startedAt?: string;
  finishedAt?: string;
  elapsedSec?: number;
  error?: string;
  result?: {
    flowName?: string;
    date?: string;
    pageTotal?: number;
    pageSuccess?: number;
    pageFailed?: number;
    pageSkipped?: number;
  };
}

interface ResultSummaryProps {
  lastRun: LastRunResult | null;
}

export default function ResultSummary({ lastRun }: ResultSummaryProps) {
  if (!lastRun) return null;

  const r = lastRun.result || {};
  const ok = lastRun.ok && !(r.pageFailed && r.pageFailed > 0);
  const elapsed = lastRun.elapsedSec ?? 0;
  const minutes = Math.floor(elapsed / 60);
  const secs = elapsed % 60;

  return (
    <div className="rounded-xl border border-border bg-muted/20 px-4 py-3 text-[13px] space-y-2">
      <div className="flex items-center gap-2">
        {ok ? (
          <CheckCircle2 size={14} className="text-emerald-400 shrink-0" />
        ) : (
          <XCircle size={14} className="text-red-400 shrink-0" />
        )}
        <span className={`font-semibold ${ok ? "text-emerald-400" : "text-red-400"}`}>
          {ok ? "采集完成" : "采集失败"}
        </span>
        {r.flowName && <span className="text-muted-foreground">· {r.flowName}</span>}
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
        <div className="px-2 py-1.5 rounded-lg bg-muted/40">
          <div className="flex items-center gap-1 text-[11px] text-muted-foreground">
            <CalendarDays size={10} /> 数据日期
          </div>
          <div className="text-xs font-semibold text-foreground mt-0.5">{r.date || "—"}</div>
        </div>
        <div className="px-2 py-1.5 rounded-lg bg-muted/40">
          <div className="text-[11px] text-muted-foreground">页面总数</div>
          <div className="text-xs font-semibold text-foreground mt-0.5">{r.pageTotal ?? 0}</div>
        </div>
        <div className="px-2 py-1.5 rounded-lg bg-emerald-500/10">
          <div className="text-[11px] text-emerald-300/70">成功</div>
          <div className="text-xs font-semibold text-emerald-400 mt-0.5">{r.pageSuccess ?? 0}</div>
        </div>
        <div className="px-2 py-1.5 rounded-lg bg-red-500/10">
          <div className="text-[11px] text-red-300/70">失败</div>
          <div className="text-xs font-semibold text-red-400 mt-0.5">{r.pageFailed ?? 0}</div>
        </div>
        <div className="px-2 py-1.5 rounded-lg bg-amber-500/10">
          <div className="text-[11px] text-amber-300/70">跳过</div>
          <div className="text-xs font-semibold text-amber-400 mt-0.5">{r.pageSkipped ?? 0}</div>
        </div>
      </div>

      <div className="flex items-center gap-1 text-muted-foreground">
        <Clock size={11} className="shrink-0" />
        耗时 {minutes > 0 ? `${minutes} 分 ${secs} 秒` : `${secs} 秒`}
        {lastRun.error && <span className="text-red-400">· {lastRun.error}</span>}
      </div>
    </div>
  );
}