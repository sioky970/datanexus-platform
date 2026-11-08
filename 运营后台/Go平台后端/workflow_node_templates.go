package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type workflowNodeTemplateItem struct {
	ID                string   `json:"id"`
	TemplateCode      string   `json:"templateCode"`
	TemplateName      string   `json:"templateName"`
	NodeType          string   `json:"nodeType"`
	Category          string   `json:"category"`
	Description       string   `json:"description"`
	DefaultConfigJSON string   `json:"defaultConfigJson"`
	InputSchemaJSON   string   `json:"inputSchemaJson"`
	OutputSchemaJSON  string   `json:"outputSchemaJson"`
	ApplicableScopes  []string `json:"applicableScopes"`
	IndustryCodes     []string `json:"industryCodes"`
	RiskLevel         string   `json:"riskLevel"`
	CostLevel         string   `json:"costLevel"`
	IsBuiltIn         bool     `json:"isBuiltIn"`
	IsActive          bool     `json:"isActive"`
	CreatedBy         string   `json:"createdBy"`
	UpdatedBy         string   `json:"updatedBy"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
}

type workflowNodeTemplateListFilter struct {
	Keyword   string
	Category  string
	NodeType  string
	RiskLevel string
	IsActive  string
	Page      int
	PageSize  int
}

func normalizeWorkflowNodeTemplateCode(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func normalizeWorkflowNodeTemplateName(value string) string {
	return strings.TrimSpace(value)
}

func normalizeWorkflowNodeType(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func normalizeWorkflowNodeCategory(value string) string {
	return strings.TrimSpace(value)
}

func normalizeWorkflowNodeRiskLevel(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "low", "medium", "high":
		return value
	default:
		return ""
	}
}

func normalizeWorkflowNodeCostLevel(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "low", "medium", "high":
		return value
	default:
		return ""
	}
}

func normalizeWorkflowNodeJSON(value string, fallback string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return fallback, nil
	}
	if !json.Valid([]byte(text)) {
		return "", errors.New("JSON 字段格式不合法")
	}
	return text, nil
}

func encodeWorkflowNodeTemplateArray(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	unique := make([]string, 0, len(items))
	exists := map[string]struct{}{}
	for _, item := range items {
		value := strings.TrimSpace(item)
		if value == "" {
			continue
		}
		if _, ok := exists[value]; ok {
			continue
		}
		exists[value] = struct{}{}
		unique = append(unique, value)
	}
	if len(unique) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(unique)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func decodeWorkflowNodeTemplateArray(text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{}
	}
	var items []string
	if err := json.Unmarshal([]byte(text), &items); err != nil {
		return []string{}
	}
	result := make([]string, 0, len(items))
	exists := map[string]struct{}{}
	for _, item := range items {
		value := strings.TrimSpace(item)
		if value == "" {
			continue
		}
		if _, ok := exists[value]; ok {
			continue
		}
		exists[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func parseWorkflowNodeTemplatePageValue(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func (a *app) listWorkflowNodeTemplates(filter workflowNodeTemplateListFilter) ([]workflowNodeTemplateItem, int, error) {
	args := make([]interface{}, 0, 5)
	conditions := make([]string, 0, 5)
	if category := normalizeWorkflowNodeCategory(filter.Category); category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, category)
	}
	if nodeType := normalizeWorkflowNodeType(filter.NodeType); nodeType != "" {
		conditions = append(conditions, "node_type = ?")
		args = append(args, nodeType)
	}
	if riskLevel := normalizeWorkflowNodeRiskLevel(filter.RiskLevel); riskLevel != "" {
		conditions = append(conditions, "risk_level = ?")
		args = append(args, riskLevel)
	}
	switch strings.TrimSpace(filter.IsActive) {
	case "true", "1":
		conditions = append(conditions, "is_active = 1")
	case "false", "0":
		conditions = append(conditions, "is_active = 0")
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		conditions = append(conditions, "(template_code LIKE ? OR template_name LIKE ? OR node_type LIKE ? OR description LIKE ?)")
		args = append(args, like, like, like, like)
	}

	countQuery := `SELECT COUNT(1) FROM workflow_node_templates`
	if len(conditions) > 0 {
		countQuery += " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int
	if err := a.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	query := `SELECT id, template_code, template_name, node_type, category, description, default_config_json, input_schema_json,
		output_schema_json, applicable_scopes_json, industry_codes_json, risk_level, cost_level, is_built_in, is_active,
		created_by, updated_by, created_at, updated_at
		FROM workflow_node_templates`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY is_built_in DESC, is_active DESC, updated_at DESC, template_code ASC"
	query += " LIMIT ? OFFSET ?"
	queryArgs := append(append([]interface{}{}, args...), pageSize, offset)

	rows, err := a.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]workflowNodeTemplateItem, 0)
	for rows.Next() {
		var (
			item                 workflowNodeTemplateItem
			applicableScopesJSON string
			industryCodesJSON    string
			isBuiltIn            int
			isActive             int
			createdAt            time.Time
			updatedAt            time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.TemplateCode,
			&item.TemplateName,
			&item.NodeType,
			&item.Category,
			&item.Description,
			&item.DefaultConfigJSON,
			&item.InputSchemaJSON,
			&item.OutputSchemaJSON,
			&applicableScopesJSON,
			&industryCodesJSON,
			&item.RiskLevel,
			&item.CostLevel,
			&isBuiltIn,
			&isActive,
			&item.CreatedBy,
			&item.UpdatedBy,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.ApplicableScopes = decodeWorkflowNodeTemplateArray(applicableScopesJSON)
		item.IndustryCodes = decodeWorkflowNodeTemplateArray(industryCodesJSON)
		item.IsBuiltIn = isBuiltIn == 1
		item.IsActive = isActive == 1
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (a *app) getWorkflowNodeTemplateByID(id string) (*workflowNodeTemplateItem, error) {
	var (
		item                 workflowNodeTemplateItem
		applicableScopesJSON string
		industryCodesJSON    string
		isBuiltIn            int
		isActive             int
		createdAt            time.Time
		updatedAt            time.Time
	)
	err := a.db.QueryRow(`SELECT id, template_code, template_name, node_type, category, description, default_config_json, input_schema_json,
		output_schema_json, applicable_scopes_json, industry_codes_json, risk_level, cost_level, is_built_in, is_active,
		created_by, updated_by, created_at, updated_at
		FROM workflow_node_templates WHERE id = ? LIMIT 1`, id).
		Scan(
			&item.ID,
			&item.TemplateCode,
			&item.TemplateName,
			&item.NodeType,
			&item.Category,
			&item.Description,
			&item.DefaultConfigJSON,
			&item.InputSchemaJSON,
			&item.OutputSchemaJSON,
			&applicableScopesJSON,
			&industryCodesJSON,
			&item.RiskLevel,
			&item.CostLevel,
			&isBuiltIn,
			&isActive,
			&item.CreatedBy,
			&item.UpdatedBy,
			&createdAt,
			&updatedAt,
		)
	if err != nil {
		return nil, err
	}
	item.ApplicableScopes = decodeWorkflowNodeTemplateArray(applicableScopesJSON)
	item.IndustryCodes = decodeWorkflowNodeTemplateArray(industryCodesJSON)
	item.IsBuiltIn = isBuiltIn == 1
	item.IsActive = isActive == 1
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func normalizeWorkflowNodeTemplatePayload(payload workflowNodeTemplateItem) (workflowNodeTemplateItem, error) {
	item := payload
	item.TemplateCode = normalizeWorkflowNodeTemplateCode(item.TemplateCode)
	item.TemplateName = normalizeWorkflowNodeTemplateName(item.TemplateName)
	item.NodeType = normalizeWorkflowNodeType(item.NodeType)
	item.Category = normalizeWorkflowNodeCategory(item.Category)
	item.Description = strings.TrimSpace(item.Description)
	item.RiskLevel = normalizeWorkflowNodeRiskLevel(item.RiskLevel)
	item.CostLevel = normalizeWorkflowNodeCostLevel(item.CostLevel)

	var err error
	item.DefaultConfigJSON, err = normalizeWorkflowNodeJSON(item.DefaultConfigJSON, `{}`)
	if err != nil {
		return item, errors.New("默认配置 JSON 不合法")
	}
	item.InputSchemaJSON, err = normalizeWorkflowNodeJSON(item.InputSchemaJSON, `{}`)
	if err != nil {
		return item, errors.New("输入 Schema JSON 不合法")
	}
	item.OutputSchemaJSON, err = normalizeWorkflowNodeJSON(item.OutputSchemaJSON, `{}`)
	if err != nil {
		return item, errors.New("输出 Schema JSON 不合法")
	}

	if item.TemplateCode == "" || item.TemplateName == "" || item.NodeType == "" || item.Category == "" || item.Description == "" {
		return item, errors.New("templateCode、templateName、nodeType、category、description 为必填项")
	}
	if item.RiskLevel == "" {
		item.RiskLevel = "low"
	}
	if item.CostLevel == "" {
		item.CostLevel = "low"
	}
	item.ApplicableScopes = decodeWorkflowNodeTemplateArray(encodeWorkflowNodeTemplateArray(item.ApplicableScopes))
	item.IndustryCodes = decodeWorkflowNodeTemplateArray(encodeWorkflowNodeTemplateArray(item.IndustryCodes))
	return item, nil
}

func (a *app) createWorkflowNodeTemplate(payload workflowNodeTemplateItem, operator string) (*workflowNodeTemplateItem, error) {
	item, err := normalizeWorkflowNodeTemplatePayload(payload)
	if err != nil {
		return nil, err
	}
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	item.ID = id
	item.CreatedBy = strings.TrimSpace(operator)
	item.UpdatedBy = strings.TrimSpace(operator)

	_, err = a.db.Exec(`INSERT INTO workflow_node_templates (
		id, template_code, template_name, node_type, category, description, default_config_json, input_schema_json,
		output_schema_json, applicable_scopes_json, industry_codes_json, risk_level, cost_level, is_built_in, is_active,
		created_by, updated_by, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.TemplateCode, item.TemplateName, item.NodeType, item.Category, item.Description, item.DefaultConfigJSON,
		item.InputSchemaJSON, item.OutputSchemaJSON, encodeWorkflowNodeTemplateArray(item.ApplicableScopes),
		encodeWorkflowNodeTemplateArray(item.IndustryCodes), item.RiskLevel, item.CostLevel, boolToInt(item.IsBuiltIn),
		boolToInt(item.IsActive), item.CreatedBy, item.UpdatedBy, now, now)
	if err != nil {
		return nil, err
	}
	return a.getWorkflowNodeTemplateByID(item.ID)
}

