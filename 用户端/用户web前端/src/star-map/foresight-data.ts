/**
 * 谋势 · 未来经营预判（模拟数据，2026-11-24）
 *
 * ⚠️ 后端暂无对应页面，这里全部是前端内置的规则化推演，仅用于测试版演示。
 * 接真实数据时，只需把 buildForecast 换成接口返回，其余 UI 不用动。
 *
 * 为什么不写死日期：写死的话过一个月就全变成"已过去"，演示立刻失效。
 * 所以拆成三类规则，任何一天打开都有未来 90 天的内容：
 * - 固定月日：双11 / 双12 / 618 / 元旦 / 圣诞 / 情人节 / 三八 / 99 / 国庆
 * - 规则推算：黑五 = 11 月第 4 个周五
 * - 查表：春节（农历无法用 JS 直接算，只维护未来几年）
 *
 * 预测口径说明（重要）：这里的"热度"是相对指数（0–100），
 * 不是绝对流量。它表达的是「这个节点相比平常日，流量和转化的抬升幅度」，
 * 用于判断该提前多久备货、该不该在那个窗口涨价，而不是拍一个GMV数字。
 */

export type NodeKind = "promo" | "festival" | "seasonal";
export type PriceDir = "up" | "hold" | "down";

export interface ForecastNode {
  id: string;
  name: string;
  /** MM/DD */
  dateLabel: string;
  /** YYYY-MM-DD */
  date: string;
  daysAway: number;
  kind: NodeKind;
  kindLabel: string;
  /** 相对热度指数 0–100 */
  heat: number;
  /** 这个节点对店铺意味着什么 */
  note: string;
  price: { dir: PriceDir; text: string };
  actions: string[];
}

export interface PriceWindow {
  id: string;
  phase: string;
  range: string;
  price: string;
  promo: string;
  strength: "高" | "中" | "低";
  /** 是否落在 14 天内（用于高亮） */
  soon: boolean;
  /** 该窗口已经开始了（起始日早于今天）—— 此时只剩后半段，动作要压缩 */
  started?: boolean;
  /** 归属节点 id（多个节点的窗口混在一列时必须分组，否则不知道哪段是谁的） */
  nodeId: string;
}

export interface ActionItem {
  area: "价格" | "推广" | "库存";
  priority: "P0" | "P1" | "P2";
  title: string;
  detail: string;
  /** 依据：这条建议是从哪个判断推出来的 */
  basis: string;
}

export interface SeasonBand {
  range: string;
  label: string;
  level: "旺" | "平" | "淡";
  hint: string;
}

export interface Forecast {
  generatedAt: string;
  horizonDays: number;
  nodes: ForecastNode[];
  windows: PriceWindow[];
  actions: ActionItem[];
  seasons: SeasonBand[];
}

const KIND_LABEL: Record<NodeKind, string> = {
  promo: "平台大促",
  festival: "节日",
  seasonal: "节令",
};

/** 春节查表（农历，JS 无法直接推算）。超出表范围时该节点自动跳过，不会报错。 */
const SPRING_FESTIVAL: Record<number, [number, number]> = {
  2026: [2, 17],
  2027: [2, 6],
  2028: [1, 26],
  2029: [2, 13],
  2030: [2, 3],
};

/** 某年某月的第 n 个星期 w（w: 0=周日 … 6=周六） */
function nthWeekday(year: number, month: number, weekday: number, n: number): Date {
  const first = new Date(year, month, 1);
  const offset = (weekday - first.getDay() + 7) % 7;
  return new Date(year, month, 1 + offset + (n - 1) * 7);
}

/** 春节前 n 天 */
function beforeSpringFestival(year: number, days: number): Date | null {
  const t = SPRING_FESTIVAL[year];
  if (!t) return null;
  const d = new Date(year, t[0] - 1, t[1]);
  d.setDate(d.getDate() - days);
  return d;
}

interface NodeDef {
  key: string;
  name: string;
  kind: NodeKind;
  heat: number;
  note: string;
  priceDir: PriceDir;
  priceText: string;
  actions: string[];
  at: (year: number) => Date | null;
}

