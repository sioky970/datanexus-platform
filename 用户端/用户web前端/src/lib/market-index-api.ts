/**
 * 市场指数 API 客户端
 *
 * 通过主平台后端 /api/industry/market-index 代理访问行业数据后端。
 * 沿用主平台 token，无需单独登录。
 */

import { apiJSON } from "./api-fetch"

// ── 类型定义 ──

export interface MarketIndexRow {
  date: string
  overall: number
  fresh: number
  crab: number
  voucher: number
  package: number
  isPredicted: boolean
  trend: string
  changeRate: number
  factors?: string
  summary?: string
  avgPrice: number
  activeMerchants: number
  conversionRate: number
  hotCategory: string
}

export interface MarketIndexStats {
  yearHigh: number
  yearLow: number
  avg: number
  peakDate: string
  totalDays: number
}

export interface MarketIndexBinding {
  industryCode: string
  industryName: string
}

export type MarketIndexStatus = "ready" | "generating" | "no_binding"

export interface MarketIndexData {
  /** 用户行业绑定；未绑定时为 null */
  binding: MarketIndexBinding | null
  /** 当前状态：ready=今日数据就绪 / generating=异步生成中 / no_binding=未绑定行业 */
  status?: MarketIndexStatus
  /** 行业名（用于标题、生成中提示） */
  industryName?: string
  /** 4 个子类目标签，顺序对应 fresh/crab/voucher/package 槽位 */
  subCategories?: string[]
  /** 生成中提示文案 */
  message?: string
  year: number
  today: string
  todayIndex: {
    overall: number
    trend: string
    changeRate: number
    summary: string
    gmvTrend?: number
    orderTrend?: number
    avgPrice?: number
    activeMerchants?: number
    conversionRate?: number
    hotCategory?: string
    fresh?: number
    crab?: number
    voucher?: number
    package?: number
  }
  rows: MarketIndexRow[]
  stats: MarketIndexStats
}

export interface LiveMarketData {
  loaded: boolean
  date?: string
  gmvTrend?: number
  orderTrend?: number
  avgPrice?: number
  activeMerchants?: number
  conversionRate?: number
  hotCategory?: string
  trend?: string
  overall?: number
}

// ── API 调用 ──

export async function fetchMarketIndex(): Promise<MarketIndexData> {
  return apiJSON<MarketIndexData>("/api/industry/market-index")
}

export async function fetchMarketIndexLive(): Promise<LiveMarketData> {
  return apiJSON<LiveMarketData>("/api/industry/market-index/live")
}

/**
 * 重新生成今日市场指数（仅全类目数据权限用户可用）。
 * 后端会删除今日缓存并重新调用 DeepSeek 生成。
 */
export async function regenerateMarketIndex(): Promise<MarketIndexData> {
  return apiJSON<MarketIndexData>("/api/industry/market-index/regenerate", {
    method: "POST",
  })
}
