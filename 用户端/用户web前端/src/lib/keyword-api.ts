/**
 * 关键词方向 AI 分析 API 辅助层
 *
 * 对接 Go 后端 /api/keywords/direction 路由（keyword_direction.go）：
 * 数据源为平台自动采集的热搜词榜（collect_flow_runs hotKeywords 页结构化数据），
 * 关键词方向结论由大模型基于榜内真实采集指标产出，同（用户+采集日）缓存复用。
 */

import { apiJSON } from "./api-fetch";

/** 热搜词行（与后端 kwItem JSON 协议一致，指标为商智展示口径字符串） */
export interface KwItem {
  rank: number;
  word: string;
  searchUsers: string;
  clickUsers: string;
  clickRate: string;
  gmvAmount: string;
  fastCarPrice: string;
}

export interface KwDirectionResult {
  hasData: boolean;
  date: string;
  cached: boolean;
  markdown: string;
  generatedAt: string;
  keywords: KwItem[];
}

/** 读取关键词方向报告（无缓存时后端同步生成，可能耗时 30-60s，不设超时） */
export async function fetchKeywordDirection(signal?: AbortSignal): Promise<KwDirectionResult> {
  return apiJSON<KwDirectionResult>("/api/keywords/direction", { signal });
}

/** 强制重新生成（忽略缓存） */
export async function regenerateKeywordDirection(): Promise<KwDirectionResult> {
  return apiJSON<KwDirectionResult>("/api/keywords/direction/regenerate", { method: "POST" });
}

/**
 * 解析商智展示口径数值串（如 "4.2万" / "1,234" / "3.1亿"）为数值，用于图表绘制。
 */
export function parseCnNum(s: string): number {
  if (!s) return 0;
  const m = s.replace(/[,，\s]/g, "").match(/^([\d.]+)(万|亿)?$/);
  if (!m) return 0;
  const v = parseFloat(m[1]);
  if (Number.isNaN(v)) return 0;
  if (m[2] === "万") return v * 1e4;
  if (m[2] === "亿") return v * 1e8;
  return v;
}
