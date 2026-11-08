import { StarIcon, Quote } from "lucide-react";

const TESTIMONIALS = [
  {
    name: "王明",
    role: "京东家电专营店 · 运营负责人",
    avatar: "王",
    avatarBg: "bg-blue-100 text-blue-600",
    rating: 5,
    quote: "以前每月做经营分析要花 2-3 天整理数据，写报告，现在上传数据后几分钟就出报告了。AI 分析出的滞销品预警帮我们及时清仓，减少了近 3 万的库存积压。",
    highlight: "节省 80% 分析时间",
    metric: "80%",
    metricLabel: "时间节省",
    accentColor: "blue",
  },
  {
    name: "李晓琳",
    role: "母婴品类 · 多店铺运营总监",
    avatar: "李",
    avatarBg: "bg-purple-100 text-purple-600",
    rating: 5,
    quote: "月度经营计划功能太实用了。AI 根据历史数据自动拆解目标和任务节点，团队直接按计划执行。上线 3 个月，店铺整体 ROI 从 1.8 提升到了 2.6。",
    highlight: "ROI 提升 44%",
    metric: "44%",
    metricLabel: "ROI 增长",
    accentColor: "purple",
  },
  {
    name: "张伟",
    role: "京东服饰旗舰店 · 创始人",
    avatar: "张",
    avatarBg: "bg-amber-100 text-amber-600",
    rating: 5,
    quote: "AI 助手就像请了一个 7×24 在线经营顾问。遇到选品、定价、促销等问题随时问，回答都基于我们自己的店铺数据，比通用建议靠谱多了。",
    highlight: "复购率提升 12%",
    metric: "12%",
    metricLabel: "复购提升",
    accentColor: "amber",
  },
];

const ACCENT_CLASSES: Record<string, { bg: string; text: string; border: string; gradient: string; metric: string }> = {
  blue: {
    bg: "bg-blue-50",
    text: "text-blue-600",
    border: "border-blue-200",
    gradient: "from-blue-500 to-cyan-500",
    metric: "text-blue-600",
  },
  purple: {
    bg: "bg-purple-50",
    text: "text-purple-600",
    border: "border-purple-200",
    gradient: "from-purple-500 to-pink-500",
    metric: "text-purple-600",
  },
  amber: {
    bg: "bg-amber-50",
    text: "text-amber-600",
    border: "border-amber-200",
    gradient: "from-amber-500 to-orange-500",
    metric: "text-amber-600",
  },
};

export default function TestimonialsSection() {
  return (
    <section
      data-cmp="TestimonialsSection"
      id="testimonials"
      className="py-28 bg-gradient-to-b from-slate-50 to-white relative overflow-hidden"
    >
      {/* Background decoration */}
      <div className="absolute inset-0 overflow-hidden">
        <div className="absolute top-20 left-10 w-72 h-72 bg-indigo-100/50 rounded-full blur-3xl" />
        <div className="absolute bottom-20 right-10 w-96 h-96 bg-purple-100/50 rounded-full blur-3xl" />
      </div>

      <div className="relative max-w-6xl mx-auto px-6">
        {/* Header */}
        <div className="text-center mb-16">
          <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
            他们都在用数据驱动
            <br />
            <span className="bg-gradient-to-r from-indigo-600 via-purple-600 to-pink-600 bg-clip-text text-transparent">
              增长
            </span>
          </h2>
          <p className="text-lg text-muted-foreground max-w-xl mx-auto">
            来自不同品类、不同规模商家的真实使用体验，看看京策云图如何帮助他们实现经营突破。
          </p>
        </div>

        {/* Testimonial cards */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-6 mb-16">
          {TESTIMONIALS.map((t) => {
            const accent = ACCENT_CLASSES[t.accentColor];
            return (
              <div
                key={t.name}
                className={`relative flex flex-col rounded-3xl p-6 border transition-all duration-300 hover:-translate-y-1 hover:shadow-xl ${accent.bg} ${accent.border}`}
              >
                {/* Quote icon */}
                <div className={`absolute -top-3 -right-3 w-10 h-10 rounded-xl bg-gradient-to-br ${accent.gradient} flex items-center justify-center shadow-lg`}>
                  <Quote className="w-5 h-5 text-white" />
                </div>

                {/* Stars */}
                <div className="flex items-center gap-1 mb-4">
                  {Array.from({ length: t.rating }).map((_, j) => (
                    <StarIcon key={j} className="w-4 h-4 text-amber-400 fill-amber-400" />
                  ))}
                </div>

                {/* Quote */}
                <blockquote className="text-[17.5px] text-slate-700 leading-relaxed flex-1 mb-5">
                  &ldquo;{t.quote}&rdquo;
                </blockquote>

                {/* Metric highlight */}
                <div className="flex items-center gap-3 mb-5 p-3 rounded-xl bg-white/80 border border-slate-200/50">
                  <div className={`text-2xl font-black ${accent.metric}`}>{t.metric}</div>
                  <div className="text-xs text-slate-500 leading-tight">
                    <div>{t.metricLabel}</div>
                    <div className="font-medium text-slate-600">{t.highlight}</div>
                  </div>
                </div>

                {/* Author */}
                <div className="flex items-center gap-3 pt-4 border-t border-slate-200/50">
                  <div className={`w-11 h-11 rounded-full ${t.avatarBg} flex items-center justify-center font-bold text-base flex-shrink-0`}>
                    {t.avatar}
                  </div>
                  <div>
                    <p className="text-sm font-semibold text-slate-800">{t.name}</p>
                    <p className="text-xs text-slate-500">{t.role}</p>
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
