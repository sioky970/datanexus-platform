import * as XLSX from 'xlsx';

export interface ExcelParsedRow {
  sheetName: string;
  rowIndex: number;
  text: string;
}

export interface ExcelParseOptions {
  /** 是否包含表头行（默认 true；false 时所有行都按数据行处理） */
  includeHeader?: boolean;
  /** 每个 sheet 最多解析多少行（默认 2000，防止巨型 xlsx 把浏览器卡死） */
  maxRowsPerSheet?: number;
  /** 最多解析多少个 sheet（默认 32，覆盖常见业务文件） */
  maxSheets?: number;
  /** 单元格空值是否输出（默认 false，过滤掉空字符串） */
  includeEmpty?: boolean;
}

export const DEFAULT_EXCEL_PARSE_OPTIONS: Required<ExcelParseOptions> = {
  includeHeader: true,
  maxRowsPerSheet: 2000,
  maxSheets: 32,
  includeEmpty: false,
};

export const EXCEL_EXTS = ['xlsx', 'xls', 'xlsm', 'xlsb', 'ods'];

function formatCell(cell: unknown): string {
  if (cell === null || cell === undefined) return '';
  if (cell instanceof Date) {
    return cell.toISOString().slice(0, 19).replace('T', ' ');
  }
  if (typeof cell === 'string') return cell.trim();
  if (typeof cell === 'number' || typeof cell === 'boolean') {
    return String(cell);
  }
  try {
    return JSON.stringify(cell);
  } catch {
    return '';
  }
}

/**
 * 判断给定的扩展名是否属于本工具可解析的电子表格格式。
 * 注意：.csv 不在此列，前端文本直通路径会覆盖它。
 */
export function isExcelLikeExt(ext: string): boolean {
  const lower = (ext || '').toLowerCase().replace(/^\./, '');
  return EXCEL_EXTS.includes(lower);
}

/**
 * 把 Excel 文件读取为字符串化的行数组。
 * 每个 sheet 的每一行变成 `{sheetName, rowIndex, text}`，
 * text 用「\t」拼好的列值，便于后端直接入库为解析原始块。
 */
export async function parseExcelFile(
  file: File,
  options: ExcelParseOptions = {}
): Promise<ExcelParsedRow[]> {
  const opts = { ...DEFAULT_EXCEL_PARSE_OPTIONS, ...options };
  const buffer = await file.arrayBuffer();
  const workbook = XLSX.read(buffer, { type: 'array', cellDates: true });
  const rows: ExcelParsedRow[] = [];

  const sheets = workbook.SheetNames.slice(0, opts.maxSheets);
  sheets.forEach((sheetName) => {
    const sheet = workbook.Sheets[sheetName];
    if (!sheet) return;
    const aoa = XLSX.utils.sheet_to_json<unknown[]>(sheet, {
      header: 1,
      raw: false,
      blankrows: false,
      defval: '',
    });
    const limited = aoa.slice(0, opts.maxRowsPerSheet);
    limited.forEach((row, idx) => {
      const cells = Array.isArray(row) ? row : [row];
      const text = cells
        .map((cell) => formatCell(cell))
        .filter((cell) => opts.includeEmpty || cell !== '')
        .join('\t');
      if (!text && !opts.includeEmpty) return;
      rows.push({ sheetName, rowIndex: idx, text });
    });
  });
  return rows;
}

/**
 * 把 Excel 行转换为发送给后端的解析原始块。
 * 每个块包含 sheet/row 元信息，便于人工评估和后续结构化提取。
 */
export function excelRowsToRawBlocks(
  rows: ExcelParsedRow[],
  assetID: string
): Array<{
  text: string;
  confidence: number;
  lineIndex: number;
  paragraphIndex: number;
  assetId: string;
  metadata: Record<string, unknown>;
}> {
  // 同一 sheet 视为一个段落，便于下游按 sheet 分组展示
  const sheetToParagraph: Record<string, number> = {};
  let nextParagraph = 0;
  return rows.map((row, lineIndex) => {
    if (!(row.sheetName in sheetToParagraph)) {
      sheetToParagraph[row.sheetName] = nextParagraph;
      nextParagraph += 1;
    }
    return {
      text: `[${row.sheetName}] ${row.text}`,
      // Excel 是结构化文本，按置信度 1.0 处理；下游可按需降权
      confidence: 1.0,
      lineIndex,
      paragraphIndex: sheetToParagraph[row.sheetName],
      assetId: assetID,
      metadata: {
        source: 'excel-parser',
        sheet: row.sheetName,
        rowIndex: row.rowIndex,
      },
    };
  });
}

export const excelRowsToOCRBlocks = excelRowsToRawBlocks;
