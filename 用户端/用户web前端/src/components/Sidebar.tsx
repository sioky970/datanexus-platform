import {
  Store,
  ArrowLeftRight,
  Package,
  Wallet,
  ChevronDown,
  TrendingUp,
  Search,
  Filter,
  Eye,
  Hash,
  Boxes,
  Layers,
  Star,
  PieChart,
  Receipt,
  BarChart3,
  FileSpreadsheet,
  Clock,
  LineChart,
  Megaphone,
  ClipboardList,
  Gauge,
  GitCompare,
  Crosshair,
  Footprints,
  Activity,
  Target,
  Gem,
  Flame,
  Compass,
  Newspaper,
  CalendarDays,
  Settings,
  FileText,
  QrCode,
  Download,
} from "lucide-react";
import { useState, useEffect, useCallback, useMemo } from "react";
import logoCropped from "../assets/logo-dark-horizontal.png";
import logoLight from "../assets/logo-horizontal.png";
import { useTheme } from "@/hooks/useTheme";
import { APP_VERSION } from "../config/version";

interface SidebarProps {
  activePage?: string;
  onNavigate?: (page: string) => void;
  /**
   * 当前用户被管理员授权可访问的页面 id 集合（来源：登录/me 返回的 pageIds）。
   * 未提供或为空数组时视为「全部页面可见」，保持原有导航完整显示（向后兼容）。
   */
  pageIds?: string[];
  /** 点击左上角 Logo 时的回调（返回用户后台主页），未提供时无点击行为 */
  onHome?: () => void;
  /** 店铺是否已上传过数据；为 false 时隐藏「店铺数据」标签，仅保留「行业数据」 */
  hasStoreData?: boolean;
}

// ---- 导航结构 ----

interface NavChild {
  id: string;
  label: string;
  labelEn: string;
  iconName: string;
}

interface NavItem {
  id: string;
  label: string;
  labelEn: string;
  iconName: string;
  children?: NavChild[];
}

// ── 行业数据板块 ──
const industryNavItems: NavItem[] = [
  // 商家后台扫码登录（shop-login）页面已删除（2026-10-18）：网页端不再承担采集，
  // 采集统一由桌面客户端完成（无数据时由欢迎页引导下载客户端）。
  { id: "industry-data", label: "行业数据", labelEn: "Industry Data", iconName: "Newspaper" },
  { id: "market-index", label: "市场指数", labelEn: "Market Index", iconName: "TrendingUp" },
  { id: "jd-traffic", label: "京东流量", labelEn: "JD Traffic", iconName: "Activity" },
  { id: "industry-keyword-analysis", label: "关键词分析", labelEn: "Keyword Analysis", iconName: "Flame" },
  // ⚠️ 产品文案（product-copy）2026-09-19 起临时隐藏导航（备注：在后续版本会重新开放使用）：
  //   页面组件、路由与后端 /api/product-copy* 接口均保留未删，已加入 Index.tsx 的 HIDDEN_PAGES；
  //   后续开放时取消本行注释 + 从 HIDDEN_PAGES 中删除 "product-copy" 即可。
  // { id: "product-copy", label: "产品文案", labelEn: "Product Copy", iconName: "FileText" },
];

