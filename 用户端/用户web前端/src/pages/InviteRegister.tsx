import { useEffect, useMemo, useState, type ReactNode, type CSSProperties } from "react";
import { useNavigate, useParams, Link } from "react-router-dom";
import {
  Eye, EyeOff, CheckCircle2, Loader2, FileText,
  ArrowRight, ArrowLeft, User, KeyRound, Mail, Phone,
} from "lucide-react";
import logoDark from "../assets/logo-dark-horizontal.png";
import logoLight from "../assets/logo-horizontal.png";
import { APP_VERSION } from "../config/version";
import {
  getInviteAgreements, getInviteInfo, submitInviteRegister,
  LegalDocument, InviteInfo,
} from "../lib/invite-api";

type Stage = "loading" | "invalid" | "form" | "success";

/* ── 设计令牌（编辑部 × 精密仪器）─────────────────────────────────────
   墨色 #0B1220 / 象牙 #F6F3EE / 主色 深青 #0E6F63 / 点缀 铜 #B0603A */
const INK = "#0B1220";
const IVORY = "#F6F3EE";
const TEAL = "#0E6F63";
const COPPER = "#B0603A";
const FONT_DISPLAY =
  '"Songti SC", "Noto Serif SC", "Source Han Serif SC", "STSong", serif';

/** 页面级入场动效（仅本页使用，避免污染全局样式） */
const MotionStyle = () => (
  <style>{`
    @keyframes irRise { from { opacity: 0; transform: translateY(12px); } to { opacity: 1; transform: none; } }
    @keyframes irFade { from { opacity: 0; } to { opacity: 1; } }
    .ir-rise { animation: irRise .62s cubic-bezier(.22,.61,.36,1) both; }
    .ir-fade { animation: irFade .8s ease both; }
    @media (prefers-reduced-motion: reduce) {
      .ir-rise, .ir-fade { animation: none !important; }
    }
  `}</style>
);

/** 分节小标题：中文标题 + 英文微型标记 + 序号 */
function SectionHead({ index, title, en }: { index: string; title: string; en: string }) {
  return (
    <div className="mb-4 flex items-end justify-between border-b pb-2" style={{ borderColor: "#E4DCD1" }}>
      <div>
        <div className="text-[10.5px] font-semibold uppercase tracking-[0.2em]" style={{ color: COPPER }}>
          {en}
        </div>
        <div className="mt-0.5 text-[15px] font-semibold tracking-wide" style={{ color: INK }}>
          {title}
        </div>
      </div>
      <div
        className="text-[22px] font-light leading-none tabular-nums"
        style={{ color: "#C8BFB2", fontFamily: FONT_DISPLAY }}
      >
        {index}
      </div>
    </div>
  );
}

/** 带图标的输入框外壳 */
function Field({
  label, en, icon, children,
}: {
  label: string; en: string; icon: ReactNode; children: ReactNode;
}) {
  return (
    <div>
      <div className="mb-1.5 flex items-baseline gap-2">
        <span className="text-[13px] font-semibold tracking-wide" style={{ color: "#3A4657" }}>
          {label}
        </span>
        <span className="text-[9.5px] uppercase tracking-[0.18em]" style={{ color: "#A79C8D" }}>
          {en}
        </span>
      </div>
      <div className="relative">
        <span className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2" style={{ color: "#8A8277" }}>
          {icon}
        </span>
        {children}
      </div>
    </div>
  );
}

