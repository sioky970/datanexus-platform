/**
 * 内容生成流水线 API（2026-12-01）
 *
 * 链路口径：采集数据入库成功后，后端自动触发一次全量生成（按星图页面分组，
 * 每页一次 AI 调用产出该页全部章节）。前端不提供生成入口，只负责展示进度。
 *
 *   GET  /api/content-pipeline/jobs/latest?shopId=  最近一次作业（运行中优先）
 *   GET  /api/content-pipeline/jobs/{jobId}         轮询进度
 *
 * 响应本来就是「星域 → 页面 → 章节」三层，直接照星图渲染即可。
 */
import { apiJSON } from "./api-fetch";

export interface ContentPipelineSection {
  code: string;
  label: string;
  done: boolean;
}

export type ContentPipelineTaskKind = "page" | "industry" | "market" | "plan";

export interface ContentPipelinePage {
  key: string;
  label: string;
  constellation: string;
  kind: ContentPipelineTaskKind;
  status: string;
  progress: number;
  message: string;
  sectionTotal: number;
  sectionDone: number;
  sections: ContentPipelineSection[];
  tokens: number;
  durationMs: number;
  startedAt?: string;
  finishedAt?: string;
}

export interface ContentPipelineDomain {
  id: string;
  index: string;
  label: string;
  color: string;
  totalPages: number;
  donePages: number;
  pages: ContentPipelinePage[];
}

export interface ContentPipelineJob {
  jobId: string;
  shopId: string;
  trigger: string;
  status: string;
  totalPages: number;
  donePages: number;
  failedPages: number;
  totalSections: number;
  doneSections: number;
  progress: number;
  message: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  elapsedMs: number;
  domains: ContentPipelineDomain[];
}

const ACTIVE_STATUS = new Set(["queued", "running"]);

/** 作业是否还在跑（决定是否继续轮询） */
export function isContentPipelineActive(status: string | undefined | null): boolean {
  return !!status && ACTIVE_STATUS.has(String(status));
}

/** 最近一次作业；没有作业时返回 null */
export async function fetchLatestContentPipelineJob(
  shopId?: string,
): Promise<ContentPipelineJob | null> {
  const query = shopId ? `?shopId=${encodeURIComponent(shopId)}` : "";
  const data = await apiJSON<{ job?: ContentPipelineJob | null } | null>(
    `/api/content-pipeline/jobs/latest${query}`,
  );
  return data?.job ?? null;
}

export async function fetchContentPipelineJob(jobId: string): Promise<ContentPipelineJob> {
  return apiJSON<ContentPipelineJob>(`/api/content-pipeline/jobs/${encodeURIComponent(jobId)}`);
}
