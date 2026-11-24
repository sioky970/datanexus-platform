/**
 * 报告分析相关 API 封装
 * 对接 Go 后端 /api/analysis/entries 和 /api/reports 路由
 */

import { apiJSON } from "./api-fetch";
import type {
  BusinessEntry,
  WorkflowRunDetail,
  ReportDetailResponse,
} from "@/types/report";

/**
 * 解析当前用户的「分析报告店铺ID」：以服务端 /api/shops 为权威源解析并写回本地缓存
 * （datanexus-report-shopId），避免本地上次缓存串号/过期导致分析请求被拒。
 * 约定：店铺ID 仅在采集开始前核对一次，后续分析与采集上报不再重复核对。
 */
export async function resolveReportShopId(): Promise<string> {
  const cached = localStorage.getItem("datanexus-report-shopId") || "";
  try {
    const data = await apiJSON<{ rows?: Array<{ id: string }> }>("/api/shops");
    const list = data?.rows ?? [];
    const validId = list.find((s) => s.id === cached)?.id || list[0]?.id || "";
    if (validId && validId !== cached) localStorage.setItem("datanexus-report-shopId", validId);
    return validId || cached;
  } catch {
    return cached;
  }
}

/**
 * 获取所有已启用的业务入口列表
 * GET /api/analysis/entries
 */
export async function fetchBusinessEntries(): Promise<BusinessEntry[]> {
  const data = await apiJSON<{ rows?: BusinessEntry[] }>("/api/analysis/entries");
  return data?.rows ?? [];
}

/**
 * 触发指定维度的分析工作流（异步，2026-11-06）
 *
 * POST /api/analysis/entries/{entryCode}/execute 只做同步校验并返回 runId，
 * 实际生成在后台执行；随后轮询 GET /api/analysis/runs/{runId} 直到完成。
 * 这样单次 AI 生成超过 120s 也不会被 Cloudflare/nginx 的上游读超时切断。
 */
export async function executeAnalysis(
  entryCode: string,
  shopId: string,
  prompt?: string,
  input?: Record<string, unknown>,
): Promise<WorkflowRunDetail> {
  const body: Record<string, unknown> = { shopId };
  if (prompt) body.prompt = prompt;
  if (input) body.input = input;
  const started = await apiJSON<{ runId?: string }>(
    `/api/analysis/entries/${entryCode}/execute?async=1`,
    {
      method: "POST",
      body: JSON.stringify(body),
    },
  );
  const runId = String(started?.runId ?? "").trim();
  if (!runId) throw new Error("分析任务启动失败：未返回任务号");
  return waitAnalysisRun(runId);
}

/** 轮询异步分析任务直到完成（默认最长 20 分钟，与后端执行超时一致） */
async function waitAnalysisRun(runId: string): Promise<WorkflowRunDetail> {
  const deadline = Date.now() + 20 * 60 * 1000;
  let delay = 1500;
  for (;;) {
    await new Promise((resolve) => setTimeout(resolve, delay));
    delay = Math.min(3000, delay + 300);
    const state = await apiJSON<{
      status?: string;
      result?: WorkflowRunDetail;
      errorMessage?: string;
    }>(`/api/analysis/runs/${runId}`);
    if (state?.status === "succeeded") {
      if (state.result) return state.result;
      throw new Error("分析已完成但未返回结果");
    }
    if (state?.status === "failed") {
      throw new Error(state.errorMessage || "分析生成失败");
    }
    if (Date.now() > deadline) throw new Error("分析生成超时，请稍后重试");
  }
}

/**
 * 获取报告详情
 * GET /api/reports/{reportId}
 */
export async function fetchReportDetail(
  reportId: string,
): Promise<ReportDetailResponse | null> {
  try {
    return await apiJSON<ReportDetailResponse>(`/api/reports/${reportId}`);
  } catch {
    return null;
  }
}

/**
 * 获取工作流运行详情
 * GET /api/workflows/runs/{runId}
 */
export async function fetchWorkflowRunDetail(
  runId: string,
): Promise<WorkflowRunDetail | null> {
  try {
    return await apiJSON<WorkflowRunDetail>(`/api/workflows/runs/${runId}`);
  } catch {
    return null;
  }
}

/**
 * 获取最近一次分析报告缓存
 * GET /api/analysis/entries/{entryCode}/latest?shopId=xxx
 */
export interface LatestReport {
  found: boolean;
  entryCode?: string;
  workflowRunId?: string;
  reportMarkdown?: string;
  chartPayloads?: Array<Record<string, any>>;
  generatedAt?: string;
}

export async function fetchLatestReport(
  entryCode: string,
  shopId: string,
): Promise<LatestReport | null> {
  try {
    return await apiJSON<LatestReport>(
      `/api/analysis/entries/${entryCode}/latest?shopId=${encodeURIComponent(shopId)}`,
    );
  } catch {
    return null;
  }
}

