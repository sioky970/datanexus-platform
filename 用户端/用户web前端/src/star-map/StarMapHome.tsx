/**
 * 星图首页（L0 / L1，2026-11-24）
 *
 * 空间层：4 颗恒星 = 经营阶段（星域），18 个行星 = 页面。
 * 交互：点恒星镜头推进（L1，其余星域虚化）；点行星直达页面（老用户捷径）。
 * 底部「今日动线」给顺序感，解决「星图好看但不知道先点哪个」。
 *
 * 为什么行星用 DOM 而不是画在 canvas 上：
 * 文字要清晰、要能 Tab 聚焦、要能被读屏软件念出来，canvas 做不到。
 * canvas 只负责背景粒子（StarField）。
 *
 * 配色约定（重要）：星图是一块**深色场景**，深浅主题都不铺白底。
 * 深色主题 = 深夜（#05070f），浅色主题 = 黄昏（#16233d）。
 * 白底上发光星点的对比度只有 1.2:1，星云和引力线会糊掉，
 * 所以这里的文字一律走浅色，不再按 isDark 分两套。
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ArrowUpRight, RotateCcw } from "lucide-react";
import StarField from "./StarField";
import ForesightPanel from "./ForesightPanel";
import { TODAY_FLOW, filterDomains, type StarDomain, type StarPage } from "./page-tree";
import "./star-map.css";

/** 谋势下的虚拟行星 → 面板章节序号（0 时间节点 / 1 机会窗口 / 2 行动建议） */
const VIRTUAL_TAB: Record<string, number> = {
  "foresight-calendar": 0,
  "foresight-window": 1,
  "foresight-action": 2,
};

interface StarMapHomeProps {
  isDark: boolean;
  /** 当前账号被授权的页面 id；null = 全部可见 */
  visibleIds: Set<string> | null;
  onOpenPage: (id: string) => void;
}

interface PlacedPlanet {
  page: StarPage;
  domain: StarDomain;
  x: number;
  y: number;
  /** 全局错峰序号 */
  order: number;
}

interface TipState {
  page: StarPage;
  domain: StarDomain;
  x: number;
  y: number;
}

const clamp = (v: number, min: number, max: number) => Math.min(max, Math.max(min, v));

/** 行星环半径：页面越多环越大（3→114 / 8→174） */
const ringRadius = (domain: StarDomain, scale: number) => (78 + domain.pages.length * 12) * scale;

