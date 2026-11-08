// =====================================================================
// vc_pages.js 自营（供应商）采集模式页面路由
// ---------------------------------------------------------------------
// 背景（2026-09-23 实测，账号「洵璐」自营供应商）：
//   1. 供应商身份下「商家榜单」「商品榜单」独立页无菜单：访问
//      industry-shop-rank-temp.html / industry-product-rank-temp.html 直接 302 到
//      /szweb/view/noAuth/noIdentityPage.html（「当前身份下暂无此菜单」）——故这两页
//      改为平替访问「行业榜单」页（industry-top.html）并点击对应标签：
//        「商家榜单」→ 点「店铺榜」标签；「商品榜单」→ 点「商品榜」标签，
//      仍按结构化直采上报（sourceType 由流程组页面声明为 shop-rank / product-rank），
//      不再上报 skipped；
//   2. 「行业榜单」页（industry-top.html）供应商版与 POP 版结构不同：
//      类目筛选 label 为「品类」，控件是 tag 式多选 jmt-multi-selector（无 .jmt-selector）；
//      页内标签页为 品牌榜/店铺榜/商品榜/热销排名/流量排名；进页有「全站智能推广」
//      促销弹窗盖屏；品牌榜含「全部品牌」兜底聚合行；
//   3. 因此本模块为 POP 流程组页面提供「VC 覆盖」：不改流程组定义、不建两套流程，
//      仅在采集账号为自营时替换 URL / 结构化脚本 / 采集模式，或标记跳过。
//   4. 三个结构化脚本（行业榜单三标签 / 店铺榜 / 商品榜）共用助手段与公共前置段，
//      不做三份复制：VC_TOP_HELPERS（助手）+ VC_TOP_PRECONDITION（品类校验）+
//      VC_TOP_CATCH（VC_PROBE 异常兜底）。
// =====================================================================

export const VC_INDUSTRY_TOP_URL = 'https://jdsz.jd.com/szweb/view/industry/industry-top.html';
// 以下两页为 POP 版独立榜单页地址；自营身份无菜单（302 到 noIdentityPage），仅作对照保留
export const VC_SHOP_RANK_URL = 'https://jdsz.jd.com/szweb/view/industry/industry-shop-rank-temp.html';
export const VC_PRODUCT_RANK_URL = 'https://jdsz.jd.com/szweb/view/industry/industry-product-rank-temp.html';

