/**
 * 星图浮层外壳（2026-11-25）
 *
 * 谋势预判面板与「页面预览」弹窗共用这一层，保证两种浮层的形态一致：
 * portal 到 body + fixed + top-14 + z-[120]。
 *
 * 为什么必须 portal（已在谋势面板上踩过一次）：
 * 星图根容器是 overflow-hidden，但内容高度大于视口，仍是可滚动容器，
 * 点击/聚焦行星时会被程序化滚动，absolute 浮层就跟着上移钻进顶栏下面；
 * 而且浮层的 z-index 会被星图覆盖层（z-30）的 stacking context 困住，
 * 顶栏在更外层是 z-40，一旦重叠必然是顶栏赢。
 * portal + fixed 同时跳出滚动容器和那个 stacking context，z-[120] 高于顶栏；
 * top-14 仍然让出顶栏高度，顶栏保持可见可用。
 *
 * 还集中处理浮层通用行为：ESC、点遮罩关闭、锁 body 滚动、
 * 打开时焦点进入浮层、Tab 在浮层内循环、关闭后焦点回到触发元素。
 */

import { useEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTheme } from "../hooks/useTheme";

const FOCUSABLE =
  'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

interface OverlayShellProps {
  onClose: () => void;
  /** 浮层标题元素 id，供 aria-labelledby 使用 */
  labelledBy: string;
  children: ReactNode;
  /** 卡片最大宽度（Tailwind 类） */
  maxWidthClass?: string;
  /**
   * 浮层色调：
   * - "auto"（默认）：跟随 html.dark，浅色主题给白底卡片，深色主题给深空渐变
   * - "dark"：始终深色（谋势预判面板是自带深色配色的沉浸式面板）
   */
  tone?: "auto" | "dark";
}

export default function OverlayShell({
  onClose,
  labelledBy,
  children,
  maxWidthClass = "max-w-[1120px]",
  tone = "auto",
}: OverlayShellProps) {
  // portal 到 body 后仍在 html 之下，因此这里既能读主题状态，也能正常响应切换事件
  const { isDark } = useTheme();
  const dark = tone === "dark" || isDark;
  const rootRef = useRef<HTMLDivElement | null>(null);
  /** onClose 可能每次渲染都变，用 ref 让下面的 keydown 监听不必反复解绑 */
  const closeRef = useRef(onClose);
  closeRef.current = onClose;

  useEffect(() => {
    const root = rootRef.current;
    // 打开前的焦点：关闭时原样还回去（行星按钮 / 列表按钮）
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";

    const raf = requestAnimationFrame(() => {
      if (!root) return;
      const first =
        root.querySelector<HTMLElement>("[data-autofocus]") ??
        root.querySelector<HTMLElement>(FOCUSABLE);
      first?.focus({ preventScroll: true });
    });

    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        closeRef.current();
        return;
      }
      if (e.key !== "Tab" || !root) return;
      // 焦点循环：别让 Tab 跑到浮层背后的星图上
      const items = Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
        (el) => el.offsetParent !== null || el === document.activeElement,
      );
      if (items.length === 0) return;
      const first = items[0];
      const last = items[items.length - 1];
      const active = document.activeElement;
      if (e.shiftKey) {
        if (active === first || !root.contains(active)) {
          e.preventDefault();
          last.focus({ preventScroll: true });
        }
      } else if (active === last || !root.contains(active)) {
        e.preventDefault();
        first.focus({ preventScroll: true });
      }
    };

    window.addEventListener("keydown", onKey);
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
      if (opener && document.contains(opener)) opener.focus({ preventScroll: true });
    };
  }, []);

  const panel = (
    <div
      ref={rootRef}
      className="fixed inset-x-0 bottom-0 top-14 z-[120] flex items-stretch justify-center px-3 pb-3 pt-2 sm:px-4 sm:pb-4 sm:pt-3"
      role="dialog"
      aria-modal="true"
      aria-labelledby={labelledBy}
    >
      {/* 遮罩：点击关闭（避开顶栏，顶栏仍可用）。深色主题压暗星图，浅色主题用中性烟灰 */}
      <div
        className="absolute inset-0"
        style={{
          background: dark ? "rgba(3,6,14,0.66)" : "rgba(71,85,105,0.34)",
          backdropFilter: "blur(8px)",
        }}
        onClick={onClose}
        aria-hidden="true"
      />

      <div
        className={`relative flex h-full w-full ${maxWidthClass} flex-col overflow-hidden rounded-2xl border sm-foresight`}
        style={{
          borderColor: dark ? "rgba(244,114,182,0.28)" : "rgba(148,163,184,0.55)",
          background: dark
            ? "linear-gradient(158deg, #101a2e 0%, #0b1322 46%, #080e19 100%)"
            : "linear-gradient(158deg, #ffffff 0%, #f8fafc 52%, #eef2f8 100%)",
          boxShadow: dark
            ? "0 30px 90px rgba(0,0,0,0.62), 0 0 0 1px rgba(255,255,255,0.03) inset"
            : "0 30px 90px rgba(15,23,42,0.22), 0 0 0 1px rgba(255,255,255,0.7) inset",
        }}
      >
        {children}
      </div>
    </div>
  );

  return createPortal(panel, document.body);
}
