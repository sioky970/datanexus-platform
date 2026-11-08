package main

import (
	"fmt"
	"strings"
)

type adminTicketListFilter struct {
	Status   string
	Priority string
	Assignee string
	ShopID   string
	Keyword  string
}

type adminTicketListScopeStats struct {
	PendingCount       int
	ProcessingCount    int
	WaitingUserCount   int
	ResolvedCount      int
	ClosedCount        int
	HighPriorityOpen   int
	StaleWaitingUser   int
	OpenCount          int
	RecentCreatedCount int
}

func (a *app) buildAdminTicketListResponse(filter adminTicketListFilter) (ticketListResponse, error) {
	rows, options, err := a.listTickets(filter.Status, filter.Priority, filter.Assignee, filter.ShopID, filter.Keyword)
	if err != nil {
		return ticketListResponse{}, err
	}
	stats, err := a.getAdminTicketListScopeStats(filter)
	if err != nil {
		return ticketListResponse{}, err
	}
	return ticketListResponse{
		Metrics:       buildAdminTicketMetrics(stats),
		Rows:          rows,
		Risks:         buildAdminTicketRisks(stats),
		Notes:         buildAdminTicketNotes(filter, stats),
		FilterOptions: options,
	}, nil
}

func (a *app) getAdminTicketListScopeStats(filter adminTicketListFilter) (adminTicketListScopeStats, error) {
	stats := adminTicketListScopeStats{}
	whereClause, args := buildAdminTicketWhereClause(filter, false)
	query := `SELECT
		COALESCE(SUM(CASE WHEN status = '待受理' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '处理中' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '待用户补充' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '已解决' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '已关闭' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN priority = '高' AND status NOT IN ('已解决', '已关闭') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = '待用户补充' AND updated_at < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 24 HOUR) THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status NOT IN ('已解决', '已关闭') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 24 HOUR) THEN 1 ELSE 0 END), 0)
		FROM tickets WHERE ` + whereClause
	err := a.db.QueryRow(query, args...).Scan(
		&stats.PendingCount,
		&stats.ProcessingCount,
		&stats.WaitingUserCount,
		&stats.ResolvedCount,
		&stats.ClosedCount,
		&stats.HighPriorityOpen,
		&stats.StaleWaitingUser,
		&stats.OpenCount,
		&stats.RecentCreatedCount,
	)
	return stats, err
}

func buildAdminTicketWhereClause(filter adminTicketListFilter, includeStatus bool) (string, []interface{}) {
	clauses := []string{"1=1"}
	args := make([]interface{}, 0, 6)
	if includeStatus && strings.TrimSpace(filter.Status) != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, strings.TrimSpace(filter.Status))
	}
	if strings.TrimSpace(filter.Priority) != "" {
		clauses = append(clauses, "priority = ?")
		args = append(args, strings.TrimSpace(filter.Priority))
	}
	if strings.TrimSpace(filter.Assignee) != "" {
		clauses = append(clauses, "assignee_name = ?")
		args = append(args, strings.TrimSpace(filter.Assignee))
	}
	if strings.TrimSpace(filter.ShopID) != "" {
		clauses = append(clauses, "shop_id = ?")
		args = append(args, strings.TrimSpace(filter.ShopID))
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		clauses = append(clauses, "(ticket_no LIKE ? OR title LIKE ? OR merchant_name LIKE ?)")
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		args = append(args, like, like, like)
	}
	return strings.Join(clauses, " AND "), args
}

func buildAdminTicketMetrics(stats adminTicketListScopeStats) []metricItem {
	return []metricItem{
		{Label: "待受理", Value: formatDashboardInt(stats.PendingCount), Hint: fmt.Sprintf("高优先级未完结 %s 条", formatDashboardInt(stats.HighPriorityOpen))},
		{Label: "处理中", Value: formatDashboardInt(stats.ProcessingCount), Hint: fmt.Sprintf("当前未完结工单 %s 条", formatDashboardInt(stats.OpenCount))},
		{Label: "待用户补充", Value: formatDashboardInt(stats.WaitingUserCount), Hint: fmt.Sprintf("超 24 小时未推进 %s 条", formatDashboardInt(stats.StaleWaitingUser))},
		{Label: "近 24 小时新增", Value: formatDashboardInt(stats.RecentCreatedCount), Hint: fmt.Sprintf("已解决 %s，已关闭 %s", formatDashboardInt(stats.ResolvedCount), formatDashboardInt(stats.ClosedCount))},
	}
}

