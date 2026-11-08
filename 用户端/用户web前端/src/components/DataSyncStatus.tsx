import { RefreshCw, CheckCircle2, Database, ChevronDown, Clock } from "lucide-react";
import { SnapshotRow } from "../hooks/useShopData";

interface DataSyncStatusProps {
  snapshots: SnapshotRow[];
  loading?: boolean;
  onReload?: () => void;
}

// 格式化相对时间
function relativeTime(isoStr: string): string {
  try {
    const d = new Date(isoStr.replace("T", " "));
    const diff = Date.now() - d.getTime();
    const mins = Math.floor(diff / 60000);
    if (mins < 1) return "刚刚";
    if (mins < 60) return `${mins} 分钟前`;
    const hours = Math.floor(mins / 60);
    if (hours < 24) return `${hours} 小时前`;
    const days = Math.floor(hours / 24);
    return `${days} 天前`;
  } catch (_) {
    return isoStr;
  }
}

// 摘要：取快照里几个关键字段拼成一行
function snapshotSummary(row: SnapshotRow): string {
  const parts: string[] = [];
  if (row.sales_amount) parts.push(`成交 ¥${row.month_sales || row.sales_amount}`);
  if (row.visitors) parts.push(`访客 ${row.visitors}`);
  if (row.conv_rate) parts.push(`转化 ${row.conv_rate}`);
  return parts.length > 0 ? parts.join(" · ") : "概况数据";
}

const DataSyncStatus = ({ snapshots, loading = false, onReload }: DataSyncStatusProps) => {
  const expanded = true; // 默认展开，父组件可通过 state 控制

  const successCount = snapshots.length;
  const overallLabel = loading
    ? "同步中..."
    : successCount > 0
    ? `已有 ${successCount} 条记录`
    : "暂无记录";

  return (
    <div data-cmp="DataSyncStatus" className="bg-card border border-border rounded-2xl shadow-card overflow-hidden">
      {/* Header */}
      <div className="w-full flex items-center justify-between px-5 py-3.5">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-xl bg-primary/10 flex items-center justify-center">
            <Database size={15} className="text-primary" />
          </div>
          <div className="text-left">
            <h3 className="text-sm font-semibold text-foreground">数据快照记录</h3>
            <p className="text-xs text-muted-foreground">本地 SQLite 存储 · Snapshot History</p>
          </div>
        </div>
        <div className="flex items-center gap-2.5">
          <span className={`text-xs font-medium ${
            loading ? "text-primary" : successCount > 0 ? "text-success" : "text-muted-foreground"
          }`}>{overallLabel}</span>
          <button
            onClick={onReload}
            disabled={loading}
            className="w-7 h-7 rounded-lg bg-muted/50 hover:bg-muted border border-border flex items-center justify-center transition-colors disabled:opacity-50"
            title="刷新"
          >
            <RefreshCw size={12} className={`text-muted-foreground ${loading ? "animate-spin" : ""}`} />
          </button>
          <ChevronDown size={15} className="text-muted-foreground rotate-180" />
        </div>
      </div>

      {/* 记录列表 */}
      {expanded && (
        <div className="px-5 pb-5 border-t border-border">
          {/* 统计进度 */}
          {successCount > 0 && (
            <div className="mt-4 mb-3 p-3 rounded-xl bg-muted/40 border border-border">
              <div className="flex items-center justify-between mb-1.5">
                <span className="text-xs text-muted-foreground">历史快照数量</span>
                <span className="text-xs font-semibold text-foreground">{successCount} 条</span>
              </div>
              <div className="h-1.5 rounded-full bg-border overflow-hidden">
                <div
                  className="h-full rounded-full bg-success transition-all duration-700"
                  style={{ width: `${Math.min(100, (successCount / 30) * 100)}%` }}
                />
              </div>
              <p className="text-[11.5px] text-muted-foreground mt-1.5">
                最近30条已显示 · 用户确认后自动存档
              </p>
            </div>
          )}

          {/* 列表 */}
          {loading ? (
            <div className="flex items-center justify-center py-8 text-xs text-muted-foreground gap-2">
              <RefreshCw size={13} className="animate-spin" />
              加载中...
            </div>
          ) : successCount === 0 ? (
            <div className="flex flex-col items-center justify-center py-8 gap-2">
              <Clock size={22} className="text-muted-foreground/40" />
              <p className="text-xs text-muted-foreground">暂无数据快照</p>
              <p className="text-[11.5px] text-muted-foreground/60">上传或维护经营资料后，确认结果将自动存档</p>
            </div>
          ) : (
            <div className="space-y-1.5 mt-2">
              {snapshots.map((row) => (
                <div
                  key={row.id}
                  className="flex items-center gap-3 px-3 py-2 rounded-xl hover:bg-muted/40 border border-transparent transition-colors"
                >
                  <CheckCircle2 size={14} className="flex-shrink-0 text-success" />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-medium text-foreground truncate">概况页快照</span>
                      <span className="text-[11.5px] text-muted-foreground/60 flex-shrink-0">Overview</span>
                    </div>
                    <p className="text-[11.5px] text-muted-foreground mt-0.5 truncate">
                      {snapshotSummary(row)}
                    </p>
                  </div>
                  <div className="flex flex-col items-end flex-shrink-0">
                    <span className="text-[11.5px] font-medium text-success">已存档</span>
                    <span className="text-[11.5px] text-muted-foreground">{relativeTime(row.collected_at)}</span>
                  </div>
                </div>
              ))}
            </div>
          )}

          <div className="mt-3 pt-3 border-t border-border">
            <p className="text-[11.5px] text-muted-foreground text-center">
              用户上传与确认入库 · 本地 SQLite 持久存储 · Data Snapshots
            </p>
          </div>
        </div>
      )}
    </div>
  );
};

export default DataSyncStatus;
