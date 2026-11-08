// ==================== SQLite 数据库模块 ====================
// 负责本地化持久存储：程序配置 + 每次采集的概况页快照

use rusqlite::{Connection, Result, params};
use serde::{Deserialize, Serialize};
use std::path::Path;

// ---- 数据结构 ----

/// 快照行（返回前端的轻量结构）
#[derive(Debug, Serialize, Deserialize, Clone)]
pub struct SnapshotRow {
    pub id: i64,
    pub collected_at: String,
    pub sales_amount: Option<String>,
    pub sales_chg: Option<String>,
    pub visitors: Option<String>,
    pub visitors_chg: Option<String>,
    pub conv_rate: Option<String>,
    pub order_count: Option<String>,
    pub month_sales: Option<String>,
    pub year_sales: Option<String>,
    pub star_rating: Option<String>,
    pub shop_level: Option<String>,
    pub industry: Option<String>,
    pub raw_json: String,
}

// ---- 初始化 ----

/// 初始化数据库，创建表，返回 Connection
pub fn init_db(path: &Path) -> Result<Connection> {
    // 确保父目录存在
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent).ok();
    }
    let conn = Connection::open(path)?;
    // 开启 WAL 模式，提升并发读写性能
    conn.execute_batch("PRAGMA journal_mode=WAL;")?;
    // 建表
    conn.execute_batch(
        "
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
            id           INTEGER PRIMARY KEY CHECK (id = 1),
            shop_id      TEXT,
            merchant_id  TEXT,
            shop_name    TEXT,
            shop_level   TEXT,
            shop_type    TEXT,
            industry     TEXT,
            category     TEXT,
            logistic_code TEXT,
            company_name TEXT,
            shop_region  TEXT,
            operator_name TEXT,
            operator_email TEXT,
            customer_phone TEXT,
            sales_amount TEXT,
            updated_at   TEXT NOT NULL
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

        CREATE TABLE IF NOT EXISTS upload_records (
            id         INTEGER PRIMARY KEY AUTOINCREMENT,
            kind       TEXT NOT NULL,
            file_name  TEXT NOT NULL,
            status     TEXT NOT NULL,
            message    TEXT,
            created_at TEXT NOT NULL
        );
        ",
    )?;

    // 迁移：为旧版 shop_info 表补充新字段（如果不存在）
    let migrations = [
        "ALTER TABLE shop_info ADD COLUMN company_name TEXT",
        "ALTER TABLE shop_info ADD COLUMN shop_region TEXT",
        "ALTER TABLE shop_info ADD COLUMN operator_name TEXT",
        "ALTER TABLE shop_info ADD COLUMN operator_email TEXT",
        "ALTER TABLE shop_info ADD COLUMN customer_phone TEXT",
    ];
    for sql in &migrations {
        // SQLite 不支持 IF NOT EXISTS for ALTER TABLE，只能忽略错误
        let _ = conn.execute(sql, []);
    }

    // 迁移：为旧版 product_analytics 表添加 compare_type 字段
    // SQLite 不支持 ALTER TABLE ... ADD COLUMN 后改 UNIQUE 约束，
    // 所以先尝试 ADD COLUMN，如果旧表有数据则删除 date 为空的脏数据并设默认值
    let analytics_migrations = [
        "ALTER TABLE product_analytics ADD COLUMN compare_type TEXT NOT NULL DEFAULT 'day'",
    ];
    for sql in &analytics_migrations {
        let _ = conn.execute(sql, []);
    }

    // 迁移后再创建 compare_type 索引（旧表可能刚开始没有此列）
    // 先清理脏数据，避免索引创建失败
    let _ = conn.execute("DELETE FROM product_analytics WHERE date = '' OR date IS NULL", []);
    let _ = conn.execute("CREATE INDEX IF NOT EXISTS idx_analytics_compare_type ON product_analytics(compare_type)", []);

    // 迁移：重建旧版 product_analytics 表的 UNIQUE 约束
    // 旧表 UNIQUE(product_code, date) → 新表 UNIQUE(product_code, date, compare_type)
    // SQLite 不支持 ALTER UNIQUE，需要重建表
    {
        // 精确检查 UNIQUE 约束列中是否包含 compare_type
        let table_sql: String = {
            let mut stmt = conn.prepare("SELECT sql FROM sqlite_master WHERE type='table' AND name='product_analytics'").unwrap();
            let mut rows = stmt.query([]).unwrap();
            if let Some(row) = rows.next().unwrap() {
                row.get(0).unwrap_or_default()
            } else {
                String::new()
            }
        };
        let unique_cols: Vec<&str> = {
            let unique_start = table_sql.find("UNIQUE(").map(|p| &table_sql[p..])
                .or_else(|| table_sql.find("unique(").map(|p| &table_sql[p..]));
            match unique_start {
                None => vec![],
                Some(s) => {
                    let paren_start = s.find('(').unwrap_or(0);
                    let paren_end = s.find(')').unwrap_or(s.len());
                    let cols_str = &s[paren_start + 1..paren_end];
                    cols_str.split(',').map(|c| c.trim()).collect()
                }
            }
        };
        let has_compare_in_unique = unique_cols.iter().any(|c| *c == "compare_type");

        if !has_compare_in_unique {
            log::info!("[DB迁移] 重建 product_analytics 表以更新 UNIQUE 约束 (当前: {:?})", unique_cols);
            // 先清理旧表中的脏数据和重复数据
            let _ = conn.execute("DELETE FROM product_analytics WHERE date = '' OR date IS NULL", []);
            // 删除重复数据，只保留每组 (product_code, date) 最新的记录
            let _ = conn.execute("DELETE FROM product_analytics WHERE id NOT IN (SELECT MAX(id) FROM product_analytics GROUP BY product_code, date)", []);

            let migration_result = conn.execute_batch("
                ALTER TABLE product_analytics RENAME TO product_analytics_old;
                CREATE TABLE product_analytics (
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
                INSERT OR IGNORE INTO product_analytics (id, product_code, date, compare_type, compare_date, visitors, compare_visitors, visitors_change, page_views, compare_page_views, page_views_change, add_to_cart, compare_add_to_cart, add_to_cart_change, order_items, compare_order_items, order_items_change, sales_amount, compare_sales_amount, sales_amount_change, created_at)
                SELECT id, product_code, date, COALESCE(compare_type, 'day'), compare_date, visitors, compare_visitors, visitors_change, page_views, compare_page_views, page_views_change, add_to_cart, compare_add_to_cart, add_to_cart_change, order_items, compare_order_items, order_items_change, sales_amount, compare_sales_amount, sales_amount_change, created_at FROM product_analytics_old;
                DROP TABLE product_analytics_old;
                CREATE INDEX idx_analytics_date ON product_analytics(date);
                CREATE INDEX idx_analytics_product ON product_analytics(product_code);
                CREATE INDEX idx_analytics_compare_type ON product_analytics(compare_type);
            ");
            if let Err(e) = migration_result {
                log::error!("[DB迁移] 重建 product_analytics 失败: {}，尝试恢复", e);
                // 如果旧表还在（RENAMED 但新表创建失败），尝试恢复
                let _ = conn.execute_batch("DROP TABLE IF EXISTS product_analytics; ALTER TABLE product_analytics_old RENAME TO product_analytics;");
            } else {
                log::info!("[DB迁移] product_analytics 表重建完成");
            }
        }
    }
    // 清理旧数据中 date 为空的记录
    let _ = conn.execute("DELETE FROM product_analytics WHERE date = '' OR date IS NULL", []);

    Ok(conn)
}

// ---- 快照 CRUD ----

/// 将一次采集的原始 JSON 写入 shop_snapshots，返回新行 id
pub fn save_snapshot(conn: &Connection, json: &str) -> Result<i64> {
    // 从 JSON 中解析常用字段方便查询；解析失败就用 None
    let v: serde_json::Value = serde_json::from_str(json).unwrap_or(serde_json::Value::Null);

    let collected_at = v
        .get("_collected_at")
        .and_then(|x| x.as_str())
        .map(str::to_string)
        .unwrap_or_else(|| chrono::Local::now().format("%Y-%m-%dT%H:%M:%S").to_string());

    macro_rules! field {
        ($key:expr) => {
            v.get($key).and_then(|x| x.as_str()).map(str::to_string)
        };
    }

    conn.execute(
        "INSERT INTO shop_snapshots
            (collected_at, sales_amount, sales_chg, visitors, visitors_chg,
             conv_rate, order_count, month_sales, year_sales,
             star_rating, shop_level, industry, raw_json)
         VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13)",
        params![
            collected_at,
            field!("sales_amount"),
            field!("sales_amount_chg"),
            field!("visitors_count"),
            field!("visitors_chg"),
            field!("conv_rate"),
            field!("order_count"),
            field!("month_sales"),
            field!("year_sales"),
            field!("star_rating"),
            field!("shop_level"),
            field!("industry"),
            json,
        ],
    )?;
    Ok(conn.last_insert_rowid())
}

