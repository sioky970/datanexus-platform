/**
 * AI 分析维度注册表 + 全局重新分析编排
 *
 * 汇总店铺数据分组下所有 AI 分析页（AnalysisPage 系页面 + 分析报告页）的维度定义，
 * 供全局「重新分析全部报告」按钮统一编排：基于最新上传数据批量重新生成已有报告。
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
import { executeAnalysis, fetchAllLatestReports, savePageLayout, extractMarkdownFromOutput } from "@/lib/report-api";
import { extractChartPayloads } from "@/components/AnalysisPanel";
import { apiJSON } from "@/lib/api-fetch";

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

// ──────────────────────────────────────────────────────────────
// 全局重新分析编排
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

  // 2. 找出已生成的维度
  const toReanalyze = collectAnalysisDims().filter((d) => allLatest[d.code]?.found);

  const items: ReanalyzeResultItem[] = [];
  let success = 0;
  let failed = 0;
  let aborted = false;

  for (let i = 0; i < toReanalyze.length; i++) {
    if (shouldAbort()) {
      aborted = true;
      break;
    }
    const d = toReanalyze[i];
    const label = `${d.pageLabel} · ${d.label}`;
    onProgress(i, toReanalyze.length, label);
    try {
      const run = await executeAnalysis(d.code, shopId, d.prompt);
      const md = extractMarkdownFromOutput(run.outputJson);
      const charts = extractChartPayloads(run.outputJson);
      const generatedAt = run.finishedAt || new Date().toISOString();
      // 页面侧使用 pageKey 持久化布局，仅对声明了 pageKey 的页面落库
      if (d.pageKey && md) {
        savePageLayout(d.pageKey, shopId, md, charts as Array<Record<string, any>>, d.code, generatedAt).catch(() => {});
      }
      items.push({ code: d.code, label: d.label, pageLabel: d.pageLabel, ok: true });
      success++;
    } catch (e: any) {
      items.push({
        code: d.code,
        label: d.label,
        pageLabel: d.pageLabel,
        ok: false,
        error: typeof e === "string" ? e : e?.message || "失败",
      });
      failed++;
    }
  }

  onProgress(toReanalyze.length, toReanalyze.length, "");
  return { total: toReanalyze.length, success, failed, aborted, items };
}

/** 执行方案（结果侧）生成：POST /api/operation-plans/generate，受同一每日额度约束 */
export async function generateExecutionPlan(shopId: string): Promise<void> {
  await apiJSON("/api/operation-plans/generate", {
    method: "POST",
    body: JSON.stringify({ shopId }),
  });
}

/** 「一键生成全部」中执行方案步骤的展示标识 */
const EXECUTION_PLAN_STEP = { code: "execution-plan", label: "执行方案", pageLabel: "执行方案" };

/** 北京时间当日日期（YYYY-MM-DD），用于判断执行方案是否已在今日产出 */
function todayCST(): string {
  return new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai" }).format(new Date());
}

/**
 * 是否已有「今日生成」的执行方案。
 * 报告落缓存会由后端自动串行生成一版执行方案（maybeAutoGenerateExecutionPlan），
 * 因此末尾显式调用前先查最新版，避免同一天重复生成两版。
 */
async function hasExecutionPlanToday(shopId: string): Promise<boolean> {
  try {
    const data = await apiJSON<{ found?: boolean; plan?: { generatedAt?: string } }>(
      `/api/operation-plans/latest?shopId=${encodeURIComponent(shopId)}`
    );
    const at = String(data?.plan?.generatedAt ?? "");
    return !!data?.found && at.slice(0, 10) === todayCST();
  } catch {
    return false;
  }
}

/**
 * 每日「一键生成全部」（2026-11-04）：基于最新数据生成注册表内**全部维度**的 AI 分析报告，
 * 并在全部分析完成后串行产出**执行方案**（2026-11-04 起执行方案不再有独立生成入口，统一由此触发）。
 * 由顶部 TopBar 统一按钮触发，每日每用户仅允许一次（额度由后端 /api/analysis/daily-run/claim 原子占用）。
 */
export async function generateAllAnalysis(opts: {
  shopId: string;
  onProgress: (done: number, total: number, currentLabel: string) => void;
  shouldAbort: () => boolean;
  concurrency?: number;
}): Promise<ReanalyzeSummary> {
  const { shopId, onProgress, shouldAbort } = opts;
  const dims = collectAnalysisDims();
  // 末位为执行方案步骤：分析报告全部完成后串行生成，与其余维度共用同一次每日额度
  const total = dims.length + 1;
  const limit = Math.max(1, opts.concurrency ?? 8);
  const items: ReanalyzeResultItem[] = [];
  let next = 0;
  let doneCount = 0;
  let success = 0;
  let failed = 0;
  let aborted = false;

  const worker = async () => {
    while (true) {
      if (shouldAbort()) {
        aborted = true;
        return;
      }
      const idx = next++;
      if (idx >= dims.length) return;
      onProgress(doneCount, total, `${dims[idx].pageLabel} · ${dims[idx].label}`);
      const d = dims[idx];
      try {
        const run = await executeAnalysis(d.code, shopId, d.prompt);
        const md = extractMarkdownFromOutput(run.outputJson);
        const charts = extractChartPayloads(run.outputJson);
        const generatedAt = run.finishedAt || new Date().toISOString();
        if (d.pageKey && md) {
          savePageLayout(d.pageKey, shopId, md, charts as Array<Record<string, any>>, d.code, generatedAt).catch(() => {});
        }
        items.push({ code: d.code, label: d.label, pageLabel: d.pageLabel, ok: true });
        success++;
      } catch (e: any) {
        items.push({
          code: d.code,
          label: d.label,
          pageLabel: d.pageLabel,
          ok: false,
          error: typeof e === "string" ? e : e?.message || "失败",
        });
        failed++;
      } finally {
        doneCount++;
        onProgress(doneCount, total, "");
      }
    }
  };

  await Promise.all(Array.from({ length: Math.min(limit, dims.length) }, () => worker()));

  // 执行方案：依赖上文全部分析报告，故串行放在最后；失败只记为单项失败，不影响整体额度与报告成果
  if (!aborted && !shouldAbort()) {
    onProgress(doneCount, total, `${EXECUTION_PLAN_STEP.pageLabel} · 生成执行方案`);
    try {
      // 报告落缓存时后端已自动生成当日方案时直接跳过，避免重复产出；否则显式生成兜底
      if (!(await hasExecutionPlanToday(shopId))) {
        await generateExecutionPlan(shopId);
      }
      items.push({ ...EXECUTION_PLAN_STEP, ok: true });
      success++;
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "失败";
      // 与后端自动生成并发（「正在生成中」）不算失败：方案会由后台任务产出
      if (msg.includes("正在生成中")) {
        items.push({ ...EXECUTION_PLAN_STEP, ok: true });
        success++;
      } else {
        items.push({ ...EXECUTION_PLAN_STEP, ok: false, error: msg });
        failed++;
      }
    } finally {
      doneCount++;
      onProgress(doneCount, total, "");
    }
  }

  return { total, success, failed, aborted, items };
}
