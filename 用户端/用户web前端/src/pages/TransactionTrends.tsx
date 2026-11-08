import { useState, useMemo } from "react";
import {
  AreaChart, Area, BarChart, Bar, LineChart, Line,
  XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer, Legend,
} from "recharts";
import {
  TrendingUp, ShoppingCart, Users, DollarSign,
  RefreshCw, AlertCircle, Star, Award, Lightbulb, AlertTriangle, History,
} from "lucide-react";
import { useOperationData, metricNum } from "@/hooks/useOperationData";
import { useFlowDaily } from "@/hooks/useFlowDaily";
import { useOverview } from "@/hooks/useOverview";
import { flowMetric, flowHas, flowAov, flowGroupItems, flowGroupMetric, flowInsights, flowRisks, flowNum } from "@/lib/flowMetric";
import DateRangeSelector, { presetToRange } from "@/components/DateRangeSelector";
import type { DateRange } from "@/components/DateRangeSelector";
import PageLoading from "@/components/PageLoading";
import { DataHint } from "@/components/DataHint";

interface Props { isDark?: boolean; onNavigate?: (page: string) => void; }

const ChartTooltip = ({ active, payload, label }: { active?: boolean; payload?: Array<{ name: string; value: number; color: string }>; label?: string }) => {
  if (!active || !payload?.length) return null;
  return (
    <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs min-w-[140px]">
      <p className="font-semibold text-foreground mb-1.5 truncate max-w-[200px]">{label}</p>
      {payload.map((e, i) => (
        <div key={i} className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-1.5"><span className="w-2 h-2 rounded-full" style={{ background: e.color }} /><span className="text-muted-foreground">{e.name}</span></div>
          <span className="font-semibold text-foreground">{e.value.toLocaleString()}</span>
        </div>
      ))}
    </div>
  );
};

const fmtNum = (v: number) => v >= 10000 ? (v / 10000).toFixed(1) + "万" : v.toLocaleString();
const fmtMoney = (v: number) => "¥" + v.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 2 });

