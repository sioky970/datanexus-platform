// =====================================================================
// datepicker.js · 日期过滤（选择「昨日」口径）
// ---------------------------------------------------------------------
// 从 collector.js 抽出的可复用日期选择模块，供两处共用：
//   ① 流程组逐页采集（collector.js 的 collectFlowPage / 补采）——生产链路；
//   ② 客户端 sidecar 调试通道 /browser/date-filter——「采集流程编辑器」的
//      「日期过滤」环节（sidecar/src/browser.js 直接调用本模块）。
//
// 策略顺序（自定义 dateScript 优先，其后内置策略）：
//   A. 直接点「昨日/昨天」快捷选项（页面已渲染该选项时最轻量）
//   J. 商智新版日期控件（jdsz.jd.com）：点粒度标签「天」（ComboDatePicker 的 li）
//      打开日期弹窗 → 在弹窗中点「昨日」。⭐本次新增，专治商智下拉日期组件。
//   B. 打开日期范围触发器（可见的 YYYY-MM-DD 元素）→ 再点「昨日/昨天」
//   C. 向日期输入框填入昨日 → 触发「查询/确定/确认/搜索」
//   D. 兜底：打开日历后直接点昨日天号
// 每一步都以 pageShowsYesterday 校验为准（页面未真正切到昨日则继续下一策略）。
// =====================================================================

import { sleep } from './util.js';
import {
  clickTextAcrossFramesJs,
  pageShowsYesterdayJs,
  CLICK_DATE_TRIGGER_JS,
  clickCalendarDayJs,
  fillDateInputsJs,
} from './scripts.js';

// 校验页面当前展示日期是否已含昨日
export async function pageShowsYesterday(page, yesterday) {
  try {
    return !!(await page.evaluate(pageShowsYesterdayJs(yesterday)));
  } catch (e) {
    return false;
  }
}

// 轮询等待日期控件切到昨日：切换日期会触发页面异步重载，单次判断容易漏判
async function waitShowsYesterday(page, yesterday, timeoutMs = 3000) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    if (await pageShowsYesterday(page, yesterday)) return true;
    if (Date.now() >= deadline) return false;
    await sleep(300);
  }
}

// 跨 frame 点击文本
async function clickText(page, text, index = 0) {
  try {
    const r = await page.evaluate(clickTextAcrossFramesJs(text, index));
    return String(r || '').includes('clicked');
  } catch (e) {
    return false;
  }
}

