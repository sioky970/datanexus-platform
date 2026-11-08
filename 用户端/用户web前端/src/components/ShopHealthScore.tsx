import { useState } from "react";
import {
  RadarChart, Radar, PolarGrid, PolarAngleAxis, ResponsiveContainer,
  Tooltip,
} from "recharts";
import { DataHint } from "@/components/DataHint";
import { ShieldCheck, TrendingUp, TrendingDown, Minus } from "lucide-react";

interface ShopHealthScoreProps {
  isDark?: boolean;
}

type Period = "1d" | "7d" | "15d";

// 各维度在不同对比周期的历史分数（模拟）
const dimensionData: Record<Period, Array<{ subject: string; subjectEn: string; score: number; prev: number }>> = {
  "1d": [
    { subject: "商品质量", subjectEn: "Quality",   score: 88, prev: 85 },
    { subject: "服务体验", subjectEn: "Service",   score: 92, prev: 90 },
    { subject: "物流时效", subjectEn: "Logistics", score: 76, prev: 80 },
    { subject: "营销效果", subjectEn: "Marketing", score: 81, prev: 74 },
    { subject: "内容运营", subjectEn: "Content",   score: 68, prev: 65 },
    { subject: "价格竞争", subjectEn: "Pricing",   score: 73, prev: 75 },
  ],
  "7d": [
    { subject: "商品质量", subjectEn: "Quality",   score: 88, prev: 82 },
    { subject: "服务体验", subjectEn: "Service",   score: 92, prev: 87 },
    { subject: "物流时效", subjectEn: "Logistics", score: 76, prev: 83 },
    { subject: "营销效果", subjectEn: "Marketing", score: 81, prev: 69 },
    { subject: "内容运营", subjectEn: "Content",   score: 68, prev: 61 },
    { subject: "价格竞争", subjectEn: "Pricing",   score: 73, prev: 78 },
  ],
  "15d": [
    { subject: "商品质量", subjectEn: "Quality",   score: 88, prev: 79 },
    { subject: "服务体验", subjectEn: "Service",   score: 92, prev: 84 },
    { subject: "物流时效", subjectEn: "Logistics", score: 76, prev: 88 },
    { subject: "营销效果", subjectEn: "Marketing", score: 81, prev: 64 },
    { subject: "内容运营", subjectEn: "Content",   score: 68, prev: 58 },
    { subject: "价格竞争", subjectEn: "Pricing",   score: 73, prev: 80 },
  ],
};

const periodBtns: Array<{ key: Period; label: string }> = [
  { key: "1d",  label: "前日对比" },
  { key: "7d",  label: "7日对比" },
  { key: "15d", label: "15日对比" },
];

const CustomRadarTooltip = ({
  active, payload, period,
}: {
  active?: boolean;
  payload?: Array<{ payload?: { subject: string; subjectEn: string; score: number; prev: number } }>;
  period: Period;
}) => {
  if (!active || !payload?.length) return null;
  const d = payload[0].payload;
  if (!d) return null;
  const delta = d.score - d.prev;
  const periodLabel = period === "1d" ? "前日" : period === "7d" ? "7日前" : "15日前";
  return (
    <div className="bg-card border border-border rounded-xl p-3 shadow-card text-xs">
      <p className="font-semibold text-foreground">{d.subject}</p>
      <p className="text-muted-foreground">{d.subjectEn}</p>
      <div className="flex items-center justify-between gap-4 mt-1.5">
        <div>
          <span className="text-[11.5px] text-muted-foreground">当前</span>
          <p className="font-bold text-foreground">{d.score} 分</p>
        </div>
        <div>
          <span className="text-[11.5px] text-muted-foreground">{periodLabel}</span>
          <p className="font-medium text-muted-foreground">{d.prev} 分</p>
        </div>
        <span className={`flex items-center gap-0.5 font-medium ${
          delta > 0 ? "text-success" : delta < 0 ? "text-destructive" : "text-muted-foreground"
        }`}>
          {delta > 0 ? <TrendingUp size={10} /> : delta < 0 ? <TrendingDown size={10} /> : <Minus size={10} />}
          {delta > 0 ? `+${delta}` : delta}
        </span>
      </div>
    </div>
  );
};

