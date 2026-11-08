/**
 * FetchGuide · 采集引导（对齐用户前台 ShopLogin 的四步画像）
 * 纯展示步骤条：登录京东 → 设置行业/细分 → 一键采集 → 查看结果
 */
import { CheckCircle2, Loader2, AlertCircle } from "lucide-react";

export interface GuideStep {
  key: string;
  title: string;
  desc: string;
  state: "done" | "active" | "pending" | "error";
}

export default function FetchGuide({ steps }: { steps: GuideStep[] }) {
  return (
    <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center gap-2 mb-4">
        <span className="text-xs font-semibold text-foreground">采集引导</span>
        <span className="text-[12px] text-muted-foreground">
          完成四步即可获取昨日经营数据并自动上传
        </span>
      </div>

      <div className="space-y-1">
        {steps.map((s, idx) => (
          <div
            key={s.key}
            className={`flex items-start gap-3 px-3 py-2.5 rounded-xl transition-colors ${
              s.state === "active"
                ? "bg-primary/10 border border-primary/20"
                : s.state === "error"
                ? "bg-red-500/10 border border-red-500/20"
                : "bg-muted/30 border border-transparent"
            }`}
          >
            {/* 步骤序号 / 状态图标 */}
            <div className="mt-0.5 flex items-center justify-center w-6 h-6 rounded-full bg-muted text-[12px] font-bold text-muted-foreground shrink-0">
              {s.state === "done" ? (
                <CheckCircle2 size={14} className="text-emerald-400" />
              ) : s.state === "active" ? (
                <Loader2 size={14} className="text-primary animate-spin" />
              ) : (
                idx + 1
              )}
            </div>
            {/* 文本 */}
            <div className="min-w-0 flex-1">
              <div
                className={`text-[14px] font-semibold ${
                  s.state === "pending" ? "text-muted-foreground" : "text-foreground"
                }`}
              >
                {s.title}
              </div>
              <div className="text-[12px] text-muted-foreground leading-relaxed mt-0.5">{s.desc}</div>
            </div>
            {s.state === "error" && <AlertCircle size={13} className="text-red-400 mt-0.5 shrink-0" />}
          </div>
        ))}
      </div>
    </div>
  );
}