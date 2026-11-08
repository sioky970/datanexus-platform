/**
 * AI 分析 handler
 *
 * 命令清单：
 *  - ai_validate_key({ apiKey })：直连 DeepSeek 验证 Key
 *  - ai_scan_folder / ai_scan_folder_v2  → Web 端废弃，引导用户使用上传功能
 *  - ai_analyze_documents({ sessionId, templateId })：3 步分组编排（与 Tauri 等价）
 *  - ai_analyze_reports({ sessionId, templateId })：旧版兼容（不分组、不推进度）
 *  - ai_export_report：Web 端通过浏览器 Blob 下载，此命令保留为成功 noop
 */
import path from "node:path";
import fs from "node:fs";
import { fileURLToPath } from "node:url";
import type { HandlerMap } from "../routes/cmd.js";
import {
  readSessionFilesGrouped,
  readSessionFilesFlat,
  scanSessionDir,
  type FileContent,
} from "../lib/parser.js";
import {
  callDeepSeek,
  validateApiKey,
  analyzeDocumentsGrouped,
  DEFAULT_API_KEY,
} from "../lib/deepseek.js";
import { getConfig } from "../lib/db.js";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const UPLOAD_BASE = path.resolve(__dirname, "../../data/uploads");

const SCAN_DEPRECATED =
  "Web 版不再支持文件夹扫描，请使用页面上的「上传报表与文档」功能";

function resolveSessionDir(sessionId: unknown): string {
  if (typeof sessionId !== "string" || !sessionId) {
    throw "缺少 sessionId（请先上传文件）";
  }
  // 防止路径穿越
  if (sessionId.includes("/") || sessionId.includes("\\") || sessionId.includes("..")) {
    throw "sessionId 非法";
  }
  const dir = path.join(UPLOAD_BASE, sessionId);
  if (!fs.existsSync(dir)) {
    throw "上传会话不存在或已过期，请重新上传";
  }
  return dir;
}

/**
 * 读取 DeepSeek API Key：优先 config 表 deepseek_api_key，否则使用内置默认 Key
 */
function readApiKey(): string {
  try {
    const v = getConfig("deepseek_api_key");
    if (v && v.trim()) return v.trim();
  } catch {
    // ignore
  }
  return DEFAULT_API_KEY;
}

export const handlers: HandlerMap = {
  /**
   * 验证 DeepSeek API Key
   */
  ai_validate_key: async (args: any) => {
    const apiKey = (args?.apiKey || args?.api_key || "").toString();
    if (!apiKey) throw "请输入 API Key";
    return await validateApiKey(apiKey);
  },

  /**
   * 旧版扫描 → 提示走上传
   */
  ai_scan_folder: async () => {
    throw SCAN_DEPRECATED;
  },
  ai_scan_folder_v2: async () => {
    throw SCAN_DEPRECATED;
  },

  /**
   * 列出已上传的文件（前端可在重新进入时恢复）
   */
  ai_list_session_files: async (args: any) => {
    const dir = resolveSessionDir(args?.sessionId);
    return scanSessionDir(dir);
  },

  /**
   * 核心：分组分析（数据 + 文档 + 综合汇总），通过 SSE 推进度
   *
   * args: { sessionId, templateId }
   * 返回：JSON.stringify(AnalysisResult) —— 与 Tauri 端格式一致
   */
  ai_analyze_documents: async (args: any) => {
    const sessionId = args?.sessionId || args?.session_id;
    const templateId = (args?.templateId || args?.template_id || "comprehensive_report").toString();
    const dir = resolveSessionDir(sessionId);

    const groups = await readSessionFilesGrouped(dir);
    const apiKey = readApiKey();

    // 调用器：直连 DeepSeek
    const callAi = async (tplId: string, files: FileContent[]) => {
      return await callDeepSeek(apiKey, tplId, files);
    };

    const result = await analyzeDocumentsGrouped(groups, callAi, templateId);
    return JSON.stringify(result);
  },

  /**
   * 旧版兼容：扁平分析（不分组、不推进度），返回原始 markdown 字符串
   *
   * args: { sessionId, templateId }
   */
  ai_analyze_reports: async (args: any) => {
    const sessionId = args?.sessionId || args?.session_id;
    const templateId = (args?.templateId || args?.template_id || "weekly_summary").toString();
    const dir = resolveSessionDir(sessionId);

    const files = await readSessionFilesFlat(dir);
    if (files.length === 0) throw "上传文件中没有可分析的内容";
    const apiKey = readApiKey();
    return await callDeepSeek(apiKey, templateId, files);
  },

  /**
   * Web 端的导出：实际下载在前端做（Blob + a[download]），此命令保留为 noop
   */
  ai_export_report: async () => {
    return { success: true, message: "Web 端请使用浏览器下载" };
  },
};
