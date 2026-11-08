package dto

type APIResponse[T any] struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data,omitempty"`
}

type APIErrorResponse struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type DateRangeDTO struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type TextInputPayload struct {
	Text string `json:"text"`
}

type OperationDataUploadRequest struct {
	ShopID           string             `json:"shop_id"`
	UploadSourceType string             `json:"upload_source_type"`
	TextInputs       []TextInputPayload `json:"text_inputs,omitempty"`
	AssetIDs         []string           `json:"asset_ids,omitempty"`
	BizDateHint      string             `json:"biz_date_hint,omitempty"`
}

type DataQualityPromptDTO struct {
	PromptType    string `json:"prompt_type"`
	PromptLevel   string `json:"prompt_level"`
	PromptContent string `json:"prompt_content"`
}

type RecognizedItemDTO struct {
	ItemID           string   `json:"item_id"`
	DomainCode       string   `json:"domain_code,omitempty"`
	MetricCode       string   `json:"metric_code"`
	MetricTitle      string   `json:"metric_title"`
	BizDate          string   `json:"biz_date"`
	Value            string   `json:"value"`
	Unit             string   `json:"unit,omitempty"`
	SourceType       string   `json:"source_type"`
	SourceAssetID    *string  `json:"source_asset_id,omitempty"`
	ConfidenceScore  float64  `json:"confidence_score"`
	Inferred         bool     `json:"inferred"`
	NeedsUserConfirm bool     `json:"needs_user_confirm"`
	RawBlockIDs      []string `json:"raw_block_ids,omitempty"`
}

type OCREngineMetaDTO struct {
	EngineType    string `json:"engine_type"`
	EngineVersion string `json:"engine_version,omitempty"`
	Language      string `json:"language,omitempty"`
}

type OCRBoundingBoxDTO struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type OCRRawBlockDTO struct {
	BlockID        string            `json:"block_id"`
	Text           string            `json:"text"`
	Confidence     float64           `json:"confidence"`
	BBox           OCRBoundingBoxDTO `json:"bbox"`
	LineIndex      int               `json:"line_index,omitempty"`
	ParagraphIndex int               `json:"paragraph_index,omitempty"`
	AssetID        string            `json:"asset_id,omitempty"`
	Metadata       map[string]any    `json:"metadata,omitempty"`
}

type SubmitOCRResultRequest struct {
	Engine          OCREngineMetaDTO    `json:"engine"`
	RawBlocks       []OCRRawBlockDTO    `json:"raw_blocks,omitempty"`
	RecognizedItems []RecognizedItemDTO `json:"recognized_items,omitempty"`
}

type SubmitOCRResultResponse struct {
	UploadBatchID         string `json:"upload_batch_id"`
	Status                string `json:"status"`
	RecognizedRecordCount int    `json:"recognized_record_count"`
}

type OperationDataUploadResponse struct {
	UploadBatchID      string                 `json:"upload_batch_id"`
	Status             string                 `json:"status"`
	RecognizedSummary  map[string]any         `json:"recognized_summary,omitempty"`
	RecognizedItems    []RecognizedItemDTO    `json:"recognized_items"`
	DataQualityPrompts []DataQualityPromptDTO `json:"data_quality_prompts,omitempty"`
}

type ConfirmedItemPayload struct {
	ItemID     string `json:"item_id,omitempty"`
	MetricCode string `json:"metric_code"`
	BizDate    string `json:"biz_date"`
	Value      string `json:"value"`
	Unit       string `json:"unit,omitempty"`
}

type ManualAddedItemPayload struct {
	MetricCode  string `json:"metric_code"`
	MetricTitle string `json:"metric_title"`
	BizDate     string `json:"biz_date"`
	Value       string `json:"value"`
	Unit        string `json:"unit,omitempty"`
	SourceType  string `json:"source_type"`
}

type ConfirmUploadBatchRequest struct {
	ConfirmedItems   []ConfirmedItemPayload   `json:"confirmed_items,omitempty"`
	ModifiedItems    []ConfirmedItemPayload   `json:"modified_items,omitempty"`
	DeletedItemIDs   []string                 `json:"deleted_item_ids,omitempty"`
	ManualAddedItems []ManualAddedItemPayload `json:"manual_added_items,omitempty"`
	ConfirmationNote string                   `json:"confirmation_note,omitempty"`
}

type NextActionDTO struct {
	Action             string   `json:"action"`
	SupportedTaskTypes []string `json:"supported_task_types,omitempty"`
}

