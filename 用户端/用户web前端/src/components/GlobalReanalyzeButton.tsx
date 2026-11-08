/**
 * 全局「重新分析」按钮
 *
 * 上传新数据后，基于最新数据批量重新生成所有「已生成的」AI 分析报告
 * （覆盖店铺数据分组下全部 AI 分析页 + 分析报告页的已有维度）。
 * 只重新生成已存在的报告，不自动生成从未生成的维度，避免一次性触发海量 AI 调用。
 */
import { useState, useCallback, useEffect, useRef } from "react";
import { Sparkles, RefreshCw, X, Loader2, CheckCircle2, AlertTriangle, StopCircle } from "lucide-react";
import { reanalyzeExistingReports, type ReanalyzeSummary } from "@/lib/analysisRegistry";
import { fetchAllLatestReports } from "@/lib/report-api";
import {
  ANALYSIS_DATA_CHANGED_EVENT,
  ANALYSIS_REANALYZE_DONE_EVENT,
  notifyAnalysisReanalyzeDone,
} from "@/hooks/useOperationData";

const GlobalReanalyzeButton = () => {
  const [open, setOpen] = useState(false);
  // null=统计中, >=0=已有报告数
  const [existingCount, setExistingCount] = useState<number | null>(null);
  const [phase, setPhase] = useState<"idle" | "running" | "done">("idle");
  const [progress, setProgress] = useState({ done: 0, total: 0, current: "" });
  const [summary, setSummary] = useState<ReanalyzeSummary | null>(null);
  const abortRef = useRef(false);
  // 数据更新后高亮按钮
  const [dataStale, setDataStale] = useState(false);

  useEffect(() => {
    const onUploaded = () => setDataStale(true);
    const onDone = () => setDataStale(false);
    window.addEventListener(ANALYSIS_DATA_CHANGED_EVENT, onUploaded);
    window.addEventListener(ANALYSIS_REANALYZE_DONE_EVENT, onDone);
    return () => {
      window.removeEventListener(ANALYSIS_DATA_CHANGED_EVENT, onUploaded);
      window.removeEventListener(ANALYSIS_REANALYZE_DONE_EVENT, onDone);
    };
  }, []);

  const getShopId = () => localStorage.getItem("datanexus-report-shopId") || "";

  // 打开模态框时统计已有报告数量
  const handleOpen = useCallback(() => {
    const shopId = getShopId();
    setOpen(true);
    setPhase("idle");
    setSummary(null);
    setExistingCount(null);
    if (!shopId) {
      setExistingCount(-1); // 表示未绑定店铺
      return;
    }
    fetchAllLatestReports(shopId)
      .then((all) => {
        setExistingCount(Object.values(all).filter((r) => r?.found).length);
      })
      .catch(() => setExistingCount(0));
  }, []);

  const handleStart = useCallback(async () => {
    const shopId = getShopId();
    if (!shopId) return;
    abortRef.current = false;
    setPhase("running");
    setProgress({ done: 0, total: existingCount ?? 0, current: "准备中..." });
    const result = await reanalyzeExistingReports({
      shopId,
      onProgress: (done, total, current) => setProgress({ done, total, current }),
      shouldAbort: () => abortRef.current,
    });
    setSummary(result);
    setProgress({ done: result.total, total: result.total, current: "" });
    setPhase("done");
    // 全局重新分析完成后，通知各分析页清除「数据已更新」标记
    if (result.success > 0) {
      notifyAnalysisReanalyzeDone();
    }
  }, [existingCount]);

  const handleStop = useCallback(() => {
    abortRef.current = true;
  }, []);

  const handleClose = useCallback(() => {
    setOpen(false);
    setPhase("idle");
    setSummary(null);
  }, []);

  const shopId = getShopId();
  const progressPct = progress.total > 0 ? (progress.done / progress.total) * 100 : 0;

  return (
    <>
      {/* 触发按钮 */}
      <button
        onClick={handleOpen}
        title="基于最新上传数据重新生成所有已生成的 AI 分析报告"
        className={`h-9 rounded-xl border flex items-center gap-1.5 px-3 transition-colors ${
          dataStale
            ? "border-amber-400/70 bg-amber-500/15 text-amber-300 animate-pulse"
            : "bg-muted border-border text-muted-foreground hover:bg-accent hover:text-foreground"
        }`}
      >
        <Sparkles size={14} />
        <span className="text-xs font-medium">{dataStale ? "数据已更新 · 重新分析" : "重新分析"}</span>
      </button>

      {/* 模态框 */}
      {open && (
        <div className="fixed inset-0 z-[90] flex items-center justify-center bg-background/70 backdrop-blur-sm">
          <div className="w-[480px] max-w-[92vw] rounded-2xl border border-border bg-card shadow-2xl overflow-hidden">
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <div className="flex items-center gap-2">
                <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-amber-500 to-orange-500 flex items-center justify-center">
                  <Sparkles size={14} className="text-white" />
                </div>
                <span className="text-sm font-bold text-foreground">全局重新分析</span>
              </div>
              <button onClick={handleClose} className="w-8 h-8 rounded-lg flex items-center justify-center text-muted-foreground hover:bg-muted transition-colors">
                <X size={15} />
              </button>
            </div>

            <div className="p-5 space-y-4">
              {phase === "idle" && (
                <>
                  {existingCount === null && (
                    <div className="flex items-center gap-2 text-xs text-muted-foreground">
                      <Loader2 size={13} className="animate-spin" />
                      正在统计已生成的报告...
                    </div>
                  )}
                  {existingCount === -1 && (
                    <div className="flex items-start gap-2 text-xs text-amber-400">
                      <AlertTriangle size={13} className="mt-0.5 flex-shrink-0" />
                      <span>尚未绑定店铺。请先进入任一分析页面（如销售分析）选择店铺后，再执行全局重新分析。</span>
                    </div>
                  )}
                  {existingCount >= 0 && (
                    <>
                      <p className="text-xs text-foreground/85 leading-relaxed">
                        将基于<strong className="text-amber-400">最新上传的数据</strong>，重新生成当前店铺已生成的全部 AI 分析报告
                        <span className="font-bold text-foreground">（共 {existingCount} 份）</span>。
                      </p>
                      <p className="text-[11.5px] text-muted-foreground leading-relaxed">
                        重新生成会调用 AI 工作流并消耗 AI 额度，需逐份执行，耗时取决于报告数量。已生成之外的新维度不会被自动创建，如需生成请在各分析页点击「一键生成全部」。
                      </p>
                      <div className="flex gap-2 pt-1">
                        <button
                          onClick={handleStart}
                          disabled={existingCount === 0}
                          className="flex-1 flex items-center justify-center gap-1.5 px-3 py-2.5 text-xs font-semibold rounded-xl bg-amber-500 text-white hover:bg-amber-600 transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
                        >
                          <RefreshCw size={13} />
                          {existingCount === 0 ? "暂无已生成报告" : `开始重新分析（${existingCount} 份）`}
                        </button>
                        <button
                          onClick={handleClose}
                          className="px-4 py-2.5 text-xs font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors"
                        >
                          取消
                        </button>
                      </div>
                    </>
                  )}
                </>
              )}

              {phase === "running" && (
                <>
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold text-amber-400 flex items-center gap-1.5">
                      <Loader2 size={13} className="animate-spin" />
                      重新生成中
                    </span>
                    <span className="text-muted-foreground tabular-nums">
                      {progress.done}/{progress.total}
                    </span>
                  </div>
                  <div className="h-1.5 bg-muted rounded-full overflow-hidden">
                    <div className="h-full rounded-full bg-amber-400 transition-all duration-300" style={{ width: `${progressPct}%` }} />
                  </div>
                  <p className="text-[12.5px] text-foreground/80 truncate">{progress.current || "..."}</p>
                  <button
                    onClick={handleStop}
                    className="w-full flex items-center justify-center gap-1.5 px-3 py-2 text-[12.5px] font-medium rounded-xl border border-red-500/30 bg-red-500/5 text-red-400 hover:bg-red-500/10 transition-colors"
                  >
                    <StopCircle size={12} />
                    停止
                  </button>
                </>
              )}

              {phase === "done" && (
                <>
                  <div className="flex items-center gap-2">
                    {summary && summary.failed > 0 ? (
                      <AlertTriangle size={16} className="text-amber-400 flex-shrink-0" />
                    ) : (
                      <CheckCircle2 size={16} className="text-emerald-400 flex-shrink-0" />
                    )}
                    <span className="text-sm font-semibold text-foreground">
                      {summary?.aborted ? "已停止" : "全局重新分析完成"}
                    </span>
                  </div>
                  {summary && (
                    <div className="space-y-1 text-[12.5px]">
                      <p className="text-foreground/85">共 {summary.total} 份：成功 {summary.success}，失败 {summary.failed}。</p>
                      {summary.failed > 0 && (
                        <div className="max-h-28 overflow-y-auto rounded-lg bg-muted/40 p-2 space-y-1 scrollbar-thin">
                          {summary.items.filter((i) => !i.ok).map((i) => (
                            <p key={i.code} className="text-red-400">
                              {i.pageLabel} · {i.label}：{i.error}
                            </p>
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                  <button
                    onClick={handleClose}
                    className="w-full flex items-center justify-center gap-1.5 px-3 py-2.5 text-xs font-semibold rounded-xl bg-primary text-primary-foreground hover:bg-primary/90 transition-colors"
                  >
                    完成
                  </button>
                </>
              )}
            </div>
          </div>
        </div>
      )}
    </>
  );
};

export default GlobalReanalyzeButton;
