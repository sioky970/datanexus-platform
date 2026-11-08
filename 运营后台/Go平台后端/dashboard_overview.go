package main

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
)

type dashboardMerchantScopeStats struct {
	ActiveMerchants int
	TotalShops      int
	ActiveShops     int
}

type dashboardTicketScopeStats struct {
	TodayCreated      int
	PendingCount      int
	ProcessingCount   int
	HighRiskOpenCount int
	OpenCount         int
}

type dashboardAIScopeStats struct {
	TodayRequests int
	FailedToday   int
	TotalTokens   int
	TotalCost     string
}

type dashboardWorkflowScopeStats struct {
	RecentRuns    int
	SucceededRuns int
	FailedRuns    int
	RunningRuns   int
}

type dashboardOpsScopeStats struct {
	OpenBudgetAlerts     int
	CriticalBudgetAlerts int
	FailedIngestionJobs  int
}

func (a *app) buildDashboardOverview(shopID string) (dashboardOverview, error) {
	scopeShopID := strings.TrimSpace(shopID)
	merchantStats, err := a.getDashboardMerchantScopeStats(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}
	ticketStats, err := a.getDashboardTicketScopeStats(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}
	aiStats, err := a.getDashboardAIScopeStats(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}
	workflowStats, err := a.getDashboardWorkflowScopeStats(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}
	opsStats, err := a.getDashboardOpsScopeStats(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}
	trends, err := a.buildDashboardTrendItems(scopeShopID)
	if err != nil {
		return dashboardOverview{}, err
	}

	return dashboardOverview{
		ShopID:       scopeShopID,
		MetricCards:  buildDashboardMetricCards(scopeShopID, merchantStats, ticketStats, aiStats, workflowStats),
		TodoRows:     buildDashboardTodoRows(ticketStats, workflowStats, opsStats),
		Risks:        buildDashboardRiskItems(ticketStats, aiStats, opsStats),
		QuickEntries: append([]quickEntry(nil), a.dashboard.QuickEntries...),
		Trends:       trends,
		Principles:   append([]string(nil), a.dashboard.Principles...),
	}, nil
}

