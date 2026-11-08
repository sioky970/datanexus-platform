import { BrainCircuit } from "lucide-react";

interface FloatingActionButtonProps {
  onNavigate?: (page: string) => void;
}

const FloatingActionButton = ({ onNavigate = () => {} }: FloatingActionButtonProps) => {
  return (
    <button
      data-cmp="AIReportFAB"
      onClick={() => onNavigate("ai-report")}
      title="AI 报表分析 · AI Report Analysis"
      className="fixed bottom-8 right-8 z-50 flex items-center gap-2 group"
    >
      {/* 文字标签（始终可见） */}
      <span className="text-xs font-semibold text-foreground bg-card border border-border rounded-lg px-3 py-2 shadow-card whitespace-nowrap">
        AI 报表分析
      </span>

      {/* 主按钮 */}
      <div className="relative w-14 h-14 rounded-full gradient-primary text-primary-foreground shadow-custom flex items-center justify-center transition-all duration-300 hover:scale-110 hover:shadow-primary/30 hover:shadow-lg">
        {/* 脉冲动效 */}
        <span className="absolute inset-0 rounded-full bg-primary/20 animate-ping" style={{ animationDuration: "2s" }} />
        <BrainCircuit size={24} className="relative z-10" />
      </div>
    </button>
  );
};

export default FloatingActionButton;
