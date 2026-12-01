import { useState, useEffect, useCallback } from "react";
import {
  BarChart3, Package, TrendingUp, Search, Compass,
  FileText, CalendarDays, CalendarRange, Clock,
  RefreshCw, Eye, ChevronRight, Sparkles, Loader2,
  AlertCircle, CheckCircle2, BrainCircuit, Users,
} from "lucide-react";
import { fetchAllLatestReports, type LatestReport } from "@/lib/report-api";
import { formatDateTime, parseDateTimeMs } from "@/lib/date-format";
import PageLoading from "@/components/PageLoading";
import { useSectionScroll } from "@/hooks/useSectionScroll";

interface Props { isDark?: boolean; onNavigate?: (page: string) => void; }

// ── 维度配置（与 Reports.tsx DIMENSIONS 对齐） ──
interface DimConfig {
  code: string;
  label: string;
  labelEn: string;
  icon: React.FC<{ size?: number; className?: string }>;
  color: string;
  colorClass: string;
  bgClass: string;
  borderClass: string;
}

const DIMENSIONS: DimConfig[] = [
  { code: "overall-analysis", label: "总体分析", labelEn: "Overall", icon: BarChart3, color: "#6366f1", colorClass: "text-indigo-400", bgClass: "bg-indigo-500/10", borderClass: "border-indigo-500/30" },
  { code: "product-analysis", label: "商品分析", labelEn: "Product", icon: Package, color: "#f59e0b", colorClass: "text-amber-400", bgClass: "bg-amber-500/10", borderClass: "border-amber-500/30" },
  { code: "traffic-analysis", label: "流量分析", labelEn: "Traffic", icon: TrendingUp, color: "#3b82f6", colorClass: "text-blue-400", bgClass: "bg-blue-500/10", borderClass: "border-blue-500/30" },
  { code: "keyword-analysis", label: "关键词分析", labelEn: "Keyword", icon: Search, color: "#8b5cf6", colorClass: "text-purple-400", bgClass: "bg-purple-500/10", borderClass: "border-purple-500/30" },
  { code: "operation-planning", label: "未来运营规划", labelEn: "Planning", icon: Compass, color: "#14b8a6", colorClass: "text-teal-400", bgClass: "bg-teal-500/10", borderClass: "border-teal-500/30" },
  { code: "daily-summary", label: "日报总结", labelEn: "Daily", icon: FileText, color: "#f43f5e", colorClass: "text-rose-400", bgClass: "bg-rose-500/10", borderClass: "border-rose-500/30" },
  { code: "weekly-summary", label: "周报总结", labelEn: "Weekly", icon: CalendarDays, color: "#06b6d4", colorClass: "text-cyan-400", bgClass: "bg-cyan-500/10", borderClass: "border-cyan-500/30" },
  { code: "monthly-summary", label: "月报总结", labelEn: "Monthly", icon: CalendarRange, color: "#10b981", colorClass: "text-emerald-400", bgClass: "bg-emerald-500/10", borderClass: "border-emerald-500/30" },
  { code: "customer-analysis", label: "客户分析", labelEn: "Customer", icon: Users, color: "#ec4899", colorClass: "text-pink-400", bgClass: "bg-pink-500/10", borderClass: "border-pink-500/30" },
];

// ── 单页长滚动章节（左侧目录 / 窄屏章节条共用同一份顺序）──
const REPORT_SECTIONS = [
  { key: "overview", label: "概览", labelEn: "Overview" },
  { key: "dimensions", label: "维度报告", labelEn: "Reports" },
] as const;

// ── 工具函数 ──
const formatTime = (iso?: string) => formatDateTime(iso);

