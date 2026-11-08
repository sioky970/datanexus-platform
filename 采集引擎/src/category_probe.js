// =====================================================================
// category_probe.js 商智类目（品类）枚举
// ---------------------------------------------------------------------
// 用途：用户扫码登录成功后，遍历商智页面上的类目/品类下拉，取全量可选类目
// （一级 / 二级 / **三级**），供用户在前端弹窗中级联选择并落库
// user_industry_bindings（行业 = 一级类目、细分行业 = 二级/三级类目）。
//
// 探测页优先级（2026-09-23 实测）：
// ① 首选「行业大盘」页 industrySummary.html：类目/品类控件为标准级联
//    （`.jmt-cascader-dropdown-lists`，自营身份 label 为「品类」、POP 为「类目」），
//    hover 可逐级展开 → 完整三级遍历（实测：电脑、办公 > 办公设备 > 塑封机/塑封膜）。
// ② 回退「行业榜单」页 industry-top.html：自营（VC）身份下该控件为自绘面板
//    （brand-bs-ind-category-field__panel，列表只渲染当前已选路径）→ 无法遍历，
//    回退路径只取两列（一级 / 二级）。
//
// 关键约定：
// - 页面依赖商智「行业数据」权限。无权限账号页面仅渲染「订购 / 升级」引导，
//   类目控件缺失 → 返回 permission=false，绑定流程据此阻断并引导联系客服。
// - 类目下拉为前端异步渲染浮层，选择器随京东改版变动，故采用「触发器探测 +
//   可见选项容器扫描」的通用策略，并把页面诊断信息（bodyLen / 命中关键词 /
//   候选容器 / 类名 / 每层子项数 / 遍历留痕）一并回传，便于据实校准选择器。
// - 遍历只用 hover 展开子列，**不选中任何值**（不改变页面筛选条件）。
// - 结果按账号缓存（categories.json，TTL 见 cfg.categoryCacheTtlMs），
//   避免每次绑定重复遍历（完整三级遍历耗时可达数分钟）。
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { cfg } from './config.js';
import { getSession } from './sessions.js';
import { ensureLiveContext } from './jdlogin.js';
import { sleep, logInfo, logWarn, logError, logSuccess } from './util.js';
import { accountDir } from './profile.js';

// 页面特征关键词：命中即视为「无行业数据权限 / 需订购」（与采集侧行业榜单
// 跳过口径一致，见 memory：无权限页显示「订购行业数据」横幅）
const PERMISSION_HINT_KEYS = ['订购', '开通', '升级版本', '更高版本', '暂无权限', '无权限', '申请开通'];

// 页面脚本共用工具（注入到页面上下文；visibility 与文本清洗口径与采集侧脚本一致）
const PAGE_HELPERS = `
  function vis(el){
    if(!el||el.nodeType!==1) return false;
    const r=el.getBoundingClientRect();
    if(r.width<3||r.height<3) return false;
    const st=getComputedStyle(el);
    return st.visibility!=='hidden'&&st.display!=='none'&&Number(st.opacity||1)>0.2;
  }
  function clean(s){ return String(s||'').replace(/\\s+/g,''); }
  function clickEl(el){
    const r=el.getBoundingClientRect();
    const o={bubbles:true,cancelable:true,view:window,clientX:r.left+r.width/2,clientY:r.top+r.height/2};
    el.dispatchEvent(new MouseEvent('mouseover',o));
    el.dispatchEvent(new MouseEvent('mousemove',o));
    el.dispatchEvent(new MouseEvent('mousedown',o));
    el.dispatchEvent(new MouseEvent('mouseup',o));
    el.dispatchEvent(new MouseEvent('click',o));
  }
  // 悬停激活：级联下拉的父级用 hover 展开子列；用 click 会被当作「选中」并收起浮层
  function hoverEl(el){
    const r=el.getBoundingClientRect();
    const o={bubbles:true,cancelable:true,view:window,clientX:r.left+r.width/2,clientY:r.top+r.height/2};
    el.dispatchEvent(new MouseEvent('mouseover',o));
    el.dispatchEvent(new MouseEvent('mouseenter',o));
    el.dispatchEvent(new MouseEvent('mousemove',o));
  }
  function catPanel(){
    const ps=Array.from(document.querySelectorAll('.jmt-dropdown-panel,.jmt-base-popover-content')).filter(vis);
    const withList=ps.filter(function(p){ return p.querySelector('.jmt-cascader-dropdown-lists,.jmt-dropdown-list'); });
    return withList[0]||ps[0]||null;
  }
  const OPT_SEL='.jmt-dropdown-option,[class*="dropdown-option"],[class*="cascader"] li,[class*="dropdown-list"] li';
  function colOptions(container){
    const out=[];const seen=[];
    Array.from(container.querySelectorAll(OPT_SEL)).filter(vis).forEach(function(o){
      if(o.querySelector(OPT_SEL)) return;
      const t=clean(o.textContent);
      if(!t||t.length>30) return;
      if(seen.indexOf(t)>=0) return;
      seen.push(t);
      out.push({ text:t, el:o });
    });
    return out;
  }
  // 级联面板列拆分：优先 .jmt-cascader-dropdown-lists 的直接子列，
  // 其次退化为其内部各 ul；均无（普通单选下拉）时整面板视为单列
  function cascadeColumns(){
    const p=catPanel();
    if(!p) return [];
    const casc=p.querySelector('.jmt-cascader-dropdown-lists');
    if(casc){
      let cols=Array.from(casc.children).filter(function(c){ return c&&c.nodeType===1&&colOptions(c).length; });
      if(cols.length<2){
        const uls=Array.from(casc.querySelectorAll('ul')).filter(function(u){ return colOptions(u).length; });
        if(uls.length) cols=uls;
      }
      if(cols.length) return cols.map(function(c){ return colOptions(c); });
    }
    const all=colOptions(p);
    return all.length?[all]:[];
  }`;

