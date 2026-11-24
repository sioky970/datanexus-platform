// =====================================================================
// date-format.ts 用户端统一日期时间显示格式（2026-09-16）
// ---------------------------------------------------------------------
// 所有子页面的时间戳类字段统一显示为「YYYY-MM-DD HH:mm:ss」（北京时间）。
// 注意区分两种字符串语义：
//   1. 规范字面量 "YYYY-MM-DD HH:mm:ss"（后端 DB 字面量原样返回）→ 直接显示；
//   2. RFC3339 / Date / 时间戳（真实绝对时刻，如前端 new Date().toISOString()）
//      → 按浏览器本地时区（中国用户即北京时间）格式化。
// 数据日粒度字段（账期、采集数据日等，无时分秒语义）不使用本工具，保留 YYYY-MM-DD。
// =====================================================================

const pad = (n: number) => String(n).padStart(2, "0");

/** 规范字面量匹配：YYYY-MM-DD HH:mm:ss */
const LITERAL_FULL = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/;
/** 缺秒字面量：YYYY-MM-DD HH:mm */
const LITERAL_NO_SEC = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/;

/**
 * 统一格式化为 YYYY-MM-DD HH:mm:ss（北京时间语义）。
 * 无法解析时原样返回，空值返回 "--"。
 */
export function formatDateTime(input?: string | number | Date | null): string {
  if (input === null || input === undefined || input === "") return "--";
  if (input instanceof Date) {
    return isNaN(input.getTime())
      ? "--"
      : `${input.getFullYear()}-${pad(input.getMonth() + 1)}-${pad(input.getDate())} ${pad(input.getHours())}:${pad(input.getMinutes())}:${pad(input.getSeconds())}`;
  }
  const s = String(input).trim();
  if (LITERAL_FULL.test(s)) return s;
  if (LITERAL_NO_SEC.test(s)) return `${s}:00`;
  const d = new Date(s);
  if (isNaN(d.getTime())) return s;
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/**
 * 统一解析为毫秒时间戳，仅供排序/比较使用，语义与 formatDateTime 保持一致：
 * 规范字面量按北京时间解析，RFC3339 等按绝对时刻解析。
 */
export function parseDateTimeMs(input?: string | null): number {
  if (!input) return 0;
  const s = String(input).trim();
  if (LITERAL_FULL.test(s)) return new Date(`${s.replace(" ", "T")}+08:00`).getTime();
  if (LITERAL_NO_SEC.test(s)) return new Date(`${s.replace(" ", "T")}:00+08:00`).getTime();
  const d = new Date(s);
  return isNaN(d.getTime()) ? 0 : d.getTime();
}

/**
 * 数据库北京字面量直接显示（不做时区换算）。
 * 适用于「DB 存储字面量=北京时间、被驱动补 Z 标记」的字段（如套餐到期时间），
 * 若按绝对时刻解析再转本地会多出 8 小时。
 */
export function formatDateTimeLiteral(raw?: string | null): string {
  if (!raw) return "--";
  const s = raw.replace("T", " ");
  const m = s.match(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/);
  return m ? m[0] : s.slice(0, 19);
}
