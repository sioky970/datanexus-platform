/**
 * 谋势 · 未来经营预判（单页长滚动版，2026-11-24）
 *
 * 这是「谋势」星域三颗虚拟行星的落点：时间节点 / 机会窗口 / 行动建议。
 * 后端暂无对应页面，所以仍在星图内以覆盖面板形式呈现，不走路由 ——
 * 不碰 pageMeta 与页面权限套餐（page_permission_plans）。
 *
 * 结构：不再用顶部 tab 切换，三部分在同一页内连续排布，向下滚动阅读；
 * 左侧目录吸顶跟随，并按滚动位置高亮当前章节。点哪颗行星进来，
 * 就落在对应章节（仍由 StarMapHome 的 VIRTUAL_TAB 决定）。
 */

import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import OverlayShell from "./OverlayShell";
import SectionQALayer from "./SectionQALayer";
import { renderMarkdown } from "../components/AnalysisPanel";
import { fetchAllLatestReports, resolveReportShopId } from "../lib/report-api";
import {
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  CalendarDays,
  Info,
  ListChecks,
  TrendingUp,
  X,
} from "lucide-react";
import {
  buildForecast,
  type ActionItem,
  type ForecastNode,
  type PriceDir,
  type PriceWindow,
  type SeasonBand,
} from "./foresight-data";

const ACCENT = "#f472b6";
const ACCENT_SOFT = "rgba(244,114,182,0.14)";
const ACCENT_LINE = "rgba(244,114,182,0.28)";
const ACCENT_TEXT = "#fbcfe8";

const SECTIONS = [
  {
    key: "calendar",
    label: "时间节点",
    hint: "未来 90 天节点与淡旺季",
    icon: CalendarDays,
    meta: "90 天",
  },
  {
    key: "window",
    label: "机会窗口",
    hint: "蓄水 · 冲刺 · 返场",
    icon: TrendingUp,
    meta: "3 段",
  },
  {
    key: "action",
    label: "行动建议",
    hint: "按 P0 / P1 / P2 排序",
    icon: ListChecks,
    meta: "P0–P2",
  },
] as const;

interface ForesightPanelProps {
  /** 首次打开的章节：0=时间节点 1=机会窗口 2=行动建议 */
  initialSection?: number;
  onClose: () => void;
}

const PRICE_META: Record<
  PriceDir,
  { label: string; color: string; icon: typeof ArrowUpRight }
> = {
  up: { label: "可提价", color: "#fb7185", icon: ArrowUpRight },
  hold: { label: "守价", color: "#94a3b8", icon: ArrowRight },
  down: { label: "让利", color: "#38bdf8", icon: ArrowDownRight },
};

const LEVEL_COLOR: Record<"旺" | "平" | "淡", string> = {
  旺: "#fb7185",
  平: "#94a3b8",
  淡: "#38bdf8",
};