// ① 定位类目下拉触发器：优选「表单标签含『类目』或『品类』」的 .jmt-selector
// （商智 jmt 框架；行业大盘页自营身份 label 为「品类」、POP 为「类目」，行业榜单页为「类目」），
// 依次兜底为文本含「类目/品类/行业/分类」的可见 .jmt-selector、任意可见下拉语义控件。
// page.evaluate 无法回传 DOM 引用，故命中后打标 data-dnx-cat-trigger 供后续脚本复用。
const CAT_PREPARE_JS = `(function(){
${PAGE_HELPERS}
  Array.from(document.querySelectorAll('[data-dnx-cat-trigger]')).forEach(function(el){ el.removeAttribute('data-dnx-cat-trigger'); });
  const all=Array.from(document.querySelectorAll('.jmt-selector')).filter(vis);
  let pick=null;
  const items=Array.from(document.querySelectorAll('.jmt--form-item'));
  for(let i=0;i<items.length;i++){
    const lab=items[i].querySelector('.jmt--form-item-label-wrapper')||items[i];
    if(!/类目|品类/.test(clean(lab.textContent))) continue;
    const s=items[i].querySelector('.jmt-selector');
    if(s&&vis(s)){ pick=s; break; }
  }
  if(!pick){
    for(let j=0;j<all.length;j++){ if(/类目|品类|行业|分类/.test(clean(all[j].textContent))){ pick=all[j]; break; } }
  }
  if(!pick) pick=all[0]||null;
  if(!pick){
    const nodes=Array.from(document.querySelectorAll('[class*="selector"],[class*="select"],[role="combobox"]')).filter(vis);
    for(let k=0;k<nodes.length;k++){ if(/类目|品类|行业|分类/.test(clean(nodes[k].textContent))){ pick=nodes[k]; break; } }
  }
  if(!pick) return JSON.stringify({ ok:false, selectorCount:all.length });
  pick.setAttribute('data-dnx-cat-trigger','1');
  return JSON.stringify({
    ok:true,
    text:clean(pick.textContent).slice(0,40),
    cls:String(pick.className||'').slice(0,120),
    selectorCount:all.length
  });
})()`;

// ② 点击已标记的类目触发器（展开下拉浮层）
const CAT_OPEN_JS = `(function(){
${PAGE_HELPERS}
  const el=document.querySelector('[data-dnx-cat-trigger]');
  if(!el) return false;
  clickEl(el);
  return true;
})()`;

// ③ 读取当前下拉开合状态与各列选项（一级列 / 展开后的二级列）
const CAT_READ_JS = `(function(){
${PAGE_HELPERS}
  const p=catPanel();
  if(!p) return JSON.stringify({ panel:false, columns:[] });
  const cols=cascadeColumns();
  // 结构诊断：列出各候选列表容器与列数，便于京东改版时据实校准
  const roots=Array.from(document.querySelectorAll('.jmt-cascader-dropdown-lists,.jmt-dropdown-list')).filter(vis)
    .map(function(c){
      return { cls:String(c.className||'').slice(0,60), kids:c.children.length, uls:c.querySelectorAll('ul').length, opts:colOptions(c).length };
    });
  return JSON.stringify({
    panel:true,
    casc:!!p.querySelector('.jmt-cascader-dropdown-lists'),
    panelCls:String(p.className||'').slice(0,120),
    roots:roots,
    columns:cols.map(function(its,i){
      return {
        index:i,
        count:its.length,
        cls:String((its[0]&&its[0].el.parentElement&&its[0].el.parentElement.className)||'').slice(0,60),
        items:its.map(function(x){ return x.text; })
      };
    })
  });
})()`;

// ④ 悬停一级列第 idx 个选项（父级展开的第一步；仅 hover 不改变选中值）
// 注意：page.evaluate 传入字符串表达式时不会注入参数，故索引用模板拼接写入脚本
const catHoverL1Js = (idx) => `(function(){
${PAGE_HELPERS}
  const i=${Number(idx) || 0};
  const cols=cascadeColumns();
  const col=cols[0];
  if(!col) return JSON.stringify({ ok:false, reason:'no_column' });
  const opt=col[i];
  if(!opt) return JSON.stringify({ ok:false, reason:'no_option', size:col.length });
  hoverEl(opt.el);
  return JSON.stringify({ ok:true, text:opt.text });
})()`;

// ⑤ 点击一级列第 idx 个选项（父级展开的第二步：hover 后再 click 才会展开子列；
//    仅 click 会被当作「选中」并收起浮层——与行业榜单页生产采集脚本一致）
const catClickL1Js = (idx) => `(function(){
${PAGE_HELPERS}
  const i=${Number(idx) || 0};
  const cols=cascadeColumns();
  const col=cols[0];
  if(!col) return JSON.stringify({ ok:false, reason:'no_column' });
  const opt=col[i];
  if(!opt) return JSON.stringify({ ok:false, reason:'no_option', size:col.length });
  clickEl(opt.el);
  return JSON.stringify({ ok:true, text:opt.text });
})()`;

// ⑥ 悬停指定列（第 colIdx 列，0 = 一级）中文本等于 text 的选项 → 展开其下一级子列。
// 返回目标选项的视口中心坐标，供调用方用真实鼠标再移动一次（真实事件最稳）；
// 同时先派发合成 hover 事件兜底（部分场景 Playwright 鼠标被浮层遮挡判定干扰）。
// 关键：只 hover，不 click —— click 会被级联控件当作「选中」并收起浮层（会改变页面筛选）。
const catHoverColJs = (colIdx, text) => `(function(){
${PAGE_HELPERS}
  const ci=${Number(colIdx) || 0};
  const t=${JSON.stringify(String(text == null ? '' : text))};
  const cols=cascadeColumns();
  const col=cols[ci];
  if(!col) return JSON.stringify({ ok:false, reason:'no_column', cols:cols.length });
  let opt=null;
  for(let i=0;i<col.length;i++){ if(col[i].text===t){ opt=col[i]; break; } }
  if(!opt) return JSON.stringify({ ok:false, reason:'no_option', cols:cols.length, size:col.length });
  hoverEl(opt.el);
  const r=opt.el.getBoundingClientRect();
  return JSON.stringify({ ok:true, text:opt.text, x:Math.round(r.left+r.width/2), y:Math.round(r.top+r.height/2) });
})()`;

