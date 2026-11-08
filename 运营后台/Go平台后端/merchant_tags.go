package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

type merchantTagItem struct {
	ID            string   `json:"id"`
	TagCode       string   `json:"tagCode"`
	TagName       string   `json:"tagName"`
	TagGroup      string   `json:"tagGroup"`
	Color         string   `json:"color"`
	Description   string   `json:"description"`
	UserIDs       []string `json:"userIds"`
	UserNames     []string `json:"userNames"`
	MerchantIDs   []string `json:"merchantIds"`
	MerchantNames []string `json:"merchantNames"`
	UsageCount    int      `json:"usageCount"`
	IsActive      bool     `json:"isActive"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type merchantTagListFilter struct {
	Keyword  string
	TagGroup string
	IsActive string
}

func normalizeMerchantTagCode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "_")
	return value
}

func normalizeMerchantTagGroup(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "_")
	return fallbackText(value, "custom")
}

func normalizeMerchantTagColor(value string) string {
	return fallbackText(strings.TrimSpace(value), "arcoblue")
}

func splitMerchantTagCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	items := strings.Split(value, ",")
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func normalizeMerchantTagUserIDs(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func (a *app) listMerchantTags(filter merchantTagListFilter) ([]merchantTagItem, error) {
	query := `SELECT
		t.id, t.tag_code, t.tag_name, t.tag_group, t.color, t.description, t.is_active, t.created_at, t.updated_at,
		COUNT(DISTINCT b.user_id) AS usage_count,
		COALESCE(GROUP_CONCAT(DISTINCT b.user_id ORDER BY b.user_id SEPARATOR ','), '') AS user_ids,
		COALESCE(GROUP_CONCAT(DISTINCT COALESCE(NULLIF(u.display_name, ''), NULLIF(u.merchant_name, ''), u.username) ORDER BY COALESCE(NULLIF(u.display_name, ''), NULLIF(u.merchant_name, ''), u.username) SEPARATOR ','), '') AS user_names,
		COALESCE(GROUP_CONCAT(DISTINCT COALESCE(NULLIF(u.merchant_name, ''), m.merchant_name) ORDER BY COALESCE(NULLIF(u.merchant_name, ''), m.merchant_name) SEPARATOR ','), '') AS merchant_names
		FROM merchant_tags t
		LEFT JOIN merchant_tag_bindings b ON b.tag_id = t.id
		LEFT JOIN merchant_users u ON u.id = b.user_id
		LEFT JOIN merchants m ON m.id = b.merchant_id
		WHERE 1 = 1`
	args := make([]interface{}, 0, 4)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		query += ` AND (t.tag_code LIKE ? OR t.tag_name LIKE ? OR t.description LIKE ?)`
		likeKeyword := "%" + keyword + "%"
		args = append(args, likeKeyword, likeKeyword, likeKeyword)
	}
	if tagGroup := normalizeMerchantTagGroup(filter.TagGroup); strings.TrimSpace(filter.TagGroup) != "" {
		query += ` AND t.tag_group = ?`
		args = append(args, tagGroup)
	}
	switch strings.TrimSpace(filter.IsActive) {
	case "true", "1":
		query += ` AND t.is_active = 1`
	case "false", "0":
		query += ` AND t.is_active = 0`
	}
	query += ` GROUP BY t.id, t.tag_code, t.tag_name, t.tag_group, t.color, t.description, t.is_active, t.created_at, t.updated_at
		ORDER BY t.is_active DESC, t.updated_at DESC, t.tag_code ASC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]merchantTagItem, 0)
	for rows.Next() {
		var (
			item          merchantTagItem
			isActive      int
			createdAt     time.Time
			updatedAt     time.Time
			userIDs       string
			userNames     string
			merchantNames string
		)
		if err := rows.Scan(
			&item.ID,
			&item.TagCode,
			&item.TagName,
			&item.TagGroup,
			&item.Color,
			&item.Description,
			&isActive,
			&createdAt,
			&updatedAt,
			&item.UsageCount,
			&userIDs,
			&userNames,
			&merchantNames,
		); err != nil {
			return nil, err
		}
		item.IsActive = isActive == 1
		item.UserIDs = splitMerchantTagCSV(userIDs)
		item.UserNames = splitMerchantTagCSV(userNames)
		item.MerchantIDs = append([]string{}, item.UserIDs...)
		item.MerchantNames = splitMerchantTagCSV(merchantNames)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) getMerchantTagByID(id string) (*merchantTagItem, error) {
	rows, err := a.listMerchantTags(merchantTagListFilter{})
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, nil
}

