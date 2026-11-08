import { useState, useEffect, useRef } from "react";
import { APP_VERSION } from "@/config/version";
import {
  BarChart3,
  Brain,
  Workflow,
  Shield,
  Sparkles,
  TrendingUp,
  ArrowRight,
  Menu,
  X,
  Zap,
  FileText,
  Layers,
  Terminal,
} from "lucide-react";

/* ================================================================== */
/*  Cursor Design System — Tokens                                      */
/* ================================================================== */
const C = {
  primary: "#f54e00",
  primaryActive: "#d04200",
  ink: "#26251e",
  body: "#5a5852",
  muted: "#807d72",
  mutedSoft: "#a09c92",
  hairline: "#e6e5e0",
  hairlineSoft: "#efeee8",
  hairlineStrong: "#cfcdc4",
  canvas: "#f7f7f4",
  canvasSoft: "#fafaf7",
  card: "#ffffff",
  surfaceStrong: "#e6e5e0",
  onPrimary: "#ffffff",
  // AI-timeline pastels (scoped to workflow stage pills)
  tThinking: "#dfa88f",
  tGrep: "#9fc9a2",
  tRead: "#9fbbe0",
  tEdit: "#c0a8dd",
  tDone: "#c08532",
} as const;

/* ================================================================== */
/*  Content                                                            */
/* ================================================================== */
const NAV = ["产品能力", "解决方案", "客户案例", "关于我们"];

const FEATURES = [
  {
    icon: Brain,
    title: "AI 智能分析",
    desc: "深度分析电商运营数据，自动生成洞察报告与经营建议",
  },
  {
    icon: BarChart3,
    title: "数据仪表盘",
    desc: "多维度可视化看板，实时掌握店铺流量、转化与成本",
  },
  {
    icon: Workflow,
    title: "智能工作流",
    desc: "AI 驱动的工作流引擎，自动化数据处理与报表生成",
  },
  {
    icon: FileText,
    title: "运营数据入库",
    desc: "Excel / CSV 文件智能解析，一键导入结构化运营数据",
  },
  {
    icon: Layers,
    title: "知识库系统",
    desc: "电商行业知识图谱，提升 AI 分析精准度与上下文理解",
  },
  {
    icon: Shield,
    title: "额度管理",
    desc: "灵活套餐计费体系，AI Token 用量透明可控",
  },
];

const STATS = [
  { value: "99.9%", label: "系统可用性" },
  { value: "50+", label: "工作流模板" },
  { value: "3×", label: "运营效率提升" },
  { value: "24/7", label: "智能服务" },
];

const WORKFLOW_STAGES = [
  { label: "数据采集", color: C.tRead },
  { label: "清洗解析", color: C.tGrep },
  { label: "AI 分析", color: C.tThinking },
  { label: "报告生成", color: C.tEdit },
  { label: "入库完成", color: C.tDone },
];

const TESTIMONIALS = [
  {
    quote:
      "京策云图的 AI 分析帮我们节省了 70% 的数据整理时间，现在可以专注于决策本身。",
    name: "张经理",
    role: "3C 品牌电商运营总监",
  },
  {
    quote:
      "工作流引擎非常强大，月度报告从 3 天压缩到 2 小时自动生成。",
    name: "李总",
    role: "跨境电商服务商 CEO",
  },
  {
    quote:
      "知识库让 AI 真正理解了我们的行业，给出的建议比通用工具精准得多。",
    name: "王主管",
    role: "母婴类目运营负责人",
  },
];

/* ================================================================== */
/*  Hooks                                                              */
/* ================================================================== */
function useInView(t = 0.15) {
  const ref = useRef<HTMLDivElement>(null);
  const [v, setV] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const o = new IntersectionObserver(
      ([e]) => {
        if (e.isIntersecting) {
          setV(true);
          o.unobserve(el);
        }
      },
      { threshold: t }
    );
    o.observe(el);
    return () => o.disconnect();
  }, [t]);
  return { ref, v };
}

/* ================================================================== */
/*  Shared Styles                                                      */
/* ================================================================== */
const hairlineBorder = `1px solid ${C.hairline}`;
const cardBase: React.CSSProperties = {
  background: C.card,
  border: hairlineBorder,
  borderRadius: 12,
};

