import { lazy, Suspense, useState, useCallback, useEffect, useMemo, useRef, type ReactNode } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { invoke } from "@tauri-apps/api/core";
import { checkStoreDataExists } from "../lib/client-api";
import { refreshPageIds, apiJSON } from "../lib/api-fetch";
import { useDataPreparation } from "../hooks/useDataPreparation";
import { generateAllAnalysis } from "../lib/analysisRegistry";
import { notifyAnalysisReanalyzeDone } from "../hooks/useOperationData";
import { useTheme } from "@/hooks/useTheme";
import Sidebar from "../components/Sidebar";
import TopBar from "../components/TopBar";
// 星图懒加载（2026-11-24）：静态 import 会因 star-map.css 的副作用整包进正式构建，
// 正式用户白下 15KB 且永远看不到。改动态 import 后成独立 chunk，只有测试版真的渲染时才请求。
const StarMapShell = lazy(() => import("../star-map/StarMapShell"));
import PagePeekOverlay from "../star-map/PagePeekOverlay";
import BrandWatermark from "../components/BrandWatermark";
import { USE_STAR_MAP } from "../lib/build-env";
// import FloatingActionButton from "../components/FloatingActionButton"; // 页面已隐藏，代码保留备用
import WelcomePage from "../components/WelcomePage";
import DataPrepOverlay from "../components/DataPrepOverlay";
import TransactionTrends from "./TransactionTrends";
import ChannelAnalysis from "./ChannelAnalysis";
import Reports from "./Reports";
import Settings from "./Settings";
import DrawingTest from "./DrawingTest";
import ReportHistory from "./ReportHistory";
import ComingSoon from "../components/ComingSoon";
import SalesAnalysis from "./SalesAnalysis";
import OrderAnalysis from "./OrderAnalysis";
import TrafficQuality from "./TrafficQuality";
import ChannelComparison from "./ChannelComparison";
import ConversionAnalysis from "./ConversionAnalysis";
import UserBehavior from "./UserBehavior";
import SearchTrafficAnalysis from "./SearchTrafficAnalysis";
import SearchQualityAnalysis from "./SearchQualityAnalysis";
import KeywordValueAnalysis from "./KeywordValueAnalysis";
import KeywordStrategyAnalysis from "./KeywordStrategyAnalysis";
import IndustryData from "./IndustryData";
import MarketIndex from "./MarketIndex";
import JdTraffic from "./JdTraffic";
import KeywordAnalysis from "./KeywordAnalysis";
import { ProductCopy } from "./ProductCopy";
import HelpGuide from "./HelpGuide";
import ClientDownload from "./ClientDownload";
import { SolutionExecution } from "./SolutionPlan";

// 页面元信息
const pageMeta: Record<string, { title: string; subtitle: string }> = {
  "transaction-trends": {
    title: "交易趋势",
    subtitle: "每日成交金额、订单量与客户数趋势分析 · Transaction Trends",
  },
  "channel-analysis": {
    title: "渠道分析",
    subtitle: "各渠道访客来源、占比与趋势分析 · Channel Analysis",
  },
  "search-traffic-analysis": {
    title: "搜索流量分析",
    subtitle: "搜索流量趋势诊断、流量构成与流量预测 · Search Traffic Analysis",
  },
  "search-quality-analysis": {
    title: "搜索质量分析",
    subtitle: "搜索转化分析、跳出分析与搜索意图匹配 · Search Quality Analysis",
  },
  "keyword-value-analysis": {
    title: "关键词价值分析",
    subtitle: "关键词ROI、竞争度与长尾关键词挖掘 · Keyword Value Analysis",
  },
  "keyword-strategy-analysis": {
    title: "关键词策略分析",
    subtitle: "关键词选品建议、出价策略与组合优化 · Keyword Strategy Analysis",
  },
  // 成本管理组（cost-overview/cost-detail）页面已删除（2026-09-16），组件与导航一并移除
  reports: {
    title: "分析报告",
    subtitle: "详细的数据分析报告与图表 · Reports",
  },
  "industry-data": {
    title: "行业数据",
    subtitle: "电商行业宏观信息差赋能 · Industry Intelligence",
  },
  "client-download": {
    title: "客户端下载",
    subtitle: "下载安装 Windows 桌面客户端完成数据采集 · Client Download",
  },
  "product-copy": {
    title: "产品文案",
    subtitle: "SKU 标题、广告语与店铺营销方案智能生成 · Product Copy",
  },
  "market-index": {
    title: "市场指数",
    subtitle: "电商趋势指数监控 · Market Index",
  },
  "jd-traffic": {
    title: "京东流量",
    subtitle: "京东平台 24 小时流量实时监控 · JD Traffic",
  },
  "industry-keyword-analysis": {
    title: "关键词分析",
    subtitle: "店铺数据·行业热搜词榜与机会词洞察 · Keyword Analysis",
  },
  "help-guide": {
    title: "使用说明",
    subtitle: "平台功能与使用方法完整指南 · Help Guide",
  },
  "drawing-test": {
    title: "绘图测试",
    subtitle: "图形绘制与可视化测试 · Drawing Test",
  },
  "report-history": {
    title: "报告历史",
    subtitle: "查看所有已生成的分析报告 · Report History",
  },
  "solution-execution": {
    title: "执行方案",
    subtitle: "周期执行行动方案 · 一页到底 · Execution Plan",
  },
  "sales-analysis": {
    title: "销售分析",
    subtitle: "销售趋势、峰谷分析、异常检测与销售预测 · Sales Analysis",
  },
  // 营销分析（marketing-analysis）页面已删除（2026-09-17），组件与映射一并移除
  // 收入分析（revenue-analysis）页面已删除（2026-09-16），组件与导航一并移除
  "order-analysis": {
    title: "订单分析",
    subtitle: "订单趋势、客单价与退货分析 · Order Analysis",
  },
  "traffic-quality": {
    title: "流量质量",
    subtitle: "流量质量评估、效率分析与成本分析 · Traffic Quality",
  },
  "channel-comparison": {
    title: "渠道对比",
    subtitle: "渠道效率对比、ROI 分析与策略优化 · Channel Comparison",
  },
  "conversion-analysis": {
    title: "转化分析",
    subtitle: "漏斗诊断、转化瓶颈与优化策略 · Conversion Analysis",
  },
  "user-behavior": {
    title: "用户行为",
    subtitle: "用户路径、页面停留与行为模式分析 · User Behavior",
  },
  settings: {
    title: "系统设置",
    subtitle: "管理账户、偏好与通知配置 · Settings",
  },
};

