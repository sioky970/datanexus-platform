package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

type evaluationSetItem struct {
	ID                   string   `json:"id"`
	SetCode              string   `json:"setCode"`
	SetName              string   `json:"setName"`
	BizModule            string   `json:"bizModule"`
	IndustryCode         string   `json:"industryCode"`
	Description          string   `json:"description"`
	Status               string   `json:"status"`
	SampleIDs            []string `json:"sampleIds"`
	SampleCodes          []string `json:"sampleCodes"`
	SampleCount          int      `json:"sampleCount"`
	TrainableSampleCount int      `json:"trainableSampleCount"`
	AverageQuality       string   `json:"averageQuality"`
	LatestRunID          string   `json:"latestRunId"`
	LatestRunStatus      string   `json:"latestRunStatus"`
	LatestRunScore       float64  `json:"latestRunScore"`
	LatestRunFinishedAt  string   `json:"latestRunFinishedAt"`
	CreatedBy            string   `json:"createdBy"`
	CreatedAt            string   `json:"createdAt"`
	UpdatedAt            string   `json:"updatedAt"`
}

type evaluationSetListFilter struct {
	Keyword      string
	BizModule    string
	IndustryCode string
	Status       string
}

type evaluationRunItem struct {
	ID                string  `json:"id"`
	TargetType        string  `json:"targetType"`
	TargetRef         string  `json:"targetRef"`
	EvaluationSetID   string  `json:"evaluationSetId"`
	EvaluationSetName string  `json:"evaluationSetName"`
	Status            string  `json:"status"`
	OverallScore      float64 `json:"overallScore"`
	PassCount         int     `json:"passCount"`
	SampleCount       int     `json:"sampleCount"`
	PromptTokens      int     `json:"promptTokens"`
	CompletionTokens  int     `json:"completionTokens"`
	TotalCost         string  `json:"totalCost"`
	StartedAt         string  `json:"startedAt"`
	FinishedAt        string  `json:"finishedAt"`
	CreatedBy         string  `json:"createdBy"`
	CreatedAt         string  `json:"createdAt"`
}

type evaluationRunResultItem struct {
	ID               string  `json:"id"`
	EvaluationRunID  string  `json:"evaluationRunId"`
	SampleID         string  `json:"sampleId"`
	SampleCode       string  `json:"sampleCode"`
	ActualOutputJSON string  `json:"actualOutputJson"`
	ErrorMessage     string  `json:"errorMessage"`
	OverallScore     float64 `json:"overallScore"`
	AccuracyScore    float64 `json:"accuracyScore"`
	ConsistencyScore float64 `json:"consistencyScore"`
	Passed           bool    `json:"passed"`
	PromptTokens     int     `json:"promptTokens"`
	CompletionTokens int     `json:"completionTokens"`
	TotalCost        string  `json:"totalCost"`
	CreatedAt        string  `json:"createdAt"`
}

type evaluationSetPayload struct {
	SetCode      string   `json:"setCode"`
	SetName      string   `json:"setName"`
	BizModule    string   `json:"bizModule"`
	IndustryCode string   `json:"industryCode"`
	Description  string   `json:"description"`
	Status       string   `json:"status"`
	SampleIDs    []string `json:"sampleIds"`
}

type evaluationRunCreatePayload struct {
	TargetType      string `json:"targetType"`
	TargetRef       string `json:"targetRef"`
	EvaluationSetID string `json:"evaluationSetId"`
}

type evaluationRunScoreSummary struct {
	OverallScore     float64 `json:"overallScore"`
	AccuracyScore    float64 `json:"accuracyScore"`
	ConsistencyScore float64 `json:"consistencyScore"`
	PassCount        int     `json:"passCount"`
	SampleCount      int     `json:"sampleCount"`
}

type evaluationRunCostSummary struct {
	PromptTokens     int    `json:"promptTokens"`
	CompletionTokens int    `json:"completionTokens"`
	TotalCost        string `json:"totalCost"`
}

