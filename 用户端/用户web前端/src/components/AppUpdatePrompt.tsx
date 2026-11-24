/**
 * 前端版本更新提示（2026-11-10）
 *
 * 非阻塞浮动卡片：检测到服务器已发布新前端版本时出现，用户可「立即刷新」载入新版本，
 * 或「稍后」继续当前操作（下次触发检测时仍会提示）。
 * 禁用 window.confirm / alert（浏览器开发模式下会卡死主线程）。
 */

import { RefreshCw, Rocket, X } from "lucide-react";
import { useAppUpdate } from "@/hooks/useAppUpdate";

const AppUpdatePrompt = () => {
  const { hasUpdate, dismiss } = useAppUpdate();
  if (!hasUpdate) return null;

  return (
    <div className="fixed bottom-5 right-5 z-[9999] w-[318px] popup-in rounded-2xl border border-border bg-card shadow-2xl p-4">
      <div className="flex items-start gap-2.5">
        <div className="w-9 h-9 rounded-xl bg-primary/10 flex items-center justify-center flex-shrink-0">
          <Rocket size={17} className="text-primary" />
        </div>
        <div className="flex-1 min-w-0">
          <p className="text-[13px] font-bold text-foreground">发现新版本</p>
          <p className="text-[12px] text-muted-foreground leading-relaxed mt-1">
            系统已发布新版本，刷新页面即可载入最新功能。当前页面的操作在刷新前不会丢失。
          </p>
        </div>
        <button
          onClick={dismiss}
          aria-label="稍后再说"
          className="text-muted-foreground hover:text-foreground transition-colors flex-shrink-0"
        >
          <X size={14} />
        </button>
      </div>
      <div className="flex items-center gap-2 mt-3.5">
        <button
          onClick={() => window.location.reload()}
          className="flex-1 flex items-center justify-center gap-1.5 px-3 py-2 text-[12.5px] font-medium rounded-xl bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
        >
          <RefreshCw size={12} />
          立即刷新
        </button>
        <button
          onClick={dismiss}
          className="px-3 py-2 text-[12.5px] font-medium rounded-xl border border-border text-muted-foreground hover:bg-muted transition-colors"
        >
          稍后
        </button>
      </div>
    </div>
  );
};

export default AppUpdatePrompt;
