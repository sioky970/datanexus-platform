package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

type trainingSampleItem struct {
	ID                  string   `json:"id"`
	SampleCode          string   `json:"sampleCode"`
	BizModule           string   `json:"bizModule"`
	IndustryCode        string   `json:"industryCode"`
	MerchantScopeType   string   `json:"merchantScopeType"`
	MerchantScopeID     string   `json:"merchantScopeId"`
	MerchantScopeName   string   `json:"merchantScopeName"`
	InputJSON           string   `json:"inputJson"`
	ExpectedOutputJSON  string   `json:"expectedOutputJson"`
	ReferenceOutputJSON string   `json:"referenceOutputJson"`
	Labels              []string `json:"labels"`
	QualityScore        int      `json:"qualityScore"`
	SensitivityLevel    string   `json:"sensitivityLevel"`
	TrainableFlag       bool     `json:"trainableFlag"`
	ReviewStatus        string   `json:"reviewStatus"`
	ReviewComment       string   `json:"reviewComment"`
	SourceType          string   `json:"sourceType"`
	SourceRef           string   `json:"sourceRef"`
	VersionNo           int      `json:"versionNo"`
	CreatedBy           string   `json:"createdBy"`
	ReviewCount         int      `json:"reviewCount"`
	CreatedAt           string   `json:"createdAt"`
	UpdatedAt           string   `json:"updatedAt"`
}

type trainingSampleListFilter struct {
	Keyword       string
	BizModule     string
	IndustryCode  string
	MerchantID    string
	ReviewStatus  string
	TrainableFlag string
	Sensitivity   string
}

type trainingSampleReviewPayload struct {
	ReviewStatus  string `json:"reviewStatus"`
	ReviewComment string `json:"reviewComment"`
	QualityScore  int    `json:"qualityScore"`
}

func normalizeTrainingSampleScopeType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "global", "industry", "merchant":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "global"
	}
}

func normalizeTrainingSampleReviewStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "pending", "approved", "rejected", "needs_revision":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "pending"
	}
}

func normalizeTrainingSampleSensitivity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "medium"
	}
}

func normalizeTrainingSamplePayload(payload trainingSampleItem) trainingSampleItem {
	payload.SampleCode = strings.TrimSpace(payload.SampleCode)
	payload.BizModule = strings.TrimSpace(payload.BizModule)
	payload.IndustryCode = strings.ToLower(strings.TrimSpace(payload.IndustryCode))
	payload.MerchantScopeType = normalizeTrainingSampleScopeType(payload.MerchantScopeType)
	payload.MerchantScopeID = strings.TrimSpace(payload.MerchantScopeID)
	payload.InputJSON = strings.TrimSpace(payload.InputJSON)
	payload.ExpectedOutputJSON = strings.TrimSpace(payload.ExpectedOutputJSON)
	payload.ReferenceOutputJSON = strings.TrimSpace(payload.ReferenceOutputJSON)
	payload.Labels = normalizeStringList(payload.Labels)
	if payload.QualityScore < 0 {
		payload.QualityScore = 0
	}
	if payload.QualityScore > 100 {
		payload.QualityScore = 100
	}
	payload.SensitivityLevel = normalizeTrainingSampleSensitivity(payload.SensitivityLevel)
	payload.ReviewStatus = normalizeTrainingSampleReviewStatus(payload.ReviewStatus)
	payload.ReviewComment = strings.TrimSpace(payload.ReviewComment)
	payload.SourceType = strings.ToLower(strings.TrimSpace(payload.SourceType))
	if payload.SourceType == "" {
		payload.SourceType = "manual"
	}
	payload.SourceRef = strings.TrimSpace(payload.SourceRef)
	if payload.VersionNo <= 0 {
		payload.VersionNo = 1
	}
	switch payload.MerchantScopeType {
	case "global":
		payload.MerchantScopeID = ""
		payload.IndustryCode = ""
	case "industry":
		payload.MerchantScopeID = ""
	case "merchant":
		if payload.IndustryCode == "" {
			payload.IndustryCode = "general"
		}
	}
	return payload
}

