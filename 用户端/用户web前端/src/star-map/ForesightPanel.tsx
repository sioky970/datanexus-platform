/**
 * 谋势 · 未来经营预判面板（模拟数据，2026-11-24）
 *
 * 这是「谋势」星域三颗行星的落点：时间节点 / 机会窗口 / 行动建议。
 * 后端暂无对应页面，所以以星图内的覆盖面板形式呈现，不走路由 ——
 * 好处是不碰 pageMeta 与页面权限套餐（page_permission_plans），
 * 以后后端做出来了，把 virtual 标记去掉、换成真实 page id 即可。
 *
 * 三个 tab 对应三颗行星，点哪颗进来就落在哪个 tab。
 */

import { useMemo } from "react";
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
} from "./foresight-data";

const ACCENT = "#f472b6";
const ACCENT_SOFT = "rgba(244,114,182,0.14)";
const ACCENT_LINE = "rgba(244,114,182,0.28)";

const TABS = [
  { key: "calendar", label: "时间节点", hint: "未来 90 天有哪些坑和机会", icon: CalendarDays },
  { key: "window", label: "机会窗口", hint: "什么时候该涨、什么时候该让", icon: TrendingUp },
  { key: "action", label: "行动建议", hint: "今天该动手的三件事", icon: ListChecks },
] as const;

interface ForesightPanelProps {
  /** 0=时间节点 1=机会窗口 2=行动建议 */
  tab: number;
  onTabChange: (index: number) => void;
  onClose: () => void;
}

const PRICE_META: Record<PriceDir, { label: string; color: string; icon: typeof ArrowUpRight }> = {
  up: { label: "可提价", color: "#fb7185", icon: ArrowUpRight },
  hold: { label: "守价", color: "#94a3b8", icon: ArrowRight },
  down: { label: "让利", color: "#38bdf8", icon: ArrowDownRight },
};

const LEVEL_COLOR: Record<"旺" | "平" | "淡", string> = {
  旺: "#fb7185",
  平: "#94a3b8",
  淡: "#38bdf8",
};

