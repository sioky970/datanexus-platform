import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { AlertTriangle, Copy, FileText } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "./ui/dialog";
import { Button } from "./ui/button";

/** 采集失败信息（error 为引擎返回的失败原因；failedPages/totalPages 可选） */
export interface CollectFailureInfo {
  error: string;
  failedPages?: number;
  totalPages?: number;
}

/**
 * 采集失败提示框（2026-11-04）：非阻塞弹窗（禁用原生 confirm/alert）。
 * 失败时询问「是否查看采集日志」，可按需在此查看 sidecar 引擎日志（最多 500 条）并一键复制，
 * 便于用户把日志发给客服分析；失败现场（截图 / 页面摘录）已由引擎自动上报平台。
 */
export const CollectFailureDialog = ({
  info,
  onClose,
  onOpenLogs,
}: {
  info: CollectFailureInfo | null;
  onClose: () => void;
  /** 页面已有日志面板时，点击「查看采集日志」直接展开页面日志（不在此重复展示） */
  onOpenLogs?: () => void;
}) => {
  const [showLogs, setShowLogs] = useState(false);
  const [logLines, setLogLines] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!info) {
      setShowLogs(false);
      setLogLines([]);
      setCopied(false);
    }
  }, [info]);

  const loadLogs = async () => {
    setLoading(true);
    try {
      const lines = await invoke<string[]>("sidecar_logs", { tail: 500 });
      setLogLines(Array.isArray(lines) ? lines : []);
    } catch {
      setLogLines(["（读取采集日志失败，请稍后重试或在设置页查看日志）"]);
    } finally {
      setLoading(false);
    }
  };

  const handleViewLogs = async () => {
    if (onOpenLogs) {
      onOpenLogs();
      return;
    }
    setShowLogs(true);
    await loadLogs();
  };

  const handleCopy = async () => {
    const text = [
      `采集失败：${info?.error || "未知错误"}`,
      info?.failedPages ? `失败页面：${info.failedPages}/${info.totalPages ?? "?"}` : "",
      "----- 采集日志（sidecar，最近 500 条）-----",
      ...logLines,
    ]
      .filter(Boolean)
      .join("\n");
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* 剪贴板不可用时静默 */
    }
  };

  return (
    <Dialog open={!!info} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 text-amber-500" />
            采集未完全成功
          </DialogTitle>
          <DialogDescription className="text-left whitespace-pre-wrap">
            {info?.error || "采集完成，但存在失败页面。"}
            {info?.failedPages ? `（失败 ${info.failedPages}/${info.totalPages ?? "?"} 页）` : ""}
          </DialogDescription>
        </DialogHeader>

        {showLogs && (
          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <FileText className="h-3.5 w-3.5 text-muted-foreground" />
              <span className="text-xs text-muted-foreground">
                采集引擎日志（最近 {logLines.length} 条{loading ? "，加载中…" : ""}）
              </span>
              <Button
                variant="outline"
                size="sm"
                className="ml-auto h-7 px-2 text-xs"
                onClick={handleCopy}
                disabled={loading || logLines.length === 0}
              >
                <Copy className="mr-1 h-3 w-3" />
                {copied ? "已复制" : "复制日志"}
              </Button>
            </div>
            <pre className="max-h-72 overflow-auto rounded-lg border bg-muted/40 p-3 text-[11.5px] leading-relaxed whitespace-pre-wrap break-all">
              {loading ? "正在读取采集日志…" : logLines.length ? logLines.join("\n") : "暂无日志"}
            </pre>
          </div>
        )}

        <DialogFooter>
          <span className="mr-auto text-[11.5px] text-muted-foreground">
            失败截图与页面数据已自动上报平台，客服可据此定位
          </span>
          <Button variant="outline" onClick={onClose}>
            关闭
          </Button>
          {!showLogs && (
            <Button onClick={handleViewLogs}>查看采集日志</Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};
