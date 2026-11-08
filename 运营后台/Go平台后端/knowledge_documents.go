package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

type knowledgeDocumentItem struct {
	ID           string   `json:"id"`
	ScopeType    string   `json:"scopeType"`
	ScopeID      string   `json:"scopeId"`
	ScopeName    string   `json:"scopeName"`
	IndustryCode string   `json:"industryCode"`
	Title        string   `json:"title"`
	Content      string   `json:"content"`
	Tags         []string `json:"tags"`
	SourceType   string   `json:"sourceType"`
	SourceRef    string   `json:"sourceRef"`
	VersionNo    int      `json:"versionNo"`
	TrustLevel   string   `json:"trustLevel"`
	Visibility   string   `json:"visibility"`
	IsActive     bool     `json:"isActive"`
	ChunkCount   int      `json:"chunkCount"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
}

type knowledgeDocumentListFilter struct {
	Keyword      string
	ScopeType    string
	IndustryCode string
	MerchantID   string
	IsActive     string
}

type knowledgeChunkSeed struct {
	Content    string
	TokenCount int
	Keywords   []string
}

func normalizeKnowledgeScopeType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "global", "industry", "merchant":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "global"
	}
}

func normalizeKnowledgeIndustryCode(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeKnowledgeSourceType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "manual"
	}
	return value
}

func normalizeKnowledgeTrustLevel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high", "medium", "low":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "medium"
	}
}

func normalizeKnowledgeVisibility(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "public", "internal", "merchant":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "internal"
	}
}

func normalizeStringList(items []string) []string {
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
	sort.Strings(result)
	return result
}

func parseJSONStringArray(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	var result []string
	if err := json.Unmarshal([]byte(value), &result); err != nil {
		return []string{}
	}
	return normalizeStringList(result)
}

func mustJSONStringArray(items []string) string {
	encoded, _ := json.Marshal(normalizeStringList(items))
	return string(encoded)
}

func estimateTokenCount(text string) int {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	fields := strings.Fields(trimmed)
	if len(fields) > 0 {
		return len(fields)
	}
	runes := []rune(trimmed)
	return len(runes)
}

func deriveKnowledgeChunks(content string, tags []string) []knowledgeChunkSeed {
	segments := strings.Split(content, "\n\n")
	chunks := make([]knowledgeChunkSeed, 0, len(segments))
	for _, segment := range segments {
		trimmed := strings.TrimSpace(segment)
		if trimmed == "" {
			continue
		}
		chunks = append(chunks, knowledgeChunkSeed{
			Content:    trimmed,
			TokenCount: estimateTokenCount(trimmed),
			Keywords:   normalizeStringList(tags),
		})
	}
	if len(chunks) == 0 {
		trimmed := strings.TrimSpace(content)
		if trimmed != "" {
			chunks = append(chunks, knowledgeChunkSeed{
				Content:    trimmed,
				TokenCount: estimateTokenCount(trimmed),
				Keywords:   normalizeStringList(tags),
			})
		}
	}
	return chunks
}

func normalizeKnowledgePayload(payload knowledgeDocumentItem) knowledgeDocumentItem {
	payload.ScopeType = normalizeKnowledgeScopeType(payload.ScopeType)
	payload.ScopeID = strings.TrimSpace(payload.ScopeID)
	payload.IndustryCode = normalizeKnowledgeIndustryCode(payload.IndustryCode)
	payload.Title = strings.TrimSpace(payload.Title)
	payload.Content = strings.TrimSpace(payload.Content)
	payload.Tags = normalizeStringList(payload.Tags)
	payload.SourceType = normalizeKnowledgeSourceType(payload.SourceType)
	payload.SourceRef = strings.TrimSpace(payload.SourceRef)
	if payload.VersionNo <= 0 {
		payload.VersionNo = 1
	}
	payload.TrustLevel = normalizeKnowledgeTrustLevel(payload.TrustLevel)
	payload.Visibility = normalizeKnowledgeVisibility(payload.Visibility)
	switch payload.ScopeType {
	case "global":
		payload.ScopeID = ""
		payload.IndustryCode = ""
	case "industry":
		payload.ScopeID = ""
	case "merchant":
		payload.Visibility = "merchant"
	}
	return payload
}

func (a *app) listKnowledgeDocuments(filter knowledgeDocumentListFilter) ([]knowledgeDocumentItem, error) {
	query := `SELECT
		d.id, d.scope_type, d.scope_id, d.industry_code, d.title, d.content, d.tags_json,
		d.source_type, d.source_ref, d.version_no, d.trust_level, d.visibility, d.is_active,
		d.created_at, d.updated_at, COUNT(c.id) AS chunk_count, COALESCE(MAX(m.merchant_name), '') AS scope_name
	FROM knowledge_documents d
	LEFT JOIN knowledge_chunks c ON c.knowledge_id = d.id
	LEFT JOIN merchants m ON d.scope_type = 'merchant' AND d.scope_id = m.id
	WHERE 1 = 1`
	args := make([]interface{}, 0, 6)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		query += ` AND (d.title LIKE ? OR d.content LIKE ? OR d.source_ref LIKE ? OR d.tags_json LIKE ?)`
		likeKeyword := "%" + keyword + "%"
		args = append(args, likeKeyword, likeKeyword, likeKeyword, likeKeyword)
	}
	if scopeType := strings.TrimSpace(filter.ScopeType); scopeType != "" {
		query += ` AND d.scope_type = ?`
		args = append(args, normalizeKnowledgeScopeType(scopeType))
	}
	if industryCode := normalizeKnowledgeIndustryCode(filter.IndustryCode); strings.TrimSpace(filter.IndustryCode) != "" {
		query += ` AND d.industry_code = ?`
		args = append(args, industryCode)
	}
	if merchantID := strings.TrimSpace(filter.MerchantID); merchantID != "" {
		query += ` AND d.scope_type = 'merchant' AND d.scope_id = ?`
		args = append(args, merchantID)
	}
	switch strings.TrimSpace(filter.IsActive) {
	case "true", "1":
		query += ` AND d.is_active = 1`
	case "false", "0":
		query += ` AND d.is_active = 0`
	}
	query += ` GROUP BY d.id, d.scope_type, d.scope_id, d.industry_code, d.title, d.content, d.tags_json,
		d.source_type, d.source_ref, d.version_no, d.trust_level, d.visibility, d.is_active, d.created_at, d.updated_at
		ORDER BY d.is_active DESC, d.updated_at DESC, d.title ASC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]knowledgeDocumentItem, 0)
	for rows.Next() {
		var (
			item        knowledgeDocumentItem
			tagsJSON    string
			isActive    int
			createdAt   time.Time
			updatedAt   time.Time
			chunkCount  int
			merchantRef string
		)
		if err := rows.Scan(
			&item.ID,
			&item.ScopeType,
			&item.ScopeID,
			&item.IndustryCode,
			&item.Title,
			&item.Content,
			&tagsJSON,
			&item.SourceType,
			&item.SourceRef,
			&item.VersionNo,
			&item.TrustLevel,
			&item.Visibility,
			&isActive,
			&createdAt,
			&updatedAt,
			&chunkCount,
			&merchantRef,
		); err != nil {
			return nil, err
		}
		item.Tags = parseJSONStringArray(tagsJSON)
		item.IsActive = isActive == 1
		item.ChunkCount = chunkCount
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		switch item.ScopeType {
		case "global":
			item.ScopeName = "平台全局"
		case "industry":
			item.ScopeName = fallbackText(item.IndustryCode, "行业知识")
		case "merchant":
			item.ScopeName = fallbackText(merchantRef, item.ScopeID)
		default:
			item.ScopeName = "-"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) getKnowledgeDocumentByID(id string) (*knowledgeDocumentItem, error) {
	rows, err := a.listKnowledgeDocuments(knowledgeDocumentListFilter{})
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

func ensureKnowledgeScopeTx(tx *sql.Tx, payload knowledgeDocumentItem) error {
	switch payload.ScopeType {
	case "global":
		return nil
	case "industry":
		if payload.IndustryCode == "" {
			return errors.New("industryCode is required for industry scope")
		}
		return nil
	case "merchant":
		if payload.ScopeID == "" {
			return errors.New("scopeId is required for merchant scope")
		}
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM merchants WHERE id = ?`, payload.ScopeID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return errors.New("merchant scopeId is invalid")
		}
		return nil
	default:
		return errors.New("invalid scopeType")
	}
}

func replaceKnowledgeChunksTx(tx *sql.Tx, knowledgeID string, chunks []knowledgeChunkSeed, now time.Time) error {
	if _, err := tx.Exec(`DELETE FROM knowledge_chunks WHERE knowledge_id = ?`, knowledgeID); err != nil {
		return err
	}
	for index, chunk := range chunks {
		randomID, err := randomToken(10)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO knowledge_chunks (id, knowledge_id, chunk_index, content_chunk, token_count, keywords_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			"knowledge-chunk-"+randomID, knowledgeID, index+1, chunk.Content, chunk.TokenCount, mustJSONStringArray(chunk.Keywords), now); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) createKnowledgeDocument(payload knowledgeDocumentItem) (*knowledgeDocumentItem, error) {
	item := normalizeKnowledgePayload(payload)
	if item.Title == "" || item.Content == "" {
		return nil, errors.New("title and content are required")
	}
	now := time.Now().UTC()
	randomID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "knowledge-doc-" + randomID
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureKnowledgeScopeTx(tx, item); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO knowledge_documents (
		id, scope_type, scope_id, industry_code, title, content, tags_json, source_type, source_ref,
		version_no, trust_level, visibility, is_active, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ScopeType, item.ScopeID, item.IndustryCode, item.Title, item.Content, mustJSONStringArray(item.Tags), item.SourceType, item.SourceRef,
		item.VersionNo, item.TrustLevel, item.Visibility, boolToInt(item.IsActive), now, now); err != nil {
		return nil, err
	}
	if err := replaceKnowledgeChunksTx(tx, item.ID, deriveKnowledgeChunks(item.Content, item.Tags), now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getKnowledgeDocumentByID(item.ID)
}

func (a *app) updateKnowledgeDocument(id string, payload knowledgeDocumentItem) (*knowledgeDocumentItem, error) {
	item := normalizeKnowledgePayload(payload)
	if item.Title == "" || item.Content == "" {
		return nil, errors.New("title and content are required")
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureKnowledgeScopeTx(tx, item); err != nil {
		return nil, err
	}
	result, err := tx.Exec(`UPDATE knowledge_documents
		SET scope_type = ?, scope_id = ?, industry_code = ?, title = ?, content = ?, tags_json = ?, source_type = ?, source_ref = ?,
			version_no = ?, trust_level = ?, visibility = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.ScopeType, item.ScopeID, item.IndustryCode, item.Title, item.Content, mustJSONStringArray(item.Tags), item.SourceType, item.SourceRef,
		item.VersionNo, item.TrustLevel, item.Visibility, boolToInt(item.IsActive), now, id)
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
	if err := replaceKnowledgeChunksTx(tx, id, deriveKnowledgeChunks(item.Content, item.Tags), now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getKnowledgeDocumentByID(id)
}

func (a *app) handleAdminKnowledgeDocuments(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listKnowledgeDocuments(knowledgeDocumentListFilter{
			Keyword:      strings.TrimSpace(r.URL.Query().Get("keyword")),
			ScopeType:    strings.TrimSpace(r.URL.Query().Get("scopeType")),
			IndustryCode: strings.TrimSpace(r.URL.Query().Get("industryCode")),
			MerchantID:   strings.TrimSpace(r.URL.Query().Get("merchantId")),
			IsActive:     strings.TrimSpace(r.URL.Query().Get("isActive")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load knowledge documents", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload knowledgeDocumentItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createKnowledgeDocument(payload)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "knowledge.document.create", "knowledge_document", item.ID, "创建知识文档",
			auditDetailMap("scopeType", item.ScopeType, "scopeId", item.ScopeID, "industryCode", item.IndustryCode, "title", item.Title, "chunkCount", item.ChunkCount))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminKnowledgeDocumentRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/knowledge-documents/"), "/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "knowledge document route not found", 40404)
		return
	}
	var payload knowledgeDocumentItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateKnowledgeDocument(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "knowledge document not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "knowledge.document.update", "knowledge_document", item.ID, "更新知识文档",
		auditDetailMap("scopeType", item.ScopeType, "scopeId", item.ScopeID, "industryCode", item.IndustryCode, "title", item.Title, "chunkCount", item.ChunkCount, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func ensureKnowledgeDocumentSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []knowledgeDocumentItem{
		{
			ID:         "knowledge-doc-platform-operating-sop",
			ScopeType:  "global",
			Title:      "京东运营周度复盘 SOP",
			Content:    "每周至少复盘流量、转化率、广告消耗和客服工单四项核心指标。\n\n若广告成本连续 7 天高于订单毛利率阈值，应立即触发预算告警并回看素材与投放词包。\n\n当客服工单集中出现物流或破损问题时，需要同步检查店铺履约链路和商品详情页承诺文案。",
			Tags:       []string{"京东运营", "复盘", "SOP"},
			SourceType: "platform_rule",
			SourceRef:  "运营手册/周度复盘",
			VersionNo:  3,
			TrustLevel: "high",
			Visibility: "internal",
			IsActive:   true,
		},
		{
			ID:           "knowledge-doc-industry-beauty-promo",
			ScopeType:    "industry",
			IndustryCode: "beauty",
			Title:        "美妆行业大促预热经验",
			Content:      "大促预热期建议在活动前 7 至 10 天完成主推 SKU 的内容素材预埋，并通过收藏加购人群进行分层触达。\n\n预热投放要优先保住高点击素材的持续曝光，避免在活动前夕频繁换图导致学习期重置。",
			Tags:         []string{"美妆", "大促", "投放"},
			SourceType:   "industry_research",
			SourceRef:    "行业知识/beauty/campaign",
			VersionNo:    2,
			TrustLevel:   "medium",
			Visibility:   "public",
			IsActive:     true,
		},
		{
			ID:         "knowledge-doc-merchant-1-service",
			ScopeType:  "merchant",
			ScopeID:    "merchant-1",
			Title:      "家居核心商户售后偏好",
			Content:    "该商户优先接受站内信与工单双通道提醒，涉及物流延误问题时要求 30 分钟内给出首轮解释。\n\n在生成 AI 回复建议时，需要避免使用过度承诺的赔付文案，优先引用商户既有售后模板。",
			Tags:       []string{"商户私有", "售后", "回复策略"},
			SourceType: "merchant_note",
			SourceRef:  "merchant-1/service-handbook",
			VersionNo:  1,
			TrustLevel: "high",
			Visibility: "merchant",
			IsActive:   true,
		},
	}

	for _, item := range defaults {
		normalized := normalizeKnowledgePayload(item)
		exists, err := recordExistsTx(tx, "knowledge_documents", normalized.ID)
		if err != nil {
			return err
		}
		if exists {
			if _, err := tx.Exec(`UPDATE knowledge_documents
				SET scope_type = ?, scope_id = ?, industry_code = ?, title = ?, content = ?, tags_json = ?, source_type = ?, source_ref = ?,
					version_no = ?, trust_level = ?, visibility = ?, is_active = ?, updated_at = ?
				WHERE id = ?`,
				normalized.ScopeType, normalized.ScopeID, normalized.IndustryCode, normalized.Title, normalized.Content, mustJSONStringArray(normalized.Tags), normalized.SourceType, normalized.SourceRef,
				normalized.VersionNo, normalized.TrustLevel, normalized.Visibility, boolToInt(normalized.IsActive), now, normalized.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO knowledge_documents (
				id, scope_type, scope_id, industry_code, title, content, tags_json, source_type, source_ref,
				version_no, trust_level, visibility, is_active, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				normalized.ID, normalized.ScopeType, normalized.ScopeID, normalized.IndustryCode, normalized.Title, normalized.Content, mustJSONStringArray(normalized.Tags), normalized.SourceType, normalized.SourceRef,
				normalized.VersionNo, normalized.TrustLevel, normalized.Visibility, boolToInt(normalized.IsActive), now, now); err != nil {
				return err
			}
		}
		if err := replaceKnowledgeChunksTx(tx, normalized.ID, deriveKnowledgeChunks(normalized.Content, normalized.Tags), now); err != nil {
			return err
		}
	}
	return nil
}