interface UserInfo {
  name: string;
  phone: string;
  plan: string;
  /** 套餐是否已到期（套餐有效期闭环 2026-09-16） */
  planExpired?: boolean;
  /** 套餐到期时间（服务端原始字符串，UTC） */
  planExpiredAt?: string;
}

// 隐藏页面清单：不在导航中展示、URL 直达与内部跳转均重定向到默认页。
// 页面组件与路由代码保留备用，恢复时删除此清单中的 id 并还原 Sidebar/Index 中注释的挂载即可。
// 注意：ai-report（店铺数据上传）已彻底下线（网页端不再手动上传，数据由平台自动采集），"upload-log" 同步下线。
// transaction-trends（交易趋势）2026-09-15 起隐藏下线：导航移除、URL 直达回落默认页，页面代码保留备用。
// ⚠️ product-copy（产品文案）2026-09-19 起「临时隐藏」（备注：在后续版本会重新开放使用）：
//   仅隐藏侧边导航与 URL 直达入口，ProductCopy 页面组件、路由挂载与后端 /api/product-copy* 接口全部保留未删；
//   后续开放时：从本清单删除 "product-copy" + 取消 Sidebar.tsx 中该条导航的注释即可，无需其他改动。
// ⚠️ shop-login（商家后台登录）页面已删除（2026-10-18）：网页端不再承担采集，采集统一由桌面客户端完成，
//   无数据时由 WelcomePage 引导下载客户端。
const HIDDEN_PAGES = new Set(["upload-log", "ai-report", "spu-management", "sku-management", "inventory-reviews", "transaction-trends", "product-copy"]);

// 默认落地页：数据总览（dashboard）与交易趋势（transaction-trends）均已下线，默认进入「渠道分析」（店铺经营组首个可见页）。
const DEFAULT_PAGE = "channel-analysis";

/**
 * 页面槽位：所有页面同时挂载，用 visibility 控制可见性（代替 display:none，
 * 避免浏览器对隐藏页面做 layout→paint 往返而闪烁）。
 * 隐藏槽位额外挂 dnx-page-hidden 类：部分库会给内部元素写内联 visibility:visible，
 * 而内联样式能重新开启祖先的 visibility:hidden（如 Recharts 提示浮层），导致浮层泄漏到
 * 其他页面；由全局 CSS 对隐藏槽位内的浮层强制收口。
 */
function PageSlot({ active, mounted = true, children }: { active: boolean; mounted?: boolean; children: ReactNode }) {
  // 首次访问才挂载：/app 下 20+ 页面若全部挂载，各自的数据 hook 会在同一时刻
  // 发起 50+ 请求（含重复 facts/daily-raw 与后台轮询），显著拖慢首屏。
  if (!mounted) return null;
  return (
    <div
      className={active ? "absolute inset-0" : "absolute inset-0 dnx-page-hidden"}
      style={{ visibility: active ? "visible" : "hidden", pointerEvents: active ? "auto" : "none" }}
    >
      {children}
    </div>
  );
}

