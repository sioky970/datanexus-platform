import { useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  Eye, EyeOff, User, LockKeyhole, Loader2, ArrowRight,
  AlertTriangle, Radar, Sun, Moon,
} from "lucide-react";
import { useTheme } from "../hooks/useTheme";

interface LoginProps {
  onLogin: (data: any) => void;
  serverUrl?: string;
}

const Login = ({ onLogin }: LoginProps) => {
  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;
  const { isDark, toggleTheme } = useTheme();

  const [account, setAccount] = useState("");
  const [password, setPassword] = useState("");
  const [showPwd, setShowPwd] = useState(false);
  // 记住密码 / 打开程序自动登录（默认勾选）
  const [rememberPwd, setRememberPwd] = useState(true);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const handleLogin = async () => {
    setError("");
    if (!account.trim()) { setError("请输入账号"); return; }
    if (!password) { setError("请输入密码"); return; }

    // 非 Tauri（浏览器调试）：仅提示，不发起真实登录
    if (!isTauri) {
      setError("当前为浏览器预览模式，请通过 Tauri 客户端登录");
      return;
    }

    setLoading(true);
    try {
      const data = await invoke("platform_login", {
        username: account.trim(),
        password,
      });
      // 保存「记住密码 / 自动登录」设置（失败不影响登录）
      try {
        await invoke("platform_set_auto_login", {
          remember: rememberPwd,
          username: account.trim(),
          password,
        });
      } catch {}
      onLogin(data);
    } catch (e: any) {
      setError(typeof e === "string" ? e : (e?.message || "登录失败"));
    } finally {
      setLoading(false);
    }
  };

  const inputBase =
    "w-full px-3.5 py-2.5 text-[15px] rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors";

  return (
    <div className="relative flex h-screen w-full items-center justify-center bg-background p-6">
      {/* 明暗主题切换（与主界面共用 datanexus-theme，登录后保持一致） */}
      <button
        onClick={toggleTheme}
        title={isDark ? "切换为浅色模式" : "切换为深色模式"}
        aria-label="切换明暗主题"
        className="absolute right-6 top-6 flex h-9 w-9 items-center justify-center rounded-xl border border-border bg-card text-muted-foreground hover:text-foreground hover:border-primary/40 transition-colors"
      >
        {isDark ? <Sun size={15} /> : <Moon size={15} />}
      </button>
      <div className="w-full max-w-[380px]">

        {/* Logo + 标题 */}
        <div className="flex flex-col items-center mb-8">
          <div className="w-14 h-14 rounded-2xl bg-primary/10 flex items-center justify-center mb-4 shadow-card">
            <Radar size={26} className="text-primary" />
          </div>
          <h1 className="text-xl font-black text-foreground">京策云图 · 采集工具</h1>
          <p className="text-[13px] text-muted-foreground mt-1.5">
            登录商户账号 · 采集并上传店铺数据
          </p>
        </div>

        {/* 登录卡片 */}
        <div className="bg-card border border-border rounded-2xl p-6 shadow-card space-y-4">
          {/* 账号 */}
          <div>
            <label className="text-xs font-medium text-foreground block mb-1.5">账号</label>
            <div className="relative">
              <User size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
              <input
                type="text"
                value={account}
                onChange={e => setAccount(e.target.value)}
                placeholder="请输入商户账号"
                autoFocus
                className={`${inputBase} pl-9`}
              />
            </div>
          </div>

          {/* 密码 */}
          <div>
            <label className="text-xs font-medium text-foreground block mb-1.5">密码</label>
            <div className="relative">
              <LockKeyhole size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
              <input
                type={showPwd ? "text" : "password"}
                value={password}
                onChange={e => setPassword(e.target.value)}
                placeholder="请输入登录密码"
                onKeyDown={e => e.key === "Enter" && handleLogin()}
                className={`${inputBase} pl-9 pr-9`}
              />
              <button
                type="button"
                onClick={() => setShowPwd(v => !v)}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
              >
                {showPwd ? <EyeOff size={14} /> : <Eye size={14} />}
              </button>
            </div>
          </div>

          {/* 记住密码 / 打开程序自动登录 */}
          <label className="flex items-center gap-2 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={rememberPwd}
              onChange={e => setRememberPwd(e.target.checked)}
              className="w-3.5 h-3.5 accent-primary"
            />
            <span className="text-[13px] text-muted-foreground">
              记住密码，打开程序自动登录
            </span>
          </label>

          {/* 错误提示 */}
          {error && (
            <div className="flex items-center gap-2 text-xs text-destructive bg-destructive/10 border border-destructive/20 px-3 py-2 rounded-xl">
              <AlertTriangle size={12} className="flex-shrink-0" />
              {error}
            </div>
          )}

          {/* 登录按钮 */}
          <button
            onClick={handleLogin}
            disabled={loading}
            className="w-full py-2.5 rounded-xl text-sm font-semibold text-white transition-all flex items-center justify-center gap-2 disabled:opacity-60 disabled:cursor-not-allowed"
            style={{ background: "linear-gradient(135deg,#6366f1 0%,#8b5cf6 100%)", boxShadow: "0 4px 14px rgba(99,102,241,0.4)" }}
          >
            {loading
              ? <><Loader2 size={14} className="animate-spin" />登录中...</>
              : <><span>登 录</span><ArrowRight size={14} /></>
            }
          </button>
        </div>

        {/* 底部提示 */}
        <div className="mt-6 flex items-center justify-center gap-1.5 text-[12px] text-muted-foreground/70">
          <Radar size={11} />
          客户端仅用于数据采集与上传 · 数据分析请在平台查看
        </div>
        {!isTauri && (
          <p className="mt-2 text-center text-[12px] text-warning">
            浏览器预览模式：登录需在 Tauri 客户端中进行
          </p>
        )}
        <p className="text-center text-[12px] text-muted-foreground/50 mt-4">
          © 2026 京策云图 DataNexus · 保留所有权利
        </p>
      </div>
    </div>
  );
};

export default Login;