// ⑦ 读取类目下拉触发器当前显示值（= 当前选中的一级类目）
const CAT_TRIGGER_TEXT_JS = `(function(){
${PAGE_HELPERS}
  const el=document.querySelector('[data-dnx-cat-trigger]');
  if(!el) return JSON.stringify({ ok:false });
  return JSON.stringify({ ok:true, text:clean(el.textContent).slice(0,40) });
})()`;

// 页面特征诊断（无控件时用于区分「无权限」与「页面改版/加载慢」）
const PAGE_FEATURE_JS = `(function(){
  const b=String(document.body?document.body.innerText:'').replace(/\\s+/g,'');
  const hits=[];
  ${JSON.stringify(PERMISSION_HINT_KEYS)}.forEach(function(k){ if(b.indexOf(k)>=0) hits.push(k); });
  return JSON.stringify({
    url: location.href,
    title: document.title||'',
    bodyLen: b.length,
    permissionHits: hits,
    // 抽样浮层类名，辅助校准
    floatClasses: (function(){
      const out=[];
      const nodes=document.querySelectorAll('div[class*="drop"],div[class*="Drop"],div[class*="pop"],div[class*="Pop"],div[class*="option"],div[class*="Option"]');
      for(let i=0;i<nodes.length&&out.length<10;i++){
        const c=nodes[i].className&&nodes[i].className.toString?nodes[i].className.toString():'';
        if(c) out.push(c.slice(0,80));
      }
      return out;
    })()
  });
})()`;

// 登录态特征关键词（与 jdlogin.js LOGIN_CHECK_JS 同口径）：命中即视为登录表单页。
const LOGIN_HINT_KEYS = ['手机扫码安全登录', '密码登录', '短信登录', '账号登录', '安全登录'];

// 登录态特征读取（与 PAGE_FEATURE_JS 分离：登录判定的关键词与权限引导关键词不同，
// 混在一起会把「落到登录页」误判为「无行业数据权限」）
const LOGIN_FEATURE_JS = `(function(){
  const b=String(document.body?document.body.innerText:'').replace(/\\s+/g,'');
  const hits=[];
  ${JSON.stringify(LOGIN_HINT_KEYS)}.forEach(function(k){ if(b.indexOf(k)>=0) hits.push(k); });
  return JSON.stringify({
    url: location.href,
    title: document.title||'',
    bodyLen: b.length,
    loginHits: hits
  });
})()`;

// 登录态失效判定：落到 passport 域，或页面渲染为京东登录表单，均视为登录态失效。
// 关键：登录失效必须先于权限判定，且**不得**按 permission=false 写缓存，
// 否则前端会被告知「账号无行业数据权限」（误导用户联系客服开通权限），
// 实际只需重新扫码登录（见 memory：8.8.8.8 DNS 故障后 kaifa001 缓存被污染案例）。
async function detectLoginRequired(page, ctxLabel) {
  let url = '';
  try {
    url = page.url() || '';
  } catch (e) {
    /* 页面已关闭：按未登录处理由调用方兜底 */
  }
  if (/passport\.jd\.com|passport\.shop\.jd\.com/i.test(url)) {
    return { loginRequired: true, diag: { url, title: '', bodyLen: 0, loginHits: ['passport_url'] } };
  }
  const d = parseJson(await page.evaluate(LOGIN_FEATURE_JS).catch(() => '{}'), {});
  const title = String(d.title || '');
  if ((d.loginHits || []).length || /欢迎登录/.test(title)) {
    return {
      loginRequired: true,
      diag: {
        url: d.url || url,
        title,
        bodyLen: d.bodyLen || 0,
        loginHits: (d.loginHits || []).length ? d.loginHits : ['title'],
        stage: ctxLabel || '',
      },
    };
  }
  return { loginRequired: false };
}

// 登录态失效的统一错误文案（Go 侧据此与「无行业数据权限」区分展示）
export const LOGIN_REQUIRED_REASON = '京东登录态已失效，请重新扫码登录';

// 账号缓存文件路径（与 login-meta.json 同级，随 profile 目录隔离）
function categoriesPath(account) {
  return path.join(accountDir(account), 'categories.json');
}

// 读取缓存（带 TTL 判定）；未过期返回数据，否则返回 null
export function readCachedCategories(account) {
  try {
    const raw = JSON.parse(fs.readFileSync(categoriesPath(account), 'utf8'));
    const ttl = Number(cfg.categoryCacheTtlMs || 0);
    const at = Date.parse(raw.probedAt || '');
    if (ttl > 0 && at && Date.now() - at > ttl) return null;
    if (!raw || typeof raw !== 'object') return null;
    return raw;
  } catch (e) {
    return null;
  }
}

function writeCachedCategories(account, data) {
  try {
    fs.mkdirSync(accountDir(account), { recursive: true });
    fs.writeFileSync(categoriesPath(account), JSON.stringify(data, null, 2), 'utf8');
  } catch (e) {
    logWarn(`[category] 类目缓存写入失败 account=${account}: ${e.message}`);
  }
}

// 进程内枚举状态的权威存放（按账号）。
// 不把 session.enrich 作为唯一来源：探测过程中 ensureLiveContext 可能重建会话对象，
// 状态若只写在旧会话上会丢失，导致前端在枚举进行中读不到 running（只看到 none）。
const enrichStateMap = new Map();

