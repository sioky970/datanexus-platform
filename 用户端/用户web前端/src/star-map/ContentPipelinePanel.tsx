/**
 * 内容生成进度面板（2026-12-01）
 *
 * 一条链路只有一个触发源：采集数据入库。所以这里没有「开始生成」按钮，
 * 只有「正在发生什么」——运行中出现环形进度，点开看「星域 → 页面 → 章节」三层明细，
 * 完成后自动收成一颗绿点，不打扰。
 *
 * 视觉承接星图：深色玻璃、星域色做强调、章节用点阵（空心=待生成，实心=已完成，
 * 呼吸环=正在写）。不引入任何新的色板，避免和星图的五色域打架。
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, Check, ChevronDown, Loader2, Sparkles, X } from "lucide-react";
import { resolveReportShopId } from "@/lib/report-api";
import {
  fetchLatestContentPipelineJob,
  isContentPipelineActive,
  type ContentPipelineDomain,
  type ContentPipelineJob,
  type ContentPipelinePage,
} from "@/lib/content-pipeline-api";

interface Props {
  isDark: boolean;
  /** 点页面名直达该页面 */
  onOpenPage?: (pageId: string) => void;
}

const POLL_MS = 2500;
/** 完成后自动收起前停留时长 */
const AUTO_COLLAPSE_MS = 6000;
/** 记住已看过的作业，刷新后不重复弹出 */
const SEEN_KEY = "datanexus-content-pipeline-seen";

const PAGE_STATUS_TEXT: Record<string, string> = {
  queued: "排队",
  running: "生成中",
  succeeded: "完成",
  failed: "失败",
  skipped: "跳过",
};

function formatDuration(ms: number): string {
  if (!ms || ms < 0) return "—";
  const total = Math.round(ms / 1000);
  const m = Math.floor(total / 60);
  const s = total % 60;
  if (m >= 60) {
    const h = Math.floor(m / 60);
    return `${h}小时${m % 60}分`;
  }
  return m > 0 ? `${m}分${String(s).padStart(2, "0")}秒` : `${s}秒`;
}

/** 数据未变化、沿用上次内容的页面。
 *  与「本流水线不执行」的跳过（如市场指数）区分：这类页面有内容可看，只是本轮没重新生成。 */
function isReusedPage(page: ContentPipelinePage): boolean {
  return page.status === "skipped" && page.kind === "page";
}

/** 页面状态 → 用于着色的语义 */
function pageTone(page: ContentPipelinePage): "done" | "active" | "wait" | "fail" | "skip" {
  if (page.status === "succeeded") return "done";
  if (page.status === "failed") return "fail";
  if (isReusedPage(page)) return "done";
  if (page.status === "skipped") return "skip";
  if (page.status === "running") return "active";
  return "wait";
}

/* ────────────────────────── 环形进度 ────────────────────────── */

function ProgressRing({
  value,
  size = 24,
  stroke = 2.5,
  color,
  track,
  spinning,
}: {
  value: number;
  size?: number;
  stroke?: number;
  color: string;
  track: string;
  spinning?: boolean;
}) {
  const radius = (size - stroke) / 2;
  const circumference = 2 * Math.PI * radius;
  const offset = circumference * (1 - Math.max(0, Math.min(100, value)) / 100);
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className={spinning ? "sm-ci-spin" : undefined}>
      <circle cx={size / 2} cy={size / 2} r={radius} fill="none" stroke={track} strokeWidth={stroke} />
      <circle
        cx={size / 2}
        cy={size / 2}
        r={radius}
        fill="none"
        stroke={color}
        strokeWidth={stroke}
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={offset}
        transform={`rotate(-90 ${size / 2} ${size / 2})`}
        style={{ transition: "stroke-dashoffset 600ms cubic-bezier(0.22,1,0.36,1)" }}
      />
    </svg>
  );
}

