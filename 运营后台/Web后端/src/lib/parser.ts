/**
 * 文件解析与预处理（移植自 ai_report.rs）
 *
 * - xlsx/xls：xlsx 库读取所有 sheet → tab 分隔文本
 * - csv/txt/md：直接 utf8 读取
 * - docx：mammoth 提取纯文本
 * - pdf：pdf-parse 提取文本
 *
 * 预处理：
 *  - data 类：保留表头 + 前 100 行 + 数值列统计摘要
 *  - document 类：保留标题/列表项/段落首尾，普通段落折叠
 */
import * as XLSX from "xlsx";
import mammoth from "mammoth";
import fs from "node:fs/promises";
import fsSync from "node:fs";
import path from "node:path";

export type FileCategory = "data" | "document";

export interface FileContent {
  filename: string;
  content: string;
  category?: FileCategory;
}

export interface FileGroup {
  category: FileCategory;
  files: FileContent[];
  total_chars: number;
}

const MAX_ROWS = 500;
const MAX_FILE_CHARS_DATA = 15000;
const MAX_FILE_CHARS_DOC = 10000;
const MAX_TOTAL_CHARS = 50000;

export function classifyFile(ext: string): FileCategory | null {
  const e = ext.toLowerCase().replace(/^\./, "");
  if (e === "xlsx" || e === "xls" || e === "csv") return "data";
  if (e === "txt" || e === "md" || e === "docx" || e === "pdf") return "document";
  return null;
}

// ==================== 单文件读取 ====================

async function readExcelFile(filePath: string): Promise<string> {
  const buf = await fs.readFile(filePath);
  const workbook = XLSX.read(buf, { type: "buffer" });
  const out: string[] = [];
  for (const sheetName of workbook.SheetNames) {
    out.push(`\n=== Sheet: ${sheetName} ===`);
    const ws = workbook.Sheets[sheetName];
    if (!ws) continue;
    const rows = XLSX.utils.sheet_to_json<unknown[]>(ws, {
      header: 1,
      raw: true,
      defval: "",
      blankrows: false,
    });
    let count = 0;
    for (const row of rows) {
      if (count >= MAX_ROWS) {
        out.push("... (行数过多已截断)");
        break;
      }
      const cells = (row as unknown[]).map((cell) => {
        if (cell === null || cell === undefined || cell === "") return "";
        if (typeof cell === "number") return String(cell);
        if (typeof cell === "boolean") return String(cell);
        if (cell instanceof Date) return cell.toISOString();
        return String(cell);
      });
      out.push(cells.join("\t"));
      count++;
    }
  }
  return out.join("\n");
}

async function readTextFile(filePath: string): Promise<string> {
  return await fs.readFile(filePath, "utf8");
}

async function readDocxFile(filePath: string): Promise<string> {
  const result = await mammoth.extractRawText({ path: filePath });
  return result.value || "";
}

async function readPdfFile(filePath: string): Promise<string> {
  // pdf-parse 仅 CommonJS 导出；动态 require 避开包根 index.js 的 debug 路径
  const { createRequire } = await import("node:module");
  const require = createRequire(import.meta.url);
  const pdfParse: (b: Buffer) => Promise<{ text: string }> = require("pdf-parse/lib/pdf-parse.js");
  const buf = await fs.readFile(filePath);
  const r = await pdfParse(buf);
  return r.text || "";
}

async function readByExt(filePath: string, ext: string): Promise<string> {
  const e = ext.toLowerCase();
  if (e === "xlsx" || e === "xls") return readExcelFile(filePath);
  if (e === "csv" || e === "txt" || e === "md") return readTextFile(filePath);
  if (e === "docx") return readDocxFile(filePath);
  if (e === "pdf") return readPdfFile(filePath);
  throw new Error(`不支持的扩展名: ${ext}`);
}

// ==================== 预处理 ====================

/**
 * 数据类文件预处理：保留表头 + 前 100 行 + 数值列统计摘要
 */
function preprocessDataFile(content: string, maxChars: number): string {
  const lines = content.split("\n");
  const totalLines = lines.length;

  if (totalLines <= 101) {
    if (content.length <= maxChars) return content;
    return content.slice(0, maxChars) + "\n... (内容过长已截断)";
  }

  let result = "";
  if (lines[0]) result += lines[0] + "\n";
  for (let i = 1; i <= 100 && i < lines.length; i++) {
    result += lines[i] + "\n";
  }

  result += `\n--- 统计摘要 ---\n`;
  result += `总行数: ${totalLines} (表头 + ${totalLines - 1} 行数据)\n`;

  const header = lines[0];
  if (header) {
    const colNames = header.split("\t");
    const colStats: Array<{ name: string; min: number; max: number; avg: number }> = [];
    for (let colIdx = 0; colIdx < colNames.length; colIdx++) {
      const nums: number[] = [];
      for (let i = 1; i < lines.length; i++) {
        const cells = lines[i].split("\t");
        const cell = cells[colIdx];
        if (cell == null) continue;
        const cleaned = cell.replace(/,/g, "").replace(/¥|￥|%/g, "").trim();
        const n = Number(cleaned);
        if (!Number.isNaN(n) && cleaned !== "") nums.push(n);
      }
      if (nums.length > 5) {
        const min = Math.min(...nums);
        const max = Math.max(...nums);
        const avg = nums.reduce((a, b) => a + b, 0) / nums.length;
        colStats.push({ name: colNames[colIdx].trim(), min, max, avg });
      }
    }
    if (colStats.length > 0) {
      result += "数值列统计:\n";
      for (const s of colStats) {
        result += `  ${s.name}: min=${s.min.toFixed(2)}, max=${s.max.toFixed(2)}, avg=${s.avg.toFixed(2)}\n`;
      }
    }
  }

  if (result.length > maxChars) {
    result = result.slice(0, maxChars) + "\n... (内容过长已截断)";
  }
  return result;
}