/* ================================================================== */
/*  Navbar                                                             */
/* ================================================================== */
function Navbar() {
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const h = () => setScrolled(window.scrollY > 12);
    window.addEventListener("scroll", h, { passive: true });
    return () => window.removeEventListener("scroll", h);
  }, []);

  const go = (href: string) => {
    setOpen(false);
    document.querySelector(href)?.scrollIntoView({ behavior: "smooth" });
  };

  return (
    <nav
      style={{
        position: "fixed",
        top: 0,
        left: 0,
        right: 0,
        zIndex: 50,
        height: 64,
        background: scrolled ? `${C.canvas}f2` : C.canvas,
        backdropFilter: scrolled ? "blur(12px)" : undefined,
        borderBottom: scrolled ? `1px solid ${C.hairlineSoft}` : "none",
        transition: "all .25s",
      }}
    >
      <div
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
          height: "100%",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        {/* Logo */}
        <a
          href="/"
          style={{
            display: "flex",
            alignItems: "center",
            textDecoration: "none",
          }}
        >
          <img
            src={`/logo-datanexus.png?v=${APP_VERSION}`}
            alt="京策云图"
            style={{ height: 32, width: "auto", borderRadius: 7 }}
          />
        </a>

        {/* Desktop nav */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 32,
          }}
          className="hidden md:flex"
        >
          {NAV.map((n, i) => (
            <button
              key={n}
              onClick={() => go(`#s${i}`)}
              style={{
                fontSize: 16,
                fontWeight: 500,
                color: C.body,
                background: "none",
                border: "none",
                cursor: "pointer",
              }}
            >
              {n}
            </button>
          ))}
        </div>

        {/* Desktop CTA */}
        <div className="hidden md:flex" style={{ gap: 12, alignItems: "center" }}>
          <button
            onClick={() => go("#s3")}
            style={{
              fontSize: 16,
              fontWeight: 500,
              color: C.ink,
              background: "none",
              border: "none",
              cursor: "pointer",
            }}
          >
            登录
          </button>
          <button
            onClick={() => go("#cta")}
            style={{
              fontSize: 16,
              fontWeight: 500,
              color: C.onPrimary,
              background: C.primary,
              border: "none",
              borderRadius: 8,
              padding: "10px 18px",
              cursor: "pointer",
            }}
          >
            免费试用
          </button>
        </div>

        {/* Mobile */}
        <button
          className="md:hidden"
          onClick={() => setOpen(!open)}
          style={{ color: C.ink, background: "none", border: "none" }}
        >
          {open ? <X size={22} /> : <Menu size={22} />}
        </button>
      </div>

      {/* Mobile drawer */}
      {open && (
        <div
          style={{
            background: C.canvas,
            borderTop: `1px solid ${C.hairlineSoft}`,
            padding: "8px 24px 24px",
          }}
          className="md:hidden"
        >
          {NAV.map((n, i) => (
            <button
              key={n}
              onClick={() => go(`#s${i}`)}
              style={{
                display: "block",
                width: "100%",
                textAlign: "left",
                padding: "12px 0",
                fontSize: 16,
                fontWeight: 500,
                color: C.body,
                background: "none",
                border: "none",
                borderBottom: `1px solid ${C.hairlineSoft}`,
                cursor: "pointer",
              }}
            >
              {n}
            </button>
          ))}
          <button
            onClick={() => go("#cta")}
            style={{
              marginTop: 16,
              width: "100%",
              fontSize: 16,
              fontWeight: 500,
              color: C.onPrimary,
              background: C.primary,
              border: "none",
              borderRadius: 8,
              padding: "12px 0",
              cursor: "pointer",
            }}
          >
            免费试用
          </button>
        </div>
      )}
    </nav>
  );
}

