/**
 * 行业数据 API 辅助层
 *
 * 对接 Go 后端 /api/industry/* 路由，使用 apiJSON 自动处理认证与响应格式。
 * 类型定义与后端 industry_data.go 的 JSON 协议保持一致。
 */

import { withApiPrefix } from "./build-env";
import { apiJSON, getAuthToken } from "./api-fetch";

// ===== 行业类目 =====

export interface IndustryCatalogItem {
  id: string;
  industryCode: string;
  industryName: string;
  industryNameEn: string;
  parentCode: string;
  sortOrder: number;
  isActive: number;
  description: string;
}

export async function fetchIndustryCatalog(): Promise<IndustryCatalogItem[]> {
  const res = await apiJSON<{ catalog: IndustryCatalogItem[] }>(
    "/api/industry/catalog"
  );
  return res?.catalog ?? [];
}

// ===== 用户绑定 =====

export interface UserIndustryBinding {
  id: string;
  userId: string;
  merchantId: string;
  industryCode: string;
  industryName: string;
  subIndustry: string;
  boundAt: string;
}

// 轻量读取请求超时：fetch 默认无超时，本地开发代理链路偶发长挂起（ETIMEDOUT）会令
// 初始加载永久停在「加载中」。绑定/最新数据/榜单均为轻量 DB 读，超时后抛
// TimeoutError（AbortSignal.timeout 的错误名为 TimeoutError，消息为 "signal timed out"），
// 由页面统一展示错误 + 重试（生成 POST 与 SSE 订阅保持无超时，不受影响）。
// 30s：首次进入行业数据页时会同时触发绑定校验 + 最新数据（单次响应可达 200KB+），
// 叠加 token 过期后的自动刷新，20s 在弱网/冷链路下会被误判超时（2026-11-02 实测）。
const LIGHT_READ_TIMEOUT_MS = 30000;

export async function fetchUserBinding(): Promise<UserIndustryBinding | null> {
  const res = await apiJSON<{ binding: UserIndustryBinding | null }>(
    "/api/industry/binding",
    { signal: AbortSignal.timeout(LIGHT_READ_TIMEOUT_MS) }
  );
  return res?.binding ?? null;
}

// ===== 竞品品牌（0-20 个，用户/管理后台设置，用于竞品分析生成） =====

/** 读取当前用户竞品品牌列表 */
export async function fetchCompetitorBrands(): Promise<string[]> {
  const res = await apiJSON<{ brands: string[] }>(
    "/api/merchant/competitor-brands"
  );
  return Array.isArray(res?.brands) ? res.brands : [];
}

/** 保存当前用户竞品品牌列表（全量覆盖，后端最多保留 20 个） */
export async function saveCompetitorBrands(brands: string[]): Promise<string[]> {
  const res = await apiJSON<{ brands: string[] }>(
    "/api/merchant/competitor-brands",
    {
      method: "PUT",
      body: JSON.stringify({ brands }),
    }
  );
  return Array.isArray(res?.brands) ? res.brands : [];
}

// ===== 用户权限 =====

/**
 * 用户权限标识（仅取行业数据相关字段）。
 *
 * 后端 `GET /api/auth/permissions` 返回 `{ userId, merchantId, roleCode, permissions[], hasAllCategories, ... }`，
 * 其中 `hasAllCategories` 为「全类目数据」权限标识：拥有该权限的用户可在已绑定行业后随时切换行业并重新生成报告。
 */
export interface UserPermissions {
  hasAllCategories: boolean;
  roleCode?: string;
}

export async function fetchUserPermissions(): Promise<UserPermissions> {
  const res = await apiJSON<UserPermissions>("/api/auth/permissions");
  return {
    hasAllCategories: Boolean(res?.hasAllCategories),
    roleCode: res?.roleCode,
  };
}

/**
 * 绑定或切换行业。
 *
 * - 首次绑定：后端 INSERT 新绑定记录，返回 `{ binding, switched: false }`；
 * - 已绑定且用户拥有「全类目数据」权限：后端 UPDATE 现有绑定（行业切换），返回 `{ binding, switched: true }`；
 * - 已绑定但无权限：后端返回 403，apiJSON 会抛出错误 "您已绑定行业，绑定后不可更改"。
 *
 * @param industryCode 行业 code（预设类目 code 或 CUSTOM_ 开头的自定义 code）
 * @param industryName 自定义行业名称（仅自定义行业时传）
 * @param subIndustry  可选细分行业（如「口红」「面霜」），让 AI 分析更精准
 */
