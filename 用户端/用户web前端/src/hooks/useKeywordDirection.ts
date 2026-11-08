/**
 * 关键词方向 AI 分析 Hook
 *
 * 读取 /api/keywords/direction（热搜词榜 + AI 方向报告），
 * 支持「重新分析」（POST regenerate，单用户后端单飞锁）。
 * 首次无缓存时后端同步生成报告，可能耗时 30-60s，loading 态给出预期提示。
 */

import { useCallback, useEffect, useState } from "react";
import {
  fetchKeywordDirection,
  regenerateKeywordDirection,
} from "@/lib/keyword-api";
import type { KwDirectionResult } from "@/lib/keyword-api";

export function useKeywordDirection() {
  const [data, setData] = useState<KwDirectionResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [regenerating, setRegenerating] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const d = await fetchKeywordDirection();
      setData(d);
    } catch (e: any) {
      setError(e?.message || "获取关键词方向分析失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const regenerate = useCallback(async () => {
    setRegenerating(true);
    setError("");
    try {
      const d = await regenerateKeywordDirection();
      setData(d);
    } catch (e: any) {
      setError(e?.message || "重新分析失败，请稍后重试");
    } finally {
      setRegenerating(false);
    }
  }, []);

  return { data, loading, regenerating, error, reload: load, regenerate };
}
