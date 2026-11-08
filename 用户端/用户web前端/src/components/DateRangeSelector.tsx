import { useState, useCallback } from "react";
import { Calendar, ChevronDown } from "lucide-react";

export interface DateRange {
  startDate: string;
  endDate: string;
}

interface DateRangeSelectorProps {
  isDark?: boolean;
  onChange?: (range: DateRange | null) => void;
  /** 初始激活的预设（默认「全部」）。页面可通过它指定默认检索范围，与外部初始 dateRange 保持一致。 */
  defaultPreset?: PresetKey;
}

// ---- 日期工具 ----
function formatDate(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function parseDate(s: string): Date {
  return new Date(s + "T00:00:00");
}

function diffDays(start: string, end: string): number {
  const ms = parseDate(end).getTime() - parseDate(start).getTime();
  return Math.round(ms / 86400000) + 1;
}

function addDays(dateStr: string, n: number): string {
  const d = parseDate(dateStr);
  d.setDate(d.getDate() + n);
  return formatDate(d);
}

/** 计算对比期（前推同长度） */
export function computeCompareRange(range: DateRange): DateRange {
  const n = diffDays(range.startDate, range.endDate);
  const compareEnd = addDays(range.startDate, -1);
  const compareStart = addDays(compareEnd, -(n - 1));
  return { startDate: compareStart, endDate: compareEnd };
}

// ---- 预设 ----
type PresetKey = "all" | "7d" | "30d" | "90d" | "thisMonth" | "lastMonth" | "custom";

const PRESETS: { key: PresetKey; label: string }[] = [
  { key: "all", label: "全部" },
  { key: "7d", label: "近7天" },
  { key: "30d", label: "近30天" },
  { key: "90d", label: "近90天" },
  { key: "thisMonth", label: "本月" },
  { key: "lastMonth", label: "上月" },
];

export function presetToRange(key: PresetKey): DateRange | null {
  if (key === "all") return null;
  const today = new Date();
  const end = formatDate(today);
  switch (key) {
    case "7d":
      return { startDate: addDays(end, -6), endDate: end };
    case "30d":
      return { startDate: addDays(end, -29), endDate: end };
    case "90d":
      return { startDate: addDays(end, -89), endDate: end };
    case "thisMonth": {
      const first = new Date(today.getFullYear(), today.getMonth(), 1);
      return { startDate: formatDate(first), endDate: end };
    }
    case "lastMonth": {
      const first = new Date(today.getFullYear(), today.getMonth() - 1, 1);
      const last = new Date(today.getFullYear(), today.getMonth(), 0);
      return { startDate: formatDate(first), endDate: formatDate(last) };
    }
    default:
      return null;
  }
}

const DateRangeSelector = ({ isDark = false, onChange, defaultPreset = "all" }: DateRangeSelectorProps) => {
  // 检索已禁用（2026-09-15）：数据由平台自动采集，各页面统一展示全量数据，
  // 日期检索组件不再渲染。恢复检索时删除下方 return null 即可。
  void isDark; void onChange; void defaultPreset;
  return null;
};
const DateRangeSelectorImpl = ({ isDark = false, onChange, defaultPreset = "all" }: DateRangeSelectorProps) => {
  const [activePreset, setActivePreset] = useState<PresetKey>(defaultPreset);
  const [customStart, setCustomStart] = useState("");
  const [customEnd, setCustomEnd] = useState("");
  const [showCustom, setShowCustom] = useState(false);

  const handlePreset = useCallback((key: PresetKey) => {
    setActivePreset(key);
    setShowCustom(key === "custom");
    if (key === "custom") {
      // 进入自定义模式，不立即触发 onChange
      return;
    }
    const range = presetToRange(key);
    onChange?.(range);
  }, [onChange]);

  const handleCustomApply = useCallback(() => {
    if (customStart && customEnd && customStart <= customEnd) {
      setActivePreset("custom");
      onChange?.({ startDate: customStart, endDate: customEnd });
    }
  }, [customStart, customEnd, onChange]);

  // 当前生效的范围文字
  const currentRangeText = (() => {
    if (activePreset === "all" || !activePreset) return "全部数据";
    if (activePreset === "custom" && customStart && customEnd) {
      const cmp = computeCompareRange({ startDate: customStart, endDate: customEnd });
      return `${customStart} ~ ${customEnd}  vs  ${cmp.startDate} ~ ${cmp.endDate}`;
    }
    const range = presetToRange(activePreset);
    if (!range) return "全部数据";
    const cmp = computeCompareRange(range);
    return `${range.startDate} ~ ${range.endDate}  vs  ${cmp.startDate} ~ ${cmp.endDate}`;
  })();

  return (
    <div className="flex flex-wrap items-center gap-2">
      {/* 预设按钮 */}
      <div className={`flex items-center gap-1 rounded-lg p-0.5 ${isDark ? "bg-slate-800/60" : "bg-slate-100"}`}>
        {PRESETS.map((p) => (
          <button
            key={p.key}
            onClick={() => handlePreset(p.key)}
            className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors ${
              activePreset === p.key
                ? isDark
                  ? "bg-slate-700 text-white"
                  : "bg-white text-slate-900 shadow-sm"
                : isDark
                  ? "text-slate-400 hover:text-slate-200"
                  : "text-slate-500 hover:text-slate-700"
            }`}
          >
            {p.label}
          </button>
        ))}
        <button
          onClick={() => handlePreset("custom")}
          className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors flex items-center gap-1 ${
            activePreset === "custom"
              ? isDark
                ? "bg-slate-700 text-white"
                : "bg-white text-slate-900 shadow-sm"
              : isDark
                ? "text-slate-400 hover:text-slate-200"
                : "text-slate-500 hover:text-slate-700"
          }`}
        >
          自定义
          <ChevronDown size={11} />
        </button>
      </div>

      {/* 自定义日期输入 */}
      {showCustom && (
        <div className="flex items-center gap-1.5">
          <input
            type="date"
            value={customStart}
            max={customEnd || undefined}
            onChange={(e) => setCustomStart(e.target.value)}
            className={`px-2 py-1 rounded-md text-xs border outline-none ${
              isDark
                ? "bg-slate-800 border-slate-700 text-white"
                : "bg-white border-slate-200 text-slate-900"
            }`}
          />
          <span className={`text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>~</span>
          <input
            type="date"
            value={customEnd}
            min={customStart || undefined}
            onChange={(e) => setCustomEnd(e.target.value)}
            className={`px-2 py-1 rounded-md text-xs border outline-none ${
              isDark
                ? "bg-slate-800 border-slate-700 text-white"
                : "bg-white border-slate-200 text-slate-900"
            }`}
          />
          <button
            onClick={handleCustomApply}
            disabled={!customStart || !customEnd || customStart > customEnd}
            className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors disabled:opacity-40 ${
              isDark
                ? "bg-indigo-600 text-white hover:bg-indigo-500"
                : "bg-indigo-500 text-white hover:bg-indigo-600"
            }`}
          >
            应用
          </button>
        </div>
      )}

      {/* 当前范围提示 */}
      <div className={`flex items-center gap-1 text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>
        <Calendar size={11} />
        <span>{currentRangeText}</span>
      </div>
    </div>
  );
};

export default DateRangeSelector;
