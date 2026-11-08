/**
 * SKU 监控 API
 *
 * 对接后端 /api/user/sku-monitor 系列端点。
 * 用户输入京东 SKU（或商品 URL），后端抓取商品标题并计算竞争指数等实时指标。
 * 数据以折线图呈现，支持历史回溯与实时刷新。
 */

import { apiJSON } from "@/lib/api"

// ── 类型定义 ──

/** SKU 监控列表项（含实时指数） */
export interface SkuMonitorItem {
  id: string
  sku: string
  url: string
  productTitle: string
  titleUpdatedAt: string | null
  status: string
  competitionIndex: number
  searchIndex: number
  trafficIndex: number
  createdAt: string
}

/** GET /api/user/sku-monitor 响应 */
export interface SkuMonitorListResponse {
  items: SkuMonitorItem[]
  total: number
}

/** POST /api/user/sku-monitor 请求 */
export interface AddSkuMonitorRequest {
  sku?: string
  url?: string
}

/** POST /api/user/sku-monitor 响应 */
export interface AddSkuMonitorResponse {
  id: string
  sku: string
  url: string
  productTitle: string
  titleFetched: boolean
  titleFetchError?: string
  status: string
}

/** 历史数据点 */
export interface SkuMonitorDataPoint {
  recordedAt: string
  competitionIndex: number
  searchIndex: number
  trafficIndex: number
}

/** GET /api/user/sku-monitor/data 响应 */
export interface SkuMonitorDataResponse {
  sku: string
  productTitle: string
  hours: number
  points: SkuMonitorDataPoint[]
}

/** 实时指数项 */
export interface SkuMonitorLiveItem {
  sku: string
  productTitle: string
  competitionIndex: number
  searchIndex: number
  trafficIndex: number
  lastUpdated: string
}

/** GET /api/user/sku-monitor/live 响应 */
export interface SkuMonitorLiveResponse {
  items: SkuMonitorLiveItem[]
  total: number
  now: string
}

/** POST /api/user/sku-monitor/refresh 响应 */
export interface RefreshTitleResponse {
  id: string
  sku: string
  productTitle: string
  titleFetched: boolean
}

// ── API 调用 ──

/** 获取用户的 SKU 监控列表（含实时指数） */
export async function fetchSkuMonitorList(): Promise<SkuMonitorListResponse> {
  return apiJSON<SkuMonitorListResponse>("/api/user/sku-monitor")
}

/** 添加 SKU 监控（输入 SKU 或 URL，后端抓取标题） */
export async function addSkuMonitor(req: AddSkuMonitorRequest): Promise<AddSkuMonitorResponse> {
  return apiJSON<AddSkuMonitorResponse>("/api/user/sku-monitor", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  })
}

/** 删除 SKU 监控 */
export async function deleteSkuMonitor(id: string): Promise<{ success: boolean }> {
  return apiJSON<{ success: boolean }>(`/api/user/sku-monitor?id=${encodeURIComponent(id)}`, {
    method: "DELETE",
  })
}

/** 获取 SKU 历史数据（折线图用） */
export async function fetchSkuMonitorData(
  sku: string,
  hours: number = 24
): Promise<SkuMonitorDataResponse> {
  return apiJSON<SkuMonitorDataResponse>(
    `/api/user/sku-monitor/data?sku=${encodeURIComponent(sku)}&hours=${hours}`
  )
}

/** 获取所有 SKU 的实时指数 */
export async function fetchSkuMonitorLive(): Promise<SkuMonitorLiveResponse> {
  return apiJSON<SkuMonitorLiveResponse>("/api/user/sku-monitor/live")
}

/** 重新抓取商品标题 */
export async function refreshSkuTitle(id: string): Promise<RefreshTitleResponse> {
  return apiJSON<RefreshTitleResponse>(
    `/api/user/sku-monitor/refresh?id=${encodeURIComponent(id)}`,
    { method: "POST" }
  )
}