// 商智新版日期控件专用脚本（策略 J，页面端 async 执行）：
// 1) 点粒度标签「天」（li[data-component-name="ComboDatePicker"] / .jmt-combo-date-picker-list-tag）
//    打开日期弹窗；若无该标签则回退为点日期范围触发器；
// 2) 在弹窗 li 中点「昨日/昨天」。
// 返回 JSON 字符串：{ ok, action, opened, reason }，便于日志与编辑器回显。
export function jdszPickYesterdayJs(yesterday) {
  return `(async function(){
    const y = ${JSON.stringify(yesterday)};
    const wait = (ms) => new Promise((r) => setTimeout(r, ms));
    const visible = (el) => {
      if (!el || el.nodeType !== 1) return false;
      const r = el.getBoundingClientRect();
      if (!r || (r.width <= 0 && r.height <= 0)) return false;
      const vw = el.ownerDocument.defaultView || window;
      const st = vw.getComputedStyle(el);
      return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0;
    };
    const docs = [];
    (function walk(d){ docs.push(d); for (const f of d.querySelectorAll('iframe')) { try { if (f.contentDocument && f.contentDocument !== d) walk(f.contentDocument); } catch(e){} } })(document);

    // ── 1) 打开日期弹窗 ──
    let opened = '';
    for (const doc of docs) {
      const tags = doc.querySelectorAll('li[data-component-name="ComboDatePicker"], li.jmt-combo-date-picker-list-tag');
      for (const el of tags) {
        if ((el.textContent || '').trim() === '天' && visible(el)) {
          try { el.click(); } catch (e) { continue; }
          opened = 'granularity_tag:天';
          break;
        }
      }
      if (opened) break;
    }
    // 本策略**只**处理商智日期控件：未找到粒度标签即直接返回（不点任何其他元素），
    // 以保证在非商智页面上是无副作用的空操作，可安全地排在策略 A 之前。
    if (!opened) return JSON.stringify({ ok: false, reason: 'no_jdsz_tag' });
    await wait(700);

    // ── 2) 在弹窗中点「昨日」（li/div/span 均可，商智不同版本标签名不一） ──
    for (const doc of docs) {
      const all = doc.querySelectorAll('li,div,span,a,button');
      for (const el of all) {
        if (el.childElementCount > 0) continue;
        const t = (el.textContent || '').trim();
        if ((t === '昨日' || t === '昨天') && visible(el)) {
          try { el.click(); } catch (e) { continue; }
          return JSON.stringify({ ok: true, action: 'click_yesterday', opened });
        }
      }
    }
    // ── 3) 未命中：回传弹窗内可见选项清单 + 面板计数 ──
    // 供「采集流程编辑器」阶段结果直接展示，便于据实调整选择器（页面 DOM 差异在于此）
    const seen = [];
    let panels = 0;
    for (const doc of docs) {
      const cands = doc.querySelectorAll('[class*="picker"],[class*="dropdown"],[class*="popup"],[class*="combo"],[role="dialog"]');
      for (const pe of cands) {
        if (!visible(pe)) continue;
        panels += 1;
        const opts = pe.querySelectorAll('li,div,span,a,button');
        for (const le of opts) {
          if (le.childElementCount > 0) continue;
          const lt = (le.textContent || '').trim();
          if (lt && lt.length <= 12 && seen.indexOf(lt) === -1) seen.push(lt);
        }
      }
    }
    return JSON.stringify({ ok: false, reason: 'no_yesterday_option', opened, panels, seen: seen.slice(0, 24) });
  })()`;
}

// 执行策略 J，返回 { ok, action, opened, reason } 或 null（脚本异常）
async function tryJdszPick(page, yesterday) {
  try {
    const raw = await page.evaluate(jdszPickYesterdayJs(yesterday));
    const d = typeof raw === 'string' ? JSON.parse(raw) : raw;
    return d || null;
  } catch (e) {
    return null;
  }
}

/**
 * 选择「昨日」：自定义 dateScript 优先，否则按 A→J→B→C→D 内置策略兜底。
 * @param {import('playwright').Page} page 目标页
 * @param {string} yesterday 昨日日期 YYYY-MM-DD
 * @param {string} [customDateScript] 页面级自定义日期脚本（优先执行）
 * @returns {Promise<string>} 人类可读的执行结果描述（供日志/编辑器回显；空串=未做任何事）
 */