const NODE_DEFS: NodeDef[] = [
  {
    key: "double11",
    name: "双 11",
    kind: "promo",
    heat: 100,
    note: "全年流量峰值，搜索竞价最贵的一周。转化率抬升但获客成本也到顶。",
    priceDir: "down",
    priceText: "不做明降，用满减 + 赠品承接；活动前先提回基准价，避免「假降价」被比价",
    actions: ["活动前 7 天锁定主推款库存", "价保口径提前写进详情页"],
    at: (y) => new Date(y, 10, 11),
  },
  {
    key: "blackfriday",
    name: "黑色星期五",
    kind: "promo",
    heat: 78,
    note: "跨境与 3C 品类的高峰，礼盒/套装转化明显抬升，国内品类跟随有限。",
    priceDir: "hold",
    priceText: "保持基准价，靠券和赠品做力度；真正的加价窗口在它之前",
    actions: ["提前 3 天加投「黑五/跨境」词", "礼盒 SKU 提到首屏"],
    at: (y) => nthWeekday(y, 10, 5, 4),
  },
  {
    key: "double12-pre",
    name: "双 12 预热",
    kind: "promo",
    heat: 62,
    note: "搜索流量开始向「双12」词迁移，新词竞价尚未被抬满，是低价抢位的窗口。",
    priceDir: "up",
    priceText: "可上浮 3–5% 试探价格弹性，此时人群是「逛」而不是「抢」，接受度更高",
    actions: ["建双12词包，抢低价长尾词", "主推款价格锚点上移 3–5%"],
    at: (y) => new Date(y, 11, 1),
  },
  {
    key: "double12",
    name: "双 12",
    kind: "promo",
    heat: 92,
    note: "年末最后一个大促，价格敏感度最高，清库存与拉新客同时进行。",
    priceDir: "down",
    priceText: "价格必须压到全年低位，但用组合装守住客单，不要单品裸降",
    actions: ["12/10 前完成入仓", "滞销款捆进礼包清掉"],
    at: (y) => new Date(y, 11, 12),
  },
  {
    key: "christmas",
    name: "平安夜 / 圣诞",
    kind: "festival",
    heat: 55,
    note: "礼赠场景集中，跨境与美妆受益明显，国内日用品类拉动有限。",
    priceDir: "hold",
    priceText: "不提价也不降价，靠包装和礼赠卡提升溢价感",
    actions: ["上礼赠场景包装", "跨境品类加投，12/20 前收量"],
    at: (y) => new Date(y, 11, 24),
  },
  {
    key: "newyear",
    name: "元旦",
    kind: "festival",
    heat: 60,
    note: "跨年礼盒与「新年开运」心智，适合做限时款，不适合拉长战线。",
    priceDir: "hold",
    priceText: "维持基准价，做 24 小时限时，制造稀缺而不是低价",
    actions: ["跨年礼盒 12/28 上线", "1/1 当天限时折扣，次日恢复"],
    at: (y) => new Date(y, 0, 1),
  },
  {
    key: "newyear-goods",
    name: "年货节",
    kind: "seasonal",
    heat: 88,
    note: "春节前 30 天启动，客单价全年最高，礼盒与囤货需求叠加，是一年里最适合提价的窗口。",
    priceDir: "up",
    priceText: "可上浮 5–8%，年货决策看「送得体面」而非绝对价格，涨价空间最大",
    actions: ["1 月初完成年货盘货与礼盒打样", "提价前先补齐主图与卖点，避免转化掉"],
    at: (y) => beforeSpringFestival(y, 30),
  },
  {
    key: "spring-festival",
    name: "春节",
    kind: "festival",
    heat: 42,
    note: "快递陆续停发，实际是全年最低谷。此时的价格动作都没有意义，只有内容和私域还有效。",
    priceDir: "hold",
    priceText: "别动价格。停发期间降价也发不出货，只会把利润让掉",
    actions: ["停发前 10 天清临期库存", "转做私域内容与老客召回"],
    at: (y) => {
      const t = SPRING_FESTIVAL[y];
      return t ? new Date(y, t[0] - 1, t[1]) : null;
    },
  },
  {
    key: "valentine",
    name: "情人节",
    kind: "festival",
    heat: 58,
    note: "春节后第一个小高峰，礼赠需求集中但周期短，适合清节后库存。",
    priceDir: "down",
    priceText: "价格回到全年常规位，用礼赠组合清掉春节备货",
    actions: ["2/10 前完成礼赠组合上架", "节后库存优先在这里消化"],
    at: (y) => new Date(y, 1, 14),
  },
  {
    key: "womens-day",
    name: "三八节",
    kind: "promo",
    heat: 64,
    note: "美妆、个护、女装的主力节点，男性品类基本不受影响。",
    priceDir: "hold",
    priceText: "维持基准价，靠套装和赠品做力度",
    actions: ["3/1 前完成套装组合", "女性客群定向加投"],
    at: (y) => new Date(y, 2, 8),
  },
  {
    key: "labour-day",
    name: "五一",
    kind: "festival",
    heat: 58,
    note: "出行相关品类有明显拉动，家居日用平稳。",
    priceDir: "hold",
    priceText: "维持基准价，做满减不做直降",
    actions: ["4/25 前完成出行场景选品"],
    at: (y) => new Date(y, 4, 1),
  },
  {
    key: "double618",
    name: "618",
    kind: "promo",
    heat: 96,
    note: "年中最大促，家电 3C 与日用囤货的主战场，6/1 首波往往比 6/18 当天更划算。",
    priceDir: "down",
    priceText: "价格压到全年低位，但首波（6/1）力度通常优于正日子，备货要跟首波对齐",
    actions: ["5/20 前完成入仓", "首波与正日子的价格梯度提前设计"],
    at: (y) => new Date(y, 5, 18),
  },
  {
    key: "double99",
    name: "99 划算节",
    kind: "promo",
    heat: 66,
    note: "秋季换季的第一波，适合清夏季库存并为双 11 蓄水。",
    priceDir: "down",
    priceText: "清仓价出手，别指望利润，目标是把库位腾给冬款",
    actions: ["8 月底完成夏款清仓定价", "为双11 预留主推位"],
    at: (y) => new Date(y, 8, 9),
  },
  {
    key: "national-day",
    name: "国庆",
    kind: "festival",
    heat: 70,
    note: "出行与家居换新带动，同时是双 11 前的最后一次备货校验。",
    priceDir: "hold",
    priceText: "维持基准价，力度留到双 11",
    actions: ["9/25 前完成国庆选品", "同步启动双11 蓄水计划"],
    at: (y) => new Date(y, 9, 1),
  },
  {
    key: "double11-pre",
    name: "双 11 预热",
    kind: "promo",
    heat: 84,
    note: "10/20 起流量爬坡，此时加购成本最低，是全年最值得投的一段。",
    priceDir: "up",
    priceText: "预热期可先上浮 5%，到正式期再用券压回，价格叙事更完整",
    actions: ["10/15 前完成词包与人群包", "主推款加购蓄水目标提前定"],
    at: (y) => new Date(y, 9, 20),
  },
];