/* ================================================================== */
/*  Hero                                                               */
/* ================================================================== */
function Hero() {
  return (
    <section style={{ background: C.canvas, paddingTop: 64 }}>
      <div
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "80px 24px",
          textAlign: "center",
        }}
      >
        {/* Badge */}
        <div
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: 6,
            background: C.surfaceStrong,
            borderRadius: 9999,
            padding: "4px 12px",
            marginBottom: 32,
          }}
        >
          <Sparkles size={12} style={{ color: C.body }} />
          <span
            style={{
              fontSize: 12.5,
              fontWeight: 600,
              letterSpacing: "0.88px",
              textTransform: "uppercase",
              color: C.body,
            }}
          >
            AI 赋能电商运营
          </span>
        </div>

        {/* Headline — 72px, weight 400, -2.16px tracking */}
        <h1
          style={{
            fontSize: "clamp(36px, 5vw, 72px)",
            fontWeight: 400,
            lineHeight: 1.1,
            letterSpacing: "-0.03em",
            color: C.ink,
            margin: 0,
          }}
        >
          让数据驱动
          <br />
          <span style={{ color: C.primary }}>电商决策</span>
        </h1>

        <p
          style={{
            maxWidth: 560,
            margin: "24px auto 0",
            fontSize: 18.5,
            lineHeight: 1.5,
            color: C.body,
          }}
        >
          面向京东电商商家的 AI 赋能平台。深度数据分析、智能工作流、
          <br className="hidden sm:block" />
          AI 知识助手，让运营决策更精准、更高效。
        </p>

        {/* CTAs */}
        <div
          style={{
            display: "flex",
            justifyContent: "center",
            gap: 12,
            marginTop: 40,
          }}
        >
          <a
            href="#cta"
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 8,
              fontSize: 16,
              fontWeight: 500,
              color: C.ink,
              background: C.ink,
              borderRadius: 8,
              padding: "12px 20px",
              textDecoration: "none",
              cursor: "pointer",
            }}
          >
            免费试用
            <ArrowRight size={15} />
          </a>
          <a
            href="#s0"
            style={{
              fontSize: 16,
              fontWeight: 500,
              color: C.ink,
              background: C.card,
              border: `1px solid ${C.hairlineStrong}`,
              borderRadius: 8,
              padding: "12px 20px",
              textDecoration: "none",
              cursor: "pointer",
            }}
          >
            了解更多
          </a>
        </div>

        {/* AI Workflow Timeline (signature) */}
        <div
          style={{
            marginTop: 64,
            ...cardBase,
            padding: "24px 32px",
            maxWidth: 720,
            marginLeft: "auto",
            marginRight: "auto",
          }}
        >
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 8,
              marginBottom: 16,
            }}
          >
            <Terminal size={14} style={{ color: C.muted }} />
            <span
              style={{
                fontSize: 15,
                fontFamily: "'JetBrains Mono', monospace",
                color: C.muted,
              }}
            >
              workflow-engine
            </span>
          </div>

          <div
            style={{
              display: "flex",
              flexWrap: "wrap",
              gap: 8,
              justifyContent: "center",
            }}
          >
            {WORKFLOW_STAGES.map((s) => (
              <span
                key={s.label}
                style={{
                  background: s.color,
                  color: C.ink,
                  fontSize: 12.5,
                  fontWeight: 600,
                  letterSpacing: "0.88px",
                  textTransform: "uppercase" as const,
                  borderRadius: 9999,
                  padding: "4px 12px",
                }}
              >
                {s.label}
              </span>
            ))}
          </div>

          <p
            style={{
              marginTop: 16,
              fontSize: 16,
              lineHeight: 1.5,
              color: C.body,
            }}
          >
            从数据采集到 AI 分析报告，全流程自动化编排，一键执行
          </p>
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  Features                                                           */
/* ================================================================== */
function Features() {
  const { ref, v } = useInView();

  return (
    <section id="s0" style={{ background: C.canvas, paddingBottom: 80 }}>
      <div
        ref={ref}
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
          opacity: v ? 1 : 0,
          transform: v ? "translateY(0)" : "translateY(24px)",
          transition: "all .6s ease",
        }}
      >
        {/* Section label */}
        <p
          style={{
            fontSize: 12.5,
            fontWeight: 600,
            letterSpacing: "0.88px",
            textTransform: "uppercase",
            color: C.muted,
            marginBottom: 12,
          }}
        >
          CORE CAPABILITIES
        </p>
        <h2
          style={{
            fontSize: 41.5,
            fontWeight: 400,
            lineHeight: 1.2,
            letterSpacing: "-0.72px",
            color: C.ink,
            margin: 0,
            marginBottom: 48,
          }}
        >
          核心能力
        </h2>

        {/* 3-col grid */}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))",
            gap: 16,
          }}
        >
          {FEATURES.map((f, i) => (
            <div
              key={f.title}
              style={{
                ...cardBase,
                padding: 24,
                opacity: v ? 1 : 0,
                transform: v ? "translateY(0)" : "translateY(16px)",
                transition: `all .5s ease ${i * 60}ms`,
                cursor: "default",
              }}
            >
              <f.icon
                size={20}
                style={{ color: C.ink, marginBottom: 16, strokeWidth: 1.5 }}
              />
              <h3
                style={{
                  fontSize: 20.5,
                  fontWeight: 600,
                  lineHeight: 1.4,
                  color: C.ink,
                  margin: "0 0 8px",
                }}
              >
                {f.title}
              </h3>
              <p
                style={{
                  fontSize: 16,
                  lineHeight: 1.5,
                  color: C.body,
                  margin: 0,
                }}
              >
                {f.desc}
              </p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  Solutions — Asymmetric split                                       */
/* ================================================================== */
function Solutions() {
  const { ref, v } = useInView();

  return (
    <section
      id="s1"
      style={{
        background: C.canvas,
        paddingTop: 80,
        paddingBottom: 80,
      }}
    >
      <div
        ref={ref}
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
          opacity: v ? 1 : 0,
          transform: v ? "translateY(0)" : "translateY(24px)",
          transition: "all .6s ease",
        }}
      >
        <p
          style={{
            fontSize: 12.5,
            fontWeight: 600,
            letterSpacing: "0.88px",
            textTransform: "uppercase",
            color: C.muted,
            marginBottom: 12,
          }}
        >
          SOLUTIONS
        </p>
        <h2
          style={{
            fontSize: 41.5,
            fontWeight: 400,
            lineHeight: 1.2,
            letterSpacing: "-0.72px",
            color: C.ink,
            margin: "0 0 48px",
          }}
        >
          解决方案
        </h2>

        {/* Asymmetric: 3/5 + 2/5 */}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(340px, 1fr))",
            gap: 16,
          }}
        >
          {/* Left — big card, ink-inverted */}
          <div
            style={{
              background: C.ink,
              borderRadius: 12,
              padding: 32,
              gridColumn: "span 1",
              position: "relative",
              overflow: "hidden",
            }}
          >
            <BarChart3
              size={24}
              style={{ color: C.canvas, marginBottom: 24, strokeWidth: 1.5 }}
            />
            <h3
              style={{
                fontSize: 30,
                fontWeight: 400,
                lineHeight: 1.25,
                letterSpacing: "-0.325px",
                color: C.canvas,
                margin: "0 0 12px",
              }}
            >
              数据分析平台
            </h3>
            <p
              style={{
                fontSize: 18.5,
                lineHeight: 1.5,
                color: C.mutedSoft,
                margin: "0 0 24px",
                maxWidth: 400,
              }}
            >
              一站式电商数据分析中枢。整合流量、订单、广告、库存等多维数据，AI
              自动识别运营异常并生成可视化分析报告。
            </p>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
              {["多维度看板", "智能预警", "AI 报告", "趋势预测"].map((t) => (
                <span
                  key={t}
                  style={{
                    fontSize: 14,
                    fontWeight: 500,
                    color: C.canvas,
                    background: "rgba(255,255,255,0.08)",
                    borderRadius: 6,
                    padding: "6px 12px",
                  }}
                >
                  {t}
                </span>
              ))}
            </div>
          </div>

          {/* Right — 2 stacked cards */}
          <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
            {[
              {
                icon: Sparkles,
                title: "AI 助手",
                desc: "对话式 AI 助手，随时解答运营问题并提供策略建议",
                points: ["自然语言交互", "上下文理解", "策略建议"],
              },
              {
                icon: Zap,
                title: "自动化工作流",
                desc: "编排数据处理、分析、报告全流程，解放重复劳动",
                points: ["可视化编排", "定时执行", "多步骤串联"],
              },
            ].map((s) => (
              <div
                key={s.title}
                style={{ ...cardBase, padding: 24, flex: 1 }}
              >
                <s.icon
                  size={20}
                  style={{ color: C.ink, marginBottom: 16, strokeWidth: 1.5 }}
                />
                <h3
                  style={{
                    fontSize: 20.5,
                    fontWeight: 600,
                    lineHeight: 1.4,
                    color: C.ink,
                    margin: "0 0 6px",
                  }}
                >
                  {s.title}
                </h3>
                <p
                  style={{
                    fontSize: 16,
                    lineHeight: 1.5,
                    color: C.body,
                    margin: "0 0 12px",
                  }}
                >
                  {s.desc}
                </p>
                {s.points.map((p) => (
                  <div
                    key={p}
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 8,
                      fontSize: 15,
                      color: C.muted,
                      marginBottom: 4,
                    }}
                  >
                    <span
                      style={{
                        width: 4,
                        height: 4,
                        borderRadius: 2,
                        background: C.hairlineStrong,
                        flexShrink: 0,
                      }}
                    />
                    {p}
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  Stats                                                              */
/* ================================================================== */
function StatsSection() {
  const { ref, v } = useInView();

  return (
    <section style={{ background: C.canvas, paddingBottom: 80 }}>
      <div
        ref={ref}
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
        }}
      >
        <div
          style={{
            ...cardBase,
            padding: "48px 32px",
          }}
        >
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))",
              gap: 32,
              textAlign: "center",
            }}
          >
            {STATS.map((s, i) => (
              <div
                key={s.label}
                style={{
                  opacity: v ? 1 : 0,
                  transform: v ? "translateY(0)" : "translateY(12px)",
                  transition: `all .5s ease ${i * 80}ms`,
                }}
              >
                <div
                  style={{
                    fontSize: 41.5,
                    fontWeight: 400,
                    letterSpacing: "-0.72px",
                    color: C.ink,
                    lineHeight: 1.2,
                  }}
                >
                  {s.value}
                </div>
                <div
                  style={{
                    marginTop: 8,
                    fontSize: 16,
                    color: C.muted,
                  }}
                >
                  {s.label}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  Testimonials                                                       */
/* ================================================================== */
function TestimonialsSection() {
  const { ref, v } = useInView();

  return (
    <section
      id="s2"
      style={{ background: C.canvas, paddingTop: 80, paddingBottom: 80 }}
    >
      <div
        ref={ref}
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
          opacity: v ? 1 : 0,
          transform: v ? "translateY(0)" : "translateY(24px)",
          transition: "all .6s ease",
        }}
      >
        <p
          style={{
            fontSize: 12.5,
            fontWeight: 600,
            letterSpacing: "0.88px",
            textTransform: "uppercase",
            color: C.muted,
            marginBottom: 12,
          }}
        >
          TESTIMONIALS
        </p>
        <h2
          style={{
            fontSize: 41.5,
            fontWeight: 400,
            lineHeight: 1.2,
            letterSpacing: "-0.72px",
            color: C.ink,
            margin: "0 0 48px",
          }}
        >
          客户评价
        </h2>

        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
            gap: 16,
          }}
        >
          {TESTIMONIALS.map((t, i) => (
            <div
              key={t.name}
              style={{
                ...cardBase,
                padding: 24,
                opacity: v ? 1 : 0,
                transform: v ? "translateY(0)" : "translateY(16px)",
                transition: `all .5s ease ${i * 80}ms`,
              }}
            >
              <p
                style={{
                  fontSize: 18.5,
                  lineHeight: 1.6,
                  color: C.body,
                  margin: "0 0 24px",
                }}
              >
                "{t.quote}"
              </p>
              <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                <div
                  style={{
                    width: 36,
                    height: 36,
                    borderRadius: 9999,
                    background: C.surfaceStrong,
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    fontSize: 16,
                    fontWeight: 600,
                    color: C.ink,
                  }}
                >
                  {t.name.charAt(0)}
                </div>
                <div>
                  <div
                    style={{ fontSize: 16, fontWeight: 600, color: C.ink }}
                  >
                    {t.name}
                  </div>
                  <div style={{ fontSize: 15, color: C.muted }}>{t.role}</div>
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  CTA Band                                                           */
/* ================================================================== */
function CTABand() {
  const { ref, v } = useInView();

  return (
    <section
      id="cta"
      style={{ background: C.canvas, paddingTop: 16, paddingBottom: 80 }}
    >
      <div
        ref={ref}
        style={{
          maxWidth: 1200,
          margin: "0 auto",
          padding: "0 24px",
          textAlign: "center",
          opacity: v ? 1 : 0,
          transform: v ? "translateY(0)" : "translateY(24px)",
          transition: "all .6s ease",
        }}
      >
        <h2
          style={{
            fontSize: 41.5,
            fontWeight: 400,
            lineHeight: 1.2,
            letterSpacing: "-0.72px",
            color: C.ink,
            margin: "0 0 16px",
          }}
        >
          准备好提升运营效率了吗？
        </h2>
        <p
          style={{
            fontSize: 18.5,
            lineHeight: 1.5,
            color: C.body,
            margin: "0 0 32px",
          }}
        >
          立即注册，免费体验 AI 驱动的电商运营平台。
        </p>
        <a
          href="/login"
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: 8,
            fontSize: 16,
            fontWeight: 500,
            color: C.onPrimary,
            background: C.primary,
            borderRadius: 8,
            padding: "12px 24px",
            textDecoration: "none",
            cursor: "pointer",
          }}
        >
          开始免费试用
          <ArrowRight size={15} />
        </a>
        <div
          style={{
            marginTop: 24,
            display: "flex",
            justifyContent: "center",
            gap: 24,
            fontSize: 15,
            color: C.muted,
          }}
        >
          {["无需信用卡", "7 天免费", "随时取消"].map((t) => (
            <span key={t} style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <span
                style={{
                  width: 5,
                  height: 5,
                  borderRadius: 3,
                  background: C.tGrep,
                }}
              />
              {t}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}

/* ================================================================== */
/*  Footer                                                             */
/* ================================================================== */
function Footer() {
  const cols = {
    产品: ["数据分析", "AI 助手", "工作流引擎", "知识库", "套餐价格"],
    解决方案: ["京东商家", "跨境电商", "品牌运营", "服务商"],
    资源: ["帮助中心", "API 文档", "更新日志"],
    公司: ["关于我们", "联系我们", "加入我们"],
  };

  return (
    <footer
      id="s3"
      style={{
        background: C.canvas,
        borderTop: `1px solid ${C.hairline}`,
        paddingTop: 64,
        paddingBottom: 48,
      }}
    >
      <div
        style={{ maxWidth: 1200, margin: "0 auto", padding: "0 24px" }}
      >
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(140px, 1fr))",
            gap: 48,
          }}
        >
          {/* Brand column */}
          <div>
            <div
              style={{
                display: "flex",
                alignItems: "center",
              }}
            >
              <img
                src={`/logo-datanexus.png?v=${APP_VERSION}`}
                alt="京策云图"
                style={{ height: 32, width: "auto", borderRadius: 7 }}
              />
            </div>
            <p
              style={{
                marginTop: 12,
                fontSize: 16,
                lineHeight: 1.5,
                color: C.muted,
              }}
            >
              Intelligence for
              <br />
              E-Commerce
            </p>
          </div>

          {/* Link columns */}
          {Object.entries(cols).map(([title, items]) => (
            <div key={title}>
              <h4
                style={{
                  fontSize: 16,
                  fontWeight: 600,
                  color: C.ink,
                  marginBottom: 16,
                }}
              >
                {title}
              </h4>
              {items.map((item) => (
                <a
                  key={item}
                  href="#"
                  style={{
                    display: "block",
                    fontSize: 16,
                    lineHeight: 1.5,
                    color: C.body,
                    textDecoration: "none",
                    marginBottom: 8,
                  }}
                >
                  {item}
                </a>
              ))}
            </div>
          ))}
        </div>

        {/* Bottom bar */}
        <div
          style={{
            marginTop: 48,
            paddingTop: 24,
            borderTop: `1px solid ${C.hairlineSoft}`,
            display: "flex",
            flexWrap: "wrap",
            justifyContent: "space-between",
            alignItems: "center",
            gap: 16,
          }}
        >
          <span style={{ fontSize: 15, color: C.muted }}>
            © {new Date().getFullYear()} 京策云图 Datum Nebula. All rights
            reserved.
          </span>
          <div style={{ display: "flex", gap: 24, fontSize: 15 }}>
            {["隐私条款", "用户协议", "服务状态"].map((t) => (
              <a
                key={t}
                href="#"
                style={{ color: C.muted, textDecoration: "none" }}
              >
                {t}
              </a>
            ))}
          </div>
        </div>
      </div>
    </footer>
  );
}

/* ================================================================== */
/*  Page                                                               */
/* ================================================================== */
export default function Landing() {
  return (
    <div
      className="min-h-safe"
      style={{
        background: C.canvas,
        fontFamily:
          "'Inter', system-ui, 'Helvetica Neue', Helvetica, Arial, sans-serif",
        color: C.ink,
        WebkitFontSmoothing: "antialiased",
      }}
    >
      <Navbar />
      <Hero />
      <Features />
      <Solutions />
      <StatsSection />
      <TestimonialsSection />
      <CTABand />
      <Footer />
    </div>
  );
}
