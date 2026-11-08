import { useState } from "react";
import {
  Bell, X, Sparkles, AlertTriangle, CheckCircle,
  TrendingDown, TrendingUp, RefreshCw, ShoppingBag,
  Megaphone, Activity, BadgeAlert, BarChart2,
} from "lucide-react";

interface NotificationsPanelProps {
  isOpen?: boolean;
  onClose?: () => void;
}

const notifications = [
  {
    id: 1,
    type: "alert",
    icon: "BadgeAlert",
    title: "广告计划预算预警",
    desc: "《夏季新品主推》计划今日消耗已达预算的 87%，剩余 ¥420，建议暂停自动出价或降低出价上限。",
    time: "15 分钟前",
    read: false,
    color: "destructive",
  },
  {
    id: 2,
    type: "ai",
    icon: "Sparkles",
    title: "AI 诊断完成",
    desc: "店铺整体诊断已完成，发现 3 个 P0 级问题、5 个 P1 级优化点，预计可提升 GMV 约 12%，请前往分析报告查看详情。",
    time: "32 分钟前",
    read: false,
    color: "primary",
  },
  {
    id: 3,
    type: "alert",
    icon: "TrendingDown",
    title: "SKU 转化率异常下滑",
    desc: "[海蒸盐白茶 150g]近 3 天搜索转化率从 4.2% 降至 1.8%，远低于行业均値，建议检查主图和定价。",
    time: "1 小时前",
    read: false,
    color: "destructive",
  },
  {
    id: 4,
    type: "success",
    icon: "TrendingUp",
    title: "广告 ROI 创历史新高",
    desc: "《大字标题广告组》今日 ROI 达到16.8，远超行业均値 5.2，建议适度加大该创意投放预算。",
    time: "2 小时前",
    read: false,
    color: "success",
  },
  {
    id: 5,
    type: "data",
    icon: "RefreshCw",
    title: "数据入库已完成",
    desc: "用户上传的订单、广告与搜索词资料已完成识别确认，并同步至数据中心。",
    time: "3 小时前",
    read: true,
    color: "info",
  },
  {
    id: 6,
    type: "shop",
    icon: "ShoppingBag",
    title: "店铺健康评分下降",
    desc: "店铺健康评分从上周 82 分降至 74 分，主要原因：客服响应时间超限、部分商品描述镇。",
    time: "昨天",
    read: true,
    color: "warning",
  },
  {
    id: 7,
    type: "ad",
    icon: "Megaphone",
    title: "新广告计划待审核",
    desc: "《618 大促销广告组》已提交平台审核，预计审核通过2小时内，请确保素材和落地页在审核期间不要修改。",
    time: "昨天",
    read: true,
    color: "info",
  },
  {
    id: 8,
    type: "success",
    icon: "BarChart2",
    title: "月度 GMV 达成目标",
    desc: "3 月度 GMV ¥284,620，完成指标的 103.2%，同比增长 18.4%。广告花费比上月降低 6.1%，综合运营效率持续提升。",
    time: "3 天前",
    read: true,
    color: "success",
  },
];

const iconMap: Record<string, React.FC<{ size?: number; className?: string }>> = {
  Sparkles, AlertTriangle, CheckCircle,
  TrendingDown, TrendingUp, RefreshCw,
  ShoppingBag, Megaphone, Activity, BadgeAlert, BarChart2,
};

const colorBg: Record<string, string> = {
  warning:     "bg-warning/10",
  primary:     "bg-primary/10",
  destructive: "bg-destructive/10",
  info:        "bg-blue-500/10",
  success:     "bg-success/10",
};

const colorText: Record<string, string> = {
  warning:     "text-warning",
  primary:     "text-primary",
  destructive: "text-destructive",
  info:        "text-blue-400",
  success:     "text-success",
};

const NotificationsPanel = ({
  isOpen = true,
  onClose = () => {},
}: NotificationsPanelProps) => {
  const [items, setItems] = useState(notifications);

  const unread = items.filter((n) => !n.read).length;

  const markAllRead = () => {
    setItems((prev) => prev.map((n) => ({ ...n, read: true })));
  };

  const dismiss = (id: number) => {
    setItems((prev) => prev.filter((n) => n.id !== id));
  };

  if (!isOpen) return null;

  return (
    <div data-cmp="NotificationsPanel" className="absolute right-0 top-14 w-[380px] bg-card border border-border rounded-2xl shadow-card z-50 overflow-hidden">
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-3 border-b border-border">
        <div className="flex items-center gap-2">
          <Bell size={16} className="text-foreground" />
          <span className="text-sm font-semibold text-foreground">消息通知</span>
          {unread > 0 && (
            <span className="w-5 h-5 rounded-full gradient-primary text-primary-foreground text-xs flex items-center justify-center font-semibold">
              {unread}
            </span>
          )}
        </div>
        <div className="flex items-center gap-2">
          {unread > 0 && (
            <button
              onClick={markAllRead}
              className="text-xs text-primary hover:underline"
            >
              全部标识已读
            </button>
          )}
          <button
            onClick={onClose}
            className="w-7 h-7 rounded-lg hover:bg-muted flex items-center justify-center transition-colors"
          >
            <X size={14} className="text-muted-foreground" />
          </button>
        </div>
      </div>

      {/* List */}
      <div className="max-h-[460px] overflow-y-auto scrollbar-thin">
        {items.length === 0 ? (
          <div className="py-10 text-center">
            <CheckCircle size={32} className="text-muted-foreground mx-auto mb-2" />
            <p className="text-sm font-medium text-foreground mb-1">暂无新消息</p>
            <p className="text-xs text-muted-foreground">所有通知已处理完毕</p>
          </div>
        ) : (
          items.map((n) => {
            const Icon = iconMap[n.icon];
            return (
              <div
                key={n.id}
                className={`flex items-start gap-3 px-4 py-3 border-b border-border last:border-0 hover:bg-muted/50 transition-colors ${
                  !n.read ? "bg-accent/30" : ""
                }`}
              >
                <div className={`w-8 h-8 rounded-xl flex items-center justify-center flex-shrink-0 mt-0.5 ${colorBg[n.color]}`}>
                  {Icon && <Icon size={14} className={colorText[n.color]} />}
                </div>
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2">
                    <p className="text-xs font-semibold text-foreground">{n.title}</p>
                    {!n.read && (
                      <span className="w-1.5 h-1.5 rounded-full bg-primary flex-shrink-0" />
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground mt-0.5 leading-relaxed">{n.desc}</p>
                  <p className="text-xs text-muted-foreground/70 mt-1">{n.time}</p>
                </div>
                <button
                  onClick={() => dismiss(n.id)}
                  className="flex-shrink-0 w-5 h-5 rounded hover:bg-border flex items-center justify-center transition-colors"
                >
                  <X size={10} className="text-muted-foreground" />
                </button>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};

export default NotificationsPanel;