export default function StarMapHome({ isDark, visibleIds, onOpenPage }: StarMapHomeProps) {
  const rootRef = useRef<HTMLDivElement | null>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [focusId, setFocusId] = useState<string | null>(null);
  const [hoverDomainId, setHoverDomainId] = useState<string | null>(null);
  /** 行星悬停说明卡：独立渲染在顶层，不放在行星按钮里 */
  const [tip, setTip] = useState<TipState | null>(null);
  /** 谋势预判面板：null = 关闭，0/1/2 = 对应 tab */
  const [foresightTab, setForesightTab] = useState<number | null>(null);

  const domains = useMemo(() => filterDomains(visibleIds), [visibleIds]);

  // 容器尺寸（用 ResizeObserver，窗口/侧栏变化都能跟上）
  useEffect(() => {
    const el = rootRef.current;
    if (!el) return;
    const ro = new ResizeObserver(() => {
      const r = el.getBoundingClientRect();
      setSize({ w: r.width, h: r.height });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const narrow = size.w > 0 && size.w < 900;

  // 布局比例：小屏整体收缩，避免行星环互相插入
  const scale = useMemo(() => {
    if (!size.w) return 1;
    return clamp(Math.min(size.w / 1440, size.h / 780), 0.62, 1.08);
  }, [size]);

  const centers = useMemo(() => {
    const map: Record<string, { x: number; y: number }> = {};
    for (const d of domains) map[d.id] = { x: d.x * size.w, y: d.y * size.h };
    return map;
  }, [domains, size]);

  const planets = useMemo<PlacedPlanet[]>(() => {
    if (narrow || !size.w) return [];
    const out: PlacedPlanet[] = [];
    let order = 0;
    for (const d of domains) {
      const c = centers[d.id];
      const r = ringRadius(d, scale);
      const n = d.pages.length;
      d.pages.forEach((page, i) => {
        const angle = ((d.phase + (360 / n) * i) * Math.PI) / 180;
        out.push({
          page,
          domain: d,
          x: c.x + Math.cos(angle) * r,
          y: c.y + Math.sin(angle) * r * 0.88,
          order: order++,
        });
      });
    }
    return out;
  }, [domains, centers, scale, narrow, size.w]);

  const focused = focusId ? domains.find((d) => d.id === focusId) || null : null;

  // 镜头：把聚焦的恒星推到画面中心并放大
  const camera = useMemo(() => {
    if (!focused || !size.w) return { k: 1, tx: 0, ty: 0 };
    const k = narrow ? 1 : 1.72;
    const c = centers[focused.id];
    return { k, tx: -(c.x - size.w / 2) * k, ty: -(c.y - size.h / 2) * k };
  }, [focused, centers, size, narrow]);

  /**
   * 说明卡的屏幕坐标。
   * 星图正文层做了 translate+scale（origin 默认居中），所以：
   *   screen = 容器中心 + (局部坐标 - 镜头焦点) * k
   * 无聚焦时 k=1、焦点取容器中心，公式退化为恒等，正好不用分支。
   */
  const tipPos = useMemo(() => {
    if (!tip || !size.w) return null;
    const k = camera.k;
    const fx = focused ? centers[focused.id].x : size.w / 2;
    const fy = focused ? centers[focused.id].y : size.h / 2;
    return {
      x: size.w / 2 + (tip.x - fx) * k,
      y: size.h / 2 + (tip.y - fy) * k,
    };
  }, [tip, camera.k, focused, centers, size]);

  // ESC 逐级返回：面板 → 聚焦 → 无
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (foresightTab !== null) {
        e.preventDefault();
        setForesightTab(null);
        return;
      }
      if (focusId) {
        e.preventDefault();
        setFocusId(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [focusId, foresightTab]);

  // 切走/聚焦变化时收起说明卡，避免残留
  useEffect(() => {
    setTip(null);
  }, [focusId, narrow]);

  const handleDomainClick = useCallback((id: string) => {
    setFocusId((prev) => (prev === id ? null : id));
  }, []);

  const isFocusDim = (id: string): boolean => !!focused && focused.id !== id;

  const showTip = useCallback((page: StarPage, domain: StarDomain, x: number, y: number) => {
    setHoverDomainId(domain.id);
    setTip({ page, domain, x, y });
  }, []);

  const hideTip = useCallback((pageId: string) => {
    setHoverDomainId(null);
    // 从 A 行星移到 B 行星时，A 的 leave 会晚于 B 的 enter，判一下 id 才不会闪
    setTip((t) => (t && t.page.id === pageId ? null : t));
  }, []);

  /** 画布底色：深色=深夜，浅色=黄昏（都比白底更适合星图） */
  const canvasBg = isDark ? "#05070f" : "#16233d";

  /* ── 窄屏降级：不做星图，改成四段纵向轨道 ── */
  if (narrow) {
    return (
      <div className="sm-scroll absolute inset-0 overflow-y-auto" style={{ background: canvasBg }}>
        <div
          className={`sm-aurora pointer-events-none absolute inset-0 ${isDark ? "" : "sm-aurora--dusk"}`}
          aria-hidden="true"
        />
        <div className="relative mx-auto w-full max-w-[560px] px-4 pb-24 pt-20">
          <p className="text-xs uppercase tracking-[0.28em] text-slate-500">Constellation</p>
          <h1 className="sm-title mt-2 text-2xl font-bold">经营星图</h1>
          <p className="mt-1 text-sm text-slate-400">探路 → 引流 → 转化 → 复盘</p>
          <div className="mt-8 space-y-3">
            {domains.map((d) => (
              <div key={d.id} className="rounded-2xl border border-white/10 bg-white/[0.045] p-4">
                <div className="flex items-center gap-2">
                  <span
                    className="h-2.5 w-2.5 rounded-full"
                    style={{ background: d.color, boxShadow: `0 0 12px ${d.glow}` }}
                  />
                  <span className="text-sm font-semibold text-white">
                    {d.index} · {d.label}
                  </span>
                  <span className="text-[11px] text-slate-400">{d.tagline}</span>
                </div>
                <div className="mt-3 flex flex-wrap gap-2">
                  {d.pages.map((p) => (
                    <button
                      key={p.id}
                      onClick={() => onOpenPage(p.id)}
                      className="rounded-full border border-white/12 px-3 py-1.5 text-xs text-slate-300 transition-colors hover:border-white/32 hover:text-white"
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      ref={rootRef}
      className="sm-anim-map-in absolute inset-0 overflow-hidden"
      style={{ background: canvasBg }}
    >
      <StarField isDark={isDark} domains={domains} dim={focused ? 0.5 : 1} />

      {/* 深空色阶：Canvas 之上的品牌补光（左下玫瑰 / 右上靛蓝），聚焦时同步减弱 */}
      <div
        className={`sm-aurora pointer-events-none absolute inset-0 ${isDark ? "" : "sm-aurora--dusk"}`}
        aria-hidden="true"
        style={{ opacity: focused ? 0.42 : 0.92 }}
      />
      {/* 上下暗场：让标题与底部动线始终压在稳定的深色上 */}
      <div
        className={`sm-horizon pointer-events-none absolute inset-0 ${isDark ? "" : "sm-horizon--dusk"}`}
        aria-hidden="true"
      />

      {/* 星图正文层：聚焦时整体推近 */}
      <div
        className="absolute inset-0"
        style={{
          transform: `translate3d(${camera.tx}px, ${camera.ty}px, 0) scale(${camera.k})`,
          transition: "transform 620ms cubic-bezier(0.22, 1, 0.36, 1)",
          willChange: "transform",
        }}
      >
        {/* 引力线：引流为中心枢纽，连向其余三个阶段 */}
        <svg className="pointer-events-none absolute inset-0" width={size.w} height={size.h}>
          <defs>
            {domains.map((d) => (
              <linearGradient
                key={d.id}
                id={`sm-line-${d.id}`}
                gradientUnits="userSpaceOnUse"
                x1={centers.traffic?.x || 0}
                y1={centers.traffic?.y || 0}
                x2={centers[d.id]?.x || 0}
                y2={centers[d.id]?.y || 0}
              >
                <stop offset="0%" stopColor="#a99cff" stopOpacity="0.95" />
                <stop offset="100%" stopColor={d.color} stopOpacity="0.6" />
              </linearGradient>
            ))}
          </defs>
          {domains
            .filter((d) => d.id !== "traffic")
            .map((d) => {
              const a = centers.traffic;
              const b = centers[d.id];
              if (!a || !b) return null;
              const mx = (a.x + b.x) / 2;
              const my = (a.y + b.y) / 2;
              const dx = b.x - a.x;
              const dy = b.y - a.y;
              const len = Math.hypot(dx, dy) || 1;
              const cx = mx + (-dy / len) * len * 0.14;
              const cy = my + (dx / len) * len * 0.14;
              const path = `M${a.x},${a.y} Q${cx},${cy} ${b.x},${b.y}`;
              const active = !focused || focused.id === d.id || focused.id === "traffic";
              // 谋势是「尚未发生」的推演支线，连线比实线阶段的引力弱一档
              const virtualDomain = d.pages.every((p) => p.virtual);
              return (
                <g
                  key={d.id}
                  style={{
                    opacity: (active ? 1 : 0.1) * (virtualDomain ? 0.5 : 1),
                    transition: "opacity 420ms",
                  }}
                >
                  {/* 底衬：一条很淡的粗线，让引力存在感明确但不刺眼 */}
                  <path d={path} fill="none" stroke={d.color} strokeWidth={7} strokeOpacity={0.09} />
                  <path
                    d={path}
                    fill="none"
                    stroke={`url(#sm-line-${d.id})`}
                    strokeWidth={focused ? 2 : 1.6}
                    className="sm-flow-line"
                    strokeOpacity={1}
                  />
                  {/* 沿引力线流动的能量点 */}
                  <circle r={2.2} fill={d.color} opacity={0.9}>
                    <animateMotion dur="8s" repeatCount="indefinite" path={path} />
                  </circle>
                </g>
              );
            })}
        </svg>

        {/* 恒星 + 轨道环 */}
        {domains.map((d) => {
          const c = centers[d.id];
          const r = ringRadius(d, scale);
          const isFocused = focused?.id === d.id;
          const dimmed = isFocusDim(d.id);
          const hovered = hoverDomainId === d.id;
          return (
            <div
              key={d.id}
              className="absolute"
              style={{ left: c.x, top: c.y, transform: "translate(-50%, -50%)", zIndex: 12 }}
            >
              {/* 轨道环（两圈，反向旋转制造纵深） */}
              <div
                className="sm-orbit-ring pointer-events-none absolute rounded-full border border-dashed"
                style={{
                  width: r * 2,
                  height: r * 2,
                  left: -r,
                  top: -r,
                  borderColor: `${d.color}${isFocused || hovered ? "66" : "2e"}`,
                  opacity: focused && !isFocused ? 0 : 1,
                  transition: "border-color 400ms, opacity 400ms",
                }}
              />
              <div
                className="sm-orbit-ring-inner pointer-events-none absolute rounded-full border"
                style={{
                  width: r * 1.52,
                  height: r * 1.52,
                  left: -r * 0.76,
                  top: -r * 0.76,
                  borderColor: `${d.color}1f`,
                  opacity: focused && !isFocused ? 0 : 1,
                  transition: "opacity 400ms",
                }}
              />

              {/* 恒星本体：86×86 的真实命中区（0 尺寸按钮无法聚焦、也无法用键盘触发） */}
              <button
                onClick={() => handleDomainClick(d.id)}
                onMouseEnter={() => setHoverDomainId(d.id)}
                onMouseLeave={() => setHoverDomainId(null)}
                aria-label={`进入${d.label}阶段，共 ${d.pages.length} 个页面`}
                className="group absolute left-0 top-0 flex h-[86px] w-[86px] -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full outline-none"
                style={{
                  opacity: dimmed ? 0.16 : 1,
                  transition: "opacity 420ms",
                  cursor: "pointer",
                }}
              >
                <span
                  className="sm-pulse-glow pointer-events-none absolute rounded-full blur-2xl"
                  style={{
                    width: 132,
                    height: 132,
                    background: d.glow,
                    opacity: hovered || isFocused ? 0.74 : 0.5,
                    transition: "opacity 420ms",
                  }}
                />
                <span
                  className="pointer-events-none absolute rounded-full blur-md"
                  style={{ width: 64, height: 64, background: d.color, opacity: 0.42 }}
                />
                <span
                  className="pointer-events-none absolute rounded-full border"
                  style={{ width: 84, height: 84, borderColor: `${d.color}59` }}
                />
                <span
                  className="pointer-events-none absolute rounded-full border"
                  style={{ width: 58, height: 58, borderColor: `${d.color}8c` }}
                />
                <span
                  className="relative block rounded-full transition-transform duration-500 group-hover:scale-110"
                  style={{
                    width: 34,
                    height: 34,
                    background: `radial-gradient(circle at 34% 30%, #ffffff 0%, ${d.color} 46%, ${d.color} 100%)`,
                    boxShadow: `0 0 22px ${d.glow}, 0 0 64px ${d.glow}`,
                  }}
                />

                {/* 恒星标签：默认只留「序号 + 阶段 + 页数」，tagline 悬停/聚焦才展开，
                    避免常驻文字与轨道上的行星标签互相压字 */}
                <span
                  className="pointer-events-none absolute left-1/2 top-[50px] flex w-[176px] -translate-x-1/2 flex-col items-center rounded-2xl px-2 py-1.5"
                  style={{
                    background: isDark
                      ? "radial-gradient(ellipse at center, rgba(5,7,15,0.86) 0%, rgba(5,7,15,0.38) 48%, rgba(5,7,15,0) 78%)"
                      : "radial-gradient(ellipse at center, rgba(22,35,61,0.9) 0%, rgba(22,35,61,0.45) 48%, rgba(22,35,61,0) 78%)",
                  }}
                >
                  <span className="flex items-baseline gap-1.5">
                    <span
                      className="font-mono text-[9.5px] tracking-[0.22em]"
                      style={{ color: d.color, opacity: 0.9 }}
                    >
                      {d.index}
                    </span>
                    <span className="sm-label-shadow text-[16px] font-semibold tracking-[0.14em] text-white">
                      {d.label}
                    </span>
                  </span>
                  <span
                    className="mt-0.5 rounded-full border px-2 py-[1px] text-[9.5px]"
                    style={{
                      borderColor: `${d.color}3d`,
                      color: d.color,
                      background: "rgba(8,11,20,0.72)",
                    }}
                  >
                    {d.pages.length} 页
                  </span>
                  <span
                    className="mt-1 whitespace-nowrap text-[10.5px] tracking-wide text-slate-400"
                    style={{
                      opacity: hovered || isFocused ? 1 : 0,
                      transform: hovered || isFocused ? "translateY(0)" : "translateY(-3px)",
                      transition: "opacity 260ms, transform 260ms",
                    }}
                  >
                    {d.tagline}
                  </span>
                </span>
              </button>
            </div>
          );
        })}

        {/* 行星（页面） */}
        {planets.map((p) => {
          const dimmed = isFocusDim(p.domain.id);
          return (
            <button
              key={p.page.id}
              onClick={() => {
                // 谋势下的三颗是虚拟页：后端还没有，走本地预判面板，不碰路由
                if (p.page.virtual) {
                  setTip(null);
                  setForesightTab(VIRTUAL_TAB[p.page.id] ?? 0);
                  return;
                }
                onOpenPage(p.page.id);
              }}
              onMouseEnter={() => showTip(p.page, p.domain, p.x, p.y)}
              onMouseLeave={() => hideTip(p.page.id)}
              onFocus={() => showTip(p.page, p.domain, p.x, p.y)}
              onBlur={() => hideTip(p.page.id)}
              aria-label={`${p.page.label} · ${p.domain.label}阶段`}
              className="sm-planet group absolute flex flex-col items-center outline-none"
              style={{
                left: p.x,
                top: p.y,
                transform: "translate(-50%, -50%)",
                animationDelay: `${140 + p.order * 34}ms`,
                opacity: dimmed
                  ? 0.2
                  : hoverDomainId && hoverDomainId !== p.domain.id
                    ? 0.42
                    : 1,
                transition: "opacity 260ms",
                zIndex: 5,
              }}
            >
              <span
                className="sm-planet-halo pointer-events-none absolute left-1/2 top-[4.5px] rounded-full"
                aria-hidden="true"
                style={{
                  width: 34,
                  height: 34,
                  marginLeft: -17,
                  marginTop: -17,
                  background: `radial-gradient(circle, ${p.domain.glow} 0%, transparent 68%)`,
                }}
              />
              <span
                className="relative flex h-[9px] w-[9px] items-center justify-center rounded-full transition-transform duration-300 group-hover:scale-[1.7] group-focus-visible:scale-[1.7]"
                style={{
                  background: p.domain.color,
                  boxShadow: `0 0 10px ${p.domain.glow}`,
                }}
              >
                {/* 虚拟节点（尚无后端页面）用虚线环标注，避免误以为是正式页面 */}
                {p.page.virtual && (
                  <span
                    className="pointer-events-none absolute inset-[-6px] rounded-full border border-dashed"
                    style={{ borderColor: `${p.domain.color}99` }}
                  />
                )}
                <span
                  className="sm-twinkle absolute rounded-full"
                  style={{
                    width: 20,
                    height: 20,
                    background: p.domain.glow,
                    opacity: 0.24,
                    animationDelay: `${(p.order % 7) * 320}ms`,
                  }}
                />
              </span>
              <span className="sm-label-shadow mt-[7px] whitespace-nowrap text-[11.5px] font-medium tracking-[0.02em] text-slate-300 transition-colors duration-200 group-hover:text-white">
                {p.page.label}
              </span>
            </button>
          );
        })}
      </div>

      {/* 顶部标题（聚焦时让位给返回按钮） */}
      <div
        className="pointer-events-none absolute left-6 top-[74px] select-none"
        style={{
          opacity: focused ? 0 : 1,
          transform: focused ? "translateY(-6px)" : "none",
          transition: "opacity 260ms, transform 260ms",
        }}
      >
        <p className="font-mono text-[10px] uppercase tracking-[0.34em] text-slate-500">
          Constellation Map
        </p>
        <h1 className="sm-title mt-1.5 text-[22px] font-bold tracking-wide">经营星图</h1>
        <p className="mt-1 text-[11.5px] text-slate-400">
          点击恒星进入阶段 · 点击行星直达页面 · ⌘K 搜索
        </p>
      </div>

      {/* 聚焦态：返回星系 */}
      <div
        className="absolute left-6 top-[74px] flex items-center gap-3"
        style={{
          opacity: focused ? 1 : 0,
          pointerEvents: focused ? "auto" : "none",
          transition: "opacity 260ms",
        }}
      >
        <button
          onClick={() => setFocusId(null)}
          className="flex items-center gap-2 rounded-full border border-white/12 bg-white/[0.05] px-3.5 py-2 text-xs text-slate-300 transition-colors hover:border-white/25 hover:text-white"
          style={{ backdropFilter: "blur(10px)" }}
        >
          <RotateCcw size={13} />
          返回星系
          <kbd className="ml-1 rounded border border-white/15 px-1 py-[1px] text-[9.5px] text-slate-500">
            ESC
          </kbd>
        </button>
        {focused && (
          <div className="flex flex-col">
            <span className="font-mono text-[10px] tracking-[0.3em]" style={{ color: focused.color }}>
              {focused.index}
            </span>
            <span className="text-[15px] font-semibold text-white">
              {focused.label}
              <span className="ml-2 text-[11px] font-normal text-slate-400">{focused.tagline}</span>
            </span>
          </div>
        )}
      </div>

      {/* 今日动线 */}
      <div
        className="absolute bottom-5 left-1/2 -translate-x-1/2"
        style={{
          opacity: focused ? 0 : 1,
          transform: focused ? "translate(-50%, 10px)" : "translateX(-50%)",
          pointerEvents: focused ? "none" : "auto",
          transition: "opacity 300ms, transform 300ms",
        }}
      >
        <div
          className="flex items-center gap-1 rounded-full border border-white/10 bg-[#0a0e1a]/80 px-2.5 py-1.5 text-slate-300 shadow-2xl"
          style={{ backdropFilter: "blur(14px)" }}
        >
          <span className="px-2 font-mono text-[10px] uppercase tracking-[0.22em] text-slate-500">
            今日动线
          </span>
          {TODAY_FLOW.map((step, i) => {
            const domain = domains.find((d) => d.id === step.domainId);
            if (!domain || !domain.pages.some((p) => p.id === step.pageId)) return null;
            return (
              <span key={step.pageId} className="flex items-center gap-1">
                {i > 0 && <span className="px-0.5 text-[11px] text-slate-600">→</span>}
                <button
                  onClick={() => onOpenPage(step.pageId)}
                  className="flex items-center gap-1.5 rounded-full px-3 py-1 text-[11.5px] font-medium transition-colors hover:bg-white/10 hover:text-white"
                >
                  <span
                    className="h-[5px] w-[5px] rounded-full"
                    style={{ background: domain.color, boxShadow: `0 0 6px ${domain.glow}` }}
                  />
                  {step.label}
                </button>
              </span>
            );
          })}
        </div>
      </div>

      {/* ── 行星说明卡 ──
          单独挂在这一层（而不是塞在行星按钮里）：按钮只有 9px、z-index 5，
          卡片会被恒星容器（z-index 12）和相邻行星盖住。
          放在这里 z-index 90、pointer-events-none，永远在最上层，
          也不受镜头 scale 影响 —— 放大后文字不会跟着变糊。 */}
      {tip && tipPos && (
        <div
          className="pointer-events-none absolute z-[90]"
          style={{
            left: tipPos.x,
            top: tipPos.y,
            transform: "translate(-50%, calc(-100% - 20px))",
          }}
        >
          <div
            key={tip.page.id}
            className="sm-tip relative flex flex-col items-center gap-0.5 rounded-xl border px-3 py-2 text-center shadow-2xl"
            style={{
              borderColor: `${tip.domain.color}4d`,
              background: "rgba(8,12,24,0.94)",
              backdropFilter: "blur(12px)",
              boxShadow: `0 12px 34px rgba(0,0,0,0.55), 0 0 0 1px rgba(255,255,255,0.03) inset`,
            }}
          >
            <span className="flex items-center gap-1.5 whitespace-nowrap text-[12px] font-semibold text-white">
              <span
                className="h-[5px] w-[5px] rounded-full"
                style={{ background: tip.domain.color, boxShadow: `0 0 6px ${tip.domain.glow}` }}
              />
              {tip.page.label}
            </span>
            <span className="whitespace-nowrap text-[9.5px] tracking-wide text-slate-400">
              {tip.page.labelEn}
            </span>
            <span
              className="mt-0.5 flex items-center gap-0.5 whitespace-nowrap text-[9.5px] font-medium"
              style={{ color: tip.domain.color }}
            >
              {tip.page.virtual ? "查看预判" : "进入页面"} <ArrowUpRight size={9} />
            </span>
            {/* 底部小三角，指向行星 */}
            <span
              className="absolute left-1/2 top-full h-2 w-2 -translate-x-1/2 -translate-y-1/2 rotate-45 border-b border-r"
              style={{
                background: "rgba(8,12,24,0.94)",
                borderColor: `${tip.domain.color}4d`,
              }}
            />
          </div>
        </div>
      )}

      {/* 谋势预判面板（虚拟页，后端未上线，本地模拟数据） */}
      {foresightTab !== null && (
        <ForesightPanel
          initialSection={foresightTab}
          onClose={() => setForesightTab(null)}
        />
      )}

      {domains.length === 0 && (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-slate-400">
          <p className="text-sm">当前账号还没有被授权的业务页面</p>
          <p className="text-xs opacity-70">请联系管理员配置页面权限</p>
        </div>
      )}
    </div>
  );
}