func buildAdminTicketRisks(stats adminTicketListScopeStats) []riskItem {
	items := make([]riskItem, 0, 3)
	if stats.PendingCount > 0 {
		items = append(items, riskItem{
			Title:   "待受理积压",
			Content: fmt.Sprintf("当前仍有 %s 条待受理工单，其中高优先级未完结 %s 条。", formatDashboardInt(stats.PendingCount), formatDashboardInt(stats.HighPriorityOpen)),
			Type:    riskTypeByCount(stats.PendingCount, 10, 1),
		})
	} else {
		items = append(items, riskItem{Title: "待受理稳定", Content: "当前没有待受理工单积压。", Type: "info"})
	}
	if stats.StaleWaitingUser > 0 {
		items = append(items, riskItem{
			Title:   "待用户补充停留过久",
			Content: fmt.Sprintf("有 %s 条待用户补充工单超过 24 小时未推进，建议发起催办或人工回访。", formatDashboardInt(stats.StaleWaitingUser)),
			Type:    riskTypeByCount(stats.StaleWaitingUser, 5, 1),
		})
	} else {
		items = append(items, riskItem{Title: "用户补充跟进正常", Content: "当前没有超过 24 小时未推进的待用户补充工单。", Type: "info"})
	}
	if stats.HighPriorityOpen > 0 {
		items = append(items, riskItem{
			Title:   "高优先级工单需优先介入",
			Content: fmt.Sprintf("当前有 %s 条高优先级未完结工单，客服主管应优先分派和跟进。", formatDashboardInt(stats.HighPriorityOpen)),
			Type:    riskTypeByCount(stats.HighPriorityOpen, 5, 1),
		})
	} else {
		items = append(items, riskItem{Title: "高优先级工单可控", Content: "当前没有高优先级未完结工单。", Type: "info"})
	}
	return items
}

func buildAdminTicketNotes(filter adminTicketListFilter, stats adminTicketListScopeStats) []noteItem {
	scopeParts := make([]string, 0, 4)
	if strings.TrimSpace(filter.ShopID) != "" {
		scopeParts = append(scopeParts, "店铺已限定")
	}
	if strings.TrimSpace(filter.Priority) != "" {
		scopeParts = append(scopeParts, "优先级已筛选")
	}
	if strings.TrimSpace(filter.Assignee) != "" {
		scopeParts = append(scopeParts, "客服已筛选")
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		scopeParts = append(scopeParts, "关键词已限定")
	}
	scopeText := "当前为全量后台工单视角。"
	if len(scopeParts) > 0 {
		scopeText = "当前列表范围：" + strings.Join(scopeParts, "、") + "。"
	}

	return []noteItem{
		{
			Title:   "批量分派建议",
			Content: fmt.Sprintf("当前待受理 %s 条，高优先级未完结 %s 条，建议优先分派给具备京东采集排障经验的客服。", formatDashboardInt(stats.PendingCount), formatDashboardInt(stats.HighPriorityOpen)),
		},
		{
			Title:   "用户补充提醒",
			Content: fmt.Sprintf("待用户补充 %s 条，其中超 24 小时未推进 %s 条，可考虑开启催办模板和电话回访。", formatDashboardInt(stats.WaitingUserCount), formatDashboardInt(stats.StaleWaitingUser)),
		},
		{
			Title:   "当前筛选说明",
			Content: scopeText,
		},
	}
}

func riskTypeByCount(count, errorThreshold, warningThreshold int) string {
	if count >= errorThreshold {
		return "error"
	}
	if count >= warningThreshold {
		return "warning"
	}
	return "info"
}
