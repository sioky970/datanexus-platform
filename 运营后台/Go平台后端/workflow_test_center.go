package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	analysisdto "datanexus-platform/internal/dto"
)

const (
	workflowTestCompressedTextPrefix  = "__dnx_gzip_b64__:"
	workflowTestTextCompressThreshold = 48 * 1024
	// LONGTEXT 理论上可到 4GB，但测试中心不会用单块承载无限大的文本；
	// 这里保留 8MB 的保护阈值，既能覆盖 Excel / JSON 大块场景，也避免异常请求把单块写到失控体积。
	workflowTestTextStorageGuardLimit = 8 * 1024 * 1024
)

// workflowTestRunDefaultPrompt 工作流测试运行默认执行提示词（ai_prompts 表 workflow.test-run-default 存储）。
const workflowTestRunDefaultPrompt = "请基于当前测试运行资料、解析原始块（Excel/文本结构化解析或图片/PDF OCR）与结构化候选项，按工作流定义完成分析并输出结构化结果。"

// getWorkflowTestRunDefaultPrompt 返回工作流测试运行的默认执行提示词（DB 缺失时回退代码默认值）。
func getWorkflowTestRunDefaultPrompt() string {
	if v := getPrompt("workflow.test-run-default"); v != "" {
		return v
	}
	return workflowTestRunDefaultPrompt
}

// WorkflowProgressEvent 是工作流执行进度的事件载荷，通过 SSE 推送给前端。
type WorkflowProgressEvent struct {
	Type       string `json:"type"` // "node_start" | "node_finish" | "workflow_complete" | "workflow_error"
	StepNo     int    `json:"stepNo"`
	TotalSteps int    `json:"totalSteps"`
	NodeCode   string `json:"nodeCode"`
	NodeType   string `json:"nodeType"`
	Status     string `json:"status"` // "running" | "succeeded" | "failed"
	LatencyMS  int64  `json:"latencyMs"`
	Error      string `json:"error,omitempty"`
	Timestamp  string `json:"timestamp"`
}

// workflowProgressHub 是一个线程安全的事件分发中心，连接后台执行 goroutine 与 SSE handler。
// 每个 testRunID 对应一组订阅 channel；执行引擎通过 emit 发射事件，SSE handler 通过 subscribe 接收。
type workflowProgressHub struct {
	mu       sync.RWMutex
	channels map[string][]chan WorkflowProgressEvent
}

func newWorkflowProgressHub() *workflowProgressHub {
	return &workflowProgressHub{channels: make(map[string][]chan WorkflowProgressEvent)}
}

// subscribe 为指定 runID 创建一个带缓冲的订阅 channel，并返回它。
// 调用方在 SSE 连接关闭时必须调用 unsubscribe 清理。
func (h *workflowProgressHub) subscribe(runID string) chan WorkflowProgressEvent {
	ch := make(chan WorkflowProgressEvent, 64)
	h.mu.Lock()
	h.channels[runID] = append(h.channels[runID], ch)
	h.mu.Unlock()
	return ch
}