export async function bindIndustry(
  industryCode: string,
  industryName?: string,
  subIndustry?: string
): Promise<{ binding: UserIndustryBinding; switched: boolean }> {
  const payload: Record<string, string> = { industryCode };
  if (industryName) payload.industryName = industryName;
  if (subIndustry) payload.subIndustry = subIndustry;
  const res = await apiJSON<{ binding: UserIndustryBinding; switched: boolean }>(
    "/api/industry/bind",
    {
      method: "POST",
      body: JSON.stringify(payload),
    }
  );
  return {
    binding: res.binding,
    switched: Boolean(res.switched),
  };
}

/**
 * 仅更新用户细分行业（不改动行业本身），已绑定用户均可调用。
 *
 * 用于已绑定状态下随时补充/修改细分行业（如「口红」「面霜」），让 AI 分析更精准。
 * 与 bindIndustry 不同：不要求「全类目数据」权限。
 */
export async function updateSubIndustry(
  subIndustry: string
): Promise<{ binding: UserIndustryBinding }> {
  const res = await apiJSON<{ binding: UserIndustryBinding }>(
    "/api/industry/sub-industry",
    {
      method: "POST",
      body: JSON.stringify({ subIndustry }),
    }
  );
  return { binding: res.binding };
}

// ===== 行业数据 =====

export type ChartType = "line" | "bar" | "pie" | "radar" | "area";
export type ChartCategory =
  | "history"
  | "recent"
  | "future"
  | "summary"
  | "product"
  | "ad"
  | "persona"
  | "competitor"
  | "policy"
  | "financial"
  | "after_sales"
  | "regional";

export interface IndustryChart {
  id: string;
  title: string;
  type: ChartType;
  category: ChartCategory;
  description: string;
  xAxis?: { label: string; data: string[] };
  series?: { name: string; data: number[] }[];
  data?: { name: string; value: number }[];
  unit?: string;
}

export type ListType = "rank" | "table" | "timeline";
export type ColumnType =
  | "text"
  | "number"
  | "rank"
  | "trend"
  | "percent"
  | "currency"
  | "date"
  | "tag";

export interface IndustryDataList {
  id: string;
  title: string;
  category: ChartCategory;
  description: string;
  list_type: ListType;
  columns: { key: string; label: string; type: ColumnType }[];
  rows: Record<string, unknown>[];
}

export interface IndustryDailyData {
  id: string;
  industryCode: string;
  dataDate: string;
  metricsJson: IndustryMetrics | null;
  chartsJson: IndustryChart[] | null;
  dataListsJson: IndustryDataList[] | null;
  historySummaryText: string;
  newsText: string;
  adviceJson: IndustryAdvice | null;
  productAnalysisJson: IndustryProductAnalysis | null;
  adPlanJson: IndustryAdPlan | null;
  userPersonaJson: IndustryUserPersona | null;
  competitorAnalysisJson: IndustryCompetitorAnalysis | null;
  policyComplianceJson: IndustryPolicyCompliance | null;
  financialAnalysisJson: IndustryFinancialAnalysis | null;
  afterSalesServiceJson: IndustryAfterSalesService | null;
  regionalAnalysisJson: IndustryRegionalAnalysis | null;
  extraSectionsJson: IndustryExtraSections | null;
  summary: string;
  trendJudgment: string;
  riskWarningText: string;
  generatedAt: string;
}

/**
 * 扩展小节集合（extra_sections）。
 *
 * 由 Batch 1（history/recent）与 Batch 2（summary/future）共同产出：
 * - Batch 1 写入 history_* / recent_* 等键；
 * - Batch 2 写入 opportunity_* / future_* 等键。
 * 两批的 extra_sections 在 mergeBatchIntoData 中按键合并，不会互相覆盖。
 * 所有字段可选，以兼容旧数据（旧数据无此字段）。
 */
