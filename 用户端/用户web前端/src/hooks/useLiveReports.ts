/**
 * 分析报告「无刷新自动同步」（2026-11-10）
 *
 * 分析完成后后端会把最新报告写入缓存（analysis_report_cache），本 Hook 周期性拉取
 * GET /api/analysis/entries/latest-all，对比每个维度的 workflowRunId / generatedAt，
 * 只有内容真正变化时才回填对应维度 —— 页面无需刷新即可平滑显示最新分析结果。
 *
 * 行为约定：
 * - 页面切到后台（document.hidden）时暂停轮询，回到前台 / 窗口聚焦立即补一次；
 * - 首次加载尚未完成（缓存全是 undefined）时不比对，避免误报「有新数据」；
 * - 变化的维度会在 updatedCodes 中保留数秒，供 UI 展示「已自动更新」提示。
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { fetchAllLatestReports, type LatestReport } from "@/lib/report-api";

const DEFAULT_INTERVAL_MS = 20000;
const FLASH_MS = 8000;

/** 报告内容指纹：任一项变化即视为有新报告（不同工作流运行） */
export function reportSignature(report: LatestReport | null | undefined): string {
  if (!report || !report.found) return "";
  return [
    report.workflowRunId ?? "",
    report.generatedAt ?? "",
    (report.reportMarkdown ?? "").length,
    Array.isArray(report.chartPayloads) ? report.chartPayloads.length : 0,
  ].join("|");
}

export interface UseLiveReportsOptions {
  shopId: string;
  codes: string[];
  /** 页面当前的报告缓存引用（用于对比是否变化，需在每次渲染时同步） */
  cacheRef: React.MutableRefObject<Record<string, LatestReport | null | undefined>>;
  /** 收到变化时回填页面状态（只包含变化的维度） */
  onUpdate: (changed: Record<string, LatestReport>) => void;
  intervalMs?: number;
  enabled?: boolean;
}

export function useLiveReports({
  shopId,
  codes,
  cacheRef,
  onUpdate,
  intervalMs = DEFAULT_INTERVAL_MS,
  enabled = true,
}: UseLiveReportsOptions) {
  const [updatedCodes, setUpdatedCodes] = useState<string[]>([]);
  const [lastSyncedAt, setLastSyncedAt] = useState("");
  const [syncing, setSyncing] = useState(false);

  const busyRef = useRef(false);
  const flashTimerRef = useRef<number | null>(null);
  const codesRef = useRef(codes);
  codesRef.current = codes;
  const onUpdateRef = useRef(onUpdate);
  onUpdateRef.current = onUpdate;

  const sync = useCallback(async () => {
    if (!shopId || busyRef.current) return;
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    // 首次加载未完成（全部 undefined）时不比对，避免把「刚拉到」误判为「有新数据」
    const ready = Object.values(cacheRef.current).some((v) => v !== undefined);
    if (!ready) return;
    busyRef.current = true;
    setSyncing(true);
    try {
      const all = await fetchAllLatestReports(shopId, true);
      const changed: Record<string, LatestReport> = {};
      for (const code of codesRef.current) {
        const next = all[code];
        if (!next || !next.found) continue;
        if (reportSignature(next) !== reportSignature(cacheRef.current[code])) changed[code] = next;
      }
      const changedCodes = Object.keys(changed);
      if (changedCodes.length > 0) {
        onUpdateRef.current(changed);
        setUpdatedCodes(changedCodes);
        if (flashTimerRef.current) window.clearTimeout(flashTimerRef.current);
        flashTimerRef.current = window.setTimeout(() => setUpdatedCodes([]), FLASH_MS);
      }
      setLastSyncedAt(new Date().toISOString());
    } finally {
      busyRef.current = false;
      setSyncing(false);
    }
  }, [shopId, cacheRef]);

  useEffect(() => {
    if (!enabled || !shopId) return;
    const timer = window.setInterval(() => { void sync(); }, intervalMs);
    const onVisible = () => {
      if (document.visibilityState === "visible") void sync();
    };
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("focus", onVisible);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("focus", onVisible);
    };
  }, [enabled, shopId, intervalMs, sync]);

  useEffect(() => () => {
    if (flashTimerRef.current) window.clearTimeout(flashTimerRef.current);
  }, []);

  return { updatedCodes, lastSyncedAt, syncing, sync };
}
