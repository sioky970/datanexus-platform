// =====================================================================
// collector.js 采集执行器（collect_flow.rs 移植）
// ---------------------------------------------------------------------
// 单账号 POC 采集主流程：拉取已发布流程组 → 流程级登录检测 → 逐页执行
// （访问/选昨日/慢滚动/分页提取 DOM XML）→ ocr-analyze 归类 →
// 上报单页 → ocr-summary 汇总入库 → 完成上报 → 结果落盘。
// 纯文本链路：已彻底取消截图与视觉上传环节。
// 与客户端 collect_flow.rs 行为对齐（文本快速链路 /
// select_yesterday 四策略 / 分页循环 / token 过期重登）。
// 附加：每次采集成功路径末尾固定采集商智新版经营概览（jdsz.jd.com）最近一天快照
// （点「天」维度），独立入库 source_type=overview、fact_date=页面数据日。
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { cfg, APP_VERSION } from './config.js';
import { fetchActiveFlow, startRun, reportPage, reportFailure, finishRun, ocrAnalyze, ocrSummary, fetchIndustryBinding, fetchDailyPages, probeShopIdentity } from './report.js';
import { yesterdayCst, sleep, logInfo, logWarn, logError, logSuccess } from './util.js';
import { ensureLiveContext, handleLoginExpired, currentShopIdentity } from './jdlogin.js';
import { collectResultsDir, readLoginMeta } from './profile.js';
import { resolveVcRoute } from './vc_pages.js';
import { isIndustryTopUrl, readIndustryCategory } from './industry_category.js';
import {
  DOM_XML_EXTRACT_JS,
  PAGINATE_NEXT_JS,
  HOT_KEYWORDS_PAGINATE_JS,
  SLOW_SCROLL_STEP_JS,
  SCROLL_TO_BOTTOM_JS,
  LOGIN_CHECK_JS,
  fillCategoryInputJs,
  selectIndustryCategoryJs,
} from './scripts.js';
// 日期过滤（选择「昨日」口径）：独立模块，与 sidecar 调试通道 /browser/date-filter
// 及「采集流程编辑器」的「日期过滤」环节共用同一实现（含商智 ComboDatePicker 策略）。
import { selectYesterday } from './datepicker.js';

// 是否任一账号正在采集或排队（委托 scheduler 判定，避免顶层循环依赖）
export function isRunning() {
  const mod = globalThis.__schedulerMod;
  return (mod && typeof mod.isRunning === 'function') ? mod.isRunning() : false;
}

// ── 采集实时进度（按 account 记录，经 scheduler /auto/status 透传用户前端展示）──
// 结构：{ stage: login_check|collecting|summarizing, pageTotal, pagesDone,
//         pagesSuccess, pagesFailed, currentPageUrl, currentPageType, message }
const progressMap = new Map();

export function setCollectProgress(account, patch) {
  if (!account) return;
  const prev = progressMap.get(account) || {
    stage: '', pageTotal: 0, pagesDone: 0, pagesSuccess: 0, pagesFailed: 0,
    currentPageUrl: '', currentPageType: '', message: '',
  };
  progressMap.set(account, { ...prev, ...patch });
}

export function getCollectProgress(account) {
  return progressMap.get(account) || null;
}

export function clearCollectProgress(account) {
  progressMap.delete(account);
}

// ── 采集失败证据（2026-11-04）──────────────────────────────────────────
// 页面失败时抓取现场并上报平台，作为分析「为何失败」的依据：
//   · 失败页截图（JPEG base64，逐级降质至 ≤ 约 400KB，无截图时为空）
//   · 页面标题、可见正文摘录（≤ 3000 字）、DOM 摘录（≤ 3000 字符）
// 限制：单次运行最多上报 3 条证据；证据上报失败不影响采集主流程。
const FAILURE_EVIDENCE_MAX_PER_RUN = 3;
const failureEvidenceCountMap = new Map(); // runId -> 已上报条数

async function captureFailureEvidence(page, meta, err) {
  const evidence = {
    pageUrl: String((meta && meta.url) || ''),
    pageType: String((meta && meta.pageType) || ''),
    error: String((err && err.message) || err || ''),
    pageTitle: '',
    pageText: '',
    domExcerpt: '',
    screenshotBase64: '',
    capturedAt: new Date().toISOString(),
    clientVersion: String(APP_VERSION || '').trim(),
  };
  if (!page) return evidence;
  try {
    if (typeof page.isClosed === 'function' && page.isClosed()) return evidence;
  } catch {
    /* 保守处理：状态未知时继续尝试抓取 */
  }
  try {
    evidence.pageUrl = page.url() || evidence.pageUrl;
  } catch {
    /* 页面已关闭 */
  }
  try {
    evidence.pageTitle = String(await page.title()).slice(0, 200);
  } catch {
    /* 忽略 */
  }
  try {
    const text = await page.evaluate(() => (document.body ? document.body.innerText : ''));
    evidence.pageText = String(text || '').slice(0, 3000);
  } catch {
    /* 页面可能已崩溃 */
  }
  try {
    const html = await page.content();
    evidence.domExcerpt = String(html || '').slice(0, 3000);
  } catch {
    /* 忽略 */
  }
  for (const quality of [50, 35, 20]) {
    try {
      const buf = await page.screenshot({ type: 'jpeg', quality, fullPage: false, timeout: 15000 });
      const b64 = buf.toString('base64');
      if (b64.length <= 560000) {
        evidence.screenshotBase64 = b64;
        break;
      }
    } catch {
      break; // 截图不可用（页面关闭 / 崩溃）时不再降质重试
    }
  }
  return evidence;
}

async function reportFailureEvidence(runId, page, meta, err) {
  if (!runId) return;
  const used = failureEvidenceCountMap.get(runId) || 0;
  if (used >= FAILURE_EVIDENCE_MAX_PER_RUN) return;
  failureEvidenceCountMap.set(runId, used + 1);
  try {
    const evidence = await captureFailureEvidence(page, meta, err);
    await reportFailure(runId, evidence);
    logInfo(
      `[collector] 失败证据已上报：${evidence.pageType || '页面'} ${evidence.pageUrl}，截图 ${evidence.screenshotBase64 ? '有' : '无'}，正文 ${evidence.pageText.length} 字`,
    );
  } catch (e) {
    logWarn(`[collector] 失败证据上报未成功（不影响采集主流程）: ${e.message}`);
  }
}

// ── 页面级内置适配器：按 URL 识别特殊交互页面，为采集循环提供额外指令 ──
// 流程组页面级自定义脚本（extractScript/paginateScript/dateScript）仍最优先；
// 适配器仅在其未配置时提供更贴合页面结构的内置行为与参数（细分类目输入/
// 专属翻页/页数上限），管理员只需把页面 URL 加入流程组即可生效。
const PAGE_ADAPTERS = [
  {
    // 行业热搜词页（商智）：类目筛选与行业榜单页是同一套控件（商智级联下拉），
    // 故类目一律取「本机缓存（用户在行业榜单页选择的类目 + 完整路径）」，缓存为空才退平台细分行业绑定。
    //   自营（vc）：默认列表优先（页面默认即按店铺品类 + 全部渠道渲染，无需选择），
    //     为空才用缓存类目做兜底选择；
    //   POP 及其它：按缓存类目在类目下拉中选择后查询，缓存与绑定都为空才跳过该页。
    match: (url) => /hotKeywords/i.test(url || ''),
    keywordFallback: true, // 自营口径：默认列表优先；为空才用缓存类目兜底
    needKeyword: true, // 非自营口径：必须按类目筛选后查询（保持原行为）
    maxPages: 3, // 最多翻 3 页
    paginateJs: HOT_KEYWORDS_PAGINATE_JS, // 商智新版分页控件专属脚本（失配回退通用）
  },
  {
    // 流量来源页（商智）：渠道表格与时段趋势图由 szgateway 接口异步渲染，DOM 文本提取
    // 只有拍平后的「渠道-指标」条目（丢层级、丢多项指标、无趋势），故旁路捕获页面自身
    // 发出的三个接口响应，压缩为权威渠道结构（子级渠道 / 全部 10 指标 / 环比 / 时段序列）
    // 挂到该页 structured.flowSource。
    match: (url) => /view-flow|flow-source/i.test(url || ''),
    apiCapture: [
      '/flowSource/sourceTable/table.ajax', // 渠道表格（按维度层级分次请求）
      '/flowSource/contrast/trend.ajax', // 时段趋势序列（每图一次）
      '/getDimensionTree.ajax', // 维度树：code → 渠道名/层级/父子
    ],
    compactApi: compactFlowSourceCaptures,
  },
];

function resolvePageAdapter(url) {
  for (const ad of PAGE_ADAPTERS) {
    try {
      if (ad.match(url)) return ad;
    } catch (e) { /* 忽略 */ }
  }
  return null;
}

// ── 接口旁路捕获（页面适配器 apiCapture）──────────────────────────────
// 商智新版页面的表格/趋势图由 szgateway 接口异步渲染，DOM 文本提取拿不到层级、
// 全部指标与时段序列；而这类接口带页面签名（外部重放会被判为「不安全的请求」），
// 只能由页面自身发起，因此这里监听页面发出的 XHR 响应，捕获原始 JSON 后压缩为
// 权威结构（由适配器 compactApi 实现）挂到该页 structured 上随页入库。
const API_CAPTURE_MAX_PER_PATTERN = 6; // 同一接口最多保留条数（切日期后页面会重发）
const API_CAPTURE_MAX_BYTES = 262144; // 单条响应体上限，超限丢弃（防大 JSON 撑爆入库）

function attachApiCapture(page, patterns) {
  const hits = [];
  const counts = new Map();
  const handler = async (resp) => {
    let url = '';
    try {
      url = resp.url() || '';
    } catch (e) {
      return;
    }
    const pattern = patterns.find((p) => url.includes(p));
    if (!pattern) return;
    const seen = counts.get(pattern) || 0;
    if (seen >= API_CAPTURE_MAX_PER_PATTERN) return;
    counts.set(pattern, seen + 1);
    try {
      const json = await resp.json();
      const text = JSON.stringify(json || null) || '';
      if (text.length > API_CAPTURE_MAX_BYTES) {
        logWarn(`[collector] 接口响应体过大已丢弃（${text.length} 字符）: ${url.slice(0, 120)}`);
        return;
      }
      hits.push({ url, json });
    } catch (e) {
      // 非 JSON 响应（脚本/图片/401 等）忽略，不阻断采集
    }
  };
  page.on('response', handler);
  return {
    take: () => {
      page.off('response', handler);
      return hits;
    },
  };
}

// 商智「流量来源」10 个指标键 → 中文名（接口一次返回全部指标，无需操作指标配置弹窗）
const FLOW_SRC_METRIC_NAMES = {
  jdr_sch_traffic_brow_sku_qtty_jd_unified_attribution_sz: '引入商详浏览量',
  jdr_sch_traffic_brow_sku_cnt_jd_unified_attribution_sz: '引入商详访客数',
  jdr_sch_traffic_intr_ord_ord_cnt_jd_unified_attribution_trade_deal_snapshot_sz: '引入成交单量',
  jdr_sch_traffic_intr_ord_ord_amt_jd_unified_attribution_trade_deal_snapshot_sz: '引入成交金额',
  jdr_sch_traffic_intr_ord_ord_qtty_jd_unified_attribution_trade_deal_snapshot_sz: '引入成交商品件数',
  jdr_sch_traffic_intr_ord_sku_qtty_jd_unified_attribution_trade_deal_snapshot_sz: '引入成交SKU件数',
  fo_jdr_sch_fo_jdr_sch_traffic_intr_ord_cvr_deal_sz: '访客-成交转化率',
  fo_jdr_sch_traffic_intr_ord_cvr_deal_pv_sz: '浏览-成交转化率',
  fo_jdr_sch_traffic_uv_value_jd_unified_attribution_sz: 'UV价值',
  fo_jdr_sch_traffic_arpu_jd_unified_attribution_sz: '客单价',
};

// 数值归一：null/undefined/空串 → null（未出数），其余转数值
function flowSrcNum(v) {
  if (v === null || v === undefined || v === '') return null;
  const n = Number(v);
  return Number.isFinite(n) ? n : null;
}