type evaluationSampleRecord struct {
	ID                  string
	SampleCode          string
	InputJSON           string
	ExpectedOutputJSON  string
	ReferenceOutputJSON string
	QualityScore        int
	ReviewStatus        string
	TrainableFlag       bool
}

type evaluationSetSampleStat struct {
	SampleIDs            []string
	SampleCodes          []string
	SampleCount          int
	TrainableSampleCount int
	AverageQuality       string
}

type evaluationLatestRunMeta struct {
	RunID      string
	Status     string
	Overall    float64
	FinishedAt string
}

type evaluationRunComputation struct {
	Results     []evaluationRunResultItem
	ScoreJSON   string
	CostJSON    string
	Overall     float64
	PassCount   int
	SampleCount int
}

func normalizeEvaluationSetStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "draft", "active", "archived":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "active"
	}
}

func normalizeEvaluationTargetType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "workflow_version", "model_preset", "prompt_template", "release_guard":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "workflow_version"
	}
}

func normalizeEvaluationSetPayload(payload evaluationSetPayload) evaluationSetPayload {
	payload.SetCode = strings.TrimSpace(payload.SetCode)
	payload.SetName = strings.TrimSpace(payload.SetName)
	payload.BizModule = strings.TrimSpace(payload.BizModule)
	payload.IndustryCode = strings.ToLower(strings.TrimSpace(payload.IndustryCode))
	payload.Description = strings.TrimSpace(payload.Description)
	payload.Status = normalizeEvaluationSetStatus(payload.Status)
	payload.SampleIDs = normalizeStringList(payload.SampleIDs)
	return payload
}

func normalizeEvaluationRunPayload(payload evaluationRunCreatePayload) evaluationRunCreatePayload {
	payload.TargetType = normalizeEvaluationTargetType(payload.TargetType)
	payload.TargetRef = strings.TrimSpace(payload.TargetRef)
	payload.EvaluationSetID = strings.TrimSpace(payload.EvaluationSetID)
	return payload
}

func roundOneDecimal(value float64) float64 {
	return math.Round(value*10) / 10
}

func clampScore(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return roundOneDecimal(value)
}

func formatDecimalCost(value float64) string {
	return fmt.Sprintf("%.4f", value)
}

func parseEvaluationScoreJSON(value string) evaluationRunScoreSummary {
	if strings.TrimSpace(value) == "" {
		return evaluationRunScoreSummary{}
	}
	var result evaluationRunScoreSummary
	if err := json.Unmarshal([]byte(value), &result); err != nil {
		return evaluationRunScoreSummary{}
	}
	return result
}

func parseEvaluationCostJSON(value string) evaluationRunCostSummary {
	if strings.TrimSpace(value) == "" {
		return evaluationRunCostSummary{}
	}
	var result evaluationRunCostSummary
	if err := json.Unmarshal([]byte(value), &result); err != nil {
		return evaluationRunCostSummary{}
	}
	return result
}

