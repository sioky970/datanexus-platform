/**
 * 上传数据日志 API 辅助层
 *
 * 对接 Go 后端 /api/operation-data/upload-calendar 路由，
 * 按月返回每日数据上传覆盖情况，供前端日历组件渲染。
 * 类型定义与后端 data_ingestion.go 的 calendarDayInfo / handleOperationDataUploadCalendar 保持一致。
 */

import { apiJSON } from "./api-fetch";

// ===== 单日上传概况 =====

/**
 * 数据类别：
 * - transaction: 交易数据
 * - product: 商品数据
 * - traffic_core: 流量核心数据
 * - traffic_channel: 流量渠道数据
 * - flexible: 灵活事实数据（AI 解析的结构化数据）
 * - product_spu: SPU 快照
 * - product_sku: SKU 快照
 * - search_keyword: 搜索关键词排名
 */
export type UploadDataCategory =
  | "transaction" | "product" | "traffic_core" | "traffic_channel"
  | "flexible" | "product_spu" | "product_sku" | "search_keyword";

export interface CalendarDayInfo {
  /** 日期字符串 YYYY-MM-DD */
  date: string;
  /** 当日已上传的数据类别列表 */
  categories: UploadDataCategory[];
  /** 当日上传的源文件名列表（去重） */
  sourceFileNames: string[];
  /** 当日最新记录创建时间（UTC，YYYY-MM-DD HH:mm:ss） */
  createdAt: string;
  /** 当日记录总行数 */
  rowCount: number;
}

export interface UploadCalendarSummary {
  /** 当月有数据的天数 */
  totalDaysWithData: number;
  /** 当月总天数 */
  totalDaysInMonth: number;
  /** 各数据类别覆盖天数 */
  categoryCounts: Record<UploadDataCategory, number>;
}

export interface UploadCalendarResponse {
  year: number;
  month: number;
  shopId: string;
  startDate: string;
  endDate: string;
  /** key 为日期字符串 YYYY-MM-DD，仅包含有数据的天数 */
  dates: Record<string, CalendarDayInfo>;
  summary: UploadCalendarSummary;
}

// ===== 全量数据覆盖概况 =====

export interface UploadCalendarMonthInfo {
  year: number;
  month: number;
  daysWithData: number;
  hasTransaction: boolean;
  hasProduct: boolean;
  hasTrafficCore: boolean;
  hasChannel: boolean;
  hasFlexible: boolean;
  hasProductSpu: boolean;
  hasProductSku: boolean;
  hasKeyword: boolean;
}

export interface UploadCalendarOverview {
  minDate: string;
  maxDate: string;
  totalDaysWithData: number;
  months: UploadCalendarMonthInfo[];
  shopId: string;
}

/**
 * 扫描全量运营数据，返回数据覆盖的完整日期范围与分月概况。
 * 用于"扫描数据覆盖"按钮，识别当前数据库中店铺数据覆盖的所有日期。
 */
export async function fetchUploadCalendarOverview(
  shopId?: string
): Promise<UploadCalendarOverview> {
  const params = new URLSearchParams();
  if (shopId) params.set("shopId", shopId);
  const query = params.toString();
  const url = `/api/operation-data/upload-calendar/overview${query ? `?${query}` : ""}`;
  return apiJSON<UploadCalendarOverview>(url);
}

/**
 * 拉取指定月份的上传数据日历。
 * @param year 年份（如 2026），缺省取当前年
 * @param month 月份（1-12），缺省取当前月
 * @param shopId 店铺 ID（可选）
 */
export async function fetchUploadCalendar(
  year?: number,
  month?: number,
  shopId?: string
): Promise<UploadCalendarResponse> {
  const params = new URLSearchParams();
  if (year && year > 0) params.set("year", String(year));
  if (month && month >= 1 && month <= 12) params.set("month", String(month));
  if (shopId) params.set("shopId", shopId);
  const query = params.toString();
  const url = `/api/operation-data/upload-calendar${query ? `?${query}` : ""}`;
  return apiJSON<UploadCalendarResponse>(url);
}

// ===== 数据类别展示配置 =====

export interface CategoryConfig {
  key: UploadDataCategory;
  label: string;
  labelEn: string;
  /** 深色模式下的高亮色 */
  color: string;
  /** 背景色（含透明度） */
  bgColor: string;
  /** 边框色 */
  borderColor: string;
}

export const CATEGORY_CONFIGS: CategoryConfig[] = [
  {
    key: "transaction",
    label: "交易数据",
    labelEn: "Transaction",
    color: "text-emerald-400",
    bgColor: "bg-emerald-500/15",
    borderColor: "border-emerald-500/40",
  },
  {
    key: "product",
    label: "商品数据",
    labelEn: "Product",
    color: "text-blue-400",
    bgColor: "bg-blue-500/15",
    borderColor: "border-blue-500/40",
  },
  {
    key: "traffic_core",
    label: "流量核心",
    labelEn: "Traffic Core",
    color: "text-amber-400",
    bgColor: "bg-amber-500/15",
    borderColor: "border-amber-500/40",
  },
  {
    key: "traffic_channel",
    label: "流量渠道",
    labelEn: "Traffic Channel",
    color: "text-purple-400",
    bgColor: "bg-purple-500/15",
    borderColor: "border-purple-500/40",
  },
  {
    key: "flexible",
    label: "灵活事实",
    labelEn: "Flexible",
    color: "text-cyan-400",
    bgColor: "bg-cyan-500/15",
    borderColor: "border-cyan-500/40",
  },
  {
    key: "product_spu",
    label: "SPU快照",
    labelEn: "SPU",
    color: "text-indigo-400",
    bgColor: "bg-indigo-500/15",
    borderColor: "border-indigo-500/40",
  },
  {
    key: "product_sku",
    label: "SKU快照",
    labelEn: "SKU",
    color: "text-violet-400",
    bgColor: "bg-violet-500/15",
    borderColor: "border-violet-500/40",
  },
  {
    key: "search_keyword",
    label: "关键词排名",
    labelEn: "Keyword",
    color: "text-pink-400",
    bgColor: "bg-pink-500/15",
    borderColor: "border-pink-500/40",
  },
];

export const CATEGORY_LABEL: Record<UploadDataCategory, string> = {
  transaction: "交易",
  product: "商品",
  traffic_core: "流量核心",
  traffic_channel: "流量渠道",
  flexible: "灵活事实",
  product_spu: "SPU快照",
  product_sku: "SKU快照",
  search_keyword: "关键词",
};
