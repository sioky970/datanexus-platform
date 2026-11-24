// =====================================================================
// scripts.js 内置采集脚本（自客户端 Rust 移植）
// ---------------------------------------------------------------------
// 逐字移植 用户端\Windows桌面端\src-tauri\src\lib.rs 与 collect_flow.rs
// 的内置 JS 常量：DOM_XML_EXTRACT_JS / PAGINATE_NEXT_JS / 慢滚动 /
// 登录检测 / select_yesterday 系列（click_text / page_shows_yesterday /
// click_date_trigger / click_calendar_day / fill_date）。
// 流程组页面配置了自定义 extractScript/paginateScript/dateScript 时优先
// 使用服务端下发脚本，为空则回退以下内置脚本。
// =====================================================================

// 页面「精简 XML」文本提取 JS（lib.rs DOM_XML_EXTRACT_JS）
export const DOM_XML_EXTRACT_JS = `(function(){
  const SKIP = new Set(['SCRIPT','STYLE','NOSCRIPT','IFRAME','LINK','META','TITLE','SVG','CANVAS','PATH']);
  const out = [];
  let count = 0;
  const MAX_LINES = 10000;
  const clean = (s) => (s || '').replace(/\\s+/g,' ').trim();
  const NOISE_TAG = new Set(['NAV','HEADER','FOOTER','ASIDE','INPUT','SELECT','TEXTAREA']);
  const NOISE_ROLE = /(navigation|menubar|menu|banner|contentinfo|toolbar|dialog|tooltip|alert|complementary)/i;
  const NOISE_TOKENS = new Set(['nav','navbar','menu','menubar','sidebar','topbar','header','footer','aside','breadcrumb','crumbs','toolbar','tooltip','toast','popup','popover','modal','dialog','dropdown','qrcode']);
  const DATA_CTX = /^(card|section|content|block|panel|table|list|item|title|data|detail|info|group|row|value|main|body)$/;
  const NOISE_CLASS_RE = /(?:^|[\\s_\\-])(?:back-to-top|scroll-top|go-top|backtop|topbar|top-bar|navbar|nav-bar|side-bar|sidebar|left-nav|top-nav|footer-nav|breadcrumb|crumb|qr-code|qrcode)(?:[\\s_\\-]|$)/i;
  const isNoise = (el) => {
    // 剔除客户端自身注入的覆盖层：采集状态横幅 __dn_banner__、
    // 开发模式地址栏 __dn_dev_bar__ 与悬浮 chip __dn_dev_chip__。
    // 它们是本工具叠加在页面上的 UI，不是页面内容；混入会让模型把
    // 「◀ ▶ ↻ 前往 收起 ✕」当成页面数据（实测占用提取结果约 26%）。
    if (el.id && el.id.indexOf('__dn_') === 0) return true;
    if (el.hidden || el.getAttribute('aria-hidden') === 'true') return true;
    const st = el.getAttribute && el.getAttribute('style');
    if (st && /(display\\s*:\\s*none|visibility\\s*:\\s*hidden)/i.test(st)) return true;
    const tag = el.tagName.toUpperCase();
    if (NOISE_TAG.has(tag)) return true;
    const role = el.getAttribute && (el.getAttribute('role') || '');
    if (role && NOISE_ROLE.test(role)) return true;
    const cls = typeof el.className === 'string' ? el.className.toLowerCase() : '';
    if (cls) {
      if (NOISE_CLASS_RE.test(cls)) return true;
      // BEM 元素名不判噪声：block__element 里的 header/footer/aside 等是组件
      // 内部结构（如 login__header 是登录卡片的头部，card__header 是卡片头），
      // 不是站点级框架。误判会把整棵子树连同真实业务内容一起丢弃
      // （实测：登录页因此丢掉可见的「密码登录 / 短信登录」两个 tab）。
      // 分词同时过滤空串，避免 card__header 被拆成 ['card','','header'] 后
      // 上文的 DATA_CTX 上下文保护失效。
      const hasBemElement = cls.indexOf('__') >= 0;
      const toks = cls.split(/[_\\-]+/).filter(Boolean);
      for (let k = 0; k < toks.length; k++) {
        if (!NOISE_TOKENS.has(toks[k])) continue;
        if (hasBemElement && k > 0) continue;
        if (DATA_CTX.test(toks[k - 1] || '')) continue;
        return true;
      }
    }
    return false;
  };
  const walk = (el, depth) => {
    if (count >= MAX_LINES) return;
    if (!el || el.nodeType !== 1) return;
    const tag = el.tagName.toUpperCase();
    if (SKIP.has(tag)) return;
    if (isNoise(el)) return;
    if (el.children.length === 0) {
      const text = clean(el.textContent);
      if (text) {
        out.push('  '.repeat(Math.min(depth, 12)) + '<' + tag.toLowerCase() + '>' + text + '</' + tag.toLowerCase() + '>');
        count++;
      }
      return;
    }
    const direct = Array.from(el.childNodes)
      .filter(n => n.nodeType === 3 && clean(n.textContent))
      .map(n => clean(n.textContent)).join(' ');
    if (direct) {
      out.push('  '.repeat(Math.min(depth, 12)) + '<' + tag.toLowerCase() + '>' + direct + '</' + tag.toLowerCase() + '>');
      count++;
    }
    for (const c of el.children) walk(c, depth + 1);
  };
  const visit = (doc, depth) => {
    walk(doc.body, depth);
    if (count >= MAX_LINES) return;
    const frames = doc.querySelectorAll('iframe');
    for (const f of frames) {
      if (count >= MAX_LINES) break;
      let cd;
      try { cd = f.contentDocument; } catch (e) { cd = null; }
      if (!cd || !cd.body) continue;
      out.push('  '.repeat(Math.min(depth, 12)) + '<frame>');
      count++;
      visit(cd, depth + 1);
      out.push('  '.repeat(Math.min(depth, 12)) + '</frame>');
      count++;
    }
  };
  visit(document, 0);
  return out.join('\\n');
})()`;

