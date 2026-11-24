import { useEffect, useState } from "react";
import { withApiPrefix } from "@/lib/build-env";
import { useParams, useNavigate } from "react-router-dom";
import { ArrowLeftIcon, GitCommitHorizontalIcon, MonitorIcon, ServerIcon } from "lucide-react";
import FooterSection from "../components/landing/FooterSection";
import { APP_VERSION, BACKEND_VERSION, RELEASE_NOTES } from "../config/version";

// ══════════════════════════════════════════════════════════════════════════════
// 更新日志视图（/page/changelog）：读取 config/version.ts 的真实发布记录渲染
// ══════════════════════════════════════════════════════════════════════════════

const CHANGELOG_TYPE_CONFIG: Record<string, { label: string; cls: string }> = {
  feat: { label: "新功能", cls: "bg-blue-50 text-blue-600 border-blue-200" },
  fix:  { label: "修复",   cls: "bg-red-50 text-red-600 border-red-200" },
  perf: { label: "优化",   cls: "bg-amber-50 text-amber-600 border-amber-200" },
};

const KIND_CONFIG: Record<string, { label: string; cls: string }> = {
  frontend: { label: "前端", cls: "bg-blue-50 text-blue-600 border-blue-200" },
  backend:  { label: "后端", cls: "bg-purple-50 text-purple-600 border-purple-200" },
};

