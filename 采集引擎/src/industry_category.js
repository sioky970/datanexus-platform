// =====================================================================
// industry_category.js 行业榜单页「类目」选择（商智本地缓存 + 人工引导）
// ---------------------------------------------------------------------
// 背景（2026-11-01）：行业榜单页（industry-top.html）的「类目」筛选不再由
// 平台行业绑定（细分行业）自动选择，改为沿用用户在本机选择并缓存的类目：
//   1. 缓存文件：<PROFILES_DIR>/<account>/industry-category.json
//      { category: 叶子类目名, path: 完整路径, savedAt }
//   2. 缓存为空时，客户端弹窗征得同意后，在商智页面绘制文字 + 气泡指引，
//      由用户手动选择类目并点击「查询」，完成后把当前选择写入缓存；
//   3. 后续采集直接读取缓存，作为流程组脚本 {{subIndustry}} 的取值。
// 因此本模块提供：缓存读写、页面类目读取、页面指引绘制与等待。
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { accountDir } from './profile.js';
import { logInfo } from './util.js';

/** 行业榜单页地址（与 config.jdszIndustryTop 保持一致） */
export const INDUSTRY_TOP_URL = 'https://jdsz.jd.com/szweb/view/industry/industry-top.html';

const CACHE_FILE = 'industry-category.json';

/** 是否为行业榜单页（industry-top.html，含商品榜单/行业榜单两个流程组页面） */
export function isIndustryTopUrl(url) {
  return /\/industry\/industry-top\.html/i.test(String(url || ''));
}

/** 读取本地类目缓存；无缓存/损坏时返回 null */
export function readIndustryCategory(account) {
  try {
    const file = path.join(accountDir(account), CACHE_FILE);
    const info = JSON.parse(fs.readFileSync(file, 'utf8'));
    const category = String(info.category || '').trim();
    if (!category) return null;
    return {
      category,
      categoryPath: String(info.categoryPath || info.path || category).trim(),
      savedAt: String(info.savedAt || ''),
    };
  } catch (e) {
    return null;
  }
}

/** 写入本地类目缓存（叶子名 + 完整路径） */
export function writeIndustryCategory(account, category, categoryPath) {
  const leaf = String(category || '').trim();
  if (!leaf) throw new Error('类目为空，无法写入缓存');
  const payload = {
    category: leaf,
    categoryPath: String(categoryPath || leaf).trim(),
    savedAt: new Date().toISOString(),
  };
  const dir = accountDir(account);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, CACHE_FILE), JSON.stringify(payload, null, 2), 'utf8');
  return payload;
}

/** 在页面内读取「类目」筛选控件当前值（页面自身的本地缓存会体现在这里） */
export async function readPageCategory(page) {
  if (!page || page.isClosed()) return '';
  return page.evaluate(() => {
    const clean = (s) => (s || '').replace(/\s+/g, ' ').trim();
    for (const item of Array.from(document.querySelectorAll('.jmt--form-item'))) {
      const lab = item.querySelector('.jmt--form-item-label-wrapper') || item;
      if (clean(lab.textContent).indexOf('类目') >= 0) {
        const sel = item.querySelector('.jmt-selector');
        if (sel) return clean(sel.textContent);
      }
    }
    return '';
  }).catch(() => '');
}

/**
 * 在页面绘制指引（横幅 + 气泡），等待用户完成「选择类目 → 点击查询」。
 * 轮询在 Node 侧执行，便于客户端取消（opts.isCancelled）。
 * @returns {Promise<{ok:boolean, category?:string, categoryPath?:string, reason?:string}>}
 */
