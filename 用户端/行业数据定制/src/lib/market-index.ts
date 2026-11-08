/**
 * 市场指数 API 函数
 *
 * 对接后端 /api/user/market-index 和 /api/admin/market-index/* 端点。
 */

import { apiJSON } from "@/lib/api"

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
  totalGmv: number
  orderCount: number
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
  totalGmv: number
  avgDailyGmv: number
  peakGmv: number
  peakGmvDate: string
}

export interface MarketIndexData {
  year: number
  today: string
  todayIndex: {
    overall: number
    trend: string
    changeRate: number
    summary: string
    totalGmv?: number
    orderCount?: number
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

export interface MarketIndexGenStatus {
  status: string
  progress: string
  error: string
  startedAt: string
  finishedAt: string
  totalRows: number
}

// 实时数据（后端 5s 推进，驱动卡片数字动效）
export interface LiveMarketData {
  loaded: boolean
  date?: string
  totalGmv?: number
  orderCount?: number
  avgPrice?: number
  activeMerchants?: number
  conversionRate?: number
  hotCategory?: string
  trend?: string
  overall?: number
}

// ── API 调用 ──

/** 获取本年市场指数数据（用户端） */
export async function fetchMarketIndex(): Promise<MarketIndexData> {
  return apiJSON<MarketIndexData>("/api/user/market-index")
}

/** 获取今日实时数据（用户端，5s 轮询） */
export async function fetchMarketIndexLive(): Promise<LiveMarketData> {
  return apiJSON<LiveMarketData>("/api/user/market-index/live")
}

/** 触发年度指数生成（管理员） */
export async function triggerMarketIndexGenerate(): Promise<{ message: string; status: string }> {
  return apiJSON<{ message: string; status: string }>("/api/admin/market-index/generate", {
    method: "POST",
  })
}

/** 查询生成状态（管理员） */
export async function fetchMarketIndexStatus(): Promise<MarketIndexGenStatus> {
  return apiJSON<MarketIndexGenStatus>("/api/admin/market-index/status")
}
