/**
 * 经营概览快照（overview）Hook
 *
 * 读取服务器无头浏览器采集的商智经营概览最近一天快照
 * （merchant_daily_data source_type=overview），按所选日期范围过滤。
 *
 * overview 的 raw_json 结构与 flow_daily 兼容（rawJson.pages[].structured.dataGroups[]），
 * 可直接复用 flowMetric 工具（flowMetric/flowGroupItems/flowInsights/flowRisks）解析：
 *   - 核心经营指标（含同行同级/上级均值、环比）
 *   - 热销商品榜
 *   - 实时销售累计（月至今/年至今）
 *   - 店铺星级与级别
 *   - 商品分析 / 流量分析健康状态
 *   - 行竞分析（行业成交 TOP 店铺）
 *   - 经营洞察（summary_json.structured.insights/risks）
 *
 * 事件联动：与 flow_daily 同周期采集入库，复用 flow-daily-changed /
 * operation-data-changed 事件自动刷新。
 */

import { useState, useEffect, useCallback } from "react";
import { apiJSON } from "@/lib/api-fetch";
import type { DateRange } from "@/components/DateRangeSelector";
import type { FlowDailyRecord } from "@/lib/flowMetric";
import { FLOW_DAILY_CHANGED_EVENT } from "./useFlowDaily";

const OVERVIEW_SOURCE_TYPE = "overview";
// 与 useFlowDaily 保持一致：近90天/上月等预设范围可能超过 30 天
const OVERVIEW_LIMIT = 90;

export function useOverview(dateRange?: DateRange | null) {
  const [shopId, setShopId] = useState<string>(() => localStorage.getItem("datanexus_shop_id") || "");
  const [dates, setDates] = useState<{ date: string; updatedAt: string }[]>([]);
  /** 日期范围内的 overview 记录（按日期正序，旧 → 新） */
  const [records, setRecords] = useState<FlowDailyRecord[]>([]);
  /** 范围内最近一条记录 */
  const [latest, setLatest] = useState<FlowDailyRecord | null>(null);
  /** 所选范围内是否存在 overview 数据 */
  const [found, setFound] = useState(false);
  /**
   * 回退展示日期：所选范围内无采集记录（如新一日尚未采集）时，
   * 自动回退展示历史最近一次采集的数据，此字段为该次采集日期；
   * 范围内命中数据时为空串。页面可据此提示「展示最近一次采集数据」。
   */
  const [fallbackDate, setFallbackDate] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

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
    }
  }, []);

  const fetchData = useCallback(async (sid?: string, force?: boolean) => {
    const effectiveSid = sid || "__default__";
    const cacheBust = force ? `&_t=${Date.now()}` : "";
    setLoading(true);
    setError("");
    try {
      const datesData = await apiJSON<{ dates?: { date: string; updatedAt: string }[] }>(
        `/api/operation-data/daily-raw/dates?sourceType=${OVERVIEW_SOURCE_TYPE}&limit=${OVERVIEW_LIMIT}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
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
        const rec = await apiJSON<FlowDailyRecord>(
          `/api/operation-data/daily-raw?date=${lastDate}&sourceType=${OVERVIEW_SOURCE_TYPE}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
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
        apiJSON<FlowDailyRecord>(
          `/api/operation-data/daily-raw?date=${x.date}&sourceType=${OVERVIEW_SOURCE_TYPE}&shopId=${encodeURIComponent(effectiveSid)}${cacheBust}`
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
        setError(e?.message || "获取经营概览数据失败");
      }
    } finally {
      setLoading(false);
    }
  }, [dateRange]);

  useEffect(() => {
    void fetchShop();
  }, [fetchShop]);

  useEffect(() => {
    void fetchData(shopId || undefined);
  }, [shopId, fetchData]);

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