export async function guideIndustryCategory(page, opts = {}) {
  const timeoutMs = Number(opts.timeoutMs || 300000);
  const isCancelled = typeof opts.isCancelled === 'function' ? opts.isCancelled : () => false;
  if (!page || page.isClosed()) return { ok: false, reason: 'page_closed' };

  await page.evaluate(() => {
    const clean = (s) => (s || '').replace(/\s+/g, ' ').trim();
    // 标准表单项：.jmt--form-item 且标签含「类目」
    function labelBoxItem() {
      for (const item of Array.from(document.querySelectorAll('.jmt--form-item'))) {
        const lab = item.querySelector('.jmt--form-item-label-wrapper') || item;
        if (clean(lab.textContent).indexOf('类目') >= 0) return item;
      }
      return null;
    }
    // 兜底：页面上只写「类目」的短标签节点，向上找最近的下拉控件
    function findSelectNearLabel() {
      for (const el of Array.from(document.querySelectorAll('label,span,div,td'))) {
        const t = clean(el.textContent).replace(/[：:]/g, '');
        if (t.length > 6 || t !== '类目' || el.childElementCount > 0) continue;
        let p = el;
        for (let i = 0; i < 4 && p.parentElement; i++) {
          p = p.parentElement;
          const cand = p.querySelector('.jmt-selector, [class*="selector"], [class*="select"], [role="combobox"]');
          if (cand) return cand;
        }
      }
      return null;
    }
    function catSelector() {
      const item = labelBoxItem();
      if (item) {
        const sel =
          item.querySelector('.jmt-selector') ||
          item.querySelector('[class*="selector"], [class*="select"], [role="combobox"]');
        if (sel) return sel;
      }
      const near = findSelectNearLabel();
      if (near) return near;
      const sels = Array.from(document.querySelectorAll('.jmt-selector')).filter((s) => s.offsetParent !== null);
      return sels.length === 1 ? sels[0] : null;
    }
    // 高亮框范围：优先标准表单项；兜底时只包选择器本身/紧贴它的容器，避免把整行筛选栏挖空
    function catItem() {
      const box = labelBoxItem();
      if (box) return box;
      const sel = catSelector();
      if (!sel) return null;
      const p = sel.parentElement;
      if (p) {
        const pr = p.getBoundingClientRect();
        const sr = sel.getBoundingClientRect();
        if (pr.width <= sr.width + 140 && pr.height <= sr.height + 60) return p;
      }
      return sel;
    }
    function catValue() {
      const sel = catSelector();
      return sel ? clean(sel.textContent) : '';
    }
    function queryButton() {
      return Array.from(document.querySelectorAll('button')).find(
        (b) => b.offsetParent !== null && clean(b.textContent) === '查询',
      ) || null;
    }
    // 判断一次鼠标按下是否落在「类目」选择器附近（不依赖表单结构，兼容弹层按钮/标签）
    function isNearSelector(e) {
      const sel = catSelector();
      if (!sel) return false;
      const r = sel.getBoundingClientRect();
      if (!r.width || !r.height) return false;
      const pad = 36;
      return (
        e.clientX >= r.left - pad &&
        e.clientX <= r.right + pad &&
        e.clientY >= r.top - pad &&
        e.clientY <= r.bottom + pad
      );
    }
    // 检测「类目」下拉展开后的弹层（用户最近一次点开过选择器才检测，避免误判常驻浮层）。
    // 不限定 class 关键词，改用「绝对/固定定位 + 紧邻选择器 + 体量合理」判定，
    // 命中后把遮罩在「选择器 + 弹层」处整体挖洞，下拉列表不会被灰色蒙层压暗。
    function menuPopupRect() {
      const sel = catSelector();
      if (!sel) return null;
      const openedAt = Number(window.__dnCatMenuOpenedAt || 0);
      if (!openedAt || Date.now() - openedAt > 120000) return null;
      const sr = sel.getBoundingClientRect();
      if (!sr.width || !sr.height) return null;
      const vw = window.innerWidth;
      let best = null;
      for (const el of Array.from(document.querySelectorAll('div,ul'))) {
        if (el.closest && el.closest('#dn-cat-guide')) continue;
        if (el.contains(sel)) continue; // 跳过选择器的祖先容器
        const st = getComputedStyle(el);
        if (st.position !== 'absolute' && st.position !== 'fixed') continue;
        if (st.display === 'none' || st.visibility === 'hidden' || Number(st.opacity) === 0) continue;
        const r = el.getBoundingClientRect();
        if (r.width < 100 || r.height < 40 || r.width > 1100 || r.height > 800) continue;
        if (r.width > vw * 0.92) continue;
        // 横向需与选择器重叠或贴合，纵向需位于选择器下方/上方附近
        const overlap = Math.min(r.right, sr.right) - Math.max(r.left, sr.left);
        const nearX = overlap > Math.min(r.width, sr.width) * 0.35 || Math.abs(r.left - sr.left) < 220;
        if (!nearX) continue;
        const below = r.top >= sr.top - 20 && r.top <= sr.bottom + 560;
        const above = r.bottom <= sr.bottom + 20 && r.bottom >= sr.top - 560;
        if (!below && !above) continue;
        const cls = String(el.className || '');
        const z = Number(st.zIndex) || 0;
        let score = 0;
        if (/popup|dropdown|popper|cascader|options|menu|panel|select/i.test(cls)) score += 3;
        if (z >= 100) score += 1;
        if (z >= 1000) score += 2;
        if (!el.childElementCount) continue;
        if (score <= 0) continue;
        if (!best || score > best.score || (score === best.score && r.width * r.height > best.w * best.h)) {
          best = {
            x: r.left, y: r.top, w: r.width, h: r.height,
            left: r.left, right: r.right, top: r.top, bottom: r.bottom,
            score, cls: cls.slice(0, 80),
          };
        }
      }
      return best;
    }

    const old = document.getElementById('dn-cat-guide');
    if (old) old.remove();
    const oldStyle = document.getElementById('dn-cat-guide-style');
    if (oldStyle) oldStyle.remove();
    window.__dnCatQueried = 0;
    window.__dnCatMenuSuppressUntil = 0;
    window.__dnCatMenuOpenedAt = 0;
    if (!window.__dnCatClickBound) {
      window.__dnCatClickBound = true;
      document.addEventListener('click', (e) => {
        const btn = e.target && e.target.closest ? e.target.closest('button, [role="button"], a, span') : null;
        if (btn && clean(btn.textContent) === '查询') window.__dnCatQueried = Date.now();
      }, true);
      // 用户点开「类目」下拉：先临时收起遮罩保证弹层不被压暗，
      // 同时记录交互时间供 layout 检测弹层边界并改挖更大的透明洞。
      // 判定按选择器坐标附近而不是固定结构，兼容按钮/标签不在同一表单项的情况。
      const armMenu = (e) => {
        const item = catItem();
        const hit = (item && item.contains(e.target)) || isNearSelector(e);
        if (!hit) return;
        window.__dnCatMenuSuppressUntil = Date.now() + 20000;
        window.__dnCatMenuOpenedAt = Date.now();
        // 弹层可能在按下后 1s 内才渲染完成，补几次即时重算（无需等 Node 轮询）
        [150, 400, 800, 1400].forEach((ms) =>
          setTimeout(() => {
            if (window.__dnCatGuide) window.__dnCatGuide.snapshot();
          }, ms),
        );
      };
      document.addEventListener('mousedown', armMenu, true);
      document.addEventListener('pointerdown', armMenu, true);
    }

    const style = document.createElement('style');
    style.id = 'dn-cat-guide-style';
    style.textContent = [
      '@keyframes dn-cat-bob{0%,100%{transform:translateY(0)}50%{transform:translateY(10px)}}',
      '@keyframes dn-cat-pulse{0%{box-shadow:0 0 0 0 rgba(124,58,237,.55)}70%{box-shadow:0 0 0 14px rgba(124,58,237,0)}100%{box-shadow:0 0 0 0 rgba(124,58,237,0)}}',
      '#dn-cat-guide,#dn-cat-guide *{box-sizing:border-box;font-family:system-ui,-apple-system,\'PingFang SC\',sans-serif}',
      '.dn-cat-ring{position:absolute;border-radius:12px;pointer-events:none;transition:left .25s ease,top .25s ease,width .25s ease,height .25s ease,border-color .25s ease,box-shadow .25s ease}',
      '.dn-cat-bubble{position:absolute;background:#fff;color:#3f3f46;border:1px solid #ddd6fe;border-radius:12px;padding:8px 12px;font-size:13px;box-shadow:0 8px 24px rgba(15,23,42,.16);white-space:nowrap;transition:opacity .25s ease,transform .25s ease,border-color .25s ease}',
      '.dn-cat-bubble.active{border-color:#7c3aed;box-shadow:0 8px 24px rgba(124,58,237,.28);transform:scale(1.04)}',
      '.dn-cat-bubble.idle{opacity:.55}',
    ].join('\n');
    document.head.appendChild(style);

    const box = document.createElement('div');
    box.id = 'dn-cat-guide';
    box.style.cssText = 'position:fixed;left:0;top:0;width:100%;height:100%;pointer-events:none;z-index:2147483646';
    box.innerHTML = ''
      // 半透明灰色遮罩：用 SVG mask 在「类目」筛选框与「查询」按钮处挖出两个透明洞
      + '<svg id="dn-cat-mask" style="position:absolute;left:0;top:0;transition:opacity .25s ease" width="0" height="0">'
      + '<defs><mask id="dn-cat-mask-def" maskUnits="userSpaceOnUse">'
      + '<rect id="dn-cat-mask-bg" x="0" y="0" fill="#fff"></rect>'
      + '<rect id="dn-cat-hole1" rx="12" ry="12" fill="#000"></rect>'
      + '<rect id="dn-cat-hole2" rx="12" ry="12" fill="#000"></rect>'
      + '</mask></defs>'
      + '<rect id="dn-cat-dim" x="0" y="0" fill="rgba(17,24,39,.55)" mask="url(#dn-cat-mask-def)"></rect>'
      + '</svg>'
      + '<div id="dn-cat-ring1" class="dn-cat-ring"></div>'
      + '<div id="dn-cat-ring2" class="dn-cat-ring"></div>'
      // 动态指向箭头（上下浮动动画，自动朝向当前步骤的目标）
      + '<div id="dn-cat-arrow" style="position:absolute;width:46px;height:56px;margin-left:-23px;'
      + 'animation:dn-cat-bob 1.1s ease-in-out infinite;filter:drop-shadow(0 8px 14px rgba(124,58,237,.45));'
      + 'transition:left .3s ease,top .3s ease,opacity .25s ease">'
      + '<svg id="dn-cat-arrow-svg" width="46" height="56" viewBox="0 0 46 56" style="display:block;transform-origin:center;transition:transform .3s ease">'
      + '<path d="M23 54 L6 34 H18 V3 H28 V34 H40 Z" fill="#7c3aed"></path></svg></div>'
      + '<div id="dn-cat-bubble1" class="dn-cat-bubble">① 在这里选择行业类目</div>'
      + '<div id="dn-cat-bubble2" class="dn-cat-bubble">② 选好后点「查询」</div>'
      + '<div id="dn-cat-banner" style="position:absolute;left:50%;top:18px;transform:translateX(-50%);'
      + 'background:linear-gradient(135deg,#4338ca,#6d28d9);color:#fff;border-radius:14px;'
      + 'padding:12px 18px;box-shadow:0 10px 30px rgba(67,56,202,.35);'
      + 'font-size:14px;line-height:1.6;max-width:640px;text-align:center;transition:top .25s ease,bottom .25s ease;">'
      + '<b>请先选择您的行业类目</b>'
      + '<div id="dn-cat-step" style="font-size:12.5px;opacity:.92;margin-top:4px">'
      + '第 1 步 / 共 2 步：点击高亮的「类目」筛选框，选择与店铺一致的类目</div>'
      + '<div style="font-size:12px;opacity:.8;margin-top:2px">选择会同步保存到您的行业数据，以后采集自动沿用</div>'
      + '</div>';
    document.body.appendChild(box);

    function padRect(el, pad) {
      if (!el) return null;
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height) return null;
      return {
        x: Math.max(0, r.left - pad),
        y: Math.max(0, r.top - pad),
        w: r.width + pad * 2,
        h: r.height + pad * 2,
        left: r.left,
        right: r.right,
        top: r.top,
        bottom: r.bottom,
        cx: r.left + r.width / 2,
      };
    }
    function setHole(el, rr) {
      if (!el) return;
      if (!rr) {
        el.setAttribute('width', '0');
        el.setAttribute('height', '0');
        return;
      }
      el.setAttribute('x', String(rr.x));
      el.setAttribute('y', String(rr.y));
      el.setAttribute('width', String(rr.w));
      el.setAttribute('height', String(rr.h));
    }
    function setRing(el, rr, active) {
      if (!el) return;
      if (!rr) {
        el.style.display = 'none';
        return;
      }
      el.style.display = 'block';
      el.style.left = rr.x + 'px';
      el.style.top = rr.y + 'px';
      el.style.width = rr.w + 'px';
      el.style.height = rr.h + 'px';
      el.style.border = active ? '2px solid #7c3aed' : '2px dashed rgba(255,255,255,.7)';
      el.style.boxShadow = active ? '0 0 0 4px rgba(124,58,237,.18),0 0 22px rgba(124,58,237,.5)' : 'none';
      el.style.animation = active ? 'dn-cat-pulse 1.8s ease-out infinite' : 'none';
    }
    function setBubble(el, rr, active, belowArrow) {
      if (!el) return;
      if (!rr) {
        el.style.display = 'none';
        return;
      }
      el.style.display = 'block';
      // 气泡统一放在目标下方；若箭头也在下方，则整体右移避开箭头
      el.style.left = (belowArrow ? rr.cx + 34 : rr.left) + 'px';
      el.style.top = rr.bottom + 12 + 'px';
      el.classList.toggle('active', !!active);
      el.classList.toggle('idle', !active);
    }

    function layout() {
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      const item = catItem();
      const btn = queryButton();
      const value = catValue();
      const queried = window.__dnCatQueried;
      if (value) window.__dnCatMenuSuppressUntil = 0;

      const itemRect = padRect(item, 8);
      const btnRect = padRect(btn, 8);
      const menuRect = menuPopupRect();
      const menuOpen = !!menuRect;
      // 点开下拉、但还没检测到弹层时先整屏收起遮罩；检测到弹层后恢复遮罩并改挖大洞
      const suppress = !menuOpen && Date.now() < window.__dnCatMenuSuppressUntil;

      // 弹层展开：把「类目选择器 + 下拉列表」合成一个透明洞，其余区域仍保持半透明灰遮罩
      let hole1 = itemRect;
      if (menuOpen && itemRect && menuRect) {
        const x = Math.min(itemRect.x, menuRect.x);
        const y = Math.min(itemRect.y, menuRect.y);
        const right = Math.max(itemRect.x + itemRect.w, menuRect.x + menuRect.w);
        const bottom = Math.max(itemRect.y + itemRect.h, menuRect.y + menuRect.h);
        hole1 = {
          x,
          y,
          w: right - x,
          h: bottom - y,
          left: itemRect.left,
          right: itemRect.right,
          top: itemRect.top,
          bottom: itemRect.bottom,
          cx: itemRect.cx,
        };
      }

      const svg = document.getElementById('dn-cat-mask');
      const bg = document.getElementById('dn-cat-mask-bg');
      const dim = document.getElementById('dn-cat-dim');
      if (svg && bg && dim) {
        svg.setAttribute('width', String(vw));
        svg.setAttribute('height', String(vh));
        bg.setAttribute('width', String(vw));
        bg.setAttribute('height', String(vh));
        dim.setAttribute('width', String(vw));
        dim.setAttribute('height', String(vh));
        svg.style.opacity = suppress ? '0' : '1';
      }

      setHole(document.getElementById('dn-cat-hole1'), suppress ? null : hole1);
      setHole(document.getElementById('dn-cat-hole2'), suppress ? null : btnRect);
      setRing(document.getElementById('dn-cat-ring1'), itemRect, !value && !queried);
      setRing(document.getElementById('dn-cat-ring2'), btnRect, !!value && !queried);

      // 步骤：未选类目 → 指向类目框；已选未查询 → 指向查询按钮；下拉展开时不打扰
      const activeRect = queried ? null : value ? btnRect : itemRect;
      const arrow = document.getElementById('dn-cat-arrow');
      const arrowSvg = document.getElementById('dn-cat-arrow-svg');
      if (arrow && arrowSvg) {
        if (!activeRect || suppress || menuOpen) {
          arrow.style.opacity = '0';
        } else {
          const above = activeRect.y >= 70;
          arrow.style.opacity = '1';
          arrow.style.left = activeRect.cx + 'px';
          arrow.style.top = (above ? activeRect.y - 62 : activeRect.y + activeRect.h + 8) + 'px';
          arrowSvg.style.transform = above ? 'rotate(0deg)' : 'rotate(180deg)';
        }
      }

      // 横幅放到目标的对侧：目标靠近顶部时横幅放底部，避免与箭头/高亮区重叠；
      // 下拉展开时避开弹层区域（弹层靠上则横幅放底部，否则放顶部）
      const banner = document.getElementById('dn-cat-banner');
      if (banner) {
        const atBottom = menuOpen
          ? menuRect
            ? menuRect.top < 140
            : false
          : !activeRect || activeRect.top < 220;
        banner.style.top = atBottom ? 'auto' : '18px';
        banner.style.bottom = atBottom ? '18px' : 'auto';
      }

      const bubble1 = document.getElementById('dn-cat-bubble1');
      const bubble2 = document.getElementById('dn-cat-bubble2');
      // 用空字符串让 .active/.idle 类控制透明度，仅在需要隐藏时写 inline 0
      if (bubble1) bubble1.style.opacity = suppress || menuOpen || !!value ? '0' : '';
      if (bubble2) bubble2.style.opacity = menuOpen ? '0' : '';
      // 目标贴近顶部时箭头改放下方，气泡右移避让
      const itemBelow = itemRect ? itemRect.top <= 96 : false;
      const btnBelow = btnRect ? btnRect.top <= 96 : false;
      setBubble(bubble1, itemRect, !value && !queried, itemBelow);
      setBubble(bubble2, btnRect, !!value && !queried, btnBelow);

      const step = document.getElementById('dn-cat-step');
      if (step) {
        step.textContent = queried
          ? '已完成选择，正在继续…'
          : menuOpen
            ? '请在下拉列表中选择与店铺一致的类目（下拉区域已高亮，不会被遮罩遮挡）'
            : value
              ? '第 2 步 / 共 2 步：已选择「' + value + '」，请点击高亮的「查询」'
              : '第 1 步 / 共 2 步：点击高亮的「类目」筛选框，选择与店铺一致的类目';
      }
    }
    window.__dnCatGuide = {
      snapshot: () => {
        layout();
        const sel = catSelector();
        const menu = menuPopupRect();
        return {
          value: catValue(),
          queried: window.__dnCatQueried,
          hasSelector: !!sel,
          menuOpen: !!menu,
          menuInfo: menu ? { cls: menu.cls, w: Math.round(menu.w), h: Math.round(menu.h) } : null,
        };
      },
    };
    layout();
    // 页面滚动/尺寸变化时重算遮罩挖洞位置
    if (!window.__dnCatResizeBound) {
      window.__dnCatResizeBound = true;
      window.addEventListener('resize', () => window.__dnCatGuide && window.__dnCatGuide.snapshot(), { passive: true });
      window.addEventListener('scroll', () => window.__dnCatGuide && window.__dnCatGuide.snapshot(), { passive: true, capture: true });
    }
  });

  const startedAt = Date.now();
  const shouldForce = typeof opts.shouldForce === 'function' ? opts.shouldForce : () => false;
  // 页面可能在点「查询」后刷新，导致快照丢失：Node 侧缓存最后一次看到的类目与是否点过查询
  let lastValue = '';
  let sawQueried = false;
  const finishOk = async (raw) => {
    await cleanupGuide(page);
    const pathText = String(raw || '').trim();
    const parts = pathText.split('>').map((s) => s.trim()).filter(Boolean);
    return { ok: true, category: parts[parts.length - 1] || pathText, categoryPath: pathText };
  };
  try {
    let menuLogged = false;
    while (Date.now() - startedAt < timeoutMs) {
      if (isCancelled()) {
        await cleanupGuide(page);
        return { ok: false, reason: 'cancelled' };
      }
      const snap = await page
        .evaluate(() =>
          window.__dnCatGuide
            ? window.__dnCatGuide.snapshot()
            : { value: '', queried: 0, hasSelector: false, menuOpen: false },
        )
        .catch(() => ({ value: '', queried: 0, hasSelector: false, menuOpen: false }));
      if (snap) {
        if (String(snap.value || '').trim()) lastValue = String(snap.value).trim();
        if (snap.queried) sawQueried = true;
        // 首次识别到下拉弹层时打印一行，便于真机排查遮罩洞是否命中真实弹层
        if (snap.menuOpen && !menuLogged) {
          menuLogged = true;
          const info = snap.menuInfo || {};
          logInfo(
            `[industry-category] 检测到类目下拉弹层 class=${info.cls || ''} 尺寸=${info.w || 0}x${info.h || 0}`,
          );
        } else if (!snap.menuOpen) {
          menuLogged = false;
        }
      }
      const value = String((snap && snap.value) || lastValue || '').trim();
      if (value && (sawQueried || (snap && snap.queried))) {
        return await finishOk(value);
      }
      // 客户端「我已选好并点击查询」：直接读取页面当前类目，避免页面结构导致自动识别失败
      if (shouldForce()) {
        const current = String((await readPageCategory(page)) || lastValue || '').trim();
        if (current) return await finishOk(current);
        await cleanupGuide(page);
        return { ok: false, reason: 'no_category' };
      }
      await new Promise((r) => setTimeout(r, 800));
    }
  } catch (e) {
    await cleanupGuide(page);
    return { ok: false, reason: e.message || 'guide_failed' };
  }
  await cleanupGuide(page);
  return { ok: false, reason: 'timeout' };
}

async function cleanupGuide(page) {
  try {
    await page.evaluate(() => {
      const box = document.getElementById('dn-cat-guide');
      if (box) box.remove();
      const style = document.getElementById('dn-cat-guide-style');
      if (style) style.remove();
      window.__dnCatGuide = null;
      window.__dnCatMenuSuppressUntil = 0;
      window.__dnCatMenuOpenedAt = 0;
    });
  } catch (e) {
    /* 页面已关闭等场景忽略 */
  }
}
