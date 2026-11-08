/**
 * 用户级页面布局 Hook
 *
 * 职责：
 * 1. 拉取数据清单(inventory)与已持久化的页面布局(page-layouts)。
 * 2. 计算生效布局：优先用已存 AI 布局；无则用确定性 buildAutoLayout 兜底。
 * 3. 按布局中 binding 引用的主题拉取灵活事实数据。
 * 4. 暴露 regenerate()：触发 AI 重新生成布局并落库（按需，非每次刷新）。
 *
 * 刷新页面只读已存布局 + 实时数据，不重复调用 AI（满足"AI 分析时确定、刷新复用"）。
 */

import { useState, useEffect, useCallback, useMemo } from "react";
import { apiJSON } from "@/lib/api-fetch";
import {
  buildAutoLayout,
  type DataInventory,
  type FlexRow,
  type PageLayout,
  type PageStyle,
} from "@/lib/flexibleLayout";

interface StoredLayoutResponse {
  id?: string;
  pageKey?: string;
  layout?: PageLayout;
  style?: PageStyle;
  version?: number;
  generatedBy?: string;
  generatedAt?: string;
}

export function usePageLayout(pageKey: string, shopId: string) {
  const [inventory, setInventory] = useState<DataInventory | null>(null);
  const [stored, setStored] = useState<StoredLayoutResponse | null>(null);
  const [factsBySubject, setFactsBySubject] = useState<Record<string, FlexRow[]>>({});
  const [loading, setLoading] = useState(true);
  const [generating, setGenerating] = useState(false);
  const [error, setError] = useState("");

  // 拉取清单 + 已存布局
  // force=true 时追加时间戳绕过浏览器/代理 HTTP 缓存，确保手动刷新拿到最新数据
  const loadMeta = useCallback(async (force?: boolean) => {
    if (!shopId) {
      setLoading(false);
      return;
    }
    setLoading(true);
    setError("");
    try {
      const cacheBust = force ? `&_t=${Date.now()}` : "";
      const [inv, lay] = await Promise.all([
        apiJSON<DataInventory>(`/api/operation-data/inventory?shopId=${encodeURIComponent(shopId)}${cacheBust}`),
        apiJSON<StoredLayoutResponse>(`/api/page-layouts?pageKey=${encodeURIComponent(pageKey)}&shopId=${encodeURIComponent(shopId)}${cacheBust}`),
      ]);
      setInventory(inv ?? { flexibleSubjects: [], fixedTypes: [] });
      setStored(lay?.layout ? lay : null);
    } catch (e: any) {
      setError(typeof e === "string" ? e : e?.message || "获取页面布局失败");
    } finally {
      setLoading(false);
    }
  }, [shopId, pageKey]);

  useEffect(() => {
    void loadMeta();
  }, [loadMeta]);

  // 生效布局：已存 AI 布局优先，否则确定性自动布局兜底
  const effectiveLayout = useMemo<PageLayout>(() => {
    if (stored?.layout?.blocks?.length) return stored.layout;
    return buildAutoLayout(inventory);
  }, [stored, inventory]);

  const isAILayout = !!stored?.layout?.blocks?.length;

  // 布局 binding 引用的主题集合
  const subjectsNeeded = useMemo(() => {
    const set = new Set<string>();
    (effectiveLayout.blocks ?? []).forEach((b) => {
      if (b.binding?.source === "flexible_subject" && b.binding.subject) {
        set.add(b.binding.subject);
      }
    });
    return Array.from(set);
  }, [effectiveLayout]);

  // 按主题拉取灵活事实数据
  useEffect(() => {
    if (!shopId || subjectsNeeded.length === 0) {
      setFactsBySubject({});
      return;
    }
    let cancelled = false;
    (async () => {
      const map: Record<string, FlexRow[]> = {};
      await Promise.all(
        subjectsNeeded.map(async (subj) => {
          try {
            const data = await apiJSON<{ rows?: FlexRow[] }>(
              `/api/operation-data/flexible-facts/query?shopId=${encodeURIComponent(shopId)}&subject=${encodeURIComponent(subj)}&limit=1000`
            );
            map[subj] = data?.rows ?? [];
          } catch {
            map[subj] = [];
          }
        })
      );
      if (!cancelled) setFactsBySubject(map);
    })();
    return () => {
      cancelled = true;
    };
  }, [shopId, subjectsNeeded]);

  // AI 重新生成布局（按需触发）
  const regenerate = useCallback(async () => {
    if (!shopId) return;
    setGenerating(true);
    setError("");
    try {
      await apiJSON(`/api/page-layouts/generate`, {
        method: "POST",
        body: JSON.stringify({ shopId, pageKey }),
      });
      await loadMeta();
    } catch (e: any) {
      setError(typeof e === "string" ? e : e?.message || "AI 生成布局失败");
    } finally {
      setGenerating(false);
    }
  }, [shopId, pageKey, loadMeta]);

  // 手动刷新：force=true 追加时间戳绕过浏览器/代理 HTTP 缓存
  const reload = useCallback(() => loadMeta(true), [loadMeta]);

  return {
    inventory,
    layout: effectiveLayout,
    style: effectiveLayout.style ?? stored?.style,
    factsBySubject,
    loading,
    generating,
    error,
    isAILayout,
    regenerate,
    reload,
  };
}
