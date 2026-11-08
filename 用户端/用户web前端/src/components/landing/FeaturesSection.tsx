import { FileBarChartIcon, DatabaseIcon, WorkflowIcon, BrainIcon, ArrowRightIcon } from "lucide-react";

const FEATURES = [
  {
    icon: FileBarChartIcon,
    color: "bg-blue-100 text-blue-600",
    badge: "最受欢迎",
    title: "AI 智能分析报告",
    desc: "上传京东店铺订单、广告、营销数据，AI 自动生成深度经营分析报告，涵盖 GMV 趋势、转化漏斗、商品结构、竞品对比等核心维度。",
    highlights: ["多维度数据分析", "一键生成报告", "可导出 Excel / PDF"],
  },
  {
    icon: DatabaseIcon,
    color: "bg-cyan-100 text-cyan-600",
    badge: "核心能力",
    title: "运营数据精简入库",
    desc: "支持 Excel、CSV、图片等多种格式上传，智能解析识别数据结构，用户确认后精准入库，告别手工录入的繁琐与错误。",
    highlights: ["多格式文件解析", "智能字段映射", "OCR 图片识别"],
  },
  {
    icon: WorkflowIcon,
    color: "bg-amber-100 text-amber-600",
    badge: "",
    title: "工作流与月度计划",
    desc: "基于上传数据自动编排月度经营工作计划，拆解为可执行的任务节点与行动项，让经营目标从口号变成落地计划。",
    highlights: ["月度计划自动生成", "任务节点拆解", "进度跟踪与提醒"],
  },
  {
    icon: BrainIcon,
    color: "bg-emerald-100 text-emerald-600",
    badge: "",
    title: "AI 知识库与助手",
    desc: "沉淀行业经营知识与历史分析样本，构建专属知识库。AI 助手基于你的店铺数据实时回答经营问题，提供精准决策建议。",
    highlights: ["行业知识积累", "实时经营咨询", "个性化推荐策略"],
  },
];

export default function FeaturesSection() {
  return (
    <section
      data-cmp="FeaturesSection"
      id="features"
      className="py-28 bg-white relative overflow-hidden"
    >
      {/* Subtle background */}
      <div className="absolute inset-0 bg-gradient-to-b from-muted/0 via-muted/30 to-muted/0 pointer-events-none" />

      <div className="relative max-w-6xl mx-auto px-6">
        {/* Header */}
        <div className="text-center mb-16">
          <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
            四大核心能力{" "}
            <span className="text-gradient">驱动经营增长</span>
          </h2>
          <p className="text-lg text-muted-foreground max-w-2xl mx-auto">
            从数据上传到 AI 分析、从月度计划到知识沉淀，
            京策云图为电商商家提供全链路智能经营解决方案。
          </p>
        </div>

        {/* Cards grid */}
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {FEATURES.map((f, i) => {
            const Icon = f.icon;
            return (
              <div
                key={f.title}
                className="relative flex flex-col gap-5 bg-white border border-border rounded-3xl p-8 shadow-card hover:shadow-glow hover:-translate-y-1 transition-all duration-300"
                style={{ animationDelay: `${i * 0.08}s` }}
              >
                {/* Badge */}
                <div className={`absolute top-5 right-5 ${f.badge ? "opacity-100" : "opacity-0"}`}>
                  <span className="px-2.5 py-1 rounded-full bg-brand/10 text-brand text-xs font-semibold">
                    {f.badge}
                  </span>
                </div>

                {/* Icon */}
                <div className={`w-12 h-12 rounded-2xl ${f.color} flex items-center justify-center`}>
                  <Icon className="w-6 h-6" />
                </div>

                {/* Content */}
                <div className="flex flex-col gap-2 flex-1">
                  <h3 className="text-xl font-bold text-foreground">{f.title}</h3>
                  <p className="text-sm text-muted-foreground leading-relaxed">{f.desc}</p>
                </div>

                {/* Highlights */}
                <ul className="flex flex-col gap-1.5">
                  {f.highlights.map((h) => (
                    <li key={h} className="flex items-center gap-2 text-sm text-foreground/80">
                      <span className="w-1.5 h-1.5 rounded-full bg-brand flex-shrink-0" />
                      {h}
                    </li>
                  ))}
                </ul>

                {/* CTA */}
                <button className="flex items-center gap-1.5 text-sm font-semibold text-brand hover:gap-2.5 transition-all group">
                  了解更多 <ArrowRightIcon className="w-4 h-4 group-hover:translate-x-0.5 transition-transform" />
                </button>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