// ── 共享助手段（三个脚本共用，避免复制三份）────────────────────────────
// 含：kw 占位符、steps/log/sleep、可见性判定与点击派发、促销弹窗关闭、
//     「品类」控件读取（标签/路径）、可见表格与数据行、排名单元格解析、
//     标签页切换、分页 20 条、慢滚动、信息行/品牌行提取、品牌表头识别。
const VC_TOP_HELPERS = `
  const kw = {{subIndustry}};
  const steps = [];
  const log = (step, ok, detail) => { steps.push({ step, ok, detail: String(detail || '').slice(0, 200) }); };
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const clean = (s) => (s || '').replace(/\\s+/g, ' ').trim();
  function visible(el){
    if (!el || el.nodeType !== 1) return false;
    const r = el.getBoundingClientRect();
    if (!r || (r.width <= 0 && r.height <= 0)) return false;
    const st = getComputedStyle(el);
    return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0;
  }
  function dispatchClick(el){
    const r = el.getBoundingClientRect();
    const o = { bubbles: true, cancelable: true, view: window, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2 };
    el.dispatchEvent(new MouseEvent('mouseover', o));
    el.dispatchEvent(new MouseEvent('mousemove', o));
    el.dispatchEvent(new MouseEvent('mousedown', o));
    el.dispatchEvent(new MouseEvent('mouseup', o));
    el.dispatchEvent(new MouseEvent('click', o));
  }
  // 促销弹窗（全站智能推广）盖屏：先关闭，否则筛选控件无法交互
  async function closePromo(){
    for (let i = 0; i < 3; i++) {
      const modals = Array.from(document.querySelectorAll('.win-notice-modal,[class*="notice-modal"],.jd-modal')).filter(visible);
      if (!modals.length) return;
      let closed = false;
      for (const m of modals) {
        const btn = Array.from(m.querySelectorAll('button,[class*="close"],[aria-label*="close"],[aria-label*="lose"]')).filter(visible)[0];
        if (btn) { dispatchClick(btn); closed = true; break; }
      }
      if (!closed) break;
      await sleep(900);
    }
  }
  // 「品类」筛选控件（供应商版为 jmt-multi-selector；POP 版为 .jmt-selector，此处兼容两者）
  function catItem(){
    for (const it of Array.from(document.querySelectorAll('.jmt--form-item'))) {
      const lab = it.querySelector('.jmt--form-item-label-wrapper') || it;
      const t = clean(lab.textContent);
      if (t.indexOf('品类') >= 0 || t.indexOf('类目') >= 0) return it;
    }
    return null;
  }
  function catTags(){
    const it = catItem();
    if (!it) return [];
    const out = [];
    Array.from(it.querySelectorAll('.jmt-tag-v2-tag-span')).forEach((t) => {
      const v = clean(t.textContent);
      if (v && out.indexOf(v) < 0) out.push(v);
    });
    return out;
  }
  function catPath(){
    const it = catItem();
    if (!it) return '';
    const s = Array.from(it.querySelectorAll('.jmt-selector')).filter(visible)[0];
    if (s) { const t = clean(s.textContent); if (t) return t; }
    return catTags().join(' > ');
  }
  function visibleTables(){ return Array.prototype.filter.call(document.querySelectorAll('table'), (el) => el && el.offsetParent !== null); }
  function dataTable(){
    const tbls = visibleTables();
    if (tbls.length < 2) return null;
    return tbls[1];
  }
  function visibleRows(){
    const tbl = dataTable();
    if (!tbl) return [];
    return Array.from(tbl.querySelectorAll('tr')).filter((tr) => {
      if (!tr.cells || tr.cells.length < 9) return false;
      return clean(tr.cells[0].textContent).indexOf('排名') < 0;
    });
  }
  // 「排名」单元格 → {名次, 较上期趋势}（与 POP 版同口径：名次与趋势同列，需剥离趋势节点）
  function readRankCell(cell){
    let rank = '';
    const badge = cell.querySelector('img.jmt-rank-img');
    if (badge) rank = clean(badge.getAttribute('alt')).replace(/[^0-9]/g, '');
    if (!rank) {
      const rd = cell.querySelector('div.jmt-rank') || cell;
      let txt = '';
      try {
        const clone = rd.cloneNode(true);
        Array.from(clone.querySelectorAll('[class*="secondary-content"], svg, img')).forEach((n) => n.parentNode && n.parentNode.removeChild(n));
        txt = clean(clone.textContent);
      } catch (e) { txt = clean(rd.textContent); }
      const m = txt.match(/[0-9]+/);
      rank = m ? m[0] : '';
    }
    let dir = '';
    for (const sv of Array.from(cell.querySelectorAll('svg'))) {
      const c = getComputedStyle(sv).color || '';
      if (c.indexOf('243') >= 0 && c.indexOf('59') >= 0 && c.indexOf('80') >= 0) { dir = 'up'; break; }
      if (c.indexOf('51') >= 0 && c.indexOf('186') >= 0 && c.indexOf('153') >= 0) { dir = 'down'; break; }
    }
    const sec = cell.querySelector('[class*="secondary-content"]');
    const secText = clean(sec && sec.textContent);
    let trend = '';
    if (secText === '持平' || secText === '新入榜') trend = secText;
    else if (dir === 'up') trend = '上升' + (secText || '') + '位';
    else if (dir === 'down') trend = '下降' + (secText || '') + '位';
    else if (secText) trend = secText;
    return { rank, trend };
  }
  async function selectTab(name){
    const tab = Array.from(document.querySelectorAll('[role="tab"]')).find((el) => visible(el) && clean(el.textContent) === name);
    if (!tab) return false;
    dispatchClick(tab);
    await sleep(3600);
    return true;
  }
  // 分页条数切「20 条/页」（供应商版为 jd-select 样式；未命中时按默认条数采集）
  async function setPageSize20(){
    for (const pb of Array.from(document.querySelectorAll('.jd-select-selector,[class*="select-selector"],[class*="jmt-select"]')).filter(visible)) {
      if (clean(pb.textContent).indexOf('条/页') < 0) continue;
      dispatchClick(pb);
      await sleep(700);
      const opt20 = Array.from(document.querySelectorAll('.jd-select-item-option,[class*="select-item"],[class*="dropdown-option"],li'))
        .filter(visible)
        .find((el) => /^20\\s*条\\/页$/.test(clean(el.textContent)));
      if (opt20) { dispatchClick(opt20); await sleep(2600); return true; }
      break;
    }
    return false;
  }
  async function slowScrollAll(){
    const h = () => (document.body.scrollHeight || document.documentElement.scrollHeight || 0);
    let guard = 0;
    while (guard < 60 && (window.scrollY || 0) + 1000 < h()) { window.scrollBy(0, 1000); await sleep(120); guard++; }
    window.scrollTo(0, h());
    await sleep(1200);
    window.scrollTo(0, 0);
    await sleep(500);
  }
  // 商品榜/店铺榜行提取（9 列同构：排名｜商品信息/店铺信息｜成交金额｜成交单量｜成交商品件数｜访客数｜浏览量｜搜索点击次数｜操作）
  function extractInfoRows(kind){
    const rows = [];
    for (const tr of visibleRows()) {
      const rt = readRankCell(tr.cells[0]);
      const info = clean(tr.cells[1].textContent);
      let title = info, spu = '', shop = '';
      const m = info.match(/SPU：\\s*(\\d+)/);
      if (m) { spu = m[1]; title = info.slice(0, m.index).trim(); shop = info.slice(m.index + m[0].length).trim(); }
      // 店铺榜信息列含「竞店/关注」等操作标记，剥离后保留店铺名
      title = title.replace(/(竞店|关注|取消关注|监控|取消对比)$/g, '').trim();
      rows.push({
        rank: rt.rank, title, spu, shop, trend: rt.trend,
        gmv: clean(tr.cells[2].textContent), orders: clean(tr.cells[3].textContent),
        pieces: clean(tr.cells[4].textContent), visitors: clean(tr.cells[5].textContent),
        views: clean(tr.cells[6].textContent), clicks: clean(tr.cells[7].textContent),
        kind,
      });
    }
    return rows;
  }
  function rowToItem(r){
    const nameBits = [String(r.title || '').trim()];
    if (r.spu) nameBits.push('SPU：' + r.spu);
    if (r.shop) nameBits.push('店铺：' + r.shop);
    const valBits = [];
    if (r.gmv) valBits.push('成交金额 ' + r.gmv);
    if (r.orders) valBits.push('成交单量 ' + r.orders);
    if (r.pieces) valBits.push('成交商品件数 ' + r.pieces);
    if (r.visitors) valBits.push('访客数 ' + r.visitors);
    if (r.views) valBits.push('浏览量 ' + r.views);
    if (r.clicks) valBits.push('搜索点击次数 ' + r.clicks);
    if (r.trend) valBits.push('排名较上期 ' + r.trend);
    return { name: nameBits.filter(Boolean).join('｜'), value: valBits.join('；'), unit: '', date: '' };
  }
  // 品牌榜：表头文字 → 字段 key（供应商版表头为「品牌信息」，含「全部品牌」兜底行需过滤）
  function headKey(text){
    const t = clean(text).replace(/\\s+/g, '');
    if (!t) return '';
    if (t.indexOf('较上期') >= 0 || t.indexOf('趋势') >= 0) return 'trend';
    if (t.indexOf('排名') >= 0 || t === '名次' || t === '序号') return 'rank';
    if (t.indexOf('品牌') >= 0) return 'brand';
    if (t.indexOf('成交金额') >= 0 || t.toUpperCase().indexOf('GMV') >= 0) return 'gmv';
    if (t.indexOf('成交单量') >= 0 || t.indexOf('单量') >= 0) return 'orders';
    if (t.indexOf('商品数') >= 0 || t.indexOf('上榜') >= 0 || t.indexOf('SPU') >= 0) return 'productCount';
    if (t.indexOf('访客') >= 0) return 'visitors';
    if (t.indexOf('浏览') >= 0 || t.indexOf('曝光') >= 0) return 'views';
    if (t.indexOf('搜索点击') >= 0 || t.indexOf('点击') >= 0) return 'clicks';
    return '';
  }
  function headerRow(tbl){
    const scan = (list) => {
      for (const tr of list) {
        if (!tr.cells || tr.cells.length < 3) continue;
        const texts = Array.from(tr.cells).map((c) => clean(c.textContent));
        if (texts.some((t) => headKey(t) === 'brand')) return texts;
      }
      return null;
    };
    return scan(Array.from(tbl.querySelectorAll('thead tr'))) || scan(Array.from(tbl.querySelectorAll('tr')));
  }
  function extractBrandRows(){
    const tbl = dataTable();
    if (!tbl) return [];
    const heads = headerRow(tbl) || [];
    const colKey = heads.map(headKey);
    const seen = [];
    const out = [];
    for (const tr of Array.from(tbl.querySelectorAll('tr'))) {
      if (!tr.cells || tr.cells.length < 3) continue;
      const vals = Array.from(tr.cells).map((c) => clean(c.textContent));
      if (vals.join('|') === heads.join('|')) continue;
      if (!vals.some((v) => v)) continue;
      const rec = { brand: '', rank: '', trend: '', gmv: '', orders: '', productCount: '', visitors: '', views: '', clicks: '' };
      for (let i = 0; i < tr.cells.length; i++) {
        const k = colKey[i] || '';
        const v = vals[i] || '';
        if (k === 'brand') rec.brand = v;
        else if (k === 'rank') { const rt = readRankCell(tr.cells[i]); rec.rank = rt.rank; if (!rec.trend) rec.trend = rt.trend; }
        else if (k === 'trend') rec.trend = v;
        else if (k === 'gmv') rec.gmv = v;
        else if (k === 'orders') rec.orders = v;
        else if (k === 'productCount') rec.productCount = v;
        else if (k === 'visitors') rec.visitors = v;
        else if (k === 'views') rec.views = v;
        else if (k === 'clicks') rec.clicks = v;
      }
      const brand = clean(rec.brand).replace(/\\s+/g, '');
      if (!brand || brand === '品牌') continue;
      if (brand === '无品牌' || brand === '全部品牌') continue; // 兜底聚合行无分析意义
      if (seen.indexOf(brand) >= 0) continue;
      seen.push(brand);
      const nameBits = [brand];
      if (rec.rank) nameBits.push('排名：' + rec.rank);
      const valBits = [];
      if (rec.gmv) valBits.push('成交金额 ' + rec.gmv);
      if (rec.orders) valBits.push('成交单量 ' + rec.orders);
      if (rec.productCount) valBits.push('上榜商品数 ' + rec.productCount);
      if (rec.visitors) valBits.push('访客数 ' + rec.visitors);
      if (rec.views) valBits.push('浏览量 ' + rec.views);
      if (rec.clicks) valBits.push('搜索点击次数 ' + rec.clicks);
      if (rec.trend) valBits.push('排名较上期 ' + rec.trend);
      out.push({ name: nameBits.join('｜'), value: valBits.join('；'), unit: '', date: '' });
    }
    return out;
  }
`;

