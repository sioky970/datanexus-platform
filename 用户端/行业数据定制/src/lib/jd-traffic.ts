/**
 * 京东单日流量分布 API 函数
 *
 * 对接后端 /api/user/jd-traffic 和 /api/user/jd-traffic/live 端点。
 */

import { apiJSON } from "@/lib/api"

// ── 类型定义 ──

/** 当日全量口径 */
export interface JdDailyTotals {
  pv: number
  uv: number
  visitors: number
  gmv: number
  orders: number
  addCart: number
  fav: number
  search: number
  avgPrice: number
  conversionRate: number
  seasonFactor: number
}

/** 单小时分布 */
export interface JdHourItem {
  hour: number
  pv: number
  uv: number
  visitors: number
  gmv: number
  orders: number
  conversionRate: number
  isActual: boolean
}

/** 流量来源 */
export interface JdSourceItem {
  name: string
  pct: number
}

/** 热搜关键词 */
export interface JdKeywordItem {
  rank: number
  word: string
  index: number      // 热度指数（0-100）
  trend: string
  trend7d: number[]  // 7 日热度指数走势（D-6 → D-0）
}

/** 地域分布 */
export interface JdRegionItem {
  rank: number
  region: string
  uv: number
  pct: number
}

/** 设备分布 */
export interface JdDeviceItem {
  name: string
  pct: number
}

/** 新老访客 */
export interface JdVisitorType {
  newPct: number
  returningPct: number
  newCount: number
  returningCount: number
}

/** 类目流量对比 */
export interface JdCategoryItem {
  name: string
  key: string
  pv: number
  uv: number
  pct: number
}

/** 转化漏斗 */
export interface JdFunnelItem {
  stage: string
  name: string
  value: number
  rate: number
}

/** /api/user/jd-traffic 完整响应 */
export interface JdTrafficData {
  date: string
  currentHour: number
  dailyTotals: JdDailyTotals
  hours: JdHourItem[]
  sources: JdSourceItem[]
  keywords: JdKeywordItem[]
  regions: JdRegionItem[]
  devices: JdDeviceItem[]
  visitorType: JdVisitorType
  categories: JdCategoryItem[]
  funnel: JdFunnelItem[]
}

/** /api/user/jd-traffic/live 实时卡片数据 */
export interface JdTrafficLive {
  loaded: boolean
  date?: string
  currentHour?: number
  // 累计型（日内单调上扬、跨日归零）
  todayPV?: number
  todayUV?: number
  todayVisitors?: number
  todayGMV?: number
  todayOrders?: number
  todayAddCart?: number
  todayFav?: number
  todaySearch?: number
  // 瞬时型（日内浮动、跨日连续）
  onlineVisitors?: number
  avgSessionDuration?: number
  bounceRate?: number
  conversionRate?: number
  searchHotness?: number
  pagePerVisitor?: number
}

// ── API 调用 ──

/** 获取京东单日流量分布数据（用户端） */
export async function fetchJdTraffic(): Promise<JdTrafficData> {
  return apiJSON<JdTrafficData>("/api/user/jd-traffic")
}

/** 获取京东流量实时卡片数据（用户端，5s 轮询） */
export async function fetchJdTrafficLive(): Promise<JdTrafficLive> {
  return apiJSON<JdTrafficLive>("/api/user/jd-traffic/live")
}
