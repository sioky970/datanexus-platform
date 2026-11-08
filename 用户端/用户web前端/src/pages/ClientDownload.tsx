/**
 * ClientDownload —— 桌面客户端下载页（落地页风格）
 *
 * 采集能力已从网页端迁移到 Windows 桌面客户端（2026-10-01），本页作为
 * 统一的下载安装引导入口。2026-10-01 推翻重设计：与公开主页（/）保持
 * 一致的浅色落地页风格 —— Navbar + 渐变 Hero + 卡片区块 + 渐变 CTA 横幅 + Footer。
 *
 *   - 版本信息与下载直链来自平台免鉴权接口 /api/app/client-version（fetchClientVersion）
 *   - 客户端在线状态来自 /api/client/status（fetchClientStatus，心跳识别；仅 /app 内嵌模式查询，公开路由零鉴权依赖）
 *   - 公开路由 /download：完整落地页（含 Navbar / Footer，免登录可访问）
 *   - /app 内嵌（onNavigate 有值）：仅渲染内容区块，导航由应用壳层提供
 */

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Download,
  Loader2,
  AlertTriangle,
  CircleCheck,
  CheckIcon,
  HardDrive,
  Wifi,
  BarChart3,
  Newspaper,
  TrendingUp,
  Activity,
  Laptop,
  LogIn,
  Sparkles,
  KeyRound,
  ArrowRightIcon,
} from "lucide-react";
import Navbar from "../components/landing/Navbar";
import FooterSection from "../components/landing/FooterSection";
import { fetchClientVersion, fetchClientStatus } from "../lib/client-api";

interface Props {
  /** 兼容 /app 内嵌调用（新设计为浅色落地风格，该参数不再生效） */
  isDark?: boolean;
  /** 有值表示 /app 内嵌模式：隐藏 Navbar / Footer / CTA 横幅，由应用壳层提供导航 */
  onNavigate?: (page: string) => void;
}