/* ────────────────────────── 单页面一行 ────────────────────────── */

function PageRow({
  page,
  accent,
  onOpen,
}: {
  page: ContentPipelinePage;
  accent: string;
  onOpen?: (id: string) => void;
}) {
  const tone = pageTone(page);
  const reused = isReusedPage(page);
  const stateText = reused ? "沿用" : PAGE_STATUS_TEXT[page.status] || page.status;
  // 运行中页面的「下一个待生成章节」加呼吸环，指出正在写哪一段
  const activeIndex = page.status === "running" ? page.sections.findIndex((s) => !s.done) : -1;

  return (
    <div className="sm-ci-page" data-tone={tone}>
      <button
        type="button"
        className="sm-ci-page__name"
        onClick={() => onOpen?.(page.key)}
        title={page.message || `${page.label} · ${stateText}`}
      >
        {page.label}
      </button>

      <span className="sm-ci-page__dots" aria-hidden="true">
        {page.sections.length === 0 ? (
          <i data-tone={tone} className="sm-ci-dot" />
        ) : (
          page.sections.map((section, i) => (
            <i
              key={section.code}
              className="sm-ci-dot"
              data-tone={section.done ? "done" : i === activeIndex ? "active" : "wait"}
              style={section.done ? { background: accent, borderColor: accent } : undefined}
              title={section.label}
            />
          ))
        )}
      </span>

      <span className="sm-ci-page__state">
        {page.status === "running" ? (
          <Loader2 size={10.5} className="animate-spin" />
        ) : page.status === "succeeded" ? (
          <Check size={11} />
        ) : page.status === "failed" ? (
          <AlertTriangle size={10.5} />
        ) : null}
        {stateText}
        {page.status === "succeeded" && page.durationMs > 0 && (
          <span className="sm-ci-page__dur">{formatDuration(page.durationMs)}</span>
        )}
      </span>
    </div>
  );
}

/* ────────────────────────── 单个星域 ────────────────────────── */

function DomainBlock({
  domain,
  running,
  onOpen,
}: {
  domain: ContentPipelineDomain;
  running: boolean;
  onOpen?: (id: string) => void;
}) {
  const pct = domain.totalPages > 0 ? Math.round((domain.donePages / domain.totalPages) * 100) : 0;
  const hasActive = running && domain.pages.some((p) => p.status === "running");
  const allDone = domain.totalPages > 0 && domain.donePages === domain.totalPages;

  return (
    <div className="sm-ci-domain" data-active={hasActive || undefined}>
      <div className="sm-ci-domain__head">
        <span className="sm-ci-domain__dot" style={{ background: domain.color, boxShadow: `0 0 8px ${domain.color}80` }} />
        <span className="sm-ci-domain__idx" style={{ color: domain.color }}>
          {domain.index}
        </span>
        <span className="sm-ci-domain__label">{domain.label}</span>
        <span className="sm-ci-domain__count">
          {allDone ? <Check size={10} /> : null}
          {domain.donePages}/{domain.totalPages}
        </span>
        <span className="sm-ci-domain__track">
          <span
            className="sm-ci-domain__fill"
            style={{
              width: `${pct}%`,
              background: `linear-gradient(90deg, ${domain.color}55, ${domain.color})`,
            }}
          />
        </span>
      </div>
      <div className="sm-ci-domain__pages">
        {domain.pages.map((page) => (
          <PageRow key={page.key} page={page} accent={domain.color} onOpen={onOpen} />
        ))}
      </div>
    </div>
  );
}

/* ────────────────────────── 主组件 ────────────────────────── */

