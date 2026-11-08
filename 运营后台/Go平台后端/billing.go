package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type planDefinitionItem struct {
	ID                    string `json:"id"`
	PlanCode              string `json:"planCode"`
	PlanName              string `json:"planName"`
	PlanLevel             string `json:"planLevel"`
	MonthlyRequestLimit   int    `json:"monthlyRequestLimit"`
	MonthlyTokenLimit     int    `json:"monthlyTokenLimit"`
	MonthlyCostLimit      string `json:"monthlyCostLimit"`
	MaxShopCount          int    `json:"maxShopCount"`
	AllowAdvancedWorkflow bool   `json:"allowAdvancedWorkflow"`
	AllowPremiumModel     bool   `json:"allowPremiumModel"`
	IsActive              bool   `json:"isActive"`
	CreatedAt             string `json:"createdAt"`
	UpdatedAt             string `json:"updatedAt"`
}

type merchantPlanItem struct {
	ID           string `json:"id"`
	MerchantID   string `json:"merchantId"`
	MerchantName string `json:"merchantName"`
	PlanID       string `json:"planId"`
	PlanCode     string `json:"planCode"`
	PlanName     string `json:"planName"`
	PlanLevel    string `json:"planLevel"`
	MaxShopCount int    `json:"maxShopCount"`
	Status       string `json:"status"`
	StartedAt    string `json:"startedAt"`
	ExpiredAt    string `json:"expiredAt"`
	AutoRenew    bool   `json:"autoRenew"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type aiQuotaAccountItem struct {
	ID              string `json:"id"`
	ScopeType       string `json:"scopeType"`
	ScopeID         string `json:"scopeId"`
	QuotaType       string `json:"quotaType"`
	TotalAmount     string `json:"totalAmount"`
	UsedAmount      string `json:"usedAmount"`
	RemainingAmount string `json:"remainingAmount"`
	PeriodType      string `json:"periodType"`
	PeriodStart     string `json:"periodStart"`
	PeriodEnd       string `json:"periodEnd"`
	UpdatedAt       string `json:"updatedAt"`
	CreatedAt       string `json:"createdAt"`
}

type aiQuotaTransactionItem struct {
	ID              string `json:"id"`
	ScopeType       string `json:"scopeType"`
	ScopeID         string `json:"scopeId"`
	RequestID       string `json:"requestId"`
	WorkflowRunID   string `json:"workflowRunId"`
	TransactionType string `json:"transactionType"`
	QuotaType       string `json:"quotaType"`
	Amount          string `json:"amount"`
	BeforeAmount    string `json:"beforeAmount"`
	AfterAmount     string `json:"afterAmount"`
	CreatedAt       string `json:"createdAt"`
}

type aiBillingLedgerItem struct {
	ID             string `json:"id"`
	MerchantID     string `json:"merchantId"`
	ShopID         string `json:"shopId"`
	UserID         string `json:"userId"`
	RequestID      string `json:"requestId"`
	WorkflowRunID  string `json:"workflowRunId"`
	BizModule      string `json:"bizModule"`
	ModelName      string `json:"modelName"`
	TotalTokens    int    `json:"totalTokens"`
	EstimatedCost  string `json:"estimatedCost"`
	SettlementCost string `json:"settlementCost"`
	BillingStatus  string `json:"billingStatus"`
	CreatedAt      string `json:"createdAt"`
}

type aiBillingDimensionItem struct {
	Dimension    string `json:"dimension"`
	RequestCount int    `json:"requestCount"`
	TotalTokens  int    `json:"totalTokens"`
	TotalCost    string `json:"totalCost"`
}

type aiBudgetRuleItem struct {
	ID             string  `json:"id"`
	ScopeType      string  `json:"scopeType"`
	ScopeID        string  `json:"scopeId"`
	BudgetType     string  `json:"budgetType"`
	BudgetAmount   string  `json:"budgetAmount"`
	WarnThresholds []int   `json:"warnThresholds"`
	IsActive       bool    `json:"isActive"`
	CurrentSpent   string  `json:"currentSpent,omitempty"`
	UsagePercent   float64 `json:"usagePercent,omitempty"`
	AlertLevel     string  `json:"alertLevel,omitempty"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

type aiBudgetAlertItem struct {
	ID           string `json:"id"`
	ScopeType    string `json:"scopeType"`
	ScopeID      string `json:"scopeId"`
	BudgetRuleID string `json:"budgetRuleId"`
	AlertLevel   string `json:"alertLevel"`
	Message      string `json:"message"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

func normalizePlanStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "", "active":
		return "active"
	case "inactive", "expired", "pending":
		return strings.TrimSpace(value)
	default:
		return strings.TrimSpace(value)
	}
}

func normalizeQuotaTransactionType(value string) string {
	switch strings.TrimSpace(value) {
	case "grant", "deduct", "rollback", "reset":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func normalizeQuotaPeriodType(value string) string {
	switch strings.TrimSpace(value) {
	case "", "monthly":
		return "monthly"
	case "daily", "yearly", "custom":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func defaultQuotaPeriodRange(periodType string, now time.Time) (string, string) {
	switch normalizeQuotaPeriodType(periodType) {
	case "daily":
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		end := start.Add(24*time.Hour - time.Second)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	case "yearly":
		start := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(now.Year(), time.December, 31, 23, 59, 59, 0, time.UTC)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	default:
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0).Add(-time.Second)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	}
}

func normalizeQuotaPeriodDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC().Format("2006-01-02")
		}
	}
	return value
}

func parseWarnThresholds(raw string) []int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []int{50, 80, 100}
	}
	var values []int
	if err := json.Unmarshal([]byte(raw), &values); err == nil && len(values) > 0 {
		return values
	}
	return []int{50, 80, 100}
}

func encodeWarnThresholds(values []int) string {
	if len(values) == 0 {
		values = []int{50, 80, 100}
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return "[50,80,100]"
	}
	return string(payload)
}

func budgetAlertLevel(currentSpent, budgetAmount float64, thresholds []int) (float64, string) {
	if budgetAmount <= 0 {
		return 0, "none"
	}
	percent := currentSpent / budgetAmount * 100
	level := "none"
	for _, threshold := range thresholds {
		if percent >= float64(threshold) {
			switch {
			case threshold >= 100:
				level = "critical"
			case threshold >= 80:
				level = "warning"
			default:
				level = "notice"
			}
		}
	}
	return percent, level
}

func (a *app) listPlanDefinitions() ([]planDefinitionItem, error) {
	rows, err := a.db.Query(`SELECT id, plan_code, plan_name, plan_level, monthly_request_limit, monthly_token_limit,
		monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at
		FROM plan_definitions ORDER BY is_active DESC, plan_level ASC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]planDefinitionItem, 0)
	for rows.Next() {
		var (
			item             planDefinitionItem
			monthlyCostLimit sql.NullString
			createdAt        time.Time
			updatedAt        time.Time
		)
		if err := rows.Scan(&item.ID, &item.PlanCode, &item.PlanName, &item.PlanLevel, &item.MonthlyRequestLimit, &item.MonthlyTokenLimit,
			&monthlyCostLimit, &item.MaxShopCount, &item.AllowAdvancedWorkflow, &item.AllowPremiumModel, &item.IsActive, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.MonthlyCostLimit = parseDecimalText(monthlyCostLimit)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) findPlanDefinitionByID(id string) (*planDefinitionItem, error) {
	var (
		item             planDefinitionItem
		monthlyCostLimit sql.NullString
		createdAt        time.Time
		updatedAt        time.Time
	)
	err := a.db.QueryRow(`SELECT id, plan_code, plan_name, plan_level, monthly_request_limit, monthly_token_limit,
		monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at
		FROM plan_definitions WHERE id = ? LIMIT 1`, id).
		Scan(&item.ID, &item.PlanCode, &item.PlanName, &item.PlanLevel, &item.MonthlyRequestLimit, &item.MonthlyTokenLimit,
			&monthlyCostLimit, &item.MaxShopCount, &item.AllowAdvancedWorkflow, &item.AllowPremiumModel, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.MonthlyCostLimit = parseDecimalText(monthlyCostLimit)
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) createPlanDefinition(item planDefinitionItem) (*planDefinitionItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "plan-" + id
	_, err = a.db.Exec(`INSERT INTO plan_definitions (id, plan_code, plan_name, plan_level, monthly_request_limit, monthly_token_limit,
		monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.PlanCode, item.PlanName, item.PlanLevel, item.MonthlyRequestLimit, item.MonthlyTokenLimit,
		item.MonthlyCostLimit, item.MaxShopCount, boolToInt(item.AllowAdvancedWorkflow), boolToInt(item.AllowPremiumModel),
		boolToInt(item.IsActive), now, now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	item.UpdatedAt = item.CreatedAt
	return &item, nil
}

func (a *app) updatePlanDefinition(id string, item planDefinitionItem) (*planDefinitionItem, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE plan_definitions
		SET plan_code = ?, plan_name = ?, plan_level = ?, monthly_request_limit = ?, monthly_token_limit = ?,
			monthly_cost_limit = ?, max_shop_count = ?, allow_advanced_workflow = ?, allow_premium_model = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.PlanCode, item.PlanName, item.PlanLevel, item.MonthlyRequestLimit, item.MonthlyTokenLimit,
		item.MonthlyCostLimit, item.MaxShopCount, boolToInt(item.AllowAdvancedWorkflow), boolToInt(item.AllowPremiumModel),
		boolToInt(item.IsActive), now, id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findPlanDefinitionByID(id)
}

func (a *app) listMerchantPlans(merchantID, status string) ([]merchantPlanItem, error) {
	// 套餐元数据唯一来源为用户套餐（page_permission_plans）；历史 plan_definitions 仅作老数据兜底。
	query := `SELECT mp.id, mp.merchant_id,
		COALESCE(mu.merchant_name, ''), mp.plan_id,
		COALESCE(NULLIF(pp.plan_code, ''), pd.plan_code, ''),
		COALESCE(NULLIF(pp.plan_name, ''), pd.plan_name, ''),
		COALESCE(NULLIF(pd.plan_level, ''), pp.plan_name, ''),
		COALESCE(NULLIF(pp.max_shop_count, 0), pd.max_shop_count, 0),
		mp.status, mp.started_at, mp.expired_at, mp.auto_renew, mp.created_at, mp.updated_at
		FROM merchant_plans mp
		LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
		LEFT JOIN plan_definitions pd ON pd.id = mp.plan_id
		LEFT JOIN (
			SELECT merchant_id, MAX(merchant_name) AS merchant_name
			FROM merchant_users GROUP BY merchant_id
		) mu ON mu.merchant_id = mp.merchant_id
		WHERE 1 = 1`
	args := make([]interface{}, 0, 2)
	if strings.TrimSpace(merchantID) != "" {
		query += " AND mp.merchant_id = ?"
		args = append(args, strings.TrimSpace(merchantID))
	}
	if strings.TrimSpace(status) != "" {
		query += " AND mp.status = ?"
		args = append(args, strings.TrimSpace(status))
	}
	query += " ORDER BY mp.updated_at DESC, mp.created_at DESC"

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]merchantPlanItem, 0)
	for rows.Next() {
		var (
			item      merchantPlanItem
			startedAt time.Time
			expiredAt sql.NullTime
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.MerchantID, &item.MerchantName, &item.PlanID, &item.PlanCode, &item.PlanName, &item.PlanLevel, &item.MaxShopCount,
			&item.Status, &startedAt, &expiredAt, &item.AutoRenew, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
		item.ExpiredAt = nullTimeToString(expiredAt)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) findMerchantPlanByID(id string) (*merchantPlanItem, error) {
	items, err := a.listMerchantPlans("", "")
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, sql.ErrNoRows
}

// parsePlanTimeText 解析套餐时间文本，兼容纯日期（YYYY-MM-DD）与完整时间（YYYY-MM-DD HH:mm:ss）两种格式。
func parsePlanTimeText(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	layouts := []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05.999Z07:00", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"}
	var lastErr error
	for _, layout := range layouts {
		// 套餐起始/到期时间按北京时间解释（管理端按北京时间设置，DB 字面量=北京时间）
		parsed, err := time.ParseInLocation(layout, text, cstZone)
		if err == nil {
			return parsed, nil
		}
		lastErr = err
	}
	return time.Time{}, lastErr
}

// syncMerchantUserExpiryToPlan 套餐→用户到期时间同步（2026-09-16 双数据统一）：
// 商户套餐变更时，把该商户（active 套餐）的到期时间写入 merchant_users.expires_at，
// 保证「套餐到期时间」与「用户到期时间」为同一数据。expiredAtText 为空 = 永久（写 NULL）。
func (a *app) syncMerchantUserExpiryToPlan(merchantID, expiredAtText string) error {
	var expiry interface{}
	if strings.TrimSpace(expiredAtText) != "" {
		t, err := parsePlanTimeText(expiredAtText)
		if err != nil {
			return err
		}
		expiry = cstTimeString(t)
	}
	_, err := a.db.Exec(`UPDATE merchant_users SET expires_at = ?, updated_at = ? WHERE merchant_id = ?`,
		expiry, time.Now().UTC(), merchantID)
	return err
}

// syncActivePlanExpiry 用户→套餐到期时间同步（2026-09-16 双数据统一）：
// 管理弹窗概览修改用户到期时间时，联动更新该商户 active 套餐的 expired_at。
// expiresAtCST 为北京字面量字符串；空文本清除套餐到期（永久）。
func (a *app) syncActivePlanExpiry(merchantID, expiresAtCST string) error {
	var expiry interface{}
	if strings.TrimSpace(expiresAtCST) != "" {
		t, err := parsePlanTimeText(expiresAtCST)
		if err != nil {
			return err
		}
		expiry = cstTimeString(t)
	}
	_, err := a.db.Exec(`UPDATE merchant_plans SET expired_at = ?, updated_at = ? WHERE merchant_id = ? AND status = 'active'`,
		expiry, time.Now().UTC(), merchantID)
	return err
}

func (a *app) createMerchantPlan(item merchantPlanItem) (*merchantPlanItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "merchant-plan-" + id
	status := normalizePlanStatus(item.Status)
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if status == "active" {
		if _, err := tx.Exec(`UPDATE merchant_plans SET status = 'expired', updated_at = ?, expired_at = COALESCE(expired_at, ?)
			WHERE merchant_id = ? AND status = 'active'`, now, now, item.MerchantID); err != nil {
			return nil, err
		}
	}
	var expiredAt interface{}
	if strings.TrimSpace(item.ExpiredAt) == "" {
		expiredAt = nil
	} else {
		parsed, parseErr := parsePlanTimeText(item.ExpiredAt)
		if parseErr != nil {
			return nil, parseErr
		}
		// 写入 DATETIME 用北京时间字面量字符串，避免驱动 loc=UTC 序列化造成 8 小时偏移
		expiredAt = cstTimeString(parsed)
	}
	startedAt, err := parsePlanTimeText(item.StartedAt)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO merchant_plans (id, merchant_id, plan_id, status, started_at, expired_at, auto_renew, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.MerchantID, item.PlanID, status, cstTimeString(startedAt), expiredAt, boolToInt(item.AutoRenew), now, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.findMerchantPlanByID(item.ID)
}

func (a *app) getCurrentMerchantPlan(merchantID string) (*merchantPlanItem, error) {
	rows, err := a.listMerchantPlans(merchantID, "active")
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, item := range rows {
		if strings.TrimSpace(item.ExpiredAt) == "" {
			return &item, nil
		}
		// DB 字面量=北京时间，按 CST 解释后与当前时刻比较
		expiredAt, parseErr := parseCSTTime(item.ExpiredAt)
		if parseErr == nil && expiredAt.After(now) {
			return &item, nil
		}
	}
	return nil, nil
}

// ensureMerchantPlanActive 用户套餐生效性校验（2026-09-16 套餐有效期闭环）：
// 用户主动发起的 AI 生成类请求必须持有 status='active' 且未过期的套餐；
// 无套餐返回 40310，已到期返回 40311（含到期时间）。expired_at 为空表示永久有效。
// 查库出错时放行并记录日志——基础设施故障不应放大为全站 AI 不可用。
func (a *app) ensureMerchantPlanActive(user *merchantUser) *aiExecutionError {
	merchantID := ""
	if user != nil {
		merchantID = user.MerchantID
	}
	if strings.TrimSpace(merchantID) == "" {
		return &aiExecutionError{Status: http.StatusForbidden, Code: 40310, Message: "当前账号暂无生效套餐，请联系管理员开通后再使用 AI 功能"}
	}
	var expiredAt sql.NullString
	err := a.db.QueryRow(`SELECT mp.expired_at FROM merchant_plans mp
		WHERE mp.merchant_id = ? AND mp.status = 'active'
		ORDER BY mp.created_at DESC LIMIT 1`, merchantID).Scan(&expiredAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &aiExecutionError{Status: http.StatusForbidden, Code: 40310, Message: "当前账号暂无生效套餐，请联系管理员开通后再使用 AI 功能"}
		}
		log.Printf("[plan-guard] query failed: merchant=%s err=%v", merchantID, err)
		return nil
	}
	if !expiredAt.Valid || strings.TrimSpace(expiredAt.String) == "" {
		return nil
	}
	// DB 字面量=北京时间，按 CST 解释后与当前时刻比较；解析失败时放行并记录
	parsed, parseErr := parseCSTTime(expiredAt.String)
	if parseErr != nil {
		return nil
	}
	if parsed.After(time.Now()) {
		return nil
	}
	return &aiExecutionError{Status: http.StatusForbidden, Code: 40311, Message: fmt.Sprintf("您的套餐已于 %s 到期，请联系管理员续费后继续使用", parsed.Format("2006-01-02 15:04"))}
}

func (a *app) createAIBillingLedger(request aiRequestDetail, usage aiProviderUsage, model aiModelConfigItem) error {
	id, err := randomToken(12)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO ai_billing_ledger (id, merchant_id, shop_id, user_id, request_id, workflow_run_id, biz_module,
		model_name, total_tokens, estimated_cost, settlement_cost, billing_status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"ai-ledger-"+id, request.MerchantID, request.ShopID, request.UserID, request.RequestID, request.WorkflowRunID, request.BizModule,
		model.ModelName, usage.TotalTokens, formatFloatPrice(usage.EstimatedCost), formatFloatPrice(usage.EstimatedCost), "settled", time.Now().UTC())
	return err
}

func (a *app) getRuntimeQuotaUsage(scopeType, scopeID, bizModule string) (int, int, float64, error) {
	var (
		dailyRequestCount int
		dailyTokenCount   int
		monthlyCostText   string
	)
	today := beijingNow().Format("2006-01-02")
	monthStart := beijingNow().Format("2006-01")
	switch scopeType {
	case "user":
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0)
			FROM ai_usage_daily_stats WHERE stat_date = ? AND user_id = ? AND (biz_module = ? OR ? = '')`,
			today, scopeID, bizModule, bizModule).Scan(&dailyRequestCount, &dailyTokenCount); err != nil {
			return 0, 0, 0, err
		}
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(s.total_cost), 0)
			FROM ai_usage_daily_stats s WHERE DATE_FORMAT(s.stat_date, '%Y-%m') = ? AND s.user_id = ? AND (s.biz_module = ? OR ? = '')`,
			monthStart, scopeID, bizModule, bizModule).Scan(&monthlyCostText); err != nil {
			return 0, 0, 0, err
		}
	case "merchant":
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0)
			FROM ai_usage_daily_stats WHERE stat_date = ? AND merchant_id = ? AND (biz_module = ? OR ? = '')`,
			today, scopeID, bizModule, bizModule).Scan(&dailyRequestCount, &dailyTokenCount); err != nil {
			return 0, 0, 0, err
		}
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(s.total_cost), 0)
			FROM ai_usage_daily_stats s WHERE DATE_FORMAT(s.stat_date, '%Y-%m') = ? AND s.merchant_id = ? AND (s.biz_module = ? OR ? = '')`,
			monthStart, scopeID, bizModule, bizModule).Scan(&monthlyCostText); err != nil {
			return 0, 0, 0, err
		}
	default:
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0)
			FROM ai_usage_daily_stats WHERE stat_date = ? AND (biz_module = ? OR ? = '')`,
			today, bizModule, bizModule).Scan(&dailyRequestCount, &dailyTokenCount); err != nil {
			return 0, 0, 0, err
		}
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(s.total_cost), 0)
			FROM ai_usage_daily_stats s WHERE DATE_FORMAT(s.stat_date, '%Y-%m') = ? AND (s.biz_module = ? OR ? = '')`,
			monthStart, bizModule, bizModule).Scan(&monthlyCostText); err != nil {
			return 0, 0, 0, err
		}
	}
	return dailyRequestCount, dailyTokenCount, parseFloatLoose(monthlyCostText), nil
}

func (a *app) ensureAIQuotaAccountInitialized(scopeType, scopeID, quotaType, periodType, periodStart, periodEnd string, totalAmount, usedAmount float64) error {
	if totalAmount <= 0 {
		return nil
	}
	periodStart = normalizeQuotaPeriodDate(periodStart)
	periodEnd = normalizeQuotaPeriodDate(periodEnd)
	var existingID string
	err := a.db.QueryRow(`SELECT id FROM ai_quota_accounts
		WHERE scope_type = ? AND scope_id = ? AND quota_type = ? AND period_type = ? AND period_start = ? AND period_end = ?
		LIMIT 1`, scopeType, scopeID, quotaType, periodType, periodStart, periodEnd).Scan(&existingID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	id, err := randomToken(12)
	if err != nil {
		return err
	}
	remaining := totalAmount - usedAmount
	if remaining < 0 {
		remaining = 0
	}
	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO ai_quota_accounts (id, scope_type, scope_id, quota_type, total_amount, used_amount, remaining_amount,
		period_type, period_start, period_end, updated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"quota-account-"+id, scopeType, scopeID, quotaType, formatFloatPrice(totalAmount), formatFloatPrice(usedAmount), formatFloatPrice(remaining),
		periodType, periodStart, periodEnd, now, now)
	return err
}

func (a *app) applyRuntimeQuotaUsage(user *merchantUser, request aiRequestDetail, usage aiProviderUsage) error {
	rows, err := a.db.Query(`SELECT id, scope_type, scope_id, biz_module, daily_request_limit, daily_token_limit, monthly_cost_limit
		FROM ai_quota_rules
		WHERE is_active = 1 AND (biz_module = '' OR biz_module = ?) AND
		((scope_type = 'global' AND scope_id = '*') OR
		 (scope_type = 'merchant' AND scope_id = ?) OR
		 (scope_type = 'user' AND scope_id = ?) OR
		 (scope_type = 'shop' AND scope_id = ?))
		ORDER BY FIELD(scope_type, 'user', 'shop', 'merchant', 'global')`, request.BizModule, user.MerchantID, user.ID, strings.TrimSpace(request.ShopID))
	if err != nil {
		return err
	}
	defer rows.Close()

	now := time.Now().UTC()
	dailyStart, dailyEnd := defaultQuotaPeriodRange("daily", now)
	monthlyStart, monthlyEnd := defaultQuotaPeriodRange("monthly", now)
	for rows.Next() {
		var (
			item             aiQuotaRuleItem
			monthlyCostLimit sql.NullString
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BizModule, &item.DailyRequestLimit, &item.DailyTokenLimit, &monthlyCostLimit); err != nil {
			return err
		}
		dailyRequestCount, dailyTokenCount, monthlyCostCurrent, err := a.getRuntimeQuotaUsage(item.ScopeType, item.ScopeID, request.BizModule)
		if err != nil {
			return err
		}
		if item.DailyRequestLimit > 0 {
			if err := a.ensureAIQuotaAccountInitialized(item.ScopeType, item.ScopeID, "daily_request", "daily", dailyStart, dailyEnd, float64(item.DailyRequestLimit), float64(dailyRequestCount)); err != nil {
				return err
			}
			if _, _, err := a.adjustAIQuotaAccount(item.ScopeType, item.ScopeID, "daily_request", "deduct", "1", "daily", dailyStart, dailyEnd, request.RequestID, request.WorkflowRunID); err != nil {
				return err
			}
		}
		if item.DailyTokenLimit > 0 {
			if err := a.ensureAIQuotaAccountInitialized(item.ScopeType, item.ScopeID, "daily_token", "daily", dailyStart, dailyEnd, float64(item.DailyTokenLimit), float64(dailyTokenCount)); err != nil {
				return err
			}
			if _, _, err := a.adjustAIQuotaAccount(item.ScopeType, item.ScopeID, "daily_token", "deduct", formatFloatPrice(float64(usage.TotalTokens)), "daily", dailyStart, dailyEnd, request.RequestID, request.WorkflowRunID); err != nil {
				return err
			}
		}
		limit := parseFloatLoose(parseDecimalText(monthlyCostLimit))
		if limit > 0 {
			if err := a.ensureAIQuotaAccountInitialized(item.ScopeType, item.ScopeID, "monthly_cost", "monthly", monthlyStart, monthlyEnd, limit, monthlyCostCurrent); err != nil {
				return err
			}
			// 成本四舍五入为 0（极短请求/零价模型）时无可扣减金额，跳过扣减避免
			// adjustAIQuotaAccount 的 amount>0 校验报错（平台中转与下放链路共用）。
			costText := formatFloatPrice(usage.EstimatedCost)
			if parseFloatLoose(costText) > 0 {
				if _, _, err := a.adjustAIQuotaAccount(item.ScopeType, item.ScopeID, "monthly_cost", "deduct", costText, "monthly", monthlyStart, monthlyEnd, request.RequestID, request.WorkflowRunID); err != nil {
					return err
				}
			}
		}
	}
	return rows.Err()
}

func (a *app) getCurrentBudgetSpent(scopeType, scopeID string) (float64, error) {
	var spentText string
	switch scopeType {
	case "merchant":
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(settlement_cost), 0) FROM ai_billing_ledger
			WHERE merchant_id = ? AND DATE_FORMAT(created_at, '%Y-%m') = DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m')`, scopeID).Scan(&spentText); err != nil {
			return 0, err
		}
	case "user":
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(settlement_cost), 0) FROM ai_billing_ledger
			WHERE user_id = ? AND DATE_FORMAT(created_at, '%Y-%m') = DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m')`, scopeID).Scan(&spentText); err != nil {
			return 0, err
		}
	case "shop":
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(settlement_cost), 0) FROM ai_billing_ledger
			WHERE shop_id = ? AND DATE_FORMAT(created_at, '%Y-%m') = DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m')`, scopeID).Scan(&spentText); err != nil {
			return 0, err
		}
	default:
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(settlement_cost), 0) FROM ai_billing_ledger
			WHERE DATE_FORMAT(created_at, '%Y-%m') = DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m')`).Scan(&spentText); err != nil {
			return 0, err
		}
	}
	return parseFloatLoose(spentText), nil
}