func (a *app) getDashboardMerchantScopeStats(shopID string) (dashboardMerchantScopeStats, error) {
	stats := dashboardMerchantScopeStats{}
	if shopID == "" {
		if err := a.db.QueryRow(`SELECT COUNT(*) FROM merchants WHERE status = 'active'`).Scan(&stats.ActiveMerchants); err != nil {
			return stats, err
		}
		if err := a.db.QueryRow(`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'active' AND bind_status = 'bound' THEN 1 ELSE 0 END), 0)
			FROM shops`).Scan(&stats.TotalShops, &stats.ActiveShops); err != nil {
			return stats, err
		}
		return stats, nil
	}
	err := a.db.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN m.status = 'active' THEN 1 ELSE 0 END), 0),
		COUNT(*),
		COALESCE(SUM(CASE WHEN s.status = 'active' AND s.bind_status = 'bound' THEN 1 ELSE 0 END), 0)
		FROM shops s
		JOIN merchants m ON m.id = s.merchant_id
		WHERE s.id = ?`, shopID).Scan(&stats.ActiveMerchants, &stats.TotalShops, &stats.ActiveShops)
	return stats, err
}

func (a *app) getDashboardTicketScopeStats(shopID string) (dashboardTicketScopeStats, error) {
	stats := dashboardTicketScopeStats{}
	args := make([]interface{}, 0, 1)
	query := `SELECT
		COALESCE(SUM(CASE WHEN created_at >= UTC_DATE() AND created_at < DATE_ADD(UTC_DATE(), INTERVAL 1 DAY) THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '待受理' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '处理中' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN priority = '高' AND status NOT IN ('已解决', '已关闭') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status NOT IN ('已解决', '已关闭') THEN 1 ELSE 0 END), 0)
		FROM tickets WHERE 1 = 1`
	query = appendDashboardShopFilter(query, shopID, "shop_id", &args)
	err := a.db.QueryRow(query, args...).Scan(
		&stats.TodayCreated,
		&stats.PendingCount,
		&stats.ProcessingCount,
		&stats.HighRiskOpenCount,
		&stats.OpenCount,
	)
	return stats, err
}

func (a *app) getDashboardAIScopeStats(shopID string) (dashboardAIScopeStats, error) {
	stats := dashboardAIScopeStats{}
	args := make([]interface{}, 0, 3)
	// 今日窗口按北京时间自然日（2026-09-16 口径统一）；created_at 为 UTC 存储，窗口换算为绝对时刻
	cstDayStart := time.Date(beijingNow().Year(), beijingNow().Month(), beijingNow().Day(), 0, 0, 0, 0, cstZone)
	args = append(args, cstDayStart.UTC().Format("2006-01-02 15:04:05"), cstDayStart.Add(24*time.Hour).UTC().Format("2006-01-02 15:04:05"))
	query := `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(u.total_tokens), 0),
		COALESCE(SUM(u.estimated_cost), 0)
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.created_at >= ? AND r.created_at < ?`
	query = appendDashboardShopFilter(query, shopID, "r.shop_id", &args)
	var totalCost sql.NullString
	if err := a.db.QueryRow(query, args...).Scan(&stats.TodayRequests, &stats.FailedToday, &stats.TotalTokens, &totalCost); err != nil {
		return stats, err
	}
	stats.TotalCost = totalCost.String
	return stats, nil
}

func (a *app) getDashboardWorkflowScopeStats(shopID string) (dashboardWorkflowScopeStats, error) {
	stats := dashboardWorkflowScopeStats{}
	args := make([]interface{}, 0, 1)
	query := `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN status = 'succeeded' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'running' THEN 1 ELSE 0 END), 0)
		FROM workflow_runs
		WHERE created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)`
	query = appendDashboardShopFilter(query, shopID, "shop_id", &args)
	err := a.db.QueryRow(query, args...).Scan(&stats.RecentRuns, &stats.SucceededRuns, &stats.FailedRuns, &stats.RunningRuns)
	return stats, err
}

func (a *app) getDashboardOpsScopeStats(shopID string) (dashboardOpsScopeStats, error) {
	stats := dashboardOpsScopeStats{}
	budgetArgs := make([]interface{}, 0, 2)
	budgetQuery := `SELECT
		COALESCE(SUM(CASE WHEN status = 'open' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'open' AND alert_level = 'critical' THEN 1 ELSE 0 END), 0)
		FROM ai_budget_alerts WHERE 1 = 1`
	if shopID != "" {
		budgetQuery += ` AND scope_type = 'shop' AND scope_id = ?`
		budgetArgs = append(budgetArgs, shopID)
	}
	if err := a.db.QueryRow(budgetQuery, budgetArgs...).Scan(&stats.OpenBudgetAlerts, &stats.CriticalBudgetAlerts); err != nil {
		return stats, err
	}

	// data_ingestion_jobs table has been removed (deprecated data ingestion flow)
	// FailedIngestionJobs is no longer tracked
	stats.FailedIngestionJobs = 0
	return stats, nil
}

func (a *app) buildDashboardTrendItems(shopID string) ([]trendItem, error) {
	requestCurrent, requestPrevious, err := a.queryDashboardPeriodCount("ai_requests", "created_at", "shop_id", shopID)
	if err != nil {
		return nil, err
	}
	costCurrent, costPrevious, err := a.queryDashboardAICostTrend(shopID)
	if err != nil {
		return nil, err
	}
	ticketCurrent, ticketPrevious, err := a.queryDashboardPeriodCount("tickets", "created_at", "shop_id", shopID)
	if err != nil {
		return nil, err
	}
	return []trendItem{
		buildDashboardTrendItem("AI 请求趋势", requestCurrent, requestPrevious, "近 7 天 AI 请求量"),
		buildDashboardTrendItem("成本趋势", costCurrent, costPrevious, "近 7 天估算成本"),
		buildDashboardTrendItem("工单新增趋势", ticketCurrent, ticketPrevious, "近 7 天新增工单"),
	}, nil
}

func (a *app) queryDashboardPeriodCount(tableName, dateColumn, shopColumn, shopID string) (float64, float64, error) {
	currentArgs := make([]interface{}, 0, 1)
	currentQuery := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE %s >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)`, tableName, dateColumn)
	currentQuery = appendDashboardShopFilter(currentQuery, shopID, shopColumn, &currentArgs)
	var current float64
	if err := a.db.QueryRow(currentQuery, currentArgs...).Scan(&current); err != nil {
		return 0, 0, err
	}

	previousArgs := make([]interface{}, 0, 1)
	previousQuery := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE %s >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 14 DAY)
		  AND %s < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)`, tableName, dateColumn, dateColumn)
	previousQuery = appendDashboardShopFilter(previousQuery, shopID, shopColumn, &previousArgs)
	var previous float64
	if err := a.db.QueryRow(previousQuery, previousArgs...).Scan(&previous); err != nil {
		return 0, 0, err
	}
	return current, previous, nil
}

func (a *app) queryDashboardAICostTrend(shopID string) (float64, float64, error) {
	currentArgs := make([]interface{}, 0, 1)
	currentQuery := `SELECT COALESCE(SUM(u.estimated_cost), 0)
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)`
	currentQuery = appendDashboardShopFilter(currentQuery, shopID, "r.shop_id", &currentArgs)
	var currentText sql.NullString
	if err := a.db.QueryRow(currentQuery, currentArgs...).Scan(&currentText); err != nil {
		return 0, 0, err
	}

	previousArgs := make([]interface{}, 0, 1)
	previousQuery := `SELECT COALESCE(SUM(u.estimated_cost), 0)
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 14 DAY)
		  AND r.created_at < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)`
	previousQuery = appendDashboardShopFilter(previousQuery, shopID, "r.shop_id", &previousArgs)
	var previousText sql.NullString
	if err := a.db.QueryRow(previousQuery, previousArgs...).Scan(&previousText); err != nil {
		return 0, 0, err
	}

	return parseFloatLoose(currentText.String), parseFloatLoose(previousText.String), nil
}

func buildDashboardMetricCards(shopID string, merchants dashboardMerchantScopeStats, tickets dashboardTicketScopeStats, ai dashboardAIScopeStats, workflows dashboardWorkflowScopeStats) []dashboardMetricCard {
	activeShopPercent := 0
	if merchants.TotalShops > 0 {
		activeShopPercent = clampDashboardPercent(float64(merchants.ActiveShops) * 100 / float64(merchants.TotalShops))
	}
	ticketPercent := 0
	if tickets.TodayCreated > 0 {
		ticketPercent = clampDashboardPercent(float64(tickets.TodayCreated-tickets.HighRiskOpenCount) * 100 / float64(tickets.TodayCreated))
	}
	aiSuccessPercent := 0
	if ai.TodayRequests > 0 {
		aiSuccessPercent = clampDashboardPercent(float64(ai.TodayRequests-ai.FailedToday) * 100 / float64(ai.TodayRequests))
	}
	workflowHealth := 0
	workflowValue := "0.0%"
	workflowHint := "最近 30 天暂无工作流运行记录"
	if workflows.RecentRuns > 0 {
		workflowRate := float64(workflows.SucceededRuns) * 100 / float64(workflows.RecentRuns)
		workflowHealth = clampDashboardPercent(workflowRate)
		workflowValue = fmt.Sprintf("%.1f%%", workflowRate)
		workflowHint = fmt.Sprintf("最近30天成功 %s，失败 %s，运行中 %s", formatDashboardInt(workflows.SucceededRuns), formatDashboardInt(workflows.FailedRuns), formatDashboardInt(workflows.RunningRuns))
	}

	scopeHint := fmt.Sprintf("活跃绑定店铺 %s/%s", formatDashboardInt(merchants.ActiveShops), formatDashboardInt(merchants.TotalShops))
	if shopID != "" {
		scopeHint = fmt.Sprintf("当前店铺维度，匹配商户 %s 个，活跃绑定店铺 %s/%s", formatDashboardInt(merchants.ActiveMerchants), formatDashboardInt(merchants.ActiveShops), formatDashboardInt(merchants.TotalShops))
	}

	return []dashboardMetricCard{
		{Title: "活跃商户数", Value: formatDashboardInt(merchants.ActiveMerchants), Hint: scopeHint, Percent: activeShopPercent, Color: "#165DFF"},
		{Title: "今日工单量", Value: formatDashboardInt(tickets.TodayCreated), Hint: fmt.Sprintf("待受理 %s，SLA 风险 %s，处理中 %s", formatDashboardInt(tickets.PendingCount), formatDashboardInt(tickets.HighRiskOpenCount), formatDashboardInt(tickets.ProcessingCount)), Percent: ticketPercent, Color: "#FF7D00"},
		{Title: "今日 AI 请求", Value: formatDashboardInt(ai.TodayRequests), Hint: fmt.Sprintf("Token %s，失败请求 %s，成本 %s", formatDashboardInt(ai.TotalTokens), formatDashboardInt(ai.FailedToday), formatFloatPrice(parseFloatLoose(ai.TotalCost))), Percent: aiSuccessPercent, Color: "#00B42A"},
		{Title: "工作流健康度", Value: workflowValue, Hint: workflowHint, Percent: workflowHealth, Color: "#722ED1"},
	}
}

func buildDashboardTodoRows(tickets dashboardTicketScopeStats, workflows dashboardWorkflowScopeStats, ops dashboardOpsScopeStats) []dashboardTodo {
	return []dashboardTodo{
		{
			Name:     buildDashboardTodoText(tickets.PendingCount, "待受理工单", "当前无待受理工单，客服分派节奏稳定"),
			Owner:    "客服主管",
			Priority: dashboardPriorityText(tickets.PendingCount, 10, 3),
			Action:   "进入工单中心",
		},
		{
			Name:     buildDashboardTodoText(ops.OpenBudgetAlerts, "打开中的预算告警", "当前无打开中的预算告警"),
			Owner:    "财务运营",
			Priority: dashboardPriorityText(ops.CriticalBudgetAlerts, 1, 0),
			Action:   "进入计费中心",
		},
		{
			Name:     buildDashboardTodoText(ops.FailedIngestionJobs, "近 7 天入库失败任务", "近 7 天暂无入库失败任务"),
			Owner:    "数据运营",
			Priority: dashboardPriorityText(ops.FailedIngestionJobs, 5, 1),
			Action:   "进入数据治理",
		},
		{
			Name:     buildDashboardTodoText(workflows.FailedRuns, "近 30 天失败工作流运行", "近 30 天无失败工作流运行"),
			Owner:    "Agent技术部",
			Priority: dashboardPriorityText(workflows.FailedRuns, 5, 1),
			Action:   "进入工作流中心",
		},
	}
}

func buildDashboardRiskItems(tickets dashboardTicketScopeStats, ai dashboardAIScopeStats, ops dashboardOpsScopeStats) []riskItem {
	items := make([]riskItem, 0, 3)
	if ops.CriticalBudgetAlerts > 0 {
		items = append(items, riskItem{Title: "预算严重告警", Content: fmt.Sprintf("当前存在 %s 条严重预算告警，需要优先核对成本与额度策略。", formatDashboardInt(ops.CriticalBudgetAlerts)), Type: "error"})
	} else if ops.OpenBudgetAlerts > 0 {
		items = append(items, riskItem{Title: "预算预警待处理", Content: fmt.Sprintf("当前仍有 %s 条打开中的预算告警，建议财务运营跟进。", formatDashboardInt(ops.OpenBudgetAlerts)), Type: "warning"})
	} else {
		items = append(items, riskItem{Title: "预算状态稳定", Content: "当前未发现打开中的预算告警。", Type: "info"})
	}

	if tickets.HighRiskOpenCount > 0 {
		items = append(items, riskItem{Title: "工单 SLA 风险", Content: fmt.Sprintf("当前有 %s 条高优先级未完结工单，建议优先介入避免 SLA 风险。", formatDashboardInt(tickets.HighRiskOpenCount)), Type: "error"})
	} else {
		items = append(items, riskItem{Title: "工单风险可控", Content: "当前未发现高优先级未完结工单。", Type: "info"})
	}

	if ops.FailedIngestionJobs > 0 {
		items = append(items, riskItem{Title: "数据入库失败", Content: fmt.Sprintf("近 7 天有 %s 个数据入库任务失败，建议排查文件质量和字段映射。", formatDashboardInt(ops.FailedIngestionJobs)), Type: "warning"})
	} else if ai.FailedToday > 0 {
		items = append(items, riskItem{Title: "AI 请求异常", Content: fmt.Sprintf("今日已出现 %s 次失败 AI 请求，建议关注模型可用性和提示词质量。", formatDashboardInt(ai.FailedToday)), Type: "warning"})
	} else {
		items = append(items, riskItem{Title: "AI 与数据运行正常", Content: "当前未发现明显的 AI 请求失败或数据入库失败波动。", Type: "info"})
	}
	return items
}

func buildDashboardTrendItem(title string, current, previous float64, hintPrefix string) trendItem {
	change, label := dashboardTrendLabel(current, previous)
	return trendItem{
		Title:   title,
		Value:   label,
		Percent: clampDashboardPercent(math.Abs(change)),
		Hint:    fmt.Sprintf("%s：本期 %s，上期 %s", hintPrefix, formatDashboardFloat(current), formatDashboardFloat(previous)),
	}
}

func dashboardTrendLabel(current, previous float64) (float64, string) {
	if previous == 0 {
		if current == 0 {
			return 0, "周环比 持平"
		}
		return 100, "周环比 新增"
	}
	change := (current - previous) * 100 / previous
	sign := "+"
	if change < 0 {
		sign = ""
	}
	if math.Abs(change) < 0.5 {
		return change, "周环比 持平"
	}
	return change, fmt.Sprintf("周环比 %s%.1f%%", sign, change)
}

func appendDashboardShopFilter(query, shopID, column string, args *[]interface{}) string {
	if strings.TrimSpace(shopID) == "" {
		return query
	}
	*args = append(*args, strings.TrimSpace(shopID))
	return query + " AND " + column + " = ?"
}

func formatDashboardInt(value int) string {
	if value == 0 {
		return "0"
	}
	text := fmt.Sprintf("%d", value)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = strings.TrimPrefix(text, "-")
	}
	parts := make([]string, 0, (len(text)+2)/3)
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	result := strings.Join(parts, ",")
	if negative {
		return "-" + result
	}
	return result
}

func formatDashboardFloat(value float64) string {
	if math.Abs(value-math.Round(value)) < 0.000001 {
		return formatDashboardInt(int(math.Round(value)))
	}
	return fmt.Sprintf("%.2f", value)
}

func clampDashboardPercent(value float64) int {
	if value < 0 {
		value = 0
	}
	if value > 100 {
		value = 100
	}
	return int(math.Round(value))
}

func buildDashboardTodoText(count int, subject, fallback string) string {
	if count <= 0 {
		return fallback
	}
	return fmt.Sprintf("%s %s 条，需要跟进处理", subject, formatDashboardInt(count))
}

func dashboardPriorityText(count, highThreshold, mediumThreshold int) string {
	if count > highThreshold {
		return "高"
	}
	if count > mediumThreshold {
		return "中"
	}
	return "低"
}
