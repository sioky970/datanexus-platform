/**
 * 运营数据 Hook
 *
 * 从 Go 后端 /api/operation-data/facts 获取已入库的真实店铺运营数据，
 * 包括交易概况、商品概况、流量概况、流量渠道、SPU/SKU 快照等。
 */

import { useState, useEffect, useCallback } from "react";
import { apiJSON } from "@/lib/api-fetch";
import { DateRange, computeCompareRange } from "@/components/DateRangeSelector";

// ---- 跨页面数据刷新事件 ----
const DATA_CHANGED_EVENT = "datanexus:operation-data-changed";

/** 通知所有页面：运营数据已变更，请重新拉取 */
export function notifyOperationDataChanged() {
  window.dispatchEvent(new CustomEvent(DATA_CHANGED_EVENT));
}

// ---- AI 分析报告数据更新事件 ----
// 上传新数据后，AI 分析页（AnalysisPage / Reports）据此标记「报告可能过期」，
// 引导用户重新生成；全局「重新分析」完成后触发 DONE 事件清除过期标记。
export const ANALYSIS_DATA_CHANGED_EVENT = "datanexus:analysis-data-uploaded";
export const ANALYSIS_REANALYZE_DONE_EVENT = "datanexus:analysis-reanalyze-done";

/** 通知 AI 分析页：已上传新数据，已有报告可能基于旧数据 */
export function notifyAnalysisDataChanged() {
  window.dispatchEvent(new CustomEvent(ANALYSIS_DATA_CHANGED_EVENT));
}

/** 通知 AI 分析页：全局重新分析已全部完成，清除「数据已更新」标记 */
export function notifyAnalysisReanalyzeDone() {
  window.dispatchEvent(new CustomEvent(ANALYSIS_REANALYZE_DONE_EVENT));
}

// ---- 后端返回的原始行结构 ----
export interface OperationFactRow {
  factDate?: string;
  dataCategory?: string;
  channelL1?: string;
  dateRange?: string;
  channel?: string;
  skuId?: string;
  productName?: string;
  keyword?: string;
  sourceFileName?: string;
  createdAt?: string;
  metrics?: Record<string, string | number>;
}

export interface SPUSnapshotRow {
  spuId: string;
  snapshotDate: string;
  productName: string;
  itemNo: string;
  categoryL1: string;
  categoryL2: string;
  categoryL3: string;
  categoryL4: string;
  brand: string;
  jdPrice: string;
  totalStock: string;
  productStatus: string;
  sourceFileName: string;
  createdAt: string;
  rawData?: Record<string, string>;
}

export interface SKUSnapshotRow {
  skuId: string;
  spuId: string;
  snapshotDate: string;
  productName: string;
  merchantSku: string;
  salesAttribute: string;
  itemNo: string;
  categoryL1: string;
  categoryL2: string;
  categoryL3: string;
  categoryL4: string;
  shopCategory: string;
  brand: string;
  jdPrice: string;
  totalStock: string;
  availableStock: string;
  productStatus: string;
  createdTime: string;
  reviewCount: string;
  goodRate: string;
  productLink: string;
  isReservation: string;
  shortTitle: string;
  sourceFileName: string;
  createdAt: string;
  rawData?: Record<string, string>;
}

export interface ShopInfo {
  id: string;
  jdShopId?: string;
  shopName: string;
  status: string;
  bindStatus: string;
}

// ---- 辅助：从 metrics 中安全提取数值 ----
export function metricNum(row: OperationFactRow | undefined, key: string): number {
  if (!row?.metrics) return 0;
  const v = row.metrics[key];
  if (v == null) return 0;
  const n = typeof v === "number" ? v : parseFloat(String(v).replace(/[,\s%¥]/g, ""));
  return isNaN(n) ? 0 : n;
}

export function metricStr(row: OperationFactRow | undefined, key: string): string {
  if (!row?.metrics) return "";
  const v = row.metrics[key];
  return v == null ? "" : String(v);
}

