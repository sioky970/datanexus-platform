/**
 * 数据查询 handler
 *
 * 与 Windows 客户端 lib.rs 中以下命令一一对应（同名同入参）：
 *  - db_get_snapshots(limit)             → SnapshotRow[]
 *  - db_get_latest_snapshot()            → SnapshotRow | null
 *  - db_get_daily_data(limit)            → JSON 字符串
 *  - get_shop_info_api()                 → JSON 字符串（shop_info 单行 or null）
 *  - get_shop_profile()                  → JSON 字符串 { shop_info, daily_data, product_count }
 *  - get_products()                      → JSON 字符串（数组）
 *  - get_product_analytics(productCode?, compareType?, limitDays?) → JSON 字符串
 *
 * 注意：Tauri 端许多命令返回 JSON 字符串（前端 JSON.parse），Web 端必须保持一致。
 */
import type { CmdHandler, HandlerMap } from "../routes/cmd.js";
import {
  getSnapshots,
  getLatestSnapshot,
  getDailyData,
  getLatestDailyData,
  getShopInfo,
  getAllProducts,
  getProductCount,
  getProductAnalytics,
} from "../lib/db.js";

const dbGetSnapshots: CmdHandler = async (args) => {
  const limit = clampLimit(args?.limit);
  return getSnapshots(limit);
};

const dbGetLatestSnapshot: CmdHandler = async () => {
  return getLatestSnapshot();
};

const dbGetDailyData: CmdHandler = async (args) => {
  const limit = clampLimit(args?.limit);
  const data = getDailyData(limit);
  return JSON.stringify(data);
};

const getShopInfoApi: CmdHandler = async () => {
  const info = getShopInfo();
  return JSON.stringify(info);
};

const getShopProfile: CmdHandler = async () => {
  const shop_info = getShopInfo();
  const daily_data = getLatestDailyData();
  const product_count = getProductCount();
  return JSON.stringify({ shop_info, daily_data, product_count });
};

const getProducts: CmdHandler = async () => {
  const products = getAllProducts();
  return JSON.stringify(products);
};

const getProductAnalyticsCmd: CmdHandler = async (args) => {
  // 兼容前端传入的 product_code / productCode 与 compare_type / compareType
  const productCode = pickStr(args, ["product_code", "productCode"]);
  const compareType = pickStr(args, ["compare_type", "compareType"]);
  const limitDays = clampLimit(
    args?.limit_days ?? args?.limitDays ?? 30,
    365,
    1
  );
  const list = getProductAnalytics(productCode, compareType, limitDays);
  return JSON.stringify(list);
};

function clampLimit(v: any, max = 1000, def = 30): number {
  const n = typeof v === "number" ? v : Number(v);
  if (!Number.isFinite(n) || n <= 0) return def;
  return Math.min(Math.floor(n), max);
}

function pickStr(args: any, keys: string[]): string | null {
  if (!args || typeof args !== "object") return null;
  for (const k of keys) {
    const v = args[k];
    if (typeof v === "string" && v.length > 0) return v;
  }
  return null;
}

export const handlers: HandlerMap = {
  db_get_snapshots: dbGetSnapshots,
  db_get_latest_snapshot: dbGetLatestSnapshot,
  db_get_daily_data: dbGetDailyData,
  get_shop_info_api: getShopInfoApi,
  get_shop_profile: getShopProfile,
  get_products: getProducts,
  get_product_analytics: getProductAnalyticsCmd,
};
