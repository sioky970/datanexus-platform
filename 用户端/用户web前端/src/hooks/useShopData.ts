import { useState, useEffect, useCallback } from "react";
import { invoke } from "@tauri-apps/api/core";

// Web 模式标记（tauri-shim 注入 __TAURI__，需额外检查 isWeb）
const IS_WEB = typeof window !== "undefined" && Boolean((window as any).__TAURI__?.isWeb);

// ---- 店铺信息（来自 shop_info 表） ----
export interface ShopInfo {
  shop_name: string;
  shop_level: string;
  shop_type: string;
  shop_id: string;
  merchant_id: string;
  industry: string;
  category: string;
  logistic_code: string;
  company_name: string;
  shop_region: string;
  operator_name: string;
  operator_email: string;
  customer_phone: string;
  sales_amount: string;
  updated_at: string;
}

// ---- 每日经营数据（来自 shop_daily_data 表） ----
export interface DailyData {
  date: string;
  sales_amount: string;
  order_count: string;
  customer_count: string;
  visitor_count: string;
  page_view_count: string;
  item_sold_count: string;
  ad_cost: string;
  ad_impression: string;
  ad_click: string;
  ad_ctr: string;
  ship_pending: number;
  aftersale_pending: number;
  created_at: string;
}

// ---- 店铺档案（get_shop_profile 返回） ----
export interface ShopProfile {
  shop_info: ShopInfo | null;
  daily_data: DailyData | null;
  product_count: number;
}

// ---- 图表用的历史每日数据 ----
export interface DailyDataForChart {
  date: string;          // "MM/DD" 格式
  salesAmount: number;   // 解析后的数字
  orderCount: number;
  visitorCount: number;
}

// 将 DailyData 列表映射为图表数据
export function mapDailyToChart(rows: DailyData[]): DailyDataForChart[] {
  const parseNum = (v: string | null | undefined): number => {
    if (!v) return 0;
    const n = parseFloat(v.replace(/,/g, "").replace(/[^0-9.]/g, ""));
    return isNaN(n) ? 0 : n;
  };

  // 按日期正序
  const ordered = [...rows].reverse();
  return ordered.map((row) => ({
    date: row.date.slice(5).replace("-", "/"), // "YYYY-MM-DD" → "MM/DD"
    salesAmount: parseNum(row.sales_amount),
    orderCount: parseNum(row.order_count),
    visitorCount: parseNum(row.visitor_count),
  }));
}

// ---- 快照行（历史数据快照，仍兼容读取 shop_snapshots） ----
export interface SnapshotRow {
  id: number;
  collected_at: string;
  sales_amount: string | null;
  sales_chg: string | null;
  visitors: string | null;
  visitors_chg: string | null;
  conv_rate: string | null;
  order_count: string | null;
  month_sales: string | null;
  year_sales: string | null;
  star_rating: string | null;
  shop_level: string | null;
  industry: string | null;
  raw_json: string;
}

// ---- 商品信息（来自 products 表） ----
export interface ProductItem {
  product_code: string;
  product_name: string;
  brand: string;
  category: string;
  sku_count: number;
  price_range: string;
  total_stock: string;
  info_score: number;
  status: string;
  is_self_operated: number;
  on_sale_time: string;
  created_time: string;
  modified_time: string;
  tags: string;
  review_count: string;
  good_rate: string;
  active_reviews: string;
  updated_at: string;
}

// ---- 商品分析数据（来自 product_analytics 表） ----
export interface ProductAnalytics {
  id: number;
  product_code: string;
  date: string;
  compare_type: string;
  compare_date: string;
  visitors: string;
  compare_visitors: string;
  visitors_change: string;
  page_views: string;
  compare_page_views: string;
  page_views_change: string;
  add_to_cart: string;
  compare_add_to_cart: string;
  add_to_cart_change: string;
  order_items: string;
  compare_order_items: string;
  order_items_change: string;
  sales_amount: string;
  compare_sales_amount: string;
  sales_amount_change: string;
  created_at: string;
}

// ---- 主 Hook ----
export function useShopData() {
  const [profile, setProfile] = useState<ShopProfile | null>(null);
  const [dailyHistory, setDailyHistory] = useState<DailyData[]>([]);
  const [snapshots, setSnapshots] = useState<SnapshotRow[]>([]);
  const [products, setProducts] = useState<ProductItem[]>([]);
  const [analytics, setAnalytics] = useState<ProductAnalytics[]>([]);
  const [analyticsType, setAnalyticsType] = useState<string>("day");
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    // Web 模式下旧 Tauri 命令不可用，直接返回空数据
    if (IS_WEB) {
      setLoading(false);
      return;
    }
    try {
      // 独立获取，互不影响（避免某个命令失败导致全部无数据）
      try {
        const profileStr = await invoke<string>("get_shop_profile");
        const profileData: ShopProfile = JSON.parse(profileStr);
        setProfile(profileData);
      } catch (e) {
        console.warn("[useShopData] get_shop_profile 失败:", e);
      }

      try {
        const dailyStr = await invoke<string>("db_get_daily_data", { limit: 30 });
        const dailyData: DailyData[] = JSON.parse(dailyStr);
        setDailyHistory(dailyData);
      } catch (e) {
        console.warn("[useShopData] db_get_daily_data 失败:", e);
      }

      try {
        const snapshotList = await invoke<SnapshotRow[]>("db_get_snapshots", { limit: 30 });
        setSnapshots(snapshotList);
      } catch (e) {
        console.warn("[useShopData] db_get_snapshots 失败:", e);
      }

      try {
        const productsStr = await invoke<string>("get_products");
        const productList: ProductItem[] = JSON.parse(productsStr);
        setProducts(productList);
      } catch (e) {
        console.warn("[useShopData] get_products 失败:", e);
      }

      try {
        const analyticsStr = await invoke<string>("get_product_analytics", { compareType: "day", limitDays: 30 });
        const analyticsList: ProductAnalytics[] = JSON.parse(analyticsStr);
        setAnalytics(analyticsList);
        setAnalyticsType("day");
      } catch (e) {
        console.warn("[useShopData] get_product_analytics 失败:", e);
      }
    } catch (e) {
      console.warn("[useShopData] 加载失败:", e);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();

    const handler = () => load();
    window.addEventListener("shop-data-refreshed", handler);

    return () => {
      window.removeEventListener("shop-data-refreshed", handler);
    };
  }, [load]);

  const chartData = mapDailyToChart(dailyHistory);

  // 切换分析数据对比维度（日/周/月）
  const loadAnalyticsByType = useCallback(async (compareType: string) => {
    if (IS_WEB) return;
    try {
      const analyticsStr = await invoke<string>("get_product_analytics", { compareType, limitDays: 30 });
      const analyticsList: ProductAnalytics[] = JSON.parse(analyticsStr);
      setAnalytics(analyticsList);
      setAnalyticsType(compareType);
    } catch (e) {
      console.warn("[useShopData] loadAnalyticsByType 失败:", e);
    }
  }, []);

  return { profile, dailyHistory, snapshots, products, analytics, analyticsType, chartData, loading, reload: load, loadAnalyticsByType };
}
