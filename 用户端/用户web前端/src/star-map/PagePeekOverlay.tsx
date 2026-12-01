/**
 * 页面预览弹窗（2026-11-25）
 *
 * 星图里点任意行星，先用弹窗把该页面的完整内容就地挂载出来（复用 Index 里
 * 已经在用的页面组件，不复制实现），顶部给一个「前往完整页面」的出口，
 * 点了才跳传统页面 ?page=xxx。两种入口并存，直链不受影响。
 *
 * 挂载策略：弹窗关闭即整棵子树卸载（含页面组件），不会出现 20 多个页面
 * 同时挂载拉数据；再次打开走 React Query 缓存，不会重复拉同一份数据。
 */

import { useRef, type ReactNode } from "react";
import { ArrowUpRight, X } from "lucide-react";
import OverlayShell from "./OverlayShell";
import SectionQALayer from "./SectionQALayer";
import BrandWatermark from "../components/BrandWatermark";

interface PagePeekOverlayProps {
  label: string;
  labelEn: string;
  /** 所属星域，给顶栏一个上下文标签 */
  domainLabel?: string;
  /** 页面主题：水印与页面内组件都按它渲染，与传统页面保持一致 */
  isDark: boolean;
  onClose: () => void;
  /** 跳传统页面 ?page=xxx */
  onOpenFull: () => void;
  children: ReactNode;
}

export default function PagePeekOverlay({
  label,
  labelEn,
  domainLabel,
  isDark,
  onClose,
  onOpenFull,
  children,
}: PagePeekOverlayProps) {
  // 弹窗体：章节问答层的扫描容器（章节都在页面组件内部，随弹窗挂载/卸载）
  const bodyRef = useRef<HTMLDivElement | null>(null);

  return (
    <OverlayShell
      onClose={onClose}
      labelledBy="sm-peek-title"
      maxWidthClass="max-w-[1280px]"
    >
      <header className="relative flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-slate-200/80 px-4 py-2.5 dark:border-white/8 sm:px-5">
        <span
          className="rounded-md bg-slate-100 px-1.5 py-[2px] font-mono text-[9px] tracking-[0.18em] text-slate-500 dark:bg-white/6 dark:text-slate-400"
        >
          PAGE PEEK
        </span>
        <div className="flex min-w-0 items-baseline gap-2">
          <h2
            id="sm-peek-title"
            className="truncate text-[15px] font-bold tracking-wide text-slate-900 dark:text-white"
          >
            {label}
          </h2>
          <span className="truncate text-[10px] tracking-wide text-muted-foreground dark:text-slate-500">
            {labelEn}
          </span>
          {domainLabel && (
            <span
              className="hidden shrink-0 rounded-full border px-1.5 py-[1px] text-[9.5px] text-pink-600 dark:text-[#f472b6] sm:inline"
              style={{ borderColor: isDark ? "rgba(244,114,182,0.32)" : "rgba(219,39,119,0.32)" }}
            >
              {domainLabel}
            </span>
          )}
        </div>

        <div className="ml-auto flex items-center gap-2">
          <button
            data-autofocus
            onClick={onOpenFull}
            className="flex items-center gap-1 rounded-lg border border-slate-300/80 px-2.5 py-1.5 text-[11.5px] font-medium text-slate-700 transition-colors hover:border-slate-400 hover:text-slate-900 dark:border-white/12 dark:text-slate-200 dark:hover:border-white/28 dark:hover:text-white"
          >
            前往完整页面
            <ArrowUpRight size={12} />
          </button>
          <button
            onClick={onClose}
            aria-label="关闭页面预览"
            className="shrink-0 rounded-lg border border-slate-300/80 p-1.5 text-slate-500 transition-colors hover:border-slate-400 hover:text-slate-900 dark:border-white/10 dark:text-slate-400 dark:hover:border-white/25 dark:hover:text-white"
          >
            <X size={15} />
          </button>
        </div>
      </header>

      {/* 页面组件自带 h-full 的滚动容器与底色；这里补一层主题底色，
          避免根节点透明的页面（空状态等）在浅色主题下露出深色卡片渐变 */}
      <div ref={bodyRef} className="sm-peek-body relative min-h-0 flex-1 overflow-hidden bg-background">
        <BrandWatermark isDark={isDark} />
        {children}
        {/* 章节选中 + AI 问答层（2026-11-26）：弹窗内每个 <section> 章节可选中并与 AI 问答 */}
        <SectionQALayer targetRef={bodyRef} pageTitle={label} />
      </div>
    </OverlayShell>
  );
}