/// 获取最近 limit 条快照，按时间倒序
pub fn get_snapshots(conn: &Connection, limit: u32) -> Result<Vec<SnapshotRow>> {
    let mut stmt = conn.prepare(
        "SELECT id, collected_at, sales_amount, sales_chg, visitors, visitors_chg,
                conv_rate, order_count, month_sales, year_sales,
                star_rating, shop_level, industry, raw_json
         FROM shop_snapshots
         ORDER BY id DESC
         LIMIT ?1",
    )?;
    let rows = stmt.query_map(params![limit], |row| {
        Ok(SnapshotRow {
            id: row.get(0)?,
            collected_at: row.get(1)?,
            sales_amount: row.get(2)?,
            sales_chg: row.get(3)?,
            visitors: row.get(4)?,
            visitors_chg: row.get(5)?,
            conv_rate: row.get(6)?,
            order_count: row.get(7)?,
            month_sales: row.get(8)?,
            year_sales: row.get(9)?,
            star_rating: row.get(10)?,
            shop_level: row.get(11)?,
            industry: row.get(12)?,
            raw_json: row.get(13)?,
        })
    })?;
    rows.collect()
}

/// 获取最新一条快照（含完整 raw_json）
pub fn get_latest_snapshot(conn: &Connection) -> Result<Option<SnapshotRow>> {
    let mut stmt = conn.prepare(
        "SELECT id, collected_at, sales_amount, sales_chg, visitors, visitors_chg,
                conv_rate, order_count, month_sales, year_sales,
                star_rating, shop_level, industry, raw_json
         FROM shop_snapshots
         ORDER BY id DESC
         LIMIT 1",
    )?;
    let mut rows = stmt.query_map([], |row| {
        Ok(SnapshotRow {
            id: row.get(0)?,
            collected_at: row.get(1)?,
            sales_amount: row.get(2)?,
            sales_chg: row.get(3)?,
            visitors: row.get(4)?,
            visitors_chg: row.get(5)?,
            conv_rate: row.get(6)?,
            order_count: row.get(7)?,
            month_sales: row.get(8)?,
            year_sales: row.get(9)?,
            star_rating: row.get(10)?,
            shop_level: row.get(11)?,
            industry: row.get(12)?,
            raw_json: row.get(13)?,
        })
    })?;
    match rows.next() {
        Some(Ok(row)) => Ok(Some(row)),
        Some(Err(e)) => Err(e),
        None => Ok(None),
    }
}

// ---- 配置 CRUD ----

/// 写入（upsert）一条键值对配置
pub fn set_config(conn: &Connection, key: &str, value: &str) -> Result<()> {
    let now = chrono::Local::now().format("%Y-%m-%dT%H:%M:%S").to_string();
    conn.execute(
        "INSERT INTO config (key, value, updated_at) VALUES (?1, ?2, ?3)
         ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at",
        params![key, value, now],
    )?;
    Ok(())
}

/// 读取一条配置，不存在返回 None
pub fn get_config(conn: &Connection, key: &str) -> Result<Option<String>> {
    let mut stmt = conn.prepare("SELECT value FROM config WHERE key = ?1")?;
    let mut rows = stmt.query_map(params![key], |row| row.get::<_, String>(0))?;
    match rows.next() {
        Some(Ok(v)) => Ok(Some(v)),
        Some(Err(e)) => Err(e),
        None => Ok(None),
    }
}

// ---- shop_info CRUD ----

/// 保存/更新店铺基本信息（单行 upsert，id=1）
pub fn save_shop_info(conn: &Connection, json: &str) -> Result<()> {
    let v: serde_json::Value = serde_json::from_str(json).unwrap_or(serde_json::Value::Null);
    let now = chrono::Local::now().format("%Y-%m-%dT%H:%M:%S").to_string();

    // 采集的 JSON 结构是嵌套的：
    // { "shop_info": { "name": "...", "level": "...", ... },
    //   "shop_detail": { "shop_name": "...", "company_name": "...", ... },
    //   "operation_data": { "sales_amount": "...", ... }, ... }
    // 需要从子对象中提取字段

    let si = v.get("shop_info");   // 首页 shop_info 节点
    let sd = v.get("shop_detail"); // 店铺详情 shop_detail 节点
    let op = v.get("operation_data"); // 经营数据节点

    // 辅助：优先从 sd 取，否则从 si 取，否则从顶层取
    let pick = |primary: Option<&serde_json::Value>, pkey: &str, secondary: Option<&serde_json::Value>, skey: &str| -> Option<String> {
        primary.and_then(|d| d.get(pkey)).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string)
            .or_else(|| secondary.and_then(|d| d.get(skey)).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string))
    };

    // shop_name: sd.shop_name > si.name > 顶层
    let shop_name = pick(sd, "shop_name", si, "name")
        .or_else(|| v.get("shop_name").and_then(|x| x.as_str()).map(str::to_string));
    // shop_level: sd.shop_level > si.level > 顶层
    let shop_level = pick(sd, "shop_level", si, "level")
        .or_else(|| v.get("shop_level").and_then(|x| x.as_str()).map(str::to_string));
    // shop_type: sd.shop_type > si.type > 顶层
    let shop_type = pick(sd, "shop_type", si, "type")
        .or_else(|| v.get("shop_type").and_then(|x| x.as_str()).map(str::to_string));
    // shop_id: sd.shop_id > si.shop_id > 顶层
    let shop_id = pick(sd, "shop_id", si, "shop_id")
        .or_else(|| v.get("shop_id").and_then(|x| x.as_str()).map(str::to_string));
    // merchant_id
    let merchant_id = pick(sd, "merchant_id", si, "merchant_id")
        .or_else(|| v.get("merchant_id").and_then(|x| x.as_str()).map(str::to_string));
    // industry: si.industry > sd.industry > 顶层
    let industry = si.and_then(|d| d.get("industry")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string)
        .or_else(|| sd.and_then(|d| d.get("industry")).and_then(|x| x.as_str()).map(str::to_string))
        .or_else(|| v.get("industry").and_then(|x| x.as_str()).map(str::to_string));
    // category
    let category = si.and_then(|d| d.get("category")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string)
        .or_else(|| sd.and_then(|d| d.get("category")).and_then(|x| x.as_str()).map(str::to_string))
        .or_else(|| v.get("category").and_then(|x| x.as_str()).map(str::to_string));
    // logistic_code
    let logistic_code = si.and_then(|d| d.get("logistic_code")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string)
        .or_else(|| v.get("logistic_code").and_then(|x| x.as_str()).map(str::to_string));
    // sales_amount: operation_data.sales_amount > 顶层
    let sales_amount = op.and_then(|d| d.get("sales_amount")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string)
        .or_else(|| v.get("sales_amount").and_then(|x| x.as_str()).map(str::to_string));
    // company_name: sd.company_name
    let company_name = sd.and_then(|d| d.get("company_name")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string);
    // shop_region: sd.shop_region
    let shop_region = sd.and_then(|d| d.get("shop_region")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string);
    // operator_name: sd.operator_name
    let operator_name = sd.and_then(|d| d.get("operator_name")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string);
    // operator_email: sd.operator_email
    let operator_email = sd.and_then(|d| d.get("operator_email")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string);
    // customer_phone: sd.customer_phone
    let customer_phone = sd.and_then(|d| d.get("customer_phone")).and_then(|x| x.as_str()).filter(|s| !s.is_empty()).map(str::to_string);

    log::info!("[save_shop_info] shop_name={:?}, company_name={:?}, shop_region={:?}, shop_level={:?}, sales_amount={:?}",
        shop_name, company_name, shop_region, shop_level, sales_amount);

    conn.execute(
        "INSERT INTO shop_info (id, shop_id, merchant_id, shop_name, shop_level, shop_type, industry, category, logistic_code, company_name, shop_region, operator_name, operator_email, customer_phone, sales_amount, updated_at)
         VALUES (1, ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15)
         ON CONFLICT(id) DO UPDATE SET
            shop_id=excluded.shop_id, merchant_id=excluded.merchant_id,
            shop_name=excluded.shop_name, shop_level=excluded.shop_level,
            shop_type=excluded.shop_type, industry=excluded.industry,
            category=excluded.category, logistic_code=excluded.logistic_code,
            company_name=excluded.company_name, shop_region=excluded.shop_region,
            operator_name=excluded.operator_name, operator_email=excluded.operator_email,
            customer_phone=excluded.customer_phone, sales_amount=excluded.sales_amount,
            updated_at=excluded.updated_at",
        params![shop_id, merchant_id, shop_name, shop_level, shop_type, industry, category, logistic_code,
                company_name, shop_region, operator_name, operator_email, customer_phone,
                sales_amount, now],
    )?;
    Ok(())
}

