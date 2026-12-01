/**
 * 章节选中 + AI 问答层（2026-11-26，星图测试版专用）
 *
 * 挂在页面内容容器旁（StarMapShell 页面区 / PagePeekOverlay 弹窗体 / ForesightPanel
 * 滚动主体），自动把容器内的 <section> 元素识别为「章节」，章节内再解析二级单元：
 * - 优先取页面显式标注的 `data-ai-section` 容器（报告卡片等，标题不是 h2/h3）；
 * - 否则按标题（h2/h3/h4）切分「标题 → 下一标题」的范围；
 * - 整章仅在既无锚点也无标题切分时兜底。
 * 悬停 → 二级单元逐块虚线描边 + 首块右上角「问 AI」角标；
 * 点角标 → 实线描边，右下对话窗口直接弹出（无二次确认）；
 * 关闭对话窗后出现底部浮动条，用于重新打开对话或取消选中。
 *
 * 颗粒度说明（2026-11-26 F006）：二级单元优先取 `data-ai-section` 标注（报告卡片
 * 的标题是样式化 <p>，标题切分识别不到），无标注时回退标题切分；选择框改为逐块
 * 内联 outline（并集覆盖层会被 fixed/sticky 块污染，实测表现为悬停无框）。
 *
 * 为什么走 DOM 扫描而不是改页面代码：20+ 个行星页面共用 <section> 章节结构
 * （AnalysisPanel / JdTraffic / MarketIndex / IndustryData / ForesightPanel …），
 * 一处实现全局生效、页面代码零改动；不用 section 结构的内容自然不参与交互。
 *
 * AI 通道：POST /api/ai/execute（平台 AI 中转），范围文本作为 system 上下文，
 * 对话历史随每轮全部携带（多轮记忆）。上下文在每次发送时重新提取，保证最新。
 *
 * 视觉一律 portal 到 body + fixed 定位：与 OverlayShell 同一理由，避开星图的
 * transform 与 stacking context；z（125/130）高于浮层（120），对话窗在弹窗之上。
 */

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { Loader2, SendHorizonal, Sparkles, X } from "lucide-react";
import { apiJSON } from "../lib/api-fetch";
import { useTheme } from "@/hooks/useTheme";

const ACCENT = "#f472b6";
/** 章节文本上下文上限（≈3k token，chat_fast 上下文足够） */
const MAX_CTX_CHARS = 12000;

const HEADINGS_SEL = "h2, h3, h4";
/**
 * 显式二级容器标记：页面上用 `data-ai-section` 标注「可独立选中的二级章节」。
 * 报告卡片（AnalysisPanel 的 SectionCard）标题是样式化 <p>、没有 h2/h3，
 * 靠标题切分识别不到，只能由页面显式标注。
 */
const ANCHOR_SEL = "[data-ai-section]";
/** 二级范围的候选块（顶层过滤后用于描边与 innerText） */
const BLOCK_SEL = "h2, h3, h4, p, ul, ol, table, blockquote, hr, pre, div, figure, svg, img, canvas";

interface ChatMsg {
  role: "user" | "assistant";
  content: string;
}

/** 一个可选中单元：整章（无标题切分）或章内某个二级范围 */
interface Chapter {
  section: HTMLElement;
  /** 二级范围起始标题；null = 整章或章节开头（标题 + 概览） */
  start: HTMLElement | null;
  /** 范围结束标题（不含）；null = 到章节末尾 */
  end: HTMLElement | null;
  /** 范围内的顶层块；整章时为 [section] */
  blocks: HTMLElement[];
  /** 展示标题（二级范围 = 章节标题 · 小节标题） */
  title: string;
  /** 解析时刻：整章态允许报告懒加载出小节标题后重算（见 onOver 快路径） */
  resolvedAt: number;
}

interface SectionQALayerProps {
  /** 章节扫描容器（页面区 / 弹窗体 / 滚动主体） */
  targetRef: RefObject<HTMLElement | null>;
  /** 页面名，进入对话上下文与窗口副标题 */
  pageTitle: string;
  /** false 时不启用（如星图打开时的页面区） */
  enabled?: boolean;
  /** 视觉色调：auto 跟随主题；dark 强制深色（谋势面板等自带深色场景） */
  tone?: "auto" | "dark";
}