// 分页「下一页」识别与点击 JS（lib.rs PAGINATE_NEXT_JS）
export const PAGINATE_NEXT_JS = `(function(){
  var NEXT=['下一页','下页','下一頁'];
  var ARROW=['>','›','»','❯'];
  function vis(el){
    if(!el || el.nodeType!==1) return false;
    if(el.disabled) return false;
    var r=el.getBoundingClientRect();
    if(!r || (r.width<=0 && r.height<=0)) return false;
    var cs=getComputedStyle(el);
    if(cs.display==='none'||cs.visibility==='hidden'||cs.visibility==='collapse') return false;
    if(parseFloat(cs.opacity)===0) return false;
    return true;
  }
  function disabled(el){
    var p=el;
    while(p && p.nodeType===1){
      if(p.disabled) return true;
      if(p.getAttribute && p.getAttribute('aria-disabled')==='true') return true;
      var cn=p.className;
      if(cn && typeof cn==='string' && (cn.indexOf('disabled')>=0 || cn.indexOf('is-disabled')>=0)) return true;
      p=p.parentNode;
    }
    return false;
  }
  function clickIt(el){
    var btn=el.querySelector && el.querySelector('button,a');
    var target=btn||el;
    try{ target.scrollIntoView({block:'center'}); }catch(e){}
    target.click();
    return 'clicked';
  }
  function findByTitle(doc,words){
    for(var i=0;i<words.length;i++){
      var els=doc.querySelectorAll('[title]');
      for(var j=0;j<els.length;j++){
        var el=els[j];
        if((el.getAttribute('title')||'').trim()!==words[i]) continue;
        if(!vis(el)) continue;
        if(disabled(el)) return 'last';
        return clickIt(el);
      }
    }
    return 'no';
  }
  function findByClass(doc){
    var els=doc.querySelectorAll('[class*=pagination-next],[class*=Pagination-next]');
    var hasDisabled=false;
    for(var j=0;j<els.length;j++){
      var el=els[j];
      if(!vis(el)) continue;
      if(disabled(el)){ hasDisabled=true; continue; }
      return clickIt(el);
    }
    return hasDisabled?'last':'no';
  }
  function pickIn(doc,words){
    for(var i=0;i<words.length;i++){
      var els=doc.querySelectorAll('a,button,span,em,b,i,li,div');
      for(var j=0;j<els.length;j++){
        var el=els[j];
        if(el.childElementCount>0) continue;
        if(!vis(el)) continue;
        if((el.textContent||'').trim()!==words[i]) continue;
        if(disabled(el)) return 'last';
        return clickIt(el);
      }
    }
    return 'no';
  }
  function tryDoc(doc){
    var r=findByTitle(doc,NEXT); if(r==='clicked'||r==='last') return r;
    r=findByClass(doc); if(r==='clicked'||r==='last') return r;
    r=pickIn(doc,NEXT); if(r==='clicked'||r==='last') return r;
    r=pickIn(doc,ARROW); if(r==='clicked'||r==='last') return r;
    return 'no_pager';
  }
  var res=tryDoc(document);
  if(res==='clicked'||res==='last') return res;
  var visit=[document];
  var guard=0;
  while(visit.length && guard<200){
    var doc=visit.shift(); guard++;
    try{
      var frames=doc.querySelectorAll('iframe');
      for(var i=0;i<frames.length;i++){ var cd; try{cd=frames[i].contentDocument;}catch(e){ continue; } if(cd) visit.push(cd); }
    }catch(e){}
    if(doc!==document){ var r=tryDoc(doc); if(r==='clicked'||r==='last') return r; }
  }
  return res;
})()`;

// 慢滚动单步 JS（browser_manager.rs script_slow_scroll_to_bottom step_js）
export const SLOW_SCROLL_STEP_JS = `(function(){
  const step = 1000;
  window.scrollBy(0, step);
  const y = window.scrollY || 0;
  const h = document.body.scrollHeight || document.documentElement.scrollHeight || 0;
  return JSON.stringify({ y: y, h: h, bottom: (h > 0 && y + step >= h + 60) });
})()`;

// 触底回到底部 JS
export const SCROLL_TO_BOTTOM_JS = `(function(){
  window.scrollTo(0, document.body.scrollHeight || document.documentElement.scrollHeight);
  return true;
})()`;

