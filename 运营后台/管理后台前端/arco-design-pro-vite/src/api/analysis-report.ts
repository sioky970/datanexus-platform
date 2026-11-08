import axios from 'axios';
import type {
  ConfirmUploadBatchRequest,
  ConfirmUploadBatchResponse,
  OperationDataUploadRequest,
  OperationDataUploadResponse,
  OperationPlanDetailResponse,
  ReportDetailResponse,
  RollbackSnapshotRequest,
  RollbackSnapshotResponse,
  SummaryModule,
} from './types/analysis-report';

export interface OperationDataUploadDetailResponse
  extends OperationDataUploadResponse {
  shop_id: string;
  assets?: Array<{
    asset_id: string;
    asset_name: string;
    asset_type: string;
  }>;
  conflict_items?: Array<Record<string, unknown>>;
}

export interface OperationDataRecordManualItem {
  biz_date: string;
  domain_code: string;
  metric_code: string;
  metric_value: string;
  unit?: string;
  source_type: string;
}

export interface OperationDataRecordManualRequest {
  shop_id: string;
  records: OperationDataRecordManualItem[];
}

export interface OperationDataRecordManualResponse {
  written_record_count: number;
  snapshot_id: string;
}

export interface OperationDataSnapshotItem {
  snapshot_id: string;
  shop_id: string;
  upload_batch_id?: string | null;
  snapshot_type: string;
  created_at: string;
  change_summary: string;
  rollback_allowed: boolean;
}

export interface OperationDataSnapshotListResponse {
  rows: OperationDataSnapshotItem[];
  total: number;
}

export interface AnalysisTaskCreateRequest {
  shop_id: string;
  task_type: string;
  source_snapshot_id: string;
  biz_date_range?: {
    start_date: string;
    end_date: string;
  };
  options?: {
    include_history_compare?: boolean;
    generate_related_plan?: boolean;
  };
}

export interface AnalysisTaskCreateResponse {
  task_id: string;
  status: string;
  report_type: string;
  source_snapshot_id: string;
}

export interface AnalysisTaskDetailResponse {
  task_id: string;
  status: string;
  report_id?: string;
  current_stage?: string;
  current_section_code?: string;
  progress_percent?: number;
}

export interface ReportPlanListItem {
  plan_id: string;
  plan_type: string;
  plan_title: string;
  status: string;
}

export interface ReportPlanListResponse {
  report_id: string;
  plans: ReportPlanListItem[];
}

export interface ReportSummaryModuleResponse {
  report_id: string;
  summary_module: SummaryModule;
}

export interface ReportListParams {
  shop_id?: string;
  report_type?: string;
  status?: string;
  keyword?: string;
  page?: number;
  page_size?: number;
}

export interface OperationPlanListParams {
  shop_id?: string;
  plan_type?: string;
  status?: string;
  page?: number;
  page_size?: number;
}

export function createOperationDataUpload(payload: OperationDataUploadRequest) {
  return axios.post<OperationDataUploadResponse>('/api/operation-data/uploads', payload);
}

export function getOperationDataUploadDetail(batchId: string) {
  return axios.get<OperationDataUploadDetailResponse>(
    `/api/operation-data/uploads/${batchId}`
  );
}

export function confirmOperationDataUpload(
  batchId: string,
  payload: ConfirmUploadBatchRequest
) {
  return axios.post<ConfirmUploadBatchResponse>(
    `/api/operation-data/uploads/${batchId}/confirm`,
    payload
  );
}

export function rejectOperationDataUpload(
  batchId: string,
  payload: {
    reason_code: string;
    reason_text?: string;
  }
) {
  return axios.post<{ upload_batch_id: string; status: string }>(
    `/api/operation-data/uploads/${batchId}/reject`,
    payload
  );
}

export function createManualOperationDataRecord(
  payload: OperationDataRecordManualRequest
) {
  return axios.post<OperationDataRecordManualResponse>(
    '/api/operation-data/records/manual',
    payload
  );
}

export function getOperationDataSnapshots(
  params: {
    shop_id?: string;
    page?: number;
    page_size?: number;
  } = {}
) {
  return axios.get<OperationDataSnapshotListResponse>(
    '/api/operation-data/snapshots',
    { params }
  );
}

export function rollbackOperationDataSnapshot(
  snapshotId: string,
  payload: RollbackSnapshotRequest
) {
  return axios.post<RollbackSnapshotResponse>(
    `/api/operation-data/snapshots/${snapshotId}/rollback`,
    payload
  );
}

export function createAnalysisTask(payload: AnalysisTaskCreateRequest) {
  return axios.post<AnalysisTaskCreateResponse>('/api/analysis/tasks', payload);
}

export function getAnalysisTaskDetail(taskId: string) {
  return axios.get<AnalysisTaskDetailResponse>(`/api/analysis/tasks/${taskId}`);
}

export function getReportDetail(reportId: string) {
  return axios.get<ReportDetailResponse>(`/api/reports/${reportId}`);
}

export function getReportSummaryModule(reportId: string) {
  return axios.get<ReportSummaryModuleResponse>(
    `/api/reports/${reportId}/summary-module`
  );
}

export function getReportPlans(reportId: string) {
  return axios.get<ReportPlanListResponse>(`/api/reports/${reportId}/plans`);
}

export function getOperationPlanDetail(planId: string) {
  return axios.get<OperationPlanDetailResponse>(`/api/operation-plans/${planId}`);
}