// ── 公共前置段（三个脚本共用）──────────────────────────────────────
// 关促销弹窗 → 等「品类」控件渲染 → 读品类标签并校验是否命中绑定细分行业
// {{subIndustry}}；未找到控件或未命中一律返回 { skipped: true, reason }（不计失败）。
const VC_TOP_PRECONDITION = `
  try {
    await closePromo();
    await sleep(1200);
    // 等「品类」控件渲染（供应商版渲染较晚，最多 20s）
    let tags = [];
    for (let i = 0; i < 20; i++) {
      tags = catTags();
      if (tags.length) break;
      await sleep(1000);
    }
    const path = catPath();
    log('cat', !!tags.length, '品类=' + (path || tags.join('/')));
    if (!tags.length && !path) {
      return { skipped: true, reason: '未找到「品类」筛选控件（页面结构变化或账号无行业数据权限）' };
    }
    // 仅当品类筛选命中用户绑定细分行业时才采集，绝不把未过滤数据贴上细分行业标签
    const hit = !!kw && ((tags.join(' > ').indexOf(kw) >= 0) || path.indexOf(kw) >= 0);
    if (!hit) {
      return { skipped: true, reason: '自营账号「品类」筛选未命中绑定细分行业（当前：' + (path || tags.join('/')) + '）' };
    }
`;