/// 读取店铺基本信息
pub fn get_shop_info(conn: &Connection) -> Result<Option<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT shop_id, merchant_id, shop_name, shop_level, shop_type, industry, category, logistic_code, company_name, shop_region, operator_name, operator_email, customer_phone, sales_amount, updated_at
         FROM shop_info WHERE id = 1"
    )?;
    let mut rows = stmt.query_map([], |row| {
        Ok(serde_json::json!({
            "shop_id": row.get::<_, Option<String>>(0)?.unwrap_or_default(),
            "merchant_id": row.get::<_, Option<String>>(1)?.unwrap_or_default(),
            "shop_name": row.get::<_, Option<String>>(2)?.unwrap_or_default(),
            "shop_level": row.get::<_, Option<String>>(3)?.unwrap_or_default(),
            "shop_type": row.get::<_, Option<String>>(4)?.unwrap_or_default(),
            "industry": row.get::<_, Option<String>>(5)?.unwrap_or_default(),
            "category": row.get::<_, Option<String>>(6)?.unwrap_or_default(),
            "logistic_code": row.get::<_, Option<String>>(7)?.unwrap_or_default(),
            "company_name": row.get::<_, Option<String>>(8)?.unwrap_or_default(),
            "shop_region": row.get::<_, Option<String>>(9)?.unwrap_or_default(),
            "operator_name": row.get::<_, Option<String>>(10)?.unwrap_or_default(),
            "operator_email": row.get::<_, Option<String>>(11)?.unwrap_or_default(),
            "customer_phone": row.get::<_, Option<String>>(12)?.unwrap_or_default(),
            "sales_amount": row.get::<_, Option<String>>(13)?.unwrap_or_default(),
            "updated_at": row.get::<_, String>(14)?,
        }))
    })?;
    match rows.next() {
        Some(Ok(v)) => Ok(Some(v)),
        Some(Err(e)) => Err(e),
        None => Ok(None),
    }
}

/// 校验店铺信息是否完整（关键字段非空）
pub fn is_shop_info_complete(conn: &Connection) -> Result<bool> {
    let info = get_shop_info(conn)?;
    match info {
        None => Ok(false),
        Some(v) => {
            let shop_level = v.get("shop_level").and_then(|x| x.as_str()).unwrap_or("");
            let industry = v.get("industry").and_then(|x| x.as_str()).unwrap_or("");
            let sales_amount = v.get("sales_amount").and_then(|x| x.as_str()).unwrap_or("");
            Ok(!shop_level.is_empty() && !industry.is_empty() && !sales_amount.is_empty())
        }
    }
}

// ---- products CRUD ----

/// 批量 upsert 商品列表（增量更新）
pub fn upsert_products(conn: &Connection, products: &[serde_json::Value]) -> Result<usize> {
    let now = chrono::Local::now().format("%Y-%m-%dT%H:%M:%S").to_string();
    let mut count = 0usize;
    for p in products {
        let code = p.get("product_code").and_then(|v| v.as_str()).unwrap_or("");
        if code.is_empty() { continue; }

        let product_name = p.get("product_name").and_then(|v| v.as_str()).unwrap_or("");
        let brand = p.get("brand").and_then(|v| v.as_str()).unwrap_or("");
        let category = p.get("category").and_then(|v| v.as_str()).unwrap_or("");
        let sku_count = p.get("sku_count").and_then(|v| v.as_i64()).unwrap_or(0);
        let price_range = p.get("price_range").and_then(|v| v.as_str()).unwrap_or("");
        let total_stock = p.get("total_stock").and_then(|v| v.as_str()).unwrap_or("");
        let info_score = p.get("info_score").and_then(|v| v.as_i64()).unwrap_or(0);
        let status = p.get("status").and_then(|v| v.as_str()).unwrap_or("");
        let is_self = p.get("is_self_operated").and_then(|v| v.as_i64()).unwrap_or(0);
        let on_sale = p.get("on_sale_time").and_then(|v| v.as_str()).unwrap_or("");
        let created = p.get("created_time").and_then(|v| v.as_str()).unwrap_or("");
        let modified = p.get("modified_time").and_then(|v| v.as_str()).unwrap_or("");
        let tags = p.get("tags").and_then(|v| v.as_str()).unwrap_or("");
        let review_count = p.get("review_count").and_then(|v| v.as_str()).unwrap_or("");
        let good_rate = p.get("good_rate").and_then(|v| v.as_str()).unwrap_or("");
        let active_reviews = p.get("active_reviews").and_then(|v| v.as_str()).unwrap_or("");
        let raw = p.get("raw_json").and_then(|v| v.as_str()).unwrap_or("");

        conn.execute(
            "INSERT INTO products (product_code, product_name, brand, category, sku_count, price_range, total_stock, info_score, status, is_self_operated, on_sale_time, created_time, modified_time, tags, review_count, good_rate, active_reviews, raw_json, updated_at)
             VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13,?14,?15,?16,?17,?18,?19)
             ON CONFLICT(product_code) DO UPDATE SET
                product_name=excluded.product_name, brand=excluded.brand, category=excluded.category,
                sku_count=excluded.sku_count, price_range=excluded.price_range, total_stock=excluded.total_stock,
                info_score=excluded.info_score, status=excluded.status, is_self_operated=excluded.is_self_operated,
                on_sale_time=excluded.on_sale_time, created_time=excluded.created_time, modified_time=excluded.modified_time,
                tags=excluded.tags, review_count=excluded.review_count, good_rate=excluded.good_rate,
                active_reviews=excluded.active_reviews, raw_json=excluded.raw_json, updated_at=excluded.updated_at",
            params![code, product_name, brand, category, sku_count, price_range, total_stock,
                    info_score, status, is_self, on_sale, created, modified, tags,
                    review_count, good_rate, active_reviews, raw, now],
        )?;
        count += 1;
    }
    Ok(count)
}