/** 章节标题提取：优先中文 heading，其次中文粗体，再其次任意 heading，最后兜底 */
function extractTitle(el: HTMLElement, fallbackIndex: number): string {
  const clean = (s: string) => s.replace(/\s+/g, " ").trim();
  const headings = Array.from(el.querySelectorAll("h2, h3, h4"));
  for (const h of headings) {
    const t = clean(h.textContent || "");
    if (t && /[\u4e00-\u9fa5]/.test(t)) return t.slice(0, 24);
  }
  for (const b of el.querySelectorAll<HTMLElement>('[class*="font-bold"], [class*="font-semibold"]')) {
    const t = clean(b.textContent || "");
    if (t && t.length <= 24 && /[\u4e00-\u9fa5]/.test(t)) return t;
  }
  for (const h of headings) {
    const t = clean(h.textContent || "");
    if (t) return t.slice(0, 24);
  }
  return `第 ${fallbackIndex + 1} 章`;
}

/** 二级范围的顶层块：start（含）到 end（不含）之间；两者皆空 = 整章 */
function computeBlocks(
  section: HTMLElement,
  start: HTMLElement | null,
  end: HTMLElement | null,
): HTMLElement[] {
  if (!start && !end) return [section];
  const out: HTMLElement[] = [];
  for (const el of section.querySelectorAll<HTMLElement>(BLOCK_SEL)) {
    if (start) {
      // start 的祖先块会向下越界（含 start 之前的内容），排除
      if (el !== start && el.contains(start)) continue;
      const inFrom =
        el === start ||
        start.contains(el) ||
        (start.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
      if (!inFrom) continue;
    }
    if (end) {
      // end 及其祖先块会向上越界（含 end 之后的内容），排除
      if (el === end || el.contains(end)) continue;
      // 只留 end 之前的块：end 跟在 el 之后才说明 el 在范围内。
      // ⚠️ 方向别写反：a.compareDocumentPosition(b) 的 PRECEDING 位是「b 在 a 之前」，
      // 误用会把整段范围倒过来，选择框画到下一个标题之后（常在视口外，表现为无框可选）。
      if ((el.compareDocumentPosition(end) & Node.DOCUMENT_POSITION_FOLLOWING) === 0) continue;
    }
    // 只留顶层块：避免 innerText 父子重复（文档序遍历，祖先必先于子孙出现）
    if (out.some((o) => o.contains(el))) continue;
    out.push(el);
  }
  if (start && !out.includes(start)) out.unshift(start);
  return out.length ? out : [section];
}

/**
 * 解析悬停目标所属的可选中单元，优先级：
 * ① 显式标记的二级容器（`data-ai-section`，如报告卡片）—— 命中则只选该容器；
 * ② 章节内 <2 个标题 → 整章；
 * ③ 否则按标题切二级范围：第 k 个标题（k≥1，首个视为章节标题）到第 k+1 个之间，
 *    章节开头到第二个标题之间为「概览」范围。
 */
function resolveChapter(section: HTMLElement, target: Element): Chapter {
  const sectionTitle = extractTitle(section, 0);

  // ① 显式二级容器：只取本章直属的锚点（排除嵌套 section 里的）
  const anchors = Array.from(section.querySelectorAll<HTMLElement>(ANCHOR_SEL)).filter(
    (el) => el.closest("section") === section,
  );
  if (anchors.length > 0) {
    const hit = anchors.find((a) => a === target || a.contains(target));
    if (hit) {
      const own = extractTitle(hit, 0);
      return {
        section,
        start: hit,
        end: null,
        blocks: [hit],
        title: own && own !== sectionTitle ? `${sectionTitle} · ${own}` : sectionTitle,
        resolvedAt: performance.now(),
      };
    }
    // 落在锚点之外（章节头部、概览卡等）：不提供整章兜底，
    // 避免用户以为选中了某张卡片、实际带上去的是整章数据
    if (anchors.length >= 2) {
      return { section, start: null, end: null, blocks: [], title: sectionTitle, resolvedAt: performance.now() };
    }
  }

  const headings = Array.from(section.querySelectorAll<HTMLElement>(HEADINGS_SEL));
  if (headings.length < 2) {
    return { section, start: null, end: null, blocks: [section], title: sectionTitle, resolvedAt: performance.now() };
  }
  let start: HTMLElement | null = null;
  for (let k = 1; k < headings.length; k++) {
    const h = headings[k];
    if (target === h || h.contains(target) || (h.compareDocumentPosition(target) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0) {
      start = h;
    } else {
      break;
    }
  }
  let end: HTMLElement | null;
  let title = sectionTitle;
  if (start) {
    const idx = headings.indexOf(start);
    end = idx + 1 < headings.length ? headings[idx + 1] : null;
    const t = (start.textContent || "").replace(/\s+/g, " ").trim().slice(0, 24);
    title = t ? `${sectionTitle} · ${t}` : sectionTitle;
  } else {
    end = headings[1];
  }
  return { section, start, end, blocks: computeBlocks(section, start, end), title, resolvedAt: performance.now() };
}

/** 范围文本（AI 上下文）：顶层块 innerText 拼接，清洗 + 截断 */
function computeContextText(ch: Chapter): string {
  const blocks = ch.blocks.filter((b) => b.isConnected);
  const source = blocks.length ? blocks : [ch.section];
  return source
    .map((el) => el.innerText || "")
    .join("\n")
    .replace(/[ \t]+\n/g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
    .slice(0, MAX_CTX_CHARS);
}

/* ────────────────────────── 对话气泡 Markdown 渲染 ──────────────────────────
 * AI 回复是 Markdown 文本（**加粗**、列表、表格…），不能按纯文本直出（会出现
 * 满屏 ** 号）。AnalysisPanel 的 renderMarkdown 是报告专用：表格会转成图表、
 * 字号偏大，塞进 400px 对话窗不合适，这里做一份对话尺寸的轻量渲染。
 */

/** 行内元素：加粗 / 斜体 / 行内代码 / 链接 */
function renderChatInline(text: string): ReactNode[] {
  const parts = text.split(/(\*\*[^*]+\*\*|\*[^*\n]+\*|`[^`\n]+`|\[[^\]]+\]\([^)\s]+\))/g);
  return parts.map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      return <strong key={i} className="font-semibold">{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("*") && part.endsWith("*") && part.length > 2) {
      return <em key={i}>{part.slice(1, -1)}</em>;
    }
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      return (
        <code key={i} className="rounded bg-black/10 px-1 py-[1px] font-mono text-[11.5px] dark:bg-white/10">
          {part.slice(1, -1)}
        </code>
      );
    }
    const link = part.match(/^\[([^\]]+)\]\(([^)\s]+)\)$/);
    if (link) {
      return (
        <a key={i} href={link[2]} target="_blank" rel="noopener noreferrer" className="underline opacity-80 hover:opacity-100">
          {link[1]}
        </a>
      );
    }
    return part;
  });
}

/** 块级结构：标题 / 列表 / 引用 / 分割线 / 表格 / 代码块，字号按对话窗收小 */
function renderChatMarkdown(text: string): ReactNode[] {
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  const nodes: ReactNode[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const t = line.trim();
    if (t === "") { nodes.push(<div key={`sp${i}`} className="h-1.5" />); i++; continue; }
    if (/^---+$/.test(t)) { nodes.push(<hr key={`hr${i}`} className="my-2 border-current/15" />); i++; continue; }
    // 代码块 ```…```
    if (t.startsWith("```")) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) { codeLines.push(lines[i]); i++; }
      i++; // 跳过收尾 ```
      nodes.push(
        <pre key={`code${i}`} className="sm-scroll my-1.5 overflow-x-auto rounded-lg bg-black/10 px-2.5 py-2 font-mono text-[11.5px] leading-relaxed dark:bg-white/8">
          {codeLines.join("\n")}
        </pre>
      );
      continue;
    }
    // 引用
    if (t.startsWith("> ")) {
      const quote: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith("> ")) { quote.push(lines[i].trim().slice(2)); i++; }
      nodes.push(
        <blockquote key={`bq${i}`} className="my-1.5 border-l-2 border-current/30 bg-current/5 py-1 pl-2.5 pr-1.5 text-[12px] opacity-85">
          {quote.map((q, qi) => <p key={qi}>{renderChatInline(q)}</p>)}
        </blockquote>
      );
      continue;
    }
    // 表格：| a | b |（第二行分隔行丢弃，首行按表头渲染）
    if (t.startsWith("|") && t.endsWith("|")) {
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim().startsWith("|")) {
        const cells = lines[i].trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());
        if (!cells.every((c) => /^:?-{2,}:?$/.test(c) || c === "")) rows.push(cells);
        i++;
      }
      if (rows.length > 0) {
        nodes.push(
          <div key={`tb${i}`} className="sm-scroll my-1.5 overflow-x-auto rounded-lg">
            <table className="w-full border-collapse text-[11.5px]">
              <tbody>
                {rows.map((row, ri) => (
                  <tr key={ri} className={ri === 0 ? "font-semibold" : ""}>
                    {row.map((cell, ci) => (
                      <td
                        key={ci}
                        className={`border border-current/15 px-2 py-1 ${ri === 0 ? "bg-current/8" : ""}`}
                      >
                        {renderChatInline(cell)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
      }
      continue;
    }
    // 有序列表
    if (/^\d+[.)]/.test(t)) {
      const items: string[] = [];
      while (i < lines.length && /^\d+[.)]/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+[.)]\s*/, "")); i++;
      }
      nodes.push(
        <ol key={`ol${i}`} className="my-1.5 space-y-1 pl-1">
          {items.map((item, ii) => (
            <li key={ii} className="flex items-start gap-1.5">
              <span className="min-w-[1.1rem] shrink-0 font-semibold opacity-70">{ii + 1}.</span>
              <span className="flex-1">{renderChatInline(item)}</span>
            </li>
          ))}
        </ol>
      );
      continue;
    }
    // 无序列表
    if (/^[-*•]\s/.test(t)) {
      const items: string[] = [];
      while (i < lines.length && /^[-*•]\s/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*•]\s*/, "")); i++;
      }
      nodes.push(
        <ul key={`ul${i}`} className="my-1.5 space-y-1 pl-1">
          {items.map((item, ii) => (
            <li key={ii} className="flex items-start gap-1.5">
              <span className="mt-[7px] h-1 w-1 shrink-0 rounded-full bg-current opacity-60" />
              <span className="flex-1">{renderChatInline(item)}</span>
            </li>
          ))}
        </ul>
      );
      continue;
    }
    // 标题：不渲染成 h 标签，保持对话字号层级
    const heading = t.match(/^(#{1,4})\s+(.+)$/);
    if (heading) {
      const size = heading[1].length <= 2 ? "text-[13.5px]" : "text-[12.5px]";
      nodes.push(<p key={`h${i}`} className={`mt-2 mb-1 font-bold ${size}`}>{renderChatInline(heading[2])}</p>);
      i++; continue;
    }
    nodes.push(<p key={`p${i}`} className="my-0.5">{renderChatInline(t)}</p>);
    i++;
  }
  return nodes;
}

/** 两个可选中单元是否相同（同一章节 + 同一起始标题） */
const sameChapter = (a: Chapter | null, b: Chapter | null) =>
  !!a && !!b && a.section === b.section && a.start === b.start;

export default function SectionQALayer({
  targetRef,
  pageTitle,
  enabled = true,
  tone = "auto",
}: SectionQALayerProps) {
  const { isDark } = useTheme();
  const dark = tone === "dark" || isDark;

  const [hoverChapter, setHoverChapter] = useState<Chapter | null>(null);
  const [selected, setSelected] = useState<Chapter | null>(null);
  const [chatOpen, setChatOpen] = useState(false);
  const [messages, setMessages] = useState<ChatMsg[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const [ctxChars, setCtxChars] = useState(0);

  const hoverRef = useRef<Chapter | null>(null);
  const selectedRef = useRef<Chapter | null>(null);
  /** 已描边的块（逐块 outline，滚动/缩放自动跟随，无需每帧定位） */
  const hoverPaintedRef = useRef<HTMLElement[]>([]);
  const selectPaintedRef = useRef<HTMLElement[]>([]);
  const badgeRef = useRef<HTMLDivElement | null>(null);
  const chatScrollRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  // hover / selected 的镜像：事件监听与 MutationObserver 不依赖渲染周期
  useEffect(() => {
    hoverRef.current = hoverChapter;
  }, [hoverChapter]);
  useEffect(() => {
    selectedRef.current = selected;
  }, [selected]);

  /* ── 章节增删感知：页面懒加载 / AI 生成完成后重校验 ── */
  useEffect(() => {
    if (!enabled) return;
    const root = targetRef.current;
    if (!root) return;
    let timer = 0;
    const verify = () => {
      timer = 0;
      // 悬停 / 选中所在章节被卸载 → 收起
      setHoverChapter((h) => (h && root.contains(h.section) ? h : null));
      const sel = selectedRef.current;
      if (!sel) return;
      if (root.contains(sel.section)) {
        // 报告内容异步加载完成后刷新上下文计数（实际发送时会重新提取，这里只影响展示）
        setCtxChars(computeContextText(sel).length);
        return;
      }
      selectedRef.current = null;
      setSelected(null);
      setChatOpen(false);
      setMessages([]);
      setError("");
    };
    const mo = new MutationObserver(() => {
      if (!timer) timer = window.setTimeout(verify, 300);
    });
    mo.observe(root, { childList: true, subtree: true });
    return () => {
      if (timer) window.clearTimeout(timer);
      mo.disconnect();
    };
  }, [enabled, targetRef]);

  /* ── 悬停检测：事件委托到容器；同一二级范围内移动不重算 ── */
  useEffect(() => {
    if (!enabled) return;
    const root = targetRef.current;
    if (!root) return;
    const sectionOf = (t: EventTarget | null): HTMLElement | null => {
      if (!(t instanceof Element)) return null;
      const el = t.closest("section");
      return el instanceof HTMLElement ? el : null;
    };
    const onOver = (e: MouseEvent) => {
      if (!(e.target instanceof Element)) return;
      const target = e.target;
      const sec = sectionOf(target);
      if (!sec) {
        if (hoverRef.current) {
          hoverRef.current = null;
          setHoverChapter(null);
        }
        return;
      }
      const cur = hoverRef.current;
      if (cur && cur.section === sec) {
        // 整章态有时效：报告懒加载出小节标题后允许重算，避免永远卡在整章
        // （必须最先判：整章的 blocks 就是 [section]，contains 恒真会把时效分支饿死）
        const wholeSection = !cur.start && !cur.end && cur.blocks.length === 1;
        if (wholeSection) {
          if (performance.now() - cur.resolvedAt < 1500 && sec.contains(target)) return;
        } else if (cur.blocks.length > 0) {
          // 范围已确定（含单块卡片）：只要还在已描边块内就不重算
          if (cur.blocks.some((b) => b.contains(target))) return;
        } else if (performance.now() - cur.resolvedAt < 1500 && sec.contains(target)) {
          return; // 未命中锚点的短暂缓存，避免每次移动都全章扫描
        }
      }
      const chapter = resolveChapter(sec, target);
      hoverRef.current = chapter;
      setHoverChapter(chapter);
    };
    const onOut = (e: MouseEvent) => {
      const sec = sectionOf(e.target);
      if (!sec || hoverRef.current?.section !== sec) return;
      // 移到「问 AI」角标上不收起：角标是 portal 浮层，不在任何 section 内
      if (e.relatedTarget instanceof Node && badgeRef.current?.contains(e.relatedTarget)) return;
      const to = e.relatedTarget instanceof Element ? e.relatedTarget.closest("section") : null;
      if (to === sec) return; // 章节内移动，交给 mouseover 重算二级范围
      hoverRef.current = null;
      setHoverChapter(null);
    };
    root.addEventListener("mouseover", onOver);
    root.addEventListener("mouseout", onOut);
    return () => {
      root.removeEventListener("mouseover", onOver);
      root.removeEventListener("mouseout", onOut);
    };
  }, [enabled, targetRef]);

  /* ── 选择框：逐块内联描边（不依赖 fixed 覆盖层与并集矩形）。
     为什么不用覆盖层：二级范围常是多块拼接，并集矩形一旦被 fixed/sticky 块
     或跨容器元素污染，框就画到视口外——实测表现为「悬停没有框」。
     逐块 outline 天生跟随滚动与缩放，且每块必然可见。 ── */
  const clearPainted = (list: HTMLElement[]) => {
    for (const el of list) {
      if (!el.isConnected) continue;
      el.style.outline = "";
      el.style.outlineOffset = "";
    }
  };

  /** 可描边判定：脱离文档流（fixed）或零尺寸的块会让视觉范围失真 */
  const isPaintable = (el: HTMLElement) => {
    if (!el.isConnected) return false;
    const rc = el.getBoundingClientRect();
    if (!rc.width || !rc.height) return false;
    return getComputedStyle(el).position !== "fixed";
  };

  const paint = (blocks: HTMLElement[], style: string) => {
    const painted: HTMLElement[] = [];
    for (const el of blocks) {
      if (!isPaintable(el)) continue;
      el.style.outline = style;
      el.style.outlineOffset = "2px";
      painted.push(el);
    }
    return painted;
  };

  // 悬停态（选中态优先，同一单元不重复描边）
  useEffect(() => {
    if (!enabled) return;
    clearPainted(hoverPaintedRef.current);
    hoverPaintedRef.current = [];
    if (hoverChapter && !sameChapter(hoverChapter, selected)) {
      hoverPaintedRef.current = paint(hoverChapter.blocks, "1px dashed rgba(244,114,182,0.6)");
    }
  }, [hoverChapter, selected, enabled]);

  // 选中态
  useEffect(() => {
    if (!enabled) return;
    clearPainted(selectPaintedRef.current);
    selectPaintedRef.current = [];
    if (selected) {
      selectPaintedRef.current = paint(selected.blocks, "2px solid rgba(244,114,182,0.9)");
    }
  }, [selected, enabled]);

  // 卸载时清掉所有内联描边，避免残留在页面上
  useEffect(
    () => () => {
      clearPainted(hoverPaintedRef.current);
      clearPainted(selectPaintedRef.current);
    },
    [],
  );

  /* ── 角标跟随：rAF 内写 DOM，只跟随悬停范围首块（不触发重渲染） ── */
  useEffect(() => {
    if (!enabled || !hoverChapter || sameChapter(hoverChapter, selected)) return;
    let raf = 0;
    const tick = () => {
      const badge = badgeRef.current;
      const first = hoverChapter.blocks.find((b) => b.isConnected && b.getBoundingClientRect().height > 0);
      if (badge && first) {
        const rc = first.getBoundingClientRect();
        badge.style.top = `${Math.max(rc.top + 6, 68)}px`;
        badge.style.left = `${rc.right - 6}px`;
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [hoverChapter, selected, enabled]);

  /* ── 选中：角标点击后直接打开对话窗，不经底部浮动条二次确认 ── */
  const selectChapter = useCallback((chapter: Chapter) => {
    if (!sameChapter(selectedRef.current, chapter)) {
      selectedRef.current = chapter;
      setSelected(chapter);
      setMessages([]);
      setError("");
    }
    setChatOpen(true);
  }, []);

  const deselect = useCallback(() => {
    selectedRef.current = null;
    setSelected(null);
    setChatOpen(false);
    setMessages([]);
    setError("");
  }, []);

  /* ── 对话窗 ESC：capture 阶段截停，避免冒泡层的 ESC（预览弹窗关闭）联动 ── */
  useEffect(() => {
    if (!chatOpen) return;
    // 打开即聚焦输入框（浮动条同时卸载，焦点无处安放会掉回 body）
    textareaRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setChatOpen(false);
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [chatOpen]);

  useEffect(() => {
    if (selected) setCtxChars(computeContextText(selected).length);
  }, [selected, chatOpen]);

  /* ── 发送 ── */
  const send = useCallback(
    async (preset?: string) => {
      const q = (preset ?? input).trim();
      if (!q || sending || !selected) return;
      const history: ChatMsg[] = [...messages, { role: "user", content: q }];
      setMessages(history);
      setInput("");
      setError("");
      setSending(true);
      const ctx = computeContextText(selected);
      const system = `你是「京策云图」的电商经营数据分析助手。用户在「${pageTitle}」页面选中了「${selected.title}」章节，下面是该范围当前页面展示的数据内容（文本化提取，可能含少量界面文案噪音）：\n<<<数据开始>>>\n${ctx}\n<<<数据结束>>>\n请严格依据这些数据回答用户问题；数据不足以回答时如实说明。回答使用简体中文，简洁分点，尽量给出可执行建议。`;
      try {
        const data = await apiJSON<{ outputPayload?: { text?: string } }>(
          "/api/ai/execute",
          {
            method: "POST",
            body: JSON.stringify({
              messages: [{ role: "system", content: system }, ...history],
              bizModule: "chat",
              modelPreset: "chat_fast",
              disableThinking: true,
            }),
          },
          { timeoutMs: 120000 },
        );
        const text = (data?.outputPayload?.text || "").trim() || "（AI 未返回内容，请重试）";
        setMessages([...history, { role: "assistant", content: text }]);
      } catch (e) {
        setError(e instanceof Error ? e.message : "AI 请求失败，请稍后重试");
        setInput(q); // 失败把问题退回输入框，方便直接重发
      } finally {
        setSending(false);
      }
    },
    [input, sending, selected, messages, pageTitle],
  );

  /* ── 新消息滚动到底部 ── */
  useEffect(() => {
    const el = chatScrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages, sending, chatOpen]);

  const onInputKeyDown = (e: ReactKeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      send();
    }
  };

  if (!enabled) return null;

  const chatCard = dark
    ? "border-white/10 bg-[#0b1220]/[0.97] shadow-[0_24px_70px_rgba(0,0,0,0.55)]"
    : "border-slate-200 bg-white/[0.97] shadow-[0_24px_70px_rgba(15,23,42,0.22)]";
  const chatBorder = dark ? "border-white/8" : "border-slate-100";

  return createPortal(
    <>
      {/* ── 悬停角标：范围首块右上角「问 AI」（选择框由逐块 outline 绘制）。
            blocks 为空 = 悬停在二级容器之外，不提供入口。 ── */}
      {hoverChapter && hoverChapter.blocks.length > 0 && !sameChapter(hoverChapter, selected) && (
        <div
          ref={badgeRef}
          className="fixed z-[126]"
          style={{ top: -9999, left: -9999, transform: "translate(-100%, 0)" }}
        >
          <button
            onClick={() => selectChapter(hoverChapter)}
            className="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-semibold text-white shadow-lg transition-transform hover:scale-[1.04]"
            style={{
              background: `linear-gradient(135deg, #6366f1, ${ACCENT})`,
              boxShadow: `0 4px 18px rgba(99,102,241,0.4)`,
            }}
          >
            <Sparkles size={11} />
            问 AI
          </button>
        </div>
      )}

      {/* ── 选中浮动条：仅在对话窗被关闭后出现，作为「重新打开 / 取消选中」的入口 ── */}
      {selected && !chatOpen && (
        <div
          className={`fixed bottom-5 left-1/2 z-[125] flex -translate-x-1/2 items-center gap-1 rounded-full border px-2 py-1.5 pl-3.5 backdrop-blur-md ${chatCard}`}
          role="status"
        >
          <span
            className="h-1.5 w-1.5 shrink-0 rounded-full"
            style={{ background: ACCENT, boxShadow: `0 0 8px ${ACCENT}` }}
          />
          <span className={`max-w-[220px] truncate text-[11.5px] sm:max-w-none ${dark ? "text-slate-300" : "text-slate-600"}`}>
            已选中「{selected.title}」
          </span>
          <button
            onClick={() => setChatOpen(true)}
            className="ml-1 flex shrink-0 items-center gap-1 rounded-full px-3 py-1 text-[11.5px] font-semibold text-white transition-transform hover:scale-[1.03]"
            style={{
              background: `linear-gradient(135deg, #6366f1, ${ACCENT})`,
              boxShadow: `0 4px 14px rgba(99,102,241,0.35)`,
            }}
          >
            <Sparkles size={11.5} />
            与 AI 问答
          </button>
          <button
            onClick={deselect}
            aria-label="取消选中章节"
            className={`shrink-0 rounded-full p-1 transition-colors ${
              dark ? "text-slate-500 hover:bg-white/8 hover:text-slate-200" : "text-slate-400 hover:bg-slate-100 hover:text-slate-700"
            }`}
          >
            <X size={12} />
          </button>
        </div>
      )}

      {/* ── 对话窗口 ── */}
      {selected && chatOpen && (
        <div
          className={`fixed bottom-4 right-4 z-[130] flex max-h-[min(560px,calc(100vh-96px))] w-[min(400px,calc(100vw-32px))] flex-col overflow-hidden rounded-2xl border backdrop-blur-md ${chatCard}`}
          role="dialog"
          aria-label="AI 章节数据问答"
        >
          {/* 头部 */}
          <div className={`flex shrink-0 items-center gap-2.5 border-b px-3.5 py-2.5 ${chatBorder}`}>
            <div
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
              style={{
                background: "linear-gradient(135deg, #6366f1, #f472b6)",
                boxShadow: "0 0 10px rgba(99,102,241,0.45)",
              }}
            >
              <Sparkles size={13} className="text-white" />
            </div>
            <div className="min-w-0 flex-1">
              <p className={`text-[12.5px] font-bold ${dark ? "text-white" : "text-slate-900"}`}>
                AI 数据问答
              </p>
              <p className={`truncate text-[10.5px] ${dark ? "text-slate-400" : "text-slate-500"}`}>
                {pageTitle} · {selected.title} · 上下文 {ctxChars} 字
              </p>
            </div>
            <button
              onClick={() => setChatOpen(false)}
              aria-label="关闭对话窗口"
              className={`shrink-0 rounded-lg p-1.5 transition-colors ${
                dark ? "text-slate-400 hover:bg-white/8 hover:text-white" : "text-slate-400 hover:bg-slate-100 hover:text-slate-700"
              }`}
            >
              <X size={14} />
            </button>
          </div>

          {/* 消息区 */}
          <div ref={chatScrollRef} className="sm-scroll flex-1 space-y-3 overflow-y-auto px-3.5 py-3">
            {messages.length === 0 && !sending && (
              <div className={`rounded-xl px-3 py-3 text-[11.5px] leading-relaxed ${dark ? "bg-white/[0.04] text-slate-400" : "bg-slate-50 text-slate-500"}`}>
                <p>
                  已带上「{selected.title}」范围当前展示的数据（{ctxChars} 字），直接提问即可：
                </p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {["这一部分的数据有什么关键结论？", "哪些指标异常需要重点关注？", "给我三条可执行的改进建议"].map((q) => (
                    <button
                      key={q}
                      onClick={() => send(q)}
                      className="rounded-full border px-2.5 py-1 text-[11px] transition-colors hover:border-current/60"
                      style={{
                        borderColor: dark ? "rgba(244,114,182,0.35)" : "rgba(219,39,119,0.3)",
                        color: dark ? "#f9a8d4" : "#db2777",
                      }}
                    >
                      {q}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {messages.map((m, i) => (
              <div key={i} className={`flex items-start gap-2 ${m.role === "user" ? "justify-end" : "justify-start"}`}>
                {m.role === "assistant" && (
                  <div
                    className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
                    style={{ background: "linear-gradient(135deg, #6366f1, #f472b6)" }}
                  >
                    <Sparkles size={11} className="text-white" />
                  </div>
                )}
                <div
                  className={`max-w-[82%] rounded-xl px-3 py-2 text-[12.5px] leading-relaxed break-words ${
                    m.role === "user"
                      ? "whitespace-pre-wrap bg-indigo-500 text-white"
                      : dark
                        ? "bg-white/[0.06] text-slate-200"
                        : "bg-slate-100 text-slate-800"
                  }`}
                >
                  {m.role === "assistant" ? renderChatMarkdown(m.content) : m.content}
                </div>
              </div>
            ))}

            {sending && (
              <div className="flex items-start gap-2">
                <div
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
                  style={{ background: "linear-gradient(135deg, #6366f1, #f472b6)" }}
                >
                  <Sparkles size={11} className="text-white" />
                </div>
                <div className={`flex items-center gap-1.5 rounded-xl px-3 py-2.5 text-[12px] ${dark ? "bg-white/[0.06] text-slate-400" : "bg-slate-100 text-slate-500"}`}>
                  <Loader2 size={12} className="animate-spin" />
                  正在分析数据…
                </div>
              </div>
            )}

            {error && (
              <p className="text-center text-[11px] text-rose-400">{error}</p>
            )}
          </div>

          {/* 输入区 */}
          <div className={`shrink-0 border-t px-3 py-2.5 ${chatBorder}`}>
            <div className="flex items-end gap-2">
              <textarea
                ref={textareaRef}
                rows={2}
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={onInputKeyDown}
                placeholder={`就「${selected.title}」的数据提问…`}
                disabled={sending}
                className={`sm-scroll max-h-24 flex-1 resize-none rounded-xl border px-2.5 py-2 text-[12.5px] outline-none transition-colors disabled:opacity-60 ${
                  dark
                    ? "border-white/10 bg-white/[0.05] text-slate-200 placeholder:text-slate-600 focus:border-indigo-400/50"
                    : "border-slate-200 bg-white text-slate-800 placeholder:text-slate-400 focus:border-indigo-400/60"
                }`}
              />
              <button
                onClick={() => send()}
                disabled={sending || !input.trim()}
                aria-label="发送"
                className="flex h-[38px] w-[38px] shrink-0 items-center justify-center rounded-xl text-white transition-all disabled:cursor-not-allowed disabled:opacity-40"
                style={{
                  background: "linear-gradient(135deg, #6366f1, #f472b6)",
                  boxShadow: input.trim() ? "0 4px 12px rgba(99,102,241,0.35)" : "none",
                }}
              >
                {sending ? <Loader2 size={14} className="animate-spin" /> : <SendHorizonal size={14} />}
              </button>
            </div>
          </div>
        </div>
      )}
    </>,
    document.body,
  );
}