// ── 公共异常兜底段（三个脚本共用）──────────────────────────────────
// 抛出 VC_PROBE| 前缀错误（采集器/排障按此前缀识别脚本级异常），并附 steps 留痕。
const VC_TOP_CATCH = `
  } catch (e) {
    log('exception', false, String((e && e.message) || e));
    throw new Error('VC_PROBE|' + String((e && e.message) || e) + '|steps=' + JSON.stringify(steps).slice(0, 600));
  }
})()`;

// 供应商版「行业榜单」结构化直采脚本（占位符 {{subIndustry}} = 账号绑定的细分行业）。
// 同一页依次采集 商品榜 / 品牌榜 / 店铺榜 三个标签页，组装为同构 dataGroups。
export const VC_INDUSTRY_TOP_SCRIPT = `(async () => {${VC_TOP_HELPERS}${VC_TOP_PRECONDITION}
    const groups = [];
    // ① 商品榜
    if (await selectTab('商品榜')) {
      await setPageSize20();
      await slowScrollAll();
      const items = extractInfoRows('product').map(rowToItem);
      log('tab_product', items.length > 0, items.length + ' 行');
      if (items.length) groups.push({ group: '行业商品榜（' + kw + '）', items });
    }
    // ② 品牌榜
    if (await selectTab('品牌榜')) {
      await setPageSize20();
      await slowScrollAll();
      const items = extractBrandRows();
      log('tab_brand', items.length > 0, items.length + ' 个品牌');
      if (items.length) groups.push({ group: '行业品牌榜（' + kw + '）', items });
    }
    // ③ 店铺榜（POP 版「商家榜单」独立页在供应商身份下无菜单，数据在此标签）
    if (await selectTab('店铺榜')) {
      await setPageSize20();
      await slowScrollAll();
      const items = extractInfoRows('shop').map(rowToItem);
      log('tab_shop', items.length > 0, items.length + ' 行');
      if (items.length) groups.push({ group: '行业店铺榜（' + kw + '）', items });
    }
    if (!groups.length) {
      return { skipped: true, reason: '自营账号行业榜单页三个标签均无数据行（品类：' + kw + '）' };
    }
    return {
      ok: true,
      steps,
      summary: '商智行业榜单（自营供应商版，品类：' + kw + '）：' + groups.map((g) => g.group + ' ' + g.items.length + ' 条').join('；') + '；指标为商智模糊区间口径',
      dataGroups: groups,
    };
${VC_TOP_CATCH}`;