// 登录检测 JS（collect_flow.rs DEFAULT_LOGIN_CHECK_JS）
export const LOGIN_CHECK_JS = `(function(){
  const b=(document.body.innerText||'').trim();
  const K=['手机扫码安全登录','密码登录','短信登录','账号登录','安全登录'];
  for(const k of K){ if(b.includes(k)) return k; }
  const h=location.href||'';
  if(h.includes('passport.jd.com')||h.includes('/login')) return 'login_page';
  return '';
})()`;

// ── select_yesterday 系列（collect_flow.rs 移植，参数化工厂） ──

// 跨主 document 与所有可访问（同源）iframe 点击文本
export function clickTextAcrossFramesJs(text, index) {
  return `(function(){
    const target = ${JSON.stringify(text)};
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
    for (const doc of docs) {
      const els = doc.querySelectorAll('*');
      let count = 0;
      const byContains = [];
      for (const el of els) {
        if (el.childElementCount === 0 && el.textContent) {
          const t = el.textContent.trim();
          if (t === target) { if (count === ${index}) { el.click(); return 'clicked'; } count++; }
          else if (t.includes(target)) byContains.push(el);
        }
      }
      count = 0;
      for (const el of byContains) { if (count === ${index}) { el.click(); return 'clicked_contains'; } count++; }
    }
    return 'not_found';
  })()`;
}

// 校验「日期控件」当前展示日期是否已含昨日（严格口径）。
// 只看像日期控件的元素（纯日期文本 / 日期范围文本 / 日期输入框），并排除表格内的日期，
// 避免图例、对比文案、数据表「日期」列等命中昨日而误判切换成功（2026-11-05 实测：
// 流量来源/搜索页日期控件未切换，却因页面其他位置出现昨日日期而提前判定成功，
// 导致该日报告用的是前一天数据）。
export function pageShowsYesterdayJs(yesterday) {
  return `(function(){
    const y = ${JSON.stringify(yesterday)};
    // 纯日期或日期范围（可带「日期/统计时间」等前缀），允许 至 ~ ～ - — 到 作分隔
    const pure = /^(?:数据日期|统计日期|统计时间|日期范围|日期|时间)?\\s*[:：]?\\s*(\\d{4}-\\d{2}-\\d{2})(?:\\s*(?:至|~|～|-|—|到)\\s*(\\d{4}-\\d{2}-\\d{2}))?\\s*$/;
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
    for (const doc of docs) {
      const all = doc.querySelectorAll('input, span, div, em, i, b, a, p, label, li, button');
      for (const el of all) {
        if (el.childElementCount > 0) continue;
        // 表格/图例里的日期是数据列或统计口径，不是日期控件
        try { if (el.closest && el.closest('td, th, table, tbody, thead, tr')) continue; } catch (e) {}
        const t = (el.tagName === 'INPUT' ? (el.value || '') : (el.textContent || '')).trim();
        if (!t || t.length > 32) continue;
        const r = el.getBoundingClientRect();
        if (r.width === 0 && r.height === 0) continue;
        const vw = el.ownerDocument.defaultView || window;
        const st = vw.getComputedStyle(el);
        if (st.display === 'none' || st.visibility === 'hidden') continue;
        const m = pure.exec(t);
        if (!m) continue;
        if (m[1] === y || m[2] === y) return true;
      }
    }
    return false;
  })()`;
}

// 点击日期范围触发器（打开日期下拉）
export const CLICK_DATE_TRIGGER_JS = `(function(){
  const re = /\\d{4}-\\d{2}-\\d{2}/;
  const isVisible = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width === 0 && r.height === 0) return false;
    const vw = el.ownerDocument.defaultView || window;
    const st = vw.getComputedStyle(el);
    return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity) > 0;
  };
  const docs = [];
  (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
  for (const doc of docs) {
    const out = [];
    const all = doc.querySelectorAll('div, span, em, i, b, button, a, p, label, li');
    for (const el of all) {
      if (el.childElementCount > 0) continue;
      const t = (el.textContent || '').trim();
      if (!t || t.length > 30 || !re.test(t)) continue;
      if (el.closest('td, th')) continue;
      if (!isVisible(el)) continue;
      out.push({ el, t, top: el.getBoundingClientRect().top, len: t.length });
    }
    if (!out.length) {
      const ins = doc.querySelectorAll('input');
      for (const el of ins) {
        const t = (el.value || '').trim();
        if (!re.test(t) || !isVisible(el)) continue;
        out.push({ el, t, top: el.getBoundingClientRect().top, len: t.length });
      }
    }
    if (out.length) {
      out.sort((a,b) => (a.top - b.top) || (a.len - b.len));
      const pick = out[0];
      try { pick.el.click(); return 'clicked:' + pick.t; } catch(e) { return 'err'; }
    }
  }
  return 'not_found';
})()`;