/// 获取所有商品列表
pub fn get_all_products(conn: &Connection) -> Result<Vec<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT product_code, product_name, brand, category, sku_count, price_range, total_stock, info_score, status, is_self_operated, on_sale_time, created_time, modified_time, tags, review_count, good_rate, active_reviews, updated_at FROM products ORDER BY modified_time DESC"
    )?;
    let rows = stmt.query_map([], |row| {
        Ok(serde_json::json!({
            "product_code": row.get::<_, String>(0)?,
            "product_name": row.get::<_, Option<String>>(1)?.unwrap_or_default(),
            "brand": row.get::<_, Option<String>>(2)?.unwrap_or_default(),
            "category": row.get::<_, Option<String>>(3)?.unwrap_or_default(),
            "sku_count": row.get::<_, i64>(4)?,
            "price_range": row.get::<_, Option<String>>(5)?.unwrap_or_default(),
            "total_stock": row.get::<_, Option<String>>(6)?.unwrap_or_default(),
            "info_score": row.get::<_, i64>(7)?,
            "status": row.get::<_, Option<String>>(8)?.unwrap_or_default(),
            "is_self_operated": row.get::<_, i64>(9)?,
            "on_sale_time": row.get::<_, Option<String>>(10)?.unwrap_or_default(),
            "created_time": row.get::<_, Option<String>>(11)?.unwrap_or_default(),
            "modified_time": row.get::<_, Option<String>>(12)?.unwrap_or_default(),
            "tags": row.get::<_, Option<String>>(13)?.unwrap_or_default(),
            "review_count": row.get::<_, Option<String>>(14)?.unwrap_or_default(),
            "good_rate": row.get::<_, Option<String>>(15)?.unwrap_or_default(),
            "active_reviews": row.get::<_, Option<String>>(16)?.unwrap_or_default(),
            "updated_at": row.get::<_, String>(17)?,
        }))
    })?;
    rows.collect()
}

/// 获取商品总数
pub fn get_product_count(conn: &Connection) -> Result<i64> {
    conn.query_row("SELECT COUNT(*) FROM products", [], |row| row.get(0))
}

// ---- shop_daily_data CRUD ----

/// 按天 upsert 店铺经营数据（同一天的数据覆盖更新）
pub fn save_shop_daily_data(conn: &Connection, json: &str) -> Result<()> {
    let v: serde_json::Value = serde_json::from_str(json).unwrap_or(serde_json::Value::Null);
    let today = chrono::Local::now().format("%Y-%m-%d").to_string();
    let now = chrono::Local::now().format("%Y-%m-%dT%H:%M:%S").to_string();

    // 从 operation_data 提取
    let op = v.get("operation_data");
    let sales_amount = op.and_then(|o| o.get("sales_amount")).and_then(|x| x.as_str()).map(str::to_string);
    let order_count = op.and_then(|o| o.get("order_count")).and_then(|x| x.as_str()).map(str::to_string);
    let customer_count = op.and_then(|o| o.get("customer_count")).and_then(|x| x.as_str()).map(str::to_string);
    let visitor_count = op.and_then(|o| o.get("visitor_count")).and_then(|x| x.as_str()).map(str::to_string);
    let page_view_count = op.and_then(|o| o.get("page_view_count")).and_then(|x| x.as_str()).map(str::to_string);
    let item_sold_count = op.and_then(|o| o.get("item_sold_count")).and_then(|x| x.as_str()).map(str::to_string);

    // 从 ad_data 提取
    let ad = v.get("ad_data");
    let ad_cost = ad.and_then(|a| a.get("cost")).and_then(|x| x.as_str()).map(str::to_string);
    let ad_impression = ad.and_then(|a| a.get("impression")).and_then(|x| x.as_str()).map(str::to_string);
    let ad_click = ad.and_then(|a| a.get("click")).and_then(|x| x.as_str()).map(str::to_string);
    let ad_ctr = ad.and_then(|a| a.get("ctr")).and_then(|x| x.as_str()).map(str::to_string);

    // 从 todo_summary 提取
    let td = v.get("todo_summary");
    let ship_pending: i64 = td.and_then(|t| t.get("ship_pending")).and_then(|x| x.as_i64()).unwrap_or(0);
    let aftersale_pending: i64 = td.and_then(|t| t.get("aftersale_pending")).and_then(|x| x.as_i64()).unwrap_or(0);

    conn.execute(
        "INSERT INTO shop_daily_data (date, sales_amount, order_count, customer_count, visitor_count, page_view_count, item_sold_count, ad_cost, ad_impression, ad_click, ad_ctr, ship_pending, aftersale_pending, raw_json, created_at)
         VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13,?14,?15)
         ON CONFLICT(date) DO UPDATE SET
            sales_amount=excluded.sales_amount, order_count=excluded.order_count,
            customer_count=excluded.customer_count, visitor_count=excluded.visitor_count,
            page_view_count=excluded.page_view_count, item_sold_count=excluded.item_sold_count,
            ad_cost=excluded.ad_cost, ad_impression=excluded.ad_impression,
            ad_click=excluded.ad_click, ad_ctr=excluded.ad_ctr,
            ship_pending=excluded.ship_pending, aftersale_pending=excluded.aftersale_pending,
            raw_json=excluded.raw_json, created_at=excluded.created_at",
        params![today, sales_amount, order_count, customer_count, visitor_count, page_view_count,
                item_sold_count, ad_cost, ad_impression, ad_click, ad_ctr,
                ship_pending, aftersale_pending, json, now],
    )?;
    Ok(())
}

/// 获取最近 N 条每日数据
pub fn get_daily_data(conn: &Connection, limit: u32) -> Result<Vec<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT date, sales_amount, order_count, customer_count, visitor_count, page_view_count, item_sold_count, ad_cost, ad_impression, ad_click, ad_ctr, ship_pending, aftersale_pending, created_at
         FROM shop_daily_data ORDER BY date DESC LIMIT ?1"
    )?;
    let rows = stmt.query_map(params![limit], |row| {
        Ok(serde_json::json!({
            "date": row.get::<_, String>(0)?,
            "sales_amount": row.get::<_, Option<String>>(1)?.unwrap_or_default(),
            "order_count": row.get::<_, Option<String>>(2)?.unwrap_or_default(),
            "customer_count": row.get::<_, Option<String>>(3)?.unwrap_or_default(),
            "visitor_count": row.get::<_, Option<String>>(4)?.unwrap_or_default(),
            "page_view_count": row.get::<_, Option<String>>(5)?.unwrap_or_default(),
            "item_sold_count": row.get::<_, Option<String>>(6)?.unwrap_or_default(),
            "ad_cost": row.get::<_, Option<String>>(7)?.unwrap_or_default(),
            "ad_impression": row.get::<_, Option<String>>(8)?.unwrap_or_default(),
            "ad_click": row.get::<_, Option<String>>(9)?.unwrap_or_default(),
            "ad_ctr": row.get::<_, Option<String>>(10)?.unwrap_or_default(),
            "ship_pending": row.get::<_, i64>(11)?,
            "aftersale_pending": row.get::<_, i64>(12)?,
            "created_at": row.get::<_, String>(13)?,
        }))
    })?;
    rows.collect()
}