// 遍历维度树（嵌套 {name,value,child}），回调返回 {code,name,level,parentCode}
function walkDimensionTree(nodes, level, parent, visit) {
  for (const n of nodes || []) {
    if (!n || n.value === undefined || n.value === null) continue;
    visit(n, level, parent);
    if (Array.isArray(n.child) && n.child.length) walkDimensionTree(n.child, level + 1, n, visit);
  }
}

// 时段标签：'2026-09-18 08:00~2026-09-18 08:59' → '08:00'
function flowSrcHourLabel(dt) {
  const m = /(\d{2}:\d{2})/.exec(String(dt || ''));
  return m ? m[1] : String(dt || '').trim();
}

// 把 flowSource 页捕获的三个接口 JSON 压缩为权威渠道结构：
//   { date, channels:[{code,name,level,parent,metrics,compare,compareValue}],
//     trend:{ date, hours:[...], metrics:[{name, series:[{name,code,values:[...]}]}] } }
// 无有效渠道数据时返回 null（该页 structured 不挂字段，前端回退旧解析路径）。
function compactFlowSourceCaptures(captures, factDate) {
  const tables = captures.filter((c) => /sourceTable\/table\.ajax/.test(c.url));
  if (!tables.length) return null;

  // 1) 维度树：全量 2000+ 节点，先建 code → {name,level,parent} 映射，仅保留被引用 code
  const treeMap = new Map();
  const treeCap = captures.find((c) => /getDimensionTree/.test(c.url));
  const treeNodes = treeCap && treeCap.json && treeCap.json.body && treeCap.json.body.data;
  walkDimensionTree(treeNodes, 1, null, (node, level, parent) => {
    if (treeMap.has(String(node.value))) return;
    treeMap.set(String(node.value), {
      name: String(node.name || '').trim(),
      level,
      parent: parent ? String(parent.value) : '',
    });
  });

  // 2) 渠道表格：按维度层级分次请求（_sz_N 即第 N 级），同渠道后到的响应覆盖先到的
  const byCode = new Map();
  tables.forEach((cap) => {
    const rows = (cap.json && cap.json.body && cap.json.body.data) || [];
    rows.forEach((row) => {
      const dimKey = Object.keys(row).find((k) => /_sz_\d+$/.test(k));
      if (!dimKey) return;
      const lvMatch = /_sz_(\d+)$/.exec(dimKey);
      const level = lvMatch ? Number(lvMatch[1]) : 0;
      const code = String(row[dimKey]);
      const metrics = {};
      const compare = {};
      const compareValue = {};
      Object.keys(row).forEach((k) => {
        if (k.endsWith('##compareValue')) {
          const nm = FLOW_SRC_METRIC_NAMES[k.slice(0, -'##compareValue'.length)];
          if (nm) compareValue[nm] = flowSrcNum(row[k]);
        } else if (k.endsWith('##compare')) {
          const nm = FLOW_SRC_METRIC_NAMES[k.slice(0, -'##compare'.length)];
          if (nm) compare[nm] = flowSrcNum(row[k]);
        } else {
          const nm = FLOW_SRC_METRIC_NAMES[k];
          if (nm) metrics[nm] = flowSrcNum(row[k]);
        }
      });
      const t = treeMap.get(code) || {};
      const parent = t.parent ? (treeMap.get(t.parent) || {}).name || '' : '';
      byCode.set(code, {
        code,
        name: t.name || code,
        level: level || t.level || 1,
        parent,
        metrics,
        compare,
        compareValue,
      });
    });
  });
  const channels = Array.from(byCode.values()).slice(0, 80);
  if (!channels.length) return null;

  // 3) 时段趋势：每次响应一个指标 + 若干渠道的逐小时序列；页面切日期后会重发，
  //    故按响应内 dt 的日期分组，优先取与采集数据日一致的组，否则取最新一组
  const trendByDate = new Map();
  captures
    .filter((c) => /contrast\/trend\.ajax/.test(c.url))
    .forEach((cap) => {
      const rows = (cap.json && cap.json.body && cap.json.body.data) || [];
      if (!rows.length) return;
      const d = String(rows[0].dt || '').slice(0, 10);
      if (!d) return;
      if (!trendByDate.has(d)) trendByDate.set(d, []);
      trendByDate.get(d).push(cap);
    });
  let trendDate = '';
  if (trendByDate.size) {
    const dates = Array.from(trendByDate.keys()).sort();
    trendDate = factDate && trendByDate.has(factDate) ? factDate : dates[dates.length - 1];
  }
  const hourSet = new Set();
  const metricMap = new Map(); // 指标名 → { code → { 时段 → 值 } }
  (trendByDate.get(trendDate) || []).forEach((cap) => {
    const rows = (cap.json && cap.json.body && cap.json.body.data) || [];
    if (!rows.length) return;
    const dimKey = Object.keys(rows[0]).find((k) => /_sz_\d+$/.test(k));
    const metricKey = Object.keys(rows[0]).find((k) => k !== 'dt' && !/_sz_\d+$/.test(k));
    if (!dimKey || !metricKey) return;
    const metricName = FLOW_SRC_METRIC_NAMES[metricKey] || metricKey;
    if (!metricMap.has(metricName)) metricMap.set(metricName, new Map());
    const byChannel = metricMap.get(metricName);
    rows.forEach((row) => {
      const hour = flowSrcHourLabel(row.dt);
      if (!hour) return;
      hourSet.add(hour);
      const code = String(row[dimKey]);
      if (!byChannel.has(code)) byChannel.set(code, new Map());
      byChannel.get(code).set(hour, flowSrcNum(row[metricKey]));
    });
  });
  const hours = Array.from(hourSet).sort().slice(0, 31);
  const sumOf = (arr) => arr.reduce((s, v) => s + (Number.isFinite(v) ? v : 0), 0);
  const trendMetrics = Array.from(metricMap.entries()).map(([name, byChannel]) => ({
    name,
    series: Array.from(byChannel.entries())
      .map(([code, valuesByHour]) => ({
        code,
        name: (treeMap.get(code) || {}).name || code,
        values: hours.map((h) => (valuesByHour.has(h) ? valuesByHour.get(h) : null)),
      }))
      .sort((a, b) => sumOf(b.values) - sumOf(a.values))
      .slice(0, 8),
  }));
  const trend = hours.length && trendMetrics.length ? { date: trendDate, hours, metrics: trendMetrics } : null;

  logInfo(
    `[collector] 流量来源接口捕获压缩完成：渠道 ${channels.length} 个（含子级）、指标 ${
      Object.keys(FLOW_SRC_METRIC_NAMES).length
    } 项、趋势 ${trend ? trendMetrics.length + ' 指标/' + hours.length + ' 时段' : '无'}（趋势日期 ${trendDate || '-'}）`
  );
  return {
    source: 'api-capture',
    // date = 渠道表格数据日（采集时页面已切到目标日期）；分时趋势另有自身日期 trend.date
    date: factDate || trendDate || '',
    channels,
    trend,
  };
}

// 登录检测（流程组 policy.loginCheckJs 优先，空则内置）
async function checkLogin(page, customJs) {
  const js = (customJs && customJs.trim()) || LOGIN_CHECK_JS;
  try {
    return await page.evaluate(js);
  } catch (e) {
    logWarn(`[collector] 登录检测执行失败: ${e.message}`);
    return '';
  }
}

// 缓慢滚动到底（browser_manager.rs script_slow_scroll_to_bottom 移植）
async function slowScrollToBottom(page) {
  let guard = 0;
  while (guard < cfg.slowScrollMaxSteps) {
    guard += 1;
    let dim = { bottom: false };
    try {
      const raw = await page.evaluate(SLOW_SCROLL_STEP_JS);
      dim = typeof raw === 'string' ? JSON.parse(raw) : raw;
    } catch (e) {
      break;
    }
    if (dim && dim.bottom) break;
    await sleep(80);
  }
  await page.evaluate(SCROLL_TO_BOTTOM_JS).catch(() => {});
  await sleep(500);
}

// 数据就绪检测：商智新版页面核心指标为异步渲染（慢滚动触发区域懒加载，
// 数据完全渲染需数秒）。等待表格单元格出现足量业务数值，且连续两轮数量稳定
//（证明数据区已渲染完毕而非中途状态），超时静默不阻断采集。
async function waitDataReady(page, timeoutMs = 15000) {
  const countJs = `(function(){
    var tds = document.querySelectorAll('td');
    var n = 0;
    for (var i = 0; i < tds.length; i++) {
      var t = (tds[i].textContent || '').trim();
      if (t && /[¥￥]?[0-9][0-9,.]*/.test(t)) n++;
    }
    return n;
  })()`;
  const deadline = Date.now() + timeoutMs;
  let prev = -1;
  let stable = 0;
  while (Date.now() < deadline) {
    let n = 0;
    try { n = Number(await page.evaluate(countJs)) || 0; } catch (e) { /* ignore */ }
    // 要求数值型 td ≥ 8 且连续 3 轮（约 3 秒）数量完全不变，判数据渲染完成
    if (n >= 8 && n === prev) {
      stable++;
      if (stable >= 3) return true;
    } else {
      stable = 0;
    }
    prev = n;
    await sleep(1000);
  }
  return false;
}

// 采集单个页面：分页提取 DOM XML（文本链路）。已彻底取消截图与视觉上传环节。
// paginateScripts: 翻页脚本链（按序尝试，自定义脚本优先，适配器/通用脚本兜底）
// maxPagesCap: 本页分页上限（0 = 全局默认 cfg.maxPages；如热搜词页 3 页）
async function collectPage(page, url, sourceType, merchantId, extractJs, paginateScripts, maxPagesCap) {
  const extract = (extractJs && extractJs.trim()) || DOM_XML_EXTRACT_JS;
  const pagers = (Array.isArray(paginateScripts) && paginateScripts.length)
    ? paginateScripts
    : [PAGINATE_NEXT_JS];
  const cap = maxPagesCap > 0 ? maxPagesCap : cfg.maxPages;
  let domXml = '';
  const seen = new Set();
  let pagesFetched = 0;
  let noProgress = 0;
  // 分页循环总时限：防异常页面（分页控件始终返回 clicked 且内容零星刷新）把任务
  // 卡在「采集中」数十分钟（实测热搜词页曾连续翻页 20+ 轮、每轮 9s 不退出）。
  // 页数上限放大时（如热搜词 3 页 ≈ 每页约 30s）按比例放宽硬时限。
  const timeoutMs = Math.max(cfg.pageCollectTimeoutMs || 180000, Math.ceil(cap * 30000));
  const pageDeadline = Date.now() + timeoutMs;
  // 上一轮聚合长度：用于「无实质进展」判定（零星差异不算进展）
  let lastLen = 0;

  while (true) {
    if (Date.now() > pageDeadline) {
      logWarn(`[collector] 页面[${url}] 采集超时 ${Math.round(timeoutMs / 1000)}s，按已提取内容结束本页分页`);
      break;
    }
    pagesFetched += 1;
    await slowScrollToBottom(page);
    // 商智新版数据为异步懒加载：实测核心指标完整渲染需滚动后 8-12s，
    // 动态检测易在数据中途误判就绪，故首轮固定等待足够时长，再叠加检测兜底。
    const waitMs = pagesFetched === 1 ? 12000 : 4000;
    logInfo(`[collector] 页面[${url}] 等待数据渲染 ${waitMs / 1000}s（异步懒加载）...`);
    await sleep(waitMs);
    await waitDataReady(page, 8000); // 兜底：若仍无数据再等 8s
    // 提取前回到顶部：虚拟滚动/懒加载页面在底部时顶部数据可能被卸载，
    // 回顶可强制重新渲染完整数据区（提取按 textContent 全量，与视口无关）
    await page.evaluate(() => window.scrollTo(0, 0)).catch(() => {});
    await sleep(500);
    try {
      const dbg = await page.evaluate(() => ({
        bodyLen: (document.body.innerText || '').length,
        hasDeal: (document.body.innerText || '').includes('成交'),
        hasNum: /[¥￥]?[0-9][0-9,.]*/.test(document.body.innerText || ''),
        head: (document.body.innerText || '').replace(/\s+/g, ' ').slice(0, 150),
      })).catch(() => null);
      logInfo(`[collector] 提取前页面状态: ${JSON.stringify(dbg)}`);
      const s = await page.evaluate(extract);
      if (typeof s === 'string') {
        for (const line of s.split('\n')) {
          const t = line.trim();
          if (!t) continue;
          if (seen.has(t)) continue;
          seen.add(t);
          if (domXml.length + t.length + 1 > cfg.domXmlMaxChars) continue;
          domXml += (domXml ? '\n' : '') + t;
        }
        // 无实质进展判定：本轮新增去重内容 < 50 字符（时间戳/轮播等零星差异）
        // 不视为分页进展，连续 3 轮即结束分页——原「严格增长才重置」会被零星
        // 差异不断重置，导致异常页面无限翻页
        noProgress = domXml.length - lastLen >= 50 ? 0 : noProgress + 1;
        lastLen = domXml.length;
      }
    } catch (e) { /* 提取失败继续 */ }

    // 翻页脚本链按序尝试：首个返回 clicked/last 的生效（如商智专属 li[jmt-name=next]
    // 失配返回 no_jd_pager 时自动回退通用「下一页」识别）
    let paginateResult = 'no_pager';
    for (const pjs of pagers) {
      try {
        paginateResult = String(await page.evaluate(pjs) || '');
      } catch (e) {
        continue;
      }
      if (paginateResult === 'clicked' || paginateResult === 'last') break;
    }
    if (paginateResult !== 'clicked') break;
    if (pagesFetched >= cap) break;
    if (noProgress >= 3) break;
    await sleep(cfg.paginateSettleMs);
  }

  logInfo(`[collector] 页面[${url}] 分页采集完成：共 ${pagesFetched} 页，聚合 DOM XML ${domXml.length} 字符（文本链路，无截图）`);
  if (!domXml) {
    // 保底：未聚合到文本时再单次提取一遍
    try {
      const s = await page.evaluate(extract);
      if (typeof s === 'string') domXml = s.slice(0, cfg.domXmlMaxChars);
    } catch (e) { /* 忽略 */ }
  }

  logInfo(`[collector] 页面[${url}] DOM XML ${domXml.length} 字符 → 文本快速链路（已取消视觉/截图上传）`);

  const body = { merchantId, domXml, pageUrl: url, sourceType };

  // 提交归类（后端严格解析，不可携带未知字段）
  const resp = await ocrAnalyze(body);
  const structured = (resp && resp.structured) || null;
  const summary = (structured && structured.summary) || '';
  return { structured, summary };
}