// 在已打开的日历面板中点击昨日天号
export function clickCalendarDayJs(day) {
  return `(function(){
    const day = ${JSON.stringify(day)};
    const isVisible = (el) => {
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) return false;
      const vw = el.ownerDocument.defaultView || window;
      const st = vw.getComputedStyle(el);
      return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity) > 0;
    };
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
    for (const doc of docs) {
      const out = [];
      const all = doc.querySelectorAll('td, div, span, button, a, li');
      for (const el of all) {
        if (el.childElementCount > 0) continue;
        const t = (el.textContent || '').trim();
        if (t !== day || !isVisible(el)) continue;
        const cls = (el.className || '') + ' ' + (el.closest('table') ? ' table' : '');
        const inCal = /calend|day|cell|date/i.test(cls) || el.tagName === 'TD';
        out.push({ el, inCal, top: el.getBoundingClientRect().top });
      }
      if (out.length) {
        out.sort((a,b) => (b.inCal - a.inCal) || (a.top - b.top));
        try { out[0].el.click(); return 'clicked'; } catch(e) { return 'err'; }
      }
    }
    return 'not_found';
  })()`;
}

// 向日期输入框填入昨日并触发 input/change（策略C）
export function fillDateInputsJs(yesterday) {
  const val = JSON.stringify(yesterday);
  return `(function(){
    const val = ${val};
    const setVal = (el) => {
      el.focus();
      const vw = el.ownerDocument.defaultView || window;
      const proto = el.tagName === 'TEXTAREA' ? vw.HTMLTextAreaElement.prototype : vw.HTMLInputElement.prototype;
      const setter = Object.getOwnPropertyDescriptor(proto, 'value');
      if (setter && setter.set) { setter.set.call(el, val); }
      else { el.value = val; }
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
      return true;
    };
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
    const dateRe = /^\\d{4}-\\d{2}-\\d{2}/;
    const sels = ['input[placeholder*="日期"]','input[placeholder*="时间"]','input[placeholder*="date"]','input[placeholder*="起止"]'];
    for (const doc of docs) {
      const inputs = doc.querySelectorAll('input');
      for (const el of inputs) {
        if (!el.offsetParent) continue;
        if (dateRe.test(el.value || '')) { try { if (setVal(el)) return 'filled'; } catch(e) {} }
      }
      for (let i=0;i<sels.length;i++){
        const el = doc.querySelector(sels[i]);
        if (!el || !el.offsetParent) continue;
        try { if (setVal(el)) return 'filled'; } catch(e) {}
      }
    }
    return 'none';
  })()`;
}

// ── 行业热搜词页（industry/hotKeywords.html）专用脚本 ──
// 页面交互：在搜索区 input 填入用户绑定的「细分类目」文本 → 点「查询」→
// 下方列表 div/table 展示关键词榜单，逐页翻取（最多 10 页，由 collector 控制）。

// 细分类目填表 + 触发查询（工厂：keyword = 用户绑定细分行业）
export function fillCategoryInputJs(keyword) {
  return `(function(){
    const kw = ${JSON.stringify(keyword)};
    const dateRe = /^\\d{4}-\\d{2}-\\d{2}/;
    function visible(el){
      if (!el || el.nodeType !== 1) return false;
      const r = el.getBoundingClientRect();
      if (!r || (r.width <= 0 && r.height <= 0)) return false;
      const vw = el.ownerDocument.defaultView || window;
      const st = vw.getComputedStyle(el);
      return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0;
    }
    function setVal(el){
      el.focus();
      const vw = el.ownerDocument.defaultView || window;
      const setter = Object.getOwnPropertyDescriptor(vw.HTMLInputElement.prototype, 'value');
      if (setter && setter.set) setter.set.call(el, kw); else el.value = kw;
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
    }
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
    // 1. 找目标输入框：优先 placeholder 命中类目/细分/关键词/搜索语义，跳过日期输入
    const prefers = ['input[placeholder*="类目"]','input[placeholder*="细分"]','input[placeholder*="关键词"]','input[placeholder*="搜索"]','input[placeholder*="请输入"]'];
    let input = null;
    for (const doc of docs) {
      if (input) break;
      for (const sel of prefers) {
        for (const el of doc.querySelectorAll(sel)) {
          if (visible(el) && !dateRe.test(el.value || '')) { input = el; break; }
        }
        if (input) break;
      }
    }
    if (!input) {
      for (const doc of docs) {
        if (input) break;
        for (const el of doc.querySelectorAll('input[type="text"], input[type="search"], input:not([type])')) {
          if (!visible(el)) continue;
          if (dateRe.test(el.value || '')) continue; // 日期输入不碰
          input = el; break;
        }
      }
    }
    if (!input) return 'no_input';
    setVal(input);
    // 2. 点「查询/搜索/确定/确认」按钮（button/a 优先，兼容内部 span 文本节点）
    const words = ['查询', '搜索', '确定', '确认'];
    for (const w of words) {
      for (const doc of docs) {
        for (const el of doc.querySelectorAll('button, a')) {
          if (!visible(el)) continue;
          if ((el.textContent || '').trim() !== w) continue;
          try { el.scrollIntoView({ block: 'center' }); } catch(e) {}
          try { el.click(); return 'filled:' + w; } catch(e) {}
        }
      }
    }
    for (const w of words) {
      for (const doc of docs) {
        for (const el of doc.querySelectorAll('span, div')) {
          if (el.childElementCount > 0) continue;
          if (!visible(el)) continue;
          if ((el.textContent || '').trim() !== w) continue;
          const btn = el.closest('button,a,[role="button"]') || el;
          try { btn.click(); return 'filled:' + w; } catch(e) {}
        }
      }
    }
    // 3. 兜底：输入框内回车触发查询
    try {
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', keyCode: 13, bubbles: true }));
      input.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', keyCode: 13, bubbles: true }));
      return 'filled:enter';
    } catch(e) { return 'filled_no_btn'; }
  })()`;
}

