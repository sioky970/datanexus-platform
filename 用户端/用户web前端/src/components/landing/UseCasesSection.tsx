import { BarChart3Icon, CalendarCheckIcon, MessageSquareIcon } from "lucide-react";

const USE_CASES = [
  {
    icon: BarChart3Icon,
    color: "text-blue-500",
    bg: "bg-blue-50",
    label: "经营数据分析",
    title: "上传数据，秒出深度报告",
    desc: "将京东店铺订单、广告投放、营销活动等数据上传后，AI 自动进行多维度分析，生成包含趋势洞察、异常预警、优化建议的专业经营报告，节省 80% 人工分析时间。",
    mockTitle: "6 月经营分析报告",
    mockBody: "GMV ¥186,500，环比增长 18.3%。订单转化率 3.7%，高于行业均值。爆款 SKU「夏季冰丝凉席」贡献 42% GMV。建议：① 增加该 SKU 备货 30%；② 优化 3 个低转化品类的详情页；③ 广告预算向搜索广告倾斜...",
    tags: ["订单分析", "广告 ROI", "商品结构"],
  },
  {
    icon: CalendarCheckIcon,
    color: "text-cyan-600",
    bg: "bg-cyan-50",
    label: "月度经营计划",
    title: "AI 生成可执行的经营计划",
    desc: "基于历史数据与当前经营状况，AI 自动编排下月经营工作计划，拆解为具体任务节点、目标指标和行动项，让经营目标从模糊方向变成清晰可执行的路线图。",
    mockTitle: "7 月经营工作计划",
    mockBody: "目标：GMV ¥210,000，ROI ≥2.5。重点任务：① 7/1-7/15 主推 3 款夏季新品；② 7/10 前完成滞销品清仓；③ 7/15 会员日活动提升复购率至 25%；④ 7/20 广告结构优化复盘；⑤ 7/25 下月计划预排...",
    tags: ["自动计划", "任务拆解", "进度跟踪"],
  },
  {
    icon: MessageSquareIcon,
    color: "text-amber-600",
    bg: "bg-amber-50",
    label: "智能助手咨询",
    title: "随时问，AI 实时答",
    desc: "基于你的店铺数据与行业知识库，AI 助手可以实时回答经营问题。从选品策略到定价建议、从库存优化到推广方案，像有一位 7×24 在线的经营顾问。",
    mockTitle: "商家咨询对话",
    mockBody: "商家：「这个月要不要参加京东秒杀活动？」\nAI：根据你的店铺数据，当前库存周转天数偏高（68 天），参加秒杀可有效清理库存。建议选择 5 个滞销 SKU 参加限时秒杀，预计可回收资金 ¥12,000，同时带动店铺流量增长 15%...",
    tags: ["实时咨询", "选品建议", "库存优化"],
  },
];

export default function UseCasesSection() {
  return (
    <section
      data-cmp="UseCasesSection"
      id="use-cases"
      className="py-28 bg-muted/40 relative overflow-hidden"
    >
      <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-brand/20 to-transparent" />
      <div className="absolute bottom-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-brand/20 to-transparent" />

      <div className="max-w-6xl mx-auto px-6">
        {/* Header */}
        <div className="text-center mb-16">
          <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
            覆盖电商经营{" "}
            <span className="text-gradient">全链路场景</span>
          </h2>
          <p className="text-lg text-muted-foreground max-w-2xl mx-auto">
            无论是数据分析、计划制定还是实时咨询，
            京策云图都能为京东商家提供精准的 AI 经营支持。
          </p>
        </div>

        {/* Cases */}
        <div className="flex flex-col gap-12">
          {USE_CASES.map((uc, i) => {
            const Icon = uc.icon;
            const isEven = i % 2 === 0;
            return (
              <div
                key={uc.label}
                className={`flex flex-col md:flex-row items-center gap-10 ${!isEven ? "md:flex-row-reverse" : ""}`}
              >
                {/* Text side */}
                <div className="flex-1 flex flex-col gap-5">
                  <div className={`inline-flex items-center gap-2 px-3 py-1.5 rounded-full ${uc.bg} self-start`}>
                    <Icon className={`w-4 h-4 ${uc.color}`} />
                    <span className={`text-sm font-semibold ${uc.color}`}>{uc.label}</span>
                  </div>
                  <h3 className="font-display text-3xl font-bold text-foreground leading-snug">
                    {uc.title}
                  </h3>
                  <p className="text-base text-muted-foreground leading-relaxed">{uc.desc}</p>
                  <div className="flex flex-wrap gap-2">
                    {uc.tags.map((t) => (
                      <span
                        key={t}
                        className="px-3 py-1 rounded-full bg-secondary text-brand-dark text-xs font-medium border border-brand/15"
                      >
                        {t}
                      </span>
                    ))}
                  </div>
                </div>

                {/* Mock card side */}
                <div className="flex-1 w-full max-w-md float-anim-delay">
                  <div className="bg-white border border-border rounded-3xl p-6 shadow-card">
                    <div className="flex items-center gap-2 mb-4">
                      <div className={`w-8 h-8 rounded-xl ${uc.bg} flex items-center justify-center`}>
                        <Icon className={`w-4 h-4 ${uc.color}`} />
                      </div>
                      <span className="text-sm font-semibold text-muted-foreground">京策云图 AI 输出</span>
                      <span className="ml-auto px-2 py-0.5 rounded-full bg-green-100 text-green-700 text-xs font-medium">
                        ✓ 已生成
                      </span>
                    </div>
                    <h4 className="text-base font-bold text-foreground mb-2">{uc.mockTitle}</h4>
                    <p className="text-sm text-muted-foreground leading-relaxed whitespace-pre-line">{uc.mockBody}</p>
                    <div className="mt-4 flex items-center gap-3">
                      {["复制", "编辑", "导出"].map((a) => (
                        <button
                          key={a}
                          className="px-3 py-1.5 rounded-lg bg-muted border border-border text-xs font-medium text-muted-foreground hover:border-brand hover:text-brand transition-all"
                        >
                          {a}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
