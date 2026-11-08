import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { ArrowRightIcon, SparklesIcon, CheckIcon, Download } from "lucide-react";

const TYPING_LINES = [
  "上传京东店铺 6 月订单数据，生成经营分析报告...",
  "根据上月广告投放数据，优化本月推广预算分配...",
  "分析店铺商品结构，识别滞销品并给出清仓建议...",
  "生成 7 月经营工作计划，包含重点目标和行动项...",
];

const AI_RESPONSES = [
  "本月店铺 GMV 同比增长 18.3%，其中爆款 SKU 贡献占比 42%。订单转化率 3.7%，高于行业均值。建议重点关注复购率下降的 3 个品类，并加大对高客单价商品的推广投入...",
  "上月广告总花费 ¥12,580，ROI 2.3。京准通搜索广告贡献最大，ROI 达 3.1；信息流广告 ROI 仅 1.4，建议削减 30% 预算并转移到搜索广告。预计优化后整体 ROI 可提升至 2.8...",
  "识别到 8 个滞销 SKU，库存周转天数超过 90 天。建议对 3 个高价值商品启动限时折扣清仓，预计回收资金 ¥8,500；其余 5 个低价值商品建议打包套餐促销，减少仓储成本...",
  "7 月经营计划已生成：① 主推 3 款夏季新品，目标 GMV ¥85,000；② 优化广告结构，ROI 目标 ≥2.5；③ 清理滞销库存，释放仓储空间；④ 策划会员日活动，提升复购率至 25%...",
];

