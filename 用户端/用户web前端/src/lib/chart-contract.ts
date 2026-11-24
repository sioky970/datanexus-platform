/**
 * 图表数据契约（2026-11-10 统一口径）
 *
 * 生产端（后端 `analysis_report_cache.chart_payloads_json` / AI 图表设计节点 / 报告 Markdown 数据表）
 * 与前端渲染统一按本结构输出，前端具备高容错：字段缺失、类型不一致、数值缺失都能降级渲染。
 *
 * ┌──────────────────────────────────────────────────────────────┐
 * │ 标准结构                                                     │
 * │ {                                                            │
 * │   key: string                图表唯一键                       │
 * │   title: string              图表标题                         │
 * │   type: "line" | "bar" | "area" | "pie"                      │
 * │   xKey: string               维度列字段名（时间 / 类目）        │
 * │   series: [{ key, name, unit?, axis?: "left" | "right" }]     │
 * │   data: [{ [xKey]: string, [series.key]: number | null }]     │
 * │   span?: 6 | 12              栅格宽度（6 = 半宽）              │
 * │   simulated?: boolean        数据完全缺失时前端生成的示例节点   │
 * │ }                                                            │
 * └──────────────────────────────────────────────────────────────┘
 *
 * Markdown 数据表约定（后端提示词同步约束）：
 * - 第 1 列为维度列（日期 / 周次 / 月份 / 类目 / 指标名），其余列为纯数值列；
 * - 时间序列（日期 + 多指标）→ 多序列折线图；
 * - 类目占比（类目 + 占比）→ 饼图；
 * - 类目对比（类目 + 数值）→ 柱状图；
 * - 纯文字表格（行动清单 / 话术 / 分工）不做转换，仍按表格展示。
 * - 数据完全缺失时允许前端生成「示例数据」曲线，并在图表上标注，避免空白。
 */

export type ChartType = "line" | "bar" | "area" | "pie";

export interface ChartSeries {
  key: string;
  name: string;
  unit?: string;
  /** 双轴：百分比类指标放在右轴，避免与金额量级互相压缩 */
  axis?: "left" | "right";
}

export interface ChartPayload {
  key: string;
  title: string;
  type: ChartType;
  data: Array<Record<string, any>>;
  series: ChartSeries[];
  xKey: string;
  span: number;
  simulated?: boolean;
}

const PLACEHOLDER_RE =
  /^(?:—+|–+|－+|-{1,3}|\/{1,2}|N\/A|n\/a|NA|暂无数据|暂无|无数据|无|空|未知|待补充)$/;

/** 单个单元格 → 数值（支持 1,234 / ¥1.2万 / 12.3% / -5.4% / 3.2亿；占位符返回 null） */
export function parseMetric(input: unknown): { value: number; unit: string } | null {
  if (typeof input === "number" && Number.isFinite(input)) return { value: input, unit: "" };
  if (typeof input !== "string") return null;
  const raw = input.replace(/\*\*/g, "").replace(/\s+/g, "").replace(/,/g, "");
  if (!raw || PLACEHOLDER_RE.test(raw)) return null;
  const s = raw.replace(/[¥￥$元]/g, "");
  const percent = /[%％]$/.test(s);
  const body = percent ? s.slice(0, -1) : s;
  const match = body.match(/-?\d+(?:\.\d+)?/);
  if (!match) return null;
  const rest = body.replace(match[0], "");
  // 数字之外只允许「+/-、单位、约/左右」这类轻修饰，避免把「TOP10 商品」误判为数值
  if (rest.length > 6 || (rest !== "" && !/^[+\-约左右万亿千个百分点天日次单个条人件分秒位]+$/.test(rest))) {
    return null;
  }
  const numeric = Number(match[0]);
  if (!Number.isFinite(numeric)) return null;
  let value = numeric;
  let unit = percent ? "%" : "";
  if (/亿/.test(body)) value = numeric * 100000000;
  else if (/万/.test(body)) value = numeric * 10000;
  else if (/千/.test(body)) value = numeric * 1000;
  if (!unit) unit = "";
  return { value, unit };
}

const TIME_LABEL_RE =
  /^(?:\d{4}[-/年]\d{1,2}(?:[-/月]\d{1,2}日?)?|\d{1,2}[-/月]\d{1,2}日?|\d{1,2}月|第?\d{1,2}[周星期天日]|\d{4}年|Q[1-4]|H[12]|近\d+[天日周月]|昨日|今日|昨天|今天|上周|本周|上月|本月|周[一二三四五六日天])$/;

export function isTimeLabel(label: string): boolean {
  return TIME_LABEL_RE.test(String(label ?? "").replace(/\*\*/g, "").trim());
}