// unsubscribe 从 runID 的订阅列表中移除指定 channel 并关闭它。
func (h *workflowProgressHub) unsubscribe(runID string, ch chan WorkflowProgressEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.channels[runID]
	for i, c := range list {
		if c == ch {
			h.channels[runID] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(h.channels[runID]) == 0 {
		delete(h.channels, runID)
	}
}

// register 将一个已创建的 channel 注册到 hub（供执行 goroutine 侧使用）。
func (h *workflowProgressHub) register(runID string, ch chan WorkflowProgressEvent) {
	h.mu.Lock()
	h.channels[runID] = append(h.channels[runID], ch)
	h.mu.Unlock()
}

// unregister 从 hub 中移除指定 channel（不 close，由创建方负责 close）。
func (h *workflowProgressHub) unregister(runID string, ch chan WorkflowProgressEvent) {
	h.unsubscribe(runID, ch)
}

// emit 向 runID 的所有订阅者非阻塞发送事件。
// 如果某个 channel 缓冲已满，该事件被丢弃，避免慢消费者阻塞工作流执行。
func (h *workflowProgressHub) emit(runID string, event WorkflowProgressEvent) {
	h.mu.RLock()
	list := h.channels[runID]
	h.mu.RUnlock()
	for _, ch := range list {
		select {
		case ch <- event:
		default:
			// channel full, drop event
		}
	}
}

// adminWorkflowTestRunListItem 工作流测试运行的列表/详情响应。
//
// 设计要点：
//   - testStatus 取自 test_status，取值 draft / ocr_completed / running / executed / reviewed / passed / failed / warning，
//     状态机详见 evaluateAdminWorkflowTestRun 注释；
//   - evaluationStatus 与 testStatus 是两套维度：evaluationStatus 由人工评估产出（passed/warning/failed），
//     testStatus 还包含 draft / ocr_completed 这种流转中的中间态；
//   - workflowRunId 用于关联到工作流实际执行（如果有），目前允许为空；
//   - assertionStatus 与 assertionSummary 由工作流自动断言给出，用于给人工评估做参考。
type adminWorkflowTestRunListItem struct {
	ID                  string   `json:"id"`
	WorkflowID          string   `json:"workflowId"`
	WorkflowName        string   `json:"workflowName"`
	WorkflowVersionID   string   `json:"workflowVersionId"`
	VersionNo           string   `json:"versionNo"`
	RunTitle            string   `json:"runTitle"`
	TestType            string   `json:"testType"`
	InputType           string   `json:"inputType"`
	OCREnabled          bool     `json:"ocrEnabled"`
	OCREngineType       string   `json:"ocrEngineType"`
	TestStatus          string   `json:"testStatus"`
	AssetIDs            []string `json:"assetIds,omitempty"`
	RawBlockCount       int      `json:"rawBlockCount"`
	RecognizedItemCount int      `json:"recognizedItemCount"`
	EvaluationStatus    string   `json:"evaluationStatus"`
	EvaluationComment   string   `json:"evaluationComment"`
	WorkflowRunID       string   `json:"workflowRunId,omitempty"`
	AssertionStatus     string   `json:"assertionStatus,omitempty"`
	AssertionSummary    string   `json:"assertionSummary,omitempty"`
	Summary             string   `json:"summary"`
	OperatorUserID      string   `json:"operatorUserId"`
	OperatorName        string   `json:"operatorName"`
	CreatedAt           string   `json:"createdAt"`
	UpdatedAt           string   `json:"updatedAt,omitempty"`
	FinishedAt          string   `json:"finishedAt,omitempty"`
}

type adminWorkflowTestRunDetail struct {
	adminWorkflowTestRunListItem
	Assets          []fileAssetRecord               `json:"assets"`
	RawBlocks       []analysisdto.OCRRawBlockDTO    `json:"rawBlocks"`
	RecognizedItems []analysisdto.RecognizedItemDTO `json:"recognizedItems"`
}

type adminWorkflowTestRunRecord struct {
	ID                  string
	WorkflowID          string
	WorkflowName        string
	WorkflowVersionID   string
	VersionNo           string
	RunTitle            string
	TestType            string
	InputType           string
	OCREnabled          bool
	OCREngineType       string
	TestStatus          string
	AssetIDsJSON        sql.NullString
	RawBlockCount       int
	RecognizedItemCount int
	EvaluationStatus    sql.NullString
	EvaluationComment   sql.NullString
	WorkflowRunID       sql.NullString
	AssertionStatus     sql.NullString
	AssertionSummary    sql.NullString
	Summary             string
	OperatorUserID      sql.NullString
	OperatorName        string
	CreatedAt           time.Time
	UpdatedAt           sql.NullTime
	FinishedAt          sql.NullTime
}

type adminWorkflowTestRunListParams struct {
	WorkflowID        string
	WorkflowVersionID string
	TestStatus        string
	TestType          string
	EvaluationStatus  string
	Keyword           string
	Page              int
	PageSize          int
}

func normalizeWorkflowTestType(value string) string {
	switch strings.TrimSpace(value) {
	case "ocr_parse", "report_validation", "plan_validation", "regression":
		return strings.TrimSpace(value)
	default:
		return "ocr_parse"
	}
}

func normalizeWorkflowTestInputType(value string) string {
	switch strings.TrimSpace(value) {
	case "image", "pdf", "excel", "txt", "doc", "mixed", "text":
		return strings.TrimSpace(value)
	default:
		return "text"
	}
}

// normalizeWorkflowTestListStatus 允许外部传入的状态归一化。空字符串表示不过滤。
func normalizeWorkflowTestListStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "draft", "ocr_completed", "running", "executed", "reviewed", "passed", "failed", "warning":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

// normalizeWorkflowTestEvaluationStatus 评估结论归一化。空字符串表示不过滤。
func normalizeWorkflowTestEvaluationStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "passed", "warning", "failed":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func (a *app) handleAdminWorkflowTestRuns(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		params := adminWorkflowTestRunListParams{
			WorkflowID:        r.URL.Query().Get("workflowId"),
			WorkflowVersionID: r.URL.Query().Get("workflowVersionId"),
			TestStatus:        normalizeWorkflowTestListStatus(r.URL.Query().Get("testStatus")),
			TestType:          normalizeWorkflowTestType(r.URL.Query().Get("testType")),
			EvaluationStatus:  normalizeWorkflowTestEvaluationStatus(r.URL.Query().Get("evaluationStatus")),
			Keyword:           strings.TrimSpace(r.URL.Query().Get("keyword")),
			Page:              parsePositiveInt(r.URL.Query().Get("page"), 1),
			PageSize:          parsePositiveInt(r.URL.Query().Get("pageSize"), 20),
		}
		rows, total, err := a.listAdminWorkflowTestRuns(params)
		if err != nil {
			a.logWorkflowTestError("list", "", err)
			writeError(w, http.StatusInternalServerError, "failed to load workflow test runs: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]any{
			"rows":     rows,
			"total":    total,
			"page":     params.Page,
			"pageSize": params.PageSize,
		})
	case http.MethodPost:
		var payload struct {
			WorkflowVersionID string   `json:"workflowVersionId"`
			RunTitle          string   `json:"runTitle"`
			TestType          string   `json:"testType"`
			InputType         string   `json:"inputType"`
			OCREnabled        bool     `json:"ocrEnabled"`
			OCREngineType     string   `json:"ocrEngineType"`
			Summary           string   `json:"summary"`
			AssetIDs          []string `json:"assetIds"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		run, err := a.createAdminWorkflowTestRun(payload.WorkflowVersionID, payload.RunTitle, payload.TestType, payload.InputType, payload.OCREnabled, payload.OCREngineType, payload.Summary, payload.AssetIDs, user)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow version not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("create", "", err)
			writeError(w, http.StatusInternalServerError, "failed to create workflow test run: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, run)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminWorkflowTestRunRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/workflow-tests/runs/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	runID := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodGet && action == "":
		detail, err := a.getAdminWorkflowTestRunDetail(runID)
		if err != nil {
			a.logWorkflowTestError("detail", runID, err)
			writeError(w, http.StatusInternalServerError, "failed to load workflow test run detail: "+err.Error(), 50001)
			return
		}
		if detail == nil {
			writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
			return
		}
		writeSuccess(w, detail)
	case r.Method == http.MethodPost && action == "ocr-result":
		var payload analysisdto.SubmitOCRResultRequest
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		result, err := a.submitAdminWorkflowTestOCRResult(runID, payload)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("ocr-result", runID, err)
			writeError(w, http.StatusInternalServerError, "failed to save workflow test parse result: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, result)
	case r.Method == http.MethodPost && action == "upload":
		if err := r.ParseMultipartForm(220 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart form", 40001)
			return
		}
		headers := make([]*multipart.FileHeader, 0)
		if r.MultipartForm != nil {
			headers = append(headers, r.MultipartForm.File["file"]...)
			headers = append(headers, r.MultipartForm.File["files"]...)
		}
		if len(headers) == 0 {
			writeError(w, http.StatusBadRequest, "file is required", 40002)
			return
		}
		result, err := a.uploadAdminWorkflowTestAssets(runID, headers, user)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("upload", runID, err)
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeSuccess(w, map[string]any{
			"items":     result,
			"fileCount": len(result),
		})
	case r.Method == http.MethodPost && action == "evaluate":
		var payload struct {
			EvaluationStatus string `json:"evaluationStatus"`
			ReviewComment    string `json:"reviewComment"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		result, err := a.evaluateAdminWorkflowTestRun(runID, payload.EvaluationStatus, payload.ReviewComment, user)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("evaluate", runID, err)
			writeError(w, http.StatusInternalServerError, "failed to evaluate workflow test run: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, result)
	case r.Method == http.MethodPost && action == "analyze":
		var payload struct {
			EngineType string `json:"engineType"`
			Language   string `json:"language"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		result, err := a.analyzeAdminWorkflowTestRun(runID, payload.EngineType, payload.Language)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("analyze", runID, err)
			writeError(w, http.StatusInternalServerError, "failed to analyze workflow test run: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, result)
	case r.Method == http.MethodPost && action == "execute":
		result, err := a.startAdminWorkflowTestRunExecution(runID, user)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "workflow test run not found", 40404)
				return
			}
			if apiErr, ok := err.(*aiExecutionError); ok {
				writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
				return
			}
			a.logWorkflowTestError("execute", runID, err)
			writeError(w, http.StatusInternalServerError, "failed to execute workflow test run: "+err.Error(), 50001)
			return
		}
		writeSuccess(w, result)
	case r.Method == http.MethodGet && action == "progress":
		a.handleWorkflowTestProgressSSE(w, r, runID)
		return
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

// handleWorkflowTestProgressSSE 以 SSE 方式推送工作流测试运行的节点执行进度。
// 连接建立后先回放已完成节点，再订阅 hub 接收实时事件，直到执行结束或客户端断开。
func (a *app) handleWorkflowTestProgressSSE(w http.ResponseWriter, r *http.Request, runID string) {
	runID = strings.TrimSpace(runID)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // Nginx 不缓冲

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported", 50001)
		return
	}

	// 回放已完成节点：从 workflow_test_runs 拿 workflow_run_id，再查 node_runs
	detail, err := a.getAdminWorkflowTestRunDetail(runID)
	if err == nil && detail != nil && strings.TrimSpace(detail.WorkflowRunID) != "" {
		existingNodes, nodeErr := a.listWorkflowNodeRuns(detail.WorkflowRunID)
		if nodeErr == nil {
			for _, node := range existingNodes {
				ev := WorkflowProgressEvent{
					Type:      "node_finish",
					StepNo:    node.StepNo,
					NodeCode:  node.NodeCode,
					NodeType:  node.NodeType,
					Status:    node.Status,
					LatencyMS: node.LatencyMS,
					Error:     node.ErrorMessage,
					Timestamp: node.FinishedAt,
				}
				writeSSEEvent(w, flusher, ev)
			}
		}
		// 如果测试运行已是终态，直接推送 complete 并关闭
		if detail.TestStatus == "executed" || detail.TestStatus == "passed" ||
			detail.TestStatus == "failed" || detail.TestStatus == "warning" {
			finalStatus := "succeeded"
			if detail.TestStatus == "failed" {
				finalStatus = "failed"
			}
			writeSSEEvent(w, flusher, WorkflowProgressEvent{
				Type:      "workflow_complete",
				Status:    finalStatus,
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
			writeSSEClose(w, flusher)
			return
		}
	}

	// 订阅 hub 接收实时事件
	ch := a.progressHub.subscribe(runID)
	defer a.progressHub.unsubscribe(runID, ch)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				writeSSEClose(w, flusher)
				return
			}
			writeSSEEvent(w, flusher, event)
			if event.Type == "workflow_complete" || event.Type == "workflow_error" {
				writeSSEClose(w, flusher)
				return
			}
		}
	}
}

// writeSSEEvent 将一条事件以 SSE data 帧格式写入并 flush。
func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, event WorkflowProgressEvent) {
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "data: %s\n\n", payload)
	flusher.Flush()
}

// writeSSEClose 推送一个 type=close 的特殊事件，通知前端关闭 EventSource。
func writeSSEClose(w http.ResponseWriter, flusher http.Flusher) {
	fmt.Fprintf(w, "data: {\"type\":\"close\"}\n\n")
	flusher.Flush()
}

// logWorkflowTestError 在 server log 记录工作流测试中心的错误，避免线上排查时只看 50001 拿不到 SQL 根因。
func (a *app) logWorkflowTestError(action, runID string, err error) {
	if err == nil {
		return
	}
	fmt.Printf("[workflow-test] action=%s runId=%s err=%v\n", action, runID, err)
}

func buildAdminWorkflowTestExecutionInput(detail *adminWorkflowTestRunDetail) map[string]interface{} {
	assetSummaries := make([]map[string]interface{}, 0, len(detail.Assets))
	for _, asset := range detail.Assets {
		assetSummaries = append(assetSummaries, map[string]interface{}{
			"id":               asset.ID,
			"fileCode":         asset.FileCode,
			"originalFileName": asset.OriginalFileName,
			"fileExt":          asset.FileExt,
			"mimeType":         asset.MimeType,
			"fileSize":         asset.FileSize,
			"status":           asset.Status,
			"previewUrl":       asset.PreviewURL,
			"downloadUrl":      asset.DownloadURL,
			"createdAt":        asset.CreatedAt,
		})
	}
	return map[string]interface{}{
		"test_run": map[string]interface{}{
			"id":                  detail.ID,
			"workflowId":          detail.WorkflowID,
			"workflowName":        detail.WorkflowName,
			"workflowVersionId":   detail.WorkflowVersionID,
			"versionNo":           detail.VersionNo,
			"runTitle":            detail.RunTitle,
			"testType":            detail.TestType,
			"inputType":           detail.InputType,
			"summary":             detail.Summary,
			"ocrEnabled":          detail.OCREnabled,
			"ocrEngineType":       detail.OCREngineType,
			"rawBlockCount":       detail.RawBlockCount,
			"recognizedItemCount": detail.RecognizedItemCount,
		},
		"ocr": map[string]interface{}{
			"raw_blocks":       detail.RawBlocks,
			"recognized_items": detail.RecognizedItems,
			"recognized_summary": map[string]interface{}{
				"rawBlockCount":       detail.RawBlockCount,
				"recognizedItemCount": detail.RecognizedItemCount,
			},
		},
		"assets": assetSummaries,
	}
}

func (a *app) startAdminWorkflowTestRunExecution(runID string, user *adminUser) (map[string]any, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "test run id is required"}
	}
	detail, err := a.getAdminWorkflowTestRunDetail(runID)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, sql.ErrNoRows
	}
	if len(detail.RawBlocks) == 0 && len(detail.RecognizedItems) == 0 {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006, Message: "请先提交分析结果，再启动工作流分析"}
	}
	if strings.TrimSpace(detail.WorkflowRunID) != "" {
		existingRun, err := a.getWorkflowRunDetail(strings.TrimSpace(detail.WorkflowRunID), "")
		if err == nil && existingRun != nil && strings.TrimSpace(existingRun.Status) == "running" {
			return map[string]any{
				"testRunId":      runID,
				"workflowRunId":  existingRun.ID,
				"testStatus":     "running",
				"workflowStatus": existingRun.Status,
			}, nil
		}
	}
	target, err := a.getWorkflowVersionRuntimeTargetByID(detail.WorkflowVersionID, true)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, &aiExecutionError{Status: http.StatusNotFound, Code: 40404, Message: "workflow version not found"}
		}
		return nil, err
	}
	shopID := resolveAdminWorkflowTestRunShopID(a.db, detail)
	payload := workflowExecuteRequest{
		RequestID:         "",
		WorkflowID:        target.WorkflowID,
		WorkflowVersionID: target.VersionID,
		BizModule:         fallbackText(target.BizModule, "admin_workflow"),
		RequestType:       "admin_workflow_test",
		BizID:             detail.ID,
		ShopID:            shopID,
		Title:             fallbackText(strings.TrimSpace(detail.RunTitle), "管理后台工作流测试运行"),
		Prompt: fallbackText(
			strings.TrimSpace(detail.Summary),
			getWorkflowTestRunDefaultPrompt(),
		),
		Input: buildAdminWorkflowTestExecutionInput(detail),
	}
	if err := sanitizeWorkflowExecuteRequest(&payload); err != nil {
		return nil, err
	}
	testUser := &merchantUser{
		ID:           fallbackText(strings.TrimSpace(user.ID), "admin-workflow-test"),
		MerchantID:   "",
		MerchantName: "管理后台测试",
		DisplayName:  fallbackText(strings.TrimSpace(user.Name), "Agent技术部"),
		RoleCode:     "ai_engineer",
		Username:     fallbackText(strings.TrimSpace(user.Username), "admin"),
	}
	prepared, err := a.prepareWorkflowRun(context.Background(), testUser, payload, target)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if _, err := a.db.Exec(`UPDATE workflow_test_runs
		SET workflow_run_id = ?, test_status = ?, assertion_status = '', assertion_summary = '', updated_at = ?, finished_at = NULL
		WHERE id = ?`,
		prepared.RunDetail.ID, "running", now, runID); err != nil {
		return nil, err
	}
	go a.executeAdminWorkflowTestRunInBackground(runID, prepared)
	return map[string]any{
		"testRunId":      runID,
		"workflowRunId":  prepared.RunDetail.ID,
		"testStatus":     "running",
		"workflowStatus": "running",
	}, nil
}

// resolveAdminWorkflowTestRunShopID 在管理后台工作流测试运行场景下为
// workflowExecuteRequest.ShopID 找一个合理兜底值。优先级：
//  1. 测试运行关联的 file_assets.shop_id
//  2. 关联的 data_ingestion_job.shop_id
//  3. 工作流版本定义里显式声明的默认 shopId
//
// 当三者都拿不到时返回空字符串（让上层工作流按自己的校验规则报错）。
func resolveAdminWorkflowTestRunShopID(db *sql.DB, detail *adminWorkflowTestRunDetail) string {
	if detail == nil || db == nil {
		return ""
	}
	for _, asset := range detail.Assets {
		if shopID := strings.TrimSpace(asset.ShopID); shopID != "" {
			return shopID
		}
	}
	if shopID := lookupAdminWorkflowTestRunShopIDFromJob(db, detail); shopID != "" {
		return shopID
	}
	if shopID := lookupAdminWorkflowTestRunShopIDFromVersion(db, detail); shopID != "" {
		return shopID
	}
	return ""
}

func lookupAdminWorkflowTestRunShopIDFromJob(db *sql.DB, detail *adminWorkflowTestRunDetail) string {
	// data_ingestion_jobs and data_ingestion_assets tables have been removed (deprecated)
	// This lookup is no longer possible; return empty string to fall through to other methods
	return ""
}

func lookupAdminWorkflowTestRunShopIDFromVersion(db *sql.DB, detail *adminWorkflowTestRunDetail) string {
	if strings.TrimSpace(detail.WorkflowVersionID) == "" {
		return ""
	}
	var raw sql.NullString
	row := db.QueryRow(`SELECT definition_json FROM workflow_versions WHERE id = ? LIMIT 1`, detail.WorkflowVersionID)
	if err := row.Scan(&raw); err != nil || !raw.Valid {
		return ""
	}
	def := map[string]interface{}{}
	if err := json.Unmarshal([]byte(raw.String), &def); err != nil {
		return ""
	}
	if inputs, ok := def["inputs"].(map[string]interface{}); ok {
		if v, ok := inputs["shopId"]; ok {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func toAnySlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}
	return out
}

func (a *app) executeAdminWorkflowTestRunInBackground(testRunID string, prepared *preparedWorkflowRun) {
	// 创建进度通道，用于执行引擎推送事件
	progressCh := make(chan WorkflowProgressEvent, 32)
	prepared.ProgressCh = progressCh

	// 转发 goroutine：从 progressCh 读取事件并分发到所有 SSE 订阅者
	go func() {
		for ev := range progressCh {
			a.progressHub.emit(testRunID, ev)
		}
	}()

	run, err := a.executePreparedWorkflowRun(context.Background(), prepared)

	// 关闭通道，转发 goroutine 自动退出
	close(progressCh)
	actualText := ""
	assertionStatus := "succeeded"
	assertionSummary := "工作流执行完成。"
	workflowStatus := "succeeded"
	if run != nil {
		actualText = strings.TrimSpace(extractWorkflowHistoryText(run.OutputJSON))
		workflowStatus = fallbackText(strings.TrimSpace(run.Status), "succeeded")
	}
	if err != nil {
		assertionStatus = "execution_failed"
		assertionSummary = err.Error()
		if run != nil && strings.TrimSpace(run.ErrorMessage) != "" {
			assertionSummary = run.ErrorMessage
		}
		workflowStatus = "failed"
	} else if run != nil {
		assertionSummary = fmt.Sprintf("工作流执行完成，共执行 %d 个节点。", len(run.Nodes))
	}
	if _, updateErr := a.db.Exec(`UPDATE workflow_test_runs
		SET test_status = ?, assertion_status = ?, assertion_summary = ?, actual_text = ?, updated_at = ?, finished_at = ?
		WHERE id = ?`,
		"executed", assertionStatus, assertionSummary, nullIfBlank(actualText), time.Now().UTC(), time.Now().UTC(), strings.TrimSpace(testRunID)); updateErr != nil {
		a.logWorkflowTestError("execute.finalize", testRunID, updateErr)
	}
	if err != nil {
		a.logWorkflowTestError("execute.background", testRunID, err)
		return
	}
	if strings.TrimSpace(workflowStatus) == "failed" {
		a.logWorkflowTestError("execute.background", testRunID, fmt.Errorf("workflow run failed"))
	}
}

func parsePositiveInt(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func (a *app) createAdminWorkflowTestRun(workflowVersionID, runTitle, testType, inputType string, ocrEnabled bool, ocrEngineType, summary string, assetIDs []string, user *adminUser) (*adminWorkflowTestRunListItem, error) {
	workflowVersionID = strings.TrimSpace(workflowVersionID)
	if workflowVersionID == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "workflowVersionId is required"}
	}
	var (
		workflowID   string
		workflowName string
		versionNo    string
	)
	err := a.db.QueryRow(`SELECT w.id, w.workflow_name, v.version_no
		FROM workflow_versions v
		JOIN workflows w ON w.id = v.workflow_id
		WHERE v.id = ? LIMIT 1`, workflowVersionID).Scan(&workflowID, &workflowName, &versionNo)
	if err != nil {
		return nil, err
	}
	runID, err := uniquePrefixedID("wtr")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	assetIDsJSON, err := marshalJSONText(assetIDs)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(runTitle) == "" {
		runTitle = workflowName + " 测试运行"
	}
	testType = normalizeWorkflowTestType(testType)
	inputType = normalizeWorkflowTestInputType(inputType)
	summary = fallbackText(strings.TrimSpace(summary), "创建工作流测试运行。")
	_, err = a.db.Exec(`INSERT INTO workflow_test_runs
		(id, workflow_version_id, run_title, test_type, input_type, ocr_enabled, ocr_engine_type, test_status, summary, asset_ids_json, raw_block_count, recognized_item_count, evaluation_status, evaluation_comment, operator_user_id, operator_name, updated_at, finished_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, '', '', ?, ?, ?, NULL, ?)`,
		runID, workflowVersionID, strings.TrimSpace(runTitle), testType, inputType, ocrEnabled, strings.TrimSpace(ocrEngineType), "draft", summary, assetIDsJSON, user.ID, user.Name, now, now)
	if err != nil {
		return nil, err
	}
	return &adminWorkflowTestRunListItem{
		ID:                runID,
		WorkflowID:        workflowID,
		WorkflowName:      workflowName,
		WorkflowVersionID: workflowVersionID,
		VersionNo:         versionNo,
		RunTitle:          strings.TrimSpace(runTitle),
		TestType:          testType,
		InputType:         inputType,
		OCREnabled:        ocrEnabled,
		OCREngineType:     strings.TrimSpace(ocrEngineType),
		TestStatus:        "draft",
		AssetIDs:          assetIDs,
		Summary:           summary,
		OperatorUserID:    user.ID,
		OperatorName:      user.Name,
		CreatedAt:         now.Format("2006-01-02 15:04"),
		UpdatedAt:         now.Format("2006-01-02 15:04"),
	}, nil
}

func (a *app) listAdminWorkflowTestRuns(params adminWorkflowTestRunListParams) ([]adminWorkflowTestRunListItem, int, error) {
	if params.PageSize > 200 {
		params.PageSize = 200
	}
	if params.Page <= 0 {
		params.Page = 1
	}
	where := `WHERE 1 = 1`
	args := make([]any, 0, 6)
	if strings.TrimSpace(params.WorkflowID) != "" {
		where += ` AND w.id = ?`
		args = append(args, strings.TrimSpace(params.WorkflowID))
	}
	if strings.TrimSpace(params.WorkflowVersionID) != "" {
		where += ` AND t.workflow_version_id = ?`
		args = append(args, strings.TrimSpace(params.WorkflowVersionID))
	}
	if params.TestStatus != "" {
		where += ` AND t.test_status = ?`
		args = append(args, params.TestStatus)
	}
	if params.TestType != "" {
		where += ` AND t.test_type = ?`
		args = append(args, params.TestType)
	}
	if params.EvaluationStatus != "" {
		where += ` AND t.evaluation_status = ?`
		args = append(args, params.EvaluationStatus)
	}
	if params.Keyword != "" {
		where += ` AND (t.run_title LIKE ? OR t.summary LIKE ?)`
		like := "%" + params.Keyword + "%"
		args = append(args, like, like)
	}
	var total int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM workflow_test_runs t
		JOIN workflow_versions v ON v.id = t.workflow_version_id
		JOIN workflows w ON w.id = v.workflow_id `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (params.Page - 1) * params.PageSize
	query := `SELECT t.id, w.id, w.workflow_name, t.workflow_version_id, v.version_no, t.run_title, t.test_type, t.input_type, t.ocr_enabled, t.ocr_engine_type, t.test_status, t.asset_ids_json, t.raw_block_count, t.recognized_item_count, t.evaluation_status, t.evaluation_comment, t.workflow_run_id, t.assertion_status, t.assertion_summary, t.summary, t.operator_user_id, t.operator_name, t.created_at, t.updated_at, t.finished_at
		FROM workflow_test_runs t
		JOIN workflow_versions v ON v.id = t.workflow_version_id
		JOIN workflows w ON w.id = v.workflow_id ` + where + ` ORDER BY t.created_at DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), params.PageSize, offset)
	rows, err := a.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]adminWorkflowTestRunListItem, 0)
	for rows.Next() {
		record, err := scanAdminWorkflowTestRunRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, buildAdminWorkflowTestRunListItem(record))
	}
	return items, total, nil
}

func scanAdminWorkflowTestRunRecord(scanner interface{ Scan(dest ...any) error }) (adminWorkflowTestRunRecord, error) {
	var item adminWorkflowTestRunRecord
	err := scanner.Scan(&item.ID, &item.WorkflowID, &item.WorkflowName, &item.WorkflowVersionID, &item.VersionNo, &item.RunTitle, &item.TestType, &item.InputType, &item.OCREnabled, &item.OCREngineType, &item.TestStatus, &item.AssetIDsJSON, &item.RawBlockCount, &item.RecognizedItemCount, &item.EvaluationStatus, &item.EvaluationComment, &item.WorkflowRunID, &item.AssertionStatus, &item.AssertionSummary, &item.Summary, &item.OperatorUserID, &item.OperatorName, &item.CreatedAt, &item.UpdatedAt, &item.FinishedAt)
	return item, err
}

func buildAdminWorkflowTestRunListItem(record adminWorkflowTestRunRecord) adminWorkflowTestRunListItem {
	assetIDs := make([]string, 0)
	if record.AssetIDsJSON.Valid {
		_ = unmarshalJSONText(record.AssetIDsJSON.String, &assetIDs)
	}
	item := adminWorkflowTestRunListItem{
		ID:                  record.ID,
		WorkflowID:          record.WorkflowID,
		WorkflowName:        record.WorkflowName,
		WorkflowVersionID:   record.WorkflowVersionID,
		VersionNo:           record.VersionNo,
		RunTitle:            record.RunTitle,
		TestType:            record.TestType,
		InputType:           record.InputType,
		OCREnabled:          record.OCREnabled,
		OCREngineType:       record.OCREngineType,
		TestStatus:          record.TestStatus,
		AssetIDs:            assetIDs,
		RawBlockCount:       record.RawBlockCount,
		RecognizedItemCount: record.RecognizedItemCount,
		EvaluationStatus:    record.EvaluationStatus.String,
		EvaluationComment:   record.EvaluationComment.String,
		WorkflowRunID:       record.WorkflowRunID.String,
		AssertionStatus:     record.AssertionStatus.String,
		AssertionSummary:    record.AssertionSummary.String,
		Summary:             record.Summary,
		OperatorUserID:      record.OperatorUserID.String,
		OperatorName:        record.OperatorName,
		CreatedAt:           record.CreatedAt.UTC().Format("2006-01-02 15:04"),
	}
	if record.UpdatedAt.Valid {
		item.UpdatedAt = record.UpdatedAt.Time.UTC().Format("2006-01-02 15:04")
	}
	if record.FinishedAt.Valid {
		item.FinishedAt = record.FinishedAt.Time.UTC().Format("2006-01-02 15:04")
	}
	return item
}

func (a *app) getAdminWorkflowTestRunDetail(runID string) (*adminWorkflowTestRunDetail, error) {
	row := a.db.QueryRow(`SELECT t.id, w.id, w.workflow_name, t.workflow_version_id, v.version_no, t.run_title, t.test_type, t.input_type, t.ocr_enabled, t.ocr_engine_type, t.test_status, t.asset_ids_json, t.raw_block_count, t.recognized_item_count, t.evaluation_status, t.evaluation_comment, t.workflow_run_id, t.assertion_status, t.assertion_summary, t.summary, t.operator_user_id, t.operator_name, t.created_at, t.updated_at, t.finished_at
		FROM workflow_test_runs t
		JOIN workflow_versions v ON v.id = t.workflow_version_id
		JOIN workflows w ON w.id = v.workflow_id
		WHERE t.id = ? LIMIT 1`, strings.TrimSpace(runID))
	record, err := scanAdminWorkflowTestRunRecord(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rawBlocks, err := a.listAdminWorkflowTestOCRBlocks(runID)
	if err != nil {
		return nil, err
	}
	items, err := a.listAdminWorkflowTestRecognizedItems(runID)
	if err != nil {
		return nil, err
	}
	assets, err := a.loadAdminTicketAttachmentFiles(buildAdminWorkflowTestRunListItem(record).AssetIDs)
	if err != nil {
		return nil, err
	}
	return &adminWorkflowTestRunDetail{
		adminWorkflowTestRunListItem: buildAdminWorkflowTestRunListItem(record),
		Assets:                       assets,
		RawBlocks:                    rawBlocks,
		RecognizedItems:              items,
	}, nil
}

func (a *app) listAdminWorkflowTestOCRBlocks(runID string) ([]analysisdto.OCRRawBlockDTO, error) {
	rows, err := a.db.Query(`SELECT id, asset_id, text_content, confidence_score, bbox_json, metadata_json, line_index, paragraph_index
		FROM workflow_test_ocr_blocks WHERE test_run_id = ? ORDER BY block_order_no ASC, created_at ASC`, strings.TrimSpace(runID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]analysisdto.OCRRawBlockDTO, 0)
	for rows.Next() {
		var (
			item         analysisdto.OCRRawBlockDTO
			bboxJSON     string
			metadataJSON sql.NullString
		)
		if err := rows.Scan(&item.BlockID, &item.AssetID, &item.Text, &item.Confidence, &bboxJSON, &metadataJSON, &item.LineIndex, &item.ParagraphIndex); err != nil {
			return nil, err
		}
		if item.Text, err = decodeWorkflowTestBlockText(item.Text); err != nil {
			return nil, fmt.Errorf("decode workflow_test_ocr_blocks blockId=%s failed: %w", item.BlockID, err)
		}
		_ = unmarshalJSONText(bboxJSON, &item.BBox)
		if metadataJSON.Valid && strings.TrimSpace(metadataJSON.String) != "" {
			var metadata map[string]any
			if err := unmarshalJSONText(metadataJSON.String, &metadata); err != nil {
				return nil, fmt.Errorf("decode workflow_test_ocr_blocks metadata blockId=%s failed: %w", item.BlockID, err)
			}
			if len(metadata) > 0 {
				item.Metadata = metadata
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func ensureWorkflowTestOCRBlockStorage(db *sql.DB) error {
	if err := upgradeColumnToLongText(db, "workflow_test_ocr_blocks", "text_content"); err != nil {
		return err
	}
	return addColumnIfMissing(db, "workflow_test_ocr_blocks", "metadata_json", "ALTER TABLE workflow_test_ocr_blocks ADD COLUMN metadata_json JSON NULL AFTER bbox_json")
}

func marshalWorkflowTestBlockMetadata(metadata map[string]any) (any, error) {
	if len(metadata) == 0 {
		return nil, nil
	}
	return marshalJSONText(metadata)
}

func (a *app) listAdminWorkflowTestRecognizedItems(runID string) ([]analysisdto.RecognizedItemDTO, error) {
	rows, err := a.db.Query(`SELECT id, domain_code, metric_code, metric_title, biz_date, value_text, unit, source_type, asset_id, confidence_score, inferred, needs_review, raw_block_ids_json
		FROM workflow_test_recognized_items WHERE test_run_id = ? ORDER BY created_at ASC`, strings.TrimSpace(runID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]analysisdto.RecognizedItemDTO, 0)
	for rows.Next() {
		var (
			item            analysisdto.RecognizedItemDTO
			bizDate         time.Time
			assetID         string
			needsReview     bool
			rawBlockIDsJSON string
		)
		if err := rows.Scan(&item.ItemID, &item.DomainCode, &item.MetricCode, &item.MetricTitle, &bizDate, &item.Value, &item.Unit, &item.SourceType, &assetID, &item.ConfidenceScore, &item.Inferred, &needsReview, &rawBlockIDsJSON); err != nil {
			return nil, err
		}
		item.BizDate = bizDate.UTC().Format("2006-01-02")
		item.NeedsUserConfirm = needsReview
		if strings.TrimSpace(assetID) != "" {
			value := assetID
			item.SourceAssetID = &value
		}
		_ = unmarshalJSONText(rawBlockIDsJSON, &item.RawBlockIDs)
		items = append(items, item)
	}
	return items, nil
}

// submitAdminWorkflowTestOCRResult 提交解析结果，并把 testStatus 推进到 ocr_completed。
//
// 业务规则：
//   - 不校验当前状态，允许对 draft / ocr_completed / 任何中间态覆盖更新；这是一次幂等提交；
//   - ocr_blocks / recognized_items 会先 DELETE 再 INSERT，保证与提交内容严格对齐；
//   - 即使 payload 为空（没有 rawBlocks 也没有 recognizedItems），仍会推进状态为 ocr_completed，
//     便于 Agent 技术部先清空再重新跑；
//   - 终态（passed / failed / warning）允许重置回 ocr_completed，方便重新整理解析结果后再次评估。
func (a *app) submitAdminWorkflowTestOCRResult(runID string, payload analysisdto.SubmitOCRResultRequest) (map[string]any, error) {
	var exists string
	if err := a.db.QueryRow(`SELECT id FROM workflow_test_runs WHERE id = ? LIMIT 1`, strings.TrimSpace(runID)).Scan(&exists); err != nil {
		return nil, err
	}
	// 兼容线上旧库未完成启动迁移的场景：
	// 前端 client_json 可能把整份 Excel / 文本整合成大块 JSON，若 text_content 仍是 TEXT 会直接炸。
	// 这里在真正写入前再兜底自检一次，避免仅靠进程启动时的 ensureSchema。
	if err := ensureWorkflowTestOCRBlockStorage(a.db); err != nil {
		return nil, fmt.Errorf("ensure workflow_test_ocr_blocks storage failed: %w", err)
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM workflow_test_ocr_blocks WHERE test_run_id = ?`, runID); err != nil {
		return nil, fmt.Errorf("delete workflow_test_ocr_blocks failed: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM workflow_test_recognized_items WHERE test_run_id = ?`, runID); err != nil {
		return nil, fmt.Errorf("delete workflow_test_recognized_items failed: %w", err)
	}
	for index, block := range payload.RawBlocks {
		blockID := strings.TrimSpace(block.BlockID)
		if blockID == "" {
			blockID, err = uniquePrefixedID("twb")
			if err != nil {
				return nil, err
			}
		}
		bboxJSON, err := marshalJSONText(block.BBox)
		if err != nil {
			return nil, err
		}
		storageText, err := encodeWorkflowTestBlockText(block.Text)
		if err != nil {
			return nil, fmt.Errorf("prepare workflow_test_ocr_blocks[%d] blockId=%s assetId=%s failed: %w", index, blockID, strings.TrimSpace(block.AssetID), err)
		}
		metadataJSON, err := marshalWorkflowTestBlockMetadata(block.Metadata)
		if err != nil {
			return nil, fmt.Errorf("prepare workflow_test_ocr_blocks[%d] metadata blockId=%s assetId=%s failed: %w", index, blockID, strings.TrimSpace(block.AssetID), err)
		}
		if _, err := tx.Exec(`INSERT INTO workflow_test_ocr_blocks
			(id, test_run_id, asset_id, text_content, confidence_score, bbox_json, metadata_json, line_index, paragraph_index, block_order_no, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			blockID, runID, strings.TrimSpace(block.AssetID), storageText, block.Confidence, bboxJSON, metadataJSON, block.LineIndex, block.ParagraphIndex, index, now); err != nil {
			return nil, fmt.Errorf("insert workflow_test_ocr_blocks[%d] blockId=%s assetId=%s failed: %w", index, blockID, strings.TrimSpace(block.AssetID), err)
		}
	}
	for _, item := range payload.RecognizedItems {
		itemID := strings.TrimSpace(item.ItemID)
		if itemID == "" {
			itemID, err = uniquePrefixedID("twr")
			if err != nil {
				return nil, err
			}
		}
		assetID := ""
		if item.SourceAssetID != nil {
			assetID = strings.TrimSpace(*item.SourceAssetID)
		}
		rawBlockIDsJSON, err := marshalJSONText(item.RawBlockIDs)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO workflow_test_recognized_items
			(id, test_run_id, asset_id, domain_code, metric_code, metric_title, biz_date, value_text, unit, source_type, source_method, confidence_score, inferred, needs_review, raw_block_ids_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			itemID, runID, assetID, strings.TrimSpace(item.DomainCode), strings.TrimSpace(item.MetricCode), strings.TrimSpace(item.MetricTitle), normalizeDateOnly(item.BizDate), strings.TrimSpace(item.Value), strings.TrimSpace(item.Unit), fallbackText(strings.TrimSpace(item.SourceType), "ocr_local"), "ocr_local", item.ConfidenceScore, item.Inferred, item.NeedsUserConfirm, rawBlockIDsJSON, now, now); err != nil {
			return nil, fmt.Errorf("insert workflow_test_recognized_items itemId=%s metricCode=%s failed: %w", itemID, strings.TrimSpace(item.MetricCode), err)
		}
	}
	if _, err := tx.Exec(`UPDATE workflow_test_runs
		SET ocr_engine_type = ?, test_status = ?, raw_block_count = ?, recognized_item_count = ?, evaluation_status = '', evaluation_comment = '', updated_at = ?
		WHERE id = ?`,
		fallbackText(strings.TrimSpace(payload.Engine.EngineType), "manual_mock"), "ocr_completed", len(payload.RawBlocks), len(payload.RecognizedItems), now, runID); err != nil {
		return nil, fmt.Errorf("update workflow_test_runs ocr status failed: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit workflow test ocr result failed: %w", err)
	}
	return map[string]any{
		"testRunId":             runID,
		"testStatus":            "ocr_completed",
		"rawBlockCount":         len(payload.RawBlocks),
		"recognizedRecordCount": len(payload.RecognizedItems),
	}, nil
}

// uploadAdminWorkflowTestAssets 批量上传测试资料到当前测试运行。
//
// 业务规则：
//   - 一次请求可包含多个 file / files 字段，整体走一个数据库事务；
//   - 单个文件大小限制 200MB；总数超过 50 个直接 400，避免接口过载；
//   - 单个文件校验失败（扩展名 / 大小）会立即终止并回滚，保证测试运行的 asset_ids_json 与 file_assets 严格一致；
//   - 上传到对象存储的顺序与提交顺序一致，每文件独立 objectKey；
//   - 文件全部提交到 storage 后才落库；落库失败时已上传的对象由调用方负责清理（暂不主动删，避免删错）。
func (a *app) uploadAdminWorkflowTestAssets(runID string, headers []*multipart.FileHeader, user *adminUser) ([]*fileAssetRecord, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "test run id is required"}
	}
	if len(headers) > 50 {
		return nil, fmt.Errorf("too many files in one request (max 50)")
	}
	var existingAssetIDsJSON sql.NullString
	if err := a.db.QueryRow(`SELECT asset_ids_json FROM workflow_test_runs WHERE id = ? LIMIT 1`, runID).Scan(&existingAssetIDsJSON); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	records := make([]*fileAssetRecord, 0, len(headers))
	openFiles := make([]multipart.File, 0, len(headers))
	defer func() {
		for _, f := range openFiles {
			_ = f.Close()
		}
	}()

	for index, header := range headers {
		ext := strings.ToLower(filepath.Ext(header.Filename))
		if !isAllowedUploadExt(ext) {
			return nil, fmt.Errorf("unsupported file extension: %s", header.Filename)
		}
		if header.Size <= 0 {
			return nil, fmt.Errorf("empty file is not allowed: %s", header.Filename)
		}
		if header.Size > 200*1024*1024 {
			return nil, fmt.Errorf("file too large (>200MB): %s", header.Filename)
		}
		file, err := header.Open()
		if err != nil {
			return nil, err
		}
		openFiles = append(openFiles, file)
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		// 用 index + nano 时间戳保证同一批次内的 fileID 不冲突
		fileID := fmt.Sprintf("file-%d-%d", now.UnixNano(), index)
		// fileCode 加入 fileID 后缀，保证跨请求唯一，避免与上一秒/同一秒其他请求碰撞
		fileCode := fmt.Sprintf("FILE%s-%s", now.Format("20060102150405"), fileID[len(fileID)-8:])
		storedName := fileID + ext
		objectKey := filepath.ToSlash(filepath.Join(
			"dev",
			"workflow_test",
			"admin",
			now.Format("2006"),
			now.Format("01"),
			now.Format("02"),
			runID,
			fileID,
			storedName,
		))
		mimeType := header.Header.Get("Content-Type")
		if mimeType == "" {
			mimeType = detectMimeTypeByName(header.Filename)
		}
		storagePath, err := a.fileStore.PutObject(context.Background(), objectKey, mimeType, file, header.Size)
		if err != nil {
			return nil, err
		}
		records = append(records, &fileAssetRecord{
			ID:               fileID,
			FileCode:         fileCode,
			MerchantID:       "",
			ShopID:           "",
			BizModule:        "workflow_test",
			BizType:          "test_input",
			BizID:            runID,
			UploaderUserID:   user.ID,
			UploaderName:     user.Name,
			OriginalFileName: header.Filename,
			StoredFileName:   storedName,
			FileExt:          ext,
			MimeType:         mimeType,
			FileSize:         header.Size,
			StorageProvider:  a.fileStore.ProviderName(),
			StoragePath:      storagePath,
			PreviewPath:      derivePreviewPath(ext, storagePath),
			Status:           "available",
			Visibility:       "admin",
			IsInternalOnly:   true,
			DownloadURL:      "/api/admin/files/" + fileID + "/download",
			PreviewURL:       derivePreviewURL(fileID, ext, "admin"),
			CreatedAt:        now.Format("2006-01-02 15:04"),
		})
	}

	assetIDs := make([]string, 0)
	if existingAssetIDsJSON.Valid {
		_ = unmarshalJSONText(existingAssetIDsJSON.String, &assetIDs)
	}
	newIDs := make([]string, 0, len(records))
	for _, record := range records {
		newIDs = append(newIDs, record.ID)
	}
	assetIDs = normalizeAttachmentIDs(append(assetIDs, newIDs...))
	assetIDsJSON, err := marshalJSONText(assetIDs)
	if err != nil {
		return nil, err
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, record := range records {
		if _, err := tx.Exec(`INSERT INTO file_assets (
			id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, uploader_user_id, uploader_name,
			original_file_name, stored_file_name, file_ext, mime_type, file_size, storage_provider, storage_path,
			preview_path, cover_path, status, visibility, is_internal_only, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			record.ID, record.FileCode, record.MerchantID, record.ShopID, record.BizModule, record.BizType, record.BizID, record.UploaderUserID, record.UploaderName,
			record.OriginalFileName, record.StoredFileName, record.FileExt, record.MimeType, record.FileSize, record.StorageProvider, record.StoragePath,
			record.PreviewPath, record.CoverPath, record.Status, record.Visibility, record.IsInternalOnly, now, now); err != nil {
			return nil, err
		}
		if err := a.insertFileRelationTx(tx, record.ID, record.BizModule, record.BizType, runID, "test_input_file", now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE workflow_test_runs SET asset_ids_json = ?, updated_at = ? WHERE id = ?`, assetIDsJSON, now, runID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return records, nil
}

// evaluateAdminWorkflowTestRun 落地人工评估结论，把 testStatus 推进到终态。
//
// 状态机：
//
//	draft ──submitOCRResult──> ocr_completed ──evaluate──> reviewed
//	                                                       /  |  \
//	                                                      /   |   \
//	                                          passed   warning  failed
//
// 业务规则：
//   - evaluationStatus 必须为 passed / warning / failed；空字符串或非法值直接 400；
//   - 如果当前 testStatus 仍为 draft（说明还没提交解析结果），不允许评估：此时评估人员实际上是想确认解析步骤，需先调用 /ocr-result；
//   - operator_user_id / operator_name 在评估时被覆盖为评估人姓名（schema 暂未拆分 reviewer 字段，沿用旧约定）；
//   - finished_at 每次评估都会刷新，反映最近一次评估时间；
//   - 评估可重入（同一运行可多次评估并切换结论）。
func (a *app) evaluateAdminWorkflowTestRun(runID, evaluationStatus, reviewComment string, user *adminUser) (map[string]any, error) {
	evaluationStatus = normalizeWorkflowTestEvaluationStatus(evaluationStatus)
	if evaluationStatus == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "evaluationStatus must be one of passed / warning / failed"}
	}
	var currentStatus string
	if err := a.db.QueryRow(`SELECT test_status FROM workflow_test_runs WHERE id = ? LIMIT 1`, strings.TrimSpace(runID)).Scan(&currentStatus); err != nil {
		return nil, err
	}
	if currentStatus == "draft" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006, Message: "请先提交解析结果，再进行人工评估"}
	}
	testStatus := "reviewed"
	switch evaluationStatus {
	case "passed":
		testStatus = "passed"
	case "failed":
		testStatus = "failed"
	case "warning":
		testStatus = "warning"
	}
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE workflow_test_runs
		SET evaluation_status = ?, evaluation_comment = ?, test_status = ?, operator_user_id = ?, operator_name = ?, updated_at = ?, finished_at = ?
		WHERE id = ?`,
		evaluationStatus, strings.TrimSpace(reviewComment), testStatus, user.ID, user.Name, now, now, strings.TrimSpace(runID))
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
	return map[string]any{
		"testRunId":        runID,
		"testStatus":       testStatus,
		"evaluationStatus": evaluationStatus,
		"reviewComment":    strings.TrimSpace(reviewComment),
		"reviewedBy":       user.Name,
		"reviewedAt":       now.Format("2006-01-02 15:04"),
	}, nil
}

// analyzeAdminWorkflowTestRun 根据 ocrEngineType 自动执行分析。
//
// 当前内置引擎：
//   - passthrough / manual_text：把已绑定的 .txt/.md/.json/.csv/.log 文件逐行作为原始块写入；
//     其他格式会被跳过（计入 skippedAssetCount），并提示「请改用手动提交解析结果」。
//   - tesseract_js / rapidocr / paddle_ocr：当前构建尚未接入真实引擎，立即返回 40006，
//     引导 Agent 技术部改用「手动提交解析结果」或在后续版本里挂接 sidecar。
//   - none / 空：拒绝请求，要求先在测试运行上设置 ocrEngineType。
//
// 业务规则：
//   - 当前状态为 passed / failed / warning 时拒绝再次分析（终态保护，避免覆盖评估结论）；
//   - ocr_blocks / recognized_items 同样在事务内先 DELETE 再 INSERT，保证最新结果独占。
func (a *app) analyzeAdminWorkflowTestRun(runID, engineType, language string) (map[string]any, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "test run id is required"}
	}
	var (
		currentStatus string
		currentEngine sql.NullString
		assetIDsJSON  sql.NullString
	)
	if err := a.db.QueryRow(`SELECT test_status, ocr_engine_type, asset_ids_json
		FROM workflow_test_runs WHERE id = ? LIMIT 1`, runID).Scan(&currentStatus, &currentEngine, &assetIDsJSON); err != nil {
		return nil, err
	}
	if currentStatus == "passed" || currentStatus == "failed" || currentStatus == "warning" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006, Message: "终态测试运行不允许再次分析，请新建一个测试运行"}
	}
	resolvedEngine := strings.TrimSpace(engineType)
	if resolvedEngine == "" {
		resolvedEngine = currentEngine.String
	}
	if resolvedEngine == "" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "请先选择解析方式或保留测试运行的 ocrEngineType"}
	}
	assetIDs := make([]string, 0)
	if assetIDsJSON.Valid {
		_ = unmarshalJSONText(assetIDsJSON.String, &assetIDs)
	}
	assets, err := a.loadAdminTicketAttachmentFiles(assetIDs)
	if err != nil {
		return nil, err
	}
	if len(assets) == 0 {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006, Message: "请先上传测试资料再执行分析"}
	}

	engineKey := strings.ToLower(resolvedEngine)
	if engineKey != "passthrough" && engineKey != "manual_text" {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006,
			Message: "OCR 引擎 " + resolvedEngine + " 在当前构建内尚未接入真实实现，请改用「手动提交解析结果」"}
	}

	now := time.Now().UTC()
	rawBlocks := make([]analysisdto.OCRRawBlockDTO, 0)
	processed := 0
	skipped := 0
	for _, asset := range assets {
		if !isTextLikeExt(asset.FileExt) {
			skipped++
			continue
		}
		object, err := a.fileStore.OpenObject(context.Background(), asset.StoragePath)
		if err != nil {
			return nil, fmt.Errorf("read asset %s failed: %w", asset.OriginalFileName, err)
		}
		limited := io.LimitReader(object.Reader, 5*1024*1024)
		content, err := io.ReadAll(limited)
		_ = object.Reader.Close()
		if err != nil {
			return nil, fmt.Errorf("read asset %s failed: %w", asset.OriginalFileName, err)
		}
		blocks := splitTextIntoBlocks(asset.ID, asset.OriginalFileName, string(content))
		rawBlocks = append(rawBlocks, blocks...)
		processed++
	}

	if len(rawBlocks) == 0 {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40006,
			Message: "无可识别的文本类资料；Excel 请走前端结构化解析，图片/PDF 请走 OCR 或手动提交解析结果"}
	}
	// analyze 也会把文本块写入 workflow_test_ocr_blocks，线上若仍有旧库 TEXT 列，
	// 在启动迁移缺席或服务二进制滞后时同样可能失败，这里与 submitOCRResult 一样做请求前兜底。
	if err := ensureWorkflowTestOCRBlockStorage(a.db); err != nil {
		return nil, fmt.Errorf("ensure workflow_test_ocr_blocks storage failed: %w", err)
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM workflow_test_ocr_blocks WHERE test_run_id = ?`, runID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`DELETE FROM workflow_test_recognized_items WHERE test_run_id = ?`, runID); err != nil {
		return nil, err
	}
	for index, block := range rawBlocks {
		blockID, err := uniquePrefixedID("twb")
		if err != nil {
			return nil, err
		}
		bboxJSON, err := marshalJSONText(block.BBox)
		if err != nil {
			return nil, err
		}
		storageText, err := encodeWorkflowTestBlockText(block.Text)
		if err != nil {
			return nil, fmt.Errorf("prepare workflow_test_ocr_blocks[%d] blockId=%s assetId=%s failed: %w", index, blockID, strings.TrimSpace(block.AssetID), err)
		}
		metadataJSON, err := marshalWorkflowTestBlockMetadata(block.Metadata)
		if err != nil {
			return nil, fmt.Errorf("prepare workflow_test_ocr_blocks[%d] metadata blockId=%s assetId=%s failed: %w", index, blockID, strings.TrimSpace(block.AssetID), err)
		}
		if _, err := tx.Exec(`INSERT INTO workflow_test_ocr_blocks
			(id, test_run_id, asset_id, text_content, confidence_score, bbox_json, metadata_json, line_index, paragraph_index, block_order_no, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			blockID, runID, block.AssetID, storageText, block.Confidence, bboxJSON, metadataJSON, block.LineIndex, block.ParagraphIndex, index, now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE workflow_test_runs
		SET ocr_engine_type = ?, test_status = ?, raw_block_count = ?, recognized_item_count = ?, evaluation_status = '', evaluation_comment = '', updated_at = ?
		WHERE id = ?`,
		resolvedEngine, "ocr_completed", len(rawBlocks), 0, now, runID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]any{
		"testRunId":             runID,
		"testStatus":            "ocr_completed",
		"engineType":            resolvedEngine,
		"rawBlockCount":         len(rawBlocks),
		"recognizedRecordCount": 0,
		"processedAssetCount":   processed,
		"skippedAssetCount":     skipped,
		"language":              strings.TrimSpace(language),
	}, nil
}

// isTextLikeExt 当前分析流水线支持的文本类扩展名。
// Excel 由前端结构化解析；图片/PDF 需要 OCR；Word、压缩包等暂时需要手动提交解析结果。
func isTextLikeExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".txt", ".md", ".log", ".csv", ".json":
		return true
	default:
		return false
	}
}

// splitTextIntoBlocks 把文本内容按行拆为原始块，过滤空行；置信度固定 1.0（passthrough 视为原文）。
func splitTextIntoBlocks(assetID, fileName, content string) []analysisdto.OCRRawBlockDTO {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	blocks := make([]analysisdto.OCRRawBlockDTO, 0, len(lines))
	for index, line := range lines {
		text := strings.TrimRight(line, " \t")
		if strings.TrimSpace(text) == "" {
			continue
		}
		metadata := map[string]any{"rowIndex": index + 1}
		if strings.TrimSpace(fileName) != "" {
			metadata["fileName"] = strings.TrimSpace(fileName)
		}
		blocks = append(blocks, analysisdto.OCRRawBlockDTO{
			Text:       text,
			Confidence: 1.0,
			BBox:       analysisdto.OCRBoundingBoxDTO{X: 0, Y: index * 24, Width: 800, Height: 24},
			LineIndex:  index,
			AssetID:    assetID,
			Metadata:   metadata,
		})
	}
	return blocks
}

func encodeWorkflowTestBlockText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", nil
	}
	if len([]byte(text)) <= workflowTestTextCompressThreshold {
		return text, nil
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte(text)); err != nil {
		_ = writer.Close()
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	encoded := workflowTestCompressedTextPrefix + base64.StdEncoding.EncodeToString(compressed.Bytes())
	if len([]byte(encoded)) > workflowTestTextStorageGuardLimit {
		return "", fmt.Errorf("structured json is still too large after compression (%d bytes > %d bytes guard limit)", len([]byte(encoded)), workflowTestTextStorageGuardLimit)
	}
	return encoded, nil
}

func decodeWorkflowTestBlockText(stored string) (string, error) {
	if !strings.HasPrefix(stored, workflowTestCompressedTextPrefix) {
		return stored, nil
	}
	payload := strings.TrimPrefix(stored, workflowTestCompressedTextPrefix)
	compressed, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return "", err
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