export interface IndustryExtraSections {
  // Batch 1 · 历史数据章节
  history_milestones?: string;
  category_evolution?: string;
  channel_changes?: string;
  technology_progress?: string;
  brand_landscape?: string;
  // Batch 1 · 近期分析章节
  recent_policies?: string;
  enterprise_actions?: string;
  product_launches?: string;
  market_changes?: string;
  consumer_trends?: string;
  supply_chain_dynamics?: string;
  // Batch 2 · 综合总结章节
  opportunity_analysis?: string;
  market_position?: string;
  strategic_priorities?: string;
  // Batch 2 · 未来建议章节
  future_market_forecast?: string;
  future_technology_trends?: string;
  future_consumer_evolution?: string;
  future_channel_evolution?: string;
  future_competitive_dynamics?: string;
  future_growth_opportunities?: string;
}

export interface IndustryMetrics {
  heat_index?: string;
  heat_trend?: string;
  avg_order_value?: number;
  price_range?: { low: number; high: number };
  competitor_count?: number;
  top_brand_concentration?: string;
  yoy_growth?: string;
  mom_growth?: string;
  seasonal_index?: string;
  hot_keywords?: string[];
  top_brands?: string[];
  [key: string]: unknown;
}

export interface IndustryAdvice {
  product_direction: string;
  pricing_strategy: string;
  marketing_timing: string;
  inventory_strategy: string;
  // 扩展小节（Batch 2）
  channel_strategy?: string;
  brand_strategy?: string;
  customer_strategy?: string;
  technology_strategy?: string;
}

/**
 * 行业榜单商品行：字段与客户端采集的「商智行业榜单-热销商品榜」指标一一对应，
 * 由后端从采集快照真实条目组装（industry_rank.go applyRealRankLists），
 * 不含任何 AI 生成/推算字段。
 */
export interface IndustryRankProductRow {
  /** 商品标题（采集原文） */
  name: string;
  /** 品牌（标题注音/品牌词/店铺名提取） */
  brand: string;
  /** 上榜店铺（采集原文） */
  shop: string;
  /** 成交金额 */
  gmv: string;
  /** 成交单量 */
  orders: string;
  /** 访客数 */
  visitors: string;
  /** 浏览量 */
  views: string;
  /** 搜索点击次数 */
  search_clicks: string;
  /** 排名较上期 */
  rank_change: string;
}

/**
 * 行业榜单品牌行：优先来自客户端采集的「商智行业榜单-品牌榜」真实品牌条目（含真实榜单
 * 名次），该用户暂无品牌榜采集数据时回退为「热销商品榜」按商品品牌汇总的结果
 * （后端 industry_rank.go resolveRankBrands，同一品牌仅一行）。
 * 金额/单量/访客/浏览/搜索点击为商智模糊区间口径，不含任何 AI 生成字段。
 */
export interface IndustryRankBrandRow {
  /** 品牌（品牌榜原文 / 商品标题·店铺名提取） */
  brand: string;
  /** 榜单名次（仅采集到品牌榜时存在；商品榜汇总兜底时为空） */
  rank?: string;
  /** 该品牌的上榜商品数（去重后；无商品榜聚合时为 0） */
  product_count: number;
  /** 成交金额（区间求和） */
  gmv: string;
  /** 成交单量（区间求和） */
  orders: string;
  /** 访客数（区间求和） */
  visitors: string;
  /** 浏览量（区间求和） */
  views: string;
  /** 搜索点击次数（区间求和） */
  search_clicks: string;
  /** 排名较上期（该品牌最佳名次变化） */
  rank_change: string;
}

export interface IndustryProductAnalysis {
  /** 行业商机：品牌行（优先采集的行业品牌榜真实条目，无品牌榜时回退商品榜按品牌汇总；后端覆盖，无采集数据为空数组） */
  brands: IndustryRankBrandRow[];
  summary: string;
  // 扩展小节（Batch 3）
  niche_opportunities?: string;
  lifecycle_analysis?: string;
  category_matrix?: string;
  pricing_bands?: string;
  differentiation?: string;
  seasonal_recommendations?: string;
  supply_chain?: string;
  risk_assessment?: string;
}