export default function ContentPipelinePanel({ isDark, onOpenPage }: Props) {
  const [job, setJob] = useState<ContentPipelineJob | null>(null);
  const [open, setOpen] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const [failed, setFailed] = useState(false);

  const shopRef = useRef<string>("");
  const timerRef = useRef<number | null>(null);
  const collapseRef = useRef<number | null>(null);
  const seenRef = useRef<string>("");
  const announceRef = useRef<string>("");

  const clearCollapse = useCallback(() => {
    if (collapseRef.current) {
      window.clearTimeout(collapseRef.current);
      collapseRef.current = null;
    }
  }, []);

  const scheduleCollapse = useCallback(() => {
    clearCollapse();
    collapseRef.current = window.setTimeout(() => {
      setOpen(false);
      setDismissed(true);
    }, AUTO_COLLAPSE_MS);
  }, [clearCollapse]);

  // 轮询：作业运行中 2.5s 一次；终态停表
  useEffect(() => {
    let alive = true;
    let handle: number | null = null;

    const tick = async () => {
      try {
        // latest 接口本身就是「运行中优先，否则取最近一次」，
        // 所以轮询只用一个接口，不需要区分首次与后续，也不会漏掉新作业。
        const latest = await fetchLatestContentPipelineJob(shopRef.current);
        if (!alive) return;
        setFailed(false);
        setJob(latest);

        if (latest && isContentPipelineActive(latest.status)) {
          // 新作业出现：展开给用户看，清掉上次的「已忽略」
          if (announceRef.current !== latest.jobId) {
            announceRef.current = latest.jobId;
            setDismissed(false);
            setOpen(true);
            clearCollapse();
          }
          handle = window.setTimeout(tick, POLL_MS);
        } else if (latest) {
          // 刚结束：停留一会儿再收起
          if (seenRef.current !== latest.jobId) {
            seenRef.current = latest.jobId;
            localStorage.setItem(SEEN_KEY, latest.jobId);
            if (!dismissed) {
              setOpen(true);
              scheduleCollapse();
            }
          }
          // 终态后低频兜底：60s 看一次是否有新作业（避免页面长时间挂着不更新）
          handle = window.setTimeout(tick, 60000);
        } else {
          handle = window.setTimeout(tick, 30000);
        }
      } catch {
        if (!alive) return;
        setFailed(true);
        handle = window.setTimeout(tick, 15000);
      }
    };

    (async () => {
      shopRef.current = await resolveReportShopId().catch(() => "");
      const cached = localStorage.getItem(SEEN_KEY) || "";
      seenRef.current = cached;
      await tick();
    })();

    return () => {
      alive = false;
      if (handle) window.clearTimeout(handle);
      if (timerRef.current) window.clearTimeout(timerRef.current);
      clearCollapse();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (!job) return null;

  const active = isContentPipelineActive(job.status);
  const progress = Math.max(0, Math.min(100, job.progress || 0));
  const tone =
    job.status === "failed"
      ? "#f87171"
      : job.status === "partial"
        ? "#fbbf24"
        : active
          ? "#8b7cff"
          : "#34d399";
  const track = isDark ? "rgba(255,255,255,0.1)" : "rgba(15,23,42,0.1)";

  /** 状态文案：四态必须分开，partial 不能显示成「已完成」 */
  const stateLabel = job.status === "failed" ? "异常" : job.status === "partial" ? "部分完成" : active ? "生成中" : "已完成";
  const headline = active
    ? "正在生成全站内容"
    : job.status === "failed"
      ? "本轮生成失败"
      : job.status === "partial"
        ? "部分页面未完成"
        : "本轮内容已更新";

  // 完成后用户已收起：只留一颗小点，不再抢注意力
  if (!active && dismissed) {
    return (
      <button
        type="button"
        className="sm-ci-pebble"
        data-dark={isDark || undefined}
        onClick={() => {
          setDismissed(false);
          setOpen(true);
          clearCollapse();
        }}
        title={`${stateLabel}：${job.doneSections}/${job.totalSections} 章节`}
      >
        <span className="sm-ci-pebble__dot" style={{ background: tone, boxShadow: `0 0 10px ${tone}` }} />
      </button>
    );
  }

  return (
    <div className="sm-ci-root" data-dark={isDark || undefined}>
      {/* 折叠态胶囊 */}
      {!open && (
        <button
          type="button"
          className="sm-ci-pill"
          data-tone={job.status === "failed" ? "fail" : job.status === "partial" ? "warn" : active ? "active" : "done"}
          onClick={() => {
            setOpen(true);
            clearCollapse();
          }}
        >
          <span className="sm-ci-pill__ring">
            <ProgressRing value={progress} color={tone} track={track} spinning={active && progress === 0} />
          </span>
          <span className="sm-ci-pill__text">
            <span className="sm-ci-pill__title">
              {job.status === "failed"
                ? "内容生成异常"
                : job.status === "partial"
                  ? "部分页面未完成"
                  : active
                    ? "内容生成中"
                    : "内容已更新"}
            </span>
            <span className="sm-ci-pill__sub">
              {active
                ? `${job.doneSections}/${job.totalSections} 章节 · ${progress}%`
                : `${job.doneSections}/${job.totalSections} 章节 · ${formatDuration(job.elapsedMs)}`}
            </span>
          </span>
          <ChevronDown size={13} className="sm-ci-pill__chev" />
        </button>
      )}

      {/* 展开面板 */}
      {open && (
        <div className="sm-ci-panel">
          <div className="sm-ci-panel__head">
            <span className="sm-ci-panel__badge" style={{ color: tone, background: `${tone}1f`, borderColor: `${tone}40` }}>
              {job.status === "failed" ? (
                <>
                  <AlertTriangle size={11} /> {stateLabel}
                </>
              ) : job.status === "partial" ? (
                <>
                  <AlertTriangle size={11} /> {stateLabel}
                </>
              ) : active ? (
                <>
                  <Sparkles size={11} /> {stateLabel}
                </>
              ) : (
                <>
                  <Check size={11} /> {stateLabel}
                </>
              )}
            </span>
            <div className="sm-ci-panel__titlewrap">
              <p className="sm-ci-panel__title">{headline}</p>
              <p className="sm-ci-panel__sub">
                {job.doneSections}/{job.totalSections} 章节 · {job.donePages}/{job.totalPages} 页面
                {job.startedAt ? ` · 已用 ${formatDuration(job.elapsedMs)}` : ""}
                {job.failedPages > 0 ? ` · ${job.failedPages} 页面失败` : ""}
              </p>
            </div>
            <button
              type="button"
              className="sm-ci-panel__close"
              onClick={() => {
                setOpen(false);
                setDismissed(true);
                clearCollapse();
              }}
              title="收起"
            >
              <X size={13} />
            </button>
          </div>

          <div className="sm-ci-panel__barwrap">
            <div className="sm-ci-panel__bar">
              <span
                className="sm-ci-panel__barfill"
                style={{
                  width: `${Math.max(progress, 3)}%`,
                  background: `linear-gradient(90deg, ${tone}66, ${tone})`,
                }}
              />
              {active && <span className="sm-ci-panel__shine" style={{ background: `linear-gradient(90deg, transparent, ${tone}55, transparent)` }} />}
            </div>
            <span className="sm-ci-panel__pct" style={{ color: tone }}>
              {progress}%
            </span>
          </div>

          <div className="sm-ci-panel__body sm-scroll">
            {job.domains.map((domain) => (
              <DomainBlock key={domain.id} domain={domain} running={active} onOpen={onOpenPage} />
            ))}
          </div>

          <div className="sm-ci-panel__foot">
            {job.message ? (
              <span className="sm-ci-panel__msg">{job.message}</span>
            ) : (
              <span className="sm-ci-panel__msg">采集入库后自动触发 · 无需手动操作</span>
            )}
            {failed && <span className="sm-ci-panel__warn">与服务器连接不稳定，正在重试</span>}
          </div>
        </div>
      )}
    </div>
  );
}