export async function selectYesterday(page, yesterday, customDateScript) {
  if (customDateScript && customDateScript.trim()) {
    try {
      await page.evaluate(customDateScript);
    } catch (e) { /* 自定义脚本失败继续 */ }
    await sleep(800);
    if (await waitShowsYesterday(page, yesterday)) {
      return `已执行自定义日期脚本，页面日期已确认切换至 ${yesterday}`;
    }
    return `已执行自定义日期脚本，但未验证到日期切换（${yesterday}）`;
  }
  const day = yesterday.split('-')[2] || '';
  let last = '';

  // 策略J：商智新版日期控件（点粒度标签「天」打开日期弹窗 → 点「昨日」）。
  // **排在策略 A 之前**：商智页面里「昨日」字样大量出现在图例/表格/对比文案中，
  // 先跑通用文本点击极易假命中（2026-10-14 实测）；本策略只认日期控件，
  // 在非商智页面上是无副作用的空操作（no_jdsz_tag）。
  const j = await tryJdszPick(page, yesterday);
  let jDiag = '';
  if (j && j.ok) {
    await sleep(600);
    if (await waitShowsYesterday(page, yesterday)) {
      await sleep(800);
      return `已经商智日期控件选择「昨日」（${j.opened}），页面日期已确认切换至 ${yesterday}`;
    }
    last = `已经商智日期控件点「昨日」但未验证到日期切换（${j.opened}）`;
  } else if (j && j.reason && j.reason !== 'no_jdsz_tag') {
    // 命中商智控件但未见「昨日」选项：回传弹窗可见选项，便于据实调整选择器
    const seen = Array.isArray(j.seen) && j.seen.length ? `，可见选项[${j.seen.join(' / ')}]` : '';
    jDiag = `（商智日期控件：${j.reason}${j.opened ? '，已点' + j.opened : ''}，可见面板 ${j.panels || 0} 个${seen}）`;
    last = jDiag;
  }

  // 策略A：直接点击「昨日/昨天」快捷选项
  for (const label of ['昨日', '昨天']) {
    if (await clickText(page, label, 0)) {
      await sleep(400);
      if (await waitShowsYesterday(page, yesterday)) {
        await sleep(800);
        return `已点「${label}」，页面日期已确认切换至 ${yesterday}${jDiag}`;
      }
      last = `已点「${label}」快捷选项，但未验证到日期切换`;
    }
  }

  // 策略B：点击日期范围触发器打开下拉 → 再点「昨日/昨天」
  let trig = '';
  try {
    trig = String(await page.evaluate(CLICK_DATE_TRIGGER_JS) || '');
  } catch (e) { /* 忽略 */ }
  if (!trig.startsWith('not_found') && !trig.startsWith('err')) {
    await sleep(400);
    for (const label of ['昨日', '昨天']) {
      if (await clickText(page, label, 0)) {
        await sleep(400);
        if (await waitShowsYesterday(page, yesterday)) {
          await sleep(800);
          return `已打开日期选择并点「${label}」，页面日期已确认切换至 ${yesterday}`;
        }
        last = `已点「${label}」但未验证到日期切换`;
      }
    }
  }

  // 策略C：向日期输入框填入昨日，再触发「查询/确定/确认/搜索」
  let filled = false;
  try {
    const r = String(await page.evaluate(fillDateInputsJs(yesterday)) || '');
    if (r.includes('filled')) {
      filled = true;
      last = `已向日期输入框填入 ${yesterday}`;
      for (const label of ['查询', '确定', '确认', '搜索']) {
        if (await clickText(page, label, 0)) {
          await sleep(400);
          if (await waitShowsYesterday(page, yesterday)) {
            await sleep(800);
            return `已填入 ${yesterday} 并点「${label}」，页面日期已确认切换`;
          }
        }
      }
    }
  } catch (e) { /* 忽略 */ }

  // 策略D：兜底——打开日历后直接点昨日天号
  if (filled || trig.startsWith('clicked')) {
    if (!trig.startsWith('clicked')) {
      try {
        await page.evaluate(CLICK_DATE_TRIGGER_JS);
      } catch (e) { /* 忽略 */ }
      await sleep(400);
    }
    try {
      const r = String(await page.evaluate(clickCalendarDayJs(day)) || '');
      if (r.includes('clicked')) {
        await sleep(500);
        if (await waitShowsYesterday(page, yesterday)) {
          await sleep(800);
          return `已在日历中点击昨日（${day} 日），页面日期已确认切换至 ${yesterday}`;
        }
        last = `已在日历中点击昨日（${day} 日）但未验证到日期切换`;
      }
    } catch (e) { /* 忽略 */ }
  }

  // 所有策略都没通过严格校验：商智页面首屏异步渲染时点击常落空，
  // 整页重载后重试一次日期控件（其余页面无该控件则不做无意义重载）。
  let hasJdszControl = false;
  try {
    hasJdszControl = !!(await page.evaluate(
      `!!document.querySelector('li[data-component-name="ComboDatePicker"], li.jmt-combo-date-picker-list-tag, [class*="ComboDatePicker"]')`
    ));
  } catch (e) { /* 忽略 */ }
  if (hasJdszControl) {
    try {
      await page.reload({ waitUntil: 'domcontentloaded' });
      await sleep(1500);
    } catch (e) { /* 忽略 */ }
    const retry = await tryJdszPick(page, yesterday);
    if (retry && retry.ok && await waitShowsYesterday(page, yesterday)) {
      await sleep(800);
      return `重载页面后经商智日期控件选择「昨日」（${retry.opened}），页面日期已确认切换至 ${yesterday}`;
    }
    last = `${last ? last + '；' : ''}重载页面后重试日期切换仍未生效`;
  }

  return last;
}