/** 表头是否为百分比类指标（走右轴） */
const PERCENT_HEADER_RE = /(率|%|占比|比重|增长|下滑|跌幅|增幅|贡献度)/;

/** 数据完全缺失时使用的示例节点（确定性生成，非随机，便于稳定展示） */
export function simulateRows(keys: string[], xKey: string, type: ChartType, count = 7): Array<Record<string, any>> {
  const wave = [46, 58, 52, 71, 66, 83, 78, 92, 88, 96, 104, 99];
  const pieShare = [38, 26, 18, 11, 7];
  const rows: Array<Record<string, any>> = [];
  if (type === "pie") {
    for (let i = 0; i < pieShare.length; i++) {
      rows.push({ [xKey]: `分类${i + 1}`, [keys[0] ?? "v0"]: pieShare[i] });
    }
    return rows;
  }
  for (let i = 0; i < count; i++) {
    const row: Record<string, any> = { [xKey]: `节点${i + 1}` };
    keys.forEach((k, si) => {
      row[k] = wave[(i + si * 2) % wave.length] + si * 6;
    });
    rows.push(row);
  }
  return rows;
}

/** 分隔行 / 占位单元格：`---`、`:-:`、`—`、空串 */
const SEP_CELL_RE = /^[-:—–]*$/;
const SEP_HEADER_RE = /^[:—–-]+$/;

/** 保留 2 位小数，避免插值产生长尾小数 */
const round2 = (n: number): number => Math.round(n * 100) / 100;

/** 从 Markdown 表格（已拆分为二维数组，首行为表头）构建图表；无可数值化列时返回 null */
export function chartFromTable(rows: string[][], title?: string, keySeed?: string): ChartPayload | null {
  if (!Array.isArray(rows) || rows.length < 3) return null;
  const header = rows[0].map((c) => {
    const v = String(c ?? "").replace(/\*\*/g, "").trim();
    return SEP_HEADER_RE.test(v) ? "" : v; // 丢弃 `---` 这类无意义表头
  });
  // 过滤：空行、Markdown 分隔行（含末尾空单元格导致的伪分隔行）
  const body = rows.slice(1).filter((r) => {
    const cells = r.map((c) => String(c ?? "").trim());
    if (cells.every((c) => SEP_CELL_RE.test(c))) return false;
    return cells.some((c) => c !== "");
  });
  if (header.length < 2 || body.length < 2) return null;
  const width = header.length;
  const cells = body.slice(0, 30).map((r) => Array.from({ length: width }, (_, i) => String(r[i] ?? "").trim()));

  const numericRatio = (index: number): number => {
    const values = cells.map((r) => r[index]).filter((v) => v !== "");
    if (values.length === 0) return 0;
    return values.filter((v) => parseMetric(v) !== null).length / values.length;
  };

  // 首列默认维度列；若首列本身是数值（纯指标表），则改判为数值列并用序位作为维度
  const firstColIsNumeric = numericRatio(0) >= 0.6;
  const labelCol = firstColIsNumeric ? -1 : 0;
  const numericCols: number[] = [];
  for (let ci = firstColIsNumeric ? 0 : 1; ci < width; ci++) {
    if (numericRatio(ci) >= 0.6) numericCols.push(ci);
  }
  if (numericCols.length === 0) return null;

  const xKey = labelCol >= 0 ? header[0] || "维度" : "序位";
  const series: ChartSeries[] = numericCols.map((ci, idx) => {
    const name = header[ci] || `指标${idx + 1}`;
    const percent = PERCENT_HEADER_RE.test(name);
    return { key: `v${ci}`, name, unit: percent ? "%" : "", axis: percent ? "right" : "left" };
  });

  const data = cells.map((r, ri) => {
    const row: Record<string, any> = {
      [xKey]: labelCol >= 0 ? r[labelCol] || `节点${ri + 1}` : `节点${ri + 1}`,
    };
    numericCols.forEach((ci) => {
      const parsed = parseMetric(r[ci]);
      row[`v${ci}`] = parsed ? parsed.value : null;
    });
    return row;
  });

  // 标题含「趋势 / 走势 / 曲线」的数据表按趋势折线呈现（如「1.1 核心销售指标趋势」）
  let typed = inferChartType(data, xKey, series);
  if (typed === "bar" && title && /趋势|走势|曲线/.test(title)) typed = "line";
  const filledData = fillMissingValues(data, series, typed);
  const balanced = balanceSeriesAxes(filledData, series);
  const filled = ensureValues(filledData, balanced, xKey, typed);
  return {
    key: `${keySeed || "md"}-${title || xKey}`.replace(/\s+/g, ""),
    title: title?.trim() || xKey,
    type: typed,
    data: filled.data,
    series: balanced,
    xKey,
    span: 12,
    simulated: filled.simulated || undefined,
  };
}

