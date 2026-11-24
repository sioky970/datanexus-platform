import { useCallback, useEffect, useRef, useState } from "react";

/**
 * 单页长滚动 + 左侧目录跟随（2026-11-25）
 *
 * 供各业务落点页复用：页面只保留一个滚动容器，所有章节纵向连续排布，
 * 目录根据滚动位置高亮当前章节，点击目录平滑滚动到对应章节。
 *
 * - 滚动容器由调用方通过 `containerRef` 标记（通常是页面根滚动区）
 * - 章节元素通过 `register(i)` 注册，顺序需与目录一致
 * - `activeIndex` 仅用于高亮，不再承担「切换面板」的职责
 * - 章节进入视口时自动补 `is-visible`，配合全局 `.dnx-reveal` 做入场动画
 */
export function useSectionScroll(count: number, options?: { offset?: number; ready?: boolean }) {
  const offset = options?.offset ?? 88;
  const ready = options?.ready ?? true;

  const containerRef = useRef<HTMLDivElement | null>(null);
  const refs = useRef<Array<HTMLElement | null>>([]);
  const [activeIndex, setActiveIndex] = useState(0);

  const register = useCallback(
    (index: number) => (el: HTMLElement | null) => {
      refs.current[index] = el;
    },
    [],
  );

  /** 章节相对滚动容器顶部的距离（不受 offsetParent 影响） */
  const sectionTop = (el: HTMLElement, container: HTMLElement) =>
    el.getBoundingClientRect().top - container.getBoundingClientRect().top + container.scrollTop;

  const scrollTo = useCallback(
    (index: number) => {
      const container = containerRef.current;
      const el = refs.current[index];
      if (!container || !el) return;
      container.scrollTo({
        top: Math.max(0, sectionTop(el, container) - offset + 2),
        behavior: "smooth",
      });
    },
    [offset],
  );

  // 滚动高亮：取「已越过顶部参照线」的最后一个章节
  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const onScroll = () => {
      const line = container.scrollTop + offset + 8;
      let next = 0;
      refs.current.forEach((el, i) => {
        if (el && sectionTop(el, container) <= line) next = i;
      });
      setActiveIndex((prev) => (prev === next ? prev : next));
    };
    onScroll();
    container.addEventListener("scroll", onScroll, { passive: true });
    return () => container.removeEventListener("scroll", onScroll);
  }, [count, offset, ready]);

  // 入场动画：章节进入视口后显示；不支持 IO 时直接全部显示
  useEffect(() => {
    const container = containerRef.current;
    const nodes = refs.current.filter(Boolean) as HTMLElement[];
    if (!container || nodes.length === 0) return;
    if (typeof IntersectionObserver === "undefined") {
      nodes.forEach((n) => n.classList.add("is-visible"));
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) entry.target.classList.add("is-visible");
        }
      },
      { root: container, rootMargin: "0px 0px -12% 0px", threshold: 0.01 },
    );
    nodes.forEach((n) => io.observe(n));
    return () => io.disconnect();
  }, [count, ready]);

  return { containerRef, register, activeIndex, scrollTo };
}