// 供应商版「商家榜单」结构化直采脚本：POP 版独立页（industry-shop-rank-temp）在自营身份下
// 无菜单，改为访问「行业榜单」页并点「店铺榜」标签，只产出店铺榜一组数据。
export const VC_SHOP_RANK_SCRIPT = `(async () => {${VC_TOP_HELPERS}${VC_TOP_PRECONDITION}
    if (!(await selectTab('店铺榜'))) {
      return { skipped: true, reason: '行业榜单页未找到「店铺榜」标签（品类：' + kw + '）' };
    }
    await setPageSize20();
    await slowScrollAll();
    const items = extractInfoRows('shop').map(rowToItem);
    log('tab_shop', items.length > 0, items.length + ' 行');
    if (!items.length) {
      return { skipped: true, reason: '行业榜单页店铺榜无数据行（品类：' + kw + '）' };
    }
    return {
      ok: true,
      steps,
      summary: '商智行业店铺榜（自营供应商版，品类：' + kw + '）：' + items.length + ' 条；指标为商智模糊区间口径',
      dataGroups: [{ group: '行业店铺榜（' + kw + '）', items }],
    };
${VC_TOP_CATCH}`;

// 供应商版「商品榜单」结构化直采脚本：POP 版独立页（industry-product-rank-temp）在自营身份下
// 无菜单，改为访问「行业榜单」页并点「商品榜」标签，只产出商品榜一组数据。
export const VC_PRODUCT_RANK_SCRIPT = `(async () => {${VC_TOP_HELPERS}${VC_TOP_PRECONDITION}
    if (!(await selectTab('商品榜'))) {
      return { skipped: true, reason: '行业榜单页未找到「商品榜」标签（品类：' + kw + '）' };
    }
    await setPageSize20();
    await slowScrollAll();
    const items = extractInfoRows('product').map(rowToItem);
    log('tab_product', items.length > 0, items.length + ' 行');
    if (!items.length) {
      return { skipped: true, reason: '行业榜单页商品榜无数据行（品类：' + kw + '）' };
    }
    return {
      ok: true,
      steps,
      summary: '商智行业商品榜（自营供应商版，品类：' + kw + '）：' + items.length + ' 条；指标为商智模糊区间口径',
      dataGroups: [{ group: '行业商品榜（' + kw + '）', items }],
    };
${VC_TOP_CATCH}`;