/** 生成时间显示成「生成于 12-01 03:43」；ISO 缺失或非法时退回文案，不显示 Invalid Date */
function formatAIGeneratedAt(iso?: string): string {
  if (!iso) return "今日生成";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "今日生成";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `生成于 ${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

const AI_SECTION_CODES = [
  "foresight-calendar",
  "foresight-window",
  "foresight-action",
] as const;

export default function ForesightPanel({
  initialSection = 0,
  onClose,
}: ForesightPanelProps) {
  const forecast = useMemo(() => buildForecast(), []);

  // 2026-12-01：接内容生成流水线。三段内容已由后端按「页面级一次生成」
  // 落进 analysis_report_cache（entry 就是这三颗行星的 id），这里直接读最新一版。
  // 读不到（未生成/无权限/网络失败）就退回原来的日历规则推演，
  // 保证面板永远有内容，不会出现空白页。
  const [aiSections, setAiSections] = useState<
    Record<string, { markdown: string; generatedAt?: string }>
  >({});
  const [aiChecked, setAiChecked] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const shopId = await resolveReportShopId();
        if (!shopId) return;
        const all = await fetchAllLatestReports(shopId);
        const next: Record<string, { markdown: string; generatedAt?: string }> = {};
        for (const code of AI_SECTION_CODES) {
          const item = all?.[code];
          const md = (item?.reportMarkdown ?? "").trim();
          if (item?.found !== false && md) {
            next[code] = { markdown: md, generatedAt: item?.generatedAt };
          }
        }
        if (alive && Object.keys(next).length > 0) setAiSections(next);
      } catch {
        /* 静默回落 */
      } finally {
        if (alive) setAiChecked(true);
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const hasAI = Object.keys(aiSections).length > 0;
  const initial = Math.min(
    Math.max(initialSection, 0),
    SECTIONS.length - 1,
  );

  const scrollRef = useRef<HTMLDivElement | null>(null);
  const sectionRefs = useRef<(HTMLElement | null)[]>([]);

  const [active, setActive] = useState(initial);
  const [progress, setProgress] = useState(0);
  const [revealed, setRevealed] = useState<Set<number>>(
    () => new Set(Array.from({ length: initial + 1 }, (_, i) => i)),
  );

  const scrollToSection = useCallback((index: number, smooth = true) => {
    const el = sectionRefs.current[index];
    if (!el) return;
    const reduce =
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollIntoView({
      behavior: smooth && !reduce ? "smooth" : "auto",
      block: "start",
    });
    setActive(index);
  }, []);

  // 首次打开时落到行星对应的章节；面板每次打开都会重新挂载。
  useEffect(() => {
    let inner = 0;
    const outer = requestAnimationFrame(() => {
      inner = requestAnimationFrame(() => scrollToSection(initial, false));
    });
    return () => {
      cancelAnimationFrame(outer);
      if (inner) cancelAnimationFrame(inner);
    };
  }, [initial, scrollToSection]);

  // 滚动位置 → 当前章节 + 阅读进度。
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;

    let raf = 0;
    const update = () => {
      raf = 0;
      const containerTop = el.getBoundingClientRect().top;
      let next = 0;
      sectionRefs.current.forEach((section, index) => {
        if (!section) return;
        if (section.getBoundingClientRect().top - containerTop <= 96) {
          next = index;
        }
      });
      setActive(next);

      const max = el.scrollHeight - el.clientHeight;
      setProgress(max > 0 ? Math.min(1, Math.max(0, el.scrollTop / max)) : 0);
    };

    const onScroll = () => {
      if (!raf) raf = requestAnimationFrame(update);
    };

    el.addEventListener("scroll", onScroll, { passive: true });
    update();
    return () => {
      el.removeEventListener("scroll", onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);

  // 章节进入视口时淡入上浮，长页滚动时不至于一屏到底。
  useEffect(() => {
    const root = scrollRef.current;
    if (!root) return;

    if (typeof IntersectionObserver === "undefined") {
      setRevealed(new Set(SECTIONS.map((_, index) => index)));
      return;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        setRevealed((prev) => {
          let changed = false;
          const next = new Set(prev);
          entries.forEach((entry) => {
            if (!entry.isIntersecting) return;
            const index = Number(
              (entry.target as HTMLElement).dataset.sectionIndex,
            );
            if (!next.has(index)) {
              next.add(index);
              changed = true;
            }
          });
          return changed ? next : prev;
        });
      },
      {
        root,
        rootMargin: "0px 0px -12% 0px",
        threshold: 0.01,
      },
    );

    sectionRefs.current.forEach((section) => {
      if (section) observer.observe(section);
    });
    return () => observer.disconnect();
  }, []);

  // 浮层外壳（portal / fixed / 顶栏避让 / ESC / 焦点）统一由 OverlayShell 负责
  return (
    <OverlayShell onClose={onClose} labelledBy="sm-foresight-title" tone="dark">
        {/* 顶部光晕 */}
        <div
          className="pointer-events-none absolute inset-x-0 top-0 h-40"
          style={{
            background: `radial-gradient(ellipse at 22% 0%, ${ACCENT_SOFT} 0%, rgba(244,114,182,0) 68%)`,
          }}
        />

        {/* ── 头部 ── */}
        <header className="relative shrink-0 px-4 pb-4 pt-5 sm:px-6">
          <div className="flex items-start justify-between gap-4">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className="rounded-md px-1.5 py-[2px] font-mono text-[9.5px] tracking-[0.2em]"
                  style={{ background: ACCENT_SOFT, color: ACCENT }}
                >
                  05 FORESIGHT
                </span>
                <h2
                  id="sm-foresight-title"
                  className="text-[19px] font-bold tracking-wide text-white"
                >
                  谋势 · 未来经营预判
                </h2>
                <span
                  className="rounded-full border px-2 py-[1px] text-[9.5px]"
                  style={
                    hasAI
                      ? {
                          borderColor: "rgba(52,211,153,0.45)",
                          background: "rgba(52,211,153,0.12)",
                          color: "#6ee7b7",
                        }
                      : { borderColor: "rgba(255,255,255,0.12)", color: "#94a3b8" }
                  }
                >
                  {hasAI ? "AI 推演" : aiChecked ? "规则推演" : "读取中"}
                </span>
              </div>
              <p className="mt-1.5 text-[11.5px] leading-relaxed text-slate-400">
                {hasAI
                  ? `基于本店采集数据生成 · ${formatAIGeneratedAt(aiSections["foresight-calendar"]?.generatedAt)} · 覆盖未来 ${forecast.horizonDays} 天`
                  : `基准 ${forecast.generatedAt} · 覆盖未来 ${forecast.horizonDays} 天 · 近期 ${forecast.nodes.length} 个节点 · ${forecast.actions.length} 条行动建议`}
              </p>
              <p className="mt-0.5 text-[10px] text-slate-500">
                三部分连续阅读，滚动时目录自动定位
              </p>
            </div>
            <button
              onClick={onClose}
              className="shrink-0 rounded-lg border border-white/10 p-1.5 text-slate-400 transition-colors hover:border-white/25 hover:text-white"
              aria-label="关闭预判"
            >
              <X size={15} />
            </button>
          </div>
        </header>

        {/* 阅读进度：贴在头部下方，随滚动增长 */}
        <div className="relative h-[2px] shrink-0 overflow-hidden bg-white/[0.04]">
          <div
            className="h-full w-full origin-left"
            style={{
              transform: `scaleX(${progress})`,
              background: `linear-gradient(90deg, ${ACCENT}66, ${ACCENT})`,
              transition: "transform 90ms linear",
            }}
          />
        </div>

        {/* ── 单页长滚动主体 ── */}
        <div
          ref={scrollRef}
          className="sm-scroll relative min-h-0 flex-1 overflow-y-auto overscroll-contain"
        >
          <div className="mx-auto w-full max-w-[1060px] px-4 pb-14 pt-2 sm:px-6 lg:px-8">
            {/* 窄屏：目录变成吸顶横条；宽屏隐藏 */}
            <nav
              className="sticky top-0 z-30 -mx-4 mb-1 border-b border-white/8 bg-[#0a1220]/92 px-4 py-2 backdrop-blur-md sm:-mx-6 sm:px-6 lg:hidden"
              aria-label="预判章节"
            >
              <div className="sm-scroll flex gap-1.5 overflow-x-auto">
                {SECTIONS.map((section, index) => {
                  const Icon = section.icon;
                  const on = active === index;
                  return (
                    <button
                      key={section.key}
                      onClick={() => scrollToSection(index)}
                      className="flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1.5 text-[11.5px] font-medium transition-colors"
                      style={{
                        borderColor: on ? ACCENT_LINE : "rgba(255,255,255,0.08)",
                        background: on ? ACCENT_SOFT : "transparent",
                        color: on ? ACCENT_TEXT : "#94a3b8",
                      }}
                      aria-current={on ? "location" : undefined}
                    >
                      <Icon size={12} />
                      {section.label}
                    </button>
                  );
                })}
              </div>
            </nav>

            <div className="lg:grid lg:grid-cols-[192px_minmax(0,1fr)] lg:gap-10">
              {/* 宽屏：左侧目录随滚动吸顶 */}
              <aside className="hidden lg:block">
                <div className="sticky top-0 pb-6 pt-3">
                  <p className="font-mono text-[9px] tracking-[0.24em] text-slate-500">
                    CONTENTS
                  </p>

                  <nav className="mt-3 border-l border-white/8" aria-label="预判章节">
                    {SECTIONS.map((section, index) => {
                      const on = active === index;
                      return (
                        <button
                          key={section.key}
                          onClick={() => scrollToSection(index)}
                          className={`group relative -ml-px flex w-full items-start gap-3 border-l-2 py-2.5 pl-4 pr-2 text-left transition-colors ${
                            on
                              ? "border-[#f472b6] bg-white/[0.045]"
                              : "border-transparent hover:border-white/20 hover:bg-white/[0.02]"
                          }`}
                          aria-current={on ? "location" : undefined}
                        >
                          <span
                            className="mt-[4px] h-[6px] w-[6px] shrink-0 rounded-full"
                            style={{
                              background: on
                                ? ACCENT
                                : "rgba(148,163,184,0.45)",
                              boxShadow: on ? `0 0 10px ${ACCENT}` : "none",
                            }}
                          />
                          <span className="min-w-0">
                            <span className="flex items-center gap-1.5">
                              <span className="font-mono text-[9px] text-slate-500">
                                0{index + 1}
                              </span>
                              <span
                                className={`text-[12px] font-medium ${
                                  on ? "text-white" : "text-slate-300"
                                }`}
                              >
                                {section.label}
                              </span>
                            </span>
                            <span className="mt-0.5 block text-[10px] leading-relaxed text-slate-500">
                              {section.hint}
                            </span>
                          </span>
                        </button>
                      );
                    })}
                  </nav>

                  <div className="mt-5 border-t border-white/8 pt-3">
                    <div className="flex items-center justify-between text-[9.5px] text-slate-500">
                      <span>阅读进度</span>
                      <span className="font-mono">
                        {Math.round(progress * 100)}%
                      </span>
                    </div>
                    <div className="mt-1.5 h-[2px] overflow-hidden rounded-full bg-white/8">
                      <div
                        className="h-full origin-left rounded-full"
                        style={{
                          transform: `scaleX(${progress})`,
                          background: ACCENT,
                        }}
                      />
                    </div>
                    <p className="mt-3 text-[10px] leading-relaxed text-slate-500">
                      {hasAI
                        ? "由内容生成流水线基于本店采集数据生成。"
                        : "节点由日历规则生成，不写死日期；接入真实数据后替换为模型输出。"}
                    </p>
                  </div>
                </div>
              </aside>

              {/* 正文：三个章节连续排布 */}
              <main className="min-w-0 pt-4 lg:pt-3">
                <Section
                  index={0}
                  id="foresight-calendar"
                  title="时间节点"
                  meta="90 天"
                  description="未来 90 天的节日、平台大促与节令，以及判断某天该不该动手的淡旺季基线。"
                  revealed={revealed.has(0)}
                  setRef={(el) => {
                    sectionRefs.current[0] = el;
                  }}
                >
                  {aiSections["foresight-calendar"] ? (
                    <div className="sm-foresight-ai">
                      {renderMarkdown(aiSections["foresight-calendar"].markdown)}
                    </div>
                  ) : (
                    <CalendarSection
                      nodes={forecast.nodes}
                      seasons={forecast.seasons}
                    />
                  )}
                </Section>

                <Section
                  index={1}
                  id="foresight-window"
                  title="机会窗口"
                  meta="3 段"
                  description="每个节点按蓄水、冲刺、返场三段展开，分别给出价格与推广动作。"
                  revealed={revealed.has(1)}
                  setRef={(el) => {
                    sectionRefs.current[1] = el;
                  }}
                >
                  {aiSections["foresight-window"] ? (
                    <div className="sm-foresight-ai">
                      {renderMarkdown(aiSections["foresight-window"].markdown)}
                    </div>
                  ) : (
                    <WindowSection
                      windows={forecast.windows}
                      nodes={forecast.nodes}
                    />
                  )}
                </Section>

                <Section
                  index={2}
                  id="foresight-action"
                  title="行动建议"
                  meta="P0–P2"
                  description="按优先级排序的可执行动作，每条都标明判断依据。"
                  revealed={revealed.has(2)}
                  setRef={(el) => {
                    sectionRefs.current[2] = el;
                  }}
                >
                  {aiSections["foresight-action"] ? (
                    <div className="sm-foresight-ai">
                      {renderMarkdown(aiSections["foresight-action"].markdown)}
                    </div>
                  ) : (
                    <ActionSection actions={forecast.actions} />
                  )}
                </Section>

                <div className="mt-10 flex items-center gap-3 border-t border-white/8 pt-5">
                  <span className="h-px flex-1 bg-white/8" />
                  <span className="font-mono text-[9px] tracking-[0.2em] text-slate-600">
                    END OF FORESIGHT
                  </span>
                  <span className="h-px flex-1 bg-white/8" />
                </div>
              </main>
            </div>
          </div>
        </div>

        {/* ── 底部声明 ── */}
        <div className="relative flex shrink-0 items-center gap-1.5 border-t border-white/8 px-4 py-2.5 sm:px-6">
          <Info size={11} className="shrink-0 text-slate-500" />
          <p className="text-[10.5px] leading-relaxed text-slate-500">
            {hasAI
              ? "以上推演由模型基于本店采集数据生成，仅供筹谋参考，不构成定价决策依据。"
              : "以上为基于日历规则与行业淡旺季的推演，仅供筹谋参考，不构成定价决策依据。接入真实数据后即替换为模型输出。"}
          </p>
        </div>

        {/* 章节选中 + AI 问答层（2026-11-26）：三个 <section> 章节可选中并与 AI 问答；
            tone=dark 与面板深色配色一致 */}
        <SectionQALayer targetRef={scrollRef} pageTitle="谋势 · 未来经营预判" tone="dark" />
    </OverlayShell>
  );
}

/* ────────────────────────── 章节骨架 ────────────────────────── */

function Section({
  index,
  id,
  title,
  meta,
  description,
  revealed,
  setRef,
  children,
}: {
  index: number;
  id: string;
  title: string;
  meta: string;
  description: string;
  revealed: boolean;
  setRef: (el: HTMLElement | null) => void;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      ref={setRef}
      data-section-index={index}
      className={`sm-foresight-section scroll-mt-20 border-t border-white/8 pt-8 first:border-t-0 first:pt-0 lg:scroll-mt-3 ${
        revealed ? "is-visible" : ""
      }`}
      aria-labelledby={`${id}-title`}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2.5">
            <span
              className="font-mono text-[10px] tracking-[0.2em]"
              style={{ color: ACCENT }}
            >
              0{index + 1}
            </span>
            <h3
              id={`${id}-title`}
              className="text-[17px] font-semibold tracking-wide text-white"
            >
              {title}
            </h3>
          </div>
          <p className="mt-1.5 max-w-[560px] text-[11.5px] leading-relaxed text-slate-400">
            {description}
          </p>
        </div>
        <span className="shrink-0 rounded-full border border-white/10 px-2 py-[2px] text-[9.5px] text-slate-500">
          {meta}
        </span>
      </div>
      <div className="mt-5">{children}</div>
    </section>
  );
}

/* ────────────────────────── 01：时间节点 ────────────────────────── */

function CalendarSection({
  nodes,
  seasons,
}: {
  nodes: ForecastNode[];
  seasons: SeasonBand[];
}) {
  if (nodes.length === 0) {
    return <Empty text="未来 90 天没有识别到节点（春节表可能已过期）" />;
  }

  return (
    <div>
      <div className="flex items-center justify-between border-b border-white/6 pb-1.5">
        <span className="font-mono text-[9px] tracking-[0.18em] text-slate-500">
          UPCOMING / 由近及远
        </span>
        <span className="text-[9.5px] text-slate-500">相对热度 0–100</span>
      </div>

      <div>
        {nodes.map((node, index) => (
          <NodeRow key={node.id} node={node} first={index === 0} />
        ))}
      </div>

      <div className="mt-8">
        <p className="font-mono text-[9px] tracking-[0.2em] text-slate-500">
          SEASON BASELINE
        </p>
        <p className="mt-1 text-[12.5px] font-medium text-slate-200">
          行业淡旺季基线
        </p>
        <p className="mt-1 max-w-[560px] text-[10.5px] leading-relaxed text-slate-500">
          判断某天该不该动手的前提。旺 = 需求抬升，淡 = 保守守价。
        </p>
        <div className="mt-2 grid gap-x-6 sm:grid-cols-2">
          {seasons.map((season) => (
            <SeasonRow key={season.range} season={season} />
          ))}
        </div>
      </div>
    </div>
  );
}

function NodeRow({ node, first }: { node: ForecastNode; first: boolean }) {
  const price = PRICE_META[node.price.dir];
  const PriceIcon = price.icon;
  const urgent = node.daysAway <= 14;

  return (
    <article className="grid gap-x-5 gap-y-2 border-b border-white/6 py-4 sm:grid-cols-[92px_minmax(0,1fr)]">
      <div>
        <p className="font-mono text-[15px] font-semibold text-white">
          {node.dateLabel}
        </p>
        <p
          className="mt-0.5 text-[10px]"
          style={{ color: urgent ? "#fda4af" : "#94a3b8" }}
        >
          {node.daysAway === 0 ? "今天" : `${node.daysAway} 天后`}
        </p>
        <span className="mt-2 inline-block rounded border border-white/10 px-1.5 py-[1px] text-[9px] text-slate-400">
          {node.kindLabel}
        </span>
      </div>

      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
          <h4 className="text-[13.5px] font-medium text-slate-100">
            {node.name}
          </h4>
          <span
            className="flex items-center gap-1 text-[9.5px]"
            style={{ color: price.color }}
          >
            <PriceIcon size={10} />
            {price.label}
          </span>
          {first && (
            <span
              className="rounded-full px-1.5 py-[1px] text-[9px]"
              style={{ background: ACCENT_SOFT, color: ACCENT_TEXT }}
            >
              最近
            </span>
          )}
          <span className="ml-auto font-mono text-[10px] text-slate-500">
            热度 {node.heat}
          </span>
        </div>

        <div className="mt-1.5 h-[3px] w-full overflow-hidden rounded-full bg-white/6">
          <div
            className="h-full rounded-full"
            style={{
              width: `${node.heat}%`,
              background: `linear-gradient(90deg, ${ACCENT}77, ${ACCENT})`,
            }}
          />
        </div>

        <p className="mt-2 text-[11.5px] leading-relaxed text-slate-400">
          {node.note}
        </p>

        <p
          className="mt-2 border-l pl-2.5 text-[10.5px] leading-relaxed text-slate-400"
          style={{ borderColor: ACCENT_LINE }}
        >
          <span className="mr-1.5 text-slate-500">价格</span>
          {node.price.text}
        </p>

        <ul className="mt-2 space-y-1">
          {node.actions.map((action) => (
            <li
              key={action}
              className="flex gap-1.5 text-[10.5px] leading-relaxed text-slate-400"
            >
              <span
                className="mt-[5px] h-[3px] w-[3px] shrink-0 rounded-full"
                style={{ background: ACCENT }}
              />
              {action}
            </li>
          ))}
        </ul>
      </div>
    </article>
  );
}

function SeasonRow({ season }: { season: SeasonBand }) {
  return (
    <div className="flex items-start gap-2.5 border-t border-white/5 py-2.5">
      <span
        className="mt-[1px] flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-[10px] font-bold"
        style={{
          background: `${LEVEL_COLOR[season.level]}22`,
          color: LEVEL_COLOR[season.level],
        }}
      >
        {season.level}
      </span>
      <div className="min-w-0">
        <p className="text-[11.5px] text-slate-200">
          {season.label}
          <span className="ml-2 font-mono text-[9.5px] text-slate-500">
            {season.range}
          </span>
        </p>
        <p className="mt-0.5 text-[10.5px] leading-relaxed text-slate-500">
          {season.hint}
        </p>
      </div>
    </div>
  );
}

/* ────────────────────────── 02：机会窗口 ────────────────────────── */

function WindowSection({
  windows,
  nodes,
}: {
  windows: PriceWindow[];
  nodes: ForecastNode[];
}) {
  if (windows.length === 0) return <Empty text="暂无可推演的窗口" />;

  // 必须按节点分组：两个节点的窗口混在一列时，用户无法判断哪段属于哪个节点
  const groups = nodes
    .slice(0, 2)
    .map((node) => ({
      node,
      list: windows.filter((window) => window.nodeId === node.id),
    }))
    .filter((group) => group.list.length > 0);

  return (
    <div>
      <p className="mb-4 max-w-[640px] text-[11px] leading-relaxed text-slate-400">
        每个节点按 <span className="text-slate-200">蓄水 → 冲刺 → 返场</span>{" "}
        三段展开。价格能不能动，看的不是「我想不想涨」，而是这个时段顾客是「逛」还是「抢」。
        已结束的窗口不再列出；标「已开始」的只剩后半段，动作要压缩。
      </p>

      <div className="space-y-6">
        {groups.map(({ node, list }) => (
          <div key={node.id}>
            <div className="mb-2 flex flex-wrap items-center gap-2 border-b border-white/6 pb-2">
              <span
                className="h-[7px] w-[7px] rounded-full"
                style={{ background: ACCENT, boxShadow: `0 0 8px ${ACCENT}` }}
              />
              <p className="text-[12.5px] font-medium text-slate-100">
                {node.name}
              </p>
              <span className="font-mono text-[10.5px] text-slate-500">
                {node.dateLabel}
              </span>
              <span
                className="rounded-full px-1.5 py-[1px] text-[9.5px]"
                style={{
                  background:
                    node.daysAway <= 14
                      ? "rgba(251,113,133,0.16)"
                      : "rgba(255,255,255,0.05)",
                  color: node.daysAway <= 14 ? "#fda4af" : "#94a3b8",
                }}
              >
                {node.daysAway === 0 ? "今天" : `${node.daysAway} 天后`}
              </span>
              <span className="text-[10px] text-slate-500">
                热度 {node.heat}
              </span>
            </div>

            <div>
              {list.map((window) => (
                <WindowRow key={window.id} window={window} />
              ))}
            </div>
          </div>
        ))}
      </div>

      <p className="mt-4 text-[10.5px] leading-relaxed text-slate-500">
        说明：若两个节点间隔不足 14 天（例如圣诞与元旦），后一个节点的蓄水期会与前一个的返场期重叠，
        实际执行以先到的节点为准，不要把两套力度叠加。
      </p>
    </div>
  );
}

function WindowRow({ window: w }: { window: PriceWindow }) {
  const isPeak = w.phase === "冲刺期";
  return (
    <div
      className="grid grid-cols-1 gap-2 border-b border-white/6 px-3 py-3 sm:grid-cols-[104px_1fr_1fr_56px] sm:items-start"
      style={
        w.soon
          ? {
              background: "rgba(244,114,182,0.045)",
              borderRadius: "0.5rem",
            }
          : undefined
      }
    >
      <div>
        <p className="flex items-center gap-1.5 text-[11.5px] font-medium text-slate-200">
          <span
            className="h-[5px] w-[5px] rounded-full"
            style={{ background: isPeak ? ACCENT : "#64748b" }}
          />
          {w.phase}
          {w.started && (
            <span className="rounded-full bg-amber-400/15 px-1.5 py-[1px] text-[9px] text-amber-300">
              已开始
            </span>
          )}
        </p>
        <p className="mt-0.5 pl-[11px] font-mono text-[10.5px] text-slate-500">
          {w.range}
        </p>
      </div>
      <div className="flex gap-1.5">
        <span className="mt-[2px] shrink-0 text-[9.5px] text-slate-500">
          价格
        </span>
        <p className="text-[10.5px] leading-relaxed text-slate-300">
          {w.price}
        </p>
      </div>
      <div className="flex gap-1.5">
        <span className="mt-[2px] shrink-0 text-[9.5px] text-slate-500">
          推广
        </span>
        <p className="text-[10.5px] leading-relaxed text-slate-300">{w.promo}</p>
      </div>
      <div className="sm:text-right">
        <span
          className="rounded-full px-2 py-[1px] text-[9.5px]"
          style={{
            background: w.strength === "高" ? ACCENT_SOFT : "rgba(255,255,255,0.05)",
            color: w.strength === "高" ? ACCENT_TEXT : "#94a3b8",
          }}
        >
          强度 {w.strength}
        </span>
      </div>
    </div>
  );
}

/* ────────────────────────── 03：行动建议 ────────────────────────── */

const PRIORITY_COLOR: Record<ActionItem["priority"], string> = {
  P0: "#fb7185",
  P1: "#fbbf24",
  P2: "#94a3b8",
};

function ActionSection({ actions }: { actions: ActionItem[] }) {
  return (
    <div>
      <p className="mb-3 max-w-[640px] text-[11px] leading-relaxed text-slate-400">
        按优先级排序。P0 是本周就要动的，P1 是下个节点前要准备的，P2
        是容易被忽略但会卡住执行的。
      </p>

      <div>
        {actions.map((action) => (
          <div
            key={action.title}
            className="border-b border-white/6 py-4 first:pt-0 last:border-b-0"
          >
            <div className="flex flex-wrap items-center gap-2">
              <span
                className="rounded px-1.5 py-[1px] font-mono text-[9.5px] font-bold"
                style={{
                  background: `${PRIORITY_COLOR[action.priority]}1f`,
                  color: PRIORITY_COLOR[action.priority],
                }}
              >
                {action.priority}
              </span>
              <span className="rounded border border-white/10 px-1.5 py-[1px] text-[9.5px] text-slate-400">
                {action.area}
              </span>
              <p className="text-[12.5px] font-medium text-slate-100">
                {action.title}
              </p>
            </div>
            <p className="mt-2 text-[11px] leading-relaxed text-slate-300">
              {action.detail}
            </p>
            <p className="mt-1.5 flex gap-1.5 text-[10.5px] leading-relaxed text-slate-500">
              <span className="shrink-0" style={{ color: ACCENT }}>
                依据
              </span>
              {action.basis}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}

function Empty({ text }: { text: string }) {
  return (
    <div className="flex h-40 items-center justify-center text-[12px] text-slate-500">
      {text}
    </div>
  );
}
