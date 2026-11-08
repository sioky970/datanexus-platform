/**
 * ManualAnalyzeButton · 手动分析按钮
 *
 * 用于商品中心等页面，点击后强制重新拉取已入库数据并刷新图表/表格。
 * 状态反馈：手动分析 → 分析中...（spinner）→ 已刷新（✓，1.5s）→ 手动分析
 *
 * 与原「刷新」按钮的区别：primary 色更醒目，且带完成反馈，作为页面的主操作入口。
 */
import { useEffect, useState } from "react";
import { Sparkles, Loader2, Check } from "lucide-react";

interface Props {
  /** 点击后触发的拉取/刷新回调（通常是 useOperationData 的 reload） */
  onAnalyze: () => void;
  /** 是否正在拉取数据（useOperationData 的 loading） */
  loading: boolean;
}

export default function ManualAnalyzeButton({ onAnalyze, loading }: Props) {
  // clicked: 用户点击后才跟踪 loading 完成，避免页面初次加载 loading=true→false 时误触发反馈
  const [clicked, setClicked] = useState(false);
  const [justDone, setJustDone] = useState(false);

  useEffect(() => {
    if (clicked && !loading) {
      setJustDone(true);
      setClicked(false);
      const t = setTimeout(() => setJustDone(false), 1500);
      return () => clearTimeout(t);
    }
  }, [clicked, loading]);

  const handleClick = () => {
    setClicked(true);
    onAnalyze();
  };

  return (
    <button
      onClick={handleClick}
      disabled={loading}
      className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-60 ${
        justDone
          ? "bg-emerald-500 text-white"
          : "bg-primary text-primary-foreground hover:bg-primary/90"
      }`}
    >
      {loading ? (
        <Loader2 size={13} className="animate-spin" />
      ) : justDone ? (
        <Check size={13} />
      ) : (
        <Sparkles size={13} />
      )}
      {loading ? "分析中..." : justDone ? "已刷新" : "手动分析"}
    </button>
  );
}