// ── 商智「类目」筛选下拉按缓存路径自动选择 ──
// 行业榜单页（industry-top.html）与热搜词页（hotKeywords.html）都用商智「类目/品类」筛选控件，
// 但两页控件形态不同：
//   - 行业榜单页：`.jmt--form-item`（label 含「类目」）内的 `.jmt-selector`，级联为多级（行业 > 细分）；
//   - 热搜词页：非表单项布局，label「品类」后紧跟 `.jmt-selector`，且只支持**一级品类**
//     （实测选项只有「烹饪锅具/刀剪菜板/厨用工具…」，没有二级「炒锅」）。
// 故本脚本按缓存路径逐层「文本完全等于」匹配选择；某层在页面上不存在时（页面层级更深/更浅），
// 选中到页面支持的最深层即视为成功，不把更细的叶子名当成失败条件。
// 返回：selected:<控件当前值> / no_selector（页面无类目下拉，调用方回退文本填表）/
//       no_panel（下拉未能展开）/ no_option:<层名> / value_mismatch:<控件当前值>
export function selectIndustryCategoryJs(category, categoryPath) {
  const leaf = String(category || '').trim();
  const segs = String(categoryPath || category || '')
    .split(/[>＞]/)
    .map((s) => s.trim())
    .filter(Boolean);
  const targets = segs.length ? segs : leaf ? [leaf] : [];
  return `(async () => {
    const targets = ${JSON.stringify(targets)};
    const leaf = ${JSON.stringify(leaf)};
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
    function catSelector(){
      // ① 标准表单项（行业榜单页）
      for (const el of Array.from(document.querySelectorAll('.jmt--form-item'))) {
        const lab = el.querySelector('.jmt--form-item-label-wrapper') || el;
        const t = clean(lab.textContent);
        if (t.indexOf('类目') < 0 && t.indexOf('品类') < 0) continue;
        const s = el.querySelector('.jmt-selector, .jmt-multi-selector, [class*="selector"]');
        if (s && visible(s)) return s;
      }
      // ② 标签「品类/类目」紧邻的下拉（热搜词页这类非表单项布局：label 与控件同排）
      for (const lab of Array.from(document.querySelectorAll('span, label, div'))) {
        if (lab.childElementCount) continue;
        const t = clean(lab.textContent).replace(/[：:]/g, '');
        if (t !== '品类' && t !== '类目') continue;
        let p = lab.parentElement;
        for (let i = 0; i < 3 && p; i++) {
          const s = Array.from(p.querySelectorAll('.jmt-selector')).filter(visible)[0];
          if (s) return s;
          p = p.parentElement;
        }
      }
      // ③ 兜底：筛选区最左侧的下拉
      const all = Array.from(document.querySelectorAll('.jmt-selector')).filter(visible);
      return all.length ? all[0] : null;
    }
    function catValue(){
      const s = catSelector();
      if (!s) return '';
      const item = s.closest('.jmt--form-item');
      const tags = item
        ? Array.from(item.querySelectorAll('.jmt-tag-v2-tag-span')).map((t) => clean(t.textContent)).filter(Boolean)
        : [];
      return clean(s.textContent) || tags.join(' > ');
    }
    const OPT_SEL = '.jmt-dropdown-option, [class*="dropdown-option"], [class*="cascader"] li, [class*="dropdown-list"] li, [role="option"]';
    function popupOptions(){
      const out = [];
      const push = (el) => { if (el && visible(el) && out.indexOf(el) < 0) out.push(el); };
      Array.from(document.querySelectorAll('.jmt-base-popover-content, .jmt-dropdown-panel, .jmt-cascader-dropdown-lists, .jmt-dropdown-list'))
        .filter(visible)
        .forEach((root) => Array.from(root.querySelectorAll(OPT_SEL)).forEach(push));
      return out;
    }
    async function waitOptions(ms){
      const t0 = Date.now();
      while (Date.now() - t0 < ms) {
        const opts = popupOptions();
        if (opts.length) return opts;
        await sleep(300);
      }
      return [];
    }
    async function ensureOpen(){
      if (popupOptions().length) return true;
      const s = catSelector();
      if (!s) return false;
      dispatchClick(s);
      return (await waitOptions(4000)).length > 0;
    }
    async function findExact(text){
      const t0 = Date.now();
      while (Date.now() - t0 < 3000) {
        const hit = popupOptions().find((o) => clean(o.textContent) === text);
        if (hit) return hit;
        await sleep(300);
      }
      return null;
    }
    // 收起「品类」下拉弹层：实测点选择器本身可切换关闭（Escape / body 点击无效）
    async function closePanel(){
      if (!popupOptions().length) return;
      const s = catSelector();
      if (s) {
        dispatchClick(s);
        await sleep(700);
      }
    }
    async function query(){
      // 先收起「品类」下拉弹层，避免展开的列表遮挡表格
      await closePanel();
      const b = Array.from(document.querySelectorAll('button')).find((el) => visible(el) && clean(el.textContent) === '查询');
      if (b) { b.click(); return true; }
      return false;
    }
    if (!catSelector()) return 'no_selector';
    let cur = clean(catValue());
    // 控件当前值已含叶子类目：直接查询加载数据
    if (leaf && cur.indexOf(leaf) >= 0) {
      await query();
      return 'selected:' + cur;
    }
    // 商智会记住上次选择的品类：页面上若已有与缓存一级品类一致的可视下拉
    //（热搜词页实测：「请选择品类」级联为空，但同排另有「品类=烹饪锅具」单级下拉），
    // 直接沿用并查询，不再动级联控件，避免其首次展开渲染慢导致选择失败。
    function presetCategoryValue(){
      const target = targets[0] || leaf;
      if (!target) return '';
      for (const s of Array.from(document.querySelectorAll('.jmt-selector')).filter(visible)) {
        const v = clean(s.textContent);
        if (v && v.indexOf(target) >= 0 && v.indexOf('请选择') < 0) return v;
      }
      return '';
    }
    const preset = presetCategoryValue();
    if (preset && (!cur || cur.indexOf('请选择') >= 0)) {
      await query();
      return 'selected:' + preset;
    }
    // 已命中的路径前缀层级不再重复点击（避免单选控件重复选中被反选）
    let start = 0;
    while (start < targets.length && cur && cur.indexOf(targets[start]) >= 0) start++;
    let done = start;
    for (let i = start; i < targets.length; i++) {
      let opt = null;
      // 级联组件首次展开偶尔列表为空：重开弹层再找一次
      for (let attempt = 0; attempt < 2 && !opt; attempt++) {
        if (attempt > 0) {
          const s = catSelector();
          if (s) { dispatchClick(s); await sleep(900); }
        }
        if (!(await ensureOpen())) continue;
        opt = await findExact(targets[i]);
      }
      if (!opt) {
        if (i === 0) return 'no_option:' + targets[i];
        break; // 页面只支持到更浅的层级（如热搜词页仅一级品类）
      }
      dispatchClick(opt);
      await sleep(1200);
      done = i + 1;
    }
    // 多选型组件需再点「确定/完成/应用」确认
    const panel = Array.from(document.querySelectorAll('.jmt-dropdown-panel, .jmt-base-popover-content')).filter(visible).pop();
    if (panel) {
      const btn = Array.from(panel.querySelectorAll('button'))
        .find((el) => visible(el) && ['确定', '完成', '应用', '确认'].indexOf(clean(el.textContent)) >= 0);
      if (btn) { dispatchClick(btn); await sleep(800); }
    }
    cur = clean(catValue());
    // 只校验页面实际支持到的层级（一级品类存在即视为选中成功）
    const verify = targets.slice(0, Math.max(done, 1));
    if (!cur || !verify.every((t) => cur.indexOf(t) >= 0)) return 'value_mismatch:' + cur;
    await query();
    return 'selected:' + cur;
  })()`;
}