const KpiCard = ({ icon: Icon, label, value, sub, color, isDark, change }: {
  icon: React.FC<{ size?: number; className?: string; style?: React.CSSProperties }>;
  label: string; value: string; sub?: string; color: string; isDark: boolean; change?: number | null;
}) => (
  <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
    <div className="flex items-center justify-between mb-3">
      <span className={`text-xs font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>{label}</span>
      <div className="w-8 h-8 rounded-lg flex items-center justify-center" style={{ background: color + "20" }}><Icon size={16} style={{ color }} /></div>
    </div>
    <div className="flex items-baseline gap-1.5">
      <p className={`text-xl sm:text-2xl font-bold ${isDark ? "text-white" : "text-slate-900"}`}>{value}</p>
      {change != null && <span className={`text-[12.5px] font-medium ${change >= 0 ? "text-green-500" : "text-red-500"}`}>{change >= 0 ? "↑" : "↓"} {Math.abs(change).toFixed(1)}%</span>}
    </div>
    {sub && <p className={`text-xs mt-1 ${isDark ? "text-slate-500" : "text-slate-400"}`}>{sub}</p>}
  </div>
);

const TransactionTrends = ({ isDark = false, onNavigate }: Props) => {
  // 默认检索范围：近30天（与 DateRangeSelector 的 defaultPreset 保持一致，控制首次加载数据量）
  const [dateRange, setDateRange] = useState<DateRange | null>(() => presetToRange("30d"));
  const {
    transactionDaily, trafficCoreDaily,
    totalSales, totalOrders, totalCustomers,
    compareTotalSales, compareTotalOrders, compareTotalCustomers,
    salesChangePercent, ordersChangePercent, customersChangePercent,
    hasCompareData, trendChartData,
    loading, error, reload,
  } = useOperationData(dateRange);

  // 采集流程组汇总报告（flow_daily）作为每日数据源，优先于 facts
  const flow = useFlowDaily(dateRange);
  const fd = flow.latest;
  const hasFlow = flow.found && !!fd;

  // 经营概览快照（overview）：核心指标同行对比、热销商品、实时销售累计、
  // 店铺星级、行竞分析、AI 洞察/风险。与 flow_daily 同周期采集，按同一日期范围检索。
  const overview = useOverview(dateRange);
  const ov = overview.latest;
  const hasOv = overview.found && !!ov;

  // ---- 经营概览数据解析（overview 独有字段，缺失时安全回退） ----
  // 组内取字符串值：flowGroupMetric 只返回数值，行业/星级等需要原样文本
  const ovItemStr = (groupKw: string, name: string): string => {
    if (!ov) return "";
    const it = flowGroupItems(ov, groupKw).find(
      x => (x.name || "").trim().toLowerCase() === name.toLowerCase()
    );
    if (it) return String(it.value ?? "").trim();
    const hit = flowGroupItems(ov, groupKw).find(
      x => (x.name || "").trim().toLowerCase().includes(name.toLowerCase())
    );
    return hit ? String(hit.value ?? "").trim() : "";
  };
  const ovShopStar = hasOv ? ovItemStr("店铺星级", "我的店铺星级") : "";
  const ovIndustry = hasOv ? ovItemStr("店铺星级", "我的行业") : "";
  const ovRank = hasOv ? ovItemStr("店铺星级", "同级内排名") : "";
  const ovRankTrend = hasOv ? ovItemStr("店铺星级", "同级内排名较昨日") : "";
  const ovYtd = hasOv ? ovItemStr("实时销售", "年至今") : "";
  const ovMtd = hasOv ? ovItemStr("实时销售", "月至今") : "";
  const ovHotItems = hasOv ? flowGroupItems(ov, "热销商品").slice(0, 6) : [];
  const ovRivalItems = hasOv ? flowGroupItems(ov, "行竞").slice(0, 6) : [];
  const ovInsights = hasOv ? flowInsights(ov) : [];
  const ovRisks = hasOv ? flowRisks(ov) : [];
  const ovStarNum = hasOv ? flowGroupMetric(ov, "店铺星级", "我的店铺星级") : 0;
  const ovRankNum = hasOv ? flowGroupMetric(ov, "店铺星级", "同级内排名") : 0;
  // 核心指标（overview 口径）：成交金额 / 同行同级均值 / 成交转化率。
  // 采集 AI 归类核心指标的分组名存在两种叫法（「经营概览」/「核心经营指标」），
  // 逐个兜底查找，避免某次归类名称变化导致 KPI 空白。
  const ovCore = (name: string): number => {
    if (!ov) return 0;
    const a = flowGroupMetric(ov, "经营概览", name);
    return a > 0 ? a : flowGroupMetric(ov, "核心经营指标", name);
  };
  const ovSales = hasOv ? ovCore("成交金额") : 0;
  const ovSalesPeerAvg = hasOv ? ovCore("成交金额同行同级均值") : 0;
  const ovCvr = hasOv ? ovCore("成交转化率") : 0;

  const gridColor = isDark ? "rgba(30,41,59,1)" : "rgba(226,232,240,1)";
  const axisColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)";

  // 有效核心指标：flow_daily 优先（对范围内全部天数求和，保证 KPI 与明细表/图表口径一致），
  // 缺失某个字段时回退 facts 汇总。
  const effTotalSales = hasFlow && flowHas(fd, "成交金额")
    ? flow.records.reduce((s, r) => s + flowMetric(r, "成交金额"), 0)
    : totalSales;
  const effTotalOrders = hasFlow && flowHas(fd, "成交单量")
    ? flow.records.reduce((s, r) => s + flowMetric(r, "成交单量"), 0)
    : totalOrders;
  const effTotalCustomers = hasFlow && flowHas(fd, "成交客户数")
    ? flow.records.reduce((s, r) => s + flowMetric(r, "成交客户数"), 0)
    : totalCustomers;
  // 客单价：商智新版口径 = 成交金额 / 成交客户数（新版核心指标不再展示「成交单量」，
  // flow_daily 中也直接提供「客单价」指标）；flow_daily 缺失时回退 facts 老口径 金额/单量。
  const hasCustomerMetric = hasFlow && (flowHas(fd, "成交客户数") || flowHas(fd, "客单价"));
  const avgOrderValue = hasFlow && flow.records.length > 0 && hasCustomerMetric
    ? flowAov(flow.records)
    : (effTotalOrders > 0 ? effTotalSales / effTotalOrders : 0);
  const compareAvgOrderValue = compareTotalOrders > 0 ? compareTotalSales / compareTotalOrders : 0;
  const aovChange = compareAvgOrderValue > 0 ? ((avgOrderValue - compareAvgOrderValue) / compareAvgOrderValue) * 100 : null;

  // 环比口径：仅当使用 facts 数据源时展示（compare 值同为 facts 范围合计，避免与 flow 单日口径混用）；
  // flow_daily 数据源下隐藏环比，防止无意义的百分比。
  const showCompare = !hasFlow && hasCompareData;

  // 趋势数据源：范围内存在 flow_daily 时按日生成，否则用 facts 趋势
  const flowTrendChartData = useMemo(() => flow.records.map(r => ({
    date: (r.date || "").slice(5).replace("-", "/"),
    salesAmount: flowMetric(r, "成交金额"),
    orderCount: flowMetric(r, "成交单量"),
    visitorCount: flowMetric(r, "访客数"),
    pageViewCount: flowMetric(r, "浏览量"),
  })), [flow.records]);
  const effTrendChartData = flow.records.length > 0 ? flowTrendChartData : trendChartData;

  // 每日成交趋势 (area chart)
  const salesTrend = useMemo(() => effTrendChartData.map(d => ({
    date: d.date, 成交金额: d.salesAmount, 订单量: d.orderCount,
  })), [effTrendChartData]);

  // 每日订单柱状图
  const orderBarData = useMemo(() => effTrendChartData.map(d => ({
    date: d.date, 订单量: d.orderCount,
  })), [effTrendChartData]);

  // 访客 vs 成交金额双轴
  const dualAxisData = useMemo(() => effTrendChartData.map(d => ({
    date: d.date, 访客数: d.visitorCount, 成交金额: d.salesAmount,
  })), [effTrendChartData]);

  // 底部明细表：flow_daily 存在时按日生成，否则用 facts 交易明细
  const tableData = useMemo(() => {
    if (flow.records.length > 0) {
      return flow.records.map(r => {
        const sales = flowMetric(r, "成交金额");
        const orders = flowMetric(r, "成交单量");
        const customers = flowMetric(r, "成交客户数");
        return {
          date: r.date || "",
          sales, orders, customers,
          // 单日客单价：商智口径 金额/客户数，缺客户数时用采集客单价兜底
          aov: flowAov([r]),
        };
      });
    }
    const txSorted = [...transactionDaily].sort((a, b) => (a.factDate || "").localeCompare(b.factDate || ""));
    return txSorted.map(r => {
      const sales = metricNum(r, "成交金额");
      const orders = metricNum(r, "成交单量");
      const customers = metricNum(r, "成交客户数");
      return {
        date: r.factDate || "",
        sales, orders, customers,
        aov: orders > 0 ? sales / orders : 0,
      };
    });
  }, [flow.records, transactionDaily]);

  if ((loading || flow.loading) && tableData.length === 0) {
    return <PageLoading text="加载交易数据中..." iconColorClass="text-amber-400" iconBgClass="bg-amber-500/10" progressWidth={45} />;
  }

  if (!loading && !flow.loading && tableData.length === 0) {
    // 新用户（无任何店铺数据）由 Index 层的「新用户欢迎页」接管（见 WelcomePage）；
    // 这里覆盖的场景：已有店铺数据，但当前所选时间范围内无交易数据。
    // 必须保留标题栏与时间选择器，否则切换时间维度后页面无任何组件（白屏）。
    return (
      <div className={`h-full overflow-auto ${isDark ? "bg-slate-950" : "bg-slate-50"}`}>
        <div className="p-4 sm:p-6 space-y-6 max-w-[1600px] mx-auto">
          <div className="flex items-center justify-between">
            <h2 className={`text-lg font-bold ${isDark ? "text-white" : "text-slate-900"}`}>交易趋势</h2>
            <div className="flex items-center gap-3">
              <DateRangeSelector isDark={isDark} onChange={setDateRange} defaultPreset="30d" />
              <button onClick={() => { reload(); flow.reload(); overview.reload(); }} disabled={loading || flow.loading || overview.loading} className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-50 ${isDark ? "bg-slate-800 text-slate-300 hover:bg-slate-700" : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50"}`}><RefreshCw size={13} />刷新</button>
            </div>
          </div>
          <div className={`rounded-2xl border h-[420px] flex flex-col items-center justify-center gap-3 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <ShoppingCart size={36} className={isDark ? "text-slate-600" : "text-slate-300"} />
            <p className={`text-sm font-medium ${isDark ? "text-slate-300" : "text-slate-600"}`}>当前时间范围内暂无交易数据</p>
            <p className={`text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>请切换其他时间范围，或等待平台自动采集更新后重试</p>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className={`h-full overflow-auto ${isDark ? "bg-slate-950" : "bg-slate-50"}`}>
      <div className="p-4 sm:p-6 space-y-6 max-w-[1600px] mx-auto">
        {error && <div className={`flex items-center gap-2 px-4 py-3 rounded-xl text-sm ${isDark ? "bg-amber-900/30 text-amber-400 border border-amber-800" : "bg-amber-50 text-amber-700 border border-amber-200"}`}><AlertCircle size={16} />{error}</div>}
        {(flow.fallbackDate || overview.fallbackDate) && <div className={`flex items-center gap-2 px-4 py-3 rounded-xl text-sm ${isDark ? "bg-sky-900/30 text-sky-400 border border-sky-800" : "bg-sky-50 text-sky-700 border border-sky-200"}`}><History size={16} />当前时间范围内暂无采集记录，展示最近一次采集（{flow.fallbackDate || overview.fallbackDate}）的数据</div>}

        <div className="flex items-center justify-between">
          <h2 className={`text-lg font-bold ${isDark ? "text-white" : "text-slate-900"}`}>交易趋势</h2>
          <div className="flex items-center gap-3">
            <DateRangeSelector isDark={isDark} onChange={setDateRange} defaultPreset="30d" />
            <button onClick={() => { reload(); flow.reload(); overview.reload(); }} disabled={loading || flow.loading || overview.loading} className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-50 ${isDark ? "bg-slate-800 text-slate-300 hover:bg-slate-700" : "bg-white border border-slate-200 text-slate-600 hover:bg-slate-50"}`}><RefreshCw size={13} className={loading || flow.loading || overview.loading ? "animate-spin" : ""} />刷新</button>
          </div>
        </div>

        {/* KPI Cards */}
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3 sm:gap-4">
          <KpiCard icon={DollarSign} label="成交金额" value={fmtMoney(effTotalSales)} color="#f59e0b" isDark={isDark} change={showCompare ? salesChangePercent : undefined} />
          <KpiCard icon={ShoppingCart} label="成交订单" value={effTotalOrders > 0 ? effTotalOrders.toLocaleString() : "—"} sub={`${tableData.length} 天`} color="#06b6d4" isDark={isDark} change={showCompare ? ordersChangePercent : undefined} />
          <KpiCard icon={Users} label="成交客户数" value={fmtNum(effTotalCustomers)} color="#8b5cf6" isDark={isDark} change={showCompare ? customersChangePercent : undefined} />
          <KpiCard icon={TrendingUp} label="客单价" value={fmtMoney(avgOrderValue)} sub={hasFlow ? "成交金额/成交客户数" : "成交金额/订单数"} color="#10b981" isDark={isDark} change={showCompare ? aovChange : undefined} />
        </div>

        {/* 经营概览快照（overview）：店铺星级 / 实时销售累计 / 热销商品 / 行竞分析 / AI 洞察 */}
        {hasOv && (
          <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <div className="flex items-center justify-between mb-4">
              <h3 className={`text-sm font-semibold ${isDark ? "text-white" : "text-slate-900"}`}>经营概览 <span className={`text-xs font-normal ml-1 ${isDark ? "text-slate-500" : "text-slate-400"}`}>数据日 {ov?.date || ""}</span></h3>
              {ovIndustry && <span className={`text-xs px-2.5 py-1 rounded-full ${isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-600"}`}>{ovIndustry}</span>}
            </div>

            {/* 星级 + 实时累计 + 转化率 + 同行对比 */}
            <div className="grid grid-cols-2 md:grid-cols-4 gap-3 sm:gap-4 mb-4">
              <KpiCard icon={Star} label="店铺星级" value={ovShopStar || "—"} sub={ovRank ? `同级内排名 ${ovRank}${ovRankTrend ? `（较昨日 ${ovRankTrend}）` : ""}` : undefined} color="#f59e0b" isDark={isDark} />
              <KpiCard icon={DollarSign} label="月至今销售" value={ovMtd && ovMtd !== "未设置" ? fmtMoney(parseFloat(ovMtd) || 0) : "未设置"} sub="实时销售累计" color="#06b6d4" isDark={isDark} />
              <KpiCard icon={DollarSign} label="年至今销售" value={ovYtd && ovYtd !== "未设置" ? fmtMoney(parseFloat(ovYtd) || 0) : "未设置"} sub="实时销售累计" color="#8b5cf6" isDark={isDark} />
              <KpiCard icon={TrendingUp} label="成交转化率" value={ovCvr > 0 ? ovCvr.toFixed(2) + "%" : "—"} sub={ovSalesPeerAvg > 0 ? `同行同级均值 ¥${fmtNum(ovSalesPeerAvg)}` : undefined} color="#10b981" isDark={isDark} />
            </div>

            {/* 热销商品榜 + 行竞分析榜 */}
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
              <div className={`rounded-xl border p-3 ${isDark ? "bg-slate-800/50 border-slate-700" : "bg-slate-50 border-slate-200"}`}>
                <h4 className={`text-xs font-semibold mb-3 ${isDark ? "text-slate-300" : "text-slate-600"}`}>热销商品</h4>
                {ovHotItems.length > 0 ? (
                  <div className="space-y-2">
                    {ovHotItems.map((it, i) => (
                      <div key={i} className="flex items-start justify-between gap-3">
                        <div className="flex items-start gap-2 min-w-0">
                          <span className={`shrink-0 w-5 h-5 rounded-md text-[11.5px] font-bold flex items-center justify-center ${i < 3 ? "bg-amber-500/20 text-amber-500" : isDark ? "bg-slate-700 text-slate-400" : "bg-slate-200 text-slate-500"}`}>{i + 1}</span>
                          <span className={`text-xs leading-snug line-clamp-2 ${isDark ? "text-slate-300" : "text-slate-700"}`}>{String(it.name || "")}</span>
                        </div>
                        <span className="shrink-0 text-xs font-semibold text-foreground">{fmtMoney(flowNum(it.value))}</span>
                      </div>
                    ))}
                  </div>
                ) : <p className={`text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>暂无热销商品数据</p>}
              </div>

              <div className={`rounded-xl border p-3 ${isDark ? "bg-slate-800/50 border-slate-700" : "bg-slate-50 border-slate-200"}`}>
                <h4 className={`text-xs font-semibold mb-3 ${isDark ? "text-slate-300" : "text-slate-600"}`}>行竞分析 · 行业成交 TOP 店铺</h4>
                {ovRivalItems.length > 0 ? (
                  <div className="space-y-2">
                    {ovRivalItems.map((it, i) => {
                      const name = String(it.name || "").split("｜")[0] || "";
                      const extra = String(it.name || "").split("｜").slice(1).join("  ");
                      return (
                        <div key={i} className="flex items-start justify-between gap-3">
                          <div className="flex items-start gap-2 min-w-0">
                            <span className={`shrink-0 w-5 h-5 rounded-md text-[11.5px] font-bold flex items-center justify-center ${i < 3 ? "bg-indigo-500/20 text-indigo-500" : isDark ? "bg-slate-700 text-slate-400" : "bg-slate-200 text-slate-500"}`}>{i + 1}</span>
                            <div className="min-w-0">
                              <p className={`text-xs font-medium truncate ${isDark ? "text-slate-200" : "text-slate-700"}`}>{name}</p>
                              {extra && <p className={`text-[11.5px] mt-0.5 truncate ${isDark ? "text-slate-500" : "text-slate-400"}`}>{extra}</p>}
                            </div>
                          </div>
                          <span className="shrink-0 text-xs font-semibold text-foreground">{String(it.value ?? "")}</span>
                        </div>
                      );
                    })}
                  </div>
                ) : <p className={`text-xs ${isDark ? "text-slate-500" : "text-slate-400"}`}>暂无行竞数据</p>}
              </div>
            </div>

            {/* AI 洞察与风险 */}
            {(ovInsights.length > 0 || ovRisks.length > 0) && (
              <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 mt-4">
                {ovInsights.length > 0 && (
                  <div className={`rounded-xl border p-3 ${isDark ? "bg-emerald-900/20 border-emerald-800/40" : "bg-emerald-50 border-emerald-200"}`}>
                    <div className="flex items-center gap-1.5 mb-2"><Lightbulb size={13} className="text-emerald-500" /><span className={`text-xs font-semibold ${isDark ? "text-emerald-300" : "text-emerald-700"}`}>经营洞察</span></div>
                    <ul className="space-y-1.5">
                      {ovInsights.map((t, i) => <li key={i} className={`text-xs leading-relaxed ${isDark ? "text-emerald-200/80" : "text-emerald-800/80"}`}>· {t}</li>)}
                    </ul>
                  </div>
                )}
                {ovRisks.length > 0 && (
                  <div className={`rounded-xl border p-3 ${isDark ? "bg-red-900/20 border-red-800/40" : "bg-red-50 border-red-200"}`}>
                    <div className="flex items-center gap-1.5 mb-2"><AlertTriangle size={13} className="text-red-500" /><span className={`text-xs font-semibold ${isDark ? "text-red-300" : "text-red-700"}`}>风险提示</span></div>
                    <ul className="space-y-1.5">
                      {ovRisks.map((t, i) => <li key={i} className={`text-xs leading-relaxed ${isDark ? "text-red-200/80" : "text-red-800/80"}`}>· {t}</li>)}
                    </ul>
                  </div>
                )}
              </div>
            )}
          </div>
        )}

        {/* Area Chart: 成交金额趋势 */}
        <DataHint>
        <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
          <h3 className={`text-sm font-semibold mb-4 ${isDark ? "text-white" : "text-slate-900"}`}>每日成交金额趋势</h3>
          {salesTrend.length > 0 ? (
            <ResponsiveContainer width="100%" height={260}>
              <AreaChart data={salesTrend} margin={{ top: 5, right: 5, left: -15, bottom: 0 }}>
                <defs><linearGradient id="salesGrad" x1="0" y1="0" x2="0" y2="1"><stop offset="5%" stopColor="rgba(245,158,11,1)" stopOpacity={0.3} /><stop offset="95%" stopColor="rgba(245,158,11,1)" stopOpacity={0} /></linearGradient></defs>
                <CartesianGrid strokeDasharray="3 3" stroke={gridColor} />
                <XAxis dataKey="date" tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} interval={Math.max(0, Math.floor(salesTrend.length / 8))} />
                <YAxis tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} tickFormatter={v => "¥" + fmtNum(v)} />
                <Tooltip content={<ChartTooltip />} />
                <Area type="monotone" dataKey="成交金额" stroke="rgba(245,158,11,1)" strokeWidth={2} fill="url(#salesGrad)" dot={false} activeDot={{ r: 4 }} />
              </AreaChart>
            </ResponsiveContainer>
          ) : <div className="h-[260px] flex items-center justify-center text-xs text-muted-foreground">暂无数据</div>}
        </div>
        </DataHint>

        {/* Charts Row: Bar + Dual Axis */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {/* Bar: 订单量 */}
          <DataHint>
          <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <h3 className={`text-sm font-semibold mb-4 ${isDark ? "text-white" : "text-slate-900"}`}>每日成交订单量</h3>
            {orderBarData.length > 0 && (!hasFlow || flowHas(fd, "成交单量")) ? (
              <ResponsiveContainer width="100%" height={220}>
                <BarChart data={orderBarData} margin={{ top: 5, right: 5, left: -15, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} interval={Math.max(0, Math.floor(orderBarData.length / 8))} />
                  <YAxis tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} />
                  <Tooltip content={<ChartTooltip />} />
                  <Bar dataKey="订单量" fill="rgba(6,182,212,1)" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            ) : <div className="h-[220px] flex items-center justify-center text-xs text-muted-foreground">暂无数据</div>}
          </div>
          </DataHint>

          {/* Dual Axis: 访客 vs 成交 */}
          <DataHint>
          <div className={`rounded-2xl border p-4 sm:p-5 ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
            <h3 className={`text-sm font-semibold mb-4 ${isDark ? "text-white" : "text-slate-900"}`}>访客数 vs 成交金额</h3>
            {dualAxisData.length > 0 ? (
              <ResponsiveContainer width="100%" height={220}>
                <LineChart data={dualAxisData} margin={{ top: 5, right: 5, left: -15, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={gridColor} />
                  <XAxis dataKey="date" tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} interval={Math.max(0, Math.floor(dualAxisData.length / 8))} />
                  <YAxis yAxisId="left" tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} tickFormatter={fmtNum} />
                  <YAxis yAxisId="right" orientation="right" tick={{ fontSize: 11.5, fill: axisColor }} axisLine={false} tickLine={false} tickFormatter={v => "¥" + fmtNum(v)} />
                  <Tooltip content={<ChartTooltip />} />
                  <Legend wrapperStyle={{ fontSize: 12.5 }} />
                  <Line yAxisId="left" type="monotone" dataKey="访客数" stroke="rgba(79,70,229,1)" strokeWidth={2} dot={false} activeDot={{ r: 4 }} />
                  <Line yAxisId="right" type="monotone" dataKey="成交金额" stroke="rgba(245,158,11,1)" strokeWidth={2} dot={false} activeDot={{ r: 4 }} />
                </LineChart>
              </ResponsiveContainer>
            ) : <div className="h-[220px] flex items-center justify-center text-xs text-muted-foreground">暂无数据</div>}
          </div>
          </DataHint>
        </div>

        {/* 明细表 */}
        <DataHint>
        <div className={`rounded-2xl border ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`}>
          <div className="p-4 sm:p-5 border-b border-inherit">
            <h3 className={`text-sm font-semibold ${isDark ? "text-white" : "text-slate-900"}`}>交易明细</h3>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-xs sm:text-sm">
              <thead>
                <tr className={`border-b ${isDark ? "border-slate-800" : "border-slate-200"}`}>
                  <th className={`text-left px-4 py-3 font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>日期</th>
                  <th className={`text-right px-4 py-3 font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>成交金额</th>
                  <th className={`text-right px-4 py-3 font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>订单</th>
                  <th className={`text-right px-4 py-3 font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>客户数</th>
                  <th className={`text-right px-4 py-3 font-medium ${isDark ? "text-slate-400" : "text-slate-500"}`}>客单价</th>
                </tr>
              </thead>
              <tbody>
                {[...tableData].reverse().map((r, i) => (
                  <tr key={i} className={`border-b transition-colors ${isDark ? "border-slate-800/50 hover:bg-slate-800/30" : "border-slate-100 hover:bg-slate-50"}`}>
                    <td className={`px-4 py-2.5 font-medium ${isDark ? "text-white" : "text-slate-900"}`}>{r.date}</td>
                    <td className={`px-4 py-2.5 text-right font-medium ${isDark ? "text-amber-400" : "text-amber-600"}`}>{fmtMoney(r.sales)}</td>
                    <td className={`px-4 py-2.5 text-right ${isDark ? "text-slate-300" : "text-slate-600"}`}>{r.orders > 0 ? r.orders.toLocaleString() : "—"}</td>
                    <td className={`px-4 py-2.5 text-right ${isDark ? "text-slate-300" : "text-slate-600"}`}>{r.customers}</td>
                    <td className={`px-4 py-2.5 text-right ${isDark ? "text-slate-300" : "text-slate-600"}`}>{fmtMoney(r.aov)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
        </DataHint>
      </div>
    </div>
  );
};

export default TransactionTrends;