/// 获取最新一条每日数据
pub fn get_latest_daily_data(conn: &Connection) -> Result<Option<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT date, sales_amount, order_count, customer_count, visitor_count, page_view_count, item_sold_count, ad_cost, ad_impression, ad_click, ad_ctr, ship_pending, aftersale_pending, created_at
         FROM shop_daily_data ORDER BY date DESC LIMIT 1"
    )?;
    let mut rows = stmt.query_map([], |row| {
        Ok(serde_json::json!({
            "date": row.get::<_, String>(0)?,
            "sales_amount": row.get::<_, Option<String>>(1)?.unwrap_or_default(),
            "order_count": row.get::<_, Option<String>>(2)?.unwrap_or_default(),
            "customer_count": row.get::<_, Option<String>>(3)?.unwrap_or_default(),
            "visitor_count": row.get::<_, Option<String>>(4)?.unwrap_or_default(),
            "page_view_count": row.get::<_, Option<String>>(5)?.unwrap_or_default(),
            "item_sold_count": row.get::<_, Option<String>>(6)?.unwrap_or_default(),
            "ad_cost": row.get::<_, Option<String>>(7)?.unwrap_or_default(),
            "ad_impression": row.get::<_, Option<String>>(8)?.unwrap_or_default(),
            "ad_click": row.get::<_, Option<String>>(9)?.unwrap_or_default(),
            "ad_ctr": row.get::<_, Option<String>>(10)?.unwrap_or_default(),
            "ship_pending": row.get::<_, i64>(11)?,
            "aftersale_pending": row.get::<_, i64>(12)?,
            "created_at": row.get::<_, String>(13)?,
        }))
    })?;
    match rows.next() {
        Some(Ok(v)) => Ok(Some(v)),
        Some(Err(e)) => Err(e),
        None => Ok(None),
    }
}

/// 获取每日数据整包（含 raw_json），供原样上传到平台
pub fn get_daily_data_raw(conn: &Connection, limit: u32) -> Result<Vec<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT date, raw_json, created_at FROM shop_daily_data ORDER BY date DESC LIMIT ?1"
    )?;
    let rows = stmt.query_map(params![limit], |row| {
        Ok(serde_json::json!({
            "date": row.get::<_, String>(0)?,
            "raw_json": row.get::<_, Option<String>>(1)?.unwrap_or_default(),
            "created_at": row.get::<_, String>(2)?,
        }))
    })?;
    rows.collect()
}

// ---- Excel 导出/导入 ----