const ShopHealthScore = ({ isDark = false }: ShopHealthScoreProps) => {
  const [period, setPeriod] = useState<Period>("1d");

  const gridStroke = isDark ? "rgba(30,41,59,0.8)" : "rgba(226,232,240,1)";
  const angleColor = isDark ? "rgba(148,163,184,1)" : "rgba(100,116,139,1)";

  const dims = dimensionData[period];
  const overallScore = Math.round(dims.reduce((s, d) => s + d.score, 0) / dims.length);
  const scoreLevel = overallScore >= 85
    ? { label: "优秀", color: "text-success",     bg: "bg-success/10" }
    : overallScore >= 70
    ? { label: "良好", color: "text-primary",     bg: "bg-primary/10" }
    : overallScore >= 55
    ? { label: "一般", color: "text-warning",     bg: "bg-warning/10" }
    : { label: "待改善", color: "text-destructive", bg: "bg-destructive/10" };

  const periodLabel = period === "1d" ? "前日" : period === "7d" ? "7日前" : "15日前";

  return (
    <DataHint>
    <div data-cmp="ShopHealthScore" className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-4">
        <div>
          <h3 className="text-sm font-semibold text-foreground">店铺健康评分</h3>
          <p className="text-xs text-muted-foreground mt-0.5">AI 综合评估 · Shop Health Score</p>
        </div>
        <div className="flex items-center gap-2.5">
          {/* 对比周期切换按鈕 */}
          <div className="flex gap-1">
            {periodBtns.map(btn => (
              <button
                key={btn.key}
                onClick={() => setPeriod(btn.key)}
                className={`px-2.5 py-1 rounded-lg text-[12.5px] font-medium transition-colors ${
                  period === btn.key
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground hover:bg-muted bg-muted/50 border border-border"
                }`}
              >
                {btn.label}
              </button>
            ))}
          </div>
          {/* 总分徽章 */}
          <div className={`flex items-center gap-2 px-3 py-1.5 rounded-xl ${scoreLevel.bg}`}>
            <ShieldCheck size={14} className={scoreLevel.color} />
            <span className={`text-sm font-bold ${scoreLevel.color}`}>{overallScore}</span>
            <span className={`text-xs ${scoreLevel.color}`}>{scoreLevel.label}</span>
          </div>
        </div>
      </div>

      <div className="flex gap-4">
        {/* 雷达图 */}
        <div className="flex-1">
          <ResponsiveContainer width="100%" height={220}>
            <RadarChart data={dims} margin={{ top: 10, right: 20, bottom: 10, left: 20 }}>
              <PolarGrid stroke={gridStroke} />
              <PolarAngleAxis dataKey="subject" tick={{ fontSize: 11.5, fill: angleColor }} />
              <Tooltip content={(props) => <CustomRadarTooltip {...props} period={period} />} />
              {/* 对比期 */}
              <Radar
                name={periodLabel}
                dataKey="prev"
                stroke="rgba(148,163,184,0.5)"
                fill="rgba(148,163,184,0.1)"
                strokeWidth={1}
                strokeDasharray="4 3"
              />
              {/* 当前 */}
              <Radar
                name="当前"
                dataKey="score"
                stroke="rgba(79,70,229,1)"
                fill="rgba(79,70,229,0.15)"
                strokeWidth={2}
              />
            </RadarChart>
          </ResponsiveContainer>
        </div>

        {/* 维度评分列表 */}
        <div className="flex-1 flex flex-col justify-center space-y-2">
          {dims.map((d, i) => {
            const delta = d.score - d.prev;
            const pct = d.score;
            const barColor = pct >= 85 ? "bg-success" : pct >= 70 ? "bg-primary" : pct >= 55 ? "bg-warning" : "bg-destructive";
            return (
              <div key={i}>
                <div className="flex items-center justify-between mb-0.5">
                  <span className="text-[11.5px] text-muted-foreground">{d.subject}</span>
                  <div className="flex items-center gap-1">
                    <span className="text-[11.5px] font-semibold text-foreground">{d.score}</span>
                    <span className={`text-[10.5px] font-medium ${
                      delta > 0 ? "text-success" : delta < 0 ? "text-destructive" : "text-muted-foreground"
                    }`}>
                      {delta > 0 ? `▲${delta}` : delta < 0 ? `▼${Math.abs(delta)}` : "—"}
                    </span>
                  </div>
                </div>
                <div className="h-1 rounded-full bg-border overflow-hidden">
                  <div
                    className={`h-full rounded-full transition-all duration-500 ${barColor}`}
                    style={{ width: `${pct}%` }}
                  />
                </div>
              </div>
            );
          })}
          <div className="mt-2 pt-2 border-t border-border">
            <div className="flex items-center gap-2 text-[11.5px] text-muted-foreground">
              <span className="w-6 h-0.5 rounded bg-primary inline-block" />
              当前
              <span className="w-6 h-0.5 rounded border-t border-dashed border-muted-foreground inline-block" />
              {periodLabel}
            </div>
          </div>
        </div>
      </div>
    </div>
    </DataHint>
  );
};

export default ShopHealthScore;