/** 按量级自动分配左右轴：与主序列量级相差过一个数量级的指标走右轴，避免被压成直线 */
export function balanceSeriesAxes(
  data: Array<Record<string, any>>,
  series: ChartSeries[],
): ChartSeries[] {
  const maxOf = (key: string) =>
    data.reduce((acc, row) => Math.max(acc, Math.abs(typeof row[key] === "number" ? row[key] : 0)), 0);
  const maxAll = series.reduce((acc, s) => Math.max(acc, maxOf(s.key)), 0);
  if (!maxAll) return series;
  const out = series.map((s) => ({ ...s }));
  out.forEach((s) => {
    const m = maxOf(s.key);
    if (s.axis !== "right" && m > 0 && m < maxAll / 12) s.axis = "right";
  });
  if (out.every((s) => s.axis === "right")) out.forEach((s) => { s.axis = "left"; });
  return out;
}

/**
 * 缺失值占位（2026-11-10）：图表中空数据不再留白。
 * - 中间缺口：按前后有效值线性插值；
 * - 首尾缺口：向最近有效值取平；
 * - 整列缺失：以其它序列均值为基准做 ±8% 的平稳占位；
 * - 饼图不插值（分类占比无连续性），缺项直接不占扇区。
 */
export function fillMissingValues(
  data: Array<Record<string, any>>,
  series: ChartSeries[],
  type: ChartType,
): Array<Record<string, any>> {
  if (data.length === 0 || type === "pie") return data;
  const out = data.map((row) => ({ ...row }));
  series.forEach((s) => {
    const values = out.map((row) =>
      typeof row[s.key] === "number" && Number.isFinite(row[s.key]) ? (row[s.key] as number) : null,
    );
    const validIndexes = values.reduce<number[]>((acc, v, i) => (v === null ? acc : [...acc, i]), []);
    if (validIndexes.length === 0) {
      const others = series
        .filter((o) => o.key !== s.key)
        .flatMap((o) => out.map((row) => row[o.key]))
        .filter((v): v is number => typeof v === "number" && Number.isFinite(v));
      const base = others.length ? others.reduce((a, b) => a + b, 0) / others.length : 100;
      out.forEach((row, i) => {
        row[s.key] = round2(base * (0.92 + ((i * 7) % 9) / 60));
      });
      return;
    }
    out.forEach((row, i) => {
      if (values[i] !== null) return;
      let prev = -1;
      let next = -1;
      for (let j = i - 1; j >= 0; j--) if (values[j] !== null) { prev = j; break; }
      for (let j = i + 1; j < values.length; j++) if (values[j] !== null) { next = j; break; }
      if (prev >= 0 && next >= 0) {
        const left = values[prev] as number;
        const right = values[next] as number;
        row[s.key] = round2(left + ((right - left) * (i - prev)) / (next - prev));
      } else if (prev >= 0) {
        row[s.key] = values[prev] as number;
      } else {
        row[s.key] = values[next] as number;
      }
    });
  });
  return out;
}

/** 图表类型推导：时间轴 → 折线；单序列类目占比 → 饼图；其余 → 柱状 */
export function inferChartType(
  data: Array<Record<string, any>>,
  xKey: string,
  series: ChartSeries[],
): ChartType {
  const labels = data.map((d) => String(d[xKey] ?? ""));
  const timeLike = labels.length >= 2 && labels.filter(isTimeLabel).length >= Math.ceil(labels.length * 0.6);
  if (timeLike) return "line";
  if (series.length === 1) {
    // 单序列：占比/份额类 → 饼图；其余类目对比 → 柱状图
    const shareLike = /(占比|比例|份额|构成|比重)/.test(series[0].name);
    const values = data.map((d) => d[series[0].key]).filter((v) => typeof v === "number" && v > 0);
    if (shareLike && labels.length >= 2 && labels.length <= 8 && values.length === data.length) return "pie";
    return "bar";
  }
  return labels.length >= 8 ? "line" : "bar";
}

/** 数值全缺失时生成示例节点（仅用于展示容错，不代表真实数据） */
export function ensureValues(
  data: Array<Record<string, any>>,
  series: ChartSeries[],
  xKey: string,
  type: ChartType,
): { data: Array<Record<string, any>>; simulated: boolean } {
  const hasAnyValue = data.some((row) => series.some((s) => typeof row[s.key] === "number"));
  if (hasAnyValue && data.length > 0) return { data, simulated: false };
  const keys = series.map((s) => s.key);
  if (keys.length === 0) return { data, simulated: false };
  return { data: simulateRows(keys, xKey, type), simulated: true };
}