func (a *app) updateWorkflowNodeTemplate(id string, payload workflowNodeTemplateItem, operator string) (*workflowNodeTemplateItem, error) {
	item, err := normalizeWorkflowNodeTemplatePayload(payload)
	if err != nil {
		return nil, err
	}
	item.UpdatedBy = strings.TrimSpace(operator)
	result, err := a.db.Exec(`UPDATE workflow_node_templates
		SET template_code = ?, template_name = ?, node_type = ?, category = ?, description = ?, default_config_json = ?,
			input_schema_json = ?, output_schema_json = ?, applicable_scopes_json = ?, industry_codes_json = ?, risk_level = ?,
			cost_level = ?, is_built_in = ?, is_active = ?, updated_by = ?, updated_at = ?
		WHERE id = ?`,
		item.TemplateCode, item.TemplateName, item.NodeType, item.Category, item.Description, item.DefaultConfigJSON,
		item.InputSchemaJSON, item.OutputSchemaJSON, encodeWorkflowNodeTemplateArray(item.ApplicableScopes),
		encodeWorkflowNodeTemplateArray(item.IndustryCodes), item.RiskLevel, item.CostLevel, boolToInt(item.IsBuiltIn),
		boolToInt(item.IsActive), item.UpdatedBy, time.Now().UTC(), id)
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
	return a.getWorkflowNodeTemplateByID(id)
}

