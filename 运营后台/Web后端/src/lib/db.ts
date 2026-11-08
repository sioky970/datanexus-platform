/**
 * SQLite 数据访问层（better-sqlite3）
 *
 * 表结构 1:1 对应 Windows 客户端 src-tauri/src/db.rs：
 *   - config                  程序配置 KV
 *   - shop_snapshots          历史店铺概况快照（兼容旧数据）
 *   - shop_info               店铺基本信息（单行 id=1）
 *   - shop_daily_data         每日经营数据（按 date UNIQUE）
 *   - products                商品列表（product_code 为主键）
 *   - product_analytics       商品分析数据（含对比维度）
 */
import Database, { type Database as DB } from "better-sqlite3";
import path from "node:path";
import fs from "node:fs";

let db: DB | null = null;
let dbPath: string = "";

export function initDatabase(filePath: string): DB {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  const instance = new Database(filePath);
  instance.pragma("journal_mode = WAL");

  // ---- 建表（与 db.rs::init_db 保持一致） ----
  instance.exec(`
    CREATE TABLE IF NOT EXISTS config (
      key        TEXT PRIMARY KEY,
      value      TEXT NOT NULL,
      updated_at TEXT NOT NULL
    );

    CREATE TABLE IF NOT EXISTS shop_snapshots (
      id           INTEGER PRIMARY KEY AUTOINCREMENT,
      collected_at TEXT NOT NULL,
      sales_amount TEXT,
      sales_chg    TEXT,
      visitors     TEXT,
      visitors_chg TEXT,
      conv_rate    TEXT,
      order_count  TEXT,
      month_sales  TEXT,
      year_sales   TEXT,
      star_rating  TEXT,
      shop_level   TEXT,
      industry     TEXT,
      raw_json     TEXT NOT NULL
    );

    CREATE TABLE IF NOT EXISTS shop_info (
      id            INTEGER PRIMARY KEY CHECK (id = 1),
      shop_id       TEXT,
      merchant_id   TEXT,
      shop_name     TEXT,
      shop_level    TEXT,
      shop_type     TEXT,
      industry      TEXT,
      category      TEXT,
      logistic_code TEXT,
      company_name  TEXT,
      shop_region   TEXT,
      operator_name TEXT,
      operator_email TEXT,
      customer_phone TEXT,
      sales_amount  TEXT,
      updated_at    TEXT NOT NULL
    );

    CREATE TABLE IF NOT EXISTS shop_daily_data (
      id              INTEGER PRIMARY KEY AUTOINCREMENT,
      date            TEXT NOT NULL,
      sales_amount    TEXT,
      order_count     TEXT,
      customer_count  TEXT,
      visitor_count   TEXT,
      page_view_count TEXT,
      item_sold_count TEXT,
      ad_cost         TEXT,
      ad_impression   TEXT,
      ad_click        TEXT,
      ad_ctr          TEXT,
      ship_pending    INTEGER DEFAULT 0,
      aftersale_pending INTEGER DEFAULT 0,
      raw_json        TEXT,
      created_at      TEXT NOT NULL
    );

    CREATE UNIQUE INDEX IF NOT EXISTS idx_daily_date ON shop_daily_data(date);

    CREATE TABLE IF NOT EXISTS products (
      product_code TEXT PRIMARY KEY,
      product_name TEXT,
      brand        TEXT,
      category     TEXT,
      sku_count    INTEGER DEFAULT 0,
      price_range  TEXT,
      total_stock  TEXT,
      info_score   INTEGER,
      status       TEXT,
      is_self_operated INTEGER DEFAULT 0,
      on_sale_time TEXT,
      created_time TEXT,
      modified_time TEXT,
      tags         TEXT,
      review_count TEXT,
      good_rate    TEXT,
      active_reviews TEXT,
      raw_json     TEXT,
      updated_at   TEXT NOT NULL
    );

    CREATE TABLE IF NOT EXISTS product_analytics (
      id           INTEGER PRIMARY KEY AUTOINCREMENT,
      product_code TEXT NOT NULL,
      date         TEXT NOT NULL,
      compare_type TEXT NOT NULL DEFAULT 'day',
      compare_date TEXT,
      visitors          TEXT,
      compare_visitors TEXT,
      visitors_change  TEXT,
      page_views       TEXT,
      compare_page_views TEXT,
      page_views_change TEXT,
      add_to_cart      TEXT,
      compare_add_to_cart TEXT,
      add_to_cart_change TEXT,
      order_items      TEXT,
      compare_order_items TEXT,
      order_items_change TEXT,
      sales_amount     TEXT,
      compare_sales_amount TEXT,
      sales_amount_change TEXT,
      created_at   TEXT NOT NULL,
      UNIQUE(product_code, date, compare_type)
    );

    CREATE INDEX IF NOT EXISTS idx_analytics_date ON product_analytics(date);
    CREATE INDEX IF NOT EXISTS idx_analytics_product ON product_analytics(product_code);
    CREATE INDEX IF NOT EXISTS idx_analytics_compare_type ON product_analytics(compare_type);
  `);

  // ---- 迁移：旧版 shop_info 增列 ----
  const safeAddColumn = (table: string, col: string, ddl: string) => {
    try {
      const cols: any[] = instance.prepare(`PRAGMA table_info(${table})`).all();
      if (!cols.some((c) => c.name === col)) {
        instance.exec(`ALTER TABLE ${table} ADD COLUMN ${col} ${ddl}`);
      }
    } catch {
      // 忽略
    }
  };
  safeAddColumn("shop_info", "company_name", "TEXT");
  safeAddColumn("shop_info", "shop_region", "TEXT");
  safeAddColumn("shop_info", "operator_name", "TEXT");
  safeAddColumn("shop_info", "operator_email", "TEXT");
  safeAddColumn("shop_info", "customer_phone", "TEXT");

  // 清理 product_analytics 脏数据
  try {
    instance.exec(`DELETE FROM product_analytics WHERE date = '' OR date IS NULL`);
  } catch {
    // ignore
  }

  db = instance;
  dbPath = filePath;
  return instance;
}