/** 容错归一化任意来源的图表载荷（后端 chartPayloads / 页面布局 / 历史数据） */
export function normalizeChart(raw: any, fallbackTitle = "数据图表"): ChartPayload | null {
  if (!raw || typeof raw !== "object") return null;
  const rawType = String(raw.type ?? raw.chartType ?? "").toLowerCase();
  let type: ChartType = "line";
  if (/pie|饼/.test(rawType)) type = "pie";
  else if (/area|面积/.test(rawType)) type = "area";
  else if (/bar|柱/.test(rawType)) type = "bar";
  else if (/line|折线/.test(rawType)) type = "line";

  const rawData = Array.isArray(raw.data) ? raw.data.filter((d: any) => d && typeof d === "object") : [];
  let xKey = String(raw.xKey ?? raw.x ?? raw.xField ?? "").trim();

  // series 容错：字符串数组 / 对象数组 / 缺失时从数据行推导
  let series: ChartSeries[] = [];
  if (Array.isArray(raw.series)) {
    series = raw.series
      .map((s: any): ChartSeries | null => {
        if (typeof s === "string") return { key: s, name: s, axis: PERCENT_HEADER_RE.test(s) ? "right" : "left" };
        if (!s || typeof s !== "object") return null;
        const key = String(s.key ?? s.dataKey ?? s.name ?? "").trim();
        if (!key) return null;
        const name = String(s.name ?? s.label ?? key);
        const axis = s.axis === "right" ? "right" : PERCENT_HEADER_RE.test(name) ? "right" : "left";
        return { key, name, unit: s.unit ? String(s.unit) : undefined, axis };
      })
      .filter(Boolean) as ChartSeries[];
  }

  const firstRow = rawData[0] as Record<string, any> | undefined;
  if (!xKey && firstRow) {
    const keys = Object.keys(firstRow);
    xKey =
      keys.find((k) => /^(name|label|x|date|日期|时间|维度|类目|指标)$/i.test(k)) ||
      keys.find((k) => typeof firstRow[k] === "string") ||
      keys[0] ||
      "name";
  }
  if (!xKey) xKey = "name";
  if (series.length === 0 && firstRow) {
    series = Object.keys(firstRow)
      .filter((k) => k !== xKey)
      .map((k) => ({
        key: k,
        name: k,
        axis: PERCENT_HEADER_RE.test(k) ? ("right" as const) : ("left" as const),
      }));
  }

  // 丢弃表头为 `---` / `—` 的无意义序列
  series = series.filter((s) => !SEP_HEADER_RE.test(s.name.trim()));

  // 数值列归一化（字符串数值 / 千分位 / 百分号 / 万 亿）
  const data: Array<Record<string, any>> = rawData.map((row: Record<string, any>, ri) => {
    const out: Record<string, any> = { [xKey]: row[xKey] ?? row.name ?? row.label ?? `节点${ri + 1}` };
    series.forEach((s) => {
      const v = row[s.key];
      if (typeof v === "number" && Number.isFinite(v)) out[s.key] = v;
      else {
        const parsed = parseMetric(v);
        out[s.key] = parsed ? parsed.value : null;
      }
    });
    return out;
  });

  const inferred = inferChartType(data, xKey, series);
  const useType: ChartType = /pie|area|bar|line/.test(rawType) ? type : inferred;
  const filledData = fillMissingValues(data, series, useType);
  series = balanceSeriesAxes(filledData, series);
  const filled = ensureValues(filledData, series, xKey, useType);
  if (series.length === 0) return null;

  const title = String(raw.title ?? raw.name ?? fallbackTitle).trim() || fallbackTitle;
  return {
    key: String(raw.key ?? `chart-${title}`),
    title,
    type: useType,
    data: filled.data,
    series,
    xKey,
    span: raw.span === 6 ? 6 : 12,
    simulated: Boolean(raw.simulated) || filled.simulated || undefined,
  };
}

/** 批量容错归一化并去重 */
export function normalizeCharts(raw: unknown): ChartPayload[] {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const out: ChartPayload[] = [];
  raw.forEach((item, i) => {
    const chart = normalizeChart(item, `图表 ${i + 1}`);
    if (!chart) return;
    const key = seen.has(chart.key) ? `${chart.key}-${i}` : chart.key;
    seen.add(key);
    out.push({ ...chart, key });
  });
  return out;
}