// ── 店铺数据板块 ──
const shopNavItems: NavItem[] = [
  // 页面已下线（数据总览 dashboard 已移除），如恢复请取消注释并还原 Index.tsx 中挂载
  // { id: "dashboard", label: "数据总览", labelEn: "Dashboard", iconName: "LayoutDashboard" },
  // 页面已隐藏（见 Index.tsx HIDDEN_PAGES），导航同步下线，代码保留备用，恢复时取消注释即可
  // { id: "ai-report", label: "店铺数据上传", labelEn: "Data Upload", iconName: "FileSpreadsheet" },
  // { id: "upload-log", label: "上传数据日志", labelEn: "Upload Log", iconName: "CalendarDays" },
  {
    id: "_store-ops", label: "店铺经营", labelEn: "Store Operations", iconName: "Store",
    children: [
      // 页面已隐藏（见 Index.tsx HIDDEN_PAGES），导航同步下线，代码保留备用，恢复时取消注释即可
      // { id: "transaction-trends", label: "交易趋势", labelEn: "Transaction Trends", iconName: "TrendingUp" },
      { id: "channel-analysis", label: "渠道分析", labelEn: "Channel Analysis", iconName: "ArrowLeftRight" },
      { id: "sales-analysis", label: "销售分析", labelEn: "Sales Analysis", iconName: "LineChart" },
      // 营销分析（marketing-analysis）页面已删除（2026-09-17），组件与导航一并移除
      // 收入分析（revenue-analysis）页面已删除（2026-09-16），组件与导航一并移除
      { id: "order-analysis", label: "订单分析", labelEn: "Order Analysis", iconName: "ClipboardList" },
    ],
  },
  {
    id: "_search", label: "搜索流量", labelEn: "Search Traffic", iconName: "Search",
    children: [
      // 搜索概览（search-overview）与关键词排名（keyword-ranking）页面已删除（2026-09-15），组件与导航一并移除
      { id: "search-traffic-analysis", label: "搜索流量分析", labelEn: "Search Traffic", iconName: "Activity" },
      { id: "search-quality-analysis", label: "搜索质量分析", labelEn: "Search Quality", iconName: "Target" },
      { id: "keyword-value-analysis", label: "关键词价值", labelEn: "Keyword Value", iconName: "Gem" },
      { id: "keyword-strategy-analysis", label: "关键词策略", labelEn: "Keyword Strategy", iconName: "Compass" },
    ],
  },
  // 成本管理组（成本概览/成本明细）已删除（2026-09-16），页面组件与导航一并移除
  {
    id: "_traffic-conv", label: "流量与转化", labelEn: "Traffic & Conversion", iconName: "Gauge",
    children: [
      { id: "traffic-quality", label: "流量质量", labelEn: "Traffic Quality", iconName: "Gauge" },
      { id: "channel-comparison", label: "渠道对比", labelEn: "Channel Compare", iconName: "GitCompare" },
      { id: "conversion-analysis", label: "转化分析", labelEn: "Conversion Analysis", iconName: "Crosshair" },
      { id: "user-behavior", label: "用户行为", labelEn: "User Behavior", iconName: "Footprints" },
    ],
  },
  // AI 生图组（主图/详情图）已删除（2026-09-15），页面组件与导航一并移除
  { id: "reports", label: "分析报告", labelEn: "Analysis Reports", iconName: "BarChart3" },
  { id: "report-history", label: "报告历史", labelEn: "Report History", iconName: "Clock" },
];

/**
 * 按授权页面集合过滤导航项：
 *  - 叶子节点：仅当 id 命中授权集合时保留；
 *  - 分组：仅保留被授权的子项，子项为空时整组隐藏。
 * allowed 为空集合时返回空数组；调用方应在未提供 pageIds 时跳过过滤。
 */
const filterNavItems = (items: NavItem[], allowed: Set<string>): NavItem[] => {
  const out: NavItem[] = [];
  for (const item of items) {
    if (!item.children || item.children.length === 0) {
      if (allowed.has(item.id)) out.push(item);
      continue;
    }
    const children = item.children.filter((c) => allowed.has(c.id));
    if (children.length > 0) out.push({ ...item, children });
  }
  return out;
};

const iconMap: Record<string, React.FC<{ size?: number; className?: string }>> = {
  Store, ArrowLeftRight, Package,
  Wallet, TrendingUp,
  Search, Filter, Eye, Hash, Boxes, Layers, Star,
  PieChart, Receipt, BarChart3, FileSpreadsheet, Clock,
  LineChart, Megaphone,
  ClipboardList, Gauge, GitCompare, Crosshair, Footprints,
  Activity, Target, Gem, Flame, Compass,
  Newspaper, CalendarDays, Settings, FileText, QrCode,
};