const pad = (n: number) => String(n).padStart(2, "0");
const dayKey = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const mdLabel = (d: Date) => `${pad(d.getMonth() + 1)}/${pad(d.getDate())}`;

/**
 * 下一个春节（今年已过则取明年）。
 * 淡旺季基线必须用它而不是 now.getFullYear() —— 否则 11 月打开会显示已经过去的 2 月春节。
 */
function nextSpringFestival(now: Date): { label: string; date: Date } | null {
  const y = now.getFullYear();
  for (const year of [y, y + 1]) {
    const t = SPRING_FESTIVAL[year];
    if (!t) continue;
    const d = new Date(year, t[0] - 1, t[1]);
    if (d >= now) return { label: `${t[0]}/${t[1]}`, date: d };
  }
  return null;
}

/** 行业淡旺季：按月份粗判，用于给节点之外的时间段一个基线 */
function seasonBands(now: Date): SeasonBand[] {
  const nextSf = nextSpringFestival(now);
  const sfLabel = nextSf ? nextSf.label : "春节";
  return [
    { range: "11/10 – 12/31", label: "年末旺季", level: "旺", hint: "双11 余热 + 双12 + 礼赠，全年第二个高点" },
    { range: "1/01 – 年货节", label: "年货蓄水", level: "平", hint: "客单高但流量未起，适合盘货与提价测试" },
    { range: "年货节 – 春节前", label: "年货旺季", level: "旺", hint: "全年客单峰值，最值得提价的窗口" },
    { range: `春节前后（${sfLabel}±10 天）`, label: "快递停发", level: "淡", hint: "全年最低谷，价格无效，只有内容和私域有效" },
    { range: "2 月中 – 3 月", label: "节后复苏", level: "平", hint: "清库存为主，三八节前有一波补货" },
    { range: "5/20 – 6/20", label: "年中大促", level: "旺", hint: "618 首波力度通常优于正日子" },
    { range: "7 – 8 月", label: "暑促淡季", level: "淡", hint: "流量平，适合做内容与新品测款" },
    { range: "9 – 11/11", label: "秋季冲刺", level: "旺", hint: "99 清仓 + 国庆 + 双11 三连，库位要提前腾" },
  ];
}

