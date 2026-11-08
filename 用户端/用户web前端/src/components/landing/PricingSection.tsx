import { CheckIcon } from "lucide-react";
import { useState } from "react";

type PlanColor = "blue" | "purple" | "amber";

const PLANS = [
  {
    name: "Pro版",
    desc: "适合成长型商家入门 AI 经营分析。",
    color: "blue" as PlanColor,
    badge: "",
    features: [
      "每月 100 次 AI 分析报告",
      "基础数据上传与解析",
      "3 个店铺绑定",
      "标准报告模板",
      "AI 助手实时咨询",
      "数据导出（CSV）",
    ],
    dimmed: ["月度经营计划", "API 接口", "专属客户经理"],
  },
  {
    name: "Max版",
    desc: "为进阶商家提供全功能 AI 经营赋能。",
    color: "purple" as PlanColor,
    badge: "最受欢迎",
    features: [
      "每月 500 次 AI 分析报告",
      "全部 4 大核心功能",
      "10 个店铺绑定",
      "月度经营计划生成",
      "AI 助手实时咨询",
      "优先邮件支持",
      "高级报告模板",
      "数据导出（Excel / PDF）",
    ],
    dimmed: ["API 接口", "专属客户经理"],
  },
  {
    name: "Ultra版",
    desc: "为大型商家与多店铺团队提供定制方案。",
    color: "amber" as PlanColor,
    badge: "",
    features: [
      "无限次 AI 分析报告",
      "包含 Max 版全部功能",
      "无限店铺绑定",
      "专属知识库训练",
      "完整 API 接口",
      "高级数据分析",
      "团队协作功能",
      "专属客户经理",
    ],
    dimmed: [],
  },
];

const COLOR_STYLES: Record<PlanColor, { gradient: string; border: string; shadow: string; badge: string; checkBg: string; checkIcon: string; text: string; muted: string; divider: string; dimBg: string }> = {
  blue: {
    gradient: "bg-gradient-to-br from-blue-600 via-indigo-600 to-blue-500",
    border: "border-blue-400/50",
    shadow: "shadow-[0_8px_40px_rgba(59,130,246,0.45)]",
    badge: "bg-gradient-to-r from-blue-400 to-cyan-400 text-white",
    checkBg: "bg-white/25",
    checkIcon: "text-white",
    text: "text-white",
    muted: "text-white/80",
    divider: "bg-white/20",
    dimBg: "bg-white/10",
  },
  purple: {
    gradient: "bg-gradient-to-br from-indigo-600 via-purple-600 to-pink-500",
    border: "border-indigo-400/50",
    shadow: "shadow-[0_8px_40px_rgba(99,102,241,0.45)]",
    badge: "bg-gradient-to-r from-amber-400 to-orange-400 text-white",
    checkBg: "bg-white/25",
    checkIcon: "text-white",
    text: "text-white",
    muted: "text-white/80",
    divider: "bg-white/20",
    dimBg: "bg-white/10",
  },
  amber: {
    gradient: "bg-gradient-to-br from-amber-500 via-orange-500 to-yellow-400",
    border: "border-amber-400/50",
    shadow: "shadow-[0_8px_40px_rgba(245,158,11,0.45)]",
    badge: "bg-gradient-to-r from-orange-400 to-red-400 text-white",
    checkBg: "bg-white/25",
    checkIcon: "text-white",
    text: "text-white",
    muted: "text-white/90",
    divider: "bg-white/20",
    dimBg: "bg-white/10",
  },
};

const COLOR_ACCENT: Record<PlanColor, string> = {
  blue: "text-blue-500",
  purple: "text-indigo-500",
  amber: "text-amber-500",
};

const COLOR_ACCENT_LIGHT: Record<PlanColor, string> = {
  blue: "bg-blue-500/10",
  purple: "bg-indigo-500/10",
  amber: "bg-amber-500/10",
};

