/**
 * 采集流程组汇总报告 JSON（flow_daily）指标解析工具
 *
 * flow_daily 是 Windows 桌面端采集流程组逐页采集后汇总入库的每日店铺数据
 * （merchant_daily_data 表 source_type=flow_daily，由 GET /api/operation-data/daily-raw 读取）。
 *
 * 数据分两层：
 * - summary_json.structured.dataGroups[]：跨页合并后的总体指标集合（AI 汇总分析结果，优先）
 * - raw_json.pages[].structured.dataGroups[]：各页归类后的原始指标（兜底）
 *
 * 页面展示优先取 summary（跨页合并），缺失时回退到各页原始指标。
 */

export interface FlowMetricItem {
  name?: string;
  value?: string | number;
  unit?: string;
  date?: string;
}

export interface FlowDataGroup {
  group?: string;
  items?: FlowMetricItem[];
}

export interface FlowPageData {
  pageUrl?: string;
  pageType?: string;
  sourceType?: string;
  structured?: {
    date?: string;
    pageType?: string;
    summary?: string;
    dataGroups?: FlowDataGroup[];
    note?: string;
  };
}

export interface FlowDailyRecord {
  found: boolean;
  date?: string;
  sourceType?: string;
  shopId?: string;
  sourceRef?: string;
  updatedAt?: string;
  rawJson?: {
    date?: string;
    sourceType?: string;
    pages?: FlowPageData[];
    [k: string]: unknown;
  };
  summaryJson?: {
    analysis?: string;
    structured?: {
      date?: string;
      summary?: string;
      dataGroups?: FlowDataGroup[];
      insights?: string[];
      risks?: string[];
    };
    [k: string]: unknown;
  };
}

/** 数值清洗：去掉逗号、空格、%、¥、元、千分位及常见中英文单位后 parseFloat */
export function flowNum(v: unknown): number {
  if (v == null) return 0;
  if (typeof v === "number") return isNaN(v) ? 0 : v;
  const n = parseFloat(String(v).replace(/[,\s%¥$￥元,，~人次单件名位]/g, ""));
  return isNaN(n) ? 0 : n;
}

interface IndexedItem extends FlowMetricItem {
  _group?: string;
}

/** 收集某记录全部指标（优先跨页合并 summary，其次逐页 raw） */
function flowIndex(record: FlowDailyRecord | null | undefined): IndexedItem[] {
  if (!record) return [];
  const out: IndexedItem[] = [];
  const push = (groups?: FlowDataGroup[]) => {
    (groups || []).forEach(g => {
      (g.items || []).forEach(it => out.push({ ...it, _group: g.group }));
    });
  };
  push(record.summaryJson?.structured?.dataGroups);
  (record.rawJson?.pages || []).forEach(p => push(p.structured?.dataGroups));
  return out;
}

/**
 * 分组权威度权重。flow_daily 跨页汇总后同一指标名（如「成交金额」）可能出现在多个
 * 数据组（如「经营概览」与「核心指标」），数值口径不一致。优先取权威/核心/汇总类
 * 分组中的值，避免被某页的部值（如空的单量/客户数 或 实时局部金额）覆盖。
 */
function flowGroupRank(g?: string): number {
  const s = (g || "").trim();
  if (/核心|汇总|合计|总计|指标总览/i.test(s)) return 10;
  if (/经营|交易|总览|概览/i.test(s)) return 5;
  return 0;
}

/** 指标值是否非空（不含空白字符） */
function flowNonEmpty(v: unknown): boolean {
  return !(v == null || String(v).trim() === "" || String(v).trim() === "-");
}

/** 候选指标排序：权威组优先 → 非空值优先 → 原始顺序 */
function pickBest(candidates: { it: IndexedItem; i: number }[]): FlowMetricItem {
  return candidates.sort((a, b) => {
    const ra = flowGroupRank(a.it._group);
    const rb = flowGroupRank(b.it._group);
    if (ra !== rb) return rb - ra;
    const va = flowNonEmpty(a.it.value) ? 1 : 0;
    const vb = flowNonEmpty(b.it.value) ? 1 : 0;
    if (va !== vb) return vb - va;
    return a.i - b.i;
  })[0].it;
}