export interface IndustryAdPlan {
  channels: {
    channel: string;
    budget_share: string;
    expected_roi: number;
    period: string;
    target_audience: string;
    creative_direction: string;
    key_actions: string;
  }[];
  strategy: string;
  rhythm: string;
  // 扩展小节（Batch 3）
  budget_optimization?: string;
  creative_direction?: string;
  audience_targeting?: string;
  timing_analysis?: string;
  roi_forecast?: string;
  competitor_analysis?: string;
  seasonal_calendar?: string;
}

export interface IndustryUserPersona {
  personas: {
    name: string;
    age_range: string;
    gender: string;
    occupation: string;
    income_level: string;
    preferences: string[];
    purchase_motivation: string;
    decision_path: string;
    pain_points: string;
    avg_spending: string;
  }[];
  analysis: string;
  trend: string;
  // 扩展小节（Batch 4）
  purchase_path?: string;
  pain_points?: string;
  preference_analysis?: string;
  life_cycle?: string;
  segmentation?: string;
  behavior_patterns?: string;
  loyalty_analysis?: string;
}

export interface IndustryCompetitorAnalysis {
  /** 行业商品榜真实上榜商品中剔除本店后的竞品行（采集数据，后端覆盖） */
  competitors: IndustryRankProductRow[];
  price_tracking: string;
  analysis: string;
  // 扩展小节（Batch 5）
  strategy_analysis?: string;
  product_comparison?: string;
  marketing_tactics?: string;
  strength_weakness?: string;
  market_share?: string;
  response_prediction?: string;
  benchmarking?: string;
}

export interface IndustryPolicyCompliance {
  policies: {
    name: string;
    type: string;
    publish_date: string;
    effective_date: string;
    impact: string;
    compliance_requirement: string;
    action_needed: string;
  }[];
  risks: string;
  requirements: string;
  // 扩展小节（Batch 5）
  impact_analysis?: string;
  compliance_checklist?: string;
  trend_prediction?: string;
  industry_standards?: string;
  platform_rules?: string;
  risk_mitigation?: string;
  audit_preparation?: string;
}

export interface IndustryFinancialAnalysis {
  category_profit: {
    category: string;
    gross_margin: string;
    net_margin: string;
    cost_breakdown: string;
    profit_trend: string;
  }[];
  // 成本结构拆解表（Batch 6）
  cost_structure?: {
    cost_item: string;
    share: string;
    trend: string;
    optimization: string;
  }[];
  cost_analysis: string;
  profit_forecast: string;
  roi_analysis: string;
  // 扩展小节（Batch 6）
  pricing_strategy?: string;
  cash_flow?: string;
  budget_allocation?: string;
  cost_optimization?: string;
  break_even?: string;
  investment_priority?: string;
}

export interface IndustryAfterSalesService {
  return_rates: {
    category: string;
    return_rate: string;
    exchange_rate: string;
    main_reasons: string;
  }[];
  complaint_analysis: string;
  service_standards: string;
  differentiation: string;
  // 扩展小节（Batch 6）
  process_optimization?: string;
  cost_analysis?: string;
  quality_improvement?: string;
  customer_satisfaction?: string;
  risk_management?: string;
  benchmarking?: string;
}

export interface IndustryRegionalAnalysis {
  region_profiles: {
    region_name: string;
    provinces: string[];
    market_scale: string;
    consumer_characteristics: string;
    channel_preferences: string;
    seasonal_peaks: string;
    growth_potential: string;
    marketing_strategy: string;
  }[];
  monthly_strategy: {
    month: string;
    national_theme: string;
    priority_regions: string[];
    key_actions: string;
    budget_allocation: { region: string; share: string; focus: string }[];
    expected_roi: string;
  }[];
  summary: string;
  // 扩展小节（Batch 7）
  market_potential?: string;
  consumer_differences?: string;
  logistics_considerations?: string;
  regional_competitor?: string;
  channel_strategy?: string;
  budget_priority?: string;
  expansion_plan?: string;
}

// ===== 生成结果 =====

export interface GenerateResult {
  data: IndustryDailyData | null;
  status?: string; // "generating" | undefined
  charged: boolean;
  isGenerator: boolean;
  dataId?: string; // 后端返回本次生成任务 ID，供日志/SSE 订阅定位
  message: string;
}