// ---- 主 Hook ----
export function useOperationData(dateRange?: DateRange | null) {
  // 直接从缓存初始化 shopId，避免首渲染用空 shopId 先发一波 __default__ 请求、
  // 待 Step 1 纠正后再发一波正确 shopId 请求（两波重复）。缓存陈旧时 Step 1 会校验并纠正。
  const [shopId, setShopId] = useState<string>(() => localStorage.getItem("datanexus_shop_id") || "");
  const [shopInfo, setShopInfo] = useState<ShopInfo | null>(null);
  const [transactionDaily, setTransactionDaily] = useState<OperationFactRow[]>([]);
  const [productDaily, setProductDaily] = useState<OperationFactRow[]>([]);
  const [trafficCoreDaily, setTrafficCoreDaily] = useState<OperationFactRow[]>([]);
  const [trafficChannelDaily, setTrafficChannelDaily] = useState<OperationFactRow[]>([]);
  const [trafficChannelSummary, setTrafficChannelSummary] = useState<OperationFactRow[]>([]);
  const [spuSnapshots, setSpuSnapshots] = useState<SPUSnapshotRow[]>([]);
  const [skuSnapshots, setSkuSnapshots] = useState<SKUSnapshotRow[]>([]);
  const [searchKeywordRanking, setSearchKeywordRanking] = useState<OperationFactRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  // 店铺口径是否已确认（/api/shops 返回或失败）。未确认又没有缓存时先不发请求，
  // 避免先用 __default__ 拉一轮、拿到真实 shopId 后再整轮重拉。
  const [shopReady, setShopReady] = useState(false);
  // 对比期数据
  const [compareTx, setCompareTx] = useState<OperationFactRow[]>([]);
  const [comparePd, setComparePd] = useState<OperationFactRow[]>([]);
  const [compareTc, setCompareTc] = useState<OperationFactRow[]>([]);
  const [compareTcd, setCompareTcd] = useState<OperationFactRow[]>([]);
  const [compareSKR, setCompareSKR] = useState<OperationFactRow[]>([]);

  // Step 1: 获取店铺列表（优先使用缓存，避免串行等待）
  useEffect(() => {
    let cancelled = false;
    const cached = localStorage.getItem("datanexus_shop_id");
    if (cached) {
      setShopId(cached);
    }
    (async () => {
      try {
        const data = await apiJSON<{ rows?: ShopInfo[] }>("/api/shops");
        if (cancelled) return;
        const list = data.rows ?? [];
        if (list.length > 0) {
          // 校验缓存 shopId 是否属于当前账号（匹配店铺记录 id 或京东店铺ID——
          // 采集/分析数据入库按绑定口径 primary_shop_id，可能与 shops.id 体系不同）；
          // 不属于则回退到第一个有效店铺，避免陈旧缓存导致"shopId is invalid"报错
          const validId =
            cached && list.some((s) => s.id === cached || s.jdShopId === cached)
              ? cached
              : list[0].jdShopId || list[0].id;
          const info = list.find((s) => s.id === validId || s.jdShopId === validId) ?? list[0];
          setShopInfo(info);
          setShopId(validId);
          localStorage.setItem("datanexus_shop_id", validId);
          setError("");
        } else {
          // 当前账号尚无可用店铺，数据录入时使用 __default__，Dashboard 也用 __default__ 取数
          setShopId("");
          setShopInfo(null);
          localStorage.removeItem("datanexus_shop_id");
          setError("");
        }
      } catch (e: any) {
        if (!cancelled && !cached) setError(e?.message || "获取店铺失败");
      } finally {
        if (!cancelled) setShopReady(true);
      }
    })();
    return () => { cancelled = true; };
  }, []);

  const DEFAULT_SHOP_ID = "__default__";

  // Step 2: 店铺 ID 就绪后并行拉取所有数据（含对比期）；无店铺时用 __default__ 取数
  // force=true 时追加时间戳绕过浏览器/代理 HTTP 缓存，确保手动刷新拿到最新数据
  const fetchAll = useCallback(async (sid?: string, dr?: DateRange | null, force?: boolean) => {
    const effectiveSid = sid || DEFAULT_SHOP_ID;
    const cacheBust = force ? `&_t=${Date.now()}` : "";
    setLoading(true);
    setError("");
    try {
      let base = `/api/operation-data/facts?shopId=${encodeURIComponent(effectiveSid)}&limit=500${cacheBust}`;
      let compareBase = "";
      if (dr) {
        base += `&startDate=${dr.startDate}&endDate=${dr.endDate}`;
        const cmp = computeCompareRange(dr);
        compareBase = `/api/operation-data/facts?shopId=${encodeURIComponent(effectiveSid)}&limit=500&startDate=${cmp.startDate}&endDate=${cmp.endDate}${cacheBust}`;
      }
      const fetches: Promise<any>[] = [
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=transaction_daily`),
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=product_daily`),
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=traffic_core_daily`),
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=traffic_channel_daily`),
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=traffic_channel_summary`),
        apiJSON<{ rows?: SPUSnapshotRow[] }>(`${base}&dataType=product_spu`),
        apiJSON<{ rows?: SKUSnapshotRow[] }>(`${base}&dataType=product_sku`),
        apiJSON<{ rows?: OperationFactRow[] }>(`${base}&dataType=search_keyword_ranking`),
      ];
      if (compareBase) {
        fetches.push(
          apiJSON<{ rows?: OperationFactRow[] }>(`${compareBase}&dataType=transaction_daily`),
          apiJSON<{ rows?: OperationFactRow[] }>(`${compareBase}&dataType=product_daily`),
          apiJSON<{ rows?: OperationFactRow[] }>(`${compareBase}&dataType=traffic_core_daily`),
          apiJSON<{ rows?: OperationFactRow[] }>(`${compareBase}&dataType=traffic_channel_daily`),
          apiJSON<{ rows?: OperationFactRow[] }>(`${compareBase}&dataType=search_keyword_ranking`),
        );
      }
      const results = await Promise.all(fetches);
      setTransactionDaily(results[0]?.rows ?? []);
      setProductDaily(results[1]?.rows ?? []);
      setTrafficCoreDaily(results[2]?.rows ?? []);
      setTrafficChannelDaily(results[3]?.rows ?? []);
      setTrafficChannelSummary(results[4]?.rows ?? []);
      setSpuSnapshots(results[5]?.rows ?? []);
      setSkuSnapshots(results[6]?.rows ?? []);
      setSearchKeywordRanking(results[7]?.rows ?? []);
      if (compareBase && results[8]) {
        setCompareTx(results[8]?.rows ?? []);
        setComparePd(results[9]?.rows ?? []);
        setCompareTc(results[10]?.rows ?? []);
        setCompareTcd(results[11]?.rows ?? []);
        setCompareSKR(results[12]?.rows ?? []);
      } else {
        setCompareTx([]);
        setComparePd([]);
        setCompareTc([]);
        setCompareTcd([]);
        setCompareSKR([]);
      }
    } catch (e: any) {
      const msg = e?.message || "获取运营数据失败";
      // 店铺归属错误多由陈旧缓存引起，/api/shops 会随后纠正 shopId 并重新拉取，此处不作为致命错误展示
      if (!/shopId is invalid|not bound to current merchant/i.test(msg)) {
        setError(msg);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // 店铺口径未确认且无缓存 → 先等 /api/shops，避免 __default__ 与真实 shopId 两轮请求
    if (!shopReady && !shopId) return;
    // 无店铺时用 __default__ 取数（Dashboard 能在录入后立即刷新展示）
    fetchAll(shopId || undefined, dateRange);
  }, [shopId, shopReady, dateRange, fetchAll]);

  // 监听跨页面数据刷新事件（如 AIReportAnalysis 录入成功后触发）
  useEffect(() => {
    // 无店铺时也触发 fetchAll——内部会用 __default__ 作为 effectiveSid 自动取数
    const handler = () => fetchAll(shopId || undefined, dateRange);
    window.addEventListener(DATA_CHANGED_EVENT, handler);
    return () => window.removeEventListener(DATA_CHANGED_EVENT, handler);
  }, [shopId, dateRange, fetchAll]);

  // 手动刷新：force=true 追加时间戳绕过浏览器/代理 HTTP 缓存，确保拿到服务端最新数据
  const reload = useCallback(() => fetchAll(shopId || undefined, dateRange, true), [shopId, dateRange, fetchAll]);

  // ---- 派生数据 ----

  /** 交易概况按日期正序（旧 → 新） */
  const txSorted = [...transactionDaily].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );

  /** 最新一天的交易数据 */
  const latestTx = txSorted.length > 0 ? txSorted[txSorted.length - 1] : undefined;

  /** 汇总交易金额（全部日期） */
  const totalSales = txSorted.reduce((s, r) => s + metricNum(r, "成交金额"), 0);
  const totalOrders = txSorted.reduce((s, r) => s + metricNum(r, "成交单量"), 0);
  const totalCustomers = txSorted.reduce((s, r) => s + metricNum(r, "成交客户数"), 0);

  /** 流量核心指标按日期正序 */
  const trafficSorted = [...trafficCoreDaily].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );
  const latestTraffic = trafficSorted.length > 0 ? trafficSorted[trafficSorted.length - 1] : undefined;
  const totalVisitors = trafficSorted.reduce((s, r) => s + metricNum(r, "店铺访客数"), 0);
  const totalPageViews = trafficSorted.reduce((s, r) => s + metricNum(r, "店铺浏览量"), 0);

  /** 渠道汇总 */
  const channelSummary = trafficChannelSummary.map(r => ({
    channel: r.channel || "",
    visitors: metricNum(r, "引入商详访客数"),
    pageViews: metricNum(r, "引入商详访客数"),
  })).sort((a, b) => b.visitors - a.visitors);

  /** 渠道日维度 */
  const channelDaily = [...trafficChannelDaily].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );

  /** 趋势图数据（日期 + 交易金额 + 访客数 + 浏览量） */
  const trendChartData = txSorted.map(r => {
    const date = r.factDate || "";
    const traffic = trafficSorted.find(t => t.factDate === date);
    return {
      date: date.slice(5).replace("-", "/"),
      salesAmount: metricNum(r, "成交金额"),
      orderCount: metricNum(r, "成交单量"),
      visitorCount: metricNum(traffic, "店铺访客数"),
      pageViewCount: metricNum(traffic, "店铺浏览量"),
    };
  });

  /** 是否有广告渠道数据 */
  const adChannelRows = trafficChannelDaily.filter(r => {
    const ch = (r.channelL1 || "").toLowerCase();
    return ch.includes("广告") || ch.includes("推广") || ch.includes("快车") || ch.includes("京速");
  });

  /** 搜索关键词排名数据 */
  const keywordRows = [...searchKeywordRanking].sort((a, b) =>
    (a.keyword || "").localeCompare(b.keyword || "")
  );

  /** 关键词排名汇总 */
  const totalKeywords = new Set(keywordRows.map(r => r.keyword || "")).size;
  const totalProducts = new Set(keywordRows.map(r => r.skuId || "")).size;
  const totalSearchImpressions = keywordRows.reduce((s, r) => s + metricNum(r, "曝光次数"), 0);
  const totalSearchClicks = keywordRows.reduce((s, r) => s + metricNum(r, "点击次数"), 0);
  const totalSearchOrders = keywordRows.reduce((s, r) => s + metricNum(r, "成交单量"), 0);
  const totalSearchSales = keywordRows.reduce((s, r) => s + metricNum(r, "成交金额"), 0);
  const avgCtr = totalSearchImpressions > 0 ? (totalSearchClicks / totalSearchImpressions) * 100 : 0;
  const avgConversion = totalSearchClicks > 0 ? (totalSearchOrders / totalSearchClicks) * 100 : 0;

  /** 关键词 Top N（按曝光次数） */
  const topKeywordsByImpressions = [...keywordRows]
    .sort((a, b) => metricNum(b, "曝光次数") - metricNum(a, "曝光次数"))
    .slice(0, 15);

  /** 关键词 Top N（按点击次数） */
  const topKeywordsByClicks = [...keywordRows]
    .sort((a, b) => metricNum(b, "点击次数") - metricNum(a, "点击次数"))
    .slice(0, 15);

  /** 关键词 Top N（按成交金额） */
  const topKeywordsBySales = [...keywordRows]
    .sort((a, b) => metricNum(b, "成交金额") - metricNum(a, "成交金额"))
    .slice(0, 15);

  /** 排名分布 */
  const rankDistribution = (() => {
    const buckets = [
      { range: "Top 1-10", count: 0 },
      { range: "Top 11-20", count: 0 },
      { range: "Top 21-50", count: 0 },
      { range: "Top 51-100", count: 0 },
      { range: "Top 100+", count: 0 },
    ];
    for (const r of keywordRows) {
      const rank = metricNum(r, "商品排名");
      if (rank >= 1 && rank <= 10) buckets[0].count++;
      else if (rank <= 20) buckets[1].count++;
      else if (rank <= 50) buckets[2].count++;
      else if (rank <= 100) buckets[3].count++;
      else if (rank > 100) buckets[4].count++;
    }
    return buckets;
  })();

  // ---- 商品分析派生数据 ----

  /** SPU 总数 */
  const totalSPUs = spuSnapshots.length;

  /** SKU 总数 */
  const totalSKUs = skuSnapshots.length;

  /** 在售商品数 (SPU) */
  const onSaleSPUs = spuSnapshots.filter(s => s.productStatus === "在售").length;

  /** 总库存量 (SKU) */
  const totalProductStock = skuSnapshots.reduce((s, r) => {
    const n = parseInt(r.totalStock, 10);
    return s + (isNaN(n) ? 0 : n);
  }, 0);

  /** 平均好评度 (SKU) */
  const avgGoodRate = (() => {
    const rates = skuSnapshots
      .map(s => parseFloat((s.goodRate || "").replace("%", "")))
      .filter(n => !isNaN(n));
    return rates.length > 0 ? rates.reduce((a, b) => a + b, 0) / rates.length : 0;
  })();

  /** 总评价数 (SKU) */
  const totalReviews = skuSnapshots.reduce((s, r) => {
    const n = parseInt(r.reviewCount, 10);
    return s + (isNaN(n) ? 0 : n);
  }, 0);

  /** 商品状态分布 (SPU) */
  const productStatusDistribution = (() => {
    const map = new Map<string, number>();
    for (const s of spuSnapshots) {
      const status = s.productStatus || "未知";
      map.set(status, (map.get(status) || 0) + 1);
    }
    return Array.from(map.entries()).map(([status, count]) => ({ status, count })).sort((a, b) => b.count - a.count);
  })();

  /** 一级类目分布 (SPU) */
  const categoryL1Distribution = (() => {
    const map = new Map<string, number>();
    for (const s of spuSnapshots) {
      const cat = s.categoryL1 || "未分类";
      map.set(cat, (map.get(cat) || 0) + 1);
    }
    return Array.from(map.entries()).map(([category, count]) => ({ category, count })).sort((a, b) => b.count - a.count);
  })();

  /** 品牌分布 (SPU) */
  const brandDistribution = (() => {
    const map = new Map<string, number>();
    for (const s of spuSnapshots) {
      const brand = s.brand || "未知";
      map.set(brand, (map.get(brand) || 0) + 1);
    }
    return Array.from(map.entries()).map(([brand, count]) => ({ brand, count })).sort((a, b) => b.count - a.count);
  })();

  /** 库存 Top 10 (SKU) */
  const topProductsByStock = [...skuSnapshots]
    .map(s => ({ name: s.productName || s.skuId, stock: parseInt(s.totalStock, 10) || 0 }))
    .sort((a, b) => b.stock - a.stock)
    .slice(0, 10);

  /** 评价数 Top 10 (SKU) */
  const topProductsByReviews = [...skuSnapshots]
    .map(s => ({ name: s.productName || s.skuId, reviews: parseInt(s.reviewCount, 10) || 0 }))
    .sort((a, b) => b.reviews - a.reviews)
    .slice(0, 10);

  /** 商品日维度趋势 */
  const productDailySorted = [...productDaily].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );
  const productTrendData = productDailySorted.map(r => ({
    date: (r.factDate || "").slice(5).replace("-", "/"),
    salesAmount: metricNum(r, "成交金额"),
    visitors: metricNum(r, "访客数") || metricNum(r, "商品访客数"),
    orders: metricNum(r, "成交单量"),
  }));

  // ---- 对比期派生数据 ----
  const compareTxSorted = [...compareTx].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );
  const compareTotalSales = compareTxSorted.reduce((s, r) => s + metricNum(r, "成交金额"), 0);
  const compareTotalOrders = compareTxSorted.reduce((s, r) => s + metricNum(r, "成交单量"), 0);
  const compareTotalCustomers = compareTxSorted.reduce((s, r) => s + metricNum(r, "成交客户数"), 0);

  const compareTrafficSorted = [...compareTc].sort((a, b) =>
    (a.factDate || "").localeCompare(b.factDate || "")
  );
  const compareTotalVisitors = compareTrafficSorted.reduce((s, r) => s + metricNum(r, "店铺访客数"), 0);
  const compareTotalPageViews = compareTrafficSorted.reduce((s, r) => s + metricNum(r, "店铺浏览量"), 0);

  // ---- 环比变化百分比（对比期有数据时才计算，否则 null） ----
  const salesChangePercent = compareTotalSales > 0
    ? ((totalSales - compareTotalSales) / compareTotalSales) * 100
    : null;
  const ordersChangePercent = compareTotalOrders > 0
    ? ((totalOrders - compareTotalOrders) / compareTotalOrders) * 100
    : null;
  const customersChangePercent = compareTotalCustomers > 0
    ? ((totalCustomers - compareTotalCustomers) / compareTotalCustomers) * 100
    : null;
  const visitorsChangePercent = compareTotalVisitors > 0
    ? ((totalVisitors - compareTotalVisitors) / compareTotalVisitors) * 100
    : null;
  const pageViewsChangePercent = compareTotalPageViews > 0
    ? ((totalPageViews - compareTotalPageViews) / compareTotalPageViews) * 100
    : null;

  // ---- 搜索关键词对比期数据 ----
  const compareTotalSearchImpressions = compareSKR.reduce((s, r) => s + metricNum(r, "曝光次数"), 0);
  const compareTotalSearchClicks = compareSKR.reduce((s, r) => s + metricNum(r, "点击次数"), 0);
  const compareTotalSearchOrders = compareSKR.reduce((s, r) => s + metricNum(r, "成交单量"), 0);
  const compareTotalSearchSales = compareSKR.reduce((s, r) => s + metricNum(r, "成交金额"), 0);

  const searchImpressionsChangePercent = compareTotalSearchImpressions > 0
    ? ((totalSearchImpressions - compareTotalSearchImpressions) / compareTotalSearchImpressions) * 100
    : null;
  const searchClicksChangePercent = compareTotalSearchClicks > 0
    ? ((totalSearchClicks - compareTotalSearchClicks) / compareTotalSearchClicks) * 100
    : null;
  const searchOrdersChangePercent = compareTotalSearchOrders > 0
    ? ((totalSearchOrders - compareTotalSearchOrders) / compareTotalSearchOrders) * 100
    : null;
  const searchSalesChangePercent = compareTotalSearchSales > 0
    ? ((totalSearchSales - compareTotalSearchSales) / compareTotalSearchSales) * 100
    : null;

  // 是否有对比期数据
  const hasCompareData = compareTx.length > 0 || compareTc.length > 0 || compareSKR.length > 0;

  return {
    shopId,
    shopInfo,
    loading,
    error,
    // raw
    transactionDaily: txSorted,
    productDaily,
    trafficCoreDaily: trafficSorted,
    trafficChannelDaily: channelDaily,
    trafficChannelSummary,
    spuSnapshots,
    skuSnapshots,
    searchKeywordRanking: keywordRows,
    // derived
    latestTx,
    latestTraffic,
    totalSales,
    totalOrders,
    totalCustomers,
    totalVisitors,
    totalPageViews,
    channelSummary,
    trendChartData,
    adChannelRows,
    // search keyword derived
    totalKeywords,
    totalProducts,
    totalSearchImpressions,
    totalSearchClicks,
    totalSearchOrders,
    totalSearchSales,
    avgCtr,
    avgConversion,
    topKeywordsByImpressions,
    topKeywordsByClicks,
    topKeywordsBySales,
    rankDistribution,
    // product analysis derived
    totalSPUs,
    totalSKUs,
    onSaleSPUs,
    totalProductStock,
    avgGoodRate,
    totalReviews,
    productStatusDistribution,
    categoryL1Distribution,
    brandDistribution,
    topProductsByStock,
    topProductsByReviews,
    productTrendData,
    // compare period
    hasCompareData,
    compareTotalSales,
    compareTotalOrders,
    compareTotalCustomers,
    compareTotalVisitors,
    compareTotalPageViews,
    // change percentages
    salesChangePercent,
    ordersChangePercent,
    customersChangePercent,
    visitorsChangePercent,
    pageViewsChangePercent,
    // search keyword compare
    compareTotalSearchImpressions,
    compareTotalSearchClicks,
    compareTotalSearchOrders,
    compareTotalSearchSales,
    searchImpressionsChangePercent,
    searchClicksChangePercent,
    searchOrdersChangePercent,
    searchSalesChangePercent,
    reload,
  };
}
