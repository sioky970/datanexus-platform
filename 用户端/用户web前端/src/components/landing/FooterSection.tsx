import { useNavigate } from "react-router-dom";
import { APP_VERSION } from "../../config/version";

const FOOTER_LINKS = [
  {
    title: "产品",
    links: [
      { label: "核心功能", to: "#features" },
      { label: "套餐价格", to: "#pricing" },
      { label: "更新日志", to: "/page/changelog" },
      { label: "产品路线图", to: "/page/roadmap" },
      { label: "系统状态", to: "/page/status" },
    ],
  },
  {
    title: "应用场景",
    links: [
      { label: "经营分析", to: "/page/analysis-report" },
      { label: "月度计划", to: "/page/monthly-plan" },
      { label: "智能助手", to: "/page/assistant" },
      { label: "数据入库", to: "/page/data-import" },
      { label: "知识库", to: "/page/knowledge" },
    ],
  },
  {
    title: "公司",
    links: [
      { label: "关于我们", to: "/page/about" },
      { label: "博客文章", to: "/page/blog" },
      { label: "加入我们", to: "/page/careers" },
      { label: "品牌资源", to: "/page/brand" },
      { label: "联系我们", to: "/page/contact" },
    ],
  },
  {
    title: "法律",
    links: [
      { label: "隐私政策", to: "/page/privacy" },
      { label: "服务条款", to: "/page/terms" },
      { label: "Cookie 政策", to: "/page/cookies" },
      { label: "数据安全", to: "/page/security" },
    ],
  },
];

const BOTTOM_LINKS = [
  { label: "隐私", to: "/page/privacy" },
  { label: "条款", to: "/page/terms" },
  { label: "Cookie", to: "/page/cookies" },
];

export default function FooterSection() {
  const navigate = useNavigate();

  return (
    <footer data-cmp="FooterSection" className="relative bg-foreground text-background overflow-hidden">
      {/* CTA Banner */}
      <div className="relative py-20 bg-brand-gradient overflow-hidden">
        <div className="absolute inset-0 bg-black/10" />
        <div className="absolute -top-20 -right-20 w-64 h-64 rounded-full bg-white/10 blur-3xl pointer-events-none" />
        <div className="absolute -bottom-20 -left-20 w-64 h-64 rounded-full bg-white/10 blur-3xl pointer-events-none" />
        <div className="relative max-w-3xl mx-auto px-6 text-center flex flex-col items-center gap-6">
          <h2 className="font-display text-4xl md:text-5xl font-extrabold text-white leading-tight">
            让 AI 驱动你的店铺增长
          </h2>
          <p className="text-lg text-white/80 max-w-xl">
            加入 5,000+ 京东商家的行列，用京策云图实现数据驱动的智能经营。
            立即开始你的 AI 经营之旅。
          </p>
          <div className="flex flex-col sm:flex-row items-center gap-4">
            <button
              onClick={() => navigate("/login")}
              className="px-8 py-4 rounded-2xl bg-white text-brand font-bold text-base hover:bg-white/90 active:scale-95 transition-all"
            >
              立即开始 →
            </button>
          </div>
        </div>
      </div>

      {/* Main footer */}
      <div className="py-16">
        <div className="max-w-6xl mx-auto px-6">
          {/* Top row */}
          <div className="flex flex-col lg:flex-row gap-12 mb-16">
            {/* Brand */}
            <div className="flex-shrink-0 w-full lg:w-72 flex flex-col gap-5">
              <div className="flex items-center">
                <img src={`/logo-datanexus-dark.png?v=${APP_VERSION}`} alt="京策云图" className="h-8 w-auto rounded-lg" />
              </div>
              <p className="text-sm text-white/50 leading-relaxed">
                面向京东电商商家的 AI 赋能平台，提供智能分析报告、月度经营计划、
                AI 助手对话等核心能力，让数据真正驱动经营增长。
              </p>
            </div>

            {/* Links */}
            <div className="flex-1 flex flex-wrap gap-8">
              {FOOTER_LINKS.map((col) => (
                <div key={col.title} className="min-w-[120px]">
                  <p className="text-sm font-semibold text-white mb-4">{col.title}</p>
                  <ul className="flex flex-col gap-2.5">
                    {col.links.map((link) => (
                      <li key={link.label}>
                        <button
                          onClick={() => {
                            if (link.to.startsWith("#")) {
                              document.getElementById(link.to.slice(1))?.scrollIntoView({ behavior: "smooth" });
                            } else {
                              navigate(link.to);
                            }
                          }}
                          className="text-sm text-white/50 hover:text-white transition-colors text-left"
                        >
                          {link.label}
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>

          {/* Bottom bar */}
          <div className="pt-6 border-t border-white/10 flex flex-col sm:flex-row items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <p className="text-xs text-white/30">
                © {new Date().getFullYear()} 京策云图 Datum Nebula. 保留所有权利。
              </p>
              <span className="text-xs text-white/20">|</span>
              <span className="text-xs text-white/30 font-mono">
                {APP_VERSION}
              </span>
            </div>
            <div className="flex items-center gap-6">
              {BOTTOM_LINKS.map((l) => (
                <button
                  key={l.label}
                  onClick={() => navigate(l.to)}
                  className="text-xs text-white/30 hover:text-white/60 transition-colors"
                >
                  {l.label}
                </button>
              ))}
            </div>
          </div>
        </div>
      </div>

    </footer>
  );
}