type ConfirmUploadBatchResponse struct {
	UploadBatchID      string          `json:"upload_batch_id"`
	Status             string          `json:"status"`
	SnapshotID         string          `json:"snapshot_id"`
	WrittenRecordCount int             `json:"written_record_count"`
	AffectedDateRange  DateRangeDTO    `json:"affected_date_range"`
	NextActions        []NextActionDTO `json:"next_actions,omitempty"`
}

type RollbackSnapshotRequest struct {
	RollbackReason    string `json:"rollback_reason"`
	OperatorConfirmed bool   `json:"operator_confirmed"`
}

type RollbackSnapshotResponse struct {
	RolledBackFromSnapshotID string   `json:"rolled_back_from_snapshot_id"`
	NewSnapshotID            string   `json:"new_snapshot_id"`
	AffectedReportIDs        []string `json:"affected_report_ids,omitempty"`
	AffectedPlanIDs          []string `json:"affected_plan_ids,omitempty"`
	RegenerationRequired     bool     `json:"regeneration_required"`
}

type ReportMetaDTO struct {
	ReportID          string       `json:"report_id"`
	ReportType        string       `json:"report_type"`
	UserID            string       `json:"user_id"`
	ShopID            string       `json:"shop_id"`
	ReportTitle       string       `json:"report_title,omitempty"`
	BizDateRange      DateRangeDTO `json:"biz_date_range,omitempty"`
	Status            string       `json:"status"`
	DataSnapshotID    string       `json:"data_snapshot_id"`
	GeneratedAt       string       `json:"generated_at"`
	ModelName         string       `json:"model_name,omitempty"`
	HasHistoryCompare bool         `json:"has_history_compare"`
}

type OverviewCardDTO struct {
	CardCode       string `json:"card_code"`
	CardTitle      string `json:"card_title"`
	Value          string `json:"value"`
	Unit           string `json:"unit,omitempty"`
	Trend          string `json:"trend,omitempty"`
	TrendValue     string `json:"trend_value,omitempty"`
	HighlightLevel string `json:"highlight_level,omitempty"`
}

type ChartSchemaDTO struct {
	ChartCode       string   `json:"chart_code"`
	ChartTitle      string   `json:"chart_title"`
	ChartType       string   `json:"chart_type"`
	SectionCode     string   `json:"section_code"`
	DataSourceCode  string   `json:"data_source_code"`
	DimensionFields []string `json:"dimension_fields,omitempty"`
	MetricFields    []string `json:"metric_fields,omitempty"`
	DisplayHint     string   `json:"display_hint,omitempty"`
}

type DataEvidenceDTO struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Unit        string `json:"unit,omitempty"`
	CompareText string `json:"compare_text,omitempty"`
}

type ActionRecommendationDTO struct {
	Priority       string `json:"priority"`
	Title          string `json:"title"`
	Action         string `json:"action"`
	ExpectedResult string `json:"expected_result,omitempty"`
	ExecutionCycle string `json:"execution_cycle,omitempty"`
}

type ReportSectionDTO struct {
	SectionCode           string                    `json:"section_code"`
	Title                 string                    `json:"title"`
	Summary               string                    `json:"summary,omitempty"`
	DataEvidence          []DataEvidenceDTO         `json:"data_evidence,omitempty"`
	ReasonAnalysis        []string                  `json:"reason_analysis,omitempty"`
	ActionRecommendations []ActionRecommendationDTO `json:"action_recommendations,omitempty"`
	ContentMarkdown       string                    `json:"content_markdown,omitempty"`
	RelatedChartCodes     []string                  `json:"related_chart_codes,omitempty"`
	SortOrder             int                       `json:"sort_order"`
	Status                string                    `json:"status"`
}

type SummaryActionDTO struct {
	Title           string `json:"title"`
	DataEvidence    string `json:"data_evidence,omitempty"`
	ReasonAnalysis  string `json:"reason_analysis,omitempty"`
	ExecutionAction string `json:"execution_action"`
	ExpectedResult  string `json:"expected_result,omitempty"`
	ExecutionCycle  string `json:"execution_cycle,omitempty"`
}

type SummaryModuleDTO struct {
	GlobalRiskSummary        string             `json:"global_risk_summary,omitempty"`
	GlobalOpportunitySummary string             `json:"global_opportunity_summary,omitempty"`
	P0Actions                []SummaryActionDTO `json:"p0_actions,omitempty"`
	P1Actions                []SummaryActionDTO `json:"p1_actions,omitempty"`
	P2Actions                []SummaryActionDTO `json:"p2_actions,omitempty"`
}