func ensureTrainingSampleScopeTx(tx *sql.Tx, payload trainingSampleItem) error {
	switch payload.MerchantScopeType {
	case "global":
		return nil
	case "industry":
		if payload.IndustryCode == "" {
			return errors.New("industryCode is required for industry scope")
		}
		return nil
	case "merchant":
		if payload.MerchantScopeID == "" {
			return errors.New("merchantScopeId is required for merchant scope")
		}
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM merchants WHERE id = ?`, payload.MerchantScopeID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return errors.New("merchantScopeId is invalid")
		}
		return nil
	default:
		return errors.New("invalid merchantScopeType")
	}
}

func replaceSampleLabelsTx(tx *sql.Tx, sampleID string, labels []string, now time.Time) error {
	if _, err := tx.Exec(`DELETE FROM sample_labels WHERE sample_id = ?`, sampleID); err != nil {
		return err
	}
	for index, label := range normalizeStringList(labels) {
		randomID, err := randomToken(10)
		if err != nil {
			return err
		}
		labelCode := strings.ToLower(strings.ReplaceAll(label, " ", "_"))
		if labelCode == "" {
			labelCode = "label_" + strings.ReplaceAll(sampleID, "-", "_")
		}
		if _, err := tx.Exec(`INSERT INTO sample_labels (id, sample_id, label_type, label_code, label_name, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			"sample-label-"+randomID, sampleID, "business", labelCode+"_"+string(rune(index+97)), label, now); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) listTrainingSamples(filter trainingSampleListFilter) ([]trainingSampleItem, error) {
	query := `SELECT
		s.id, s.sample_code, s.biz_module, s.industry_code, s.merchant_scope_type, s.merchant_scope_id,
		s.input_json, s.expected_output_json, s.reference_output_json, s.quality_score, s.sensitivity_level,
		s.trainable_flag, s.review_status, s.review_comment, s.source_type, s.source_ref, s.version_no,
		s.created_by, s.created_at, s.updated_at, COALESCE(MAX(m.merchant_name), ''), COUNT(DISTINCT sr.id),
		COALESCE(GROUP_CONCAT(DISTINCT sl.label_name ORDER BY sl.label_name SEPARATOR '||'), '')
	FROM training_samples s
	LEFT JOIN merchants m ON s.merchant_scope_type = 'merchant' AND s.merchant_scope_id = m.id
	LEFT JOIN sample_reviews sr ON sr.sample_id = s.id
	LEFT JOIN sample_labels sl ON sl.sample_id = s.id
	WHERE 1 = 1`
	args := make([]interface{}, 0, 8)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		likeKeyword := "%" + keyword + "%"
		query += ` AND (s.sample_code LIKE ? OR s.biz_module LIKE ? OR s.input_json LIKE ? OR s.expected_output_json LIKE ? OR s.source_ref LIKE ?)`
		args = append(args, likeKeyword, likeKeyword, likeKeyword, likeKeyword, likeKeyword)
	}
	if bizModule := strings.TrimSpace(filter.BizModule); bizModule != "" {
		query += ` AND s.biz_module = ?`
		args = append(args, bizModule)
	}
	if industryCode := strings.ToLower(strings.TrimSpace(filter.IndustryCode)); industryCode != "" {
		query += ` AND s.industry_code = ?`
		args = append(args, industryCode)
	}
	if merchantID := strings.TrimSpace(filter.MerchantID); merchantID != "" {
		query += ` AND s.merchant_scope_type = 'merchant' AND s.merchant_scope_id = ?`
		args = append(args, merchantID)
	}
	if reviewStatus := strings.TrimSpace(filter.ReviewStatus); reviewStatus != "" {
		query += ` AND s.review_status = ?`
		args = append(args, normalizeTrainingSampleReviewStatus(reviewStatus))
	}
	switch strings.TrimSpace(filter.TrainableFlag) {
	case "true", "1":
		query += ` AND s.trainable_flag = 1`
	case "false", "0":
		query += ` AND s.trainable_flag = 0`
	}
	if sensitivity := strings.TrimSpace(filter.Sensitivity); sensitivity != "" {
		query += ` AND s.sensitivity_level = ?`
		args = append(args, normalizeTrainingSampleSensitivity(sensitivity))
	}
	query += ` GROUP BY s.id, s.sample_code, s.biz_module, s.industry_code, s.merchant_scope_type, s.merchant_scope_id,
		s.input_json, s.expected_output_json, s.reference_output_json, s.quality_score, s.sensitivity_level, s.trainable_flag,
		s.review_status, s.review_comment, s.source_type, s.source_ref, s.version_no, s.created_by, s.created_at, s.updated_at
		ORDER BY s.updated_at DESC, s.sample_code ASC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]trainingSampleItem, 0)
	for rows.Next() {
		var (
			item          trainingSampleItem
			trainableFlag int
			createdAt     time.Time
			updatedAt     time.Time
			merchantName  string
			reviewCount   int
			labelsJoined  string
		)
		if err := rows.Scan(
			&item.ID,
			&item.SampleCode,
			&item.BizModule,
			&item.IndustryCode,
			&item.MerchantScopeType,
			&item.MerchantScopeID,
			&item.InputJSON,
			&item.ExpectedOutputJSON,
			&item.ReferenceOutputJSON,
			&item.QualityScore,
			&item.SensitivityLevel,
			&trainableFlag,
			&item.ReviewStatus,
			&item.ReviewComment,
			&item.SourceType,
			&item.SourceRef,
			&item.VersionNo,
			&item.CreatedBy,
			&createdAt,
			&updatedAt,
			&merchantName,
			&reviewCount,
			&labelsJoined,
		); err != nil {
			return nil, err
		}
		item.TrainableFlag = trainableFlag == 1
		item.Labels = normalizeStringList(strings.Split(strings.TrimSpace(labelsJoined), "||"))
		item.ReviewCount = reviewCount
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		switch item.MerchantScopeType {
		case "global":
			item.MerchantScopeName = "平台全局"
		case "industry":
			item.MerchantScopeName = fallbackText(item.IndustryCode, "行业样本")
		case "merchant":
			item.MerchantScopeName = fallbackText(merchantName, item.MerchantScopeID)
		default:
			item.MerchantScopeName = "-"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) getTrainingSampleByID(id string) (*trainingSampleItem, error) {
	items, err := a.listTrainingSamples(trainingSampleListFilter{})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, nil
}

func (a *app) createTrainingSample(payload trainingSampleItem, createdBy string) (*trainingSampleItem, error) {
	item := normalizeTrainingSamplePayload(payload)
	if item.SampleCode == "" || item.BizModule == "" || item.InputJSON == "" || item.ExpectedOutputJSON == "" {
		return nil, errors.New("sampleCode, bizModule, inputJson and expectedOutputJson are required")
	}
	now := time.Now().UTC()
	randomID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "training-sample-" + randomID
	item.CreatedBy = createdBy
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureTrainingSampleScopeTx(tx, item); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO training_samples (
		id, sample_code, biz_module, industry_code, merchant_scope_type, merchant_scope_id, input_json,
		expected_output_json, reference_output_json, quality_score, sensitivity_level, trainable_flag,
		review_status, review_comment, source_type, source_ref, version_no, created_by, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.SampleCode, item.BizModule, item.IndustryCode, item.MerchantScopeType, item.MerchantScopeID, item.InputJSON,
		item.ExpectedOutputJSON, item.ReferenceOutputJSON, item.QualityScore, item.SensitivityLevel, boolToInt(item.TrainableFlag),
		item.ReviewStatus, item.ReviewComment, item.SourceType, item.SourceRef, item.VersionNo, item.CreatedBy, now, now); err != nil {
		return nil, err
	}
	if err := replaceSampleLabelsTx(tx, item.ID, item.Labels, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getTrainingSampleByID(item.ID)
}

func (a *app) updateTrainingSample(id string, payload trainingSampleItem) (*trainingSampleItem, error) {
	item := normalizeTrainingSamplePayload(payload)
	if item.SampleCode == "" || item.BizModule == "" || item.InputJSON == "" || item.ExpectedOutputJSON == "" {
		return nil, errors.New("sampleCode, bizModule, inputJson and expectedOutputJson are required")
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureTrainingSampleScopeTx(tx, item); err != nil {
		return nil, err
	}
	result, err := tx.Exec(`UPDATE training_samples
		SET sample_code = ?, biz_module = ?, industry_code = ?, merchant_scope_type = ?, merchant_scope_id = ?,
			input_json = ?, expected_output_json = ?, reference_output_json = ?, quality_score = ?, sensitivity_level = ?,
			trainable_flag = ?, review_status = ?, review_comment = ?, source_type = ?, source_ref = ?, version_no = ?, updated_at = ?
		WHERE id = ?`,
		item.SampleCode, item.BizModule, item.IndustryCode, item.MerchantScopeType, item.MerchantScopeID,
		item.InputJSON, item.ExpectedOutputJSON, item.ReferenceOutputJSON, item.QualityScore, item.SensitivityLevel,
		boolToInt(item.TrainableFlag), item.ReviewStatus, item.ReviewComment, item.SourceType, item.SourceRef, item.VersionNo, now, id)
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
	if err := replaceSampleLabelsTx(tx, id, item.Labels, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getTrainingSampleByID(id)
}

func (a *app) reviewTrainingSample(id string, payload trainingSampleReviewPayload, reviewer string) (*trainingSampleItem, error) {
	status := normalizeTrainingSampleReviewStatus(payload.ReviewStatus)
	comment := strings.TrimSpace(payload.ReviewComment)
	score := payload.QualityScore
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE training_samples
		SET review_status = ?, review_comment = ?, quality_score = ?, updated_at = ?
		WHERE id = ?`, status, comment, score, now, id)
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
	randomID, err := randomToken(10)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO sample_reviews (id, sample_id, reviewer_id, review_status, review_comment, quality_score, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"sample-review-"+randomID, id, reviewer, status, comment, score, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getTrainingSampleByID(id)
}

