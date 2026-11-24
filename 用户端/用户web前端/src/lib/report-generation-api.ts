/**
 * 统一报告生成作业 API
 *
 * 全站唯一生成入口：一个接口 + 参数即可执行全量 / 按板块 / 按维度生成。
 *   POST /api/report-generation/jobs          创建作业（后端按 scope/strategy 计算任务并排队）
 *   GET  /api/report-generation/jobs/{jobId}  查询作业与任务明细（轮询）
 *   POST /api/report-generation/jobs/{jobId}/{cancel|retry|rollback}
 *
 * 口径：每个维度单行 UPSERT 写入 analysis_report_cache，只变动本次生成的板块；
 * 排队、并发、失败重试与回滚均由后端队列负责，前端只负责轮询展示。
 */
import { apiJSON } from "./api-fetch";

export type ReportJobScope = "all" | "sections" | "entries";
export type ReportJobStrategy = "missing" | "stale" | "force";
export type ReportTaskKind = "report" | "industry" | "plan";

export interface ReportGenerationRequest {
  shopId: string;
  scope?: ReportJobScope;
  strategy?: ReportJobStrategy;
  /** scope=sections 时必填 */
  sections?: string[];
  /** scope=entries 时必填 */
  entryCodes?: string[];
  includeIndustry?: boolean;
  includePlan?: boolean;
}

export interface ReportGenerationTask {
  id: string;
  sectionKey: string;
  sectionLabel: string;
  entryCode: string;
  kind: ReportTaskKind;
  status: string;
  message?: string;
  attempts: number;
  maxAttempts: number;
  progress: number;
  workflowRunId?: string;
  createdAt?: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface ReportGenerationJob {
  jobId: string;
  shopId: string;
  scope: ReportJobScope;
  strategy: ReportJobStrategy;
  status: string;
  total: number;
  succeeded: number;
  failed: number;
  skipped: number;
  includeIndustry: boolean;
  includePlan: boolean;
  quotaConsumed: boolean;
  message?: string;
  createdAt?: string;
  startedAt?: string;
  finishedAt?: string;
  progress?: number;
  tasks?: ReportGenerationTask[];
  sections?: Array<{ key: string; label: string; entryCodes: string[] }>;
}

/** 作业终态（终态后不再轮询） */
const JOB_TERMINAL = new Set(["succeeded", "partial", "failed", "canceled", "rolled_back"]);
/** 任务终态 */
const TASK_TERMINAL = new Set(["succeeded", "failed", "skipped", "canceled", "rolled_back"]);

export function isReportJobTerminal(status: string): boolean {
  return JOB_TERMINAL.has(String(status));
}

export function isReportTaskTerminal(status: string): boolean {
  return TASK_TERMINAL.has(String(status));
}

/** 创建作业（后端同步返回作业详情，任务已在排队） */
export async function createReportGenerationJob(
  req: ReportGenerationRequest,
): Promise<ReportGenerationJob> {
  return apiJSON<ReportGenerationJob>("/api/report-generation/jobs", {
    method: "POST",
    body: JSON.stringify(req),
  });
}

export async function getReportGenerationJob(jobId: string): Promise<ReportGenerationJob> {
  return apiJSON<ReportGenerationJob>(
    `/api/report-generation/jobs/${encodeURIComponent(jobId)}`,
  );
}

export async function cancelReportGenerationJob(jobId: string): Promise<ReportGenerationJob> {
  return apiJSON<ReportGenerationJob>(
    `/api/report-generation/jobs/${encodeURIComponent(jobId)}/cancel`,
    { method: "POST" },
  );
}

export async function retryReportGenerationJob(jobId: string): Promise<ReportGenerationJob> {
  return apiJSON<ReportGenerationJob>(
    `/api/report-generation/jobs/${encodeURIComponent(jobId)}/retry`,
    { method: "POST" },
  );
}

export async function rollbackReportGenerationJob(jobId: string): Promise<ReportGenerationJob> {
  return apiJSON<ReportGenerationJob>(
    `/api/report-generation/jobs/${encodeURIComponent(jobId)}/rollback`,
    { method: "POST" },
  );
}

export interface WaitReportJobOptions {
  /** 每次拿到最新作业状态时回调 */
  onTick?: (job: ReportGenerationJob) => void;
  /** 用户点击停止时返回 true → 调用 cancel 并返回当前状态 */
  shouldAbort?: () => boolean;
  /** 轮询间隔（毫秒），默认 2500 */
  intervalMs?: number;
  /** 最长等待时长（毫秒），默认 3 小时；超时抛错 */
  timeoutMs?: number;
}

/**
 * 轮询作业直到终态。
 * - 用户中止 → 调 cancel 接口，返回取消后的状态（任务已完成的仍保留）
 * - 超时 → 抛错（作业仍在后端继续执行，可再次查询）
 */
export async function waitReportGenerationJob(
  jobId: string,
  opts: WaitReportJobOptions = {},
): Promise<{ job: ReportGenerationJob; aborted: boolean }> {
  const { onTick, shouldAbort, intervalMs = 2500, timeoutMs = 3 * 60 * 60 * 1000 } = opts;
  const deadline = Date.now() + timeoutMs;
  let aborted = false;
  for (;;) {
    const job = await getReportGenerationJob(jobId);
    onTick?.(job);
    if (isReportJobTerminal(job.status)) return { job, aborted };
    if (!aborted && shouldAbort?.()) {
      aborted = true;
      const canceled = await cancelReportGenerationJob(jobId).catch(() => job);
      onTick?.(canceled);
      return { job: canceled, aborted: true };
    }
    if (Date.now() > deadline) {
      throw new Error("分析作业仍在执行，请稍后在页面刷新查看结果");
    }
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}
