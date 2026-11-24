import { useCallback, useEffect, useRef, useState } from "react";
import {
  ensureDataPreparation,
  fetchDataPrepStatus,
  type PrepStatus,
} from "../lib/data-prep-api";

// 轮询间隔：编排进行中 4s（跟踪进度）；已完成或空闲（有失败阶段等手动处理）
// 30s 低频守望，保证用户在别处显式发起的编排也能在本页展示进度
const POLL_ACTIVE_MS = 4000;
const POLL_IDLE_MS = 30_000;

/**
 * 数据准备编排状态轮询 hook
 *
 * - 采集与内容生成解耦（2026-11-10）：本 hook 只查询状态，任何情况都不调用 ensure，
 *   AI 内容（行业数据 / 日报总结 / 总体分析）仅在用户显式操作时生成
 *   （报表页「重新分析」、客户端「分析生成」页「补齐缺失」、失败重试）
 * - 编排运行中（running）每 4s 轮询进度；已完成/空闲降为 30s 低频守望
 */
export function useDataPreparation(enabled: boolean) {
  const [status, setStatus] = useState<PrepStatus | null>(null);
  const [ready, setReady] = useState(false);
  const timerRef = useRef<number | null>(null);
  const statusRef = useRef<PrepStatus | null>(null);

  const clearTimer = useCallback(() => {
    if (timerRef.current) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  /** 拉取一次状态（只观察，不触发编排） */
  const refresh = useCallback(async (): Promise<PrepStatus | null> => {
    try {
      const s = await fetchDataPrepStatus();
      statusRef.current = s;
      setStatus(s);
      setReady(true);
      return s;
    } catch {
      return null;
    }
  }, []);

  /** 显式重试：调用 ensure（后端对已结束任务超过节流窗口会重启失败编排） */
  const retry = useCallback(async (): Promise<PrepStatus | null> => {
    try {
      const s = await ensureDataPreparation();
      statusRef.current = s;
      setStatus(s);
      setReady(true);
      return s;
    } catch {
      return null;
    }
  }, []);

  // 下次轮询延迟：无状态/运行中 → 活跃间隔；完成或空闲 → 低频守望
  const nextDelay = (s: PrepStatus | null) =>
    !s || s.running ? POLL_ACTIVE_MS : POLL_IDLE_MS;

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;

    const tick = async () => {
      const s = await refresh();
      if (cancelled) return;
      timerRef.current = window.setTimeout(tick, nextDelay(s));
    };

    (async () => {
      const first = await refresh();
      if (cancelled) return;
      timerRef.current = window.setTimeout(tick, nextDelay(first));
    })();

    // 标签页重新可见时立即刷新一次：浏览器后台节流会让定时器稀疏/暂停，
    // 回到前台若不主动拉一次，过渡层会停留在挂起前的旧进度（看似「卡住」）
    const onVisibility = () => {
      if (document.visibilityState !== "visible") return;
      void refresh();
    };
    document.addEventListener("visibilitychange", onVisibility);

    return () => {
      cancelled = true;
      clearTimer();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [enabled, refresh, retry, clearTimer]);

  return { status, ready, refresh, retry };
}
