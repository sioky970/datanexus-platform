package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type businessEntryItem struct {
	ID                     string `json:"id"`
	EntryCode              string `json:"entryCode"`
	RoutePath              string `json:"routePath"`
	EntryName              string `json:"entryName"`
	Description            string `json:"description"`
	BizModule              string `json:"bizModule"`
	RequestType            string `json:"requestType"`
	DefaultTitle           string `json:"defaultTitle"`
	BoundWorkflowID        string `json:"boundWorkflowId"`
	BoundWorkflowVersionID string `json:"boundWorkflowVersionId"`
	Status                 string `json:"status"`
	AllowUpload            bool   `json:"allowUpload"`
	SortNo                 int    `json:"sortNo"`
	CreatedAt              string `json:"createdAt,omitempty"`
	UpdatedAt              string `json:"updatedAt,omitempty"`
}

type workflowBindingOptionItem struct {
	ID                 string `json:"id"`
	WorkflowCode       string `json:"workflowCode"`
	WorkflowName       string `json:"workflowName"`
	BizModule          string `json:"bizModule"`
	RequestType        string `json:"requestType"`
	Status             string `json:"status"`
	PublishedVersionID string `json:"publishedVersionId"`
	PublishedVersionNo string `json:"publishedVersionNo"`
}

type workflowBindingVersionItem struct {
	ID          string `json:"id"`
	WorkflowID  string `json:"workflowId"`
	VersionNo   string `json:"versionNo"`
	Status      string `json:"status"`
	ChangeLog   string `json:"changeLog"`
	CreatedBy   string `json:"createdBy"`
	PublishedBy string `json:"publishedBy"`
	CreatedAt   string `json:"createdAt"`
	PublishedAt string `json:"publishedAt"`
}

func normalizeBusinessEntryPayload(payload *businessEntryItem, requireCode bool) error {
	payload.EntryCode = strings.TrimSpace(payload.EntryCode)
	payload.RoutePath = strings.TrimSpace(payload.RoutePath)
	payload.EntryName = strings.TrimSpace(payload.EntryName)
	payload.Description = strings.TrimSpace(payload.Description)
	payload.BizModule = normalizeBizModule(payload.BizModule)
	payload.RequestType = strings.TrimSpace(payload.RequestType)
	payload.DefaultTitle = fallbackText(strings.TrimSpace(payload.DefaultTitle), payload.EntryName)
	payload.BoundWorkflowID = strings.TrimSpace(payload.BoundWorkflowID)
	payload.BoundWorkflowVersionID = strings.TrimSpace(payload.BoundWorkflowVersionID)
	payload.Status = fallbackText(strings.TrimSpace(payload.Status), "enabled")
	if payload.SortNo <= 0 {
		payload.SortNo = 100
	}
	if requireCode {
		if payload.EntryCode == "" || payload.EntryName == "" || payload.BizModule == "" || payload.RequestType == "" {
			return &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "entryCode, entryName, bizModule and requestType are required"}
		}
	}
	switch payload.Status {
	case "enabled", "disabled", "deleted":
	default:
		return &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "status must be enabled, disabled or deleted"}
	}
	return nil
}

func (a *app) buildWorkflowExecuteFromEntry(entry *businessEntryItem, payload fixedAnalysisRequest) workflowExecuteRequest {
	return workflowExecuteRequest{
		RequestID:         payload.RequestID,
		WorkflowID:        entry.BoundWorkflowID,
		WorkflowVersionID: entry.BoundWorkflowVersionID,
		BusinessEntryID:   entry.ID,
		BusinessEntryCode: entry.EntryCode,
		BizModule:         entry.BizModule,
		RequestType:       entry.RequestType,
		BizID:             payload.BizID,
		ShopID:            payload.ShopID,
		Title:             fallbackText(payload.Title, entry.DefaultTitle),
		Prompt:            payload.Prompt,
		FileIDs:           payload.FileIDs,
		ContentBlocks:     payload.ContentBlocks,
		Input:             payload.Input,
	}
}

func (a *app) executeBusinessEntry(r *http.Request, user *merchantUser, entry *businessEntryItem, payload fixedAnalysisRequest) (*workflowRunDetail, error) {
	if entry == nil || entry.Status != "enabled" {
		return nil, &aiExecutionError{Status: http.StatusNotFound, Code: 40404, Message: "business entry not found or disabled"}
	}
	if err := normalizeFixedAnalysisRequest(&payload, entry.DefaultTitle); err != nil {
		return nil, err
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return nil, err
	}
	// 采集后置口径：店铺ID不再重复校验，统一归一到用户平台绑定店铺
	payload.ShopID = a.resolveEffectiveShopID(user, payload.ShopID)
	return a.executeWorkflowRun(r, user, a.buildWorkflowExecuteFromEntry(entry, payload))
}