/** 在给定 items 中按指标名匹配：精确匹配（忽略大小写）→ 包含匹配 */
function pickItem(items: IndexedItem[], name: string): FlowMetricItem | undefined {
  if (!name) return undefined;
  const n = name.trim();
  if (!n) return undefined;
  const exact = items
    .map((it, i) => ({ it, i }))
    .filter(x => (x.it.name || "").trim().toLowerCase() === n.toLowerCase());
  if (exact.length > 0) return pickBest(exact);
  const includes = items
    .map((it, i) => ({ it, i }))
    .filter(x => {
      const nm = (x.it.name || "").trim();
      return nm && (nm.toLowerCase().includes(n.toLowerCase()) || n.toLowerCase().includes(nm.toLowerCase()));
    });
  if (includes.length > 0) return pickBest(includes);
  return undefined;
}

/**
 * 指标别名。不同采集页/不同表对同一业务口径的叫法可能不同，
 * 精确/包含匹配都失败时按别名兜底，提升对采集数值的兼容稳健性。
 */
const METRIC_ALIASES: Record<string, string[]> = {
  "成交金额": ["成交额", "成交总金额", "支付金额", "销售额", "交易金额"],
  "成交单量": ["成交订单数", "成交单数", "订单量", "成交单"],
  "成交客户数": ["成交人数", "成交买家数", "成交客户"],
  "客单价": ["成交客单价", "成交单均价"],
  "成交单均价": ["客单价", "成交客单价"],
  "曝光次数": ["曝光量", "展示次数", "曝光"],
  "点击次数": ["点击量", "点击数", "点击"],
  "访客数": ["店铺访客数", "浏览量人数", "独立访客数"],
  "浏览量": ["店铺浏览量", "浏览数"],
  "搜索点击率": ["点击率", "搜索点击"],
  "搜索转化率": ["转化率", "搜索成交转化率"],
};

/** 指标名及其全部别名 */
function resolveAliases(name: string): string[] {
  const base = METRIC_ALIASES[name];
  return base ? [name, ...base] : [name];
}

/** 智能指标匹配：精确→包含（均带权威组优先），全部失败再尝试指标别名 */
function pickItemSmart(items: IndexedItem[], name: string): IndexedItem | undefined {
  if (!name) return undefined;
  for (const alias of resolveAliases(name)) {
    const it = pickItem(items, alias);
    if (it) return it as IndexedItem;
  }
  return undefined;
}

/** 按指标名查找（跨页合并 summary 优先，再逐页 raw），返回数值 */
export function flowMetric(record: FlowDailyRecord | null | undefined, name: string): number {
  const item = pickItemSmart(flowIndex(record), name);
  return item ? flowNum(item.value) : 0;
}

/** 按指标名查找，返回原始字符串 */
export function flowMetricStr(record: FlowDailyRecord | null | undefined, name: string): string {
  const item = pickItemSmart(flowIndex(record), name);
  return item ? String(item.value ?? "") : "";
}

/** 是否存在指定指标 */
export function flowHas(record: FlowDailyRecord | null | undefined, name: string): boolean {
  return !!pickItemSmart(flowIndex(record), name);
}

/**
 * 客单价（商智新版核心指标口径：客单价 = 成交金额 / 成交客户数，
 * 新版商智不再展示「成交单量」，不能按 金额/单量 计算）。
 *
 * 聚合规则：
 * 1. 逐日取「成交金额」与「成交客户数」，按 Σ金额 / Σ客户数 聚合（客单价不可跨天相加/平均）；
 * 2. 某日缺客户数但直接采集到「客单价」时，用 成交金额/客单价 反推客户数参与聚合；
 * 3. 全部日期均无客户数时，取最后一条记录采集到的「客单价」直接返回；
 * 4. 仍无则返回 0。
 */
export function flowAov(records: FlowDailyRecord[]): number {
  const list = records || [];
  let sales = 0;
  let customers = 0;
  for (const r of list) {
    const s = flowMetric(r, "成交金额");
    let c = flowMetric(r, "成交客户数");
    if (c <= 0 && s > 0) {
      const direct = flowMetric(r, "客单价");
      if (direct > 0) c = s / direct;
    }
    sales += s;
    customers += c;
  }
  if (customers > 0) return sales / customers;
  for (let i = list.length - 1; i >= 0; i--) {
    const direct = flowMetric(list[i], "客单价");
    if (direct > 0) return direct;
  }
  return 0;
}

