/**
 * EngineStatusBar · 采集连接状态条（页面级精简版）
 *
 * 只展示业务用户关心的两件事：采集引擎是否就绪、京东账号是否已登录，
 * 并提供「登录京东」入口。PID/端口/版本/手动启停等技术细节收敛在
 * 设置页的「采集引擎」完整面板（EngineStatusPanel）中。
 */
import { useCallback, useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { Boxes, Loader2, LogIn, AlertTriangle, RefreshCw, Store } from "lucide-react";

interface SidecarStatus {
  running: boolean;
  healthy: boolean;
  lastError: string | null;
}

interface JdStatus {
  loginState: string;
  shopName: string;
  shopId: string;
  merchantId: string;
}

export default function EngineStatusBar() {
  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  const [status, setStatus] = useState<SidecarStatus | null>(null);
  const [jd, setJd] = useState<JdStatus | null>(null);
  const [loginBusy, setLoginBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    if (!isTauri) return;
    try {
      const s = await invoke<SidecarStatus>("sidecar_status");
      setStatus(s);
      setJd(s.running ? await invoke<JdStatus>("sidecar_jd_status").catch(() => null) : null);
      setError(null);
    } catch (e) {
      setError(typeof e === "string" ? e : "无法连接采集引擎");
    }
  }, [isTauri]);

  useEffect(() => {
    void refresh();
    const timer = window.setInterval(() => void refresh(), 2500);
    return () => window.clearInterval(timer);
  }, [refresh]);

  /** 发起京东扫码登录（在弹出的真实浏览器窗口中扫码，已有有效登录态会直接复用免扫码） */
  const handleJdLogin = async () => {
    setLoginBusy(true);
    setError(null);
    try {
      await invoke("sidecar_jd_login");
    } catch (e) {
      setError(typeof e === "string" ? e : "唤起登录窗口失败");
    } finally {
      setLoginBusy(false);
      void refresh();
    }
  };

  const engineText = !status ? "检测中" : status.running ? (status.healthy ? "运行中" : "启动中") : "已停止";
  const engineOn = !!status?.running;

  const jdLoggedIn = !!jd && (jd.loginState === "logged_in" || !!jd.shopName || !!jd.shopId);
  const jdText = jdLoggedIn
    ? `已登录：${jd?.shopName || "京东商家"}`
    : jd?.loginState === "waiting_scan"
      ? "等待扫码（已弹出窗口）"
      : jd?.loginState === "scanned"
        ? "已扫码，确认中"
        : "未登录";
  const jdWaiting = jd?.loginState === "waiting_scan" || jd?.loginState === "scanned";

  const errMsg = error || status?.lastError || null;

  return (
    <div className="bg-card border border-border rounded-2xl px-5 py-4 shadow-card">
      <div className="flex items-center gap-4 flex-wrap">
        {/* 引擎状态 */}
        <div className="flex items-center gap-2 min-w-0">
          <Boxes size={14} className="text-primary shrink-0" />
          <span className="text-[13px] text-muted-foreground shrink-0">采集引擎</span>
          <span
            className={`flex items-center gap-1.5 text-[13px] font-medium ${
              engineOn ? (status?.healthy ? "text-emerald-400" : "text-amber-400") : "text-muted-foreground"
            }`}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full ${
                engineOn ? (status?.healthy ? "bg-emerald-400 animate-pulse" : "bg-amber-400 animate-pulse") : "bg-muted-foreground/50"
              }`}
            />
            {engineText}
          </span>
        </div>

        {/* 分隔线 */}
        <span className="h-4 w-px bg-border shrink-0" />

        {/* 京东登录态 */}
        <div className="flex items-center gap-2 min-w-0 flex-1">
          <Store size={14} className="text-primary shrink-0" />
          <span className="text-[13px] text-muted-foreground shrink-0">京东账号</span>
          <span
            className={`text-[13px] font-medium truncate ${
              jdWaiting ? "text-amber-400" : jdLoggedIn ? "text-emerald-400" : "text-muted-foreground"
            }`}
          >
            {jdText}
          </span>
        </div>

        {/* 操作区 */}
        <div className="flex items-center gap-2 shrink-0 ml-auto">
          <button
            onClick={() => void refresh()}
            disabled={!isTauri}
            className="p-2 rounded-lg text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
            title="刷新状态"
          >
            <RefreshCw size={13} />
          </button>
          <button
            onClick={handleJdLogin}
            disabled={!isTauri || !status?.healthy || loginBusy}
            className={`flex items-center gap-1.5 px-3.5 py-2 text-[13px] font-semibold rounded-xl transition-colors disabled:opacity-50 disabled:cursor-not-allowed ${
              jdLoggedIn
                ? "border border-border text-foreground hover:bg-muted"
                : "bg-primary text-primary-foreground hover:bg-primary/90"
            }`}
            title="在弹出的浏览器窗口中扫码登录京东商家后台"
          >
            {loginBusy ? <Loader2 size={13} className="animate-spin" /> : <LogIn size={13} />}
            {loginBusy ? "唤起中..." : jdLoggedIn ? "重新登录" : "登录京东"}
          </button>
        </div>
      </div>

      {/* 异常信息（引擎报错时内联提示） */}
      {errMsg && (
        <div className="mt-3 flex items-center gap-2 px-3 py-2 rounded-lg bg-red-500/10 text-red-400 text-[13px]">
          <AlertTriangle size={13} className="shrink-0" />
          <span className="break-words">{errMsg}</span>
        </div>
      )}
    </div>
  );
}