func (a *app) deleteWorkflowNodeTemplate(id string) (*workflowNodeTemplateItem, error) {
	item, err := a.getWorkflowNodeTemplateByID(id)
	if err != nil {
		return nil, err
	}
	if item.IsBuiltIn {
		return nil, errors.New("内置节点模板不支持删除，如需下线请改为停用")
	}
	result, err := a.db.Exec(`DELETE FROM workflow_node_templates WHERE id = ?`, id)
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
	return item, nil
}

func newBuiltinWorkflowNodeTemplate(
	nodeType string,
	templateName string,
	category string,
	description string,
	defaultConfigJSON string,
	inputSchemaJSON string,
	outputSchemaJSON string,
	applicableScopes []string,
	riskLevel string,
	costLevel string,
) workflowNodeTemplateItem {
	return workflowNodeTemplateItem{
		ID:                "wf-node-template-" + strings.ReplaceAll(nodeType, "_", "-"),
		TemplateCode:      nodeType + "_builtin",
		TemplateName:      templateName,
		NodeType:          nodeType,
		Category:          category,
		Description:       description,
		DefaultConfigJSON: defaultConfigJSON,
		InputSchemaJSON:   inputSchemaJSON,
		OutputSchemaJSON:  outputSchemaJSON,
		ApplicableScopes:  applicableScopes,
		IndustryCodes:     []string{},
		RiskLevel:         riskLevel,
		CostLevel:         costLevel,
		IsBuiltIn:         true,
		IsActive:          true,
		CreatedBy:         "system",
		UpdatedBy:         "system",
	}
}