function emptyEnrichState() {
  return {
    state: 'none',
    startedAt: '',
    finishedAt: '',
    permission: null,
    level1: [],
    level2: [],
    // 三级类目（品类级联完整遍历所得；无三级时为 0 项）
    level3: [],
    // 级联树（供前端弹窗直接级联选择；节点过多时省略，见 diag.treeOmitted）
    tree: null,
    diag: null,
    error: '',
    // 登录态失效标记（与「无行业数据权限」互斥）：前端据此提示「重新扫码登录」，
    // Go 侧据此不把该状态当作 permission=false 阻断绑定
    loginRequired: false,
    source: '',
  };
}

// 取得（并初始化）某账号的进程内状态对象
function enrichStateRef(account) {
  const key = String(account || '').trim();
  let st = enrichStateMap.get(key);
  if (!st) {
    st = emptyEnrichState();
    enrichStateMap.set(key, st);
  }
  return st;
}

// 读取当前枚举状态：进程内状态 → 磁盘缓存（跨重启兜底）→ 空态
export function getEnrichState(account) {
  const key = String(account || '').trim();
  const live = enrichStateMap.get(key);
  if (live && live.state !== 'none') return live;
  const cached = readCachedCategories(key);
  if (cached) {
    return {
      state: 'done',
      startedAt: cached.probedAt || '',
      finishedAt: cached.probedAt || '',
      permission: !!cached.permission,
      level1: cached.level1 || [],
      level2: cached.level2 || [],
      level3: cached.level3 || [],
      tree: cached.tree || null,
      diag: cached.diag || null,
      error: '',
      loginRequired: false,
      source: 'cache',
    };
  }
  return live || emptyEnrichState();
}

// 页面 JSON 解析（脚本往返统一 JSON 字符串，解析失败按空值处理）
function parseJson(raw, fallback) {
  try {
    const v = JSON.parse(raw);
    return v === null || v === undefined ? fallback : v;
  } catch (e) {
    return fallback;
  }
}

// 读取页面诊断特征（无控件/无选项时用于区分无权限与页面改版）
async function readPageFeature(page) {
  return parseJson(await page.evaluate(PAGE_FEATURE_JS).catch(() => '{}'), {});
}

// 待渲染等待：最多等 waitMs，直到类目下拉触发器定位成功或超时
async function waitForCategoryTrigger(page, waitMs) {
  const deadline = Date.now() + waitMs;
  let last = { ok: false };
  for (;;) {
    last = parseJson(await page.evaluate(CAT_PREPARE_JS).catch(() => '{}'), { ok: false });
    if (last && last.ok) return last;
    if (Date.now() >= deadline) return last || { ok: false };
    await sleep(1000);
  }
}

// 展开下拉并等待选项渲染：返回最近一次 read 结果（panel 为 false 表示未展开）
async function openCategoryPanel(page, settleMs) {
  const deadline = Date.now() + Math.max(6000, settleMs * 3);
  await page.evaluate(CAT_OPEN_JS).catch(() => false);
  let last = { panel: false, columns: [] };
  for (;;) {
    await sleep(settleMs);
    last = parseJson(await page.evaluate(CAT_READ_JS).catch(() => '{}'), { panel: false, columns: [] });
    if (last && last.panel && (last.columns || []).length) return last;
    if (Date.now() >= deadline) return last || { panel: false, columns: [] };
    // 未展开时补点一次（浮层可能被首次点击的聚焦动作吞掉）
    await page.evaluate(CAT_OPEN_JS).catch(() => false);
  }
}

// 面板状态读取（CAT_READ_JS 往返统一 JSON 字符串）
async function readPanelState(page) {
  return parseJson(await page.evaluate(CAT_READ_JS).catch(() => '{}'), { panel: false, columns: [] });
}

// 选项文本去重：同一文本会因嵌套容器（li 套 dropdown-option）在列内重复出现，必须去重
function dedupeTexts(items) {
  const out = [];
  const seen = new Set();
  for (const raw of items || []) {
    const t = String(raw == null ? '' : raw);
    if (!t || seen.has(t)) continue;
    seen.add(t);
    out.push(t);
  }
  return out;
}

// 确保面板处于展开态（已收起时补点一次触发器）
async function ensurePanelOpen(page, settleMs) {
  let st = await readPanelState(page);
  if (st && st.panel && (st.columns || []).length) return st;
  await page.evaluate(CAT_OPEN_JS).catch(() => false);
  await sleep(Math.max(300, settleMs));
  st = await readPanelState(page);
  return st || { panel: false, columns: [] };
}

// 等待第 colIdx 列渲染出现：hover 展开子列为异步渲染，需轮询到出现或超时。
// 返回值 ok=false 表示「面板/该列未渲染」——调用方据此判定为交互/渲染问题，
// 不得当作「该层级确实无子项」（避免慢渲染被误判成无级联）。
async function readColumnSoon(page, colIdx, waitMs) {
  const deadline = Date.now() + Math.max(300, waitMs);
  let last = await readPanelState(page);
  for (;;) {
    const cols = (last && last.columns) || [];
    if (last && last.panel && cols[colIdx]) {
      return { ok: true, state: last, items: cols[colIdx].items || [] };
    }
    if (Date.now() >= deadline) {
      return { ok: false, state: last, reason: last && last.panel ? 'no_column' : 'no_panel' };
    }
    await sleep(150);
  }
}

// 悬停第 colIdx 列中文本等于 text 的选项（真实鼠标移动 + 合成 hover 双保险）。
// 只 hover 不 click：click 会被级联控件当作「选中」并收起浮层（会改变页面筛选）。
async function hoverColumnOption(page, colIdx, text) {
  const hit = parseJson(await page.evaluate(catHoverColJs(colIdx, text)).catch(() => '{}'), {
    ok: false,
    reason: 'evaluate_fail',
  });
  if (!hit || !hit.ok) return hit || { ok: false, reason: 'no_option' };
  try {
    // 真实鼠标移动派发可信事件，级联展开最稳（合成事件已在上一步兜底派发）
    await page.mouse.move(hit.x, hit.y, { steps: 3 });
  } catch (e) {
    /* 鼠标移动失败时保留合成事件效果，不中断遍历 */
  }
  return hit;
}