export default function HeroSection() {
  const navigate = useNavigate();
  const [lineIndex, setLineIndex] = useState(0);
  const [displayed, setDisplayed] = useState("");
  const [phase, setPhase] = useState<"typing-input" | "pause" | "typing-response" | "hold">("typing-input");
  const [charIdx, setCharIdx] = useState(0);

  useEffect(() => {
    let timeout: ReturnType<typeof setTimeout>;

    if (phase === "typing-input") {
      const target = TYPING_LINES[lineIndex];
      if (charIdx < target.length) {
        timeout = setTimeout(() => {
          setDisplayed(target.slice(0, charIdx + 1));
          setCharIdx((c) => c + 1);
        }, 28);
      } else {
        timeout = setTimeout(() => {
          setPhase("pause");
          setCharIdx(0);
        }, 600);
      }
    } else if (phase === "pause") {
      timeout = setTimeout(() => {
        setDisplayed("");
        setPhase("typing-response");
      }, 400);
    } else if (phase === "typing-response") {
      const target = AI_RESPONSES[lineIndex];
      if (charIdx < target.length) {
        timeout = setTimeout(() => {
          setDisplayed(target.slice(0, charIdx + 1));
          setCharIdx((c) => c + 1);
        }, 18);
      } else {
        timeout = setTimeout(() => {
          setPhase("hold");
        }, 2200);
      }
    } else if (phase === "hold") {
      timeout = setTimeout(() => {
        setDisplayed("");
        setCharIdx(0);
        setLineIndex((i) => (i + 1) % TYPING_LINES.length);
        setPhase("typing-input");
      }, 500);
    }

    return () => clearTimeout(timeout);
  }, [phase, charIdx, lineIndex]);

  return (
    <section
      data-cmp="HeroSection"
      className="relative min-h-screen flex items-center justify-center pt-24 pb-16 overflow-hidden bg-hero-gradient"
    >
      {/* Background orbs */}
      <div className="absolute top-20 left-1/4 w-80 h-80 rounded-full bg-brand-light/20 blur-3xl orb-pulse pointer-events-none" />
      <div className="absolute bottom-20 right-1/4 w-96 h-96 rounded-full bg-cyan-200/30 blur-3xl orb-pulse pointer-events-none" style={{ animationDelay: "2s" }} />
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] rounded-full bg-brand/5 blur-3xl pointer-events-none" />

      <div className="relative max-w-6xl mx-auto px-6 flex flex-col items-center text-center gap-8">
        {/* Headline */}
        <h1 className="fade-in-up fade-in-up-delay-1 font-display text-5xl sm:text-6xl md:text-7xl font-extrabold leading-tight tracking-tight max-w-4xl">
          数据驱动经营{" "}
          <span className="shimmer-animate">AI 赋能增长</span>
          <br />
          让每一个决策更高效
        </h1>

        {/* Subheadline */}
        <p className="fade-in-up fade-in-up-delay-2 text-lg md:text-xl text-muted-foreground max-w-2xl leading-relaxed">
          京策云图 Datum Nebula 是你的电商经营智能伙伴 —— 上传店铺数据，
          AI 自动生成分析报告、月度经营计划，并提供实时经营咨询，让数据真正驱动增长。
        </p>

        {/* CTA Row */}
        <div className="fade-in-up fade-in-up-delay-3 flex flex-col sm:flex-row items-center gap-4">
          <button
            onClick={() => navigate("/login")}
            className="group px-8 py-4 rounded-2xl bg-brand-gradient text-white font-semibold text-base shadow-glow hover:opacity-90 active:scale-95 transition-all flex items-center gap-2"
          >
            立即开始使用
            <ArrowRightIcon className="w-4 h-4 group-hover:translate-x-1 transition-transform" />
          </button>
          <button
            onClick={() => navigate("/download")}
            className="px-8 py-4 rounded-2xl border-2 border-brand/30 bg-brand/5 text-brand font-semibold text-base hover:border-brand hover:bg-brand/10 transition-all flex items-center gap-2"
          >
            <Download className="w-4 h-4" />
            下载桌面客户端
          </button>
          <button
            onClick={() => document.getElementById("features")?.scrollIntoView({ behavior: "smooth" })}
            className="px-8 py-4 rounded-2xl border-2 border-border bg-white text-foreground font-semibold text-base hover:border-brand hover:text-brand transition-all"
          >
            了解核心功能
          </button>
        </div>

        {/* Trust row */}
        <div className="fade-in-up fade-in-up-delay-4 flex flex-col sm:flex-row items-center gap-4 text-sm text-muted-foreground">
          {["数据安全合规", "智能分析引擎", "专业经营支持"].map((t) => (
            <span key={t} className="flex items-center gap-1.5">
              <CheckIcon className="w-4 h-4 text-brand" />
              {t}
            </span>
          ))}
        </div>

        {/* AI Analysis Mockup Card */}
        <div className="w-full max-w-3xl mt-4 float-anim">
          <div className="relative rounded-3xl bg-white border border-border shadow-card overflow-hidden">
            {/* Window chrome */}
            <div className="flex items-center gap-2 px-5 py-4 border-b border-border bg-muted/40">
              <span className="w-3 h-3 rounded-full bg-red-400" />
              <span className="w-3 h-3 rounded-full bg-yellow-400" />
              <span className="w-3 h-3 rounded-full bg-green-400" />
              <span className="ml-4 text-xs font-medium text-muted-foreground">京策云图 · AI 经营分析助手</span>
              <span className="ml-auto px-2 py-0.5 rounded-md bg-brand/10 text-brand text-xs font-semibold">AI 分析中</span>
            </div>

            <div className="p-6 flex flex-col gap-4">
              {/* User prompt area */}
              <div className="rounded-2xl bg-muted/60 border border-border px-5 py-4 text-left min-h-[56px]">
                <p className="text-xs text-muted-foreground mb-1.5 font-medium">你的请求</p>
                <p className={`text-sm text-foreground font-medium leading-relaxed min-h-[20px] ${phase === "typing-input" ? "" : "opacity-50"}`}>
                  {phase === "typing-input" ? displayed : TYPING_LINES[lineIndex]}
                  {phase === "typing-input" && <span className="cursor-blink text-brand ml-0.5">|</span>}
                </p>
              </div>

              {/* AI response */}
              <div className="rounded-2xl bg-secondary/60 border border-brand/15 px-5 py-4 text-left min-h-[100px]">
                <div className="flex items-center gap-2 mb-2">
                  <span className="w-5 h-5 rounded-full bg-brand-gradient flex items-center justify-center">
                    <SparklesIcon className="w-3 h-3 text-white" />
                  </span>
                  <p className="text-xs text-brand font-semibold">京策云图 AI</p>
                  <span className={`ml-auto px-2 py-0.5 rounded-full text-xs font-medium ${phase === "typing-response" || phase === "hold" ? "bg-green-100 text-green-700" : "bg-muted text-muted-foreground"}`}>
                    {phase === "typing-response" ? "分析中…" : phase === "hold" ? "已完成" : "等待中"}
                  </span>
                </div>
                <p className="text-sm text-foreground leading-relaxed min-h-[60px]">
                  {(phase === "typing-response" || phase === "hold") && displayed}
                  {phase === "typing-response" && <span className="cursor-blink text-brand ml-0.5">|</span>}
                  {phase !== "typing-response" && phase !== "hold" && (
                    <span className="text-muted-foreground italic text-sm">AI 分析结果将显示在这里…</span>
                  )}
                </p>
              </div>

              {/* Action row */}
              <div className="flex items-center gap-3 flex-wrap">
                {["生成报告", "导出 Excel", "深度分析", "创建计划"].map((action) => (
                  <button
                    key={action}
                    className="px-3 py-1.5 rounded-lg bg-muted border border-border text-xs font-medium text-muted-foreground hover:border-brand hover:text-brand transition-all"
                  >
                    {action}
                  </button>
                ))}
              </div>
            </div>
          </div>
        </div>

        {/* Social proof numbers */}
        <div className="w-full max-w-2xl mt-8 flex flex-col sm:flex-row items-center justify-center gap-8">
          {[
            { value: "5,000+", label: "服务商家" },
            { value: "120万+", label: "分析报告生成" },
            { value: "4.9★", label: "用户评分" },
          ].map((stat) => (
            <div key={stat.label} className="text-center">
              <p className="text-3xl font-display font-extrabold text-gradient">{stat.value}</p>
              <p className="text-sm text-muted-foreground mt-0.5">{stat.label}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
