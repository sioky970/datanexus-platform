/**
 * 搜索推广关键词投放计划 API
 *
 * 对接后端 /api/user/ad-plan 和 /api/user/ad-plan/generate 端点。
 * 仅聚焦搜索推广（搜索广告 CPC）关键词推广，所有预算以百分比形式返回，
 * 用户在前端输入总预算后由平台计算具体金额。
 * 每次生成均保存记录，支持历史时间轴查看与差异对比。
 */

import { apiJSON } from "@/lib/api"

// ── 类型定义 ──

/** 分析模块（各子字段 200 字以上） */
export interface AdPlanAnalysis {
  marketEnvironment: string
  keywordCompetition: string
  trafficDistribution: string
  budgetStrategy: string
  riskAssessment: string
}

/** 关键词策略项 */
export interface KeywordStrategyItem {
  keyword: string
  matchType: string
  budgetPct: number
  priority: string
  expectedPosition: string
  bidStrategy: string
  matchStrategy: string
  negativeKeywords: string
  creative: string
  reason: string
  timeFocus: string
}

/** 时段策略项 */
export interface TimeStrategyItem {
  hour: string
  budgetPct: number
  bidMultiplier: number
  keywordFocus: string
  operations: string[]
  reason: string
}

/** 操作事项项 */
export interface ActionItem {
  time: string
  action: string
  priority: string
  detail: string
  category: string
}

/** 预期核心指标（百分比口径） */
export interface ExpectedMetrics {
  expectedCTR: number
  expectedCVR: number
  expectedROI: number
  expectedCPA: number
  expectedCPC: number
  expectedImpressionsPct: number
  expectedClicksPct: number
  expectedConversionsPct: number
}

/** 完整搜索推广投放计划 */
export interface AdPlan {
  summary: string
  analysis: AdPlanAnalysis
  keywordStrategy: KeywordStrategyItem[]
  timeStrategy: TimeStrategyItem[]
  actionItems: ActionItem[]
  expectedMetrics: ExpectedMetrics
  riskWarnings: string[]
  optimizationTips: string[]
}

/** GET /api/user/ad-plan 响应（今日计划 / 指定 ID） */
export interface AdPlanResponse {
  hasPlan: boolean
  date: string
  planId?: string
  createdAt?: string
  plan?: AdPlan
}

/** 历史记录摘要项 */
export interface AdPlanHistoryItem {
  id: string
  planDate: string
  createdAt: string
  summaryPreview: string
  keywordCount: number
}

/** GET /api/user/ad-plan?history=1 响应 */
export interface AdPlanHistoryResponse {
  history: AdPlanHistoryItem[]
  total: number
}

// ── API 调用 ──

/** 获取今日最新广告投放计划（未生成返回 hasPlan=false） */
export async function fetchAdPlan(): Promise<AdPlanResponse> {
  return apiJSON<AdPlanResponse>("/api/user/ad-plan")
}

/** 获取历史记录列表（按生成时间倒序，最多 50 条） */
export async function fetchAdPlanHistory(): Promise<AdPlanHistoryResponse> {
  return apiJSON<AdPlanHistoryResponse>("/api/user/ad-plan?history=1")
}

/** 获取指定 ID 的投放计划 */
export async function fetchAdPlanById(id: string): Promise<AdPlanResponse> {
  return apiJSON<AdPlanResponse>(`/api/user/ad-plan?id=${encodeURIComponent(id)}`)
}

/**
 * 生成今日搜索推广投放计划（由数据引擎 AI 生成，可能耗时 30-90 秒）。
 * @param totalBudget 用户输入的总预算（元），仅用于提示词参考，返回数据仍使用百分比
 */
export async function generateAdPlan(totalBudget: number): Promise<AdPlanResponse> {
  return apiJSON<AdPlanResponse>("/api/user/ad-plan/generate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ totalBudget }),
  })
}