/// 导出商品列表到 Excel 文件
pub fn export_products_to_excel(conn: &Connection, path: &str) -> Result<usize, String> {
    use rust_xlsxwriter::*;

    // 辅助宏：将 XlsxError 转为 String
    macro_rules! ex { ($r:expr) => { $r.map_err(|e: XlsxError| e.to_string())? }; }

    let products = get_all_products(conn).map_err(|e| e.to_string())?;
    let count = products.len();

    let mut workbook = Workbook::new();
    let worksheet = workbook.add_worksheet();
    worksheet.set_name("商品列表").map_err(|e| e.to_string())?;

    // 表头样式
    let header_fmt = Format::new()
        .set_bold()
        .set_background_color(Color::RGB(0x4472C4))
        .set_font_color(Color::White)
        .set_border(FormatBorder::Thin)
        .set_text_wrap();
    let cell_fmt = Format::new()
        .set_border(FormatBorder::Thin)
        .set_text_wrap();

    // 表头
    let headers = [
        "SPU编码", "商品名称", "品牌", "类目", "SKU数",
        "价格", "库存", "信息分", "状态", "自营",
        "上架时间", "创建时间", "修改时间", "标签",
        "好评率", "评价总数", "主动评价数", "更新时间",
    ];
    for (col, h) in headers.iter().enumerate() {
        ex!(worksheet.write_string_with_format(0, col as u16, *h, &header_fmt));
    }

    // 数据行
    for (row, p) in products.iter().enumerate() {
        let r = (row + 1) as u32;
        let f = |key: &str| -> String { p.get(key).and_then(|v| v.as_str()).unwrap_or("").to_string() };
        let fi = |key: &str| -> i64 { p.get(key).and_then(|v| v.as_i64()).unwrap_or(0) };

        ex!(worksheet.write_string_with_format(r, 0, &f("product_code"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 1, &f("product_name"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 2, &f("brand"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 3, &f("category"), &cell_fmt));
        ex!(worksheet.write_number_with_format(r, 4, fi("sku_count") as f64, &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 5, &f("price_range"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 6, &f("total_stock"), &cell_fmt));
        ex!(worksheet.write_number_with_format(r, 7, fi("info_score") as f64, &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 8, &f("status"), &cell_fmt));
        ex!(worksheet.write_number_with_format(r, 9, fi("is_self_operated") as f64, &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 10, &f("on_sale_time"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 11, &f("created_time"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 12, &f("modified_time"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 13, &f("tags"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 14, &f("good_rate"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 15, &f("review_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 16, &f("active_reviews"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 17, &f("updated_at"), &cell_fmt));
    }

    // 自适应列宽
    ex!(worksheet.set_column_width(0, 14));  // SPU编码
    ex!(worksheet.set_column_width(1, 40));  // 商品名称
    ex!(worksheet.set_column_width(2, 15));  // 品牌
    ex!(worksheet.set_column_width(3, 15));  // 类目
    ex!(worksheet.set_column_width(10, 20)); // 上架时间
    ex!(worksheet.set_column_width(11, 20)); // 创建时间
    ex!(worksheet.set_column_width(12, 20)); // 修改时间
    ex!(worksheet.set_column_width(17, 20)); // 更新时间

    ex!(workbook.save(path));
    Ok(count)
}

/// 导出每日经营数据到 Excel 文件
pub fn export_daily_data_to_excel(conn: &Connection, path: &str) -> Result<usize, String> {
    use rust_xlsxwriter::*;
    macro_rules! ex { ($r:expr) => { $r.map_err(|e: XlsxError| e.to_string())? }; }

    let daily = get_daily_data(conn, 365).map_err(|e| e.to_string())?;
    let count = daily.len();

    let mut workbook = Workbook::new();
    let worksheet = workbook.add_worksheet();
    worksheet.set_name("每日经营数据").map_err(|e| e.to_string())?;

    let header_fmt = Format::new()
        .set_bold()
        .set_background_color(Color::RGB(0x548235))
        .set_font_color(Color::White)
        .set_border(FormatBorder::Thin)
        .set_text_wrap();
    let cell_fmt = Format::new()
        .set_border(FormatBorder::Thin)
        .set_text_wrap();

    let headers = [
        "日期", "成交金额", "订单数", "客户数", "访客数", "浏览量",
        "商品件数", "广告花费", "展现数", "点击数", "点击率",
        "待发货", "待处理售后",
    ];
    for (col, h) in headers.iter().enumerate() {
        ex!(worksheet.write_string_with_format(0, col as u16, *h, &header_fmt));
    }

    for (row, d) in daily.iter().enumerate() {
        let r = (row + 1) as u32;
        let f = |key: &str| -> String { d.get(key).and_then(|v| v.as_str()).unwrap_or("").to_string() };
        let fi = |key: &str| -> i64 { d.get(key).and_then(|v| v.as_i64()).unwrap_or(0) };

        ex!(worksheet.write_string_with_format(r, 0, &f("date"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 1, &f("sales_amount"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 2, &f("order_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 3, &f("customer_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 4, &f("visitor_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 5, &f("page_view_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 6, &f("item_sold_count"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 7, &f("ad_cost"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 8, &f("ad_impression"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 9, &f("ad_click"), &cell_fmt));
        ex!(worksheet.write_string_with_format(r, 10, &f("ad_ctr"), &cell_fmt));
        ex!(worksheet.write_number_with_format(r, 11, fi("ship_pending") as f64, &cell_fmt));
        ex!(worksheet.write_number_with_format(r, 12, fi("aftersale_pending") as f64, &cell_fmt));
    }

    ex!(worksheet.set_column_width(0, 14));

    ex!(workbook.save(path));
    Ok(count)
}

/// 从 Excel 文件导入商品列表（增量 upsert）
pub fn import_products_from_excel(conn: &Connection, path: &str) -> Result<usize, String> {
    use calamine::{Reader, open_workbook, Xlsx, Data};

    let mut workbook: Xlsx<_> = open_workbook(path)
        .map_err(|e| format!("打开 Excel 失败: {}", e))?;

    let sheet_names = workbook.sheet_names().to_vec();
    if sheet_names.is_empty() {
        return Err("Excel 中没有工作表".to_string());
    }

    let range = workbook.worksheet_range(&sheet_names[0])
        .map_err(|e| format!("读取工作表失败: {}", e))?;

    let mut rows = range.rows();
    // 跳过表头行
    rows.next();

    // 辅助函数：从 Data 提取字符串
    let as_str = |d: Option<&Data>| -> String {
        match d {
            Some(Data::String(s)) => s.clone(),
            Some(Data::Float(f)) => format!("{:.0}", f),
            Some(Data::Int(i)) => format!("{}", i),
            _ => String::new(),
        }
    };
    let as_int = |d: Option<&Data>| -> i64 {
        match d {
            Some(Data::Int(i)) => *i,
            Some(Data::Float(f)) => *f as i64,
            _ => 0,
        }
    };

    let mut products = Vec::new();
    for row in rows {
        // 第0列 = SPU编码（product_code）
        let product_code = as_str(row.get(0));
        if product_code.is_empty() { continue; }

        let product_name = as_str(row.get(1));
        let brand = as_str(row.get(2));
        let category = as_str(row.get(3));
        let sku_count = as_int(row.get(4));
        let price_range = as_str(row.get(5));
        let total_stock = as_str(row.get(6));
        let info_score = as_int(row.get(7));
        let status = if as_str(row.get(8)).is_empty() { "上架中".to_string() } else { as_str(row.get(8)) };
        let is_self = as_int(row.get(9));
        let on_sale_time = as_str(row.get(10));
        let created_time = as_str(row.get(11));
        let modified_time = as_str(row.get(12));
        let tags = as_str(row.get(13));
        let good_rate = as_str(row.get(14));
        let review_count = as_str(row.get(15));
        let active_reviews = as_str(row.get(16));

        products.push(serde_json::json!({
            "product_code": product_code,
            "product_name": product_name,
            "brand": brand,
            "category": category,
            "sku_count": sku_count,
            "price_range": price_range,
            "total_stock": total_stock,
            "info_score": info_score,
            "status": status,
            "is_self_operated": is_self,
            "on_sale_time": on_sale_time,
            "created_time": created_time,
            "modified_time": modified_time,
            "tags": tags,
            "review_count": review_count,
            "good_rate": good_rate,
            "active_reviews": active_reviews,
            "raw_json": ""
        }));
    }

    let saved = upsert_products(conn, &products).map_err(|e| e.to_string())?;
    Ok(saved)
}

// ---- 商品分析对比数据 (product_analytics) ----

/// 批量保存商品分析数据（增量 upsert，支持 compare_type）
/// 使用 INSERT OR REPLACE，依赖 UNIQUE 约束自动判断替换范围
pub fn upsert_product_analytics(conn: &Connection, data: &[serde_json::Value], compare_type: &str) -> Result<usize, String> {
    // 先清理之前date为空的脏数据
    conn.execute("DELETE FROM product_analytics WHERE date = '' OR date IS NULL", [])
        .map_err(|e| format!("清理旧数据失败: {}", e))?;

    // 运行时检查：确保 UNIQUE 约束包含 compare_type
    // 如果旧约束 UNIQUE(product_code, date) 仍在，INSERT OR REPLACE 会跨类型覆盖
    ensure_analytics_unique_constraint(conn);

    let mut saved = 0usize;
    for d in data {
        let product_code = d.get("product_code").and_then(|v| v.as_str()).unwrap_or("");
        if product_code.is_empty() { continue; }

        let date = d.get("date").and_then(|v| v.as_str()).unwrap_or("");
        let compare_date = d.get("compare_date").and_then(|v| v.as_str()).unwrap_or("");
        let visitors = d.get("visitors").and_then(|v| v.as_str()).unwrap_or("");
        let compare_visitors = d.get("compare_visitors").and_then(|v| v.as_str()).unwrap_or("");
        let visitors_change = d.get("visitors_change").and_then(|v| v.as_str()).unwrap_or("");
        let page_views = d.get("page_views").and_then(|v| v.as_str()).unwrap_or("");
        let compare_page_views = d.get("compare_page_views").and_then(|v| v.as_str()).unwrap_or("");
        let page_views_change = d.get("page_views_change").and_then(|v| v.as_str()).unwrap_or("");
        let add_to_cart = d.get("add_to_cart").and_then(|v| v.as_str()).unwrap_or("");
        let compare_add_to_cart = d.get("compare_add_to_cart").and_then(|v| v.as_str()).unwrap_or("");
        let add_to_cart_change = d.get("add_to_cart_change").and_then(|v| v.as_str()).unwrap_or("");
        let order_items = d.get("order_items").and_then(|v| v.as_str()).unwrap_or("");
        let compare_order_items = d.get("compare_order_items").and_then(|v| v.as_str()).unwrap_or("");
        let order_items_change = d.get("order_items_change").and_then(|v| v.as_str()).unwrap_or("");
        let sales_amount = d.get("sales_amount").and_then(|v| v.as_str()).unwrap_or("");
        let compare_sales_amount = d.get("compare_sales_amount").and_then(|v| v.as_str()).unwrap_or("");
        let sales_amount_change = d.get("sales_amount_change").and_then(|v| v.as_str()).unwrap_or("");

        let now = chrono::Local::now().format("%Y-%m-%d %H:%M:%S").to_string();

        // 使用 INSERT OR REPLACE：自动处理新旧 UNIQUE 约束
        // 新表 UNIQUE(product_code, date, compare_type) → 只替换同类型记录
        // 旧表 UNIQUE(product_code, date) → 替换同 product+date 记录
        conn.execute(
            "INSERT OR REPLACE INTO product_analytics (
                product_code, date, compare_type, compare_date,
                visitors, compare_visitors, visitors_change,
                page_views, compare_page_views, page_views_change,
                add_to_cart, compare_add_to_cart, add_to_cart_change,
                order_items, compare_order_items, order_items_change,
                sales_amount, compare_sales_amount, sales_amount_change,
                created_at
            ) VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13,?14,?15,?16,?17,?18,?19,?20)",
            rusqlite::params![
                product_code, date, compare_type, compare_date,
                visitors, compare_visitors, visitors_change,
                page_views, compare_page_views, page_views_change,
                add_to_cart, compare_add_to_cart, add_to_cart_change,
                order_items, compare_order_items, order_items_change,
                sales_amount, compare_sales_amount, sales_amount_change,
                now
            ],
        ).map_err(|e| format!("insert product_analytics 失败: {}", e))?;
        saved += 1;
    }
    Ok(saved)
}

/// 获取商品分析数据（每个SPU只取最新一条，支持按compare_type筛选）
pub fn get_product_analytics(conn: &Connection, product_code: Option<&str>, compare_type: Option<&str>, limit_days: i32) -> Result<Vec<serde_json::Value>, String> {
    let sql = if product_code.is_some() && compare_type.is_some() {
        "SELECT * FROM product_analytics WHERE product_code = ?1 AND compare_type = ?2 ORDER BY date DESC LIMIT ?3"
    } else if compare_type.is_some() {
        "SELECT pa.* FROM product_analytics pa INNER JOIN (SELECT product_code, MAX(date) as max_date FROM product_analytics WHERE compare_type = ?1 GROUP BY product_code) latest ON pa.product_code = latest.product_code AND pa.date = latest.max_date AND pa.compare_type = ?1 ORDER BY pa.date DESC"
    } else if product_code.is_some() {
        "SELECT * FROM product_analytics WHERE product_code = ?1 ORDER BY date DESC LIMIT ?2"
    } else {
        "SELECT pa.* FROM product_analytics pa INNER JOIN (SELECT product_code, compare_type, MAX(date) as max_date FROM product_analytics GROUP BY product_code, compare_type) latest ON pa.product_code = latest.product_code AND pa.compare_type = latest.compare_type AND pa.date = latest.max_date ORDER BY pa.date DESC"
    };

    let mut stmt = conn.prepare(sql).map_err(|e| e.to_string())?;
    let rows: Vec<serde_json::Value> = match (product_code, compare_type) {
        (Some(code), Some(ct)) => stmt.query_map(rusqlite::params![code, ct, limit_days], |row| Ok(analytics_row_to_json(row))).map_err(|e| e.to_string())?.filter_map(|r| r.ok()).collect(),
        (None, Some(ct)) => stmt.query_map(rusqlite::params![ct], |row| Ok(analytics_row_to_json(row))).map_err(|e| e.to_string())?.filter_map(|r| r.ok()).collect(),
        (Some(code), None) => stmt.query_map(rusqlite::params![code, limit_days], |row| Ok(analytics_row_to_json(row))).map_err(|e| e.to_string())?.filter_map(|r| r.ok()).collect(),
        (None, None) => stmt.query_map(rusqlite::params![], |row| Ok(analytics_row_to_json(row))).map_err(|e| e.to_string())?.filter_map(|r| r.ok()).collect(),
    };
    Ok(rows)
}

fn analytics_row_to_json(row: &rusqlite::Row) -> serde_json::Value {
    serde_json::json!({
        "id": row.get::<_, i64>(0).unwrap_or(0),
        "product_code": row.get::<_, String>(1).unwrap_or_default(),
        "date": row.get::<_, String>(2).unwrap_or_default(),
        "compare_type": row.get::<_, String>(3).unwrap_or_default(),
        "compare_date": row.get::<_, Option<String>>(4).unwrap_or(None).unwrap_or_default(),
        "visitors": row.get::<_, String>(5).unwrap_or_default(),
        "compare_visitors": row.get::<_, Option<String>>(6).unwrap_or(None).unwrap_or_default(),
        "visitors_change": row.get::<_, Option<String>>(7).unwrap_or(None).unwrap_or_default(),
        "page_views": row.get::<_, String>(8).unwrap_or_default(),
        "compare_page_views": row.get::<_, Option<String>>(9).unwrap_or(None).unwrap_or_default(),
        "page_views_change": row.get::<_, Option<String>>(10).unwrap_or(None).unwrap_or_default(),
        "add_to_cart": row.get::<_, String>(11).unwrap_or_default(),
        "compare_add_to_cart": row.get::<_, Option<String>>(12).unwrap_or(None).unwrap_or_default(),
        "add_to_cart_change": row.get::<_, Option<String>>(13).unwrap_or(None).unwrap_or_default(),
        "order_items": row.get::<_, String>(14).unwrap_or_default(),
        "compare_order_items": row.get::<_, Option<String>>(15).unwrap_or(None).unwrap_or_default(),
        "order_items_change": row.get::<_, Option<String>>(16).unwrap_or(None).unwrap_or_default(),
        "sales_amount": row.get::<_, String>(17).unwrap_or_default(),
        "compare_sales_amount": row.get::<_, Option<String>>(18).unwrap_or(None).unwrap_or_default(),
        "sales_amount_change": row.get::<_, Option<String>>(19).unwrap_or(None).unwrap_or_default(),
        "created_at": row.get::<_, String>(20).unwrap_or_default(),
    })
}

/// 导入商智 Excel 数据并按 SPU 匹配数据库商品
/// 只保留 product_code 在 products 表中存在的数据
pub fn import_sz_excel(conn: &Connection, path: &str) -> Result<serde_json::Value, String> {
    use calamine::{Reader, open_workbook, Xlsx, Data};

    let mut workbook: Xlsx<_> = open_workbook(path)
        .map_err(|e| format!("打开 Excel 失败: {}", e))?;

    let sheet_names = workbook.sheet_names().to_vec();
    if sheet_names.is_empty() {
        return Err("Excel 中没有工作表".to_string());
    }

    let range = workbook.worksheet_range(&sheet_names[0])
        .map_err(|e| format!("读取工作表失败: {}", e))?;

    let mut rows_iter = range.rows();

    // 读取表头行，确定列索引
    let header_row = rows_iter.next().ok_or("Excel 为空")?;
    let mut col_spu = 0usize;
    let mut col_product_name = 1usize;
    let mut col_visitors = 2usize;
    let mut col_page_views = 3usize;
    let mut col_add_to_cart = 4usize;
    let mut col_order_items = 5usize;
    let mut col_sales_amount = 6usize;

    // 智能匹配表头列
    let as_str = |d: Option<&Data>| -> String {
        match d {
            Some(Data::String(s)) => s.clone(),
            Some(Data::Float(f)) => format!("{:.0}", f),
            Some(Data::Int(i)) => format!("{}", i),
            _ => String::new(),
        }
    };

    for (i, cell) in header_row.iter().enumerate() {
        let h = as_str(Some(cell)).to_lowercase();
        if h.contains("spu") || h.contains("商品编码") || h.contains("商品id") {
            col_spu = i;
        } else if h.contains("商品名称") || h.contains("商品名") {
            col_product_name = i;
        } else if h.contains("访客") {
            col_visitors = i;
        } else if h.contains("浏览") || h.contains("pv") {
            col_page_views = i;
        } else if h.contains("加购") {
            col_add_to_cart = i;
        } else if h.contains("下单") || h.contains("订单") {
            col_order_items = i;
        } else if h.contains("成交") || h.contains("销售额") || h.contains("金额") {
            col_sales_amount = i;
        }
    }

    log::info!("[商智Excel] 列映射: SPU={}, 名称={}, 访客={}, 浏览={}, 加购={}, 下单={}, 成交={}", 
        col_spu, col_product_name, col_visitors, col_page_views, col_add_to_cart, col_order_items, col_sales_amount);

    // 获取数据库中所有 SPU
    let existing = get_all_products(conn).map_err(|e| e.to_string())?;
    let existing_spus: std::collections::HashSet<String> = existing.iter()
        .filter_map(|p| p.get("product_code").and_then(|v| v.as_str()).map(|s| s.to_string()))
        .collect();
    log::info!("[商智Excel] 数据库中有 {} 个SPU", existing_spus.len());

    // 从日期行获取日期范围
    let today = chrono::Local::now().format("%Y-%m-%d").to_string();

    let mut matched = 0usize;
    let mut skipped = 0usize;
    let mut analytics = Vec::new();

    for row in rows_iter {
        let spu_raw = as_str(row.get(col_spu));
        // SPU 可能在数字格式，需要转为整数去掉小数点
        let spu = if spu_raw.contains('.') {
            spu_raw.split('.').next().unwrap_or("").to_string()
        } else {
            spu_raw
        };
        if spu.is_empty() { skipped += 1; continue; }

        // 只匹配数据库中存在的 SPU
        if !existing_spus.contains(&spu) {
            skipped += 1;
            continue;
        }

        let visitors = as_str(row.get(col_visitors));
        let page_views = as_str(row.get(col_page_views));
        let add_to_cart = as_str(row.get(col_add_to_cart));
        let order_items = as_str(row.get(col_order_items));
        let sales_amount = as_str(row.get(col_sales_amount));

        analytics.push(serde_json::json!({
            "product_code": spu,
            "date": today,
            "compare_date": "",
            "visitors": visitors,
            "compare_visitors": "",
            "visitors_change": "",
            "page_views": page_views,
            "compare_page_views": "",
            "page_views_change": "",
            "add_to_cart": add_to_cart,
            "compare_add_to_cart": "",
            "add_to_cart_change": "",
            "order_items": order_items,
            "compare_order_items": "",
            "order_items_change": "",
            "sales_amount": sales_amount,
            "compare_sales_amount": "",
            "sales_amount_change": ""
        }));
        matched += 1;
    }

    log::info!("[商智Excel] 匹配 {} 条，跳过 {} 条", matched, skipped);

    let saved = if !analytics.is_empty() {
        upsert_product_analytics(conn, &analytics, "day")?
    } else {
        0
    };

    Ok(serde_json::json!({
        "total_rows": matched + skipped,
        "matched": matched,
        "skipped": skipped,
        "saved": saved
    }))
}

/// 确保 product_analytics 表的 UNIQUE 约束包含 compare_type
/// 如果旧约束 UNIQUE(product_code, date) 仍在，需要重建表
fn ensure_analytics_unique_constraint(conn: &Connection) {
    // 获取表定义，检查 UNIQUE 约束中是否包含 compare_type
    let table_sql = {
        let mut stmt = match conn.prepare("SELECT sql FROM sqlite_master WHERE type='table' AND name='product_analytics'") {
            Ok(s) => s,
            Err(_) => return,
        };
        let mut rows = match stmt.query([]) {
            Ok(r) => r,
            Err(_) => return,
        };
        match rows.next() {
            Ok(Some(row)) => row.get::<_, String>(0).unwrap_or_default(),
            _ => return,
        }
    };

    // 提取 UNIQUE 约束子句中的列名
    let unique_cols: Vec<&str> = {
        // 查找 UNIQUE(product_code, date, ...) 中的列名
        let unique_start = table_sql.find("UNIQUE(").map(|p| &table_sql[p..])
            .or_else(|| table_sql.find("unique(").map(|p| &table_sql[p..]));
        match unique_start {
            None => vec![],
            Some(s) => {
                let paren_start = s.find('(').unwrap_or(0);
                let paren_end = s.find(')').unwrap_or(s.len());
                let cols_str = &s[paren_start + 1..paren_end];
                cols_str.split(',').map(|c| c.trim()).collect()
            }
        }
    };

    // 判断 compare_type 是否在 UNIQUE 约束列中
    let has_compare_in_unique = unique_cols.iter().any(|c| *c == "compare_type");
    if has_compare_in_unique {
        return; // 约束已正确
    }

    log::warn!("[DB] product_analytics 表 UNIQUE 约束不含 compare_type (当前列: {:?})，开始重建", unique_cols);

    // 清理脏数据
    let _ = conn.execute("DELETE FROM product_analytics WHERE date = '' OR date IS NULL", []);
    let _ = conn.execute("DELETE FROM product_analytics WHERE id NOT IN (SELECT MAX(id) FROM product_analytics GROUP BY product_code, date)", []);

    let result = conn.execute_batch("
        ALTER TABLE product_analytics RENAME TO product_analytics_old;
        CREATE TABLE product_analytics (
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
        INSERT OR IGNORE INTO product_analytics (id, product_code, date, compare_type, compare_date, visitors, compare_visitors, visitors_change, page_views, compare_page_views, page_views_change, add_to_cart, compare_add_to_cart, add_to_cart_change, order_items, compare_order_items, order_items_change, sales_amount, compare_sales_amount, sales_amount_change, created_at)
        SELECT id, product_code, date, COALESCE(compare_type, 'day'), compare_date, visitors, compare_visitors, visitors_change, page_views, compare_page_views, page_views_change, add_to_cart, compare_add_to_cart, add_to_cart_change, order_items, compare_order_items, order_items_change, sales_amount, compare_sales_amount, sales_amount_change, created_at FROM product_analytics_old;
        DROP TABLE product_analytics_old;
        CREATE INDEX idx_analytics_date ON product_analytics(date);
        CREATE INDEX idx_analytics_product ON product_analytics(product_code);
        CREATE INDEX idx_analytics_compare_type ON product_analytics(compare_type);
    ");

    match result {
        Ok(()) => log::info!("[DB] product_analytics 表 UNIQUE 约束重建成功"),
        Err(e) => {
            log::error!("[DB] product_analytics 表重建失败: {}，尝试恢复", e);
            let _ = conn.execute_batch("DROP TABLE IF EXISTS product_analytics; ALTER TABLE product_analytics_old RENAME TO product_analytics;");
        }
    }
}

// ---- 上传记录 (upload_records) ----

/// 写入一条上传记录
pub fn save_upload_record(conn: &Connection, kind: &str, file_name: &str, status: &str, message: &str) -> Result<()> {
    let now = chrono::Local::now().format("%Y-%m-%d %H:%M:%S").to_string();
    conn.execute(
        "INSERT INTO upload_records (kind, file_name, status, message, created_at) VALUES (?1, ?2, ?3, ?4, ?5)",
        params![kind, file_name, status, message, now],
    )?;
    Ok(())
}

/// 获取最近 limit 条上传记录，按时间倒序
pub fn list_upload_records(conn: &Connection, limit: u32) -> Result<Vec<serde_json::Value>> {
    let mut stmt = conn.prepare(
        "SELECT id, kind, file_name, status, message, created_at FROM upload_records ORDER BY id DESC LIMIT ?1"
    )?;
    let rows = stmt.query_map(params![limit], |row| {
        Ok(serde_json::json!({
            "id": row.get::<_, i64>(0)?,
            "kind": row.get::<_, String>(1)?,
            "file_name": row.get::<_, String>(2)?,
            "status": row.get::<_, String>(3)?,
            "message": row.get::<_, Option<String>>(4)?.unwrap_or_default(),
            "created_at": row.get::<_, String>(5)?,
        }))
    })?;
    rows.collect()
}
