/**
 * 数据准备编排 API 辅助层
 *
 * 打通「采集入库 → 大模型生成 → 页面渲染」链路：
 * - 采集完成（flow_daily 入库）后端自动启动编排（触发点 A）
 * - 前端进入应用时调用 ensure 幂等补齐缺失数据（触发点 B）
 * - 编排顺序：行业数据 → 经营日报 → 总体分析；全部完成后各页面数据渲染就绪
 */

import { apiJSON } from "./api-fetch";

/** 单阶段状态 */
export interface PrepStage {
  key: string;
  /** none | pending | running | done | failed | skipped */
  status: string;
  /** 0-100 */
  progress: number;
  message: string;
}

/** 数据准备编排整体状态 */
export interface PrepStatus {
  /** 总进度 0-100（非 skipped 阶段均摊） */
  overall: number;
  /** 全部阶段完成 */
  done: boolean;
  /** 编排任务正在运行（过渡层仅在此状态展示，登录/等待采集不遮挡） */
  running: boolean;
  /** 无采集数据，等待采集（编排暂不启动） */
  waitingData: boolean;
  /** 最新一次采集数据日期（YYYY-MM-DD，可空） */
  latestFlowDate: string;
  /** 检查失败时的错误提示 */
  error?: string;
  stages: PrepStage[];
}

/** 幂等触发数据准备编排（后端去重，重复调用安全） */
export async function ensureDataPreparation(): Promise<PrepStatus> {
  return apiJSON<PrepStatus>("/api/data-preparation/ensure", { method: "POST" });
}

/** 查询编排进度 */
export async function fetchDataPrepStatus(): Promise<PrepStatus> {
  return apiJSON<PrepStatus>("/api/data-preparation/status");
}

/** 阶段展示元数据（前端渲染阶段清单用） */
export const PREP_STAGE_META: Record<string, { title: string; desc: string }> = {
  industryData: { title: "行业数据生成", desc: "基于行业榜单快照生成当日行业分析" },
  dailySummary: { title: "经营日报总结", desc: "AI 总结当日店铺经营概况" },
  overallReport: { title: "总体分析报告", desc: "AI 生成店铺经营总体分析报告" },
};
