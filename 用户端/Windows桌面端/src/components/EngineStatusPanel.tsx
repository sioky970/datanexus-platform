/**
 * EngineStatusPanel · 采集引擎状态面板（正式用户可见）
 *
 * 采集引擎为 sidecar 子进程（Node + Playwright Chromium），浏览器与采集动作
 * 全部在 sidecar 内完成；本面板提供引擎启停、京东扫码登录、采集状态展示。
 * 端口/PID/版本等后台细节折叠在「引擎详情」中，不打扰正式用户。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  Boxes,
  Loader2,
  Play,
  Square,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  LogIn,
  ChevronDown,
} from "lucide-react";

interface SidecarStatus {
  running: boolean;
  healthy: boolean;
  pid: number | null;
  port: number | null;
  version: string | null;
  restarts: number;
  lastError: string | null;
}

interface RunStatus {
  busy: boolean;
}

interface JdStatus {
  account: string;
  launched: boolean;
  loginState: string;
  qrReady: boolean;
  shopId: string;
  merchantId: string;
  shopName: string;
  lastError: string;
}

const EMPTY_STATUS: SidecarStatus = {
  running: false,
  healthy: false,
  pid: null,
  port: null,
  version: null,
  restarts: 0,
  lastError: null,
};

export default function EngineStatusPanel() {
  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  const [status, setStatus] = useState<SidecarStatus>(EMPTY_STATUS);
  const [runBusy, setRunBusy] = useState(false);
  const [jdStatus, setJdStatus] = useState<JdStatus | null>(null);
  const [busy, setBusy] = useState<"start" | "stop" | "login" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const firstLoaded = useRef(false);

  const refresh = useCallback(async () => {
    if (!isTauri) return;
    try {
      const s = await invoke<SidecarStatus>("sidecar_status");
      setStatus(s);
      firstLoaded.current = true;
      const j = s.running
        ? await invoke<JdStatus>("sidecar_jd_status").catch(() => null)
        : null;
      setJdStatus(j);
      setError(null);
    } catch (e) {
      setError(String(e));
    }
  }, [isTauri]);

  useEffect(() => {
    void refresh();
    const timer = window.setInterval(() => void refresh(), 2000);
    return () => window.clearInterval(timer);
  }, [refresh]);

  const handleStart = async () => {
    setBusy("start");
    setError(null);
    try {
      await invoke<SidecarStatus>("sidecar_start");
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(null);
      void refresh();
    }
  };

  const handleStop = async () => {
    setBusy("stop");
    setError(null);
    try {
      await invoke<SidecarStatus>("sidecar_stop");
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(null);
      void refresh();
    }
  };

  /** 发起京东扫码登录（在 sidecar 的 Playwright Chromium 真窗口中扫码） */
  const handleJdLogin = async () => {
    setBusy("login");
    setError(null);
    try {
      await invoke("sidecar_jd_login");
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(null);
      void refresh();
    }
  };

  const loggedIn = !!jdStatus && (jdStatus.loginState === "logged_in" || !!(jdStatus.shopName || jdStatus.shopId));

  const buttonClass =
    "flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-xl border border-border hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed";

  return (
    <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2">
          <Boxes size={14} className="text-primary" />
          <span className="text-xs font-semibold text-foreground">采集引擎</span>
          <span
            className={`px-1.5 py-0.5 rounded-md text-[11px] font-medium ${
              status.healthy
                ? "bg-emerald-500/10 text-emerald-400"
                : status.running
                ? "bg-amber-500/10 text-amber-400"
                : "bg-muted text-muted-foreground"
            }`}
          >
            {status.running ? (status.healthy ? "运行中" : "启动中") : "已停止"}
          </span>
        </div>
        <div className="flex items-center gap-2">
          <button onClick={() => void refresh()} disabled={!isTauri} className={buttonClass}>
            <RefreshCw size={13} />
            刷新
          </button>
          <button
            onClick={handleStart}
            disabled={!isTauri || busy !== null || status.running}
            className={buttonClass}
          >
            {busy === "start" ? <Loader2 size={13} className="animate-spin" /> : <Play size={13} />}
            {busy === "start" ? "启动中..." : "启动引擎"}
          </button>
          <button
            onClick={handleStop}
            disabled={!isTauri || busy !== null || !status.running}
            className={buttonClass}
          >
            {busy === "stop" ? <Loader2 size={13} className="animate-spin" /> : <Square size={13} />}
            {busy === "stop" ? "停止中..." : "停止"}
          </button>
          <button
            onClick={handleJdLogin}
            disabled={!isTauri || !status.healthy || busy !== null}
            className={buttonClass}
            title="在弹出的 Chromium 真实窗口中扫码登录京东商家后台"
          >
            {busy === "login" ? <Loader2 size={13} className="animate-spin" /> : <LogIn size={13} />}
            {busy === "login" ? "唤起中..." : loggedIn ? "重新登录京东" : "登录京东"}
          </button>
        </div>
      </div>

      {/* 京东登录态 */}
      {jdStatus && (
        <div className="mb-2 px-3 py-2 rounded-xl bg-muted/40 text-[13px] leading-relaxed">
          {loggedIn ? (
            <div className="text-emerald-400">
              京东已登录：{jdStatus.shopName || "（未取到店铺名）"} · 店铺ID {jdStatus.shopId || jdStatus.merchantId || "-"}
            </div>
          ) : (
            <div className="text-amber-400">
              {jdStatus.loginState === "waiting_scan"
                ? "京东登录：请在弹出的 Chromium 窗口中扫码（二维码已就绪）"
                : jdStatus.loginState === "scanned"
                ? "京东登录：已扫码，等待确认..."
                : "京东未登录——采集前需先完成京东扫码登录"}
            </div>
          )}
        </div>
      )}

      {error && (
        <div className="mb-2 flex items-center gap-2 px-3 py-2 rounded-lg bg-red-500/10 text-red-400 text-[13px]">
          <AlertTriangle size={13} />
          {error}
        </div>
      )}

      {status.lastError && !error && (
        <div className="mb-2 flex items-center gap-2 px-3 py-2 rounded-lg bg-amber-500/10 text-amber-400 text-[13px]">
          <AlertTriangle size={13} />
          {status.lastError}
        </div>
      )}

      {status.healthy && !error && !status.lastError && (
        <div className="mb-2 flex items-center gap-2 px-3 py-2 rounded-lg bg-emerald-500/10 text-emerald-400 text-[13px]">
          <CheckCircle2 size={13} />
          sidecar 已就绪，采集引擎正常运行。
        </div>
      )}

      {/* 引擎详情（端口/PID/版本等后台细节折叠） */}
      <details className="rounded-xl border border-border bg-muted/20 overflow-hidden" open={detailsOpen}>
        <summary
          onClick={(e) => {
            e.preventDefault();
            setDetailsOpen(!detailsOpen);
          }}
          className="flex items-center gap-1.5 px-3 py-2 text-[12px] text-muted-foreground cursor-pointer select-none hover:bg-muted/40"
        >
          <ChevronDown size={12} className={`transition-transform ${detailsOpen ? "" : "-rotate-90"}`} />
          引擎详情（端口 / PID / 版本）
        </summary>
        <div className="px-3 pb-3 grid grid-cols-2 sm:grid-cols-4 gap-2">
          <div className="px-2 py-1.5 rounded-lg bg-muted/40">
            <div className="text-[11px] text-muted-foreground">PID</div>
            <div className="text-xs font-semibold text-foreground">{status.pid ?? "—"}</div>
          </div>
          <div className="px-2 py-1.5 rounded-lg bg-muted/40">
            <div className="text-[11px] text-muted-foreground">本地端口</div>
            <div className="text-xs font-semibold text-foreground">{status.port ?? "—"}</div>
          </div>
          <div className="px-2 py-1.5 rounded-lg bg-muted/40">
            <div className="text-[11px] text-muted-foreground">版本</div>
            <div className="text-xs font-semibold text-foreground">{status.version ?? "—"}</div>
          </div>
          <div className="px-2 py-1.5 rounded-lg bg-muted/40">
            <div className="text-[11px] text-muted-foreground">自动重启</div>
            <div className="text-xs font-semibold text-foreground">{status.restarts} 次</div>
          </div>
        </div>
      </details>

      {!firstLoaded.current && !isTauri && (
        <div className="mt-2 flex items-center gap-2 px-3 py-2 rounded-lg bg-muted/50 text-muted-foreground text-[13px]">
          <AlertTriangle size={13} />
          当前不在 Tauri 环境中（浏览器预览），无法操作采集引擎。
        </div>
      )}
    </div>
  );
}