/**
 * 文档类文件预处理：保留标题/列表项/分割线，普通段落折叠
 */
function preprocessDocFile(content: string, maxChars: number): string {
  const lines = content.split("\n");
  let result = "";
  for (const line of lines) {
    const trimmed = line.trim();

    if (trimmed.startsWith("#")) {
      result += line + "\n";
      continue;
    }
    if (
      trimmed.startsWith("- ") ||
      trimmed.startsWith("* ") ||
      /^\d+\.\s/.test(trimmed)
    ) {
      result += line + "\n";
      continue;
    }
    if (/^---+$/.test(trimmed)) {
      result += line + "\n";
      continue;
    }

    if (trimmed.length > 250) {
      const prefix = trimmed.slice(0, 150);
      const suffix = trimmed.slice(-50);
      result += prefix + "..." + suffix + "\n";
    } else {
      result += line + "\n";
    }

    if (result.length > maxChars) {
      return result.slice(0, maxChars) + "\n... (内容过长已截断)";
    }
  }
  if (result.length > maxChars) {
    return result.slice(0, maxChars) + "\n... (内容过长已截断)";
  }
  return result;
}

// ==================== 入口：从上传目录读取文件并分组 ====================

export interface ScannedFileInfo {
  name: string;
  size: number;
  ext: string;
  category: string;
  parse_failed: boolean;
}

/**
 * 列出 sessionDir 下的所有支持文件（不解析内容，只返回元信息）
 */
export function scanSessionDir(sessionDir: string): ScannedFileInfo[] {
  if (!fsSync.existsSync(sessionDir) || !fsSync.statSync(sessionDir).isDirectory()) {
    throw `上传会话不存在: ${path.basename(sessionDir)}`;
  }
  const entries = fsSync.readdirSync(sessionDir);
  const result: ScannedFileInfo[] = [];
  for (const name of entries) {
    const full = path.join(sessionDir, name);
    const stat = fsSync.statSync(full);
    if (!stat.isFile()) continue;
    const ext = path.extname(name).replace(/^\./, "").toLowerCase();
    const category = classifyFile(ext);
    if (!category) continue;
    result.push({
      name,
      size: stat.size,
      ext,
      category,
      parse_failed: false,
    });
  }
  return result;
}

/**
 * 读取上传目录中所有支持文件，按 data/document 分组返回。
 * 与 ai_report.rs::read_folder_files_grouped 等价。
 */
export async function readSessionFilesGrouped(sessionDir: string): Promise<FileGroup[]> {
  if (!fsSync.existsSync(sessionDir)) {
    throw `上传会话不存在`;
  }
  const entries = fsSync.readdirSync(sessionDir);

  const dataFiles: FileContent[] = [];
  const docFiles: FileContent[] = [];
  let dataChars = 0;
  let docChars = 0;

  for (const name of entries) {
    const full = path.join(sessionDir, name);
    const stat = fsSync.statSync(full);
    if (!stat.isFile()) continue;
    const ext = path.extname(name).replace(/^\./, "").toLowerCase();
    const category = classifyFile(ext);
    if (!category) continue;

    let raw = "";
    try {
      raw = await readByExt(full, ext);
    } catch (e) {
      console.warn(`[parser] 读取文件 ${name} 失败:`, e);
      continue;
    }
    if (!raw) continue;

    const processed =
      category === "data"
        ? preprocessDataFile(raw, MAX_FILE_CHARS_DATA)
        : preprocessDocFile(raw, MAX_FILE_CHARS_DOC);

    const fc: FileContent = { filename: name, content: processed, category };
    if (category === "data") {
      dataChars += processed.length;
      dataFiles.push(fc);
    } else {
      docChars += processed.length;
      docFiles.push(fc);
    }

    if (dataChars + docChars >= MAX_TOTAL_CHARS) break;
  }

  const groups: FileGroup[] = [];
  if (dataFiles.length > 0) {
    groups.push({ category: "data", files: dataFiles, total_chars: dataChars });
  }
  if (docFiles.length > 0) {
    groups.push({ category: "document", files: docFiles, total_chars: docChars });
  }

  if (groups.length === 0) {
    throw "上传的文件中没有可解析的内容（.xlsx/.xls/.csv/.txt/.md/.docx/.pdf）";
  }
  return groups;
}

/**
 * 旧版兼容：扁平读取所有支持文件（不分组）
 */
export async function readSessionFilesFlat(sessionDir: string): Promise<FileContent[]> {
  const groups = await readSessionFilesGrouped(sessionDir);
  return groups.flatMap((g) => g.files);
}
