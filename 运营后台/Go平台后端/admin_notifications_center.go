package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

type adminNotificationItem struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	BizType     string `json:"bizType"`
	BizID       string `json:"bizId"`
	ShopID      string `json:"shopId"`
	Channel     string `json:"channel"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	ActionPath  string `json:"actionPath"`
	ActionLabel string `json:"actionLabel"`
	CreatedAt   string `json:"createdAt"`
	ReadAt      string `json:"readAt"`
}

type adminNotificationListResponse struct {
	Rows          []adminNotificationItem `json:"rows"`
	UnreadCount   int                     `json:"unreadCount"`
	CategoryUnread map[string]int         `json:"categoryUnread"`
}

type adminNotificationReadPayload struct {
	IDs []string `json:"ids"`
}

func normalizeNotificationCategory(value string) string {
	switch strings.TrimSpace(value) {
	case "todo", "business", "announcement":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func normalizeNotificationStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "unread", "read":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func (a *app) listAdminNotifications(userID, category, status string) (*adminNotificationListResponse, error) {
	query := `SELECT id, category, biz_type, biz_id, shop_id, channel, title, content, status, priority, action_path, action_label, created_at, read_at
		FROM notifications WHERE user_id = ?`
	args := []interface{}{userID}
	if category = normalizeNotificationCategory(category); category != "" {
		query += " AND category = ?"
		args = append(args, category)
	}
	if status = normalizeNotificationStatus(status); status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY status ASC, created_at DESC LIMIT 20"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := &adminNotificationListResponse{
		Rows: []adminNotificationItem{},
		CategoryUnread: map[string]int{
			"todo":         0,
			"business":     0,
			"announcement": 0,
		},
	}
	for rows.Next() {
		var (
			item      adminNotificationItem
			createdAt time.Time
			readAt    sql.NullTime
		)
		if err := rows.Scan(
			&item.ID,
			&item.Category,
			&item.BizType,
			&item.BizID,
			&item.ShopID,
			&item.Channel,
			&item.Title,
			&item.Content,
			&item.Status,
			&item.Priority,
			&item.ActionPath,
			&item.ActionLabel,
			&createdAt,
			&readAt,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		if readAt.Valid {
			item.ReadAt = readAt.Time.UTC().Format("2006-01-02 15:04")
		}
		result.Rows = append(result.Rows, item)
		if item.Status == "unread" {
			result.UnreadCount++
			result.CategoryUnread[item.Category]++
		}
	}
	return result, rows.Err()
}

func (a *app) markAdminNotificationsRead(userID string, ids []string) error {
	normalizedIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		current := strings.TrimSpace(id)
		if current == "" {
			continue
		}
		normalizedIDs = append(normalizedIDs, current)
	}
	if len(normalizedIDs) == 0 {
		return errors.New("ids are required")
	}

	placeholders := make([]string, 0, len(normalizedIDs))
	args := make([]interface{}, 0, len(normalizedIDs)+2)
	args = append(args, time.Now().UTC())
	for _, id := range normalizedIDs {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	args = append(args, userID)
	query := `UPDATE notifications
		SET status = 'read', read_at = ?
		WHERE id IN (` + strings.Join(placeholders, ",") + `) AND user_id = ?`
	_, err := a.db.Exec(query, args...)
	return err
}

func (a *app) handleAdminNotifications(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	result, err := a.listAdminNotifications(
		user.ID,
		r.URL.Query().Get("category"),
		r.URL.Query().Get("status"),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load notifications", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleAdminNotificationRead(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload adminNotificationReadPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := a.markAdminNotificationsRead(user.ID, payload.IDs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	writeSuccess(w, map[string]bool{"success": true})
}

func ensureNotificationSeedsTx(tx *sql.Tx, now time.Time) error {
	type notificationSeed struct {
		ID          string
		UserID      string
		MerchantID  string
		ShopID      string
		BizType     string
		BizID       string
		Channel     string
		Category    string
		Title       string
		Content     string
		Status      string
		Priority    string
		ActionPath  string
		ActionLabel string
		ReadAt      *time.Time
	}

	readAt := now.Add(-2 * time.Hour)
	defaults := []notificationSeed{
		{
			ID:          "notification-admin-ticket-sla",
			UserID:      "u-admin",
			MerchantID:  "merchant-1",
			ShopID:      "shop-1",
			BizType:     "ticket",
			BizID:       "ticket-1",
			Channel:     "in_app",
			Category:    "todo",
			Title:       "SLA 超时风险待处理",
			Content:     "工单 T20260601001 首响剩余不足 30 分钟，请尽快安排客服跟进。",
			Status:      "unread",
			Priority:    "high",
			ActionPath:  "/ticket/sla",
			ActionLabel: "查看 SLA 看板",
		},
		{
			ID:          "notification-admin-analysis-ready",
			UserID:      "u-admin",
			MerchantID:  "merchant-1",
			ShopID:      "shop-1",
			BizType:     "analysis_report",
			BizID:       "report-1",
			Channel:     "in_app",
			Category:    "business",
			Title:       "AI 分析报告已生成",
			Content:     "京营家居旗舰店 6 月经营分析已完成，可进入报告中心查看结论与行动建议。",
			Status:      "unread",
			Priority:    "normal",
			ActionPath:  "/data/knowledge/list",
			ActionLabel: "查看知识与报告",
		},
		{
			ID:          "notification-admin-announcement",
			UserID:      "u-admin",
			Channel:     "in_app",
			Category:    "announcement",
			BizType:     "system_announcement",
			BizID:       "announcement-202606",
			Title:       "平台发布通知",
			Content:     "通知模板与消息中心已切换为业务版组件，后续请统一在系统消息模块维护模板。",
			Status:      "read",
			Priority:    "normal",
			ActionPath:  "/system/notification",
			ActionLabel: "查看通知模板",
			ReadAt:      &readAt,
		},
		{
			ID:          "notification-ai-engineer-workflow",
			UserID:      "u-ai-engineer",
			Channel:     "in_app",
			Category:    "todo",
			BizType:     "workflow_run",
			BizID:       "run-1",
			Title:       "工作流运行失败待排查",
			Content:     "月度经营计划工作流最新一次运行失败，请查看运行日志定位节点异常。",
			Status:      "unread",
			Priority:    "high",
			ActionPath:  "/workflow/run-log",
			ActionLabel: "查看运行日志",
		},
		{
			ID:          "notification-finance-billing",
			UserID:      "u-finance",
			MerchantID:  "merchant-2",
			ShopID:      "shop-2",
			Channel:     "in_app",
			Category:    "business",
			BizType:     "billing_notice",
			BizID:       "billing-202606",
			Title:       "账单核对提醒",
			Content:     "优选美妆 6 月 AI 账单待复核，结算成本已接近预算上限。",
			Status:      "unread",
			Priority:    "normal",
			ActionPath:  "/billing/ledger",
			ActionLabel: "查看账单明细",
		},
	}

	for _, item := range defaults {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM notifications WHERE id = ?`, item.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			_, err := tx.Exec(`UPDATE notifications
				SET user_id = ?, merchant_id = ?, shop_id = ?, biz_type = ?, biz_id = ?, channel = ?, category = ?, title = ?, content = ?, status = ?, priority = ?, action_path = ?, action_label = ?, read_at = ?
				WHERE id = ?`,
				item.UserID, item.MerchantID, item.ShopID, item.BizType, item.BizID, item.Channel, item.Category, item.Title, item.Content,
				item.Status, item.Priority, item.ActionPath, item.ActionLabel, item.ReadAt, item.ID)
			if err != nil {
				return err
			}
			continue
		}
		_, err := tx.Exec(`INSERT INTO notifications (id, user_id, merchant_id, shop_id, biz_type, biz_id, channel, category, title, content, status, priority, action_path, action_label, created_at, read_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.UserID, item.MerchantID, item.ShopID, item.BizType, item.BizID, item.Channel, item.Category, item.Title, item.Content,
			item.Status, item.Priority, item.ActionPath, item.ActionLabel, now, item.ReadAt)
		if err != nil {
			return err
		}
	}
	return nil
}
