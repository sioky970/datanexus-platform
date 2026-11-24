/**
 * 星图导航 · 页面树配置（2026-11-24）
 *
 * 结构：星域（经营阶段）→ 星座（子主题）→ 页面。
 * ⚠️ 铁律：`StarPage.id` 必须与 Index.tsx 的 pageMeta / 服务端 page_permission_plans.page_ids
 * 完全一致，一个字符都不能改 —— 改了等于全体用户页面权限失效。
 * 本文件只做「重新分组 + 布局坐标」，不新增、不改名任何页面 id。
 *
 * 分组依据（按商家真实经营动线，不按数据对象）：
 *   探路（卖什么）→ 引流（怎么被看见）→ 转化（怎么成交）→ 复盘（怎么迭代）
 */

export interface StarPage {
  id: string;
  label: string;
  labelEn: string;
  /** 所属星座 id */
  constellation: string;
  /**
   * 虚拟页面：平台后端暂无对应页面，点击后在星图内打开本地预判面板。
   * - 不进 PAGE_INDEX（避免命令面板/面包屑把它当成真页面路由）
   * - 不受页面权限过滤（暂未纳入套餐）
   * 等后端做出来后，去掉这个标记并接上真实 page id 即可。
   */
  virtual?: boolean;
}

export interface Constellation {
  id: string;
  label: string;
  labelEn: string;
}

export interface StarDomain {
  id: string;
  /** 阶段序号，展示为 01–04 */
  index: string;
  label: string;
  labelEn: string;
  /** 一句话说清这个阶段在干什么 */
  tagline: string;
  /** 主色（hex） */
  color: string;
  /** 星云辉光（rgba） */
  glow: string;
  /** 恒星位置，相对容器宽高的比例（0–1） */
  x: number;
  y: number;
  /** 环上起始角度偏移，避免四个域行星朝向雷同 */
  phase: number;
  constellations: Constellation[];
  pages: StarPage[];
}

export const STAR_DOMAINS: StarDomain[] = [
  {
    id: "setup",
    index: "01",
    label: "探路",
    labelEn: "Prospect",
    tagline: "卖什么 · 探清赛道",
    color: "#38bdf8",
    glow: "rgba(56,189,248,0.55)",
    x: 0.180,
    y: 0.340,
    phase: -18,
    constellations: [
      { id: "opportunity", label: "市场机会", labelEn: "Opportunity" },
      { id: "demand", label: "需求洞察", labelEn: "Demand" },
    ],
    pages: [
      { id: "industry-data", label: "行业数据", labelEn: "Industry Data", constellation: "opportunity" },
      { id: "market-index", label: "市场指数", labelEn: "Market Index", constellation: "opportunity" },
      {
        id: "industry-keyword-analysis",
        label: "关键词分析",
        labelEn: "Keyword Analysis",
        constellation: "demand",
      },
    ],
  },
  {
    id: "traffic",
    index: "02",
    label: "引流",
    labelEn: "Traffic",
    tagline: "怎么被看见 · 每日高频",
    color: "#8b7cff",
    glow: "rgba(139,124,255,0.62)",
    x: 0.500,
    y: 0.552,
    phase: -90,
    constellations: [
      { id: "overview", label: "流量总览", labelEn: "Overview" },
      { id: "search", label: "搜索", labelEn: "Search" },
      { id: "channel", label: "渠道", labelEn: "Channel" },
    ],
    pages: [
      { id: "jd-traffic", label: "京东流量", labelEn: "JD Traffic", constellation: "overview" },
      { id: "traffic-quality", label: "流量质量", labelEn: "Traffic Quality", constellation: "overview" },
      {
        id: "search-traffic-analysis",
        label: "搜索流量",
        labelEn: "Search Traffic",
        constellation: "search",
      },
      {
        id: "search-quality-analysis",
        label: "搜索质量",
        labelEn: "Search Quality",
        constellation: "search",
      },
      {
        id: "keyword-value-analysis",
        label: "关键词价值",
        labelEn: "Keyword Value",
        constellation: "search",
      },
      {
        id: "keyword-strategy-analysis",
        label: "关键词策略",
        labelEn: "Keyword Strategy",
        constellation: "search",
      },
      {
        id: "channel-analysis",
        label: "渠道分析",
        labelEn: "Channel Analysis",
        constellation: "channel",
      },
      {
        id: "channel-comparison",
        label: "渠道对比",
        labelEn: "Channel Compare",
        constellation: "channel",
      },
    ],
  },
  {
    id: "conversion",
    index: "03",
    label: "转化",
    labelEn: "Conversion",
    tagline: "怎么成交 · 每日高频",
    color: "#34d399",
    glow: "rgba(52,211,153,0.5)",
    x: 0.800,
    y: 0.290,
    phase: -150,
    constellations: [
      { id: "funnel", label: "转化链路", labelEn: "Funnel" },
      { id: "deal", label: "成交结构", labelEn: "Deal Mix" },
    ],
    pages: [
      {
        id: "conversion-analysis",
        label: "转化分析",
        labelEn: "Conversion Analysis",
        constellation: "funnel",
      },
      { id: "user-behavior", label: "用户行为", labelEn: "User Behavior", constellation: "funnel" },
      { id: "sales-analysis", label: "销售分析", labelEn: "Sales Analysis", constellation: "deal" },
      { id: "order-analysis", label: "订单分析", labelEn: "Order Analysis", constellation: "deal" },
    ],
  },
  {
    id: "review",
    index: "04",
    label: "复盘",
    labelEn: "Review",
    tagline: "怎么迭代 · 周月频",
    color: "#fbbf24",
    glow: "rgba(251,191,36,0.5)",
    x: 0.670,
    y: 0.750,
    phase: -60,
    constellations: [
      { id: "diagnosis", label: "AI 诊断", labelEn: "Diagnosis" },
      { id: "action", label: "行动", labelEn: "Action" },
    ],
    pages: [
      { id: "reports", label: "分析报告", labelEn: "Reports", constellation: "diagnosis" },
      {
        id: "report-history",
        label: "报告历史",
        labelEn: "Report History",
        constellation: "diagnosis",
      },
      {
        id: "solution-execution",
        label: "执行方案",
        labelEn: "Execution Plan",
        constellation: "action",
      },
    ],
  },
  {
    /**
     * 谋势（2026-11-24 新增，第 5 个星域）
     *
     * 为什么放在动线之外：前四个星域是「已经发生的数据」，谋势是「还没发生的事」。
     * 它不进今日动线，也不参与「探路→引流→转化→复盘」的闭环，而是悬在左下角，
     * 作为一条随时可查的「前视支线」——看了一眼未来，再决定今天怎么动。
     *
     * 命名：谋（筹划）+ 势（趋势），与「探路/引流/转化/复盘」同为两字动宾，
     * 且同时覆盖「预测」与「据此布局」两层，正是这个节点要做的事。
     */
    id: "foresight",
    index: "05",
    label: "谋势",
    labelEn: "Foresight",
    tagline: "看未来 · 提前布局",
    color: "#f472b6",
    glow: "rgba(244,114,182,0.55)",
    x: 0.212,
    y: 0.742,
    phase: 26,
    constellations: [{ id: "upcoming", label: "未来推演", labelEn: "Upcoming" }],
    pages: [
      {
        id: "foresight-calendar",
        label: "时间节点",
        labelEn: "Calendar",
        constellation: "upcoming",
        virtual: true,
      },
      {
        id: "foresight-window",
        label: "机会窗口",
        labelEn: "Windows",
        constellation: "upcoming",
        virtual: true,
      },
      {
        id: "foresight-action",
        label: "行动建议",
        labelEn: "Playbook",
        constellation: "upcoming",
        virtual: true,
      },
    ],
  },
];

