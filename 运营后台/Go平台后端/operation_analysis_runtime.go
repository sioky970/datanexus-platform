package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	analysisdto "datanexus-platform/internal/dto"
)

func normalizeOperationShopID(user *merchantUser, shopID string) string {
	shopID = strings.TrimSpace(shopID)
	if shopID != "" {
		return shopID
	}
	return strings.TrimSpace(user.PrimaryShopID)
}

func (a *app) ensureOperationShopAccess(user *merchantUser, shopID string) (string, error) {
	shopID = normalizeOperationShopID(user, shopID)
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		return "", err
	}
	return shopID, nil
}

func marshalJSONText(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func unmarshalJSONText(raw string, target any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
}

func normalizeDateOnly(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Now().UTC().Format("2006-01-02")
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	return time.Now().UTC().Format("2006-01-02")
}

func uniquePrefixedID(prefix string) (string, error) {
	token, err := randomToken(10)
	if err != nil {
		return "", err
	}
	return prefix + "_" + token, nil
}

func (a *app) loadReportDetail(user *merchantUser, reportID string) (*analysisdto.ReportDetailResponse, error) {
	var raw string
	err := a.db.QueryRow(`SELECT detail_json FROM reports WHERE id = ? AND user_id = ? LIMIT 1`, reportID, user.ID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var detail analysisdto.ReportDetailResponse
	if err := unmarshalJSONText(raw, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (a *app) listReportPlans(user *merchantUser, reportID string) ([]analysisdto.RelatedPlanRefDTO, error) {
	rows, err := a.db.Query(`SELECT id, plan_type, plan_title, status
		FROM operation_plans WHERE source_report_id = ? AND user_id = ?
		ORDER BY created_at ASC`, reportID, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]analysisdto.RelatedPlanRefDTO, 0)
	for rows.Next() {
		var item analysisdto.RelatedPlanRefDTO
		if err := rows.Scan(&item.PlanID, &item.PlanType, &item.PlanTitle, &item.Status); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) loadOperationPlanDetail(user *merchantUser, planID string) (*analysisdto.OperationPlanDetailResponse, error) {
	var raw string
	err := a.db.QueryRow(`SELECT detail_json FROM operation_plans WHERE id = ? AND user_id = ? LIMIT 1`, planID, user.ID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var detail analysisdto.OperationPlanDetailResponse
	if err := unmarshalJSONText(raw, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (a *app) handleReportRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/reports/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	reportID := parts[0]
	shopID := normalizeOperationShopID(user, "")
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		if _, err := a.ensureOperationShopAccess(user, shopID); err != nil {
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to verify shop access", 50001)
			return
		}
		report, err := a.loadReportDetail(user, reportID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		if report == nil {
			writeError(w, http.StatusNotFound, "report not found", 40404)
			return
		}
		writeSuccess(w, report)
	case len(parts) == 2 && parts[1] == "summary-module" && r.Method == http.MethodGet:
		report, err := a.loadReportDetail(user, reportID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		if report == nil {
			writeError(w, http.StatusNotFound, "report not found", 40404)
			return
		}
		writeSuccess(w, map[string]any{
			"report_id":      reportID,
			"summary_module": report.SummaryModule,
		})
	case len(parts) == 2 && parts[1] == "plans" && r.Method == http.MethodGet:
		plans, err := a.listReportPlans(user, reportID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]any{
			"report_id": reportID,
			"plans":     plans,
		})
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleOperationPlanRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	// 执行方案接口（列表 / latest / versions / generate / detail / diff）
	// 详见 operation_plan_execution.go。
	a.handleExecutionPlanRoutes(w, r, user)
}

// handlePlanFeedbacks 回执闭环接口入口（列表 / 提交 / 详情 / 跳过），
// 真实实现在 operation_plan_execution.go 的 handlePlanFeedbackRoutes。
func (a *app) handlePlanFeedbacks(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	a.handlePlanFeedbackRoutes(w, r, user)
}