export default function ForesightPanel({ tab, onTabChange, onClose }: ForesightPanelProps) {
  const forecast = useMemo(() => buildForecast(), []);
  const active = TABS[Math.min(Math.max(tab, 0), TABS.length - 1)];

  return (
    <div
      className="absolute inset-x-0 bottom-0 top-14 z-[100] flex items-stretch justify-center px-4 pb-4 pt-3"
      role="dialog"
      aria-modal="true"
      aria-label="谋势 · 未来经营预判"
    >
      {/* 遮罩：点击关闭（避开顶栏，顶栏仍可用） */}
      <div
        className="absolute inset-0"
        style={{ background: "rgba(3,6,14,0.66)", backdropFilter: "blur(8px)" }}
        onClick={onClose}
      />

      <div
        className="sm-foresight relative flex h-full w-full max-w-[1020px] flex-col overflow-hidden rounded-2xl border"
        style={{
          borderColor: ACCENT_LINE,
          background: "linear-gradient(158deg, #101a2e 0%, #0b1322 46%, #080e19 100%)",
          boxShadow: "0 30px 90px rgba(0,0,0,0.62), 0 0 0 1px rgba(255,255,255,0.03) inset",
        }}
      >
        {/* 顶部光晕 */}
        <div
          className="pointer-events-none absolute inset-x-0 top-0 h-40"
          style={{
            background: `radial-gradient(ellipse at 22% 0%, ${ACCENT_SOFT} 0%, rgba(244,114,182,0) 68%)`,
          }}
        />

        {/* ── 头部 ── */}
        <div className="relative shrink-0 px-6 pb-3 pt-5">
          <div className="flex items-start justify-between gap-4">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className="rounded-md px-1.5 py-[2px] font-mono text-[9.5px] tracking-[0.2em]"
                  style={{ background: ACCENT_SOFT, color: ACCENT }}
                >
                  05 FORESIGHT
                </span>
                <h2 className="text-[19px] font-bold tracking-wide text-white">谋势 · 未来经营预判</h2>
                <span className="rounded-full border border-white/12 px-2 py-[1px] text-[9.5px] text-slate-400">
                  模拟数据
                </span>
              </div>
              <p className="mt-1.5 text-[11.5px] text-slate-400">
                基准 {forecast.generatedAt} · 覆盖未来 {forecast.horizonDays} 天 ·
                近期 {forecast.nodes.length} 个节点 · 后端页面未上线，以下为规则化推演
              </p>
            </div>
            <button
              onClick={onClose}
              className="shrink-0 rounded-lg border border-white/10 p-1.5 text-slate-400 transition-colors hover:border-white/25 hover:text-white"
              aria-label="关闭"
            >
              <X size={15} />
            </button>
          </div>

          {/* tab */}
          <div className="mt-4 flex flex-wrap gap-1.5">
            {TABS.map((t, i) => {
              const Icon = t.icon;
              const on = i === tab;
              return (
                <button
                  key={t.key}
                  onClick={() => onTabChange(i)}
                  className="flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-[12px] font-medium transition-colors"
                  style={{
                    borderColor: on ? ACCENT_LINE : "rgba(255,255,255,0.08)",
                    background: on ? ACCENT_SOFT : "transparent",
                    color: on ? "#fbcfe8" : "#94a3b8",
                  }}
                >
                  <Icon size={13} />
                  {t.label}
                  <span className="hidden text-[10.5px] text-slate-500 sm:inline">· {t.hint}</span>
                </button>
              );
            })}
          </div>
        </div>

        {/* ── 主体 ── */}
        <div className="sm-scroll relative min-h-0 flex-1 overflow-y-auto px-6 pb-5">
          <div key={active.key} className="sm-foresight-in">
            {tab === 0 && <CalendarTab nodes={forecast.nodes} seasons={forecast.seasons} />}
            {tab === 1 && <WindowTab windows={forecast.windows} nodes={forecast.nodes} />}
            {tab === 2 && <ActionTab actions={forecast.actions} />}
          </div>
        </div>

        {/* ── 底部声明 ── */}
        <div className="relative flex shrink-0 items-center gap-1.5 border-t border-white/8 px-6 py-2.5">
          <Info size={11} className="shrink-0 text-slate-500" />
          <p className="text-[10.5px] leading-relaxed text-slate-500">
            以上为基于日历规则与行业淡旺季的推演，仅供筹谋参考，不构成定价决策依据。接入真实数据后即替换为模型输出。
          </p>
        </div>
      </div>
    </div>
  );
}

/* ────────────────────────── Tab 1：时间节点 ────────────────────────── */