// ── 商智新版经营概览（jdsz.jd.com/szweb/view/index/home.html）最近一天快照采集 ──
// 替代原京麦首页实时快照（shop.jd.com/jdm/home，旧版 ppzh/sz 已计划 26 年底下线）。
// 采集交互：点击顶部时间维度「天」→ 页面自落地最近一个已出数的完整数据日（京东日
// 维度数据 T+1 更新，凌晨时段可能显示 T-2，如实入库）→「流量分析」「行竞分析」区块
// 的独立时间选择器分别切到「昨天」→ 慢滚动全页 → DOM XML 归类。
// 独立汇总入库：source_type=overview、fact_date=页面数据日（与 flow_daily 昨日口径
// 并行并存，不污染）。失败仅告警，不阻断主流程组采集。
// 注：趋势图为 ECharts canvas 渲染，DOM 文本无法取到数值，趋势明细由「交易」专属
// 页面采集覆盖；本页以核心指标卡（含同行对比）/热销商品/自营效果/星级级别/商品与
// 渠道及行业TOP表格/经营建议等文本型板块为主。

// 经营概览页交互脚本：点击顶部时间维度「天」，返回 { clicked }。
// 「天」标签特征：data-event-content="当前时间_天"，兜底按「天」文本 + 日期选择器类名匹配。
// 注意不在此读取数据日：点击瞬间页面仍显示实时时间戳（「当前： 今日 HH:mm:ss」），
// 立即解析会误取今日；数据日由点击刷新后的独立解析获取。
const OVERVIEW_CLICK_DAY_JS = `(() => {
  let target = document.querySelector('li[data-event-content="当前时间_天"]');
  if (!target) {
    target = Array.from(document.querySelectorAll('li')).find(
      (el) => el.textContent.trim() === '天' && /jmt-combo-date-picker/.test(el.className || ''),
    );
  }
  if (!target) return { clicked: false };
  target.click();
  return { clicked: true };
})()`;

// 经营概览页数据日解析脚本：取正文第一处「当前： YYYY-MM-DD」（顶部核心指标区）。
// 天维度刷新后为纯日期（最近一个已出数的完整数据日）；实时模式为「当前： 今日 HH:mm:ss」
// （带时刻），负向前瞻排除，避免点击刷新完成前误取今日日期。
const OVERVIEW_READ_FACT_DATE_JS = `(() => {
  const m = (document.body.innerText || '').match(/当前[:：]\\s*(\\d{4}-\\d{2}-\\d{2})(?!\\s*\\d{2}:\\d{2})/);
  return m ? m[1] : '';
})()`;

// 经营概览页区块内「昨天」切换脚本：按区块标题（如「流量分析」）向上查找容器，
// 在容器内点文本为「昨天」的时间选项；返回 clicked/no_heading/no_option。
function overviewSectionYesterdayJs(section) {
  const sec = JSON.stringify(section);
  return `(() => {
  const heads = Array.from(document.querySelectorAll('h1,h2,h3,h4,div,span')).filter(
    (el) => el.textContent.trim() === ${sec} && el.children.length === 0,
  );
  if (!heads.length) return 'no_heading';
  let node = heads[0].parentElement;
  for (let hops = 0; node && hops < 10; hops++) {
    const ys = Array.from(node.querySelectorAll('li')).filter((el) => el.textContent.trim() === '昨天');
    if (ys.length) { ys[0].click(); return 'clicked'; }
    node = node.parentElement;
  }
  return 'no_option';
})()`;
}

// 经营概览页区块标题滚动定位脚本：把区块滚入视口触发懒加载渲染。
function overviewScrollToSectionJs(section) {
  const sec = JSON.stringify(section);
  return `(() => {
  const heads = Array.from(document.querySelectorAll('h1,h2,h3,h4,div,span')).filter(
    (el) => el.textContent.trim() === ${sec} && el.children.length === 0,
  );
  if (!heads.length) return 'no_heading';
  heads[0].scrollIntoView({ block: 'center' });
  return 'ok';
})()`;
}

async function collectOverviewSnapshot(ctx, account, runId, merchantId, shopId, seq) {
  const url = cfg.jdszOverview;
  const pageType = 'overview';
  setCollectProgress(account, {
    stage: 'collecting',
    currentPageUrl: url,
    currentPageType: pageType,
    message: `正在采集商智经营概览最近一天数据（第 ${seq} 页）`,
  });
  const page = await ctx.newPage();
  let factDate = '';
  try {
    logInfo(`[collector] [${seq}] 访问商智经营概览: ${url}`);
    await gotoPage(page, url);
    await sleep(cfg.visitSettleMs);
    // 数据渲染就绪保障：未出数先延长等待，仍未就绪再刷新一次（防止只是加载慢被误判）
    await ensurePageReady(page, url, {
      probe: (ms) => waitDataReady(page, ms),
      softMs: 10000,
      hardMs: 20000,
    });

    // 1. 点击顶部时间维度「天」→ 页面自落地最近一个已出数的完整数据日
    const dayRes = await page.evaluate(OVERVIEW_CLICK_DAY_JS).catch(() => null);
    if (!dayRes || !dayRes.clicked) {
      logWarn('[collector] 经营概览「天」维度点击未命中，按页面默认维度采集');
    }
    await sleep(2500); // 等天维度数据刷新

    // 2. 轮询解析页面数据日（如「当前： 2026-09-12」）：点击后页面先停留在实时模式
    //    （「当前： 今日 HH:mm:ss」），刷新完成才显示纯日期；轮询最多 8s 等其落地。
    //    解析不到（含点击未命中一直处于实时模式）则回退昨日。
    factDate = '';
    for (let i = 0; i < 16; i++) {
      factDate = String(await page.evaluate(OVERVIEW_READ_FACT_DATE_JS).catch(() => '') || '').trim();
      if (/^\d{4}-\d{2}-\d{2}$/.test(factDate)) break;
      await sleep(500);
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(factDate)) {
      logWarn('[collector] 经营概览数据日解析失败，回退昨日');
      factDate = yesterdayCst();
    }
    logInfo(`[collector] 经营概览天维度数据日: ${factDate}`);

    // 3.「流量分析」「行竞分析」区块独立时间选择器切「昨天」（与天维度口径对齐）
    for (const section of ['流量分析', '行竞分析']) {
      const scrolled = await page.evaluate(overviewScrollToSectionJs(section)).catch(() => 'err');
      if (scrolled === 'ok') {
        await sleep(1500); // 等区块懒加载渲染出时间选择器
        const r = await page.evaluate(overviewSectionYesterdayJs(section)).catch(() => 'err');
        logInfo(`[collector] 经营概览[${section}]切「昨天」: ${r}`);
        await sleep(2500); // 等区块数据刷新
      } else {
        logWarn(`[collector] 经营概览[${section}]区块未找到（${scrolled}），跳过切换`);
      }
    }

    // 4. 慢滚动全页（懒加载完整渲染）→ 回顶 → DOM XML 提取 → 归类
    await page.evaluate(() => window.scrollTo(0, 0)).catch(() => {});
    await sleep(800);
    await slowScrollToBottom(page);
    await sleep(3000);
    await waitDataReady(page, 6000);
    await page.evaluate(() => window.scrollTo(0, 0)).catch(() => {});
    await sleep(500);
    const s = await page.evaluate(DOM_XML_EXTRACT_JS);
    const domXml = typeof s === 'string' ? s.slice(0, cfg.domXmlMaxChars) : '';
    if (!domXml) throw new Error('经营概览未提取到有效内容');
    logInfo(`[collector] 经营概览 DOM XML ${domXml.length} 字符 → 文本归类`);
    const resp = await ocrAnalyze({ merchantId, domXml, pageUrl: url, sourceType: pageType });
    const structured = (resp && resp.structured) || null;
    logSuccess(`[collector] 经营概览归类完成：${(structured && structured.summary) || '（无摘要）'}`);
    await reportPage(runId, { seq, url, pageType, status: 'success', output: structured }).catch((e) =>
      logWarn(`[collector] 经营概览单页上报失败: ${e.message}`)
    );

    // 5. 独立汇总入库：date=页面数据日（最近一天口径），source_type=overview
    setCollectProgress(account, { message: '经营概览最近一天数据汇总入库…' });
    const summaryResp = await ocrSummary({
      merchantId,
      shopId,
      date: factDate,
      sourceType: pageType,
      pages: [{ pageUrl: url, pageType: '商智经营概览（最近一天）', sourceType: pageType, structured }],
    });
    const stored = (summaryResp && summaryResp.stored) || null;
    logSuccess(`[collector] 经营概览快照已入库（date=${factDate} source_type=${pageType}）`);
    return { ok: true, stored, date: factDate };
  } catch (e) {
    logWarn(`[collector] 经营概览快照采集失败（不影响主流程）: ${e.message}`);
    await reportPage(runId, { seq, url, pageType, status: 'failed', error: e.message }).catch(() => {});
    await reportFailureEvidence(runId, page, { url, pageType }, e);
    return { ok: false, stored: null, date: factDate || '' };
  } finally {
    await page.close().catch(() => {});
  }
}

// ── 结构化直采页（流程组页面 collectMode=structured）──────────────────────
// 页面归属与全部行为由流程组页面配置声明（URL / pageType / sourceType / 脚本），
// 采集服务不内置任何具体业务页面逻辑：
//   - 页面脚本自行完成「交互 + 提取」，直接返回最终结构化结果
//     { summary: string, dataGroups: [{ group, items: [{name,value,unit,date}] }] }；
//   - 跳过慢滚动/分页/DeepSeek 单页归类（数据确定性高、零归类成本）；
//   - 结果不并入当日 flow_daily 日报，由 runCollect 在日报汇总完成后按页面自身
//     sourceType 单独汇总入库（Go 侧按 sourceType 决定行业快照归属与优先级）。
// 脚本中可用占位符：{{subIndustry}}（用户行业绑定的细分行业）、{{factDate}}（本页
// 数据日 YYYY-MM-DD），采集器以 JSON 字符串字面量替换后求值。脚本引用
// {{subIndustry}} 而用户未设置细分行业时，本页跳过并标记失败（同热搜词页约定）。
// 失败不阻断流程组其他页面；本页照常上报页级结果（进入页级台账供补采）。