func validateMerchantTagPayload(payload merchantTagItem) merchantTagItem {
	payload.TagCode = normalizeMerchantTagCode(payload.TagCode)
	payload.TagName = strings.TrimSpace(payload.TagName)
	payload.TagGroup = normalizeMerchantTagGroup(payload.TagGroup)
	payload.Color = normalizeMerchantTagColor(payload.Color)
	payload.Description = strings.TrimSpace(payload.Description)
	if len(payload.UserIDs) == 0 && len(payload.MerchantIDs) > 0 {
		payload.UserIDs = append([]string{}, payload.MerchantIDs...)
	}
	payload.UserIDs = normalizeMerchantTagUserIDs(payload.UserIDs)
	payload.MerchantIDs = append([]string{}, payload.UserIDs...)
	return payload
}

func ensureMerchantUserIDsExistTx(tx *sql.Tx, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	args := make([]interface{}, 0, len(userIDs))
	for _, item := range userIDs {
		args = append(args, item)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(userIDs)), ",")
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM merchant_users WHERE id IN (`+placeholders+`)`, args...).Scan(&count); err != nil {
		return err
	}
	if count != len(userIDs) {
		return errors.New("contains invalid userIds")
	}
	return nil
}

func buildMerchantMapByUserIDsTx(tx *sql.Tx, userIDs []string) (map[string]string, error) {
	if len(userIDs) == 0 {
		return map[string]string{}, nil
	}
	args := make([]interface{}, 0, len(userIDs))
	for _, item := range userIDs {
		args = append(args, item)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(userIDs)), ",")
	rows, err := tx.Query(`SELECT id, merchant_id FROM merchant_users WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]string, len(userIDs))
	for rows.Next() {
		var userID string
		var merchantID string
		if err := rows.Scan(&userID, &merchantID); err != nil {
			return nil, err
		}
		result[userID] = merchantID
	}
	return result, rows.Err()
}