function ChangelogView() {
  const [filter, setFilter] = useState<"all" | "frontend" | "backend">("all");
  const [backendVersion, setBackendVersion] = useState<string>(BACKEND_VERSION);
  const [backendOnline, setBackendOnline] = useState<boolean | null>(null);

  // 实时拉取后端版本与在线状态（公开页面，直接原生 fetch，不带认证逻辑）
  useEffect(() => {
    let cancelled = false;
    fetch(withApiPrefix("/api/health"))
      .then((res) => (res.ok ? res.json() : Promise.reject(new Error("bad status"))))
      .then((j) => {
        if (cancelled) return;
        const data = j?.data || j;
        if (data?.version) {
          setBackendVersion(data.version);
          setBackendOnline(data.status === "ok");
        } else {
          setBackendOnline(false);
        }
      })
      .catch(() => !cancelled && setBackendOnline(false));
    return () => {
      cancelled = true;
    };
  }, []);

  const filtered = RELEASE_NOTES.filter((r) => filter === "all" || r.kind === filter);

  // 按日期分组（RELEASE_NOTES 本身按时间倒序，连续同日期聚合）
  const groups: { date: string; releases: typeof RELEASE_NOTES }[] = [];
  for (const r of filtered) {
    const last = groups[groups.length - 1];
    if (last && last.date === r.date) {
      last.releases.push(r);
    } else {
      groups.push({ date: r.date, releases: [r] });
    }
  }

  const todayStr = new Date().toLocaleDateString("en-CA");
  const dateLabel = (d: string) => (d === todayStr ? `${d} · 今日` : d);

  return (
    <div>
      {/* 当前运行版本状态卡 */}
      <div className="mb-8 rounded-2xl border border-border bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
          <div className="flex items-center gap-2.5">
            <MonitorIcon className="w-4 h-4 text-blue-500" />
            <span className="text-sm text-muted-foreground">当前前端版本</span>
            <span className="text-sm font-mono font-semibold text-foreground">{APP_VERSION}</span>
          </div>
          <div className="flex items-center gap-2.5">
            <ServerIcon className="w-4 h-4 text-purple-500" />
            <span className="text-sm text-muted-foreground">后端运行版本</span>
            <span className="text-sm font-mono font-semibold text-foreground">{backendVersion}</span>
            {backendOnline === true && (
              <span className="flex items-center gap-1.5 text-xs text-emerald-600">
                <span className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
                服务在线
              </span>
            )}
            {backendOnline === false && (
              <span className="flex items-center gap-1.5 text-xs text-red-500">
                <span className="w-1.5 h-1.5 rounded-full bg-red-500" />
                服务异常
              </span>
            )}
          </div>
          <div className="ml-auto text-xs text-muted-foreground">
            共 {RELEASE_NOTES.length} 个版本记录
          </div>
        </div>
      </div>

      {/* 前后端筛选 */}
      <div className="mb-8 flex items-center gap-2">
        {([
          { key: "all",      label: `全部 (${RELEASE_NOTES.length})` },
          { key: "frontend", label: `前端 (${RELEASE_NOTES.filter(r => r.kind === "frontend").length})` },
          { key: "backend",  label: `后端 (${RELEASE_NOTES.filter(r => r.kind === "backend").length})` },
        ] as const).map((opt) => (
          <button
            key={opt.key}
            onClick={() => setFilter(opt.key)}
            className={`px-3.5 py-1.5 rounded-full text-xs font-medium transition-colors border ${
              filter === opt.key
                ? "bg-foreground text-background border-foreground"
                : "bg-white text-muted-foreground border-border hover:border-foreground/30"
            }`}
          >
            {opt.label}
          </button>
        ))}
      </div>

      {/* 按日期分组的时间轴 */}
      <div className="flex flex-col gap-10">
        {groups.map((group) => (
          <div key={group.date}>
            {/* 日期标题 */}
            <div className="flex items-center gap-3 mb-4">
              <span className="text-sm font-bold text-foreground font-mono">
                {dateLabel(group.date)}
              </span>
              <span className="text-[12.5px] text-muted-foreground">
                {group.releases.length} 个版本
              </span>
              <div className="flex-1 h-px bg-border" />
            </div>

            {/* 版本卡片 */}
            <div className="flex flex-col gap-3">
              {group.releases.map((release) => {
                const kindCfg = KIND_CONFIG[release.kind];
                return (
                  <div
                    key={release.version + release.kind}
                    className="rounded-2xl border border-border bg-white p-5 shadow-sm hover:shadow-md transition-shadow"
                  >
                    {/* 版本头 */}
                    <div className="flex flex-wrap items-center gap-2.5 mb-3">
                      <GitCommitHorizontalIcon className="w-4 h-4 text-muted-foreground" />
                      <span className="text-sm font-bold text-foreground font-mono">
                        {release.version}
                      </span>
                      <span className={`px-2 py-0.5 text-[12.5px] font-semibold rounded-full border ${kindCfg.cls}`}>
                        {kindCfg.label}
                      </span>
                      {release.tag === "latest" && (
                        <span className="px-2 py-0.5 text-[12.5px] font-semibold rounded-full bg-brand text-white">
                          最新
                        </span>
                      )}
                    </div>

                    {/* 更新条目 */}
                    <ul className="flex flex-col gap-2">
                      {release.items.map((item, i) => {
                        const cfg = CHANGELOG_TYPE_CONFIG[item.type];
                        return (
                          <li key={i} className="flex items-start gap-2.5">
                            <span
                              className={`flex-shrink-0 px-1.5 py-0.5 text-[11.5px] font-semibold rounded border mt-0.5 ${cfg.cls}`}
                            >
                              {cfg.label}
                            </span>
                            <span className="text-sm text-muted-foreground leading-relaxed">
                              {item.text}
                            </span>
                          </li>
                        );
                      })}
                    </ul>
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>

      {groups.length === 0 && (
        <div className="text-center py-20 text-sm text-muted-foreground">
          暂无该类型的版本记录
        </div>
      )}
    </div>
  );
}

interface PageContent {
  title: string;
  subtitle?: string;
  sections: {
    heading?: string;
    body: string | string[];
  }[];
}

const CONTENT: Record<string, PageContent> = {
  // ── 公司 ──
  about: {
    title: "关于我们",
    subtitle: "用 AI 驱动电商经营决策",
    sections: [
      {
        heading: "我们的使命",
        body: "京策云图（Datum Nebula）诞生于一个简单的信念：每一个电商商家都应该拥有专业级的数据分析能力。我们致力于通过 AI 技术，让经营数据不再冰冷难懂，而是成为每个商家手中可读、可用、可依赖的决策工具。",
      },
      {
        heading: "我们做什么",
        body: "京策云图是一个面向京东电商商家的 AI 赋能平台。上传店铺订单、广告投放、营销活动等经营数据后，AI 自动进行多维度分析，生成深度经营报告、月度工作计划，并提供 7×24 小时的智能经营咨询服务。",
      },
      {
        heading: "为什么选择我们",
        body: [
          "深耕电商场景：专注京东平台，理解商家真实经营痛点",
          "AI 驱动决策：不堆砌数据，而是给出可执行的洞察与建议",
          "安全可靠：数据加密传输与存储，保障商家经营信息安全",
          "持续进化：产品快速迭代，紧跟平台规则与市场变化",
        ],
      },
    ],
  },
  blog: {
    title: "博客文章",
    subtitle: "电商经营洞察与产品动态",
    sections: [
      {
        heading: "最新文章即将上线",
        body: "我们的内容团队正在准备一系列关于电商经营、数据分析、AI 应用和行业趋势的深度文章。敬请期待！",
      },
    ],
  },
  careers: {
    title: "加入我们",
    subtitle: "与优秀的人一起，做有意义的事",
    sections: [
      {
        heading: "我们正在寻找",
        body: "京策云图是一支充满激情的技术团队，我们相信 AI 能够真正改变电商经营的方式。如果你也对技术、产品和电商充满热情，欢迎加入我们。",
      },
      {
        heading: "开放职位",
        body: "目前暂无开放职位。请关注我们的更新，或发送简历至 hr@datanexus-agent.com，我们会在有合适机会时联系你。",
      },
    ],
  },
  brand: {
    title: "品牌资源",
    subtitle: "京策云图品牌素材与使用规范",
    sections: [
      {
        heading: "品牌标识",
        body: "京策云图品牌标识包含「京策云图」中文字标与「Datum Nebula」英文标识。使用时请保持标识完整性，不得修改颜色、比例或添加特效。"
      },
      {
        heading: "品牌色",
        body: "主色：#2563eb（品牌蓝），辅助色：#051e83（深蓝）、#6adfff（浅蓝）。请严格按照品牌色规范使用。",
      },
      {
        heading: "下载资源",
        body: "品牌资源包（含 Logo、图标、字体指引）可通过联系我们获取。未经授权，不得将品牌资产用于商业或衍生用途。",
      },
    ],
  },
  contact: {
    title: "联系我们",
    subtitle: "我们期待听到你的声音",
    sections: [
      {
        heading: "联系方式",
        body: [
          "商务合作：biz@datanexus-agent.com",
          "技术支持：support@datanexus-agent.com",
          "媒体咨询：media@datanexus-agent.com",
        ],
      },
      {
        heading: "办公地址",
        body: "中国 · 北京市",
      },
      {
        heading: "响应时间",
        body: "工作日 9:00 - 18:00，我们会在 24 小时内回复。紧急问题请在邮件标题标注「紧急」。",
      },
    ],
  },

  // ── 产品 ──
  // changelog 页由 ChangelogView 组件渲染真实发布记录（见下方 InfoPage 分支）
  roadmap: {
    title: "产品路线图",
    subtitle: "我们所构建的未来",
    sections: [
      {
        heading: "近期计划（1-3 个月）",
        body: [
          "移动端适配优化",
          "报告自定义模板功能",
          "数据对比分析增强（多时间段对比）",
          "更多京东数据维度接入",
        ],
      },
      {
        heading: "中期计划（3-6 个月）",
        body: [
          "AI 知识库自定义训练",
          "竞品分析功能",
          "API 接口开放",
          "团队协作功能",
        ],
      },
      {
        heading: "长期愿景",
        body: "构建电商经营 AI 操作系统，让每一个经营决策都有 AI 的参谋。从数据分析到策略执行，全链路智能化。",
      },
    ],
  },
  status: {
    title: "系统状态",
    subtitle: "实时服务状态监控",
    sections: [
      {
        heading: "当前状态",
        body: "✅ 所有系统运行正常。",
      },
      {
        heading: "服务组件",
        body: [
          "AI 分析引擎：运行中",
          "数据解析服务：运行中",
          "AI 助手对话：运行中",
          "用户认证系统：运行中",
          "文件上传服务：运行中",
        ],
      },
      {
        heading: "历史事件",
        body: "近 30 天无重大故障记录。如需查看完整历史，请联系技术支持。",
      },
    ],
  },

  // ── 应用场景 ──
  "analysis-report": {
    title: "AI 经营分析",
    subtitle: "上传数据，秒出深度报告",
    sections: [
      {
        heading: "功能概述",
        body: "将京东店铺订单、广告投放、营销活动等数据上传后，AI 自动进行多维度分析，生成包含趋势洞察、异常预警和优化建议的专业经营报告。",
      },
      {
        heading: "核心能力",
        body: [
          "多维度数据分析：GMV 趋势、转化漏斗、商品结构、SKU 表现",
          "智能异常检测：自动识别销量异常波动、库存积压等风险",
          "优化建议生成：基于数据分析给出可执行的改进方案",
          "一键导出：支持 Excel、PDF 格式导出，方便分享与存档",
          "历史对比：支持多时间段对比分析，追踪经营变化趋势",
        ],
      },
      {
        heading: "适用场景",
        body: "月度/周度经营复盘、大促活动效果分析、新品上市表现评估、经营异常排查。",
      },
    ],
  },
  "monthly-plan": {
    title: "月度经营计划",
    subtitle: "AI 帮你制定可执行的经营计划",
    sections: [
      {
        heading: "功能概述",
        body: "基于历史经营数据与当前市场状况，AI 自动编排下月经营工作计划，拆解为具体任务节点、目标指标和行动项，让模糊的经营目标转化为清晰的路线图。",
      },
      {
        heading: "核心能力",
        body: [
          "自动计划生成：基于数据智能推荐本月重点工作",
          "任务节点拆解：将大目标分解为每周/每日可执行步骤",
          "目标指标设定：智能推荐合理的 GMV、ROI、转化率目标",
          "进度跟踪：支持任务完成状态标记与进度看板",
          "历史复盘：对比计划与实际执行情况，持续优化",
        ],
      },
      {
        heading: "适用场景",
        body: "月初经营计划制定、大促备战方案、季度经营目标拆解、团队任务分配与跟踪。",
      },
    ],
  },
  assistant: {
    title: "AI 智能助手",
    subtitle: "7×24 小时在线的经营顾问",
    sections: [
      {
        heading: "功能概述",
        body: "基于你的店铺数据与行业知识库，AI 助手可以实时回答经营问题。从选品策略到定价建议、从库存优化到推广方案，像有一位专属经营顾问随时待命。",
      },
      {
        heading: "核心能力",
        body: [
          "实时对话：自然语言交互，想问就问",
          "数据驱动：回答基于你的实际店铺数据，非通用建议",
          "多领域覆盖：选品、定价、库存、推广、活动策划",
          "知识沉淀：对话历史可回溯，重要建议可收藏",
          "行业洞察：结合行业趋势与竞品动态提供建议",
        ],
      },
      {
        heading: "适用场景",
        body: "日常经营疑问解答、选品决策辅助、促销策略咨询、库存管理建议、经营数据解读。",
      },
    ],
  },
  "data-import": {
    title: "运营数据入库",
    subtitle: "告别手工录入，智能识别精准入库",
    sections: [
      {
        heading: "功能概述",
        body: "支持 Excel、CSV、PDF、图片等多种格式上传。AI 智能解析识别数据结构和字段含义，用户确认后精准入库，告别手工录入的繁琐与错误。",
      },
      {
        heading: "核心能力",
        body: [
          "多格式兼容：支持 Excel、CSV、PDF、图片等常见格式",
          "智能字段映射：自动识别表头与数据类型，减少手动配置",
          "数据校验：入库前自动检查数据完整性与合理性",
          "用户确认机制：解析结果需用户确认后入库，保障数据准确",
          "增量更新：支持追加新数据，自动去重合并",
        ],
      },
      {
        heading: "适用场景",
        body: "京东店铺订单数据导入、广告投放报表入库、营销活动数据整理、商品销售明细管理。",
      },
    ],
  },
  knowledge: {
    title: "AI 知识库",
    subtitle: "沉淀行业经验，构建经营大脑",
    sections: [
      {
        heading: "功能概述",
        body: "将行业经营知识、历史分析报告和最佳实践沉淀为专属知识库。AI 助手基于知识库提供更精准的建议，让每一次分析都比上一次更聪明。",
      },
      {
        heading: "核心能力",
        body: [
          "知识沉淀：历史报告、分析结论自动归入知识库",
          "行业学习：持续学习电商行业的最新趋势与玩法",
          "个性化推荐：基于你的经营特点推荐最相关的策略",
          "知识检索：快速查找历史分析结论和经营洞察",
          "智能关联：自动关联相关知识点，形成完整的分析链条",
        ],
      },
      {
        heading: "适用场景",
        body: "经营经验沉淀与复用、行业最佳实践学习、策略制定参考、新人培训素材。",
      },
    ],
  },

  // ── 法律 ──
  privacy: {
    title: "隐私政策",
    subtitle: "最后更新：2026 年 6 月",
    sections: [
      {
        heading: "信息收集",
        body: "我们收集的信息包括：注册账号时提供的手机号或邮箱；使用服务时上传的店铺经营数据（订单、广告、商品信息等）；设备信息（浏览器类型、操作系统等）用于优化服务体验。",
      },
      {
        heading: "信息使用",
        body: "我们使用收集的信息来：提供、维护和改进我们的服务；生成 AI 分析报告和经营建议；与你沟通产品更新和服务通知；保障平台安全和防范欺诈。",
      },
      {
        heading: "信息存储与安全",
        body: "你的数据存储在位于中国的安全服务器上。我们采用行业标准的加密技术保护数据传输和存储。未经你的明确授权，我们不会将你的经营数据用于除提供本服务之外的任何目的。",
      },
      {
        heading: "信息共享",
        body: "我们不会将你的个人信息或经营数据出售给第三方。仅在以下情况共享：获得你的明确同意；法律要求；与可信赖的服务提供商共享（如云存储服务），且他们受严格的保密协议约束。",
      },
      {
        heading: "你的权利",
        body: "你可以随时：查看和编辑你的账户信息；导出你的经营数据；删除你的账户和相关数据。如需行使这些权利，请联系 support@datanexus-agent.com。",
      },
    ],
  },
  terms: {
    title: "服务条款",
    subtitle: "最后更新：2026 年 6 月",
    sections: [
      {
        heading: "服务说明",
        body: "京策云图（Datum Nebula）是一个面向京东电商商家的 AI 赋能平台。我们提供 AI 分析报告生成、月度经营计划、AI 智能助手对话等服务。使用我们的服务即表示你同意本条款。",
      },
      {
        heading: "账户责任",
        body: "你需对账户下的所有活动负责，包括数据上传、报告生成和 AI 对话使用。请妥善保管你的登录凭据，如发现未经授权的使用，请立即通知我们。",
      },
      {
        heading: "服务使用规范",
        body: "你同意不会：上传违法或侵权的内容；试图干扰或破坏服务的正常运行；利用服务从事任何违法活动；未经授权访问他人的账户或数据。",
      },
      {
        heading: "知识产权",
        body: "京策云图的软件、界面设计、Logo 和品牌元素均受知识产权法保护。你上传的经营数据归你所有。我们生成的 AI 分析报告仅供你在经营中使用。",
      },
      {
        heading: "服务变更与终止",
        body: "我们保留根据需要修改或终止服务的权利，但会提前通知你。如你违反本条款，我们有权暂停或终止你的账户。你可以随时停止使用服务并删除账户。",
      },
      {
        heading: "免责声明",
        body: "我们的 AI 分析报告和建议基于你提供的数据生成，仅供参考。经营决策的最终责任由你自行承担。我们会尽最大努力保证服务的可用性和准确性，但不对因使用服务而产生的任何损失承担责任。",
      },
    ],
  },
  cookies: {
    title: "Cookie 政策",
    subtitle: "最后更新：2026 年 6 月",
    sections: [
      {
        heading: "什么是 Cookie",
        body: "Cookie 是网站在你访问时存储在设备上的小型文本文件。它们用于记住你的偏好、保持登录状态，以及帮助我们了解服务的使用情况。",
      },
      {
        heading: "我们使用的 Cookie",
        body: [
          "必要 Cookie：维持服务基本功能，如登录认证、安全防护。这些 Cookie 无法禁用。",
          "功能 Cookie：记住你的偏好设置，如语言、主题等。",
          "分析 Cookie：帮助我们了解服务的使用情况，以便持续优化体验。",
        ],
      },
      {
        heading: "管理 Cookie",
        body: "你可以在浏览器设置中管理或禁用 Cookie。请注意，禁用必要 Cookie 可能导致部分功能无法正常使用。",
      },
    ],
  },
  security: {
    title: "数据安全",
    subtitle: "你的数据安全是我们的首要任务",
    sections: [
      {
        heading: "安全措施",
        body: [
          "传输加密：所有数据传输均采用 TLS/SSL 加密",
          "存储加密：敏感数据在数据库中采用 AES-256 加密存储",
          "访问控制：严格的权限管理系统，最小化数据访问原则",
          "安全审计：定期进行安全漏洞扫描和渗透测试",
          "备份恢复：每日自动备份，支持快速数据恢复",
        ],
      },
      {
        heading: "合规认证",
        body: "我们严格遵守《中华人民共和国网络安全法》《数据安全法》和《个人信息保护法》的相关规定，保护用户的个人信息和经营数据安全。",
      },
      {
        heading: "安全事件响应",
        body: "如发生数据安全事件，我们将在 72 小时内通知受影响的用户，并采取必要措施控制影响范围。",
      },
      {
        heading: "安全建议",
        body: "建议你：使用强密码并定期更换；不要在公共网络环境下访问账户；开启双因素认证（如支持）；如发现可疑活动，立即联系 support@datanexus-agent.com。",
      },
    ],
  },
};

export default function InfoPage() {
  const { slug } = useParams<{ slug: string }>();
  const navigate = useNavigate();

  // 更新日志页：真实发布记录渲染（版本数据源 config/version.ts）
  if (slug === "changelog") {
    return (
      <div className="min-h-screen bg-background">
        <div className="sticky top-0 z-40 bg-white/80 backdrop-blur-md border-b border-border">
          <div className="max-w-4xl mx-auto px-6 h-14 flex items-center gap-4">
            <button
              onClick={() => navigate("/")}
              className="flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground transition-colors"
            >
              <ArrowLeftIcon className="w-4 h-4" />
              返回首页
            </button>
            <span className="text-border">/</span>
            <span className="text-sm font-medium text-foreground truncate">更新日志</span>
          </div>
        </div>
        <main className="max-w-4xl mx-auto px-6 py-16">
          <div className="mb-12">
            <h1 className="font-display text-4xl font-extrabold text-foreground leading-tight mb-3">
              更新日志
            </h1>
            <p className="text-lg text-muted-foreground">记录每一次进化 · 与 Git 发布标签一一对应</p>
          </div>
          <ChangelogView />
        </main>
        <FooterSection />
      </div>
    );
  }

  const page = slug ? CONTENT[slug] : undefined;

  if (!page) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="text-center">
          <h1 className="text-2xl font-bold text-foreground mb-4">页面未找到</h1>
          <button
            onClick={() => navigate("/")}
            className="text-brand hover:underline"
          >
            返回首页
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-background">
      {/* Top nav bar */}
      <div className="sticky top-0 z-40 bg-white/80 backdrop-blur-md border-b border-border">
        <div className="max-w-4xl mx-auto px-6 h-14 flex items-center gap-4">
          <button
            onClick={() => navigate("/")}
            className="flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground transition-colors"
          >
            <ArrowLeftIcon className="w-4 h-4" />
            返回首页
          </button>
          <span className="text-border">/</span>
          <span className="text-sm font-medium text-foreground truncate">
            {page.title}
          </span>
        </div>
      </div>

      {/* Content */}
      <main className="max-w-4xl mx-auto px-6 py-16">
        {/* Header */}
        <div className="mb-12">
          <h1 className="font-display text-4xl font-extrabold text-foreground leading-tight mb-3">
            {page.title}
          </h1>
          {page.subtitle && (
            <p className="text-lg text-muted-foreground">{page.subtitle}</p>
          )}
        </div>

        {/* Sections */}
        <div className="flex flex-col gap-10">
          {page.sections.map((section, i) => (
            <div key={i}>
              {section.heading && (
                <h2 className="text-xl font-bold text-foreground mb-3">
                  {section.heading}
                </h2>
              )}
              {Array.isArray(section.body) ? (
                <ul className="flex flex-col gap-2">
                  {section.body.map((item, j) => (
                    <li
                      key={j}
                      className="flex items-start gap-2.5 text-sm text-muted-foreground leading-relaxed"
                    >
                      <span className="w-1.5 h-1.5 rounded-full bg-brand mt-2 flex-shrink-0" />
                      {item}
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-sm text-muted-foreground leading-relaxed">
                  {section.body}
                </p>
              )}
            </div>
          ))}
        </div>
      </main>

      <FooterSection />
    </div>
  );
}
