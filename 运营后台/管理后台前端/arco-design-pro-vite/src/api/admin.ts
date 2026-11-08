import axios from 'axios';
import { getToken } from '@/utils/auth';

export interface MetricItem {
  label: string;
  value: string;
  hint: string;
}

export interface DashboardMetricCard {
  title: string;
  value: string;
  hint: string;
  percent: number;
  color: string;
}

export interface DashboardTodo {
  name: string;
  owner: string;
  priority: string;
  action: string;
}

export interface RiskItem {
  title: string;
  content: string;
  type: 'warning' | 'error' | 'info';
}

export interface QuickEntry {
  title: string;
  content: string;
}

export interface TrendItem {
  title: string;
  value: string;
  percent: number;
  hint: string;
}

export interface DashboardOverview {
  shopId?: string;
  metricCards: DashboardMetricCard[];
  todoRows: DashboardTodo[];
  risks: RiskItem[];
  quickEntries: QuickEntry[];
  trends: TrendItem[];
  principles: string[];
}

export function getDashboardOverview(params: { shopId?: string } = {}) {
  return axios.get<DashboardOverview>('/api/admin/dashboard/overview', {
    params,
  });
}

export interface TicketListParams {
  status?: string;
  priority?: string;
  assignee?: string;
  shopId?: string;
  keyword?: string;
}

export interface MerchantListParams {
  status?: string;
  keyword?: string;
  shopId?: string;
}

export interface MerchantListItem {
  id: string;
  userId: string;
  merchantId: string;
  merchantNo: string;
  merchantName: string;
  status: string;
  planType: string;
  contactName: string;
  contactPhone: string;
  primaryShopId: string;
  primaryShopName: string;
  /** 绑定店铺的京东数字店铺ID（shops.jd_shop_id）：管理后台「绑定店铺 ID」按此口径填写与回显 */
  primaryShopJdId?: string;
  ownerUserId: string;
  ownerUsername: string;
  ownerDisplayName: string;
  ownerPhone: string;
  email: string;
  currentPlanCode: string;
  currentPlanName: string;
  hasAllCategories: boolean;
  /** 无限次采集开关：开启后该用户手动采集不受每日次数上限约束 */
  unlimitedCollect: boolean;
  /** 每日采集次数上限（0 = 不限） */
  dailyCollectLimit: number;
  /** 无限次分析开关：开启后「一键生成全部」每日次数不受限 */
  unlimitedAnalysis: boolean;
  /** 每日分析次数上限（0 = 不限，默认 1） */
  dailyAnalysisLimit: number;
  /** 自动采集时刻 HH:MM（空 = 默认 10:00） */
  collectAutoAssignTime: string;
  pagePermPlanId: string;
  pagePermPlanName: string;
  shopCount: number;
  activeShopCount: number;
  boundShopCount: number;
  createdAt: string;
  updatedAt: string;
  expiresAt: string;
}

export interface MerchantListResponse {
  rows: MerchantListItem[];
}

export function getMerchantList(params: MerchantListParams = {}) {
  return axios.get<MerchantListResponse>('/api/admin/merchants', { params });
}

// ---- 用户页面权限（管理员按用户配置可访问页面） ----

export interface PagePermissionNode {
  id: string;
  label: string;
  labelEn: string;
  children?: PagePermissionNode[];
}

export interface PagePermissionCatalog {
  catalog: PagePermissionNode[];
  defaultPageIDs: string[];
  alwaysVisibleIDs: string[];
}

export function getPagePermissionCatalog() {
  return axios.get<PagePermissionCatalog>(
    '/api/admin/page-permissions/catalog'
  );
}

export function getUserPagePermissions(userId: string) {
  return axios.get<{ pageIds: string[] }>(
    `/api/admin/page-permissions/user/${userId}`
  );
}

export function saveUserPagePermissions(userId: string, pageIds: string[]) {
  return axios.put(`/api/admin/page-permissions/user/${userId}`, { pageIds });
}

// ---- 用户套餐（平台唯一套餐主数据，2026-09-20 统一）：套餐 = 页面访问权限组 + AI 额度 ----

export interface PagePermissionPlan {
  id: string;
  planCode: string;
  planName: string;
  description: string;
  pageIds: string[];
  monthlyRequestLimit: number;
  monthlyTokenLimit: number;
  monthlyCostLimit: string;
  maxShopCount: number;
  allowAdvancedWorkflow: boolean;
  allowPremiumModel: boolean;
  isActive: boolean;
  createdAt?: string;
  updatedAt?: string;
}

export interface PagePermissionPlanListResponse {
  rows: PagePermissionPlan[];
}

export type PagePermissionPlanPayload = Omit<
  PagePermissionPlan,
  'id' | 'createdAt' | 'updatedAt'
>;

export function getAdminPagePermissionPlans() {
  return axios.get<PagePermissionPlanListResponse>(
    '/api/admin/page-permission-plans'
  );
}

export function getAdminPagePermissionPlan(id: string) {
  return axios.get<{ plan: PagePermissionPlan }>(
    `/api/admin/page-permission-plans/${id}`
  );
}

export function createAdminPagePermissionPlan(
  payload: PagePermissionPlanPayload
) {
  return axios.post<{ id: string }>(
    '/api/admin/page-permission-plans',
    payload
  );
}

export function updateAdminPagePermissionPlan(
  id: string,
  payload: PagePermissionPlanPayload
) {
  return axios.patch<{ id: string }>(
    `/api/admin/page-permission-plans/${id}`,
    payload
  );
}

export function deleteAdminPagePermissionPlan(id: string) {
  return axios.delete<{ deleted: boolean; id: string }>(
    `/api/admin/page-permission-plans/${id}`
  );
}

// 给用户更换套餐：planId 为空表示解除套餐绑定（保留已配置的页面权限）
export function assignUserPagePermissionPlan(userId: string, planId: string) {
  return axios.put<{ saved: boolean; planId: string; pageIds?: string[] }>(
    `/api/admin/page-permission-plans/user/${userId}`,
    { planId }
  );
}

// ---- 开发模式密码（管理后台可配置多个，所有客户端用户通用；Windows 桌面端「设置 → 开发模式」开启时校验） ----

export interface DevModePassword {
  id: string;
  password: string;
  enabled: boolean;
  createdAt?: string;
  updatedAt?: string;
}

export interface DevModePasswordListResponse {
  list: DevModePassword[];
}

export function getAdminDevModePasswords() {
  return axios.get<DevModePasswordListResponse>(
    '/api/admin/dev-mode/passwords'
  );
}

export function createAdminDevModePassword(password: string) {
  return axios.post<{ id: string }>('/api/admin/dev-mode/passwords', {
    password,
  });
}

export function updateAdminDevModePassword(id: string, enabled: boolean) {
  return axios.patch<{ id: string; enabled: boolean }>(
    `/api/admin/dev-mode/passwords/${id}`,
    { enabled }
  );
}

export function deleteAdminDevModePassword(id: string) {
  return axios.delete<{ id: string }>(
    `/api/admin/dev-mode/passwords/${id}`
  );
}