// 占位符白名单：仅替换以下占位符，其余 {{...}} 原样保留
const SCRIPT_PLACEHOLDER_KEYS = ['subIndustry', 'factDate'];

function scriptUsesPlaceholder(js, key) {
  return new RegExp(`\\{\\{\\s*${key}\\s*\\}\\}`).test(String(js || ''));
}

// 从行业绑定响应提取细分行业，兼容两种返回形状：
//   headless 通道（服务器）：{ industryName, subIndustry }（扁平）
//   merchant 通道（客户端）：{ binding: { industryName, subIndustry } }（嵌套）
// 此前仅按扁平解析，客户端走 merchant 通道时读到 undefined → 误判「未设置细分行业」跳过页面。
function bindingSubIndustry(binding) {
  if (!binding || typeof binding !== 'object') return '';
  const inner = (binding.binding && typeof binding.binding === 'object' && binding.binding) || binding;
  return String((inner && inner.subIndustry) || '').trim();
}

// 热搜词页类目取值：本机缓存（用户在行业榜单页选择并缓存的类目 + 完整路径）优先，
// 缓存为空才退到平台行业绑定的细分行业（老环境兼容）。两页类目筛选是同一套商智级联下拉，
// 缓存里的完整路径可直接用于逐层下钻，无需用户再选一次。
async function resolveHotKeywordsCategory(account, merchantId, url) {
  const cached = readIndustryCategory(account);
  if (cached && cached.category) {
    return {
      category: cached.category,
      categoryPath: cached.categoryPath || cached.category,
      from: 'cache',
    };
  }
  try {
    const binding = await fetchIndustryBinding(merchantId);
    const sub = bindingSubIndustry(binding);
    if (sub) return { category: sub, categoryPath: sub, from: 'binding' };
  } catch (e) {
    logWarn(`[collector] 页面[${url}] 拉取行业绑定失败: ${e.message}`);
  }
  return null;
}

// 应用类目筛选：优先按「行业榜单页同一套」类目下拉（级联）按缓存路径逐层选择并查询；
// 页面无该类目下拉时才回退旧「文本填表 + 查询」方案（兼容搜索框形态的页面）。
async function applyHotKeywordsCategory(page, url, cat) {
  const srcText = cat.from === 'cache' ? '本机缓存类目' : '平台绑定细分行业';
  let selectorResult = '';
  try {
    selectorResult = String(
      (await page.evaluate(selectIndustryCategoryJs(cat.category, cat.categoryPath))) || '',
    );
  } catch (e) {
    selectorResult = 'err:' + e.message;
  }
  if (/^selected/.test(selectorResult)) {
    logInfo(`[collector] 页面[${url}] ${srcText}「${cat.categoryPath}」已按类目下拉选中：${selectorResult}`);
    return { ok: true, detail: selectorResult };
  }
  // 点「查询」可能触发页面刷新导致求值上下文销毁（报 err）：刷新后重读控件值确认是否已选中
  if (/^err:/.test(selectorResult)) {
    await sleep(1500);
    const value = String(
      (await page
        .evaluate(() => {
          const clean = (s) => (s || '').replace(/\s+/g, ' ').trim();
          for (const item of Array.from(document.querySelectorAll('.jmt--form-item'))) {
            const lab = item.querySelector('.jmt--form-item-label-wrapper') || item;
            const t = clean(lab.textContent);
            if (t.indexOf('类目') < 0 && t.indexOf('品类') < 0) continue;
            const sel = item.querySelector('.jmt-selector, .jmt-multi-selector');
            if (sel) return clean(sel.textContent);
          }
          return '';
        })
        .catch(() => '')) || '',
    );
    const leafText = String(cat.category || '').trim();
    if (leafText && value.indexOf(leafText) >= 0) {
      logInfo(`[collector] 页面[${url}] 查询后页面刷新，重读类目控件确认已选中「${value}」`);
      return { ok: true, detail: 'recheck:' + value };
    }
  }
  if (selectorResult === 'no_selector') {
    let fillResult = '';
    for (let attempt = 0; attempt < 2; attempt++) {
      if (attempt > 0) await sleep(2000);
      try {
        fillResult = String((await page.evaluate(fillCategoryInputJs(cat.category))) || '');
      } catch (e) {
        fillResult = 'err:' + e.message;
      }
      if (fillResult && fillResult !== 'no_input') break;
    }
    logInfo(
      `[collector] 页面[${url}] 无类目下拉，已回退文本填表查询（${srcText}「${cat.category}」）: ${fillResult || 'no_input'}`,
    );
    return {
      ok: fillResult !== 'no_input',
      detail: 'fill:' + fillResult,
      reason: fillResult === 'no_input' ? '页面上未找到类目筛选控件' : '',
    };
  }
  logWarn(`[collector] 页面[${url}] ${srcText}「${cat.categoryPath}」选择失败：${selectorResult}`);
  const detail = String(selectorResult || '').slice(0, 120);
  const reason =
    selectorResult === 'no_panel'
      ? `类目下拉未能展开（${srcText}：${cat.categoryPath}）`
      : `页面类目下拉中未找到「${cat.category}」（${detail}），请在客户端重新选择行业类目`;
  return { ok: false, detail: selectorResult, reason };
}

// 按 JSON 字面量替换占位符（值序列化后插入，避免引号/换行破坏脚本）
function applyScriptPlaceholders(js, vars) {
  return String(js || '').replace(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g, (m, key) => {
    if (SCRIPT_PLACEHOLDER_KEYS.indexOf(key) < 0) return m;
    const v = vars[key];
    return JSON.stringify(v === undefined || v === null ? '' : String(v));
  });
}

// 结构化结果解析：脚本可返回对象（page.evaluate 原生支持）或 JSON 字符串；
// 仅接受含非空 dataGroups 的结果，其余视为提取失败（避免半成品入库）
function parseStructuredResult(raw) {
  let obj = raw;
  if (typeof raw === 'string') {
    const s = raw.trim();
    if (!s) return null;
    try { obj = JSON.parse(s); } catch (e) { return null; }
  }
  if (!obj || typeof obj !== 'object') return null;
  const groups = Array.isArray(obj.dataGroups)
    ? obj.dataGroups.filter((g) => g && Array.isArray(g.items) && g.items.length)
    : [];
  if (!groups.length) return null;
  return { summary: String(obj.summary || ''), dataGroups: groups };
}

// 结构化脚本「跳过」信号：脚本自行判定该页当前无可采内容（未开通 / 无权限 / 无数据）时，
// 返回 { skipped: true, reason: '...' }，采集服务按「跳过」上报（不计失败、不进补采台账失败候选）。
function parseSkipSignal(raw) {
  let obj = raw;
  if (typeof raw === 'string') {
    const s = raw.trim();
    if (!s) return null;
    try { obj = JSON.parse(s); } catch (e) { return null; }
  }
  if (!obj || typeof obj !== 'object' || obj.skipped !== true) return null;
  return { reason: String(obj.reason || obj.message || '页面无采集内容').slice(0, 300) };
}

// 结构化页就绪等待：商智页面为 SPA，domcontentloaded 后仍需等待渲染；就绪后才执行页面脚本，
// 避免「标签页/表格尚未渲染」被脚本误判为不存在（如 tab_not_found）。
async function waitPageReady(page, timeoutMs = 10000) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const ready = await page.evaluate(() => {
      const tabs = document.querySelectorAll('[role="tab"]').length;
      const tables = document.querySelectorAll('table').length;
      const text = ((document.body && document.body.innerText) || '').replace(/\s+/g, '');
      return tabs > 0 || tables > 0 || text.length > 800;
    }).catch(() => false);
    if (ready) return true;
    if (Date.now() >= deadline) return false;
    await sleep(500);
  }
}

// 页面访问（带瞬时网络错误重试）：商智页面偶发 ERR_CONNECTION_TIMED_OUT /
// ERR_CONNECTION_RESET 等网络抖动（实测 2026-11-01 行业大盘整页失败，重跑即正常），
// 此类错误重试一次；页面不存在/证书等确定性错误直接抛出，不做无谓等待。
const NAV_RETRY_RE =
  /ERR_CONNECTION_TIMED_OUT|ERR_TIMED_OUT|ERR_CONNECTION_RESET|ERR_CONNECTION_CLOSED|ERR_NETWORK_CHANGED|ERR_SOCKET_NOT_CONNECTED|ERR_EMPTY_RESPONSE|ERR_CONNECTION_REFUSED|ERR_INTERNET_DISCONNECTED/;
// 导航超时同样视为可重试（2026-11-08）：实测「商品排名定位」页偶发 45s 内未达
// domcontentloaded（page.goto: Timeout 45000ms exceeded），重跑同页即正常；
// 该类错误文本不是 ERR_TIMED_OUT，此前不命中上面的正则，导致整页直接判失败。
const NAV_TIMEOUT_RE = /Timeout\s+\d+ms\s+exceeded/i;
// 每次尝试的导航超时：首次 45s，重试放宽到 60s（商智个别页面首访明显偏慢）
const NAV_TIMEOUT_MS = [45000, 60000];
async function gotoPage(page, url, attempts = 2) {
  let lastErr = null;
  for (let i = 0; i < attempts; i++) {
    const timeout = NAV_TIMEOUT_MS[Math.min(i, NAV_TIMEOUT_MS.length - 1)];
    try {
      await page.goto(url, { waitUntil: 'domcontentloaded', timeout });
      if (i > 0) logSuccess(`[collector] 页面[${url}] 第 ${i + 1} 次访问成功`);
      return;
    } catch (e) {
      lastErr = e;
      const msg = String((e && e.message) || e);
      if (i + 1 >= attempts || !(NAV_RETRY_RE.test(msg) || NAV_TIMEOUT_RE.test(msg))) break;
      logWarn(`[collector] 页面[${url}] 访问失败（第 ${i + 1} 次），2 秒后重试：${msg}`);
      await sleep(2000);
    }
  }
  throw new Error(`页面[${url}]访问失败：${String((lastErr && lastErr.message) || lastErr)}`);
}

// 页面就绪保障：先按常规时限等页面加载完成；未就绪则延长等待（防止只是加载慢），
// 延长后仍未就绪才刷新一次（第二次尝试）并重新等待，最后仍不就绪则按当前页面继续采集。
// probe 默认「标签页/表格/正文长度」判定；经营概览等页可传入自己的数值渲染判定。
async function ensurePageReady(page, url, opts = {}) {
  const probe = typeof opts.probe === 'function' ? opts.probe : (ms) => waitPageReady(page, ms);
  const softMs = Number(opts.softMs || 15000);
  const hardMs = Number(opts.hardMs || 30000);
  if (await probe(softMs)) return true;
  logWarn(`[collector] 页面[${url}] ${Math.round(softMs / 1000)}s 内未就绪，延长等待（防止数据未加载完成）`);
  if (await probe(hardMs)) {
    logInfo(`[collector] 页面[${url}] 延长等待后已就绪`);
    return true;
  }
  logWarn(`[collector] 页面[${url}] 延长等待后仍未就绪，刷新页面重试（第 2 次）`);
  try {
    await gotoPage(page, url, 1);
  } catch (e) {
    logWarn(`[collector] 页面[${url}] 刷新失败：${e.message}`);
    return false;
  }
  await sleep(cfg.visitSettleMs);
  if (await probe(hardMs)) {
    logSuccess(`[collector] 页面[${url}] 刷新后已就绪`);
    return true;
  }
  logWarn(`[collector] 页面[${url}] 刷新后仍未就绪，按当前页面继续采集`);
  return false;
}