func (a *app) handleAdminTrainingSamples(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listTrainingSamples(trainingSampleListFilter{
			Keyword:       strings.TrimSpace(r.URL.Query().Get("keyword")),
			BizModule:     strings.TrimSpace(r.URL.Query().Get("bizModule")),
			IndustryCode:  strings.TrimSpace(r.URL.Query().Get("industryCode")),
			MerchantID:    strings.TrimSpace(r.URL.Query().Get("merchantId")),
			ReviewStatus:  strings.TrimSpace(r.URL.Query().Get("reviewStatus")),
			TrainableFlag: strings.TrimSpace(r.URL.Query().Get("trainableFlag")),
			Sensitivity:   strings.TrimSpace(r.URL.Query().Get("sensitivityLevel")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load training samples", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload trainingSampleItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createTrainingSample(payload, fallbackText(user.Name, user.Username))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "training.sample.create", "training_sample", item.ID, "创建训练样本",
			auditDetailMap("sampleCode", item.SampleCode, "bizModule", item.BizModule, "scopeType", item.MerchantScopeType, "qualityScore", item.QualityScore, "reviewStatus", item.ReviewStatus))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminTrainingSampleRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/training-samples/"), "/")
	if path == "" {
		writeError(w, http.StatusNotFound, "training sample route not found", 40404)
		return
	}
	parts := strings.Split(path, "/")
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var payload trainingSampleItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.updateTrainingSample(id, payload)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "training sample not found", 40404)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "training.sample.update", "training_sample", item.ID, "更新训练样本",
			auditDetailMap("sampleCode", item.SampleCode, "qualityScore", item.QualityScore, "reviewStatus", item.ReviewStatus, "trainableFlag", item.TrainableFlag))
		writeSuccess(w, item)
		return
	}
	if len(parts) == 2 && parts[1] == "review" && r.Method == http.MethodPost {
		var payload trainingSampleReviewPayload
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.reviewTrainingSample(id, payload, fallbackText(user.Name, user.Username))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "training sample not found", 40404)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "training.sample.review", "training_sample", item.ID, "审核训练样本",
			auditDetailMap("sampleCode", item.SampleCode, "qualityScore", item.QualityScore, "reviewStatus", item.ReviewStatus))
		writeSuccess(w, item)
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
}

func ensureTrainingSampleSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []trainingSampleItem{
		{
			ID:                  "training-sample-report-home-weekly",
			SampleCode:          "sample_home_weekly_report_001",
			BizModule:           "report",
			IndustryCode:        "home",
			MerchantScopeType:   "merchant",
			MerchantScopeID:     "merchant-1",
			InputJSON:           `{"reportType":"weekly","shopId":"shop-1","metrics":{"traffic":12500,"conversionRate":2.8,"adCost":4200,"refundRate":1.6}}`,
			ExpectedOutputJSON:  `{"summary":"近 7 天家居店铺流量回升，但广告消耗增速高于成交增速，建议优先压缩低转化投放词。","actions":["复核近 7 天低 ROI 广告词包","检查高退款 SKU 的详情页承诺文案"]}`,
			ReferenceOutputJSON: `{"reference":"人工复盘结论：重点优化广告成本和退款率。","confidence":"high"}`,
			Labels:              []string{"店铺分析", "高质量", "已人工校正"},
			QualityScore:        92,
			SensitivityLevel:    "medium",
			TrainableFlag:       true,
			ReviewStatus:        "approved",
			ReviewComment:       "可作为家居行业周报训练样本。",
			SourceType:          "analysis_report",
			SourceRef:           "report/home/weekly/2026-06-01",
			VersionNo:           2,
			CreatedBy:           "系统种子",
		},
		{
			ID:                  "training-sample-ticket-delivery",
			SampleCode:          "sample_ticket_delivery_002",
			BizModule:           "ticket",
			IndustryCode:        "general",
			MerchantScopeType:   "global",
			InputJSON:           `{"ticketType":"logistics","content":"用户反馈包裹延迟且客服回复慢，希望尽快给出处理时限。","channel":"in_app"}`,
			ExpectedOutputJSON:  `{"reply":"已收到您的反馈，当前正在核查物流节点，预计 30 分钟内同步最新进展。","nextStep":"通知履约同学确认异常节点并补充预计送达时间。"}`,
			ReferenceOutputJSON: `{"reference":"历史优质工单闭环回复模板","owner":"客服质检"} `,
			Labels:              []string{"工单诊断", "物流", "高质量"},
			QualityScore:        86,
			SensitivityLevel:    "high",
			TrainableFlag:       false,
			ReviewStatus:        "needs_revision",
			ReviewComment:       "需补充脱敏后再进入训练。",
			SourceType:          "ticket_resolution",
			SourceRef:           "ticket/closed/logistics-template",
			VersionNo:           1,
			CreatedBy:           "系统种子",
		},
		{
			ID:                  "training-sample-workflow-beauty",
			SampleCode:          "sample_workflow_beauty_003",
			BizModule:           "workflow",
			IndustryCode:        "beauty",
			MerchantScopeType:   "industry",
			InputJSON:           `{"workflowCode":"monthly-plan","industry":"beauty","inputs":{"campaignCost":5600,"gmv":31800,"topIssue":"收藏加购高但支付转化低"}}`,
			ExpectedOutputJSON:  `{"plan":"先检查大促预热人群的落地页承接，再优化高点击低支付素材。","checkpoints":["核对高点击素材对应落地页","追加收藏加购人群二次触达"]}`,
			ReferenceOutputJSON: `{"reference":"行业专项工作流专家评审结论","round":"2026Q2"}`,
			Labels:              []string{"行业分析", "美妆", "工作流"},
			QualityScore:        88,
			SensitivityLevel:    "low",
			TrainableFlag:       true,
			ReviewStatus:        "pending",
			ReviewComment:       "待行业运营复核。",
			SourceType:          "workflow_run",
			SourceRef:           "workflow/monthly-plan/beauty/baseline",
			VersionNo:           1,
			CreatedBy:           "系统种子",
		},
	}

	for _, seed := range defaults {
		item := normalizeTrainingSamplePayload(seed)
		exists, err := recordExistsTx(tx, "training_samples", item.ID)
		if err != nil {
			return err
		}
		if exists {
			if _, err := tx.Exec(`UPDATE training_samples
				SET sample_code = ?, biz_module = ?, industry_code = ?, merchant_scope_type = ?, merchant_scope_id = ?,
					input_json = ?, expected_output_json = ?, reference_output_json = ?, quality_score = ?, sensitivity_level = ?,
					trainable_flag = ?, review_status = ?, review_comment = ?, source_type = ?, source_ref = ?, version_no = ?, created_by = ?, updated_at = ?
				WHERE id = ?`,
				item.SampleCode, item.BizModule, item.IndustryCode, item.MerchantScopeType, item.MerchantScopeID,
				item.InputJSON, item.ExpectedOutputJSON, item.ReferenceOutputJSON, item.QualityScore, item.SensitivityLevel,
				boolToInt(item.TrainableFlag), item.ReviewStatus, item.ReviewComment, item.SourceType, item.SourceRef, item.VersionNo, item.CreatedBy, now, item.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO training_samples (
				id, sample_code, biz_module, industry_code, merchant_scope_type, merchant_scope_id, input_json,
				expected_output_json, reference_output_json, quality_score, sensitivity_level, trainable_flag,
				review_status, review_comment, source_type, source_ref, version_no, created_by, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.SampleCode, item.BizModule, item.IndustryCode, item.MerchantScopeType, item.MerchantScopeID, item.InputJSON,
				item.ExpectedOutputJSON, item.ReferenceOutputJSON, item.QualityScore, item.SensitivityLevel, boolToInt(item.TrainableFlag),
				item.ReviewStatus, item.ReviewComment, item.SourceType, item.SourceRef, item.VersionNo, item.CreatedBy, now, now); err != nil {
				return err
			}
		}
		if err := replaceSampleLabelsTx(tx, item.ID, item.Labels, now); err != nil {
			return err
		}
	}

	reviewSeeds := []trainingSampleReviewPayload{
		{ReviewStatus: "approved", ReviewComment: "种子审核通过，可纳入训练基线。", QualityScore: 92},
		{ReviewStatus: "needs_revision", ReviewComment: "需补充脱敏后再使用。", QualityScore: 86},
	}
	reviewTargets := []string{"training-sample-report-home-weekly", "training-sample-ticket-delivery"}
	for index, targetID := range reviewTargets {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM sample_reviews WHERE sample_id = ?`, targetID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		randomID, err := randomToken(10)
		if err != nil {
			return err
		}
		review := reviewSeeds[index]
		if _, err := tx.Exec(`INSERT INTO sample_reviews (id, sample_id, reviewer_id, review_status, review_comment, quality_score, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			"sample-review-"+randomID, targetID, "系统审核", normalizeTrainingSampleReviewStatus(review.ReviewStatus), strings.TrimSpace(review.ReviewComment), review.QualityScore, now); err != nil {
			return err
		}
	}
	return nil
}
