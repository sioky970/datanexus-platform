export interface ApiResponse<T> {
  code: string;
  message: string;
  data: T;
}

export interface ApiErrorResponse {
  code: string;
  message: string;
  details?: Record<string, unknown>;
}

export interface DateRange {
  start_date: string;
  end_date: string;
}

export interface TextInputPayload {
  text: string;
}

export interface OperationDataUploadRequest {
  shop_id: string;
  upload_source_type: string;
  text_inputs?: TextInputPayload[];
  asset_ids?: string[];
  biz_date_hint?: string;
}

export interface DataQualityPrompt {
  prompt_type: string;
  prompt_level: string;
  prompt_content: string;
}

export interface RecognizedItem {
  item_id: string;
  domain_code?: string;
  metric_code: string;
  metric_title: string;
  biz_date: string;
  value: string;
  unit?: string;
  source_type: string;
  source_asset_id?: string | null;
  confidence_score: number;
  inferred: boolean;
  needs_user_confirm: boolean;
}

export interface OperationDataUploadResponse {
  upload_batch_id: string;
  status: string;
  recognized_summary?: Record<string, unknown>;
  recognized_items: RecognizedItem[];
  data_quality_prompts?: DataQualityPrompt[];
}

export interface ConfirmedItemPayload {
  item_id?: string;
  metric_code: string;
  biz_date: string;
  value: string;
  unit?: string;
}

export interface ManualAddedItemPayload {
  metric_code: string;
  metric_title: string;
  biz_date: string;
  value: string;
  unit?: string;
  source_type: string;
}

export interface ConfirmUploadBatchRequest {
  confirmed_items?: ConfirmedItemPayload[];
  modified_items?: ConfirmedItemPayload[];
  deleted_item_ids?: string[];
  manual_added_items?: ManualAddedItemPayload[];
  confirmation_note?: string;
}

export interface NextAction {
  action: string;
  supported_task_types?: string[];
}

export interface ConfirmUploadBatchResponse {
  upload_batch_id: string;
  status: string;
  snapshot_id: string;
  written_record_count: number;
  affected_date_range: DateRange;
  next_actions?: NextAction[];
}

export interface RollbackSnapshotRequest {
  rollback_reason: string;
  operator_confirmed: boolean;
}

export interface RollbackSnapshotResponse {
  rolled_back_from_snapshot_id: string;
  new_snapshot_id: string;
  affected_report_ids?: string[];
  affected_plan_ids?: string[];
  regeneration_required: boolean;
}

export interface ReportMeta {
  report_id: string;
  report_type: string;
  user_id: string;
  shop_id: string;
  report_title?: string;
  biz_date_range?: DateRange;
  status: string;
  data_snapshot_id: string;
  generated_at: string;
  model_name?: string;
  has_history_compare: boolean;
}

export interface OverviewCard {
  card_code: string;
  card_title: string;
  value: string;
  unit?: string;
  trend?: string;
  trend_value?: string;
  highlight_level?: string;
}

export interface ChartSchema {
  chart_code: string;
  chart_title: string;
  chart_type: string;
  section_code: string;
  data_source_code: string;
  dimension_fields?: string[];
  metric_fields?: string[];
  display_hint?: string;
}

export interface DataEvidence {
  label: string;
  value: string;
  unit?: string;
  compare_text?: string;
}

export interface ActionRecommendation {
  priority: string;
  title: string;
  action: string;
  expected_result?: string;
  execution_cycle?: string;
}

export interface ReportSection {
  section_code: string;
  title: string;
  summary?: string;
  data_evidence?: DataEvidence[];
  reason_analysis?: string[];
  action_recommendations?: ActionRecommendation[];
  content_markdown?: string;
  related_chart_codes?: string[];
  sort_order: number;
  status: string;
}

export interface SummaryAction {
  title: string;
  data_evidence?: string;
  reason_analysis?: string;
  execution_action: string;
  expected_result?: string;
  execution_cycle?: string;
}

export interface SummaryModule {
  global_risk_summary?: string;
  global_opportunity_summary?: string;
  p0_actions?: SummaryAction[];
  p1_actions?: SummaryAction[];
  p2_actions?: SummaryAction[];
}

export interface RelatedPlanRef {
  plan_id: string;
  plan_type: string;
  plan_title: string;
  status: string;
}

export interface SourceSnapshot {
  snapshot_id: string;
  upload_batch_id?: string;
  confirmed_at?: string;
  rollback_allowed: boolean;
}

export interface ReportDetailResponse {
  report_meta: ReportMeta;
  overview_cards?: OverviewCard[];
  chart_schema_list?: ChartSchema[];
  sections?: ReportSection[];
  summary_module: SummaryModule;
  related_plan_refs?: RelatedPlanRef[];
  data_quality_prompts?: DataQualityPrompt[];
  source_snapshot: SourceSnapshot;
}

export interface PlanMeta {
  plan_id: string;
  plan_type: string;
  user_id: string;
  shop_id: string;
  plan_title: string;
  source_report_id?: string;
  plan_period?: DateRange;
  status: string;
  generated_at: string;
}

export interface PlanObjective {
  objective_code: string;
  title: string;
  description?: string;
  priority: string;
}

export interface PriorityAction {
  priority: string;
  title: string;
  reason?: string;
  expected_result?: string;
}

export interface TimelineBlock {
  block_code: string;
  title: string;
  start_date: string;
  end_date: string;
  focus?: string;
}

export interface ExecutionItem {
  item_id: string;
  module: string;
  title: string;
  data_evidence?: string;
  reason_analysis?: string;
  action_detail: string;
  owner_role?: string;
  priority: string;
  planned_start_date?: string;
  planned_end_date?: string;
  expected_result?: string;
  risk_level?: string;
  status: string;
}

export interface RiskWatch {
  risk_code: string;
  title: string;
  watch_metric?: string;
  watch_rule?: string;
  suggested_response?: string;
}

export interface ResourceRequirement {
  resource_type: string;
  title: string;
  description?: string;
}

export interface ExpectedResult {
  metric_code: string;
  metric_title: string;
  expected_change?: string;
  evaluation_cycle?: string;
}

export interface OperationPlanDetailResponse {
  plan_meta: PlanMeta;
  plan_objectives?: PlanObjective[];
  priority_actions?: PriorityAction[];
  timeline_blocks?: TimelineBlock[];
  execution_items?: ExecutionItem[];
  risks_and_watchpoints?: RiskWatch[];
  resource_requirements?: ResourceRequirement[];
  expected_results?: ExpectedResult[];
}
