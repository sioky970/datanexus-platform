/**
 * 报告与分析相关类型定义
 * 与 Go 后端 internal/dto/analysis_report.go 对应
 */

// ── 业务入口 ──────────────────────────────────────────────
export interface BusinessEntry {
  id: string;
  entryCode: string;
  routePath: string;
  entryName: string;
  description: string;
  bizModule: string;
  requestType: string;
  defaultTitle: string;
  boundWorkflowId: string;
  boundWorkflowVersionId: string;
  status: string;
  allowUpload: boolean;
  sortNo: number;
}

// ── 工作流运行结果 ────────────────────────────────────────
export interface WorkflowRunDetail {
  id: string;
  requestId: string;
  businessEntryId: string;
  businessEntryCode: string;
  workflowId: string;
  workflowName: string;
  workflowVersionId: string;
  versionNo: string;
  bizModule: string;
  bizId: string;
  merchantId: string;
  shopId: string;
  status: string;
  inputJson: Record<string, unknown>;
  outputJson: Record<string, unknown>;
  startedAt: string;
  finishedAt: string;
  errorMessage: string;
  totalTokens: number;
  totalCost: string;
  createdAt: string;
  nodes?: WorkflowNodeRunItem[];
}

export interface WorkflowNodeRunItem {
  id: string;
  stepNo: number;
  nodeCode: string;
  nodeType: string;
  status: string;
  inputJson: Record<string, unknown>;
  outputJson: Record<string, unknown>;
  startedAt: string;
  finishedAt: string;
  latencyMs: number;
  errorMessage: string;
}

// ── 报告详情 ──────────────────────────────────────────────
export interface ReportMeta {
  report_id: string;
  report_type: string;
  user_id: string;
  shop_id: string;
  report_title?: string;
  biz_date_range?: { start_date: string; end_date: string };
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

export interface DataQualityPrompt {
  prompt_type: string;
  prompt_level: string;
  prompt_content: string;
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

// ── 维度配置 ──────────────────────────────────────────────
export interface DimensionConfig {
  code: string;
  label: string;
  labelEn: string;
  icon: string;
  color: string;
  description: string;
}
