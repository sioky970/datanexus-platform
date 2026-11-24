/**
 * AI 分析维度注册表 + 全局重新分析编排
 *
 * 汇总店铺数据分组下所有 AI 分析页（AnalysisPage 系页面 + 分析报告页）的维度定义，
 * 供全局「重新分析全部报告」按钮统一编排：基于最新上传数据批量重新生成已有报告。
 *
 * 2026-11-10 统一口径：所有生成（全量 / 按板块 / 按维度）统一走平台后端
 * `/api/report-generation/jobs` 作业接口——排队、并发、失败重试、原子入库与回滚
 * 全部由后端队列负责，前端只提交参数并轮询作业状态。
 * 各维度独立 UPSERT 写 `analysis_report_cache`，只变动本次生成的板块。
 *
 * 各分析页仍从本注册表所属页面各自渲染（维度定义保留在页面文件中并导出，
 * 本注册表仅聚合引用，避免重复维护同一份维度配置）。
 */
import { SALES_DIMENSIONS } from "@/pages/SalesAnalysis";
import { ORDER_DIMENSIONS } from "@/pages/OrderAnalysis";
import { TRAFFIC_QUALITY_DIMENSIONS } from "@/pages/TrafficQuality";
import { CHANNEL_COMPARISON_DIMENSIONS } from "@/pages/ChannelComparison";
import { CHANNEL_ANALYSIS_DIMENSIONS } from "@/pages/ChannelAnalysis";
import { KEYWORD_ANALYSIS_DIMENSIONS } from "@/pages/KeywordAnalysis";
import { CONVERSION_DIMENSIONS } from "@/pages/ConversionAnalysis";
import { USER_BEHAVIOR_DIMENSIONS } from "@/pages/UserBehavior";
import { SEARCH_TRAFFIC_DIMENSIONS } from "@/pages/SearchTrafficAnalysis";
import { SEARCH_QUALITY_DIMENSIONS } from "@/pages/SearchQualityAnalysis";
import { KEYWORD_VALUE_DIMENSIONS } from "@/pages/KeywordValueAnalysis";
import { KEYWORD_STRATEGY_DIMENSIONS } from "@/pages/KeywordStrategyAnalysis";
import { DIMENSIONS as REPORTS_DIMENSIONS } from "@/pages/Reports";
import { fetchAllLatestReports } from "@/lib/report-api";
import {
  createReportGenerationJob,
  waitReportGenerationJob,
  isReportTaskTerminal,
  type ReportGenerationJob,
  type ReportGenerationRequest,
  type ReportGenerationTask,
} from "@/lib/report-generation-api";

// 全局重新分析所需的最小维度结构（页面侧为完整 DimItem，结构兼容）
export interface RegistryDim {
  code: string;
  label: string;
  prompt: string;
}

export interface RegistryPage {
  /** 对应 merchant_page_layouts.page_key，无则不持久化布局 */
  pageKey?: string;
  pageLabel: string;
  dimensions: RegistryDim[];
}

export const ANALYSIS_PAGE_REGISTRY: RegistryPage[] = [
  { pageKey: "sales-analysis", pageLabel: "销售分析", dimensions: SALES_DIMENSIONS },
  // 营销分析页面已删除（2026-09-17），从注册表移除
  // 收入分析页面已删除（2026-09-16），从注册表移除
  { pageKey: "order-analysis", pageLabel: "订单分析", dimensions: ORDER_DIMENSIONS },
  { pageKey: "traffic-quality", pageLabel: "流量质量", dimensions: TRAFFIC_QUALITY_DIMENSIONS },
  { pageKey: "channel-comparison", pageLabel: "渠道对比", dimensions: CHANNEL_COMPARISON_DIMENSIONS },
  // 渠道分析页报告走后端报告缓存恢复，无需 page_layouts 持久化，故不设 pageKey
  { pageLabel: "渠道分析", dimensions: CHANNEL_ANALYSIS_DIMENSIONS },
  // 关键词分析页（行业数据分组）同样走后端报告缓存恢复，故不设 pageKey
  { pageLabel: "关键词分析", dimensions: KEYWORD_ANALYSIS_DIMENSIONS },
  { pageKey: "conversion-analysis", pageLabel: "转化分析", dimensions: CONVERSION_DIMENSIONS },
  { pageLabel: "用户行为", dimensions: USER_BEHAVIOR_DIMENSIONS },
  { pageLabel: "搜索流量分析", dimensions: SEARCH_TRAFFIC_DIMENSIONS },
  { pageLabel: "搜索质量分析", dimensions: SEARCH_QUALITY_DIMENSIONS },
  { pageLabel: "关键词价值", dimensions: KEYWORD_VALUE_DIMENSIONS },
  { pageLabel: "关键词策略", dimensions: KEYWORD_STRATEGY_DIMENSIONS },
  { pageLabel: "分析报告", dimensions: REPORTS_DIMENSIONS },
];

/** 汇总全部维度的扁平列表（含所属页面与 pageKey），供全局编排使用 */
export function collectAnalysisDims(): Array<RegistryDim & { pageLabel: string; pageKey?: string }> {
  return ANALYSIS_PAGE_REGISTRY.flatMap((p) =>
    p.dimensions.map((d) => ({
      code: d.code,
      label: d.label,
      prompt: d.prompt,
      pageLabel: p.pageLabel,
      pageKey: p.pageKey,
    }))
  );
}