func mustJSON(value interface{}) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func buildEvaluationRunComputation(samples []evaluationSampleRecord) evaluationRunComputation {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	results := make([]evaluationRunResultItem, 0, len(samples))
	var totalOverall float64
	var totalAccuracy float64
	var totalConsistency float64
	var totalPromptTokens int
	var totalCompletionTokens int
	passCount := 0

	for _, sample := range samples {
		accuracy := float64(sample.QualityScore)
		switch sample.ReviewStatus {
		case "pending":
			accuracy -= 8
		case "needs_revision":
			accuracy -= 15
		case "rejected":
			accuracy -= 25
		}
		consistency := float64(sample.QualityScore)
		if sample.TrainableFlag {
			consistency -= 4
		} else {
			consistency -= 12
		}
		if sample.ReviewStatus == "pending" {
			consistency -= 4
		}
		accuracy = clampScore(accuracy)
		consistency = clampScore(consistency)
		overall := clampScore(accuracy*0.65 + consistency*0.35)
		passed := overall >= 80
		if passed {
			passCount++
		}

		actualOutput := strings.TrimSpace(sample.ReferenceOutputJSON)
		if actualOutput == "" {
			actualOutput = strings.TrimSpace(sample.ExpectedOutputJSON)
		}

		promptTokens := estimateTokenCount(sample.InputJSON)
		completionTokens := estimateTokenCount(actualOutput)
		totalCost := float64(promptTokens+completionTokens) * 0.00002

		costSummary := evaluationRunCostSummary{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalCost:        formatDecimalCost(totalCost),
		}

		results = append(results, evaluationRunResultItem{
			SampleID:         sample.ID,
			SampleCode:       sample.SampleCode,
			ActualOutputJSON: actualOutput,
			ErrorMessage:     "",
			OverallScore:     overall,
			AccuracyScore:    accuracy,
			ConsistencyScore: consistency,
			Passed:           passed,
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalCost:        costSummary.TotalCost,
			CreatedAt:        now,
		})

		totalOverall += overall
		totalAccuracy += accuracy
		totalConsistency += consistency
		totalPromptTokens += promptTokens
		totalCompletionTokens += completionTokens
	}

	sampleCount := len(samples)
	scoreSummary := evaluationRunScoreSummary{
		PassCount:   passCount,
		SampleCount: sampleCount,
	}
	costSummary := evaluationRunCostSummary{
		PromptTokens:     totalPromptTokens,
		CompletionTokens: totalCompletionTokens,
		TotalCost:        formatDecimalCost(float64(totalPromptTokens+totalCompletionTokens) * 0.00002),
	}
	if sampleCount > 0 {
		scoreSummary.OverallScore = roundOneDecimal(totalOverall / float64(sampleCount))
		scoreSummary.AccuracyScore = roundOneDecimal(totalAccuracy / float64(sampleCount))
		scoreSummary.ConsistencyScore = roundOneDecimal(totalConsistency / float64(sampleCount))
	}
	return evaluationRunComputation{
		Results:     results,
		ScoreJSON:   mustJSON(scoreSummary),
		CostJSON:    mustJSON(costSummary),
		Overall:     scoreSummary.OverallScore,
		PassCount:   passCount,
		SampleCount: sampleCount,
	}
}

func queryEvaluationSetSampleStats(tx *sql.Tx, setIDs []string) (map[string]evaluationSetSampleStat, error) {
	result := make(map[string]evaluationSetSampleStat)
	if len(setIDs) == 0 {
		return result, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(setIDs)), ",")
	args := make([]interface{}, 0, len(setIDs))
	for _, id := range setIDs {
		args = append(args, id)
	}
	rows, err := tx.Query(`
		SELECT si.evaluation_set_id, si.sample_id, si.sort_order, ts.sample_code, ts.quality_score, ts.trainable_flag
		FROM evaluation_set_items si
		LEFT JOIN training_samples ts ON ts.id = si.sample_id
		WHERE si.evaluation_set_id IN (`+placeholders+`)
		ORDER BY si.evaluation_set_id ASC, si.sort_order ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type qualityBucket struct {
		total int
		count int
	}
	qualityMap := make(map[string]qualityBucket)
	for rows.Next() {
		var (
			setID         string
			sampleID      string
			sortOrder     int
			sampleCode    string
			qualityScore  int
			trainableFlag int
		)
		if err := rows.Scan(&setID, &sampleID, &sortOrder, &sampleCode, &qualityScore, &trainableFlag); err != nil {
			return nil, err
		}
		item := result[setID]
		item.SampleIDs = append(item.SampleIDs, sampleID)
		if sampleCode != "" {
			item.SampleCodes = append(item.SampleCodes, sampleCode)
		}
		item.SampleCount++
		if trainableFlag == 1 {
			item.TrainableSampleCount++
		}
		result[setID] = item
		bucket := qualityMap[setID]
		bucket.total += qualityScore
		bucket.count++
		qualityMap[setID] = bucket
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for setID, item := range result {
		bucket := qualityMap[setID]
		if bucket.count > 0 {
			item.AverageQuality = fmt.Sprintf("%.1f", float64(bucket.total)/float64(bucket.count))
		} else {
			item.AverageQuality = "0.0"
		}
		result[setID] = item
	}
	return result, nil
}

func queryLatestEvaluationRuns(tx *sql.Tx, setIDs []string) (map[string]evaluationLatestRunMeta, error) {
	result := make(map[string]evaluationLatestRunMeta)
	if len(setIDs) == 0 {
		return result, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(setIDs)), ",")
	args := make([]interface{}, 0, len(setIDs))
	for _, id := range setIDs {
		args = append(args, id)
	}
	rows, err := tx.Query(`
		SELECT id, evaluation_set_id, status, score_json, finished_at
		FROM evaluation_runs
		WHERE evaluation_set_id IN (`+placeholders+`)
		ORDER BY created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			runID     string
			setID     string
			status    string
			scoreJSON string
			finished  sql.NullTime
		)
		if err := rows.Scan(&runID, &setID, &status, &scoreJSON, &finished); err != nil {
			return nil, err
		}
		if _, exists := result[setID]; exists {
			continue
		}
		summary := parseEvaluationScoreJSON(scoreJSON)
		item := evaluationLatestRunMeta{
			RunID:      runID,
			Status:     status,
			Overall:    summary.OverallScore,
			FinishedAt: "",
		}
		if finished.Valid {
			item.FinishedAt = finished.Time.UTC().Format("2006-01-02 15:04:05")
		}
		result[setID] = item
	}
	return result, rows.Err()
}