// 结构化页「无采集内容」判定：页面脚本未取到数据时调用。页面既无标签页也无表格、
// 且正文极短或命中「未开通 / 无权限」类提示时，判定为跳过（未开通/无权限）而非采集失败，
// 避免把权限缺失记成失败页并触发无意义的整组补采重试。
async function detectNoContentReason(page, accountType = '') {
  try {
    const probe = await page.evaluate(() => {
      const text = ((document.body && document.body.innerText) || '').replace(/\s+/g, '');
      return {
        tabs: document.querySelectorAll('[role="tab"]').length,
        tables: document.querySelectorAll('table').length,
        textLen: text.length,
        sample: text.slice(0, 200),
      };
    });
    // 关键词覆盖三类页面文案：① 未开通/无权限（订购引导）；② 行业数据需升级；
    // ③ 身份无菜单（「当前身份下暂无此菜单…请切换身份」）——第 ③ 类只在自营（vc）
    // 身份下命中（自营访问 POP 专页时的商智兜底页文案），POP 账号判定口径保持不变。
    const base = '未开通|无权限|暂无权限|订购|升级专业版|行业数据服务|暂未开放';
    const vcOnly = accountType === 'vc' ? '|暂无此菜单|无此菜单|请切换身份|切换身份后查看' : '';
    const kw = new RegExp(base + vcOnly);
    const hit = probe.sample.match(kw);
    if (!probe.tables && !probe.tabs && (hit || probe.textLen < 300)) {
      return hit
        ? `页面无采集内容：疑似未开通/无权限（页面提示含「${hit[0]}」）`
        : `页面无采集内容：页面结构为空（无标签页/无表格，正文 ${probe.textLen} 字）`;
    }
    return '';
  } catch (e) {
    return '';
  }
}

// 可见表格「数据行」计数（排除表头/空行）：用于「默认列表优先」类页面
//（如行业热搜词）判定是否需要关键词兜底查询。表头行以「排名」起头。
async function countVisibleDataRows(page) {
  try {
    return await page.evaluate(() => {
      const clean = (s) => (s || '').replace(/\s+/g, ' ').trim();
      let n = 0;
      Array.from(document.querySelectorAll('table')).forEach((t) => {
        if (!t.offsetParent) return; // 隐藏表格（预渲染模板）不计
        Array.from(t.querySelectorAll('tr')).forEach((tr) => {
          const c = clean(tr.textContent);
          if (!c || c.length < 8) return;
          if (c.indexOf('排名') === 0) return;
          n += 1;
        });
      });
      return n;
    });
  } catch (e) {
    return 0;
  }
}

// 账号类型（自营 vc / 其它一律 pop）：业务约定——只有明确标注/判别为自营（vc）的账号
// 才走自营口径；未标注、未判别为自营（空/unknown）的账号全部按 POP 商家处理。
// 登录判别写入的 login-meta 保持不变（「未判别」状态供 Go 端触发异步重判），
// 仅在此读取处归一为 vc/pop 两态，保证 POP 为默认口径（如「商品榜单」页等默认生效）。
function accountTypeOf(account) {
  const t = String((readLoginMeta(account) || {}).accountType || '').trim().toLowerCase();
  return t === 'vc' ? 'vc' : 'pop';
}

async function collectStructuredPage(ctx, account, opts) {
  const {
    runId, merchantId, factDate, seq, pageTotal,
    url, pageType, sourceType, dateScript, extractScript, progressLabel = '',
  } = opts;
  // 账号类型（自营 vc / POP pop / 未判别空）：无内容判定关键词库按身份区分（详见 detectNoContentReason）
  const accountType = accountTypeOf(account);
  setCollectProgress(account, {
    stage: 'collecting',
    currentPageUrl: url,
    currentPageType: pageType,
    message: `${progressLabel}正在采集第 ${seq}/${pageTotal} 页（结构化直采）`,
  });

  // 占位符上下文：仅当脚本引用 {{subIndustry}} 时才取值
  const vars = { factDate: '', subIndustry: '' };
  if (scriptUsesPlaceholder(extractScript, 'subIndustry')) {
    if (isIndustryTopUrl(url)) {
      // 行业榜单页（industry-top.html）：类目由用户在本机选择并缓存，不再套用行业绑定的细分行业
      const cachedCategory = readIndustryCategory(account);
      vars.subIndustry = cachedCategory ? cachedCategory.category : '';
      if (!vars.subIndustry) {
        logWarn(`[collector] 页面[${url}] 行业榜单尚未选择类目（本机缓存为空），跳过该页`);
        await reportPage(runId, {
          seq, url, pageType, status: 'skipped',
          error: '行业榜单尚未选择类目：请先在客户端完成「行业类目选择」，选择结果会保存在本机并自动沿用',
        }).catch(() => {});
        return { ok: false, skipped: true, structuredPage: true, sourceType, error: '行业榜单尚未选择类目，跳过结构化直采页' };
      }
      logInfo(`[collector] 页面[${url}] 行业榜单类目（本地缓存）= 「${vars.subIndustry}」`);
    } else {
      try {
        const binding = await fetchIndustryBinding(merchantId);
        vars.subIndustry = bindingSubIndustry(binding);
      } catch (e) {
        logWarn(`[collector] 页面[${url}] 拉取行业绑定失败: ${e.message}`);
      }
      if (!vars.subIndustry) {
        logWarn(`[collector] 页面[${url}] 用户未设置细分行业，脚本占位符 {{subIndustry}} 无法取值，跳过该页`);
        await reportPage(runId, {
          seq, url, pageType, status: 'skipped',
          error: '用户未设置细分行业，脚本占位符 {{subIndustry}} 无法取值，跳过采集',
        }).catch(() => {});
        return { ok: false, skipped: true, structuredPage: true, sourceType, error: '用户未设置细分行业，跳过结构化直采页' };
      }
      logInfo(`[collector] 页面[${url}] 结构化脚本占位符 {{subIndustry}} = 「${vars.subIndustry}」`);
    }
  }
  if (scriptUsesPlaceholder(extractScript, 'factDate')) vars.factDate = factDate || '';

  const page = await ctx.newPage();
  try {
    logInfo(`[collector] [${seq}] 访问结构化直采页: ${url}`);
    await gotoPage(page, url);
    await sleep(cfg.visitSettleMs);
    // 就绪保障（SPA 渲染完成：出现标签页/表格或正文足够长）：未就绪先延长等待，
    // 仍未就绪再刷新一次，避免脚本过早探测页面结构被误判为「页面无数据」
    await ensurePageReady(page, url, { softMs: 15000, hardMs: 30000 });

    // 页面级日期脚本（结构化直采页如需切日期，由流程组页面配置 dateScript 声明）
    if (dateScript && dateScript.trim()) {
      try {
        await page.evaluate(applyScriptPlaceholders(dateScript, vars));
        await sleep(1200);
      } catch (e) {
        logWarn(`[collector] 页面[${url}] 日期脚本执行失败（继续采集）: ${e.message}`);
      }
    }

    // 页面脚本自行完成交互与提取（脚本内可 async/await 等待渲染）
    let raw = null;
    let skipSignal = null;
    for (let attempt = 0; attempt < 2; attempt++) {
      if (attempt > 0) {
        logWarn(`[collector] 页面[${url}] 结构化脚本首次未取到有效结果，重试一次`);
        await sleep(2000);
      }
      try {
        raw = await page.evaluate(applyScriptPlaceholders(extractScript, vars));
      } catch (e) {
        raw = null;
        logWarn(`[collector] 页面[${url}] 结构化脚本执行异常: ${e.message}`);
      }
      if (parseStructuredResult(raw)) break;
      // 脚本主动声明「无可采内容」（未开通/无权限/无数据）：无需重试
      skipSignal = parseSkipSignal(raw);
      if (skipSignal) break;
    }
    let structured = parseStructuredResult(raw);
    if (!structured && skipSignal) {
      logWarn(`[collector] 页面[${url}] 已跳过（无采集内容）：${skipSignal.reason}`);
      await reportPage(runId, { seq, url, pageType, status: 'skipped', error: skipSignal.reason }).catch(() => {});
      return { ok: false, skipped: true, structuredPage: true, sourceType, error: skipSignal.reason };
    }
    // 脚本未返回数据且页面本身无可采结构（未开通/无权限空页）→ 按跳过处理，不计失败
    if (!structured) {
      const noContent = await detectNoContentReason(page, accountType);
      if (noContent) {
        logWarn(`[collector] 页面[${url}] 已跳过（无采集内容）：${noContent}`);
        await reportPage(runId, { seq, url, pageType, status: 'skipped', error: noContent }).catch(() => {});
        return { ok: false, skipped: true, structuredPage: true, sourceType, error: noContent };
      }
    }
    if (!structured) {
      throw new Error(`结构化直采未返回有效结果（需含 dataGroups）: ${JSON.stringify(raw || null).slice(0, 300)}`);
    }
    const itemCount = structured.dataGroups.reduce((n, g) => n + g.items.length, 0);
    logSuccess(`[collector] 页面[${url}] 结构化直采完成：${structured.dataGroups.length} 组 / ${itemCount} 条（跳过 AI 单页归类）`);
    await reportPage(runId, { seq, url, pageType, status: 'success', output: structured }).catch((e) =>
      logWarn(`[collector] 单页上报失败: ${e.message}`)
    );
    return { ok: true, structured, structuredPage: true, sourceType, itemCount };
  } catch (e) {
    const msg = String((e && e.message) || e);
    logError(`[collector] 页面[${url}]结构化直采失败：${msg}`);
    await reportPage(runId, { seq, url, pageType, status: 'failed', error: msg }).catch(() => {});
    await reportFailureEvidence(runId, page, { url, pageType }, e);
    return { ok: false, structuredPage: true, sourceType, error: msg };
  } finally {
    await page.close().catch(() => {});
  }
}

// 流程级登录前置检测（主采集 runCollect 与补采 runRetryCollect 共用）。
// policy.onNotLoggedIn = { goto, stop }：
//   goto —— 未登录时**实际跳转**到的地址（平台可配，缺省京东商家后台首页）
//   stop —— 是否中止本次采集（平台管理后台默认勾选 true）
// 返回 { loggedIn }。未登录且 stop=true 时：上报 failed + 上抛 NOT_LOGGED_IN；
// stop=false 时仅告警并继续采集（各页按自身情况上报失败/跳过）。
async function ensureFlowLogin(ctx, account, policy, runId, pagesCount) {
  const loginCheckJs = policy.loginCheckJs || '';
  const onNotLoggedIn = policy.onNotLoggedIn || {};
  const notGoto = onNotLoggedIn.goto || cfg.jdHome;
  // 仅在显式 stop=false 时继续；缺省按平台默认值 true 处理
  const shouldStop = onNotLoggedIn.stop !== false;

  const page0 = await ctx.newPage();
  try {
    await page0.goto(cfg.jdHome, { waitUntil: 'domcontentloaded', timeout: 45000 }).catch(() => {});
    await sleep(1200);
    const loginKw = await checkLogin(page0, loginCheckJs);
    if (!loginKw) return { loggedIn: true };

    logError(`[collector] 检测到商户后台未登录（${loginKw}）`);
    // 按平台配置真正跳转到登录引导页（修复：此前该配置只写进日志、从未导航）
    await page0
      .goto(notGoto, { waitUntil: 'domcontentloaded', timeout: 45000 })
      .catch((e) => logWarn(`[collector] 未登录跳转 ${notGoto} 失败: ${e.message}`));

    // relogin 联动：上报登录失效（二维码由管理后台 / 客户端扫码流程补齐）
    await handleLoginExpired(account, `采集检测到未登录(${loginKw})`).catch(() => {});

    const msg = `检测到商户后台未登录（${loginKw}），已跳转 ${notGoto}`;
    if (!shouldStop) {
      logWarn('[collector] policy.onNotLoggedIn.stop=false，不中止本次采集，继续执行剩余页面');
      return { loggedIn: false };
    }

    await finishRun(runId, { status: 'failed', error: `NOT_LOGGED_IN:${msg}`, pagesCount }).catch(() => {});
    throw new Error(`NOT_LOGGED_IN:${msg}`);
  } finally {
    await page0.close().catch(() => {});
  }
}