// 商智新版分页控件「下一页」（li[jmt-name="next"]），失配返回 no_jd_pager 由通用脚本兜底
export const HOT_KEYWORDS_PAGINATE_JS = `(function(){
  function visible(el){
    if (!el || el.nodeType !== 1) return false;
    const r = el.getBoundingClientRect();
    if (!r || (r.width <= 0 && r.height <= 0)) return false;
    const vw = el.ownerDocument.defaultView || window;
    const st = vw.getComputedStyle(el);
    return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0;
  }
  function disabledCls(el){
    let p = el;
    while (p && p.nodeType === 1) {
      if (p.getAttribute && p.getAttribute('aria-disabled') === 'true') return true;
      const cn = typeof p.className === 'string' ? p.className : '';
      if (cn && (cn.indexOf('disabled') >= 0 || cn.indexOf('is-disabled') >= 0)) return true;
      p = p.parentNode;
    }
    return false;
  }
  const docs = [];
  (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);
  for (const doc of docs) {
    const lis = doc.querySelectorAll('li[jmt-name="next"], li[jmt-name=next]');
    for (const li of lis) {
      if (!visible(li)) continue;
      if (disabledCls(li)) return 'last';
      const inner = li.querySelector('a,button,div,span') || li;
      if (disabledCls(inner)) return 'last';
      try { inner.scrollIntoView({ block: 'center' }); } catch(e) {}
      inner.click();
      return 'clicked';
    }
  }
  return 'no_jd_pager';
})()`;

