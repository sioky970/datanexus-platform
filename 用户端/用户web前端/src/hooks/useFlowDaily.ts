/**
 * 采集流程组汇总报告（flow_daily）Hook
 *
 * 读取 Windows 桌面端采集流程组逐页采集后汇总入库的每日店铺数据
 * （merchant_daily_data source_type=flow_daily），作为「店铺数据」分组各页面的
 * 每日数据源。当所选日期范围内无 flow_daily 数据时，页面回退到
 * /api/operation-data/facts（useOperationData）渲染。
 *
 * 事件联动：监听 operation-data-changed 与 flow-daily-changed，采集/上传完成后
 * 通知页面自动刷新（新增数据后调用 notifyFlowDailyChanged() 即可）。
 */

import { useState, useEffect, useCallback } from "react";
import { apiJSON } from "@/lib/api-fetch";
import type { DateRange } from "@/components/DateRangeSelector";
import type { FlowDailyRecord } from "@/lib/flowMetric";

/** 采集流程组汇总数据变更事件 */
export const FLOW_DAILY_CHANGED_EVENT = "datanexus:flow-daily-changed";

/** 通知所有页面：flow_daily 数据已变更，请重新拉取 */
export function notifyFlowDailyChanged() {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new CustomEvent(FLOW_DAILY_CHANGED_EVENT));
  }
}

export interface FlowDailyDate {
  date: string;
  updatedAt: string;
}

const FLOW_SOURCE_TYPE = "flow_daily";
// 日期检索上限：daily-raw/dates 后端 limit 上限 365；近90天/上月等预设
// 范围可能超过 30 天，提高到 90 保证「近90天」「上月」等检索范围数据完整。
const FLOW_LIMIT = 90;
// 单日明细请求超时：daily-raw 单条约 140KB，偶发 4-5s；超过 15s 视为失败，避免 loading 挂死
const DAILY_RAW_TIMEOUT_MS = 15_000;
// 同 URL 短期复用：/app 下多个页面各自调用本 hook，同一日期不再重复拉取
const RAW_TTL_MS = 30_000;
const rawCache = new Map<string, { at: number; data: FlowDailyRecord }>();

async function fetchDailyRaw(url: string): Promise<FlowDailyRecord> {
  const hit = rawCache.get(url);
  if (hit && Date.now() - hit.at < RAW_TTL_MS) return hit.data;
  const data = await apiJSON<FlowDailyRecord>(url, undefined, { timeoutMs: DAILY_RAW_TIMEOUT_MS });
  rawCache.set(url, { at: Date.now(), data });
  return data;
}

