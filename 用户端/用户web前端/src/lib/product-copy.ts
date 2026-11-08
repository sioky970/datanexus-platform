/**
 * 产品文本方案 API
 *
 * 对接主平台 Go 后端 /api/product-copy 和 /api/product-copy/generate 端点
 * （复刻自行业数据后端，行业感知版）。
 * 生成产品 SKU 标题、广告语、SKU 阵列布局、店铺整体营销方案、标题关键词等。
 * 满足京东 SKU 命名规则，符合广告法，结合日期/节日/热门事件等时间变量。
 *
 * 请求方式与主平台 web 前端其他业务一致：apiJSON（自动附加 Authorization 头）。
 */

import { apiJSON } from "./api-fetch";

// ── 用户配置类型 ──

/** 营销方向选项（由后端返回，用户在配置中选择） */
export interface MarketingDirectionOption {
  key: string;
  name: string;
  description: string;
  strategyHint: string;
}

/** 用户产品文本方案配置（保存在后端 DB，下次生成自动填充） */
export interface ProductCopyConfig {
  brandName: string;
  features: string[];
  skuCount: number;
  marketingDirection: string;
}

/** GET /api/product-copy/config 响应 */
export interface ProductCopyConfigResponse {
  hasConfig: boolean;
  brandName?: string;
  features?: string[];
  skuCount?: number;
  marketingDirection?: string;
  marketingDirections?: MarketingDirectionOption[];
}

/** 分析模块 */
export interface ProductCopyAnalysis {
  productAttribute: string;
  timingContext: string;
  competitiveAnalysis: string;
  complianceCheck: string;
}

/** SKU 标题方案 */
export interface SkuTitleItem {
  skuName: string;
  creativeAngle?: string;
  title: string;
  titleKeywords: string[];
  subtitle: string;
  sellingPoints: string[];
  reason: string;
  compliance: string;
  namingRule: string;
}

/** 广告语方案 */
export interface AdCopyItem {
  type: string;
  copy: string;
  scenario: string;
  emotion: string;
  reason: string;
  compliance: string;
}

/** SKU 阵列层级 */
export interface SkuTier {
  tier: string;
  skuName: string;
  position: string;
  pricing: string;
  role: string;
  reason: string;
}

/** SKU 阵列布局 */
export interface SkuLayout {
  strategy: string;
  tiers: SkuTier[];
}

/** 营销活动 */
export interface MarketingCampaign {
  name: string;
  type: string;
  timing: string;
  target: string;
  detail: string;
  expectedEffect: string;
}

/** 店铺整体营销 */
export interface StoreMarketing {
  overallStrategy: string;
  campaigns: MarketingCampaign[];
  contentMarketing: string;
}

/** 标题关键词 */
export interface TitleKeyword {
  keyword: string;
  type: string;
  searchHeat: number;
  relevance: string;
  recommendation: string;
  reason: string;
}

/** 完整产品文本方案 */
export interface ProductCopy {
  summary: string;
  analysis: ProductCopyAnalysis;
  skuTitles: SkuTitleItem[];
  adCopies: AdCopyItem[];
  skuLayout: SkuLayout;
  storeMarketing: StoreMarketing;
  titleKeywords: TitleKeyword[];
  riskWarnings: string[];
  optimizationTips: string[];
}

/** GET /api/product-copy 响应 */
export interface ProductCopyResponse {
  hasPlan: boolean;
  date: string;
  planId?: string;
  createdAt?: string;
  plan?: ProductCopy;
}

/** 历史记录摘要项 */
export interface ProductCopyHistoryItem {
  id: string;
  planDate: string;
  createdAt: string;
  summaryPreview: string;
  skuCount: number;
}

/** GET /api/product-copy?history=1 响应 */
export interface ProductCopyHistoryResponse {
  history: ProductCopyHistoryItem[];
  total: number;
}

// ── API 调用 ──

/** 获取今日最新产品文本方案 */
export async function fetchProductCopy(): Promise<ProductCopyResponse> {
  return apiJSON<ProductCopyResponse>("/api/product-copy");
}

/** 获取历史记录列表 */
export async function fetchProductCopyHistory(): Promise<ProductCopyHistoryResponse> {
  return apiJSON<ProductCopyHistoryResponse>("/api/product-copy?history=1");
}

/** 获取指定 ID 的方案 */
export async function fetchProductCopyById(id: string): Promise<ProductCopyResponse> {
  return apiJSON<ProductCopyResponse>(`/api/product-copy?id=${encodeURIComponent(id)}`);
}

/** 生成今日产品文本方案（由数据引擎 AI 生成，可能耗时 30-90 秒） */
export async function generateProductCopy(config: ProductCopyConfig): Promise<ProductCopyResponse> {
  return apiJSON<ProductCopyResponse>("/api/product-copy/generate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(config),
  });
}

/** 获取用户配置 */
export async function fetchProductCopyConfig(): Promise<ProductCopyConfigResponse> {
  return apiJSON<ProductCopyConfigResponse>("/api/product-copy/config");
}

/** 保存用户配置 */
export async function saveProductCopyConfig(config: ProductCopyConfig): Promise<ProductCopyConfigResponse> {
  return apiJSON<ProductCopyConfigResponse>("/api/product-copy/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(config),
  });
}

// ── 商户品牌列表（管理后台设置，用户端下拉选择）──

/** GET /api/merchant/brands 响应 */
export interface MerchantBrandsResponse {
  brands: string[];
}

/** 获取当前商户的品牌列表（管理员在管理后台设置；为空时前端回退手输） */
export async function fetchMerchantBrands(): Promise<MerchantBrandsResponse> {
  return apiJSON<MerchantBrandsResponse>("/api/merchant/brands");
}

// ── 省域关键词偏好数据 ──

/** 省域关键词偏好数据 */
export interface ProvinceKeyword {
  province: string;
  region: string;
  acceptanceIndex: number;
  keywords: string[];
  preference: string;
  consumption: string;
}

/** 省域关键词响应类型 */
export interface RegionKeywordResponse {
  provinces: ProvinceKeyword[];
  summary: {
    total: number;
    highCount: number;
    midCount: number;
    lowCount: number;
    avgIndex: number;
    seasonFactor: number;
  };
}

/** 获取省域关键词偏好数据，用于中国地图组件展示 */
export async function fetchRegionKeywords(): Promise<RegionKeywordResponse> {
  return apiJSON<RegionKeywordResponse>("/api/product-copy/region-keywords");
}