export default function PricingSection() {
  const [focused, setFocused] = useState<string | null>(null);

  return (
    <section
      data-cmp="PricingSection"
      id="pricing"
      className="py-28 bg-white relative overflow-hidden"
    >
      {/* Orbs */}
      <div className="absolute top-10 right-10 w-64 h-64 rounded-full bg-brand/5 blur-3xl pointer-events-none" />
      <div className="absolute bottom-10 left-10 w-64 h-64 rounded-full bg-cyan-200/20 blur-3xl pointer-events-none" />

      <div className="relative max-w-6xl mx-auto px-6">
        {/* Header */}
        <div className="text-center mb-16">
          <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
            选择适合你的{" "}
            <span className="text-gradient">经营方案</span>
          </h2>
          <p className="text-lg text-muted-foreground max-w-xl mx-auto">
            AI 驱动决策，数据洞察增长。从数据到行动，
            让每一次分析都创造价值。
          </p>
        </div>

        {/* Pricing cards */}
        <div className="flex flex-col md:flex-row items-stretch justify-center gap-6">
          {PLANS.map((plan) => {
            const isFocused = focused === plan.name;
            const cs = COLOR_STYLES[plan.color];
            return (
            <div
              key={plan.name}
              onMouseEnter={() => setFocused(plan.name)}
              onMouseLeave={() => setFocused(null)}
              className={`relative flex flex-col rounded-3xl p-8 border transition-all duration-300 w-full md:w-[calc(33.33%-16px)] max-w-sm mx-auto cursor-pointer
                ${isFocused
                  ? `${cs.gradient} ${cs.border} text-white ${cs.shadow}`
                  : "bg-white border-border shadow-card hover:shadow-[0_4px_20px_rgba(0,0,0,0.08)] hover:-translate-y-1"
                }`}
            >
              {/* Popular badge */}
              <div className={`absolute -top-3.5 left-1/2 -translate-x-1/2 ${plan.badge ? "opacity-100" : "opacity-0"}`}>
                <span className={`px-4 py-1 rounded-full text-xs font-bold whitespace-nowrap shadow-lg ${isFocused ? cs.badge : "bg-foreground text-background"}`}>
                  {plan.badge}
                </span>
              </div>

              {/* Plan name - 醒目标题 */}
              <div className="mb-6">
                <div className={`inline-flex items-center gap-2 px-3 py-1.5 rounded-full text-xs font-medium mb-3 ${isFocused ? "bg-white/20 text-white/90" : `${COLOR_ACCENT_LIGHT[plan.color]} ${COLOR_ACCENT[plan.color]}`}`}>
                  {plan.name}
                </div>
                <h3 className={`text-2xl font-bold leading-tight ${isFocused ? "text-white" : "text-foreground"}`}>
                  {plan.name}
                </h3>
              </div>

              <p className={`text-sm mb-6 leading-relaxed ${isFocused ? cs.muted : "text-muted-foreground"}`}>
                {plan.desc}
              </p>

              {/* 分隔线 */}
              <div className={`h-px mb-6 ${isFocused ? cs.divider : "bg-border"}`} />

              <div className="flex flex-col gap-2.5 flex-1">
                {plan.features.map((f) => (
                  <div key={f} className="flex items-start gap-2.5">
                    <div className={`w-5 h-5 rounded-full flex items-center justify-center flex-shrink-0 mt-0.5 ${isFocused ? cs.checkBg : "bg-secondary"}`}>
                      <CheckIcon className={`w-3 h-3 ${isFocused ? cs.checkIcon : COLOR_ACCENT[plan.color]}`} />
                    </div>
                    <span className={`text-sm ${isFocused ? cs.text : "text-foreground"}`}>{f}</span>
                  </div>
                ))}
                {plan.dimmed.map((f) => (
                  <div key={f} className="flex items-start gap-2.5 opacity-40">
                    <div className={`w-5 h-5 rounded-full flex items-center justify-center flex-shrink-0 mt-0.5 ${isFocused ? cs.dimBg : "bg-muted"}`}>
                      <span className={`text-xs font-bold ${isFocused ? "text-white/60" : "text-muted-foreground"}`}>—</span>
                    </div>
                    <span className="text-sm text-muted-foreground line-through">{f}</span>
                  </div>
                ))}
              </div>
            </div>
          )})}
        </div>

      </div>
    </section>
  );
}