export async function generateIndustryData(): Promise<GenerateResult> {
  return apiJSON<GenerateResult>("/api/industry/data/generate", {
    method: "POST",
  });
}

// 单章节（标签页）重新生成：后端只重产出指定章节并写回，同批其他章节保留原数据。
// 返回 status=generating 后，前端经 /api/industry/data/progress SSE 接收该行任务
// 的 batch_done / complete / error 事件（dataId 与全量生成共用）。
export interface RegenerateChapterResult {
  dataId?: string;
  chapter?: string;
  status?: string;
  message?: string;
}

export async function regenerateIndustryChapter(
  chapter: string
): Promise<RegenerateChapterResult> {
  return apiJSON<RegenerateChapterResult>("/api/industry/data/regenerate-batch", {
    method: "POST",
    body: JSON.stringify({ chapter }),
  });
}

export interface LatestResult {
  data: IndustryDailyData | null;
  binding: UserIndustryBinding | null;
  generateStatus?: string; // "generating" | "succeeded" | "failed" | ""
  /** 无行业榜单快照（需先完成采集）时为 true，页面据此引导用户去采集 */
  needCollect?: boolean;
}

export async function fetchLatestIndustryData(): Promise<LatestResult> {
  return apiJSON<LatestResult>("/api/industry/data/latest", {
    signal: AbortSignal.timeout(LIGHT_READ_TIMEOUT_MS),
  });
}

export async function fetchIndustryHistory(): Promise<{
  rows: { id: string; dataDate: string; summary: string }[];
}> {
  return apiJSON<{ rows: { id: string; dataDate: string; summary: string }[] }>(
    "/api/industry/data/history"
  );
}

export async function fetchIndustryDataByDate(
  date: string
): Promise<{ data: IndustryDailyData | null }> {
  return apiJSON<{ data: IndustryDailyData | null }>(
    `/api/industry/data/${encodeURIComponent(date)}`
  );
}

// ===== SSE 流式生成进度 =====
//
// 后端 GET /api/industry/data/progress?token=<accessToken> 以 SSE data 帧推送
// industryProgressEvent（见 Go 后端 industry_progress.go）。前端用 EventSource 订阅，
// 章节按 6 批渐进渲染，全程可见真实进展，无超时等待。
// 详见《行业数据流式传输实现方案.md》第四节「SSE 事件协议」。

export interface IndustryTokens {
  prompt: number;
  completion: number;
  total: number;
}

export type IndustryProgressEvent =
  | { type: "batch_start"; batchIndex: number; batchName: string; chapters: string[]; timestamp: string }
  | { type: "batch_progress"; batchIndex: number; charsReceived: number; delta?: string; timestamp: string }
  | {
      type: "batch_done";
      batchIndex: number;
      batchName: string;
      chapters: string[];
      data: Partial<IndustryDailyData>;
      tokens?: IndustryTokens;
      timestamp: string;
    }
  | { type: "complete"; dataId: string; modelName: string; tokens?: IndustryTokens; timestamp: string }
  | { type: "error"; batchIndex?: number; message: string; timestamp: string }
  | { type: "close" };

export interface IndustryProgressHandlers {
  onEvent: (ev: IndustryProgressEvent) => void;
  onError?: (e: Event) => void;
}

/**
 * 订阅行业数据生成进度（SSE）。
 * EventSource 无法设置自定义 Header，鉴权走 ?token= 查询参数兜底
 * （Go 后端 authorizeMerchant / withMerchantAuth 已支持）。
 *
 * @returns 取消订阅函数（关闭 EventSource）。组件 unmount 或生成结束时调用。
 */
export function subscribeIndustryProgress(
  handlers: IndustryProgressHandlers
): () => void {
  const token = getAuthToken();
  if (!token) {
    handlers.onEvent({
      type: "error",
      message: "未登录或登录已过期",
      timestamp: new Date().toISOString(),
    });
    return () => {};
  }
  const url = withApiPrefix(`/api/industry/data/progress?token=${encodeURIComponent(token)}`);
  const es = new EventSource(url);
  es.onmessage = (ev) => {
    try {
      handlers.onEvent(JSON.parse(ev.data) as IndustryProgressEvent);
    } catch {
      // 单帧解析失败不致命，忽略继续（与后端容错策略一致）
    }
  };
  es.onerror = (e) => {
    handlers.onError?.(e);
  };
  return () => {
    try {
      es.close();
    } catch {
      /* ignore */
    }
  };
}