type SidebarTab = "industry" | "shop";

/** 检查页面是否属于某组导航项 */
const isPageInNavItems = (items: NavItem[], page: string): boolean =>
  items.some(item => item.id === page || item.children?.some(c => c.id === page));

// 版本配色方案（按套餐区分：Pro 天蓝 / Max 紫罗兰 / Ultra 琥珀金）已迁移至 PlanBadge 组件

const Sidebar = ({
  activePage = "channel-analysis",
  onNavigate = () => {},
  pageIds,
  onHome = () => {},
  hasStoreData = true,
}: SidebarProps) => {
  const { isDark } = useTheme();
  const [collapsed, setCollapsed] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth < 1100 : false
  );
  useEffect(() => {
    const onResize = () => setCollapsed(window.innerWidth < 1100);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  // ── 兼容兜底（2026-10-18）：权限集与当前导航 id 是否至少命中一项 ──
  // 历史遗留/错配的权限集（早期命名如 analysis-business / analysis-traffic / home / plan 等）
  // 与当前导航 id 可能零交集，严格白名单过滤会把导航整块清空，表现为「登录后看不到任何页面」。
  // 此时视为「权限集与当前页面体系不一致」，退化为不过滤（与未提供 pageIds 同语义），保住可用性。
  const idSetMatchesNav = useMemo<boolean>(() => {
    if (!pageIds || pageIds.length === 0) return true;
    const all = [...industryNavItems, ...shopNavItems];
    return pageIds.some((id) => isPageInNavItems(all, id));
  }, [pageIds]);

  // ── 按授权页面集合过滤导航项（未提供 pageIds 时视为全部可见，保持向后兼容） ──
  // 无店铺数据（新用户 / 数据被清空）阶段：店铺经营分析页暂不展示（内容由欢迎页接管，
  // 引导下载桌面客户端完成采集）；行业数据等分析页保持可见。
  const filteredNav = useMemo<Record<SidebarTab, NavItem[]>>(() => {
    const industryBase = industryNavItems;
    const shopBase = hasStoreData === false ? [] : shopNavItems;
    if (!pageIds || pageIds.length === 0 || !idSetMatchesNav) {
      if (!idSetMatchesNav) {
        console.warn(
          "[Sidebar] pageIds 与当前导航 id 无交集（权限数据与页面体系不一致），已退化为全部可见：",
          pageIds
        );
      }
      return { industry: industryBase, shop: shopBase };
    }
    const allowed = new Set(pageIds);
    return {
      industry: filterNavItems(industryBase, allowed),
      shop: filterNavItems(shopBase, allowed),
    };
  }, [pageIds, hasStoreData, idSetMatchesNav]);

  // 标签页可见性：某板块无任何被授权页面时隐藏对应标签页；无店铺数据时强制隐藏「店铺数据」标签
  const industryTabVisible = filteredNav.industry.length > 0;
  const shopTabVisible = hasStoreData !== false && filteredNav.shop.length > 0;

  // ── 标签页状态 ──
  const [activeTab, setActiveTab] = useState<SidebarTab>(() => {
    const saved = typeof window !== "undefined" ? localStorage.getItem("datanexus-sidebar-tab") : null;
    if (saved === "industry" || saved === "shop") return saved;
    // 根据当前页面自动判断
    if (isPageInNavItems(industryNavItems, activePage)) return "industry";
    return "shop";
  });

  const handleTabChange = useCallback((tab: SidebarTab) => {
    setActiveTab(tab);
    if (typeof window !== "undefined") localStorage.setItem("datanexus-sidebar-tab", tab);
    // 切换标签时，如果当前页面不属于新标签，自动导航到新标签的第一个页面
    const items = tab === "industry" ? filteredNav.industry : filteredNav.shop;
    if (!isPageInNavItems(items, activePage) && activePage !== "settings") {
      const firstPage = items[0]?.id;
      if (firstPage) onNavigate(firstPage);
    }
  }, [activePage, onNavigate, filteredNav]);

  // 展开组状态
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  // 自动展开包含当前活动页面的组
  useEffect(() => {
    const items = activeTab === "industry" ? filteredNav.industry : filteredNav.shop;
    for (const group of items) {
      if (group.children?.some((c) => c.id === activePage)) {
        setExpanded((prev) => ({ ...prev, [group.id]: true }));
      }
    }
  }, [activePage, activeTab, filteredNav]);

  // 当当前标签页因无授权页面被隐藏时，自动切换到仍有可见页面的标签页
  useEffect(() => {
    if (activeTab === "industry" && !industryTabVisible && shopTabVisible) {
      setActiveTab("shop");
    } else if (activeTab === "shop" && !shopTabVisible && industryTabVisible) {
      setActiveTab("industry");
    }
  }, [activeTab, industryTabVisible, shopTabVisible]);

  const toggleExpand = useCallback((groupId: string) => {
    setExpanded((prev) => ({ ...prev, [groupId]: !prev[groupId] }));
  }, []);

  const isGroupActive = useCallback(
    (item: NavItem) => item.id === activePage || item.children?.some((c) => c.id === activePage),
    [activePage],
  );

  const currentNavItems = activeTab === "industry" ? filteredNav.industry : filteredNav.shop;

  // 渲染单个导航项（带子菜单的分组或独立项）
  const renderNavItem = (item: NavItem, idx: number) => {
    const Icon = iconMap[item.iconName];
    const active = isGroupActive(item);

    // ─── 带子菜单的分组 ───
    if (item.children && item.children.length > 0) {
      const isOpen = expanded[item.id] ?? false;
      return (
        <div key={item.id} className={idx > 0 ? "mt-3" : ""}>
          <button
            onClick={() => {
              if (collapsed) {
                onNavigate(item.children[0].id);
              } else {
                toggleExpand(item.id);
              }
            }}
            title={collapsed ? item.label : undefined}
            className={`w-full flex items-center rounded-xl text-sm font-medium transition-all duration-150 ${
              collapsed ? "justify-center px-2 py-2.5" : "gap-3 px-3 py-2"
            } ${
              active
                ? "text-sidebar-foreground"
                : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
            }`}
          >
            {Icon && <Icon size={18} className={active ? "text-sidebar-primary" : ""} />}
            {!collapsed && (
              <>
                <span className="flex flex-col leading-tight">
                  <span>{item.label}</span>
                  <span className="text-[11.5px] opacity-50 font-normal">{item.labelEn}</span>
                </span>
                <ChevronDown
                  size={13}
                  className={`text-muted-foreground/60 transition-transform duration-200 flex-shrink-0 ${isOpen ? "" : "-rotate-90"}`}
                />
              </>
            )}
          </button>

          {/* 子项 - 展开态 */}
          {(!collapsed ? isOpen : false) && (
            <div className="mt-0.5 space-y-0.5">
              {item.children.map((child) => {
                const ChildIcon = iconMap[child.iconName];
                const childActive = activePage === child.id;
                return (
                  <button
                    key={child.id}
                    onClick={() => onNavigate(child.id)}
                    className={`w-full flex items-center gap-3 pl-9 pr-3 py-2 rounded-xl text-sm font-medium transition-all duration-150 ${
                      childActive
                        ? "bg-sidebar-accent text-sidebar-accent-foreground"
                        : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
                    }`}
                  >
                    {ChildIcon && <ChildIcon size={15} className={childActive ? "text-sidebar-primary" : ""} />}
                    <span className="flex flex-col leading-tight">
                      <span>{child.label}</span>
                      <span className="text-[11.5px] opacity-50 font-normal">{child.labelEn}</span>
                    </span>
                    {childActive && <span className="ml-auto w-1.5 h-1.5 rounded-full bg-sidebar-primary" />}
                  </button>
                );
              })}
            </div>
          )}

          {/* 子项 - 折叠态 tooltip */}
          {collapsed && (
            <div className="mt-0.5 space-y-0.5">
              {item.children.map((child) => {
                const ChildIcon = iconMap[child.iconName];
                const childActive = activePage === child.id;
                return (
                  <button
                    key={child.id}
                    onClick={() => onNavigate(child.id)}
                    title={`${child.label} · ${child.labelEn}`}
                    className={`w-full flex items-center justify-center rounded-xl px-2 py-2 text-sm font-medium transition-all duration-150 ${
                      childActive
                        ? "bg-sidebar-accent text-sidebar-accent-foreground"
                        : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
                    }`}
                  >
                    {ChildIcon && <ChildIcon size={16} className={childActive ? "text-sidebar-primary" : ""} />}
                  </button>
                );
              })}
            </div>
          )}
        </div>
      );
    }

    // ─── 独立项 ───
    return (
      <button
        key={item.id}
        onClick={() => onNavigate(item.id)}
        title={collapsed ? `${item.label} · ${item.labelEn}` : undefined}
        className={`w-full flex items-center rounded-xl text-sm font-medium transition-all duration-150 ${
          collapsed ? "justify-center px-2 py-2.5" : "gap-3 px-3 py-2.5"
        } ${
          active
            ? "bg-sidebar-accent text-sidebar-accent-foreground"
            : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
        } ${idx > 0 ? "mt-3" : ""}`}
      >
        {Icon && <Icon size={18} className={active ? "text-sidebar-primary" : ""} />}
        {!collapsed && (
          <span className="flex flex-col leading-tight">
            <span>{item.label}</span>
            <span className="text-[11.5px] opacity-50 font-normal">{item.labelEn}</span>
          </span>
        )}
        {!collapsed && active && <span className="ml-auto w-1.5 h-1.5 rounded-full bg-sidebar-primary" />}
      </button>
    );
  };

  return (
    <div
      data-cmp="Sidebar"
      className={`relative flex flex-col h-screen bg-sidebar border-r border-sidebar-border transition-[width] duration-200 ${collapsed ? "w-[68px]" : "w-[240px]"}`}
    >
      {/* Logo：点击回到用户后台主页 */}
      <div className="flex items-center py-5 px-4">
        <div
          className="flex items-center flex-shrink-0 px-1 cursor-pointer hover:opacity-80 transition-opacity"
          onClick={onHome}
          title="回到主页"
        >
          <img
            src={isDark ? logoCropped : logoLight}
            alt="京策云图 Datum Nebula"
            className={`select-none block w-auto opacity-95 transition-all ${collapsed ? "h-7" : "h-8"}`}
            draggable={false}
          />
        </div>
      </div>

      {/* 标签页切换器 */}
      <div className={`${collapsed ? "px-2" : "px-3"} pb-2`}>
        {collapsed ? (
          <div className="flex flex-col gap-1">
            {industryTabVisible && (
              <button
                onClick={() => handleTabChange("industry")}
                title="行业数据"
                className={`flex items-center justify-center rounded-lg py-2.5 transition-all ${
                  activeTab === "industry"
                    ? "bg-sidebar-primary text-white"
                    : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
                }`}
              >
                <Newspaper size={18} />
              </button>
            )}
            {shopTabVisible && (
              <button
                onClick={() => handleTabChange("shop")}
                title="店铺数据"
                className={`flex items-center justify-center rounded-lg py-2.5 transition-all ${
                  activeTab === "shop"
                    ? "bg-sidebar-primary text-white"
                    : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
                }`}
              >
                <Store size={18} />
              </button>
            )}
          </div>
        ) : (
          <div className="flex rounded-lg bg-sidebar-accent/50 p-1">
            {industryTabVisible && (
              <button
                onClick={() => handleTabChange("industry")}
                className={`flex-1 flex items-center justify-center gap-1.5 rounded-md py-2 text-xs font-semibold transition-all ${
                  activeTab === "industry"
                    ? "bg-sidebar-primary text-white shadow-sm"
                    : "text-muted-foreground hover:text-sidebar-foreground"
                }`}
              >
                <Newspaper size={14} />
                <span>行业数据</span>
              </button>
            )}
            {shopTabVisible && (
              <button
                onClick={() => handleTabChange("shop")}
                className={`flex-1 flex items-center justify-center gap-1.5 rounded-md py-2 text-xs font-semibold transition-all ${
                  activeTab === "shop"
                    ? "bg-sidebar-primary text-white shadow-sm"
                    : "text-muted-foreground hover:text-sidebar-foreground"
                }`}
              >
                <Store size={14} />
                <span>店铺数据</span>
              </button>
            )}
          </div>
        )}
      </div>

      {/* 分隔线 */}
      <div className="mx-3 border-t border-sidebar-border" />

      {/* Nav */}
      <nav className={`flex-1 overflow-y-auto scrollbar-thin ${collapsed ? "px-2" : "px-3"} pt-2`}>
        {currentNavItems.map((item, idx) => renderNavItem(item, idx))}
      </nav>

      {/* 客户端下载 + 系统设置（始终可见） */}
      <div className={`${collapsed ? "px-2" : "px-3"} pt-2`}>
        <div className="border-t border-sidebar-border pt-2 space-y-0.5">
          <button
            onClick={() => onNavigate("client-download")}
            title={collapsed ? "客户端下载 · Client Download" : undefined}
            className={`w-full flex items-center rounded-xl text-sm font-medium transition-all duration-150 ${
              collapsed ? "justify-center px-2 py-2.5" : "gap-3 px-3 py-2.5"
            } ${
              activePage === "client-download"
                ? "bg-sidebar-accent text-sidebar-accent-foreground"
                : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
            }`}
          >
            <Download size={18} className={activePage === "client-download" ? "text-sidebar-primary" : ""} />
            {!collapsed && (
              <span className="flex flex-col leading-tight">
                <span>客户端下载</span>
                <span className="text-[11.5px] opacity-50 font-normal">Client Download</span>
              </span>
            )}
            {!collapsed && activePage === "client-download" && (
              <span className="ml-auto w-1.5 h-1.5 rounded-full bg-sidebar-primary" />
            )}
          </button>
          <button
            onClick={() => onNavigate("settings")}
            title={collapsed ? "系统设置 · Settings" : undefined}
            className={`w-full flex items-center rounded-xl text-sm font-medium transition-all duration-150 ${
              collapsed ? "justify-center px-2 py-2.5" : "gap-3 px-3 py-2.5"
            } ${
              activePage === "settings"
                ? "bg-sidebar-accent text-sidebar-accent-foreground"
                : "text-muted-foreground hover:bg-sidebar-accent/50 hover:text-sidebar-foreground"
            }`}
          >
            <Settings size={18} className={activePage === "settings" ? "text-sidebar-primary" : ""} />
            {!collapsed && (
              <span className="flex flex-col leading-tight">
                <span>系统设置</span>
                <span className="text-[11.5px] opacity-50 font-normal">Settings</span>
              </span>
            )}
          </button>
        </div>
      </div>

      {/* 版本信息 */}
      <div className={`flex items-center rounded-xl transition-all ${collapsed ? "justify-center px-2 py-2" : "px-3 py-2"}`}>
        {!collapsed && (
          <div className="flex-1 min-w-0 text-left">
            <p className="text-[11.5px] font-medium text-muted-foreground/60 truncate">
              {`${APP_VERSION} · 京策云图`}
            </p>
          </div>
        )}
      </div>
    </div>
  );
};

export default Sidebar;