/**
 * 由节点派生价格/推广窗口：蓄水 → 冲刺 → 返场
 *
 * 必须传 today：已经结束的窗口要丢掉（否则「11/17–11/24 蓄水期」会一直挂在
 * 未来机会里，用户按它去布局是错的）；已经开始但没结束的，标 started 让 UI 提示只剩后半段。
 */
function windowsFor(nodes: ForecastNode[], today: Date): PriceWindow[] {
  const out: PriceWindow[] = [];
  for (const n of nodes.slice(0, 2)) {
    const base = new Date(n.date + "T00:00:00");
    const mk = (offsetFrom: number, offsetTo: number) => {
      const a = new Date(base);
      a.setDate(a.getDate() + offsetFrom);
      const b = new Date(base);
      b.setDate(b.getDate() + offsetTo);
      return { a, b, label: `${mdLabel(a)}–${mdLabel(b)}` };
    };
    const segs: Array<{
      key: string;
      phase: string;
      offset: [number, number];
      price: string;
      promo: string;
      strength: "高" | "中" | "低";
    }> = [
      {
        key: "pre",
        phase: "蓄水期",
        offset: [-10, -3],
        price: n.price.dir === "up" ? "小幅上浮 3–5%，试探弹性" : "维持基准价，不提前让利",
        promo: "抢低价长尾词，把加购蓄起来；此时加购成本最低",
        strength: n.heat >= 85 ? "高" : "中",
      },
      {
        key: "peak",
        phase: "冲刺期",
        offset: [-2, 0],
        price:
          n.heat >= 85
            ? "压到区间低位，用满减/组合装守客单，不单品裸降"
            : "维持基准价，用券做力度",
        promo: "竞价最贵的一段，只保核心词，其余让位自然流量",
        strength: n.heat >= 85 ? "高" : "中",
      },
      {
        key: "post",
        phase: "返场期",
        offset: [1, 7],
        price: "回调 2–3%，抓错过节点的溢出需求",
        promo: "低成本承接余量，重点做复购与评价沉淀",
        strength: "低",
      },
    ];

    for (const seg of segs) {
      const { a, b, label } = mk(seg.offset[0], seg.offset[1]);
      // 整段已经过去：不再作为「未来机会」展示
      if (b.getTime() < today.getTime()) continue;
      out.push({
        id: `${n.id}-${seg.key}`,
        phase: seg.phase,
        range: label,
        price: seg.price,
        promo: seg.promo,
        strength: seg.strength,
        soon: n.daysAway <= 14,
        started: a.getTime() < today.getTime(),
        nodeId: n.id,
      });
    }
  }
  return out;
}