/**
 * 批量获取所有维度的最近一次分析报告缓存（单次请求代替 N 次）
 * GET /api/analysis/entries/latest-all?shopId=xxx
 * 返回 { [entryCode]: LatestReport }
 */
export async function fetchAllLatestReports(
  shopId: string,
  /** force=true 时追加时间戳，绕过浏览器 / 代理 HTTP 缓存（自动同步轮询使用） */
  force = false,
): Promise<Record<string, LatestReport>> {
  try {
    const bust = force ? `&_t=${Date.now()}` : "";
    const data = await apiJSON<Record<string, LatestReport>>(
      `/api/analysis/entries/latest-all?shopId=${encodeURIComponent(shopId)}${bust}`,
    );
    return data ?? {};
  } catch {
    return {};
  }
}

/**
 * 正在生成中的分析维度（跨页面可见）
 * GET /api/analysis/running?shopId=xxx
 * 数据来源：后端 workflow_runs.status='running'，因此在其它分析页/后台触发的生成也能感知到；
 * 只包含最近 30 分钟内启动的运行（避免僵尸记录长期挂在界面上）。
 */
export async function fetchRunningEntries(
  shopId: string,
): Promise<Array<{ entryCode: string; elapsedSec: number }>> {
  try {
    const data = await apiJSON<{ rows?: Array<{ entryCode: string; elapsedSec: number }> }>(
      `/api/analysis/running?shopId=${encodeURIComponent(shopId)}`,
    );
    return data?.rows ?? [];
  } catch {
    return [];
  }
}

/**
 * 从工作流输出中提取报告 ID
 * 工作流执行完成后，outputJson 中可能包含 report_id 字段
 */
export function extractReportId(outputJson: Record<string, unknown>): string | null {
  if (!outputJson) return null;
  // 尝试多种可能的字段名
  const candidates = [
    outputJson.report_id,
    outputJson.reportId,
    (outputJson.result as Record<string, unknown>)?.report_id,
    (outputJson.result as Record<string, unknown>)?.reportId,
    (outputJson.report as Record<string, unknown>)?.report_id,
    (outputJson.report as Record<string, unknown>)?.reportId,
  ];
  for (const c of candidates) {
    if (typeof c === "string" && c.trim()) return c.trim();
  }
  return null;
}

/**
 * 从工作流输出中提取 Markdown 文本
 * 当没有结构化报告时，尝试从输出中提取文本内容
 */
export function extractMarkdownFromOutput(outputJson: Record<string, unknown>): string {
  if (!outputJson) return "";
  const finalOutput = outputJson.finalOutput as Record<string, unknown> | undefined;
  const candidates = [
    outputJson.markdown,
    outputJson.content,
    outputJson.report_markdown,
    outputJson.analysis_markdown,
    outputJson.text,
    outputJson.finalReportMarkdown,
    finalOutput?.finalReportMarkdown,
    finalOutput?.markdown,
    finalOutput?.text,
    finalOutput?.content,
    (outputJson.result as Record<string, unknown>)?.markdown,
    (outputJson.result as Record<string, unknown>)?.content,
  ];
  for (const c of candidates) {
    if (typeof c === "string" && c.trim()) return c.trim();
  }
  return "";
}

// ---- 页面布局持久化（executeAnalysis 完成后调用）----

export interface PageLayoutBlock {
  type: string;
  aiOutput?: {
    markdown?: string;
    chartPayloads?: Array<Record<string, any>>;
    dimensionCode?: string;
    generatedAt?: string;
  };
  [key: string]: any;
}

export interface PageLayoutSaveRequest {
  shopId: string;
  pageKey: string;
  layout: {
    blocks: PageLayoutBlock[];
    style?: Record<string, any>;
  };
  style?: Record<string, any>;
  generatedBy: string;
}

/**
 * 将 AI 分析结果（markdown + chartPayloads）持久化为页面布局
 * executeAnalysis 完成后调用，使分析结果在刷新后仍然可用
 * POST /api/page-layouts
 */
export async function savePageLayout(
  pageKey: string,
  shopId: string,
  markdown: string,
  chartPayloads: Array<Record<string, any>>,
  dimensionCode: string,
  generatedAt: string,
): Promise<void> {
  const block: PageLayoutBlock = {
    type: "ai_report",
    aiOutput: {
      markdown,
      chartPayloads,
      dimensionCode,
      generatedAt,
    },
  };
  const body: PageLayoutSaveRequest = {
    shopId,
    pageKey,
    layout: { blocks: [block] },
    style: {},
    generatedBy: "ai",
  };
  try {
    await apiJSON(
      "/api/page-layouts",
      {
        method: "POST",
        body: JSON.stringify(body),
      },
    );
  } catch (e) {
    console.warn("[savePageLayout] Failed to persist layout:", e);
  }
}
