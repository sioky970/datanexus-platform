import { Sparkles } from "lucide-react";

interface ComingSoonProps {
  title: string;
  subtitle?: string;
  isDark?: boolean;
}

const ComingSoon = ({ title, subtitle, isDark = true }: ComingSoonProps) => {
  return (
    <div className={`h-full flex items-center justify-center ${isDark ? "bg-slate-950" : "bg-background"}`}>
      <div className="text-center max-w-md px-6">
        {/* Icon */}
        <div className="relative w-20 h-20 mx-auto mb-6">
          <div className={`absolute inset-0 rounded-full ${isDark ? "bg-indigo-500/10" : "bg-indigo-500/5"}`} />
          <div className="absolute inset-0 flex items-center justify-center">
            <Sparkles className={`w-9 h-9 ${isDark ? "text-indigo-400" : "text-indigo-600"} animate-pulse`} />
          </div>
        </div>

        {/* Title */}
        <h2 className={`text-2xl font-bold mb-3 ${isDark ? "text-white" : "text-foreground"}`}>
          {title}
        </h2>

        {/* Subtitle */}
        {subtitle && (
          <p className={`text-sm leading-relaxed mb-2 ${isDark ? "text-slate-400" : "text-muted-foreground"}`}>
            {subtitle}
          </p>
        )}

        {/* Badge */}
        <div className="inline-flex items-center gap-2 px-4 py-2 rounded-full mt-4">
          <span className={`w-2 h-2 rounded-full animate-pulse ${isDark ? "bg-indigo-400" : "bg-indigo-600"}`} />
          <span className={`text-sm font-medium ${isDark ? "text-indigo-300" : "text-indigo-600"}`}>
            敬请期待
          </span>
        </div>

        {/* Description */}
        <p className={`text-xs mt-6 ${isDark ? "text-slate-500" : "text-muted-foreground/60"}`}>
          该功能正在紧锣密鼓地开发中，我们将很快为您带来全新的体验。
        </p>
      </div>
    </div>
  );
};

export default ComingSoon;