function CalendarTab({
  nodes,
  seasons,
}: {
  nodes: ForecastNode[];
  seasons: { range: string; label: string; level: "旺" | "平" | "淡"; hint: string }[];
}) {
  if (nodes.length === 0) {
    return <Empty text="未来 90 天没有识别到节点（春节表可能已过期）" />;
  }
  return (
    <div className="pt-1">
      {/* 节点横向带 */}
      <div className="sm-scroll -mx-1 flex gap-2.5 overflow-x-auto px-1 pb-2">
        {nodes.map((n, i) => (
          <NodeCard key={n.id} node={n} first={i === 0} />
        ))}
      </div>

      {/* 淡旺季 */}
      <div className="mt-5">
        <p className="mb-2 text-[11px] font-medium tracking-wide text-slate-400">
          行业淡旺季基线（判断某天该不该动手的前提）
        </p>
        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
          {seasons.map((s) => (
            <div
              key={s.range}
              className="flex items-center gap-2.5 rounded-lg border border-white/6 bg-white/[0.025] px-3 py-2"
            >
              <span
                className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-[10px] font-bold"
                style={{
                  background: `${LEVEL_COLOR[s.level]}22`,
                  color: LEVEL_COLOR[s.level],
                }}
              >
                {s.level}
              </span>
              <div className="min-w-0">
                <p className="truncate text-[11.5px] text-slate-200">
                  {s.label}
                  <span className="ml-2 font-mono text-[10px] text-slate-500">{s.range}</span>
                </p>
                <p className="truncate text-[10.5px] text-slate-500">{s.hint}</p>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function NodeCard({ node, first }: { node: ForecastNode; first: boolean }) {
  const price = PRICE_META[node.price.dir];
  const PriceIcon = price.icon;
  const urgent = node.daysAway <= 14;
  return (
    <div
      className="flex w-[248px] shrink-0 flex-col rounded-xl border p-3.5"
      style={{
        borderColor: first ? ACCENT_LINE : "rgba(255,255,255,0.08)",
        background: first ? "rgba(244,114,182,0.06)" : "rgba(255,255,255,0.022)",
      }}
    >
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="font-mono text-[15px] font-semibold text-white">{node.dateLabel}</p>
          <p className="mt-0.5 text-[12.5px] font-medium text-slate-200">{node.name}</p>
        </div>
        <span
          className="shrink-0 rounded-full px-2 py-[1px] text-[9.5px]"
          style={{
            background: urgent ? "rgba(251,113,133,0.16)" : "rgba(255,255,255,0.05)",
            color: urgent ? "#fda4af" : "#94a3b8",
          }}
        >
          {node.daysAway === 0 ? "今天" : `${node.daysAway} 天后`}
        </span>
      </div>

      <div className="mt-2 flex items-center gap-1.5">
        <span className="rounded border border-white/10 px-1.5 py-[1px] text-[9.5px] text-slate-400">
          {node.kindLabel}
        </span>
        <span className="flex items-center gap-1 text-[9.5px]" style={{ color: price.color }}>
          <PriceIcon size={10} />
          {price.label}
        </span>
      </div>

      {/* 热度条 */}
      <div className="mt-2.5">
        <div className="flex items-center justify-between text-[9.5px] text-slate-500">
          <span>相对热度</span>
          <span className="font-mono">{node.heat}</span>
        </div>
        <div className="mt-1 h-1 w-full overflow-hidden rounded-full bg-white/8">
          <div
            className="h-full rounded-full"
            style={{
              width: `${node.heat}%`,
              background: `linear-gradient(90deg, ${ACCENT}aa, ${ACCENT})`,
            }}
          />
        </div>
      </div>

      <p className="mt-2.5 text-[10.5px] leading-relaxed text-slate-400">{node.note}</p>

      <div className="mt-2.5 rounded-lg border border-white/6 bg-black/25 px-2.5 py-2">
        <p className="text-[9.5px] text-slate-500">价格</p>
        <p className="mt-0.5 text-[10.5px] leading-relaxed text-slate-300">{node.price.text}</p>
      </div>

      <ul className="mt-2 space-y-1">
        {node.actions.map((a) => (
          <li key={a} className="flex gap-1.5 text-[10.5px] leading-relaxed text-slate-400">
            <span className="mt-[5px] h-[3px] w-[3px] shrink-0 rounded-full" style={{ background: ACCENT }} />
            {a}
          </li>
        ))}
      </ul>
    </div>
  );
}

/* ────────────────────────── Tab 2：机会窗口 ────────────────────────── */

function WindowTab({ windows, nodes }: { windows: PriceWindow[]; nodes: ForecastNode[] }) {
  if (windows.length === 0) return <Empty text="暂无可推演的窗口" />;

  // 必须按节点分组：两个节点的窗口混在一列时，用户无法判断哪段属于哪个节点
  const groups = nodes
    .slice(0, 2)
    .map((node) => ({ node, list: windows.filter((w) => w.nodeId === node.id) }))
    .filter((g) => g.list.length > 0);

  return (
    <div className="pt-1">
      <p className="mb-4 text-[11px] leading-relaxed text-slate-400">
        每个节点按 <span className="text-slate-200">蓄水 → 冲刺 → 返场</span> 三段展开。
        价格能不能动，看的不是「我想不想涨」，而是这个时段顾客是「逛」还是「抢」。
        已结束的窗口不再列出；标「已开始」的只剩后半段，动作要压缩。
      </p>

      <div className="space-y-5">
        {groups.map(({ node, list }) => (
          <div key={node.id}>
            <div className="mb-2 flex flex-wrap items-center gap-2">
              <span
                className="h-[7px] w-[7px] rounded-full"
                style={{ background: ACCENT, boxShadow: `0 0 8px ${ACCENT}` }}
              />
              <p className="text-[12.5px] font-medium text-slate-100">{node.name}</p>
              <span className="font-mono text-[10.5px] text-slate-500">{node.dateLabel}</span>
              <span
                className="rounded-full px-1.5 py-[1px] text-[9.5px]"
                style={{
                  background:
                    node.daysAway <= 14 ? "rgba(251,113,133,0.16)" : "rgba(255,255,255,0.05)",
                  color: node.daysAway <= 14 ? "#fda4af" : "#94a3b8",
                }}
              >
                {node.daysAway === 0 ? "今天" : `${node.daysAway} 天后`}
              </span>
              <span className="text-[10px] text-slate-500">热度 {node.heat}</span>
            </div>
            <div className="space-y-1.5">
              {list.map((w) => (
                <WindowRow key={w.id} w={w} />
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

function WindowRow({ w }: { w: PriceWindow }) {
  const isPeak = w.phase === "冲刺期";
  return (
    <div
      className="grid grid-cols-1 gap-2 rounded-xl border border-white/6 bg-white/[0.022] p-3 sm:grid-cols-[112px_1fr_1fr_56px] sm:items-center"
      style={w.soon ? { borderColor: "rgba(244,114,182,0.2)" } : undefined}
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
        <p className="mt-0.5 pl-[11px] font-mono text-[10.5px] text-slate-500">{w.range}</p>
      </div>
      <div className="flex gap-1.5">
        <span className="mt-[2px] shrink-0 text-[9.5px] text-slate-500">价格</span>
        <p className="text-[10.5px] leading-relaxed text-slate-300">{w.price}</p>
      </div>
      <div className="flex gap-1.5">
        <span className="mt-[2px] shrink-0 text-[9.5px] text-slate-500">推广</span>
        <p className="text-[10.5px] leading-relaxed text-slate-300">{w.promo}</p>
      </div>
      <div className="sm:text-right">
        <span
          className="rounded-full px-2 py-[1px] text-[9.5px]"
          style={{
            background: w.strength === "高" ? ACCENT_SOFT : "rgba(255,255,255,0.05)",
            color: w.strength === "高" ? "#fbcfe8" : "#94a3b8",
          }}
        >
          强度 {w.strength}
        </span>
      </div>
    </div>
  );
}

/* ────────────────────────── Tab 3：行动建议 ────────────────────────── */

const PRIORITY_COLOR: Record<ActionItem["priority"], string> = {
  P0: "#fb7185",
  P1: "#fbbf24",
  P2: "#94a3b8",
};

function ActionTab({ actions }: { actions: ActionItem[] }) {
  return (
    <div className="pt-1">
      <p className="mb-3 text-[11px] leading-relaxed text-slate-400">
        按优先级排序。P0 是本周就要动的，P1 是下个节点前要准备的，P2 是容易被忽略但会卡住执行的。
      </p>
      <div className="space-y-2">
        {actions.map((a) => (
          <div
            key={a.title}
            className="rounded-xl border border-white/6 bg-white/[0.022] p-3.5"
          >
            <div className="flex flex-wrap items-center gap-2">
              <span
                className="rounded px-1.5 py-[1px] font-mono text-[9.5px] font-bold"
                style={{
                  background: `${PRIORITY_COLOR[a.priority]}1f`,
                  color: PRIORITY_COLOR[a.priority],
                }}
              >
                {a.priority}
              </span>
              <span className="rounded border border-white/10 px-1.5 py-[1px] text-[9.5px] text-slate-400">
                {a.area}
              </span>
              <p className="text-[12.5px] font-medium text-slate-100">{a.title}</p>
            </div>
            <p className="mt-2 text-[11px] leading-relaxed text-slate-300">{a.detail}</p>
            <p className="mt-1.5 flex gap-1.5 text-[10.5px] leading-relaxed text-slate-500">
              <span className="shrink-0" style={{ color: ACCENT }}>
                依据
              </span>
              {a.basis}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}

function Empty({ text }: { text: string }) {
  return (
    <div className="flex h-40 items-center justify-center text-[12px] text-slate-500">{text}</div>
  );
}