/**
 * 创建一个空白的 IndustryDailyData，作为渐进合并的初始容器。
 */
export function createEmptyIndustryDailyData(): IndustryDailyData {
  return {
    id: "",
    industryCode: "",
    dataDate: "",
    metricsJson: null,
    chartsJson: null,
    dataListsJson: null,
    historySummaryText: "",
    newsText: "",
    adviceJson: null,
    productAnalysisJson: null,
    adPlanJson: null,
    userPersonaJson: null,
    competitorAnalysisJson: null,
    policyComplianceJson: null,
    financialAnalysisJson: null,
    afterSalesServiceJson: null,
    regionalAnalysisJson: null,
    extraSectionsJson: null,
    summary: "",
    trendJudgment: "",
    riskWarningText: "",
    generatedAt: "",
  };
}

/**
 * 将单批 batch_done.data 合并到当前累计数据：
 *   - 标量/对象字段（historySummaryText / newsText / adviceJson 等）：直接覆盖；
 *   - chartsJson / dataListsJson：按 id 追加去重，保证同批多次到达不重复；
 *   - extraSectionsJson：按键浅合并（Batch 1 与 Batch 2 各自写入不同键，需合并而非覆盖）。
 * 返回新的对象（不可变更新，便于 React 状态流转）。
 */
export function mergeBatchIntoData(
  current: IndustryDailyData | null,
  batchData?: Partial<IndustryDailyData>
): IndustryDailyData {
  // 章节重算发出的 batch_done 不携带 data（章节内容以 DB 权威数据为准，complete 后整体拉取），
  // 页面刷新恢复订阅时会收到该类事件，此处统一兜底为空对象。
  const batch = batchData ?? {};
  const merged: IndustryDailyData = current
    ? { ...current }
    : createEmptyIndustryDailyData();
  for (const key of Object.keys(batch)) {
    if (key === "chartsJson" || key === "dataListsJson" || key === "extraSectionsJson") continue;
    (merged as unknown as Record<string, unknown>)[key] = (
      batch as unknown as Record<string, unknown>
    )[key];
  }
  if (batch.chartsJson) {
    const existing = merged.chartsJson ?? [];
    const seen = new Set(existing.map((c) => c.id));
    const additions = batch.chartsJson.filter((c) => !seen.has(c.id));
    merged.chartsJson = [...existing, ...additions];
  }
  if (batch.dataListsJson) {
    const existing = merged.dataListsJson ?? [];
    const seen = new Set(existing.map((l) => l.id));
    const additions = batch.dataListsJson.filter((l) => !seen.has(l.id));
    merged.dataListsJson = [...existing, ...additions];
  }
  if (batch.extraSectionsJson) {
    merged.extraSectionsJson = {
      ...(merged.extraSectionsJson ?? {}),
      ...batch.extraSectionsJson,
    };
  }
  return merged;
}

// ===== 7 批生成任务元数据（与后端 industryBatches 对齐，供前端进度 UI 渲染） =====

export interface IndustryBatchMeta {
  index: number;
  name: string;
  chapters: string[];
}

export const INDUSTRY_BATCHES: IndustryBatchMeta[] = [
  { index: 0, name: "基础数据与近期动态", chapters: ["history", "recent"] },
  { index: 1, name: "综合总结与未来建议", chapters: ["summary", "future"] },
  { index: 2, name: "行业商机与广告投放", chapters: ["product", "ad"] },
  { index: 3, name: "用户画像", chapters: ["persona"] },
  { index: 4, name: "竞品分析与政策合规", chapters: ["competitor", "policy"] },
  { index: 5, name: "财务利润与售后服务", chapters: ["financial", "after_sales"] },
  { index: 6, name: "全国区域营销分析", chapters: ["regional"] },
];

// ===== 权威采集榜单（不再使用） =====
// 客户端采集榜单快照展示已下线，保留 /api/industry/rank/latest 服务端接口，
// 前端不再拉取与渲染榜单区块。
