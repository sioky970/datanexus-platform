import { useCallback, useEffect, useRef, useState } from "react";
import {
  ensureDataPreparation,
  fetchDataPrepStatus,
  type PrepStatus,
} from "../lib/data-prep-api";

// 轮询间隔：编排进行中 / 等待采集数据 4s（跟踪进度与捕捉编排启动）；
// 已完成或空闲（有失败阶段等手动处理）30s 低频守望，用于捕捉
// 「每日自动采集入库 → 后端编排自动启动（触发点 A）」后的过渡层展示
const POLL_ACTIVE_MS = 4000;
const POLL_IDLE_MS = 30_000;

/**
 * 数据准备编排状态轮询 hook
 *
 * - 启用时只查询状态（2026-09-15 约定：登录不触发采集与报告重新分析）；
 *   编排由「每日采集入库后端自动启动（触发点 A）」或用户手动重试发起
 * - waitingData（暂无采集数据）期间改用 ensure 轮询兜底：数据落库后由前端侧
 *   也能拉起编排（不依赖采集回调的触发点 A），避免编排无人启动的空转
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

  // 下次轮询延迟：无状态/运行中/等待数据 → 活跃间隔；完成或空闲 → 低频守望
  const nextDelay = (s: PrepStatus | null) =>
    !s || s.running || s.waitingData ? POLL_ACTIVE_MS : POLL_IDLE_MS;

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;

    const tick = async () => {
      const s = statusRef.current?.waitingData ? await retry() : await refresh();
      if (cancelled) return;
      timerRef.current = window.setTimeout(tick, nextDelay(s));
    };

    (async () => {
      // 首次只查询状态，不调用 ensure：登录/进入应用不主动触发编排与重新分析
      const first = await refresh();
      if (cancelled) return;
      timerRef.current = window.setTimeout(tick, nextDelay(first));
    })();

    // 标签页重新可见时立即刷新一次：浏览器后台节流会让定时器稀疏/暂停，
    // 回到前台若不主动拉一次，过渡层会停留在挂起前的旧进度（看似「卡住」）
    const onVisibility = () => {
      if (document.visibilityState !== "visible") return;
      void (statusRef.current?.waitingData ? retry() : refresh());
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