// 采集流程组中的单个页面（主采集 runCollect 与补采 runRetryCollect 共用）：
// 访问 → 选日期 → 填细分类目（页面适配器）→ 慢滚动 → 分页提取 DOM XML → 归类 → 上报单页。
// 页面 collectMode=structured 时改走结构化直采（页面脚本自行交互+提取，见上方）。
// 返回 { ok, structured, summary, error, skipped }：
//   - skipped=true 表示因业务前置缺失跳过（如未设置细分行业），已单页上报 failed
//   - ok=false 且非 skipped 表示采集/归类失败，已单页上报 failed
async function collectFlowPage(ctx, account, opts) {
  const {
    runId, merchantId, factDate, seq, pageTotal,
    url, pageType, sourceType, collectMode,
    dateScript, extractScript, paginateScript,
    dateFilter = '',
    progressLabel = '',
  } = opts;
  // 结构化直采页：流程组页面配置声明，脚本自行完成交互与提取并返回最终结构化结果
  if (String(collectMode || '').trim().toLowerCase() === 'structured') {
    return await collectStructuredPage(ctx, account, opts);
  }
  const ad = resolvePageAdapter(url) || {};
  setCollectProgress(account, {
    stage: 'collecting',
    currentPageUrl: url,
    currentPageType: pageType,
    message: `${progressLabel}正在采集第 ${seq}/${pageTotal} 页`,
  });

  // 账号类型（自营 vc / POP pop / 未判别空）：自营专属的页面口径（关键词兜底、
  // 页面路由覆盖等）一律以 accountType==='vc' 为前置条件，POP 及其它账号保持原行为
  const accountType = accountTypeOf(account);
  // 细分类目关键词：仅「默认列表为空才兜底查询」的页面才需要（如行业热搜词），
  // 延后到页面加载后按默认列表是否有数据决定是否填表（见下方 keywordFallback 分支）
  const page = await ctx.newPage();
  // 接口旁路捕获：适配器声明了 apiCapture 时，在导航前挂监听，捕获页面自身发出的
  // 表格/趋势接口 JSON（压缩后挂到该页 structured，见 compactFlowSourceCaptures）
  const apiCapture = ad.apiCapture ? attachApiCapture(page, ad.apiCapture) : null;
  try {
    await gotoPage(page, url);
    await sleep(cfg.visitSettleMs);
    // 就绪保障：未就绪先延长等待，仍未就绪刷新一次后再采（后续日期过滤会重载页面，故置于其前）
    await ensurePageReady(page, url, { softMs: 15000, hardMs: 30000 });

    // 日期过滤（「昨日」口径）：页面可配置为「不改」跳过（默认执行）。
    // 商智新版日期控件由 datepicker 内置策略 J 处理（点粒度标签「天」→ 弹窗点「昨日」）。
    if (String(dateFilter || '').trim() === '不改') {
      logInfo(`[collector] 页面[${url}] 日期过滤配置为「不改日期」，保持页面默认口径`);
    } else {
      const sel = await selectYesterday(page, factDate, dateScript);
      if (sel) logInfo(`[collector] 页面[${url}]：${sel}`);
    }

    // 热门关键词页类目筛选（类目来源与选择方案与行业榜单页一致）：
    //   ① 类目取值：本机缓存（用户在行业榜单页选择并缓存的类目 + 完整路径）优先，
    //      缓存为空才退平台行业绑定的细分行业（老环境兼容）；
    //   ② 选择方案：点开页面「类目」级联下拉，按缓存路径逐层精确匹配选择后点「查询」；
    //      页面无该类目下拉时才回退旧文本填表方案。
    // 分支差异（按账号类型）：自营（vc）默认列表优先（页面默认即按店铺品类 + 全部渠道
    // 渲染热搜词榜），列表持续为空才做类目兜底；POP 及其它必须按类目筛选后查询，
    // 缓存与绑定都为空才跳过该页。
    // 必须后于日期选择：日期切换会重载页面并清空已填查询条件。
    if (ad.keywordFallback && accountType === 'vc') {
      // 默认列表就绪轮询：表格异步渲染，一次性计数会把「尚未渲染」误判为空
      //（2026-09-23 VC 实测：首次数到 0 后走了关键词兜底，取了窄口径），
      // 故每秒数一次、最多 10 秒，持续为 0 才判定为空并做类目兜底查询。
      let rows = 0;
      for (let i = 0; i < 10; i++) {
        rows = await countVisibleDataRows(page);
        if (rows > 0) break;
        await sleep(1000);
      }
      if (rows > 0) {
        logInfo(`[collector] 页面[${url}] 自营口径：默认列表已有 ${rows} 行数据，无需类目筛选`);
      } else {
        const cat = await resolveHotKeywordsCategory(account, merchantId, url);
        if (!cat) {
          logWarn(`[collector] 页面[${url}] 默认列表为空且无类目可用（缓存与平台绑定均为空），按无数据处理`);
        } else {
          const applied = await applyHotKeywordsCategory(page, url, cat);
          if (!applied.ok) logWarn(`[collector] 页面[${url}] 默认列表为空，类目兜底失败: ${applied.reason}`);
          await sleep(2500); // 等查询结果首屏渲染
        }
      }
    } else if (ad.needKeyword) {
      // POP 及其它：必须按类目筛选后查询，无类目可用才跳过该页
      const cat = await resolveHotKeywordsCategory(account, merchantId, url);
      if (!cat) {
        logWarn(`[collector] 页面[${url}] 本机未选择行业类目且平台未设置细分行业，跳过该页`);
        await reportPage(runId, {
          seq, url, pageType, status: 'failed',
          error: '尚未选择行业类目（行业榜单页类目缓存为空）且平台未设置细分行业，跳过采集',
        }).catch(() => {});
        await reportFailureEvidence(runId, page, { url, pageType }, '尚未选择行业类目，跳过热搜词采集');
        return { ok: false, skipped: true, error: '尚未选择行业类目，跳过热搜词采集' };
      }
      const applied = await applyHotKeywordsCategory(page, url, cat);
      if (!applied.ok) {
        await reportPage(runId, {
          seq, url, pageType, status: 'failed',
          error: applied.reason || '类目筛选未应用',
        }).catch(() => {});
        await reportFailureEvidence(runId, page, { url, pageType }, applied.reason || '类目筛选未应用');
        return { ok: false, error: applied.reason || '热搜词页类目筛选未应用' };
      }
      await sleep(2500); // 等查询结果首屏渲染
    }

    logInfo(`[collector] 页面[${url}]正在缓慢下拉到底，等待数据完整加载...`);
    await slowScrollToBottom(page);

    // 翻页脚本链：流程组页面级自定义脚本最优先；未配置时按适配器专属脚本 +
    // 通用「下一页」识别兜底
    const paginateScripts = paginateScript
      ? [paginateScript]
      : [ad.paginateJs, PAGINATE_NEXT_JS].filter(Boolean);

    const { structured, summary } = await collectPage(page, url, sourceType, merchantId, extractScript, paginateScripts, ad.maxPages || 0);
    // 接口捕获结果压缩后挂到该页 structured（Go 端结构化入库原样保留未知字段，
    // 前端渠道分析页读 structured.flowSource，AI 汇总读其精简摘要）
    if (apiCapture && structured && typeof structured === 'object' && ad.compactApi) {
      try {
        const compact = ad.compactApi(apiCapture.take(), factDate) || null;
        if (compact) structured.flowSource = compact;
        else logWarn(`[collector] 页面[${url}] 接口捕获未产出有效结构（回退 DOM 归类结果）`);
      } catch (e) {
        logWarn(`[collector] 页面[${url}] 接口捕获压缩失败（回退 DOM 归类结果）: ${e.message}`);
      }
    }
    logSuccess(`[collector] 页面[${url}]归类完成：${summary || '（无摘要）'}`);
    await reportPage(runId, { seq, url, pageType, status: 'success', output: structured }).catch((e) =>
      logWarn(`[collector] 单页上报失败: ${e.message}`)
    );
    return { ok: true, structured, summary };
  } catch (e) {
    const msg = String((e && e.message) || e);
    logError(`[collector] 页面[${url}]归类失败：${msg}`);
    await reportPage(runId, { seq, url, pageType, status: 'failed', error: msg }).catch(() => {});
    await reportFailureEvidence(runId, page, { url, pageType }, e);
    return { ok: false, error: msg };
  } finally {
    await page.close().catch(() => {});
  }
}

