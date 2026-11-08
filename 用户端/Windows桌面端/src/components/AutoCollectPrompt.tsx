/**
 * AutoCollectPrompt —— 定时自动采集的客户端内提醒（2026-11-01）
 *
 * 调度器在准备自动采集前发出 `collect-schedule-prompt` 事件：
 *   - 客户端弹窗提示「即将自动采集」，显示 10 秒倒计时；
 *   - 「立即采集」→ 立即开始本轮采集；
 *   - 「取消自动开始」→ 取消本轮（调度器 30 分钟后再次提醒）；
 *   - 倒计时结束未操作 → 按默认继续采集。
 * 调试版与发布版共用（挂载在 Index 根部）。
 */
import { useEffect, useRef, useState } from "react";
import { listen } from "@tauri-apps/api/event";
import { invoke } from "@tauri-apps/api/core";
import { AlarmClock } from "lucide-react";

export default function AutoCollectPrompt() {
  const [open, setOpen] = useState(false);
  const [left, setLeft] = useState(10);
  const [busy, setBusy] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    if (!("__TAURI__" in window)) return;
    let un: (() => void) | undefined;
    listen<{ seconds?: number }>("collect-schedule-prompt", (e) => {
      const seconds = Number(e.payload?.seconds ?? 10) || 10;
      setLeft(seconds);
      setBusy(false);
      setOpen(true);
    })
      .then((fn) => {
        un = fn;
      })
      .catch(() => {});
    return () => un?.();
  }, []);

  useEffect(() => {
    if (!open) return;
    if (timerRef.current) window.clearInterval(timerRef.current);
    timerRef.current = window.setInterval(() => {
      setLeft((v) => {
        if (v <= 1) {
          window.clearInterval(timerRef.current!);
          timerRef.current = null;
          setOpen(false);
          return 0;
        }
        return v - 1;
      });
    }, 1000);
    return () => {
      if (timerRef.current) window.clearInterval(timerRef.current);
      timerRef.current = null;
    };
  }, [open]);

  const respond = async (approve: boolean) => {
    if (busy) return;
    setBusy(true);
    try {
      await invoke("platform_collect_schedule_respond", { approve });
    } catch {
      /* 忽略：调度器可能已超时恢复 */
    }
    setBusy(false);
    setOpen(false);
  };

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
      <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
        <div className="flex items-center gap-2">
          <AlarmClock size={18} className="text-primary" />
          <h3 className="text-sm font-bold text-foreground">即将自动采集今日数据</h3>
        </div>
        <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
          系统检测到昨日数据尚未采集，将在
          <span className="mx-1 font-bold text-primary tabular-nums">{left}</span>
          秒后自动开始采集。
        </p>
        <p className="mt-1 text-[11.5px] text-muted-foreground/70">
          点「立即采集」立刻开始；点「取消自动开始」则跳过本轮（30 分钟后会再次提醒）。
        </p>
        <div className="mt-5 flex items-center justify-end gap-2">
          <button
            onClick={() => respond(false)}
            disabled={busy}
            className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors disabled:opacity-50"
          >
            取消自动开始
          </button>
          <button
            onClick={() => respond(true)}
            disabled={busy}
            className="px-4 py-2 text-xs font-semibold rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity disabled:opacity-50"
          >
            立即采集
          </button>
        </div>
      </div>
    </div>
  );
}
