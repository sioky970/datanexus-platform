/**
 * PlanBadge —— 用户套餐等级标识组件
 *
 * 展示当前登录用户与其套餐等级（Pro / Max / Ultra），按等级应用对应配色
 * （Pro 天蓝 / Max 紫罗兰 / Ultra 琥珀金），保留会员等级的颜色渐变效果。
 * 套餐已到期时切换为玫红「已到期」态（2026-09-16 套餐有效期闭环）。
 * 纯展示组件，不承载任何操作行为（原侧边栏退出登录功能已取消）。
 */

import { formatDateTimeLiteral } from "@/lib/date-format";

// 版本配色方案（按套餐区分：Pro 天蓝 / Max 紫罗兰 / Ultra 琥珀金 / 已到期 玫红）
const VERSION_COLORS = {
  pro: {
    badge: "bg-sky-500/15 text-sky-400 border-sky-500/30",
    badgeGradient: "from-sky-500 via-blue-600 to-indigo-500",
    shadow: "shadow-[0_4px_20px_rgba(14,165,233,0.25)]",
    glow: "bg-sky-500/5",
  },
  max: {
    badge: "bg-violet-500/15 text-violet-400 border-violet-500/30",
    badgeGradient: "from-violet-600 via-purple-600 to-fuchsia-500",
    shadow: "shadow-[0_4px_20px_rgba(139,92,246,0.3)]",
    glow: "bg-violet-500/5",
  },
  ultra: {
    badge: "bg-amber-500/15 text-amber-400 border-amber-500/30",
    badgeGradient: "from-amber-400 via-orange-500 to-yellow-400",
    shadow: "shadow-[0_4px_20px_rgba(245,158,11,0.3)]",
    glow: "bg-amber-500/5",
  },
  expired: {
    badge: "bg-rose-500/15 text-rose-400 border-rose-500/30",
    badgeGradient: "from-rose-500 via-red-500 to-orange-500",
    shadow: "shadow-[0_4px_20px_rgba(244,63,94,0.25)]",
    glow: "bg-rose-500/5",
  },
} as const;

const getVersionConfig = (plan?: string) => {
  const p = plan?.toLowerCase() || "";
  if (p.includes("ultra")) return VERSION_COLORS.ultra;
  if (p.includes("max")) return VERSION_COLORS.max;
  return VERSION_COLORS.pro;
};

// 到期时间展示：服务端返回 DB 北京字面量（可能被驱动补 Z 标记），直接按字面量显示，
// 不做 +8 换算（B003 起后端 DB 字面量=北京时间，按绝对时刻解析再转本地会多 8 小时）
const formatExpiredAt = (raw?: string): string => formatDateTimeLiteral(raw);

interface PlanBadgeProps {
  /** 用户显示名称 */
  name?: string;
  /** 套餐等级显示名（如 Pro版 / Max版 / Ultra版；无套餐时为「无套餐」） */
  plan?: string;
  /** 套餐是否已到期（2026-09-16 套餐有效期闭环） */
  expired?: boolean;
  /** 套餐到期时间（服务端原始 UTC 字符串） */
  expiredAt?: string;
}

const PlanBadge = ({ name, plan, expired, expiredAt }: PlanBadgeProps) => {
  const config = expired ? VERSION_COLORS.expired : getVersionConfig(plan);
  const planLabel = expired ? "已到期" : plan || "Pro版";
  const titleText = expired
    ? `${name || "商户账户"} · 套餐已到期${formatExpiredAt(expiredAt) ? `（${formatExpiredAt(expiredAt)}）` : ""}，请联系管理员续费`
    : `${name || "商户账户"} · ${planLabel}`;
  return (
    <div
      title={titleText}
      className={`flex items-center gap-2 h-9 rounded-xl border px-2.5 transition-shadow hover:shadow-md ${config.shadow} ${config.badge.replace("text-", "border-")} bg-gradient-to-br ${config.glow}`}
    >
      {/* 等级渐变竖条：会员等级颜色渐变的视觉锚点 */}
      <div
        className={`w-1 h-5 rounded-full bg-gradient-to-b ${config.badgeGradient} flex-shrink-0`}
      />
      <span className="text-xs font-semibold text-foreground truncate max-w-[8rem]">
        {name || "商户账户"}
      </span>
      <span
        className={`px-1.5 py-0.5 rounded-md text-[11.5px] font-semibold border leading-none ${config.badge}`}
      >
        {planLabel}
      </span>
    </div>
  );
};

export default PlanBadge;
