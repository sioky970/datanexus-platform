/**
 * 用户前端「页面 → 分析维度」映射（对齐 用户端/用户web前端/src/lib/analysisRegistry.ts，2026-10-15）
 *
 * 分析内容的生成粒度是「分析维度」（平台 business_entries，entryCode），
 * 而用户前端把维度按业务页面分组展示。客户端「分析生成」页需要同一套分组口径，
 * 故在此镜像一份映射（仅 code，不复制各维度的长提示词——生成时统一用通用提示词，
 * 结构与字数由后端 system prompt report.<code> 决定，见 platform_analysis.rs）。
 *
 * ⚠️ 用户前端新增/删除分析页或维度时，需同步本表；未收录的维度会归入「其他分析维度」。
 */

export interface AnalysisPageGroup {
  /** 页面名（与用户前端页面标题一致） */
  pageLabel: string;
  /** 该页面下的分析维度 entryCode（顺序即展示顺序） */
  codes: string[];
}

/** 其余未归属用户前端页面的维度（如已下线页面的历史遗留、报表/广告类维度）归入此组 */
export const OTHER_GROUP_LABEL = "其他分析维度";

export const ANALYSIS_PAGE_GROUPS: AnalysisPageGroup[] = [
  {
    pageLabel: "销售分析",
    codes: ["sales-trend-diagnosis", "peak-valley-analysis", "anomaly-detection", "sales-forecast"],
  },
  { pageLabel: "订单分析", codes: ["order-trends", "avg-order-value", "return-analysis"] },
  {
    pageLabel: "流量质量",
    codes: ["traffic-quality-score", "traffic-efficiency", "traffic-cost"],
  },
  { pageLabel: "渠道对比", codes: ["channel-efficiency", "channel-roi", "channel-strategy"] },
  { pageLabel: "渠道分析", codes: ["channel-analysis"] },
  { pageLabel: "关键词分析", codes: ["industry-keyword-analysis"] },
  {
    pageLabel: "转化分析",
    codes: ["funnel-diagnosis", "conversion-bottleneck", "conversion-optimization"],
  },
  { pageLabel: "用户行为", codes: ["user-path", "page-dwell", "behavior-pattern"] },
  {
    pageLabel: "搜索流量分析",
    codes: ["search-trend-diagnosis", "search-traffic-composition", "search-traffic-forecast"],
  },
  {
    pageLabel: "搜索质量分析",
    codes: ["search-conversion-analysis", "search-bounce-analysis", "search-intent-matching"],
  },
  {
    pageLabel: "关键词价值",
    codes: ["keyword-roi-analysis", "keyword-competition", "long-tail-keywords"],
  },
  {
    pageLabel: "关键词策略",
    codes: ["keyword-product-suggestion", "keyword-bidding-strategy", "keyword-combo-optimization"],
  },
  {
    pageLabel: "分析报告",
    codes: [
      "overall-analysis",
      "product-analysis",
      "traffic-analysis",
      "keyword-analysis",
      "operation-planning",
      "daily-summary",
      "weekly-summary",
      "monthly-summary",
      "customer-analysis",
    ],
  },
];

/** code → 页面名 反查表（用于「其他」分组判定与行内显示所属页面） */
export const CODE_TO_PAGE: Record<string, string> = (() => {
  const map: Record<string, string> = {};
  for (const g of ANALYSIS_PAGE_GROUPS) {
    for (const code of g.codes) map[code] = g.pageLabel;
  }
  return map;
})();

// ── 数据准备三阶段（平台 /api/data-preparation/*） ──

/** 阶段 key → 中文名（与 Go 后端 prepStages 的 key 对应；
 *  ⚠️ 生产后端可能比本地源码新（实测已多出 factDigest），未知 key 由页面回退显示原始 key） */
export const PREP_STAGE_LABELS: Record<string, string> = {
  factDigest: "事实摘要",
  industryData: "行业数据",
  dailySummary: "日报总结",
  overallReport: "总体分析",
};

/** 阶段状态 key → 中文（none|pending|running|done|failed|skipped） */
export const PREP_STATUS_LABELS: Record<string, string> = {
  none: "未生成",
  pending: "等待中",
  running: "生成中",
  done: "已完成",
  failed: "失败",
  skipped: "已跳过",
};
