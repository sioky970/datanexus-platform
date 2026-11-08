package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type notificationTemplateItem struct {
	ID              string   `json:"id"`
	TemplateCode    string   `json:"templateCode"`
	TemplateName    string   `json:"templateName"`
	EventCode       string   `json:"eventCode"`
	Channel         string   `json:"channel"`
	TitleTemplate   string   `json:"titleTemplate"`
	ContentTemplate string   `json:"contentTemplate"`
	VariablesJSON   []string `json:"variablesJson"`
	IsActive        bool     `json:"isActive"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

type notificationTemplateListFilter struct {
	Channel  string
	EventCode string
	Keyword  string
	IsActive string
}

func normalizeNotificationChannel(channel string) string {
	switch strings.TrimSpace(channel) {
	case "in_app", "sms", "email", "webhook":
		return strings.TrimSpace(channel)
	default:
		return ""
	}
}

func normalizeNotificationEventCode(eventCode string) string {
	return strings.TrimSpace(strings.ToLower(eventCode))
}

func normalizeNotificationTemplateCode(templateCode string) string {
	return strings.TrimSpace(strings.ToLower(templateCode))
}

func encodeNotificationTemplateVariables(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	normalized := make([]string, 0, len(items))
	for _, item := range items {
		value := strings.TrimSpace(item)
		if value == "" {
			continue
		}
		normalized = append(normalized, value)
	}
	if len(normalized) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func decodeNotificationTemplateVariables(text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{}
	}
	var items []string
	if err := json.Unmarshal([]byte(text), &items); err != nil {
		return []string{}
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		value := strings.TrimSpace(item)
		if value == "" {
			continue
		}
		result = append(result, value)
	}
	return result
}

func (a *app) listNotificationTemplates(filter notificationTemplateListFilter) ([]notificationTemplateItem, error) {
	args := make([]interface{}, 0, 4)
	conditions := make([]string, 0, 4)
	if channel := normalizeNotificationChannel(filter.Channel); channel != "" {
		conditions = append(conditions, "channel = ?")
		args = append(args, channel)
	}
	if eventCode := normalizeNotificationEventCode(filter.EventCode); eventCode != "" {
		conditions = append(conditions, "event_code = ?")
		args = append(args, eventCode)
	}
	switch strings.TrimSpace(filter.IsActive) {
	case "true", "1":
		conditions = append(conditions, "is_active = 1")
	case "false", "0":
		conditions = append(conditions, "is_active = 0")
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		conditions = append(conditions, "(template_code LIKE ? OR template_name LIKE ? OR event_code LIKE ?)")
		likeKeyword := "%" + keyword + "%"
		args = append(args, likeKeyword, likeKeyword, likeKeyword)
	}
	query := `SELECT id, template_code, template_name, event_code, channel, title_template, content_template, variables_json, is_active, created_at, updated_at
		FROM notification_templates`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY is_active DESC, updated_at DESC, template_code ASC"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]notificationTemplateItem, 0)
	for rows.Next() {
		var (
			item          notificationTemplateItem
			variablesJSON string
			isActive      int
			createdAt     time.Time
			updatedAt     time.Time
		)
		if err := rows.Scan(&item.ID, &item.TemplateCode, &item.TemplateName, &item.EventCode, &item.Channel, &item.TitleTemplate,
			&item.ContentTemplate, &variablesJSON, &isActive, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.IsActive = isActive == 1
		item.VariablesJSON = decodeNotificationTemplateVariables(variablesJSON)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) createNotificationTemplate(payload notificationTemplateItem) (*notificationTemplateItem, error) {
	now := time.Now().UTC()
	item := payload
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = id
	item.TemplateCode = normalizeNotificationTemplateCode(item.TemplateCode)
	item.EventCode = normalizeNotificationEventCode(item.EventCode)
	item.Channel = normalizeNotificationChannel(item.Channel)
	item.TemplateName = strings.TrimSpace(item.TemplateName)
	item.TitleTemplate = strings.TrimSpace(item.TitleTemplate)
	item.ContentTemplate = strings.TrimSpace(item.ContentTemplate)
	if item.TemplateCode == "" || item.TemplateName == "" || item.EventCode == "" || item.Channel == "" || item.ContentTemplate == "" {
		return nil, errors.New("templateCode, templateName, eventCode, channel and contentTemplate are required")
	}
	_, err = a.db.Exec(`INSERT INTO notification_templates (id, template_code, template_name, event_code, channel, title_template, content_template, variables_json, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.TemplateCode, item.TemplateName, item.EventCode, item.Channel, item.TitleTemplate, item.ContentTemplate,
		encodeNotificationTemplateVariables(item.VariablesJSON), boolToInt(item.IsActive), now, now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	item.UpdatedAt = item.CreatedAt
	return &item, nil
}

func (a *app) updateNotificationTemplate(id string, payload notificationTemplateItem) (*notificationTemplateItem, error) {
	item := payload
	item.TemplateCode = normalizeNotificationTemplateCode(item.TemplateCode)
	item.EventCode = normalizeNotificationEventCode(item.EventCode)
	item.Channel = normalizeNotificationChannel(item.Channel)
	item.TemplateName = strings.TrimSpace(item.TemplateName)
	item.TitleTemplate = strings.TrimSpace(item.TitleTemplate)
	item.ContentTemplate = strings.TrimSpace(item.ContentTemplate)
	if item.TemplateCode == "" || item.TemplateName == "" || item.EventCode == "" || item.Channel == "" || item.ContentTemplate == "" {
		return nil, errors.New("templateCode, templateName, eventCode, channel and contentTemplate are required")
	}
	result, err := a.db.Exec(`UPDATE notification_templates
		SET template_code = ?, template_name = ?, event_code = ?, channel = ?, title_template = ?, content_template = ?, variables_json = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.TemplateCode, item.TemplateName, item.EventCode, item.Channel, item.TitleTemplate, item.ContentTemplate,
		encodeNotificationTemplateVariables(item.VariablesJSON), boolToInt(item.IsActive), time.Now().UTC(), id)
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
	return a.getNotificationTemplateByID(id)
}

func (a *app) getNotificationTemplateByID(id string) (*notificationTemplateItem, error) {
	var (
		item          notificationTemplateItem
		variablesJSON string
		isActive      int
		createdAt     time.Time
		updatedAt     time.Time
	)
	err := a.db.QueryRow(`SELECT id, template_code, template_name, event_code, channel, title_template, content_template, variables_json, is_active, created_at, updated_at
		FROM notification_templates WHERE id = ? LIMIT 1`, id).
		Scan(&item.ID, &item.TemplateCode, &item.TemplateName, &item.EventCode, &item.Channel, &item.TitleTemplate,
			&item.ContentTemplate, &variablesJSON, &isActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.IsActive = isActive == 1
	item.VariablesJSON = decodeNotificationTemplateVariables(variablesJSON)
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) handleAdminNotificationTemplates(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listNotificationTemplates(notificationTemplateListFilter{
			Channel:   strings.TrimSpace(r.URL.Query().Get("channel")),
			EventCode: strings.TrimSpace(r.URL.Query().Get("eventCode")),
			Keyword:   strings.TrimSpace(r.URL.Query().Get("keyword")),
			IsActive:  strings.TrimSpace(r.URL.Query().Get("isActive")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load notification templates", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload notificationTemplateItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createNotificationTemplate(payload)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "notification.template.create", "notification_template", item.ID, "创建通知模板",
			auditDetailMap("templateCode", item.TemplateCode, "eventCode", item.EventCode, "channel", item.Channel, "isActive", item.IsActive))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminNotificationTemplateRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/notification-templates/")
	id = strings.TrimSpace(strings.Trim(id, "/"))
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "notification template route not found", 40404)
		return
	}
	var payload notificationTemplateItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateNotificationTemplate(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "notification template not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "notification.template.update", "notification_template", item.ID, "更新通知模板",
		auditDetailMap("templateCode", item.TemplateCode, "eventCode", item.EventCode, "channel", item.Channel, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func ensureNotificationTemplateSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []notificationTemplateItem{
		{
			ID:              "notification-template-ticket-created-inapp",
			TemplateCode:    "ticket_created_in_app",
			TemplateName:    "工单创建站内通知",
			EventCode:       "ticket_created",
			Channel:         "in_app",
			TitleTemplate:   "工单已创建：{ticketNo}",
			ContentTemplate: "店铺 {shopName} 的工单 {ticketNo} 已提交成功，当前状态：{status}。",
			VariablesJSON:   []string{"{shopName}", "{ticketNo}", "{status}"},
			IsActive:        true,
		},
		{
			ID:              "notification-template-ticket-replied-inapp",
			TemplateCode:    "ticket_replied_in_app",
			TemplateName:    "工单回复站内通知",
			EventCode:       "ticket_replied",
			Channel:         "in_app",
			TitleTemplate:   "工单有新回复：{ticketNo}",
			ContentTemplate: "工单 {ticketNo} 有新回复，请及时查看处理，当前处理人：{operatorName}。",
			VariablesJSON:   []string{"{ticketNo}", "{operatorName}"},
			IsActive:        true,
		},
		{
			ID:              "notification-template-analysis-ready-inapp",
			TemplateCode:    "analysis_ready_in_app",
			TemplateName:    "AI 报告完成站内通知",
			EventCode:       "analysis_ready",
			Channel:         "in_app",
			TitleTemplate:   "AI 报告已生成：{reportName}",
			ContentTemplate: "报告 {reportName} 已生成完成，可前往查看详情。生成时间：{occurredAt}。",
			VariablesJSON:   []string{"{reportName}", "{occurredAt}"},
			IsActive:        true,
		},
		{
			ID:              "notification-template-collect-failed-email",
			TemplateCode:    "collect_failed_email",
			TemplateName:    "采集失败邮件通知",
			EventCode:       "collect_failed",
			Channel:         "email",
			TitleTemplate:   "采集任务失败：{shopName}",
			ContentTemplate: "店铺 {shopName} 的采集任务执行失败，请检查任务状态与异常原因。发生时间：{occurredAt}。",
			VariablesJSON:   []string{"{shopName}", "{occurredAt}"},
			IsActive:        true,
		},
		{
			ID:              "notification-template-system-announcement-webhook",
			TemplateCode:    "system_announcement_webhook",
			TemplateName:    "系统公告 Webhook 通知",
			EventCode:       "system_announcement",
			Channel:         "webhook",
			TitleTemplate:   "系统公告：{status}",
			ContentTemplate: "系统公告已发布，内容摘要：{status}，操作人：{operatorName}。",
			VariablesJSON:   []string{"{status}", "{operatorName}"},
			IsActive:        false,
		},
	}
	for _, item := range defaults {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM notification_templates WHERE id = ?`, item.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			_, err := tx.Exec(`UPDATE notification_templates
				SET template_code = ?, template_name = ?, event_code = ?, channel = ?, title_template = ?, content_template = ?, variables_json = ?, is_active = ?, updated_at = ?
				WHERE id = ?`,
				item.TemplateCode, item.TemplateName, item.EventCode, item.Channel, item.TitleTemplate, item.ContentTemplate,
				encodeNotificationTemplateVariables(item.VariablesJSON), boolToInt(item.IsActive), now, item.ID)
			if err != nil {
				return err
			}
			continue
		}
		_, err := tx.Exec(`INSERT INTO notification_templates (id, template_code, template_name, event_code, channel, title_template, content_template, variables_json, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.TemplateCode, item.TemplateName, item.EventCode, item.Channel, item.TitleTemplate, item.ContentTemplate,
			encodeNotificationTemplateVariables(item.VariablesJSON), boolToInt(item.IsActive), now, now)
		if err != nil {
			return err
		}
	}
	return nil
}
