import { useState } from "react";
import { withApiPrefix } from "@/lib/build-env";
import { Link } from "react-router-dom";
import {
  Eye, EyeOff,
  RefreshCw, ArrowRight, ShieldCheck,
  Sun, Moon,
} from "lucide-react";
import logoOrigin from "../assets/logo-dark-horizontal.png";
import logoLight from "../assets/logo-horizontal.png";
import { APP_VERSION } from "../config/version";

interface LoginProps {
  onLogin: (userInfo: { name: string; phone: string; plan: string }) => void;
  isDark: boolean;
  onToggleTheme?: () => void;
}

// 记住密码缓存 key（btoa 轻度编码，避免明文直存 localStorage）
const REMEMBER_KEY = "datanexus-remembered-cred";

const loadRemembered = (): { account: string; password: string } => {
  try {
    const raw = localStorage.getItem(REMEMBER_KEY);
    if (!raw) return { account: "", password: "" };
    const { a, p } = JSON.parse(raw);
    return { account: a ? atob(a) : "", password: p ? atob(p) : "" };
  } catch {
    return { account: "", password: "" };
  }
};

const Login = ({ onLogin, isDark, onToggleTheme }: LoginProps) => {
  // 账密登录（remembered：上次勾选「记住密码」时缓存的账号密码，自动回填）
  const saved = loadRemembered();
  const [account, setAccount] = useState(saved.account);
  const [password, setPassword] = useState(saved.password);
  const [showPwd, setShowPwd] = useState(false);
  const [rememberPwd, setRememberPwd] = useState(Boolean(saved.account || saved.password));
  const [pwdLoading, setPwdLoading] = useState(false);

  // 通用错误提示
  const [error, setError] = useState("");

  // ── 账密登录（接入真实后端 API）─────────────────────────────────────────────
  const handlePwdLogin = async () => {
    setError("");
    if (!account.trim()) { setError("请输入账号"); return; }
    if (!password) { setError("请输入密码"); return; }
    setPwdLoading(true);
    try {
      const res = await fetch(withApiPrefix("/api/auth/login"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username: account.trim(), password }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok || data?.code !== 20000) {
        throw new Error(data?.msg || data?.message || `登录失败 (HTTP ${res.status})`);
      }
      const user = data?.data?.user || {};
      const token = data?.data?.token || "";
      // 持久化 token 供后续 API 调用使用
      if (token) localStorage.setItem("datanexus-token", token);
      if (data?.data?.refreshToken) localStorage.setItem("datanexus-refresh-token", data.data.refreshToken);

      // 持久化用户被授权可访问的页面 id 集合（管理员在管理后台配置）
      // 无授权信息时清除本地缓存，前端视为「全部页面可见」
      if (Array.isArray(data?.data?.pageIds)) {
        localStorage.setItem("datanexus-page-ids", JSON.stringify(data.data.pageIds));
      } else {
        localStorage.removeItem("datanexus-page-ids");
      }

      handleLoginSuccess({
        name: user.displayName || user.contactName || user.username || account.trim(),
        phone: user.phone || user.contactPhone || "—",
        // 套餐有效期闭环（2026-09-16）：登录时不再硬编码套餐名，
        // 进入业务应用后由 /api/plans/current 推导三态（有效/已到期/无套餐）回填
        plan: "",
      });
    } catch (e: any) {
      setError(typeof e === "string" ? e : (e?.message || "登录失败，请稍后重试"));
    } finally {
      setPwdLoading(false);
    }
  };

  // ── 登录成功 ───────────────────────────────────────────────────────────────
  const handleLoginSuccess = (info: { name: string; phone: string; plan: string }) => {
    localStorage.setItem("datanexus-user", JSON.stringify(info));
    // 记住密码：勾选则缓存账号密码（下次自动回填），未勾选则清除旧缓存
    if (rememberPwd) {
      try {
        localStorage.setItem(
          REMEMBER_KEY,
          JSON.stringify({ a: btoa(account.trim()), p: btoa(password) })
        );
      } catch { /* 编码失败时忽略，不影响登录 */ }
    } else {
      localStorage.removeItem(REMEMBER_KEY);
    }
    onLogin(info);
  };

  return (
    <div className={`flex h-screen w-full overflow-hidden ${isDark ? "dark" : ""}`}>
      {/* 左侧品牌区 */}
      <div className="hidden lg:flex flex-col justify-between w-[45%] bg-gradient-to-br from-[#051e83] via-[#0a2fa8] to-[#0d3bbf] p-12 relative overflow-hidden">
        {/* 背景装饰 */}
        <div className="absolute inset-0 pointer-events-none select-none">
          <div className="absolute top-[-10%] right-[-15%] w-96 h-96 rounded-full bg-white/5 blur-3xl" />
          <div className="absolute bottom-[-5%] left-[-10%] w-80 h-80 rounded-full bg-[#6adfff]/10 blur-3xl" />
          {/* 网格装饰 */}
          <svg className="absolute inset-0 w-full h-full opacity-10" xmlns="http://www.w3.org/2000/svg">
            <defs>
              <pattern id="grid" width="40" height="40" patternUnits="userSpaceOnUse">
                <path d="M 40 0 L 0 0 0 40" fill="none" stroke="white" strokeWidth="0.5"/>
              </pattern>
            </defs>
            <rect width="100%" height="100%" fill="url(#grid)" />
          </svg>
        </div>

        {/* Logo：点击返回主页 */}
        <Link to="/" className="relative z-10 block w-fit cursor-pointer" title="回到主页">
          <img
            src={logoOrigin}
            alt="京策云图 Datum Nebula"
            className="select-none block h-14 w-auto"
            style={{ mixBlendMode: "screen" }}
            draggable={false}
          />
        </Link>

        {/* 中心文案 */}
        <div className="relative z-10 flex-1 flex flex-col justify-center">
          <h2 className="text-3xl font-black text-white leading-tight mb-4">
            让数据驱动经营增长
          </h2>
          <p className="text-white/70 text-sm leading-relaxed mb-8">
            面向京东商家的 AI 经营赋能平台<br/>
            数据上传 → 智能分析 → 经营计划 → 决策执行
          </p>
          {/* 特性列表 */}
          <div className="space-y-3">
            {[
              "经营数据上传与智能解析入库",
              "AI 多维度深度分析与经营报告",
              "月度经营计划自动生成与拆解",
              "7×24 小时 AI 经营顾问实时咨询",
            ].map((item, i) => (
              <div key={i} className="flex items-center gap-3">
                <div className="w-5 h-5 rounded-full bg-[#6adfff]/20 border border-[#6adfff]/40 flex items-center justify-center flex-shrink-0">
                  <div className="w-1.5 h-1.5 rounded-full bg-[#6adfff]" />
                </div>
                <span className="text-white/80 text-xs">{item}</span>
              </div>
            ))}
          </div>
        </div>

        {/* 底部信息 */}
        <div className="relative z-10">
          <div className="flex items-center gap-2 mb-3">
            <ShieldCheck size={14} className="text-[#6adfff]" />
            <span className="text-white/50 text-xs">已通过等保三级认证 · 数据传输全程加密</span>
          </div>
          <p className="text-white/30 text-[11.5px]">
            © 2026 京策云图 Datum Nebula · 保留所有权利
          </p>
        </div>
      </div>

      {/* 右侧登录区 */}
      <div className="flex-1 flex items-center justify-center bg-background px-6 relative">
        {/* 明暗主题切换（与 /app 分析方案页共用同一设置，localStorage 记忆） */}
        <button
          onClick={onToggleTheme}
          title={isDark ? "切换为浅色模式" : "切换为深色模式"}
          aria-label="切换明暗主题"
          className="absolute right-5 top-5 flex h-9 w-9 items-center justify-center rounded-xl border border-border bg-card text-muted-foreground hover:text-foreground hover:border-primary/40 transition-colors"
        >
          {isDark ? <Sun size={15} /> : <Moon size={15} />}
        </button>
        <div className="w-full max-w-[380px]">

          {/* 移动端 Logo */}
          <div className="lg:hidden mb-8 flex justify-center">
            <img
              src={isDark ? logoOrigin : logoLight}
              alt="京策云图 Datum Nebula"
              className="select-none block h-9 w-auto opacity-95"
              draggable={false}
            />
          </div>

          {/* 标题 */}
          <div className="mb-7">
            <h1 className="text-2xl font-black text-foreground">欢迎登录</h1>
            <p className="text-xs text-muted-foreground mt-1">登录您的商户账户，开始数据分析之旅</p>
          </div>

          {/* ── 账号密码登录 ── */}
          <div className="space-y-4">
              <div>
                <label htmlFor="login-account" className="text-xs font-medium text-foreground block mb-1.5">账号</label>
                <input
                  id="login-account"
                  type="text"
                  autoComplete="username"
                  value={account}
                  onChange={e => setAccount(e.target.value)}
                  placeholder="请输入用户名"
                  className="w-full px-3 py-2 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors"
                />
              </div>

              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <label htmlFor="login-password" className="text-xs font-medium text-foreground">密码</label>
                  <button type="button" tabIndex={-1} className="text-[11.5px] text-primary hover:underline">忘记密码？</button>
                </div>
                <div className="relative">
                  <input
                    id="login-password"
                    type={showPwd ? "text" : "password"}
                    autoComplete="current-password"
                    value={password}
                    onChange={e => setPassword(e.target.value)}
                    placeholder="请输入登录密码"
                    onKeyDown={e => e.key === "Enter" && handlePwdLogin()}
                    className="w-full pr-9 pl-3 py-2 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors"
                  />
                  <button
                    type="button"
                    tabIndex={-1}
                    aria-label={showPwd ? "隐藏密码" : "显示密码"}
                    onClick={() => setShowPwd(v => !v)}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
                  >
                    {showPwd ? <EyeOff size={13} /> : <Eye size={13} />}
                  </button>
                </div>
              </div>

              {/* 记住密码：勾选后登录成功即缓存账号密码，下次进入自动回填 */}
              <label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer select-none w-fit">
                <input
                  type="checkbox"
                  checked={rememberPwd}
                  onChange={e => setRememberPwd(e.target.checked)}
                  className="w-3.5 h-3.5 accent-indigo-500"
                />
                记住密码
              </label>

              <p className="text-[11.5px] text-muted-foreground">
                登录即表示同意
                <span className="text-primary cursor-pointer hover:underline mx-0.5">《用户服务协议》</span>
                和
                <span className="text-primary cursor-pointer hover:underline mx-0.5">《隐私政策》</span>
              </p>

              {error && (
                <div className="flex items-center gap-1.5 text-xs text-destructive bg-destructive/10 border border-destructive/20 px-3 py-2 rounded-xl">
                  {error}
                </div>
              )}

              <button
                onClick={handlePwdLogin}
                disabled={pwdLoading}
                className="w-full py-2.5 rounded-xl text-sm font-semibold text-white transition-all flex items-center justify-center gap-2 disabled:opacity-60"
                style={{ background: "linear-gradient(135deg,#6366f1 0%,#8b5cf6 50%,#a855f7 100%)", boxShadow: "0 4px 14px rgba(99,102,241,0.4)" }}
              >
                {pwdLoading
                  ? <><RefreshCw size={14} className="animate-spin" />登录中...</>
                  : <><span>登录</span><ArrowRight size={14} /></>
                }
              </button>
          </div>

          {/* 版权 */}
          <p className="text-center text-[11.5px] text-muted-foreground/50 mt-8">
            © 2026 京策云图 Datum Nebula · {APP_VERSION}
          </p>
        </div>
      </div>
    </div>
  );
};

export default Login;