const ClientDownload = ({ onNavigate }: Props) => {
  const navigate = useNavigate();
  const embedded = !!onNavigate;

  // 客户端版本 / 下载地址（平台免鉴权接口）
  const [clientVer, setClientVer] = useState("");
  const [downloadUrl, setDownloadUrl] = useState("");
  const [notes, setNotes] = useState("");
  const [verLoading, setVerLoading] = useState(true);

  // 客户端在线状态（心跳识别：是否已登录过客户端）
  const [clientOnline, setClientOnline] = useState(false);
  const [clientLastSeen, setClientLastSeen] = useState("");

  useEffect(() => {
    let stopped = false;
    const load = async () => {
      try {
        const v = await fetchClientVersion();
        if (stopped) return;
        setClientVer(v?.version || "");
        setDownloadUrl(v?.downloadUrl || "");
        setNotes(v?.notes || "");
      } catch {
        if (!stopped) setDownloadUrl(""); // 拉取失败：隐藏下载按钮，避免死链
      } finally {
        if (!stopped) setVerLoading(false);
      }
    };
    void load();
    const loadStatus = async () => {
      // 仅 /app 内嵌模式查询客户端在线状态（该模式必然已登录）。
      // 公开路由 /download 严格零鉴权依赖：/api/client/status 需鉴权，
      // 残留过期 token 会 401 并触发全局清理凭证跳转 /login，故公开页一律不发该请求。
      if (!embedded) return;
      try {
        const s = await fetchClientStatus();
        if (stopped) return;
        setClientOnline(!!s?.loggedIn);
        if (s?.lastSeen) setClientLastSeen(s.lastSeen);
      } catch {
        // 状态查询失败静默：不阻塞下载页主体
      }
    };
    void loadStatus();
    return () => {
      stopped = true;
    };
  }, []);

  const lastSeenText = (raw?: string | null): string => {
    if (!raw) return "";
    const now = Date.now();
    const t = new Date(raw).getTime();
    if (isNaN(t)) return "";
    const diffMin = Math.round((now - t) / 60000);
    if (diffMin < 1) return "刚刚在线";
    if (diffMin < 60) return `${diffMin} 分钟前在线`;
    const diffHour = Math.round(diffMin / 60);
    if (diffHour < 24) return `${diffHour} 小时前在线`;
    return `${Math.round(diffHour / 24)} 天前在线`;
  };

  const scrollToSteps = () =>
    document.getElementById("download-steps")?.scrollIntoView({ behavior: "smooth" });

  const steps = [
    {
      icon: Download,
      color: "bg-blue-100 text-blue-600",
      title: "下载安装客户端",
      desc: "点击「下载桌面客户端」获取 Windows 安装包（约 200MB），双击安装，采集引擎随包内置，无需额外配置。",
    },
    {
      icon: LogIn,
      color: "bg-cyan-100 text-cyan-600",
      title: "登录京东一键采集",
      desc: "安装后登录京策云图账号，在客户端登录京东商家后台，设置行业与细分行业，点击「一键采集」自动完成经营数据采集。",
      highlights: ["扫码登录长期可用", "行业与细分行业设置", "自动翻页完整采集"],
    },
    {
      icon: TrendingUp,
      color: "bg-emerald-100 text-emerald-600",
      title: "返回平台看分析",
      desc: "采集结果自动同步到平台，行业数据、市场指数、关键词分析等 AI 洞察随即生成，无需手工整理任何表格。",
    },
  ];

  const features = [
    { icon: BarChart3, color: "bg-blue-100 text-blue-600", title: "AI 报表分析", desc: "自动采集经营数据，AI 生成多维度分析报告与经营建议" },
    { icon: Newspaper, color: "bg-cyan-100 text-cyan-600", title: "行业数据", desc: "行业大盘、竞品榜单与趋势洞察，自动入库更新" },
    { icon: TrendingUp, color: "bg-amber-100 text-amber-600", title: "市场指数", desc: "市场热度与热词机会监控，捕捉品类增长风口" },
    { icon: Activity, color: "bg-emerald-100 text-emerald-600", title: "京东流量", desc: "流量结构、来源渠道与转化分析，定位增长瓶颈" },
  ];

  const sysReqs = [
    { icon: Laptop, label: "操作系统", value: "Windows 10 / 11（64 位）" },
    { icon: HardDrive, label: "磁盘空间", value: "安装后约占用 500MB（含内置 Chromium）" },
    { icon: Wifi, label: "网络要求", value: "需可访问京东商家后台与平台服务" },
    { icon: KeyRound, label: "登录凭据", value: "使用京策云图账号登录，扫码登录京东" },
  ];

  const faqs = [
    {
      q: "为什么需要桌面客户端？",
      a: "网页端扫码采集已下线。桌面客户端内置独立浏览器引擎，登录态更稳定、采集更完整，一次扫码登录长期可用。",
    },
    {
      q: "安装后如何采集数据？",
      a: "打开客户端 → 登录京策云图账号 → 登录京东商家后台 → 设置行业与细分行业 → 点击「一键采集」，数据自动同步到平台。",
    },
    {
      q: "客户端安全吗？",
      a: "安装包由官方签发，采集仅在本机进行，数据加密上报至平台，登录态存储于本机独立隔离目录。",
    },
    {
      q: "会用到我的京东账号密码吗？",
      a: "不会。采集通过扫码在您本机浏览器会话内完成，平台不接触、不存储任何京东账号密码。",
    },
  ];

  // 下载按钮三态（Hero 与 CTA 横幅共用逻辑；版本号不由按钮文本承载，独立组件展示）
  const downloadCta = (ctaClass: string) => {
    if (downloadUrl) {
      return (
        <a href={downloadUrl} className={ctaClass}>
          <Download className="w-4 h-4" />
          下载桌面客户端
        </a>
      );
    }
    if (verLoading) {
      return (
        <span className="px-8 py-4 rounded-2xl bg-muted text-muted-foreground font-semibold text-base inline-flex items-center gap-2">
          <Loader2 className="w-4 h-4 animate-spin" />
          获取下载地址中...
        </span>
      );
    }
    return (
      <span className="px-4 py-2 rounded-lg bg-red-50 text-red-500 text-xs inline-flex items-center gap-1.5">
        <AlertTriangle className="w-3.5 h-3.5" />
        暂无法获取下载地址，请稍后重试
      </span>
    );
  };

  return (
    <div className="min-h-screen bg-background overflow-x-hidden">
      {!embedded && <Navbar />}

      {/* ── Hero：渐变背景 + 版本徽章 + 下载主按钮（与主页 HeroSection 同风格） ── */}
      <section
        data-cmp="ClientDownload"
        className={`relative overflow-hidden bg-hero-gradient flex items-center justify-center ${
          embedded ? "pt-14 pb-20" : "pt-32 pb-20"
        }`}
      >
        {/* Background orbs */}
        <div className="absolute top-20 left-1/4 w-80 h-80 rounded-full bg-brand-light/20 blur-3xl orb-pulse pointer-events-none" />
        <div className="absolute bottom-20 right-1/4 w-96 h-96 rounded-full bg-cyan-200/30 blur-3xl orb-pulse pointer-events-none" style={{ animationDelay: "2s" }} />
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] rounded-full bg-brand/5 blur-3xl pointer-events-none" />

        <div className="relative max-w-5xl mx-auto px-6 flex flex-col items-center text-center gap-7">
          {/* 徽章行：版本 + 在线状态 */}
          <div className="fade-in-up flex flex-wrap items-center justify-center gap-2">
            {clientVer && (
              <span className="px-3 py-1 rounded-full bg-brand/10 text-brand text-xs font-semibold">
                {clientVer} 最新版
              </span>
            )}
            {clientOnline && (
              <span className="inline-flex items-center gap-1 px-3 py-1 rounded-full bg-emerald-100 text-emerald-600 text-xs font-semibold">
                <CircleCheck className="w-3.5 h-3.5" />
                已安装{lastSeenText(clientLastSeen) ? ` · ${lastSeenText(clientLastSeen)}` : ""}
              </span>
            )}
          </div>

          {/* 标题 */}
          <h1 className="fade-in-up fade-in-up-delay-1 font-display text-4xl sm:text-5xl md:text-6xl font-extrabold leading-tight tracking-tight max-w-3xl">
            Windows 桌面客户端
            <br />
            <span className="shimmer-animate">数据采集 · 一键完成</span>
          </h1>

          {/* 副标题 */}
          <p className="fade-in-up fade-in-up-delay-2 text-lg md:text-xl text-muted-foreground max-w-2xl leading-relaxed">
            网页端扫码采集已下线。桌面客户端内置采集引擎与独立浏览器，登录京东商家后台后
            <span className="font-semibold text-foreground">一键采集</span>经营数据，
            采集结果自动同步到平台生成 AI 分析。
          </p>

          {/* CTA 行 */}
          <div className="fade-in-up fade-in-up-delay-3 flex flex-col sm:flex-row items-center gap-4">
            {downloadCta(
              "group px-8 py-4 rounded-2xl bg-brand-gradient text-white font-semibold text-base shadow-glow hover:opacity-90 active:scale-95 transition-all inline-flex items-center gap-2"
            )}
            <button
              onClick={scrollToSteps}
              className="px-8 py-4 rounded-2xl border-2 border-border bg-white text-foreground font-semibold text-base hover:border-brand hover:text-brand transition-all"
            >
              查看安装步骤
            </button>
          </div>

          {/* Trust row */}
          <div className="fade-in-up fade-in-up-delay-4 flex flex-col sm:flex-row items-center gap-4 text-sm text-muted-foreground">
            {["官方签发安装包", "采集引擎随包内置", "数据加密上报"].map((t) => (
              <span key={t} className="flex items-center gap-1.5">
                <CheckIcon className="w-4 h-4 text-brand" />
                {t}
              </span>
            ))}
          </div>

          {/* 更新说明卡片（窗口 chrome 风格，与主页 AI 模拟卡呼应） */}
          {notes && (
            <div className="fade-in-up fade-in-up-delay-4 w-full max-w-2xl mt-2 float-anim">
              <div className="rounded-3xl bg-white border border-border shadow-card overflow-hidden text-left">
                <div className="flex items-center gap-2 px-5 py-4 border-b border-border bg-muted/40">
                  <span className="w-3 h-3 rounded-full bg-red-400" />
                  <span className="w-3 h-3 rounded-full bg-yellow-400" />
                  <span className="w-3 h-3 rounded-full bg-green-400" />
                  <span className="ml-4 text-xs font-medium text-muted-foreground">更新说明</span>
                  {clientVer && (
                    <span className="ml-auto px-2 py-0.5 rounded-md bg-brand/10 text-brand text-xs font-semibold">{clientVer}</span>
                  )}
                </div>
                <div className="p-6 text-sm text-muted-foreground leading-relaxed">{notes}</div>
              </div>
            </div>
          )}
        </div>
      </section>

      {/* ── 安装三步（与主页 Features 卡片同风格） ── */}
      <section id="download-steps" className="py-24 bg-white relative overflow-hidden">
        <div className="absolute inset-0 bg-gradient-to-b from-muted/0 via-muted/30 to-muted/0 pointer-events-none" />
        <div className="relative max-w-6xl mx-auto px-6">
          <div className="text-center mb-14">
            <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
              三步开始 <span className="text-gradient">自动采集</span>
            </h2>
            <p className="text-lg text-muted-foreground max-w-2xl mx-auto">
              从下载安装到数据入库全程引导，无需任何手工整理。
            </p>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-6">
            {steps.map((s) => (
              <div
                key={s.title}
                className="relative flex flex-col gap-4 bg-white border border-border rounded-3xl p-8 shadow-card hover:shadow-glow hover:-translate-y-1 transition-all duration-300"
              >
                <span className="absolute top-5 right-5 px-2.5 py-1 rounded-full bg-brand/10 text-brand text-xs font-semibold">
                  第 {steps.indexOf(s) + 1} 步
                </span>
                <div className={`w-12 h-12 rounded-2xl ${s.color} flex items-center justify-center`}>
                  <s.icon className="w-6 h-6" />
                </div>
                <h3 className="text-xl font-bold text-foreground">{s.title}</h3>
                <p className="text-sm text-muted-foreground leading-relaxed">{s.desc}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* ── 核心能力 ── */}
      <section className="py-24 bg-background relative overflow-hidden">
        <div className="relative max-w-6xl mx-auto px-6">
          <div className="text-center mb-14">
            <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
              客户端核心能力
            </h2>
            <p className="text-lg text-muted-foreground max-w-2xl mx-auto">
              采集只是起点 —— 数据自动同步平台，AI 洞察随即生成。
            </p>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
            {features.map((f) => (
              <div
                key={f.title}
                className="flex flex-col gap-4 bg-white border border-border rounded-3xl p-8 shadow-card hover:shadow-glow hover:-translate-y-1 transition-all duration-300"
              >
                <div className={`w-12 h-12 rounded-2xl ${f.color} flex items-center justify-center`}>
                  <f.icon className="w-6 h-6" />
                </div>
                <h3 className="text-lg font-bold text-foreground">{f.title}</h3>
                <p className="text-sm text-muted-foreground leading-relaxed">{f.desc}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* ── 系统要求 + 常见问题 ── */}
      <section className="py-24 bg-white relative overflow-hidden">
        <div className="absolute inset-0 bg-gradient-to-b from-muted/0 via-muted/30 to-muted/0 pointer-events-none" />
        <div className="relative max-w-4xl mx-auto px-6">
          <div className="text-center mb-12">
            <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
              系统要求
            </h2>
          </div>
          <div className="grid sm:grid-cols-2 gap-4 mb-20">
            {sysReqs.map((r) => (
              <div key={r.label} className="flex items-center gap-4 rounded-2xl border border-border bg-white px-5 py-4 shadow-card">
                <div className="w-10 h-10 rounded-xl bg-brand/10 flex items-center justify-center shrink-0">
                  <r.icon className="w-5 h-5 text-brand" />
                </div>
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">{r.label}</p>
                  <p className="text-sm font-medium text-foreground">{r.value}</p>
                </div>
              </div>
            ))}
          </div>

          <div className="text-center mb-12">
            <h2 className="font-display text-4xl md:text-5xl font-extrabold text-foreground leading-tight mb-4">
              常见问题
            </h2>
          </div>
          <div className="rounded-3xl border border-border bg-white shadow-card divide-y divide-border">
            {faqs.map((f) => (
              <div key={f.q} className="px-6 sm:px-8 py-6">
                <h3 className="text-base font-semibold text-foreground mb-2 flex items-center gap-2">
                  <Sparkles className="w-4 h-4 text-brand shrink-0" />
                  {f.q}
                </h3>
                <p className="text-sm text-muted-foreground leading-relaxed pl-6">{f.a}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* ── CTA 渐变横幅（与主页 Footer CTA 同风格；内嵌模式下由应用壳层接管） ── */}
      {!embedded && (
        <section className="relative py-20 bg-brand-gradient overflow-hidden">
          <div className="absolute inset-0 bg-black/10" />
          <div className="absolute -top-20 -right-20 w-64 h-64 rounded-full bg-white/10 blur-3xl pointer-events-none" />
          <div className="absolute -bottom-20 -left-20 w-64 h-64 rounded-full bg-white/10 blur-3xl pointer-events-none" />
          <div className="relative max-w-3xl mx-auto px-6 text-center flex flex-col items-center gap-6">
            <h2 className="font-display text-4xl md:text-5xl font-extrabold text-white leading-tight">
              下载客户端 开启数据驱动经营
            </h2>
            <p className="text-lg text-white/80 max-w-xl">
              Windows 10 / 11（64 位）· 离线安装包约 200MB · 采集引擎随包内置
            </p>
            {downloadUrl ? (
              <a
                href={downloadUrl}
                className="px-8 py-4 rounded-2xl bg-white text-brand font-bold text-base hover:bg-white/90 active:scale-95 transition-all inline-flex items-center gap-2"
              >
                <Download className="w-4 h-4" />
                下载桌面客户端
                <ArrowRightIcon className="w-4 h-4" />
              </a>
            ) : (
              <span className="text-sm text-white/70">
                {verLoading ? "获取下载地址中..." : "暂无法获取下载地址，请稍后重试"}
              </span>
            )}
            {/* 版本号独立文本 */}
            {clientVer && <span className="text-sm text-white/70">当前版本 {clientVer}</span>}
          </div>
        </section>
      )}

      {/* ── Footer / 内嵌返回 ── */}
      {!embedded ? (
        <FooterSection />
      ) : (
        <div className="py-10 text-center bg-white">
          <button
            onClick={() => onNavigate("channel-analysis")}
            className="inline-flex items-center gap-1.5 px-6 py-3 rounded-2xl border-2 border-border bg-white text-foreground text-sm font-semibold hover:border-brand hover:text-brand transition-all"
          >
            返回数据分析
            <ArrowRightIcon className="w-4 h-4" />
          </button>
        </div>
      )}
    </div>
  );
};

export default ClientDownload;
