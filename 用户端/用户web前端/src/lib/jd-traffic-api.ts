/**
 * 京东单日流量分布 API 客户端
 *
 * 对接主平台 Go 后端 /api/jd-traffic 与 /api/jd-traffic/live 端点。
 * 沿用主平台 token，无需单独登录；按用户绑定行业隔离数据。
 *
 * 类型定义与后端 jd_traffic.go 的 JSON 协议保持一致。
 */

import { apiJSON } from "./api-fetch"

// ── 类型定义 ──

/** 用户行业绑定信息（未绑定时为 null） */
export interface JdTrafficBinding {
  industryCode: string
  industryName: string
}

/** 页面状态：ready=数据就绪 / no_binding=未绑定行业 */
export type JdTrafficStatus = "ready" | "no_binding"

/** 当日全量口径 */
export interface JdDailyTotals {
  pv: number
  uv: number
  visitors: number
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
  gmvIndex: number
  orders: number
  conversionRate: number
  isActual: boolean
}

/** 流量来源 */
export interface JdSourceItem {
  name: string
  pct: number
}

/** 热搜关键词（完全来自商家后台采集的真实数据；页面未展示的指标为空串） */
export interface JdCollectedKeyword {
  rank: number
  word: string
  /** 搜索人数（如 "8,000~1万"） */
  searchUsers: string
  /** 点击人数（如 "2,000~4,000"） */
  clickUsers: string
  /** 点击率（如 "2.5%~5%"） */
  clickRate: string
  /** 成交金额（如 "4万~6万"） */
  gmvAmount: string
  /** 搜索推广参考价（如 "￥1.55"） */
  fastCarPrice: string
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

/** 近期每日明细（过去 7 天，不含今日） */
export interface JdRecentDayItem {
  date: string
  weekday: string
  pv: number
  uv: number
  visitors: number
  gmvTrend: number
  orders: number
  addCart: number
  fav: number
  conversionRate: number
  seasonFactor: number
}

/** /api/jd-traffic 完整响应 */
export interface JdTrafficData {
  /** 用户行业绑定；未绑定时为 null */
  binding: JdTrafficBinding | null
  /** 当前状态 */
  status?: JdTrafficStatus
  /** 行业名（用于标题、提示文案） */
  industryName?: string
  /** 未绑定时的提示文案 */
  message?: string
  date: string
  currentHour: number
  gmvTrend: number
  dailyTotals: JdDailyTotals
  hours: JdHourItem[]
  sources: JdSourceItem[]
  /** 热搜关键词（商家后台采集数据；未采集时为空数组） */
  collectedKeywords: JdCollectedKeyword[]
  /** 热搜词数据日期（采集日期 YYYY-MM-DD；未采集为空串） */
  keywordsDate: string
  regions: JdRegionItem[]
  devices: JdDeviceItem[]
  visitorType: JdVisitorType
  categories: JdCategoryItem[]
  funnel: JdFunnelItem[]
  recentDays: JdRecentDayItem[]
  /** AI 重新分析生成时间（YYYY-MM-DD HH:mm:ss；当日未执行过重新分析为空串） */
  aiGeneratedAt?: string
}

/** POST /api/jd-traffic/regenerate 响应（AI 重新生成的流量分布覆盖数据） */
export interface JdTrafficRegenerateResult {
  generatedAt?: string
}

/** /api/jd-traffic/live 实时卡片数据 */
export interface JdTrafficLive {
  loaded: boolean
  date?: string
  currentHour?: number
  // 累计型（日内单调上扬、跨日归零）
  todayPV?: number
  todayUV?: number
  todayVisitors?: number
  gmvTrend?: number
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

/** 热搜词「机会点」单条结果（AI 批量生成：策略标签 + 一句话洞察） */
export interface JdKeywordInsight {
  rank: number
  /** 受控标签：建议抢位 / 优化承接 / 低价捡漏 / 持续观察 / 竞争激烈 */
  tag: string
  insight: string
}

/** /api/jd-traffic/keyword-insights 响应 */
export interface JdKeywordInsightsData {
  /** 热搜词数据日期（YYYY-MM-DD；未采集为空串） */
  date: string
  /** 是否命中缓存（同一采集日只调用一次 AI） */
  cached: boolean
  items: JdKeywordInsight[]
}

/** /api/jd-traffic/hot-keywords 响应（「关键词分析」页专用） */
export interface JdHotKeywordsData {
  /** 采集日期（YYYY-MM-DD；未采集为空串） */
  date: string
  /** 用户绑定行业名（未绑定时为空串） */
  industryName: string
  /** 用户绑定细分行业（未设置时为空串） */
  subIndustry: string
  /** 行业热搜词榜（未采集时为空数组） */
  items: JdCollectedKeyword[]
}

// ── API 调用 ──

/** 获取京东单日流量分布数据（行业感知） */
export async function fetchJdTraffic(): Promise<JdTrafficData> {
  return apiJSON<JdTrafficData>("/api/jd-traffic")
}

/** 获取京东流量实时卡片数据（5s 轮询） */
export async function fetchJdTrafficLive(): Promise<JdTrafficLive> {
  return apiJSON<JdTrafficLive>("/api/jd-traffic/live")
}

/** 获取热搜词「机会点」列数据（AI 批量生成，按采集日缓存；未采集时 items 为空） */
export async function fetchJdKeywordInsights(): Promise<JdKeywordInsightsData> {
  return apiJSON<JdKeywordInsightsData>("/api/jd-traffic/keyword-insights")
}

/** 获取「关键词分析」页的行业热搜词榜（采集数据，含缺失指标模拟填充；未采集时 items 为空） */
export async function fetchJdHotKeywords(): Promise<JdHotKeywordsData> {
  return apiJSON<JdHotKeywordsData>("/api/jd-traffic/hot-keywords")
}

/** 触发 AI 重新分析当日流量分布（DeepSeek 重生成，按行业+日期缓存；同行业进行中返回 409） */
export async function regenerateJdTraffic(): Promise<JdTrafficRegenerateResult> {
  return apiJSON<JdTrafficRegenerateResult>("/api/jd-traffic/regenerate", {
    method: "POST",
  })
}