// 级联树节点上限：总节点超过该值则不返回 tree（只返回 levels），避免缓存/透传体积过大
const TREE_MAX_NODES = 5000;

// 由三级扁平列表构建级联树 [{name, children:[{name, children:[{name}]}]}]
function buildCategoryTree(level1, level2, level3) {
  if (level1.length + level2.length + level3.length > TREE_MAX_NODES) {
    return { tree: null, omitted: true };
  }
  const l2By = new Map();
  for (const x of level2) {
    const k = x.parentName || '';
    if (!l2By.has(k)) l2By.set(k, []);
    l2By.get(k).push(x.name);
  }
  const l3By = new Map();
  for (const x of level3) {
    const k = x.parentName || '';
    if (!l3By.has(k)) l3By.set(k, []);
    l3By.get(k).push(x.name);
  }
  const tree = level1.map((l1) => ({
    name: l1.name,
    children: (l2By.get(l1.name) || []).map((l2) => ({
      name: l2,
      children: (l3By.get(l2) || []).map((l3) => ({ name: l3 })),
    })),
  }));
  return { tree, omitted: false };
}

// 使面板处于展开态，且当前选中的一级类目已切换为目标项，返回最新一次读取结果。
// 实测口径（商智 jmt 类目下拉）：点击某个一级项会「选中它并收起浮层」，
// 重新展开后第二列即该项的子类目——与行业榜单页生产采集脚本的交互一致。
// 仅用于回退路径（非标准级联的自绘面板）：标准级联页一律走 hover 遍历，不选中任何值。
async function focusLevel1(page, idx, name, settleMs) {
  let state = await openCategoryPanel(page, settleMs);
  for (let attempt = 0; attempt < 2; attempt++) {
    const trig = parseJson(await page.evaluate(CAT_TRIGGER_TEXT_JS).catch(() => '{}'), { ok: false });
    if (trig && trig.ok && trig.text === name && (state.columns || []).length >= 2) return state;
    await page.evaluate(catHoverL1Js(idx)).catch(() => false);
    await sleep(400);
    await page.evaluate(catClickL1Js(idx)).catch(() => false);
    await sleep(settleMs);
    state = await openCategoryPanel(page, settleMs);
  }
  return state;
}

// 完整级联遍历（行业大盘页标准级联）：hover 一级 → 读第二列（二级）；
// hover 二级 → 读第三列（三级）。全程只 hover 不选中；各级均有上限与总超时保护。
async function traverseCascade(page, level1, o) {
  const { settle, hoverSettle, deadline, maxL1, maxL2, maxL3 } = o;
  // 子列渲染等待：hover 后给 3 倍 hover 间隔（下限 1.2s），避免慢渲染误判为无子项
  const colWait = Math.max(1200, hoverSettle * 3);
  const level2 = [];
  const level3 = [];
  const trace = []; // 逐项展开留痕（诊断用：定位选择器/交互问题时据实校准）
  const childCounts = []; // 每个一级下的二级数
  const childCountsL3 = []; // 每个二级下的三级数
  const flags = { truncatedL1: false, truncatedL2: false, truncatedL3: false, timedOut: false, earlyExit: false };
  let emptyStreak = 0; // 连续「成功读取第二列但无子项」的一级数（仅用于判定真无级联）
  let lastState = { panel: false, columns: [] };
  let stop = false;
  const l1Limit = Math.min(level1.length, maxL1);
  if (level1.length > l1Limit) flags.truncatedL1 = true;

  for (let i = 0; i < l1Limit && !stop; i++) {
    if (Date.now() > deadline) {
      flags.timedOut = true;
      break;
    }
    const l1name = level1[i].name;
    const rec = { i, name: l1name };
    // hover 一级项（面板可能已被刷新收起 → 重新展开后重试一次）
    let hov = await hoverColumnOption(page, 0, l1name);
    if (!hov.ok) {
      await ensurePanelOpen(page, settle);
      hov = await hoverColumnOption(page, 0, l1name);
    }
    rec.hover1 = hov.ok ? 'ok' : hov.reason || 'fail';
    await sleep(hoverSettle);
    const r2 = await readColumnSoon(page, 1, colWait);
    if (r2.state) lastState = r2.state;
    rec.cols = ((r2.state || {}).columns || []).length;
    if (!r2.ok) {
      rec.path = 'no_col2';
      rec.reason = r2.reason;
      trace.push(rec);
      childCounts.push({ name: l1name, count: 0, read: false });
      continue;
    }
    const l2names = dedupeTexts(r2.items).filter((t) => t !== l1name);
    rec.col2 = (r2.items || []).length;
    rec.fresh = l2names.length;
    trace.push(rec);
    childCounts.push({ name: l1name, count: l2names.length, read: true });
    if (!l2names.length) {
      emptyStreak++;
      // 真无级联判定（收紧）：一级列已读完，且连续 3 个一级项**成功读取第二列后仍无子项**
      // 才提前结束；读取失败（面板/列未渲染）不计入，避免慢渲染被误判。
      if (emptyStreak >= 3 && level2.length === 0) {
        flags.earlyExit = true;
        break;
      }
      continue;
    }
    emptyStreak = 0;

    // 本一级分支内「结构性无第三列」连续计数（提速短路用，见二级遍历）：
    // 面板本身没有第三列元素时反复重挂重试纯属浪费（实测两列行业 92s → ~50s）
    let col3Streak = 0;

    for (let j = 0; j < l2names.length; j++) {
      if (level2.length >= maxL2) {
        flags.truncatedL2 = true;
        stop = true;
        break;
      }
      if (level3.length >= maxL3) {
        flags.truncatedL3 = true;
        stop = true;
        break;
      }
      if (Date.now() > deadline) {
        flags.timedOut = true;
        stop = true;
        break;
      }
      const l2name = l2names[j];
      level2.push({ id: '', name: l2name, parentName: l1name });
      // hover 二级项取第三列（三级）
      let h2 = await hoverColumnOption(page, 1, l2name);
      let r3 = { ok: false, reason: 'hover_fail' };
      if (h2.ok) {
        await sleep(hoverSettle);
        r3 = await readColumnSoon(page, 2, colWait);
      }
      // 结构性「无第三列」= hover 成功但面板没有第三列元素（区别于 hover 丢失/面板收起）
      const structuralNoCol3 = !r3.ok && h2.ok && r3.reason === 'no_column';
      // 第二列可能已重渲染丢失（面板刷新）→ 重挂「一级 → 二级」路径后重试一次；
      // 但已连续确认结构性无第三列时跳过该重试（纯浪费，约占单项耗时一半）。
      // 一旦某次读到第三列立即清零计数并恢复完整重试，确保真实三级不遗漏。
      if (!h2.ok || !r3.ok) {
        if (structuralNoCol3 && col3Streak >= 2) {
          // 跳过重试：该分支确认为两列结构
        } else {
          const st2 = await ensurePanelOpen(page, settle);
          if (st2) lastState = st2;
          if (st2 && st2.panel) {
            await hoverColumnOption(page, 0, l1name);
            await sleep(hoverSettle);
            const rr = await readColumnSoon(page, 1, colWait);
            if (rr.ok && (rr.items || []).some((t) => t === l2name)) {
              const h2b = await hoverColumnOption(page, 1, l2name);
              if (h2b.ok) {
                await sleep(hoverSettle);
                r3 = await readColumnSoon(page, 2, colWait);
              }
            }
          }
        }
      }
      if (r3.ok) col3Streak = 0;
      else if (structuralNoCol3) col3Streak++;
      const l3names = r3.ok ? dedupeTexts(r3.items).filter((t) => t !== l2name) : [];
      childCountsL3.push({
        parent: `${l1name}>${l2name}`,
        count: l3names.length,
        read: !!r3.ok,
        reason: r3.ok ? '' : r3.reason || '',
      });
      for (const l3name of l3names) {
        if (level3.length >= maxL3) {
          flags.truncatedL3 = true;
          stop = true;
          break;
        }
        level3.push({ id: '', name: l3name, parentName: l2name });
      }
    }
  }

  return { level2, level3, trace, childCounts, childCountsL3, lastState, flags };
}