/**
 * 按分组关键词返回 items（组名包含关键词即命中）。
 * 优先返回跨页合并 summary 的组；summary 无命中再返回逐页 raw 的组。
 * 例如 flowGroupItems(record, "渠道") 取渠道构成类指标。
 */
export function flowGroupItems(record: FlowDailyRecord | null | undefined, keyword: string): FlowMetricItem[] {
  if (!record) return [];
  const k = keyword.trim().toLowerCase();
  const collect = (groups?: FlowDataGroup[]): FlowMetricItem[] => {
    const out: FlowMetricItem[] = [];
    (groups || []).forEach(g => {
      const gn = (g.group || "").toLowerCase();
      if (k && !gn.includes(k)) return;
      (g.items || []).forEach(it => out.push(it));
    });
    return out;
  };
  const summary = collect(record.summaryJson?.structured?.dataGroups);
  if (summary.length > 0) return summary;
  const raw: FlowMetricItem[] = [];
  (record.rawJson?.pages || []).forEach(p => raw.push(...collect(p.structured?.dataGroups)));
  return raw;
}

/** 在指定分组的 items 中按指标名取数值（组内精确→包含→别名，权威组优先） */
export function flowGroupMetric(record: FlowDailyRecord | null | undefined, keyword: string, name: string): number {
  const item = pickItemSmart(flowGroupItems(record, keyword) as IndexedItem[], name);
  return item ? flowNum(item.value) : 0;
}

/** 汇总 JSON 总体分析文本 */
export function flowSummary(record: FlowDailyRecord | null | undefined): string {
  return record?.summaryJson?.structured?.summary || "";
}

/** 汇总 JSON 洞察列表 */
export function flowInsights(record: FlowDailyRecord | null | undefined): string[] {
  return record?.summaryJson?.structured?.insights || [];
}

/** 汇总 JSON 风险列表 */
export function flowRisks(record: FlowDailyRecord | null | undefined): string[] {
  return record?.summaryJson?.structured?.risks || [];
}

/**
 * 从 flow_daily 提取搜索指标。
 * 曝光/点击 优先取「搜索」分组内指标，缺失时回退全局指标；
 * 成交单量/成交金额 仅取「搜索」分组内指标，避免把交易组同名指标误当成搜索指标。
 */
export function flowSearchMetric(record: FlowDailyRecord | null | undefined, name: string): number {
  if (!record) return 0;
  const inSearch = flowGroupItems(record, "搜索").some(it => {
    const nm = (it.name || "").trim().toLowerCase();
    return nm.includes(name.toLowerCase()) || name.toLowerCase().includes(nm);
  });
  if (inSearch) return flowGroupMetric(record, "搜索", name);
  return flowHas(record, name) ? flowMetric(record, name) : 0;
}

/**
 * 收集指定业务页面（按 pageType/sourceType/url 文本匹配 raw_json.pages）的全部指标。
 * flow_daily 中搜索/商品等专题页的权威每日指标（如「搜索数据概览」的 曝光次数/成交金额）
 * 只存在于各自 raw 页面的「核心指标」分组，跨页 summary 并不会把这类专题指标合并上来，
 * 需按页面定位最准确。pageTypeKeyword 可为单个或一组关键词（命中任一即匹配）。
 */
function flowPageIndex(record: FlowDailyRecord | null | undefined, pageTypeKeyword: string | string[]): IndexedItem[] {
  if (!record) return [];
  const out: IndexedItem[] = [];
  const keys = (Array.isArray(pageTypeKeyword) ? pageTypeKeyword : [pageTypeKeyword])
    .map(k => (k || "").trim()).filter(Boolean);
  (record.rawJson?.pages || []).forEach(p => {
    const text = [p.pageType, p.sourceType, p.pageUrl].join(" ");
    if (keys.length > 0 && !keys.some(k => text.toLowerCase().includes(k.toLowerCase()))) return;
    (p.structured?.dataGroups || []).forEach(g => {
      (g.items || []).forEach(it => out.push({ ...it, _group: g.group }));
    });
  });
  return out;
}