// =====================================================================
// 智能文本提取 SMART_TEXT_EXTRACT_JS（2026-10-12）
// ---------------------------------------------------------------------
// 解决 body.innerText 的三类碎片化问题：
//   1. 数字动画组件逐字符断行（￥2,346.00 被拆成 7 行）
//   2. flex/grid 布局导致同行标签与数值被拆开、对应关系丢失
//   3. 导航/页脚/悬浮层/横幅噪声混入正文
// 三层处理：
//   A. 噪声剪枝：nav/header/footer/aside/强特征 class/fixed 悬浮层/版权备案
//   B. 视觉坐标行重建：文本节点按渲染坐标聚类成行，行内按 x 排序拼接，
//      间距分级连接（<2.5px 直连修数字拆散 / 空格 / ≥34px 用 " | " 分隔单元格）
//   C. 真表格键值化：thead 表头与数据行配对输出「表头: 值 | …」
// 输出 { mode, text, root, tables, lines }；任何异常回退 body.innerText。
// 仅做视觉层还原，不改写不推测任何业务数据（数据保真红线）。
// =====================================================================
export const SMART_TEXT_EXTRACT_JS = `(function(){
  try {
    var OUT = { mode: 'smart', text: '', root: '', tables: 0, lines: 0 };
    function visible(el) {
      if (!el) return false;
      var st;
      try { st = getComputedStyle(el); } catch (e) { return false; }
      if (st.display === 'none' || st.visibility === 'hidden' || st.opacity === '0') return false;
      var r = el.getBoundingClientRect();
      return r.width > 1 && r.height > 1;
    }
    function clsOf(el) {
      var c = el && el.className;
      return (typeof c === 'string') ? c : '';
    }
    // 裁剪可见率：文本节点与 overflow:hidden/clip 祖先链求交，返回可见面积占比。
    // 用于剔除 odometer 数字滚轮（0-9 竖直堆叠、窗口只露一位）、轮播残片等不可见内容。
    // 注意：auto/scroll 容器不算裁剪（可滚动区域是真实内容）；超大容器（>4 倍视口，
    // 通常是应用级滚动壳）跳过，防止误杀折下内容。
    function clipRatio(el, rect) {
      var node = el ? el.parentElement : null;
      var x1 = rect.left, y1 = rect.top, x2 = rect.right, y2 = rect.bottom;
      var vw = document.documentElement.clientWidth || 1280, vh = document.documentElement.clientHeight || 800;
      while (node && node.nodeType === 1 && node !== document.body && node !== document.documentElement) {
        var st = null;
        try { st = getComputedStyle(node); } catch (e) {}
        if (st) {
          var ox = st.overflowX, oy = st.overflowY;
          if (ox === 'hidden' || ox === 'clip' || oy === 'hidden' || oy === 'clip') {
            var r = node.getBoundingClientRect();
            if (r.width > 0 && r.height > 0 && r.width * r.height < vw * vh * 4) {
              x1 = Math.max(x1, r.left); y1 = Math.max(y1, r.top);
              x2 = Math.min(x2, r.right); y2 = Math.min(y2, r.bottom);
              if (x2 - x1 <= 1 || y2 - y1 <= 1) return 0;
            }
          }
        }
        node = node.parentElement;
      }
      var ow = Math.max(0, x2 - x1), oh = Math.max(0, y2 - y1);
      return rect.width * rect.height > 0 ? (ow * oh) / (rect.width * rect.height) : 0;
    }
    // ---- 1. 主内容区选择 ----
    var root = document.body;
    try {
      var cands = document.querySelectorAll('main,[role="main"],article,#content,.content,.main-content,.page-content');
      var best = null, bestLen = 0;
      for (var i = 0; i < cands.length; i++) {
        var c = cands[i];
        if (!visible(c)) continue;
        var t = (c.innerText || '').replace(/\\s+/g, '');
        if (t.length > bestLen) { best = c; bestLen = t.length; }
      }
      if (best && bestLen >= 200) root = best;
    } catch (e) {}
    OUT.root = (root.tagName || 'body') + (clsOf(root) ? '.' + clsOf(root).split(' ')[0] : '');
    // ---- 2. 噪声剪枝 ----
    var dead = [];
    function markDead(el) { if (el && el !== root && dead.indexOf(el) === -1) dead.push(el); }
    try {
      var hard = root.querySelectorAll('script,style,noscript,template,svg,canvas,iframe,nav,header,footer,aside,[role="navigation"],[role="dialog"],[role="banner"],[role="contentinfo"],[role="complementary"],[aria-hidden="true"]');
      for (var i = 0; i < hard.length; i++) markDead(hard[i]);
      var blocks = root.querySelectorAll('div,section,ul,ol,dl');
      var STRONG = /(footer|copyright|beian|icp|banner|dialog|modal|drawer|popover|toast|suspend|breadcrumb|nav[\\-_]|[\\-_]nav|navbar|sidebar|side[\\-_]bar|menu)/i;
      for (var i = 0; i < blocks.length; i++) {
        if (STRONG.test(clsOf(blocks[i]))) markDead(blocks[i]);
      }
      var vw = document.documentElement.clientWidth || 1280, vh = document.documentElement.clientHeight || 800;
      var all = root.querySelectorAll('*');
      for (var i = 0; i < all.length; i++) {
        var el = all[i];
        var st;
        try { st = getComputedStyle(el); } catch (e) { continue; }
        if (st.position !== 'fixed') continue;
        var r = el.getBoundingClientRect();
        if (r.width * r.height < vw * vh * 0.6) markDead(el);
      }
      try {
        var xp = document.evaluate('//*[contains(text(),"Copyright") or contains(text(),"copyright") or contains(text(),"京ICP") or contains(text(),"ICP证")]', root, null, 6, null);
        for (var i = 0; i < xp.snapshotLength; i++) {
          var el = xp.snapshotItem(i);
          markDead(el.closest ? (el.closest('div,section,footer,p,ul') || el) : el);
        }
      } catch (e) {}
    } catch (e) {}
    function inDead(n) {
      var p = n;
      while (p && p !== root) { if (dead.indexOf(p) !== -1) return true; p = p.parentElement; }
      return false;
    }
    // ---- 3. 真表格键值化 ----
    var tableBlocks = [];
    try {
      var tables = root.querySelectorAll('table');
      for (var i = 0; i < tables.length; i++) {
        var tb = tables[i];
        if (!visible(tb) || inDead(tb) || !tb.rows || tb.rows.length < 2) continue;
        var heads = [], startRow = 0;
        var hr = tb.rows[0];
        if (hr.cells && hr.cells.length && hr.cells[0].tagName === 'TH') {
          for (var j = 0; j < hr.cells.length; j++) heads.push((hr.cells[j].innerText || '').trim());
          startRow = 1;
        }
        var tl = [];
        for (var r = startRow; r < tb.rows.length; r++) {
          var cells = tb.rows[r].cells, parts = [];
          for (var j = 0; j < cells.length; j++) {
            var v = (cells[j].innerText || '').replace(/\\s+/g, ' ').trim();
            if (!v) continue;
            parts.push(heads[j] ? heads[j] + ': ' + v : v);
          }
          if (parts.length) tl.push(parts.join(' | '));
        }
        if (tl.length) { tableBlocks.push(tl.join('\\n')); markDead(tb); }
      }
    } catch (e) {}
    OUT.tables = tableBlocks.length;
    // ---- 4. 文本节点收集 + 视觉行重建 ----
    var items = [];
    try {
      var walker = document.createTreeWalker(root, 4, null, false);
      var n;
      while ((n = walker.nextNode())) {
        var tx = (n.textContent || '').replace(/[\\s\\u00a0]+/g, ' ').trim();
        if (!tx) continue;
        var p = n.parentElement;
        if (!p || inDead(p) || !visible(p)) continue;
        var rg = document.createRange();
        rg.selectNodeContents(n);
        var rc = rg.getBoundingClientRect();
        if (!rc || rc.width <= 0 || rc.height <= 0) continue;
        if (clipRatio(p, rc) < 0.4) continue; // 被 overflow:hidden 裁掉的（数字滚轮隐藏位等）
        items.push({ t: tx, x: rc.left, r: rc.right, y: rc.top + rc.height / 2, h: rc.height });
      }
    } catch (e) {}
    items.sort(function (a, b) { return a.y - b.y || a.x - b.x; });
    var clusters = [], cur = null;
    for (var i = 0; i < items.length; i++) {
      var it = items[i];
      if (!cur || Math.abs(it.y - cur.cy) > Math.max(9, 0.55 * Math.max(it.h, cur.mh))) {
        cur = { cy: it.y, mh: it.h, its: [it], top: it.y - it.h / 2, bot: it.y + it.h / 2 };
        clusters.push(cur);
      } else {
        cur.its.push(it);
        cur.cy = (cur.cy * (cur.its.length - 1) + it.y) / cur.its.length;
        cur.mh = Math.max(cur.mh, it.h);
        cur.top = Math.min(cur.top, it.y - it.h / 2);
        cur.bot = Math.max(cur.bot, it.y + it.h / 2);
      }
    }
    var linesOut = [];
    for (var i = 0; i < clusters.length; i++) {
      var cl = clusters[i].its.slice().sort(function (a, b) { return a.x - b.x; });
      var s = '', prev = null;
      for (var j = 0; j < cl.length; j++) {
        var it2 = cl[j];
        if (prev) {
          var gap = it2.x - prev.r;
          if (gap >= 34) s += ' | ';
          else if (gap >= 2.5) s += ' ';
        }
        s += it2.t;
        prev = it2;
      }
      if (s.trim()) linesOut.push({ s: s.trim(), top: clusters[i].top, bot: clusters[i].bot });
    }
    var hs = linesOut.map(function (l) { return l.bot - l.top; }).sort(function (a, b) { return a - b; });
    var medH = hs.length ? hs[Math.floor(hs.length / 2)] : 16;
    var final = [], prevBot = null;
    for (var i = 0; i < linesOut.length; i++) {
      var l = linesOut[i];
      if (prevBot !== null && l.top - prevBot > medH * 1.7) final.push('');
      final.push(l.s);
      prevBot = l.bot;
    }
    if (tableBlocks.length) {
      if (final.length && final[final.length - 1] !== '') final.push('');
      final.push('[结构化表格]');
      for (var i = 0; i < tableBlocks.length; i++) { final.push(tableBlocks[i]); final.push(''); }
    }
    OUT.lines = linesOut.length;
    OUT.text = final.join('\\n').replace(/\\n{3,}/g, '\\n\\n').trim();
    if (!OUT.text) OUT.text = (document.body ? document.body.innerText : '');
    return OUT;
  } catch (e) {
    return { mode: 'raw-fallback', error: String(e), text: (document.body ? document.body.innerText : '') };
  }
})();`;