export function useFlowDaily(dateRange?: DateRange | null) {
  // 直接从缓存初始化 shopId，避免首渲染空 shopId 先发一波请求
  const [shopId, setShopId] = useState<string>(() => localStorage.getItem("datanexus_shop_id") || "");
  const [dates, setDates] = useState<FlowDailyDate[]>([]);
  /** 日期范围内的 flow_daily 记录（按日期正序，旧 → 新） */
  const [records, setRecords] = useState<FlowDailyRecord[]>([]);
  /** 范围内最近一条记录 */
  const [latest, setLatest] = useState<FlowDailyRecord | null>(null);
  /** 所选范围内是否存在 flow_daily 数据 */
  const [found, setFound] = useState(false);
  /**
   * 回退展示日期：所选范围内无采集记录（如新一日尚未采集）时，
   * 自动回退展示历史最近一次采集的数据，此字段为该次采集日期；
   * 范围内命中数据时为空串。页面可据此提示「展示最近一次采集数据」。
   */
  const [fallbackDate, setFallbackDate] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  // 店铺口径是否已确认；未确认且无缓存时不发 __default__ 预请求
  const [shopReady, setShopReady] = useState(false);

  // Step 1: 校验/纠正 shopId（复用 /api/shops）
  const fetchShop = useCallback(async () => {
    const cached = localStorage.getItem("datanexus_shop_id");
    if (cached) setShopId(cached);
    try {
      const data = await apiJSON<{ rows?: { id: string }[] }>("/api/shops");
      const list = data.rows ?? [];
      if (list.length > 0) {
        const validId = cached && list.some(s => s.id === cached) ? cached : list[0].id;
        setShopId(validId);
        localStorage.setItem("datanexus_shop_id", validId);
      } else {
        setShopId("");
        localStorage.removeItem("datanexus_shop_id");
      }
    } catch {
      // 静默：沿用缓存 shopId
    } finally {
      setShopReady(true);
    }
  }, []);

  // Step 2: 拉取日期列表 + 范围内各日记录
  const fetchData = useCallback(async (sid?: string, force?: boolean) => {
    const effectiveSid = sid || "__default__";
    const cacheBust = force ? `&_t=${Date.now()}` : "";
    setLoading(true);
    setError("");
    try {
      const datesData = await apiJSON<{ dates?: FlowDailyDate[] }>(
        `/api/operation-data/daily-raw/dates?sourceType=${FLOW_SOURCE_TYPE}&limit=${FLOW_LIMIT}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
      );
      const d = datesData.dates ?? [];
      setDates(d);
      // 按日期范围过滤；无范围时取全部
      const inRange = dateRange
        ? d.filter(x => x.date >= dateRange.startDate && x.date <= dateRange.endDate)
        : d;
      if (inRange.length === 0) {
        // 业务约定（2026-09-16）：范围内无采集记录（如新一日尚未采集）时，
        // 回退展示历史最近一次采集的数据，而不是清空页面。
        const lastDate = d.length > 0 ? d.reduce((a, b) => (a.date > b.date ? a : b)).date : "";
        if (!lastDate) {
          setRecords([]);
          setLatest(null);
          setFound(false);
          setFallbackDate("");
          return;
        }
        const rec = await fetchDailyRaw(
          `/api/operation-data/daily-raw?date=${lastDate}&sourceType=${FLOW_SOURCE_TYPE}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
        ).catch(() => null as unknown as FlowDailyRecord);
        const valid = rec && rec.found ? [rec] : [];
        setRecords(valid);
        setLatest(valid[0] || null);
        setFound(valid.length > 0);
        setFallbackDate(valid.length > 0 ? lastDate : "");
        return;
      }
      setFallbackDate("");
      const recs = await Promise.all(inRange.map(x =>
        fetchDailyRaw(
          `/api/operation-data/daily-raw?date=${x.date}&sourceType=${FLOW_SOURCE_TYPE}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
        ).catch(() => null as unknown as FlowDailyRecord)
      ));
      const valid = recs.filter(r => r && r.found).sort((a, b) =>
        (a.date || "").localeCompare(b.date || "")
      );
      setRecords(valid);
      setLatest(valid.length > 0 ? valid[valid.length - 1] : null);
      setFound(valid.length > 0);
    } catch (e: any) {
      if (!/shopId is invalid|not bound/i.test(e?.message || "")) {
        setError(e?.message || "获取采集汇总数据失败");
      }
    } finally {
      setLoading(false);
    }
  }, [dateRange]);

  useEffect(() => {
    void fetchShop();
  }, [fetchShop]);

  useEffect(() => {
    if (!shopReady && !shopId) return;
    void fetchData(shopId || undefined);
  }, [shopId, shopReady, fetchData]);

  // 监听跨页面刷新事件（采集/上传完成后通知刷新）
  useEffect(() => {
    const handler = () => { void fetchData(shopId || undefined, true); };
    window.addEventListener("datanexus:operation-data-changed", handler);
    window.addEventListener(FLOW_DAILY_CHANGED_EVENT, handler);
    return () => {
      window.removeEventListener("datanexus:operation-data-changed", handler);
      window.removeEventListener(FLOW_DAILY_CHANGED_EVENT, handler);
    };
  }, [shopId, fetchData]);

  const reload = useCallback(() => {
    void fetchData(shopId || undefined, true);
  }, [shopId, fetchData]);

  return {
    shopId,
    dates,
    records,
    latest,
    found,
    /** 回退展示日期（范围内无数据时展示该历史日期的数据），正常命中时为空串 */
    fallbackDate,
    loading,
    error,
    reload,
  };
}