func replaceMerchantTagBindingsTx(tx *sql.Tx, tagID string, userIDs []string, now time.Time) error {
	if _, err := tx.Exec(`DELETE FROM merchant_tag_bindings WHERE tag_id = ?`, tagID); err != nil {
		return err
	}
	userMerchantMap, err := buildMerchantMapByUserIDsTx(tx, userIDs)
	if err != nil {
		return err
	}
	type merchantTagBindingSeed struct {
		merchantID string
		userID     string
	}
	bindings := make([]merchantTagBindingSeed, 0, len(userIDs))
	seenMerchantIDs := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		userID = strings.TrimSpace(userID)
		if userID == "" {
			continue
		}
		merchantID := strings.TrimSpace(userMerchantMap[userID])
		if merchantID == "" {
			continue
		}
		if _, exists := seenMerchantIDs[merchantID]; exists {
			continue
		}
		seenMerchantIDs[merchantID] = struct{}{}
		bindings = append(bindings, merchantTagBindingSeed{
			merchantID: merchantID,
			userID:     userID,
		})
	}
	for _, binding := range bindings {
		id, err := randomToken(10)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO merchant_tag_bindings (id, tag_id, merchant_id, user_id, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				merchant_id = VALUES(merchant_id),
				user_id = VALUES(user_id),
				created_at = VALUES(created_at)`,
			"merchant-tag-bind-"+id, tagID, binding.merchantID, binding.userID, now); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) createMerchantTag(payload merchantTagItem) (*merchantTagItem, error) {
	item := validateMerchantTagPayload(payload)
	if item.TagCode == "" || item.TagName == "" {
		return nil, errors.New("tagCode and tagName are required")
	}
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "merchant-tag-" + id

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureMerchantUserIDsExistTx(tx, item.UserIDs); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO merchant_tags (id, tag_code, tag_name, tag_group, color, description, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.TagCode, item.TagName, item.TagGroup, item.Color, item.Description, boolToInt(item.IsActive), now, now); err != nil {
		return nil, err
	}
	if err := replaceMerchantTagBindingsTx(tx, item.ID, item.UserIDs, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getMerchantTagByID(item.ID)
}

func (a *app) updateMerchantTag(id string, payload merchantTagItem) (*merchantTagItem, error) {
	item := validateMerchantTagPayload(payload)
	if item.TagCode == "" || item.TagName == "" {
		return nil, errors.New("tagCode and tagName are required")
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureMerchantUserIDsExistTx(tx, item.UserIDs); err != nil {
		return nil, err
	}
	result, err := tx.Exec(`UPDATE merchant_tags
		SET tag_code = ?, tag_name = ?, tag_group = ?, color = ?, description = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.TagCode, item.TagName, item.TagGroup, item.Color, item.Description, boolToInt(item.IsActive), now, id)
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
	if err := replaceMerchantTagBindingsTx(tx, id, item.UserIDs, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getMerchantTagByID(id)
}

func (a *app) handleAdminMerchantTags(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listMerchantTags(merchantTagListFilter{
			Keyword:  strings.TrimSpace(r.URL.Query().Get("keyword")),
			TagGroup: strings.TrimSpace(r.URL.Query().Get("tagGroup")),
			IsActive: strings.TrimSpace(r.URL.Query().Get("isActive")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant tags", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload merchantTagItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createMerchantTag(payload)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "merchant.tag.create", "merchant_tag", item.ID, "创建商户标签",
			auditDetailMap("tagCode", item.TagCode, "tagGroup", item.TagGroup, "usageCount", item.UsageCount, "isActive", item.IsActive))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminMerchantTagRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/merchant-tags/"), "/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "merchant tag route not found", 40404)
		return
	}
	var payload merchantTagItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateMerchantTag(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "merchant tag not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "merchant.tag.update", "merchant_tag", item.ID, "更新商户标签",
		auditDetailMap("tagCode", item.TagCode, "tagGroup", item.TagGroup, "usageCount", item.UsageCount, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func ensureMerchantTagSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []merchantTagItem{
		{
			ID:          "merchant-tag-home-furnishing",
			TagCode:     "home_furnishing_core",
			TagName:     "家居重点商户",
			TagGroup:    "industry",
			Color:       "arcoblue",
			Description: "用于标记家居行业核心商户，便于运营分群和工作流策略分层。",
			UserIDs:     []string{"merchant-user-1"},
			IsActive:    true,
		},
		{
			ID:          "merchant-tag-beauty-growth",
			TagCode:     "beauty_growth",
			TagName:     "美妆增长观察",
			TagGroup:    "operation",
			Color:       "purple",
			Description: "用于标记近期重点跟进的美妆商户，便于观察预算、工单与数据上传稳定性。",
			UserIDs:     []string{"merchant-user-2"},
			IsActive:    true,
		},
		{
			ID:          "merchant-tag-vip-service",
			TagCode:     "vip_service",
			TagName:     "重点服务保障",
			TagGroup:    "service_level",
			Color:       "orange",
			Description: "用于标记需要重点客服与专项运营保障的商户。",
			UserIDs:     []string{"merchant-user-1", "merchant-user-2"},
			IsActive:    true,
		},
	}
	for _, seed := range defaults {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM merchant_tags WHERE id = ?`, seed.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			if _, err := tx.Exec(`UPDATE merchant_tags
				SET tag_code = ?, tag_name = ?, tag_group = ?, color = ?, description = ?, is_active = ?, updated_at = ?
				WHERE id = ?`,
				seed.TagCode, seed.TagName, seed.TagGroup, seed.Color, seed.Description, boolToInt(seed.IsActive), now, seed.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO merchant_tags (id, tag_code, tag_name, tag_group, color, description, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				seed.ID, seed.TagCode, seed.TagName, seed.TagGroup, seed.Color, seed.Description, boolToInt(seed.IsActive), now, now); err != nil {
				return err
			}
		}
		if err := replaceMerchantTagBindingsTx(tx, seed.ID, seed.UserIDs, now); err != nil {
			return err
		}
	}
	return nil
}