const Index = () => {
  // 明暗主题：与登录页共用 localStorage 设置，切换即时生效
  const { isDark } = useTheme();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  // 从 URL ?page=xxx 恢复当前页面，刷新后保持不变
  const [activePage, setActivePageState] = useState(() => {
    const fromURL = searchParams.get("page");
    if (fromURL && pageMeta[fromURL] && !HIDDEN_PAGES.has(fromURL)) return fromURL;
    return DEFAULT_PAGE;
  });

  // 标记是否由内部 setActivePage 触发的 URL 变更，避免 useEffect 回退
  const skipUrlSyncRef = useRef(false);

  /**
   * 星图页面预览：点行星先在弹窗里挂载该页面的完整内容（复用 pages 里的组件），
   * 不写 ?page=、不关星图；弹窗顶部「前往完整页面」才走传统路由。
   * 只保存元信息，关闭即卸载，避免退化成多页同时挂载拉数据。
   */
  const [peekPage, setPeekPage] = useState<{
    id: string;
    label: string;
    labelEn: string;
    domainLabel?: string;
  } | null>(null);

  // 地址栏 ?page= 一旦变化（页面内跳转、浏览器前进后退），预览弹窗自动关闭
  useEffect(() => {
    setPeekPage(null);
  }, [searchParams]);

  // 切换页面时同步到 URL（隐藏页面自动回落默认页）
  // push=true 时写入历史记录（星图 → 页面），让浏览器后退能回到星图；
  // 其余场景沿用 replace，避免侧边栏连续点击把历史记录刷满。
  const setActivePage = useCallback((page: string, push = false) => {
    const target = HIDDEN_PAGES.has(page) ? DEFAULT_PAGE : page;
    skipUrlSyncRef.current = true;
    setActivePageState(target);
    setSearchParams({ page: target }, { replace: !push });
  }, [setSearchParams]);

  // 已挂载过的页面：首次访问才挂载，之后保留组件状态（等同原来的「全量挂载 + 隐藏」，
  // 但不再让未访问页面在后台拉数据/轮询）。当前页在渲染期即视为已挂载，避免切页空白一帧。
  const [mountedPages, setMountedPages] = useState<Set<string>>(() => new Set([activePage]));
  useEffect(() => {
    setMountedPages((prev) => (prev.has(activePage) ? prev : new Set(prev).add(activePage)));
  }, [activePage]);

  // 仅响应浏览器前进/后退（popstate）导致的外部 URL 变化
  // 内部 setActivePage 引起的 searchParams 变化通过 skipUrlSyncRef 跳过
  useEffect(() => {
    if (skipUrlSyncRef.current) {
      skipUrlSyncRef.current = false;
      return;
    }
    const fromURL = searchParams.get("page");
    if (fromURL && pageMeta[fromURL] && !HIDDEN_PAGES.has(fromURL) && fromURL !== activePage) {
      setActivePageState(fromURL);
    }
  }, [searchParams, activePage]);

  // 用 ref 保持 onNavigate 引用稳定，确保 useMemo 缓存的页面元素不会因 setActivePage 变化而重建
  const navRef = useRef(setActivePage);
  navRef.current = setActivePage;

  // 从 localStorage 读取登录状态（登录时由 LoginPage 写入）
  // 兼容旧版套餐名称自动迁移
  const migratePlanName = (plan: string): string => {
    const map: Record<string, string> = {
      "免费版": "Pro版", "基础会员": "Pro版",
      "专业版": "Max版", "标准会员": "Max版",
      "企业版": "Max版", "企业专属版": "Ultra版",
    };
    return map[plan] || plan;
  };
  const [isLoggedIn, setIsLoggedIn] = useState<boolean>(() => {
    return !!localStorage.getItem("datanexus-user");
  });
  const [userInfo, setUserInfo] = useState<UserInfo | null>(() => {
    const saved = localStorage.getItem("datanexus-user");
    if (!saved) return null;
    const parsed: UserInfo = JSON.parse(saved);
    const migrated = { ...parsed, plan: migratePlanName(parsed.plan) };
    if (migrated.plan !== parsed.plan) {
      localStorage.setItem("datanexus-user", JSON.stringify(migrated));
    }
    return migrated;
  });
  const [balance, setBalance] = useState<number | null>(null);

  // 套餐有效期闭环（2026-09-16）：拉取 /api/plans/current 推导套餐三态并写回 localStorage。
  // 三态：plan（生效套餐）存在 → 正常展示其 planName；
  //       plan 空 + latestPlan（最近一条记录）存在 → 已到期（红色徽标 + 到期时间）；
  //       两者皆空 → 无套餐。失败静默保持登录时的本地值。
  useEffect(() => {
    if (!isLoggedIn) return;
    let cancelled = false;
    (async () => {
      try {
        const data = await apiJSON<{
          plan?: { planName?: string } | null;
          latestPlan?: { planName?: string; expiredAt?: string } | null;
        }>("/api/plans/current");
        if (cancelled || !data) return;
        let plan = "无套餐";
        let planExpired = false;
        let planExpiredAt: string | undefined;
        if (data.plan?.planName) {
          plan = data.plan.planName;
        } else if (data.latestPlan?.planName) {
          plan = data.latestPlan.planName;
          planExpired = true;
          planExpiredAt = data.latestPlan.expiredAt || undefined;
        }
        setUserInfo((prev) => {
          const next: UserInfo = {
            name: prev?.name || "",
            phone: prev?.phone || "—",
            plan,
            planExpired,
            planExpiredAt,
          };
          localStorage.setItem("datanexus-user", JSON.stringify(next));
          return next;
        });
      } catch {
        // 静默失败：保持本地缓存值
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [isLoggedIn]);

  // 页面字体缩放（右上角 A⁻/A⁺ 调节，持久化到 localStorage）
  const [fontZoom, setFontZoom] = useState<number>(() => {
    const v = parseFloat(localStorage.getItem("datanexus_font_zoom") || "");
    return isNaN(v) ? 1 : Math.min(1.8, Math.max(0.85, v));
  });
  useEffect(() => {
    localStorage.setItem("datanexus_font_zoom", String(fontZoom));
  }, [fontZoom]);

  // ── 店铺数据判断：新用户（未上传任何店铺数据）时隐藏「店铺数据」标签、仅展示「行业数据」，并显示初始欢迎页 ──
  // 未采集到数据期间每 8s 轮询：采集入库完成后自动显示导航栏与业务页面，无需手动刷新
  const [hasStoreData, setHasStoreData] = useState<boolean | null>(null);
  useEffect(() => {
    if (!isLoggedIn) return;
    let cancelled = false;
    let pollTimer: number | null = null;
    const checkData = async () => {
      if (cancelled) return;
      try {
        const exists = await checkStoreDataExists();
        if (cancelled) return;
        setHasStoreData(exists);
        if (!exists) {
          pollTimer = window.setTimeout(checkData, 8000); // 继续等待首次采集入库
        } else {
          // 采集数据已入库：同步一次页面授权（管理员可能已为新用户放开/配置
          // 页面权限），让左侧导航栏立即显示完整的业务页面入口，无需重新登录
          refreshPageIds().then((ids) => {
            if (!cancelled && ids) setPageIds(ids);
          });
        }
      } catch {
        if (!cancelled) pollTimer = window.setTimeout(checkData, 8000);
      }
    };
    checkData();
    return () => {
      cancelled = true;
      if (pollTimer) window.clearTimeout(pollTimer);
    };
  }, [isLoggedIn]);

  // ── 数据准备编排（采集入库 → AI 生成 → 页面渲染）──
  // hasStoreData 确认为 true 后启用：仅轮询编排状态，不主动触发（采集与内容生成已解耦，
  // 2026-11-10：采集入库不再自动启动编排，需要生成时由用户显式发起）
  const prepEnabled = isLoggedIn && hasStoreData === true;
  const prep = useDataPreparation(prepEnabled);
  const queryClient = useQueryClient();

  // AI 准备编排运行中才显示全屏过渡层（带分阶段进度条）；完成后摘除并刷新各页面数据。
  // 2026-09-15 约定：登录/等待采集（waitingData）不再全屏遮挡；
  // 2026-11-10 起编排仅由用户显式发起，running=true 才接管界面
  const showPrepOverlay = prepEnabled && prep.ready && prep.status?.running === true;
  const [dataEpoch, setDataEpoch] = useState(0);
  const overlayShownRef = useRef(false);
  useEffect(() => {
    if (showPrepOverlay) {
      overlayShownRef.current = true;
    } else if (overlayShownRef.current && prep.status?.done) {
      // 过渡层展示过 → 编排完成瞬间：业务页面全部重新挂载拉取最新数据
      overlayShownRef.current = false;
      setDataEpoch((e) => e + 1);
      queryClient.invalidateQueries();
    }
  }, [showPrepOverlay, prep.status?.done, queryClient]);

  // ── 每日「一键生成全部」（2026-11-04）：全站唯一生成入口，每日每用户仅一次 ──
  const [genAllState, setGenAllState] = useState<"idle" | "running" | "done">("idle");
  const [genAllProgress, setGenAllProgress] = useState({ done: 0, total: 0 });
  const [genAllNotice, setGenAllNotice] = useState("");

  useEffect(() => {
    apiJSON<{ claimedToday?: boolean }>("/api/analysis/daily-run/status")
      .then((d) => {
        if (d?.claimedToday) setGenAllState("done");
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!genAllNotice) return;
    const t = setTimeout(() => setGenAllNotice(""), 5000);
    return () => clearTimeout(t);
  }, [genAllNotice]);

  const handleGenerateAll = useCallback(async () => {
    if (genAllState !== "idle") return;
    const shopId = localStorage.getItem("datanexus-report-shopId") || "";
    if (!shopId) {
      setGenAllNotice("请先在任一分析页面选择店铺，再使用「一键生成全部」");
      return;
    }
    // 额度与排队由后端统一作业接口原子处理（创建全量作业时占用当日额度，用完返回 42901）
    setGenAllState("running");
    setGenAllProgress({ done: 0, total: 0 });
    try {
      const result = await generateAllAnalysis({
        shopId,
        onProgress: (done, total) => setGenAllProgress({ done, total }),
        shouldAbort: () => false,
      });
      notifyAnalysisReanalyzeDone();
      setDataEpoch((e) => e + 1);
      queryClient.invalidateQueries();
      setGenAllState("done");
      setGenAllNotice(
        result.failed > 0
          ? `方案分析完成：成功 ${result.success} 项，失败 ${result.failed} 项`
          : `方案分析完成：共生成 ${result.success} 项（含执行方案）`
      );
      // 每日次数可配置（0 = 不限）：本次完成后若仍有剩余额度，恢复按钮可再次发起
      apiJSON<{ claimedToday?: boolean }>("/api/analysis/daily-run/status")
        .then((d) => {
          if (!d?.claimedToday) setGenAllState("idle");
        })
        .catch(() => {});
    } catch (e: any) {
      // 42901 = 今日额度用尽（按钮转为「今日已生成」）；42902 = 排队/积压上限（可稍后重试）
      setGenAllNotice(e?.message || "方案分析失败，请稍后重试");
      setGenAllState(e?.code === 42901 ? "done" : "idle");
    }
  }, [genAllState, queryClient]);

  // 管理员配置的用户可访问页面 id 集合（登录时写入 localStorage）；空数组表示全部可见
  const [pageIds, setPageIds] = useState<string[]>(() => {
    const saved = localStorage.getItem("datanexus-page-ids");
    if (!saved) return [];
    try {
      const arr = JSON.parse(saved);
      return Array.isArray(arr) ? arr : [];
    } catch {
      return [];
    }
  });

  // ── 兼容兜底（2026-10-18）：权限集与「当前页面体系」是否至少命中一项 ──
  // 后端可能下发被折叠/改名的历史权限 id（实测如 analysis-business / analysis-traffic
  // / home / plan 等旧板块 id），与当前页面 id 零交集。此时若仍执行下面的「未授权页
  // 强制回落」，用户每一次点击导航都会被 setActivePage(DEFAULT_PAGE) 立刻弹回，
  // 表现为「点导航没反应」。此情形视为「权限未配置」，不做回落（与 Sidebar 同口径）。
  // ⚠️ 判定基准必须排除 alwaysVisible 页（settings 等）：旧权限集恰好包含 settings，
  // 用全量 pageMeta 判定会「假命中」为匹配，回落照常执行 → 点业务页一闪而过弹回
  // 默认页（2026-10-18 实测踩坑）。Sidebar 的 idSetMatchesNav 用导航树判定（不含
  // settings），因此 Sidebar 全部可见而 Index 仍回落，两处表现互相矛盾。
  const pageIdsMatchCurrentPages = useMemo(() => {
    if (!pageIds || pageIds.length === 0) return true;
    const alwaysVisible = new Set(["settings", "help-guide", "drawing-test", "client-download"]);
    const businessPageIds = Object.keys(pageMeta).filter((id) => !alwaysVisible.has(id));
    return pageIds.some((id) => businessPageIds.includes(id));
  }, [pageIds]);

  // 未在授权集合内且非「始终可见」的页面，强制回落到默认页
  useEffect(() => {
    if (!pageIds || pageIds.length === 0) return;
    if (!pageIdsMatchCurrentPages) return; // 权限集与当前页面体系不一致 → 不做回落
    const allowed = new Set(pageIds);
    // 客户端下载（client-download）为公共入口，不受管理员页面授权限制，始终可见
    // 执行方案页暂列公共入口：后端页面权限目录登记前先放开（前端先行，2026-10-18）
    const alwaysVisible = new Set(["settings", "help-guide", "drawing-test", "client-download", "solution-execution"]);
    if (!allowed.has(activePage) && !alwaysVisible.has(activePage)) {
      setActivePage(DEFAULT_PAGE);
    }
  }, [pageIds, activePage, pageIdsMatchCurrentPages, setActivePage]);

  // ── 星图外壳（2026-11-24，仅测试版构建启用）──
  // URL 无 ?page= 时进入星图首页；带 ?page=xxx 直接进页面 —— 深链、收藏、客服话术继续可用。
  // hasStoreData === false 时不让星图接管：仍由欢迎页引导下载客户端完成首次采集。
  const mapOpen = USE_STAR_MAP && hasStoreData !== false && !searchParams.get("page");

  // 星图可见集合：null = 全部可见（与 Sidebar 的兼容口径一致，避免权限数据错配导致星图全空）
  const visibleIds = useMemo<Set<string> | null>(() => {
    if (!pageIds || pageIds.length === 0 || !pageIdsMatchCurrentPages) return null;
    return new Set([
      ...pageIds,
      "settings",
      "help-guide",
      "drawing-test",
      "client-download",
      "solution-execution",
    ]);
  }, [pageIds, pageIdsMatchCurrentPages]);

  // 回到星图：清掉 ?page=（push 一条历史，浏览器后退能回到刚才的页面）
  const goMap = useCallback(() => {
    setSearchParams({}, { replace: false });
  }, [setSearchParams]);

  // Web 模式标记
  const IS_WEB = typeof window !== "undefined" && Boolean((window as any).__TAURI__?.isWeb);
  // 拉取商家余额（仅 Tauri 原生环境）
  const refreshBalance = useCallback(async () => {
    if (IS_WEB) return; // Web 模式跳过旧 Tauri 命令
    try {
      const v: any = await invoke("admin_balance");
      if (typeof v === "number") setBalance(v);
    } catch (e) {
      console.warn("[balance] 拉取余额失败:", e);
    }
  }, [IS_WEB]);

  // 未登录时重定向到登录页
  useEffect(() => {
    if (!isLoggedIn) {
      navigate("/login");
    } else {
      // 已登录时拉取余额
      refreshBalance();
    }
  }, [isLoggedIn, navigate, refreshBalance]);
  
  // 登录后每 60s 轮询一次余额
  useEffect(() => {
    if (!isLoggedIn) return;
    const t = setInterval(() => { refreshBalance(); }, 60000);
    return () => clearInterval(t);
  }, [isLoggedIn, refreshBalance]);

  // 记录进入执行方案前的最后一个主应用页面 id，用于执行方案页「分析方案」切回时还原（返回主应用）
  const mainPageRef = useRef(DEFAULT_PAGE);
  useEffect(() => {
    if (activePage !== "solution-execution") {
      mainPageRef.current = activePage;
    }
  }, [activePage]);

  // 所有页面同时挂载，通过 visibility 控制可见性，避免切换时丢失内部状态
  // 使用 useMemo 缓存页面元素，切换导航时零重渲染。
  // ⚠️ 依赖必须包含 isDark：页面主题由 prop 传入，空依赖会把首次渲染时的 isDark
  // 永久缓存下来——用户切换明暗主题后，TopBar/Sidebar（内部 useTheme）变亮/变暗，
  // 但页面内容仍停留在旧主题，表现为「深浅配色不统一」（2026-11-03 修复）。
  // 依赖变化只会重建 React 元素、不会重新挂载组件，页面内部状态仍保留。
  const pages = useMemo(() => ({
    "transaction-trends": <TransactionTrends isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
    "channel-analysis": <ChannelAnalysis isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
    "search-traffic-analysis": <SearchTrafficAnalysis />,
    "search-quality-analysis": <SearchQualityAnalysis />,
    "keyword-value-analysis": <KeywordValueAnalysis />,
    "keyword-strategy-analysis": <KeywordStrategyAnalysis />,
    reports: <Reports isDark={isDark} />,
    "industry-data": <IndustryData isDark={isDark} />,
    "client-download": <ClientDownload isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
    "product-copy": <ProductCopy />,
    "market-index": <MarketIndex isDark={isDark} />,
    "jd-traffic": <JdTraffic isDark={isDark} />,
    "industry-keyword-analysis": <KeywordAnalysis isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
    "help-guide": <HelpGuide isDark={isDark} />,
    "drawing-test": <DrawingTest isDark={isDark} />,
    "report-history": <ReportHistory isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
    "solution-execution": <SolutionExecution onBack={() => navRef.current(mainPageRef.current)} />,
    "sales-analysis": <SalesAnalysis />,
    "order-analysis": <OrderAnalysis />,
    "traffic-quality": <TrafficQuality />,
    "channel-comparison": <ChannelComparison />,
    "conversion-analysis": <ConversionAnalysis />,
    "user-behavior": <UserBehavior />,
    settings: <Settings isDark={isDark} onNavigate={(p: string) => navRef.current(p)} />,
  }), [isDark]);

  // 未登录时重定向（useEffect 会触发 navigate）
  // 注意：此 early return 必须在所有 hooks（包括上面的 useMemo）之后
  if (!isLoggedIn) {
    return null;
  }

  // 执行方案脱离主应用外壳整屏接管：跳过 Sidebar / TopBar / 水印，
  // 由执行方案页自带外壳（居中「分析方案/执行方案」切换）全量渲染。
  // 点「分析方案」经 onBack 返回主应用（还原进入前的页面）。
  if (activePage === "solution-execution") {
    return (
      <div className="h-screen w-full overflow-hidden">
        {pages[activePage]}
      </div>
    );
  }

  const meta = pageMeta[activePage] || pageMeta[DEFAULT_PAGE];
  const pageVisible = (id: string) => activePage === id;
  // 无店铺数据时：除设置页与客户端下载页外，一律由欢迎页接管展示（引导下载桌面客户端完成采集）。
  // 行业数据 / 市场指数 / 京东流量等分析页同样覆盖——完成首次采集后才开放浏览。
  const showWelcome = hasStoreData === false && activePage !== "settings" && activePage !== "client-download";

  // 页面槽位：星图外壳与侧边栏外壳共用同一份内容，避免两套渲染逻辑漂移。
  // key=dataEpoch：AI 数据准备完成后整体重挂载业务页面，确保各页拉取到生成后的最新数据。
  // 未访问过的页面不挂载；当前页在渲染期即视为已挂载（切页瞬间可见）
  const pageMounted = (id: string) => mountedPages.has(id) || activePage === id;

  const pageSlots = (
    <>
      {/* visibility 代替 display:none：避免浏览器对隐藏页面做 layout→paint 往返，消除闪烁 */}
      <PageSlot active={pageVisible("transaction-trends")} mounted={pageMounted("transaction-trends")}>{pages["transaction-trends"]}</PageSlot>
      <PageSlot active={pageVisible("channel-analysis")} mounted={pageMounted("channel-analysis")}>{pages["channel-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("search-traffic-analysis")} mounted={pageMounted("search-traffic-analysis")}>{pages["search-traffic-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("search-quality-analysis")} mounted={pageMounted("search-quality-analysis")}>{pages["search-quality-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("keyword-value-analysis")} mounted={pageMounted("keyword-value-analysis")}>{pages["keyword-value-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("keyword-strategy-analysis")} mounted={pageMounted("keyword-strategy-analysis")}>{pages["keyword-strategy-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("reports")} mounted={pageMounted("reports")}>{pages.reports}</PageSlot>
      <PageSlot active={pageVisible("industry-data")} mounted={pageMounted("industry-data")}>{pages["industry-data"]}</PageSlot>
      <PageSlot active={pageVisible("client-download")} mounted={pageMounted("client-download")}>{pages["client-download"]}</PageSlot>
      <PageSlot active={pageVisible("product-copy")} mounted={pageMounted("product-copy")}>{pages["product-copy"]}</PageSlot>
      <PageSlot active={pageVisible("market-index")} mounted={pageMounted("market-index")}>{pages["market-index"]}</PageSlot>
      <PageSlot active={pageVisible("jd-traffic")} mounted={pageMounted("jd-traffic")}>{pages["jd-traffic"]}</PageSlot>
      <PageSlot active={pageVisible("industry-keyword-analysis")} mounted={pageMounted("industry-keyword-analysis")}>{pages["industry-keyword-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("help-guide")} mounted={pageMounted("help-guide")}>{pages["help-guide"]}</PageSlot>
      {/* 页面已隐藏（HIDDEN_PAGES），代码保留备用，恢复时取消注释即可 */}
      {/* <PageSlot active={pageVisible("upload-log")}>{pages["upload-log"]}</PageSlot> */}
      <PageSlot active={pageVisible("drawing-test")} mounted={pageMounted("drawing-test")}>{pages["drawing-test"]}</PageSlot>
      <PageSlot active={pageVisible("report-history")} mounted={pageMounted("report-history")}>{pages["report-history"]}</PageSlot>
      <PageSlot active={pageVisible("sales-analysis")} mounted={pageMounted("sales-analysis")}>{pages["sales-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("order-analysis")} mounted={pageMounted("order-analysis")}>{pages["order-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("traffic-quality")} mounted={pageMounted("traffic-quality")}>{pages["traffic-quality"]}</PageSlot>
      <PageSlot active={pageVisible("channel-comparison")} mounted={pageMounted("channel-comparison")}>{pages["channel-comparison"]}</PageSlot>
      <PageSlot active={pageVisible("conversion-analysis")} mounted={pageMounted("conversion-analysis")}>{pages["conversion-analysis"]}</PageSlot>
      <PageSlot active={pageVisible("user-behavior")} mounted={pageMounted("user-behavior")}>{pages["user-behavior"]}</PageSlot>
      <PageSlot active={pageVisible("settings")} mounted={pageMounted("settings")}>{pages.settings}</PageSlot>
      {/* 新用户欢迎页：确认「无店铺数据」时接管内容区（含行业数据等分析页，完成首次采集后才开放浏览）；
          判定为「未知」（接口失败/未授权）时不覆盖，避免把真实故障伪装成引导页 */}
      <PageSlot active={showWelcome}>
        <WelcomePage isDark={isDark} onNavigate={setActivePage} />
      </PageSlot>
      {/* 数据准备过渡层：AI 生成期间全覆盖（采集完成接棒欢迎页 / 老用户补齐缺失分析），完成后自动摘除 */}
      {showPrepOverlay && prep.status && (
        <div className="absolute inset-0 z-20">
          <DataPrepOverlay isDark={isDark} status={prep.status} onRetry={prep.retry} />
        </div>
      )}
      {/* 全局水印：logo + 文本（放大旋转层铺满整页，溢出部分由容器裁剪，不拦截交互） */}
      <BrandWatermark isDark={isDark} />
    </>
  );

  // ── 星图外壳（仅测试版构建走到这里）──
  if (USE_STAR_MAP) {
    return (
      <>
      <Suspense fallback={<div className="h-screen w-full" style={{ background: isDark ? "#05070f" : "#16233d" }} />}>
      <StarMapShell
        mapOpen={mapOpen}
        activePage={activePage}
        pageTitle={meta.title}
        pageSubtitle={meta.subtitle}
        isDark={isDark}
        userName={userInfo?.name}
        planName={userInfo?.plan}
        planExpired={userInfo?.planExpired}
        planExpiredAt={userInfo?.planExpiredAt}
        visibleIds={visibleIds}
        genAllState={genAllState}
        genAllProgress={genAllProgress}
        genAllNotice={genAllNotice}
        onGenerateAll={handleGenerateAll}
        onOpenPage={(id: string) => setActivePage(id, true)}
        onPeekPage={setPeekPage}
        onGoMap={goMap}
      >
        <div key={dataEpoch} className="absolute inset-0" style={{ zoom: fontZoom }}>
          {pageSlots}
        </div>
      </StarMapShell>
      </Suspense>

      {/* 页面预览弹窗：复用 pages 里同一个页面组件，关闭即卸载 */}
      {peekPage && pages[peekPage.id] && (
        <PagePeekOverlay
          label={peekPage.label}
          labelEn={peekPage.labelEn}
          domainLabel={peekPage.domainLabel}
          isDark={isDark}
          onClose={() => setPeekPage(null)}
          onOpenFull={() => {
            const id = peekPage.id;
            setPeekPage(null);
            setActivePage(id, true);
          }}
        >
          {pages[peekPage.id]}
        </PagePeekOverlay>
      )}
      </>
    );
  }

  return (
    <div className="flex h-screen w-full overflow-hidden bg-background">
      {/* Sidebar */}
      <Sidebar
        activePage={activePage}
        onNavigate={setActivePage}
        pageIds={pageIds}
        onHome={() => setActivePage(DEFAULT_PAGE)}
        hasStoreData={hasStoreData ?? true}
      />

      {/* Main content */}
      <div className="flex flex-col flex-1 min-w-0 overflow-hidden">
        <TopBar
          pageTitle={meta.title}
          pageSubtitle={meta.subtitle}
          balance={balance}
          onRefreshBalance={refreshBalance}
          onNavigate={setActivePage}
          activePage={activePage}
          fontZoom={fontZoom}
          onFontZoom={setFontZoom}
          userName={userInfo?.name}
          planName={userInfo?.plan}
          planExpired={userInfo?.planExpired}
          planExpiredAt={userInfo?.planExpiredAt}
          genAllState={genAllState}
          genAllProgress={genAllProgress}
          onGenerateAll={handleGenerateAll}
        />
        {/* 一键生成全部分析：结果/限额提示（自动消失，不阻塞操作） */}
        {genAllNotice && (
          <div className="fixed bottom-6 left-1/2 -translate-x-1/2 z-[85] max-w-[92vw] rounded-xl border border-border bg-card px-4 py-2.5 text-xs font-medium text-foreground shadow-xl">
            {genAllNotice}
          </div>
        )}
        <div key={dataEpoch} className="flex-1 min-h-0 overflow-hidden relative" style={{ zoom: fontZoom }}>
          {pageSlots}
        </div>
      </div>

      {/* Floating Action Button — AI 报表分析（目标页已隐藏，按钮同步下线，代码保留备用） */}
      {/* <FloatingActionButton onNavigate={setActivePage} /> */}

    </div>
  );
};

export default Index;