// POP 流程组页面 → 自营（VC）覆盖规则。
//   skip：供应商身份无此菜单（采集上报 skipped，不计失败/不进补采台账）
//   url：平替页面地址（供应商身份无菜单的页面改走对应可访问页面）
//   script：用供应商版结构化脚本替换（同 URL，结构不同）
//   collectMode：改写页面采集模式（结构化直采 structured，见 collector.js 覆盖逻辑）
const VC_OVERRIDES = [
  {
    // 「商家榜单」独立页在自营身份下 302 到 noIdentityPage：平替访问「行业榜单」页，
    // 点「店铺榜」标签，按结构化直采上报（sourceType=shop-rank）
    match: (u) => u.includes('industry-shop-rank-temp'),
    url: VC_INDUSTRY_TOP_URL,
    script: VC_SHOP_RANK_SCRIPT,
    collectMode: 'structured',
  },
  {
    // 「商品榜单」独立页同上：平替访问「行业榜单」页，点「商品榜」标签
    //（sourceType=product-rank）
    match: (u) => u.includes('industry-product-rank-temp'),
    url: VC_INDUSTRY_TOP_URL,
    script: VC_PRODUCT_RANK_SCRIPT,
    collectMode: 'structured',
  },
  {
    match: (u) => u.includes('industry-top'),
    script: VC_INDUSTRY_TOP_SCRIPT,
    collectMode: 'structured',
  },
];

// 解析自营模式下某流程组页面的覆盖规则；非自营或未命中返回 null
export function resolveVcRoute(url) {
  const u = String(url || '');
  for (const o of VC_OVERRIDES) {
    if (o.match(u)) return o;
  }
  return null;
}