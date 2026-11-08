/**
 * 套图方案确认弹窗组件
 *
 * 当任务状态为 CONFIRMING 时展示 promptPlanJson 方案内容，
 * 用户可编辑后确认或调整。
 */
import { useState } from "react";
import { Check, RotateCcw, Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";

interface PlanConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** 原始方案 JSON 字符串 */
  promptPlanJson: string;
  /** 确认回调 */
  onConfirm: (editedPlanJson: string) => Promise<void>;
  /** 是否正在提交 */
  loading?: boolean;
}

export default function PlanConfirmDialog({
  open,
  onOpenChange,
  promptPlanJson,
  onConfirm,
  loading = false,
}: PlanConfirmDialogProps) {
  const [editedJson, setEditedJson] = useState(promptPlanJson);
  const [parseError, setParseError] = useState<string | null>(null);

  // 尝试解析 JSON 以便美化展示
  let prettyJson = promptPlanJson;
  try {
    prettyJson = JSON.stringify(JSON.parse(promptPlanJson), null, 2);
  } catch {
    // 无法解析，保持原始
  }

  // 重置到初始值
  const handleReset = () => {
    setEditedJson(promptPlanJson);
    setParseError(null);
  };

  const handleConfirm = async () => {
    // 验证 JSON
    try {
      JSON.parse(editedJson);
      setParseError(null);
    } catch {
      setParseError("JSON 格式有误，请检查");
      return;
    }
    await onConfirm(editedJson);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-2xl max-h-[80vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>确认生成方案</DialogTitle>
          <DialogDescription>
            AI 已为您生成图片方案，您可以直接确认或编辑调整后继续。
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-xs text-muted-foreground">方案内容（JSON）</span>
            <Button
              variant="ghost"
              size="sm"
              className="h-7 text-xs gap-1"
              onClick={handleReset}
            >
              <RotateCcw size={12} />
              重置
            </Button>
          </div>

          <Textarea
            value={editedJson || prettyJson}
            onChange={(e) => {
              setEditedJson(e.target.value);
              setParseError(null);
            }}
            className="min-h-[240px] font-mono text-xs leading-relaxed"
            placeholder="方案 JSON 内容..."
          />

          {parseError && (
            <p className="text-xs text-red-400">{parseError}</p>
          )}
        </div>

        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={loading}
          >
            取消
          </Button>
          <Button onClick={handleConfirm} disabled={loading}>
            {loading ? (
              <>
                <Loader2 size={14} className="animate-spin" />
                提交中...
              </>
            ) : (
              <>
                <Check size={14} />
                确认方案
              </>
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
