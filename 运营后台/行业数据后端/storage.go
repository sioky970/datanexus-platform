package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

// openDatabase 连接生产服务器 MySQL，使用独立数据库 datanexus_industry。
// 环境变量与 Go 平台后端保持一致，共用同一 MySQL 实例，仅数据库名不同。
func openDatabase() (*sql.DB, error) {
	host := envOr("MYSQL_HOST", "127.0.0.1")
	port := envOr("MYSQL_PORT", "3306")
	user := envOr("MYSQL_USER", "")
	password := envOr("MYSQL_PASSWORD", "")
	database := envOr("MYSQL_DATABASE", "datanexus_industry")

	if user == "" {
		return nil, fmt.Errorf("mysql env is incomplete: MYSQL_USER is required")
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=UTC&multiStatements=true",
		user, password, host, port, database)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	log.Printf("[industry_backend] MySQL 已连接: %s:%s/%s", host, port, database)
	return db, nil
}

// ensureSchema 自动创建表结构（CREATE TABLE IF NOT EXISTS 模式，与平台后端一致）
func ensureSchema(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS industry_custom_configs (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  industry_code VARCHAR(64) NOT NULL,
  industry_name VARCHAR(128) NOT NULL,
  config_name VARCHAR(128) NOT NULL,
  config_json LONGTEXT,
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_user_industry (user_id, industry_code),
  INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_custom_data (
  id VARCHAR(64) PRIMARY KEY,
  config_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  data_category VARCHAR(64) NOT NULL,
  data_key VARCHAR(128) NOT NULL,
  data_value LONGTEXT,
  data_type VARCHAR(32) NOT NULL DEFAULT 'text',
  sort_order INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_config_category (config_id, data_category),
  INDEX idx_user_data (user_id, data_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_users (
  id VARCHAR(64) PRIMARY KEY,
  username VARCHAR(64) NOT NULL UNIQUE,
  password VARCHAR(255) NOT NULL,
  name VARCHAR(64) NOT NULL,
  role VARCHAR(32) NOT NULL DEFAULT 'user',
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  email VARCHAR(128) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  must_change_password TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_industry_users_role (role),
  INDEX idx_industry_users_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_sessions (
  token VARCHAR(128) PRIMARY KEY,
  refresh_token VARCHAR(128) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  expires_at DATETIME NOT NULL,
  refresh_expires_at DATETIME NOT NULL,
  revoked_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_industry_sessions_user_id (user_id),
  INDEX idx_industry_sessions_expires_at (expires_at),
  INDEX idx_industry_sessions_refresh_token (refresh_token)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_settings (
  id VARCHAR(64) PRIMARY KEY,
  setting_key VARCHAR(128) NOT NULL UNIQUE,
  setting_value LONGTEXT NOT NULL,
  setting_group VARCHAR(64) NOT NULL DEFAULT 'general',
  description VARCHAR(255) NOT NULL DEFAULT '',
  updated_at DATETIME NOT NULL,
  INDEX idx_industry_settings_group (setting_group)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_market_index (
  id VARCHAR(64) PRIMARY KEY,
  index_date DATE NOT NULL,
  overall_index DECIMAL(5,2) NOT NULL,
  fresh_aquatic_index DECIMAL(5,2) NOT NULL,
  hairy_crab_index DECIMAL(5,2) NOT NULL,
  gift_voucher_index DECIMAL(5,2) NOT NULL,
  gift_package_index DECIMAL(5,2) NOT NULL,
  is_predicted TINYINT(1) NOT NULL DEFAULT 0,
  trend_direction VARCHAR(16) NOT NULL DEFAULT 'stable',
  change_rate DECIMAL(5,2) NOT NULL DEFAULT 0,
  key_factors TEXT,
  analysis_summary TEXT,
  total_gmv DECIMAL(12,2) NULL,
  order_count DECIMAL(10,2) NULL,
  avg_price DECIMAL(8,2) NULL,
  active_merchants INT NULL,
  conversion_rate DECIMAL(5,2) NULL,
  hot_category VARCHAR(32) NULL,
  generated_at DATETIME NOT NULL,
  UNIQUE KEY uk_market_date (index_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_ad_plans (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  plan_date DATE NOT NULL,
  content_json LONGTEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ad_plan_user (user_id),
  INDEX idx_ad_plan_date (plan_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_product_copies (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  plan_date DATE NOT NULL,
  content_json LONGTEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_product_copy_user (user_id),
  INDEX idx_product_copy_date (plan_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_product_copy_configs (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL UNIQUE,
  brand_name VARCHAR(128) NOT NULL DEFAULT '',
  features JSON,
  sku_count INT NOT NULL DEFAULT 5,
  marketing_direction VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_product_copy_config_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_sku_monitors (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  sku VARCHAR(64) NOT NULL,
  url VARCHAR(512) NOT NULL DEFAULT '',
  product_title VARCHAR(512) NOT NULL DEFAULT '',
  title_updated_at DATETIME NULL,
  monitor_started_at DATETIME NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uk_sku_monitor_user_sku (user_id, sku),
  INDEX idx_sku_monitor_user (user_id),
  INDEX idx_sku_monitor_sku (sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_sku_monitor_data (
  id VARCHAR(64) PRIMARY KEY,
  sku VARCHAR(64) NOT NULL,
  competition_index DECIMAL(8,2) NOT NULL,
  search_index DECIMAL(8,2) NOT NULL,
  traffic_index DECIMAL(8,2) NOT NULL,
  recorded_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_sku_data_sku (sku),
  INDEX idx_sku_data_recorded (recorded_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
`
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("ensureSchema: %w", err)
	}

	// 已有库的列迁移（CREATE TABLE IF NOT EXISTS 不会补列）
	migrations := []struct{ col, def string }{
		{"total_gmv", "DECIMAL(12,2) NULL"},
		{"order_count", "DECIMAL(10,2) NULL"},
		{"avg_price", "DECIMAL(8,2) NULL"},
		{"active_merchants", "INT NULL"},
		{"conversion_rate", "DECIMAL(5,2) NULL"},
		{"hot_category", "VARCHAR(32) NULL"},
	}
	for _, m := range migrations {
		if err := addColumnIfMissing(db, "industry_market_index", m.col, m.def); err != nil {
			return fmt.Errorf("migrate column %s: %w", m.col, err)
		}
	}

	// 历史库迁移：删除 industry_ad_plans 的 (user_id, plan_date) 唯一约束，
	// 允许同一用户在同一日期生成多条投放计划，支持历史时间轴与对比功能。
	if err := dropIndexIfExists(db, "industry_ad_plans", "uk_ad_plan_user_date"); err != nil {
		return fmt.Errorf("migrate drop uk_ad_plan_user_date: %w", err)
	}

	// 产品文本配置表迁移：补 marketing_direction 列（营销方向选择）
	if err := addColumnIfMissing(db, "industry_product_copy_configs", "marketing_direction", "VARCHAR(64) NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate column marketing_direction: %w", err)
	}

	// SKU监控数据表迁移：删除已废弃的 conversion_index 列（不再需要转化指数）
	if err := dropColumnIfExists(db, "industry_sku_monitor_data", "conversion_index"); err != nil {
		return fmt.Errorf("migrate drop conversion_index: %w", err)
	}

	// SKU监控表迁移：补 monitor_started_at 列（记录每次开始监控的时间，用于过滤历史数据）
	if err := addColumnIfMissing(db, "industry_sku_monitors", "monitor_started_at", "DATETIME NULL"); err != nil {
		return fmt.Errorf("migrate column monitor_started_at: %w", err)
	}
	// 已有记录补默认值：monitor_started_at 为空时用 updated_at 填充（即上次激活时间）
	if _, err := db.Exec("UPDATE industry_sku_monitors SET monitor_started_at = updated_at WHERE monitor_started_at IS NULL AND status = 'active'"); err != nil {
		log.Printf("[industry_backend] 补 monitor_started_at 默认值失败(可忽略): %v", err)
	}

	// 一次性清理：清空旧的模拟数据（之前会话生成的数据不区分监控起始时间，全部清除重新收集）
	var cleaned int
	db.QueryRow("SELECT COUNT(*) FROM industry_settings WHERE setting_key = 'sku_monitor_data_cleaned_v1'").Scan(&cleaned)
	if cleaned == 0 {
		db.Exec("DELETE FROM industry_sku_monitor_data")
		now := time.Now().UTC()
		db.Exec("INSERT INTO industry_settings (id, setting_key, setting_value, setting_group, description, updated_at) VALUES (?, 'sku_monitor_data_cleaned_v1', '1', 'general', '清空旧SKU监控模拟数据(一次性迁移)', ?)",
			newIndustryID(), now)
		log.Printf("[industry_backend] 已清空旧的SKU监控模拟数据（一次性迁移）")
	}

	log.Printf("[industry_backend] 数据库表结构初始化完成")

	if err := seedDefaultAdmin(db); err != nil {
		return fmt.Errorf("seedDefaultAdmin: %w", err)
	}
	return nil
}

// addColumnIfMissing 幂等补列：通过 information_schema 检查列是否存在，不存在则 ALTER TABLE 添加。
// 用于已有库的列迁移（CREATE TABLE IF NOT EXISTS 不会给已存在的表补列）。
func addColumnIfMissing(db *sql.DB, table, column, def string) error {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?",
		table, column,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, def))
	if err != nil {
		log.Printf("[industry_backend] ALTER TABLE %s ADD %s 失败(可能已存在): %v", table, column, err)
	}
	return nil
}

// dropIndexIfExists 幂等删索引：通过 information_schema 检查索引是否存在，存在则 DROP INDEX。
// 用于已有库的约束迁移（如删除历史唯一键，允许多条记录）。
func dropIndexIfExists(db *sql.DB, table, indexName string) error {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?",
		table, indexName,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", table, indexName))
	if err != nil {
		log.Printf("[industry_backend] ALTER TABLE %s DROP INDEX %s 失败: %v", table, indexName, err)
	}
	return nil
}

// dropColumnIfExists 幂等删列：通过 information_schema 检查列是否存在，存在则 ALTER TABLE DROP COLUMN。
// 用于已有库的列清理（如删除已废弃的字段）。
func dropColumnIfExists(db *sql.DB, table, column string) error {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?",
		table, column,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", table, column))
	if err != nil {
		log.Printf("[industry_backend] ALTER TABLE %s DROP COLUMN %s 失败: %v", table, column, err)
	}
	return nil
}

// seedDefaultAdmin 检测 industry_users 表为空时插入默认管理员 admin/admin123。
// 密码可通过环境变量 INDUSTRY_DEFAULT_ADMIN_PASSWORD 覆盖（默认 admin123）。
// 首次登录提示修改密码（must_change_password=1）。
func seedDefaultAdmin(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM industry_users").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	password := strings.TrimSpace(envOr("INDUSTRY_DEFAULT_ADMIN_PASSWORD", "admin123"))
	if len(password) < 6 {
		password = "admin123"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	id := newIndustryID()
	_, err = db.Exec(
		"INSERT INTO industry_users (id, username, password, name, role, status, email, phone, must_change_password, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, "admin", string(hash), "默认管理员", "admin", "active", "", "", 1, now, now,
	)
	if err != nil {
		return err
	}
	log.Printf("[industry_backend] 已 seed 默认管理员: admin / %s（请尽快登录修改密码）", password)
	return nil
}

// newIndustryID 生成 32 字节 hex 编码的 ID（64 字符），与主平台 admin_users.id 风格一致。
// crypto/rand.Read 极少失败，失败时 panic 由上层兜底（与主平台 randomToken 用法一致）。
func newIndustryID() string {
	id, err := randomToken(32)
	if err != nil {
		panic("newIndustryID: rand.Read failed: " + err.Error())
	}
	return id
}

// ─── 用户/会话类型 ───────────────────────────────────

// industryUser 表示行业数据业务线的用户（管理员或普通用户）。
// 序列化时 password 字段用 json:"-" 隐藏，避免泄漏到接口响应。
type industryUser struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Password           string `json:"-"`
	Name               string `json:"name"`
	Role               string `json:"role"`
	Status             string `json:"status"`
	Email              string `json:"email"`
	Phone              string `json:"phone"`
	MustChangePassword bool   `json:"mustChangePassword"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

// ─── 用户 CRUD ───────────────────────────────────────

func (a *app) findIndustryUserByUsername(username string) (*industryUser, error) {
	var u industryUser
	var mustChange int
	err := a.db.QueryRow(
		"SELECT id, username, password, name, role, status, email, phone, must_change_password, created_at, updated_at FROM industry_users WHERE username = ?",
		username,
	).Scan(&u.ID, &u.Username, &u.Password, &u.Name, &u.Role, &u.Status, &u.Email, &u.Phone, &mustChange, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.MustChangePassword = mustChange == 1
	return &u, nil
}

func (a *app) findIndustryUserByID(id string) (*industryUser, error) {
	var u industryUser
	var mustChange int
	err := a.db.QueryRow(
		"SELECT id, username, password, name, role, status, email, phone, must_change_password, created_at, updated_at FROM industry_users WHERE id = ?",
		id,
	).Scan(&u.ID, &u.Username, &u.Password, &u.Name, &u.Role, &u.Status, &u.Email, &u.Phone, &mustChange, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.MustChangePassword = mustChange == 1
	return &u, nil
}

func (a *app) listIndustryUsers() ([]industryUser, error) {
	rows, err := a.db.Query(
		"SELECT id, username, password, name, role, status, email, phone, must_change_password, created_at, updated_at FROM industry_users ORDER BY created_at ASC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []industryUser
	for rows.Next() {
		var u industryUser
		var mustChange int
		if err := rows.Scan(&u.ID, &u.Username, &u.Password, &u.Name, &u.Role, &u.Status, &u.Email, &u.Phone, &mustChange, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		u.MustChangePassword = mustChange == 1
		result = append(result, u)
	}
	return result, rows.Err()
}

type industryUserCreateInput struct {
	Username string
	Password string
	Name     string
	Role     string
	Status   string
	Email    string
	Phone    string
}

func (a *app) createIndustryUser(in industryUserCreateInput) (*industryUser, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := newIndustryID()
	if _, err := a.db.Exec(
		"INSERT INTO industry_users (id, username, password, name, role, status, email, phone, must_change_password, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, in.Username, string(hash), in.Name, in.Role, in.Status, in.Email, in.Phone, 0, now, now,
	); err != nil {
		return nil, err
	}
	return a.findIndustryUserByID(id)
}

type industryUserUpdateInput struct {
	Name     *string
	Role     *string
	Status   *string
	Email    *string
	Phone    *string
	Password *string // 非空时更新密码
}

func (a *app) updateIndustryUser(id string, in industryUserUpdateInput) (*industryUser, error) {
	sets := []string{"updated_at = ?"}
	args := []interface{}{time.Now().UTC()}
	if in.Name != nil {
		sets = append(sets, "name = ?")
		args = append(args, *in.Name)
	}
	if in.Role != nil {
		sets = append(sets, "role = ?")
		args = append(args, *in.Role)
	}
	if in.Status != nil {
		sets = append(sets, "status = ?")
		args = append(args, *in.Status)
	}
	if in.Email != nil {
		sets = append(sets, "email = ?")
		args = append(args, *in.Email)
	}
	if in.Phone != nil {
		sets = append(sets, "phone = ?")
		args = append(args, *in.Phone)
	}
	if in.Password != nil && *in.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcryptCost)
		if err != nil {
			return nil, err
		}
		sets = append(sets, "password = ?", "must_change_password = 0")
		args = append(args, string(hash), 0)
	}
	args = append(args, id)
	query := "UPDATE industry_users SET " + strings.Join(sets, ", ") + " WHERE id = ?"
	res, err := a.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findIndustryUserByID(id)
}

func (a *app) deleteIndustryUser(id string) error {
	res, err := a.db.Exec("DELETE FROM industry_users WHERE id = ?", id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (a *app) countIndustryAdmins() (int, error) {
	var count int
	err := a.db.QueryRow("SELECT COUNT(*) FROM industry_users WHERE role = 'admin'").Scan(&count)
	return count, err
}

// ─── 会话 CRUD ───────────────────────────────────────

func (a *app) createIndustrySession(token, refreshToken, userID string, expiresAt, refreshExpiresAt time.Time) error {
	now := time.Now().UTC()
	_, err := a.db.Exec(
		"INSERT INTO industry_sessions (token, refresh_token, user_id, expires_at, refresh_expires_at, revoked_at, created_at) VALUES (?, ?, ?, ?, ?, NULL, ?)",
		token, refreshToken, userID, expiresAt, refreshExpiresAt, now,
	)
	return err
}

// findIndustryUserByToken 通过 access token 查找用户，同时校验未过期、未撤销。
func (a *app) findIndustryUserByToken(token string) (*industryUser, error) {
	var userID string
	err := a.db.QueryRow(
		"SELECT user_id FROM industry_sessions WHERE token = ? AND revoked_at IS NULL AND expires_at > ?",
		token, time.Now().UTC(),
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return a.findIndustryUserByID(userID)
}

func (a *app) findIndustryUserByRefreshToken(refreshToken string) (*industryUser, error) {
	var userID string
	err := a.db.QueryRow(
		"SELECT user_id FROM industry_sessions WHERE refresh_token = ? AND revoked_at IS NULL AND refresh_expires_at > ?",
		refreshToken, time.Now().UTC(),
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return a.findIndustryUserByID(userID)
}

func (a *app) deleteIndustrySession(token string) error {
	_, err := a.db.Exec("UPDATE industry_sessions SET revoked_at = ? WHERE token = ?", time.Now().UTC(), token)
	return err
}

func (a *app) deleteIndustrySessionByRefresh(refreshToken string) error {
	_, err := a.db.Exec("UPDATE industry_sessions SET revoked_at = ? WHERE refresh_token = ?", time.Now().UTC(), refreshToken)
	return err
}

// ─── 市场指数类型 & CRUD ─────────────────────────────

// marketIndexRow 表示一日的市场电商趋势指数。
type marketIndexRow struct {
	ID              string  `json:"-"`
	IndexDate       string  `json:"date"`
	OverallIndex    float64 `json:"overall"`
	FreshAquaticIdx float64 `json:"fresh"`
	HairyCrabIdx    float64 `json:"crab"`
	GiftVoucherIdx  float64 `json:"voucher"`
	GiftPackageIdx  float64 `json:"package"`
	IsPredicted     bool    `json:"isPredicted"`
	TrendDirection  string  `json:"trend"`
	ChangeRate      float64 `json:"changeRate"`
	KeyFactors      string  `json:"factors,omitempty"`
	AnalysisSummary string  `json:"summary,omitempty"`
	TotalGmv        float64 `json:"totalGmv"`        // 全市场总成交额（万元）
	OrderCount      float64 `json:"orderCount"`      // 全市场订单量（万单）
	AvgPrice        float64 `json:"avgPrice"`        // 平均客单价（元）
	ActiveMerchants int     `json:"activeMerchants"` // 活跃商家数
	ConversionRate  float64 `json:"conversionRate"`  // 转化率（%）
	HotCategory     string  `json:"hotCategory"`     // 领涨类目
}

// upsertMarketIndex 按日期唯一键插入或更新市场指数行。
func (a *app) upsertMarketIndex(row marketIndexRow) error {
	now := time.Now().UTC()
	var isPred int
	if row.IsPredicted {
		isPred = 1
	}
	_, err := a.db.Exec(
		`INSERT INTO industry_market_index
		  (id, index_date, overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, key_factors, analysis_summary, total_gmv, order_count, avg_price, active_merchants, conversion_rate, hot_category, generated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   overall_index=VALUES(overall_index), fresh_aquatic_index=VALUES(fresh_aquatic_index),
		   hairy_crab_index=VALUES(hairy_crab_index), gift_voucher_index=VALUES(gift_voucher_index),
		   gift_package_index=VALUES(gift_package_index), is_predicted=VALUES(is_predicted),
		   trend_direction=VALUES(trend_direction), change_rate=VALUES(change_rate),
		   key_factors=VALUES(key_factors), analysis_summary=VALUES(analysis_summary),
		   total_gmv=VALUES(total_gmv), order_count=VALUES(order_count), avg_price=VALUES(avg_price),
		   active_merchants=VALUES(active_merchants), conversion_rate=VALUES(conversion_rate),
		   hot_category=VALUES(hot_category), generated_at=VALUES(generated_at)`,
		newIndustryID(), row.IndexDate, row.OverallIndex, row.FreshAquaticIdx, row.HairyCrabIdx, row.GiftVoucherIdx, row.GiftPackageIdx,
		isPred, row.TrendDirection, row.ChangeRate, row.KeyFactors, row.AnalysisSummary,
		row.TotalGmv, row.OrderCount, row.AvgPrice, row.ActiveMerchants, row.ConversionRate, row.HotCategory, now,
	)
	return err
}

// getMarketIndexYear 查询指定年份的全部指数行（按日期升序）。
func (a *app) getMarketIndexYear(year int) ([]marketIndexRow, error) {
	rows, err := a.db.Query(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, IFNULL(key_factors,''), IFNULL(analysis_summary,''),
		   IFNULL(total_gmv,0), IFNULL(order_count,0), IFNULL(avg_price,0), IFNULL(active_merchants,0), IFNULL(conversion_rate,0), IFNULL(hot_category,'')
		 FROM industry_market_index
		 WHERE YEAR(index_date) = ?
		 ORDER BY index_date ASC`,
		year,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []marketIndexRow
	for rows.Next() {
		var r marketIndexRow
		var isPred int
		if err := rows.Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx, &isPred, &r.TrendDirection, &r.ChangeRate, &r.KeyFactors, &r.AnalysisSummary, &r.TotalGmv, &r.OrderCount, &r.AvgPrice, &r.ActiveMerchants, &r.ConversionRate, &r.HotCategory); err != nil {
			return nil, err
		}
		r.IsPredicted = isPred == 1
		result = append(result, r)
	}
	return result, rows.Err()
}

// getMarketIndexByDate 查询单日指数。
func (a *app) getMarketIndexByDate(date string) (*marketIndexRow, error) {
	var r marketIndexRow
	var isPred int
	err := a.db.QueryRow(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, IFNULL(key_factors,''), IFNULL(analysis_summary,''),
		   IFNULL(total_gmv,0), IFNULL(order_count,0), IFNULL(avg_price,0), IFNULL(active_merchants,0), IFNULL(conversion_rate,0), IFNULL(hot_category,'')
		 FROM industry_market_index WHERE index_date = ?`,
		date,
	).Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx, &isPred, &r.TrendDirection, &r.ChangeRate, &r.KeyFactors, &r.AnalysisSummary, &r.TotalGmv, &r.OrderCount, &r.AvgPrice, &r.ActiveMerchants, &r.ConversionRate, &r.HotCategory)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	r.IsPredicted = isPred == 1
	return &r, nil
}

// countMarketIndex 统计已有指数行数。
func (a *app) countMarketIndex() (int, error) {
	var count int
	err := a.db.QueryRow("SELECT COUNT(*) FROM industry_market_index").Scan(&count)
	return count, err
}

// ─── 设置读写（用于生成状态追踪）────────────────────

func (a *app) setSetting(key, value string) error {
	_, err := a.db.Exec(
		`INSERT INTO industry_settings (id, setting_key, setting_value, setting_group, description, updated_at)
		 VALUES (?, ?, ?, 'market_index', '', ?)
		 ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value), updated_at=VALUES(updated_at)`,
		newIndustryID(), key, value, time.Now().UTC(),
	)
	return err
}

func (a *app) getSetting(key string) (string, error) {
	var val string
	err := a.db.QueryRow("SELECT setting_value FROM industry_settings WHERE setting_key = ?", key).Scan(&val)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return val, nil
}