// 回退遍历（行业榜单页自绘面板 / 非标准级联）：点击一级项后取两列（一级 / 二级），无三级。
async function traverseLegacy(page, level1, o) {
  const { settle, deadline, maxL1 } = o;
  const level2 = [];
  const trace = [];
  const childCounts = [];
  const flags = { truncatedL1: false, timedOut: false, earlyExit: false };
  let emptyStreak = 0;
  let lastState = { panel: false, columns: [] };
  const l1Limit = Math.min(level1.length, maxL1);
  if (level1.length > l1Limit) flags.truncatedL1 = true;

  for (let i = 0; i < l1Limit; i++) {
    if (Date.now() > deadline) {
      flags.timedOut = true;
      break;
    }
    const rec = { i, name: level1[i].name };
    // 展开面板并把当前选中一级项切到目标项，第二列即该一级下的二级类目
    const state = await focusLevel1(page, i, level1[i].name, settle);
    if (state) lastState = state;
    rec.cols = ((state || {}).columns || []).length;
    if (!state || !state.panel || !rec.cols) {
      rec.path = 'no_panel';
      trace.push(rec);
      childCounts.push({ name: level1[i].name, count: 0, read: false });
      continue;
    }
    const childItems = (state.columns || [])[1] ? state.columns[1].items || [] : [];
    const fresh = dedupeTexts(childItems)
      .filter((t) => t !== level1[i].name)
      .map((name) => ({ id: '', name, parentName: level1[i].name }));
    const readOk = (state.columns || []).length >= 2;
    rec.col1 = childItems.length;
    rec.fresh = fresh.length;
    trace.push(rec);
    childCounts.push({ name: level1[i].name, count: fresh.length, read: readOk });
    if (!fresh.length) {
      // 收紧提前结束口径：仅「第二列已成功读取」时才计入「无级联」连续计数
      if (readOk) emptyStreak++;
      if (emptyStreak >= 3 && level2.length === 0) {
        flags.earlyExit = true;
        break;
      }
    } else {
      emptyStreak = 0;
      level2.push(...fresh);
    }
  }

  return { level2, level3: [], trace, childCounts, childCountsL3: [], lastState, flags };
}