/** 指定业务页面（按 pageType 关键词匹配）中是否存在某指标 */
export function flowPageHas(
  record: FlowDailyRecord | null | undefined,
  pageTypeKeyword: string | string[],
  name: string
): boolean {
  return !!pickItemSmart(flowPageIndex(record, pageTypeKeyword), name);
}

/** 从指定业务页面（按 pageType 关键词匹配）读取指标数值 */
export function flowPageMetric(
  record: FlowDailyRecord | null | undefined,
  pageTypeKeyword: string | string[],
  name: string
): number {
  const item = pickItemSmart(flowPageIndex(record, pageTypeKeyword), name);
  return item ? flowNum(item.value) : 0;
}

export interface SearchMetrics {
  impressions: number; // 搜索曝光
  clicks: number;      // 搜索点击
  orders: number;      // 搜索成交单量
  sales: number;       // 搜索成交金额
  ctr: number;         // 点击率 %
  cvr: number;         // 转化率 %
}

/** 搜索聚合指标（最新/某一日）。来源：搜索数据概览页的权威汇总（多关键词定位）；
 * 「搜索点击」「搜索成交单量」未直接给出时，分别按 曝光×点击率 与 金额/单均价 推导。
 * 若概览页字段缺失，回退到「搜索流量运营」页的搜索核心指标，仍缺失则按全局回退。 */
export function flowSearchMetrics(record: FlowDailyRecord | null | undefined): SearchMetrics {
  const zero: SearchMetrics = { impressions: 0, clicks: 0, orders: 0, sales: 0, ctr: 0, cvr: 0 };
  if (!record) return zero;

  const overview = ["搜索数据概览", "搜索数据", "搜索概览", "searchOverview", "search-overview"];
  const operate = ["搜索流量运营", "搜索流量", "searchTraffic"];

  const impressions = flowPageMetric(record, overview, "曝光次数");
  const sales = flowPageMetric(record, overview, "成交金额");

  // 概览页未命中（指标为 0）时，尝试「搜索流量运营」页的搜索核心指标兜底
  const fallbackFrom = impressions === 0 && sales === 0 ? operate : [];

  const impR = impressions > 0 ? impressions : flowPageMetric(record, fallbackFrom, "曝光次数");
  const salesR = sales > 0 ? sales : flowPageMetric(record, fallbackFrom, "成交金额");
  const ctrPct = flowPageMetric(record, [...overview, ...fallbackFrom], "搜索点击率") || flowPageMetric(record, fallbackFrom, "点击率");
  const aov = flowPageMetric(record, [...overview, ...fallbackFrom], "成交单均价") || flowPageMetric(record, [...overview, ...fallbackFrom], "客单价");

  const clicksDirect = flowPageMetric(record, [...overview, ...fallbackFrom], "点击次数");
  const clicks = clicksDirect > 0
    ? clicksDirect
    : impR > 0 && ctrPct > 0 ? Math.round((impR * ctrPct) / 100) : 0;

  const ordersDirect = flowPageMetric(record, [...overview, ...fallbackFrom], "成交单量");
  const orders = ordersDirect > 0
    ? ordersDirect
    : salesR > 0 && aov > 0 ? Math.round(salesR / aov) : 0;

  const ctr = impR > 0 ? (clicks / impR) * 100 : 0;
  const cvr = clicks > 0 ? (orders / clicks) * 100 : 0;
  return { impressions: impR, clicks, orders, sales: salesR, ctr, cvr };
}

/** 页面业务板块归类（供按页面筛选流量/交易/搜索/商品等数据组） */
export function flowPageCategory(page: FlowPageData): string {
  const text = [page.pageType, page.sourceType, page.pageUrl].join(" ");
  if (/经营概览|交易概况|交易概览|tradeSummary|overview/i.test(text)) return "店铺经营";
  if (/流量概况|流量来源|流量分析|flow-summary|view-flow/i.test(text)) return "流量";
  if (/搜索|search/i.test(text)) return "搜索流量";
  if (/商品明细|商品分析|product/i.test(text)) return "商品中心";
  if (/排名|rank/i.test(text)) return "关键词排名";
  return "";
}