function buildActions(nodes: ForecastNode[], now: Date): ActionItem[] {
  const next = nodes[0];
  const next2 = nodes[1];
  // 判断是否临近快递停发期：今年和明年的春节都要看（春节可能落在 1 月或 2 月）
  const nearStop = [now.getFullYear(), now.getFullYear() + 1].some((y) => {
    const t = SPRING_FESTIVAL[y];
    if (!t) return false;
    const d = new Date(y, t[0] - 1, t[1]);
    const days = Math.round((d.getTime() - now.getTime()) / 86400000);
    return days >= -10 && days <= 30;
  });

  const items: ActionItem[] = [
    {
      area: "价格",
      priority: "P0",
      title: next ? `${next.name}前 10 天不做明降` : "近期不做明降",
      detail: next
        ? `把力度留给节点当天，前期用券和赠品承接。${next.price.text}`
        : "把力度集中到节点当天，前期用券承接。",
      basis: next ? `距 ${next.name} 还有 ${next.daysAway} 天，预热期让利会提前消耗转化` : "预热期让利会提前消耗转化",
    },
    {
      area: "推广",
      priority: "P0",
      title: next ? `${next.name}词包提前 14 天建好` : "提前 14 天建词包",
      detail: next
        ? `${next.actions[0] ?? "把节点相关长尾词提前铺进计划"}。预热期 CPC 通常比节点当天低 40% 左右，早投能省下一大截获客成本。`
        : "把节点相关长尾词提前铺进计划。",
      basis: "搜索引擎的竞价在节点前 2–3 天才会冲高，提前铺词能吃到低价流量",
    },
    {
      area: "库存",
      priority: "P0",
      title: next ? `${next.name}备货在节点前 5 天入仓` : "节点前 5 天完成入仓",
      detail: next
        ? `${next.actions[1] ?? "主推款优先入仓"}。京东入仓到上架有 2–3 天在途，压到前 5 天是安全线。`
        : "主推款优先入仓，预留 2–3 天在途。",
      basis: "节点前 3 天入仓会卡在仓库爆仓期，历史上是缺货主因",
    },
    {
      area: "价格",
      priority: "P1",
      title: next2 ? `${next2.name}是可提价窗口` : "关注下一个提价窗口",
      detail: next2 && next2.price.dir === "up"
        ? `${next2.name}（${next2.dateLabel}）客单偏高、决策看价值而非价格，${next2.price.text}。建议先小范围验证 3 天转化再全量。`
        : "找客单偏高、决策看价值的节点小步提价，先验证转化再全量。",
      basis: next2 ? `该节点热度 ${next2.heat}，且属于"礼赠/囤货"心智` : "礼赠类节点价格弹性最好",
    },
    {
      area: "推广",
      priority: "P1",
      title: "低谷期把预算从竞价转到内容",
      detail: nearStop
        ? "春节前后快递停发，竞价流量再便宜也发不出货。这段时间预算应转向私域触达、内容沉淀和评价维护。"
        : "大促之后必有 3–5 天流量回落，预算应从竞价抽一部分到内容与复购。",
      basis: nearStop ? "春节前后 10 天为全年最低谷" : "历史曲线显示大促后流量回落 40% 以上",
    },
    {
      area: "库存",
      priority: "P2",
      title: "为下一个节点预留主推位与库位",
      detail: next
        ? `把滞销款捆进 ${next.name} 的礼包清掉，腾出货位给主推款。库位不腾，节点当天上不了新。`
        : "把滞销款捆进礼包清掉，腾出货位给主推款。",
      basis: "库位是节点前的隐性瓶颈，通常被忽略",
    },
  ];
  return items;
}

/**
 * 生成未来 horizonDays 天的预判。
 * @param now 基准时间（测试时可注入固定日期）
 */
export function buildForecast(now: Date = new Date(), horizonDays = 90): Forecast {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const limit = new Date(today);
  limit.setDate(limit.getDate() + horizonDays);

  const raw: Array<{ def: NodeDef; date: Date }> = [];
  for (const def of NODE_DEFS) {
    // 跨年：今年和明年都要算，否则 12 月打开看不到次年 1 月的节点
    for (const y of [today.getFullYear(), today.getFullYear() + 1]) {
      const d = def.at(y);
      if (!d) continue;
      if (d >= today && d <= limit) raw.push({ def, date: d });
    }
  }

  raw.sort((a, b) => a.date.getTime() - b.date.getTime());

  const nodes: ForecastNode[] = raw.map(({ def, date }) => ({
    id: `${def.key}-${dayKey(date)}`,
    name: def.name,
    dateLabel: mdLabel(date),
    date: dayKey(date),
    daysAway: Math.round((date.getTime() - today.getTime()) / 86400000),
    kind: def.kind,
    kindLabel: KIND_LABEL[def.kind],
    heat: def.heat,
    note: def.note,
    price: { dir: def.priceDir, text: def.priceText },
    actions: def.actions,
  }));

  return {
    generatedAt: `${dayKey(today)} ${pad(now.getHours())}:${pad(now.getMinutes())}`,
    horizonDays,
    nodes,
    windows: windowsFor(nodes, today),
    actions: buildActions(nodes, today),
    seasons: seasonBands(today),
  };
}
