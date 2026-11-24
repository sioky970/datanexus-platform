package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var workflowDatePattern = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

type workflowExecuteRequest struct {
	RequestID         string                  `json:"requestId"`
	WorkflowID        string                  `json:"workflowId"`
	WorkflowVersionID string                  `json:"workflowVersionId"`
	BusinessEntryID   string                  `json:"businessEntryId"`
	BusinessEntryCode string                  `json:"businessEntryCode"`
	BizModule         string                  `json:"bizModule"`
	RequestType       string                  `json:"requestType"`
	BizID             string                  `json:"bizId"`
	ShopID            string                  `json:"shopId"`
	Title             string                  `json:"title"`
	Prompt            string                  `json:"prompt"`
	FileIDs           []string                `json:"fileIds"`
	ContentBlocks     []aiProcessContentBlock `json:"contentBlocks"`
	Input             map[string]interface{}  `json:"input"`
}

type workflowDefinition struct {
	Nodes []workflowNodeDefinition `json:"nodes"`
	Edges []workflowEdgeDefinition `json:"edges,omitempty"`
}

type workflowNodeDefinition struct {
	Code   string                 `json:"code"`
	Type   string                 `json:"type"`
	Config map[string]interface{} `json:"config,omitempty"`
}

type workflowEdgeDefinition struct {
	FromNodeCode  string `json:"from"`
	ToNodeCode    string `json:"to"`
	ConditionExpr string `json:"conditionExpr,omitempty"`
}

type workflowNodeRunItem struct {
	ID             string                 `json:"id"`
	StepNo         int                    `json:"stepNo"`
	NodeCode       string                 `json:"nodeCode"`
	NodeType       string                 `json:"nodeType"`
	Status         string                 `json:"status"`
	InputJSON      map[string]interface{} `json:"inputJson"`
	OutputJSON     map[string]interface{} `json:"outputJson"`
	StartedAt      string                 `json:"startedAt"`
	FinishedAt     string                 `json:"finishedAt"`
	LatencyMS      int64                  `json:"latencyMs"`
	TokenUsageJSON map[string]interface{} `json:"tokenUsageJson"`
	CostAmount     string                 `json:"costAmount"`
	ErrorMessage   string                 `json:"errorMessage"`
}

type workflowRunDetail struct {
	ID                string                 `json:"id"`
	RequestID         string                 `json:"requestId"`
	BusinessEntryID   string                 `json:"businessEntryId"`
	BusinessEntryCode string                 `json:"businessEntryCode"`
	WorkflowID        string                 `json:"workflowId"`
	WorkflowName      string                 `json:"workflowName"`
	WorkflowVersionID string                 `json:"workflowVersionId"`
	VersionNo         string                 `json:"versionNo"`
	BizModule         string                 `json:"bizModule"`
	BizID             string                 `json:"bizId"`
	MerchantID        string                 `json:"merchantId"`
	ShopID            string                 `json:"shopId"`
	Status            string                 `json:"status"`
	InputJSON         map[string]interface{} `json:"inputJson"`
	OutputJSON        map[string]interface{} `json:"outputJson"`
	StartedAt         string                 `json:"startedAt"`
	FinishedAt        string                 `json:"finishedAt"`
	ErrorMessage      string                 `json:"errorMessage"`
	TotalTokens       int                    `json:"totalTokens"`
	TotalCost         string                 `json:"totalCost"`
	CreatedAt         string                 `json:"createdAt"`
	Nodes             []workflowNodeRunItem  `json:"nodes,omitempty"`
}

type workflowRunListItem struct {
	ID                string `json:"id"`
	BusinessEntryID   string `json:"businessEntryId"`
	BusinessEntryCode string `json:"businessEntryCode"`
	WorkflowID        string `json:"workflowId"`
	WorkflowName      string `json:"workflowName"`
	VersionNo         string `json:"versionNo"`
	BizModule         string `json:"bizModule"`
	BizID             string `json:"bizId"`
	MerchantID        string `json:"merchantId"`
	ShopID            string `json:"shopId"`
	Status            string `json:"status"`
	StartedAt         string `json:"startedAt"`
	FinishedAt        string `json:"finishedAt"`
	CreatedAt         string `json:"createdAt"`
}

type workflowVersionRuntimeTarget struct {
	WorkflowID     string
	WorkflowCode   string
	BizModule      string
	RequestType    string
	WorkflowName   string
	WorkflowStatus string
	VersionID      string
	VersionNo      string
	VersionStatus  string
	DefinitionJSON string
}

type workflowExecutionContext struct {
	RunID             string
	RequestID         string
	WorkflowID        string
	WorkflowName      string
	WorkflowVersionID string
	VersionNo         string
	MerchantUser      *merchantUser
	Request           workflowExecuteRequest
	Files             []aiProcessFileSnapshot
	Values            map[string]interface{}
}

type preparedWorkflowRun struct {
	RunDetail       *workflowRunDetail
	ExecutionCtx    *workflowExecutionContext
	Target          *workflowVersionRuntimeTarget
	Definition      *workflowDefinition
	NodeMap         map[string]workflowNodeDefinition
	EdgeMap         map[string][]workflowEdgeDefinition
	CurrentNodeCode string
	MaxSteps        int
	ProgressCh      chan WorkflowProgressEvent // 可选，nil 时不推送进度
}

type workflowNodeExecutionResult struct {
	Status       string
	Output       map[string]interface{}
	ErrorMessage string
	TokenUsage   map[string]interface{}
	CostAmount   string
}

func sanitizeWorkflowExecuteRequest(payload *workflowExecuteRequest) error {
	payload.WorkflowID = strings.TrimSpace(payload.WorkflowID)
	payload.WorkflowVersionID = strings.TrimSpace(payload.WorkflowVersionID)
	payload.BusinessEntryID = strings.TrimSpace(payload.BusinessEntryID)
	payload.BusinessEntryCode = strings.TrimSpace(payload.BusinessEntryCode)
	payload.BizModule = normalizeBizModule(payload.BizModule)
	payload.RequestType = strings.TrimSpace(payload.RequestType)
	payload.BizID = strings.TrimSpace(payload.BizID)
	payload.ShopID = strings.TrimSpace(payload.ShopID)
	payload.Title = strings.TrimSpace(payload.Title)
	payload.Prompt = strings.TrimSpace(payload.Prompt)
	payload.FileIDs = normalizeAttachmentIDs(payload.FileIDs)
	if payload.Input == nil {
		payload.Input = map[string]interface{}{}
	}
	if payload.WorkflowID == "" && payload.WorkflowVersionID == "" && (payload.BizModule == "" || payload.RequestType == "") {
		return &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "workflowId, workflowVersionId or workflow match fields are required"}
	}
	if payload.RequestID == "" {
		token, err := randomToken(10)
		if err != nil {
			return &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to create request id"}
		}
		payload.RequestID = "wfreq_" + token
	}
	return nil
}

func parseWorkflowDefinition(definitionJSON string) (*workflowDefinition, error) {
	definitionJSON = strings.TrimSpace(definitionJSON)
	if definitionJSON == "" {
		definitionJSON = `{"nodes":[{"code":"start","type":"start"},{"code":"end","type":"end"}]}`
	}
	var def workflowDefinition
	if err := json.Unmarshal([]byte(definitionJSON), &def); err != nil {
		return nil, err
	}
	if len(def.Nodes) == 0 {
		return nil, errors.New("workflow definition has no nodes")
	}
	nodeSet := make(map[string]struct{}, len(def.Nodes))
	for i := range def.Nodes {
		def.Nodes[i].Code = fallbackText(strings.TrimSpace(def.Nodes[i].Code), fmt.Sprintf("node_%d", i+1))
		def.Nodes[i].Type = strings.TrimSpace(def.Nodes[i].Type)
		if def.Nodes[i].Type == "" {
			return nil, fmt.Errorf("node %s missing type", def.Nodes[i].Code)
		}
		if def.Nodes[i].Config == nil {
			def.Nodes[i].Config = map[string]interface{}{}
		}
		if _, exists := nodeSet[def.Nodes[i].Code]; exists {
			return nil, fmt.Errorf("duplicated node code: %s", def.Nodes[i].Code)
		}
		nodeSet[def.Nodes[i].Code] = struct{}{}
	}
	if len(def.Edges) == 0 && len(def.Nodes) > 1 {
		def.Edges = make([]workflowEdgeDefinition, 0, len(def.Nodes)-1)
		for i := 0; i < len(def.Nodes)-1; i++ {
			def.Edges = append(def.Edges, workflowEdgeDefinition{
				FromNodeCode: def.Nodes[i].Code,
				ToNodeCode:   def.Nodes[i+1].Code,
			})
		}
	}
	for i := range def.Edges {
		def.Edges[i].FromNodeCode = strings.TrimSpace(def.Edges[i].FromNodeCode)
		def.Edges[i].ToNodeCode = strings.TrimSpace(def.Edges[i].ToNodeCode)
		def.Edges[i].ConditionExpr = strings.TrimSpace(def.Edges[i].ConditionExpr)
		if def.Edges[i].FromNodeCode == "" || def.Edges[i].ToNodeCode == "" {
			return nil, errors.New("workflow edge missing from or to")
		}
		if _, exists := nodeSet[def.Edges[i].FromNodeCode]; !exists {
			return nil, fmt.Errorf("workflow edge from unknown node: %s", def.Edges[i].FromNodeCode)
		}
		if _, exists := nodeSet[def.Edges[i].ToNodeCode]; !exists {
			return nil, fmt.Errorf("workflow edge to unknown node: %s", def.Edges[i].ToNodeCode)
		}
	}
	return &def, nil
}

func (a *app) resolveWorkflowRuntimeTarget(payload workflowExecuteRequest) (*workflowVersionRuntimeTarget, error) {
	query := `SELECT w.id, w.workflow_code, w.biz_module, w.request_type, w.workflow_name, w.status, v.id, v.version_no, v.status, v.definition_json
		FROM workflows w
		JOIN workflow_versions v ON v.workflow_id = w.id`
	args := []interface{}{}
	where := ""
	switch {
	case payload.WorkflowVersionID != "":
		where = " WHERE v.id = ? AND w.status <> '已删除'"
		args = append(args, payload.WorkflowVersionID)
	case payload.WorkflowID != "":
		where = " WHERE w.id = ? AND v.status = 'published' AND w.status <> '已删除'"
		args = append(args, payload.WorkflowID)
	case payload.BizModule != "" && payload.RequestType != "":
		where = " WHERE w.biz_module = ? AND w.request_type = ? AND v.status = 'published' AND w.status <> '已删除'"
		args = append(args, payload.BizModule, payload.RequestType)
	default:
		return nil, sql.ErrNoRows
	}
	query += where + " ORDER BY w.match_priority DESC, v.created_at DESC LIMIT 1"
	var item workflowVersionRuntimeTarget
	err := a.db.QueryRow(query, args...).Scan(
		&item.WorkflowID, &item.WorkflowCode, &item.BizModule, &item.RequestType, &item.WorkflowName, &item.WorkflowStatus, &item.VersionID, &item.VersionNo, &item.VersionStatus, &item.DefinitionJSON,
	)
	if err != nil {
		return nil, err
	}
	if payload.WorkflowVersionID != "" && item.VersionStatus != "published" {
		return nil, fmt.Errorf("workflow version is not published")
	}
	return &item, nil
}

func (a *app) getWorkflowVersionRuntimeTargetByID(versionID string, allowNonPublished bool) (*workflowVersionRuntimeTarget, error) {
	var item workflowVersionRuntimeTarget
	err := a.db.QueryRow(`SELECT w.id, w.workflow_code, w.biz_module, w.request_type, w.workflow_name, w.status, v.id, v.version_no, v.status, v.definition_json
		FROM workflows w
		JOIN workflow_versions v ON v.workflow_id = w.id
		WHERE v.id = ? AND w.status <> '已删除'
		LIMIT 1`, versionID).
		Scan(&item.WorkflowID, &item.WorkflowCode, &item.BizModule, &item.RequestType, &item.WorkflowName, &item.WorkflowStatus, &item.VersionID, &item.VersionNo, &item.VersionStatus, &item.DefinitionJSON)
	if err != nil {
		return nil, err
	}
	if !allowNonPublished && item.VersionStatus != "published" {
		return nil, fmt.Errorf("workflow version is not published")
	}
	return &item, nil
}

func buildWorkflowInitialInput(payload workflowExecuteRequest, user *merchantUser, files []aiProcessFileSnapshot) map[string]interface{} {
	contentBlocks := make([]map[string]interface{}, 0, len(payload.ContentBlocks))
	for _, block := range payload.ContentBlocks {
		contentBlocks = append(contentBlocks, map[string]interface{}{
			"name":    block.Name,
			"content": block.Content,
		})
	}
	return map[string]interface{}{
		"title":             payload.Title,
		"prompt":            payload.Prompt,
		"businessEntryId":   payload.BusinessEntryID,
		"businessEntryCode": payload.BusinessEntryCode,
		"bizModule":         payload.BizModule,
		"requestType":       payload.RequestType,
		"bizId":             payload.BizID,
		"shopId":            payload.ShopID,
		"merchantId":        user.MerchantID,
		"merchantName":      user.MerchantName,
		"userId":            user.ID,
		"userRole":          user.RoleCode,
		"contentBlocks":     contentBlocks,
		"fileIds":           payload.FileIDs,
		"input":             payload.Input,
		"files":             files,
	}
}

func cloneMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return map[string]interface{}{}
	}
	data, err := json.Marshal(source)
	if err != nil {
		out := make(map[string]interface{}, len(source))
		for k, v := range source {
			out[k] = v
		}
		return out
	}
	var out map[string]interface{}
	if err := json.Unmarshal(data, &out); err != nil {
		out = make(map[string]interface{}, len(source))
		for k, v := range source {
			out[k] = v
		}
	}
	return out
}

func flattenTextBlocks(blocks []aiProcessContentBlock) string {
	lines := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if strings.TrimSpace(block.Content) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", fallbackText(block.Name, "content"), strings.TrimSpace(block.Content)))
	}
	return strings.Join(lines, "\n")
}

func snapshotToMaps(files []aiProcessFileSnapshot) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(files))
	for _, file := range files {
		out = append(out, map[string]interface{}{
			"fileId":           file.FileID,
			"fileName":         file.FileName,
			"mimeType":         file.MimeType,
			"fileSize":         file.FileSize,
			"extractionStatus": file.ExtractionStatus,
			"extractedText":    file.ExtractedText,
		})
	}
	return out
}

func summarizeText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "..."
}

func buildWorkflowScopeCondition(merchantID, shopID, merchantColumn, shopColumn string) (string, []interface{}) {
	args := []interface{}{merchantID}
	condition := merchantColumn + " = ?"
	if strings.TrimSpace(shopID) != "" {
		condition += " AND " + shopColumn + " = ?"
		args = append(args, strings.TrimSpace(shopID))
	}
	return condition, args
}

func (a *app) loadWorkflowTicketContext(ticketID string, user *merchantUser) (map[string]interface{}, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return map[string]interface{}{
			"ticketSummary": "未提供工单 bizId，无法装载工单上下文。",
			"ticketContext": map[string]interface{}{},
		}, nil
	}

	var (
		merchantID    string
		creatorUserID string
		ticketNo      string
		title         string
		merchantName  string
		priority      string
		status        string
		assigneeName  string
		description   string
		createdAt     time.Time
		updatedAt     time.Time
	)
	err := a.db.QueryRow(`SELECT merchant_id, creator_user_id, ticket_no, title, merchant_name, priority, status, assignee_name, description, created_at, updated_at
		FROM tickets WHERE id = ? LIMIT 1`, ticketID).
		Scan(&merchantID, &creatorUserID, &ticketNo, &title, &merchantName, &priority, &status, &assigneeName, &description, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return map[string]interface{}{
			"ticketSummary": fmt.Sprintf("未找到工单 %s。", ticketID),
			"ticketContext": map[string]interface{}{"ticketId": ticketID},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if merchantID != user.MerchantID {
		return nil, fmt.Errorf("ticket %s does not belong to current merchant", ticketID)
	}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" && creatorUserID != user.ID {
		return nil, fmt.Errorf("ticket %s is not accessible for current user", ticketID)
	}

	messageRows, err := a.db.Query(`SELECT sender_type, sender_name, message_type, content, created_at
		FROM ticket_messages
		WHERE ticket_id = ? AND is_public = 1
		ORDER BY created_at DESC
		LIMIT 5`, ticketID)
	if err != nil {
		return nil, err
	}
	defer messageRows.Close()

	recentMessages := make([]map[string]interface{}, 0)
	for messageRows.Next() {
		var (
			senderType  string
			senderName  string
			messageType string
			content     string
			messageAt   time.Time
		)
		if err := messageRows.Scan(&senderType, &senderName, &messageType, &content, &messageAt); err != nil {
			return nil, err
		}
		recentMessages = append(recentMessages, map[string]interface{}{
			"senderType":  senderType,
			"senderName":  senderName,
			"messageType": messageType,
			"content":     summarizeText(content, 200),
			"createdAt":   messageAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}

	statusRows, err := a.db.Query(`SELECT from_status, to_status, operator_name, reason, created_at
		FROM ticket_status_logs
		WHERE ticket_id = ?
		ORDER BY created_at DESC
		LIMIT 5`, ticketID)
	if err != nil {
		return nil, err
	}
	defer statusRows.Close()

	recentStatusLogs := make([]map[string]interface{}, 0)
	for statusRows.Next() {
		var (
			fromStatus string
			toStatus   string
			operator   string
			reason     string
			logAt      time.Time
		)
		if err := statusRows.Scan(&fromStatus, &toStatus, &operator, &reason, &logAt); err != nil {
			return nil, err
		}
		recentStatusLogs = append(recentStatusLogs, map[string]interface{}{
			"fromStatus": fromStatus,
			"toStatus":   toStatus,
			"operator":   operator,
			"reason":     summarizeText(reason, 120),
			"createdAt":  logAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}

	context := map[string]interface{}{
		"ticketId":           ticketID,
		"ticketNo":           ticketNo,
		"title":              title,
		"merchantName":       merchantName,
		"priority":           priority,
		"status":             status,
		"assigneeName":       assigneeName,
		"description":        description,
		"createdAt":          createdAt.UTC().Format("2006-01-02 15:04:05"),
		"updatedAt":          updatedAt.UTC().Format("2006-01-02 15:04:05"),
		"recentMessages":     recentMessages,
		"recentStatusLogs":   recentStatusLogs,
		"publicMessageCount": len(recentMessages),
	}
	return map[string]interface{}{
		"ticketContext": context,
		"ticketSummary": fmt.Sprintf("工单 %s《%s》当前状态为 %s，优先级 %s，最近公开消息 %d 条。", ticketNo, title, status, priority, len(recentMessages)),
	}, nil
}

func (a *app) loadWorkflowShopData(execCtx *workflowExecutionContext) (map[string]interface{}, error) {
	condition, args := buildWorkflowScopeCondition(execCtx.MerchantUser.MerchantID, execCtx.Request.ShopID, "merchant_id", "shop_id")

	var totalRuns, successRuns, failedRuns int
	runArgs := append([]interface{}{}, args...)
	err := a.db.QueryRow(fmt.Sprintf(`SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN status = 'succeeded' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0)
		FROM workflow_runs
		WHERE %s AND created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)`, condition), runArgs...).
		Scan(&totalRuns, &successRuns, &failedRuns)
	if err != nil {
		return nil, err
	}

	var processingJobs, finishedJobs int
	jobArgs := append([]interface{}{}, args...)
	err = a.db.QueryRow(fmt.Sprintf(`SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN status = 'succeeded' THEN 1 ELSE 0 END), 0)
		FROM ai_processing_jobs
		WHERE %s AND created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)`, condition), jobArgs...).
		Scan(&processingJobs, &finishedJobs)
	if err != nil {
		return nil, err
	}

	var openTickets, highPriorityTickets int
	err = a.db.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN priority = '高' AND status NOT IN ('已解决', '已关闭') THEN 1 ELSE 0 END), 0)
		FROM tickets
		WHERE merchant_id = ? AND status NOT IN ('已解决', '已关闭')`, execCtx.MerchantUser.MerchantID).
		Scan(&openTickets, &highPriorityTickets)
	if err != nil {
		return nil, err
	}

	recentRunRows, err := a.db.Query(fmt.Sprintf(`SELECT r.id, w.workflow_name, r.status, r.biz_module, r.created_at
		FROM workflow_runs r
		JOIN workflows w ON w.id = r.workflow_id
		WHERE %s
		ORDER BY r.created_at DESC
		LIMIT 5`, condition), args...)
	if err != nil {
		return nil, err
	}
	defer recentRunRows.Close()

	recentRuns := make([]map[string]interface{}, 0)
	for recentRunRows.Next() {
		var (
			runID        string
			workflowName string
			status       string
			bizModule    string
			createdAt    time.Time
		)
		if err := recentRunRows.Scan(&runID, &workflowName, &status, &bizModule, &createdAt); err != nil {
			return nil, err
		}
		recentRuns = append(recentRuns, map[string]interface{}{
			"runId":        runID,
			"workflowName": workflowName,
			"status":       status,
			"bizModule":    bizModule,
			"createdAt":    createdAt.UTC().Format("2006-01-02 15:04:05"),
		})
	}

	scope := "merchant"
	scopeLabel := "商户"
	if strings.TrimSpace(execCtx.Request.ShopID) != "" {
		scope = "shop"
		scopeLabel = "店铺"
	}
	shopData := map[string]interface{}{
		"scope":               scope,
		"scopeLabel":          scopeLabel,
		"merchantId":          execCtx.MerchantUser.MerchantID,
		"merchantName":        execCtx.MerchantUser.MerchantName,
		"shopId":              fallbackText(execCtx.Request.ShopID, "default-shop"),
		"workflowRunCount30d": totalRuns,
		"workflowSuccess30d":  successRuns,
		"workflowFailed30d":   failedRuns,
		"aiJobCount30d":       processingJobs,
		"aiJobSuccess30d":     finishedJobs,
		"openTicketCount":     openTickets,
		"highPriorityTickets": highPriorityTickets,
		"recentRuns":          recentRuns,
		"dataSource":          "workflow_runtime_db",
	}
	return map[string]interface{}{
		"shopData":    shopData,
		"shopSummary": fmt.Sprintf("%s上下文已从数据库装载：近30天工作流 %d 次，失败 %d 次，AI 加工 %d 次，当前未关闭工单 %d 条。", scopeLabel, totalRuns, failedRuns, processingJobs, openTickets),
	}, nil
}

func extractWorkflowHistoryText(payload map[string]interface{}) string {
	candidates := []string{
		toStringLoose(payload["finalOutput"]),
		toStringLoose(payload["historyText"]),
		toStringLoose(payload["text"]),
		toStringLoose(payload["summary"]),
	}
	for _, item := range candidates {
		if strings.TrimSpace(item) != "" && item != "{}" {
			return summarizeText(item, 240)
		}
	}
	if finalOutput, ok := payload["finalOutput"].(map[string]interface{}); ok {
		return extractWorkflowHistoryText(finalOutput)
	}
	if lastOutput, ok := payload["lastOutput"].(map[string]interface{}); ok {
		return extractWorkflowHistoryText(lastOutput)
	}
	return summarizeText(toStringLoose(payload), 240)
}

func parseJSONObjectText(raw string) map[string]interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]interface{}{}
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return map[string]interface{}{}
	}
	return payload
}

func appendWorkflowHistoryText(lines []string, createdAt, source, summary string) []string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return lines
	}
	return append(lines, fmt.Sprintf("%s [%s] %s", createdAt, source, summary))
}

func (a *app) loadWorkflowReportHistory(execCtx *workflowExecutionContext) (map[string]interface{}, error) {
	condition, args := buildWorkflowScopeCondition(execCtx.MerchantUser.MerchantID, execCtx.Request.ShopID, "merchant_id", "shop_id")
	if strings.TrimSpace(execCtx.Request.BizModule) != "" {
		condition += " AND biz_module = ?"
		args = append(args, strings.TrimSpace(execCtx.Request.BizModule))
	}

	type historyEntry struct {
		CreatedAt time.Time
		Item      map[string]interface{}
		TextLine  string
	}
	historyEntries := make([]historyEntry, 0, 10)

	workflowRows, err := a.db.Query(fmt.Sprintf(`SELECT id, workflow_id, workflow_version_id, biz_id, status, output_json, created_at
		FROM workflow_runs
		WHERE %s AND status = 'succeeded'
		ORDER BY created_at DESC
		LIMIT 6`, condition), args...)
	if err != nil {
		return nil, err
	}
	defer workflowRows.Close()

	for workflowRows.Next() {
		var (
			runID             string
			workflowID        string
			workflowVersionID string
			bizID             string
			status            string
			outputJSON        string
			createdAt         time.Time
		)
		if err := workflowRows.Scan(&runID, &workflowID, &workflowVersionID, &bizID, &status, &outputJSON, &createdAt); err != nil {
			return nil, err
		}
		payload := parseJSONObjectText(outputJSON)
		summary := extractWorkflowHistoryText(payload)
		historyEntries = append(historyEntries, historyEntry{
			CreatedAt: createdAt,
			Item: map[string]interface{}{
				"sourceType":        "workflow_run",
				"sourceLabel":       "工作流运行",
				"runId":             runID,
				"workflowId":        workflowID,
				"workflowVersionId": workflowVersionID,
				"bizId":             bizID,
				"status":            status,
				"createdAt":         createdAt.UTC().Format("2006-01-02 15:04:05"),
				"summary":           summary,
				"output":            payload,
			},
			TextLine: fmt.Sprintf("%s [工作流运行] %s", createdAt.UTC().Format("2006-01-02 15:04"), summary),
		})
	}

	jobRows, err := a.db.Query(fmt.Sprintf(`SELECT id, request_id, job_name, biz_id, status, final_output_json, created_at
		FROM ai_processing_jobs
		WHERE %s AND status = 'succeeded'
		ORDER BY created_at DESC
		LIMIT 6`, condition), args...)
	if err != nil {
		return nil, err
	}
	defer jobRows.Close()

	for jobRows.Next() {
		var (
			jobID           string
			requestID       string
			jobName         string
			bizID           string
			status          string
			finalOutputJSON string
			createdAt       time.Time
		)
		if err := jobRows.Scan(&jobID, &requestID, &jobName, &bizID, &status, &finalOutputJSON, &createdAt); err != nil {
			return nil, err
		}
		payload := parseJSONObjectText(finalOutputJSON)
		summary := extractWorkflowHistoryText(payload)
		historyEntries = append(historyEntries, historyEntry{
			CreatedAt: createdAt,
			Item: map[string]interface{}{
				"sourceType":  "ai_processing_job",
				"sourceLabel": "AI加工任务",
				"jobId":       jobID,
				"requestId":   requestID,
				"jobName":     jobName,
				"bizId":       bizID,
				"status":      status,
				"createdAt":   createdAt.UTC().Format("2006-01-02 15:04:05"),
				"summary":     summary,
				"finalOutput": payload,
			},
			TextLine: fmt.Sprintf("%s [AI加工任务] %s", createdAt.UTC().Format("2006-01-02 15:04"), summary),
		})
	}

	sort.Slice(historyEntries, func(i, j int) bool {
		return historyEntries[i].CreatedAt.After(historyEntries[j].CreatedAt)
	})
	if len(historyEntries) > 8 {
		historyEntries = historyEntries[:8]
	}

	reportHistory := make([]map[string]interface{}, 0, len(historyEntries))
	historyLines := make([]string, 0, len(historyEntries))
	for _, entry := range historyEntries {
		reportHistory = append(reportHistory, entry.Item)
		historyLines = appendWorkflowHistoryText(historyLines, entry.CreatedAt.UTC().Format("2006-01-02 15:04"), toStringLoose(entry.Item["sourceLabel"]), toStringLoose(entry.Item["summary"]))
	}

	historyText := "暂无历史报告结果。"
	if len(historyLines) > 0 {
		historyText = strings.Join(historyLines, "\n")
	}
	return map[string]interface{}{
		"reportHistory":      reportHistory,
		"reportHistoryCount": len(reportHistory),
		"historyText":        historyText,
	}, nil
}

func defaultWorkflowFactType(bizModule string) string {
	switch strings.TrimSpace(bizModule) {
	case "ad_analysis":
		return "ad_daily_fact"
	case "keyword_analysis":
		return "keyword_daily_fact"
	case "sku_analysis":
		return "sku_daily_fact"
	case "review_analysis":
		return "review_daily_fact"
	default:
		return "shop_daily_fact"
	}
}

func buildCuratedFactSummary(metric map[string]interface{}) string {
	parts := make([]string, 0, 6)
	appendMetric := func(label string, keys ...string) {
		for _, key := range keys {
			if value, ok := metric[key]; ok {
				parts = append(parts, fmt.Sprintf("%s=%v", label, value))
				return
			}
		}
	}
	appendMetric("成交金额", "成交金额", "sales_amount")
	appendMetric("成交单量", "成交单量", "order_count")
	appendMetric("商品浏览量", "商品浏览量", "click_count")
	appendMetric("商品访客数", "商品访客数", "impression_count")
	appendMetric("转化率", "成交转化率", "下单转化率", "ctr")
	appendMetric("曝光次数", "曝光次数", "impressions", "曝光量")
	appendMetric("点击次数", "点击次数", "clicks", "点击量")
	appendMetric("排名", "商品排名", "排名", "rank", "position")
	appendMetric("关键词", "关键词", "搜索词", "商品词", "keyword")
	if len(parts) == 0 {
		return summarizeText(toStringLoose(metric), 120)
	}
	if len(parts) > 6 {
		parts = parts[:6]
	}
	return strings.Join(parts, "，")
}

func workflowPlanDays(execCtx *workflowExecutionContext, node workflowNodeDefinition) int {
	if value, ok := workflowNumber(node.Config["planDays"]); ok {
		if days := int(value); days > 0 {
			if days > 90 {
				return 90
			}
			return days
		}
	}
	if value, ok := workflowNumber(execCtx.Request.Input["planDays"]); ok {
		if days := int(value); days > 0 {
			if days > 90 {
				return 90
			}
			return days
		}
	}
	return 30
}

func workflowMap(value interface{}) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{}
	}
	if item, ok := value.(map[string]interface{}); ok {
		return item
	}
	return map[string]interface{}{}
}

func workflowMapSlice(value interface{}) []map[string]interface{} {
	if value == nil {
		return []map[string]interface{}{}
	}
	switch typed := value.(type) {
	case []map[string]interface{}:
		return typed
	case []interface{}:
		items := make([]map[string]interface{}, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(map[string]interface{}); ok {
				items = append(items, mapped)
			}
		}
		return items
	default:
		return []map[string]interface{}{}
	}
}

func workflowFindOutputWithKey(execCtx *workflowExecutionContext, key string) map[string]interface{} {
	if value, ok := execCtx.Values[key]; ok {
		if output, ok := value.(map[string]interface{}); ok {
			return output
		}
	}
	for _, value := range execCtx.Values {
		if output, ok := value.(map[string]interface{}); ok {
			if _, exists := output[key]; exists {
				return output
			}
		}
	}
	return map[string]interface{}{}
}

func inferMonthlyFactCategory(item map[string]interface{}) string {
	factType := strings.TrimSpace(toStringLoose(item["factType"]))
	dimension := workflowMap(item["dimension"])
	metric := workflowMap(item["metric"])
	switch {
	case strings.Contains(factType, "ad"):
		return "ad"
	case strings.Contains(factType, "campaign"), strings.TrimSpace(toStringLoose(dimension["campaign_name"])) != "":
		return "campaign"
	case strings.Contains(factType, "shop"), strings.Contains(factType, "order"):
		return "order"
	}
	if _, ok := metric["ad_cost"]; ok {
		return "ad"
	}
	if _, ok := metric["sales_amount"]; ok {
		return "order"
	}
	return "other"
}

func normalizeWorkflowFactItem(item map[string]interface{}) map[string]interface{} {
	metric := workflowMap(item["metric"])
	dimension := workflowMap(item["dimension"])
	factDate := strings.TrimSpace(toStringLoose(item["factDate"]))
	if factDate == "" {
		factDate = parseTimeLoose(toStringLoose(item["createdAt"])).UTC().Format("2006-01-02")
	}
	normalized := map[string]interface{}{
		"id":           strings.TrimSpace(toStringLoose(item["id"])),
		"jobId":        strings.TrimSpace(toStringLoose(item["jobId"])),
		"factType":     fallbackText(strings.TrimSpace(toStringLoose(item["factType"])), "unknown_fact"),
		"factDate":     factDate,
		"shopId":       strings.TrimSpace(toStringLoose(item["shopId"])),
		"merchantId":   strings.TrimSpace(toStringLoose(item["merchantId"])),
		"dimension":    dimension,
		"metric":       metric,
		"qualityScore": int(workflowMustNumber(item["qualityScore"])),
		"sourceRef":    strings.TrimSpace(toStringLoose(item["sourceRef"])),
		"sourceKind":   inferMonthlyFactCategory(item),
	}
	if normalized["id"] == "" {
		normalized["id"] = fmt.Sprintf("%s|%s|%s", normalized["factType"], normalized["factDate"], normalized["sourceRef"])
	}
	return normalized
}

func workflowMustNumber(value interface{}) float64 {
	if number, ok := workflowNumber(value); ok {
		return number
	}
	return 0
}

func workflowMustBool(value interface{}) bool {
	if value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.ToLower(v) == "true" || v == "1"
	case float64:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	}
	return false
}

// metricNumber 从 metrics map 中按优先顺序尝试多个键名读取数值
// 支持百分比字符串（如 "8.62%"）
func metricNumber(metric map[string]interface{}, keys ...string) float64 {
	for _, key := range keys {
		if value, exists := metric[key]; exists {
			if number, ok := workflowNumber(value); ok {
				return number
			}
			if str, ok := value.(string); ok {
				str = strings.TrimSpace(str)
				if strings.HasSuffix(str, "%") {
					if number, err := strconv.ParseFloat(strings.TrimSuffix(str, "%"), 64); err == nil {
						return number
					}
				}
			}
		}
	}
	return 0
}

func collectWorkflowFactInputs(execCtx *workflowExecutionContext) []map[string]interface{} {
	seen := map[string]struct{}{}
	items := make([]map[string]interface{}, 0)
	appendItems := func(list []map[string]interface{}) {
		for _, raw := range list {
			normalized := normalizeWorkflowFactItem(raw)
			key := strings.TrimSpace(toStringLoose(normalized["id"]))
			if key == "" {
				key = fmt.Sprintf("%s|%s|%s", normalized["factType"], normalized["factDate"], normalized["sourceRef"])
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, normalized)
		}
	}
	for _, value := range execCtx.Values {
		if output, ok := value.(map[string]interface{}); ok {
			appendItems(workflowMapSlice(output["normalizedFacts"]))
			appendItems(workflowMapSlice(output["curatedFacts"]))
			appendItems(workflowMapSlice(output["collectTaskFacts"]))
		}
	}
	sort.Slice(items, func(i, j int) bool {
		left := strings.TrimSpace(toStringLoose(items[i]["factDate"]))
		right := strings.TrimSpace(toStringLoose(items[j]["factDate"]))
		if left == right {
			return strings.TrimSpace(toStringLoose(items[i]["id"])) < strings.TrimSpace(toStringLoose(items[j]["id"]))
		}
		return left < right
	})
	return items
}

func (a *app) validateMonthlyWorkflowInput(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planDays := workflowPlanDays(execCtx, node)
	missingRequired := make([]string, 0)
	warnings := make([]string, 0)
	shopIDMissing := strings.TrimSpace(execCtx.Request.ShopID) == ""
	isAdminTest := strings.EqualFold(strings.TrimSpace(execCtx.Request.RequestType), "admin_workflow_test")
	if shopIDMissing && !isAdminTest {
		missingRequired = append(missingRequired, "shopId")
	} else if shopIDMissing {
		warnings = append(warnings, "管理后台工作流测试运行未提供 shopId，已自动放行校验。")
	}
	if planDays <= 0 {
		missingRequired = append(missingRequired, "planDays")
	}

	sourcePayloadCount := 0
	if len(execCtx.Request.FileIDs) > 0 {
		sourcePayloadCount += len(execCtx.Request.FileIDs)
	}
	if len(execCtx.Files) > 0 {
		sourcePayloadCount += len(execCtx.Files)
	}
	collectTaskOutput := workflowFindOutputWithKey(execCtx, "collectTask")
	if len(collectTaskOutput) > 0 {
		sourcePayloadCount += int(workflowMustNumber(workflowMap(collectTaskOutput["collectTaskStats"])["factCount"]))
		// flow_daily 等每日店铺数据已装载时视为有源数据（即使精简事实 factList 为空）
		if hd, ok := workflowMap(collectTaskOutput["collectTaskStats"])["hasData"].(bool); ok && hd {
			sourcePayloadCount++
		}
	}
	curatedOutput := workflowFindOutputWithKey(execCtx, "curatedFacts")
	if len(curatedOutput) > 0 {
		sourcePayloadCount += len(workflowMapSlice(curatedOutput["curatedFacts"]))
	}
	if sourcePayloadCount == 0 {
		missingRequired = append(missingRequired, "sourceData")
	}

	collectTaskFacts := workflowMapSlice(collectTaskOutput["collectTaskFacts"])
	curatedFacts := workflowMapSlice(curatedOutput["curatedFacts"])
	if len(collectTaskFacts)+len(curatedFacts) == 0 {
		warnings = append(warnings, "当前尚未装载精简事实，将在后续节点中尽量从上传上下文降级推断。")
	}
	if len(missingRequired) > 0 {
		return nil, fmt.Errorf("workflow input validation failed: missing %s", strings.Join(missingRequired, ", "))
	}
	return map[string]interface{}{
		"valid":           true,
		"planDays":        planDays,
		"missingRequired": missingRequired,
		"warnings":        warnings,
		"summary":         fmt.Sprintf("输入校验通过，计划周期 %d 天，已识别 %d 份源数据。", planDays, sourcePayloadCount),
	}, nil
}

func (a *app) executeMonthlyDataCurator(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planDays := workflowPlanDays(execCtx, node)
	facts := collectWorkflowFactInputs(execCtx)
	if len(facts) == 0 {
		return map[string]interface{}{
			"normalizedFacts":  []map[string]interface{}{},
			"dataCoverage":     map[string]interface{}{"orderDays": 0, "adDays": 0, "campaignDays": 0},
			"missingDataFlags": []string{"missing_order_data", "missing_ad_data", "missing_campaign_data"},
			"summary":          "未读取到可用于经营规划的精简事实，后续节点将进入空数据降级模式。",
		}, nil
	}

	orderDays := map[string]struct{}{}
	adDays := map[string]struct{}{}
	campaignDays := map[string]struct{}{}
	missingFlags := make([]string, 0, 3)
	metricSummary := map[string]float64{}
	normalizedFacts := make([]map[string]interface{}, 0, len(facts))
	for _, item := range facts {
		factDate := strings.TrimSpace(toStringLoose(item["factDate"]))
		switch inferMonthlyFactCategory(item) {
		case "order":
			orderDays[factDate] = struct{}{}
		case "ad":
			adDays[factDate] = struct{}{}
		case "campaign":
			campaignDays[factDate] = struct{}{}
		}
		for key, value := range workflowMap(item["metric"]) {
			if number, ok := workflowNumber(value); ok {
				metricSummary[key] += number
			}
		}
		normalizedFacts = append(normalizedFacts, item)
	}

	if len(orderDays) == 0 {
		missingFlags = append(missingFlags, "missing_order_data")
	}
	if len(adDays) == 0 {
		missingFlags = append(missingFlags, "missing_ad_data")
	}
	if len(campaignDays) == 0 {
		missingFlags = append(missingFlags, "missing_campaign_data")
	}

	return map[string]interface{}{
		"normalizedFacts":      normalizedFacts,
		"normalizedFactsCount": len(normalizedFacts),
		"dataCoverage": map[string]interface{}{
			"orderDays":    len(orderDays),
			"adDays":       len(adDays),
			"campaignDays": len(campaignDays),
			"planDays":     planDays,
		},
		"missingDataFlags": missingFlags,
		"metricSummary":    metricSummary,
		"summary":          fmt.Sprintf("已完成经营数据标准化，共保留 %d 条有效事实记录；订单覆盖 %d 天，广告覆盖 %d 天，营销活动覆盖 %d 天。", len(normalizedFacts), len(orderDays), len(adDays), len(campaignDays)),
	}, nil
}

func buildTrendSummaryDirection(delta float64) string {
	switch {
	case delta >= 0.15:
		return "up"
	case delta <= -0.15:
		return "down"
	default:
		return "flat"
	}
}

func clampTrendScore(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func (a *app) executeMonthlyTrendScorer(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	curatorOutput := workflowFindOutputWithKey(execCtx, "normalizedFacts")
	facts := workflowMapSlice(curatorOutput["normalizedFacts"])
	if len(facts) == 0 {
		facts = collectWorkflowFactInputs(execCtx)
	}
	if len(facts) == 0 {
		return map[string]interface{}{
			"trendScore":        0,
			"trendDirection":    "unknown",
			"trendSeries":       []map[string]interface{}{},
			"revenueCurve":      []map[string]interface{}{},
			"riskPoints":        []map[string]interface{}{},
			"opportunityPoints": []map[string]interface{}{},
			"summary":           "暂无可用于趋势评分的经营事实数据。",
		}, nil
	}

	type dailyMetric struct {
		SalesAmount     float64
		OrderCount      float64
		AdCost          float64
		ClickCount      float64
		ImpressionCount float64
		SourceKinds     map[string]struct{}
	}
	daily := map[string]*dailyMetric{}
	for _, item := range facts {
		date := strings.TrimSpace(toStringLoose(item["factDate"]))
		if date == "" {
			continue
		}
		entry, ok := daily[date]
		if !ok {
			entry = &dailyMetric{SourceKinds: map[string]struct{}{}}
			daily[date] = entry
		}
		metric := workflowMap(item["metric"])
		entry.SalesAmount += metricNumber(metric, "成交金额", "sales_amount")
		entry.OrderCount += metricNumber(metric, "成交单量", "order_count")
		entry.AdCost += metricNumber(metric, "ad_cost")
		entry.ClickCount += metricNumber(metric, "商品浏览量", "click_count")
		entry.ImpressionCount += metricNumber(metric, "商品访客数", "店铺访客数", "impression_count")
		entry.SourceKinds[inferMonthlyFactCategory(item)] = struct{}{}
	}

	dates := make([]string, 0, len(daily))
	for date := range daily {
		dates = append(dates, date)
	}
	sort.Strings(dates)

	trendSeries := make([]map[string]interface{}, 0, len(dates))
	revenueCurve := make([]map[string]interface{}, 0, len(dates))
	totalSales := 0.0
	totalAdCost := 0.0
	totalOrders := 0.0
	for _, date := range dates {
		entry := daily[date]
		roi := 0.0
		if entry.AdCost > 0 {
			roi = entry.SalesAmount / entry.AdCost
		}
		ctr := 0.0
		if entry.ImpressionCount > 0 {
			ctr = entry.ClickCount / entry.ImpressionCount
		}
		score := 50.0
		if entry.SalesAmount > 0 {
			score += 15
		}
		if roi >= 2 {
			score += 15
		} else if roi >= 1 {
			score += 8
		} else if entry.AdCost > 0 {
			score -= 8
		}
		if ctr >= 0.03 {
			score += 8
		} else if entry.ImpressionCount > 0 && ctr < 0.01 {
			score -= 6
		}
		score = clampTrendScore(score)
		trendSeries = append(trendSeries, map[string]interface{}{
			"date":            date,
			"salesAmount":     entry.SalesAmount,
			"orderCount":      entry.OrderCount,
			"adCost":          entry.AdCost,
			"clickCount":      entry.ClickCount,
			"impressionCount": entry.ImpressionCount,
			"roi":             roi,
			"ctr":             ctr,
			"score":           score,
		})
		revenueCurve = append(revenueCurve, map[string]interface{}{
			"date":        date,
			"revenue":     entry.SalesAmount,
			"score":       score,
			"sourceKinds": len(entry.SourceKinds),
		})
		totalSales += entry.SalesAmount
		totalAdCost += entry.AdCost
		totalOrders += entry.OrderCount
	}

	window := 7
	if value, ok := workflowNumber(node.Config["trendWindowDays"]); ok && int(value) > 0 {
		window = int(value)
	}
	if len(trendSeries) < window {
		window = len(trendSeries)
	}
	lastSales := 0.0
	lastOrders := 0.0
	prevSales := 0.0
	prevOrders := 0.0
	for i := len(trendSeries) - window; i < len(trendSeries); i++ {
		if i >= 0 {
			lastSales += workflowMustNumber(trendSeries[i]["salesAmount"])
			lastOrders += workflowMustNumber(trendSeries[i]["orderCount"])
		}
	}
	for i := len(trendSeries) - (2 * window); i < len(trendSeries)-window; i++ {
		if i >= 0 {
			prevSales += workflowMustNumber(trendSeries[i]["salesAmount"])
			prevOrders += workflowMustNumber(trendSeries[i]["orderCount"])
		}
	}
	salesDelta := 0.0
	if prevSales > 0 {
		salesDelta = (lastSales - prevSales) / prevSales
	}
	orderDelta := 0.0
	if prevOrders > 0 {
		orderDelta = (lastOrders - prevOrders) / prevOrders
	}
	avgROI := 0.0
	if totalAdCost > 0 {
		avgROI = totalSales / totalAdCost
	}
	scoreBase := 55.0
	scoreBase += salesDelta * 25
	scoreBase += orderDelta * 10
	if avgROI >= 2 {
		scoreBase += 10
	} else if avgROI >= 1 {
		scoreBase += 5
	} else if totalAdCost > 0 {
		scoreBase -= 8
	}
	trendScore := clampTrendScore(scoreBase)
	trendDirection := buildTrendSummaryDirection(salesDelta)

	riskPoints := make([]map[string]interface{}, 0)
	opportunityPoints := make([]map[string]interface{}, 0)
	if salesDelta <= -0.15 {
		riskPoints = append(riskPoints, map[string]interface{}{
			"type":     "sales_decline",
			"severity": "high",
			"reason":   fmt.Sprintf("近 %d 天销售额较前一周期下降 %.1f%%。", window, -salesDelta*100),
		})
	}
	if totalAdCost > 0 && avgROI < 1 {
		riskPoints = append(riskPoints, map[string]interface{}{
			"type":     "ad_roi_low",
			"severity": "medium",
			"reason":   fmt.Sprintf("广告投放整体 ROI 仅 %.2f，存在保利润压力。", avgROI),
		})
	}
	if salesDelta >= 0.10 {
		opportunityPoints = append(opportunityPoints, map[string]interface{}{
			"type":     "sales_growth",
			"priority": "high",
			"reason":   fmt.Sprintf("近 %d 天销售额较前一周期增长 %.1f%%，可继续放大高表现商品。", window, salesDelta*100),
		})
	}
	if avgROI >= 1.5 {
		opportunityPoints = append(opportunityPoints, map[string]interface{}{
			"type":     "ad_efficiency",
			"priority": "medium",
			"reason":   fmt.Sprintf("当前广告 ROI %.2f，具备扩大高回报时段投放的空间。", avgROI),
		})
	}

	summary := fmt.Sprintf("近 %d 天整体趋势%s，趋势评分 %.1f，累计销售额 %.2f，累计订单量 %.0f。", window, map[string]string{"up": "上升", "down": "下滑", "flat": "平稳", "unknown": "待观察"}[trendDirection], trendScore, totalSales, totalOrders)
	return map[string]interface{}{
		"trendScore":        trendScore,
		"trendDirection":    trendDirection,
		"trendSeries":       trendSeries,
		"revenueCurve":      revenueCurve,
		"riskPoints":        riskPoints,
		"opportunityPoints": opportunityPoints,
		"comparison": map[string]interface{}{
			"windowDays":       window,
			"recentSales":      lastSales,
			"previousSales":    prevSales,
			"salesDeltaRatio":  salesDelta,
			"recentOrders":     lastOrders,
			"previousOrders":   prevOrders,
			"orderDeltaRatio":  orderDelta,
			"averageROI":       avgROI,
			"totalSalesAmount": totalSales,
			"totalOrderCount":  totalOrders,
		},
		"summary": summary,
	}, nil
}

func monthlyPlanStart(execCtx *workflowExecutionContext) time.Time {
	planStart := time.Now().UTC()
	if rawDate := strings.TrimSpace(toStringLoose(execCtx.Request.Input["planStartDate"])); rawDate != "" {
		if parsed, err := time.Parse("2006-01-02", rawDate); err == nil {
			planStart = parsed.UTC()
		} else {
			planStart = parseTimeLoose(rawDate).UTC()
		}
	}
	return planStart
}

func monthlySpecialCalendarReason(date time.Time) (string, int, string, bool) {
	key := date.UTC().Format("01-02")
	switch key {
	case "01-01":
		return "元旦消费窗口", 24, "attack", true
	case "02-14":
		return "情人节礼赠消费窗口", 18, "attack", true
	case "03-08":
		return "女神节活动窗口", 22, "attack", true
	case "05-01":
		return "五一假期流量窗口", 20, "attack", true
	case "06-18":
		return "618 大促节点", 30, "attack", true
	case "09-09":
		return "99 大促预热节点", 18, "attack", true
	case "10-01":
		return "国庆假期消费窗口", 26, "attack", true
	case "11-11":
		return "双11 大促节点", 35, "attack", true
	case "12-12":
		return "双12 大促节点", 26, "attack", true
	default:
		return "", 0, "", false
	}
}

func monthlyDateTimeWindows(date time.Time, strategyType string) []string {
	switch strategyType {
	case "attack":
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			return []string{"10:00-12:00", "15:00-18:00", "19:00-22:30"}
		}
		return []string{"09:00-11:00", "14:00-16:00", "19:00-22:00"}
	case "defense":
		return []string{"10:00-12:00", "19:00-21:30"}
	default:
		return []string{"10:00-12:00", "20:00-22:00"}
	}
}

func monthlyStrategyGoal(strategyType string) string {
	switch strategyType {
	case "attack":
		return "拉新与放量"
	case "defense":
		return "控成本保利润"
	default:
		return "稳态转化"
	}
}

func monthlyBaseBudget(execCtx *workflowExecutionContext, trendOutput map[string]interface{}) float64 {
	trendSeries := workflowMapSlice(trendOutput["trendSeries"])
	totalAdCost := 0.0
	validDays := 0
	for _, item := range trendSeries {
		if adCost := workflowMustNumber(item["adCost"]); adCost > 0 {
			totalAdCost += adCost
			validDays++
		}
	}
	if validDays > 0 {
		return totalAdCost / float64(validDays)
	}
	metricSummary := workflowMap(workflowFindOutputWithKey(execCtx, "metricSummary")["metricSummary"])
	if adCost := workflowMustNumber(metricSummary["ad_cost"]); adCost > 0 {
		coverage := workflowMap(workflowFindOutputWithKey(execCtx, "dataCoverage")["dataCoverage"])
		adDays := workflowMustNumber(coverage["adDays"])
		if adDays > 0 {
			return adCost / adDays
		}
	}
	return 500
}

func (a *app) executeMonthlyCalendarReasoner(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planDays := workflowPlanDays(execCtx, node)
	planStart := monthlyPlanStart(execCtx)
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	trendScore := workflowMustNumber(trendOutput["trendScore"])

	calendarEvents := make([]map[string]interface{}, 0, planDays)
	boostedDates := make([]map[string]interface{}, 0)
	defensiveDates := make([]map[string]interface{}, 0)
	holidayAdjustments := make([]map[string]interface{}, 0)

	for i := 0; i < planDays; i++ {
		date := planStart.AddDate(0, 0, i)
		dateText := date.Format("2006-01-02")
		weight := 0
		reasons := make([]string, 0, 3)
		eventType := "normal"
		if reason, delta, strategyType, ok := monthlySpecialCalendarReason(date); ok {
			weight += delta
			reasons = append(reasons, reason)
			eventType = strategyType
		}
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			weight += 8
			reasons = append(reasons, "周末消费活跃窗口")
			if eventType == "normal" {
				eventType = "attack"
			}
		}
		if date.Day() == 1 || date.Day() == 15 {
			weight += 6
			reasons = append(reasons, "月初/月中流量关注日")
			if eventType == "normal" {
				eventType = "attack"
			}
		}
		if date.Day() >= 25 {
			weight -= 4
			reasons = append(reasons, "月末预算回收与利润保卫期")
			if eventType == "normal" {
				eventType = "defense"
			}
		}
		if trendDirection == "down" {
			weight -= 4
			reasons = append(reasons, "当前整体趋势承压，需谨慎放量")
		} else if trendDirection == "up" {
			weight += 3
			reasons = append(reasons, "当前整体趋势向上，可适度增加高价值日投放")
		}
		if trendScore < 50 {
			weight -= 3
		} else if trendScore >= 70 {
			weight += 3
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "常规运营日")
		}

		event := map[string]interface{}{
			"date":         dateText,
			"weekday":      date.Weekday().String(),
			"eventType":    eventType,
			"weight":       weight,
			"reason":       strings.Join(reasons, "；"),
			"strategyHint": map[string]string{"attack": "可作为进攻拉新日", "defense": "可作为防御保利润日", "normal": "适合稳态运营"}[eventType],
		}
		calendarEvents = append(calendarEvents, event)
		holidayAdjustments = append(holidayAdjustments, map[string]interface{}{
			"date":   dateText,
			"weight": weight,
			"reason": event["reason"],
		})

		if weight >= 12 {
			boostedDates = append(boostedDates, map[string]interface{}{
				"date":      dateText,
				"score":     weight,
				"reason":    event["reason"],
				"eventType": "attack",
			})
		}
		if weight <= -3 {
			defensiveDates = append(defensiveDates, map[string]interface{}{
				"date":      dateText,
				"score":     weight,
				"reason":    event["reason"],
				"eventType": "defense",
			})
		}
	}

	summary := fmt.Sprintf("未来 %d 天识别出 %d 个高潜力日期与 %d 个防御保利润日期。", planDays, len(boostedDates), len(defensiveDates))
	return map[string]interface{}{
		"calendarEvents":     calendarEvents,
		"boostedDates":       boostedDates,
		"defensiveDates":     defensiveDates,
		"holidayAdjustments": holidayAdjustments,
		"summary":            summary,
	}, nil
}

func findCalendarEvent(eventIndex map[string]map[string]interface{}, date string) map[string]interface{} {
	if item, ok := eventIndex[date]; ok {
		return item
	}
	return map[string]interface{}{}
}

func (a *app) executeMonthlyAdPlanner(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planDays := workflowPlanDays(execCtx, node)
	planStart := monthlyPlanStart(execCtx)
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	calendarOutput := workflowFindOutputWithKey(execCtx, "boostedDates")

	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	trendScore := workflowMustNumber(trendOutput["trendScore"])
	baseBudget := monthlyBaseBudget(execCtx, trendOutput)
	boostedDates := workflowMapSlice(calendarOutput["boostedDates"])
	defensiveDates := workflowMapSlice(calendarOutput["defensiveDates"])
	calendarEvents := workflowMapSlice(calendarOutput["calendarEvents"])
	eventIndex := make(map[string]map[string]interface{}, len(calendarEvents))
	for _, item := range calendarEvents {
		eventIndex[strings.TrimSpace(toStringLoose(item["date"]))] = item
	}
	boostedIndex := make(map[string]map[string]interface{}, len(boostedDates))
	for _, item := range boostedDates {
		boostedIndex[strings.TrimSpace(toStringLoose(item["date"]))] = item
	}
	defensiveIndex := make(map[string]map[string]interface{}, len(defensiveDates))
	for _, item := range defensiveDates {
		defensiveIndex[strings.TrimSpace(toStringLoose(item["date"]))] = item
	}

	adPlan := make([]map[string]interface{}, 0, planDays)
	attackDays := 0
	defenseDays := 0
	steadyDays := 0
	for i := 0; i < planDays; i++ {
		date := planStart.AddDate(0, 0, i)
		dateText := date.Format("2006-01-02")
		strategyType := "steady"
		reason := "常规稳态经营日"
		weight := 0.0
		if item, ok := boostedIndex[dateText]; ok {
			strategyType = "attack"
			reason = strings.TrimSpace(toStringLoose(item["reason"]))
			weight = workflowMustNumber(item["score"])
		} else if item, ok := defensiveIndex[dateText]; ok {
			strategyType = "defense"
			reason = strings.TrimSpace(toStringLoose(item["reason"]))
			weight = workflowMustNumber(item["score"])
		} else {
			event := findCalendarEvent(eventIndex, dateText)
			if eventType := strings.TrimSpace(toStringLoose(event["eventType"])); eventType != "" && eventType != "normal" {
				strategyType = eventType
			}
			if eventReason := strings.TrimSpace(toStringLoose(event["reason"])); eventReason != "" {
				reason = eventReason
			}
			weight = workflowMustNumber(event["weight"])
		}

		budgetMultiplier := 1.0
		switch strategyType {
		case "attack":
			budgetMultiplier = 1.25
			if trendDirection == "up" {
				budgetMultiplier += 0.1
			}
			attackDays++
		case "defense":
			budgetMultiplier = 0.7
			if trendDirection == "down" {
				budgetMultiplier -= 0.05
			}
			defenseDays++
		default:
			if trendDirection == "up" {
				budgetMultiplier = 1.05
			} else if trendDirection == "down" {
				budgetMultiplier = 0.9
			}
			steadyDays++
		}
		if weight >= 20 {
			budgetMultiplier += 0.1
		} else if weight <= -5 {
			budgetMultiplier -= 0.05
		}
		if trendScore >= 70 && strategyType != "defense" {
			budgetMultiplier += 0.05
		}
		if trendScore < 50 && strategyType != "attack" {
			budgetMultiplier -= 0.05
		}
		if budgetMultiplier < 0.4 {
			budgetMultiplier = 0.4
		}

		budget := baseBudget * budgetMultiplier
		adPlan = append(adPlan, map[string]interface{}{
			"date":             dateText,
			"strategyType":     strategyType,
			"budgetSuggestion": math.Round(budget*100) / 100,
			"timeWindows":      monthlyDateTimeWindows(date, strategyType),
			"goal":             monthlyStrategyGoal(strategyType),
			"reason":           reason,
			"calendarWeight":   weight,
			"trendDirection":   trendDirection,
		})
	}

	summary := fmt.Sprintf("已生成未来 %d 天广告投放计划，其中进攻日 %d 天、防御日 %d 天、稳态日 %d 天。", planDays, attackDays, defenseDays, steadyDays)
	return map[string]interface{}{
		"adPlan":      adPlan,
		"planStats":   map[string]interface{}{"attackDays": attackDays, "defenseDays": defenseDays, "steadyDays": steadyDays, "baseBudget": math.Round(baseBudget*100) / 100},
		"summary":     summary,
		"calendarRef": map[string]interface{}{"boostedDates": len(boostedDates), "defensiveDates": len(defensiveDates)},
	}, nil
}

func buildMonthlyWeeklyTasks(trendDirection string, planStart time.Time) []map[string]interface{} {
	taskSets := map[string][]string{
		"up": {
			"放大高表现商品与高回报投放时段",
			"补充核心商品卖点与促销利益点",
			"跟踪转化爬升并准备活动承接页面",
			"复盘增长商品并沉淀下一阶段放量策略",
		},
		"down": {
			"优先排查低转化商品与低效投放计划",
			"控制预算浪费并收缩低 ROI 时段",
			"重做重点商品标题和详情页卖点结构",
			"复盘近两周异常波动并制定恢复计划",
		},
		"flat": {
			"维持稳定投放并寻找可突破商品",
			"优化高曝光低点击素材",
			"围绕重点日期准备促销内容",
			"复盘阶段效果并筛选下周期增长点",
		},
	}
	items := taskSets[trendDirection]
	if len(items) == 0 {
		items = taskSets["flat"]
	}
	plans := make([]map[string]interface{}, 0, len(items))
	for index, task := range items {
		date := planStart.AddDate(0, 0, index*7).Format("2006-01-02")
		plans = append(plans, map[string]interface{}{
			"date":     date,
			"priority": map[bool]string{true: "high", false: "medium"}[index == 0],
			"tasks":    []string{task},
		})
	}
	return plans
}

func monthlyGoodsIdentity(item map[string]interface{}) (string, string) {
	dimension := workflowMap(item["dimension"])
	candidates := []struct {
		IDKey   string
		NameKey string
	}{
		{IDKey: "sku_id", NameKey: "sku_name"},
		{IDKey: "skuId", NameKey: "skuName"},
		{IDKey: "product_id", NameKey: "product_name"},
		{IDKey: "productId", NameKey: "productName"},
		{IDKey: "item_id", NameKey: "item_title"},
		{IDKey: "itemId", NameKey: "itemTitle"},
	}
	for _, candidate := range candidates {
		id := strings.TrimSpace(toStringLoose(dimension[candidate.IDKey]))
		name := strings.TrimSpace(toStringLoose(dimension[candidate.NameKey]))
		if id != "" || name != "" {
			return fallbackText(id, name), fallbackText(name, id)
		}
	}
	return "", ""
}

func monthlyGoodsStyle(trendDirection, priority string) (string, string) {
	switch {
	case trendDirection == "up" && priority == "high":
		return "高对比促销风格", "爆款转化导向"
	case trendDirection == "down":
		return "信任感强化风格", "卖点解释导向"
	default:
		return "清晰卖点风格", "稳态转化导向"
	}
}

func monthlyTitleAction(trendDirection, strategyFocus string) string {
	switch {
	case strategyFocus == "大促放量":
		return "强化活动词、场景词与限时利益点"
	case trendDirection == "down":
		return "收敛堆词并突出核心转化卖点"
	default:
		return "补强核心场景词和品类高意图词"
	}
}

func monthlyDescriptionAction(trendDirection, strategyFocus string) string {
	switch {
	case strategyFocus == "利润防守":
		return "突出品质保证、服务承诺与客单提升组合"
	case trendDirection == "down":
		return "增加对比优势、口碑证明与售后保障表达"
	default:
		return "增加促销利益点、使用场景和转化引导文案"
	}
}

func monthlyStrategyFocusFromTrend(trendDirection string, boostedDates, defensiveDates []map[string]interface{}) string {
	if len(boostedDates) > len(defensiveDates) {
		return "大促放量"
	}
	if trendDirection == "down" || len(defensiveDates) > 0 {
		return "利润防守"
	}
	return "稳态优化"
}

func fallbackMonthlyGoodsTasks(trendDirection string, boostedDates []map[string]interface{}, planStart time.Time) []map[string]interface{} {
	strategyFocus := monthlyStrategyFocusFromTrend(trendDirection, boostedDates, nil)
	mainStyle, detailStyle := monthlyGoodsStyle(trendDirection, "high")
	window := planStart.Format("2006-01-02")
	if len(boostedDates) > 0 {
		window = strings.TrimSpace(toStringLoose(boostedDates[0]["date"]))
	}
	return []map[string]interface{}{
		{
			"skuId":             "shop-level-priority",
			"goodsName":         "店铺主推商品",
			"titleAction":       monthlyTitleAction(trendDirection, strategyFocus),
			"descriptionAction": monthlyDescriptionAction(trendDirection, strategyFocus),
			"mainImageStyle":    mainStyle,
			"detailPageStyle":   detailStyle,
			"priority":          "high",
			"strategyFocus":     strategyFocus,
			"suggestedWindow":   window,
			"reason":            "当前缺少明确 SKU 维度数据，先按店铺主推商品生成统一优化动作。",
		},
	}
}

func (a *app) executeMonthlyGoodsOptimizer(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planStart := monthlyPlanStart(execCtx)
	curatorOutput := workflowFindOutputWithKey(execCtx, "normalizedFacts")
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	adOutput := workflowFindOutputWithKey(execCtx, "adPlan")
	calendarOutput := workflowFindOutputWithKey(execCtx, "boostedDates")
	facts := workflowMapSlice(curatorOutput["normalizedFacts"])
	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	boostedDates := workflowMapSlice(calendarOutput["boostedDates"])
	defensiveDates := workflowMapSlice(calendarOutput["defensiveDates"])
	adPlan := workflowMapSlice(adOutput["adPlan"])

	type goodsProfile struct {
		GoodsID      string
		GoodsName    string
		SalesAmount  float64
		OrderCount   float64
		AdCost       float64
		SourceCount  int
		LatestFactAt string
	}
	goodsMap := map[string]*goodsProfile{}
	for _, item := range facts {
		goodsID, goodsName := monthlyGoodsIdentity(item)
		if goodsID == "" && goodsName == "" {
			continue
		}
		key := fallbackText(goodsID, goodsName)
		profile, ok := goodsMap[key]
		if !ok {
			profile = &goodsProfile{GoodsID: goodsID, GoodsName: fallbackText(goodsName, goodsID)}
			goodsMap[key] = profile
		}
		metric := workflowMap(item["metric"])
		profile.SalesAmount += workflowMustNumber(metric["sales_amount"])
		profile.OrderCount += workflowMustNumber(metric["order_count"])
		profile.AdCost += workflowMustNumber(metric["ad_cost"])
		profile.SourceCount++
		factDate := strings.TrimSpace(toStringLoose(item["factDate"]))
		if factDate > profile.LatestFactAt {
			profile.LatestFactAt = factDate
		}
	}

	goodsList := make([]*goodsProfile, 0, len(goodsMap))
	for _, item := range goodsMap {
		goodsList = append(goodsList, item)
	}
	sort.Slice(goodsList, func(i, j int) bool {
		left := goodsList[i].SalesAmount + goodsList[i].OrderCount*10
		right := goodsList[j].SalesAmount + goodsList[j].OrderCount*10
		if left == right {
			return goodsList[i].GoodsName < goodsList[j].GoodsName
		}
		return left > right
	})

	primaryDates := boostedDates
	if len(primaryDates) == 0 {
		primaryDates = defensiveDates
	}
	suggestedWindow := planStart.Format("2006-01-02")
	if len(primaryDates) > 0 {
		suggestedWindow = strings.TrimSpace(toStringLoose(primaryDates[0]["date"]))
	}
	strategyFocus := monthlyStrategyFocusFromTrend(trendDirection, boostedDates, defensiveDates)
	goodsTasks := make([]map[string]interface{}, 0, minInt(3, len(goodsList)))
	for index, item := range goodsList {
		if index >= 3 {
			break
		}
		priority := "medium"
		if index == 0 {
			priority = "high"
		}
		if item.AdCost > 0 && item.SalesAmount/item.AdCost < 1 {
			priority = "high"
		}
		mainStyle, detailStyle := monthlyGoodsStyle(trendDirection, priority)
		reasonParts := []string{
			fmt.Sprintf("近周期销售额 %.2f", item.SalesAmount),
			fmt.Sprintf("订单量 %.0f", item.OrderCount),
		}
		if item.AdCost > 0 {
			reasonParts = append(reasonParts, fmt.Sprintf("广告花费 %.2f", item.AdCost))
		}
		goodsTasks = append(goodsTasks, map[string]interface{}{
			"skuId":             fallbackText(item.GoodsID, fmt.Sprintf("goods-%d", index+1)),
			"goodsName":         fallbackText(item.GoodsName, fmt.Sprintf("商品 %d", index+1)),
			"titleAction":       monthlyTitleAction(trendDirection, strategyFocus),
			"descriptionAction": monthlyDescriptionAction(trendDirection, strategyFocus),
			"mainImageStyle":    mainStyle,
			"detailPageStyle":   detailStyle,
			"priority":          priority,
			"strategyFocus":     strategyFocus,
			"suggestedWindow":   suggestedWindow,
			"reason":            strings.Join(reasonParts, "；"),
		})
	}
	if len(goodsTasks) == 0 {
		goodsTasks = fallbackMonthlyGoodsTasks(trendDirection, boostedDates, planStart)
	}

	assetChecklist := []string{
		"检查标题是否体现主场景与核心利益点",
		"检查首图是否与投放策略一致并提升点击意图",
		"检查详情页前屏是否突出购买理由与转化承诺",
	}
	if len(adPlan) > 0 {
		assetChecklist = append(assetChecklist, "对齐广告计划重点日期，提前准备对应素材版本")
	}

	return map[string]interface{}{
		"goodsOptimizationTasks": goodsTasks,
		"goodsOptimizationPlan":  goodsTasks,
		"assetChecklist":         assetChecklist,
		"summary":                fmt.Sprintf("已生成 %d 条商品优化建议，策略焦点为%s。", len(goodsTasks), strategyFocus),
	}, nil
}

func monthlyVisualizationTheme(trendDirection string) map[string]interface{} {
	switch trendDirection {
	case "up":
		return map[string]interface{}{"accent": "#16a34a", "tone": "growth"}
	case "down":
		return map[string]interface{}{"accent": "#ea580c", "tone": "risk"}
	default:
		return map[string]interface{}{"accent": "#2563eb", "tone": "stable"}
	}
}

func buildDefaultMonthlyDashboardSchema(trendOutput map[string]interface{}, adPlan, goodsPlan []map[string]interface{}, trendDirection string) map[string]interface{} {
	return map[string]interface{}{
		"layout": []map[string]interface{}{
			{"key": "executive_summary", "type": "summary_cards"},
			{"key": "trend_curve", "type": "line_chart"},
			{"key": "ad_plan", "type": "daily_plan_table"},
			{"key": "goods_plan", "type": "todo_list"},
			{"key": "risk_opportunity", "type": "risk_opportunity_cards"},
		},
		"widgets": []map[string]interface{}{
			{"key": "trend_curve", "title": "营收趋势", "metricKey": "salesAmount"},
			{"key": "ad_plan", "title": "每日广告投放计划", "rowCount": len(adPlan)},
			{"key": "goods_plan", "title": "商品优化计划", "rowCount": len(goodsPlan)},
		},
		"chartPayloads": []map[string]interface{}{
			{"key": "revenue_curve", "type": "line", "series": trendOutput["revenueCurve"]},
		},
		"theme": monthlyVisualizationTheme(trendDirection),
	}
}

func (a *app) executeMonthlyVisualizationPlanner(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	adOutput := workflowFindOutputWithKey(execCtx, "adPlan")
	goodsOutput := workflowFindOutputWithKey(execCtx, "goodsOptimizationTasks")
	calendarOutput := workflowFindOutputWithKey(execCtx, "boostedDates")
	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	adPlan := workflowMapSlice(adOutput["adPlan"])
	goodsPlan := workflowMapSlice(goodsOutput["goodsOptimizationPlan"])
	if len(goodsPlan) == 0 {
		goodsPlan = workflowMapSlice(goodsOutput["goodsOptimizationTasks"])
	}
	boostedDates := workflowMapSlice(calendarOutput["boostedDates"])
	defensiveDates := workflowMapSlice(calendarOutput["defensiveDates"])

	dashboardSchema := buildDefaultMonthlyDashboardSchema(trendOutput, adPlan, goodsPlan, trendDirection)
	dashboardSchema["layout"] = []map[string]interface{}{
		{"key": "executive_summary", "type": "summary_cards", "span": 24},
		{"key": "trend_curve", "type": "line_chart", "span": 16},
		{"key": "calendar_focus", "type": "date_highlight_panel", "span": 8},
		{"key": "ad_plan", "type": "daily_plan_table", "span": 24},
		{"key": "goods_plan", "type": "todo_list", "span": 12},
		{"key": "risk_opportunity", "type": "risk_opportunity_cards", "span": 12},
	}
	dashboardSchema["widgets"] = []map[string]interface{}{
		{"key": "executive_summary", "title": "经营摘要", "component": "summary-cards"},
		{"key": "trend_curve", "title": "营收趋势曲线", "component": "line-chart"},
		{"key": "calendar_focus", "title": "重点日期看板", "component": "date-highlight"},
		{"key": "ad_plan", "title": "广告计划表", "component": "table"},
		{"key": "goods_plan", "title": "商品优化待办", "component": "todo-list"},
	}
	dashboardSchema["chartPayloads"] = []map[string]interface{}{
		{"key": "revenue_curve", "type": "line", "series": trendOutput["revenueCurve"]},
		{"key": "ad_budget_curve", "type": "bar", "series": adPlan},
		{"key": "calendar_focus", "type": "tag_timeline", "series": append(boostedDates, defensiveDates...)},
	}
	dashboardSchema["meta"] = map[string]interface{}{
		"boostedDateCount":   len(boostedDates),
		"defensiveDateCount": len(defensiveDates),
		"goodsTaskCount":     len(goodsPlan),
		"adPlanCount":        len(adPlan),
	}

	return map[string]interface{}{
		"dashboardSchema": dashboardSchema,
		"summary":         fmt.Sprintf("已生成月度经营看板展示结构，包含 %d 个组件、%d 份图表载荷。", len(workflowMapSlice(dashboardSchema["layout"])), len(workflowMapSlice(dashboardSchema["chartPayloads"]))),
	}, nil
}

func (a *app) executeMonthlyPlanSynthesizer(execCtx *workflowExecutionContext, node workflowNodeDefinition) (map[string]interface{}, error) {
	planDays := workflowPlanDays(execCtx, node)
	curatorOutput := workflowFindOutputWithKey(execCtx, "normalizedFacts")
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	calendarOutput := workflowFindOutputWithKey(execCtx, "boostedDates")
	adOutput := workflowFindOutputWithKey(execCtx, "adPlan")
	goodsOutput := workflowFindOutputWithKey(execCtx, "goodsOptimizationTasks")
	visualizationOutput := workflowFindOutputWithKey(execCtx, "dashboardSchema")
	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	trendScore := workflowMustNumber(trendOutput["trendScore"])
	riskPoints := workflowMapSlice(trendOutput["riskPoints"])
	opportunityPoints := workflowMapSlice(trendOutput["opportunityPoints"])
	dataCoverage := workflowMap(curatorOutput["dataCoverage"])
	boostedDates := workflowMapSlice(calendarOutput["boostedDates"])
	defensiveDates := workflowMapSlice(calendarOutput["defensiveDates"])
	adPlan := workflowMapSlice(adOutput["adPlan"])
	goodsPlan := workflowMapSlice(goodsOutput["goodsOptimizationPlan"])
	if len(goodsPlan) == 0 {
		goodsPlan = workflowMapSlice(goodsOutput["goodsOptimizationTasks"])
	}
	planStart := monthlyPlanStart(execCtx)
	monthlyPlan := buildMonthlyWeeklyTasks(trendDirection, planStart)
	dashboardSchema := workflowMap(visualizationOutput["dashboardSchema"])
	if len(dashboardSchema) == 0 {
		dashboardSchema = buildDefaultMonthlyDashboardSchema(trendOutput, adPlan, goodsPlan, trendDirection)
	}
	executiveSummary := map[string]interface{}{
		"overallTrend":      trendDirection,
		"trendScore":        trendScore,
		"mainRisks":         riskPoints,
		"mainOpportunities": opportunityPoints,
		"dataCoverage":      dataCoverage,
	}
	finalReportMarkdown := strings.Join([]string{
		fmt.Sprintf("## %s", fallbackText(execCtx.Request.Title, "月度经营工作计划")),
		"",
		fmt.Sprintf("- 趋势判断：%s", map[string]string{"up": "整体向上", "down": "存在下滑压力", "flat": "整体平稳"}[trendDirection]),
		fmt.Sprintf("- 趋势评分：%.1f", trendScore),
		fmt.Sprintf("- 数据覆盖：订单 %v 天，广告 %v 天，活动 %v 天", dataCoverage["orderDays"], dataCoverage["adDays"], dataCoverage["campaignDays"]),
		fmt.Sprintf("- 高潜力日期：%d 个，防御日期：%d 个", len(boostedDates), len(defensiveDates)),
		"",
		"### 未来阶段建议",
		func() string {
			lines := make([]string, 0, len(monthlyPlan))
			for _, item := range monthlyPlan {
				lines = append(lines, fmt.Sprintf("- %s：%s", toStringLoose(item["date"]), strings.Join(stringSliceFromAny(item["tasks"]), "；")))
			}
			return strings.Join(lines, "\n")
		}(),
		"",
		"### 广告投放建议",
		func() string {
			lines := make([]string, 0, minInt(5, len(adPlan)))
			for index, item := range adPlan {
				if index >= 5 {
					break
				}
				lines = append(lines, fmt.Sprintf("- %s：%s，预算 %.2f，时段 %s", toStringLoose(item["date"]), toStringLoose(item["goal"]), workflowMustNumber(item["budgetSuggestion"]), strings.Join(stringSliceFromAny(item["timeWindows"]), " / ")))
			}
			if len(lines) == 0 {
				return "- 当前尚未生成广告投放计划"
			}
			return strings.Join(lines, "\n")
		}(),
		"",
		"### 商品优化建议",
		func() string {
			lines := make([]string, 0, minInt(4, len(goodsPlan)))
			for index, item := range goodsPlan {
				if index >= 4 {
					break
				}
				lines = append(lines, fmt.Sprintf("- %s：标题%s；详情页%s；主图%s", fallbackText(toStringLoose(item["goodsName"]), toStringLoose(item["skuId"])), toStringLoose(item["titleAction"]), toStringLoose(item["detailPageStyle"]), toStringLoose(item["mainImageStyle"])))
			}
			if len(lines) == 0 {
				return "- 当前尚未生成商品优化建议"
			}
			return strings.Join(lines, "\n")
		}(),
		"",
		fmt.Sprintf("> 以上建议基于近 %d 天经营数据推断，请结合店铺实时经营状态复核执行。", planDays),
	}, "\n")

	finalOutput := map[string]interface{}{
		"executiveSummary":      executiveSummary,
		"monthlyPlan":           monthlyPlan,
		"adPlan":                adPlan,
		"goodsOptimizationPlan": goodsPlan,
		"dashboardSchema":       dashboardSchema,
		"finalReportMarkdown":   finalReportMarkdown,
		"meta": map[string]interface{}{
			"planDays":    planDays,
			"generatedAt": time.Now().UTC().Format("2006-01-02 15:04:05"),
			"shopId":      execCtx.Request.ShopID,
		},
	}
	return map[string]interface{}{
		"executiveSummary":      executiveSummary,
		"monthlyPlan":           monthlyPlan,
		"adPlan":                adPlan,
		"goodsOptimizationPlan": goodsPlan,
		"dashboardSchema":       dashboardSchema,
		"finalReportMarkdown":   finalReportMarkdown,
		"summary":               fmt.Sprintf("已完成未来 %d 天经营工作计划汇总，当前趋势评分 %.1f。", planDays, trendScore),
		"text":                  finalReportMarkdown,
		"finalOutput":           finalOutput,
	}, nil
}

func (a *app) executeAIReportWriter(ctx context.Context, execCtx *workflowExecutionContext, node workflowNodeDefinition) (*workflowNodeExecutionResult, error) {
	collectOutput := workflowFindOutputWithKey(execCtx, "collectTaskFacts")
	curatorOutput := workflowFindOutputWithKey(execCtx, "normalizedFacts")
	trendOutput := workflowFindOutputWithKey(execCtx, "trendScore")
	planOutput := workflowFindOutputWithKey(execCtx, "finalReportMarkdown")

	facts := collectWorkflowFactInputs(execCtx)
	factsText := strings.TrimSpace(toStringLoose(collectOutput["collectTaskFactsText"]))
	if factsText == "" {
		factsText = toStringLoose(curatorOutput["collectTaskFactsText"])
	}
	// 上限 24000 字节：与 buildFlowDailyFactsText 的 flowDailyMaxBytes=20000 配套，
	// 保证锚点 + 常规事实 + 最新若干天 flow_daily 全文可进入提示词（超限时按尾部
	// 截断只发生在极端场景，最新采集日已由上游按日预算保留）。
	if len(factsText) > 24000 {
		factsText = factsText[:24000] + "\n... (数据已截断)"
	}

	trendSeries := workflowMapSlice(trendOutput["trendSeries"])
	trendScore := workflowMustNumber(trendOutput["trendScore"])
	trendDirection := fallbackText(strings.TrimSpace(toStringLoose(trendOutput["trendDirection"])), "flat")
	riskPoints := workflowMapSlice(trendOutput["riskPoints"])
	opportunityPoints := workflowMapSlice(trendOutput["opportunityPoints"])
	comparison := workflowMap(trendOutput["comparison"])
	dataCoverage := workflowMap(curatorOutput["dataCoverage"])
	metricSummary := workflowMap(curatorOutput["metricSummary"])

	monthlyPlan := workflowMapSlice(planOutput["monthlyPlan"])
	adPlan := workflowMapSlice(planOutput["adPlan"])
	goodsPlan := workflowMapSlice(planOutput["goodsOptimizationPlan"])

	trendDirText := map[string]string{"up": "整体向上", "down": "存在下滑压力", "flat": "整体平稳"}[trendDirection]

	systemPrompt := getReportSystemPrompt(execCtx.Request.BusinessEntryCode)

	productSnapshotText := toStringLoose(collectOutput["productSnapshotText"])
	if len(productSnapshotText) > 8000 {
		productSnapshotText = productSnapshotText[:8000] + "\n... (商品快照已截断)"
	}
	channelText := toStringLoose(collectOutput["channelText"])
	if len(channelText) > 6000 {
		channelText = channelText[:6000] + "\n... (渠道数据已截断)"
	}
	keywordText := buildKeywordAnalysisText(facts)
	if len(keywordText) > 6000 {
		keywordText = keywordText[:6000] + "\n... (关键词数据已截断)"
	}

	log.Printf("[workflow] executeAIReportWriter: entry=%s factsLen=%d keywordLen=%d productSnapshotLen=%d channelLen=%d totalPromptEst=%d",
		execCtx.Request.BusinessEntryCode, len(factsText), len(keywordText), len(productSnapshotText), len(channelText),
		len(factsText)+len(keywordText)+len(productSnapshotText)+len(channelText))

	// 检查是否有数据，如果没有则使用兜底报告
	collectStats := workflowMap(collectOutput["collectTaskStats"])
	hasData := workflowMustBool(collectStats["hasData"])
	noDataFallback := collectStats["noDataFallback"]

	var reportMarkdown string
	var chartPayloads []interface{}
	var tokenUsage map[string]interface{}
	var costAmount string

	if hasData {
		// 有数据，正常调用AI生成报告
		userPrompt := getReportUserPrompt(
			execCtx.Request.BusinessEntryCode,
			execCtx.Request.Title,
			execCtx.Request.Prompt,
			factsText,
			keywordText,
			trendDirText,
			trendScore,
			buildTrendComparisonText(comparison),
			buildMetricSummaryText(metricSummary),
			buildRiskPointsText(riskPoints),
			buildOpportunityPointsText(opportunityPoints),
			buildMonthlyPlanText(monthlyPlan),
			buildAdPlanText(adPlan),
			buildGoodsPlanText(goodsPlan),
			dataCoverage,
			productSnapshotText,
			channelText,
		)

		// 篇幅硬约束（2026-11-24 提速）：system prompt 末尾的规范在长上下文下容易被稀释，
		// 这里在 user 消息最尾部再压一道，实测可把输出从 1.5 万 token 降到 3 千量级。
		userPrompt = userPrompt + reportLengthGuardPrompt

		payload := aiExecuteInput{
			RequestID:      fmt.Sprintf("wfreport_%s_%s", execCtx.RunID, node.Code),
			ClientType:     "workflow",
			ShopID:         execCtx.Request.ShopID,
			BizModule:      fallbackText(execCtx.Request.BizModule, "workflow"),
			BizID:          execCtx.Request.BizID,
			WorkflowID:     execCtx.WorkflowID,
			WorkflowRunID:  execCtx.RunID,
			NodeID:         node.Code,
			ModelPreset:    workflowNodeModelPreset(node, "report_standard"),
			Prompt:         execCtx.Request.Prompt,
			Messages: []aiMessage{
				{Role: "system", Content: systemPrompt},
				{Role: "user", Content: userPrompt},
			},
			Stream: false,
		}
		if err := normalizeAIExecutePayload(&payload); err != nil {
			return nil, err
		}
		if boundID := resolveWorkflowBoundAPIKeyID(a.db, execCtx.WorkflowID); boundID != "" {
			payload.ForceAPIKeyID = boundID
		}
		outcome, err := a.executeMerchantAIPreset(ctx, execCtx.MerchantUser, payload)
		if err != nil {
			return nil, err
		}

		reportMarkdown = strings.TrimSpace(toStringLoose(outcome.OutputPayload["text"]))
		if reportMarkdown == "" {
			reportMarkdown = strings.TrimSpace(toStringLoose(outcome.OutputPayload["reasoningText"]))
		}
		if reportMarkdown == "" {
			reportMarkdown = fallbackText(toStringLoose(planOutput["finalReportMarkdown"]), "AI 未返回有效报告内容")
		}

		tokenUsage = map[string]interface{}{
			"promptTokens":     outcome.Result.Usage.PromptTokens,
			"completionTokens": outcome.Result.Usage.CompletionTokens,
			"totalTokens":      outcome.Result.Usage.TotalTokens,
			"estimatedCost":    formatFloatPrice(outcome.Result.Usage.EstimatedCost),
		}
		costAmount = formatFloatPrice(outcome.Result.Usage.EstimatedCost)
		chartPayloads = buildDimensionChartPayloads(execCtx.Request.BusinessEntryCode, trendSeries, facts)
	} else {
		// 无数据，使用兜底报告
		log.Printf("[workflow] No data available, using fallback report for entry=%s", execCtx.Request.BusinessEntryCode)

		if fallbackMap, ok := noDataFallback.(map[string]interface{}); ok {
			reportMarkdown = toStringLoose(fallbackMap["reportMarkdown"])
			if rawCharts, ok := fallbackMap["chartPayloads"].([]interface{}); ok {
				chartPayloads = rawCharts
			}
		}
		if reportMarkdown == "" {
			reportMarkdown = "系统未检测到您的经营数据，无法生成个性化分析报告。\n\n请前往「数据上传」页面导入您的历史订单、广告投放等数据，以便获得精准的分析结果。"
		}
		tokenUsage = map[string]interface{}{
			"promptTokens":     0,
			"completionTokens": 0,
			"totalTokens":      0,
			"estimatedCost":    "0.00",
			"isFallback":       true,
		}
		costAmount = "0.00"
	}

	executiveSummary := workflowMap(planOutput["executiveSummary"])
	dashboardSchema := workflowMap(planOutput["dashboardSchema"])

	finalOutput := map[string]interface{}{
		"executiveSummary":      executiveSummary,
		"monthlyPlan":           monthlyPlan,
		"adPlan":                adPlan,
		"goodsOptimizationPlan": goodsPlan,
		"dashboardSchema":       dashboardSchema,
		"finalReportMarkdown":   reportMarkdown,
		"chartPayloads":         chartPayloads,
		"meta": map[string]interface{}{
			"generatedAt":    time.Now().UTC().Format("2006-01-02 15:04:05"),
			"shopId":         execCtx.Request.ShopID,
			"trendScore":     trendScore,
			"trendDirection": trendDirection,
			"factCount":      len(facts),
		},
	}

	return &workflowNodeExecutionResult{
		Status: "succeeded",
		Output: map[string]interface{}{
			"text":                  reportMarkdown,
			"finalReportMarkdown":   reportMarkdown,
			"chartPayloads":         chartPayloads,
			"executiveSummary":      executiveSummary,
			"monthlyPlan":           monthlyPlan,
			"adPlan":                adPlan,
			"goodsOptimizationPlan": goodsPlan,
			"dashboardSchema":       dashboardSchema,
			"summary":               fmt.Sprintf("AI 已生成综合经营分析报告，趋势评分 %.1f，包含 %d 个数据图表。", trendScore, len(chartPayloads)),
			"finalOutput":           finalOutput,
			"isFallback":            !hasData,
		},
		TokenUsage: tokenUsage,
		CostAmount: costAmount,
	}, nil
}

func buildTrendComparisonText(comparison map[string]interface{}) string {
	if len(comparison) == 0 {
		return "暂无对比数据"
	}
	window := workflowMustNumber(comparison["windowDays"])
	recentSales := workflowMustNumber(comparison["recentSales"])
	salesDelta := workflowMustNumber(comparison["salesDeltaRatio"])
	avgROI := workflowMustNumber(comparison["averageROI"])
	totalSales := workflowMustNumber(comparison["totalSalesAmount"])
	totalOrders := workflowMustNumber(comparison["totalOrderCount"])
	return fmt.Sprintf("近 %.0f 天销售额 %.2f，对比前周期 %s%.1f%%；累计销售额 %.2f，累计订单 %.0f，平均 ROI %.2f",
		window, recentSales, map[bool]string{true: "增长 ", false: "下降 "}[salesDelta >= 0], math.Abs(salesDelta)*100, totalSales, totalOrders, avgROI)
}

func buildRiskPointsText(risks []map[string]interface{}) string {
	if len(risks) == 0 {
		return "暂无显著风险"
	}
	lines := make([]string, 0, len(risks))
	for _, r := range risks {
		lines = append(lines, fmt.Sprintf("- [%s] %s", fallbackText(toStringLoose(r["severity"]), "medium"), toStringLoose(r["reason"])))
	}
	return strings.Join(lines, "\n")
}

func buildOpportunityPointsText(ops []map[string]interface{}) string {
	if len(ops) == 0 {
		return "暂无显著机会点"
	}
	lines := make([]string, 0, len(ops))
	for _, o := range ops {
		lines = append(lines, fmt.Sprintf("- [%s] %s", fallbackText(toStringLoose(o["priority"]), "medium"), toStringLoose(o["reason"])))
	}
	return strings.Join(lines, "\n")
}

func buildMonthlyPlanText(plan []map[string]interface{}) string {
	if len(plan) == 0 {
		return "暂无计划"
	}
	lines := make([]string, 0, len(plan))
	for _, item := range plan {
		tasks := stringSliceFromAny(item["tasks"])
		lines = append(lines, fmt.Sprintf("%s: %s", toStringLoose(item["date"]), strings.Join(tasks, "；")))
	}
	return strings.Join(lines, "\n")
}

func buildAdPlanText(plan []map[string]interface{}) string {
	if len(plan) == 0 {
		return "暂无广告计划"
	}
	lines := make([]string, 0, len(plan))
	for _, item := range plan {
		lines = append(lines, fmt.Sprintf("%s: %s, 预算 %.2f", toStringLoose(item["date"]), toStringLoose(item["goal"]), workflowMustNumber(item["budgetSuggestion"])))
	}
	return strings.Join(lines, "\n")
}

func buildGoodsPlanText(plan []map[string]interface{}) string {
	if len(plan) == 0 {
		return "暂无商品优化计划"
	}
	lines := make([]string, 0, len(plan))
	for _, item := range plan {
		lines = append(lines, fmt.Sprintf("%s: 标题%s, 详情页%s, 主图%s", fallbackText(toStringLoose(item["goodsName"]), toStringLoose(item["skuId"])), toStringLoose(item["titleAction"]), toStringLoose(item["detailPageStyle"]), toStringLoose(item["mainImageStyle"])))
	}
	return strings.Join(lines, "\n")
}

func buildMetricSummaryText(metrics map[string]interface{}) string {
	if len(metrics) == 0 {
		return "暂无指标汇总"
	}
	lines := make([]string, 0, len(metrics))
	for key, value := range metrics {
		lines = append(lines, fmt.Sprintf("%s: %.2f", key, workflowMustNumber(value)))
	}
	return strings.Join(lines, ", ")
}

// buildKeywordAnalysisText 从事实数据中提取关键词排名相关数据，生成结构化文本
func buildKeywordAnalysisText(facts []map[string]interface{}) string {
	// 优先使用 keyword_analysis_summary 汇总数据
	var summaryFacts []map[string]interface{}
	var rawRankingFacts []map[string]interface{}
	for _, fact := range facts {
		ft := toStringLoose(fact["factType"])
		if ft == "keyword_summary_fact" {
			summaryFacts = append(summaryFacts, fact)
		} else if ft == "keyword_ranking_fact" {
			rawRankingFacts = append(rawRankingFacts, fact)
		} else {
			dimension := workflowMap(fact["dimension"])
			dataCategory := toStringLoose(dimension["data_category"])
			if strings.Contains(strings.ToLower(dataCategory), "keyword") ||
				strings.Contains(strings.ToLower(dataCategory), "search_keyword") ||
				strings.Contains(strings.ToLower(dataCategory), "ranking") {
				rawRankingFacts = append(rawRankingFacts, fact)
			}
		}
	}

	if len(summaryFacts) > 0 {
		return buildKeywordSummaryText(summaryFacts)
	}
	if len(rawRankingFacts) > 0 {
		return buildKeywordRawText(rawRankingFacts)
	}
	return "暂无关键词排名数据"
}

// buildKeywordSummaryText 使用 keyword_analysis_summary 汇总数据生成丰富分析文本
func buildKeywordSummaryText(facts []map[string]interface{}) string {
	type summaryEntry struct {
		keyword        string
		tier           string
		impressions    float64
		clicks         float64
		orders         float64
		revenue        float64
		itemsSold      float64
		buyers         float64
		avgRank        float64
		bestRank       float64
		avgClickRate   float64
		avgConvRate    float64
		avgOrderValue  float64
		searchVolume   string
		skuCount       float64
		topSku         string
		topSkuRevenue  float64
		priceMin       float64
		priceMax       float64
		brands         string
		categories     string
		factDate       string
	}

	entries := make([]*summaryEntry, 0, len(facts))
	for _, fact := range facts {
		m := workflowMap(fact["metric"])
		dim := workflowMap(fact["dimension"])
		e := &summaryEntry{
			keyword:       toStringLoose(m["搜索词"]),
			tier:          toStringLoose(dim["keyword_tier"]),
			impressions:   metricNumber(m, "曝光次数", "impressions"),
			clicks:        metricNumber(m, "点击次数", "clicks"),
			orders:        metricNumber(m, "成交单量", "orders"),
			revenue:       metricNumber(m, "成交金额", "sales"),
			itemsSold:     metricNumber(m, "成交商品件数", "items_sold"),
			buyers:        metricNumber(m, "成交用户数", "buyers"),
			avgRank:       metricNumber(m, "商品排名", "排名", "rank"),
			bestRank:      metricNumber(m, "最佳排名", "best_rank"),
			avgClickRate:  metricNumber(m, "点击率", "avg_click_rate"),
			avgConvRate:   metricNumber(m, "搜索转化率", "avg_conversion_rate"),
			avgOrderValue: metricNumber(m, "成交客单价", "avg_order_value"),
			searchVolume:  toStringLoose(m["搜索人数范围"]),
			skuCount:      metricNumber(m, "涉及SKU数", "sku_count"),
			topSku:        toStringLoose(m["最佳SKU"]),
			topSkuRevenue: metricNumber(m, "最佳SKU成交额", "top_sku_revenue"),
			priceMin:      metricNumber(m, "价格区间最低", "price_range_min"),
			priceMax:      metricNumber(m, "价格区间最高", "price_range_max"),
			brands:        toStringLoose(m["关联品牌"]),
			categories:    toStringLoose(m["关联类目"]),
			factDate:      toStringLoose(fact["factDate"]),
		}
		if e.keyword == "" {
			e.keyword = toStringLoose(m["keyword"])
		}
		if e.keyword == "" {
			continue
		}
		entries = append(entries, e)
	}

	if len(entries) == 0 {
		return "暂无关键词排名数据"
	}

	// 按曝光量排序
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].impressions > entries[j].impressions
	})

	// 按分级分组
	tierOrder := map[string]int{"core": 0, "high_exposure_low_conv": 1, "low_exposure_high_conv": 2, "long_tail": 3, "general": 4, "no_traffic": 5}
	tierName := map[string]string{
		"core":                   "核心词（高曝光高转化）",
		"high_exposure_low_conv": "高曝光低转化词（需优化标题/主图/价格）",
		"low_exposure_high_conv": "蓝海词（低曝光高转化，可扩大推广）",
		"long_tail":              "长尾词（低曝光但有成交）",
		"general":                "一般词",
		"no_traffic":             "无流量词",
	}

	// 统计汇总
	totalImpressions := 0.0
	totalClicks := 0.0
	totalOrders := 0.0
	totalRevenue := 0.0
	for _, e := range entries {
		totalImpressions += e.impressions
		totalClicks += e.clicks
		totalOrders += e.orders
		totalRevenue += e.revenue
	}

	lines := make([]string, 0, len(entries)+10)
	lines = append(lines, fmt.Sprintf("=== 关键词分析汇总（共%d个关键词，总曝光%.0f，总点击%.0f，总成交%d单/%.2f元）===",
		len(entries), totalImpressions, totalClicks, int(totalOrders), totalRevenue))

	// 按分级分组输出
	maxPerGroup := 15
	if len(entries) < maxPerGroup {
		maxPerGroup = len(entries)
	}
	shown := 0
	for ti := 0; ti < 6; ti++ {
		var groupEntries []*summaryEntry
		for _, e := range entries {
			if tierOrder[e.tier] == ti {
				groupEntries = append(groupEntries, e)
			}
		}
		if len(groupEntries) == 0 {
			continue
		}
		name := tierName[""]
		if n, ok := tierName[groupEntries[0].tier]; ok {
			name = n
		}
		lines = append(lines, fmt.Sprintf("\n--- %s（%d个）---", name, len(groupEntries)))
		count := 0
		for _, e := range groupEntries {
			if count >= maxPerGroup {
				lines = append(lines, fmt.Sprintf("  ... 还有%d个", len(groupEntries)-count))
				break
			}
			ctr := e.avgClickRate * 100
			convRate := e.avgConvRate * 100
			rankStr := "无排名"
			if e.avgRank > 0 {
				rankStr = fmt.Sprintf("均排名第%.0f位", e.avgRank)
			}
			bestRankStr := ""
			if e.bestRank > 0 {
				bestRankStr = fmt.Sprintf("（最佳第%.0f位）", e.bestRank)
			}
			line := fmt.Sprintf("  • %s：曝光%.0f，点击%.0f，CTR%.2f%%，转化率%.2f%%，%s%s，成交%d单/%.2f元，客单价%.2f元",
				e.keyword, e.impressions, e.clicks, ctr, convRate, rankStr, bestRankStr, int(e.orders), e.revenue, e.avgOrderValue)
			if e.searchVolume != "" {
				line += fmt.Sprintf("，搜索量%s", e.searchVolume)
			}
			if e.skuCount > 0 {
				line += fmt.Sprintf("，%d个SKU", int(e.skuCount))
			}
			if e.priceMin > 0 && e.priceMax > 0 {
				line += fmt.Sprintf("，价格%.0f~%.0f", e.priceMin, e.priceMax)
			}
			if e.brands != "" {
				line += fmt.Sprintf("，品牌[%s]", e.brands)
			}
			if e.categories != "" {
				line += fmt.Sprintf("，类目[%s]", e.categories)
			}
			if e.topSku != "" && e.topSkuRevenue > 0 {
				line += fmt.Sprintf("，最佳SKU %s(%.2f元)", e.topSku, e.topSkuRevenue)
			}
			lines = append(lines, line)
			count++
			shown++
		}
	}

	lines = append(lines, fmt.Sprintf("\n（已展示%d/%d个关键词，按曝光量排序）", shown, len(entries)))
	return strings.Join(lines, "\n")
}

// buildKeywordRawText 使用原始 keyword_ranking_fact 数据生成分析文本（降级方案）
func buildKeywordRawText(facts []map[string]interface{}) string {
	type keywordEntry struct {
		keyword     string
		impressions float64
		clicks      float64
		rank        float64
		orders      float64
		sales       float64
		dates       map[string]struct{}
	}
	keywordMap := map[string]*keywordEntry{}
	for _, fact := range facts {
		metric := workflowMap(fact["metric"])
		kw := ""
		for _, key := range []string{"关键词", "商品词", "keyword", "search_term", "搜索词"} {
			if v, ok := metric[key]; ok && toStringLoose(v) != "" {
				kw = toStringLoose(v)
				break
			}
		}
		if kw == "" {
			continue
		}
		entry, exists := keywordMap[kw]
		if !exists {
			entry = &keywordEntry{keyword: kw, dates: map[string]struct{}{}}
			keywordMap[kw] = entry
		}
		entry.impressions += metricNumber(metric, "曝光次数", "impressions", "曝光量")
		entry.clicks += metricNumber(metric, "点击次数", "clicks", "点击量")
		entry.orders += metricNumber(metric, "成交单量", "orders", "订单量")
		entry.sales += metricNumber(metric, "成交金额", "sales", "销售额")
		if rank := metricNumber(metric, "商品排名", "排名", "rank", "position"); rank > 0 {
			if entry.rank == 0 || rank < entry.rank {
				entry.rank = rank
			}
		}
		if factDate := strings.TrimSpace(toStringLoose(fact["factDate"])); factDate != "" {
			entry.dates[factDate] = struct{}{}
		}
	}
	if len(keywordMap) == 0 {
		return "暂无关键词排名数据"
	}
	entries := make([]*keywordEntry, 0, len(keywordMap))
	for _, e := range keywordMap {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].impressions > entries[j].impressions
	})
	if len(entries) > 20 {
		entries = entries[:20]
	}
	lines := make([]string, 0, len(entries)+1)
	lines = append(lines, fmt.Sprintf("共发现 %d 个关键词，以下为曝光量 Top %d：", len(keywordMap), len(entries)))
	for _, e := range entries {
		ctr := 0.0
		if e.impressions > 0 {
			ctr = e.clicks / e.impressions * 100
		}
		rankStr := "无排名"
		if e.rank > 0 {
			rankStr = fmt.Sprintf("排名第%.0f位", e.rank)
		}
		lines = append(lines, fmt.Sprintf("  - %s：曝光%.0f，点击%.0f，CTR%.1f%%，%s，成圕%.0f单/%.2f元（覆盖%d天）",
				e.keyword, e.impressions, e.clicks, ctr, rankStr, e.orders, e.sales, len(e.dates)))
	}
	return strings.Join(lines, "\n")
}

// buildTrendChartData 将 trendSeries 转换为图表所需的统一 chartData
func buildTrendChartData(trendSeries []map[string]interface{}) []map[string]interface{} {
	if len(trendSeries) == 0 {
		return nil
	}
	chartData := make([]map[string]interface{}, 0, len(trendSeries))
	for _, item := range trendSeries {
		chartData = append(chartData, map[string]interface{}{
			"date":            toStringLoose(item["date"]),
			"salesAmount":     workflowMustNumber(item["salesAmount"]),
			"orderCount":      workflowMustNumber(item["orderCount"]),
			"adCost":          workflowMustNumber(item["adCost"]),
			"clickCount":      workflowMustNumber(item["clickCount"]),
			"impressionCount": workflowMustNumber(item["impressionCount"]),
			"roi":             workflowMustNumber(item["roi"]),
			"ctr":             workflowMustNumber(item["ctr"]),
			"score":           workflowMustNumber(item["score"]),
		})
	}
	return chartData
}

// trendChartSalesOrders 成交金额与订单量趋势
func trendChartSalesOrders(chartData []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"key":    "trend_sales_orders",
		"title":  "成交金额与订单量趋势",
		"type":   "line",
		"data":   chartData,
		"series": []map[string]interface{}{{"key": "salesAmount", "name": "成交金额"}, {"key": "orderCount", "name": "成交单量"}},
		"xKey":   "date",
		"span":   12,
	}
}

// trendChartTraffic 流量趋势（访客数与浏览量）
func trendChartTraffic(chartData []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"key":    "trend_traffic",
		"title":  "流量趋势（访客数与浏览量）",
		"type":   "line",
		"data":   chartData,
		"series": []map[string]interface{}{{"key": "impressionCount", "name": "商品访客数"}, {"key": "clickCount", "name": "商品浏览量"}},
		"xKey":   "date",
		"span":   12,
	}
}

// trendChartROICTR ROI 与 CTR 趋势
func trendChartROICTR(chartData []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"key":    "trend_roi_ctr",
		"title":  "ROI 与 CTR 趋势",
		"type":   "line",
		"data":   chartData,
		"series": []map[string]interface{}{{"key": "roi", "name": "ROI"}, {"key": "ctr", "name": "CTR"}},
		"xKey":   "date",
		"span":   6,
	}
}

// trendChartScore 每日趋势评分
func trendChartScore(chartData []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"key":    "trend_score",
		"title":  "每日趋势评分",
		"type":   "bar",
		"data":   chartData,
		"series": []map[string]interface{}{{"key": "score", "name": "趋势评分"}},
		"xKey":   "date",
		"span":   6,
	}
}

// buildKeywordChartPayloads 从关键词汇总 facts 构建关键词专属图表
func buildKeywordChartPayloads(facts []map[string]interface{}) []interface{} {
	type kwEntry struct {
		keyword     string
		impressions float64
		clicks      float64
		orders      float64
		revenue     float64
		ctr         float64
		convRate    float64
	}
	var entries []kwEntry
	for _, fact := range facts {
		if toStringLoose(fact["factType"]) != "keyword_summary_fact" {
			continue
		}
		metric := workflowMap(fact["metric"])
		kw := strings.TrimSpace(toStringLoose(metric["keyword"]))
		if kw == "" {
			kw = strings.TrimSpace(toStringLoose(metric["搜索词"]))
		}
		if kw == "" {
			continue
		}
		entries = append(entries, kwEntry{
			keyword:     kw,
			impressions: workflowMustNumber(metric["曝光次数"]),
			clicks:      workflowMustNumber(metric["点击次数"]),
			orders:      workflowMustNumber(metric["成交单量"]),
			revenue:     workflowMustNumber(metric["成交金额"]),
			ctr:         workflowMustNumber(metric["点击率"]),
			convRate:    workflowMustNumber(metric["搜索转化率"]),
		})
	}
	if len(entries) == 0 {
		return []interface{}{}
	}
	// 按曝光降序取 Top 10
	sort.Slice(entries, func(i, j int) bool { return entries[i].impressions > entries[j].impressions })
	topN := entries
	if len(topN) > 10 {
		topN = topN[:10]
	}

	// 图表1：关键词曝光与点击 Top10（柱状图）
	barData := make([]map[string]interface{}, 0, len(topN))
	for _, e := range topN {
		barData = append(barData, map[string]interface{}{
			"keyword":    e.keyword,
			"impressions": e.impressions,
			"clicks":      e.clicks,
		})
	}
	// 图表2：关键词成交金额 Top10（柱状图）
	revEntries := make([]kwEntry, len(topN))
	copy(revEntries, topN)
	sort.Slice(revEntries, func(i, j int) bool { return revEntries[i].revenue > revEntries[j].revenue })
	revData := make([]map[string]interface{}, 0, len(revEntries))
	for _, e := range revEntries {
		revData = append(revData, map[string]interface{}{
			"keyword": e.keyword,
			"revenue": e.revenue,
			"orders":  e.orders,
		})
	}
	// 图表3：关键词 CTR 与转化率对比（柱状图）
	ctrData := make([]map[string]interface{}, 0, len(topN))
	for _, e := range topN {
		ctrData = append(ctrData, map[string]interface{}{
			"keyword":  e.keyword,
			"ctr":      e.ctr * 100, // 转为百分比
			"convRate": e.convRate * 100,
		})
	}

	return []interface{}{
		map[string]interface{}{
			"key":    "kw_impressions_clicks",
			"title":  "关键词曝光与点击 Top10",
			"type":   "bar",
			"data":   barData,
			"series": []map[string]interface{}{{"key": "impressions", "name": "曝光次数"}, {"key": "clicks", "name": "点击次数"}},
			"xKey":   "keyword",
			"span":   12,
		},
		map[string]interface{}{
			"key":    "kw_revenue",
			"title":  "关键词成交金额 Top10",
			"type":   "bar",
			"data":   revData,
			"series": []map[string]interface{}{{"key": "revenue", "name": "成交金额"}, {"key": "orders", "name": "成交单量"}},
			"xKey":   "keyword",
			"span":   12,
		},
		map[string]interface{}{
			"key":    "kw_ctr_conv",
			"title":  "关键词 CTR 与转化率对比",
			"type":   "bar",
			"data":   ctrData,
			"series": []map[string]interface{}{{"key": "ctr", "name": "点击率(%)"}, {"key": "convRate", "name": "转化率(%)"}},
			"xKey":   "keyword",
			"span":   12,
		},
	}
}

// buildDimensionChartPayloads 按分析维度构建专属图表
func buildDimensionChartPayloads(entryCode string, trendSeries []map[string]interface{}, facts []map[string]interface{}) []interface{} {
	chartData := buildTrendChartData(trendSeries)

	switch entryCode {
	case "overall-analysis", "monthly-summary":
		// 总体分析 & 月报：全量趋势图表
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartTraffic(chartData),
			trendChartROICTR(chartData),
			trendChartScore(chartData),
		}

	case "product-analysis":
		// 商品分析：成交金额与订单量 + 趋势评分
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	case "traffic-analysis":
		// 流量分析：流量趋势 + ROI/CTR
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartROICTR(chartData),
		}

	case "keyword-analysis":
		// 关键词分析：关键词专属图表
		return buildKeywordChartPayloads(facts)

	case "operation-planning":
		// 运营规划：成交趋势 + 评分
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	case "daily-summary":
		// 日报：成交金额与订单量
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
		}

	case "weekly-summary":
		// 周报：成交金额与订单量 + 流量趋势
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartTraffic(chartData),
		}

	// ---- 销售分析维度 ----
	case "sales-trend-diagnosis", "peak-valley-analysis", "anomaly-detection":
		// 销售趋势/峰谷/异常：成交趋势 + 流量趋势 + 评分
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartTraffic(chartData),
			trendChartScore(chartData),
		}

	case "promotion-effectiveness":
		// 促销效果：成交趋势 + ROI/CTR
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartROICTR(chartData),
		}

	case "sales-forecast":
		// 销售预测：成交趋势 + 评分（预测置信度）
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	// ---- 交易分析维度 ----
	case "revenue-composition", "revenue-forecast", "profit-analysis":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	// ---- 订单分析维度 ----
	case "order-trends", "avg-order-value", "return-analysis":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	// ---- 渠道分析维度 ----
	case "traffic-quality-score", "traffic-efficiency", "traffic-cost",
		"channel-efficiency", "channel-roi", "channel-strategy":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartROICTR(chartData),
		}

	// ---- 转化分析维度 ----
	case "funnel-diagnosis", "conversion-bottleneck", "conversion-optimization":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartROICTR(chartData),
		}

	// ---- 用户行为维度 ----
	case "user-path", "page-dwell", "behavior-pattern":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartScore(chartData),
		}

	// ---- 营销分析维度 ----
	case "campaign-analysis", "ad-spend-analysis", "coupon-analysis",
		"marketing-roi", "brand-promotion":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartROICTR(chartData),
		}

	// ---- 搜索流量分析维度 ----
	case "search-trend-diagnosis", "search-traffic-composition", "search-traffic-forecast":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartScore(chartData),
		}

	case "search-conversion-analysis", "search-bounce-analysis", "search-intent-matching":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartTraffic(chartData),
			trendChartROICTR(chartData),
		}

	// ---- 关键词价值/策略分析维度 ----
	case "keyword-roi-analysis", "keyword-competition", "long-tail-keywords",
		"keyword-product-suggestion", "keyword-bidding-strategy", "keyword-combo-optimization":
		return buildKeywordChartPayloads(facts)

	// ---- 客户分析维度 ----
	case "customer-analysis":
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}

	default:
		if len(chartData) == 0 {
			return []interface{}{}
		}
		return []interface{}{
			trendChartSalesOrders(chartData),
			trendChartScore(chartData),
		}
	}
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func stringSliceFromAny(value interface{}) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []interface{}:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			text := strings.TrimSpace(toStringLoose(item))
			if text != "" {
				items = append(items, text)
			}
		}
		return items
	default:
		text := strings.TrimSpace(toStringLoose(value))
		if text == "" {
			return []string{}
		}
		return []string{text}
	}
}

func workflowResolvedFinalOutput(execCtx *workflowExecutionContext) interface{} {
	lastOutput, ok := execCtx.Values["lastOutput"].(map[string]interface{})
	if !ok || len(lastOutput) == 0 {
		return execCtx.Values["lastOutput"]
	}
	if nested, exists := lastOutput["finalOutput"]; exists {
		if nestedMap, ok := nested.(map[string]interface{}); ok && workflowOutputIsValidationOnly(nestedMap) {
			if businessOutput, exists := execCtx.Values["lastBusinessOutput"]; exists {
				return businessOutput
			}
		}
		return nested
	}
	if workflowOutputIsValidationOnly(lastOutput) {
		if businessOutput, exists := execCtx.Values["lastBusinessOutput"]; exists {
			return businessOutput
		}
	}
	return lastOutput
}

func workflowOutputIsValidationOnly(output map[string]interface{}) bool {
	if len(output) == 0 {
		return false
	}
	_, hasValid := output["valid"]
	_, hasMessage := output["message"]
	if !hasValid || !hasMessage {
		return false
	}
	for key := range output {
		switch key {
		case "valid", "message":
		default:
			return false
		}
	}
	return true
}

func workflowOutputIsBusinessResult(output map[string]interface{}) bool {
	if len(output) == 0 {
		return false
	}
	for _, key := range []string{"reportTable", "reportRows", "reportColumns", "persistableFacts", "persistedFacts", "curatedFacts", "metadataOnlyData", "analysisSummary", "chartPayloads"} {
		if _, exists := output[key]; exists {
			return true
		}
	}
	if nested, ok := output["finalOutput"].(map[string]interface{}); ok {
		return workflowOutputIsBusinessResult(nested)
	}
	return false
}

func defaultCollectTaskSourceType(bizModule string) string {
	switch strings.TrimSpace(bizModule) {
	case "ad_analysis":
		return "ad_analysis"
	case "keyword_analysis":
		return "keyword_analysis"
	case "sku_analysis":
		return "sku_analysis"
	case "review_analysis":
		return "review_analysis"
	default:
		return "report_analysis"
	}
}

func (a *app) loadWorkflowShopOperationData(execCtx *workflowExecutionContext) (map[string]interface{}, error) {
	condition, args := buildWorkflowScopeCondition(execCtx.MerchantUser.MerchantID, execCtx.Request.ShopID, "merchant_id", "shop_id")
	rows, err := a.db.Query(fmt.Sprintf(`SELECT id, shop_id, fact_date, data_category, metrics_json, source_ref
		FROM shop_operational_daily
		WHERE %s AND fact_date >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)
		ORDER BY fact_date ASC`, condition), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	factList := make([]map[string]interface{}, 0)
	factTextLines := make([]string, 0)
	for rows.Next() {
		var (
			id, shopID, sourceRef string
			factDate time.Time
			dataCategory, metricsJSON string
		)
		if err := rows.Scan(&id, &shopID, &factDate, &dataCategory, &metricsJSON, &sourceRef); err != nil {
			return nil, err
		}
		var metrics map[string]interface{}
		if jsonErr := json.Unmarshal([]byte(metricsJSON), &metrics); jsonErr != nil {
			metrics = map[string]interface{}{}
		}
		factType := "shop_daily_fact"
		if strings.Contains(dataCategory, "product") || strings.Contains(dataCategory, "sku") {
			factType = "sku_daily_fact"
		}
		fact := map[string]interface{}{
			"id":           id,
			"factType":     factType,
			"factDate":     factDate.UTC().Format("2006-01-02"),
			"qualityScore": 100,
			"dimension":    map[string]interface{}{"data_category": dataCategory, "shop_id": shopID},
			"metric":       metrics,
			"sourceRef":    sourceRef,
		}
		factList = append(factList, fact)
		factTextLines = append(factTextLines, fmt.Sprintf("%s [%s/%s] %s", factDate.UTC().Format("2006-01-02"), dataCategory, factType, buildCuratedFactSummary(metrics)))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 关键词排名数据存储在独立的 search_keyword_ranking 表，需单独加载
	kwRows, err := a.db.Query(fmt.Sprintf(`SELECT id, shop_id, fact_date, sku_id, product_name, keyword, metrics_json, source_file_name
		FROM search_keyword_ranking
		WHERE %s AND fact_date >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)
		ORDER BY fact_date ASC`, condition), args...)
	if err == nil {
		defer kwRows.Close()
		for kwRows.Next() {
			var (
				kwID, kwShopID, skuID, productName, keyword, kwMetricsJSON, kwSourceFile string
				kwFactDate  time.Time
			)
			if err := kwRows.Scan(&kwID, &kwShopID, &kwFactDate, &skuID, &productName, &keyword, &kwMetricsJSON, &kwSourceFile); err != nil {
				continue
			}
			var kwMetrics map[string]interface{}
			if jsonErr := json.Unmarshal([]byte(kwMetricsJSON), &kwMetrics); jsonErr != nil {
				kwMetrics = map[string]interface{}{}
			}
			// 确保关键词字段存在于 metric 中，供 buildKeywordAnalysisText 提取
			kwMetrics["搜索词"] = keyword
			kwMetrics["keyword"] = keyword
			if skuID != "" {
				kwMetrics["skuid"] = skuID
			}
			if productName != "" {
				kwMetrics["商品名称"] = productName
			}
			fact := map[string]interface{}{
				"id":           kwID,
				"factType":     "keyword_ranking_fact",
				"factDate":     kwFactDate.UTC().Format("2006-01-02"),
				"qualityScore": 100,
				"dimension":    map[string]interface{}{"data_category": "search_keyword_ranking", "shop_id": kwShopID, "sku_id": skuID},
				"metric":       kwMetrics,
				"sourceRef":    kwSourceFile,
			}
			factList = append(factList, fact)
			factTextLines = append(factTextLines, fmt.Sprintf("%s [search_keyword_ranking/keyword_ranking_fact] %s", kwFactDate.UTC().Format("2006-01-02"), buildCuratedFactSummary(kwMetrics)))
		}
	}

	// 加载关键词二次分析汇总数据（keyword_analysis_summary）
	kasRows, err := a.db.Query(fmt.Sprintf(`SELECT keyword, fact_date, sku_count, total_impressions, total_clicks,
		total_orders, total_revenue, total_items_sold, total_buyers, avg_rank, best_rank, worst_rank,
		avg_click_rate, avg_conversion_rate, avg_order_value, search_volume_range, keyword_tier,
		top_sku_id, top_sku_revenue, price_range_min, price_range_max, brands, categories
		FROM keyword_analysis_summary
		WHERE %s AND fact_date >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)
		ORDER BY total_impressions DESC`, condition), args...)
	if err == nil {
		defer kasRows.Close()
		for kasRows.Next() {
			var (
				kasKeyword, kasFactDateStr, kasSearchVolume, kasTier, kasTopSku, kasBrands, kasCats string
				kasSkuCount, kasTotalImp, kasTotalClicks, kasTotalOrders, kasTotalItems, kasTotalBuyers int
				kasBestRank, kasWorstRank int
				kasTotalRevenue, kasAvgRank, kasAvgClickRate, kasAvgConvRate, kasAvgOrderVal, kasTopSkuRev, kasPriceMin, kasPriceMax float64
			)
			if err := kasRows.Scan(&kasKeyword, &kasFactDateStr, &kasSkuCount, &kasTotalImp, &kasTotalClicks,
				&kasTotalOrders, &kasTotalRevenue, &kasTotalItems, &kasTotalBuyers, &kasAvgRank, &kasBestRank, &kasWorstRank,
				&kasAvgClickRate, &kasAvgConvRate, &kasAvgOrderVal, &kasSearchVolume, &kasTier,
				&kasTopSku, &kasTopSkuRev, &kasPriceMin, &kasPriceMax, &kasBrands, &kasCats); err != nil {
				continue
			}
			kasMetrics := map[string]interface{}{
				"搜索词":         kasKeyword,
				"keyword":       kasKeyword,
				"曝光次数":         float64(kasTotalImp),
				"点击次数":         float64(kasTotalClicks),
				"成交单量":         float64(kasTotalOrders),
				"成交金额":         kasTotalRevenue,
				"成交商品件数":      float64(kasTotalItems),
				"成交用户数":       float64(kasTotalBuyers),
				"商品排名":         kasAvgRank,
				"最佳排名":         float64(kasBestRank),
				"最差排名":         float64(kasWorstRank),
				"点击率":          kasAvgClickRate,
				"搜索转化率":       kasAvgConvRate,
				"成交客单价":       kasAvgOrderVal,
				"搜索人数范围":      kasSearchVolume,
				"关键词分级":       kasTier,
				"涉及SKU数":      float64(kasSkuCount),
				"最佳SKU":         kasTopSku,
				"最佳SKU成交额": kasTopSkuRev,
				"价格区间最低":    kasPriceMin,
				"价格区间最高":    kasPriceMax,
				"关联品牌":         kasBrands,
				"关联类目":         kasCats,
			}
			fact := map[string]interface{}{
				"id":           fmt.Sprintf("kas-%s-%s", kasFactDateStr, kasKeyword),
				"factType":     "keyword_summary_fact",
				"factDate":     kasFactDateStr,
				"qualityScore": 100,
				"dimension":    map[string]interface{}{"data_category": "keyword_analysis_summary", "keyword": kasKeyword, "keyword_tier": kasTier},
				"metric":       kasMetrics,
				"sourceRef":    "keyword_analysis_summary",
			}
			factList = append(factList, fact)
			factTextLines = append(factTextLines, fmt.Sprintf("%s [keyword_summary/%s] %s | 曝光%d 点击%d 成交%d单/%.2f元 CTR%.2f%% 转化率%.2f%% %s",
				kasFactDateStr, kasTier, kasKeyword, kasTotalImp, kasTotalClicks, kasTotalOrders, kasTotalRevenue,
				kasAvgClickRate*100, kasAvgConvRate*100, kasSearchVolume))
		}
	}

	// 加载商品SKU快照数据（product_sku_snapshot）
	productSnapshotText := ""
	skuSnapRows, err := a.db.Query(fmt.Sprintf(`SELECT sku_id, product_name, jd_price, brand, category_l4, shop_id
		FROM product_sku_snapshot
		WHERE %s
		ORDER BY jd_price DESC`, condition), args...)
	if err == nil {
		defer skuSnapRows.Close()
		skuSnapLines := make([]string, 0)
		for skuSnapRows.Next() {
			var skuID, productName, jdPrice, brand, category, shopIDVal string
			if err := skuSnapRows.Scan(&skuID, &productName, &jdPrice, &brand, &category, &shopIDVal); err != nil {
				continue
			}
			skuSnapLines = append(skuSnapLines, fmt.Sprintf("SKU=%s | 商品名称=%s | 京东价=%s | 品牌=%s | 类目=%s", skuID, productName, jdPrice, brand, category))
		}
		if len(skuSnapLines) > 0 {
			productSnapshotText = strings.Join(skuSnapLines, "\n")
		}
	}

	// 加载商品SPU快照数据（product_spu_snapshot）
	spuSnapRows, err := a.db.Query(fmt.Sprintf(`SELECT spu_id, product_name, brand, category_l3, shop_id
		FROM product_spu_snapshot
		WHERE %s`, condition), args...)
	if err == nil {
		defer spuSnapRows.Close()
		for spuSnapRows.Next() {
			var spuID, productName, brand, category, shopIDVal string
			if err := spuSnapRows.Scan(&spuID, &productName, &brand, &category, &shopIDVal); err != nil {
				continue
			}
			productSnapshotText += fmt.Sprintf("\nSPU=%s | 商品名称=%s | 品牌=%s | 类目=%s", spuID, productName, brand, category)
		}
	}

	// 加载流量渠道数据（channel_operational_daily）
	channelText := ""
	chanRows, err := a.db.Query(fmt.Sprintf(`SELECT fact_date, channel_l1, channel_l2, metrics_json
		FROM channel_operational_daily
		WHERE %s AND fact_date >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)
		ORDER BY fact_date ASC`, condition), args...)
	if err == nil {
		defer chanRows.Close()
		chanLines := make([]string, 0)
		for chanRows.Next() {
			var chanDate time.Time
			var chanL1, chanL2, chanMetricsJSON string
			if err := chanRows.Scan(&chanDate, &chanL1, &chanL2, &chanMetricsJSON); err != nil {
				continue
			}
			var chanMetrics map[string]interface{}
			if jsonErr := json.Unmarshal([]byte(chanMetricsJSON), &chanMetrics); jsonErr != nil {
				chanMetrics = map[string]interface{}{}
			}
			chanLines = append(chanLines, fmt.Sprintf("%s [%s/%s] %s", chanDate.UTC().Format("2006-01-02"), chanL1, chanL2, buildCuratedFactSummary(chanMetrics)))
		}
		if len(chanLines) > 0 {
			channelText = strings.Join(chanLines, "\n")
		}
	}

	// 加载流量渠道汇总数据（channel_operational_summary）
	chanSumRows, err := a.db.Query(fmt.Sprintf(`SELECT fact_date, channel, metrics_json
		FROM channel_operational_summary
		WHERE %s AND fact_date >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)
		ORDER BY fact_date ASC`, condition), args...)
	if err == nil {
		defer chanSumRows.Close()
		for chanSumRows.Next() {
			var chanSumDate time.Time
			var chanSumChannel, chanSumMetricsJSON string
			if err := chanSumRows.Scan(&chanSumDate, &chanSumChannel, &chanSumMetricsJSON); err != nil {
				continue
			}
			var chanSumMetrics map[string]interface{}
			if jsonErr := json.Unmarshal([]byte(chanSumMetricsJSON), &chanSumMetrics); jsonErr != nil {
				chanSumMetrics = map[string]interface{}{}
			}
			channelText += fmt.Sprintf("\n%s [汇总/%s] %s", chanSumDate.UTC().Format("2006-01-02"), chanSumChannel, buildCuratedFactSummary(chanSumMetrics))
		}
	}

	// 加载灵活数据（merchant_flexible_facts）——用户上传的非标准格式数据经 AI 灵活入库后存入此表
	flexRows, err := a.db.Query(fmt.Sprintf(`SELECT id, shop_id, data_subject, fact_date, dimensions_json, metrics_json, summary_text, source_file_name
		FROM merchant_flexible_facts
		WHERE %s
		ORDER BY fact_date ASC`, condition), args...)
	if err == nil {
		defer flexRows.Close()
		for flexRows.Next() {
			var (
				flexID, flexShopID, dataSubject, dimsJSON, flexMetricsJSON, sourceFile string
				flexFactDate                                                            sql.NullTime
				summaryText                                                             sql.NullString
			)
			if err := flexRows.Scan(&flexID, &flexShopID, &dataSubject, &flexFactDate, &dimsJSON, &flexMetricsJSON, &summaryText, &sourceFile); err != nil {
				continue
			}
			var flexMetrics map[string]interface{}
			if jsonErr := json.Unmarshal([]byte(flexMetricsJSON), &flexMetrics); jsonErr != nil {
				flexMetrics = map[string]interface{}{}
			}
			factDateStr := ""
			if flexFactDate.Valid {
				factDateStr = flexFactDate.Time.UTC().Format("2006-01-02")
			}
			fact := map[string]interface{}{
				"id":           flexID,
				"factType":     "flexible_fact",
				"factDate":     factDateStr,
				"qualityScore": 100,
				"dimension":    map[string]interface{}{"data_subject": dataSubject, "shop_id": flexShopID},
				"metric":       flexMetrics,
				"sourceRef":    sourceFile,
			}
			factList = append(factList, fact)
			summary := strings.TrimSpace(summaryText.String)
			if summary == "" {
				summary = buildCuratedFactSummary(flexMetrics)
			}
			factTextLines = append(factTextLines, fmt.Sprintf("%s [%s/flexible] %s", factDateStr, dataSubject, summary))
		}
	}

	factText := "当前店铺尚无运营数据。"
	if len(factTextLines) > 0 {
		factText = strings.Join(factTextLines, "\n")
	}

	// 采集流程组汇总报告（merchant_daily_data source_type=flow_daily）作为全量历史数据源：
	// 客户端内置浏览器自动采集京东商家后台逐页归类 → 汇总分析入库的 JSON，
	// 读取全部并把各日结构化汇总文本并入事实数据，供后续所有 AI 分析节点先跨期汇总、再按主题生成。
	flowDailyText := a.buildFlowDailyFactsText(execCtx.MerchantUser.MerchantID, execCtx.Request.ShopID)
	if flowDailyText != "" {
		if len(factTextLines) == 0 {
			factText = "当前店铺尚无历史运营数据，但已有历史采集汇总报告（flow_daily）如下。"
		}
		factText += "\n\n【历史采集汇总报告（flow_daily）】\n" + flowDailyText
	}

	// 行业热搜词榜（关键词分析维度专属）：把商家后台采集的「行业热搜词」页
	// 指标（真实值 + 缺失模拟填充）注入事实文本，使该维度报告完全以热搜词为起草底料。
	hotKeywordText := ""
	if execCtx.Request.BusinessEntryCode == industryKeywordAnalysisEntryCode {
		if t := a.buildHotKeywordFactsText(execCtx.MerchantUser.ID, execCtx.MerchantUser.MerchantID); t != "" {
			hotKeywordText = "【行业热搜词榜（店铺数据·细分行业实采）】\n" + t
			factText += "\n\n" + hotKeywordText
		}
	}

	// 店铺身份锚点（2026-09-15）：行业榜单等分组是全行业商家排名列表，历史上 AI 曾把
	// 榜单中的同品牌竞品店铺（如「XX旗舰店」）误认为本店主体写入报告（张冠李戴）。
	// 在主数据上下文最前注入权威店铺名称（京麦店铺信息页实采同步值）作为判定依据：
	// 仅名称完全一致的榜单条目才是本店，其余均为竞品，禁止作为本店主体描述。
	shopName := strings.TrimSpace(execCtx.MerchantUser.PrimaryShopName)
	if shopName == "" && strings.TrimSpace(execCtx.Request.ShopID) != "" {
		var sName string
		if err := a.db.QueryRow(`SELECT shop_name FROM shops WHERE id = ? LIMIT 1`,
			execCtx.Request.ShopID).Scan(&sName); err == nil {
			shopName = strings.TrimSpace(sName)
		}
	}
	if shopName != "" {
		anchor := "【本店铺身份锚点（最高优先级判定依据）】\n" +
			"本店铺名称：《" + shopName + "》（来源：京东京麦「店铺信息」页实采，平台权威同步值）。\n" +
			"1. 数据中的「行业榜单」「行业商家交易榜」「商品交易榜」「行业成交TOP店铺」等分组是全行业商家排名列表：仅当条目名称与本店铺名称完全一致时，才是本店在榜单中的排名；\n" +
			"2. 其余榜单条目（包括同品牌的其他店铺，如各类旗舰店/专卖店/专营店变体）一律是竞品店铺，严禁在报告中把任何竞品店铺名称描述为本店铺主体或「当前店铺主体」，也不得将竞品的经营数据当作本店数据分析；\n" +
			"3. 本店铺自身的经营结论必须以非榜单分组（店铺指标/本店数据类）中的数值为准。"
		factText = anchor + "\n\n" + factText
	}

	// 获取当前时间和行业信息用于兜底
	now := time.Now().UTC()
	// 默认使用综合电商行业基准，用户可配置
	industry := "general"

	// 判断是否无数据
	hasData := len(factList) > 0 || factTextLines != nil || flowDailyText != "" || hotKeywordText != ""

	// 无数据时，生成市场环境兜底信息
	var marketContext string
	var noDataFallbackReport map[string]interface{}
	if !hasData {
		marketContext = getMarketContext(now, industry)
		// 生成各维度兜底报告
		noDataFallbackReport = buildNoDataFallbackReport(execCtx.Request.BusinessEntryCode, industry, now)
		log.Printf("[workflow] No data detected for shop %s, generating fallback report", execCtx.Request.ShopID)
	}

	log.Printf("[workflow] loadWorkflowShopOperationData: %d facts loaded (incl. keyword_ranking + keyword_summary), factsTextLen=%d, productSnapshotLen=%d, channelTextLen=%d", len(factList), len(factText), len(productSnapshotText), len(channelText))

	return map[string]interface{}{
		"collectTask": map[string]interface{}{
			"shopId":      execCtx.Request.ShopID,
			"merchantId":  execCtx.MerchantUser.MerchantID,
			"sourceType":  "shop_operational_daily",
			"status":      "loaded",
		},
		"collectTaskFacts":       factList,
		"collectTaskFactsText":   factText,
		"collectTaskSummary":     fmt.Sprintf("已从店铺运营数据库装载 %d 条日运营记录。", len(factList)),
		"collectTaskStats": map[string]interface{}{
			"factCount":       len(factList),
			"hasData":         hasData,
			"industry":        industry,
			"marketContext":   marketContext,
			"noDataFallback":  noDataFallbackReport,
		},
		"productSnapshotText": productSnapshotText,
		"channelText":         channelText,
	}, nil
}

// buildFlowDailyFactsText 读取店铺历史采集流程组汇总报告（merchant_daily_data source_type=flow_daily），
// 将各日入库的汇总 JSON（summary_json.structured：date/summary/dataGroups/insights/risks）重新组织为
// 四段式固定预算文本，供 AI 先跨期汇总、再按分析主题生成报告；无数据时返回空字符串。
//
// 用户每天采集一次，若逐日展开，提示词体积会随采集天数线性增长并最终触发下游截断（截断在尾部，
// 会切掉最新采集日）。四段式固定预算使体积与采集天数解耦：采集 7 天与 365 天的体积一致。
func (a *app) buildFlowDailyFactsText(merchantID, shopID string) string {
	// 累计天数仅用于头部说明（不随天数加载全部明细，明细只取最近有限行）
	var totalDays int
	var minDate sql.NullString
	if err := a.db.QueryRow(`SELECT COUNT(DISTINCT fact_date), MIN(fact_date)
		FROM merchant_daily_data WHERE merchant_id = ? AND shop_id = ? AND source_type = 'flow_daily'`,
		merchantID, shopID).Scan(&totalDays, &minDate); err != nil || totalDays == 0 {
		return ""
	}

	rows, err := a.db.Query(`SELECT fact_date, summary_json FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND source_type = 'flow_daily'
		ORDER BY fact_date DESC, updated_at DESC LIMIT ?`, merchantID, shopID, flowDailyRowScanLimit)
	if err != nil {
		return ""
	}
	defer rows.Close()

	seen := map[string]bool{}
	days := make([]flowDailyDayParsed, 0, 64)
	for rows.Next() {
		var factDate, sumText string
		if err := rows.Scan(&factDate, &sumText); err != nil {
			continue
		}
		factDate = strings.TrimSpace(factDate)
		if factDate == "" || seen[factDate] {
			continue
		}
		var summary map[string]interface{}
		if err := json.Unmarshal([]byte(sumText), &summary); err != nil {
			continue
		}
		seen[factDate] = true
		days = append(days, parseFlowDailyDaySummary(factDate, summary))
	}
	if len(days) == 0 {
		return ""
	}
	// 查询按日期倒序，翻转为升序（聚合与事件检测都按时间正序处理）
	for i, j := 0, len(days)-1; i < j; i, j = i+1, j-1 {
		days[i], days[j] = days[j], days[i]
	}
	latest := days[len(days)-1].date

	var sb strings.Builder
	sb.WriteString("以下为该店铺历史采集汇总报告（累计 ")
	sb.WriteString(strconv.Itoa(totalDays))
	sb.WriteString(" 天采集记录")
	if earliest := flowDailyDatePart(minDate.String); earliest != "" && earliest != latest {
		sb.WriteString("，覆盖 ")
		sb.WriteString(earliest)
		sb.WriteString(" ～ ")
		sb.WriteString(latest)
	}
	sb.WriteString("）。为控制上下文体积，多日数据按五段固定预算组织：①最新采集日完整明细 ②近 ")
	sb.WriteString(strconv.Itoa(flowDailyRecentDays))
	sb.WriteString(" 日核心指标摘录 ③渠道 × 指标聚合表 ④店铺核心指标 × 多日聚合表（最新 / 近7日均 / 近30日均 / 近90日均 / 环比 / 趋势）⑤结构变化与异常事件。" +
		"更早日期不再逐日展开，其信息已由第③④⑤段吸收，因此采集天数继续增长也不会增加篇幅。" +
		"第②段每日摘录除店铺核心指标外，还包括该日「搜索」渠道的商详浏览量、商详访客数、引入成交金额与访客-成交转化率；" +
		"需要按日期展开搜索指标序列时直接取该段每天的值，不得因为指标来自渠道维度而留空。")
	sb.WriteString("请先整体汇总这些多日数据得出经营结论，再依据本次分析主题在各段数据中引用证据生成报告。")
	// 最新采集日锚点：强制 AI 在所有按日期对比的表格中纳入最新一天，
	// 避免只对比更早日期或虚构「最新日明细缺失」。
	sb.WriteString("\n其中最新采集日为 ")
	sb.WriteString(latest)
	sb.WriteString("，所有按日期对比的表格都必须把该日作为一列纳入对比，严禁遗漏该日或声称该日数据缺失。" +
		"第②段列出的每一个采集日也都是有效采集日：按日期展开的表格必须逐日列出这些日期，" +
		"不得因为个别指标为空就整行/整列省略某一天；某指标当日确实未采集到时不要输出该指标，" +
		"严禁用「—」「-」「/」等占位符占用单元格（本报告任何位置都不允许出现占位数据）。" +
		"严禁把同行对比值（同行/同级/均值）当成本店数值引用。")

	sb.WriteString("\n\n【一、最新采集日完整明细（")
	sb.WriteString(latest)
	sb.WriteString("）】\n")
	sb.WriteString(flowDailyTodaySection(days[len(days)-1], flowDailyTodayBytes))

	if recent := flowDailyRecentSection(days, flowDailyRecentBytes); recent != "" {
		sb.WriteString("\n【二、近 ")
		sb.WriteString(strconv.Itoa(flowDailyRecentDays))
		sb.WriteString(" 日核心指标摘录（按日期正序；最新日已在第①段完整展开）】\n")
		sb.WriteString(recent)
	}
	if agg := flowDailyAggregateSection(days, latest, flowDailyAggBytes); agg != "" {
		sb.WriteString("\n【三、渠道 × 指标聚合表】\n")
		sb.WriteString("口径：数值为采集原文渠道明细的确定性聚合；环比优先取采集原文环比，缺失时按上一可用采集日计算；" +
			"均值为窗口内可用采集日均值，括号内 N 为参与计算的采集日数（N=1 时该均值等同于最新值快照，趋势不可判定，显示为「样本不足」）。\n")
		sb.WriteString(agg)
	}
	if store := flowDailyStoreAggregateSection(days, latest, flowDailyStoreAggBytes); store != "" {
		sb.WriteString("\n【四、店铺核心指标 × 多日聚合表（跨全量采集日的确定性聚合，用于跨月视角）】\n")
		sb.WriteString("口径：数值取自各采集日的核心指标；环比为最新采集日相对上一可用采集日；" +
			"均值为窗口内可用采集日均值，括号内 N 为参与计算的采集日数（N=1 时该均值等同于最新值快照，趋势不可判定，显示为「样本不足」）。\n")
		sb.WriteString(store)
	}
	if events := flowDailyEventSection(days, latest, flowDailyEventBytes); events != "" {
		sb.WriteString("\n【五、结构变化与异常事件（确定性计算，可直接作为拐点与归因证据）】\n")
		sb.WriteString(events)
	}

	out := strings.TrimSpace(sb.String())
	log.Printf("[flow-facts] flow_daily 事实文本：累计 %d 天，本次输出 %d 字节（五段固定预算 %d）",
		totalDays, len(out), flowDailyMaxBytes)
	return out
}

// ── flow_daily 多日事实文本：五段式固定预算（2026-09-19，2026-09-20 增段4）──
//
// 用户每天采集一次，逐日展开会使提示词体积随采集天数线性增长，最终触发下游截断
// （截断在尾部，会切掉最新采集日）。这里把多日数据重新组织为五段固定预算，使提示词
// 体积与采集天数解耦（采集 7 天与 365 天的体积一致）：
//
//	段1 最新采集日完整明细（含渠道全指标）
//	段2 近 7 日核心指标摘录（每日 8-12 条）
//	段3 渠道 × 指标聚合表（最新 / 近7日均 / 近30日均 / 环比 / 趋势，Go 确定性计算）
//	段4 店铺核心指标 × 多日聚合表（最新 / 7日 / 30日 / 90日均 / 环比 / 趋势）
//	段5 结构变化与异常事件（断崖日 / 占比跃迁 / 排名跃迁 / 采集缺口 / 渠道增减）
//
// 段3 只聚合渠道维度，店铺级核心指标若仅靠段2 则只剩近 7 日，第 8~365 天的店铺数据
// 会在提示词中彻底消失；段4 用于补齐该缺口，使店铺级指标同样具备跨月视角。
//
// 各段独立预算，超限时按「少印几行 + 注明省略条数」降级，不做字节级硬截断，
// 保证最新采集日完整、所有数值不会被拦腰截断。各段预算之和 + 头部说明 ≤ flowDailyMaxBytes。
const (
	flowDailyMaxBytes      = 20000
	flowDailyTodayBytes    = 7000
	flowDailyRecentBytes   = 4500
	flowDailyAggBytes      = 4000
	flowDailyStoreAggBytes = 2000
	flowDailyEventBytes    = 2000

	flowDailyRecentDays      = 7
	flowDailyAggWindowDays   = 30
	flowDailyStoreWindowDays = 90
	flowDailyCorePerDay      = 12
	flowDailyAggMaxChan      = 12
	flowDailyEventMaxRow     = 24
	flowDailyRowScanLimit    = 400
)

// flowDailyCorePicklist 段2 / 段4 采信的核心指标（顺序即展示顺序）
var flowDailyCorePicklist = []string{
	"成交金额", "成交单量", "成交客户数", "客单价", "成交转化率",
	"店铺访客数", "商品访客数", "店铺浏览量", "商品浏览量", "商品曝光人数", "商品曝光次数", "UV价值",
}

// flowDailyGroupPriority 段1 分组保留优先级（越靠前越先占用预算；未命中的分组排在最后）
var flowDailyGroupPriority = []string{
	"流量概况", "交易概况", "商品概况", "商品明细", "搜索核心指标", "搜索数据概览",
	"流量来源渠道结构", "行业大盘", "品牌与类目构成", "地域构成", "热门关键词热搜榜",
}

type flowDailyCoreItem struct {
	name string
	text string
	num  float64
	hasN bool
}

// flowDailyChanDay 单日单渠道的指标值与采集原文环比（比率/环比均已归一为小数）
type flowDailyChanDay struct {
	values  map[string]float64
	compare map[string]float64
}

type flowDailyDayParsed struct {
	date      string
	summary   map[string]interface{}
	groups    []flowFactGroup
	core      []flowDailyCoreItem
	search    []flowDailyCoreItem // 搜索渠道核心指标（来自「流量来源渠道结构（采集原文）」分组）
	coreNums  map[string]float64
	channels  map[string]*flowDailyChanDay
	totalText string
}

type flowDailyAggPoint struct {
	date   string
	val    float64
	cmp    float64
	hasCmp bool
}

type flowDailyAggChannel struct {
	metrics map[string][]flowDailyAggPoint
}

type flowDailyEvent struct {
	rank int
	mag  float64
	text string
}

// parseFlowDailyDaySummary 把单日 summary_json 解析为四段共用的结构。
func parseFlowDailyDaySummary(defDate string, summary map[string]interface{}) flowDailyDayParsed {
	structured, _ := summary["structured"].(map[string]interface{})
	if structured == nil {
		structured = summary
	}
	day := flowDailyDayParsed{date: defDate, summary: summary, coreNums: map[string]float64{}}
	if sd := strings.TrimSpace(toStringLoose(structured["date"])); sd != "" {
		day.date = sd
	}
	day.totalText = strings.TrimSpace(toStringLoose(structured["summary"]))
	day.groups = flowDailyGroups(structured)
	day.core = flowDailyCoreItems(day.groups)
	day.search = flowDailySearchCoreItems(day.groups)
	for _, c := range day.core {
		if c.hasN {
			day.coreNums[c.name] = c.num
		}
	}
	day.channels = flowDailyChannels(day.groups)
	return day
}

// flowDailyGroups 把 structured.dataGroups 转为可复用的分组结构。
func flowDailyGroups(structured map[string]interface{}) []flowFactGroup {
	raw, _ := structured["dataGroups"].([]interface{})
	groups := make([]flowFactGroup, 0, len(raw))
	for _, gi := range raw {
		gm, _ := gi.(map[string]interface{})
		if gm == nil {
			continue
		}
		items, _ := gm["items"].([]interface{})
		g := flowFactGroup{Group: strings.TrimSpace(toStringLoose(gm["group"]))}
		for _, ii := range items {
			im, _ := ii.(map[string]interface{})
			if im == nil {
				continue
			}
			name := strings.TrimSpace(toStringLoose(im["name"]))
			// 剔除渠道（「全域联动流量」及其下级）不进入任何 AI 事实段落
			if excludedFlowChannelItem(name) {
				continue
			}
			g.Items = append(g.Items, flowFactItem{
				Name:  name,
				Value: strings.TrimSpace(toStringLoose(im["value"])),
				Unit:  strings.TrimSpace(toStringLoose(im["unit"])),
			})
		}
		if len(g.Items) == 0 || g.Group == "" {
			continue
		}
		groups = append(groups, g)
	}
	return groups
}

// flowDailyCoreItems 摘取当日店铺核心指标（含单位与数值）。
//
// 指标分散在多个归类分组里（交易类在「经营概览 / 核心经营指标 / 交易概况」，
// 曝光类在「流量概况」），必须跨组按优先级汇总；只取单一分组会让多数采集日的
// 成交金额、成交单量、转化率取空，报告按日期展开时该日显示为空。
func flowDailyCoreItems(groups []flowFactGroup) []flowDailyCoreItem {
	srcItems := flowCoreItemsFromGroups(groups)
	if len(srcItems) == 0 {
		return nil
	}
	items := make([]flowDailyCoreItem, 0, flowDailyCorePerDay)
	seen := map[string]bool{}
	for _, name := range flowDailyCorePicklist {
		if seen[name] {
			continue
		}
		it := flowFindItem(srcItems, name)
		if it == nil {
			continue
		}
		raw := strings.TrimSpace(it.Value)
		if raw == "" || raw == "-" {
			continue
		}
		seen[name] = true
		text := raw
		switch {
		case it.Unit == "%":
			text += "%"
		case it.Unit != "":
			text += " " + it.Unit
		}
		ci := flowDailyCoreItem{name: name, text: text}
		if v, ok := parseFlowDailyNumber(raw); ok {
			ci.num, ci.hasN = v, true
		}
		items = append(items, ci)
		if len(items) >= flowDailyCorePerDay {
			break
		}
	}
	return items
}

// flowDailySearchCoreMetrics 段2 附带的搜索渠道核心指标（顺序即展示顺序）。
//
// 搜索渠道指标只出现在「流量来源渠道结构（采集原文）」分组里，不在流量概况/核心指标
// 分组中；只按 flowDailyCorePicklist 摘取时，近 7 日摘录每天只剩店铺级指标，报告按
// 「指标 × 日期」展开搜索序列时历史日只能填「—」（仅最新日因段1 完整明细而拿到值）。
var flowDailySearchCoreMetrics = []struct {
	metric string
	label  string
}{
	{"引入商详浏览量", "搜索商详浏览量"},
	{"引入商详访客数", "搜索商详访客数"},
	{"引入成交金额", "搜索引入成交金额"},
	{"访客-成交转化率", "搜索访客成交转化率"},
}

// flowDailySearchCoreItems 从采集原文渠道结构中摘取「搜索」渠道的每日核心指标。
// 渠道标签可能带父级前缀（如 站内场域/搜索），按短标签匹配。
func flowDailySearchCoreItems(groups []flowFactGroup) []flowDailyCoreItem {
	src := findFlowGroup(groups, flowSourceDigestGroup)
	if src == nil {
		return nil
	}
	items := make([]flowDailyCoreItem, 0, len(flowDailySearchCoreMetrics))
	for _, m := range flowDailySearchCoreMetrics {
		for _, it := range src.Items {
			label, metric, isCompare := splitFlowDigestItemName(it.Name)
			if isCompare || metric != m.metric || flowDailyShortLabel(label) != "搜索" {
				continue
			}
			text := strings.TrimSpace(it.Value)
			if text == "" || text == "-" {
				continue
			}
			// 采集原文已带「%」或单位时直接沿用，避免重复追加
			switch {
			case it.Unit == "%" && !strings.HasSuffix(text, "%"):
				text += "%"
			case it.Unit != "" && it.Unit != "%" && !strings.HasSuffix(text, it.Unit):
				text += " " + it.Unit
			}
			ci := flowDailyCoreItem{name: m.label, text: text}
			if v, ok := parseFlowDailyNumber(text); ok {
				ci.num, ci.hasN = v, true
			}
			items = append(items, ci)
			break
		}
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

// flowDailyChannels 解析采集原文渠道结构分组（structured.flowSource 摘要）为渠道 → 指标值。
func flowDailyChannels(groups []flowFactGroup) map[string]*flowDailyChanDay {
	out := map[string]*flowDailyChanDay{}
	for gi := range groups {
		if groups[gi].Group != flowSourceDigestGroup {
			continue
		}
		for _, it := range groups[gi].Items {
			label, metric, isCompare := splitFlowDigestItemName(it.Name)
			if label == "" || metric == "" {
				continue
			}
			v, ok := parseFlowDailyNumber(it.Value)
			if !ok {
				continue
			}
			if flowSourceRateMetrics[metric] || strings.Contains(it.Value, "%") {
				v /= 100
			}
			cd := out[label]
			if cd == nil {
				cd = &flowDailyChanDay{values: map[string]float64{}, compare: map[string]float64{}}
				out[label] = cd
			}
			if isCompare {
				cd.compare[metric] = v
			} else {
				cd.values[metric] = v
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// splitFlowDigestItemName 拆解「渠道-指标(环比)」条目名；指标名本身含「-」，故用后缀匹配。
func splitFlowDigestItemName(name string) (label, metric string, isCompare bool) {
	name = strings.TrimSpace(name)
	for _, m := range flowSourceDigestCompareMetrics {
		if strings.HasSuffix(name, m+"环比") {
			return strings.TrimSuffix(name, "-"+m+"环比"), m, true
		}
	}
	for _, m := range flowSourceDigestMetrics {
		if strings.HasSuffix(name, "-"+m) {
			return strings.TrimSuffix(name, "-"+m), m, false
		}
	}
	return "", "", false
}

// parseFlowDailyNumber 清洗并解析数值：支持千分位与百分号；"-"/空返回 false。
func parseFlowDailyNumber(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "，", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimSuffix(s, "%")
	if s == "" || s == "-" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// flowDailyShiftDate 按天偏移 ISO 日期；解析失败返回空串。
func flowDailyShiftDate(iso string, days int) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

// flowDailyDatePart 把数据库 fact_date 列取出的值规整为 YYYY-MM-DD
// （DATE/DATETIME 列经驱动扫描会带 T00:00:00Z 后缀，直接打印会与 JSON 内的纯日期不一致）。
func flowDailyDatePart(v string) string {
	v = strings.TrimSpace(v)
	if idx := strings.IndexAny(v, "T "); idx > 0 {
		v = v[:idx]
	}
	return v
}

// flowDailyDateDiff 两个 ISO 日期之间相差的天数（to - from）。
func flowDailyDateDiff(from, to string) int {
	t1, err1 := time.Parse("2006-01-02", from)
	t2, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(t2.Sub(t1).Hours() / 24)
}

// flowDailyIsTotalLabel 判定渠道结构中的合计行（根节点，无层级分隔符）。
func flowDailyIsTotalLabel(label string) bool {
	if strings.Contains(label, "/") {
		return false
	}
	for _, kw := range []string{"全部", "合计", "总计", "整体"} {
		if strings.Contains(label, kw) {
			return true
		}
	}
	return false
}

// flowDailyTotalLabel 返回采集原文中的合计行标签（如「全部渠道」），无则空串。
func flowDailyTotalLabel(labels []string) string {
	for _, l := range labels {
		if flowDailyIsTotalLabel(l) {
			return l
		}
	}
	return ""
}

// flowDailyMemberLabels 返回可与合计行对齐比较的渠道标签：
// 优先取根节点的直接子渠道（层级深度 1）；无层级信息时回退到非合计的扁平标签。
func flowDailyMemberLabels(labels []string) []string {
	members := make([]string, 0, len(labels))
	for _, l := range labels {
		if strings.Count(l, "/") == 1 {
			members = append(members, l)
		}
	}
	if len(members) == 0 {
		for _, l := range labels {
			if strings.Contains(l, "/") || flowDailyIsTotalLabel(l) {
				continue
			}
			members = append(members, l)
		}
	}
	return members
}

// flowDailyLabelsOf 返回渠道映射中的全部标签（字典序，保证输出稳定）。
func flowDailyLabelsOf(chans map[string]*flowDailyChanDay) []string {
	labels := make([]string, 0, len(chans))
	for l := range chans {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	return labels
}

// flowDailyShortLabel 去掉「父渠道/」前缀，便于在文本中引用渠道名。
func flowDailyShortLabel(label string) string {
	if i := strings.LastIndex(label, "/"); i >= 0 {
		return label[i+1:]
	}
	return label
}

// renderFlowDailyGroup 追加一个数据分组文本块。
func renderFlowDailyGroup(sb *strings.Builder, g flowFactGroup) {
	if len(g.Items) == 0 {
		return
	}
	sb.WriteString("【")
	sb.WriteString(g.Group)
	sb.WriteString("】")
	for _, it := range g.Items {
		value := it.Value
		switch {
		case it.Unit == "%":
			value += "%"
		case it.Unit != "":
			value += " " + it.Unit
		}
		sb.WriteString("\n")
		sb.WriteString(it.Name)
		sb.WriteString("：")
		sb.WriteString(value)
	}
	sb.WriteString("\n")
}

// flowDailyTodaySection 段1：最新采集日完整明细。完整渲染放得下就整体输出；
// 放不下时按分组优先级逐块保留，低优先级分组整体省略并注明数量（不做字节级截断）。
func flowDailyTodaySection(day flowDailyDayParsed, budget int) string {
	type block struct {
		rank int
		seq  int
		text string
	}
	blocks := make([]block, 0, len(day.groups)+3)
	seq := 0
	if day.totalText != "" {
		blocks = append(blocks, block{rank: -1, seq: seq, text: "【总体结论】" + day.totalText + "\n"})
		seq++
	}
	for _, g := range day.groups {
		var gb strings.Builder
		renderFlowDailyGroup(&gb, g)
		blocks = append(blocks, block{rank: flowDailyGroupRank(g.Group), seq: seq, text: gb.String()})
		seq++
	}
	structured, _ := day.summary["structured"].(map[string]interface{})
	if structured == nil {
		structured = day.summary
	}
	for _, key := range []string{"insights", "risks"} {
		arr, _ := structured[key].([]interface{})
		if len(arr) == 0 {
			continue
		}
		label := "经营洞察"
		if key == "risks" {
			label = "风险提示"
		}
		var vb strings.Builder
		vb.WriteString("【" + label + "】")
		for _, vi := range arr {
			vb.WriteString("\n" + strings.TrimSpace(fmt.Sprintf("%v", vi)))
		}
		vb.WriteString("\n")
		blocks = append(blocks, block{rank: 200, seq: seq, text: vb.String()})
		seq++
	}
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].rank != blocks[j].rank {
			return blocks[i].rank < blocks[j].rank
		}
		return blocks[i].seq < blocks[j].seq
	})
	var sb strings.Builder
	total, skipped := 0, 0
	for _, b := range blocks {
		if b.text == "" {
			continue
		}
		if total > 0 && total+len(b.text) > budget {
			skipped++
			continue
		}
		sb.WriteString(b.text)
		total += len(b.text)
	}
	if skipped > 0 {
		sb.WriteString(fmt.Sprintf("（当日另有 %d 个数据分组因篇幅省略，其关键指标已并入第二、三段）\n", skipped))
	}
	if sb.Len() == 0 {
		return "（当日无可用明细）\n"
	}
	return sb.String()
}

// flowDailyGroupRank 分组保留优先级（未命中关键词的排在最后）。
func flowDailyGroupRank(name string) int {
	for i, kw := range flowDailyGroupPriority {
		if strings.Contains(name, kw) {
			return i
		}
	}
	return len(flowDailyGroupPriority)
}

// flowDailyRecentSection 段2：近 N 日核心指标摘录。先按「新 → 旧」挑选能放进预算的天数，
// 再按时间正序输出，避免尾部截断丢掉最新日（最新日本身已在段1完整展开）。
func flowDailyRecentSection(days []flowDailyDayParsed, budget int) string {
	if len(days) <= 1 {
		return ""
	}
	hist := days[:len(days)-1]
	if len(hist) > flowDailyRecentDays {
		hist = hist[len(hist)-flowDailyRecentDays:]
	}
	picked := make([]string, 0, len(hist))
	total := 0
	for i := len(hist) - 1; i >= 0; i-- {
		line := flowDailyCoreLine(hist[i])
		if line == "" {
			continue
		}
		if total > 0 && total+len(line) > budget {
			break
		}
		total += len(line)
		picked = append(picked, line)
	}
	if len(picked) == 0 {
		return ""
	}
	for i, j := 0, len(picked)-1; i < j; i, j = i+1, j-1 {
		picked[i], picked[j] = picked[j], picked[i]
	}
	out := strings.Join(picked, "")
	if omitted := len(hist) - len(picked); omitted > 0 {
		out += fmt.Sprintf("（另有 %d 天摘录因篇幅省略）\n", omitted)
	}
	return out
}

func flowDailyCoreLine(d flowDailyDayParsed) string {
	items := d.core
	if len(d.search) > 0 {
		// 不改动 d.core 底层数组（后续段4 仍按 d.core/coreNums 聚合）
		items = append(append([]flowDailyCoreItem{}, d.core...), d.search...)
	}
	if len(items) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(d.date)
	sb.WriteString("｜")
	for i, c := range items {
		if i > 0 {
			sb.WriteString("  ")
		}
		sb.WriteString(c.name)
		sb.WriteString("=")
		sb.WriteString(c.text)
	}
	sb.WriteString("\n")
	return sb.String()
}

// flowDailyAggregateSection 段3：渠道 × 指标聚合表。全部由 Go 确定性计算（不可交给 AI，误差会累积）。
func flowDailyAggregateSection(days []flowDailyDayParsed, latest string, budget int) string {
	agg := map[string]*flowDailyAggChannel{}
	labels := make([]string, 0, 16)
	for _, d := range days {
		for _, label := range flowDailyLabelsOf(d.channels) {
			cd := d.channels[label]
			ac := agg[label]
			if ac == nil {
				ac = &flowDailyAggChannel{metrics: map[string][]flowDailyAggPoint{}}
				agg[label] = ac
				labels = append(labels, label)
			}
			for metric, v := range cd.values {
				p := flowDailyAggPoint{date: d.date, val: v}
				if cmp, ok := cd.compare[metric]; ok {
					p.cmp, p.hasCmp = cmp, true
				}
				ac.metrics[metric] = append(ac.metrics[metric], p)
			}
		}
	}
	if len(agg) == 0 {
		return ""
	}
	cut7 := flowDailyShiftDate(latest, -(flowDailyRecentDays - 1))
	cut30 := flowDailyShiftDate(latest, -(flowDailyAggWindowDays - 1))

	totalLabel := flowDailyTotalLabel(labels)
	members := flowDailyMemberLabels(labels)
	type chanRow struct {
		label  string
		latest float64
	}
	rows := make([]chanRow, 0, len(members))
	for _, l := range members {
		rows = append(rows, chanRow{label: l, latest: flowDailyChannelLatest(agg[l])})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].latest > rows[j].latest })
	order := make([]string, 0, len(rows)+1)
	if totalLabel != "" {
		order = append(order, totalLabel)
	}
	for _, r := range rows {
		order = append(order, r.label)
	}

	var sb strings.Builder
	header := "渠道 | 指标 | 最新(" + latest + ") | 7日均 | 30日均 | 环比 | 趋势\n"
	sb.WriteString(header)
	body, included, omitted := len(header), 0, 0
	for _, label := range order {
		if included >= flowDailyAggMaxChan {
			omitted++
			continue
		}
		chunk := flowDailyAggChannelChunk(agg[label], label, latest, cut7, cut30)
		if chunk == "" {
			continue
		}
		if body > len(header) && body+len(chunk) > budget {
			omitted++
			continue
		}
		sb.WriteString(chunk)
		body += len(chunk)
		included++
	}
	if included == 0 {
		return ""
	}
	if omitted > 0 {
		sb.WriteString(fmt.Sprintf("（另有 %d 个渠道因篇幅省略）\n", omitted))
	}
	return sb.String()
}

// flowDailyAggChannelChunk 渲染单渠道的「指标 × 最新/均值/环比/趋势」行。
func flowDailyAggChannelChunk(ac *flowDailyAggChannel, label, latest, cut7, cut30 string) string {
	if ac == nil {
		return ""
	}
	var sb strings.Builder
	written := 0
	for _, metric := range flowSourceDigestMetrics {
		points := ac.metrics[metric]
		if len(points) == 0 {
			continue
		}
		last := points[len(points)-1]
		latestCell := formatFlowDailyAggValue(metric, last.val, false)
		if last.date != latest {
			latestCell += "(" + last.date + ")"
		}
		cmpCell := "样本不足"
		if last.hasCmp {
			cmpCell = fmt.Sprintf("%+.1f%%", last.cmp*100)
		} else if len(points) >= 2 && points[len(points)-2].val != 0 {
			prev := points[len(points)-2].val
			cmpCell = fmt.Sprintf("%+.1f%%", (last.val-prev)/prev*100)
		}
		// 均值一律标注样本量 N，避免「单日快照」被读成「长期稳定水平」
		avg7Cell, avg30Cell := "样本不足", "样本不足"
		avg7, n7, has7 := flowDailyAggAvg(points, cut7)
		if has7 {
			avg7Cell = formatFlowDailyAggValue(metric, avg7, true) + fmt.Sprintf("(N=%d)", n7)
		}
		if avg30, n30, has30 := flowDailyAggAvg(points, cut30); has30 {
			avg30Cell = formatFlowDailyAggValue(metric, avg30, true) + fmt.Sprintf("(N=%d)", n30)
		}
		// 趋势至少需要 2 个数据点：单点时最新值与均值必然相等，输出「→」会被读成
		// 「长期平稳」，故用「样本不足」表示不可判定。
		trend := "样本不足"
		if has7 && n7 >= 2 && avg7 != 0 {
			delta := (last.val - avg7) / avg7
			trend = "→"
			if delta > 0.03 {
				trend = "↑"
			} else if delta < -0.03 {
				trend = "↓"
			}
		}
		sb.WriteString(label + " | " + metric + " | " + latestCell + " | " + avg7Cell + " | " + avg30Cell + " | " + cmpCell + " | " + trend + "\n")
		written++
	}
	if written == 0 {
		return ""
	}
	return sb.String()
}

// flowDailyAggAvg 对 from（含）之后的数据点取均值，并返回参与计算的数据点数。
//
// 数据点数是必要信息而非附属信息：渠道明细仅来自「流量来源」页采集，窗口内可能只有
// 1 天可用，此时均值恒等于最新值，不标注样本量会让 AI 把「单日快照」读成「长期稳定」。
func flowDailyAggAvg(points []flowDailyAggPoint, from string) (float64, int, bool) {
	if from == "" {
		return 0, 0, false
	}
	sum, n := 0.0, 0
	for _, p := range points {
		if p.date < from {
			continue
		}
		sum += p.val
		n++
	}
	if n == 0 {
		return 0, 0, false
	}
	return sum / float64(n), n, true
}

// formatFlowDailyAggValue 聚合值渲染：比率转百分比，均值保留一位小数，其余沿用采集原文口径。
func formatFlowDailyAggValue(metric string, v float64, isAvg bool) string {
	if flowSourceRateMetrics[metric] {
		return strconv.FormatFloat(v*100, 'f', 2, 64) + "%"
	}
	if isAvg {
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
	return formatFlowSourceValue(metric, v)
}

// flowDailyChannelLatest 渠道最新日的「引入商详访客数」（缺省回退浏览量），用于排序。
func flowDailyChannelLatest(ac *flowDailyAggChannel) float64 {
	if ac == nil {
		return 0
	}
	for _, metric := range []string{"引入商详访客数", "引入商详浏览量"} {
		if pts := ac.metrics[metric]; len(pts) > 0 {
			return pts[len(pts)-1].val
		}
	}
	return 0
}

// flowDailyRateMetrics 需按百分比渲染的核心指标。
// 注意 parseFlowDailyNumber 只剥掉「%」符号、不做 /100 归一，故 coreNums 中比率类指标
// 存的是百分数值本身（如 1.58 表示 1.58%），渲染时直接补「%」即可。
var flowDailyRateMetrics = map[string]bool{"成交转化率": true, "支付转化率": true, "加购转化率": true}

// flowDailyStoreAggregateSection 段4：店铺核心指标 × 多日聚合表。
//
// 段3 只聚合渠道维度，店铺级核心指标若仅靠段2 则只剩近 7 日，第 8~365 天的店铺数据会在
// 提示词中彻底消失。本段按全量采集日聚合店铺级指标，使其与渠道维度一样具备跨月视角。
// 与段3 相同，全部由 Go 确定性计算（不可交给 AI，误差会累积）。
func flowDailyStoreAggregateSection(days []flowDailyDayParsed, latest string, budget int) string {
	if len(days) == 0 {
		return ""
	}
	cut7 := flowDailyShiftDate(latest, -(flowDailyRecentDays - 1))
	cut30 := flowDailyShiftDate(latest, -(flowDailyAggWindowDays - 1))
	cut90 := flowDailyShiftDate(latest, -(flowDailyStoreWindowDays - 1))

	var sb strings.Builder
	header := "指标 | 最新(" + latest + ") | 7日均 | 30日均 | 90日均 | 环比 | 趋势\n"
	sb.WriteString(header)
	body, omitted := len(header), 0
	for _, metric := range flowDailyCorePicklist {
		points := make([]flowDailyAggPoint, 0, len(days))
		for _, d := range days {
			v, ok := d.coreNums[metric]
			if !ok {
				continue
			}
			points = append(points, flowDailyAggPoint{date: d.date, val: v})
		}
		if len(points) == 0 {
			continue
		}
		chunk := flowDailyStoreAggChunk(metric, points, latest, cut7, cut30, cut90)
		if chunk == "" {
			continue
		}
		if body > len(header) && body+len(chunk) > budget {
			omitted++
			continue
		}
		sb.WriteString(chunk)
		body += len(chunk)
	}
	if body == len(header) {
		return ""
	}
	if omitted > 0 {
		sb.WriteString(fmt.Sprintf("（另有 %d 个指标因篇幅省略）\n", omitted))
	}
	return sb.String()
}

// flowDailyStoreAggChunk 渲染单个店铺核心指标的「最新 / 均值 / 环比 / 趋势」行。
func flowDailyStoreAggChunk(metric string, points []flowDailyAggPoint, latest, cut7, cut30, cut90 string) string {
	last := points[len(points)-1]
	latestCell := formatFlowDailyCoreValue(metric, last.val)
	if last.date != latest {
		// 最新采集日缺该指标时标明实际取值日，避免 AI 误当作最新日数值
		latestCell += "(" + last.date + ")"
	}
	avg7Cell, avg30Cell, avg90Cell := "样本不足", "样本不足", "样本不足"
	avg7, n7, has7 := flowDailyAggAvg(points, cut7)
	if has7 {
		avg7Cell = formatFlowDailyCoreValue(metric, avg7) + fmt.Sprintf("(N=%d)", n7)
	}
	if avg30, n30, has30 := flowDailyAggAvg(points, cut30); has30 {
		avg30Cell = formatFlowDailyCoreValue(metric, avg30) + fmt.Sprintf("(N=%d)", n30)
	}
	if avg90, n90, has90 := flowDailyAggAvg(points, cut90); has90 {
		avg90Cell = formatFlowDailyCoreValue(metric, avg90) + fmt.Sprintf("(N=%d)", n90)
	}
	// 环比取「最新 vs 上一可用采集日」，不做跨缺口外推
	cmpCell := "样本不足"
	if len(points) >= 2 {
		if prev := points[len(points)-2]; prev.val != 0 {
			cmpCell = fmt.Sprintf("%+.1f%%", (last.val-prev.val)/prev.val*100)
		}
	}
	// 趋势至少需 2 个数据点：单点时最新值与均值必然相等，输出「→」会被读成「长期平稳」
	trend := "样本不足"
	if has7 && n7 >= 2 && avg7 != 0 {
		delta := (last.val - avg7) / avg7
		trend = "→"
		if delta > 0.03 {
			trend = "↑"
		} else if delta < -0.03 {
			trend = "↓"
		}
	}
	return fmt.Sprintf("%s | %s | %s | %s | %s | %s | %s\n",
		metric, latestCell, avg7Cell, avg30Cell, avg90Cell, cmpCell, trend)
}

// formatFlowDailyCoreValue 渲染店铺核心指标值：比率类补「%」，其余按数值。
func formatFlowDailyCoreValue(metric string, v float64) string {
	if flowDailyRateMetrics[metric] {
		return strconv.FormatFloat(v, 'f', 2, 64) + "%"
	}
	return formatFlowDailyNumber(v)
}

// flowDailyEventSection 段5：结构变化与异常事件（全部确定性计算，作为拐点与归因证据）。
func flowDailyEventSection(days []flowDailyDayParsed, latest string, budget int) string {
	if len(days) == 0 {
		return ""
	}
	events := make([]flowDailyEvent, 0, flowDailyEventMaxRow)
	cut7 := flowDailyShiftDate(latest, -(flowDailyRecentDays - 1))
	cut30 := flowDailyShiftDate(latest, -(flowDailyAggWindowDays - 1))

	// 1) 店铺级断崖 / 暴涨日（环比前一可用采集日）
	for _, metric := range []string{"成交金额", "店铺访客数"} {
		for i := 1; i < len(days); i++ {
			cur, ok1 := days[i].coreNums[metric]
			prev, ok2 := days[i-1].coreNums[metric]
			if !ok1 || !ok2 || prev == 0 {
				continue
			}
			pct := (cur - prev) / prev
			mag := pct
			if mag < 0 {
				mag = -mag
			}
			if mag < 0.3 {
				continue
			}
			events = append(events, flowDailyEvent{rank: 1, mag: mag, text: fmt.Sprintf(
				"%s %s 环比前一采集日 %+.1f%%（%s → %s）",
				days[i].date, metric, pct*100, formatFlowDailyNumber(prev), formatFlowDailyNumber(cur))})
		}
	}

	// 渠道访客占比（分母＝合计行「引入商详访客数」，缺省回退成员求和）
	shareMetric := "引入商详访客数"
	allLabels := make([]string, 0, 16)
	labelsSeen := map[string]bool{}
	for _, d := range days {
		for _, l := range flowDailyLabelsOf(d.channels) {
			if !labelsSeen[l] {
				labelsSeen[l] = true
				allLabels = append(allLabels, l)
			}
		}
	}
	members := flowDailyMemberLabels(allLabels)
	totalLabel := flowDailyTotalLabel(allLabels)
	shares := map[string][]flowDailyAggPoint{}
	for _, d := range days {
		if len(d.channels) == 0 {
			continue
		}
		total := 0.0
		if cd := d.channels[totalLabel]; cd != nil {
			total = cd.values[shareMetric]
		}
		if total <= 0 {
			for _, l := range flowDailyMemberLabels(flowDailyLabelsOf(d.channels)) {
				total += d.channels[l].values[shareMetric]
			}
		}
		if total <= 0 {
			continue
		}
		for _, l := range members {
			cd := d.channels[l]
			if cd == nil {
				continue
			}
			v, ok := cd.values[shareMetric]
			if !ok {
				continue
			}
			shares[l] = append(shares[l], flowDailyAggPoint{date: d.date, val: v / total})
		}
	}

	// 2) 渠道访客占比跃迁（最新日 vs 之前近 7 日均值）
	latestVal := map[string]float64{}
	baseAvg := map[string]float64{}
	for _, l := range members {
		pts := shares[l]
		if len(pts) == 0 || pts[len(pts)-1].date != latest {
			continue
		}
		latestVal[l] = pts[len(pts)-1].val
		sum, n := 0.0, 0
		for _, p := range pts[:len(pts)-1] {
			if p.date < cut7 {
				continue
			}
			sum += p.val
			n++
		}
		if n > 0 {
			baseAvg[l] = sum / float64(n)
		}
	}
	for _, l := range members {
		cur, ok := latestVal[l]
		base, ok2 := baseAvg[l]
		if !ok || !ok2 {
			continue
		}
		delta := (cur - base) * 100
		mag := delta
		if mag < 0 {
			mag = -mag
		}
		if mag < 10 {
			continue
		}
		events = append(events, flowDailyEvent{rank: 2, mag: mag, text: fmt.Sprintf(
			"%s 渠道「%s」访客占比 %+.1fpp（近 7 日均 %.1f%% → %.1f%%）",
			latest, flowDailyShortLabel(l), delta, base*100, cur*100)})
	}

	// 3) 第一大渠道更替（最新日 vs 之前近 7 日均值）
	topLatest, topBase := "", ""
	for _, l := range members {
		if v, ok := latestVal[l]; ok && (topLatest == "" || v > latestVal[topLatest]) {
			topLatest = l
		}
		if v, ok := baseAvg[l]; ok && (topBase == "" || v > baseAvg[topBase]) {
			topBase = l
		}
	}
	if topLatest != "" && topBase != "" && topLatest != topBase {
		events = append(events, flowDailyEvent{rank: 3, mag: 1, text: fmt.Sprintf(
			"%s 第一大访客渠道由「%s」（近 7 日均占比 %.1f%%）变为「%s」（%.1f%%）",
			latest, flowDailyShortLabel(topBase), baseAvg[topBase]*100, flowDailyShortLabel(topLatest), latestVal[topLatest]*100)})
	}

	// 4) 采集缺口（近 30 日内相邻采集日间隔 > 1 天）
	for i := 1; i < len(days); i++ {
		if days[i].date < cut30 {
			continue
		}
		gap := flowDailyDateDiff(days[i-1].date, days[i].date)
		if gap > 1 {
			events = append(events, flowDailyEvent{rank: 4, mag: float64(gap), text: fmt.Sprintf(
				"%s ～ %s 之间缺失 %d 天采集记录（采集间隔 %d 天，对比时需注意口径）",
				days[i-1].date, days[i].date, gap-1, gap)})
		}
	}

	// 5) 渠道增减（近 7 日窗口内新出现 / 最新日无数据）
	//
	// 「首次出现」必须建立在此前确有渠道明细可比的基础上：渠道明细仅来自「流量来源」页
	// 采集，若窗口内此前的采集日都没有渠道明细，则每个渠道都会被判为「首次出现」，
	// 这实为数据可用性变化而非渠道结构变化，会把 AI 引向错误归因。故先统计窗口内
	// 具备渠道明细的采集日数作为可比基准，基准为 0 时不出该事件，只提示覆盖口径。
	channelDays, windowDays := 0, 0
	for _, d := range days {
		if d.date < cut7 || d.date >= latest {
			continue
		}
		windowDays++
		if len(d.channels) > 0 {
			channelDays++
		}
	}
	if windowDays > 0 && channelDays < windowDays {
		events = append(events, flowDailyEvent{rank: 0, text: fmt.Sprintf(
			"渠道明细（第三段聚合与以下渠道事件的唯一数据源）在近 %d 日窗口内仅覆盖 %d/%d 个采集日，跨期渠道对比请仅以有渠道明细的采集日为准",
			flowDailyRecentDays, channelDays, windowDays)})
	}
	latestChannels := days[len(days)-1].channels
	for _, l := range members {
		hasBefore := false
		for _, d := range days {
			if d.date < cut7 || d.date >= latest {
				continue
			}
			if d.channels[l] != nil {
				hasBefore = true
				break
			}
		}
		cur, hasLatest := latestVal[l]
		if !hasBefore {
			// 窗口内此前无渠道明细时不可比，跳过「首次出现」判定
			if channelDays == 0 {
				continue
			}
			if hasLatest && cur > 0 {
				events = append(events, flowDailyEvent{rank: 5, text: fmt.Sprintf(
					"%s 渠道「%s」为近 %d 日首次出现（访客占比 %.1f%%）",
					latest, flowDailyShortLabel(l), flowDailyRecentDays, cur*100)})
			}
			continue
		}
		// 最新日仍有该渠道时不算缺失（可能只是缺访客数指标）
		if hasLatest || latestChannels[l] != nil {
			continue
		}
		events = append(events, flowDailyEvent{rank: 5, text: fmt.Sprintf(
			"%s 渠道「%s」最新采集日无数据（此前 %d 日内有数据）",
			latest, flowDailyShortLabel(l), flowDailyRecentDays)})
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].rank != events[j].rank {
			return events[i].rank < events[j].rank
		}
		return events[i].mag > events[j].mag
	})
	var sb strings.Builder
	total, written, omitted := 0, 0, 0
	for _, e := range events {
		line := "· " + e.text + "\n"
		if written >= flowDailyEventMaxRow || (total > 0 && total+len(line) > budget) {
			omitted++
			continue
		}
		sb.WriteString(line)
		total += len(line)
		written++
	}
	if written == 0 {
		return ""
	}
	if omitted > 0 {
		sb.WriteString(fmt.Sprintf("（另有 %d 条事件因篇幅省略）\n", omitted))
	}
	return sb.String()
}

// formatFlowDailyNumber 事件文本中的数值渲染（整数不带小数位）。
func formatFlowDailyNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func workflowNodeModelPreset(node workflowNodeDefinition, defaultPreset string) string {
	if preset := strings.TrimSpace(toStringLoose(node.Config["modelPreset"])); preset != "" {
		return preset
	}
	return defaultPreset
}

// ── 工作流 AI 节点默认提示词（ai_prompts 表 workflow.* 存储，DB 缺失时回退）──

const workflowNodeSummaryPrompt = "你是平台工作流中的总结节点，请基于输入上下文输出简洁、准确、适合直接下游消费的总结。"
const workflowNodeExtractPrompt = "你是平台工作流中的信息抽取节点，请从输入上下文中提炼结构化要点，避免编造。"
const workflowNodeClassifyPrompt = "你是平台工作流中的分类节点，请根据输入上下文完成明确分类，并给出简短理由。"
const workflowNodeReasonPrompt = "你是平台工作流中的推理节点，请结合上下文进行审慎分析，输出可执行结论。"
const workflowNodeGeneratePrompt = "你是平台工作流中的生成节点，请基于上下文输出可靠结果。"

func buildWorkflowLLMMessages(execCtx *workflowExecutionContext, node workflowNodeDefinition) []aiMessage {
	systemPrompt := strings.TrimSpace(toStringLoose(node.Config["systemPrompt"]))
	if systemPrompt == "" {
		switch node.Type {
		case "llm_summary":
			systemPrompt = getPrompt("workflow.node-summary")
		case "llm_extract":
			systemPrompt = getPrompt("workflow.node-extract")
		case "llm_classify":
			systemPrompt = getPrompt("workflow.node-classify")
		case "llm_reasoning", "industry_custom":
			systemPrompt = getPrompt("workflow.node-reason")
		default:
			systemPrompt = getPrompt("workflow.node-generate")
		}
		if strings.TrimSpace(systemPrompt) == "" {
			switch node.Type {
			case "llm_summary":
				systemPrompt = workflowNodeSummaryPrompt
			case "llm_extract":
				systemPrompt = workflowNodeExtractPrompt
			case "llm_classify":
				systemPrompt = workflowNodeClassifyPrompt
			case "llm_reasoning", "industry_custom":
				systemPrompt = workflowNodeReasonPrompt
			default:
				systemPrompt = workflowNodeGeneratePrompt
			}
		}
	}

	contextSections := []string{
		"工作流上下文",
		fmt.Sprintf("workflowId=%s", execCtx.WorkflowID),
		fmt.Sprintf("workflowVersionId=%s", execCtx.WorkflowVersionID),
		fmt.Sprintf("nodeCode=%s", node.Code),
		fmt.Sprintf("nodeType=%s", node.Type),
		fmt.Sprintf("bizModule=%s", execCtx.Request.BizModule),
		fmt.Sprintf("bizId=%s", execCtx.Request.BizID),
		fmt.Sprintf("shopId=%s", execCtx.Request.ShopID),
		fmt.Sprintf("title=%s", execCtx.Request.Title),
	}
	if lastText := strings.TrimSpace(toStringLoose(execCtx.Values["lastText"])); lastText != "" {
		contextSections = append(contextSections, "最近节点文本摘要:\n"+summarizeText(lastText, 4000))
	}
	if historyText := strings.TrimSpace(toStringLoose(execCtx.Values["historyText"])); historyText != "" {
		contextSections = append(contextSections, "历史结果摘要:\n"+summarizeText(historyText, 4000))
	}
	if prompt := strings.TrimSpace(execCtx.Request.Prompt); prompt != "" {
		contextSections = append(contextSections, "原始请求:\n"+prompt)
	}
	if content := strings.TrimSpace(flattenTextBlocks(execCtx.Request.ContentBlocks)); content != "" {
		contextSections = append(contextSections, "补充内容:\n"+summarizeText(content, 4000))
	}
	if len(execCtx.Files) > 0 {
		contextSections = append(contextSections, "文件摘要:\n"+summarizeText(buildAIProcessSourceText(aiProcessRequest{Prompt: execCtx.Request.Prompt, ContentBlocks: execCtx.Request.ContentBlocks}, execCtx.Files), 4000))
	}
	if len(execCtx.Request.Input) > 0 {
		contextSections = append(contextSections, "输入参数:\n"+toStringLoose(execCtx.Request.Input))
	}
	if customInstruction := strings.TrimSpace(toStringLoose(node.Config["instruction"])); customInstruction != "" {
		contextSections = append(contextSections, "节点指令:\n"+customInstruction)
	}

	return []aiMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: strings.Join(contextSections, "\n\n")},
	}
}

// resolveWorkflowBoundAPIKeyID 读取工作流表上配置的 AI API Key ID。
// 当工作流未绑定任何 API Key 时返回空字符串，由 AI 中转走常规池轮换。
func resolveWorkflowBoundAPIKeyID(db *sql.DB, workflowID string) string {
	if db == nil {
		return ""
	}
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return ""
	}
	var apikeyID string
	if err := db.QueryRow(`SELECT apikey_id FROM workflows WHERE id = ? LIMIT 1`, workflowID).Scan(&apikeyID); err != nil {
		return ""
	}
	return strings.TrimSpace(apikeyID)
}

func (a *app) executeWorkflowLLMNode(ctx context.Context, execCtx *workflowExecutionContext, node workflowNodeDefinition) (*workflowNodeExecutionResult, error) {
	defaultPreset := "workflow_reasoning"
	if node.Type == "llm_summary" || node.Type == "llm_extract" || node.Type == "llm_generate" {
		defaultPreset = "report_standard"
	}
	payload := aiExecuteInput{
		RequestID:     fmt.Sprintf("wfai_%s_%s", execCtx.RunID, node.Code),
		ClientType:    "workflow",
		ShopID:        execCtx.Request.ShopID,
		BizModule:     fallbackText(execCtx.Request.BizModule, "workflow"),
		BizID:         execCtx.Request.BizID,
		WorkflowID:    execCtx.WorkflowID,
		WorkflowRunID: execCtx.RunID,
		NodeID:        node.Code,
		ModelPreset:   workflowNodeModelPreset(node, defaultPreset),
		Prompt:        execCtx.Request.Prompt,
		Messages:      buildWorkflowLLMMessages(execCtx, node),
		Stream:        false,
	}
	if err := normalizeAIExecutePayload(&payload); err != nil {
		return nil, err
	}
	if boundID := resolveWorkflowBoundAPIKeyID(a.db, execCtx.WorkflowID); boundID != "" {
		payload.ForceAPIKeyID = boundID
	}

	outcome, err := a.executeMerchantAIPreset(ctx, execCtx.MerchantUser, payload)
	if err != nil {
		return nil, err
	}

	output := cloneMap(outcome.OutputPayload)
	output["nodeType"] = node.Type
	output["modelPreset"] = outcome.ModelPreset
	output["requestId"] = outcome.RequestID
	output["modelName"] = outcome.Result.ModelName
	output["latencyMs"] = outcome.LatencyMS
	if strings.TrimSpace(toStringLoose(output["text"])) == "" {
		output["text"] = toStringLoose(output)
	}
	return &workflowNodeExecutionResult{
		Status: "succeeded",
		Output: output,
		TokenUsage: map[string]interface{}{
			"promptTokens":     outcome.Result.Usage.PromptTokens,
			"completionTokens": outcome.Result.Usage.CompletionTokens,
			"totalTokens":      outcome.Result.Usage.TotalTokens,
			"estimatedCost":    formatFloatPrice(outcome.Result.Usage.EstimatedCost),
		},
		CostAmount: formatFloatPrice(outcome.Result.Usage.EstimatedCost),
	}, nil
}

func extractWorkflowJSONText(raw string) string {
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "```") {
		if index := strings.Index(text, "\n"); index >= 0 {
			text = strings.TrimSpace(text[index+1:])
		}
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(text[start : end+1])
	}
	return text
}

func stripWorkflowJSONFence(raw string) string {
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "```") {
		if index := strings.Index(text, "\n"); index >= 0 {
			text = strings.TrimSpace(text[index+1:])
		}
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}
	return text
}

func workflowBalancedJSONEnd(runes []rune, start int) int {
	stack := make([]rune, 0, 8)
	quote := rune(0)
	escaped := false
	for i := start; i < len(runes); i++ {
		ch := runes[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		switch ch {
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) == 0 || stack[len(stack)-1] != ch {
				return -1
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func extractWorkflowJSONCandidates(raw string) []string {
	text := stripWorkflowJSONFence(raw)
	runes := []rune(text)
	candidates := make([]string, 0)
	seen := make(map[string]bool)
	add := func(candidate string) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			return
		}
		seen[candidate] = true
		candidates = append(candidates, candidate)
	}
	for i, ch := range runes {
		if ch != '{' && ch != '[' {
			continue
		}
		if end := workflowBalancedJSONEnd(runes, i); end > i {
			add(string(runes[i:end]))
		}
	}
	add(extractWorkflowJSONText(text))
	return candidates
}

func isWorkflowJSONIdentifierStart(ch rune) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_'
}

func isWorkflowJSONIdentifierPart(ch rune) bool {
	return isWorkflowJSONIdentifierStart(ch) || (ch >= '0' && ch <= '9') || ch == '-'
}

func isWorkflowJSONWhitespace(ch rune) bool {
	return ch == ' ' || ch == '\n' || ch == '\r' || ch == '\t'
}

func appendWorkflowJSONString(builder *strings.Builder, runes []rune, start int, quote rune) int {
	builder.WriteRune('"')
	escaped := false
	for i := start + 1; i < len(runes); i++ {
		ch := runes[i]
		if escaped {
			builder.WriteRune(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			builder.WriteRune(ch)
			escaped = true
			continue
		}
		if ch == quote {
			builder.WriteRune('"')
			return i + 1
		}
		if quote == '\'' && ch == '"' {
			builder.WriteRune('\\')
		}
		builder.WriteRune(ch)
	}
	return len(runes)
}

func quoteWorkflowBareObjectKeys(text string) string {
	runes := []rune(text)
	var builder strings.Builder
	builder.Grow(len(text) + 16)
	for i := 0; i < len(runes); {
		ch := runes[i]
		if ch == '"' || ch == '\'' {
			i = appendWorkflowJSONString(&builder, runes, i, ch)
			continue
		}
		if ch != '{' && ch != ',' {
			builder.WriteRune(ch)
			i++
			continue
		}
		builder.WriteRune(ch)
		i++
		for i < len(runes) && isWorkflowJSONWhitespace(runes[i]) {
			builder.WriteRune(runes[i])
			i++
		}
		if i >= len(runes) || !isWorkflowJSONIdentifierStart(runes[i]) {
			continue
		}
		start := i
		for i < len(runes) && isWorkflowJSONIdentifierPart(runes[i]) {
			i++
		}
		afterKey := i
		for afterKey < len(runes) && isWorkflowJSONWhitespace(runes[afterKey]) {
			afterKey++
		}
		if afterKey >= len(runes) || runes[afterKey] != ':' {
			builder.WriteString(string(runes[start:i]))
			continue
		}
		builder.WriteRune('"')
		builder.WriteString(string(runes[start:i]))
		builder.WriteRune('"')
		for i < afterKey {
			builder.WriteRune(runes[i])
			i++
		}
		builder.WriteRune(':')
		i = afterKey + 1
	}
	return builder.String()
}

func removeWorkflowTrailingJSONCommas(text string) string {
	runes := []rune(text)
	var builder strings.Builder
	builder.Grow(len(text))
	for i := 0; i < len(runes); {
		ch := runes[i]
		if ch == '"' || ch == '\'' {
			i = appendWorkflowJSONString(&builder, runes, i, ch)
			continue
		}
		if ch == ',' {
			next := i + 1
			for next < len(runes) && isWorkflowJSONWhitespace(runes[next]) {
				next++
			}
			if next < len(runes) && (runes[next] == '}' || runes[next] == ']') {
				i++
				continue
			}
		}
		builder.WriteRune(ch)
		i++
	}
	return builder.String()
}

func normalizeWorkflowJSONLikeObjectLiteral(raw string) string {
	text := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if text == "" {
		return text
	}
	text = quoteWorkflowBareObjectKeys(text)
	text = removeWorkflowTrailingJSONCommas(text)
	return strings.TrimSpace(text)
}

func looksLikeWorkflowAIDataCurationPayload(payload map[string]interface{}) bool {
	if len(payload) == 0 {
		return false
	}
	for _, key := range []string{"analysisSummary", "persistableFacts", "curatedFacts", "metadataOnlyData", "reportTable", "reportRows"} {
		if _, ok := payload[key]; ok {
			return true
		}
	}
	return false
}

func decodeWorkflowAIDataCurationCandidate(text string) (map[string]interface{}, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(text), &payload); err == nil {
		if looksLikeWorkflowAIDataCurationPayload(payload) {
			return payload, nil
		}
		return nil, fmt.Errorf("JSON object does not match AI data curation schema")
	}
	var list []interface{}
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		return nil, err
	}
	for _, item := range list {
		mapped := workflowMapValue(item)
		if looksLikeWorkflowAIDataCurationPayload(mapped) {
			return mapped, nil
		}
	}
	return nil, fmt.Errorf("JSON array does not contain AI data curation payload")
}

func workflowMapValue(value interface{}) map[string]interface{} {
	if typed, ok := value.(map[string]interface{}); ok {
		return typed
	}
	if value == nil {
		return map[string]interface{}{}
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return map[string]interface{}{}
	}
	var out map[string]interface{}
	if err := json.Unmarshal(bytes, &out); err != nil {
		return map[string]interface{}{}
	}
	return out
}

func workflowSliceValue(value interface{}) []interface{} {
	if typed, ok := value.([]interface{}); ok {
		return typed
	}
	if value == nil {
		return []interface{}{}
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return []interface{}{}
	}
	var out []interface{}
	if err := json.Unmarshal(bytes, &out); err != nil {
		return []interface{}{}
	}
	return out
}

func workflowStringSliceValue(value interface{}) []string {
	items := workflowSliceValue(value)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text := strings.TrimSpace(toStringLoose(item)); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func parseWorkflowAIDataCurationPayload(text string) (map[string]interface{}, error) {
	candidates := extractWorkflowJSONCandidates(text)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("empty AI data curation output")
	}
	var firstErr error
	for _, jsonText := range candidates {
		payload, err := decodeWorkflowAIDataCurationCandidate(jsonText)
		if err == nil {
			return payload, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		normalized := normalizeWorkflowJSONLikeObjectLiteral(jsonText)
		if normalized == jsonText {
			continue
		}
		payload, retryErr := decodeWorkflowAIDataCurationCandidate(normalized)
		if retryErr == nil {
			return payload, nil
		}
		if firstErr == nil {
			firstErr = retryErr
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, fmt.Errorf("AI data curation output does not contain a JSON payload")
}

func workflowFirstDate(text string) string {
	return workflowDatePattern.FindString(text)
}

func buildWorkflowAIDataCurationFallbackPayload(execCtx *workflowExecutionContext, rawText string, parseErr error) map[string]interface{} {
	if structured := buildWorkflowAIDataCurationStructuredFallbackPayload(execCtx, rawText, parseErr); structured != nil {
		return structured
	}
	const reason = "AI 未返回可解析 JSON，已降级为本次报表元数据，不写入长期事实库"
	rows := make([]interface{}, 0)
	metadata := make([]interface{}, 0)
	appendRow := func(sourceRef, text string) {
		_, values := workflowRawBlockValues(text)
		if len(values) > 0 {
			text = strings.TrimSpace(strings.Join(workflowStringValues(values), "\t"))
		} else {
			text = strings.TrimSpace(text)
		}
		if text == "" {
			return
		}
		factDate := workflowFirstDate(text)
		row := map[string]interface{}{
			"来源":     sourceRef,
			"数据层级":   "元数据",
			"指标":     "原始文本",
			"内容":     summarizeText(text, 2000),
			"单位":     "",
			"日期":     factDate,
			"数据是否入库": "否",
			"业务判断":   reason,
		}
		rows = append(rows, row)
		metadata = append(metadata, map[string]interface{}{
			"sourceRef": sourceRef,
			"reason":    reason,
			"data": map[string]interface{}{
				"text":     summarizeText(text, 4000),
				"factDate": factDate,
			},
		})
	}

	ocrInput := workflowMapValue(execCtx.Request.Input["ocr"])
	rawBlocks := workflowSliceValue(ocrInput["raw_blocks"])
	if len(rawBlocks) == 0 {
		rawBlocks = workflowSliceValue(execCtx.Request.Input["raw_blocks"])
	}
	for index, item := range rawBlocks {
		block := workflowMapValue(item)
		sourceRef := fallbackText(
			strings.TrimSpace(toStringLoose(block["block_id"])),
			fmt.Sprintf("raw_block_%d", index+1),
		)
		appendRow(sourceRef, toStringLoose(block["text"]))
		if len(rows) >= 200 {
			break
		}
	}

	if len(rows) == 0 {
		sourceText := buildWorkflowAIDataCurationSourceText(execCtx)
		for index, line := range strings.Split(sourceText, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			appendRow(fmt.Sprintf("source_line_%d", index+1), line)
			if len(rows) >= 200 {
				break
			}
		}
	}

	warning := reason
	if parseErr != nil {
		warning = fmt.Sprintf("%s：%v", reason, parseErr)
	}
	if strings.TrimSpace(rawText) == "" {
		warning = reason + "；AI 输出为空"
	}
	return map[string]interface{}{
		"analysisSummary":  fmt.Sprintf("AI 输出未能解析为 JSON，系统已将 %d 条上传数据整理为本次报表元数据；本次不沉淀长期事实。", len(rows)),
		"persistableFacts": []interface{}{},
		"metadataOnlyData": metadata,
		"reportTable": map[string]interface{}{
			"columns": []string{"来源", "数据层级", "指标", "内容", "单位", "日期", "数据是否入库", "业务判断"},
			"rows":    rows,
		},
		"warnings": []interface{}{warning},
	}
}

func workflowRawBlocksFromExecution(execCtx *workflowExecutionContext) []interface{} {
	ocrInput := workflowMapValue(execCtx.Request.Input["ocr"])
	rawBlocks := workflowSliceValue(ocrInput["raw_blocks"])
	if len(rawBlocks) == 0 {
		rawBlocks = workflowSliceValue(execCtx.Request.Input["raw_blocks"])
	}
	return rawBlocks
}

func workflowValueAt(values []interface{}, index int) interface{} {
	if index < 0 || index >= len(values) {
		return nil
	}
	return values[index]
}

func workflowStringAt(values []interface{}, index int) string {
	return strings.TrimSpace(toStringLoose(workflowValueAt(values, index)))
}

func workflowIntLoose(value interface{}) int {
	if number, ok := workflowNumber(value); ok {
		return int(number)
	}
	return 0
}

func workflowReportValue(value interface{}) interface{} {
	if value == nil {
		return nil
	}
	if text := strings.TrimSpace(toStringLoose(value)); text == "" || strings.EqualFold(text, "null") {
		return nil
	}
	return value
}

var workflowAIDataCurationBaseColumns = []string{
	"数据层级",
	"日期",
}

var workflowAIDataCurationTailColumns = []string{
	"数据是否入库",
	"业务判断",
	"运营建议",
	"来源",
}

var workflowAIDataCurationSKUColumns = []string{
	"SKU ID",
	"商品名称",
}

var workflowAIDataCurationSearchColumns = []string{
	"到手价",
	"曝光人数",
	"曝光人数环比",
	"曝光次数",
	"曝光次数环比",
	"点击次数",
	"点击次数环比",
	"点击率",
	"成交人数",
	"搜索转化率",
	"搜索转化率环比",
	"预估搜索成交额",
}

var workflowAIDataCurationOrderColumns = []string{
	"订单数",
	"成交件数",
	"订单金额",
	"优惠金额",
	"客单价",
}

var workflowAIDataCurationTrafficColumns = []string{
	"店铺访客数",
	"店铺浏览量",
	"商品曝光次数",
	"商品曝光人数",
	"成交客户数",
	"加购客户数",
	"店铺成交金额",
}

type workflowSKUOperationAggregate struct {
	SKUID                      string
	FactDate                   string
	ProductName                string
	SourceRefs                 []string
	HasFinalPrice              bool
	FinalPrice                 float64
	HasExposurePeople          bool
	ExposurePeople             float64
	HasExposurePeopleMom       bool
	ExposurePeopleMom          float64
	HasExposureTimes           bool
	ExposureTimes              float64
	HasExposureTimesMom        bool
	ExposureTimesMom           float64
	HasClickCount              bool
	ClickCount                 float64
	HasClickCountMom           bool
	ClickCountMom              float64
	HasTransactionPeople       bool
	TransactionPeople          float64
	HasTransactionPeopleMom    bool
	TransactionPeopleMom       float64
	HasSearchConversionRate    bool
	SearchConversionRate       float64
	HasSearchConversionRateMom bool
	SearchConversionRateMom    float64
	OrderCount                 int
	UnitsSold                  float64
	PreDiscountAmount          float64
	DiscountAmount             float64
	OrderAmount                float64
	FreightAmount              float64
	ServiceFeeAmount           float64
}

type workflowShopTrafficAggregate struct {
	FactDate   string
	SourceRefs []string
	Metrics    map[string]float64
}

type workflowGenericTable struct {
	FileName  string
	SheetName string
	Headers   []string
	Rows      []workflowGenericTableRow
}

type workflowGenericTableRow struct {
	SourceRef string
	FactDate  string
	Values    []interface{}
}

type workflowReportColumnProfile struct {
	HasSKU        bool
	HasSearch     bool
	HasSearchMOM  bool
	HasOrder      bool
	HasTraffic    bool
	HasTrafficGMV bool
}

func workflowStringValues(values []interface{}) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, strings.TrimSpace(toStringLoose(value)))
	}
	return out
}

func workflowRawBlockValues(text string) (string, []interface{}) {
	text = strings.TrimSpace(text)
	sheetName := ""
	if strings.HasPrefix(text, "[") {
		if end := strings.Index(text, "]"); end > 0 {
			sheetName = strings.TrimSpace(text[1:end])
			text = strings.TrimSpace(text[end+1:])
		}
	}
	if text == "" {
		return sheetName, []interface{}{}
	}
	parts := strings.Split(text, "\t")
	values := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		values = append(values, strings.TrimSpace(part))
	}
	return sheetName, values
}

func workflowNormalizeFactDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if date := workflowFirstDate(value); date != "" {
		return date
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	return ""
}

func workflowCleanIdentifier(value interface{}) string {
	switch typed := value.(type) {
	case float64:
		return strconv.FormatFloat(typed, 'f', 0, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', 0, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case json.Number:
		return typed.String()
	}
	text := strings.TrimSpace(toStringLoose(value))
	text = strings.Trim(text, `"`)
	if text == "" {
		return ""
	}
	if strings.HasSuffix(text, ".0") {
		trimmed := strings.TrimSuffix(text, ".0")
		if _, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return trimmed
		}
	}
	if strings.ContainsAny(text, ".eE") {
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			return strconv.FormatFloat(number, 'f', 0, 64)
		}
	}
	return text
}

func workflowFloatLoose(value interface{}) (float64, bool) {
	if number, ok := workflowNumber(value); ok {
		return number, true
	}
	text := strings.TrimSpace(toStringLoose(value))
	text = strings.Trim(text, `"`)
	if text == "" || strings.EqualFold(text, "null") || text == "-" {
		return 0, false
	}
	percent := strings.HasSuffix(text, "%")
	text = strings.TrimSuffix(text, "%")
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, "，", "")
	text = strings.TrimPrefix(text, "￥")
	text = strings.TrimPrefix(text, "¥")
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, false
	}
	if percent {
		number = number / 100
	}
	return number, true
}

func workflowFloatAt(values []interface{}, index int) (float64, bool) {
	return workflowFloatLoose(workflowValueAt(values, index))
}

func workflowRoundFloat(value float64, decimals int) float64 {
	if decimals < 0 {
		return value
	}
	base := math.Pow10(decimals)
	return math.Round(value*base) / base
}

func workflowNullableNumber(value float64, ok bool, decimals int) interface{} {
	if !ok {
		return nil
	}
	return workflowRoundFloat(value, decimals)
}

func workflowPercentText(value float64, ok bool) interface{} {
	if !ok {
		return nil
	}
	return fmt.Sprintf("%.2f%%", value*100)
}

func workflowRatio(numerator, denominator float64, numeratorOK, denominatorOK bool) (float64, bool) {
	if !numeratorOK || !denominatorOK || denominator == 0 {
		return 0, false
	}
	return numerator / denominator, true
}

func workflowAddSourceRef(refs []string, sourceRef string) []string {
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return refs
	}
	for _, ref := range refs {
		if ref == sourceRef {
			return refs
		}
	}
	return append(refs, sourceRef)
}

func workflowJoinSourceRefs(refs []string) string {
	if len(refs) == 0 {
		return ""
	}
	if len(refs) <= 3 {
		return strings.Join(refs, "；")
	}
	return strings.Join(refs[:3], "；") + fmt.Sprintf("；等 %d 处", len(refs))
}

func workflowHeaderContains(values []interface{}, terms ...string) bool {
	joined := strings.ToLower(strings.Join(workflowStringValues(values), "|"))
	for _, term := range terms {
		if !strings.Contains(joined, strings.ToLower(term)) {
			return false
		}
	}
	return true
}

func workflowMetricFromSKUValues(values []interface{}) map[string]interface{} {
	metric := map[string]interface{}{}
	if value, ok := workflowFloatAt(values, 3); ok {
		metric["finalPrice"] = workflowRoundFloat(value, 2)
	}
	if value, ok := workflowFloatAt(values, 4); ok {
		metric["exposurePeople"] = workflowRoundFloat(value, 0)
	}
	if value, ok := workflowFloatAt(values, 5); ok {
		metric["exposurePeopleMom"] = workflowRoundFloat(value, 6)
	}
	if value, ok := workflowFloatAt(values, 6); ok {
		metric["exposureTimes"] = workflowRoundFloat(value, 0)
	}
	if value, ok := workflowFloatAt(values, 7); ok {
		metric["exposureTimesMom"] = workflowRoundFloat(value, 6)
	}
	if value, ok := workflowFloatAt(values, 8); ok {
		metric["clickCount"] = workflowRoundFloat(value, 0)
	}
	if value, ok := workflowFloatAt(values, 9); ok {
		metric["clickCountMom"] = workflowRoundFloat(value, 6)
	}
	if value, ok := workflowFloatAt(values, 10); ok {
		metric["transactionPeople"] = workflowRoundFloat(value, 0)
	}
	if value, ok := workflowFloatAt(values, 11); ok && len(values) >= 14 {
		metric["transactionPeopleMom"] = workflowRoundFloat(value, 6)
	}
	conversionIndex := 12
	conversionMomIndex := 13
	if len(values) == 12 {
		conversionIndex = 11
		conversionMomIndex = -1
	}
	if value, ok := workflowFloatAt(values, conversionIndex); ok {
		metric["searchConversionRate"] = workflowRoundFloat(value, 6)
	}
	if conversionMomIndex >= 0 {
		if value, ok := workflowFloatAt(values, conversionMomIndex); ok {
			metric["searchConversionRateMom"] = workflowRoundFloat(value, 6)
		}
	}
	if clicks, clicksOK := workflowFloatAt(values, 8); clicksOK {
		if exposureTimes, exposureOK := workflowFloatAt(values, 6); exposureOK && exposureTimes > 0 {
			metric["clickThroughRate"] = workflowRoundFloat(clicks/exposureTimes, 6)
		}
	}
	if finalPrice, priceOK := workflowFloatAt(values, 3); priceOK {
		if transactionPeople, txOK := workflowFloatAt(values, 10); txOK {
			metric["estimatedSearchGMV"] = workflowRoundFloat(finalPrice*transactionPeople, 2)
		}
	}
	return metric
}

func workflowIsSKUSearchHeader(values []interface{}) bool {
	return workflowHeaderContains(values, "SKU", "日期", "商品", "曝光", "点击", "转化")
}

func workflowIsOrderDetailHeader(values []interface{}) bool {
	return workflowHeaderContains(values, "时间", "订单号", "SKU", "商品名称", "订单金额")
}

func workflowIsTrafficOverviewHeader(values []interface{}) bool {
	return workflowHeaderContains(values, "时间", "店铺访客数", "店铺浏览量", "成交金额")
}

func workflowLooksLikeSKUSearchRow(values []interface{}) bool {
	if len(values) < 11 {
		return false
	}
	return workflowCleanIdentifier(workflowValueAt(values, 0)) != "" &&
		workflowNormalizeFactDate(workflowStringAt(values, 1)) != "" &&
		workflowStringAt(values, 2) != ""
}

func workflowLooksLikeOrderDetailRow(values []interface{}) bool {
	if len(values) < 9 {
		return false
	}
	return workflowNormalizeFactDate(workflowStringAt(values, 0)) != "" &&
		workflowCleanIdentifier(workflowValueAt(values, 1)) != "" &&
		workflowCleanIdentifier(workflowValueAt(values, 2)) != "" &&
		workflowStringAt(values, 3) != ""
}

func workflowLooksLikeTrafficOverviewRow(values []interface{}) bool {
	if len(values) < 10 {
		return false
	}
	if workflowNormalizeFactDate(workflowStringAt(values, 0)) == "" {
		return false
	}
	_, visitorOK := workflowFloatAt(values, 1)
	_, pageViewOK := workflowFloatAt(values, 4)
	return visitorOK && pageViewOK
}

func workflowLooksLikeGenericHeader(values []interface{}) bool {
	if len(values) < 2 {
		return false
	}
	textCount := 0
	nonEmpty := 0
	for _, value := range values {
		text := strings.TrimSpace(toStringLoose(value))
		if text == "" {
			continue
		}
		nonEmpty++
		if _, ok := workflowFloatLoose(text); !ok || strings.ContainsAny(text, "年月日时间名称类型计划单元组词SKU商品广告点击曝光花费成交订单金额") {
			textCount++
		}
	}
	return nonEmpty >= 2 && textCount >= 2 && float64(textCount)/float64(nonEmpty) >= 0.6
}

func workflowAppendGenericTableRow(tables map[string]*workflowGenericTable, headerValues []interface{}, values []interface{}, sourceRef, fileName, sheetName string) bool {
	headers := workflowStringValues(headerValues)
	headers = workflowUniqueColumns(headers)
	if len(headers) < 2 {
		return false
	}
	nonEmpty := 0
	for _, value := range values {
		if strings.TrimSpace(toStringLoose(value)) != "" {
			nonEmpty++
		}
	}
	if nonEmpty == 0 || workflowLooksLikeGenericHeader(values) {
		return false
	}
	key := fallbackText(strings.TrimSpace(fileName), "uploaded") + "|" + fallbackText(strings.TrimSpace(sheetName), "sheet")
	table := tables[key]
	if table == nil {
		table = &workflowGenericTable{
			FileName:  fileName,
			SheetName: sheetName,
			Headers:   headers,
		}
		tables[key] = table
	}
	if len(table.Headers) < len(headers) {
		table.Headers = headers
	}
	table.Rows = append(table.Rows, workflowGenericTableRow{
		SourceRef: sourceRef,
		FactDate:  workflowFirstDate(strings.Join(workflowStringValues(values), "\t")),
		Values:    values,
	})
	return true
}

func workflowSortedGenericTables(tables map[string]*workflowGenericTable) []*workflowGenericTable {
	out := make([]*workflowGenericTable, 0, len(tables))
	for _, table := range tables {
		if len(table.Rows) > 0 {
			out = append(out, table)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.Join([]string{out[i].FileName, out[i].SheetName}, "|")
		right := strings.Join([]string{out[j].FileName, out[j].SheetName}, "|")
		return left < right
	})
	return out
}

func workflowGenericTableColumns(tables []*workflowGenericTable) []string {
	columns := []string{"数据层级", "日期"}
	for _, table := range tables {
		for _, header := range table.Headers {
			header = strings.TrimSpace(header)
			if header == "" {
				continue
			}
			columns = append(columns, header)
		}
	}
	columns = append(columns, workflowAIDataCurationTailColumns...)
	return workflowUniqueColumns(columns)
}

func workflowGenericTableReportRows(tables []*workflowGenericTable) []interface{} {
	rows := make([]interface{}, 0)
	for _, table := range tables {
		rows = append(rows, workflowGenericTableSummaryRow(table))
		for _, row := range table.Rows {
			item := map[string]interface{}{
				"数据层级":   "明细",
				"日期":     row.FactDate,
				"数据是否入库": "否",
				"业务判断":   "该表未匹配到长期事实库的专用结构，按实际字段作为本次报表明细展示。",
				"运营建议":   "如需沉淀为长期经营事实，请先为该数据源配置字段映射或专用工作流节点。",
				"来源":     row.SourceRef,
			}
			for index, header := range table.Headers {
				if strings.TrimSpace(header) == "" {
					continue
				}
				item[header] = workflowReportValue(workflowValueAt(row.Values, index))
			}
			rows = append(rows, item)
		}
	}
	return rows
}

func workflowGenericTableSummaryRow(table *workflowGenericTable) map[string]interface{} {
	row := map[string]interface{}{
		"数据层级":   "表格汇总",
		"日期":     workflowGenericTableSummaryDate(table),
		"数据是否入库": "否",
		"业务判断":   fmt.Sprintf("识别到 %d 行、%d 列数据；未套用 SKU、订单或店铺流量模板。", len(table.Rows), len(table.Headers)),
		"运营建议":   "本次仅按原始字段汇总展示；后续可为广告、活动或其他数据源增加专用解析模板。",
		"来源":     fallbackText(table.FileName, table.SheetName),
	}
	for index, header := range table.Headers {
		header = strings.TrimSpace(header)
		if header == "" {
			continue
		}
		if !workflowGenericColumnShouldSummarize(header) {
			continue
		}
		sum, count := 0.0, 0
		for _, detail := range table.Rows {
			if value, ok := workflowFloatAt(detail.Values, index); ok {
				sum += value
				count++
			}
		}
		if count == 0 {
			continue
		}
		if workflowGenericColumnShouldAverage(header) {
			row[header] = workflowRoundFloat(sum/float64(count), 4)
		} else {
			row[header] = workflowRoundFloat(sum, 4)
		}
	}
	return row
}

func workflowGenericColumnShouldSummarize(header string) bool {
	header = strings.ToLower(strings.TrimSpace(header))
	if header == "" {
		return false
	}
	blockedTerms := []string{"id", "编号", "代码", "编码", "日期", "时间", "名称", "名字", "订单号", "sku", "spu", "计划id", "单元id"}
	for _, term := range blockedTerms {
		if strings.Contains(header, term) {
			return false
		}
	}
	return true
}

func workflowGenericColumnShouldAverage(header string) bool {
	header = strings.ToLower(strings.TrimSpace(header))
	return strings.Contains(header, "率") ||
		strings.Contains(header, "roi") ||
		strings.Contains(header, "roas") ||
		strings.Contains(header, "ctr") ||
		strings.Contains(header, "cpc") ||
		strings.Contains(header, "cpm") ||
		strings.Contains(header, "占比") ||
		strings.Contains(header, "环比")
}

func workflowGenericTableSummaryDate(table *workflowGenericTable) string {
	for _, row := range table.Rows {
		if row.FactDate != "" {
			return row.FactDate
		}
	}
	return ""
}

func workflowGenericTablesFallbackPayload(tables map[string]*workflowGenericTable, metadata []interface{}, parseErr error) map[string]interface{} {
	sorted := workflowSortedGenericTables(tables)
	columns := workflowGenericTableColumns(sorted)
	rows := workflowGenericTableReportRows(sorted)
	rowCount := 0
	for _, table := range sorted {
		rowCount += len(table.Rows)
	}
	warning := "AI 未返回可解析 JSON；未识别到专用事实结构，已按上传表格的实际表头生成字段驱动报表。"
	if parseErr != nil {
		warning = fmt.Sprintf("%s 解析错误：%v", warning, parseErr)
	}
	return map[string]interface{}{
		"analysisSummary":  fmt.Sprintf("已按原始表头整理 %d 个表格、%d 行数据；本次未生成长期入库事实，避免把广告或其他数据误归纳为 SKU/订单指标。", len(sorted), rowCount),
		"persistableFacts": []interface{}{},
		"metadataOnlyData": metadata,
		"reportTable": map[string]interface{}{
			"columns": columns,
			"rows":    rows,
		},
		"warnings": []interface{}{warning},
	}
}

func buildWorkflowAIDataCurationStructuredFallbackPayload(execCtx *workflowExecutionContext, rawText string, parseErr error) map[string]interface{} {
	rawBlocks := workflowRawBlocksFromExecution(execCtx)
	if len(rawBlocks) == 0 {
		return nil
	}

	skuAggregates := map[string]*workflowSKUOperationAggregate{}
	trafficAggregates := map[string]*workflowShopTrafficAggregate{}
	genericTables := map[string]*workflowGenericTable{}
	metadata := make([]interface{}, 0)
	seenRows := map[string]bool{}
	currentKindBySheet := map[string]string{}
	genericHeaderBySheet := map[string][]interface{}{}
	processedRows := 0
	unrecognizedRows := 0

	appendMetadata := func(sourceRef, reason string, data map[string]interface{}) {
		metadata = append(metadata, map[string]interface{}{
			"sourceRef": sourceRef,
			"reason":    reason,
			"data":      data,
		})
	}
	getSKUAggregate := func(skuID, factDate, productName string) *workflowSKUOperationAggregate {
		key := skuID + "|" + factDate
		agg := skuAggregates[key]
		if agg == nil {
			agg = &workflowSKUOperationAggregate{
				SKUID:       skuID,
				FactDate:    factDate,
				ProductName: productName,
			}
			skuAggregates[key] = agg
		}
		if agg.ProductName == "" && productName != "" {
			agg.ProductName = productName
		}
		return agg
	}
	processSKUSearchRow := func(values []interface{}, sourceRef, fileName, sheetName string, rowIndex int) bool {
		skuID := workflowCleanIdentifier(workflowValueAt(values, 0))
		factDate := workflowNormalizeFactDate(workflowStringAt(values, 1))
		productName := workflowStringAt(values, 2)
		if skuID == "" || factDate == "" || productName == "" {
			return false
		}
		dedupeKey := "search|" + skuID + "|" + factDate
		if seenRows[dedupeKey] {
			appendMetadata(sourceRef, "重复的 SKU/日期搜索指标，已保留为本次报表元数据，不重复计入汇总和入库事实。", map[string]interface{}{
				"fileName": fileName, "sheetName": sheetName, "rowIndex": rowIndex, "skuId": skuID, "factDate": factDate,
			})
			return true
		}
		seenRows[dedupeKey] = true
		agg := getSKUAggregate(skuID, factDate, productName)
		agg.SourceRefs = workflowAddSourceRef(agg.SourceRefs, sourceRef)
		if value, ok := workflowFloatAt(values, 3); ok {
			agg.HasFinalPrice, agg.FinalPrice = true, value
		}
		if value, ok := workflowFloatAt(values, 4); ok {
			agg.HasExposurePeople, agg.ExposurePeople = true, value
		}
		if value, ok := workflowFloatAt(values, 5); ok {
			agg.HasExposurePeopleMom, agg.ExposurePeopleMom = true, value
		}
		if value, ok := workflowFloatAt(values, 6); ok {
			agg.HasExposureTimes, agg.ExposureTimes = true, value
		}
		if value, ok := workflowFloatAt(values, 7); ok {
			agg.HasExposureTimesMom, agg.ExposureTimesMom = true, value
		}
		if value, ok := workflowFloatAt(values, 8); ok {
			agg.HasClickCount, agg.ClickCount = true, value
		}
		if value, ok := workflowFloatAt(values, 9); ok {
			agg.HasClickCountMom, agg.ClickCountMom = true, value
		}
		if value, ok := workflowFloatAt(values, 10); ok {
			agg.HasTransactionPeople, agg.TransactionPeople = true, value
		}
		if value, ok := workflowFloatAt(values, 11); ok && len(values) >= 14 {
			agg.HasTransactionPeopleMom, agg.TransactionPeopleMom = true, value
		}
		conversionIndex := 12
		conversionMomIndex := 13
		if len(values) == 12 {
			conversionIndex = 11
			conversionMomIndex = -1
		}
		if value, ok := workflowFloatAt(values, conversionIndex); ok {
			agg.HasSearchConversionRate, agg.SearchConversionRate = true, value
		}
		if conversionMomIndex >= 0 {
			if value, ok := workflowFloatAt(values, conversionMomIndex); ok {
				agg.HasSearchConversionRateMom, agg.SearchConversionRateMom = true, value
			}
		}
		if !agg.HasSearchConversionRate {
			if value, ok := workflowRatio(agg.TransactionPeople, agg.ClickCount, agg.HasTransactionPeople, agg.HasClickCount); ok {
				agg.HasSearchConversionRate, agg.SearchConversionRate = true, value
			}
		}
		processedRows++
		return true
	}
	processOrderRow := func(values []interface{}, sourceRef, fileName, sheetName string, rowIndex int) bool {
		factDate := workflowNormalizeFactDate(workflowStringAt(values, 0))
		orderNo := workflowCleanIdentifier(workflowValueAt(values, 1))
		skuID := workflowCleanIdentifier(workflowValueAt(values, 2))
		productName := workflowStringAt(values, 3)
		if factDate == "" || orderNo == "" || skuID == "" || productName == "" {
			return false
		}
		dedupeKey := "order|" + orderNo + "|" + skuID
		if seenRows[dedupeKey] {
			appendMetadata(sourceRef, "重复订单行，已保留为本次报表元数据，不重复计入汇总。", map[string]interface{}{
				"fileName": fileName, "sheetName": sheetName, "rowIndex": rowIndex, "orderNo": orderNo, "skuId": skuID,
			})
			return true
		}
		seenRows[dedupeKey] = true
		agg := getSKUAggregate(skuID, factDate, productName)
		agg.SourceRefs = workflowAddSourceRef(agg.SourceRefs, sourceRef)
		agg.OrderCount++
		if value, ok := workflowFloatAt(values, 5); ok {
			agg.PreDiscountAmount += value
		}
		if value, ok := workflowFloatAt(values, 6); ok {
			agg.UnitsSold += value
		}
		if value, ok := workflowFloatAt(values, 7); ok {
			agg.DiscountAmount += value
		}
		if value, ok := workflowFloatAt(values, 8); ok {
			agg.OrderAmount += value
		}
		if value, ok := workflowFloatAt(values, 9); ok {
			agg.FreightAmount += value
		}
		if value, ok := workflowFloatAt(values, 10); ok {
			agg.ServiceFeeAmount += value
		}
		if !agg.HasFinalPrice && agg.UnitsSold > 0 && agg.OrderAmount > 0 {
			agg.HasFinalPrice, agg.FinalPrice = true, agg.OrderAmount/agg.UnitsSold
		}
		processedRows++
		return true
	}
	processTrafficRow := func(values []interface{}, sourceRef, fileName, sheetName string, rowIndex int) bool {
		factDate := workflowNormalizeFactDate(workflowStringAt(values, 0))
		if factDate == "" {
			return false
		}
		dedupeKey := "traffic|" + factDate
		if seenRows[dedupeKey] {
			appendMetadata(sourceRef, "重复的店铺流量日汇总，已保留为本次报表元数据，不重复计入汇总。", map[string]interface{}{
				"fileName": fileName, "sheetName": sheetName, "rowIndex": rowIndex, "factDate": factDate,
			})
			return true
		}
		seenRows[dedupeKey] = true
		traffic := trafficAggregates[factDate]
		if traffic == nil {
			traffic = &workflowShopTrafficAggregate{FactDate: factDate, Metrics: map[string]float64{}}
			trafficAggregates[factDate] = traffic
		}
		traffic.SourceRefs = workflowAddSourceRef(traffic.SourceRefs, sourceRef)
		for _, spec := range []struct {
			index int
			key   string
		}{
			{1, "shopVisitors"}, {4, "shopPageViews"}, {10, "productVisitors"}, {13, "productPageViews"},
			{22, "uvValue"}, {25, "customerUnitPrice"}, {28, "productExposureTimes"}, {31, "productExposurePeople"},
			{34, "dealCustomers"}, {37, "cartCustomers"}, {40, "cartConversionRate"}, {46, "dealConversionRate"},
			{49, "dealUnits"}, {52, "dealOrders"}, {55, "dealAmount"},
		} {
			if value, ok := workflowFloatAt(values, spec.index); ok {
				traffic.Metrics[spec.key] = value
			}
		}
		processedRows++
		return true
	}
	processValues := func(values []interface{}, sourceRef, fileName, sheetName string, rowIndex int) bool {
		if len(values) == 0 {
			return false
		}
		sheetKey := fallbackText(strings.TrimSpace(sheetName), "default")
		if workflowIsSKUSearchHeader(values) {
			currentKindBySheet[sheetKey] = "sku_search"
			return true
		}
		if workflowIsOrderDetailHeader(values) {
			currentKindBySheet[sheetKey] = "order_detail"
			return true
		}
		if workflowIsTrafficOverviewHeader(values) {
			currentKindBySheet[sheetKey] = "traffic_overview"
			return true
		}
		switch currentKindBySheet[sheetKey] {
		case "sku_search":
			if processSKUSearchRow(values, sourceRef, fileName, sheetName, rowIndex) {
				return true
			}
		case "order_detail":
			if processOrderRow(values, sourceRef, fileName, sheetName, rowIndex) {
				return true
			}
		case "traffic_overview":
			if processTrafficRow(values, sourceRef, fileName, sheetName, rowIndex) {
				return true
			}
		}
		if workflowLooksLikeSKUSearchRow(values) && processSKUSearchRow(values, sourceRef, fileName, sheetName, rowIndex) {
			return true
		}
		if workflowLooksLikeOrderDetailRow(values) && processOrderRow(values, sourceRef, fileName, sheetName, rowIndex) {
			return true
		}
		if workflowLooksLikeTrafficOverviewRow(values) && processTrafficRow(values, sourceRef, fileName, sheetName, rowIndex) {
			return true
		}
		if workflowLooksLikeGenericHeader(values) {
			currentKindBySheet[sheetKey] = "generic_table"
			genericHeaderBySheet[sheetKey] = values
			return true
		}
		if currentKindBySheet[sheetKey] == "generic_table" {
			if workflowAppendGenericTableRow(genericTables, genericHeaderBySheet[sheetKey], values, sourceRef, fileName, sheetName) {
				processedRows++
				return true
			}
		}
		unrecognizedRows++
		if unrecognizedRows <= 20 {
			appendMetadata(sourceRef, "该行暂未匹配到已支持的订单、搜索或流量表结构，仅作为本次报表元数据保留。", map[string]interface{}{
				"fileName": fileName, "sheetName": sheetName, "rowIndex": rowIndex, "values": workflowStringValues(values),
			})
		}
		return false
	}

	for blockIndex, item := range rawBlocks {
		block := workflowMapValue(item)
		blockID := fallbackText(strings.TrimSpace(toStringLoose(block["block_id"])), fmt.Sprintf("raw_block_%d", blockIndex+1))
		blockText := strings.TrimSpace(toStringLoose(block["text"]))
		if blockText == "" {
			continue
		}
		var workbook map[string]interface{}
		if err := json.Unmarshal([]byte(blockText), &workbook); err == nil && len(workflowSliceValue(workbook["sheets"])) > 0 {
			fileName := strings.TrimSpace(toStringLoose(workbook["file_name"]))
			for _, sheetItem := range workflowSliceValue(workbook["sheets"]) {
				sheet := workflowMapValue(sheetItem)
				sheetName := fallbackText(strings.TrimSpace(toStringLoose(sheet["sheet_name"])), strings.TrimSpace(toStringLoose(sheet["name"])))
				for rowIndex, rowItem := range workflowSliceValue(sheet["rows"]) {
					row := workflowMapValue(rowItem)
					values := workflowSliceValue(row["values"])
					if len(values) == 0 {
						values = workflowSliceValue(rowItem)
					}
					if len(values) == 0 {
						continue
					}
					if index := workflowIntLoose(row["row_index"]); index > 0 {
						rowIndex = index
					}
					sourceRef := fmt.Sprintf("%s:%s:row%d", blockID, sheetName, rowIndex+1)
					processValues(values, sourceRef, fileName, sheetName, rowIndex+1)
				}
			}
			continue
		}
		sheetName, values := workflowRawBlockValues(blockText)
		fileName := strings.TrimSpace(toStringLoose(block["fileName"]))
		if fileName == "" {
			fileName = strings.TrimSpace(toStringLoose(workflowMapValue(block["metadata"])["fileName"]))
		}
		rowIndex := workflowIntLoose(workflowMapValue(block["metadata"])["rowIndex"])
		processValues(values, blockID, fileName, sheetName, rowIndex)
	}

	if len(skuAggregates) == 0 && len(trafficAggregates) == 0 && len(genericTables) == 0 {
		return nil
	}
	if len(skuAggregates) == 0 && len(trafficAggregates) == 0 && len(genericTables) > 0 {
		return workflowGenericTablesFallbackPayload(genericTables, metadata, parseErr)
	}
	skus := workflowSortedSKUAggregates(skuAggregates)
	traffics := workflowSortedTrafficAggregates(trafficAggregates)
	facts := workflowBusinessFactsFromAggregates(execCtx, skus, traffics)
	reportColumns, reportRows := workflowBusinessReportFromAggregates(skus, traffics)
	warning := "AI 未返回可解析 JSON，已使用确定性运营数据解析生成中文业务报表。"
	if parseErr != nil {
		warning = fmt.Sprintf("%s 解析错误：%v", warning, parseErr)
	}
	return map[string]interface{}{
		"analysisSummary":  workflowBusinessAnalysisSummary(skus, traffics, processedRows, len(facts)),
		"persistableFacts": facts,
		"metadataOnlyData": metadata,
		"reportTable": map[string]interface{}{
			"columns": reportColumns,
			"rows":    reportRows,
		},
		"warnings": []interface{}{warning},
	}
}

func workflowSortedSKUAggregates(items map[string]*workflowSKUOperationAggregate) []*workflowSKUOperationAggregate {
	out := make([]*workflowSKUOperationAggregate, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FactDate != out[j].FactDate {
			return out[i].FactDate > out[j].FactDate
		}
		if out[i].OrderAmount != out[j].OrderAmount {
			return out[i].OrderAmount > out[j].OrderAmount
		}
		if out[i].ExposureTimes != out[j].ExposureTimes {
			return out[i].ExposureTimes > out[j].ExposureTimes
		}
		return out[i].SKUID < out[j].SKUID
	})
	return out
}

func workflowSortedTrafficAggregates(items map[string]*workflowShopTrafficAggregate) []*workflowShopTrafficAggregate {
	out := make([]*workflowShopTrafficAggregate, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].FactDate > out[j].FactDate
	})
	return out
}

func workflowPutMetricNumber(metric map[string]interface{}, key string, value float64, ok bool, decimals int) {
	if ok {
		metric[key] = workflowRoundFloat(value, decimals)
	}
}

func workflowSKUAggregateMetricMap(agg *workflowSKUOperationAggregate) map[string]interface{} {
	metric := map[string]interface{}{}
	workflowPutMetricNumber(metric, "finalPrice", agg.FinalPrice, agg.HasFinalPrice, 2)
	workflowPutMetricNumber(metric, "exposurePeople", agg.ExposurePeople, agg.HasExposurePeople, 0)
	workflowPutMetricNumber(metric, "exposurePeopleMom", agg.ExposurePeopleMom, agg.HasExposurePeopleMom, 6)
	workflowPutMetricNumber(metric, "exposureTimes", agg.ExposureTimes, agg.HasExposureTimes, 0)
	workflowPutMetricNumber(metric, "exposureTimesMom", agg.ExposureTimesMom, agg.HasExposureTimesMom, 6)
	workflowPutMetricNumber(metric, "clickCount", agg.ClickCount, agg.HasClickCount, 0)
	workflowPutMetricNumber(metric, "clickCountMom", agg.ClickCountMom, agg.HasClickCountMom, 6)
	workflowPutMetricNumber(metric, "transactionPeople", agg.TransactionPeople, agg.HasTransactionPeople, 0)
	workflowPutMetricNumber(metric, "transactionPeopleMom", agg.TransactionPeopleMom, agg.HasTransactionPeopleMom, 6)
	workflowPutMetricNumber(metric, "searchConversionRate", agg.SearchConversionRate, agg.HasSearchConversionRate, 6)
	workflowPutMetricNumber(metric, "searchConversionRateMom", agg.SearchConversionRateMom, agg.HasSearchConversionRateMom, 6)
	if ctr, ok := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes); ok {
		metric["clickThroughRate"] = workflowRoundFloat(ctr, 6)
	}
	if agg.HasFinalPrice && agg.HasTransactionPeople {
		metric["estimatedSearchGMV"] = workflowRoundFloat(agg.FinalPrice*agg.TransactionPeople, 2)
	}
	if agg.OrderCount > 0 {
		metric["orderCount"] = agg.OrderCount
		metric["unitsSold"] = workflowRoundFloat(agg.UnitsSold, 0)
		metric["preDiscountAmount"] = workflowRoundFloat(agg.PreDiscountAmount, 2)
		metric["discountAmount"] = workflowRoundFloat(agg.DiscountAmount, 2)
		metric["orderAmount"] = workflowRoundFloat(agg.OrderAmount, 2)
		metric["freightAmount"] = workflowRoundFloat(agg.FreightAmount, 2)
		metric["serviceFeeAmount"] = workflowRoundFloat(agg.ServiceFeeAmount, 2)
		metric["averageOrderValue"] = workflowRoundFloat(agg.OrderAmount/float64(agg.OrderCount), 2)
	}
	return metric
}

func workflowTrafficMetricMap(traffic *workflowShopTrafficAggregate) map[string]interface{} {
	metric := map[string]interface{}{}
	for key, value := range traffic.Metrics {
		decimals := 2
		if strings.Contains(strings.ToLower(key), "rate") {
			decimals = 6
		}
		metric[key] = workflowRoundFloat(value, decimals)
	}
	return metric
}

func workflowBusinessFactsFromAggregates(execCtx *workflowExecutionContext, skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) []interface{} {
	facts := make([]interface{}, 0, len(skus)+len(traffics))
	for _, agg := range skus {
		metric := workflowSKUAggregateMetricMap(agg)
		if len(metric) == 0 {
			continue
		}
		qualityScore := 88
		if agg.HasExposureTimes && agg.OrderCount > 0 {
			qualityScore = 94
		}
		facts = append(facts, map[string]interface{}{
			"factType": "sku_daily_fact",
			"factDate": agg.FactDate,
			"shopId":   execCtx.Request.ShopID,
			"dimension": map[string]interface{}{
				"skuId":       agg.SKUID,
				"productName": agg.ProductName,
			},
			"metric":       metric,
			"qualityScore": qualityScore,
			"sourceRef":    workflowJoinSourceRefs(agg.SourceRefs),
			"reason":       "识别到 SKU、日期和可量化的搜索/订单运营指标，可作为店铺后续分析源数据。",
		})
	}
	for _, traffic := range traffics {
		metric := workflowTrafficMetricMap(traffic)
		if len(metric) == 0 {
			continue
		}
		facts = append(facts, map[string]interface{}{
			"factType": "shop_daily_fact",
			"factDate": traffic.FactDate,
			"shopId":   execCtx.Request.ShopID,
			"dimension": map[string]interface{}{
				"scope": "shop",
			},
			"metric":       metric,
			"qualityScore": 92,
			"sourceRef":    workflowJoinSourceRefs(traffic.SourceRefs),
			"reason":       "识别到店铺日维度流量、转化和成交指标，可作为全店经营分析源数据。",
		})
	}
	return facts
}

func workflowBusinessReportFromAggregates(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) ([]string, []interface{}) {
	columns := workflowBusinessReportColumnsFromAggregates(skus, traffics)
	rows := make([]interface{}, 0, len(skus)+1)
	rows = append(rows, workflowBusinessSummaryReportRow(skus, traffics))
	for _, agg := range skus {
		rows = append(rows, workflowSKUBusinessReportRow(agg))
	}
	return columns, rows
}

func workflowBusinessReportColumnsFromAggregates(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) []string {
	profile := workflowReportColumnProfileFromAggregates(skus, traffics)
	columns := make([]string, 0, 32)
	columns = append(columns, workflowAIDataCurationBaseColumns...)
	if profile.HasSKU {
		columns = append(columns, workflowAIDataCurationSKUColumns...)
	}
	if profile.HasSearch {
		for _, column := range workflowAIDataCurationSearchColumns {
			if !profile.HasSearchMOM && strings.Contains(column, "环比") {
				continue
			}
			columns = append(columns, column)
		}
	}
	if profile.HasOrder {
		columns = append(columns, workflowAIDataCurationOrderColumns...)
	}
	if profile.HasTraffic {
		for _, column := range workflowAIDataCurationTrafficColumns {
			if !profile.HasTrafficGMV && column == "店铺成交金额" {
				continue
			}
			columns = append(columns, column)
		}
	}
	columns = append(columns, workflowAIDataCurationTailColumns...)
	return workflowUniqueColumns(columns)
}

func workflowReportColumnProfileFromAggregates(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) workflowReportColumnProfile {
	profile := workflowReportColumnProfile{
		HasSKU:       len(skus) > 0,
		HasTraffic:   len(traffics) > 0,
		HasSearch:    false,
		HasOrder:     false,
		HasSearchMOM: false,
	}
	for _, agg := range skus {
		if agg.HasExposurePeople || agg.HasExposureTimes || agg.HasClickCount || agg.HasTransactionPeople || agg.HasSearchConversionRate || agg.HasFinalPrice {
			profile.HasSearch = true
		}
		if agg.HasExposurePeopleMom || agg.HasExposureTimesMom || agg.HasClickCountMom || agg.HasTransactionPeopleMom || agg.HasSearchConversionRateMom {
			profile.HasSearchMOM = true
		}
		if agg.OrderCount > 0 || agg.UnitsSold > 0 || agg.OrderAmount > 0 || agg.DiscountAmount > 0 {
			profile.HasOrder = true
		}
	}
	for _, traffic := range traffics {
		if traffic.Metrics["dealAmount"] != 0 {
			profile.HasTrafficGMV = true
		}
	}
	return profile
}

func workflowUniqueColumns(columns []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(columns))
	for _, column := range columns {
		column = strings.TrimSpace(column)
		if column == "" || seen[column] {
			continue
		}
		seen[column] = true
		out = append(out, column)
	}
	return out
}

func workflowTrafficTotals(traffics []*workflowShopTrafficAggregate) map[string]float64 {
	totals := map[string]float64{}
	for _, traffic := range traffics {
		for key, value := range traffic.Metrics {
			totals[key] += value
		}
	}
	return totals
}

func workflowSummaryFactDate(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) string {
	if len(skus) > 0 {
		return skus[0].FactDate
	}
	if len(traffics) > 0 {
		return traffics[0].FactDate
	}
	return ""
}

func workflowBusinessSummaryReportRow(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate) map[string]interface{} {
	var exposurePeople, exposureTimes, clicks, searchTransactions, estimatedSearchGMV float64
	var hasExposurePeople, hasExposureTimes, hasClicks, hasSearchTransactions bool
	var orderCount int
	var unitsSold, orderAmount, discountAmount float64
	for _, agg := range skus {
		if agg.HasExposurePeople {
			hasExposurePeople = true
			exposurePeople += agg.ExposurePeople
		}
		if agg.HasExposureTimes {
			hasExposureTimes = true
			exposureTimes += agg.ExposureTimes
		}
		if agg.HasClickCount {
			hasClicks = true
			clicks += agg.ClickCount
		}
		if agg.HasTransactionPeople {
			hasSearchTransactions = true
			searchTransactions += agg.TransactionPeople
		}
		if agg.HasFinalPrice && agg.HasTransactionPeople {
			estimatedSearchGMV += agg.FinalPrice * agg.TransactionPeople
		}
		orderCount += agg.OrderCount
		unitsSold += agg.UnitsSold
		orderAmount += agg.OrderAmount
		discountAmount += agg.DiscountAmount
	}
	trafficTotals := workflowTrafficTotals(traffics)
	ctr, ctrOK := workflowRatio(clicks, exposureTimes, hasClicks, hasExposureTimes)
	searchConversion, searchConversionOK := workflowRatio(searchTransactions, clicks, hasSearchTransactions, hasClicks)
	avgOrder := 0.0
	avgOrderOK := orderCount > 0
	if avgOrderOK {
		avgOrder = orderAmount / float64(orderCount)
	}
	return map[string]interface{}{
		"数据层级":    "全店汇总",
		"日期":      workflowSummaryFactDate(skus, traffics),
		"SKU ID":  "",
		"商品名称":    fmt.Sprintf("汇总 %d 个 SKU", len(skus)),
		"到手价":     nil,
		"曝光人数":    workflowNullableNumber(exposurePeople, hasExposurePeople, 0),
		"曝光人数环比":  nil,
		"曝光次数":    workflowNullableNumber(exposureTimes, hasExposureTimes, 0),
		"曝光次数环比":  nil,
		"点击次数":    workflowNullableNumber(clicks, hasClicks, 0),
		"点击次数环比":  nil,
		"点击率":     workflowPercentText(ctr, ctrOK),
		"成交人数":    workflowNullableNumber(searchTransactions, hasSearchTransactions, 0),
		"搜索转化率":   workflowPercentText(searchConversion, searchConversionOK),
		"搜索转化率环比": nil,
		"订单数":     orderCount,
		"成交件数":    workflowRoundFloat(unitsSold, 0),
		"订单金额":    workflowRoundFloat(orderAmount, 2),
		"优惠金额":    workflowRoundFloat(discountAmount, 2),
		"客单价":     workflowNullableNumber(avgOrder, avgOrderOK, 2),
		"预估搜索成交额": workflowRoundFloat(estimatedSearchGMV, 2),
		"店铺访客数":   workflowNullableNumber(trafficTotals["shopVisitors"], trafficTotals["shopVisitors"] != 0, 0),
		"店铺浏览量":   workflowNullableNumber(trafficTotals["shopPageViews"], trafficTotals["shopPageViews"] != 0, 0),
		"商品曝光次数":  workflowNullableNumber(trafficTotals["productExposureTimes"], trafficTotals["productExposureTimes"] != 0, 0),
		"商品曝光人数":  workflowNullableNumber(trafficTotals["productExposurePeople"], trafficTotals["productExposurePeople"] != 0, 0),
		"成交客户数":   workflowNullableNumber(trafficTotals["dealCustomers"], trafficTotals["dealCustomers"] != 0, 0),
		"加购客户数":   workflowNullableNumber(trafficTotals["cartCustomers"], trafficTotals["cartCustomers"] != 0, 0),
		"店铺成交金额":  workflowNullableNumber(trafficTotals["dealAmount"], trafficTotals["dealAmount"] != 0, 2),
		"数据是否入库":  "是",
		"业务判断":    workflowSummaryDiagnosis(skus, trafficTotals),
		"运营建议":    workflowSummaryAdvice(skus, trafficTotals),
		"来源":      "上传资料汇总",
	}
}

func workflowSKUBusinessReportRow(agg *workflowSKUOperationAggregate) map[string]interface{} {
	ctr, ctrOK := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes)
	searchConversion := agg.SearchConversionRate
	searchConversionOK := agg.HasSearchConversionRate
	if !searchConversionOK {
		searchConversion, searchConversionOK = workflowRatio(agg.TransactionPeople, agg.ClickCount, agg.HasTransactionPeople, agg.HasClickCount)
	}
	avgOrder := 0.0
	avgOrderOK := agg.OrderCount > 0
	if avgOrderOK {
		avgOrder = agg.OrderAmount / float64(agg.OrderCount)
	}
	estimatedSearchGMV := 0.0
	estimatedOK := agg.HasFinalPrice && agg.HasTransactionPeople
	if estimatedOK {
		estimatedSearchGMV = agg.FinalPrice * agg.TransactionPeople
	}
	return map[string]interface{}{
		"数据层级":    "SKU明细",
		"日期":      agg.FactDate,
		"SKU ID":  agg.SKUID,
		"商品名称":    summarizeText(agg.ProductName, 120),
		"到手价":     workflowNullableNumber(agg.FinalPrice, agg.HasFinalPrice, 2),
		"曝光人数":    workflowNullableNumber(agg.ExposurePeople, agg.HasExposurePeople, 0),
		"曝光人数环比":  workflowPercentText(agg.ExposurePeopleMom, agg.HasExposurePeopleMom),
		"曝光次数":    workflowNullableNumber(agg.ExposureTimes, agg.HasExposureTimes, 0),
		"曝光次数环比":  workflowPercentText(agg.ExposureTimesMom, agg.HasExposureTimesMom),
		"点击次数":    workflowNullableNumber(agg.ClickCount, agg.HasClickCount, 0),
		"点击次数环比":  workflowPercentText(agg.ClickCountMom, agg.HasClickCountMom),
		"点击率":     workflowPercentText(ctr, ctrOK),
		"成交人数":    workflowNullableNumber(agg.TransactionPeople, agg.HasTransactionPeople, 0),
		"搜索转化率":   workflowPercentText(searchConversion, searchConversionOK),
		"搜索转化率环比": workflowPercentText(agg.SearchConversionRateMom, agg.HasSearchConversionRateMom),
		"订单数":     agg.OrderCount,
		"成交件数":    workflowRoundFloat(agg.UnitsSold, 0),
		"订单金额":    workflowRoundFloat(agg.OrderAmount, 2),
		"优惠金额":    workflowRoundFloat(agg.DiscountAmount, 2),
		"客单价":     workflowNullableNumber(avgOrder, avgOrderOK, 2),
		"预估搜索成交额": workflowNullableNumber(estimatedSearchGMV, estimatedOK, 2),
		"店铺访客数":   nil,
		"店铺浏览量":   nil,
		"商品曝光次数":  nil,
		"商品曝光人数":  nil,
		"成交客户数":   nil,
		"加购客户数":   nil,
		"店铺成交金额":  nil,
		"数据是否入库":  "是",
		"业务判断":    workflowSKUDiagnosis(agg),
		"运营建议":    workflowSKUAdvice(agg),
		"来源":      workflowJoinSourceRefs(agg.SourceRefs),
	}
}

func workflowSKUDiagnosis(agg *workflowSKUOperationAggregate) string {
	ctr, ctrOK := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes)
	searchConversion := agg.SearchConversionRate
	searchConversionOK := agg.HasSearchConversionRate
	if !searchConversionOK {
		searchConversion, searchConversionOK = workflowRatio(agg.TransactionPeople, agg.ClickCount, agg.HasTransactionPeople, agg.HasClickCount)
	}
	if agg.HasExposureTimes && agg.ExposureTimes >= 100 && (!agg.HasClickCount || agg.ClickCount == 0) {
		return "有曝光但几乎没有点击，首图、标题或价格吸引力不足。"
	}
	if ctrOK && agg.ExposureTimes >= 100 && ctr < 0.02 {
		return "曝光基础较好但点击率偏低，流量承接存在问题。"
	}
	if agg.HasClickCount && agg.ClickCount >= 10 && (!agg.HasTransactionPeople || agg.TransactionPeople == 0) && agg.OrderCount == 0 {
		return "有点击但未形成成交，详情页、价格或评价信任需要重点排查。"
	}
	if searchConversionOK && agg.ClickCount >= 20 && searchConversion < 0.03 {
		return "点击后转化偏低，成交链路存在明显损耗。"
	}
	if agg.OrderAmount > 0 && (!agg.HasExposureTimes || agg.ExposureTimes == 0) {
		return "订单表现存在，但缺少对应搜索流量指标，后续应补齐流量来源。"
	}
	if searchConversionOK && searchConversion >= 0.08 {
		return "搜索转化表现较好，可作为放量或活动承接 SKU。"
	}
	if agg.OrderAmount > 0 {
		return "已产生实际成交，建议结合流量效率继续评估利润与投放空间。"
	}
	return "已识别为可沉淀的 SKU 日维度运营数据，当前样本未显示明显异常。"
}

func workflowSKUAdvice(agg *workflowSKUOperationAggregate) string {
	ctr, ctrOK := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes)
	searchConversion := agg.SearchConversionRate
	searchConversionOK := agg.HasSearchConversionRate
	if !searchConversionOK {
		searchConversion, searchConversionOK = workflowRatio(agg.TransactionPeople, agg.ClickCount, agg.HasTransactionPeople, agg.HasClickCount)
	}
	if agg.HasExposureTimes && agg.ExposureTimes >= 100 && (!agg.HasClickCount || agg.ClickCount == 0) {
		return "优先重做首图卖点、标题关键词和到手价表达，再观察点击率是否回升。"
	}
	if ctrOK && agg.ExposureTimes >= 100 && ctr < 0.02 {
		return "先优化搜索展示素材和价格锚点，避免继续扩大低效曝光。"
	}
	if agg.HasClickCount && agg.ClickCount >= 10 && (!agg.HasTransactionPeople || agg.TransactionPeople == 0) && agg.OrderCount == 0 {
		return "检查详情页核心卖点、评价数量、促销承诺和竞品价差，优先做转化实验。"
	}
	if searchConversionOK && agg.ClickCount >= 20 && searchConversion < 0.03 {
		return "围绕详情页、优惠券和售后承诺做 A/B 调整，先提升点击后的成交效率。"
	}
	if searchConversionOK && searchConversion >= 0.08 {
		return "保持当前承接素材，适度增加搜索投放或活动资源，放大高转化 SKU。"
	}
	if agg.OrderAmount > 0 {
		return "保留为销售贡献 SKU，继续补齐搜索、活动和利润数据用于后续诊断。"
	}
	return "继续观察 3-7 天趋势；若曝光增长但点击或成交不跟随，再进入重点优化池。"
}

func workflowSummaryDiagnosis(skus []*workflowSKUOperationAggregate, trafficTotals map[string]float64) string {
	if len(skus) == 0 && len(trafficTotals) > 0 {
		return "已识别店铺级流量和成交汇总，暂未识别 SKU 明细。"
	}
	lowCTR := 0
	zeroConversion := 0
	for _, agg := range skus {
		if ctr, ok := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes); ok && agg.ExposureTimes >= 100 && ctr < 0.02 {
			lowCTR++
		}
		if agg.HasClickCount && agg.ClickCount >= 10 && (!agg.HasTransactionPeople || agg.TransactionPeople == 0) && agg.OrderCount == 0 {
			zeroConversion++
		}
	}
	if lowCTR > 0 || zeroConversion > 0 {
		return fmt.Sprintf("共识别 %d 个 SKU，其中 %d 个存在低点击问题，%d 个存在点击后未成交问题。", len(skus), lowCTR, zeroConversion)
	}
	return fmt.Sprintf("共识别 %d 个 SKU，整体数据可进入后续店铺经营分析。", len(skus))
}

func workflowSummaryAdvice(skus []*workflowSKUOperationAggregate, trafficTotals map[string]float64) string {
	best := workflowTopOrderSKU(skus)
	risk := workflowTopRiskSKU(skus)
	parts := make([]string, 0, 2)
	if best != nil && best.OrderAmount > 0 {
		parts = append(parts, fmt.Sprintf("保留并放大成交贡献最高的 SKU %s。", best.SKUID))
	}
	if risk != nil {
		parts = append(parts, fmt.Sprintf("优先优化 SKU %s 的点击或转化承接。", risk.SKUID))
	}
	if len(parts) == 0 {
		return "按 SKU 持续沉淀搜索、订单和店铺流量数据，下一步可按高曝光低转化清单安排运营实验。"
	}
	return strings.Join(parts, "")
}

func workflowTopOrderSKU(skus []*workflowSKUOperationAggregate) *workflowSKUOperationAggregate {
	var best *workflowSKUOperationAggregate
	for _, agg := range skus {
		if best == nil || agg.OrderAmount > best.OrderAmount {
			best = agg
		}
	}
	return best
}

func workflowTopRiskSKU(skus []*workflowSKUOperationAggregate) *workflowSKUOperationAggregate {
	var risk *workflowSKUOperationAggregate
	var riskScore float64
	for _, agg := range skus {
		score := 0.0
		if ctr, ok := workflowRatio(agg.ClickCount, agg.ExposureTimes, agg.HasClickCount, agg.HasExposureTimes); ok && ctr < 0.02 {
			score += agg.ExposureTimes * (0.02 - ctr)
		}
		if agg.HasClickCount && agg.ClickCount >= 10 && (!agg.HasTransactionPeople || agg.TransactionPeople == 0) && agg.OrderCount == 0 {
			score += agg.ClickCount * 10
		}
		if score > riskScore {
			riskScore = score
			risk = agg
		}
	}
	return risk
}

func workflowBusinessAnalysisSummary(skus []*workflowSKUOperationAggregate, traffics []*workflowShopTrafficAggregate, processedRows, factCount int) string {
	var exposureTimes, clicks, transactions, orderAmount float64
	var hasExposure, hasClicks, hasTransactions bool
	orderCount := 0
	for _, agg := range skus {
		if agg.HasExposureTimes {
			hasExposure = true
			exposureTimes += agg.ExposureTimes
		}
		if agg.HasClickCount {
			hasClicks = true
			clicks += agg.ClickCount
		}
		if agg.HasTransactionPeople {
			hasTransactions = true
			transactions += agg.TransactionPeople
		}
		orderCount += agg.OrderCount
		orderAmount += agg.OrderAmount
	}
	ctr, ctrOK := workflowRatio(clicks, exposureTimes, hasClicks, hasExposure)
	conversion, conversionOK := workflowRatio(transactions, clicks, hasTransactions, hasClicks)
	parts := []string{
		fmt.Sprintf("已解析 %d 行运营数据，识别 %d 个 SKU 和 %d 条店铺流量日汇总，生成 %d 条可入库事实。", processedRows, len(skus), len(traffics), factCount),
	}
	if hasExposure {
		parts = append(parts, fmt.Sprintf("搜索数据汇总：曝光 %.0f 次，点击 %.0f 次，点击率 %v，搜索成交人数 %.0f，搜索转化率 %v。",
			exposureTimes,
			clicks,
			fallbackText(strings.TrimSpace(toStringLoose(workflowPercentText(ctr, ctrOK))), "暂无"),
			transactions,
			fallbackText(strings.TrimSpace(toStringLoose(workflowPercentText(conversion, conversionOK))), "暂无"),
		))
	}
	if orderCount > 0 || orderAmount > 0 {
		parts = append(parts, fmt.Sprintf("订单数据汇总：订单数 %d，订单金额 %.2f。", orderCount, orderAmount))
	}
	if len(traffics) > 0 {
		trafficTotals := workflowTrafficTotals(traffics)
		trafficParts := make([]string, 0, 3)
		if trafficTotals["shopVisitors"] != 0 {
			trafficParts = append(trafficParts, fmt.Sprintf("店铺访客 %.0f", trafficTotals["shopVisitors"]))
		}
		if trafficTotals["shopPageViews"] != 0 {
			trafficParts = append(trafficParts, fmt.Sprintf("店铺浏览 %.0f", trafficTotals["shopPageViews"]))
		}
		if trafficTotals["dealAmount"] != 0 {
			trafficParts = append(trafficParts, fmt.Sprintf("店铺成交金额 %.2f", trafficTotals["dealAmount"]))
		}
		if len(trafficParts) > 0 {
			parts = append(parts, "店铺流量汇总："+strings.Join(trafficParts, "，")+"。")
		}
	}
	if best := workflowTopOrderSKU(skus); best != nil && best.OrderAmount > 0 {
		parts = append(parts, fmt.Sprintf("成交贡献最高 SKU：%s，订单金额 %.2f。", best.SKUID, best.OrderAmount))
	}
	if risk := workflowTopRiskSKU(skus); risk != nil {
		parts = append(parts, fmt.Sprintf("优先关注 SKU：%s，建议先处理点击或转化承接问题。", risk.SKUID))
	}
	return strings.Join(parts, "")
}

func buildWorkflowAIDataCurationSourceText(execCtx *workflowExecutionContext) string {
	sections := []string{
		"Task title: " + execCtx.Request.Title,
		"Task prompt:\n" + execCtx.Request.Prompt,
	}
	if len(execCtx.Request.ContentBlocks) > 0 {
		sections = append(sections, "Uploaded content blocks:\n"+flattenTextBlocks(execCtx.Request.ContentBlocks))
	}
	if len(execCtx.Files) > 0 {
		sections = append(sections, "Uploaded file extraction:\n"+buildAIProcessSourceText(aiProcessRequest{Prompt: execCtx.Request.Prompt, ContentBlocks: execCtx.Request.ContentBlocks}, execCtx.Files))
	}
	if len(execCtx.Request.Input) > 0 {
		sections = append(sections, "Structured input:\n"+toStringLoose(execCtx.Request.Input))
	}
	if last := strings.TrimSpace(toStringLoose(execCtx.Values["lastOutput"])); last != "" && last != "{}" {
		sections = append(sections, "Previous node output:\n"+last)
	}
	return summarizeText(strings.Join(sections, "\n\n"), 30000)
}

// workflowCurationSystemPrompt 数据治理节点默认系统提示词（ai_prompts 表 workflow.curation-system 存储）。
const workflowCurationSystemPrompt = "You are the DataNexus workflow data curator for JD ecommerce shop operations.\n" +
	"Read arbitrary uploaded data such as Excel-derived JSON, CSV text, manual notes, parsed raw blocks, OCR blocks from images/PDFs, and extracted document text.\n" +
	"Split the data into two outputs:\n" +
	"1. persistableFacts: only records that can safely enrich the user's shop operation database.\n" +
	"2. reportTable: a normalized table containing all useful submitted data for this report run, including metadata-only rows.\n" +
	"Return JSON only. Do not wrap it in markdown."

// workflowCurationInstruction 数据治理节点默认指令（ai_prompts 表 workflow.curation-instruction 存储）。
const workflowCurationInstruction = "Prefer conservative persistence. If a value is only descriptive, uncertain, duplicate, or not useful as long-term shop facts, keep it in metadataOnlyData/reportTable instead of persistableFacts.\n" +
	"The report must be data-driven: only calculate metrics, dimensions, and columns that are explicitly present in the submitted data.\n" +
	"Do not infer SKU details, order amount, GMV, conversion, ad spend, ROI, or any other metric when the uploaded data does not contain the required source fields.\n" +
	"If the uploaded data is advertising data, report advertising dimensions and metrics only; do not force SKU detail or order columns unless those exact fields are present."

// workflowCurationSchema 数据治理节点输出 JSON schema（ai_prompts 表 workflow.curation-schema 存储）。
const workflowCurationSchema = "JSON output constraints:\n" +
	"- Return one single valid JSON object only.\n" +
	"- Every object key and every string value must use double quotes.\n" +
	"- Do not output JavaScript object literals, comments, trailing commas, markdown fences, or explanatory prose.\n" +
	"- qualityScore must be a number from 0 to 100.\n" +
	"- reportTable.columns must use Chinese business headers, and each reportTable.rows item must use the same Chinese keys.\n" +
	"- reportTable.columns must be derived from submitted data fields. Do not include SKU, 商品名称, 订单金额, GMV, ROI, 转化率, or similar columns unless the input contains the required source data.\n" +
	"- Calculated values must be computed from uploaded data. If the required numerator or denominator is absent, omit that calculated column instead of guessing.\n" +
	"\n" +
	"Required JSON schema example:\n" +
	"{\n" +
	`  "analysisSummary": "short Chinese summary",\n` +
	`  "persistableFacts": [\n` +
	`    { "factType": "shop_daily_fact|ad_daily_fact|keyword_daily_fact|sku_daily_fact|review_daily_fact", "factDate": "YYYY-MM-DD", "shopId": "optional", "dimension": {}, "metric": {}, "qualityScore": 85, "sourceRef": "source row or sheet", "reason": "why it can persist" }\n` +
	"  ],\n" +
	`  "metadataOnlyData": [ { "sourceRef": "source row or sheet", "reason": "why not persisted", "data": {} } ],\n` +
	`  "reportTable": { "columns": ["数据层级","日期","实际输入字段A","实际输入字段B","可由输入字段计算的指标","数据是否入库","业务判断","运营建议","来源"], "rows": [ { "数据层级": "汇总或明细", "日期": "YYYY-MM-DD", "实际输入字段A": "value", "实际输入字段B": 12, "可由输入字段计算的指标": "computed from source fields only", "数据是否入库": "是或否", "业务判断": "based only on submitted data", "运营建议": "based only on submitted data", "来源": "source row" } ] },\n` +
	`  "warnings": []\n` +
	"}"

func buildWorkflowAIDataCurationMessages(execCtx *workflowExecutionContext, node workflowNodeDefinition) []aiMessage {
	sourceText := buildWorkflowAIDataCurationSourceText(execCtx)
	systemPrompt := strings.TrimSpace(toStringLoose(node.Config["systemPrompt"]))
	if systemPrompt == "" {
		systemPrompt = getPrompt("workflow.curation-system")
		if strings.TrimSpace(systemPrompt) == "" {
			systemPrompt = workflowCurationSystemPrompt
		}
	}
	instruction := strings.TrimSpace(toStringLoose(node.Config["instruction"]))
	if instruction == "" {
		instruction = getPrompt("workflow.curation-instruction")
		if strings.TrimSpace(instruction) == "" {
			instruction = workflowCurationInstruction
		}
	}
	schema := getPrompt("workflow.curation-schema")
	if strings.TrimSpace(schema) == "" {
		schema = workflowCurationSchema
	}
	return []aiMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: strings.Join([]string{
			"Workflow context:",
			fmt.Sprintf("workflowId=%s workflowRunId=%s nodeCode=%s bizModule=%s shopId=%s merchantId=%s", execCtx.WorkflowID, execCtx.RunID, node.Code, execCtx.Request.BizModule, execCtx.Request.ShopID, execCtx.MerchantUser.MerchantID),
			"",
			instruction,
			"",
			schema,
			"",
			"Uploaded data:",
			sourceText,
		}, "\n")},
	}
}

func workflowFactMapField(raw map[string]interface{}, keys ...string) map[string]interface{} {
	for _, key := range keys {
		if value, ok := raw[key]; ok {
			mapped := workflowMapValue(value)
			if len(mapped) > 0 {
				return mapped
			}
		}
	}
	return map[string]interface{}{}
}

func workflowReportTableFromPayload(payload map[string]interface{}) map[string]interface{} {
	table := workflowMapValue(payload["reportTable"])
	rows := workflowSliceValue(table["rows"])
	if len(rows) == 0 {
		rows = workflowSliceValue(payload["reportRows"])
	}
	columns := workflowStringSliceValue(table["columns"])
	if len(columns) == 0 {
		columns = workflowStringSliceValue(payload["reportColumns"])
	}
	if len(columns) == 0 && len(rows) > 0 {
		first := workflowMapValue(rows[0])
		for key := range first {
			columns = append(columns, key)
		}
		sort.Strings(columns)
	}
	return map[string]interface{}{
		"columns": columns,
		"rows":    rows,
	}
}

func (a *app) executeWorkflowLLMChartDesignNode(ctx context.Context, execCtx *workflowExecutionContext, node workflowNodeDefinition) (*workflowNodeExecutionResult, error) {
	// 从前序节点输出中提取报表数据
	prevOutput := workflowMapValue(execCtx.Values["lastOutput"])
	if len(prevOutput) == 0 {
		return nil, fmt.Errorf("no previous node output available for chart design")
	}

	reportTable := workflowMapValue(prevOutput["reportTable"])
	reportRows := workflowSliceValue(reportTable["rows"])
	if len(reportRows) == 0 {
		reportRows = workflowSliceValue(prevOutput["reportRows"])
	}
	reportColumns := workflowStringSliceValue(reportTable["columns"])
	if len(reportColumns) == 0 {
		reportColumns = workflowStringSliceValue(prevOutput["reportColumns"])
	}
	if len(reportRows) == 0 {
		return nil, fmt.Errorf("no report rows available for chart design")
	}

	// 从行数据中推断字段列表
	if len(reportColumns) == 0 {
		firstRow := workflowMapValue(reportRows[0])
		for key := range firstRow {
			reportColumns = append(reportColumns, key)
		}
	}

	// 构建 AI 消息并调用大模型
	payload := aiExecuteInput{
		RequestID:      fmt.Sprintf("wfchart_%s_%s", execCtx.RunID, node.Code),
		ClientType:     "workflow",
		ShopID:         execCtx.Request.ShopID,
		BizModule:      fallbackText(execCtx.Request.BizModule, "workflow"),
		BizID:          execCtx.Request.BizID,
		WorkflowID:     execCtx.WorkflowID,
		WorkflowRunID:  execCtx.RunID,
		NodeID:         node.Code,
		ModelPreset:    workflowNodeModelPreset(node, "report_standard"),
		Prompt:         execCtx.Request.Prompt,
		Messages:       buildWorkflowLLMChartDesignMessages(execCtx, node, reportColumns, reportRows),
		Stream:         false,
		ResponseFormat: "json_object",
	}
	if err := normalizeAIExecutePayload(&payload); err != nil {
		return nil, err
	}
	if boundID := resolveWorkflowBoundAPIKeyID(a.db, execCtx.WorkflowID); boundID != "" {
		payload.ForceAPIKeyID = boundID
	}
	outcome, err := a.executeMerchantAIPreset(ctx, execCtx.MerchantUser, payload)
	if err != nil {
		return nil, err
	}

	rawText := strings.TrimSpace(toStringLoose(outcome.OutputPayload["text"]))
	if rawText == "" {
		rawText = strings.TrimSpace(toStringLoose(outcome.OutputPayload["reasoningText"]))
	}

	// 解析 AI 返回的图表设计方案与数据分析
	dataAnalysis, chartDesigns := parseWorkflowLLMChartDesignPayload(rawText)

	// 限制图表数量
	maxCharts := 3
	if value, ok := workflowNumber(node.Config["maxCharts"]); ok && value > 0 {
		maxCharts = int(value)
		if maxCharts > 6 {
			maxCharts = 6
		}
	}
	if len(chartDesigns) > maxCharts {
		chartDesigns = chartDesigns[:maxCharts]
	}

	// 根据 AI 方案从实际数据构建 ECharts option
	chartPayloads := make([]interface{}, 0, len(chartDesigns))
	for i, design := range chartDesigns {
		option := buildChartOptionFromDesign(design, reportRows)
		if option == nil {
			continue
		}
		chartType := strings.ToLower(strings.TrimSpace(toStringLoose(design["type"])))
		if chartType == "" {
			chartType = "bar"
		}
		rationale := strings.TrimSpace(toStringLoose(design["rationale"]))
		chartPayloads = append(chartPayloads, map[string]interface{}{
			"key":         fmt.Sprintf("ai_chart_%d", i+1),
			"title":       fallbackText(toStringLoose(design["title"]), fmt.Sprintf("AI 图表 %d", i+1)),
			"description": toStringLoose(design["description"]),
			"type":        chartType,
			"option":      option,
			"span":        12,
			"rationale":   rationale,
		})
	}

	chartSummary := fmt.Sprintf("AI 已根据数据分析设计 %d 个可视化图表。", len(chartPayloads))
	if len(chartPayloads) == 0 {
		chartSummary = "AI 未生成有效图表方案，将使用前端默认图表。"
	} else if chars := strings.TrimSpace(toStringLoose(dataAnalysis["characteristics"])); chars != "" {
		chartSummary = fmt.Sprintf("AI 分析数据特征：%s。已设计 %d 个适配图表。", chars, len(chartPayloads))
	}

	// 输出：保留前序节点的业务数据 + 新增 chartPayloads + dataAnalysis
	output := map[string]interface{}{
		"text":             chartSummary,
		"chartPayloads":    chartPayloads,
		"chartDesignCount": len(chartPayloads),
		"dataAnalysis":     dataAnalysis,
		"modelPreset":      outcome.ModelPreset,
		"requestId":        outcome.RequestID,
		"modelName":        outcome.Result.ModelName,
		"latencyMs":        outcome.LatencyMS,
	}
	// 保留前序业务数据，确保前端表格和统计仍可用
	for _, key := range []string{"reportTable", "reportRows", "reportColumns", "persistedFacts", "persistedFactCount", "metadataOnlyData", "analysisSummary", "ingestionJobId", "warnings"} {
		if val, exists := prevOutput[key]; exists {
			output[key] = val
		}
	}

	return &workflowNodeExecutionResult{
		Status: "succeeded",
		Output: output,
		TokenUsage: map[string]interface{}{
			"promptTokens":     outcome.Result.Usage.PromptTokens,
			"completionTokens": outcome.Result.Usage.CompletionTokens,
			"totalTokens":      outcome.Result.Usage.TotalTokens,
			"estimatedCost":    formatFloatPrice(outcome.Result.Usage.EstimatedCost),
		},
		CostAmount: formatFloatPrice(outcome.Result.Usage.EstimatedCost),
	}, nil
}

// workflowChartSystemPrompt 图表设计节点默认系统提示词（ai_prompts 表 workflow.chart-system 存储）。
const workflowChartSystemPrompt = "You are the DataNexus workflow chart design expert for JD ecommerce shop operations.\n" +
	"\n" +
	"## Process\n" +
	"Step 1: ANALYZE data scale and pattern (rowCount, columnCount, timeSpan, valueRange, patterns, characteristics).\n" +
	"Step 2: SELECT the most appropriate visualization type for each chart based on the analysis.\n" +
	"Step 3: DESIGN the chart (axes, series, labels, rationale).\n" +
	"Step 4: Return JSON only.\n" +
	"\n" +
	"## Data Analysis Requirements\n" +
	"Before designing charts, analyze and report:\n" +
	"- rowCount: number of data rows\n" +
	"- columnCount: number of columns\n" +
	"- timeSpan: detected time range if applicable (Chinese format)\n" +
	"- valueRange: {min, max} of numeric values\n" +
	"- patterns: array of detected patterns (time-series, categorical, proportion, distribution, correlation, trend, monotonic, cyclic)\n" +
	"- characteristics: brief Chinese description of the data\n" +
	"\n" +
	"## Visualization Type Selection Guide\n" +
	"Match chart type to data characteristics:\n" +
	"- 'bar' (vertical): categorical comparison, 5-20 categories, short labels\n" +
	"- 'horizontal-bar': categorical comparison with >10 categories or long labels\n" +
	"- 'line': time-series, trends, ordered progression\n" +
	"- 'area': time-series with cumulative emphasis\n" +
	"- 'stacked-bar': categorical comparison with sub-category breakdown\n" +
	"- 'grouped-bar': multiple metrics comparison across categories\n" +
	"- 'pie': proportion analysis, ONLY when total categories <= 7\n" +
	"- 'ring': proportion analysis with center label, ONLY when categories <= 7\n" +
	"- 'radar': multi-dimensional evaluation (3-8 dimensions)\n" +
	"- 'scatter': correlation analysis between two numeric metrics\n" +
	"\n" +
	"## Best Practices\n" +
	"- Auto-enable dataZoom when category count > 12\n" +
	"- Auto-convert pie/ring to horizontal-bar when category count > 7\n" +
	"- Use time-aware x-axis labels for date/time fields\n" +
	"- Assign independent Y-axes when metrics have very different scales\n" +
	"- Always include 'rationale' field explaining WHY this chart type fits the data"

// workflowChartInstruction 图表设计节点默认指令（ai_prompts 表 workflow.chart-instruction 存储）。
const workflowChartInstruction = "请先分析数据的规模与样式特征，再根据数据特点设计 1 至 3 个最合理的可视化图表。\n" +
	"每个图表必须包含 title（中文）、description（中文）、type（图表类型）、xAxisField（必须来自 columns）、series（数组）。\n" +
	"可选字段：xAxisLabel、yAxisLabel、rationale（图表选型理由，必须说明为何选择该类型）、config（{smooth, showDataZoom}）。\n" +
	"xAxisField 与 series 中的 field 必须来自提供的 columns，禁止虚构字段名。\n" +
	"饼图 / 环形图的 series 必须只有一个元素，xAxisField 表示分类字段。"

// workflowChartSchema 图表设计节点输出 JSON schema（ai_prompts 表 workflow.chart-schema 存储）。
const workflowChartSchema = "JSON output constraints:\n" +
	"- Return one single valid JSON object only.\n" +
	"- Do not output markdown fences, comments, or explanatory prose.\n" +
	"\n" +
	"Required JSON schema:\n" +
	"{\n" +
	`  "dataAnalysis": {` +
	`    "rowCount": <number>,` +
	`    "columnCount": <number>,` +
	`    "timeSpan": "<string or empty>",` +
	`    "valueRange": { "min": <number>, "max": <number> },` +
	`    "patterns": ["<pattern1>", "<pattern2>"],` +
	`    "characteristics": "<Chinese description>"` +
	`  },` +
	`  "chartDesigns": [` +
	`    {` +
	`      "title": "图表标题(中文)",` +
	`      "description": "图表说明(中文)",` +
	`      "type": "bar|horizontal-bar|line|area|stacked-bar|grouped-bar|pie|ring|radar|scatter",` +
	`      "xAxisField": "X轴字段名(必须来自columns)",` +
	`      "xAxisLabel": "X轴标签(可选)",` +
	`      "yAxisLabel": "Y轴标签(可选)",` +
	`      "series": [` +
	`        { "field": "数值字段名(必须来自columns)", "name": "系列名称(中文)" }` +
	`      ],` +
	`      "rationale": "图表选型理由(中文，简要说明为何该类型最适合当前数据)",` +
	`      "config": { "smooth": <bool>, "showDataZoom": <bool> }` +
	`    }` +
	`  ]` +
	"}"

func buildWorkflowLLMChartDesignMessages(execCtx *workflowExecutionContext, node workflowNodeDefinition, columns []string, rows []interface{}) []aiMessage {
	systemPrompt := strings.TrimSpace(toStringLoose(node.Config["systemPrompt"]))
	if systemPrompt == "" {
		systemPrompt = getPrompt("workflow.chart-system")
		if strings.TrimSpace(systemPrompt) == "" {
			systemPrompt = workflowChartSystemPrompt
		}
	}

	instruction := strings.TrimSpace(toStringLoose(node.Config["instruction"]))
	if instruction == "" {
		instruction = getPrompt("workflow.chart-instruction")
		if strings.TrimSpace(instruction) == "" {
			instruction = workflowChartInstruction
		}
	}

	// 构建样本数据（最多 10 行）
	sampleLimit := 10
	if len(rows) < sampleLimit {
		sampleLimit = len(rows)
	}
	sampleRows := make([]map[string]interface{}, 0, sampleLimit)
	for i := 0; i < sampleLimit; i++ {
		sampleRows = append(sampleRows, workflowMapValue(rows[i]))
	}
	sampleJSON, _ := json.MarshalIndent(sampleRows, "", "  ")

	columnsJSON, _ := json.Marshal(columns)

	schema := getPrompt("workflow.chart-schema")
	if strings.TrimSpace(schema) == "" {
		schema = workflowChartSchema
	}

	return []aiMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: strings.Join([]string{
			"Workflow context:",
			fmt.Sprintf("workflowId=%s workflowRunId=%s nodeCode=%s bizModule=%s shopId=%s", execCtx.WorkflowID, execCtx.RunID, node.Code, execCtx.Request.BizModule, execCtx.Request.ShopID),
			"",
			instruction,
			"",
			schema,
			"",
			fmt.Sprintf("Report columns: %s", string(columnsJSON)),
			"",
			"Sample rows (up to 10):",
			string(sampleJSON),
		}, "\n")},
	}
}

var workflowLLMChartDesignSupportedTypes = map[string]bool{
	"bar":           true,
	"horizontal-bar": true,
	"line":          true,
	"area":          true,
	"stacked-bar":   true,
	"grouped-bar":   true,
	"pie":           true,
	"ring":          true,
	"radar":         true,
	"scatter":       true,
}

func parseWorkflowLLMChartDesignPayload(text string) (map[string]interface{}, []map[string]interface{}) {
	candidates := extractWorkflowJSONCandidates(text)
	for _, jsonText := range candidates {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(jsonText), &payload); err != nil {
			// AI 输出容错重试（裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
			if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(jsonText)), &payload); err2 != nil {
				continue
			}
		}
		designs := workflowSliceValue(payload["chartDesigns"])
		if len(designs) == 0 {
			continue
		}
		result := make([]map[string]interface{}, 0, len(designs))
		for _, item := range designs {
			design := workflowMapValue(item)
			if len(design) == 0 {
				continue
			}
			title := strings.TrimSpace(toStringLoose(design["title"]))
			chartType := strings.ToLower(strings.TrimSpace(toStringLoose(design["type"])))
			xAxisField := strings.TrimSpace(toStringLoose(design["xAxisField"]))
			series := workflowSliceValue(design["series"])
			if title == "" || xAxisField == "" || len(series) == 0 {
				continue
			}
			if chartType == "" {
				chartType = "bar"
			}
			if !workflowLLMChartDesignSupportedTypes[chartType] {
				continue
			}
			result = append(result, design)
		}
		if len(result) > 0 {
			return workflowMapValue(payload["dataAnalysis"]), result
		}
	}
	return nil, nil
}

func buildChartOptionFromDesign(design map[string]interface{}, rows []interface{}) map[string]interface{} {
	chartType := strings.ToLower(strings.TrimSpace(toStringLoose(design["type"])))
	xAxisField := strings.TrimSpace(toStringLoose(design["xAxisField"]))
	seriesDesign := workflowSliceValue(design["series"])
	if xAxisField == "" || len(seriesDesign) == 0 {
		return nil
	}
	if chartType == "" {
		chartType = "bar"
	}

	// 提取配置（平滑、强制 dataZoom 等）
	config := workflowMapValue(design["config"])
	smooth := false
	if v, ok := config["smooth"].(bool); ok {
		smooth = v
	}
	explicitDataZoom := false
	if v, ok := config["showDataZoom"].(bool); ok {
		explicitDataZoom = v
	}

	// 提取 X 轴 categories
	categories := make([]string, 0, len(rows))
	for i, row := range rows {
		rowMap := workflowMapValue(row)
		value := strings.TrimSpace(toStringLoose(rowMap[xAxisField]))
		if value == "" {
			value = fmt.Sprintf("row-%d", i+1)
		}
		categories = append(categories, value)
	}

	// 雷达图：使用 series 中的多个字段作为维度
	if chartType == "radar" {
		return buildWorkflowChartRadarOption(design, categories, seriesDesign, rows)
	}

	// 散点图：两个数值字段之间的关系
	if chartType == "scatter" {
		return buildWorkflowChartScatterOption(design, seriesDesign, rows)
	}

	// 饼图 / 环形图：分类过多时自动转为横向柱状图
	if chartType == "pie" || chartType == "ring" {
		if len(categories) > 7 {
			chartType = "horizontal-bar"
		} else {
			return buildWorkflowChartPieOption(categories, seriesDesign, rows, chartType == "ring")
		}
	}

	// 折线 / 面积 / 柱状 / 横向柱状 / 堆叠柱状 / 分组柱状：标准直角坐标系
	// 构建系列数据
	seriesList := make([]map[string]interface{}, 0, len(seriesDesign))
	for _, item := range seriesDesign {
		sDesign := workflowMapValue(item)
		field := strings.TrimSpace(toStringLoose(sDesign["field"]))
		name := fallbackText(strings.TrimSpace(toStringLoose(sDesign["name"])), field)
		if field == "" {
			continue
		}
		data := make([]interface{}, 0, len(rows))
		for _, row := range rows {
			rowMap := workflowMapValue(row)
			rawValue := rowMap[field]
			if num, ok := workflowNumber(rawValue); ok {
				data = append(data, num)
			} else {
				data = append(data, 0)
			}
		}
		// 映射到 ECharts 系列类型
		seriesType := chartType
		switch chartType {
		case "horizontal-bar", "stacked-bar", "grouped-bar":
			seriesType = "bar"
		case "area":
			seriesType = "line"
		}
		ser := map[string]interface{}{
			"name": name,
			"data": data,
			"type": seriesType,
		}
		if chartType == "stacked-bar" {
			ser["stack"] = "total"
		}
		if chartType == "grouped-bar" && len(seriesDesign) > 0 {
			// 分组柱状图多系列场景下默认不堆叠
			ser["stack"] = ""
		}
		if chartType == "area" {
			ser["areaStyle"] = map[string]interface{}{"opacity": 0.45}
		}
		seriesList = append(seriesList, ser)
	}
	if len(seriesList) == 0 {
		return nil
	}

	// 横向柱状图
	if chartType == "horizontal-bar" {
		option := map[string]interface{}{
			"tooltip":     map[string]interface{}{"trigger": "axis", "axisPointer": map[string]interface{}{"type": "shadow"}},
			"legend":      map[string]interface{}{"top": 0, "type": "scroll"},
			"grid":        map[string]interface{}{"left": 110, "right": 18, "top": 42, "bottom": 32, "containLabel": true},
			"xAxis":       map[string]interface{}{"type": "value"},
			"yAxis":       map[string]interface{}{"type": "category", "data": categories, "axisLabel": map[string]interface{}{"interval": 0}},
			"series":      seriesList,
		}
		for i := range seriesList {
			seriesList[i]["barMaxWidth"] = 22
		}
		if len(categories) > 12 || explicitDataZoom {
			option["dataZoom"] = []map[string]interface{}{
				{"type": "inside", "yAxisIndex": 0},
				{"type": "slider", "height": 18, "bottom": 8, "yAxisIndex": 0},
			}
		}
		return option
	}

	// 普通柱状图 / 折线图 / 面积图 / 堆叠柱状图 / 分组柱状图
	option := map[string]interface{}{
		"tooltip": map[string]interface{}{"trigger": "axis"},
		"legend":  map[string]interface{}{"top": 0, "type": "scroll"},
		"grid":    map[string]interface{}{"left": 36, "right": 18, "top": 42, "bottom": 42, "containLabel": true},
		"xAxis": map[string]interface{}{
			"type":      "category",
			"data":      categories,
			"axisLabel": map[string]interface{}{"interval": 0, "rotate": func() int { if len(categories) > 6 { return 35 }; return 0 }()},
		},
		"yAxis": map[string]interface{}{"type": "value"},
		"series": seriesList,
	}
	if chartType == "line" || chartType == "area" {
		for i := range seriesList {
			seriesList[i]["smooth"] = smooth
			seriesList[i]["symbol"] = "circle"
			seriesList[i]["symbolSize"] = 6
		}
	}
	if chartType == "bar" || chartType == "stacked-bar" || chartType == "grouped-bar" {
		for i := range seriesList {
			seriesList[i]["barMaxWidth"] = 36
		}
	}
	if len(categories) > 12 || explicitDataZoom {
		option["dataZoom"] = []map[string]interface{}{
			{"type": "inside"},
			{"type": "slider", "height": 18, "bottom": 8},
		}
	}
	return option
}

// buildWorkflowChartPieOption 饼图 / 环形图 option
func buildWorkflowChartPieOption(categories []string, seriesDesign []interface{}, rows []interface{}, isRing bool) map[string]interface{} {
	pieData := make([]map[string]interface{}, 0, len(categories))
	if len(seriesDesign) == 0 {
		return nil
	}
	firstSeries := workflowMapValue(seriesDesign[0])
	field := strings.TrimSpace(toStringLoose(firstSeries["field"]))
	if field == "" {
		return nil
	}
	for i, cat := range categories {
		var value float64
		if i < len(rows) {
			rowMap := workflowMapValue(rows[i])
			if num, ok := workflowNumber(rowMap[field]); ok {
				value = num
			}
		}
		if value > 0 {
			pieData = append(pieData, map[string]interface{}{
				"name":  cat,
				"value": value,
			})
		}
	}
	pieRadius := []string{"42%", "68%"}
	if isRing {
		pieRadius = []string{"38%", "62%"}
	}
	return map[string]interface{}{
		"tooltip": map[string]interface{}{"trigger": "item"},
		"legend":  map[string]interface{}{"orient": "vertical", "right": 0, "top": 20, "bottom": 20, "type": "scroll"},
		"series": []map[string]interface{}{
			{
				"type":   "pie",
				"radius": pieRadius,
				"center": []string{"38%", "52%"},
				"label":  map[string]interface{}{"formatter": "{b}: {d}%"},
				"data":   pieData,
			},
		},
	}
}

// buildWorkflowChartRadarOption 雷达图 option
func buildWorkflowChartRadarOption(design map[string]interface{}, categories []string, seriesDesign []interface{}, rows []interface{}) map[string]interface{} {
	if len(seriesDesign) == 0 {
		return nil
	}
	// 雷达图使用 categories 作为维度名，series 中的字段名作为指标名
	indicator := make([]map[string]interface{}, 0, len(categories))
	for _, cat := range categories {
		indicator = append(indicator, map[string]interface{}{"name": cat})
	}
	seriesList := make([]map[string]interface{}, 0, len(seriesDesign))
	for _, item := range seriesDesign {
		sDesign := workflowMapValue(item)
		field := strings.TrimSpace(toStringLoose(sDesign["field"]))
		name := fallbackText(strings.TrimSpace(toStringLoose(sDesign["name"])), field)
		if field == "" {
			continue
		}
		data := make([]interface{}, 0, len(rows))
		for _, row := range rows {
			rowMap := workflowMapValue(row)
			if num, ok := workflowNumber(rowMap[field]); ok {
				data = append(data, num)
			} else {
				data = append(data, 0)
			}
		}
		seriesList = append(seriesList, map[string]interface{}{
			"name":   name,
			"value":  data,
			"type":   "radar",
		})
	}
	if len(seriesList) == 0 {
		return nil
	}
	return map[string]interface{}{
		"tooltip":  map[string]interface{}{"trigger": "item"},
		"legend":   map[string]interface{}{"top": 0, "type": "scroll"},
		"radar":    map[string]interface{}{"indicator": indicator, "radius": "65%"},
		"series": []map[string]interface{}{
			{"type": "radar", "data": seriesList, "areaStyle": map[string]interface{}{"opacity": 0.25}},
		},
	}
}

// buildWorkflowChartScatterOption 散点图 option
func buildWorkflowChartScatterOption(design map[string]interface{}, seriesDesign []interface{}, rows []interface{}) map[string]interface{} {
	if len(seriesDesign) == 0 {
		return nil
	}
	seriesList := make([]map[string]interface{}, 0, len(seriesDesign))
	for _, item := range seriesDesign {
		sDesign := workflowMapValue(item)
		field := strings.TrimSpace(toStringLoose(sDesign["field"]))
		name := fallbackText(strings.TrimSpace(toStringLoose(sDesign["name"])), field)
		if field == "" {
			continue
		}
		data := make([]interface{}, 0, len(rows))
		for _, row := range rows {
			rowMap := workflowMapValue(row)
			if num, ok := workflowNumber(rowMap[field]); ok {
				data = append(data, num)
			} else {
				data = append(data, 0)
			}
		}
		seriesList = append(seriesList, map[string]interface{}{
			"name":     name,
			"data":     data,
			"type":     "scatter",
			"symbolSize": 10,
		})
	}
	if len(seriesList) == 0 {
		return nil
	}
	return map[string]interface{}{
		"tooltip": map[string]interface{}{"trigger": "item", "formatter": func() interface{} { return nil }()},
		"legend":  map[string]interface{}{"top": 0, "type": "scroll"},
		"grid":    map[string]interface{}{"left": 36, "right": 18, "top": 42, "bottom": 42, "containLabel": true},
		"xAxis":   map[string]interface{}{"type": "value", "name": ""},
		"yAxis":   map[string]interface{}{"type": "value", "name": ""},
		"series":  seriesList,
	}
}

func findWorkflowStartNode(def *workflowDefinition) string {
	for _, node := range def.Nodes {
		if node.Type == "start" {
			return node.Code
		}
	}
	if len(def.Nodes) == 0 {
		return ""
	}
	return def.Nodes[0].Code
}

func buildWorkflowNodeMap(def *workflowDefinition) map[string]workflowNodeDefinition {
	items := make(map[string]workflowNodeDefinition, len(def.Nodes))
	for _, node := range def.Nodes {
		items[node.Code] = node
	}
	return items
}

func buildWorkflowEdgeMap(def *workflowDefinition) map[string][]workflowEdgeDefinition {
	items := make(map[string][]workflowEdgeDefinition)
	for _, edge := range def.Edges {
		items[edge.FromNodeCode] = append(items[edge.FromNodeCode], edge)
	}
	return items
}

func resolveWorkflowValue(root interface{}, path string) (interface{}, bool) {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "$.")
	path = strings.TrimPrefix(path, "$")
	if path == "" {
		return root, true
	}
	current := root
	for _, part := range strings.Split(path, ".") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch typed := current.(type) {
		case map[string]interface{}:
			value, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = value
		case []interface{}:
			if part == "length" || part == "count" {
				current = float64(len(typed))
				continue
			}
			return nil, false
		case string:
			if part == "length" || part == "count" {
				current = float64(len([]rune(typed)))
				continue
			}
			return nil, false
		default:
			return nil, false
		}
	}
	return current, true
}

func parseWorkflowLiteral(raw string, root map[string]interface{}) interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if (strings.HasPrefix(raw, "'") && strings.HasSuffix(raw, "'")) || (strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"")) {
		return raw[1 : len(raw)-1]
	}
	switch strings.ToLower(raw) {
	case "true":
		return true
	case "false":
		return false
	case "null", "nil":
		return nil
	}
	if number, err := strconv.ParseFloat(raw, 64); err == nil {
		return number
	}
	if value, ok := resolveWorkflowValue(root, raw); ok {
		return value
	}
	return raw
}

func workflowTruthy(value interface{}) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return strings.TrimSpace(typed) != ""
	case float64:
		return typed != 0
	case float32:
		return typed != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case int32:
		return typed != 0
	case []interface{}:
		return len(typed) > 0
	case map[string]interface{}:
		return len(typed) > 0
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		return text != "" && text != "0" && text != "<nil>"
	}
}

func workflowNumber(value interface{}) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case json.Number:
		number, err := typed.Float64()
		if err == nil {
			return number, true
		}
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil {
			return number, true
		}
	}
	return 0, false
}

func compareWorkflowValues(left interface{}, op string, right interface{}) bool {
	switch op {
	case "==":
		if leftNumber, ok := workflowNumber(left); ok {
			if rightNumber, ok := workflowNumber(right); ok {
				return leftNumber == rightNumber
			}
		}
		return fmt.Sprint(left) == fmt.Sprint(right)
	case "!=":
		return !compareWorkflowValues(left, "==", right)
	case ">", ">=", "<", "<=":
		leftNumber, leftOK := workflowNumber(left)
		rightNumber, rightOK := workflowNumber(right)
		if !leftOK || !rightOK {
			leftText := fmt.Sprint(left)
			rightText := fmt.Sprint(right)
			switch op {
			case ">":
				return leftText > rightText
			case ">=":
				return leftText >= rightText
			case "<":
				return leftText < rightText
			case "<=":
				return leftText <= rightText
			}
		}
		switch op {
		case ">":
			return leftNumber > rightNumber
		case ">=":
			return leftNumber >= rightNumber
		case "<":
			return leftNumber < rightNumber
		case "<=":
			return leftNumber <= rightNumber
		}
	}
	return false
}

func evaluateWorkflowCondition(root map[string]interface{}, expr string) (bool, error) {
	expr = strings.TrimSpace(expr)
	switch strings.ToLower(expr) {
	case "", "default", "else", "otherwise":
		return false, nil
	case "true", "always":
		return true, nil
	case "false", "never":
		return false, nil
	}
	for _, op := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if index := strings.Index(expr, op); index >= 0 {
			leftPath := strings.TrimSpace(expr[:index])
			rightRaw := strings.TrimSpace(expr[index+len(op):])
			if leftPath == "" || rightRaw == "" {
				return false, fmt.Errorf("invalid condition expression: %s", expr)
			}
			leftValue, ok := resolveWorkflowValue(root, leftPath)
			if !ok {
				return false, nil
			}
			rightValue := parseWorkflowLiteral(rightRaw, root)
			return compareWorkflowValues(leftValue, op, rightValue), nil
		}
	}
	value, ok := resolveWorkflowValue(root, expr)
	if !ok {
		return false, nil
	}
	return workflowTruthy(value), nil
}

func selectNextWorkflowNode(node workflowNodeDefinition, outgoing []workflowEdgeDefinition, values map[string]interface{}) (string, string, error) {
	if len(outgoing) == 0 {
		return "", "", nil
	}
	if node.Type != "condition" {
		return outgoing[0].ToNodeCode, outgoing[0].ConditionExpr, nil
	}
	fallback := ""
	for _, edge := range outgoing {
		switch strings.ToLower(strings.TrimSpace(edge.ConditionExpr)) {
		case "", "default", "else", "otherwise":
			if fallback == "" {
				fallback = edge.ToNodeCode
			}
			continue
		}
		matched, err := evaluateWorkflowCondition(values, edge.ConditionExpr)
		if err != nil {
			return "", "", err
		}
		if matched {
			return edge.ToNodeCode, edge.ConditionExpr, nil
		}
	}
	if fallback != "" {
		return fallback, "default", nil
	}
	return "", "", nil
}

func (a *app) executeWorkflowNode(ctx context.Context, execCtx *workflowExecutionContext, node workflowNodeDefinition) (*workflowNodeExecutionResult, error) {
	_ = ctx
	result := &workflowNodeExecutionResult{
		Status:     "succeeded",
		Output:     map[string]interface{}{},
		TokenUsage: map[string]interface{}{},
		CostAmount: "0",
	}

	switch node.Type {
	case "start":
		result.Output = map[string]interface{}{
			"message": "workflow started",
			"title":   execCtx.Request.Title,
		}
	case "end":
		result.Output = map[string]interface{}{
			"message":     "workflow finished",
			"finalOutput": workflowResolvedFinalOutput(execCtx),
			"text":        toStringLoose(execCtx.Values["lastText"]),
		}
	case "load_context":
		result.Output = map[string]interface{}{
			"request": buildWorkflowInitialInput(execCtx.Request, execCtx.MerchantUser, execCtx.Files),
			"summary": summarizeText(execCtx.Request.Prompt+"\n"+flattenTextBlocks(execCtx.Request.ContentBlocks), 600),
		}
	case "load_shop_data":
		returnResult, err := a.loadWorkflowShopData(execCtx)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "load_ticket_context":
		returnResult, err := a.loadWorkflowTicketContext(execCtx.Request.BizID, execCtx.MerchantUser)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "load_report_history":
		returnResult, err := a.loadWorkflowReportHistory(execCtx)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "parse_document":
		result.Output = map[string]interface{}{
			"files":             snapshotToMaps(execCtx.Files),
			"documentText":      summarizeText(buildAIProcessSourceText(aiProcessRequest{Prompt: execCtx.Request.Prompt, ContentBlocks: execCtx.Request.ContentBlocks}, execCtx.Files), 12000),
			"parsedFileCount":   len(execCtx.Files),
			"contentBlockCount": len(execCtx.Request.ContentBlocks),
		}
	case "generate_chart_payload":
		result.Output = map[string]interface{}{
			"chartPayload": map[string]interface{}{
				"type":  "bar",
				"title": fallbackText(execCtx.Request.Title, "工作流图表输出"),
				"series": []map[string]interface{}{
					{"name": "文件数", "value": len(execCtx.Files)},
					{"name": "文本块数", "value": len(execCtx.Request.ContentBlocks)},
					{"name": "附加输入项", "value": len(execCtx.Request.Input)},
				},
			},
			"text": "已基于当前请求生成平台内置图表载荷。",
		}
	case "llm_chart_design":
		return a.executeWorkflowLLMChartDesignNode(ctx, execCtx, node)
	case "format_markdown":
		source := fallbackText(toStringLoose(execCtx.Values["lastText"]), execCtx.Request.Prompt)
		if source == "" {
			source = flattenTextBlocks(execCtx.Request.ContentBlocks)
		}
		result.Output = map[string]interface{}{
			"text": fmt.Sprintf("## %s\n\n%s", fallbackText(execCtx.Request.Title, "工作流输出"), fallbackText(source, "暂无内容")),
		}
	case "validate_output":
		text := toStringLoose(execCtx.Values["lastText"])
		valid := strings.TrimSpace(text) != ""
		result.Output = map[string]interface{}{
			"valid":   valid,
			"message": map[bool]string{true: "输出校验通过", false: "当前尚无可校验文本，已保留占位结果"}[valid],
		}
	case "condition":
		result.Output = map[string]interface{}{
			"note": "条件节点已进入表达式选路模式。",
		}
	case "merge":
		result.Output = map[string]interface{}{
			"merged":      true,
			"finalOutput": execCtx.Values["lastOutput"],
		}
	case "delay":
		delayMS := int64(0)
		if value, ok := workflowNumber(node.Config["delayMs"]); ok {
			delayMS = int64(value)
		} else if value, ok := workflowNumber(node.Config["seconds"]); ok {
			delayMS = int64(value * 1000)
		}
		if delayMS > 0 {
			if delayMS > 2000 {
				delayMS = 2000
			}
			time.Sleep(time.Duration(delayMS) * time.Millisecond)
		}
		result.Output = map[string]interface{}{
			"delayMs": delayMS,
			"message": "延迟节点执行完成。",
		}
	case "load_shop_operation_data":
		returnResult, err := a.loadWorkflowShopOperationData(execCtx)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "validate_input":
		returnResult, err := a.validateMonthlyWorkflowInput(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_data_curator":
		returnResult, err := a.executeMonthlyDataCurator(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_trend_scorer":
		returnResult, err := a.executeMonthlyTrendScorer(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_calendar_reasoner":
		returnResult, err := a.executeMonthlyCalendarReasoner(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_ad_planner":
		returnResult, err := a.executeMonthlyAdPlanner(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_goods_optimizer":
		returnResult, err := a.executeMonthlyGoodsOptimizer(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_visualization_planner":
		returnResult, err := a.executeMonthlyVisualizationPlanner(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_monthly_plan_synthesizer":
		returnResult, err := a.executeMonthlyPlanSynthesizer(execCtx, node)
		if err != nil {
			return nil, err
		}
		result.Output = returnResult
	case "skill_ai_report_writer":
		return a.executeAIReportWriter(ctx, execCtx, node)
	case "plan_exec_generate":
		// 执行方案生成节点（四周期 JSON + 版本链落库），实现见 operation_plan_execution.go
		return a.executePlanExecutionGenerateNode(execCtx, node)
	case "calculate_metrics":
		result.Output = map[string]interface{}{
			"metrics": map[string]interface{}{
				"fileCount":         len(execCtx.Request.FileIDs),
				"contentBlockCount": len(execCtx.Request.ContentBlocks),
				"inputFieldCount":   len(execCtx.Request.Input),
			},
			"text": "已计算当前请求的基础统计指标。",
		}
	case "llm_generate", "llm_summary", "llm_extract", "llm_classify", "llm_reasoning", "industry_custom":
		return a.executeWorkflowLLMNode(ctx, execCtx, node)
	default:
		return nil, fmt.Errorf("unsupported node type: %s", node.Type)
	}
	return result, nil
}

func toStringLoose(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return typed
	case fmt.Stringer:
		return typed.String()
	default:
		if value == nil {
			return ""
		}
		bytes, err := json.Marshal(value)
		if err != nil {
			return fmt.Sprint(value)
		}
		return string(bytes)
	}
}

func mergeWorkflowNodeOutput(execCtx *workflowExecutionContext, node workflowNodeDefinition, output map[string]interface{}) {
	if output == nil {
		output = map[string]interface{}{}
	}
	execCtx.Values[node.Code] = output
	execCtx.Values["lastNodeCode"] = node.Code
	execCtx.Values["lastNodeType"] = node.Type
	execCtx.Values["lastOutput"] = output
	if workflowOutputIsBusinessResult(output) {
		if nested, ok := output["finalOutput"].(map[string]interface{}); ok && workflowOutputIsBusinessResult(nested) {
			execCtx.Values["lastBusinessOutput"] = nested
		} else {
			execCtx.Values["lastBusinessOutput"] = output
		}
	}
	if text := strings.TrimSpace(toStringLoose(output["summary"])); text != "" {
		execCtx.Values["lastText"] = text
	}
	if text := strings.TrimSpace(toStringLoose(output["text"])); text != "" {
		execCtx.Values["lastText"] = text
	}
	if finalText, ok := output["finalOutput"].(string); ok {
		if text := strings.TrimSpace(finalText); text != "" {
			execCtx.Values["lastText"] = text
		}
	}
}

func insertWorkflowRun(tx *sql.Tx, detail workflowRunDetail) error {
	_, err := tx.Exec(`INSERT INTO workflow_runs (id, request_id, business_entry_id, business_entry_code, workflow_id, workflow_version_id, biz_module, biz_id, merchant_id, shop_id, trigger_user_id,
		status, input_json, output_json, started_at, finished_at, error_message, total_tokens, total_cost, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, '', ?, ?, ?)`,
		detail.ID, detail.RequestID, detail.BusinessEntryID, detail.BusinessEntryCode, detail.WorkflowID, detail.WorkflowVersionID, detail.BizModule, detail.BizID, detail.MerchantID, detail.ShopID,
		detail.InputJSON["userId"], detail.Status, mustJSONText(detail.InputJSON), mustJSONText(map[string]interface{}{}), time.Now().UTC(), detail.TotalTokens, detail.TotalCost, time.Now().UTC())
	return err
}

func updateWorkflowRunFinish(tx *sql.Tx, runID, status string, output map[string]interface{}, errMsg string, totalTokens int, totalCost string) error {
	_, err := tx.Exec(`UPDATE workflow_runs SET status = ?, output_json = ?, finished_at = ?, error_message = ?, total_tokens = ?, total_cost = ? WHERE id = ?`,
		status, mustJSONText(output), time.Now().UTC(), errMsg, totalTokens, totalCost, runID)
	return err
}

func insertWorkflowNodeRun(tx *sql.Tx, runID string, item workflowNodeRunItem) error {
	_, err := tx.Exec(`INSERT INTO workflow_node_runs (id, workflow_run_id, step_no, node_code, node_type, status, input_json, output_json, started_at, finished_at,
		latency_ms, token_usage_json, cost_amount, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, runID, item.StepNo, item.NodeCode, item.NodeType, item.Status, mustJSONText(item.InputJSON), mustJSONText(item.OutputJSON),
		parseTimeLoose(item.StartedAt), parseTimeLoose(item.FinishedAt), item.LatencyMS, mustJSONText(item.TokenUsageJSON), item.CostAmount, item.ErrorMessage)
	return err
}

func parseTimeLoose(value string) time.Time {
	if value == "" {
		return time.Now().UTC()
	}
	if parsed, err := time.Parse("2006-01-02 15:04:05", value); err == nil {
		return parsed.UTC()
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

func (a *app) executeWorkflowRun(r *http.Request, user *merchantUser, payload workflowExecuteRequest) (*workflowRunDetail, error) {
	return a.executeWorkflowRunCtx(r.Context(), user, payload)
}

// executeWorkflowRunCtx 以指定上下文执行工作流。
// 2026-11-06 异步化改造：异步任务传入独立 context（不绑定 HTTP 请求），
// 避免长生成被 Cloudflare / nginx 上游读超时切断（499 / context canceled）。
func (a *app) executeWorkflowRunCtx(ctx context.Context, user *merchantUser, payload workflowExecuteRequest) (*workflowRunDetail, error) {
	if err := sanitizeWorkflowExecuteRequest(&payload); err != nil {
		return nil, err
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return nil, err
	}
	// 套餐有效期闭环（2026-09-16）：用户主动发起的 AI 生成必须持有生效套餐；
	// 后台编排/测试中心直调 executeWorkflowRunWithTarget，不经过此处，不受拦截。
	if planErr := a.ensureMerchantPlanActive(user); planErr != nil {
		return nil, planErr
	}
	target, err := a.resolveWorkflowRuntimeTarget(payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &aiExecutionError{Status: http.StatusNotFound, Code: 40404, Message: "workflow or published version not found"}
		}
		return nil, err
	}
	return a.executeWorkflowRunWithTarget(ctx, user, payload, target)
}

func (a *app) prepareWorkflowRun(ctx context.Context, user *merchantUser, payload workflowExecuteRequest, target *workflowVersionRuntimeTarget) (*preparedWorkflowRun, error) {
	definition, err := parseWorkflowDefinition(target.DefinitionJSON)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "invalid workflow definition"}
	}
	files, err := a.loadAIProcessFileSnapshots(user, payload.FileIDs)
	if err != nil {
		return nil, err
	}
	runToken, err := randomToken(10)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to create workflow run id"}
	}
	runID := "wfrun_" + runToken
	inputJSON := buildWorkflowInitialInput(payload, user, files)
	runDetail := &workflowRunDetail{
		ID:                runID,
		RequestID:         payload.RequestID,
		BusinessEntryID:   payload.BusinessEntryID,
		BusinessEntryCode: payload.BusinessEntryCode,
		WorkflowID:        target.WorkflowID,
		WorkflowName:      target.WorkflowName,
		WorkflowVersionID: target.VersionID,
		VersionNo:         target.VersionNo,
		BizModule:         payload.BizModule,
		BizID:             payload.BizID,
		MerchantID:        user.MerchantID,
		ShopID:            payload.ShopID,
		Status:            "running",
		InputJSON:         inputJSON,
		OutputJSON:        map[string]interface{}{},
		TotalCost:         "0",
		CreatedAt:         time.Now().UTC().Format("2006-01-02 15:04:05"),
		StartedAt:         time.Now().UTC().Format("2006-01-02 15:04:05"),
	}
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	if err := insertWorkflowRun(tx, *runDetail); err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	execCtx := &workflowExecutionContext{
		RunID:             runID,
		RequestID:         payload.RequestID,
		WorkflowID:        target.WorkflowID,
		WorkflowName:      target.WorkflowName,
		WorkflowVersionID: target.VersionID,
		VersionNo:         target.VersionNo,
		MerchantUser:      user,
		Request:           payload,
		Files:             files,
		Values:            cloneMap(inputJSON),
	}
	return &preparedWorkflowRun{
		RunDetail:       runDetail,
		ExecutionCtx:    execCtx,
		Target:          target,
		Definition:      definition,
		NodeMap:         buildWorkflowNodeMap(definition),
		EdgeMap:         buildWorkflowEdgeMap(definition),
		CurrentNodeCode: findWorkflowStartNode(definition),
		MaxSteps:        len(definition.Nodes)*4 + 10,
	}, nil
}

func (a *app) executePreparedWorkflowRun(ctx context.Context, prepared *preparedWorkflowRun) (*workflowRunDetail, error) {
	if prepared == nil || prepared.RunDetail == nil || prepared.ExecutionCtx == nil || prepared.Target == nil || prepared.Definition == nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "invalid prepared workflow run"}
	}
	runDetail := prepared.RunDetail
	execCtx := prepared.ExecutionCtx
	target := prepared.Target
	nodeRuns := make([]workflowNodeRunItem, 0, len(prepared.Definition.Nodes))
	currentNodeCode := prepared.CurrentNodeCode
	totalNodes := len(prepared.Definition.Nodes)

	for stepNo := 1; currentNodeCode != "" && stepNo <= prepared.MaxSteps; stepNo++ {
		node, exists := prepared.NodeMap[currentNodeCode]
		if !exists {
			return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "workflow references unknown node"}
		}
		startedAt := time.Now().UTC()

		// 推送节点开始事件
		if prepared.ProgressCh != nil {
			prepared.ProgressCh <- WorkflowProgressEvent{
				Type:       "node_start",
				StepNo:     stepNo,
				TotalSteps: totalNodes,
				NodeCode:   node.Code,
				NodeType:   node.Type,
				Status:     "running",
				Timestamp:  startedAt.Format(time.RFC3339),
			}
		}

		result, execErr := a.executeWorkflowNode(ctx, execCtx, node)
		finishedAt := time.Now().UTC()

		// 推送节点结束事件
		if prepared.ProgressCh != nil {
			ev := WorkflowProgressEvent{
				Type:       "node_finish",
				StepNo:     stepNo,
				TotalSteps: totalNodes,
				NodeCode:   node.Code,
				NodeType:   node.Type,
				Status:     "succeeded",
				LatencyMS:  finishedAt.Sub(startedAt).Milliseconds(),
				Timestamp:  finishedAt.Format(time.RFC3339),
			}
			if execErr != nil {
				ev.Status = "failed"
				ev.Error = execErr.Error()
			}
			prepared.ProgressCh <- ev
		}
		item := workflowNodeRunItem{
			ID:             fmt.Sprintf("%s_%s_%d", runDetail.ID, node.Code, stepNo),
			StepNo:         stepNo,
			NodeCode:       node.Code,
			NodeType:       node.Type,
			Status:         "succeeded",
			InputJSON:      cloneMap(execCtx.Values),
			OutputJSON:     map[string]interface{}{},
			StartedAt:      startedAt.Format("2006-01-02 15:04:05"),
			FinishedAt:     finishedAt.Format("2006-01-02 15:04:05"),
			LatencyMS:      finishedAt.Sub(startedAt).Milliseconds(),
			TokenUsageJSON: map[string]interface{}{},
			CostAmount:     "0",
		}
		if execErr != nil {
			item.Status = "failed"
			item.ErrorMessage = execErr.Error()
			item.OutputJSON = map[string]interface{}{"error": execErr.Error()}
		} else {
			item.Status = fallbackText(result.Status, "succeeded")
			nextNodeCode, matchedExpr, nextErr := selectNextWorkflowNode(node, prepared.EdgeMap[node.Code], execCtx.Values)
			if nextErr != nil {
				item.Status = "failed"
				item.ErrorMessage = nextErr.Error()
				item.OutputJSON = map[string]interface{}{"error": nextErr.Error()}
				execErr = nextErr
			} else {
				if result.Output == nil {
					result.Output = map[string]interface{}{}
				}
				if node.Type == "condition" {
					result.Output["selectedNextNode"] = nextNodeCode
					result.Output["matchedCondition"] = matchedExpr
				}
				item.OutputJSON = result.Output
				item.TokenUsageJSON = result.TokenUsage
				item.CostAmount = fallbackText(result.CostAmount, "0")
				mergeWorkflowNodeOutput(execCtx, node, result.Output)
				currentNodeCode = nextNodeCode
			}
		}

		tx, err := a.db.Begin()
		if err != nil {
			return nil, err
		}
		if err := insertWorkflowNodeRun(tx, runDetail.ID, item); err != nil {
			tx.Rollback()
			return nil, err
		}
		if execErr != nil {
			runDetail.Status = "failed"
			runDetail.ErrorMessage = execErr.Error()
			runDetail.FinishedAt = finishedAt.Format("2006-01-02 15:04:05")
			runDetail.OutputJSON = map[string]interface{}{
				"lastNodeCode": node.Code,
				"lastNodeType": node.Type,
				"error":        execErr.Error(),
			}
			if err := updateWorkflowRunFinish(tx, runDetail.ID, "failed", runDetail.OutputJSON, runDetail.ErrorMessage, 0, "0"); err != nil {
				tx.Rollback()
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			nodeRuns = append(nodeRuns, item)
			runDetail.Nodes = nodeRuns
			// 推送工作流错误事件
			if prepared.ProgressCh != nil {
				prepared.ProgressCh <- WorkflowProgressEvent{
					Type:      "workflow_error",
					Status:    "failed",
					Error:     execErr.Error(),
					Timestamp: time.Now().UTC().Format(time.RFC3339),
				}
			}
			return runDetail, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: execErr.Error()}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		nodeRuns = append(nodeRuns, item)
		if node.Type == "end" {
			currentNodeCode = ""
		}
	}
	if currentNodeCode != "" {
		tx, err := a.db.Begin()
		if err == nil {
			_ = updateWorkflowRunFinish(tx, runDetail.ID, "failed", map[string]interface{}{
				"error": "workflow exceeded max execution steps",
			}, "workflow exceeded max execution steps", 0, "0")
			_ = tx.Commit()
		}
		// 推送工作流错误事件
		if prepared.ProgressCh != nil {
			prepared.ProgressCh <- WorkflowProgressEvent{
				Type:      "workflow_error",
				Status:    "failed",
				Error:     "workflow exceeded max execution steps",
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			}
		}
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "workflow exceeded max execution steps"}
	}

	runDetail.Status = "succeeded"
	runDetail.FinishedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	runDetail.OutputJSON = map[string]interface{}{
		"finalOutput":   workflowResolvedFinalOutput(execCtx),
		"text":          toStringLoose(execCtx.Values["lastText"]),
		"lastNodeCode":  execCtx.Values["lastNodeCode"],
		"lastNodeType":  execCtx.Values["lastNodeType"],
		"workflowName":  target.WorkflowName,
		"workflowRunId": runDetail.ID,
	}
	runDetail.Nodes = nodeRuns

	// 推送工作流完成事件
	if prepared.ProgressCh != nil {
		prepared.ProgressCh <- WorkflowProgressEvent{
			Type:      "workflow_complete",
			Status:    "succeeded",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		}
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	if err := updateWorkflowRunFinish(tx, runDetail.ID, "succeeded", runDetail.OutputJSON, "", 0, "0"); err != nil {
		tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflows SET runtime = ?, updated_at = ? WHERE id = ?`, "刚刚运行", time.Now().UTC(), target.WorkflowID); err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return runDetail, nil
}

func (a *app) executeWorkflowRunWithTarget(ctx context.Context, user *merchantUser, payload workflowExecuteRequest, target *workflowVersionRuntimeTarget) (*workflowRunDetail, error) {
	prepared, err := a.prepareWorkflowRun(ctx, user, payload, target)
	if err != nil {
		return nil, err
	}
	return a.executePreparedWorkflowRun(ctx, prepared)
}

func (a *app) getWorkflowRunDetail(runID string, merchantID string) (*workflowRunDetail, error) {
	query := `SELECT r.id, r.request_id, r.business_entry_id, r.business_entry_code, r.workflow_id, w.workflow_name, r.workflow_version_id, v.version_no, r.biz_module, r.biz_id, r.merchant_id,
		r.shop_id, r.status, r.input_json, r.output_json, r.started_at, r.finished_at, r.error_message, r.total_tokens, r.total_cost, r.created_at
		FROM workflow_runs r
		JOIN workflows w ON w.id = r.workflow_id
		JOIN workflow_versions v ON v.id = r.workflow_version_id
		WHERE r.id = ?`
	args := []interface{}{runID}
	if merchantID != "" {
		query += " AND r.merchant_id = ?"
		args = append(args, merchantID)
	}
	query += " LIMIT 1"
	var (
		item       workflowRunDetail
		inputJSON  string
		outputJSON string
		startedAt  time.Time
		finishedAt sql.NullTime
		createdAt  time.Time
		totalCost  string
	)
	err := a.db.QueryRow(query, args...).Scan(
		&item.ID, &item.RequestID, &item.BusinessEntryID, &item.BusinessEntryCode, &item.WorkflowID, &item.WorkflowName, &item.WorkflowVersionID, &item.VersionNo, &item.BizModule, &item.BizID, &item.MerchantID,
		&item.ShopID, &item.Status, &inputJSON, &outputJSON, &startedAt, &finishedAt, &item.ErrorMessage, &item.TotalTokens, &totalCost, &createdAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.TotalCost = totalCost
	item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	if finishedAt.Valid {
		item.FinishedAt = finishedAt.Time.UTC().Format("2006-01-02 15:04:05")
	}
	_ = json.Unmarshal([]byte(inputJSON), &item.InputJSON)
	_ = json.Unmarshal([]byte(outputJSON), &item.OutputJSON)
	return &item, nil
}

func (a *app) listWorkflowNodeRuns(runID string) ([]workflowNodeRunItem, error) {
	rows, err := a.db.Query(`SELECT id, step_no, node_code, node_type, status, input_json, output_json, started_at, finished_at, latency_ms, token_usage_json, cost_amount, error_message
		FROM workflow_node_runs WHERE workflow_run_id = ? ORDER BY step_no ASC, started_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]workflowNodeRunItem, 0)
	for rows.Next() {
		var (
			item       workflowNodeRunItem
			inputJSON  string
			outputJSON string
			tokenUsage string
			startedAt  time.Time
			finishedAt sql.NullTime
			costAmount string
		)
		if err := rows.Scan(&item.ID, &item.StepNo, &item.NodeCode, &item.NodeType, &item.Status, &inputJSON, &outputJSON, &startedAt, &finishedAt, &item.LatencyMS, &tokenUsage, &costAmount, &item.ErrorMessage); err != nil {
			return nil, err
		}
		item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
		if finishedAt.Valid {
			item.FinishedAt = finishedAt.Time.UTC().Format("2006-01-02 15:04:05")
		}
		item.CostAmount = costAmount
		_ = json.Unmarshal([]byte(inputJSON), &item.InputJSON)
		_ = json.Unmarshal([]byte(outputJSON), &item.OutputJSON)
		_ = json.Unmarshal([]byte(tokenUsage), &item.TokenUsageJSON)
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listAdminWorkflowRuns(status, workflowID, shopID string) ([]workflowRunListItem, error) {
	query := `SELECT r.id, r.business_entry_id, r.business_entry_code, r.workflow_id, w.workflow_name, v.version_no, r.biz_module, r.biz_id, r.merchant_id, r.shop_id, r.status, r.started_at, r.finished_at, r.created_at
		FROM workflow_runs r
		JOIN workflows w ON w.id = r.workflow_id
		JOIN workflow_versions v ON v.id = r.workflow_version_id
		WHERE 1=1`
	args := []interface{}{}
	if status != "" {
		query += " AND r.status = ?"
		args = append(args, status)
	}
	if workflowID != "" {
		query += " AND r.workflow_id = ?"
		args = append(args, workflowID)
	}
	if shopID != "" {
		query += " AND r.shop_id = ?"
		args = append(args, shopID)
	}
	query += " ORDER BY r.created_at DESC LIMIT 100"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]workflowRunListItem, 0)
	for rows.Next() {
		var (
			item       workflowRunListItem
			startedAt  time.Time
			finishedAt sql.NullTime
			createdAt  time.Time
		)
		if err := rows.Scan(&item.ID, &item.BusinessEntryID, &item.BusinessEntryCode, &item.WorkflowID, &item.WorkflowName, &item.VersionNo, &item.BizModule, &item.BizID, &item.MerchantID, &item.ShopID, &item.Status, &startedAt, &finishedAt, &createdAt); err != nil {
			return nil, err
		}
		item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		if finishedAt.Valid {
			item.FinishedAt = finishedAt.Time.UTC().Format("2006-01-02 15:04:05")
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) handleWorkflowExecute(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload workflowExecuteRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.executeWorkflowRun(r, user, payload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleWorkflowRunRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/workflows/runs/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "workflow run not found", 40404)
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
		run, err := a.getWorkflowRunDetail(runID, user.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflow run", 50001)
			return
		}
		if run == nil {
			writeError(w, http.StatusNotFound, "workflow run not found", 40404)
			return
		}
		// 用户侧不返回 token/cost
		redactMerchantAIUsage(run)
		writeSuccess(w, run)
	case r.Method == http.MethodGet && action == "nodes":
		run, err := a.getWorkflowRunDetail(runID, user.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflow run", 50001)
			return
		}
		if run == nil {
			writeError(w, http.StatusNotFound, "workflow run not found", 40404)
			return
		}
		rows, err := a.listWorkflowNodeRuns(runID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflow node runs", 50001)
			return
		}
		// 用户侧不返回 token/cost
		redactMerchantAIUsage(rows)
		writeSuccess(w, map[string]interface{}{"rows": rows})
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleAdminWorkflowRuns(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/workflows/runs")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		rows, err := a.listAdminWorkflowRuns(
			strings.TrimSpace(r.URL.Query().Get("status")),
			strings.TrimSpace(r.URL.Query().Get("workflowId")),
			strings.TrimSpace(r.URL.Query().Get("shopId")),
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflow runs", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
		return
	}

	runID := trimmed
	if strings.Contains(trimmed, "/") {
		runID = strings.Split(trimmed, "/")[0]
	}
	run, err := a.getWorkflowRunDetail(runID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow run", 50001)
		return
	}
	if run == nil {
		writeError(w, http.StatusNotFound, "workflow run not found", 40404)
		return
	}
	nodes, err := a.listWorkflowNodeRuns(runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow node runs", 50001)
		return
	}
	run.Nodes = nodes
	writeSuccess(w, run)
}

// ════════════════════════════════════════════════════════════════════════════════
// 无数据兜底策略：行业基准数据、市场环境、节假日信息
// ════════════════════════════════════════════════════════════════════════════════

// 行业基准指标（京东电商通用）
var industryBenchmarks = map[string]map[string]interface{}{
	"general": {
		"category":               "综合电商",
		"avgConversionRate":      3.5,    // 行业平均转化率 %
		"avgOrderValue":         180.0,  // 行业平均客单价 元
		"avgDailyTraffic":       5000,   // 日均访客
		"peakHours":             []int{10, 11, 14, 15, 20, 21}, // 高峰时段
		"weekendBoost":          1.2,    // 周末流量系数
		"goodReturnRate":        8.0,    // 健康退货率 %
		"targetConversionRate":   4.5,    // 目标转化率 %
		"targetROI":             3.0,    // 目标广告ROI
	},
	"fashion": {
		"category":              "服饰鞋包",
		"avgConversionRate":      2.8,
		"avgOrderValue":         220.0,
		"avgDailyTraffic":       8000,
		"peakHours":             []int{12, 13, 20, 21, 22},
		"weekendBoost":          1.35,
		"goodReturnRate":        15.0,
		"targetConversionRate":  3.5,
		"targetROI":             2.5,
	},
	"electronics": {
		"category":              "数码电子",
		"avgConversionRate":      4.2,
		"avgOrderValue":          650.0,
		"avgDailyTraffic":       4000,
		"peakHours":             []int{10, 11, 15, 16, 20},
		"weekendBoost":          1.1,
		"goodReturnRate":        3.5,
		"targetConversionRate":  5.0,
		"targetROI":             4.0,
	},
	"food": {
		"category":              "食品生鲜",
		"avgConversionRate":      5.5,
		"avgOrderValue":          85.0,
		"avgDailyTraffic":       6000,
		"peakHours":             []int{9, 10, 11, 17, 18, 19},
		"weekendBoost":          1.15,
		"goodReturnRate":        2.0,
		"targetConversionRate":  6.5,
		"targetROI":             5.0,
	},
	"cosmetics": {
		"category":              "美妆护肤",
		"avgConversionRate":      3.2,
		"avgOrderValue":          150.0,
		"avgDailyTraffic":       7000,
		"peakHours":             []int{11, 12, 13, 21, 22},
		"weekendBoost":          1.25,
		"goodReturnRate":        6.0,
		"targetConversionRate":  4.0,
		"targetROI":             3.5,
	},
	"home": {
		"category":              "家居家装",
		"avgConversionRate":      4.0,
		"avgOrderValue":          280.0,
		"avgDailyTraffic":       3500,
		"peakHours":             []int{10, 14, 15, 20, 21},
		"weekendBoost":          1.3,
		"goodReturnRate":        5.0,
		"targetConversionRate":  5.0,
		"targetROI":             3.5,
	},
}

// 2026年中国电商重要节日和事件
var holidayEvents2026 = []map[string]interface{}{
	// 一季度
	{"date": "2026-01-01", "name": "元旦", "type": "holiday", "salesImpact": 1.15, "desc": "新年第一天，小幅流量提升"},
	{"date": "2026-01-28", "name": "小年", "type": "traditional", "salesImpact": 1.05, "desc": "年前置办年货开始"},
	{"date": "2026-02-01", "name": "除夕", "type": "holiday", "salesImpact": 0.6, "desc": "春节假期，流量下降但礼品类上升"},
	{"date": "2026-02-02", "name": "大年初一", "type": "holiday", "salesImpact": 0.5, "desc": "春节假期高峰，物流停滞"},
	{"date": "2026-02-17", "name": "开工日", "type": "business", "salesImpact": 1.1, "desc": "节后返工，恢复正常节奏"},
	{"date": "2026-02-14", "name": "情人节", "type": "shopping", "salesImpact": 1.3, "desc": "礼品、巧克力、化妆品热销"},
	{"date": "2026-03-08", "name": "妇女节", "type": "shopping", "salesImpact": 1.2, "desc": "美妆、服饰、家居促销"},
	{"date": "2026-03-15", "name": "消费者权益日", "type": "event", "salesImpact": 1.0, "desc": "品质关注度提升"},
	// 二季度
	{"date": "2026-04-04", "name": "清明节", "type": "holiday", "salesImpact": 1.1, "desc": "踏青周边、出行相关品类上升"},
	{"date": "2026-04-20", "name": "谷雨", "type": "seasonal", "salesImpact": 1.05, "desc": "春季商品换季"},
	{"date": "2026-05-01", "name": "劳动节", "type": "holiday", "salesImpact": 1.25, "desc": "五一假期，出游、宅经济双升"},
	{"date": "2026-05-10", "name": "母亲节", "type": "shopping", "salesImpact": 1.35, "desc": "礼品、鲜花、化妆品热销"},
	{"date": "2026-06-01", "name": "儿童节", "type": "shopping", "salesImpact": 1.2, "desc": "玩具、母婴用品热销"},
	{"date": "2026-06-18", "name": "618预热", "type": "shopping", "salesImpact": 1.5, "desc": "京东618大促预热期"},
	{"date": "2026-06-01", "name": "618开门红", "type": "shopping", "salesImpact": 2.0, "desc": "618大促开门红，力度最大"},
	{"date": "2026-06-18", "name": "618高潮日", "type": "shopping", "salesImpact": 2.5, "desc": "618大促高潮，全品类爆发"},
	// 三季度
	{"date": "2026-07-01", "name": "暑期开始", "type": "seasonal", "salesImpact": 1.15, "desc": "旅游、数码、防晒品类上升"},
	{"date": "2026-07-18", "name": "三伏天", "type": "seasonal", "salesImpact": 1.1, "desc": "消暑降温、防晒用品热销"},
	{"date": "2026-08-01", "name": "建军节", "type": "event", "salesImpact": 1.05, "desc": "部分商品促销"},
	{"date": "2026-08-10", "name": "七夕节", "type": "shopping", "salesImpact": 1.4, "desc": "礼品、美妆、珠宝热销"},
	{"date": "2026-09-01", "name": "开学季", "type": "seasonal", "salesImpact": 1.2, "desc": "文具、数码、学生用品热销"},
	{"date": "2026-09-10", "name": "中秋节", "type": "holiday", "salesImpact": 1.3, "desc": "月饼、礼品、酒类热销"},
	// 四季度
	{"date": "2026-10-01", "name": "国庆节", "type": "holiday", "salesImpact": 1.4, "desc": "十一黄金周，出游与宅经济并存"},
	{"date": "2026-10-31", "name": "万圣节", "type": "shopping", "salesImpact": 1.1, "desc": "年轻群体消费小高峰"},
	{"date": "2026-11-01", "name": "双11预热", "type": "shopping", "salesImpact": 1.5, "desc": "双11预热期"},
	{"date": "2026-11-11", "name": "双11高潮", "type": "shopping", "salesImpact": 3.0, "desc": "全年最大促销，全品类爆发"},
	{"date": "2026-11-11", "name": "双11返场", "type": "shopping", "salesImpact": 1.8, "desc": "双11返场续销"},
	{"date": "2026-11-11", "name": "光棍节营销", "type": "shopping", "salesImpact": 1.3, "desc": "单身经济、零食、个护热销"},
	{"date": "2026-12-12", "name": "双12", "type": "shopping", "salesImpact": 1.8, "desc": "双12续销，淘宝天猫为主"},
	{"date": "2026-12-24", "name": "平安夜", "type": "holiday", "salesImpact": 1.15, "desc": "苹果、礼品热销"},
	{"date": "2026-12-25", "name": "圣诞节", "type": "holiday", "salesImpact": 1.2, "desc": "礼品、美食、家装扮靓"},
	{"date": "2026-12-31", "name": "跨年夜", "type": "holiday", "salesImpact": 1.1, "desc": "年末促销、聚会用品热销"},
}

// 月度销售特征
var monthlyPatterns = map[int]map[string]interface{}{
	1:  {"name": "一月", "season": "冬季", "features": "年货节、春节前采购高峰、礼品类爆发、物流紧张", "salesLevel": "high", "logisticsRisk": "high"},
	2:  {"name": "二月", "season": "冬季/春季", "features": "春节假期（流量低谷）、节后复工、情人节营销", "salesLevel": "low", "logisticsRisk": "high"},
	3:  {"name": "三月", "season": "春季", "features": "换季上新、妇女节、315品质月", "salesLevel": "medium", "logisticsRisk": "low"},
	4:  {"name": "四月", "season": "春季", "features": "踏青出游、清明小长假、换季热销", "salesLevel": "medium", "logisticsRisk": "low"},
	5:  {"name": "五月", "season": "春季/夏季", "features": "五一假期、母亲节、夏季新品上市", "salesLevel": "high", "logisticsRisk": "low"},
	6:  {"name": "六月", "season": "夏季", "features": "618大促、暑期预热、年中清仓", "salesLevel": "peak", "logisticsRisk": "medium"},
	7:  {"name": "七月", "season": "夏季", "features": "暑期旺季、防晒清凉热销、三伏天经济", "salesLevel": "high", "logisticsRisk": "low"},
	8:  {"name": "八月", "season": "夏季/秋季", "features": "暑期持续、七夕营销、开学预备", "salesLevel": "high", "logisticsRisk": "low"},
	9:  {"name": "九月", "season": "秋季", "features": "开学季、秋季上新、中秋节", "salesLevel": "medium", "logisticsRisk": "low"},
	10: {"name": "十月", "season": "秋季", "features": "国庆黄金周、秋装热销、双11预热", "salesLevel": "high", "logisticsRisk": "low"},
	11: {"name": "十一月", "season": "冬季", "features": "双11全年最大促、冬装上市、感恩节营销", "salesLevel": "peak", "logisticsRisk": "medium"},
	12: {"name": "十二月", "season": "冬季", "features": "双12、年终大促、圣诞元旦双节、年末清仓", "salesLevel": "high", "logisticsRisk": "medium"},
}

// 获取行业基准数据
func getIndustryBenchmark(industry string) map[string]interface{} {
	if benchmark, ok := industryBenchmarks[industry]; ok {
		return benchmark
	}
	return industryBenchmarks["general"]
}

// 获取当前日期的节假日信息
func getCurrentHolidayInfo(currentDate time.Time) map[string]interface{} {
	year, month, _ := currentDate.Date()
	dateStr := currentDate.Format("2006-01-02")

	result := map[string]interface{}{
		"date":           dateStr,
		"year":           year,
		"month":          month,
		"monthName":      monthNameCN(month),
		"dayOfWeek":      currentDate.Weekday().String(),
		"dayOfWeekCN":    weekdayCN(currentDate.Weekday()),
		"isWeekend":      currentDate.Weekday() == time.Saturday || currentDate.Weekday() == time.Sunday,
		"monthlyPattern": monthlyPatterns[int(month)],
		"nearbyEvents":   []map[string]interface{}{},
		"isHoliday":      false,
		"holidayName":    "",
	}

	// 查找当天节假日
	for _, event := range holidayEvents2026 {
		if eventDate, ok := event["date"].(string); ok && eventDate == dateStr {
			result["isHoliday"] = true
			result["holidayName"] = event["name"]
			result["holidayType"] = event["type"]
			result["salesImpact"] = event["salesImpact"]
			result["holidayDesc"] = event["desc"]
			return result
		}
	}

	// 查找前后7天的节日
	nearbyEvents := []map[string]interface{}{}
	for _, event := range holidayEvents2026 {
		if eventDate, ok := event["date"].(string); ok {
			eventTime, err := time.Parse("2006-01-02", eventDate)
			if err == nil {
				daysDiff := int(eventTime.Sub(currentDate).Hours() / 24)
				if daysDiff >= -3 && daysDiff <= 14 && daysDiff != 0 {
					nearbyEvents = append(nearbyEvents, map[string]interface{}{
						"name":      event["name"],
						"date":      eventDate,
						"daysAway":  daysDiff,
						"impact":    event["salesImpact"],
						"desc":      event["desc"],
					})
				}
			}
		}
	}
	result["nearbyEvents"] = nearbyEvents
	return result
}

// 获取市场环境综合信息
func getMarketContext(currentDate time.Time, industry string) string {
	benchmark := getIndustryBenchmark(industry)
	holiday := getCurrentHolidayInfo(currentDate)
	monthly := holiday["monthlyPattern"].(map[string]interface{})
	nearbyEvents := holiday["nearbyEvents"].([]map[string]interface{})

	var sb strings.Builder

	sb.WriteString("【市场环境分析】\n")
	sb.WriteString(fmt.Sprintf("当前日期：%s %s（%s）\n", holiday["monthName"], currentDate.Format("2006年01月02日"), holiday["dayOfWeekCN"]))

	if holiday["isHoliday"].(bool) {
		sb.WriteString(fmt.Sprintf("今日是【%s】，销售预期系数：%.1fx，%s\n", holiday["holidayName"], holiday["salesImpact"], holiday["holidayDesc"]))
	} else {
		sb.WriteString(fmt.Sprintf("今日为普通%s，请关注近期节日安排。\n", holiday["dayOfWeekCN"]))
	}

	if len(nearbyEvents) > 0 {
		sb.WriteString("近期重要节点：\n")
		for _, evt := range nearbyEvents {
			daysAway := evt["daysAway"].(int)
			if daysAway > 0 {
				sb.WriteString(fmt.Sprintf("- %d天后：%s（%s）\n", daysAway, evt["name"], evt["desc"]))
			} else {
				sb.WriteString(fmt.Sprintf("- %d天前：%s（%s）\n", -daysAway, evt["name"], evt["desc"]))
			}
		}
	}

	sb.WriteString(fmt.Sprintf("\n【月度特征】%s\n", monthly["features"]))
	salesLevel := monthly["salesLevel"].(string)
	if salesLevel == "peak" {
			sb.WriteString("本月为销售高峰期，建议加大备货和营销投入。\n")
	} else if salesLevel == "high" {
			sb.WriteString("本月销售预期较高，建议把握节日营销机会。\n")
	} else if salesLevel == "low" {
			sb.WriteString("本月为销售平淡期，建议优化运营效率降低成本。\n")
	}

	sb.WriteString(fmt.Sprintf("\n【行业基准参考】%s\n", benchmark["category"]))
	sb.WriteString(fmt.Sprintf("- 行业平均转化率：%.1f%%（目标：%.1f%%）\n", benchmark["avgConversionRate"], benchmark["targetConversionRate"]))
	sb.WriteString(fmt.Sprintf("- 行业平均客单价：%.0f元\n", benchmark["avgOrderValue"]))
	sb.WriteString(fmt.Sprintf("- 行业平均退货率：%.1f%%\n", benchmark["goodReturnRate"]))
	sb.WriteString(fmt.Sprintf("- 目标广告ROI：%.1fx\n", benchmark["targetROI"]))

	sb.WriteString(fmt.Sprintf("\n【流量高峰时段】%s\n", benchmark["category"]))
	sb.WriteString(fmt.Sprintf("- 常规高峰时段：10-11点、14-16点、20-22点\n"))
	sb.WriteString(fmt.Sprintf("- 周末流量系数：%.2fx\n", benchmark["weekendBoost"]))

	// 添加当前时间节点的特别提示
	if currentDate.Month() == time.June && currentDate.Day() >= 1 && currentDate.Day() <= 20 {
		sb.WriteString("\n【特别提示】当前处于618大促周期，需关注平台流量扶持政策。\n")
	}
	if currentDate.Month() == time.November && currentDate.Day() >= 1 && currentDate.Day() <= 15 {
		sb.WriteString("\n【特别提示】当前处于双11大促周期，流量竞争激烈，需提前布局。\n")
	}
	if currentDate.Month() == time.January && currentDate.Day() >= 20 {
		sb.WriteString("\n【特别提示】春节将近，需关注物流停发时间和库存备货。\n")
	}
	if currentDate.Month() == time.February && currentDate.Day() <= 15 {
		sb.WriteString("\n【特别提示】春节假期期间，物流恢复中，建议合理安排发货。\n")
	}

	return sb.String()
}

// 无数据时的兜底报告生成函数
func buildNoDataFallbackReport(entryCode string, industry string, currentDate time.Time) map[string]interface{} {
	marketContext := getMarketContext(currentDate, industry)
	benchmark := getIndustryBenchmark(industry)

	switch entryCode {
	case "sales-trend-diagnosis":
		return map[string]interface{}{
			"reportMarkdown": buildNoDataSalesTrendReport(industry, marketContext, benchmark),
			"chartPayloads": []map[string]interface{}{
					buildPlaceholderTrendChart(),
			},
		}
	case "peak-valley-analysis":
		return map[string]interface{}{
			"reportMarkdown": buildNoDataPeakValleyReport(industry, marketContext, benchmark),
			"chartPayloads": []map[string]interface{}{},
		}
	case "anomaly-detection":
		return map[string]interface{}{
			"reportMarkdown": buildNoDataAnomalyReport(industry, marketContext, benchmark),
			"chartPayloads": []map[string]interface{}{},
		}
	case "promotion-effectiveness":
		return map[string]interface{}{
			"reportMarkdown": buildNoDataPromotionReport(industry, marketContext, benchmark),
			"chartPayloads": []map[string]interface{}{},
		}
	case "sales-forecast":
		return map[string]interface{}{
			"reportMarkdown": buildNoDataForecastReport(industry, marketContext, benchmark, currentDate),
			"chartPayloads": []map[string]interface{}{
					buildPlaceholderForecastChart(),
			},
		}
	default:
		return map[string]interface{}{
			"reportMarkdown": buildGenericNoDataReport(industry, marketContext, benchmark),
			"chartPayloads": []map[string]interface{}{},
		}
	}
}

func buildNoDataSalesTrendReport(industry, marketContext string, benchmark map[string]interface{}) string {
	var sb strings.Builder
	sb.WriteString("# 销售趋势诊断报告\n\n")
	sb.WriteString("> **提示**：当前店铺暂无经营数据，以下内容基于行业基准和市场环境生成参考建议。\n\n")
	sb.WriteString("## 一、数据概览\n\n")
	sb.WriteString("| 指标 | 行业基准值 | 参考说明 |\n")
	sb.WriteString("|------|-----------|----------|\n")
	sb.WriteString(fmt.Sprintf("| 日均访客 | %d | 基于%s行业估算 |\n", int(benchmark["avgDailyTraffic"].(float64)), benchmark["category"]))
	sb.WriteString(fmt.Sprintf("| 行业转化率 | %.1f%% | 建议目标：%.1f%% |\n", benchmark["avgConversionRate"], benchmark["targetConversionRate"]))
	sb.WriteString(fmt.Sprintf("| 平均客单价 | %.0f元 | 行业均值水平 |\n", benchmark["avgOrderValue"]))

	sb.WriteString("\n" + marketContext)

	sb.WriteString("\n## 二、新店启动建议\n\n")
	sb.WriteString("鉴于当前暂无经营数据，建议按以下步骤启动：\n\n")
	sb.WriteString("### 2.1 数据采集阶段（第1-2周）\n")
	sb.WriteString("1. **上传历史订单数据**：如有Excel/CSV格式的历史订单，请通过「数据上传」功能导入\n")
	sb.WriteString("2. **开通数据追踪**：确保京东商家后台的数据统计功能正常开启\n")
	sb.WriteString("3. **记录日常数据**：每日记录核心指标（访客数、下单数、成交额）\n\n")
	sb.WriteString("### 2.2 基础运营阶段（第3-4周）\n")
	sb.WriteString("- 关注访客数和转化率变化趋势\n")
	sb.WriteString("- 对比行业基准，识别差距\n")
	sb.WriteString("- 记录重要运营动作（如优化标题、参加活动）\n\n")
	sb.WriteString("### 2.3 数据驱动阶段（第5周起）\n")
	sb.WriteString("- 基于累计数据，重新生成分析报告\n")
	sb.WriteString("- 识别自身店铺的独特规律\n")
	sb.WriteString("- 制定针对性的优化方案\n\n")

	sb.WriteString("## 三、行业趋势参考\n\n")
	sb.WriteString(fmt.Sprintf("基于%s行业的整体趋势分析：\n\n", benchmark["category"]))
	sb.WriteString("- **流量结构**：自然搜索占40-50%，付费推广占30-40%，活动流量占10-20%\n")
	sb.WriteString("- **转化漏斗**：曝光→点击转化率约5-8%，点击→下单转化率约30-40%\n")
	sb.WriteString(fmt.Sprintf("- **季节规律**：周末流量约为工作日的%.0f%%\n", benchmark["weekendBoost"].(float64)*100))
	sb.WriteString("- **时段特征**：10-11点、14-16点、20-22点为流量高峰\n\n")

	sb.WriteString("## 四、下一步行动\n\n")
	sb.WriteString("| 优先级 | 行动项 | 目标 |\n")
	sb.WriteString("|--------|--------|------|\n")
	sb.WriteString("| P0 | 上传历史经营数据 | 获得个性化分析 |\n")
	sb.WriteString("| P1 | 完善商品信息（标题、主图、详情） | 提升基础转化率 |\n")
	sb.WriteString("| P2 | 关注行业动态和竞品表现 | 把握市场机会 |\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> **数据建议**：当您积累至少7天以上的经营数据后，重新生成的分析报告将更加精准。请前往「数据上传」页面导入您的历史数据。\n")
	return sb.String()
}

func buildNoDataPeakValleyReport(industry, marketContext string, benchmark map[string]interface{}) string {
	var sb strings.Builder
	sb.WriteString("# 峰谷分析报告\n\n")
	sb.WriteString("> **提示**：当前暂无历史数据，以下基于行业规律提供参考。\n\n")
	sb.WriteString("## 一、行业销售规律\n\n")
	sb.WriteString(fmt.Sprintf("基于%s行业的通用规律：\n\n", benchmark["category"]))

	sb.WriteString("### 1.1 周内分布\n")
	sb.WriteString("| 星期 | 流量特征 | 转化特征 |\n")
	sb.WriteString("|------|---------|----------|\n")
	sb.WriteString("| 周一 | 平稳 | 较低 |\n")
	sb.WriteString("| 周二-周四 | 逐步上升 | 稳定 |\n")
	sb.WriteString("| 周五 | 小高峰 | 较高 |\n")
	sb.WriteString(fmt.Sprintf("| 周六日 | 全周高峰 %.0f%%↑ | 较高 |\n\n", benchmark["weekendBoost"].(float64)*100-100))

	sb.WriteString("### 1.2 日内分布\n")
	sb.WriteString("- **早高峰**：10:00-11:00（上班族浏览）\n")
	sb.WriteString("- **午间低谷**：12:00-14:00（午休时间）\n")
	sb.WriteString("- **下午平稳**：14:00-16:00（工作日重要时段）\n")
	sb.WriteString("- **晚高峰**：20:00-22:00（全天最高峰，占全天30%以上）\n\n")

	sb.WriteString(marketContext)

	sb.WriteString("\n## 二、新店运营建议\n\n")
	sb.WriteString("### 2.1 流量高峰利用\n")
	sb.WriteString("- **晚间20-22点**是黄金时段，建议在此时间段：\n")
	sb.WriteString("  - 上新商品\n")
	sb.WriteString("  - 开启限时优惠\n")
	sb.WriteString("  - 参加平台活动\n")
	sb.WriteString("- **周末**是流量高峰，适合新品曝光和促销\n\n")

	sb.WriteString("### 2.2 低谷期策略\n")
	sb.WriteString("- 午间12-14点流量较低，适合：\n")
	sb.WriteString("  - 更新商品详情\n")
	sb.WriteString("  - 回复买家咨询\n")
	sb.WriteString("  - 优化店铺装修\n\n")

	sb.WriteString("### 2.3 节日应对\n")
	sb.WriteString("- 大促前1周流量开始攀升\n")
	sb.WriteString("- 大促当日流量爆发，之后2-3天有返场效应\n")
	sb.WriteString("- 节后第1周通常为低谷，需做好流量承接\n\n")

	sb.WriteString("## 三、数据采集建议\n\n")
	sb.WriteString("当您积累数据后，可获得更精准的个性化峰谷分析。建议：\n")
	sb.WriteString("1. 记录每日整点流量数据\n")
	sb.WriteString("2. 标注重要运营动作和平台活动\n")
	sb.WriteString("3. 关注竞争对手的流量变化\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> **建议**：积累30天以上数据后，峰谷分析将揭示您店铺的独特规律。\n")
	return sb.String()
}

func buildNoDataAnomalyReport(industry, marketContext string, benchmark map[string]interface{}) string {
	var sb strings.Builder
	sb.WriteString("# 异常波动检测报告\n\n")
	sb.WriteString("> **提示**：暂无历史数据无法进行统计异常检测，以下提供常见异常预警指标参考。\n\n")
	sb.WriteString("## 一、预警指标体系\n\n")
	sb.WriteString("建议您重点关注以下异常预警指标：\n\n")
	sb.WriteString("| 指标 | 预警阈值 | 可能原因 |\n")
	sb.WriteString("|------|---------|----------|\n")
	sb.WriteString("| 访客数 | 单日下降>30% | 排名下滑、竞品活动、平台调整 |\n")
	sb.WriteString("| 转化率 | 单日下降>20% | 页面问题、价格竞争力下降 |\n")
	sb.WriteString("| 客单价 | 波动>15% | 促销影响、商品结构变化 |\n")
	sb.WriteString("| 广告ROI | 下降>25% | 出价偏高、关键词效果下降 |\n")
	sb.WriteString("| 退货率 | 超过行业均值2倍 | 商品质量/描述问题 |\n\n")

	sb.WriteString("## 二、常见异常场景\n\n")
	sb.WriteString("### 2.1 流量骤降\n")
	sb.WriteString("- **排查方向**：\n")
	sb.WriteString("  1. 检查商品排名是否下降\n")
	sb.WriteString("  2. 竞品是否有大促活动\n")
	sb.WriteString("  3. 平台是否有规则调整\n")
	sb.WriteString("  4. 商品是否被降权\n\n")

	sb.WriteString("### 2.2 转化率下降\n")
	sb.WriteString("- **排查方向**：\n")
	sb.WriteString("  1. 检查主图是否被同行模仿导致同质化\n")
	sb.WriteString("  2. 价格是否失去竞争力\n")
	sb.WriteString("  3. 评价是否出现差评\n")
	sb.WriteString("  4. 竞品是否有新品上市\n\n")

	sb.WriteString("### 2.3 客单价异常\n")
	sb.WriteString("- **排查方向**：\n")
	sb.WriteString("  1. 是否有大额订单取消\n")
	sb.WriteString("  2. 促销活动是否影响正常客单价\n")
	sb.WriteString("  3. 高价商品是否缺货\n\n")

	sb.WriteString(marketContext)

	sb.WriteString("\n## 三、建立监控机制\n\n")
	sb.WriteString("### 3.1 每日必看指标\n")
	sb.WriteString("- 访客数（UV）\n")
	sb.WriteString("- 转化率\n")
	sb.WriteString("- 销售额\n\n")

	sb.WriteString("### 3.2 每周分析\n")
	sb.WriteString("- 环比上周变化\n")
	sb.WriteString("- 异常波动原因追溯\n")
	sb.WriteString("- 竞品动态跟踪\n\n")

	sb.WriteString("### 3.3 每月复盘\n")
	sb.WriteString("- 建立指标基准线\n")
	sb.WriteString("- 识别季节性规律\n")
	sb.WriteString("- 优化预警阈值\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> **建议**：当您积累30天以上数据后，系统将能自动识别统计异常并提前预警。\n")
	return sb.String()
}

func buildNoDataPromotionReport(industry, marketContext string, benchmark map[string]interface{}) string {
	var sb strings.Builder
	sb.WriteString("# 促销效果评估报告\n\n")
	sb.WriteString("> **提示**：暂无历史促销数据，以下提供促销策略参考。\n\n")
	sb.WriteString("## 一、促销基础认知\n\n")
	sb.WriteString(fmt.Sprintf("基于%s行业特点：\n\n", benchmark["category"]))

	sb.WriteString("### 1.1 促销类型选择\n")
	sb.WriteString("| 促销类型 | 适用场景 | 预期效果 |\n")
	sb.WriteString("|----------|---------|----------|\n")
	sb.WriteString("| 满减 | 提升客单价 | 客单价提升15-30% |\n")
	sb.WriteString("| 优惠券 | 促进转化 | 转化率提升10-20% |\n")
	sb.WriteString("| 限时折扣 | 快速冲量 | 销量提升50-100% |\n")
	sb.WriteString("| 赠品 | 吸引下单 | 转化率提升8-15% |\n")
	sb.WriteString("| 秒杀 | 引流造势 | 访客数提升2-3倍 |\n\n")

	sb.WriteString("### 1.2 促销ROI参考\n")
	sb.WriteString(fmt.Sprintf("- 行业目标ROI：%.1fx\n", benchmark["targetROI"]))
	sb.WriteString("- 健康促销ROI：>2.5x（产出/投入）\n")
	sb.WriteString("- 优秀促销ROI：>4.0x\n\n")

	sb.WriteString(marketContext)

	sb.WriteString("\n## 二、促销节奏规划\n\n")
	sb.WriteString("### 2.1 日常促销\n")
	sb.WriteString("- **工作日**：小额满减/优惠券维持转化\n")
	sb.WriteString("- **周末**：适当加大力度，抓住流量高峰\n\n")

	sb.WriteString("### 2.2 节日促销\n")
	sb.WriteString("- **小节日（情人节、七夕等）**：提前3-5天预热\n")
	sb.WriteString("- **大促（618、双11）**：提前1-2周布局\n")
	sb.WriteString("- **清仓促销**：季末提前清库存\n\n")

	sb.WriteString("### 2.3 促销效果评估\n")
	sb.WriteString("每次促销后，务必记录以下数据：\n")
	sb.WriteString("- 促销前3天日均销售额（基线）\n")
	sb.WriteString("- 促销期间日均销售额\n")
	sb.WriteString("- 促销投入（优惠金额+广告增量）\n")
	sb.WriteString("- 促销后7天日均销售额（是否有回落）\n\n")

	sb.WriteString("## 三、首促建议\n\n")
	sb.WriteString("### 3.1 测试型促销\n")
	sb.WriteString("1. 选择1-2款主力商品\n")
	sb.WriteString("2. 设置5-10%的折扣力度\n")
	sb.WriteString("3. 持续3-5天观察效果\n")
	sb.WriteString("4. 记录转化率和销售额变化\n\n")

	sb.WriteString("### 3.2 数据对比\n")
	sb.WriteString("- 促销前基线 vs 促销期：增长了多少？\n")
	sb.WriteString("- 促销投入 vs 增量产出：ROI是多少？\n")
	sb.WriteString("- 促销期 vs 促销后：是否有回落？\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> **建议**：完成3次以上促销后，您可以更好地评估哪种促销方式最适合您的店铺。\n")
	return sb.String()
}

func buildNoDataForecastReport(industry, marketContext string, benchmark map[string]interface{}, currentDate time.Time) string {
	var sb strings.Builder
	sb.WriteString("# 销售预测报告\n\n")
	sb.WriteString("> **提示**：暂无历史数据，以下预测基于行业规律和市场环境。\n\n")
	sb.WriteString("## 一、预测说明\n\n")
	sb.WriteString("由于缺乏店铺历史数据，本预测仅供参考，实际业绩可能因店铺基础、商品竞争力等因素有所差异。\n\n")

	sb.WriteString(marketContext)

	sb.WriteString("\n## 二、短期预测（未来7天）\n\n")

	// 计算未来7天的预测
	weekendBoost := benchmark["weekendBoost"].(float64)

	sb.WriteString("| 日期 | 星期 | 流量预期 | 说明 |\n")
	sb.WriteString("|------|------|---------|------|\n")
	for i := 0; i < 7; i++ {
		futureDate := currentDate.AddDate(0, 0, i)
		isFutureWeekend := futureDate.Weekday() == time.Saturday || futureDate.Weekday() == time.Sunday
		var trafficLevel string
		var desc string

		if isFutureWeekend {
			trafficLevel = "高"
			desc = fmt.Sprintf("周末流量约提升%.0f%%", (weekendBoost-1)*100)
		} else {
			trafficLevel = "中"
			desc = "工作日常规流量"
		}

		sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n",
			futureDate.Format("01/02"),
			weekdayCN(futureDate.Weekday()),
			trafficLevel,
			desc))
	}

	sb.WriteString("\n## 三、中期预测（未来30天）\n\n")

	monthNum := int(currentDate.Month())
	monthlyInfo := monthlyPatterns[monthNum]
	salesLevel := monthlyInfo["salesLevel"].(string)

	sb.WriteString("| 时间段 | 预期水平 | 主要影响因素 |\n")
	sb.WriteString("|--------|---------|--------------|\n")

	switch salesLevel {
	case "peak":
		sb.WriteString(fmt.Sprintf("| 本月 | %s | %s，全年销售高峰 |\n", monthlyInfo["name"], monthlyInfo["features"]))
	case "high":
		sb.WriteString(fmt.Sprintf("| 本月 | %s | %s |\n", monthlyInfo["name"], monthlyInfo["features"]))
	case "low":
		sb.WriteString(fmt.Sprintf("| 本月 | %s | %s，淡季调整期 |\n", monthlyInfo["name"], monthlyInfo["features"]))
	default:
		sb.WriteString(fmt.Sprintf("| 本月 | %s | %s |\n", monthlyInfo["name"], monthlyInfo["features"]))
	}

	sb.WriteString("\n## 四、关键风险与机会\n\n")
	sb.WriteString("### 4.1 上行机会\n")

	// 检查近期是否有节日
	holiday := getCurrentHolidayInfo(currentDate)
	nearbyEvents := holiday["nearbyEvents"].([]map[string]interface{})
	for _, evt := range nearbyEvents {
		impact := evt["impact"].(float64)
		if impact > 1.2 {
			sb.WriteString(fmt.Sprintf("- %s：预计销售提升%.0f%%\n", evt["name"], (impact-1)*100))
		}
	}

	sb.WriteString("\n### 4.2 下行风险\n")
	sb.WriteString("- 工作日流量相对平稳，无明显上涨动力\n")
	sb.WriteString("- 竞争加剧可能导致流量分流\n")
	sb.WriteString("- 平台规则调整可能影响展示排名\n\n")

	sb.WriteString("## 五、建议\n\n")
	sb.WriteString("| 类型 | 建议内容 |\n")
	sb.WriteString("|------|---------|\n")
	sb.WriteString("| 备货 | 根据节日提前5-7天备货 |\n")
	sb.WriteString("| 营销 | 抓住周末和节日流量高峰 |\n")
	sb.WriteString("| 运营 | 持续优化商品和页面 |\n")
	sb.WriteString("| 数据 | 积累数据后更新预测 |\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> **说明**：预测仅供参考，请根据实际数据及时调整运营策略。\n")
	return sb.String()
}

func buildGenericNoDataReport(industry, marketContext string, benchmark map[string]interface{}) string {
	var sb strings.Builder
	sb.WriteString("# 经营分析报告\n\n")
	sb.WriteString("> **提示**：当前暂无经营数据，以下基于行业基准生成参考报告。\n\n")

	sb.WriteString(marketContext)

	sb.WriteString("\n## 行业基准参考\n\n")
	sb.WriteString("| 指标 | 行业均值 | 目标值 |\n")
	sb.WriteString("|------|---------|------|\n")
	sb.WriteString(fmt.Sprintf("| 转化率 | %.1f%% | %.1f%% |\n", benchmark["avgConversionRate"], benchmark["targetConversionRate"]))
	sb.WriteString(fmt.Sprintf("| 客单价 | %.0f元 | - |\n", benchmark["avgOrderValue"]))
	sb.WriteString(fmt.Sprintf("| 退货率 | %.1f%% | <%.1f%% |\n", benchmark["goodReturnRate"], benchmark["goodReturnRate"]))
	sb.WriteString(fmt.Sprintf("| 目标ROI | - | %.1fx |\n", benchmark["targetROI"]))

	sb.WriteString("\n## 下一步建议\n\n")
	sb.WriteString("1. 上传历史经营数据\n")
	sb.WriteString("2. 完善商品信息\n")
	sb.WriteString("3. 持续记录日常数据\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("> 积累数据后，系统将生成更加精准的个性化分析报告。\n")
	return sb.String()
}

func buildPlaceholderTrendChart() map[string]interface{} {
	return map[string]interface{}{
		"key":   "placeholder-trend",
		"title": "行业趋势参考（待补充数据）",
		"type":  "line",
		"xKey":  "date",
		"data": []map[string]interface{}{
			{"date": "周一", "value": 75},
			{"date": "周二", "value": 82},
			{"date": "周三", "value": 88},
			{"date": "周四", "value": 85},
			{"date": "周五", "value": 92},
			{"date": "周六", "value": 110},
			{"date": "周日", "value": 115},
		},
		"series": []map[string]interface{}{
			{"key": "value", "name": "行业参考指数"},
		},
	}
}

func buildPlaceholderForecastChart() map[string]interface{} {
	return map[string]interface{}{
		"key":   "placeholder-forecast",
		"title": "预测趋势（基于行业规律）",
		"type":  "line",
		"xKey":  "date",
		"data": []map[string]interface{}{
			{"date": "今天", "value": 80, "type": "actual"},
			{"date": "明天", "value": 82, "type": "forecast"},
			{"date": "3天后", "value": 78, "type": "forecast"},
			{"date": "5天后", "value": 85, "type": "forecast"},
			{"date": "7天后", "value": 88, "type": "forecast"},
		},
		"series": []map[string]interface{}{
			{"key": "value", "name": "销售指数"},
		},
	}
}

func weekdayCN(wd time.Weekday) string {
	weekdays := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return weekdays[wd]
}

func monthNameCN(month time.Month) string {
	months := []string{"", "一月", "二月", "三月", "四月", "五月", "六月", "七月", "八月", "九月", "十月", "十一月", "十二月"}
	return months[month]
}