// 执行一次采集（并发由 scheduler 控制；flowCode 为空取第一个已发布流程组）
// account: 账号标识，同时作为 profile 目录与登录会话键；target: { merchantId, shopId }
export async function runCollect(account, flowCode = '', target = {}, trigger = 'manual') {
  if (!account) throw new Error('缺少账号标识 account，无法执行采集');
  const merchantId = (target && target.merchantId) || String(account);
  const shopId = (target && target.shopId) || '';
  // 拿到「存活」的浏览器会话：上一任务结束后浏览器可能已崩溃/被杀，残留的死 ctx
  // 引用会让 newPage 直接报 "Target page, context or browser has been closed"
  //（实测连续两次手动采集时出现过），此处统一活性探测 + 失效重建
  const ctx = await ensureLiveContext(account);
  if (!ctx) throw new Error('浏览器自动启动失败，请检查浏览器环境');
  // 账号类型（自营供应商 vc / POP 商家 pop）：取 login-meta 实采判别结果，
  // 缺失时按 POP 口径执行（登录流程已写入判别结果；存量环境可经 /env/account-type 补齐）
  const accountType = accountTypeOf(account);
  logInfo(`[collector] 开始采集 account=${account} merchantId=${merchantId} accountType=${accountType}（真实登录与否由流程内页面级登录检测判断）`);
  setCollectProgress(account, { stage: 'login_check', message: '正在检测商户后台登录态…' });

  // 店铺身份预检上报（M1-3）：把实采店铺身份上报平台做强比对。失败不阻断仅告警
  //（降级保留既有闸门）；绑定不一致时平台会在采集登记路径强制拦截（SHOP_MISMATCH）。
  try {
    const identity = await currentShopIdentity(account);
    const probeResp = await probeShopIdentity(identity);
    const consistent = probeResp && probeResp.consistent !== false;
    logInfo(
      `[collector] 店铺身份预检上报完成 account=${account} shopId=${identity.shopId || '-'} ` +
        `merchantId=${identity.merchantId || '-'} bound=${!!(probeResp && probeResp.bound)} consistent=${consistent}`,
    );
  } catch (e) {
    logWarn(`[collector] 店铺身份预检上报失败（不阻断采集，登记路径兜底校验）: ${e.message}`);
  }

  try {
    const yesterday = yesterdayCst();

    // 1. 拉取流程组：code 空则先取「第一个已发布流程组」再按 code 拉详情
    let flow;
    if (flowCode) {
      flow = await fetchActiveFlow(flowCode);
    } else {
      const listResp = await fetchActiveFlow('');
      const list = Array.isArray(listResp && listResp.list) ? listResp.list : [];
      if (!list.length) throw new Error('无已发布的采集流程组，请先在管理端发布流程组');
      const first = list[0];
      if (!first || !first.flowCode) throw new Error('已发布流程组清单缺少 flowCode，无法选取默认流程组');
      logInfo(`[collector] 未指定流程组，取第一个已发布流程组: ${first.flowName}（code=${first.flowCode}）`);
      flow = await fetchActiveFlow(first.flowCode);
    }
    // 商智经营概览（jdsz.jd.com）页面：2026-10-14 起不再从流程组页面中排除 ——
    // 作为普通页面走「基础采集 + 日期过滤（昨日）」口径（日期控件策略见 datepicker.js
    // 策略 J：点粒度标签「天」打开日期弹窗 → 点「昨日」）。
    // 仅当组内**未**配置该页时，才在末尾追加固定概览快照（避免同页重复采集）。
    const isOverviewUrl = (u) => /jdsz\.jd\.com\/(\?|$|szweb\/view\/index\/home\.html)/i.test(u);
    const pages = Array.isArray(flow.pages) ? flow.pages : [];
    if (!pages.length) throw new Error('流程组未配置任何待识别页面 URL');
    const hasOverviewPage = pages.some((pg) => isOverviewUrl(String((pg && pg.url) || '')));
    // 页面总数含固定附加页（经营概览快照，仅在组内未配置该页时追加），进度百分比按该总数计算；
    // 行业榜单等业务专页已改为流程组页面（collectMode=structured），计入 pages。
    const extraOverview = hasOverviewPage ? 0 : 1;
    const pageTotalAll = pages.length + extraOverview;
    setCollectProgress(account, {
      pageTotal: pageTotalAll,
      message: hasOverviewPage
        ? `共 ${pageTotalAll} 个页面待采集（组内已含经营概览页，不再追加固定快照）`
        : `共 ${pageTotalAll} 个页面待采集（含经营概览快照）`,
    });

    const flowId = flow.id || '';
    const flowCodeName = flow.flowCode || '';
    const flowName = flow.flowName || '';
    const flowVersion = flow.versionNo || 0;
    logInfo(
      `[collector] 开始执行采集流程组[${flowName}]（code=${flowCodeName} v${flowVersion}）：共 ${pageTotalAll} 个页面（组内 ${pages.length}${hasOverviewPage ? '，已含经营概览页' : ' + 固定概览快照'}），采集昨日(${yesterday})数据，归属目标用户 merchantId=${merchantId} shopId=${shopId || '(默认店铺)'}`
    );

    // 2. 登记执行记录（trigger 透传：daily/manual，供平台按 trigger_type 区分触发方式，
    //    用户每日手动采集次数上限据此统计）
    const runId = await startRun({
      merchantId,
      shopId,
      flowId,
      flowCode: flowCodeName,
      flowVersion,
      factDate: yesterday,
      trigger,
    });
    logInfo(`[collector] 流程执行记录已登记，runId=${runId}`);

    // 3. 流程级登录检测（policy.loginCheckJs 优先，未登录则按 policy 停止并跳转）
    const policy = flow.policy || {};
    await ensureFlowLogin(ctx, account, policy, runId, pages.length);

    // 4. 逐页采集（collectFlowPage：主采集与补采共用）。页面 collectMode=structured
    // 的结构化直采结果不并入日报，单独收集，待日报汇总后按各页 sourceType 分别入库。
    const pageResults = [];
    const structuredResults = [];
    let failedPages = 0;
    let skippedPages = 0;
    let finalError = '';
    const failedList = [];
    const skippedList = [];
    const successCount = () => pageResults.length + structuredResults.filter((p) => p.ok).length;

    for (let i = 0; i < pages.length; i++) {
      const pg = pages[i];
      const pageType = pg.pageType || '';
      const sourceType = pg.sourceType || '';
      const seq = i + 1;
      // 自营（VC）模式页面路由：供应商身份无菜单的页面按 skipped 上报（不计失败、
      // 不进补采台账），结构不同的页面替换为供应商版脚本（见 vc_pages.js）
      let vcRoute = accountType === 'vc' ? resolveVcRoute(pg.url) : null;
      // 「商品榜单」为 POP 专用页（sourceType=product-rank）：自营（VC）账号的商品榜
      // 已由「行业榜单」页（industry_top）直采覆盖 → VC 跳过本页，避免同页重复采集
      if (accountType === 'vc' && sourceType === 'product-rank') {
        vcRoute = { skip: '自营账号不采集商品榜单页（商品榜已由行业榜单页覆盖）' };
      }
      // 采集模式：自营路由可一并覆盖（如 POP 版独立榜单页在自营身份下无菜单，
      // 平替访问「行业榜单」页并点对应标签，改走结构化直采路径 collectStructuredPage）
      const collectMode = (vcRoute && vcRoute.collectMode) || String(pg.collectMode || '').trim().toLowerCase();
      if (vcRoute && vcRoute.skip) {
        logWarn(`[collector] 页面[${pg.url}] 自营模式跳过：${vcRoute.skip}`);
        await reportPage(runId, { seq, url: pg.url || '', pageType, status: 'skipped', error: vcRoute.skip }).catch(() => {});
        skippedPages += 1;
        skippedList.push({ seq, url: pg.url || '', pageType, reason: vcRoute.skip });
        setCollectProgress(account, {
          pagesDone: seq,
          pagesSuccess: successCount(),
          message: `第 ${seq}/${pages.length} 页已跳过（${vcRoute.skip}）`,
        });
        continue;
      }
      const url = (vcRoute && vcRoute.url) || pg.url || '';
      const extractScript = (vcRoute && vcRoute.script) || pg.extractScript || '';
      const r = await collectFlowPage(ctx, account, {
        runId,
        merchantId,
        factDate: yesterday,
        seq,
        pageTotal: pageTotalAll,
        url,
        pageType,
        sourceType,
        collectMode,
        dateScript: pg.dateScript || '',
        dateFilter: pg.dateFilter || '',
        extractScript,
        paginateScript: pg.paginateScript || '',
        progressLabel: '',
      });
      if (collectMode === 'structured') {
        structuredResults.push({
          ok: !!r.ok,
          skipped: !!r.skipped,
          url,
          pageType,
          sourceType,
          structured: r.structured || null,
          itemCount: r.itemCount || 0,
        });
      } else if (r.ok) {
        pageResults.push({ pageUrl: url, pageType, sourceType, structured: r.structured });
      }
      if (r.ok) {
        setCollectProgress(account, {
          pagesDone: seq,
          pagesSuccess: successCount(),
          message: `第 ${seq}/${pages.length} 页采集完成${collectMode === 'structured' ? '（结构化直采）' : ''}`,
        });
      } else if (r.skipped) {
        // 跳过页（未设置细分行业 / 页面未开通无权限等）：不计失败、不进失败清单，
        // 台账按 skipped 上报，不再作为补采候选反复重试。
        skippedPages += 1;
        skippedList.push({ seq, url, pageType, reason: r.error });
        setCollectProgress(account, {
          pagesDone: seq,
          pagesSuccess: successCount(),
          message: `第 ${seq}/${pages.length} 页已跳过（${r.error}）`,
        });
      } else {
        finalError = `页面[${url}]采集失败：${r.error}`;
        failedPages += 1;
        failedList.push({ seq, url, pageType, error: r.error });
        setCollectProgress(account, {
          pagesDone: seq,
          pagesFailed: failedPages,
          message: `第 ${seq}/${pages.length} 页采集失败`,
        });
      }
    }

    const structuredOk = structuredResults.filter((p) => p.ok);
    if (!pageResults.length && !structuredOk.length) {
      finalError = `所有 ${pages.length} 个页面均采集失败，无法汇总`;
      logError(`[collector] ${finalError}`);
      await finishRun(runId, { status: 'failed', error: finalError, pagesCount: pages.length }).catch(() => {});
      throw new Error(finalError);
    }

    // 4.5 商智经营概览最近一天快照（固定附加页，独立入库 overview/页面数据日，失败不阻断）；
    // 组内已配置经营概览页时跳过——该页已按「基础采集 + 昨日」口径采集，避免同页重复。
    const ovSeq = pages.length + 1;
    const ovResult = hasOverviewPage
      ? { ok: false, skipped: true, reason: '组内已配置经营概览页，跳过固定概览快照（避免重复采集）' }
      : await collectOverviewSnapshot(ctx, account, runId, merchantId, shopId, ovSeq);
    setCollectProgress(account, {
      pagesDone: hasOverviewPage ? pages.length : ovSeq,
      pagesSuccess: successCount(),
      message: hasOverviewPage
        ? '组内已配置经营概览页，已跳过固定概览快照'
        : (ovResult.ok ? '经营概览快照采集完成' : '经营概览快照采集失败（不影响主流程）'),
    });

    // 5. 汇总总体分析并入库（source_type=flow_daily，fact_date=昨日；仅 AI 归类页参与，
    //    结构化直采页结果不并入日报，见 5.5）
    let summaryStructured = null;
    let stored = null;
    if (pageResults.length) {
      logInfo(
        `[collector] 归类页完成（${pageResults.length}/${pages.length}），提交 DeepSeek 汇总生成当日店铺经营日报并入库存档...`
      );
      setCollectProgress(account, {
        stage: 'summarizing',
        currentPageUrl: '',
        currentPageType: '',
        message: 'AI 汇总生成店铺经营日报…',
      });
      const summaryResp = await ocrSummary({
        merchantId,
        shopId,
        date: yesterday,
        sourceType: 'flow_daily',
        pages: pageResults,
      });
      summaryStructured = (summaryResp && summaryResp.structured) || null;
      stored = (summaryResp && summaryResp.stored) || null;
    } else {
      logWarn('[collector] 无 AI 归类页成功结果，跳过当日经营日报汇总（仅结构化直采页入库）');
    }

    // 5.5 结构化直采页（流程组页面 collectMode=structured）汇总入库：置于日报汇总之后
    //     ① 日报 AI 额度优先；② 结果按各页自身 sourceType 入库/归属（Go 侧据此决定
    //     行业快照来源与优先级），不与日报混归
    const structuredStored = [];
    for (let k = 0; k < structuredOk.length; k++) {
      const sp = structuredOk[k];
      const st = sp.sourceType || 'structured_page';
      setCollectProgress(account, {
        stage: 'summarizing',
        message: `结构化直采页汇总入库（${k + 1}/${structuredOk.length}，source_type=${st}）…`,
      });
      try {
        const resp = await ocrSummary({
          merchantId,
          shopId,
          date: yesterday,
          sourceType: st,
          pages: [{ pageUrl: sp.url, pageType: sp.pageType, sourceType: st, structured: sp.structured }],
        });
        structuredStored.push({ pageUrl: sp.url, sourceType: st, itemCount: sp.itemCount, stored: (resp && resp.stored) || null });
        logSuccess(`[collector] 结构化直采页已入库（source_type=${st}）：${sp.url}`);
      } catch (e) {
        logWarn(`[collector] 结构化直采页入库失败（不影响主流程）source_type=${st}: ${e.message}`);
        structuredStored.push({ pageUrl: sp.url, sourceType: st, itemCount: sp.itemCount, stored: null, error: String((e && e.message) || e) });
      }
    }

    // 6. 完成上报
    await finishRun(runId, {
      status: 'success',
      error: '',
      summary: summaryStructured,
      pagesCount: pages.length,
      stored,
    }).catch((e) => logWarn(`[collector] 完成上报失败: ${e.message}`));

    const resultJson = {
      runId,
      flowCode: flowCodeName,
      flowName,
      date: yesterday,
      pageTotal: pages.length,
      // 成功页 = 归类页 + 结构化直采页（此前只统计归类页，导致「11/13」看起来少 2 页，
      // 实际 2 个结构化页已成功入库；与进度条 successCount 口径保持一致）
      pageSuccess: successCount(),
      pageFailed: failedPages,
      pageSkipped: skippedPages,
      failed: failedList,
      skipped: skippedList,
      summary: summaryStructured,
      stored,
      // 商智经营概览最近一天快照采集结果（独立入库 source_type=overview）
      overview: { collected: ovResult.ok, date: ovResult.date, sourceType: 'overview', stored: ovResult.stored },
      // 结构化直采页（流程组 collectMode=structured）各自独立入库结果
      structuredPages: structuredStored,
    };

    // 7. 结果落盘（供排障回溯）
    try {
      const dir = collectResultsDir(account);
      const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
      const fname = `${flowCodeName}_${yesterday}_${ts}.json`;
      fs.writeFileSync(path.join(dir, fname), JSON.stringify(resultJson, null, 2), 'utf8');
      logSuccess(`[collector] 汇总结果已保存至本地文件: ${path.join(dir, fname)}`);
    } catch (e) {
      logWarn(`[collector] 汇总结果本地保存失败（已跳过，不影响平台入库）: ${e.message}`);
    }

    logSuccess(
      `[collector] 采集流程组[${flowName}]执行完成：归类页成功 ${pageResults.length} 页、失败 ${failedPages} 页、跳过 ${skippedPages} 页；` +
        `结构化直采页成功 ${structuredOk.length} 页；店铺经营日报${pageResults.length ? '已生成并入库存档' : '已跳过'}（日期 ${yesterday}）`
    );
    return resultJson;
  } finally {
    // 无全局互斥需复位；异常向上抛给 scheduler 捕获
  }
}

// 补采数据日规整（YYYY-MM-DD；非法输入返回空串）
function normalizeFactDate(d) {
  const s = String(d || '').trim();
  return /^\d{4}-\d{2}-\d{2}$/.test(s) ? s : '';
}

