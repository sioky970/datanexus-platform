import { useState } from "react";
import {
  CheckCircle2,
  Loader2,
  XCircle,
  MinusCircle,
  Circle,
  Sparkles,
  RefreshCw,
  Database,
} from "lucide-react";
import { Progress } from "./ui/progress";
import { Button } from "./ui/button";
import { PREP_STAGE_META, type PrepStatus, type PrepStage } from "../lib/data-prep-api";

interface DataPrepOverlayProps {
  isDark: boolean;
  status: PrepStatus;
  /** 失败重试：重新拉取状态（后端 ensure 超过节流窗口会重启编排） */
  onRetry?: () => void;
}

function StageIcon({ stage }: { stage: PrepStage }) {
  switch (stage.status) {
    case "done":
      return <CheckCircle2 size={18} className="shrink-0 text-emerald-500" />;
    case "running":
      return <Loader2 size={18} className="shrink-0 animate-spin text-indigo-400" />;
    case "failed":
      return <XCircle size={18} className="shrink-0 text-destructive" />;
    case "skipped":
      return <MinusCircle size={18} className="shrink-0 text-slate-500" />;
    default:
      return <Circle size={18} className="shrink-0 text-slate-600" />;
  }
}

/**
 * 数据准备过渡面板：采集数据入库后，等待 AI 生成（行业数据 / 经营日报 / 总体分析）
 * 期间的全覆盖过渡层。带总进度条与分阶段清单，全部完成后由 Index.tsx 摘除
 * 并触发各页面重新挂载拉取数据。
 */
const DataPrepOverlay = ({ isDark, status, onRetry }: DataPrepOverlayProps) => {
  const d = isDark;
  const [retrying, setRetrying] = useState(false);
  const hasFailed = status.stages.some((s) => s.status === "failed") || Boolean(status.error);

  const handleRetry = async () => {
    if (!onRetry || retrying) return;
    setRetrying(true);
    try {
      await onRetry();
    } finally {
      setRetrying(false);
    }
  };

  return (
    <div className={`flex h-full w-full items-center justify-center ${d ? "bg-slate-950/80" : "bg-slate-50/80"} backdrop-blur-sm`}>
      <div className={`w-full max-w-lg rounded-2xl border p-6 shadow-2xl ${d ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white"}`}>
        {/* 标题 */}
        <div className="mb-5 flex items-center gap-3">
          <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-indigo-500/15 text-indigo-400">
            {status.waitingData ? <Database size={22} /> : <Sparkles size={22} />}
          </div>
          <div className="min-w-0">
            <h2 className={`text-base font-semibold ${d ? "text-white" : "text-slate-900"}`}>
              {status.waitingData ? "等待店铺采集数据…" : "AI 正在准备您的经营数据"}
            </h2>
            <p className={`text-xs ${d ? "text-slate-400" : "text-slate-500"}`}>
              {status.waitingData
                ? "采集数据入库后，可在此按需发起行业数据与分析报告生成"
                : "数据生成完成后即可查看各页面分析结果，请稍候"}
            </p>
          </div>
        </div>

        {/* 总进度条 */}
        <div className="mb-1 flex items-baseline justify-between">
          <span className={`text-xs font-medium ${d ? "text-slate-400" : "text-slate-500"}`}>总体进度</span>
          <span className={`text-sm font-semibold tabular-nums ${d ? "text-white" : "text-slate-900"}`}>{status.overall}%</span>
        </div>
        <Progress value={status.overall} className="h-2.5" />

        {/* 阶段清单 */}
        <div className="mt-5 space-y-3">
          {status.stages.map((stage) => {
            const meta = PREP_STAGE_META[stage.key];
            return (
              <div key={stage.key} className="flex items-start gap-3">
                <div className="pt-0.5">
                  <StageIcon stage={stage} />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className={`text-sm font-medium ${stage.status === "skipped" ? (d ? "text-slate-500" : "text-slate-400") : d ? "text-slate-200" : "text-slate-800"}`}>
                      {meta?.title ?? stage.key}
                    </span>
                    {stage.status === "running" && (
                      <span className="text-xs tabular-nums text-indigo-400">{stage.progress}%</span>
                    )}
                  </div>
                  {stage.message && (
                    <p className={`mt-0.5 truncate text-xs ${stage.status === "failed" ? "text-destructive" : d ? "text-slate-500" : "text-slate-500"}`}>
                      {stage.message}
                    </p>
                  )}
                  {stage.status === "running" && (
                    <Progress value={stage.progress} className="mt-1.5 h-1" />
                  )}
                </div>
              </div>
            );
          })}
        </div>

        {/* 检查失败提示 */}
        {status.error && (
          <p className="mt-4 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
            {status.error}
          </p>
        )}

        {/* 失败重试 */}
        {hasFailed && onRetry && (
          <div className="mt-5 flex justify-end">
            <Button size="sm" variant="outline" onClick={handleRetry} disabled={retrying} className="gap-2">
              {retrying ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
              重试失败阶段
            </Button>
          </div>
        )}
      </div>
    </div>
  );
};

export default DataPrepOverlay;