export interface MerchantPlanItem {
  id: string;
  merchantId: string;
  merchantName: string;
  planId: string;
  planCode: string;
  planName: string;
  planLevel: string;
  maxShopCount: number;
  status: string;
  startedAt: string;
  expiredAt: string;
  autoRenew: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface PlanDefinitionItem {
  id: string;
  planCode: string;
  planName: string;
  planLevel: string;
  monthlyRequestLimit: number;
  monthlyTokenLimit: number;
  monthlyCostLimit: string;
  maxShopCount: number;
  allowAdvancedWorkflow: boolean;
  allowPremiumModel: boolean;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface PlanDefinitionListResponse {
  rows: PlanDefinitionItem[];
}

export interface MerchantPlanListResponse {
  rows: MerchantPlanItem[];
}

export function getAdminPlans() {
  return axios.get<PlanDefinitionListResponse>('/api/admin/plans');
}

export function createAdminPlan(
  payload: Omit<PlanDefinitionItem, 'id' | 'createdAt' | 'updatedAt'>
) {
  return axios.post<PlanDefinitionItem>('/api/admin/plans', payload);
}

export function updateAdminPlan(
  id: string,
  payload: Omit<PlanDefinitionItem, 'id' | 'createdAt' | 'updatedAt'>
) {
  return axios.patch<PlanDefinitionItem>(`/api/admin/plans/${id}`, payload);
}

export function getAdminMerchantPlans(
  params: { merchantId?: string; status?: string } = {}
) {
  return axios.get<MerchantPlanListResponse>('/api/admin/merchant-plans', {
    params,
  });
}

export function createAdminMerchantPlan(
  payload: Pick<
    MerchantPlanItem,
    'merchantId' | 'planId' | 'status' | 'startedAt' | 'expiredAt'
  >
) {
  return axios.post<MerchantPlanItem>('/api/admin/merchant-plans', payload);
}

export interface MerchantShopItem {
  id: string;
  merchantId: string;
  jdShopId: string;
  shopName: string;
  shopType: string;
  status: string;
  bindStatus: string;
  createdAt: string;
  updatedAt: string;
}

export interface MerchantDetailResponse {
  merchant: MerchantListItem;
  plan: MerchantPlanItem | null;
  shops: MerchantShopItem[];
  summary: Record<string, number>;
}

export function getMerchantDetail(id: string) {
  return axios.get<MerchantDetailResponse>(`/api/admin/merchants/${id}`);
}

export function updateMerchant(
  id: string,
  payload: {
    merchantName?: string;
    status?: string;
    contactName?: string;
    contactPhone?: string;
    ownerDisplayName?: string;
    ownerPhone?: string;
    ownerUsername?: string;
    email?: string;
    hasAllCategories?: boolean;
    /** 无限次采集开关（开启后该用户手动采集不受每日次数上限约束） */
    unlimitedCollect?: boolean;
    /** 每日采集次数上限（0 = 不限） */
    dailyCollectLimit?: number;
    /** 无限次分析开关（开启后每日分析次数不受限） */
    unlimitedAnalysis?: boolean;
    /** 每日分析次数上限（0 = 不限） */
    dailyAnalysisLimit?: number;
    /** 自动采集时刻 HH:MM（空串 = 清除，回落默认 10:00） */
    collectAutoAssignTime?: string;
    expiresAt?: string;
    primaryShopId?: string;
  }
) {
  return axios.patch<MerchantListItem>(`/api/admin/merchants/${id}`, payload);
}

export function createMerchant(payload: {
  merchantName: string;
  username: string;
  password: string;
  status?: string;
  contactName?: string;
  contactPhone?: string;
  ownerDisplayName?: string;
  ownerPhone?: string;
  email?: string;
}) {
  return axios.post<MerchantListItem>('/api/admin/merchants', payload);
}

/** 删除用户返回的清理明细（平台会清空该用户全部数据 + 文件对象） */
export interface DeleteMerchantResult {
  deleted: boolean;
  /** 本次删除的业务数据总行数 */
  deletedRows?: number;
  /** 各业务对象删除行数明细（中文标签 → 行数） */
  deletedItems?: Record<string, number>;
  /** 对象存储中删除的文件对象数 */
  filesDeleted?: number;
  /** 未完成清理项告警（文件对象删除失败等） */
  warnings?: string[];
}

export function deleteMerchant(id: string) {
  return axios.delete<DeleteMerchantResult>(`/api/admin/merchants/${id}`);
}

export function resetMerchantPassword(id: string, newPassword: string) {
  return axios.post<{ reset: boolean }>(
    `/api/admin/merchants/${id}?action=reset-password`,
    { newPassword }
  );
}

/** 重置用户数据返回的清理明细（保留账号主体与权益，账号回到全新状态） */
export interface ResetMerchantDataResult {
  reset: boolean;
  /** 本次清理的业务数据总行数 */
  deletedRows?: number;
  /** 各业务对象清理行数明细（中文标签 → 行数） */
  deletedItems?: Record<string, number>;
  /** 本次是否连同 AI 用量与计费流水一并清空 */
  includeAI?: boolean;
  /** 未完成清理项告警 */
  warnings?: string[];
}

/**
 * 重置用户数据：保留账号主体、套餐权益与登录会话，清空店铺绑定、
 * 行业/细分行业绑定、协议留证、采集流水与分析结果，账号回到「全新注册」状态。
 *
 * 与 deleteMerchant 的区别：账号不会被删除，可继续登录；保留用户的登录会话，
 * 也不清除客户端侧的京东登录态，重置后可直接继续采集。
 *
 * @param includeAI 是否连同 AI 用量与计费流水一并清空（默认 false）
 * @param confirmUsername 必须等于该用户的登录名，作为不可逆操作的二次确认
 */
export function resetMerchantData(
  id: string,
  includeAI: boolean,
  confirmUsername: string
) {
  return axios.post<ResetMerchantDataResult>(
    `/api/admin/merchants/${id}?action=reset-data`,
    { includeAI, confirmUsername }
  );
}

export interface MerchantTagListParams {
  keyword?: string;
  tagGroup?: string;
  isActive?: string;
}

export interface MerchantTagItem {
  id: string;
  tagCode: string;
  tagName: string;
  tagGroup: string;
  color: string;
  description: string;
  userIds: string[];
  userNames: string[];
  merchantIds: string[];
  merchantNames: string[];
  usageCount: number;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface MerchantTagListResponse {
  rows: MerchantTagItem[];
}

export interface MerchantTagPayload {
  tagCode: string;
  tagName: string;
  tagGroup: string;
  color: string;
  description: string;
  userIds?: string[];
  merchantIds?: string[];
  isActive: boolean;
}

export function getAdminMerchantTags(params: MerchantTagListParams = {}) {
  return axios.get<MerchantTagListResponse>('/api/admin/merchant-tags', {
    params,
  });
}

export function createAdminMerchantTag(payload: MerchantTagPayload) {
  return axios.post<MerchantTagItem>('/api/admin/merchant-tags', payload);
}

export function updateAdminMerchantTag(
  id: string,
  payload: MerchantTagPayload
) {
  return axios.patch<MerchantTagItem>(
    `/api/admin/merchant-tags/${id}`,
    payload
  );
}

export interface AdminShopListParams {
  merchantId?: string;
  userId?: string;
  status?: string;
  bindStatus?: string;
  keyword?: string;
}

export interface AdminShopItem {
  id: string;
  userId: string;
  merchantId: string;
  merchantNo: string;
  merchantName: string;
  jdShopId: string;
  shopName: string;
  shopType: string;
  status: string;
  bindStatus: string;
  currentPlanCode: string;
  currentPlanName: string;
  createdAt: string;
  updatedAt: string;
}

export interface AdminShopListResponse {
  rows: AdminShopItem[];
}

export function getAdminShopList(params: AdminShopListParams = {}) {
  return axios.get<AdminShopListResponse>('/api/admin/shops', { params });
}

export function getAdminShopDetail(id: string) {
  return axios.get<AdminShopItem>(`/api/admin/shops/${id}`);
}

export function updateAdminShop(
  id: string,
  payload: {
    jdShopId?: string;
    shopName?: string;
    shopType?: string;
    status?: string;
    bindStatus?: string;
  }
) {
  return axios.patch<AdminShopItem>(`/api/admin/shops/${id}`, payload);
}

export interface AdminDataIngestionJobListParams {
  merchantId?: string;
  shopId?: string;
  status?: string;
  sourceType?: string;
}

export interface AdminDataIngestionJobItem {
  id: string;
  merchantId: string;
  shopId: string;
  sourceType: string;
  triggerType: string;
  status: string;
  createdBy: string;
  startedAt?: string;
  finishedAt?: string;
  errorMessage?: string;
  createdAt: string;
}

export interface AdminDataIngestionJobListResponse {
  rows: AdminDataIngestionJobItem[];
}

export interface AdminDataFieldMappingItem {
  id: string;
  sourceType: string;
  sourceFieldName: string;
  standardFieldName: string;
  dataType: string;
  transformRule: string;
  isRequired: boolean;
  isKept: boolean;
  createdAt?: string;
  updatedAt?: string;
}

export interface AdminDataFieldMappingListResponse {
  rows: AdminDataFieldMappingItem[];
}

export function getAdminDataIngestionJobs(
  params: AdminDataIngestionJobListParams = {}
) {
  return axios.get<AdminDataIngestionJobListResponse>(
    '/api/admin/data-ingestion/jobs',
    { params }
  );
}

export function getAdminDataFieldMappings(
  params: { sourceType?: string } = {}
) {
  return axios.get<AdminDataFieldMappingListResponse>(
    '/api/admin/data-field-mappings',
    { params }
  );
}

export function createAdminDataFieldMapping(
  payload: Omit<AdminDataFieldMappingItem, 'id'>
) {
  return axios.post<AdminDataFieldMappingItem>(
    '/api/admin/data-field-mappings',
    payload
  );
}

export function updateAdminDataFieldMapping(
  id: string,
  payload: Omit<AdminDataFieldMappingItem, 'id'>
) {
  return axios.patch<AdminDataFieldMappingItem>(
    `/api/admin/data-field-mappings/${id}`,
    payload
  );
}

export interface AdminKnowledgeDocumentListParams {
  keyword?: string;
  scopeType?: string;
  industryCode?: string;
  merchantId?: string;
  isActive?: string;
}

export interface AdminKnowledgeDocumentItem {
  id: string;
  scopeType: string;
  scopeId: string;
  scopeName: string;
  industryCode: string;
  title: string;
  content: string;
  tags: string[];
  sourceType: string;
  sourceRef: string;
  versionNo: number;
  trustLevel: string;
  visibility: string;
  isActive: boolean;
  chunkCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface AdminKnowledgeDocumentListResponse {
  rows: AdminKnowledgeDocumentItem[];
}

export type AdminKnowledgeDocumentPayload = Omit<
  AdminKnowledgeDocumentItem,
  'id' | 'scopeName' | 'chunkCount' | 'createdAt' | 'updatedAt'
>;

export function getAdminKnowledgeDocuments(
  params: AdminKnowledgeDocumentListParams = {}
) {
  return axios.get<AdminKnowledgeDocumentListResponse>(
    '/api/admin/knowledge-documents',
    { params }
  );
}

export function createAdminKnowledgeDocument(
  payload: AdminKnowledgeDocumentPayload
) {
  return axios.post<AdminKnowledgeDocumentItem>(
    '/api/admin/knowledge-documents',
    payload
  );
}

export function updateAdminKnowledgeDocument(
  id: string,
  payload: AdminKnowledgeDocumentPayload
) {
  return axios.patch<AdminKnowledgeDocumentItem>(
    `/api/admin/knowledge-documents/${id}`,
    payload
  );
}

export interface AdminTrainingSampleListParams {
  keyword?: string;
  bizModule?: string;
  industryCode?: string;
  merchantId?: string;
  reviewStatus?: string;
  trainableFlag?: string;
  sensitivityLevel?: string;
}

export interface AdminTrainingSampleItem {
  id: string;
  sampleCode: string;
  bizModule: string;
  industryCode: string;
  merchantScopeType: string;
  merchantScopeId: string;
  merchantScopeName: string;
  inputJson: string;
  expectedOutputJson: string;
  referenceOutputJson: string;
  labels: string[];
  qualityScore: number;
  sensitivityLevel: string;
  trainableFlag: boolean;
  reviewStatus: string;
  reviewComment: string;
  sourceType: string;
  sourceRef: string;
  versionNo: number;
  createdBy: string;
  reviewCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface AdminTrainingSampleListResponse {
  rows: AdminTrainingSampleItem[];
}

export type AdminTrainingSamplePayload = Omit<
  AdminTrainingSampleItem,
  | 'id'
  | 'merchantScopeName'
  | 'createdBy'
  | 'reviewCount'
  | 'createdAt'
  | 'updatedAt'
>;

export interface AdminTrainingSampleReviewPayload {
  reviewStatus: string;
  reviewComment: string;
  qualityScore: number;
}

export function getAdminTrainingSamples(
  params: AdminTrainingSampleListParams = {}
) {
  return axios.get<AdminTrainingSampleListResponse>(
    '/api/admin/training-samples',
    { params }
  );
}

export function createAdminTrainingSample(payload: AdminTrainingSamplePayload) {
  return axios.post<AdminTrainingSampleItem>(
    '/api/admin/training-samples',
    payload
  );
}

export function updateAdminTrainingSample(
  id: string,
  payload: AdminTrainingSamplePayload
) {
  return axios.patch<AdminTrainingSampleItem>(
    `/api/admin/training-samples/${id}`,
    payload
  );
}

export function reviewAdminTrainingSample(
  id: string,
  payload: AdminTrainingSampleReviewPayload
) {
  return axios.post<AdminTrainingSampleItem>(
    `/api/admin/training-samples/${id}/review`,
    payload
  );
}

export interface AdminEvaluationSetListParams {
  keyword?: string;
  bizModule?: string;
  industryCode?: string;
  status?: string;
}

export interface AdminEvaluationSetItem {
  id: string;
  setCode: string;
  setName: string;
  bizModule: string;
  industryCode: string;
  description: string;
  status: string;
  sampleIds: string[];
  sampleCodes: string[];
  sampleCount: number;
  trainableSampleCount: number;
  averageQuality: string;
  latestRunId: string;
  latestRunStatus: string;
  latestRunScore: number;
  latestRunFinishedAt: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface AdminEvaluationRunItem {
  id: string;
  targetType: string;
  targetRef: string;
  evaluationSetId: string;
  evaluationSetName: string;
  status: string;
  overallScore: number;
  passCount: number;
  sampleCount: number;
  promptTokens: number;
  completionTokens: number;
  totalCost: string;
  startedAt: string;
  finishedAt: string;
  createdBy: string;
  createdAt: string;
}

export interface AdminEvaluationRunResultItem {
  id: string;
  evaluationRunId: string;
  sampleId: string;
  sampleCode: string;
  actualOutputJson: string;
  errorMessage: string;
  overallScore: number;
  accuracyScore: number;
  consistencyScore: number;
  passed: boolean;
  promptTokens: number;
  completionTokens: number;
  totalCost: string;
  createdAt: string;
}

export interface AdminEvaluationSetListResponse {
  rows: AdminEvaluationSetItem[];
  recentRuns: AdminEvaluationRunItem[];
}

export type AdminEvaluationSetPayload = Omit<
  AdminEvaluationSetItem,
  | 'id'
  | 'sampleCodes'
  | 'sampleCount'
  | 'trainableSampleCount'
  | 'averageQuality'
  | 'latestRunId'
  | 'latestRunStatus'
  | 'latestRunScore'
  | 'latestRunFinishedAt'
  | 'createdBy'
  | 'createdAt'
  | 'updatedAt'
>;

export interface AdminEvaluationRunPayload {
  targetType: string;
  targetRef: string;
  evaluationSetId: string;
}

export interface AdminEvaluationRunResultListResponse {
  rows: AdminEvaluationRunResultItem[];
}

export function getAdminEvaluationSets(
  params: AdminEvaluationSetListParams = {}
) {
  return axios.get<AdminEvaluationSetListResponse>(
    '/api/admin/evaluation-sets',
    { params }
  );
}

export function createAdminEvaluationSet(payload: AdminEvaluationSetPayload) {
  return axios.post<AdminEvaluationSetItem>(
    '/api/admin/evaluation-sets',
    payload
  );
}

export function createAdminEvaluationRun(payload: AdminEvaluationRunPayload) {
  return axios.post<AdminEvaluationRunItem>(
    '/api/admin/evaluation-runs',
    payload
  );
}

export function getAdminEvaluationRun(id: string) {
  return axios.get<AdminEvaluationRunItem>(`/api/admin/evaluation-runs/${id}`);
}

export function getAdminEvaluationRunResults(id: string) {
  return axios.get<AdminEvaluationRunResultListResponse>(
    `/api/admin/evaluation-runs/${id}/results`
  );
}

export interface AdminFileListParams {
  status?: string;
  merchantId?: string;
  shopId?: string;
  bizModule?: string;
  keyword?: string;
}

export interface AdminFileListItem {
  id: string;
  fileCode: string;
  merchantId: string;
  shopId: string;
  bizModule: string;
  bizType: string;
  bizId: string;
  originalFileName: string;
  fileExt: string;
  mimeType: string;
  fileSize: number;
  storageProvider: string;
  status: string;
  visibility: string;
  uploaderName: string;
  createdAt: string;
  downloadUrl?: string;
  previewUrl?: string;
}

export interface AdminFileListResponse {
  rows: AdminFileListItem[];
}

export function getAdminFileList(params: AdminFileListParams = {}) {
  return axios.get<AdminFileListResponse>('/api/admin/files', { params });
}

export interface AdminFileDetailResponse {
  id: string;
  fileCode: string;
  merchantId: string;
  shopId: string;
  bizModule: string;
  bizType: string;
  bizId: string;
  uploaderUserId: string;
  uploaderName: string;
  originalFileName: string;
  storedFileName: string;
  fileExt: string;
  mimeType: string;
  fileSize: number;
  storageProvider: string;
  status: string;
  visibility: string;
  isInternalOnly: boolean;
  previewUrl?: string;
  downloadUrl?: string;
  createdAt: string;
}

export interface AdminFileAccessLogItem {
  id: string;
  userId: string;
  actionType: string;
  clientType: string;
  ip: string;
  userAgent: string;
  createdAt: string;
}

export interface AdminFileLifecycleLogItem {
  id: string;
  fileId: string;
  fromStatus: string;
  toStatus: string;
  reason: string;
  operator: string;
  createdAt: string;
}

export interface AdminFileAccessLogResponse {
  rows: AdminFileAccessLogItem[];
}

export interface AdminFileLifecycleLogResponse {
  rows: AdminFileLifecycleLogItem[];
}

export function getAdminFileDetail(id: string) {
  return axios.get<AdminFileDetailResponse>(`/api/admin/files/${id}`);
}

export function getAdminFileAccessLogs(id: string) {
  return axios.get<AdminFileAccessLogResponse>(`/api/admin/files/${id}/logs`);
}

export function getAdminFileLifecycleLogs(id: string) {
  return axios.get<AdminFileLifecycleLogResponse>(
    `/api/admin/files/${id}/lifecycle-logs`
  );
}

export function updateAdminFileStatus(
  id: string,
  payload: { status: string; reason?: string }
) {
  return axios.post(`/api/admin/files/${id}/status`, payload);
}

export function batchUpdateAdminFileStatus(payload: {
  ids: string[];
  status: string;
  reason?: string;
}) {
  return axios.post('/api/admin/files/status', payload);
}

export interface TicketListItem {
  id: string;
  ticketNo: string;
  shopId: string;
  title: string;
  merchantName: string;
  priority: string;
  status: string;
  assigneeName: string;
}

export interface NoteItem {
  title: string;
  content: string;
}

export interface TicketListResponse {
  metrics: MetricItem[];
  rows: TicketListItem[];
  risks: RiskItem[];
  notes: NoteItem[];
  filterOptions: {
    statuses: string[];
    priorities: string[];
    assignees: string[];
  };
}

export function getTicketList(params: TicketListParams = {}) {
  return axios.get<TicketListResponse>('/api/admin/tickets', { params });
}

export interface TicketStatisticsResponse {
  shopId: string;
  total: number;
  byStatus: Record<string, number>;
  resolved: number;
  closed: number;
  processing: number;
}

export function getTicketStatistics(params: { shopId?: string } = {}) {
  return axios.get<TicketStatisticsResponse>('/api/admin/tickets/statistics', {
    params,
  });
}

export interface TicketSlaItem {
  ticketNo: string;
  shopId: string;
  title: string;
  status: string;
  priority: string;
  assignee: string;
  risk: string;
}

export interface TicketSlaResponse {
  rows: TicketSlaItem[];
}

export function getTicketSla(params: { shopId?: string } = {}) {
  return axios.get<TicketSlaResponse>('/api/admin/tickets/sla', { params });
}

export interface TicketTimelineItem {
  label: string;
  content: string;
}

export interface TicketAttachmentFile {
  id: string;
  fileName: string;
  fileType: string;
  mimeType: string;
  sizeBytes: number;
  storagePath: string;
  storageProvider: string;
  previewURL: string;
  downloadURL: string;
  createdAt: string;
}

export interface TicketInternalNote {
  id: string;
  content: string;
  createdAt: string;
  author: string;
}

export interface TicketPublicReply {
  id: string;
  content: string;
  attachments: string[];
  attachmentFiles: TicketAttachmentFile[];
  actorName: string;
  isPublic: boolean;
  messageType: string;
  createdAt: string;
}

export interface TicketAssignLog {
  id: string;
  fromAssignee: string;
  toAssignee: string;
  operator: string;
  reason: string;
  createdAt: string;
}

export interface TicketStatusLog {
  id: string;
  fromStatus: string;
  toStatus: string;
  operator: string;
  reason: string;
  createdAt: string;
}

export interface TicketDetailResponse {
  id: string;
  ticketNo: string;
  shopId: string;
  title: string;
  merchantName: string;
  priority: string;
  status: string;
  assigneeName: string;
  description: string;
  attachments: string[];
  attachmentFiles: TicketAttachmentFile[];
  timeline: TicketTimelineItem[];
  sla: {
    firstResponse: string;
    firstResponseRemain: string;
    resolveDeadline: string;
    currentRisk: string;
  };
  internalNoteDraft: string;
  internalNotes: TicketInternalNote[];
  publicReplies: TicketPublicReply[];
  assignLogs: TicketAssignLog[];
  statusLogs: TicketStatusLog[];
}

export function getTicketDetail(id: string) {
  return axios.get<TicketDetailResponse>(`/api/admin/tickets/${id}`);
}

export function updateTicketStatus(id: string, status: string) {
  return axios.post(`/api/admin/tickets/${id}/status`, { status });
}

export function saveTicketInternalNote(id: string, content: string) {
  return axios.post(`/api/admin/tickets/${id}/internal-note`, { content });
}

export function acceptTicket(id: string, reason?: string) {
  return axios.post(`/api/admin/tickets/${id}/accept`, { reason });
}

export function assignTicket(
  id: string,
  assigneeName: string,
  reason?: string
) {
  return axios.post(`/api/admin/tickets/${id}/assign`, {
    assigneeName,
    reason,
  });
}

export function replyTicket(
  id: string,
  payload: {
    content?: string;
    attachments?: string[];
    isPublic?: boolean;
    messageType?: string;
  }
) {
  return axios.post(`/api/admin/tickets/${id}/reply`, payload);
}

export function closeTicket(id: string, reason?: string) {
  return axios.post(`/api/admin/tickets/${id}/close`, { reason });
}

export interface WorkflowListItem {
  id: string;
  workflowCode?: string;
  bizModule?: string;
  requestType?: string;
  workflowName: string;
  category: string;
  version: string;
  runtime: string;
  status: string;
  matchPriority?: number;
  apiKeyId?: string;
  providerCode?: string;
  apiKeyName?: string;
  apiKeyMasked?: string;
}

export interface GovernanceItem {
  label: string;
  content: string;
}

export interface WorkflowListResponse {
  metrics: MetricItem[];
  rows: WorkflowListItem[];
  governance: GovernanceItem[];
}

export function getWorkflowList(
  params: { keyword?: string; status?: string } = {}
) {
  return axios.get<WorkflowListResponse>('/api/admin/workflows', { params });
}

export interface WorkflowSavePayload {
  workflowCode: string;
  bizModule: string;
  requestType: string;
  workflowName: string;
  category?: string;
  matchPriority?: number;
  apiKeyId?: string;
  providerCode?: string;
}

export interface WorkflowVersionItem {
  id: string;
  versionNo: string;
  status: string;
  changeLog: string;
  definitionJson?: string;
  createdBy: string;
  reviewedBy: string;
  publishedBy: string;
  publishedAt: string;
  createdAt: string;
  canDelete?: boolean;
  deleteBlockedReason?: string;
}

export interface WorkflowReviewItem {
  id: string;
  reviewerName: string;
  reviewStatus: string;
  reviewComment: string;
  createdAt: string;
}

export interface WorkflowTestRunItem {
  id: string;
  testType: string;
  testStatus: string;
  summary: string;
  operator: string;
  expectedText?: string;
  actualText?: string;
  assertionStatus?: string;
  assertionSummary?: string;
  workflowRunId?: string;
  createdAt: string;
}

export interface WorkflowQualityStats {
  totalRuns: number;
  successRuns: number;
  failedRuns: number;
  runningRuns: number;
  recent7dRuns: number;
  recent7dFailures: number;
  failureRate: number;
  avgDurationSec: number;
}

export interface AdminAuditLogItem {
  id: string;
  actorUserId: string;
  actorUsername: string;
  actorRole: string;
  action: string;
  targetType: string;
  targetId: string;
  summary: string;
  detail?: Record<string, unknown>;
  ipAddress: string;
  userAgent: string;
  createdAt: string;
}

export interface WorkflowAvailableAPIKey {
  id: string;
  providerCode: string;
  keyName: string;
  maskedKey: string;
  defaultModel: string;
  isActive: boolean;
}

export interface WorkflowDetailResponse {
  id: string;
  workflowCode: string;
  bizModule: string;
  requestType: string;
  workflowName: string;
  category: string;
  matchPriority: number;
  version: string;
  runtime: string;
  status: string;
  description: string;
  apiKeyId?: string;
  providerCode?: string;
  apiKeyName?: string;
  apiKeyMasked?: string;
  apiKeyAvailable?: boolean;
  availableApiKeys?: WorkflowAvailableAPIKey[];
  versions: WorkflowVersionItem[];
  reviews: WorkflowReviewItem[];
  recentTests: WorkflowTestRunItem[];
  qualityStats: WorkflowQualityStats;
  auditLogs: AdminAuditLogItem[];
  publishedVersion: string;
}

export interface WorkflowVersionTestResponse {
  versionNo: string;
  status: string;
  testStatus: string;
  operator: string;
  workflowRunId?: string;
  actualText?: string;
  expectedText?: string;
  assertionStatus?: string;
  assertionSummary?: string;
}

export interface WorkflowVersionListResponse {
  rows: WorkflowVersionItem[];
}

export function createWorkflow(payload: WorkflowSavePayload) {
  return axios.post<WorkflowDetailResponse>('/api/admin/workflows', payload);
}

export function getWorkflowDetail(id: string) {
  return axios.get<WorkflowDetailResponse>(`/api/admin/workflows/${id}`);
}

export function updateWorkflow(id: string, payload: WorkflowSavePayload) {
  return axios.patch<WorkflowDetailResponse>(
    `/api/admin/workflows/${id}`,
    payload
  );
}

export function deleteWorkflow(id: string) {
  return axios.delete(`/api/admin/workflows/${id}`);
}

export function getWorkflowVersions(id: string) {
  return axios.get<WorkflowVersionListResponse>(
    `/api/admin/workflows/${id}/versions`
  );
}

export function getWorkflowVersionDetail(versionId: string) {
  return axios.get<WorkflowVersionItem>(
    `/api/admin/workflows/versions/${versionId}`
  );
}

export function createWorkflowVersion(
  workflowId: string,
  payload: { versionNo: string; definitionJson?: string; changeLog?: string }
) {
  return axios.post<WorkflowVersionItem>(
    `/api/admin/workflows/${workflowId}/versions`,
    payload
  );
}

export function updateWorkflowVersion(
  versionId: string,
  payload: { versionNo?: string; definitionJson?: string; changeLog?: string }
) {
  return axios.patch<WorkflowVersionItem>(
    `/api/admin/workflows/versions/${versionId}`,
    payload
  );
}

export function deleteWorkflowVersion(versionId: string) {
  return axios.delete(`/api/admin/workflows/versions/${versionId}`);
}

export function reviewWorkflowVersion(
  versionId: string,
  payload: { reviewStatus: string; reviewComment?: string }
) {
  return axios.post(
    `/api/admin/workflows/versions/${versionId}/review`,
    payload
  );
}

export function testWorkflowVersion(
  versionId: string,
  payload: {
    testType?: string;
    summary?: string;
    title?: string;
    prompt?: string;
    bizId?: string;
    expectedText?: string;
    input?: Record<string, unknown>;
  } = {}
) {
  return axios.post<WorkflowVersionTestResponse>(
    `/api/admin/workflows/versions/${versionId}/test`,
    payload
  );
}

export function publishWorkflowVersion(
  versionId: string,
  payload: { changeLog?: string } = {}
) {
  return axios.post(
    `/api/admin/workflows/versions/${versionId}/publish`,
    payload
  );
}

export function rollbackWorkflowVersion(
  versionId: string,
  payload: { targetVersionId: string; reason?: string }
) {
  return axios.post(
    `/api/admin/workflows/versions/${versionId}/rollback`,
    payload
  );
}

export interface WorkflowRunListParams {
  status?: string;
  workflowId?: string;
  shopId?: string;
}

export interface WorkflowRunListItem {
  id: string;
  businessEntryId: string;
  businessEntryCode: string;
  workflowId: string;
  workflowName: string;
  versionNo: string;
  bizModule: string;
  bizId: string;
  merchantId: string;
  shopId: string;
  status: string;
  startedAt: string;
  finishedAt: string;
  createdAt: string;
}

export interface WorkflowRunNodeItem {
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
  tokenUsageJson: Record<string, unknown>;
  costAmount: string;
  errorMessage: string;
}

export interface WorkflowRunDetailResponse {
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
  nodes: WorkflowRunNodeItem[];
}

export interface StartAdminWorkflowTestRunExecutionResponse {
  testRunId: string;
  workflowRunId: string;
  testStatus: string;
  workflowStatus: string;
}

export interface WorkflowRunListResponse {
  rows: WorkflowRunListItem[];
}

export function getWorkflowRunList(params: WorkflowRunListParams = {}) {
  return axios.get<WorkflowRunListResponse>('/api/admin/workflows/runs', {
    params,
  });
}

export function getWorkflowRunDetail(id: string) {
  return axios.get<WorkflowRunDetailResponse>(
    `/api/admin/workflows/runs/${id}`
  );
}

export interface AdminWorkflowTestRunListParams {
  workflowId?: string;
  workflowVersionId?: string;
  testStatus?: string;
}

export interface AdminWorkflowTestRunItem {
  id: string;
  workflowId: string;
  workflowName: string;
  workflowVersionId: string;
  versionNo: string;
  runTitle: string;
  testType: string;
  inputType: string;
  ocrEnabled: boolean;
  ocrEngineType: string;
  testStatus: string;
  assetIds: string[];
  rawBlockCount: number;
  recognizedItemCount: number;
  evaluationStatus: string;
  evaluationComment?: string;
  workflowRunId?: string;
  assertionStatus?: string;
  assertionSummary?: string;
  summary: string;
  operatorUserId: string;
  operatorName: string;
  createdAt: string;
  updatedAt?: string;
  finishedAt?: string;
}

export interface AdminWorkflowOCRBlock {
  block_id: string;
  asset_id?: string;
  text: string;
  confidence: number;
  bbox: { x: number; y: number; width: number; height: number };
  line_index?: number;
  paragraph_index?: number;
  metadata?: Record<string, unknown>;
}

export interface AdminWorkflowRecognizedItem {
  item_id: string;
  domain_code?: string;
  metric_code: string;
  metric_title: string;
  biz_date: string;
  value: string;
  unit?: string;
  source_type: string;
  source_asset_id?: string;
  confidence_score: number;
  inferred: boolean;
  needs_user_confirm: boolean;
  raw_block_ids?: string[];
}

export interface AdminWorkflowTestAssetItem {
  id: string;
  fileCode: string;
  originalFileName: string;
  fileExt: string;
  mimeType: string;
  fileSize: number;
  status: string;
  previewUrl?: string;
  downloadUrl?: string;
  createdAt: string;
}

export interface AdminWorkflowTestRunDetailResponse
  extends AdminWorkflowTestRunItem {
  assets: AdminWorkflowTestAssetItem[];
  rawBlocks: AdminWorkflowOCRBlock[];
  recognizedItems: AdminWorkflowRecognizedItem[];
}

export interface AdminWorkflowTestRunListResponse {
  rows: AdminWorkflowTestRunItem[];
}

export interface CreateAdminWorkflowTestRunPayload {
  workflowVersionId: string;
  runTitle?: string;
  testType?: string;
  inputType?: string;
  ocrEnabled?: boolean;
  ocrEngineType?: string;
  summary?: string;
  assetIds?: string[];
}

export interface SubmitAdminWorkflowTestOCRResultPayload {
  engine: {
    engine_type: string;
    engine_version?: string;
    language?: string;
  };
  raw_blocks?: AdminWorkflowOCRBlock[];
  recognized_items?: AdminWorkflowRecognizedItem[];
}

export function getAdminWorkflowTestRunList(
  params: AdminWorkflowTestRunListParams = {}
) {
  return axios.get<AdminWorkflowTestRunListResponse>(
    '/api/admin/workflow-tests/runs',
    { params }
  );
}

export function createAdminWorkflowTestRun(
  payload: CreateAdminWorkflowTestRunPayload
) {
  return axios.post<AdminWorkflowTestRunItem>(
    '/api/admin/workflow-tests/runs',
    payload
  );
}

export function getAdminWorkflowTestRunDetail(id: string) {
  return axios.get<AdminWorkflowTestRunDetailResponse>(
    `/api/admin/workflow-tests/runs/${id}`
  );
}

export function submitAdminWorkflowTestOCRResult(
  id: string,
  payload: SubmitAdminWorkflowTestOCRResultPayload
) {
  return axios.post(`/api/admin/workflow-tests/runs/${id}/ocr-result`, payload);
}

export function uploadAdminWorkflowTestAsset(id: string, data: FormData) {
  return axios.post<{ items: AdminWorkflowTestAssetItem[]; fileCount: number }>(
    `/api/admin/workflow-tests/runs/${id}/upload`,
    data,
    {
      headers: {
        'Content-Type': 'multipart/form-data',
      },
    }
  );
}

export interface AdminWorkflowTestAnalyzeResponse {
  testRunId: string;
  testStatus: string;
  engineType: string;
  rawBlockCount: number;
  recognizedRecordCount: number;
  processedAssetCount: number;
  skippedAssetCount: number;
  language?: string;
}

export function analyzeAdminWorkflowTestRun(
  id: string,
  payload: { engineType: string; language?: string }
) {
  return axios.post<AdminWorkflowTestAnalyzeResponse>(
    `/api/admin/workflow-tests/runs/${id}/analyze`,
    payload
  );
}

export function startAdminWorkflowTestRunExecution(id: string) {
  return axios.post<StartAdminWorkflowTestRunExecutionResponse>(
    `/api/admin/workflow-tests/runs/${id}/execute`
  );
}

export function evaluateAdminWorkflowTestRun(
  id: string,
  payload: { evaluationStatus: string; reviewComment?: string }
) {
  return axios.post(`/api/admin/workflow-tests/runs/${id}/evaluate`, payload);
}

export interface WorkflowProgressEvent {
  type:
    | 'node_start'
    | 'node_finish'
    | 'workflow_complete'
    | 'workflow_error'
    | 'close';
  stepNo: number;
  totalSteps: number;
  nodeCode: string;
  nodeType: string;
  status: string;
  latencyMs: number;
  error?: string;
  timestamp: string;
}

export function subscribeWorkflowTestProgress(
  runId: string,
  onEvent: (event: WorkflowProgressEvent) => void,
  onClose?: () => void
): () => void {
  const token = getToken() || '';
  const url = `${
    axios.defaults.baseURL
  }/api/admin/workflow-tests/runs/${runId}/progress?token=${encodeURIComponent(
    token
  )}`;
  const es = new EventSource(url);
  es.onmessage = (ev: MessageEvent) => {
    try {
      const data = JSON.parse(ev.data) as WorkflowProgressEvent;
      if (data.type === 'close') {
        es.close();
        onClose?.();
        return;
      }
      onEvent(data);
    } catch {
      // ignore parse errors
    }
  };
  es.onerror = () => {
    es.close();
  };
  return () => es.close();
}

export interface WorkflowNodeTemplateListParams {
  keyword?: string;
  category?: string;
  nodeType?: string;
  riskLevel?: string;
  isActive?: string;
  page?: number;
  pageSize?: number;
}

export interface WorkflowNodeTemplateItem {
  id: string;
  templateCode: string;
  templateName: string;
  nodeType: string;
  category: string;
  description: string;
  defaultConfigJson: string;
  inputSchemaJson: string;
  outputSchemaJson: string;
  applicableScopes: string[];
  industryCodes: string[];
  riskLevel: string;
  costLevel: string;
  isBuiltIn: boolean;
  isActive: boolean;
  createdBy: string;
  updatedBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface WorkflowNodeTemplateListResponse {
  rows: WorkflowNodeTemplateItem[];
  total: number;
  page: number;
  pageSize: number;
}

export type WorkflowNodeTemplatePayload = Omit<
  WorkflowNodeTemplateItem,
  'id' | 'createdBy' | 'updatedBy' | 'createdAt' | 'updatedAt'
>;

export function getAdminWorkflowNodeTemplates(
  params: WorkflowNodeTemplateListParams = {}
) {
  return axios.get<WorkflowNodeTemplateListResponse>(
    '/api/admin/workflow-node-templates',
    { params }
  );
}

export function createAdminWorkflowNodeTemplate(
  payload: WorkflowNodeTemplatePayload
) {
  return axios.post<WorkflowNodeTemplateItem>(
    '/api/admin/workflow-node-templates',
    payload
  );
}

export function updateAdminWorkflowNodeTemplate(
  id: string,
  payload: WorkflowNodeTemplatePayload
) {
  return axios.patch<WorkflowNodeTemplateItem>(
    `/api/admin/workflow-node-templates/${id}`,
    payload
  );
}

export function deleteAdminWorkflowNodeTemplate(id: string) {
  return axios.delete(`/api/admin/workflow-node-templates/${id}`);
}

export interface AdminAIRequestListItem {
  requestId: string;
  clientType: string;
  merchantId: string;
  shopId: string;
  userId: string;
  bizModule: string;
  bizId: string;
  workflowId: string;
  workflowRunId: string;
  nodeId: string;
  modelPreset: string;
  modelName: string;
  status: string;
  stream: boolean;
  totalTokens: number;
  promptTokens: number;
  completionTokens: number;
  estimatedCost: string;
  latencyMs: number;
  providerCode: string;
  apiKeyId: string;
  startedAt: string;
  finishedAt: string;
  errorMessage: string;
  errorPreview: string;
  createdAt: string;
}

export interface AdminAIRequestListResponse {
  rows: AdminAIRequestListItem[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
  successCount: number;
  failedCount: number;
  totalCost: string;
  avgLatencyMs: number;
  p95LatencyMs: number;
  clientTypes: string[];
  bizModules: string[];
  modelNames: string[];
}

export interface AdminAIRequestListParams {
  keyword?: string;
  status?: string;
  bizModule?: string;
  client?: string;
  userId?: string;
  modelName?: string;
  timeFrom?: string;
  timeTo?: string;
  page?: number;
  pageSize?: number;
}

export interface AdminAIRequestDetail {
  requestId: string;
  clientType: string;
  userId: string;
  merchantId: string;
  shopId: string;
  bizModule: string;
  bizId: string;
  workflowId: string;
  workflowRunId: string;
  nodeId: string;
  modelPreset: string;
  modelName: string;
  status: string;
  stream: boolean;
  outputPayload: Record<string, unknown> | null;
  startedAt: string;
  finishedAt: string;
  latencyMs: number;
  errorMessage: string;
  createdAt: string;
  totalTokens: number;
  estimatedCost: string;
  providerCode: string;
  apiKeyMasked: string;
}

export function getAdminAIRequestList(params: AdminAIRequestListParams = {}) {
  return axios.get<AdminAIRequestListResponse>('/api/admin/ai/requests', {
    params,
  });
}

export function getAdminAIRequestDetail(requestId: string) {
  return axios.get<AdminAIRequestDetail>('/api/admin/ai/requests/detail', {
    params: { requestId },
  });
}

// 按用户聚合各 AI 模型的调用次数 / Token 用量（用户管理页「AI用量」抽屉）
export interface AdminAIUserUsageModelItem {
  modelName: string;
  requestCount: number;
  successCount: number;
  totalTokens: number;
  promptTokens: number;
  completionTokens: number;
  estimatedCost: string;
}

export interface AdminAIUserUsageResponse {
  rows: AdminAIUserUsageModelItem[];
  requestSum: number;
  tokenSum: number;
  /** 今日（北京时间自然日）请求次数 */
  todayRequests?: number;
  /** 今日（北京时间自然日）Token 用量 */
  todayTokens?: number;
  /** 本月（北京时间自然月）请求次数 */
  monthRequests?: number;
  /** 本月（北京时间自然月）Token 用量 */
  monthTokens?: number;
}

export function getAdminAIUserUsage(userId: string) {
  return axios.get<AdminAIUserUsageResponse>('/api/admin/ai/usage/user', {
    params: { userId },
  });
}

export interface AIBillingDimensionItem {
  dimension: string;
  requestCount: number;
  totalTokens: number;
  totalCost: string;
}

export interface AIBillingLedgerItem {
  id: string;
  merchantId: string;
  shopId: string;
  userId: string;
  requestId: string;
  workflowRunId: string;
  bizModule: string;
  modelName: string;
  totalTokens: number;
  estimatedCost: string;
  settlementCost: string;
  billingStatus: string;
  createdAt: string;
}

export interface AdminAIBillingStatisticsResponse {
  summary: {
    shopId: string;
    merchantCount: number;
    requestCount: number;
    totalTokens: number;
    totalCost: string;
    settlementCost: string;
  };
  byMerchant: AIBillingDimensionItem[];
  byModel: AIBillingDimensionItem[];
  byModule: AIBillingDimensionItem[];
  recentRows: AIBillingLedgerItem[];
}

export function getAdminAIBillingStatistics(params: { shopId?: string } = {}) {
  return axios.get<AdminAIBillingStatisticsResponse>(
    '/api/admin/ai-billing/statistics',
    { params }
  );
}

export function clearAdminAIBillingLedger(payload: {
  shopId?: string;
  confirm: string;
}) {
  return axios.post<{
    rowsDeleted: number;
    shopId: string;
    scope: string;
    note: string;
  }>('/api/admin/ai-billing/clear', payload);
}

export interface AIUsageDimensionItem {
  dimension: string;
  requestCount: number;
  totalTokens: number;
  totalCost: string;
}

export interface AIUsageDailyItem {
  statDate: string;
  merchantId: string;
  shopId: string;
  userId: string;
  bizModule: string;
  modelName: string;
  requestCount: number;
  totalTokens: number;
  totalCost: string;
}

export interface AIUsageOverviewCardItem {
  key: string;
  title: string;
  value: string;
  hint: string;
  status: string;
}

export interface AIProviderRuntimeSummaryItem {
  totalProviders: number;
  readyProviders: number;
  missingApiKeyProviders: number;
  missingBaseUrlProviders: number;
  balanceConfiguredProviders: number;
}

export interface AIProviderRuntimeStatusItem {
  providerCode: string;
  baseUrl: string;
  timeoutMs: number;
  apiKeyConfigured: boolean;
  ready: boolean;
  status: string;
  message: string;
  activeModelCount: number;
  activeModels: string[];
  tokenBalance?: string;
  creditBalance?: string;
  balanceUpdatedAt?: string;
}

export interface AIUsageRiskDecision {
  level?: string;
  action?: string;
  tokenUsagePercent?: number;
  costUsagePercent?: number;
  message?: string;
}

export interface AdminAIUsageStatisticsResponse {
  shopId: string;
  merchantCount: number;
  requestCount: number;
  totalTokens: number;
  totalCost: string;
  todayRequestCount: number;
  todayTokens: number;
  todayCost: string;
  monthlyRequestCount: number;
  monthlyTokens: number;
  monthlyCost: string;
  byBizModule: AIUsageDailyItem[];
  byBizModuleSummary: AIUsageDimensionItem[];
  byProvider: AIUsageDimensionItem[];
  byModel: AIUsageDimensionItem[];
  providerRuntime: AIProviderRuntimeStatusItem[];
  runtimeSummary: AIProviderRuntimeSummaryItem;
  overviewCards: AIUsageOverviewCardItem[];
  riskDecision: AIUsageRiskDecision;
}

export function getAdminAIUsageStatistics(params: { shopId?: string } = {}) {
  return axios.get<AdminAIUsageStatisticsResponse>(
    '/api/admin/ai/usage/statistics',
    { params }
  );
}

export function clearAdminAIUsageStatistics(payload: {
  shopId?: string;
  confirm: string;
}) {
  return axios.post<{
    rowsDeleted: number;
    shopId: string;
    scope: string;
    note: string;
  }>('/api/admin/ai/usage/clear', payload);
}

export interface AdminAIProviderRuntimeResponse {
  rows: AIProviderRuntimeStatusItem[];
  readyCount: number;
  totalCount: number;
  serverReady: boolean;
}

export interface AIProviderAPIKeyItem {
  id: string;
  providerCode: string;
  keyName: string;
  maskedKey: string;
  baseUrl: string;
  defaultModelName?: string;
  priority: number;
  isBackup: boolean;
  isActive: boolean;
  lastUsedAt?: string;
  lastFailedAt?: string;
  lastError?: string;
  consecutiveFailures: number;
  totalFailures: number;
  notes: string;
  lowBalanceThreshold: number;
  lastBalanceTotal: number;
  lastBalanceCurrency: string;
  lastBalanceStatus: string;
  lastBalanceAt?: string;
  lastBalanceError?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AIProviderAPIKeyPayload {
  providerCode: string;
  keyName: string;
  apiKey: string;
  baseUrl: string;
  defaultModelName?: string;
  priority: number;
  isBackup: boolean;
  isActive: boolean;
  notes: string;
  lowBalanceThreshold?: number;
}

export interface AdminAIProviderAPIKeyListResponse {
  rows: AIProviderAPIKeyItem[];
  providerOptions: string[];
  activeCount: number;
  backupCount: number;
  providerCount: number;
  failureKeyCount: number;
  envFallbackNotes: string;
}

export function getAdminAIProviderAPIKeys(
  params: { providerCode?: string; isActive?: string } = {}
) {
  return axios.get<AdminAIProviderAPIKeyListResponse>(
    '/api/admin/ai/api-keys',
    {
      params,
    }
  );
}

export function createAdminAIProviderAPIKey(payload: AIProviderAPIKeyPayload) {
  return axios.post<AIProviderAPIKeyItem>('/api/admin/ai/api-keys', payload);
}

export function updateAdminAIProviderAPIKey(
  id: string,
  payload: AIProviderAPIKeyPayload
) {
  return axios.patch<AIProviderAPIKeyItem>(
    `/api/admin/ai/api-keys/${id}`,
    payload
  );
}

export interface AIProviderAPIKeyTestPayload {
  keyId?: string;
  providerCode?: string;
  apiKey?: string;
  baseUrl?: string;
  modelName?: string;
  prompt?: string;
}

export interface AIProviderAPIKeyTestResult {
  success: boolean;
  providerCode: string;
  modelName: string;
  baseUrl: string;
  statusCode: number;
  latencyMs: number;
  outputText?: string;
  errorMessage?: string;
  errorCode?: number;
}

export function testAdminAIProviderAPIKey(
  payload: AIProviderAPIKeyTestPayload
) {
  return axios.post<AIProviderAPIKeyTestResult>(
    '/api/admin/ai/api-keys/test',
    payload
  );
}

export function deleteAdminAIProviderAPIKey(id: string) {
  return axios.delete(`/api/admin/ai/api-keys/${id}`);
}

export interface AIModelConfigItem {
  id: string;
  providerCode: string;
  modelName: string;
  displayName: string;
  inputUnitPrice: string;
  outputUnitPrice: string;
  maxContextTokens: number;
  supportsStream: boolean;
  supportsTools: boolean;
  isActive: boolean;
}

export function listAdminAIModels(params?: { providerCode?: string }) {
  return axios.get<{ rows: AIModelConfigItem[] }>('/api/admin/ai/models', {
    params,
  });
}

export interface AIProviderAPIKeyBalanceItem {
  currency: string;
  totalBalance: string;
  grantedBalance: string;
  topUpBalance: string;
}

export interface AIProviderAPIKeyBalanceResult {
  success: boolean;
  providerCode: string;
  baseUrl: string;
  isAvailable: boolean;
  statusCode: number;
  latencyMs: number;
  balances: AIProviderAPIKeyBalanceItem[];
  rawResponse?: string;
  endpoint?: string;
  errorMessage?: string;
  supportNote?: string;
  supportedByData: boolean;
}

export function checkAdminAIProviderAPIKeyBalance(payload: {
  keyId?: string;
  providerCode?: string;
  apiKey?: string;
  baseUrl?: string;
}) {
  return axios.post<AIProviderAPIKeyBalanceResult>(
    '/api/admin/ai/api-keys/balance',
    payload
  );
}

export function refreshAllAdminAIProviderAPIKeyBalances() {
  return axios.post<{ triggered: boolean; note: string }>(
    '/api/admin/ai/api-keys/balance/refresh-all',
    {}
  );
}

export interface AIRiskPolicyItem {
  id: string;
  policyCode: string;
  policyName: string;
  tokenSoftLimit: number;
  tokenCriticalLimit: number;
  monthlyCostSoftLimit: string;
  monthlyCostCriticalLimit: string;
  riskDelayMs: number;
  lowCostModelName: string;
  isActive: boolean;
  source: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface AIRiskPolicyAvailableModelItem {
  modelName: string;
  displayName: string;
  providerCode: string;
}

export interface AIRiskPolicyUsageSnapshot {
  todayRequestCount: number;
  todayTokens: number;
  todayCost: string;
  monthlyRequestCount: number;
  monthlyTokens: number;
  monthlyCost: string;
}

export interface AIRiskPolicyHistoryChangeItem {
  field: string;
  label: string;
  before: string;
  after: string;
}

export interface AIRiskPolicyHistoryItem {
  id: string;
  actorUserId: string;
  actorUsername: string;
  actorRole: string;
  action: string;
  targetType: string;
  targetId: string;
  summary: string;
  ipAddress: string;
  userAgent: string;
  createdAt: string;
  detail?: Record<string, unknown>;
  changes: AIRiskPolicyHistoryChangeItem[];
}

export interface AdminAIRiskPolicyResponse {
  policy: AIRiskPolicyItem;
  availableModels: AIRiskPolicyAvailableModelItem[];
  currentDecision: AIUsageRiskDecision;
  runtimeSummary: AIProviderRuntimeSummaryItem;
  usageSnapshot: AIRiskPolicyUsageSnapshot;
  historyPreview: AIRiskPolicyHistoryItem[];
  filterOptions: {
    decisionLevels: string[];
    actions: string[];
    historyLimitOptions: number[];
  };
}

export function getAdminAIProviderRuntime() {
  return axios.get<AdminAIProviderRuntimeResponse>(
    '/api/admin/ai/providers/runtime'
  );
}

export function getAdminAIRiskPolicy() {
  return axios.get<AdminAIRiskPolicyResponse>('/api/admin/ai/risk-policy');
}

export function updateAdminAIRiskPolicy(payload: AIRiskPolicyItem) {
  return axios.post<AIRiskPolicyItem>('/api/admin/ai/risk-policy', payload);
}

export interface AIQuotaRuleItem {
  id: string;
  scopeType: string;
  scopeId: string;
  bizModule: string;
  dailyRequestLimit: number;
  dailyTokenLimit: number;
  monthlyCostLimit: string;
  isActive: boolean;
  createdAt: string;
}

export interface AIQuotaRuleListResponse {
  rows: AIQuotaRuleItem[];
}

export interface AIQuotaAccountItem {
  id: string;
  scopeType: string;
  scopeId: string;
  quotaType: string;
  totalAmount: string;
  usedAmount: string;
  remainingAmount: string;
  periodType: string;
  periodStart: string;
  periodEnd: string;
  updatedAt: string;
  createdAt: string;
}

export interface AIQuotaTransactionItem {
  id: string;
  scopeType: string;
  scopeId: string;
  requestId: string;
  workflowRunId: string;
  transactionType: string;
  quotaType: string;
  amount: string;
  beforeAmount: string;
  afterAmount: string;
  createdAt: string;
}

export interface AdminAIQuotaAdjustResponse {
  account: AIQuotaAccountItem;
  transaction: AIQuotaTransactionItem;
}

export interface AIBudgetRuleItem {
  id: string;
  scopeType: string;
  scopeId: string;
  budgetType: string;
  budgetAmount: string;
  warnThresholds: number[];
  isActive: boolean;
  currentSpent?: string;
  usagePercent?: number;
  alertLevel?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AIBudgetRuleListResponse {
  rows: AIBudgetRuleItem[];
}

export interface AIBudgetAlertItem {
  id: string;
  scopeType: string;
  scopeId: string;
  budgetRuleId: string;
  alertLevel: string;
  message: string;
  status: string;
  createdAt: string;
}

export interface AIBudgetAlertListResponse {
  rows: AIBudgetAlertItem[];
}

export function getAdminAIQuotaRules() {
  return axios.get<AIQuotaRuleListResponse>('/api/admin/ai/quotas');
}

export function createAdminAIQuotaRule(
  payload: Omit<AIQuotaRuleItem, 'id' | 'createdAt'>
) {
  return axios.post<AIQuotaRuleItem>('/api/admin/ai/quotas', payload);
}

export function adjustAdminAIQuota(payload: {
  scopeType: string;
  scopeId: string;
  quotaType: string;
  transactionType: string;
  amount: string;
  periodType: string;
  periodStart?: string;
  periodEnd?: string;
  requestId?: string;
  workflowRunId?: string;
}) {
  return axios.post<AdminAIQuotaAdjustResponse>(
    '/api/admin/ai-quotas/adjust',
    payload
  );
}

export function getAdminAIBudgets(
  params: { scopeType?: string; scopeId?: string; shopId?: string } = {}
) {
  return axios.get<AIBudgetRuleListResponse>('/api/admin/ai-budgets', {
    params,
  });
}

export function createAdminAIBudget(
  payload: Omit<AIBudgetRuleItem, 'id' | 'createdAt' | 'updatedAt'>
) {
  return axios.post<AIBudgetRuleItem>('/api/admin/ai-budgets', payload);
}

export function updateAdminAIBudget(
  id: string,
  payload: Omit<AIBudgetRuleItem, 'id' | 'createdAt' | 'updatedAt'>
) {
  return axios.patch<AIBudgetRuleItem>(`/api/admin/ai-budgets/${id}`, payload);
}

export function getAdminAIBudgetAlerts(
  params: {
    scopeType?: string;
    scopeId?: string;
    shopId?: string;
    status?: string;
  } = {}
) {
  return axios.get<AIBudgetAlertListResponse>('/api/admin/ai-budget-alerts', {
    params,
  });
}

export interface NotificationTemplateListParams {
  channel?: string;
  eventCode?: string;
  keyword?: string;
  isActive?: string;
}

export interface NotificationTemplateItem {
  id: string;
  templateCode: string;
  templateName: string;
  eventCode: string;
  channel: string;
  titleTemplate: string;
  contentTemplate: string;
  variablesJson: string[];
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface NotificationTemplateListResponse {
  rows: NotificationTemplateItem[];
}

export type NotificationTemplatePayload = Omit<
  NotificationTemplateItem,
  'id' | 'createdAt' | 'updatedAt'
>;

export function getAdminNotificationTemplates(
  params: NotificationTemplateListParams = {}
) {
  return axios.get<NotificationTemplateListResponse>(
    '/api/admin/notification-templates',
    { params }
  );
}

export function createAdminNotificationTemplate(
  payload: NotificationTemplatePayload
) {
  return axios.post<NotificationTemplateItem>(
    '/api/admin/notification-templates',
    payload
  );
}

export function updateAdminNotificationTemplate(
  id: string,
  payload: NotificationTemplatePayload
) {
  return axios.patch<NotificationTemplateItem>(
    `/api/admin/notification-templates/${id}`,
    payload
  );
}

export interface AdminAuditLogListParams {
  action?: string;
  actorUserId?: string;
  targetType?: string;
}

export interface AdminAuditLogListResponse {
  rows: AdminAuditLogItem[];
}

export function getAdminAuditLogs(params: AdminAuditLogListParams = {}) {
  return axios.get<AdminAuditLogListResponse>('/api/admin/audit-logs', {
    params,
  });
}

// ===== 行业绑定管理 =====

export interface IndustryBindingItem {
  id: string;
  userId: string;
  merchantId: string;
  userName: string;
  userPhone: string;
  industryCode: string;
  industryName: string;
  subIndustry: string;
  boundAt: string;
  todayRequests: number;
}

export interface IndustryBindingListResponse {
  rows: IndustryBindingItem[];
  total: number;
}

export function getAdminIndustryBindings(params: { search?: string } = {}) {
  return axios.get<IndustryBindingListResponse>(
    '/api/admin/industry-bindings',
    {
      params,
    }
  );
}

export function updateAdminIndustryBinding(
  userId: string,
  industryName: string,
  subIndustry?: string
) {
  return axios.put(`/api/admin/industry-bindings/${userId}`, {
    industryName,
    subIndustry,
  });
}

export function deleteAdminIndustryBinding(userId: string) {
  return axios.delete(`/api/admin/industry-bindings/${userId}`);
}

export function resetAdminIndustryDailyRequest(userId: string) {
  return axios.post(
    `/api/admin/industry-bindings/${userId}/reset-daily-request`
  );
}

// ===== 商户品牌列表（管理后台设置，用户端下拉选择） =====

export function getAdminMerchantBrands(userId: string) {
  return axios.get<{ brands: string[] }>(
    `/api/admin/merchant-brands/${userId}`
  );
}

export function updateAdminMerchantBrands(userId: string, brands: string[]) {
  return axios.put<{ brands: string[] }>(
    `/api/admin/merchant-brands/${userId}`,
    { brands }
  );
}

// ===== 竞品品牌列表（0-20 个，用户/管理后台设置，用于竞品分析生成） =====

export function getAdminCompetitorBrands(userId: string) {
  return axios.get<{ brands: string[] }>(
    `/api/admin/competitor-brands/${userId}`
  );
}

export function updateAdminCompetitorBrands(userId: string, brands: string[]) {
  return axios.put<{ brands: string[] }>(
    `/api/admin/competitor-brands/${userId}`,
    { brands }
  );
}

// ===== 用户每日 Token 用量 =====

export interface MerchantTokenUsageItem {
  userId: string;
  merchantId: string;
  totalTokens: number;
  requestCount: number;
}

export interface MerchantTokenUsageResponse {
  rows: MerchantTokenUsageItem[];
}

export function getAdminMerchantTokenUsage() {
  return axios.get<MerchantTokenUsageResponse>(
    '/api/admin/merchants/token-usage'
  );
}

export interface IndustryCatalogItem {
  id: string;
  industryCode: string;
  industryName: string;
  industryNameEn: string;
  sortOrder: number;
  isActive: number;
}

export function getIndustryCatalog() {
  return axios.get<{ catalog: IndustryCatalogItem[] }>('/api/industry/catalog');
}

// ===== 采集脚本管理（管理员动态编排客户端采集脚本，存 Go 后端数据库，客户端按步骤执行） =====

export const COLLECT_SCRIPT_ACTIONS = [
  { value: 'navigate', label: 'navigate（导航）' },
  { value: 'click', label: 'click（点击）' },
  { value: 'input', label: 'input（输入）' },
  { value: 'wait', label: 'wait（等待）' },
  { value: 'evaluate_js', label: 'evaluate_js（执行脚本）' },
  { value: 'extract', label: 'extract（提取）' },
  { value: 'screenshot', label: 'screenshot（截图）' },
  { value: 'download', label: 'download（下载）' },
  { value: 'collect_data', label: 'collect_data（采集数据）' },
  { value: 'collect_shop_data', label: 'collect_shop_data（采集店铺数据）' },
  { value: 'collect_products', label: 'collect_products（采集商品）' },
  {
    value: 'collect_product_analytics',
    label: 'collect_product_analytics（采集商品分析）',
  },
  { value: 'emit', label: 'emit（触发事件）' },
];

export const COLLECT_SCRIPT_ON_ERROR = [
  { value: 'fail', label: 'fail（失败即中止）' },
  { value: 'continue', label: 'continue（忽略继续）' },
];

export interface CollectScriptStep {
  seq: number;
  action: string;
  name: string;
  args?: Record<string, unknown>;
  outputKey?: string;
  retryCount?: number;
  onError?: string;
}

export interface CollectScriptListItem {
  id: string;
  scriptCode: string;
  scriptName: string;
  description: string;
  status: string;
  versionNo: number;
  stepCount: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
}

export interface CollectScriptDetail {
  id: string;
  scriptCode: string;
  scriptName: string;
  description: string;
  status: string;
  versionNo: number;
  steps: CollectScriptStep[];
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
}

export interface CollectScriptListResponse {
  list: CollectScriptListItem[];
}

export interface CollectScriptPayload {
  scriptName: string;
  description?: string;
  steps: CollectScriptStep[];
}

export function getAdminCollectScripts(params: { status?: string } = {}) {
  return axios.get<CollectScriptListResponse>('/api/admin/collect-scripts', {
    params,
  });
}

export function createAdminCollectScript(payload: {
  scriptCode: string;
  scriptName: string;
  description?: string;
  steps: CollectScriptStep[];
}) {
  return axios.post<{ id: string; scriptCode: string; status: string }>(
    '/api/admin/collect-scripts',
    payload
  );
}

export function getAdminCollectScript(id: string) {
  return axios.get<CollectScriptDetail>(
    `/api/admin/collect-scripts/${id}`
  );
}

export function updateAdminCollectScript(
  id: string,
  payload: CollectScriptPayload
) {
  return axios.put<{ id: string; status: string }>(
    `/api/admin/collect-scripts/${id}`,
    payload
  );
}

export function deleteAdminCollectScript(id: string) {
  return axios.delete<{ id: string; deleted: boolean }>(
    `/api/admin/collect-scripts/${id}`
  );
}

export function publishAdminCollectScript(id: string) {
  return axios.post<{ id: string; status: string; versionNo: number }>(
    `/api/admin/collect-scripts/${id}/publish`
  );
}

export interface CollectScriptRunItem {
  id: string;
  scriptId: string;
  scriptCode: string;
  scriptVersion: number;
  merchantId: string;
  shopId: string;
  status: string;
  errorMessage?: string;
  startedAt: string;
  updatedAt: string;
  finishedAt?: string;
}

export interface CollectScriptRunDetail extends CollectScriptRunItem {
  stepsResult: Array<Record<string, unknown>>;
}

export function getAdminCollectScriptRuns(params: {
  scriptCode?: string;
  status?: string;
  limit?: number;
} = {}) {
  return axios.get<{ list: CollectScriptRunItem[] }>(
    '/api/admin/collect-script-runs',
    { params }
  );
}

export function getAdminCollectScriptRunDetail(runId: string) {
  return axios.get<CollectScriptRunDetail>(
    `/api/admin/collect-script-runs/${runId}`
  );
}

// ---- 采集流程组（Collect Flow Groups）：仅维护待识别页面 URL 列表，取代采集脚本 ----

export interface CollectFlowPage {
  seq: number;
  url: string;
  pageType?: string;
  sourceType?: string;
  /** 采集模式：空/classify = DOM XML 交 AI 单页归类并并入日报；structured = 结构化直采（脚本自行交互提取，按 sourceType 单独入库，必须填写 sourceType） */
  collectMode?: string;
  /** 自定义「提取 DOM XML」JS 片段，为空客户端用内置通用脚本；collectMode=structured 时为自包含采集脚本（返回 { summary, dataGroups }，可用占位符 {{subIndustry}}/{{factDate}}） */
  extractScript?: string;
  /** 自定义「翻页」JS 片段，为空客户端用内置通用脚本 */
  paginateScript?: string;
  /** 自定义「选择昨日日期」JS 片段，为空客户端用内置通用脚本 */
  dateScript?: string;
}

export interface CollectFlowListItem {
  id: string;
  flowCode: string;
  flowName: string;
  description: string;
  status: string;
  versionNo: number;
  pageCount: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
}

export interface CollectFlowLoginPolicy {
  /** 可选的登录检测 JS，返回未登录匹配词（空串=已登录）；缺省客户端回退内置默认 */
  loginCheckJs?: string;
  /** 未登录时的处理动作（跳转 + 是否停止采集） */
  onNotLoggedIn?: {
    goto?: string;
    stop?: boolean;
  };
}

export interface CollectFlowDetail {
  id: string;
  flowCode: string;
  flowName: string;
  description: string;
  status: string;
  versionNo: number;
  pages: CollectFlowPage[];
  /** 流程级登录策略（纯配置驱动，随流程组下发） */
  policy?: CollectFlowLoginPolicy;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
}

export function getAdminCollectFlows(params: { status?: string } = {}) {
  return axios.get<{ list: CollectFlowListItem[] }>(
    '/api/admin/collect-flows',
    { params }
  );
}

export function createAdminCollectFlow(payload: {
  flowCode: string;
  flowName: string;
  description?: string;
  pages: CollectFlowPage[];
  policy?: CollectFlowLoginPolicy;
}) {
  return axios.post<{ id: string; flowCode: string; status: string }>(
    '/api/admin/collect-flows',
    payload
  );
}

export function getAdminCollectFlow(id: string) {
  return axios.get<CollectFlowDetail>(`/api/admin/collect-flows/${id}`);
}

export function updateAdminCollectFlow(
  id: string,
  payload: {
    flowName: string;
    description?: string;
    pages: CollectFlowPage[];
    policy?: CollectFlowLoginPolicy;
  }
) {
  return axios.put<{ id: string; status: string }>(
    `/api/admin/collect-flows/${id}`,
    payload
  );
}

export function deleteAdminCollectFlow(id: string) {
  return axios.delete<{ id: string; deleted: boolean }>(
    `/api/admin/collect-flows/${id}`
  );
}

export function publishAdminCollectFlow(id: string) {
  return axios.post<{ id: string; status: string; versionNo: number }>(
    `/api/admin/collect-flows/${id}/publish`
  );
}

export interface CollectFlowRunItem {
  id: string;
  flowId: string;
  flowCode: string;
  flowVersion: number;
  merchantId: string;
  shopId: string;
  factDate: string;
  status: string;
  errorMessage?: string;
  startedAt: string;
  updatedAt: string;
  finishedAt?: string;
}

export interface CollectFlowRunDetail extends CollectFlowRunItem {
  pagesResult: Array<Record<string, unknown>>;
  summary?: unknown;
}

export function getAdminCollectFlowRuns(params: {
  flowCode?: string;
  status?: string;
  limit?: number;
} = {}) {
  return axios.get<{ list: CollectFlowRunItem[] }>(
    '/api/admin/collect-flow-runs',
    { params }
  );
}

export function getAdminCollectFlowRunDetail(runId: string) {
  return axios.get<CollectFlowRunDetail>(
    `/api/admin/collect-flow-runs/${runId}`
  );
}

// ---- 客户端采集/上传日志（client_sync_logs）：客户端异步上报，供用户与管理员排查 ----

export interface ClientLogItem {
  userId: string;
  merchantId: string;
  channel: string;
  level: string;
  message: string;
  runId: string;
  clientVersion: string;
  createdAt: string;
}

export interface ClientLogListResponse {
  list: ClientLogItem[];
  total: number;
  page: number;
  pageSize: number;
}

export function getAdminClientLogs(params: {
  userId?: string;
  level?: string;
  channel?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
} = {}) {
  return axios.get<ClientLogListResponse>('/api/admin/client-logs', {
    params,
  });
}

// ===== 邀请注册链接管理 =====

export type InviteCodeStatus = 'active' | 'used' | 'revoked' | 'expired';

export interface InviteCodeItem {
  id: string;
  token: string;
  createdBy: string;
  status: InviteCodeStatus;
  usedBy: string;
  remark: string;
  inviteUrl: string;
  createdAt: string;
  expiresAt?: string;
  usedAt?: string;
}

export interface InviteCodeListResponse {
  list: InviteCodeItem[];
}

export function getAdminInviteCodes() {
  return axios.get<InviteCodeListResponse>('/api/admin/invite-codes');
}

export function createAdminInviteCode(payload: {
  remark?: string;
  expiresAt?: string;
}) {
  return axios.post<{ id: string; token: string; inviteUrl: string }>(
    '/api/admin/invite-codes',
    payload
  );
}

export function updateAdminInviteCode(
  id: string,
  payload: { remark?: string; status?: string }
) {
  return axios.patch<{ id: string; updated: boolean }>(
    `/api/admin/invite-codes/${id}`,
    payload
  );
}

export function deleteAdminInviteCode(id: string) {
  return axios.delete<{ id: string; deleted: boolean }>(
    `/api/admin/invite-codes/${id}`
  );
}

// ===== 法律文件管理（注册协议 / 免责声明） =====

export type LegalDocumentStatus = 'published' | 'draft';

export interface LegalDocumentItem {
  id: string;
  code: string;
  title: string;
  status: LegalDocumentStatus;
  version: string;
  updatedAt: string;
}

export interface LegalDocumentDetail extends LegalDocumentItem {
  content: string;
}

export interface LegalDocumentListResponse {
  list: LegalDocumentItem[];
}

export function getAdminLegalDocuments() {
  return axios.get<LegalDocumentListResponse>('/api/admin/legal-documents');
}

export function getAdminLegalDocument(id: string) {
  return axios.get<LegalDocumentDetail>(`/api/admin/legal-documents/${id}`);
}

export function createAdminLegalDocument(payload: {
  code: string;
  title: string;
  content: string;
  status: LegalDocumentStatus;
}) {
  return axios.post<{ id: string }>('/api/admin/legal-documents', payload);
}

export function updateAdminLegalDocument(
  id: string,
  payload: { title?: string; content?: string; status?: LegalDocumentStatus }
) {
  return axios.patch<{ id: string; updated: boolean }>(
    `/api/admin/legal-documents/${id}`,
    payload
  );
}

export function deleteAdminLegalDocument(id: string) {
  return axios.delete<{ id: string; deleted: boolean }>(
    `/api/admin/legal-documents/${id}`
  );
}