/** 今日动线：星图给空间感，动线给顺序感。点击直达对应页面。 */
export const TODAY_FLOW: { pageId: string; label: string; domainId: string }[] = [
  { pageId: "jd-traffic", label: "看流量", domainId: "traffic" },
  { pageId: "conversion-analysis", label: "看转化", domainId: "conversion" },
  { pageId: "sales-analysis", label: "看成交", domainId: "conversion" },
];

/** 扁平页面索引：id → 所属星域 / 页面信息，供命令面板与面包屑使用 */
export const PAGE_INDEX: Record<
  string,
  { page: StarPage; domain: StarDomain; constellation: Constellation | undefined }
> = (() => {
  const out: Record<
    string,
    { page: StarPage; domain: StarDomain; constellation: Constellation | undefined }
  > = {};
  for (const domain of STAR_DOMAINS) {
    for (const page of domain.pages) {
      // 虚拟页面不是真实路由，不进索引：否则面包屑会显示它、命令面板点它也会落到默认页
      if (page.virtual) continue;
      out[page.id] = {
        page,
        domain,
        constellation: domain.constellations.find((c) => c.id === page.constellation),
      };
    }
  }
  return out;
})();

/** 不在星图里的工具页（常驻顶栏） */
export const TOOL_PAGES: { id: string; label: string; labelEn: string }[] = [
  { id: "settings", label: "系统设置", labelEn: "Settings" },
  { id: "help-guide", label: "使用说明", labelEn: "Help Guide" },
  { id: "client-download", label: "客户端下载", labelEn: "Client Download" },
];

/** 无障碍：始终可见、不受页面权限约束的 id（与 Index.tsx 口径保持一致） */
export const ALWAYS_VISIBLE = new Set([
  "settings",
  "help-guide",
  "drawing-test",
  "client-download",
  "solution-execution",
]);

/**
 * 按授权集合过滤星域：
 * visibleIds 为 null / 空集 → 全部可见（与现有 Sidebar 的向后兼容口径一致）；
 * 某星域内页面全被过滤掉时，整颗恒星隐藏（避免出现漂浮的孤星）。
 * 虚拟页面（谋势下的三颗）暂未纳入套餐体系，一律可见。
 */
export function filterDomains(visibleIds: Set<string> | null): StarDomain[] {
  if (!visibleIds) return STAR_DOMAINS;
  const out: StarDomain[] = [];
  for (const d of STAR_DOMAINS) {
    const pages = d.pages.filter(
      (p) => p.virtual || visibleIds.has(p.id) || ALWAYS_VISIBLE.has(p.id),
    );
    if (pages.length === 0) continue;
    const constellations = d.constellations.filter((c) => pages.some((p) => p.constellation === c.id));
    out.push({ ...d, pages, constellations });
  }
  return out;
}
