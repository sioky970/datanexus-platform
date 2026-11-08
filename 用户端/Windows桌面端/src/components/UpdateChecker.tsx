import { useEffect, useRef, useState, useCallback } from "react";
import { check, type Update } from "@tauri-apps/plugin-updater";
import { invoke } from "@tauri-apps/api/core";
import { Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "./ui/dialog";
import { Button } from "./ui/button";

type Phase = "idle" | "prompt" | "downloading" | "installing";

/** 手动检查更新事件名（设置页「立即更新」派发，本组件统一处理弹窗与安装） */
export const CHECK_UPDATE_EVENT = "datanexus-check-update";

/**
 * 在线自动更新（唯一入口）：应用启动后静默检查平台更新清单（latest.json），
 * 发现新版本 → 弹窗提示「立即更新 / 稍后」：
 *   · 立即更新：自动下载安装包 → 覆盖安装 → 自动重启；
 *   · 稍后：本次不更新，下次启动客户端时再次弹窗提示（不做「跳过版本」记忆）。
 * 设置页「立即更新」通过 CHECK_UPDATE_EVENT 复用本组件，避免多套弹窗。
 */
export const UpdateChecker = () => {
  const [phase, setPhase] = useState<Phase>("idle");
  const [newVersion, setNewVersion] = useState("");
  const [notes, setNotes] = useState("");
  const [downloadedBytes, setDownloadedBytes] = useState(0);
  const updateRef = useRef<Update | null>(null);
  const busyRef = useRef(false);
  const startedRef = useRef(false);

  const startCheck = useCallback(async () => {
    if (busyRef.current) return;
    busyRef.current = true;
    try {
      const update = await check();
      if (!update) return;
      updateRef.current = update;
      setNewVersion(update.version);
      setNotes((update.body || "本次更新包含功能优化与问题修复。").trim());
      setPhase("prompt");
    } catch (err) {
      // 更新检测失败静默处理，不影响主流程
      console.warn("[更新] 检测失败", err);
    } finally {
      busyRef.current = false;
    }
  }, []);

  useEffect(() => {
    // 仅在 Tauri 运行时检测；浏览器预览环境下跳过
    const isTauri = "__TAURI_INTERNALS__" in window;
    if (!isTauri || startedRef.current) return;
    startedRef.current = true;
    void startCheck();
    // 设置页「立即更新」派发事件时复用同一检查与安装流程
    const onManualCheck = () => {
      if (!busyRef.current) void startCheck();
    };
    window.addEventListener(CHECK_UPDATE_EVENT, onManualCheck);
    return () => window.removeEventListener(CHECK_UPDATE_EVENT, onManualCheck);
  }, [startCheck]);

  const handleDownload = async () => {
    setPhase("downloading");
    setDownloadedBytes(0);
    try {
      const update = updateRef.current || (await check());
      if (!update) {
        setPhase("idle");
        return;
      }
      await update.downloadAndInstall((event) => {
        if (event.event === "Progress") {
          setDownloadedBytes((prev) => prev + event.data.chunkLength);
        }
        // Windows 安装阶段由插件回调 Started/Finished，统一进入 installing 态
        if (event.event === "Finished") setPhase("installing");
      });
      setPhase("installing");
      setTimeout(async () => {
        try {
          await invoke("app_restart");
        } catch {
          /* 重启失败时用户可手动打开 */
        }
      }, 800);
    } catch (err) {
      console.warn("[更新] 下载或安装失败", err);
      setPhase("prompt");
    }
  };

  const close = () => {
    if (phase === "downloading" || phase === "installing") return;
    // 「稍后」：不记忆，下次启动客户端再次提示
    setPhase("idle");
  };

  return (
    <Dialog open={phase !== "idle"} onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-w-md">
        {phase === "prompt" && (
          <>
            <DialogHeader>
              <DialogTitle>发现新版本 v{newVersion}</DialogTitle>
              <DialogDescription className="whitespace-pre-wrap text-left">
                {notes}
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={close}>
                稍后再说
              </Button>
              <Button onClick={handleDownload}>立即更新</Button>
            </DialogFooter>
          </>
        )}
        {(phase === "downloading" || phase === "installing") && (
          <>
            <DialogHeader>
              <DialogTitle>
                {phase === "downloading" ? `正在下载 v${newVersion}…` : "正在安装并重启…"}
              </DialogTitle>
              <DialogDescription>
                {phase === "downloading"
                  ? "下载完成后将自动覆盖安装并重启客户端"
                  : "正在应用新版本，请稍候"}
              </DialogDescription>
            </DialogHeader>
            <div className="flex items-center gap-3 py-2">
              <Loader2 className="h-5 w-5 animate-spin text-primary" />
              <p className="text-sm text-muted-foreground">
                {phase === "installing"
                  ? "正在应用新版本，请稍候…"
                  : `正在下载，已获取 ${(downloadedBytes / 1024 / 1024).toFixed(1)} MB`}
              </p>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
};
