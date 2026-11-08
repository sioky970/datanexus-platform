package main

import (
	"fmt"
	"strings"
)

type adminWorkflowListFilter struct {
	Keyword string
	Status  string
}

type adminWorkflowListStats struct {
	WorkflowCount        int
	PublishedCount       int
	PendingPublishCount  int
	TestingVersionCount  int
	RunningVersionCount  int
	FailingWorkflowCount int
	FailedRunCount7d     int
}

func (a *app) buildAdminWorkflowListResponse(filter adminWorkflowListFilter) (workflowListResponse, error) {
	rows, err := a.listWorkflows(filter.Keyword, filter.Status)
	if err != nil {
		return workflowListResponse{}, err
	}
	stats, err := a.getAdminWorkflowListStats(filter)
	if err != nil {
		return workflowListResponse{}, err
	}
	return workflowListResponse{
		Metrics:    buildAdminWorkflowMetrics(stats),
		Rows:       rows,
		Governance: buildAdminWorkflowGovernance(stats),
	}, nil
}

func (a *app) getAdminWorkflowListStats(filter adminWorkflowListFilter) (adminWorkflowListStats, error) {
	stats := adminWorkflowListStats{}
	workflowWhere, workflowArgs := buildAdminWorkflowWhereClause(filter, "w")

	workflowQuery := `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN EXISTS (
			SELECT 1 FROM workflow_versions pv
			WHERE pv.workflow_id = w.id AND pv.status = 'published'
		) THEN 1 ELSE 0 END), 0)
		FROM workflows w
		WHERE ` + workflowWhere
	if err := a.db.QueryRow(workflowQuery, workflowArgs...).Scan(&stats.WorkflowCount, &stats.PublishedCount); err != nil {
		return stats, err
	}

	versionQuery := `SELECT
		COALESCE(SUM(CASE WHEN v.status = 'approved' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN v.status = 'testing' THEN 1 ELSE 0 END), 0)
		FROM workflow_versions v
		JOIN workflows w ON w.id = v.workflow_id
		WHERE ` + workflowWhere
	if err := a.db.QueryRow(versionQuery, workflowArgs...).Scan(&stats.PendingPublishCount, &stats.TestingVersionCount); err != nil {
		return stats, err
	}

	riskQuery := `SELECT
		COUNT(DISTINCT CASE WHEN summary.total_runs > 0 AND summary.failed_runs * 100.0 / summary.total_runs >= 3 THEN summary.workflow_id END),
		COALESCE(SUM(summary.failed_runs), 0),
		COUNT(DISTINCT CASE WHEN summary.running_runs > 0 THEN summary.workflow_id END)
		FROM (
			SELECT w.id AS workflow_id,
				COUNT(r.id) AS total_runs,
				COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed_runs,
				COALESCE(SUM(CASE WHEN r.status = 'running' THEN 1 ELSE 0 END), 0) AS running_runs
			FROM workflows w
			LEFT JOIN workflow_runs r ON r.workflow_id = w.id
				AND r.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)
			WHERE ` + workflowWhere + `
			GROUP BY w.id
		) summary`
	if err := a.db.QueryRow(riskQuery, workflowArgs...).Scan(&stats.FailingWorkflowCount, &stats.FailedRunCount7d, &stats.RunningVersionCount); err != nil {
		return stats, err
	}
	return stats, nil
}

func buildAdminWorkflowWhereClause(filter adminWorkflowListFilter, alias string) (string, []interface{}) {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	clauses := []string{"1=1", prefix + "status <> '已删除'"}
	args := make([]interface{}, 0, 4)
	if strings.TrimSpace(filter.Status) != "" {
		clauses = append(clauses, buildWorkflowListStatusSQL(strings.TrimSuffix(prefix, "."))+" = ?")
		args = append(args, strings.TrimSpace(filter.Status))
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		clauses = append(clauses, "("+prefix+"workflow_name LIKE ? OR "+prefix+"category LIKE ? OR EXISTS (SELECT 1 FROM workflow_versions wfkv WHERE wfkv.workflow_id = "+prefix+"id AND wfkv.version_no LIKE ?))")
		args = append(args, like, like, like)
	}
	return strings.Join(clauses, " AND "), args
}

func buildAdminWorkflowMetrics(stats adminWorkflowListStats) []metricItem {
	return []metricItem{
		{Label: "工作流总数", Value: formatDashboardInt(stats.WorkflowCount), Hint: fmt.Sprintf("已发布 %s 个", formatDashboardInt(stats.PublishedCount))},
		{Label: "待发布版本", Value: formatDashboardInt(stats.PendingPublishCount), Hint: "已审通过待发布"},
		{Label: "测试中版本", Value: formatDashboardInt(stats.TestingVersionCount), Hint: "正在回归与验收"},
		{Label: "失败告警", Value: formatDashboardInt(stats.FailingWorkflowCount), Hint: fmt.Sprintf("近 7 天失败运行 %s 次", formatDashboardInt(stats.FailedRunCount7d))},
	}
}

func buildAdminWorkflowGovernance(stats adminWorkflowListStats) []governanceItem {
	return []governanceItem{
		{
			Label:   "待审查/待发布",
			Content: buildAdminWorkflowGovernanceText(stats.PendingPublishCount, "当前无已审通过待发布版本。", "个版本已审通过，建议 Agent 技术部确认发布时间窗。"),
		},
		{
			Label:   "测试中",
			Content: buildAdminWorkflowGovernanceText(stats.TestingVersionCount, "当前无进行中的版本测试。", "个版本正在回归测试，发布前应继续观察结果稳定性。"),
		},
		{
			Label:   "风险",
			Content: buildAdminWorkflowRiskText(stats.FailingWorkflowCount, stats.FailedRunCount7d, stats.RunningVersionCount),
		},
	}
}

func buildAdminWorkflowGovernanceText(count int, emptyText, suffix string) string {
	if count <= 0 {
		return emptyText
	}
	return fmt.Sprintf("%s %s", formatDashboardInt(count), suffix)
}

func buildAdminWorkflowRiskText(failingCount, failedRuns, runningCount int) string {
	if failingCount > 0 {
		return fmt.Sprintf("有 %s 个工作流近 7 天失败率达到 3%% 及以上，累计失败 %s 次，建议暂缓发布并优先排查。", formatDashboardInt(failingCount), formatDashboardInt(failedRuns))
	}
	if runningCount > 0 {
		return fmt.Sprintf("当前有 %s 个工作流存在运行中的实例，未发现明显失败率异常。", formatDashboardInt(runningCount))
	}
	return "当前未发现失败率异常的工作流，治理风险整体可控。"
}