// ── 页级补采执行（Phase 2）─────────────────────────────────────────
// 定向重采某商户某数据日页级台账中的失败页：
//   ① 拉取 daily-pages 现状（期望页含页面定义、已成功页含归类结果、失败页清单）；
//   ② 登记补采运行（trigger=retry，Go 端落 collect_flow_runs.trigger_type）；
//   ③ 仅访问失败页重采（复用流程组页面定义/适配器；factDate 可早于昨日，
//      日期选择复用 selectYesterday 的「填入目标日期」策略完成非昨日切换）；
//   ④ 既有成功页与本次新成功页合并后重新提交 ocr-summary（Go 端再与库内
//      既有页幂等合并，更新完整性列；当日仍有待补页时暂缓行业快照与数据准备
//      编排，待补齐后的完整提交再触发，避免残缺数据生成报告）。
// 不采集京麦首页实时快照（补采针对历史数据日，与当日实时快照无关）。
// 由 scheduler 补采轮询（trigger=retry）入队调用；调用方已过 precheckJob 闸门。
export async function runRetryCollect(account, target = {}, opts = {}) {
  if (!account) throw new Error('缺少账号标识 account，无法执行补采');
  const merchantId = (target && target.merchantId) || String(account);
  const shopId = (target && target.shopId) || '';
  const factDate = normalizeFactDate(opts.factDate) || yesterdayCst();
  const ctx = await ensureLiveContext(account);
  if (!ctx) throw new Error('浏览器自动启动失败，请检查浏览器环境');
  setCollectProgress(account, { stage: 'login_check', message: `补采 ${factDate} 缺失页面，正在检测登录态…` });
  logInfo(`[collector] 开始补采 account=${account} merchantId=${merchantId} factDate=${factDate}`);
  // 账号类型与主采集同口径读取（未标注/未判别为自营一律按 POP 处理）
  const accountType = accountTypeOf(account);

  // 1. 拉取页面采集现状：期望页（含页面定义）、已成功页（含归类结果）、失败页
  const status = await fetchDailyPages(merchantId, factDate);
  const expected = Array.isArray(status && status.pages) ? status.pages : [];
  const succeeded = Array.isArray(status && status.succeededPages) ? status.succeededPages : [];
  const failed = Array.isArray(status && status.failedPages) ? status.failedPages : [];
  if (!failed.length) {
    logInfo(`[collector] 补采跳过 account=${account} date=${factDate}：无待补采页（可能已被其他运行补齐）`);
    return { skipped: true, runId: '', date: factDate, pageFailed: 0, failed: [] };
  }
  // 期望页定义映射（URL → 页面配置，补采复用其自定义脚本与适配器行为）；
  // 同一 URL 可能对应多个页面（如「商品榜单」与「行业榜单」同为 industry-top.html），
  // 故另建 pageType → 定义的精确映射，URL 匹配仅作兜底
  const defByUrl = new Map();
  const defByType = new Map();
  for (const p of expected) {
    if (!p) continue;
    if (p.url) defByUrl.set(String(p.url), p);
    if (p.pageType) defByType.set(String(p.pageType), p);
  }
  const pageTotal = expected.length || (succeeded.length + failed.length);
  logInfo(
    `[collector] 补采 ${factDate}：期望 ${expected.length} 页，已成功 ${succeeded.length} 页，待重采 ${failed.length} 页`
  );
  setCollectProgress(account, {
    pageTotal,
    pagesDone: 0,
    pagesSuccess: succeeded.length,
    pagesFailed: 0,
    message: `补采 ${factDate}：待重采 ${failed.length} 页（已成功 ${succeeded.length} 页将合并保留）`,
  });

  // 2. 流程组（登录策略/页面定义补充；已下线时按空处理，走内置通用采集脚本）
  const flowCode = String((status && status.flowCode) || '');
  let flow = null;
  if (flowCode) {
    try {
      flow = await fetchActiveFlow(flowCode);
    } catch (e) {
      logWarn(`[collector] 补采拉取流程组[${flowCode}]失败（按通用脚本采集）: ${e.message}`);
    }
  }

  // 3. 登记补采执行记录（trigger=retry，Go 端落 collect_flow_runs.trigger_type）
  const runId = await startRun({
    merchantId,
    shopId,
    flowId: (flow && flow.id) || '',
    flowCode: (flow && flow.flowCode) || flowCode,
    flowVersion: (flow && flow.versionNo) || 0,
    factDate,
    trigger: 'retry',
  });
  logInfo(`[collector] 补采执行记录已登记，runId=${runId}`);

  // 4. 流程级登录检测（与主采集一致）
  await ensureFlowLogin(ctx, account, (flow && flow.policy) || {}, runId, pageTotal);

  // 5. 定向重采失败页；既有成功页（含归类结果）直接并入合并集。
  //    页面 collectMode=structured 时结果不并入日报，另存 structuredMerged，
  //    待日报汇总后按各页 sourceType 单独入库（与主采集 runCollect 一致）。
  const merged = new Map(); // pageUrl -> flow_daily 提交页
  const structuredMerged = new Map(); // pageUrl -> 结构化直采页提交项
  const isStructuredDef = (def) => String((def && def.collectMode) || '').trim().toLowerCase() === 'structured';
  for (const sp of succeeded) {
    const u = String((sp && sp.pageUrl) || '');
    if (u) {
      const item = {
        pageUrl: u,
        pageType: String((sp && sp.pageType) || ''),
        sourceType: String((sp && sp.sourceType) || ''),
        structured: (sp && sp.structured) || null,
      };
      if (isStructuredDef(defByUrl.get(u))) structuredMerged.set(u, item);
      else merged.set(u, item);
    }
  }

  let failedPages = 0;
  let newSuccess = 0;
  let skippedRetry = 0;
  const failedList = [];
  const skippedList = [];
  for (let i = 0; i < failed.length; i++) {
    const fp = failed[i] || {};
    const url = String(fp.url || '');
    if (!url) continue;
    const def = defByType.get(String(fp.pageType || '')) || defByUrl.get(url) || {};
    const pageType = String(def.pageType || fp.pageType || '');
    const sourceType = String(def.sourceType || fp.sourceType || '');
    const collectMode = isStructuredDef(def) ? 'structured' : '';
    const seq = Number(fp.seq) || i + 1;
    // 自营（VC）账号不补采「商品榜单」页（POP 专用；商品榜已由行业榜单页覆盖），与主采集同口径
    if (accountType === 'vc' && sourceType === 'product-rank') {
      const reason = '自营账号不采集商品榜单页（商品榜已由行业榜单页覆盖）';
      await reportPage(runId, { seq, url: url || '', pageType, status: 'skipped', error: reason }).catch(() => {});
      skippedRetry += 1;
      skippedList.push({ seq, url, pageType, reason });
      continue;
    }
    const r = await collectFlowPage(ctx, account, {
      runId,
      merchantId,
      factDate,
      seq,
      pageTotal,
      url,
      pageType,
      sourceType,
      collectMode,
      dateScript: def.dateScript || '',
      dateFilter: def.dateFilter || '',
      extractScript: def.extractScript || '',
      paginateScript: def.paginateScript || '',
      progressLabel: `补采 ${factDate}：`,
    });
    if (r.ok) {
      newSuccess += 1;
      const item = { pageUrl: url, pageType, sourceType, structured: r.structured };
      if (collectMode === 'structured') structuredMerged.set(url, item);
      else merged.set(url, item);
      setCollectProgress(account, { pagesDone: i + 1, pagesSuccess: succeeded.length + newSuccess, message: `补采第 ${i + 1}/${failed.length} 页采集完成` });
    } else if (r.skipped) {
      // 跳过页（未开通/无权限等）：台账已按 skipped 上报，不再计入失败，也不进补采候选
      skippedRetry += 1;
      skippedList.push({ seq, url, pageType, reason: r.error });
      setCollectProgress(account, { pagesDone: i + 1, message: `补采第 ${i + 1}/${failed.length} 页已跳过（${r.error}）` });
    } else {
      failedPages += 1;
      failedList.push({ seq, url, pageType, error: r.error });
      setCollectProgress(account, { pagesDone: i + 1, pagesFailed: failedPages, message: `补采第 ${i + 1}/${failed.length} 页采集失败` });
    }
  }

  // 6. 合并提交汇总入库（既有成功页 + 本次新成功页；无可用页则标记补采失败）
  const pages = Array.from(merged.values()).filter((p) => p.structured);
  const structuredPages = Array.from(structuredMerged.values()).filter((p) => p.structured);
  if (!pages.length && !structuredPages.length) {
    const finalError = `补采 ${factDate} 无任何可用页面（既有成功页缺失且本次重采全部失败），无法汇总`;
    logError(`[collector] ${finalError}`);
    await finishRun(runId, { status: 'failed', error: finalError, pagesCount: pageTotal }).catch(() => {});
    throw new Error(finalError);
  }
  let summaryStructured = null;
  let stored = null;
  if (pages.length) {
    setCollectProgress(account, {
      stage: 'summarizing',
      currentPageUrl: '',
      currentPageType: '',
      message: `补采页合并（${pages.length} 页），重新生成 ${factDate} 经营日报…`,
    });
    logInfo(`[collector] 补采页合并完成（共 ${pages.length} 页），提交 DeepSeek 重新生成 ${factDate} 店铺经营日报...`);
    const summaryResp = await ocrSummary({ merchantId, shopId, date: factDate, sourceType: 'flow_daily', pages });
    summaryStructured = (summaryResp && summaryResp.structured) || null;
    stored = (summaryResp && summaryResp.stored) || null;
  } else {
    logWarn(`[collector] 补采 ${factDate} 无可用 AI 归类页，跳过经营日报重生成（仅结构化直采页入库）`);
  }

  // 6.5 结构化直采页（补采）按各页自身 sourceType 单独入库
  const structuredStored = [];
  for (let k = 0; k < structuredPages.length; k++) {
    const sp = structuredPages[k];
    const st = sp.sourceType || 'structured_page';
    try {
      const resp = await ocrSummary({
        merchantId,
        shopId,
        date: factDate,
        sourceType: st,
        pages: [{ pageUrl: sp.pageUrl, pageType: sp.pageType, sourceType: st, structured: sp.structured }],
      });
      structuredStored.push({ pageUrl: sp.pageUrl, sourceType: st, stored: (resp && resp.stored) || null });
      logSuccess(`[collector] 补采结构化直采页已入库（source_type=${st}）：${sp.pageUrl}`);
    } catch (e) {
      logWarn(`[collector] 补采结构化直采页入库失败（不影响主流程）source_type=${st}: ${e.message}`);
      structuredStored.push({ pageUrl: sp.pageUrl, sourceType: st, stored: null, error: String((e && e.message) || e) });
    }
  }

  // 7. 完成上报 + 结果落盘
  await finishRun(runId, {
    status: 'success',
    error: '',
    summary: summaryStructured,
    pagesCount: pageTotal,
    stored,
  }).catch((e) => logWarn(`[collector] 补采完成上报失败: ${e.message}`));

  const resultJson = {
    runId,
    flowCode: (flow && flow.flowCode) || flowCode,
    retry: true,
    date: factDate,
    pageTotal,
    pageSuccess: pages.length + structuredPages.length,
    pageFailed: failedPages,
    pageSkipped: skippedRetry,
    failed: failedList,
    skipped: skippedList,
    summary: summaryStructured,
    stored,
    structuredPages: structuredStored,
  };
  try {
    const dir = collectResultsDir(account);
    const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
    const fname = `retry_${(flow && flow.flowCode) || flowCode || 'unknown'}_${factDate}_${ts}.json`;
    fs.writeFileSync(path.join(dir, fname), JSON.stringify(resultJson, null, 2), 'utf8');
    logSuccess(`[collector] 补采结果已保存至本地文件: ${path.join(dir, fname)}`);
  } catch (e) {
    logWarn(`[collector] 补采结果本地保存失败（已跳过，不影响平台入库）: ${e.message}`);
  }

  logSuccess(
    `[collector] 补采 ${factDate} 完成：本次重采成功 ${newSuccess} 页，仍失败 ${failedPages} 页；` +
      `日报已按合并后 ${pages.length} 页重新生成入库`
  );
  return resultJson;
}