// 枚举单个页面上的类目下拉，统一返回
// { permission, loginRequired, level1, level2, level3, tree, diag, reason }。
// mode='cascade'：标准级联页（行业大盘），hover 完整遍历到三级；
// mode='legacy' ：回退页（行业榜单），点击式取两列（level3 恒为空）。
async function enumerateCategoriesOnPage(page, mode) {
  const t0 = Date.now();
  const settle = Number(cfg.categoryProbeStepSettleMs || 800);
  const hoverSettle = Number(cfg.categoryProbeHoverSettleMs || 400);
  const deadline = Date.now() + Number(cfg.categoryProbeTimeoutMs || 900000);
  const fail = (permission, diag, reason, failure) => ({
    permission,
    loginRequired: false,
    level1: [],
    level2: [],
    level3: [],
    tree: null,
    diag,
    reason,
    failure,
  });

  // ① 定位类目下拉触发器（商智新版异步渲染较慢，最多等 categoryProbeWaitMs）
  const trigger = await waitForCategoryTrigger(page, Number(cfg.categoryProbeWaitMs || 10000));
  if (!trigger || !trigger.ok) {
    // 先排除登录态失效：页面落在登录表单时控件必然缺失，不能判成「无行业数据权限」
    const login = await detectLoginRequired(page, 'trigger');
    if (login.loginRequired) {
      return {
        ...fail(null, login.diag, LOGIN_REQUIRED_REASON, 'login_required'),
        loginRequired: true,
      };
    }
    const d = await readPageFeature(page);
    const hinted = (d.permissionHits || []).length > 0;
    return fail(
      false,
      { ...d, mode },
      hinted
        ? `账号无行业数据权限（页面命中「${(d.permissionHits || []).join('/')}」引导文案）`
        : `未找到类目下拉控件，疑似页面改版或加载超时（bodyLen=${d.bodyLen || 0}）`,
      'no_trigger',
    );
  }
  logInfo(
    `[category] 已定位类目下拉触发器「${trigger.text}」（.jmt-selector 共 ${trigger.selectorCount} 个，页面模式=${mode}）`,
  );

  // ② 展开下拉，读取一级类目列
  const state = await openCategoryPanel(page, settle);
  if (!state.panel || !(state.columns || []).length) {
    const login = await detectLoginRequired(page, 'panel');
    if (login.loginRequired) {
      return { ...fail(null, login.diag, LOGIN_REQUIRED_REASON, 'login_required'), loginRequired: true };
    }
    const d = await readPageFeature(page);
    const hinted = (d.permissionHits || []).length > 0;
    return fail(
      false,
      { ...d, trigger: trigger.text, selectorCount: trigger.selectorCount, mode },
      hinted
        ? `账号无行业数据权限（页面命中「${(d.permissionHits || []).join('/')}」引导文案）`
        : '类目下拉未能展开或未渲染出选项，疑似无权限或页面改版',
      'no_panel',
    );
  }
  const level1 = dedupeTexts((state.columns[0] || {}).items).map((name) => ({ id: '', name }));
  if (!level1.length) {
    const d = await readPageFeature(page);
    return fail(
      false,
      { ...d, trigger: trigger.text, panelCls: state.panelCls || '', mode },
      '类目下拉已展开但未读取到一级类目',
      'no_level1',
    );
  }
  const cascader = !!state.casc;
  logInfo(
    `[category] 一级类目 ${level1.length} 项（级联=${cascader ? '是' : '否'}，面板 ${state.panelCls || '-'}）`,
  );

  // ③ 逐级遍历（cascade：hover 完整遍历到三级；legacy：点击式两列）
  const o = {
    settle,
    hoverSettle,
    deadline,
    maxL1: Number(cfg.categoryProbeMaxLevel1 || 60),
    maxL2: Number(cfg.categoryProbeMaxLevel2 || 300),
    maxL3: Number(cfg.categoryProbeMaxLevel3 || 3000),
  };
  const t = mode === 'legacy' ? await traverseLegacy(page, level1, o) : await traverseCascade(page, level1, o);
  const { tree, omitted } = buildCategoryTree(level1, t.level2, t.level3);
  const elapsedMs = Date.now() - t0;

  // 回退页保护（2026-09-23 实测）：行业榜单页的类目控件在部分身份/权限下根本不渲染，
  // 此时兜底触发器会命中同页的「经营模式」筛选器（全部/自营/POP）→ 一级有值、
  // 二级全空、且控件不是级联。该结果按 permission=true 落库会污染前端类目选项
  // （线上现存 categories.json 即为此类脏数据），故回退路径下判为未命中类目控件。
  if (mode === 'legacy' && level1.length && t.level2.length === 0 && !cascader) {
    return fail(
      false,
      {
        mode,
        level1Count: level1.length,
        level2Count: 0,
        cascader,
        trigger: trigger.text,
        childCounts: t.childCounts,
        trace: t.trace,
        elapsedMs,
      },
      '回退页未命中类目级联控件（下拉无二级类目，疑似命中同页非类目筛选器），请以行业大盘页探测为准',
      'no_cascade',
    );
  }

  return {
    permission: true,
    loginRequired: false,
    level1,
    level2: t.level2,
    level3: t.level3,
    tree,
    diag: {
      mode,
      level1Count: level1.length,
      level2Count: t.level2.length,
      level3Count: t.level3.length,
      cascader,
      trigger: trigger.text,
      panelCls: (t.lastState && t.lastState.panelCls) || '',
      // 每个一级类目下的二级数量 / 每个二级类目下的三级数量（判定行业/细分行业口径）
      childCounts: t.childCounts,
      childCountsL3: t.childCountsL3,
      // 逐项展开留痕
      trace: t.trace,
      // 列结构快照（容器类名/子节点数/选项数），用于京东改版时校准选择器
      roots: (t.lastState && t.lastState.roots) || [],
      hoverSettleMs: hoverSettle,
      elapsedMs,
      treeOmitted: omitted,
      ...t.flags,
    },
    reason: '',
    failure: '',
  };
}

// 枚举单页并记录耗时日志（供主入口按优先级调用）
async function enumeratePageWithLog(page, url, mode) {
  logInfo(`[category] 打开探测页(${mode}) ${url}`);
  await page
    .goto(url, { waitUntil: 'domcontentloaded', timeout: 60000 })
    .catch((e) => logWarn(`[category] 探测页加载异常(${mode}): ${e.message}`));
  // 等页面稳定后再判登录态：goto 后可能仍在跳转（落到 passport 需要时间），
  // 立即取 page.url() 会拿到中间态而漏判（2026-09 实测漏判案例）。
  await sleep(Number(cfg.visitSettleMs || 1500));
  const loginCheck = await detectLoginRequired(page, 'entry');
  if (loginCheck.loginRequired) {
    return { loginRequired: true, diag: loginCheck.diag, reason: LOGIN_REQUIRED_REASON };
  }
  const started = Date.now();
  const r = await enumerateCategoriesOnPage(page, mode);
  r.diag = { ...(r.diag || {}), url, elapsedMs: r.diag && r.diag.elapsedMs != null ? r.diag.elapsedMs : Date.now() - started };
  return r;
}