func (a *app) ensureAIBudgetAlert(rule aiBudgetRuleItem) error {
	currentSpent, err := a.getCurrentBudgetSpent(rule.ScopeType, rule.ScopeID)
	if err != nil {
		return err
	}
	_, alertLevel := budgetAlertLevel(currentSpent, parseFloatLoose(rule.BudgetAmount), rule.WarnThresholds)
	if alertLevel == "none" {
		return nil
	}
	currentMonth := time.Now().UTC().Format("2006-01")
	var existingID string
	err = a.db.QueryRow(`SELECT id FROM ai_budget_alerts
		WHERE budget_rule_id = ? AND alert_level = ? AND DATE_FORMAT(created_at, '%Y-%m') = ?
		LIMIT 1`, rule.ID, alertLevel, currentMonth).Scan(&existingID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	id, err := randomToken(12)
	if err != nil {
		return err
	}
	message := "预算使用已达到提醒阈值"
	switch alertLevel {
	case "warning":
		message = "预算使用已达到预警阈值"
	case "critical":
		message = "预算使用已达到或超过上限"
	}
	_, err = a.db.Exec(`INSERT INTO ai_budget_alerts (id, scope_type, scope_id, budget_rule_id, alert_level, message, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"budget-alert-"+id, rule.ScopeType, rule.ScopeID, rule.ID, alertLevel, message, "open", time.Now().UTC())
	return err
}

func (a *app) createRuntimeBudgetAlertsForRequest(request aiRequestDetail) error {
	rows, err := a.db.Query(`SELECT id, scope_type, scope_id, budget_type, budget_amount, warn_threshold_json, is_active, created_at, updated_at
		FROM ai_budget_rules
		WHERE is_active = 1 AND (
			(scope_type = 'global' AND scope_id = '*') OR
			(scope_type = 'merchant' AND scope_id = ?) OR
			(scope_type = 'user' AND scope_id = ?) OR
			(scope_type = 'shop' AND scope_id = ?)
		)`, request.MerchantID, request.UserID, request.ShopID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			item             aiBudgetRuleItem
			budgetAmount     sql.NullString
			warnThresholdRaw string
			createdAt        time.Time
			updatedAt        time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BudgetType, &budgetAmount, &warnThresholdRaw, &item.IsActive, &createdAt, &updatedAt); err != nil {
			return err
		}
		item.BudgetAmount = parseDecimalText(budgetAmount)
		item.WarnThresholds = parseWarnThresholds(warnThresholdRaw)
		if err := a.ensureAIBudgetAlert(item); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (a *app) listRecentBillingLedgerRows(merchantID, shopID string, limit int) ([]aiBillingLedgerItem, error) {
	query := `SELECT id, merchant_id, shop_id, user_id, request_id, workflow_run_id, biz_module, model_name,
		total_tokens, estimated_cost, settlement_cost, billing_status, created_at
		FROM ai_billing_ledger`
	args := make([]interface{}, 0, 2)
	filters := make([]string, 0, 2)
	if strings.TrimSpace(merchantID) != "" {
		filters = append(filters, "merchant_id = ?")
		args = append(args, strings.TrimSpace(merchantID))
	}
	if strings.TrimSpace(shopID) != "" {
		filters = append(filters, "shop_id = ?")
		args = append(args, strings.TrimSpace(shopID))
	}
	if len(filters) > 0 {
		query += " WHERE " + strings.Join(filters, " AND ")
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiBillingLedgerItem, 0)
	for rows.Next() {
		var (
			item           aiBillingLedgerItem
			estimatedCost  sql.NullString
			settlementCost sql.NullString
			createdAt      time.Time
		)
		if err := rows.Scan(&item.ID, &item.MerchantID, &item.ShopID, &item.UserID, &item.RequestID, &item.WorkflowRunID, &item.BizModule, &item.ModelName,
			&item.TotalTokens, &estimatedCost, &settlementCost, &item.BillingStatus, &createdAt); err != nil {
			return nil, err
		}
		item.EstimatedCost = parseDecimalText(estimatedCost)
		item.SettlementCost = parseDecimalText(settlementCost)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listBillingDimensionStats(groupField, merchantID, shopID string, limit int) ([]aiBillingDimensionItem, error) {
	query := `SELECT ` + groupField + ` AS dimension, COUNT(*), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(settlement_cost), 0)
		FROM ai_billing_ledger`
	args := make([]interface{}, 0, 2)
	filters := make([]string, 0, 2)
	if strings.TrimSpace(merchantID) != "" {
		filters = append(filters, "merchant_id = ?")
		args = append(args, strings.TrimSpace(merchantID))
	}
	if strings.TrimSpace(shopID) != "" {
		filters = append(filters, "shop_id = ?")
		args = append(args, strings.TrimSpace(shopID))
	}
	if len(filters) > 0 {
		query += " WHERE " + strings.Join(filters, " AND ")
	}
	query += " GROUP BY " + groupField + " ORDER BY COALESCE(SUM(settlement_cost), 0) DESC LIMIT ?"
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiBillingDimensionItem, 0)
	for rows.Next() {
		var (
			item      aiBillingDimensionItem
			totalCost sql.NullString
		)
		if err := rows.Scan(&item.Dimension, &item.RequestCount, &item.TotalTokens, &totalCost); err != nil {
			return nil, err
		}
		item.TotalCost = parseDecimalText(totalCost)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAdminAIBillingStatistics(shopID string) (map[string]interface{}, error) {
	merchantCount := 0
	requestCount := 0
	totalTokens := 0
	var totalCost sql.NullString
	var settlementCost sql.NullString
	query := `SELECT COUNT(DISTINCT merchant_id), COUNT(*), COALESCE(SUM(total_tokens), 0),
		COALESCE(SUM(estimated_cost), 0), COALESCE(SUM(settlement_cost), 0)
		FROM ai_billing_ledger`
	args := make([]interface{}, 0, 1)
	if strings.TrimSpace(shopID) != "" {
		query += ` WHERE shop_id = ?`
		args = append(args, strings.TrimSpace(shopID))
	}
	if err := a.db.QueryRow(query, args...).
		Scan(&merchantCount, &requestCount, &totalTokens, &totalCost, &settlementCost); err != nil {
		return nil, err
	}
	summary := map[string]interface{}{
		"shopId":         strings.TrimSpace(shopID),
		"merchantCount":  merchantCount,
		"requestCount":   requestCount,
		"totalTokens":    totalTokens,
		"totalCost":      parseDecimalText(totalCost),
		"settlementCost": parseDecimalText(settlementCost),
	}

	byMerchant, err := a.listBillingDimensionStats("merchant_id", "", shopID, 20)
	if err != nil {
		return nil, err
	}
	byModel, err := a.listBillingDimensionStats("model_name", "", shopID, 20)
	if err != nil {
		return nil, err
	}
	byModule, err := a.listBillingDimensionStats("biz_module", "", shopID, 20)
	if err != nil {
		return nil, err
	}
	recentRows, err := a.listRecentBillingLedgerRows("", shopID, 50)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"summary":    summary,
		"byMerchant": byMerchant,
		"byModel":    byModel,
		"byModule":   byModule,
		"recentRows": recentRows,
	}, nil
}

func (a *app) listMerchantAIBillingSummary(user *merchantUser, shopID string) (map[string]interface{}, error) {
	requestCount := 0
	totalTokens := 0
	var totalCost sql.NullString
	var settlementCost sql.NullString
	query := `SELECT COUNT(*), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(estimated_cost), 0), COALESCE(SUM(settlement_cost), 0)
		FROM ai_billing_ledger WHERE merchant_id = ?`
	args := []interface{}{user.MerchantID}
	if strings.TrimSpace(shopID) != "" {
		query += " AND shop_id = ?"
		args = append(args, strings.TrimSpace(shopID))
	}
	if err := a.db.QueryRow(query, args...).
		Scan(&requestCount, &totalTokens, &totalCost, &settlementCost); err != nil {
		return nil, err
	}
	summary := map[string]interface{}{
		"merchantId":     user.MerchantID,
		"merchantName":   user.MerchantName,
		"shopId":         strings.TrimSpace(shopID),
		"requestCount":   requestCount,
		"totalTokens":    totalTokens,
		"totalCost":      parseDecimalText(totalCost),
		"settlementCost": parseDecimalText(settlementCost),
	}

	byModel, err := a.listBillingDimensionStats("model_name", user.MerchantID, shopID, 20)
	if err != nil {
		return nil, err
	}
	byModule, err := a.listBillingDimensionStats("biz_module", user.MerchantID, shopID, 20)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"summary":  summary,
		"byModel":  byModel,
		"byModule": byModule,
	}, nil
}

func (a *app) listMerchantAIBillingDetails(user *merchantUser, shopID, bizModule, modelName string) ([]aiBillingLedgerItem, error) {
	query := `SELECT id, merchant_id, shop_id, user_id, request_id, workflow_run_id, biz_module, model_name,
		total_tokens, estimated_cost, settlement_cost, billing_status, created_at
		FROM ai_billing_ledger WHERE merchant_id = ?`
	args := []interface{}{user.MerchantID}
	if strings.TrimSpace(shopID) != "" {
		query += " AND shop_id = ?"
		args = append(args, strings.TrimSpace(shopID))
	}
	if strings.TrimSpace(bizModule) != "" {
		query += " AND biz_module = ?"
		args = append(args, strings.TrimSpace(bizModule))
	}
	if strings.TrimSpace(modelName) != "" {
		query += " AND model_name = ?"
		args = append(args, strings.TrimSpace(modelName))
	}
	query += " ORDER BY created_at DESC LIMIT 100"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiBillingLedgerItem, 0)
	for rows.Next() {
		var (
			item           aiBillingLedgerItem
			estimatedCost  sql.NullString
			settlementCost sql.NullString
			createdAt      time.Time
		)
		if err := rows.Scan(&item.ID, &item.MerchantID, &item.ShopID, &item.UserID, &item.RequestID, &item.WorkflowRunID, &item.BizModule, &item.ModelName,
			&item.TotalTokens, &estimatedCost, &settlementCost, &item.BillingStatus, &createdAt); err != nil {
			return nil, err
		}
		item.EstimatedCost = parseDecimalText(estimatedCost)
		item.SettlementCost = parseDecimalText(settlementCost)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIQuotaAccounts(scopeType, scopeID string) ([]aiQuotaAccountItem, error) {
	rows, err := a.db.Query(`SELECT id, scope_type, scope_id, quota_type, total_amount, used_amount, remaining_amount,
		period_type, period_start, period_end, updated_at, created_at
		FROM ai_quota_accounts
		WHERE scope_type = ? AND scope_id = ?
		ORDER BY updated_at DESC, quota_type ASC`, scopeType, scopeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiQuotaAccountItem, 0)
	for rows.Next() {
		var (
			item            aiQuotaAccountItem
			totalAmount     sql.NullString
			usedAmount      sql.NullString
			remainingAmount sql.NullString
			updatedAt       time.Time
			createdAt       time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.QuotaType, &totalAmount, &usedAmount, &remainingAmount,
			&item.PeriodType, &item.PeriodStart, &item.PeriodEnd, &updatedAt, &createdAt); err != nil {
			return nil, err
		}
		item.TotalAmount = parseDecimalText(totalAmount)
		item.UsedAmount = parseDecimalText(usedAmount)
		item.RemainingAmount = parseDecimalText(remainingAmount)
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listEffectiveAIQuotaRules(user *merchantUser, shopID string) ([]aiQuotaRuleItem, error) {
	query := `SELECT id, scope_type, scope_id, biz_module, daily_request_limit, daily_token_limit, monthly_cost_limit,
		is_active, created_at
		FROM ai_quota_rules
		WHERE is_active = 1 AND (
			(scope_type = 'global' AND scope_id = '*') OR
			(scope_type = 'merchant' AND scope_id = ?) OR
			(scope_type = 'user' AND scope_id = ?)`
	args := []interface{}{user.MerchantID, user.ID}
	if strings.TrimSpace(shopID) != "" {
		query += ` OR (scope_type = 'shop' AND scope_id = ?)`
		args = append(args, strings.TrimSpace(shopID))
	}
	query += `)
		ORDER BY FIELD(scope_type, 'user', 'shop', 'merchant', 'global'), created_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiQuotaRuleItem, 0)
	for rows.Next() {
		var (
			item      aiQuotaRuleItem
			costText  sql.NullString
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BizModule, &item.DailyRequestLimit, &item.DailyTokenLimit, &costText, &item.IsActive, &createdAt); err != nil {
			return nil, err
		}
		item.MonthlyCostLimit = parseDecimalText(costText)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) adjustAIQuotaAccount(scopeType, scopeID, quotaType, transactionType, amountText, periodType, periodStart, periodEnd, requestID, workflowRunID string) (*aiQuotaAccountItem, *aiQuotaTransactionItem, error) {
	periodType = normalizeQuotaPeriodType(periodType)
	if periodType == "" {
		return nil, nil, errors.New("invalid periodType")
	}
	periodStart = normalizeQuotaPeriodDate(periodStart)
	periodEnd = normalizeQuotaPeriodDate(periodEnd)
	transactionType = normalizeQuotaTransactionType(transactionType)
	if transactionType == "" {
		return nil, nil, errors.New("invalid transactionType")
	}
	amount := parseFloatLoose(amountText)
	if amount <= 0 {
		return nil, nil, errors.New("amount must be greater than 0")
	}
	now := time.Now().UTC()
	if strings.TrimSpace(periodStart) == "" || strings.TrimSpace(periodEnd) == "" {
		periodStart, periodEnd = defaultQuotaPeriodRange(periodType, now)
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var (
		account           aiQuotaAccountItem
		totalAmount       sql.NullString
		usedAmount        sql.NullString
		remainingAmount   sql.NullString
		storedPeriodType  string
		storedPeriodStart string
		storedPeriodEnd   string
		updatedAt         time.Time
		createdAt         time.Time
	)
	err = tx.QueryRow(`SELECT id, scope_type, scope_id, quota_type, total_amount, used_amount, remaining_amount, period_type,
		period_start, period_end, updated_at, created_at
		FROM ai_quota_accounts
		WHERE scope_type = ? AND scope_id = ? AND quota_type = ? AND period_type = ? AND period_start = ? AND period_end = ?
		LIMIT 1`,
		scopeType, scopeID, quotaType, periodType, periodStart, periodEnd).
		Scan(&account.ID, &account.ScopeType, &account.ScopeID, &account.QuotaType, &totalAmount, &usedAmount, &remainingAmount,
			&storedPeriodType, &storedPeriodStart, &storedPeriodEnd, &updatedAt, &createdAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}

	currentTotal := parseFloatLoose(parseDecimalText(totalAmount))
	currentUsed := parseFloatLoose(parseDecimalText(usedAmount))
	currentRemaining := parseFloatLoose(parseDecimalText(remainingAmount))
	if errors.Is(err, sql.ErrNoRows) {
		accountID, tokenErr := randomToken(12)
		if tokenErr != nil {
			return nil, nil, tokenErr
		}
		account.ID = "quota-account-" + accountID
		account.ScopeType = scopeType
		account.ScopeID = scopeID
		account.QuotaType = quotaType
		account.PeriodType = periodType
		account.PeriodStart = periodStart
		account.PeriodEnd = periodEnd
	}

	beforeAmount := currentRemaining
	switch transactionType {
	case "grant":
		currentTotal += amount
		currentRemaining += amount
	case "deduct":
		if currentRemaining < amount {
			return nil, nil, errors.New("remaining quota is insufficient")
		}
		currentUsed += amount
		currentRemaining -= amount
	case "rollback":
		if currentUsed < amount {
			return nil, nil, errors.New("used quota is insufficient for rollback")
		}
		currentUsed -= amount
		currentRemaining += amount
	case "reset":
		currentTotal = amount
		currentUsed = 0
		currentRemaining = amount
	}

	if _, err := tx.Exec(`INSERT INTO ai_quota_accounts (id, scope_type, scope_id, quota_type, total_amount, used_amount, remaining_amount,
		period_type, period_start, period_end, updated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE total_amount = VALUES(total_amount), used_amount = VALUES(used_amount),
			remaining_amount = VALUES(remaining_amount), updated_at = VALUES(updated_at)`,
		account.ID, scopeType, scopeID, quotaType, formatFloatPrice(currentTotal), formatFloatPrice(currentUsed), formatFloatPrice(currentRemaining),
		periodType, periodStart, periodEnd, now, now); err != nil {
		return nil, nil, err
	}

	transactionID, err := randomToken(12)
	if err != nil {
		return nil, nil, err
	}
	transaction := aiQuotaTransactionItem{
		ID:              "quota-tx-" + transactionID,
		ScopeType:       scopeType,
		ScopeID:         scopeID,
		RequestID:       requestID,
		WorkflowRunID:   workflowRunID,
		TransactionType: transactionType,
		QuotaType:       quotaType,
		Amount:          formatFloatPrice(amount),
		BeforeAmount:    formatFloatPrice(beforeAmount),
		AfterAmount:     formatFloatPrice(currentRemaining),
		CreatedAt:       now.Format("2006-01-02 15:04:05"),
	}
	if _, err := tx.Exec(`INSERT INTO ai_quota_transactions (id, scope_type, scope_id, request_id, workflow_run_id, transaction_type, quota_type,
		amount, before_amount, after_amount, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		transaction.ID, transaction.ScopeType, transaction.ScopeID, transaction.RequestID, transaction.WorkflowRunID, transaction.TransactionType,
		transaction.QuotaType, transaction.Amount, transaction.BeforeAmount, transaction.AfterAmount, now); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	accounts, err := a.listAIQuotaAccounts(scopeType, scopeID)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range accounts {
		if item.QuotaType == quotaType && item.PeriodType == periodType && item.PeriodStart == periodStart && item.PeriodEnd == periodEnd {
			return &item, &transaction, nil
		}
	}
	return nil, &transaction, nil
}

func (a *app) listAIBudgetRules(scopeType, scopeID string) ([]aiBudgetRuleItem, error) {
	query := `SELECT id, scope_type, scope_id, budget_type, budget_amount, warn_threshold_json, is_active, created_at, updated_at
		FROM ai_budget_rules WHERE 1 = 1`
	args := make([]interface{}, 0, 2)
	if strings.TrimSpace(scopeType) != "" {
		query += " AND scope_type = ?"
		args = append(args, strings.TrimSpace(scopeType))
	}
	if strings.TrimSpace(scopeID) != "" {
		query += " AND scope_id = ?"
		args = append(args, strings.TrimSpace(scopeID))
	}
	query += " ORDER BY is_active DESC, updated_at DESC"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiBudgetRuleItem, 0)
	for rows.Next() {
		var (
			item             aiBudgetRuleItem
			budgetAmount     sql.NullString
			warnThresholdRaw string
			createdAt        time.Time
			updatedAt        time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BudgetType, &budgetAmount, &warnThresholdRaw, &item.IsActive, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.BudgetAmount = parseDecimalText(budgetAmount)
		item.WarnThresholds = parseWarnThresholds(warnThresholdRaw)
		item.CurrentSpent = "0"
		currentSpent, err := a.getCurrentBudgetSpent(item.ScopeType, item.ScopeID)
		if err != nil {
			return nil, err
		}
		item.CurrentSpent = formatFloatPrice(currentSpent)
		item.UsagePercent, item.AlertLevel = budgetAlertLevel(currentSpent, parseFloatLoose(item.BudgetAmount), item.WarnThresholds)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIBudgetAlerts(scopeType, scopeID, status string) ([]aiBudgetAlertItem, error) {
	query := `SELECT id, scope_type, scope_id, budget_rule_id, alert_level, message, status, created_at
		FROM ai_budget_alerts WHERE 1 = 1`
	args := make([]interface{}, 0, 3)
	if strings.TrimSpace(scopeType) != "" {
		query += " AND scope_type = ?"
		args = append(args, strings.TrimSpace(scopeType))
	}
	if strings.TrimSpace(scopeID) != "" {
		query += " AND scope_id = ?"
		args = append(args, strings.TrimSpace(scopeID))
	}
	if strings.TrimSpace(status) != "" {
		query += " AND status = ?"
		args = append(args, strings.TrimSpace(status))
	}
	query += " ORDER BY created_at DESC LIMIT 100"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiBudgetAlertItem, 0)
	for rows.Next() {
		var (
			item      aiBudgetAlertItem
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BudgetRuleID, &item.AlertLevel, &item.Message, &item.Status, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) findAIBudgetRuleByID(id string) (*aiBudgetRuleItem, error) {
	rows, err := a.listAIBudgetRules("", "")
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (a *app) createAIBudgetRule(item aiBudgetRuleItem) (*aiBudgetRuleItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "budget-" + id
	_, err = a.db.Exec(`INSERT INTO ai_budget_rules (id, scope_type, scope_id, budget_type, budget_amount, warn_threshold_json, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ScopeType, item.ScopeID, item.BudgetType, item.BudgetAmount, encodeWarnThresholds(item.WarnThresholds), boolToInt(item.IsActive), now, now)
	if err != nil {
		return nil, err
	}
	return a.findAIBudgetRuleByID(item.ID)
}

func (a *app) updateAIBudgetRule(id string, item aiBudgetRuleItem) (*aiBudgetRuleItem, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE ai_budget_rules
		SET scope_type = ?, scope_id = ?, budget_type = ?, budget_amount = ?, warn_threshold_json = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.ScopeType, item.ScopeID, item.BudgetType, item.BudgetAmount, encodeWarnThresholds(item.WarnThresholds), boolToInt(item.IsActive), now, id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findAIBudgetRuleByID(id)
}

func (a *app) handleAdminPlans(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listPlanDefinitions()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load plans", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload planDefinitionItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.PlanCode = strings.TrimSpace(payload.PlanCode)
		payload.PlanName = strings.TrimSpace(payload.PlanName)
		payload.PlanLevel = strings.TrimSpace(payload.PlanLevel)
		payload.MonthlyCostLimit = fallbackText(strings.TrimSpace(payload.MonthlyCostLimit), "0")
		if payload.PlanCode == "" || payload.PlanName == "" || payload.PlanLevel == "" {
			writeError(w, http.StatusBadRequest, "planCode, planName and planLevel are required", 40002)
			return
		}
		item, err := a.createPlanDefinition(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create plan", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "billing.plan.create", "plan_definition", item.ID, "创建套餐定义", auditDetailMap("planCode", item.PlanCode, "planLevel", item.PlanLevel))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminPlanRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/plans/")
	id = strings.TrimSpace(strings.Trim(id, "/"))
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "plan route not found", 40404)
		return
	}
	var payload planDefinitionItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.PlanCode = strings.TrimSpace(payload.PlanCode)
	payload.PlanName = strings.TrimSpace(payload.PlanName)
	payload.PlanLevel = strings.TrimSpace(payload.PlanLevel)
	payload.MonthlyCostLimit = fallbackText(strings.TrimSpace(payload.MonthlyCostLimit), "0")
	if payload.PlanCode == "" || payload.PlanName == "" || payload.PlanLevel == "" {
		writeError(w, http.StatusBadRequest, "planCode, planName and planLevel are required", 40002)
		return
	}
	item, err := a.updatePlanDefinition(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "plan not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update plan", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "billing.plan.update", "plan_definition", item.ID, "更新套餐定义", auditDetailMap("planCode", item.PlanCode, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func (a *app) handleAdminMerchantPlans(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listMerchantPlans(strings.TrimSpace(r.URL.Query().Get("merchantId")), strings.TrimSpace(r.URL.Query().Get("status")))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant plans", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload merchantPlanItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.MerchantID = strings.TrimSpace(payload.MerchantID)
		payload.PlanID = strings.TrimSpace(payload.PlanID)
		payload.Status = normalizePlanStatus(payload.Status)
		if payload.MerchantID == "" || payload.PlanID == "" {
			writeError(w, http.StatusBadRequest, "merchantId and planId are required", 40002)
			return
		}
		if payload.StartedAt == "" {
			payload.StartedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
		}
		// 用户套餐统一（2026-09-20）：套餐定义唯一来源为 page_permission_plans（用户套餐）。
		// planId 为用户套餐 id（ppp_*）时校验存在且启用，分配后按其页面清单全量覆盖用户页面权限；
		// 历史 plan_definitions id 仍按档位名兜底联动，避免老数据无法继续分配。
		var userPlan *pagePermissionPlan
		if plan, planErr := a.getPagePermissionPlan(payload.PlanID); planErr != nil {
			writeError(w, http.StatusInternalServerError, "failed to load user plan", 50001)
			return
		} else if plan != nil {
			if !plan.IsActive {
				writeError(w, http.StatusConflict, "该用户套餐已停用，无法分配", 40902)
				return
			}
			userPlan = plan
		}
		item, err := a.createMerchantPlan(payload)
		if err != nil {
			log.Printf("[ERROR] createMerchantPlan failed merchantId=%s planId=%s startedAt=%s expiredAt=%s: %v",
				payload.MerchantID, payload.PlanID, payload.StartedAt, payload.ExpiredAt, err)
			writeError(w, http.StatusInternalServerError, "failed to create merchant plan", 50001)
			return
		}
		// 用户套餐统一规则：生效套餐覆盖用户页面权限，失败不阻断套餐分配
		// （页面权限仍可在管理弹窗「页面权限」页手动配置）。
		if item.Status == "active" {
			// 到期时间双向同步（2026-09-16）：套餐到期 = 用户到期（merchant_users.expires_at）
			if syncErr := a.syncMerchantUserExpiryToPlan(item.MerchantID, item.ExpiredAt); syncErr != nil {
				a.recordAdminAuditLog(r, user, "billing.merchant_plan.expiry_sync_failed", "merchant_plan", item.ID,
					"套餐到期时间同步到用户失败", auditDetailMap("merchantId", item.MerchantID, "error", syncErr.Error()))
			}
			// 注意：入参 merchantId 是商户 id，页面权限绑定需要用户账号 id，必须先解析。
			userID, userErr := a.findMerchantUserIDByMerchantID(item.MerchantID)
			if userErr != nil {
				a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync_failed", "merchant_plan", item.ID,
					"套餐分配时解析用户账号失败", auditDetailMap("merchantId", item.MerchantID, "error", userErr.Error()))
			} else if userID == "" {
				a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync_failed", "merchant_plan", item.ID,
					"套餐分配时未找到对应用户账号", auditDetailMap("merchantId", item.MerchantID))
			} else if userPlan != nil {
				if syncErr := a.assignUserPagePermissionPlan(userID, userPlan.ID); syncErr != nil {
					a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync_failed", "merchant_plan", item.ID,
						"用户套餐联动页面权限失败", auditDetailMap("userId", userID, "planId", userPlan.ID, "error", syncErr.Error()))
				} else {
					a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync", "merchant_plan", item.ID,
						"用户套餐覆盖用户页面权限", auditDetailMap("userId", userID, "planId", userPlan.ID))
				}
			} else if permPlanID, syncErr := a.syncPlanLevelPagePermission(userID, item.PlanLevel); syncErr != nil {
				a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync_failed", "merchant_plan", item.ID,
					"套餐档位联动页面权限失败", auditDetailMap("userId", userID, "planLevel", item.PlanLevel, "error", syncErr.Error()))
			} else if permPlanID != "" {
				a.recordAdminAuditLog(r, user, "billing.merchant_plan.pageperm_sync", "merchant_plan", item.ID,
					"套餐档位联动覆盖用户页面权限", auditDetailMap("userId", userID, "planLevel", item.PlanLevel, "pagePermPlanId", permPlanID))
			}
		}
		a.recordAdminAuditLog(r, user, "billing.merchant_plan.create", "merchant_plan", item.ID, "开通或变更商户套餐", auditDetailMap("merchantId", item.MerchantID, "planCode", item.PlanCode, "status", item.Status))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminAIBillingStatistics(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	result, err := a.listAdminAIBillingStatistics(strings.TrimSpace(r.URL.Query().Get("shopId")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai billing statistics", 50001)
		return
	}
	writeSuccess(w, result)
}

// handleAdminAIClearBillingLedger 清空 ai_billing_ledger 中的累计成本台账。
// 可选 shopId 仅清空指定店铺；不传则清空全量成本台账。
// 注意：这是不可逆操作，仅清理成本台账汇总行，不影响 ai_requests 原始请求日志。
func (a *app) handleAdminAIClearBillingLedger(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ShopID  string `json:"shopId"`
		Confirm string `json:"confirm"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.Confirm) != "CLEAR" {
		writeError(w, http.StatusBadRequest, "请在 confirm 字段输入 CLEAR 以确认清空", 40002)
		return
	}

	shopID := strings.TrimSpace(payload.ShopID)
	args := make([]interface{}, 0)
	query := `DELETE FROM ai_billing_ledger`
	if shopID != "" {
		query += ` WHERE shop_id = ?`
		args = append(args, shopID)
	}
	result, err := a.db.Exec(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to clear billing ledger", 50001)
		return
	}
	affected, _ := result.RowsAffected()

	scope := "all"
	if shopID != "" {
		scope = "shop:" + shopID
	}
	a.recordAdminAuditLog(r, user, "ai.billing.clear", "ai_billing_ledger", scope,
		"清空 AI 成本台账",
		auditDetailMap("shopId", shopID, "rowsDeleted", affected))

	writeSuccess(w, map[string]interface{}{
		"rowsDeleted": affected,
		"shopId":      shopID,
		"scope":       scope,
		"note":        fmt.Sprintf("已清空 %d 行成本台账（%s）；原始请求日志 ai_requests 未受影响。", affected, scope),
	})
}

func (a *app) handleAdminAIQuotaAdjust(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ScopeType       string `json:"scopeType"`
		ScopeID         string `json:"scopeId"`
		QuotaType       string `json:"quotaType"`
		TransactionType string `json:"transactionType"`
		Amount          string `json:"amount"`
		PeriodType      string `json:"periodType"`
		PeriodStart     string `json:"periodStart"`
		PeriodEnd       string `json:"periodEnd"`
		RequestID       string `json:"requestId"`
		WorkflowRunID   string `json:"workflowRunId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.ScopeType = strings.TrimSpace(payload.ScopeType)
	payload.ScopeID = strings.TrimSpace(payload.ScopeID)
	payload.QuotaType = strings.TrimSpace(payload.QuotaType)
	payload.TransactionType = normalizeQuotaTransactionType(payload.TransactionType)
	payload.PeriodType = normalizeQuotaPeriodType(payload.PeriodType)
	if payload.ScopeType == "" || payload.ScopeID == "" || payload.QuotaType == "" || payload.TransactionType == "" || payload.PeriodType == "" {
		writeError(w, http.StatusBadRequest, "scopeType, scopeId, quotaType, transactionType and periodType are required", 40002)
		return
	}
	account, transaction, err := a.adjustAIQuotaAccount(payload.ScopeType, payload.ScopeID, payload.QuotaType, payload.TransactionType, payload.Amount, payload.PeriodType, payload.PeriodStart, payload.PeriodEnd, strings.TrimSpace(payload.RequestID), strings.TrimSpace(payload.WorkflowRunID))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	a.recordAdminAuditLog(r, user, "quota.account.adjust", "ai_quota_account", payload.ScopeType+":"+payload.ScopeID, "调整 AI 额度账户", auditDetailMap("quotaType", payload.QuotaType, "transactionType", payload.TransactionType, "amount", transaction.Amount))
	writeSuccess(w, map[string]interface{}{
		"account":     account,
		"transaction": transaction,
	})
}

func (a *app) handleAdminAIBudgets(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		scopeType := strings.TrimSpace(r.URL.Query().Get("scopeType"))
		scopeID := strings.TrimSpace(r.URL.Query().Get("scopeId"))
		shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
		if shopID != "" {
			if scopeType == "" {
				scopeType = "shop"
			}
			if scopeID == "" {
				scopeID = shopID
			}
		}
		rows, err := a.listAIBudgetRules(scopeType, scopeID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai budgets", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload aiBudgetRuleItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.ScopeType = strings.TrimSpace(payload.ScopeType)
		payload.ScopeID = strings.TrimSpace(payload.ScopeID)
		payload.BudgetType = strings.TrimSpace(payload.BudgetType)
		payload.BudgetAmount = fallbackText(strings.TrimSpace(payload.BudgetAmount), "0")
		if payload.ScopeType == "" || payload.ScopeID == "" || payload.BudgetType == "" {
			writeError(w, http.StatusBadRequest, "scopeType, scopeId and budgetType are required", 40002)
			return
		}
		item, err := a.createAIBudgetRule(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create budget rule", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "billing.budget.create", "ai_budget_rule", item.ID, "创建预算规则", auditDetailMap("scopeType", item.ScopeType, "scopeId", item.ScopeID, "budgetType", item.BudgetType))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminAIBudgetAlerts(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	scopeType := strings.TrimSpace(r.URL.Query().Get("scopeType"))
	scopeID := strings.TrimSpace(r.URL.Query().Get("scopeId"))
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID != "" {
		if scopeType == "" {
			scopeType = "shop"
		}
		if scopeID == "" {
			scopeID = shopID
		}
	}
	rows, err := a.listAIBudgetAlerts(scopeType, scopeID, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load budget alerts", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminAIBudgetRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/ai-budgets/")
	id = strings.TrimSpace(strings.Trim(id, "/"))
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "budget route not found", 40404)
		return
	}
	var payload aiBudgetRuleItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.ScopeType = strings.TrimSpace(payload.ScopeType)
	payload.ScopeID = strings.TrimSpace(payload.ScopeID)
	payload.BudgetType = strings.TrimSpace(payload.BudgetType)
	payload.BudgetAmount = fallbackText(strings.TrimSpace(payload.BudgetAmount), "0")
	if payload.ScopeType == "" || payload.ScopeID == "" || payload.BudgetType == "" {
		writeError(w, http.StatusBadRequest, "scopeType, scopeId and budgetType are required", 40002)
		return
	}
	item, err := a.updateAIBudgetRule(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "budget rule not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update budget rule", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "billing.budget.update", "ai_budget_rule", item.ID, "更新预算规则", auditDetailMap("budgetAmount", item.BudgetAmount, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func (a *app) handleMerchantPlanCurrent(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	item, err := a.getCurrentMerchantPlan(user.MerchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load current plan", 50001)
		return
	}
	// 套餐有效期闭环（2026-09-16）：附带最近一条套餐记录（不限状态），
	// 前端据此推导三态：plan 有效 → 正常；plan 空 + latestPlan 存在 → 已到期；
	// 两者皆空 → 无套餐。
	latestPlans, latestErr := a.listMerchantPlans(user.MerchantID, "")
	var latestPlan *merchantPlanItem
	if latestErr == nil && len(latestPlans) > 0 {
		latestPlan = &latestPlans[0]
	}
	writeSuccess(w, map[string]interface{}{
		"merchantId":   user.MerchantID,
		"merchantName": user.MerchantName,
		"plan":         item,
		"latestPlan":   latestPlan,
	})
}

func (a *app) handleMerchantAIQuotaMe(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	merchantAccounts, err := a.listAIQuotaAccounts("merchant", user.MerchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load quota accounts", 50001)
		return
	}
	userAccounts, err := a.listAIQuotaAccounts("user", user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load quota accounts", 50001)
		return
	}
	shopAccounts := make([]aiQuotaAccountItem, 0)
	if shopID != "" {
		shopAccounts, err = a.listAIQuotaAccounts("shop", shopID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load quota accounts", 50001)
			return
		}
	}
	rules, err := a.listEffectiveAIQuotaRules(user, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load quota rules", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"merchantId":       user.MerchantID,
		"userId":           user.ID,
		"shopId":           shopID,
		"quotaRules":       rules,
		"merchantAccounts": merchantAccounts,
		"userAccounts":     userAccounts,
		"shopAccounts":     shopAccounts,
	})
}

func (a *app) handleMerchantAIBillingSummary(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	result, err := a.listMerchantAIBillingSummary(user, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load billing summary", 50001)
		return
	}
	// 用户侧不返回 token/cost/settlement
	if _, ok := result["totalTokens"]; ok {
		result["totalTokens"] = 0
	}
	if _, ok := result["totalCost"]; ok {
		result["totalCost"] = ""
	}
	if _, ok := result["settlementCost"]; ok {
		result["settlementCost"] = ""
	}
	if _, ok := result["byModel"]; ok {
		if rows, ok := result["byModel"].([]aiBillingDimensionItem); ok {
			for i := range rows {
				rows[i].TotalTokens = 0
				rows[i].TotalCost = ""
			}
			result["byModel"] = rows
		}
	}
	if _, ok := result["byBizModule"]; ok {
		if rows, ok := result["byBizModule"].([]aiBillingDimensionItem); ok {
			for i := range rows {
				rows[i].TotalTokens = 0
				rows[i].TotalCost = ""
			}
			result["byBizModule"] = rows
		}
	}
	result["note"] = merchantAIUsageDisabledNote
	writeSuccess(w, result)
}

func (a *app) handleMerchantAIBillingDetails(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	rows, err := a.listMerchantAIBillingDetails(user, shopID, strings.TrimSpace(r.URL.Query().Get("bizModule")), strings.TrimSpace(r.URL.Query().Get("modelName")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load billing details", 50001)
		return
	}
	// 用户侧不返回 token/cost/settlement；保留每条账单的"是否结算"状态
	for i := range rows {
		rows[i].TotalTokens = 0
		rows[i].EstimatedCost = ""
		rows[i].SettlementCost = ""
	}
	writeSuccess(w, map[string]interface{}{"rows": rows, "note": merchantAIUsageDisabledNote})
}
