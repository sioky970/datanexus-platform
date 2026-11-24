/**
 * 星图外壳（2026-11-24）
 *
 * 替代原「侧边栏 + TopBar」的管理台骨架：
 * - 顶部一条 56px 半透明浮动条（Logo / 面包屑 / 搜索 / 一键生成 / 主题 / 套餐）
 * - 内容区整屏，页面本体不作改动（P0 只换壳）
 * - 星图为覆盖层，返回时反向淡出，不整页刷新
 *
 * 与现有页面组件的关系：children 仍是 Index.tsx 里那套 PageSlot（全部挂载、visibility 切换），
 * 因此切页不会丢状态、不会重复拉数据。
 */

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  CheckCircle2,
  Command,
  LayoutGrid,
  Loader2,
  Moon,
  Search,
  Sparkles,
  Sun,
} from "lucide-react";
import logoLight from "../assets/logo-horizontal.png";
import logoDark from "../assets/logo-dark-horizontal.png";
import PlanBadge from "../components/PlanBadge";
import { useTheme } from "@/hooks/useTheme";
import StarMapHome from "./StarMapHome";
import { PAGE_INDEX, STAR_DOMAINS, TOOL_PAGES } from "./page-tree";
import "./star-map.css";

interface StarMapShellProps {
  /** 是否展示星图（false 时展示页面） */
  mapOpen: boolean;
  activePage: string;
  pageTitle: string;
  pageSubtitle: string;
  isDark: boolean;
  userName?: string;
  planName?: string;
  planExpired?: boolean;
  planExpiredAt?: string;
  /** 授权页面集合；null = 全部可见 */
  visibleIds: Set<string> | null;
  genAllState: "idle" | "running" | "done";
  genAllProgress: { done: number; total: number };
  genAllNotice: string;
  onGenerateAll: () => void;
  onOpenPage: (id: string) => void;
  onGoMap: () => void;
  children: ReactNode;
}