func (a *app) handleAnalysisEntries(w http.ResponseWriter, r *http.Request, _ *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listEnabledBusinessEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load business entries", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAnalysisEntryRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/analysis/entries/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	entryCode := parts[0]
	action := parts[1]

	entry, err := a.getBusinessEntryByCode(entryCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business entry not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
		return
	}

	switch action {
	case "execute":
		a.handleBusinessEntryExecuteJSON(w, r, user, entry)
	case "upload":
		a.handleBusinessEntryExecuteUpload(w, r, user, entry)
	case "latest":
		a.handleBusinessEntryLatestReport(w, r, user, entry)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleBusinessEntryExecuteJSON(w http.ResponseWriter, r *http.Request, user *merchantUser, entry *businessEntryItem) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload fixedAnalysisRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	// 2026-11-06 异步化：?async=1 时同步完成参数/权限/套餐校验后立即返回 runId，
	// 实际生成在后台独立上下文中执行，避免单次 AI 生成超过上游读超时（120s）
	// 被切断（nginx 499 / context canceled）导致报告不落库。
	// 不带该参数时保持原同步行为，兼容仍在运行旧版前端的页面。
	if r.URL.Query().Get("async") == "1" {
		runID, shopID, err := a.startBusinessEntryAsync(user, entry, payload)
		if err != nil {
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{
			"runId":     runID,
			"status":    "running",
			"entryCode": entry.EntryCode,
			"shopId":    shopID,
		})
		return
	}
	result, err := a.executeBusinessEntry(r, user, entry, payload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	// 执行成功后缓存报告，使刷新后仍可恢复
	if result != nil && result.Status == "succeeded" {
		a.saveAnalysisReportCache(user, payload.ShopID, entry.EntryCode, result)
	}
	writeSuccess(w, result)
}

func (a *app) handleBusinessEntryExecuteUpload(w http.ResponseWriter, r *http.Request, user *merchantUser, entry *businessEntryItem) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	if !entry.AllowUpload {
		writeError(w, http.StatusBadRequest, "upload is disabled for this entry", 40002)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "failed to parse multipart form", 40001)
		return
	}
	payload := fixedAnalysisRequest{
		RequestID: strings.TrimSpace(r.FormValue("requestId")),
		BizID:     strings.TrimSpace(r.FormValue("bizId")),
		ShopID:    strings.TrimSpace(r.FormValue("shopId")),
		Title:     strings.TrimSpace(r.FormValue("title")),
		Prompt:    strings.TrimSpace(r.FormValue("prompt")),
	}
	if err := decodeJSONField(r.FormValue("contentBlocks"), &payload.ContentBlocks); err != nil {
		writeError(w, http.StatusBadRequest, "invalid contentBlocks", 40001)
		return
	}
	if err := decodeJSONField(r.FormValue("input"), &payload.Input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid input", 40001)
		return
	}
	if err := normalizeFixedAnalysisRequest(&payload, entry.DefaultTitle); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	fileIDs, err := a.parseUploadedAnalysisFiles(r, user, entry.BizModule, payload.RequestID, payload.ShopID)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	payload.FileIDs = append(payload.FileIDs, fileIDs...)
	result, err := a.executeBusinessEntry(r, user, entry, payload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	// 执行成功后缓存报告
	if result != nil && result.Status == "succeeded" {
		a.saveAnalysisReportCache(user, payload.ShopID, entry.EntryCode, result)
	}
	writeSuccess(w, result)
}

func (a *app) handleAdminBusinessEntries(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAdminBusinessEntries(strings.TrimSpace(r.URL.Query().Get("keyword")), strings.TrimSpace(r.URL.Query().Get("status")))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load business entries", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload businessEntryItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if err := normalizeBusinessEntryPayload(&payload, true); err != nil {
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createBusinessEntry(payload)
		if err != nil {
			if strings.Contains(err.Error(), "already exists") {
				writeError(w, http.StatusBadRequest, err.Error(), 40002)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to create business entry", 50001)
			return
		}
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminBusinessEntryOptions(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listBusinessEntryWorkflowOptions(strings.TrimSpace(r.URL.Query().Get("keyword")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow options", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminBusinessEntryOptionRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/analysis/entry-options/workflows/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[1] != "versions" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	rows, err := a.listBusinessEntryWorkflowVersions(parts[0])
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow versions", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminBusinessEntryRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/analysis/entries/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		item, err := a.getBusinessEntryByID(id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "business entry not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
			return
		}
		writeSuccess(w, item)
	case r.Method == http.MethodPatch && action == "":
		var payload businessEntryItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if err := normalizeBusinessEntryPayload(&payload, true); err != nil {
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.updateBusinessEntry(id, payload)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "business entry not found", 40404)
				return
			}
			if strings.Contains(err.Error(), "already exists") {
				writeError(w, http.StatusBadRequest, err.Error(), 40002)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to update business entry", 50001)
			return
		}
		writeSuccess(w, item)
	case r.Method == http.MethodPost && action == "status":
		var payload struct {
			Status string `json:"status"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.Status = strings.TrimSpace(payload.Status)
		if payload.Status != "enabled" && payload.Status != "disabled" {
			writeError(w, http.StatusBadRequest, "status must be enabled or disabled", 40002)
			return
		}
		item, err := a.updateBusinessEntryStatus(id, payload.Status)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "business entry not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to update business entry status", 50001)
			return
		}
		writeSuccess(w, item)
	case r.Method == http.MethodPost && action == "delete":
		item, err := a.updateBusinessEntryStatus(id, "deleted")
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "business entry not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to delete business entry", 50001)
			return
		}
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

// saveAnalysisReportCache 将工作流执行结果缓存到数据库，供刷新后恢复
func (a *app) saveAnalysisReportCache(user *merchantUser, shopID, entryCode string, run *workflowRunDetail) {
	if run == nil || run.OutputJSON == nil {
		return
	}
	// 提取 markdown 文本
	reportMarkdown := ""
	if text, ok := run.OutputJSON["text"].(string); ok && strings.TrimSpace(text) != "" {
		reportMarkdown = text
	} else if finalOutput, ok := run.OutputJSON["finalOutput"].(map[string]interface{}); ok {
		if md, ok := finalOutput["finalReportMarkdown"].(string); ok && strings.TrimSpace(md) != "" {
			reportMarkdown = md
		}
	}
	if strings.TrimSpace(reportMarkdown) == "" {
		return
	}
	// 术语统一：报告正文中的旧产品名统一替换为「搜索推广」
	reportMarkdown = kwInsightTermReplacer.Replace(reportMarkdown)
	// 提取图表数据
	chartPayloadsJSON := "[]"
	if charts, ok := run.OutputJSON["chartPayloads"]; ok && charts != nil {
		if raw, err := json.Marshal(charts); err == nil {
			chartPayloadsJSON = string(raw)
		}
	} else if finalOutput, ok := run.OutputJSON["finalOutput"].(map[string]interface{}); ok {
		if charts, ok := finalOutput["chartPayloads"]; ok && charts != nil {
			if raw, err := json.Marshal(charts); err == nil {
				chartPayloadsJSON = string(raw)
			}
		}
	}
	cacheID := fmt.Sprintf("arc_%s_%s", entryCode, shopID)
	now := time.Now().UTC()
	generatedAt := run.FinishedAt
	if strings.TrimSpace(generatedAt) == "" {
		generatedAt = now.Format("2006-01-02 15:04:05")
	}
	_, err := a.db.Exec(`REPLACE INTO analysis_report_cache
		(id, merchant_id, shop_id, entry_code, workflow_run_id, report_markdown, chart_payloads_json, generated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cacheID, user.MerchantID, shopID, entryCode, run.ID, reportMarkdown, chartPayloadsJSON, generatedAt, now.Format("2006-01-02 15:04:05"))
	if err != nil {
		return
	}
	// 执行方案自动生成（2026-10-21）：九份核心分析报告全部落缓存后，
	// 自动串行生成一版执行方案（含四周期编排），使「分析方案 → 执行方案」连贯为一个整体。
	a.maybeAutoGenerateExecutionPlan(user, shopID)
}

// handleAllLatestReports 批量获取所有维度的最近一次分析报告缓存（一次查询代替 N 次请求）
func (a *app) handleAllLatestReports(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID == "" {
		writeError(w, http.StatusBadRequest, "shopId is required", 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	// 采集后置口径：店铺ID统一归一到用户平台绑定店铺（缓存串号/历史值不再阻断报告读取）
	shopID = a.resolveEffectiveShopID(user, shopID)
	rows, err := a.db.Query(`SELECT entry_code, report_markdown, chart_payloads_json, generated_at, workflow_run_id
		FROM analysis_report_cache
		WHERE shop_id = ? AND merchant_id = ?`, shopID, user.MerchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load report cache", 50001)
		return
	}
	defer rows.Close()
	result := map[string]interface{}{}
	for rows.Next() {
		var entryCode, reportMarkdown, chartPayloadsRaw, generatedAt, workflowRunID string
		if err := rows.Scan(&entryCode, &reportMarkdown, &chartPayloadsRaw, &generatedAt, &workflowRunID); err != nil {
			continue
		}
		var chartPayloads interface{}
		if err := json.Unmarshal([]byte(chartPayloadsRaw), &chartPayloads); err != nil {
			chartPayloads = []interface{}{}
		}
		result[entryCode] = map[string]interface{}{
			"found":          true,
			"entryCode":      entryCode,
			"workflowRunId":  workflowRunID,
			"reportMarkdown": reportMarkdown,
			"chartPayloads":  chartPayloads,
			"generatedAt":    generatedAt,
		}
	}
	writeSuccess(w, result)
}

// handleRunningEntries 查询该店铺「正在生成中」的分析维度。
// 数据来源：workflow_runs 中 status='running' 的记录，因此**跨页面可见**——
//
//	「分析报告」页自身的 runningSet 只记录本页发起过的任务，在别的分析页（或后台）触发的
//	生成它感知不到，页面上就没有「正在生成中」的呈现。
//
// 只返回最近 30 分钟内启动的运行：崩溃/中断遗留的僵尸 running 记录不会长期挂在界面上。
func (a *app) handleRunningEntries(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID == "" {
		writeError(w, http.StatusBadRequest, "shopId is required", 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	shopID = a.resolveEffectiveShopID(user, shopID)
	rows, err := a.db.Query(`SELECT business_entry_code, IFNULL(started_at, ''), TIMESTAMPDIFF(SECOND, started_at, UTC_TIMESTAMP())
		FROM workflow_runs
		WHERE merchant_id = ? AND shop_id = ? AND status = 'running'
			AND started_at > DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 MINUTE)
		ORDER BY started_at DESC`, user.MerchantID, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load running entries", 50001)
		return
	}
	defer rows.Close()
	list := []map[string]interface{}{}
	for rows.Next() {
		var entryCode, startedAt string
		var elapsedSec int
		if err := rows.Scan(&entryCode, &startedAt, &elapsedSec); err != nil {
			continue
		}
		if strings.TrimSpace(entryCode) == "" {
			continue
		}
		if elapsedSec < 0 {
			elapsedSec = 0
		}
		list = append(list, map[string]interface{}{
			"entryCode":  entryCode,
			"startedAt":  startedAt,
			"elapsedSec": elapsedSec,
		})
	}
	writeSuccess(w, map[string]interface{}{"rows": list})
}

// handleBusinessEntryLatestReport 获取指定维度的最近一次分析报告缓存
func (a *app) handleBusinessEntryLatestReport(w http.ResponseWriter, r *http.Request, user *merchantUser, entry *businessEntryItem) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID == "" {
		writeError(w, http.StatusBadRequest, "shopId is required", 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	// 采集后置口径：店铺ID统一归一到用户平台绑定店铺
	shopID = a.resolveEffectiveShopID(user, shopID)
	var (
		reportMarkdown   string
		chartPayloadsRaw string
		generatedAt      string
		workflowRunID    string
	)
	err := a.db.QueryRow(`SELECT report_markdown, chart_payloads_json, generated_at, workflow_run_id
		FROM analysis_report_cache
		WHERE entry_code = ? AND shop_id = ? AND merchant_id = ?
		LIMIT 1`, entry.EntryCode, shopID, user.MerchantID).Scan(&reportMarkdown, &chartPayloadsRaw, &generatedAt, &workflowRunID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeSuccess(w, map[string]interface{}{"found": false})
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load report cache", 50001)
		return
	}
	var chartPayloads interface{}
	if err := json.Unmarshal([]byte(chartPayloadsRaw), &chartPayloads); err != nil {
		chartPayloads = []interface{}{}
	}
	writeSuccess(w, map[string]interface{}{
		"found":          true,
		"entryCode":      entry.EntryCode,
		"workflowRunId":  workflowRunID,
		"reportMarkdown": reportMarkdown,
		"chartPayloads":  chartPayloads,
		"generatedAt":    generatedAt,
	})
}