func (a *app) handleAdminWorkflowNodeTemplates(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		page := parseWorkflowNodeTemplatePageValue(r.URL.Query().Get("page"), 1)
		pageSize := parseWorkflowNodeTemplatePageValue(r.URL.Query().Get("pageSize"), 10)
		rows, total, err := a.listWorkflowNodeTemplates(workflowNodeTemplateListFilter{
			Keyword:   strings.TrimSpace(r.URL.Query().Get("keyword")),
			Category:  strings.TrimSpace(r.URL.Query().Get("category")),
			NodeType:  strings.TrimSpace(r.URL.Query().Get("nodeType")),
			RiskLevel: strings.TrimSpace(r.URL.Query().Get("riskLevel")),
			IsActive:  strings.TrimSpace(r.URL.Query().Get("isActive")),
			Page:      page,
			PageSize:  pageSize,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflow node templates", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{
			"rows":     rows,
			"total":    total,
			"page":     page,
			"pageSize": pageSize,
		})
	case http.MethodPost:
		var payload workflowNodeTemplateItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createWorkflowNodeTemplate(payload, user.Name)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "workflow.node_template.create", "workflow_node_template", item.ID, "创建节点模板",
			auditDetailMap("templateCode", item.TemplateCode, "nodeType", item.NodeType, "category", item.Category, "isActive", item.IsActive))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminWorkflowNodeTemplateRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/workflow-node-templates/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "workflow node template not found", 40404)
		return
	}
	if r.Method == http.MethodDelete {
		item, err := a.deleteWorkflowNodeTemplate(trimmed)
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "workflow node template not found", 40404)
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "workflow.node_template.delete", "workflow_node_template", item.ID, "删除节点模板",
			auditDetailMap("templateCode", item.TemplateCode, "nodeType", item.NodeType, "isBuiltIn", item.IsBuiltIn))
		writeSuccess(w, map[string]interface{}{"id": item.ID})
		return
	}
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload workflowNodeTemplateItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateWorkflowNodeTemplate(trimmed, payload, user.Name)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "workflow node template not found", 40404)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "workflow.node_template.update", "workflow_node_template", item.ID, "更新节点模板",
		auditDetailMap("templateCode", item.TemplateCode, "nodeType", item.NodeType, "riskLevel", item.RiskLevel, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func ensureWorkflowNodeTemplateSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []workflowNodeTemplateItem{
		newBuiltinWorkflowNodeTemplate(
			"start",
			"开始节点",
			"控制流",
			"工作流固定起始节点，用于接收请求标题、输入参数和上下文元信息。",
			`{}`,
			`{"type":"object","properties":{"title":{"type":"string"},"input":{"type":"object"}}}`,
			`{"type":"object","properties":{"message":{"type":"string"},"title":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"end",
			"结束节点",
			"控制流",
			"工作流固定结束节点，用于收敛最终结果并输出 finalOutput。",
			`{}`,
			`{"type":"object","properties":{"lastOutput":{"type":"object"},"lastText":{"type":"string"}}}`,
			`{"type":"object","properties":{"finalOutput":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_context",
			"请求上下文装载节点",
			"数据加载",
			"装载本次请求的标题、提示词、文本、文件和输入参数，供后续节点统一消费。",
			`{}`,
			`{"type":"object","properties":{"title":{"type":"string"},"prompt":{"type":"string"},"input":{"type":"object"}}}`,
			`{"type":"object","properties":{"request":{"type":"object"},"summary":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_shop_data",
			"店铺数据装载节点",
			"数据加载",
			"读取店铺经营上下文、基础事实和历史采集结果，适用于店铺分析、广告分析等链路。",
			`{}`,
			`{"type":"object","properties":{"shopId":{"type":"string"},"merchantId":{"type":"string"}}}`,
			`{"type":"object","properties":{"shopData":{"type":"object"},"shopSummary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_ticket_context",
			"工单上下文装载节点",
			"数据加载",
			"按 bizId 读取工单详情、消息记录和状态流转，适用于工单处理与客服辅助场景。",
			`{}`,
			`{"type":"object","properties":{"bizId":{"type":"string"}}}`,
			`{"type":"object","properties":{"ticketContext":{"type":"object"},"ticketSummary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_report_history",
			"历史报告装载节点",
			"数据加载",
			"读取最近成功的工作流结果和 AI 加工历史，为后续 AI 节点提供参考上下文。",
			`{}`,
			`{"type":"object","properties":{"shopId":{"type":"string"},"bizModule":{"type":"string"}}}`,
			`{"type":"object","properties":{"reportHistory":{"type":"array"},"historyText":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_curated_facts",
			"精简事实装载节点",
			"数据加载",
			"从精简事实库读取经营事实数据，是月度经营计划等流程的重要事实底座。",
			`{"limit":20,"days":30,"minQualityScore":0}`,
			`{"type":"object","properties":{"shopId":{"type":"string"},"bizModule":{"type":"string"}}}`,
			`{"type":"object","properties":{"curatedFacts":{"type":"array"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"load_collect_task",
			"采集任务装载节点",
			"数据加载",
			"读取京东采集任务、绑定事实和下载产物，适合依赖采集输入的工作流。",
			`{}`,
			`{"type":"object","properties":{"bizId":{"type":"string"},"shopId":{"type":"string"}}}`,
			`{"type":"object","properties":{"collectTask":{"type":"object"},"collectTaskFacts":{"type":"array"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"parse_document",
			"文档解析节点",
			"数据处理",
			"统一整理上传文本与文件内容，为后续抽取、总结和结构化分析提供标准输入。",
			`{}`,
			`{"type":"object","properties":{"files":{"type":"array"},"text":{"type":"string"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"contentBlocks":{"type":"array"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"generate_chart_payload",
			"图表载荷生成节点",
			"输出整理",
			"把当前上下文组织成内置图表载荷，供看板与报表渲染直接消费。",
			`{}`,
			`{"type":"object","properties":{"metrics":{"type":"object"},"series":{"type":"array"}}}`,
			`{"type":"object","properties":{"chartPayload":{"type":"object"},"text":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_chart_design",
			"AI 图表设计节点",
			"输出整理",
			"调用 AI 大模型分析前序节点的报表数据字段语义，智能设计图表的 X/Y 轴字段和图表类型，输出 chartPayloads 供前端直接渲染。",
			`{"modelPreset":"report_standard","maxCharts":3,"instruction":""}`,
			`{"type":"object","properties":{"reportRows":{"type":"array"},"reportColumns":{"type":"array"}}}`,
			`{"type":"object","properties":{"chartPayloads":{"type":"array"},"text":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"format_markdown",
			"Markdown 格式化节点",
			"输出整理",
			"将文本结果整理为 Markdown 结构，便于报告、消息和前端渲染直接消费。",
			`{}`,
			`{"type":"object","properties":{"text":{"type":"string"},"title":{"type":"string"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"validate_output",
			"输出校验节点",
			"校验",
			"检查上游节点输出是否满足基础约束，适用于发布前增加质量守卫。",
			`{}`,
			`{"type":"object","properties":{"text":{"type":"string"}}}`,
			`{"type":"object","properties":{"valid":{"type":"boolean"},"message":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"validate_input",
			"输入校验节点",
			"校验",
			"校验关键输入是否齐备，适合月度经营计划等对源数据依赖较强的流程。",
			`{"planDays":30}`,
			`{"type":"object","properties":{"shopId":{"type":"string"},"input":{"type":"object"}}}`,
			`{"type":"object","properties":{"valid":{"type":"boolean"},"missingRequired":{"type":"array"},"warnings":{"type":"array"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"condition",
			"条件路由节点",
			"控制流",
			"根据表达式或上下文信号进行选路，是多分支工作流的核心节点。",
			`{}`,
			`{"type":"object","properties":{"expression":{"type":"string"}}}`,
			`{"type":"object","properties":{"note":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"medium",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"merge",
			"汇合节点",
			"控制流",
			"合并多分支结果并继续向下传递，适合并行链路在统一出口处收敛。",
			`{}`,
			`{"type":"object","properties":{"lastOutput":{"type":"object"}}}`,
			`{"type":"object","properties":{"merged":{"type":"boolean"},"finalOutput":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"delay",
			"延迟节点",
			"控制流",
			"执行短暂等待后继续流程，适合需要缓冲、轮询或节流的步骤。",
			`{"delayMs":500}`,
			`{"type":"object","properties":{"delayMs":{"type":"number"}}}`,
			`{"type":"object","properties":{"delayMs":{"type":"number"},"message":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"calculate_metrics",
			"指标计算节点",
			"数据处理",
			"根据当前上下文做指标聚合和计算，为后续决策、分类和规划节点提供结构化指标。",
			`{}`,
			`{"type":"object","properties":{"facts":{"type":"array"},"context":{"type":"object"}}}`,
			`{"type":"object","properties":{"metrics":{"type":"object"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_generate",
			"AI 生成节点",
			"AI 生成",
			"基于上下文生成正文内容，适合草稿写作、方案生成和结构化输出。",
			`{}`,
			`{"type":"object","properties":{"prompt":{"type":"string"},"context":{"type":"array"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"usage":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_summary",
			"AI 总结节点",
			"AI 生成",
			"基于上下文生成简明总结，适用于报告摘要、结论归纳和任务收敛。",
			`{}`,
			`{"type":"object","properties":{"prompt":{"type":"string"},"context":{"type":"array"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"summary":{"type":"string"}}}`,
			[]string{"platform", "industry", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_extract",
			"AI 抽取节点",
			"AI 生成",
			"从文本和上下文中抽取结构化字段，适合实体识别、要点抽取和要素解析。",
			`{}`,
			`{"type":"object","properties":{"text":{"type":"string"},"schema":{"type":"object"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"usage":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_classify",
			"AI 分类节点",
			"AI 生成",
			"对当前输入进行分类判断，适合意图识别、标签判别和路由辅助。",
			`{}`,
			`{"type":"object","properties":{"text":{"type":"string"},"labels":{"type":"array"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"usage":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"llm_reasoning",
			"AI 推理节点",
			"AI 生成",
			"基于上下文执行较强推理与判断，适合复杂分析、策略比较和诊断决策。",
			`{}`,
			`{"type":"object","properties":{"prompt":{"type":"string"},"context":{"type":"array"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"usage":{"type":"object"}}}`,
			[]string{"platform", "industry", "merchant"},
			"high",
			"high",
		),
		newBuiltinWorkflowNodeTemplate(
			"industry_custom",
			"行业专属节点",
			"行业专属",
			"按行业策略和专属提示词执行分析与推理，适合沉淀行业方案和商家定制链路。",
			`{"industry":"general","strategy":"default"}`,
			`{"type":"object","properties":{"shopId":{"type":"string"},"question":{"type":"string"},"context":{"type":"array"}}}`,
			`{"type":"object","properties":{"text":{"type":"string"},"conclusion":{"type":"string"}}}`,
			[]string{"industry", "merchant"},
			"high",
			"high",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_data_curator",
			"数据整理技能节点",
			"技能编排",
			"把多个来源事实整理为统一标准事实集合，供月度经营计划类工作流直接消费。",
			`{"planDays":30}`,
			`{"type":"object","properties":{"facts":{"type":"array"},"shopId":{"type":"string"}}}`,
			`{"type":"object","properties":{"normalizedFacts":{"type":"array"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_trend_scorer",
			"趋势评分技能节点",
			"技能编排",
			"基于经营事实计算趋势评分、风险点和机会点，为后续规划提供判断基础。",
			`{"trendWindowDays":7}`,
			`{"type":"object","properties":{"facts":{"type":"array"},"metrics":{"type":"object"}}}`,
			`{"type":"object","properties":{"trendScore":{"type":"number"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_calendar_reasoner",
			"日历推理技能节点",
			"技能编排",
			"结合趋势和经营周期推导未来经营日期、重点事件和防御日期。",
			`{"planDays":30}`,
			`{"type":"object","properties":{"trendScore":{"type":"number"},"calendar":{"type":"object"}}}`,
			`{"type":"object","properties":{"calendarEvents":{"type":"array"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_ad_planner",
			"广告计划技能节点",
			"技能编排",
			"生成未来一段时间的广告投放计划、预算建议和优先级安排。",
			`{"planDays":30}`,
			`{"type":"object","properties":{"trendScore":{"type":"number"},"calendarEvents":{"type":"array"}}}`,
			`{"type":"object","properties":{"adPlan":{"type":"object"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_goods_optimizer",
			"商品优化技能节点",
			"技能编排",
			"输出商品优化建议、素材检查项和商品任务清单。",
			`{}`,
			`{"type":"object","properties":{"facts":{"type":"array"},"adPlan":{"type":"object"}}}`,
			`{"type":"object","properties":{"goodsOptimizationTasks":{"type":"array"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"medium",
			"medium",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_visualization_planner",
			"看板规划技能节点",
			"技能编排",
			"生成经营看板结构、组件布局和图表载荷，适合作为展示层收尾节点。",
			`{}`,
			`{"type":"object","properties":{"metrics":{"type":"object"},"adPlan":{"type":"object"}}}`,
			`{"type":"object","properties":{"dashboardSchema":{"type":"object"},"summary":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"low",
			"low",
		),
		newBuiltinWorkflowNodeTemplate(
			"skill_monthly_plan_synthesizer",
			"月度计划汇总技能节点",
			"技能编排",
			"汇总趋势、日历、广告和商品计划，生成最终月度经营工作计划。",
			`{"planDays":30}`,
			`{"type":"object","properties":{"trendScore":{"type":"number"},"calendarEvents":{"type":"array"},"adPlan":{"type":"object"}}}`,
			`{"type":"object","properties":{"monthlyPlan":{"type":"object"},"finalReportMarkdown":{"type":"string"}}}`,
			[]string{"platform", "merchant"},
			"high",
			"high",
		),
		{
			ID:                "wf-node-template-industry-custom-electronics",
			TemplateCode:      "industry_custom_electronics",
			TemplateName:      "家电行业专属推理节点",
			NodeType:          "industry_custom",
			Category:          "行业专属",
			Description:       "面向家电行业问答与竞品对比的专属推理节点，适用于行业工作流或高价值商户方案。",
			DefaultConfigJSON: `{"industry":"electronics","strategy":"competitor_compare"}`,
			InputSchemaJSON:   `{"type":"object","properties":{"shopId":{"type":"string"},"question":{"type":"string"},"context":{"type":"array"}}}`,
			OutputSchemaJSON:  `{"type":"object","properties":{"text":{"type":"string"},"conclusion":{"type":"string"}}}`,
			ApplicableScopes:  []string{"industry", "merchant"},
			IndustryCodes:     []string{"electronics"},
			RiskLevel:         "high",
			CostLevel:         "high",
			IsBuiltIn:         false,
			IsActive:          true,
			CreatedBy:         "system",
			UpdatedBy:         "system",
		},
	}

	for _, item := range defaults {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM workflow_node_templates WHERE id = ?`, item.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			_, err := tx.Exec(`UPDATE workflow_node_templates
				SET template_code = ?, template_name = ?, node_type = ?, category = ?, description = ?, default_config_json = ?,
					input_schema_json = ?, output_schema_json = ?, applicable_scopes_json = ?, industry_codes_json = ?, risk_level = ?,
					cost_level = ?, is_built_in = ?, is_active = ?, updated_by = ?, updated_at = ?
				WHERE id = ?`,
				item.TemplateCode, item.TemplateName, item.NodeType, item.Category, item.Description, item.DefaultConfigJSON,
				item.InputSchemaJSON, item.OutputSchemaJSON, encodeWorkflowNodeTemplateArray(item.ApplicableScopes),
				encodeWorkflowNodeTemplateArray(item.IndustryCodes), item.RiskLevel, item.CostLevel, boolToInt(item.IsBuiltIn),
				boolToInt(item.IsActive), item.UpdatedBy, now, item.ID)
			if err != nil {
				return err
			}
			continue
		}
		_, err := tx.Exec(`INSERT INTO workflow_node_templates (
			id, template_code, template_name, node_type, category, description, default_config_json, input_schema_json,
			output_schema_json, applicable_scopes_json, industry_codes_json, risk_level, cost_level, is_built_in, is_active,
			created_by, updated_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.TemplateCode, item.TemplateName, item.NodeType, item.Category, item.Description, item.DefaultConfigJSON,
			item.InputSchemaJSON, item.OutputSchemaJSON, encodeWorkflowNodeTemplateArray(item.ApplicableScopes),
			encodeWorkflowNodeTemplateArray(item.IndustryCodes), item.RiskLevel, item.CostLevel, boolToInt(item.IsBuiltIn),
			boolToInt(item.IsActive), item.CreatedBy, item.UpdatedBy, now, now)
		if err != nil {
			return err
		}
	}
	return nil
}