func (a *app) listEvaluationRuns(limit int) ([]evaluationRunItem, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := a.db.Query(`
		SELECT r.id, r.target_type, r.target_ref, r.evaluation_set_id, COALESCE(s.set_name, ''), r.status, r.score_json, r.cost_json,
			r.started_at, r.finished_at, r.created_by, r.created_at
		FROM evaluation_runs r
		LEFT JOIN evaluation_sets s ON s.id = r.evaluation_set_id
		ORDER BY r.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvaluationRuns(rows)
}

func scanEvaluationRuns(rows *sql.Rows) ([]evaluationRunItem, error) {
	items := make([]evaluationRunItem, 0)
	for rows.Next() {
		var (
			item      evaluationRunItem
			scoreJSON string
			costJSON  string
			startedAt time.Time
			finished  sql.NullTime
			createdAt time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.TargetType,
			&item.TargetRef,
			&item.EvaluationSetID,
			&item.EvaluationSetName,
			&item.Status,
			&scoreJSON,
			&costJSON,
			&startedAt,
			&finished,
			&item.CreatedBy,
			&createdAt,
		); err != nil {
			return nil, err
		}
		score := parseEvaluationScoreJSON(scoreJSON)
		cost := parseEvaluationCostJSON(costJSON)
		item.OverallScore = score.OverallScore
		item.PassCount = score.PassCount
		item.SampleCount = score.SampleCount
		item.PromptTokens = cost.PromptTokens
		item.CompletionTokens = cost.CompletionTokens
		item.TotalCost = cost.TotalCost
		item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
		if finished.Valid {
			item.FinishedAt = finished.Time.UTC().Format("2006-01-02 15:04:05")
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listEvaluationSets(filter evaluationSetListFilter) ([]evaluationSetItem, []evaluationRunItem, error) {
	query := `SELECT id, set_code, set_name, biz_module, industry_code, description, status, created_by, created_at, updated_at
		FROM evaluation_sets WHERE 1 = 1`
	args := make([]interface{}, 0, 4)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		likeKeyword := "%" + keyword + "%"
		query += ` AND (set_code LIKE ? OR set_name LIKE ? OR description LIKE ?)`
		args = append(args, likeKeyword, likeKeyword, likeKeyword)
	}
	if bizModule := strings.TrimSpace(filter.BizModule); bizModule != "" {
		query += ` AND biz_module = ?`
		args = append(args, bizModule)
	}
	if industryCode := strings.ToLower(strings.TrimSpace(filter.IndustryCode)); industryCode != "" {
		query += ` AND industry_code = ?`
		args = append(args, industryCode)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		query += ` AND status = ?`
		args = append(args, normalizeEvaluationSetStatus(status))
	}
	query += ` ORDER BY updated_at DESC, set_code ASC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	items := make([]evaluationSetItem, 0)
	setIDs := make([]string, 0)
	for rows.Next() {
		var (
			item      evaluationSetItem
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.SetCode,
			&item.SetName,
			&item.BizModule,
			&item.IndustryCode,
			&item.Description,
			&item.Status,
			&item.CreatedBy,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
		setIDs = append(setIDs, item.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	sampleStats, err := queryEvaluationSetSampleStats(tx, setIDs)
	if err != nil {
		return nil, nil, err
	}
	latestRunMap, err := queryLatestEvaluationRuns(tx, setIDs)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	for index, item := range items {
		if stat, ok := sampleStats[item.ID]; ok {
			item.SampleIDs = stat.SampleIDs
			item.SampleCodes = stat.SampleCodes
			item.SampleCount = stat.SampleCount
			item.TrainableSampleCount = stat.TrainableSampleCount
			item.AverageQuality = stat.AverageQuality
		} else {
			item.AverageQuality = "0.0"
		}
		if latest, ok := latestRunMap[item.ID]; ok {
			item.LatestRunID = latest.RunID
			item.LatestRunStatus = latest.Status
			item.LatestRunScore = latest.Overall
			item.LatestRunFinishedAt = latest.FinishedAt
		}
		items[index] = item
	}

	recentRuns, err := a.listEvaluationRuns(8)
	if err != nil {
		return nil, nil, err
	}
	return items, recentRuns, nil
}

func replaceEvaluationSetItemsTx(tx *sql.Tx, setID string, sampleIDs []string, now time.Time) error {
	if _, err := tx.Exec(`DELETE FROM evaluation_set_items WHERE evaluation_set_id = ?`, setID); err != nil {
		return err
	}
	for index, sampleID := range normalizeStringList(sampleIDs) {
		randomID, err := randomToken(10)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO evaluation_set_items (id, evaluation_set_id, sample_id, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?)`,
			"evaluation-set-item-"+randomID, setID, sampleID, index+1, now); err != nil {
			return err
		}
	}
	return nil
}

func ensureEvaluationSamplesExistTx(tx *sql.Tx, sampleIDs []string) error {
	if len(sampleIDs) == 0 {
		return errors.New("sampleIds are required")
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(sampleIDs)), ",")
	args := make([]interface{}, 0, len(sampleIDs))
	for _, id := range sampleIDs {
		args = append(args, id)
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM training_samples WHERE id IN (`+placeholders+`)`, args...).Scan(&count); err != nil {
		return err
	}
	if count != len(sampleIDs) {
		return errors.New("sampleIds contain invalid values")
	}
	return nil
}

func (a *app) createEvaluationSet(payload evaluationSetPayload, createdBy string) (*evaluationSetItem, error) {
	item := normalizeEvaluationSetPayload(payload)
	if item.SetCode == "" || item.SetName == "" || item.BizModule == "" {
		return nil, errors.New("setCode, setName and bizModule are required")
	}
	now := time.Now().UTC()
	randomID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	id := "evaluation-set-" + randomID
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := ensureEvaluationSamplesExistTx(tx, item.SampleIDs); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO evaluation_sets (
		id, set_code, set_name, biz_module, industry_code, description, status, created_by, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, item.SetCode, item.SetName, item.BizModule, item.IndustryCode, item.Description, item.Status, createdBy, now, now); err != nil {
		return nil, err
	}
	if err := replaceEvaluationSetItemsTx(tx, id, item.SampleIDs, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	sets, _, err := a.listEvaluationSets(evaluationSetListFilter{})
	if err != nil {
		return nil, err
	}
	for _, set := range sets {
		if set.ID == id {
			return &set, nil
		}
	}
	return nil, nil
}

func loadEvaluationSetSamplesTx(tx *sql.Tx, setID string) ([]evaluationSampleRecord, string, error) {
	rows, err := tx.Query(`
		SELECT ts.id, ts.sample_code, ts.input_json, ts.expected_output_json, ts.reference_output_json, ts.quality_score, ts.review_status, ts.trainable_flag, COALESCE(es.set_name, '')
		FROM evaluation_set_items esi
		INNER JOIN training_samples ts ON ts.id = esi.sample_id
		INNER JOIN evaluation_sets es ON es.id = esi.evaluation_set_id
		WHERE esi.evaluation_set_id = ?
		ORDER BY esi.sort_order ASC`, setID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	items := make([]evaluationSampleRecord, 0)
	setName := ""
	for rows.Next() {
		var (
			item           evaluationSampleRecord
			trainableFlag  int
			currentSetName string
		)
		if err := rows.Scan(
			&item.ID,
			&item.SampleCode,
			&item.InputJSON,
			&item.ExpectedOutputJSON,
			&item.ReferenceOutputJSON,
			&item.QualityScore,
			&item.ReviewStatus,
			&trainableFlag,
			&currentSetName,
		); err != nil {
			return nil, "", err
		}
		item.TrainableFlag = trainableFlag == 1
		items = append(items, item)
		setName = currentSetName
	}
	return items, setName, rows.Err()
}

func insertEvaluationRunTx(tx *sql.Tx, payload evaluationRunCreatePayload, createdBy string, now time.Time) (*evaluationRunItem, error) {
	normalized := normalizeEvaluationRunPayload(payload)
	if normalized.EvaluationSetID == "" || normalized.TargetRef == "" {
		return nil, errors.New("evaluationSetId and targetRef are required")
	}
	samples, setName, err := loadEvaluationSetSamplesTx(tx, normalized.EvaluationSetID)
	if err != nil {
		return nil, err
	}
	if len(samples) == 0 {
		return nil, errors.New("evaluation set has no samples")
	}
	computation := buildEvaluationRunComputation(samples)
	randomID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	runID := "evaluation-run-" + randomID
	if _, err := tx.Exec(`INSERT INTO evaluation_runs (
		id, target_type, target_ref, evaluation_set_id, status, score_json, cost_json, started_at, finished_at, created_by, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		runID, normalized.TargetType, normalized.TargetRef, normalized.EvaluationSetID, "completed", computation.ScoreJSON, computation.CostJSON, now, now, createdBy, now); err != nil {
		return nil, err
	}
	for index, result := range computation.Results {
		rowID, err := randomToken(10)
		if err != nil {
			return nil, err
		}
		result.ID = "evaluation-run-result-" + rowID
		result.EvaluationRunID = runID
		result.CreatedAt = now.UTC().Format("2006-01-02 15:04:05")
		scoreJSON := mustJSON(evaluationRunScoreSummary{
			OverallScore:     result.OverallScore,
			AccuracyScore:    result.AccuracyScore,
			ConsistencyScore: result.ConsistencyScore,
			PassCount:        boolToInt(result.Passed),
			SampleCount:      1,
		})
		costJSON := mustJSON(evaluationRunCostSummary{
			PromptTokens:     result.PromptTokens,
			CompletionTokens: result.CompletionTokens,
			TotalCost:        result.TotalCost,
		})
		if _, err := tx.Exec(`INSERT INTO evaluation_run_results (
			id, evaluation_run_id, sample_id, actual_output_json, score_json, cost_json, error_message, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			result.ID, runID, result.SampleID, result.ActualOutputJSON, scoreJSON, costJSON, result.ErrorMessage, now.Add(time.Duration(index)*time.Second)); err != nil {
			return nil, err
		}
	}
	cost := parseEvaluationCostJSON(computation.CostJSON)
	return &evaluationRunItem{
		ID:                runID,
		TargetType:        normalized.TargetType,
		TargetRef:         normalized.TargetRef,
		EvaluationSetID:   normalized.EvaluationSetID,
		EvaluationSetName: setName,
		Status:            "completed",
		OverallScore:      computation.Overall,
		PassCount:         computation.PassCount,
		SampleCount:       computation.SampleCount,
		PromptTokens:      cost.PromptTokens,
		CompletionTokens:  cost.CompletionTokens,
		TotalCost:         cost.TotalCost,
		StartedAt:         now.UTC().Format("2006-01-02 15:04:05"),
		FinishedAt:        now.UTC().Format("2006-01-02 15:04:05"),
		CreatedBy:         createdBy,
		CreatedAt:         now.UTC().Format("2006-01-02 15:04:05"),
	}, nil
}

func (a *app) createEvaluationRun(payload evaluationRunCreatePayload, createdBy string) (*evaluationRunItem, error) {
	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	item, err := insertEvaluationRunTx(tx, payload, createdBy, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func (a *app) getEvaluationRun(id string) (*evaluationRunItem, error) {
	rows, err := a.db.Query(`
		SELECT r.id, r.target_type, r.target_ref, r.evaluation_set_id, COALESCE(s.set_name, ''), r.status, r.score_json, r.cost_json,
			r.started_at, r.finished_at, r.created_by, r.created_at
		FROM evaluation_runs r
		LEFT JOIN evaluation_sets s ON s.id = r.evaluation_set_id
		WHERE r.id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanEvaluationRuns(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	return &items[0], nil
}

func (a *app) listEvaluationRunResults(runID string) ([]evaluationRunResultItem, error) {
	rows, err := a.db.Query(`
		SELECT rr.id, rr.evaluation_run_id, rr.sample_id, COALESCE(ts.sample_code, ''), rr.actual_output_json, rr.score_json, rr.cost_json, rr.error_message, rr.created_at
		FROM evaluation_run_results rr
		LEFT JOIN training_samples ts ON ts.id = rr.sample_id
		WHERE rr.evaluation_run_id = ?
		ORDER BY rr.created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]evaluationRunResultItem, 0)
	for rows.Next() {
		var (
			item      evaluationRunResultItem
			scoreJSON string
			costJSON  string
			createdAt time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.EvaluationRunID,
			&item.SampleID,
			&item.SampleCode,
			&item.ActualOutputJSON,
			&scoreJSON,
			&costJSON,
			&item.ErrorMessage,
			&createdAt,
		); err != nil {
			return nil, err
		}
		score := parseEvaluationScoreJSON(scoreJSON)
		cost := parseEvaluationCostJSON(costJSON)
		item.OverallScore = score.OverallScore
		item.AccuracyScore = score.AccuracyScore
		item.ConsistencyScore = score.ConsistencyScore
		item.Passed = score.PassCount > 0
		item.PromptTokens = cost.PromptTokens
		item.CompletionTokens = cost.CompletionTokens
		item.TotalCost = cost.TotalCost
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) handleAdminEvaluationSets(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, recentRuns, err := a.listEvaluationSets(evaluationSetListFilter{
			Keyword:      strings.TrimSpace(r.URL.Query().Get("keyword")),
			BizModule:    strings.TrimSpace(r.URL.Query().Get("bizModule")),
			IndustryCode: strings.TrimSpace(r.URL.Query().Get("industryCode")),
			Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load evaluation sets", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{
			"rows":       rows,
			"recentRuns": recentRuns,
		})
	case http.MethodPost:
		var payload evaluationSetPayload
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createEvaluationSet(payload, fallbackText(user.Name, user.Username))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "evaluation.set.create", "evaluation_set", item.ID, "创建评测集",
			auditDetailMap("setCode", item.SetCode, "bizModule", item.BizModule, "sampleCount", item.SampleCount, "status", item.Status))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminEvaluationRuns(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload evaluationRunCreatePayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.createEvaluationRun(payload, fallbackText(user.Name, user.Username))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "evaluation.run.create", "evaluation_run", item.ID, "发起评测运行",
		auditDetailMap("evaluationSetId", item.EvaluationSetID, "targetType", item.TargetType, "targetRef", item.TargetRef, "overallScore", item.OverallScore))
	writeSuccess(w, item)
}

func (a *app) handleAdminEvaluationRunRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/evaluation-runs/"), "/")
	if path == "" {
		writeError(w, http.StatusNotFound, "evaluation run route not found", 40404)
		return
	}
	parts := strings.Split(path, "/")
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		item, err := a.getEvaluationRun(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load evaluation run", 50001)
			return
		}
		if item == nil {
			writeError(w, http.StatusNotFound, "evaluation run not found", 40404)
			return
		}
		writeSuccess(w, item)
		return
	}
	if len(parts) == 2 && parts[1] == "results" && r.Method == http.MethodGet {
		rows, err := a.listEvaluationRunResults(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load evaluation run results", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
}

func ensureEvaluationSetSeedsTx(tx *sql.Tx, now time.Time) error {
	defaults := []evaluationSetPayload{
		{
			SetCode:      "eval_release_guard_core",
			SetName:      "核心发布回归集",
			BizModule:    "workflow",
			IndustryCode: "general",
			Description:  "用于发布前回归验证核心报告、工单和月度计划场景的稳定性。",
			Status:       "active",
			SampleIDs: []string{
				"training-sample-report-home-weekly",
				"training-sample-ticket-delivery",
				"training-sample-workflow-beauty",
			},
		},
		{
			SetCode:      "eval_beauty_industry_focus",
			SetName:      "美妆行业专项集",
			BizModule:    "workflow",
			IndustryCode: "beauty",
			Description:  "聚焦美妆行业分析和月度经营计划场景的专项评测。",
			Status:       "draft",
			SampleIDs: []string{
				"training-sample-workflow-beauty",
			},
		},
	}

	setIDByCode := make(map[string]string)
	for _, seed := range defaults {
		payload := normalizeEvaluationSetPayload(seed)
		var id string
		err := tx.QueryRow(`SELECT id FROM evaluation_sets WHERE set_code = ? LIMIT 1`, payload.SetCode).Scan(&id)
		if err == sql.ErrNoRows {
			randomID, tokenErr := randomToken(10)
			if tokenErr != nil {
				return tokenErr
			}
			id = "evaluation-set-" + randomID
			if _, err := tx.Exec(`INSERT INTO evaluation_sets (
				id, set_code, set_name, biz_module, industry_code, description, status, created_by, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, payload.SetCode, payload.SetName, payload.BizModule, payload.IndustryCode, payload.Description, payload.Status, "系统种子", now, now); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			if _, err := tx.Exec(`UPDATE evaluation_sets
				SET set_name = ?, biz_module = ?, industry_code = ?, description = ?, status = ?, updated_at = ?
				WHERE id = ?`,
				payload.SetName, payload.BizModule, payload.IndustryCode, payload.Description, payload.Status, now, id); err != nil {
				return err
			}
		}
		if err := ensureEvaluationSamplesExistTx(tx, payload.SampleIDs); err != nil {
			return err
		}
		if err := replaceEvaluationSetItemsTx(tx, id, payload.SampleIDs, now); err != nil {
			return err
		}
		setIDByCode[payload.SetCode] = id
	}

	var existingRunCount int
	coreSetID := setIDByCode["eval_release_guard_core"]
	if coreSetID != "" {
		if err := tx.QueryRow(`SELECT COUNT(*) FROM evaluation_runs WHERE evaluation_set_id = ?`, coreSetID).Scan(&existingRunCount); err != nil {
			return err
		}
		if existingRunCount == 0 {
			if _, err := insertEvaluationRunTx(tx, evaluationRunCreatePayload{
				TargetType:      "release_guard",
				TargetRef:       "workflow/monthly-plan/v2026.06.17",
				EvaluationSetID: coreSetID,
			}, "系统种子", now); err != nil {
				return err
			}
		}
	}
	return nil
}