export default function InviteRegister() {
  const navigate = useNavigate();
  const { token = "" } = useParams<{ token: string }>();

  const [stage, setStage] = useState<Stage>("loading");

  // 邀请链接校验
  const [invite, setInvite] = useState<InviteInfo | null>(null);
  // 失效提示倒计时
  const [countdown, setCountdown] = useState(5);

  // 法律文件
  const [agreements, setAgreements] = useState<LegalDocument[]>([]);
  const [viewDoc, setViewDoc] = useState<LegalDocument | null>(null);

  // 表单字段
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPwd, setConfirmPwd] = useState("");
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [agreeAgreement, setAgreeAgreement] = useState(true);
  const [agreeDisclaimer, setAgreeDisclaimer] = useState(true);
  const [showPwd, setShowPwd] = useState(false);

  // 提交状态
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");

  const docs = useMemo(() => {
    const map = new Map<string, LegalDocument>();
    agreements.forEach((d) => map.set(d.code, d));
    return map;
  }, [agreements]);

  // ── 页面挂载：校验邀请链接 + 拉取法律文件 ──────────────────────────────
  useEffect(() => {
    document.documentElement.classList.remove("dark");
    let cancelled = false;
    (async () => {
      let info: InviteInfo = { valid: false, status: "invalid", message: "" };
      try {
        info = await getInviteInfo(token);
      } catch {
        info = { valid: false, status: "error", message: "校验邀请链接失败，请稍后重试" };
      }
      if (cancelled) return;
      setInvite(info);
      if (!info.valid) {
        setStage("invalid");
        return;
      }
      // 有效则拉取法律文件
      try {
        const list = await getInviteAgreements();
        if (!cancelled) setAgreements(list || []);
      } catch {
        /* 法律文件拉取失败不阻塞注册，仅无法勾选协议由后端兜底 */
      }
      if (!cancelled) setStage("form");
    })();
    return () => {
      cancelled = true;
    };
  }, [token]);

  // ── 失效/过期后几秒跳转主页 ─────────────────────────────────────────
  useEffect(() => {
    if (stage !== "invalid") return;
    if (countdown <= 0) {
      navigate("/", { replace: true });
      return;
    }
    const t = setTimeout(() => setCountdown((c) => c - 1), 1000);
    return () => clearTimeout(t);
  }, [stage, countdown, navigate]);

  // ── 提交注册 ───────────────────────────────────────────────────────
  const handleRegister = async () => {
    setError("");
    if (!username.trim()) return setError("请输入用户名");
    if (password.length < 6) return setError("密码长度不能少于 6 位");
    if (password !== confirmPwd) return setError("两次输入的密码不一致");
    if (!/^\S+@\S+\.\S+$/.test(email)) return setError("请输入有效的邮箱地址");
    if (!/^1\d{10}$/.test(phone.replace(/\s/g, ""))) return setError("请输入有效的手机号");
    if (!agreeAgreement) return setError("请阅读并勾选《注册协议》");
    if (!agreeDisclaimer) return setError("请阅读并勾选《免责声明》");

    setSubmitting(true);
    try {
      await submitInviteRegister({
        token,
        username: username.trim(),
        password,
        email: email.trim(),
        phone: phone.trim(),
        agreeAgreement,
        agreeDisclaimer,
      });
      setStage("success");
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "注册失败，请稍后重试";
      setError(msg);
      // 链接已被占用/失效：退回失效态倒计时跳主页
      if (/失效|已被|过期|不存在/.test(msg)) {
        setInvite({ valid: false, status: "used", message: msg });
        setStage("invalid");
        setCountdown(5);
      }
    } finally {
      setSubmitting(false);
    }
  };

  const invalidTitle = useMemo(() => {
    if (!invite) return "链接已失效";
    if (invite.status === "used" || /已被/.test(invite.message)) return "该邀请链接已被使用";
    if (invite.status === "expired" || /过期/.test(invite.message)) return "该邀请链接已过期";
    return "邀请链接已失效";
  }, [invite]);

  const inputClass =
    "w-full rounded-md border border-[#E4DCD1] py-3 pl-11 pr-4 text-[13.5px] outline-none transition " +
    "placeholder:text-[#A79C8D] focus:border-[#0E6F63] focus:ring-2 focus:ring-[#0E6F63]/20";
  const inputStyle: CSSProperties = {
    background: "#FFFDFA",
    color: INK,
    boxShadow: "inset 0 1px 2px rgba(11,18,32,0.04)",
  };

  // ── 加载中 ──────────────────────────────────────────────────────────
  if (stage === "loading") {
    return (
      <div className="flex min-h-screen items-center justify-center p-6" style={{ background: IVORY }}>
        <MotionStyle />
        <div className="ir-fade flex flex-col items-center gap-5">
          <img src={logoLight} alt="数联千机" className="h-9 w-auto object-contain" />
          <div className="flex items-center gap-2.5 text-[13px]" style={{ color: "#6B6358" }}>
            <Loader2 className="h-4 w-4 animate-spin" style={{ color: TEAL }} />
            正在校验邀请链接…
          </div>
        </div>
      </div>
    );
  }

  // ── 失效 / 已使用 / 已过期：提示并倒计时跳主页 ────────────────────────
  if (stage === "invalid") {
    return (
      <div className="flex min-h-screen items-center justify-center p-6" style={{ background: IVORY }}>
        <MotionStyle />
        <div className="w-full max-w-[460px]">
          <div className="mb-8 text-center ir-fade">
            <img src={logoLight} alt="数联千机" className="mx-auto h-9 w-auto object-contain" />
          </div>
          <div
            className="ir-rise rounded-lg border p-8 text-center"
            style={{ borderColor: "#E4DCD1", background: "#FFFDFA", boxShadow: "0 24px 60px -32px rgba(11,18,32,0.28)" }}
          >
            <div
              className="mx-auto mb-5 flex h-14 w-14 items-center justify-center rounded-full border"
              style={{ borderColor: `${COPPER}55`, background: "#FBF4EE" }}
            >
              <ArrowLeft className="h-6 w-6" style={{ color: COPPER }} />
            </div>
            <div className="text-[10.5px] font-semibold uppercase tracking-[0.2em]" style={{ color: COPPER }}>
              Invitation Invalid
            </div>
            <h2 className="mt-1.5 text-[26px] leading-tight" style={{ color: INK, fontFamily: FONT_DISPLAY }}>
              {invalidTitle}
            </h2>
            <p className="mx-auto mt-3 max-w-[330px] text-[13px] leading-relaxed" style={{ color: "#6B6358" }}>
              {invite?.message || "请通过管理员生成的最新邀请链接重新访问，或联系客服获取帮助。"}
            </p>
            <div
              className="mx-auto mt-6 flex w-fit items-center gap-2 rounded-full border px-4 py-1.5 text-[12px] tabular-nums"
              style={{ borderColor: "#E4DCD1", color: "#8A8277" }}
            >
              <span className="inline-block h-1.5 w-1.5 rounded-full" style={{ background: COPPER }} />
              {countdown} 秒后自动跳转主页
            </div>
            <Link
              to="/"
              className="mt-5 inline-flex items-center gap-1.5 text-[13px] font-semibold"
              style={{ color: TEAL }}
            >
              立即前往主页 <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        </div>
      </div>
    );
  }

  // ── 注册成功 ───────────────────────────────────────────────────────
  if (stage === "success") {
    return (
      <div className="flex min-h-screen items-center justify-center p-6" style={{ background: IVORY }}>
        <MotionStyle />
        <div className="w-full max-w-[460px]">
          <div className="mb-8 text-center ir-fade">
            <img src={logoLight} alt="数联千机" className="mx-auto h-9 w-auto object-contain" />
          </div>
          <div
            className="ir-rise rounded-lg border p-8 text-center"
            style={{ borderColor: "#E4DCD1", background: "#FFFDFA", boxShadow: "0 24px 60px -32px rgba(11,18,32,0.28)" }}
          >
            <div
              className="mx-auto mb-5 flex h-14 w-14 items-center justify-center rounded-full border"
              style={{ borderColor: `${TEAL}44`, background: "#EFF5F1" }}
            >
              <CheckCircle2 className="h-7 w-7" style={{ color: TEAL }} />
            </div>
            <div className="text-[10.5px] font-semibold uppercase tracking-[0.2em]" style={{ color: TEAL }}>
              Account Created
            </div>
            <h2 className="mt-1.5 text-[26px] leading-tight" style={{ color: INK, fontFamily: FONT_DISPLAY }}>
              注册成功
            </h2>
            <p className="mx-auto mt-3 max-w-[340px] text-[13px] leading-relaxed" style={{ color: "#6B6358" }}>
              您的账号已创建，请使用用户名与密码登录。行业绑定请按页面说明联系客服完成。
            </p>
            <button
              onClick={() => navigate("/login")}
              className="mt-7 inline-flex w-full items-center justify-center gap-2 rounded-md py-3.5 text-[14px] font-semibold text-white transition hover:opacity-95"
              style={{ background: TEAL, boxShadow: "0 14px 28px -14px rgba(14,111,99,0.7)" }}
            >
              前往登录 <ArrowRight className="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>
    );
  }

  // ── 注册表单 ───────────────────────────────────────────────────────
  return (
    <div className="min-h-screen" style={{ background: IVORY, color: INK }}>
      <MotionStyle />
      <div className="mx-auto flex min-h-screen w-full max-w-[1240px] flex-col lg:flex-row">
        {/* 左：品牌面板 */}
        <aside className="relative overflow-hidden px-7 pb-10 pt-9 lg:w-[45%] lg:px-14 lg:pb-14 lg:pt-16" style={{ background: INK }}>
          {/* 网格与光晕纹理 */}
          <div
            className="pointer-events-none absolute inset-0 opacity-[0.09]"
            style={{
              backgroundImage:
                "linear-gradient(rgba(246,243,238,.55) 1px, transparent 1px), linear-gradient(90deg, rgba(246,243,238,.55) 1px, transparent 1px)",
              backgroundSize: "62px 62px",
            }}
          />
          <div
            className="pointer-events-none absolute -right-16 -top-24 h-[300px] w-[300px] rounded-full blur-3xl"
            style={{ background: "rgba(14,111,99,0.34)" }}
          />

          <div className="relative z-10 flex h-full flex-col">
            {/* 顶部：Logo + 邀请印章 */}
            <div className="flex items-start justify-between gap-4">
              <img
                src={logoDark}
                alt="数联千机 DataNexus"
                className="h-9 w-auto object-contain select-none lg:h-10"
                draggable={false}
              />
              <span
                className="ir-fade shrink-0 rounded-sm border px-2.5 py-1 text-[9.5px] font-semibold uppercase tracking-[0.22em]"
                style={{ borderColor: `${COPPER}88`, color: "#E9C8AC" }}
              >
                One · Time
              </span>
            </div>

            {/* 眉标 */}
            <div className="ir-rise mt-10 lg:mt-16" style={{ animationDelay: "60ms" }}>
              <div className="text-[10.5px] font-semibold uppercase tracking-[0.24em]" style={{ color: "#6FD3C4" }}>
                Invitation Only
              </div>
            </div>

            {/* 步骤 */}
            <div className="ir-rise mt-9 space-y-4 lg:mt-12" style={{ animationDelay: "160ms" }}>
              {[
                { n: "01", t: "填写账号资料", e: "Account" },
                { n: "02", t: "完成注册开通", e: "Activate" },
                { n: "03", t: "对接店铺数据", e: "Connect" },
              ].map((s) => (
                <div key={s.n} className="flex items-center gap-4">
                  <span className="text-[11px] font-semibold tabular-nums" style={{ color: COPPER }}>
                    {s.n}
                  </span>
                  <span className="h-px w-6" style={{ background: "#38445A" }} />
                  <span className="text-[13.5px]" style={{ color: "#DCE3EC" }}>{s.t}</span>
                  <span className="text-[9.5px] uppercase tracking-[0.18em]" style={{ color: "#66738A" }}>{s.e}</span>
                </div>
              ))}
            </div>

            {/* 底部说明 */}
            <div className="ir-fade mt-auto pt-10 text-[11px] leading-relaxed lg:pt-14" style={{ color: "#66738A" }}>
              京策云图 DataNexus · {APP_VERSION}
            </div>
          </div>
        </aside>

        {/* 右：表单面板 */}
        <main className="flex-1 px-5 pb-12 pt-8 sm:px-8 lg:px-14 lg:pt-16">
          <div className="mx-auto w-full max-w-[520px]">
            {error && (
              <div
                className="ir-rise mb-6 rounded-md border-l-[3px] px-4 py-3 text-[12.5px]"
                style={{ borderColor: "#C0392B", background: "#FBF0EE", color: "#96342A" }}
              >
                {error}
              </div>
            )}

            {/* 01 账号凭证 */}
            <section className="ir-rise" style={{ animationDelay: "80ms" }}>
              <SectionHead index="01" title="账号凭证" en="Account" />
              <div className="space-y-5">
                <Field label="用户名" en="Username" icon={<User className="h-4 w-4" />}>
                  <input
                    className={inputClass}
                    style={inputStyle}
                    placeholder="请输入用户名"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    autoComplete="username"
                  />
                </Field>

                <div className="grid gap-5 sm:grid-cols-2">
                  <Field label="密码" en="Password" icon={<KeyRound className="h-4 w-4" />}>
                    <input
                      className={inputClass}
                      style={inputStyle}
                      type={showPwd ? "text" : "password"}
                      placeholder="至少 6 位"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      autoComplete="new-password"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPwd((s) => !s)}
                      className="absolute right-3 top-1/2 -translate-y-1/2"
                      style={{ color: "#8A8277" }}
                      aria-label="切换密码可见"
                    >
                      {showPwd ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                    </button>
                  </Field>
                  <Field label="确认密码" en="Confirm" icon={<KeyRound className="h-4 w-4" />}>
                    <input
                      className={inputClass}
                      style={inputStyle}
                      type="password"
                      placeholder="请再次输入密码"
                      value={confirmPwd}
                      onChange={(e) => setConfirmPwd(e.target.value)}
                      autoComplete="new-password"
                    />
                  </Field>
                </div>
              </div>
            </section>

            {/* 02 联系方式 */}
            <section className="ir-rise mt-9" style={{ animationDelay: "160ms" }}>
              <SectionHead index="02" title="联系方式" en="Contact" />
              <div className="grid gap-5 sm:grid-cols-2">
                <Field label="邮箱" en="Email" icon={<Mail className="h-4 w-4" />}>
                  <input
                    className={inputClass}
                    style={inputStyle}
                    type="email"
                    placeholder="you@example.com"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    autoComplete="email"
                  />
                </Field>
                <Field label="手机号" en="Mobile" icon={<Phone className="h-4 w-4" />}>
                  <input
                    className={inputClass}
                    style={inputStyle}
                    type="tel"
                    placeholder="请输入手机号"
                    value={phone}
                    onChange={(e) => setPhone(e.target.value)}
                    autoComplete="tel"
                  />
                </Field>
              </div>
            </section>

            {/* 03 条款与授权 */}
            <section className="ir-rise mt-9" style={{ animationDelay: "240ms" }}>
              <SectionHead index="03" title="条款与授权" en="Terms" />
              <div className="space-y-3 border-l-2 pl-4" style={{ borderColor: "#E4DCD1" }}>
                <div className="flex items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={agreeAgreement}
                    onChange={(e) => setAgreeAgreement(e.target.checked)}
                    className="mt-0.5 h-4 w-4"
                    style={{ accentColor: TEAL }}
                  />
                  <label className="flex-1 text-[13px]" style={{ color: "#4A5565" }}>
                    我已阅读并同意
                    {docs.get("register_agreement") ? (
                      <button
                        type="button"
                        onClick={() => setViewDoc(docs.get("register_agreement")!)}
                        className="ml-1 inline-flex items-center gap-0.5 font-semibold"
                        style={{ color: TEAL }}
                      >
                        <FileText className="h-3.5 w-3.5" />《注册协议》
                      </button>
                    ) : (
                      <span className="ml-1 font-semibold" style={{ color: TEAL }}>《注册协议》</span>
                    )}
                  </label>
                </div>
                <div className="flex items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={agreeDisclaimer}
                    onChange={(e) => setAgreeDisclaimer(e.target.checked)}
                    className="mt-0.5 h-4 w-4"
                    style={{ accentColor: TEAL }}
                  />
                  <label className="flex-1 text-[13px]" style={{ color: "#4A5565" }}>
                    我已阅读并同意
                    {docs.get("disclaimer") ? (
                      <button
                        type="button"
                        onClick={() => setViewDoc(docs.get("disclaimer")!)}
                        className="ml-1 inline-flex items-center gap-0.5 font-semibold"
                        style={{ color: TEAL }}
                      >
                        <FileText className="h-3.5 w-3.5" />《免责声明》
                      </button>
                    ) : (
                      <span className="ml-1 font-semibold" style={{ color: TEAL }}>《免责声明》</span>
                    )}
                  </label>
                </div>
              </div>
            </section>

            {/* 提交 */}
            <button
              onClick={handleRegister}
              disabled={submitting}
              className="ir-rise mt-8 inline-flex w-full items-center justify-center gap-2 rounded-md py-3.5 text-[14px] font-semibold text-white transition hover:opacity-95 disabled:opacity-60"
              style={{
                background: TEAL,
                boxShadow: "0 16px 32px -16px rgba(14,111,99,0.75)",
                animationDelay: "320ms",
              }}
            >
              {submitting ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" /> 正在注册…
                </>
              ) : (
                <>
                  立即注册 <ArrowRight className="h-4 w-4" />
                </>
              )}
            </button>

            <div className="mt-4 text-center text-[11px] lg:hidden" style={{ color: "#A79C8D" }}>
              京策云图 DataNexus · {APP_VERSION}
            </div>
          </div>
        </main>
      </div>

      {/* 法律文件预览弹层 */}
      {viewDoc && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          style={{ background: "rgba(11,18,32,0.55)" }}
          onClick={() => setViewDoc(null)}
        >
          <div
            className="flex max-h-[82vh] w-full max-w-[560px] flex-col overflow-hidden rounded-lg border"
            style={{ borderColor: "#E4DCD1", background: "#FFFDFA", boxShadow: "0 40px 80px -30px rgba(11,18,32,0.5)" }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between border-b px-6 py-4" style={{ borderColor: "#EDE6DC" }}>
              <div>
                <div className="text-[9.5px] font-semibold uppercase tracking-[0.2em]" style={{ color: COPPER }}>
                  Legal Document
                </div>
                <h3 className="mt-1 text-[17px]" style={{ color: INK, fontFamily: FONT_DISPLAY }}>
                  {viewDoc.title}
                </h3>
              </div>
              <button
                onClick={() => setViewDoc(null)}
                className="text-[22px] leading-none"
                style={{ color: "#A79C8D" }}
                aria-label="关闭"
              >
                ×
              </button>
            </div>
            <div
              className="overflow-y-auto whitespace-pre-wrap px-6 py-5 text-[13px] leading-[1.9]"
              style={{ color: "#4A5565" }}
            >
              {viewDoc.content}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