type RelatedPlanRefDTO struct {
	PlanID    string `json:"plan_id"`
	PlanType  string `json:"plan_type"`
	PlanTitle string `json:"plan_title"`
	Status    string `json:"status"`
}

type SourceSnapshotDTO struct {
	SnapshotID      string `json:"snapshot_id"`
	UploadBatchID   string `json:"upload_batch_id,omitempty"`
	ConfirmedAt     string `json:"confirmed_at,omitempty"`
	RollbackAllowed bool   `json:"rollback_allowed"`
}

type ReportDetailResponse struct {
	ReportMeta         ReportMetaDTO          `json:"report_meta"`
	OverviewCards      []OverviewCardDTO      `json:"overview_cards,omitempty"`
	ChartSchemaList    []ChartSchemaDTO       `json:"chart_schema_list,omitempty"`
	Sections           []ReportSectionDTO     `json:"sections,omitempty"`
	SummaryModule      SummaryModuleDTO       `json:"summary_module"`
	RelatedPlanRefs    []RelatedPlanRefDTO    `json:"related_plan_refs,omitempty"`
	DataQualityPrompts []DataQualityPromptDTO `json:"data_quality_prompts,omitempty"`
	SourceSnapshot     SourceSnapshotDTO      `json:"source_snapshot"`
}

type PlanMetaDTO struct {
	PlanID         string       `json:"plan_id"`
	PlanType       string       `json:"plan_type"`
	UserID         string       `json:"user_id"`
	ShopID         string       `json:"shop_id"`
	PlanTitle      string       `json:"plan_title"`
	SourceReportID string       `json:"source_report_id,omitempty"`
	PlanPeriod     DateRangeDTO `json:"plan_period,omitempty"`
	Status         string       `json:"status"`
	GeneratedAt    string       `json:"generated_at"`
}

type PlanObjectiveDTO struct {
	ObjectiveCode string `json:"objective_code"`
	Title         string `json:"title"`
	Description   string `json:"description,omitempty"`
	Priority      string `json:"priority"`
}

type PriorityActionDTO struct {
	Priority       string `json:"priority"`
	Title          string `json:"title"`
	Reason         string `json:"reason,omitempty"`
	ExpectedResult string `json:"expected_result,omitempty"`
}

type TimelineBlockDTO struct {
	BlockCode string `json:"block_code"`
	Title     string `json:"title"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Focus     string `json:"focus,omitempty"`
}

type ExecutionItemDTO struct {
	ItemID           string `json:"item_id"`
	Module           string `json:"module"`
	Title            string `json:"title"`
	DataEvidence     string `json:"data_evidence,omitempty"`
	ReasonAnalysis   string `json:"reason_analysis,omitempty"`
	ActionDetail     string `json:"action_detail"`
	OwnerRole        string `json:"owner_role,omitempty"`
	Priority         string `json:"priority"`
	PlannedStartDate string `json:"planned_start_date,omitempty"`
	PlannedEndDate   string `json:"planned_end_date,omitempty"`
	ExpectedResult   string `json:"expected_result,omitempty"`
	RiskLevel        string `json:"risk_level,omitempty"`
	Status           string `json:"status"`
}

type RiskWatchDTO struct {
	RiskCode          string `json:"risk_code"`
	Title             string `json:"title"`
	WatchMetric       string `json:"watch_metric,omitempty"`
	WatchRule         string `json:"watch_rule,omitempty"`
	SuggestedResponse string `json:"suggested_response,omitempty"`
}

type ResourceRequirementDTO struct {
	ResourceType string `json:"resource_type"`
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
}

type ExpectedResultDTO struct {
	MetricCode      string `json:"metric_code"`
	MetricTitle     string `json:"metric_title"`
	ExpectedChange  string `json:"expected_change,omitempty"`
	EvaluationCycle string `json:"evaluation_cycle,omitempty"`
}

type OperationPlanDetailResponse struct {
	PlanMeta             PlanMetaDTO              `json:"plan_meta"`
	PlanObjectives       []PlanObjectiveDTO       `json:"plan_objectives,omitempty"`
	PriorityActions      []PriorityActionDTO      `json:"priority_actions,omitempty"`
	TimelineBlocks       []TimelineBlockDTO       `json:"timeline_blocks,omitempty"`
	ExecutionItems       []ExecutionItemDTO       `json:"execution_items,omitempty"`
	RisksAndWatchpoints  []RiskWatchDTO           `json:"risks_and_watchpoints,omitempty"`
	ResourceRequirements []ResourceRequirementDTO `json:"resource_requirements,omitempty"`
	ExpectedResults      []ExpectedResultDTO      `json:"expected_results,omitempty"`
}