export default function StarMapShell({
  mapOpen,
  activePage,
  pageTitle,
  pageSubtitle,
  isDark,
  userName,
  planName,
  planExpired,
  planExpiredAt,
  visibleIds,
  genAllState,
  genAllProgress,
  genAllNotice,
  onGenerateAll,
  onOpenPage,
  onGoMap,
  children,
}: StarMapShellProps) {
  const { toggleTheme } = useTheme();

  /**
   * 星图打开时外壳也走深色：星图是深色场景（浅色主题下为黄昏色），
   * 顶栏若仍是白条，会在画布上切出一道突兀的亮边。
   * 只影响配色 —— 主题切换按钮的图标与文案仍按真实 isDark 走。
   */
  const dark = isDark || mapOpen;
  const [paletteOpen, setPaletteOpen] = useState(false);
  const pageWrapRef = useRef<HTMLDivElement | null>(null);

  // 切页时重放进场动画（不 remount，保住页面内部状态与已拉取的数据）
  useEffect(() => {
    const el = pageWrapRef.current;
    if (!el || mapOpen) return;
    el.classList.remove("sm-anim-page-in");
    void el.offsetWidth; // 强制回流，否则同一个 class 不会重新触发动画
    el.classList.add("sm-anim-page-in");
  }, [activePage, mapOpen]);

  // ⌘K / Ctrl+K 打开命令面板
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const domainOfPage = PAGE_INDEX[activePage];
  const genDisabled = genAllState !== "idle";

  return (
    <div
      data-cmp="StarMapShell"
      className="relative h-screen w-full overflow-hidden"
      style={{ background: isDark ? "#05070f" : mapOpen ? "#16233d" : "#f8fafc" }}
    >
      {/* ── 浮动顶栏 ── */}
      <header
        className="absolute inset-x-0 top-0 z-40 flex h-14 items-center gap-3 px-4"
        style={{
          background: dark ? "rgba(6,9,18,0.72)" : "rgba(255,255,255,0.78)",
          backdropFilter: "blur(16px) saturate(1.2)",
          borderBottom: `1px solid ${dark ? "rgba(255,255,255,0.06)" : "rgba(15,23,42,0.06)"}`,
        }}
      >
        <button
          onClick={onGoMap}
          title="回到星图"
          className="flex shrink-0 items-center gap-2 rounded-lg px-1 py-1 transition-opacity hover:opacity-80"
        >
          <img src={dark ? logoDark : logoLight} alt="京策云图" className="h-6 w-auto select-none" draggable={false} />
        </button>

        <span className={`h-5 w-px ${dark ? "bg-white/10" : "bg-slate-200"}`} />

        {/* 面包屑：星图 / 阶段 / 页面 */}
        <div className="flex min-w-0 items-center gap-1.5 whitespace-nowrap text-xs">
          <button
            onClick={onGoMap}
            className={`flex shrink-0 items-center gap-1 rounded-md px-1.5 py-1 transition-colors ${
              dark ? "text-slate-400 hover:bg-white/5 hover:text-white" : "text-slate-500 hover:bg-slate-100 hover:text-slate-900"
            }`}
          >
            <LayoutGrid size={12.5} />
            星图
          </button>
          {domainOfPage && !mapOpen && (
            <>
              <span className={dark ? "text-slate-600" : "text-slate-300"}>/</span>
              <span className="shrink-0" style={{ color: domainOfPage.domain.color }}>
                {domainOfPage.domain.index} {domainOfPage.domain.label}
              </span>
            </>
          )}
          <span className={dark ? "text-slate-600" : "text-slate-300"}>/</span>
          <span
            className={`truncate font-medium ${dark ? "text-slate-200" : "text-slate-700"}`}
            title={pageSubtitle}
          >
            {mapOpen ? "经营星图" : pageTitle}
          </span>
        </div>

        <div className="flex-1" />

        {/* 搜索 */}
        <button
          onClick={() => setPaletteOpen(true)}
          className={`hidden items-center gap-2 rounded-lg border px-2.5 py-1.5 text-[11.5px] transition-colors sm:flex ${
            dark
              ? "border-white/10 text-slate-400 hover:border-white/20 hover:text-slate-200"
              : "border-slate-200 text-slate-500 hover:border-slate-300 hover:text-slate-700"
          }`}
        >
          <Search size={12.5} />
          <span>搜索页面</span>
          <kbd className={`ml-1 flex items-center gap-0.5 rounded border px-1 py-[1px] text-[9.5px] ${dark ? "border-white/12 text-slate-500" : "border-slate-300 text-slate-400"}`}>
            <Command size={8} /> K
          </kbd>
        </button>

        {/* 一键生成全部（只在页面态显示） */}
        {!mapOpen && (
          <button
            onClick={onGenerateAll}
            disabled={genDisabled}
            className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11.5px] font-medium transition-all ${
              genAllState === "done"
                ? dark
                  ? "bg-emerald-500/12 text-emerald-400"
                  : "bg-emerald-50 text-emerald-600"
                : dark
                  ? "bg-indigo-500/15 text-indigo-300 hover:bg-indigo-500/25"
                  : "bg-indigo-50 text-indigo-600 hover:bg-indigo-100"
            } ${genDisabled ? "cursor-default opacity-80" : ""}`}
            title="每日一次，生成全部方案分析"
          >
            {genAllState === "running" ? (
              <>
                <Loader2 size={12.5} className="animate-spin" />
                {genAllProgress.total > 0 ? `${genAllProgress.done}/${genAllProgress.total}` : "生成中"}
              </>
            ) : genAllState === "done" ? (
              <>
                <CheckCircle2 size={12.5} /> 今日已生成
              </>
            ) : (
              <>
                <Sparkles size={12.5} /> 一键生成
              </>
            )}
          </button>
        )}

        {/* 主题 */}
        <button
          onClick={toggleTheme}
          title={isDark ? "切换到浅色" : "切换到深色"}
          className={`rounded-lg p-1.5 transition-colors ${
            dark ? "text-slate-400 hover:bg-white/8 hover:text-white" : "text-slate-500 hover:bg-slate-100 hover:text-slate-900"
          }`}
        >
          {isDark ? <Sun size={15} /> : <Moon size={15} />}
        </button>

        <PlanBadge name={userName} plan={planName} expired={planExpired} expiredAt={planExpiredAt} />
      </header>

      {/* ── 页面区（顶栏下方）── */}
      <div className="absolute inset-x-0 bottom-0 top-14 overflow-hidden">
        <div
          ref={pageWrapRef}
          className="absolute inset-0"
          onAnimationEnd={(e) => {
            // 动画结束后立刻摘掉 class：终值里的 transform 会让页面内的 position:fixed
            // 元素（下拉、弹窗、提示浮层）改为相对这个容器定位，必须及时清除。
            if (e.target === e.currentTarget) e.currentTarget.classList.remove("sm-anim-page-in");
          }}
        >
          {children}
        </div>
      </div>

      {/* ── 星图覆盖层 ── */}
      {mapOpen && (
        <div className="absolute inset-0 z-30">
          <StarMapHome isDark={isDark} visibleIds={visibleIds} onOpenPage={onOpenPage} />
        </div>
      )}

      {/* 生成结果提示 */}
      {genAllNotice && (
        <div
          className="fixed bottom-6 left-1/2 z-[85] -translate-x-1/2 rounded-xl border border-border bg-card px-4 py-2.5 text-xs font-medium text-foreground shadow-xl"
          style={{ maxWidth: "92vw" }}
        >
          {genAllNotice}
        </div>
      )}

      {/* ── 命令面板 ── */}
      {paletteOpen && (
        <CommandPalette
          isDark={dark}
          visibleIds={visibleIds}
          onClose={() => setPaletteOpen(false)}
          onSelect={(id) => {
            setPaletteOpen(false);
            onOpenPage(id);
          }}
        />
      )}
    </div>
  );
}

/* ────────────────────────── 命令面板 ────────────────────────── */

interface PaletteItem {
  id: string;
  label: string;
  labelEn: string;
  group: string;
  color: string;
}

function CommandPalette({
  isDark,
  visibleIds,
  onClose,
  onSelect,
}: {
  isDark: boolean;
  visibleIds: Set<string> | null;
  onClose: () => void;
  onSelect: (id: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const items = useMemo<PaletteItem[]>(() => {
    const out: PaletteItem[] = [];
    for (const domain of STAR_DOMAINS) {
      for (const page of domain.pages) {
        if (visibleIds && !visibleIds.has(page.id)) continue;
        out.push({
          id: page.id,
          label: page.label,
          labelEn: page.labelEn,
          group: `${domain.index} ${domain.label}`,
          color: domain.color,
        });
      }
    }
    for (const t of TOOL_PAGES) {
      out.push({ id: t.id, label: t.label, labelEn: t.labelEn, group: "工具", color: "#94a3b8" });
    }
    return out;
  }, [visibleIds]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (i) =>
        i.label.toLowerCase().includes(q) ||
        i.labelEn.toLowerCase().includes(q) ||
        i.id.toLowerCase().includes(q)
    );
  }, [items, query]);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  useEffect(() => {
    setCursor(0);
  }, [query]);

  const commit = useCallback(
    (i: number) => {
      const target = filtered[i];
      if (target) onSelect(target.id);
    },
    [filtered, onSelect]
  );

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      setCursor((c) => Math.min(filtered.length - 1, c + 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setCursor((c) => Math.max(0, c - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      commit(cursor);
    }
  };

  return (
    <div
      className="sm-palette-backdrop fixed inset-0 z-[90] flex items-start justify-center px-4 pt-[12vh]"
      style={{ background: isDark ? "rgba(2,4,10,0.72)" : "rgba(15,23,42,0.28)" }}
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className={`w-full max-w-[560px] overflow-hidden rounded-2xl border shadow-2xl ${
          isDark ? "border-white/10 bg-[#0b0f1c]" : "border-slate-200 bg-white"
        }`}
      >
        <div className={`flex items-center gap-2 border-b px-4 py-3 ${isDark ? "border-white/8" : "border-slate-100"}`}>
          <Search size={15} className={isDark ? "text-slate-500" : "text-slate-400"} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder="搜索页面：中文名 / English / id"
            className={`flex-1 bg-transparent text-sm outline-none ${isDark ? "text-slate-100 placeholder:text-slate-600" : "text-slate-800 placeholder:text-slate-400"}`}
          />
          <kbd className={`rounded border px-1.5 py-0.5 text-[10px] ${isDark ? "border-white/12 text-slate-500" : "border-slate-300 text-slate-400"}`}>
            ESC
          </kbd>
        </div>
        <div className="sm-scroll max-h-[52vh] overflow-y-auto py-1.5">
          {filtered.length === 0 && (
            <p className={`px-4 py-6 text-center text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>
              没有匹配的页面
            </p>
          )}
          {filtered.map((item, i) => (
            <button
              key={item.id}
              onMouseEnter={() => setCursor(i)}
              onClick={() => onSelect(item.id)}
              className={`flex w-full items-center gap-3 px-4 py-2 text-left transition-colors ${
                i === cursor ? (isDark ? "bg-white/[0.06]" : "bg-slate-50") : ""
              }`}
            >
              <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ background: item.color }} />
              <span className={`text-[13px] ${isDark ? "text-slate-200" : "text-slate-700"}`}>{item.label}</span>
              <span className={`text-[10.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>{item.labelEn}</span>
              <span className={`ml-auto text-[10px] ${isDark ? "text-slate-600" : "text-slate-400"}`}>{item.group}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
