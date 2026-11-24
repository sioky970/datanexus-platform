/**
 * 前端版本更新检测（2026-11-10）
 *
 * 构建时 vite 会生成 `dist/version.json`（含本次构建唯一 buildId），并把同一个 buildId
 * 注入到运行中的代码里（`__APP_BUILD_ID__`）。页面定期拉取 version.json 比对：
 * 不一致说明服务器已发布新前端版本 → 返回 hasUpdate，由 AppUpdatePrompt 弹窗提示，
 * 用户确认后刷新页面载入新版本（不自动刷新，避免打断正在阅读/操作的用户）。
 *
 * - 开发模式（vite dev）不检测；
 * - 每 5 分钟检测一次，页面回到前台 / 窗口聚焦时立即补检；
 * - 网络异常静默忽略，等下一轮。
 */

import { useEffect, useState } from "react";
import { APP_BASE } from "@/lib/build-env";

const CHECK_INTERVAL_MS = 5 * 60 * 1000;
const BUILD_ID: string = typeof __APP_BUILD_ID__ === "string" ? __APP_BUILD_ID__ : "";

export function useAppUpdate() {
  const [newBuildId, setNewBuildId] = useState("");

  useEffect(() => {
    if (!BUILD_ID || import.meta.env.DEV) return;
    let cancelled = false;
    let timer = 0;

    const check = async () => {
      try {
        // 测试版部署在 /test/ 子路径，必须跟构建基路径取，否则会读到正式版的 version.json
        const res = await fetch(`${APP_BASE}version.json?_t=${Date.now()}`, { cache: "no-store" });
        if (!res.ok) return;
        const data = (await res.json()) as { buildId?: string };
        const remote = String(data?.buildId ?? "");
        if (!cancelled && remote && remote !== BUILD_ID) setNewBuildId(remote);
      } catch {
        // 网络异常忽略，下一轮再试
      }
    };

    void check();
    timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void check();
    }, CHECK_INTERVAL_MS);

    const onVisible = () => {
      if (document.visibilityState === "visible") void check();
    };
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("focus", onVisible);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("focus", onVisible);
    };
  }, []);

  return { hasUpdate: Boolean(newBuildId), dismiss: () => setNewBuildId("") };
}
