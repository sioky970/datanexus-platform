/**
 * DeepSeek 调用与分组分析编排（移植自 ai_report.rs）
 *
 * - callDeepSeek：直连 https://api.deepseek.com/chat/completions
 * - validateApiKey：验证 Key
 * - analyzeDocumentsGrouped：3 步编排（数据分析 → 文档分析 → 综合汇总），通过 progress-bus 推送进度
 */
import { getTemplatePrompt } from "./prompts.js";
import type { FileContent, FileGroup } from "./parser.js";
import { publish } from "./progress-bus.js";

/** 内置默认 Key（与 ai_report.rs::DEFAULT_API_KEY 保持一致）
 *  备份仓库已脱敏：原硬编码密钥已移除（请轮换该密钥），改由调用方传入 */
export const DEFAULT_API_KEY = "";

const DEEPSEEK_URL = "https://api.deepseek.com/chat/completions";

interface ChatMessage {
  role: "system" | "user" | "assistant";
  content: string;
}

interface ChatResponse {
  choices?: Array<{ message?: { content?: string } }>;
}

export interface AnalysisProgress {
  step: number;
  total_steps: number;
  step_label: string;
  status: "running" | "done" | "error";
}

export interface AnalysisMetadata {
  total_files: number;
  data_files: number;
  doc_files: number;
  total_chars_processed: number;
  api_calls: number;
  timestamp: string;
}

export interface AnalysisResult {
  markdown: string;
  data_summary: string;
  doc_summary: string;
  metadata: AnalysisMetadata;
}

function buildUserContent(header: string, files: FileContent[]): string {
  let s = header + "\n\n";
  for (const fc of files) {
    s += `【文件: ${fc.filename}】\n${fc.content}\n\n`;
  }
  return s;
}

/**
 * 直连 DeepSeek 进行一次分析调用。
 */
export async function callDeepSeek(
  apiKey: string,
  templateId: string,
  files: FileContent[]
): Promise<string> {
  const systemPrompt = getTemplatePrompt(templateId);
  const userContent = buildUserContent("以下是需要分析的报表数据：", files);

  const body = {
    model: "deepseek-chat",
    messages: [
      { role: "system", content: systemPrompt },
      { role: "user", content: userContent },
    ] as ChatMessage[],
    temperature: 0.3,
    max_tokens: 4096,
  };

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 180_000);
  let resp: Response;
  try {
    resp = await fetch(DEEPSEEK_URL, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${apiKey}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
      signal: controller.signal,
    });
  } catch (e: any) {
    throw `API 请求失败: ${e?.message || e}`;
  } finally {
    clearTimeout(timer);
  }

  if (!resp.ok) {
    const text = await resp.text().catch(() => "");
    throw `API 返回错误 (${resp.status}): ${text}`;
  }
  const data = (await resp.json()) as ChatResponse;
  const content = data.choices?.[0]?.message?.content;
  if (!content) throw "API 未返回有效结果";
  return content;
}

/**
 * 验证 API Key（发送一个简短请求）
 */
export async function validateApiKey(apiKey: string): Promise<string> {
  const body = {
    model: "deepseek-chat",
    messages: [{ role: "user", content: "你好，请回复\"连接成功\"" }],
    temperature: 0.1,
    max_tokens: 20,
  };
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 30_000);
  let resp: Response;
  try {
    resp = await fetch(DEEPSEEK_URL, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${apiKey}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
      signal: controller.signal,
    });
  } catch (e: any) {
    throw `连接失败: ${e?.message || e}`;
  } finally {
    clearTimeout(timer);
  }
  if (!resp.ok) {
    const text = await resp.text().catch(() => "");
    throw `验证失败 (${resp.status}): ${text}`;
  }
  return "API Key 验证成功";
}

/**
 * 三步编排（数据分析 → 文档分析 → 综合汇总）
 *
 * @param fileGroups   parser.readSessionFilesGrouped 返回的分组
 * @param callAi       具体 AI 调用器（注入云端代理或直连 DeepSeek）
 * @param finalTemplateId 用户在前端选择的最终模板 ID
 */
export async function analyzeDocumentsGrouped(
  fileGroups: FileGroup[],
  callAi: (templateId: string, files: FileContent[]) => Promise<string>,
  finalTemplateId: string
): Promise<AnalysisResult> {
  const totalSteps = 3;
  let apiCalls = 0;
  let totalCharsProcessed = 0;
  let dataFilesCount = 0;
  let docFilesCount = 0;

  const dataGroup = fileGroups.find((g) => g.category === "data");
  const docGroup = fileGroups.find((g) => g.category === "document");
  if (dataGroup) {
    dataFilesCount = dataGroup.files.length;
    totalCharsProcessed += dataGroup.total_chars;
  }
  if (docGroup) {
    docFilesCount = docGroup.files.length;
    totalCharsProcessed += docGroup.total_chars;
  }

  const emit = (p: AnalysisProgress) => {
    publish("analysis_progress", p);
  };

  // 步骤 1：数据分析
  let dataSummary = "";
  if (dataGroup) {
    emit({
      step: 1,
      total_steps: totalSteps,
      step_label: "正在分析数据文件...",
      status: "running",
    });
    const header = "以下是需要分析的数据类文件（Excel/CSV等）：";
    const userContent = buildUserContent(header, dataGroup.files);
    const wrapped: FileContent[] = [
      { filename: "数据文件汇总", content: userContent, category: "data" },
    ];
    dataSummary = await callAi("data_analysis", wrapped);
    apiCalls++;
    emit({
      step: 1,
      total_steps: totalSteps,
      step_label: "数据分析完成",
      status: "done",
    });
  }

  // 步骤 2：文档分析
  let docSummary = "";
  if (docGroup) {
    emit({
      step: 2,
      total_steps: totalSteps,
      step_label: "正在分析文档文件...",
      status: "running",
    });
    const header = "以下是需要分析的文档类文件（TXT/Markdown/Word/PDF等）：";
    const userContent = buildUserContent(header, docGroup.files);
    const wrapped: FileContent[] = [
      { filename: "文档文件汇总", content: userContent, category: "document" },
    ];
    docSummary = await callAi("doc_summary", wrapped);
    apiCalls++;
    emit({
      step: 2,
      total_steps: totalSteps,
      step_label: "文档分析完成",
      status: "done",
    });
  }

  // 步骤 3：综合汇总
  emit({
    step: 3,
    total_steps: totalSteps,
    step_label: "正在生成综合报告...",
    status: "running",
  });
  const today = formatDateCN(new Date());
  const summaryContent =
    `【当前日期：${today}】\n【数据分析摘要】\n${dataSummary}\n\n【文档分析摘要】\n${docSummary}`;
  const wrapped: FileContent[] = [
    { filename: "分组分析摘要", content: summaryContent },
  ];
  const finalReport = await callAi(finalTemplateId, wrapped);
  apiCalls++;
  emit({
    step: 3,
    total_steps: totalSteps,
    step_label: "综合报告生成完成",
    status: "done",
  });

  return {
    markdown: finalReport,
    data_summary: dataSummary,
    doc_summary: docSummary,
    metadata: {
      total_files: dataFilesCount + docFilesCount,
      data_files: dataFilesCount,
      doc_files: docFilesCount,
      total_chars_processed: totalCharsProcessed,
      api_calls: apiCalls,
      timestamp: new Date().toISOString(),
    },
  };
}

function formatDateCN(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}年${m}月${day}日`;
}