/** 维度 code → 页面/维度中文名（仅用于进度与结果展示） */
const DIM_LABELS = new Map(
  collectAnalysisDims().map((d) => [d.code, { label: d.label, pageLabel: d.pageLabel }]),
);

// ──────────────────────────────────────────────────────────────
// 作业编排
// ──────────────────────────────────────────────────────────────

export interface ReanalyzeResultItem {
  code: string;
  label: string;
  pageLabel: string;
  ok: boolean;
  error?: string;
}

export interface ReanalyzeSummary {
  total: number;
  success: number;
  failed: number;
  aborted: boolean;
  items: ReanalyzeResultItem[];
}

interface JobTaskLabel {
  label: string;
  pageLabel: string;
}

function describeTask(task: ReportGenerationTask): JobTaskLabel {
  if (task.kind === "industry") return { label: "行业数据", pageLabel: "数据准备" };
  if (task.kind === "plan") return { label: "执行方案", pageLabel: "执行方案" };
  const meta = DIM_LABELS.get(task.entryCode);
  return {
    label: meta?.label || task.entryCode || task.sectionLabel,
    pageLabel: meta?.pageLabel || task.sectionLabel || "分析",
  };
}

/** 作业进度：已完成数 / 总数 / 当前执行项 */
function reportJobProgress(
  job: ReportGenerationJob,
  onProgress: (done: number, total: number, currentLabel: string) => void,
) {
  const tasks = job.tasks ?? [];
  const done = tasks.filter((t) => isReportTaskTerminal(t.status)).length;
  const running = tasks.find((t) => !isReportTaskTerminal(t.status));
  const current = running ? describeTask(running) : null;
  onProgress(done, job.total || tasks.length, current ? `${current.pageLabel} · ${current.label}` : "");
}

/** 作业终态 → 前端汇总（skipped 视为正常跳过，不计失败） */
function summarizeJob(job: ReportGenerationJob, aborted: boolean): ReanalyzeSummary {
  const tasks = job.tasks ?? [];
  const items: ReanalyzeResultItem[] = tasks.map((t) => {
    const { label, pageLabel } = describeTask(t);
    const ok = t.status === "succeeded" || t.status === "skipped";
    return {
      code: t.entryCode || `${t.kind}:${t.sectionKey}`,
      label,
      pageLabel,
      ok,
      error: ok ? undefined : t.message || "生成失败",
    };
  });
  return {
    total: job.total || tasks.length,
    success: tasks.filter((t) => t.status === "succeeded").length,
    failed: tasks.filter((t) => t.status === "failed").length,
    aborted,
    items,
  };
}

/** 创建作业 → 轮询至终态 → 汇总（额度/积压错误由 create 抛出 ApiError，code 42901/42902） */
async function runReportGenerationJob(
  req: ReportGenerationRequest,
  opts: {
    onProgress: (done: number, total: number, currentLabel: string) => void;
    shouldAbort: () => boolean;
  },
): Promise<ReanalyzeSummary> {
  const created = await createReportGenerationJob(req);
  reportJobProgress(created, opts.onProgress);
  const { job, aborted } = await waitReportGenerationJob(created.jobId, {
    onTick: (j) => reportJobProgress(j, opts.onProgress),
    shouldAbort: opts.shouldAbort,
  });
  return summarizeJob(job, aborted);
}

/**
 * 基于最新数据重新生成「所有已生成的」AI 分析报告。
 * 只重新生成已存在的报告（fetchAllLatestReports 中 found=true 的维度），
 * 不自动生成从未生成的维度，避免一次性触发海量 AI 调用。
 */
export async function reanalyzeExistingReports(opts: {
  shopId: string;
  onProgress: (done: number, total: number, currentLabel: string) => void;
  shouldAbort: () => boolean;
}): Promise<ReanalyzeSummary> {
  const { shopId, onProgress, shouldAbort } = opts;

  // 1. 拉取所有已生成报告
  let allLatest: Record<string, { found: boolean }> = {};
  try {
    allLatest = await fetchAllLatestReports(shopId);
  } catch {
    allLatest = {};
  }

  // 2. 找出已生成的维度，交给统一作业按维度强制重生成
  const entryCodes = collectAnalysisDims()
    .filter((d) => allLatest[d.code]?.found)
    .map((d) => d.code);
  if (entryCodes.length === 0) {
    return { total: 0, success: 0, failed: 0, aborted: false, items: [] };
  }

  return runReportGenerationJob(
    { shopId, scope: "entries", strategy: "force", entryCodes },
    { onProgress, shouldAbort },
  );
}

/**
 * 每日「一键生成全部」：一次作业执行全量分析
 * （全部页面维度 + 行业数据 + 执行方案）。
 * 每日额度由后端在创建全量作业时原子占用，前端不再单独 claim。
 */
export async function generateAllAnalysis(opts: {
  shopId: string;
  onProgress: (done: number, total: number, currentLabel: string) => void;
  shouldAbort: () => boolean;
}): Promise<ReanalyzeSummary> {
  const { shopId, onProgress, shouldAbort } = opts;
  return runReportGenerationJob(
    { shopId, scope: "all", strategy: "force" },
    { onProgress, shouldAbort },
  );
}