// ── KPI 卡片 ──
const KpiCard = ({ icon: Icon, label, value, sub, color, isDark }: {
  icon: React.FC<{ size?: number; className?: string; style?: React.CSSProperties }>;
  label: string; value: string; sub?: string; color: string; isDark: boolean;
}) => (
  <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
    <div className="flex items-center justify-between mb-3">
      <span className={`text-xs font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>{label}</span>
      <div className="w-8 h-8 rounded-lg flex items-center justify-center" style={{ background: color + "20" }}>
        <Icon size={16} style={{ color }} />
      </div>
    </div>
    <div className="flex items-baseline gap-1.5">
      <p className={`text-xl sm:text-2xl font-bold ${isDark ? "text-white" : "text-slate-900"}`}>{value}</p>
    </div>
    {sub && <p className={`text-[12.5px] mt-1 ${isDark ? "text-slate-500" : "text-slate-400"}`}>{sub}</p>}
  </div>
);

// ── 维度卡片 ──
const DimCard = ({ dim, report, isDark, onView }: {
  dim: DimConfig; report?: LatestReport | null; isDark: boolean; onView: () => void;
}) => {
  const hasReport = report?.found;
  const Icon = dim.icon;

  return (
    <div className={`rounded-2xl border p-5 transition-all hover:shadow-md ${
      isDark ? "bg-slate-900/60 border-slate-800 hover:border-slate-700" : "bg-white border-slate-200 hover:border-slate-300"
    }`}>
      {/* Header */}
      <div className="flex items-start justify-between mb-4">
        <div className="flex items-center gap-3">
          <div className={`w-10 h-10 rounded-xl flex items-center justify-center ${dim.bgClass}`}>
            <Icon size={18} className={dim.colorClass} />
          </div>
          <div>
            <h3 className={`text-sm font-bold ${isDark ? "text-white" : "text-slate-900"}`}>{dim.label}</h3>
            <p className={`text-[11.5px] ${isDark ? "text-slate-500" : "text-slate-400"}`}>{dim.labelEn}</p>
          </div>
        </div>
        {/* Status badge */}
        {hasReport ? (
          <span className="flex items-center gap-1 text-[11.5px] font-medium text-green-500 bg-green-500/10 px-2 py-0.5 rounded-full">
            <CheckCircle2 size={10} /> 已生成
          </span>
        ) : (
          <span className={`text-[11.5px] font-medium px-2 py-0.5 rounded-full ${
            isDark ? "text-slate-500 bg-slate-800" : "text-slate-400 bg-slate-100"
          }`}>
            未生成
          </span>
        )}
      </div>

      {/* Info */}
      {hasReport && (
        <div className={`text-[12.5px] mb-4 space-y-1 ${isDark ? "text-slate-400" : "text-slate-500"}`}>
          <div className="flex items-center gap-1.5">
            <Clock size={11} />
            <span>最近生成: {formatTime(report.generatedAt)}</span>
          </div>
        </div>
      )}

      {/* Action */}
      <button
        onClick={onView}
        className={`w-full flex items-center justify-center gap-2 py-2.5 rounded-xl text-xs font-semibold transition-all ${
          hasReport
            ? `${dim.bgClass} ${dim.colorClass} hover:opacity-80`
            : isDark
              ? "bg-slate-800 text-slate-400 hover:bg-slate-700"
              : "bg-slate-100 text-slate-500 hover:bg-slate-200"
        }`}
      >
        {hasReport ? (
          <><Eye size={13} /> 查看报告</>
        ) : (
          <><Sparkles size={13} /> 去分析报告页生成</>
        )}
      </button>
    </div>
  );
};

// ── 主组件 ──
const ReportHistory = ({ isDark = true, onNavigate }: Props) => {
  const [loading, setLoading] = useState(true);
  const [latestReports, setLatestReports] = useState<Record<string, LatestReport>>({});
  const [error, setError] = useState<string | null>(null);

  const fetchData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const userInfo = JSON.parse(localStorage.getItem("datanexus-user") || "{}");
      const shopId = userInfo.shopId || "";
      if (!shopId) {
        setLatestReports({});
        return;
      }
      const data = await fetchAllLatestReports(shopId);
      setLatestReports(data);
    } catch (e: any) {
      setError(e?.message || "加载报告历史失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { fetchData(); }, [fetchData]);

  // ── 统计 ──
  const generatedCount = DIMENSIONS.filter((d) => latestReports[d.code]?.found).length;
  const totalDims = DIMENSIONS.length;

  // 最近的生成时间
  const latestTime = (() => {
    let latest: string | null = null;
    for (const d of DIMENSIONS) {
      const r = latestReports[d.code];
      if (r?.found && r.generatedAt) {
        if (!latest || parseDateTimeMs(r.generatedAt) > parseDateTimeMs(latest)) latest = r.generatedAt;
      }
    }
    return latest;
  })();

  // 单页长滚动：整页唯一的滚动容器 + 章节高亮/跳转（加载完成后才挂载章节）
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(REPORT_SECTIONS.length, {
    offset: 88,
    ready: !loading,
  });

  if (loading) return <PageLoading />;

  // ── 空状态 ──
  if (generatedCount === 0 && !error) {
    return (
      <div className="flex flex-col items-center justify-center h-full px-6">
        <div className="w-20 h-20 rounded-2xl bg-slate-100 dark:bg-slate-800 flex items-center justify-center mb-6">
          <BrainCircuit size={36} className="text-slate-400 dark:text-slate-500" />
        </div>
        <h2 className={`text-xl font-bold mb-2 ${isDark ? "text-white" : "text-slate-900"}`}>暂无分析报告</h2>
        <p className={`text-sm text-center max-w-md mb-6 ${isDark ? "text-slate-400" : "text-slate-500"}`}>
          前往「分析报告」页面，选择分析维度并一键生成 AI 智能分析报告。
        </p>
        <button
          onClick={() => onNavigate?.("reports")}
          className="flex items-center gap-2 px-6 py-3 rounded-xl bg-indigo-500 text-white text-sm font-semibold hover:bg-indigo-600 transition-colors"
        >
          <Sparkles size={15} /> 去生成第一份报告
        </button>
      </div>
    );
  }

  return (
    <div ref={containerRef} className="dnx-scroll-root h-full overflow-y-auto">
      <div className="mx-auto w-full max-w-[1600px] px-4 sm:px-6 pb-24 pt-4">
        {/* Error */}
        {error && (
          <div className="mb-4 flex items-center gap-3 p-4 rounded-xl bg-red-500/10 border border-red-500/20 text-red-400 text-sm">
            <AlertCircle size={16} />
            <span>{error}</span>
            <button onClick={fetchData} className="ml-auto p-1 hover:bg-red-500/10 rounded-lg"><RefreshCw size={14} /></button>
          </div>
        )}

        {/* 窄屏：吸顶横向章节条 */}
        <div className="dnx-mobile-nav lg:hidden">
          <div className="dnx-mobile-nav-track">
            {REPORT_SECTIONS.map((s, i) => (
              <button key={s.key} onClick={() => scrollTo(i)} className={`dnx-mobile-nav-chip ${activeIndex === i ? "is-active" : ""}`}>
                <span className="dnx-nav-dot" />
                {s.label}
              </button>
            ))}
          </div>
        </div>

        <div className="lg:flex lg:gap-8">
          {/* 桌面：左侧目录吸顶 */}
          <aside className="hidden lg:block w-52 flex-shrink-0">
            <div className="dnx-section-nav pt-4">
              <div className="mb-3 flex items-center gap-2 px-1.5">
                <FileText size={14} className="text-indigo-400" />
                <span className="text-xs font-bold text-foreground">报告历史</span>
              </div>
              <div className="mb-3 px-1.5 text-[10.5px] text-muted-foreground">
                {generatedCount}/{totalDims} 已生成
              </div>
              <nav className="space-y-1">
                {REPORT_SECTIONS.map((s, i) => (
                  <button key={s.key} onClick={() => scrollTo(i)} className={`dnx-nav-item ${activeIndex === i ? "is-active" : ""}`}>
                    <span className="dnx-nav-dot" />
                    <span className="dnx-nav-index">{String(i + 1).padStart(2, "0")}</span>
                    <span className="dnx-nav-label">{s.label}</span>
                  </button>
                ))}
              </nav>
            </div>
          </aside>

          {/* 章节流：单页连续长滚动 */}
          <div className="min-w-0 flex-1">
            {REPORT_SECTIONS.map((s, i) => (
              <section key={s.key} ref={register(i)} className="dnx-reveal scroll-mt-24 pb-12 lg:pb-16">
                <div className="mb-3 flex items-center gap-2 text-[10.5px] tracking-wider text-muted-foreground">
                  <span className="font-mono">{String(i + 1).padStart(2, "0")}</span>
                  <span className="font-semibold text-foreground/80">{s.label}</span>
                  <span className="h-px flex-1 bg-border" />
                  <span className="uppercase">{s.labelEn}</span>
                </div>

                {/* KPI Row */}
                {s.key === "overview" && (
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                    <KpiCard
                      icon={CheckCircle2} label="已生成报告" value={`${generatedCount} / ${totalDims}`}
                      sub={`覆盖 ${totalDims} 个分析维度`} color="#10b981" isDark={isDark}
                    />
                    <KpiCard
                      icon={Clock} label="最近生成" value={latestTime ? formatTime(latestTime) : "--"}
                      sub={latestTime ? formatTime(latestTime) : "尚无报告"} color="#6366f1" isDark={isDark}
                    />
                    <KpiCard
                      icon={Sparkles} label="分析引擎" value="AI 工作流"
                      sub="多维度智能分析 + 结构化报告" color="#f59e0b" isDark={isDark}
                    />
                  </div>
                )}

                {s.key === "dimensions" && (
                  <>
                    {/* Refresh button */}
                    <div className="mb-4 flex items-center justify-between">
                      <h2 className={`text-base font-bold ${isDark ? "text-white" : "text-slate-900"}`}>分析维度</h2>
                      <button
                        onClick={fetchData}
                        className={`flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-medium transition-colors ${
                          isDark ? "bg-slate-800 text-slate-300 hover:bg-slate-700" : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                        }`}
                      >
                        <RefreshCw size={12} /> 刷新
                      </button>
                    </div>

                    {/* Dimension Cards Grid */}
                    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
                      {DIMENSIONS.map((dim) => (
                        <DimCard
                          key={dim.code}
                          dim={dim}
                          report={latestReports[dim.code]}
                          isDark={isDark}
                          onView={() => onNavigate?.("reports")}
                        />
                      ))}
                    </div>
                  </>
                )}
              </section>
            ))}
          </div>
        </div>

        {/* Footer hint */}
        <p className={`text-[12.5px] text-center ${isDark ? "text-slate-600" : "text-slate-400"}`}>
          如需生成或查看更详细的分析报告，请前往「分析报告」页面 · 报告数据缓存在服务端，刷新可获取最新结果
        </p>
      </div>
    </div>
  );
};

export default ReportHistory;