// 执行类目枚举（主入口）：唤醒登录 context → 打开探测页 → 逐级遍历 → 写会话与缓存。
// 探测页优先级：行业大盘页（标准级联，完整三级遍历）→ 失败回退行业榜单页（两列）。
export async function probeIndustryCategories(account, opts = {}) {
  const key = String(account || '').trim();
  if (!key) throw new Error('缺少账号标识 account');
  // 状态先写入进程内 map：ensureLiveContext 可能重建会话对象，状态不能只挂在会话上
  const st = enrichStateRef(key);
  Object.assign(st, {
    state: 'running',
    startedAt: new Date().toISOString(),
    finishedAt: '',
    permission: null,
    level1: [],
    level2: [],
    level3: [],
    tree: null,
    diag: null,
    error: '',
    loginRequired: false,
    source: 'live',
  });
  // 登录态失效的统一收尾（状态置 failed 且**不写缓存**：登录失效 ≠ 无行业数据权限）
  const failLogin = (diag) => {
    Object.assign(st, {
      state: 'failed',
      finishedAt: new Date().toISOString(),
      permission: null,
      level1: [],
      level2: [],
      level3: [],
      tree: null,
      diag: diag || null,
      error: LOGIN_REQUIRED_REASON,
      loginRequired: true,
      source: 'live',
    });
    logWarn(`[category] 登录态失效，跳过类目枚举 account=${key}（不写缓存）`);
  };
  logInfo(`[category] 开始枚举类目（完整三级遍历）account=${key}`);
  let page = null;
  try {
    await ensureLiveContext(key);
    const live = getSession(key);
    if (!live || !live.ctx) throw new Error('浏览器会话不可用');
    page = await live.ctx.newPage();

    // 探测页顺序：① 行业大盘（标准级联，可遍历三级）② 行业榜单（回退，两列）
    const targets = [
      { url: cfg.jdszIndustrySummaryUrl, mode: 'cascade' },
      { url: cfg.jdszIndustryTop, mode: 'legacy' },
    ].filter((t) => !!t.url);

    const attempts = [];
    let result = null;
    let usedUrl = '';
    for (let i = 0; i < targets.length; i++) {
      const target = targets[i];
      const r = await enumeratePageWithLog(page, target.url, target.mode);
      if (r.loginRequired) {
        failLogin(r.diag);
        throw new Error(LOGIN_REQUIRED_REASON);
      }
      attempts.push({
        url: target.url,
        mode: target.mode,
        permission: !!r.permission,
        failure: r.failure || '',
        reason: r.reason || '',
        level1: (r.level1 || []).length,
        level2: (r.level2 || []).length,
        level3: (r.level3 || []).length,
      });
      result = r;
      usedUrl = target.url;
      if (r.permission) break;
      // 控件缺失/展开失败 → 记录后按顺序回退下一个探测页（登录态已在上面排除）
      logWarn(`[category] 探测页(${target.mode})未取得类目：${r.reason}${i + 1 < targets.length ? ' → 回退下一个探测页' : ''}`);
    }
    if (!result) throw new Error('无可用类目探测页');

    const data = {
      probedAt: new Date().toISOString(),
      url: usedUrl,
      permission: !!result.permission,
      level1: result.level1 || [],
      level2: result.level2 || [],
      level3: result.level3 || [],
      tree: result.tree || null,
      reason: result.reason || '',
      diag: { ...(result.diag || {}), url: usedUrl, attempts },
    };
    writeCachedCategories(key, data);
    Object.assign(st, {
      state: 'done',
      finishedAt: data.probedAt,
      permission: data.permission,
      level1: data.level1,
      level2: data.level2,
      level3: data.level3,
      tree: data.tree,
      diag: data.diag,
      error: data.reason || '',
      loginRequired: false,
      source: 'live',
    });
    if (data.permission) {
      logSuccess(
        `[category] 类目枚举完成 account=${key} 一级 ${data.level1.length} 项 / 二级 ${data.level2.length} 项 / 三级 ${data.level3.length} 项` +
          `（耗时 ${Math.round(Number((data.diag || {}).elapsedMs || 0) / 1000)}s，探测页 ${usedUrl}）`,
      );
    } else {
      logWarn(`[category] 类目枚举未通过 account=${key}: ${data.reason}`);
    }
    return data;
  } catch (e) {
    Object.assign(st, {
      state: 'failed',
      finishedAt: new Date().toISOString(),
      error: e.message,
      loginRequired: e.message === LOGIN_REQUIRED_REASON,
      source: 'live',
    });
    logError(`[category] 类目枚举失败 account=${key}: ${e.message}`);
    throw e;
  } finally {
    if (page && !page.isClosed()) await page.close().catch(() => {});
  }
}

// 各账号枚举单飞行锁（避免同一账号并发重复遍历）
const enrichBusyMap = new Map();

// 异步发起枚举（供 server.js 的「异步受理 + 轮询」模式使用；立即返回）
export function startEnrich(account, opts = {}) {
  const key = String(account || '').trim();
  if (!key) throw new Error('缺少账号标识 account');
  // 非强制刷新时，命中未过期缓存直接完成
  if (!opts.force) {
    const cached = readCachedCategories(key);
    if (cached) {
      Object.assign(enrichStateRef(key), {
        state: 'done',
        startedAt: cached.probedAt || '',
        finishedAt: cached.probedAt || '',
        permission: !!cached.permission,
        level1: cached.level1 || [],
        level2: cached.level2 || [],
        level3: cached.level3 || [],
        tree: cached.tree || null,
        diag: cached.diag || null,
        error: cached.reason || '',
        loginRequired: false,
        source: 'cache',
      });
      return { accepted: true, cached: true };
    }
  }
  if (enrichBusyMap.get(key)) return { accepted: true, busy: true };
  enrichBusyMap.set(key, true);
  probeIndustryCategories(key, opts)
    .catch((e) => logError(`[category] 异步枚举失败 account=${key}: ${e.message}`))
    .finally(() => enrichBusyMap.delete(key));
  return { accepted: true };
}