export function getDb(): DB {
  if (!db) throw new Error("数据库未初始化，请先调用 initDatabase()");
  return db;
}

export function getDbPath(): string {
  return dbPath;
}

// ============================================================================
// 公共工具：当前本地时间字符串（与 Rust 端 chrono::Local 输出一致）
// ============================================================================

export function nowIso(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function todayDate(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

// ============================================================================
// CRUD 函数（与 db.rs 一一对应；目前只需要查询用的实现）
// ============================================================================

/** SnapshotRow（与 db.rs 同名结构对齐） */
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

const SNAPSHOT_COLS =
  "id, collected_at, sales_amount, sales_chg, visitors, visitors_chg, conv_rate, order_count, month_sales, year_sales, star_rating, shop_level, industry, raw_json";

export function getSnapshots(limit: number): SnapshotRow[] {
  return getDb()
    .prepare(
      `SELECT ${SNAPSHOT_COLS} FROM shop_snapshots ORDER BY id DESC LIMIT ?`
    )
    .all(limit) as SnapshotRow[];
}

export function getLatestSnapshot(): SnapshotRow | null {
  return (
    (getDb()
      .prepare(
        `SELECT ${SNAPSHOT_COLS} FROM shop_snapshots ORDER BY id DESC LIMIT 1`
      )
      .get() as SnapshotRow | undefined) || null
  );
}

// ---- config ----

export function setConfig(key: string, value: string): void {
  getDb()
    .prepare(
      `INSERT INTO config (key, value, updated_at) VALUES (?, ?, ?)
       ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`
    )
    .run(key, value, nowIso());
}

export function getConfig(key: string): string | null {
  const row = getDb()
    .prepare(`SELECT value FROM config WHERE key = ?`)
    .get(key) as { value: string } | undefined;
  return row?.value ?? null;
}

// ---- shop_info ----

export function getShopInfo(): Record<string, any> | null {
  const row = getDb()
    .prepare(
      `SELECT shop_id, merchant_id, shop_name, shop_level, shop_type, industry, category,
              logistic_code, company_name, shop_region, operator_name, operator_email,
              customer_phone, sales_amount, updated_at
         FROM shop_info WHERE id = 1`
    )
    .get() as any;
  if (!row) return null;
  // 与 Rust 端同样把 NULL 字段转为 ""，便于前端直接使用
  const result: Record<string, any> = {};
  for (const [k, v] of Object.entries(row)) {
    result[k] = v ?? "";
  }
  return result;
}

// ---- shop_daily_data ----

const DAILY_COLS_QUERY =
  "date, sales_amount, order_count, customer_count, visitor_count, page_view_count, item_sold_count, ad_cost, ad_impression, ad_click, ad_ctr, ship_pending, aftersale_pending, created_at";

function normalizeDailyRow(row: any): Record<string, any> {
  const out: Record<string, any> = {};
  for (const [k, v] of Object.entries(row)) {
    // ship_pending/aftersale_pending 保持数字
    if (k === "ship_pending" || k === "aftersale_pending") {
      out[k] = typeof v === "number" ? v : Number(v ?? 0);
    } else {
      out[k] = v ?? "";
    }
  }
  return out;
}

export function getDailyData(limit: number): Record<string, any>[] {
  const rows = getDb()
    .prepare(
      `SELECT ${DAILY_COLS_QUERY} FROM shop_daily_data ORDER BY date DESC LIMIT ?`
    )
    .all(limit) as any[];
  return rows.map(normalizeDailyRow);
}

export function getLatestDailyData(): Record<string, any> | null {
  const row = getDb()
    .prepare(
      `SELECT ${DAILY_COLS_QUERY} FROM shop_daily_data ORDER BY date DESC LIMIT 1`
    )
    .get() as any;
  return row ? normalizeDailyRow(row) : null;
}

// ---- products ----

const PRODUCT_COLS_QUERY =
  "product_code, product_name, brand, category, sku_count, price_range, total_stock, info_score, status, is_self_operated, on_sale_time, created_time, modified_time, tags, review_count, good_rate, active_reviews, updated_at";

function normalizeProductRow(row: any): Record<string, any> {
  const out: Record<string, any> = {};
  for (const [k, v] of Object.entries(row)) {
    if (k === "sku_count" || k === "info_score" || k === "is_self_operated") {
      out[k] = typeof v === "number" ? v : Number(v ?? 0);
    } else {
      out[k] = v ?? "";
    }
  }
  return out;
}

export function getAllProducts(): Record<string, any>[] {
  const rows = getDb()
    .prepare(
      `SELECT ${PRODUCT_COLS_QUERY} FROM products ORDER BY modified_time DESC`
    )
    .all() as any[];
  return rows.map(normalizeProductRow);
}

export function getProductCount(): number {
  const r = getDb()
    .prepare(`SELECT COUNT(*) as c FROM products`)
    .get() as { c: number };
  return r?.c ?? 0;
}

// ---- product_analytics ----

const ANALYTICS_COLS_FULL = `
  id, product_code, date, compare_type, compare_date,
  visitors, compare_visitors, visitors_change,
  page_views, compare_page_views, page_views_change,
  add_to_cart, compare_add_to_cart, add_to_cart_change,
  order_items, compare_order_items, order_items_change,
  sales_amount, compare_sales_amount, sales_amount_change,
  created_at
`;

function normalizeAnalyticsRow(row: any): Record<string, any> {
  const out: Record<string, any> = {};
  for (const [k, v] of Object.entries(row)) {
    if (k === "id") {
      out[k] = typeof v === "number" ? v : Number(v ?? 0);
    } else {
      out[k] = v ?? "";
    }
  }
  return out;
}

export function getProductAnalytics(
  productCode: string | null,
  compareType: string | null,
  limitDays: number
): Record<string, any>[] {
  const conn = getDb();
  let rows: any[];

  if (productCode && compareType) {
    rows = conn
      .prepare(
        `SELECT ${ANALYTICS_COLS_FULL} FROM product_analytics
           WHERE product_code = ? AND compare_type = ?
           ORDER BY date DESC LIMIT ?`
      )
      .all(productCode, compareType, limitDays) as any[];
  } else if (compareType) {
    // 取每个商品该 compare_type 下最新的一条
    rows = conn
      .prepare(
        `SELECT ${ANALYTICS_COLS_FULL.split(",").map((c) => "pa." + c.trim()).join(", ")}
           FROM product_analytics pa
           INNER JOIN (
             SELECT product_code, MAX(date) as max_date
               FROM product_analytics WHERE compare_type = ?
               GROUP BY product_code
           ) latest
             ON pa.product_code = latest.product_code
            AND pa.date = latest.max_date
            AND pa.compare_type = ?
           ORDER BY pa.date DESC`
      )
      .all(compareType, compareType) as any[];
  } else if (productCode) {
    rows = conn
      .prepare(
        `SELECT ${ANALYTICS_COLS_FULL} FROM product_analytics
           WHERE product_code = ?
           ORDER BY date DESC LIMIT ?`
      )
      .all(productCode, limitDays) as any[];
  } else {
    // 取每个 (product_code, compare_type) 最新一条
    rows = conn
      .prepare(
        `SELECT ${ANALYTICS_COLS_FULL.split(",").map((c) => "pa." + c.trim()).join(", ")}
           FROM product_analytics pa
           INNER JOIN (
             SELECT product_code, compare_type, MAX(date) as max_date
               FROM product_analytics
               GROUP BY product_code, compare_type
           ) latest
             ON pa.product_code = latest.product_code
            AND pa.compare_type = latest.compare_type
            AND pa.date = latest.max_date
           ORDER BY pa.date DESC`
      )
      .all() as any[];
  }

  return rows.map(normalizeAnalyticsRow);
}
