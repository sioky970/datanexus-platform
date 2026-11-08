import logoCropped from "../assets/logo-dark-horizontal.png";
import logoLight from "../assets/logo-horizontal.png";
import PlanBadge from "./PlanBadge";
import { Download, ClipboardCheck, LayoutList, Sun, Moon, Sparkles, Loader2, CheckCircle2 } from "lucide-react";
import { useTheme } from "@/hooks/useTheme";

interface TopBarProps {
  pageTitle?: string;
  pageSubtitle?: string;
  balance?: number | null;
  onRefreshBalance?: () => void;
  onNavigate?: (page: string) => void;
  activePage?: string;
  /** 页面字体缩放比例（1 = 100%） */
  fontZoom?: number;
  /** 调整页面字体缩放比例 */
  onFontZoom?: (zoom: number) => void;
  /** 当前用户显示名称（套餐等级标识展示用） */
  userName?: string;
  /** 当前用户套餐等级（如 Pro版 / Max版 / Ultra版；无套餐时为「无套餐」） */
  planName?: string;
  /** 套餐是否已到期（2026-09-16 套餐有效期闭环） */
  planExpired?: boolean;
  /** 套餐到期时间（服务端原始字符串，悬浮提示展示） */
  planExpiredAt?: string;
  /** 每日方案分析状态：idle=可生成 / running=生成中 / done=今日已生成 */
  genAllState?: "idle" | "running" | "done";
  /** 生成进度（已完成/总数），running 时展示 */
  genAllProgress?: { done: number; total: number };
  /** 点击「一键生成全部」 */
  onGenerateAll?: () => void;
}

const TopBar = ({
  pageTitle = "Dashboard",
  pageSubtitle = "Welcome back!",
  balance = null,
  onRefreshBalance,
  onNavigate,
  activePage,
  fontZoom = 1,
  onFontZoom,
  userName,
  planName,
  planExpired,
  planExpiredAt,
  genAllState = "idle",
  genAllProgress,
  onGenerateAll,
}: TopBarProps) => {
  const { isDark, toggleTheme } = useTheme();
  return (
    <div
      data-cmp="TopBar"
      className="flex items-center gap-3 px-4 xl:px-6 py-4 bg-card border-b border-border relative z-40"
    >
      {/* 左侧标题：允许收缩并截断，避免窄屏挤压中间切换器 */}
      <div className="min-w-0 flex-1">
        <h1 className="text-lg font-bold text-foreground truncate">{pageTitle}</h1>
        <p className="text-xs text-muted-foreground mt-0.5 truncate">{pageSubtitle}</p>
      </div>

      {/* 分析方案 ⇄ 执行方案 模式切换（2026-10-18）：普通流式布局（不再绝对居中），
          选中胶囊高对比（实底白字），未选胶囊弱化（灰字）；
          窄屏下隐藏文字只留图标，更窄（< md）整体隐藏，彻底避免与右侧操作重叠 */}
      <div className="hidden md:inline-flex shrink-0 items-center gap-1 rounded-xl p-1 bg-muted border border-border">
        <div
          title="分析方案（当前：主应用）"
          className="inline-flex items-center gap-1.5 h-8 px-2 xl:px-3 rounded-lg text-xs font-semibold cursor-default select-none bg-indigo-500 text-white shadow-sm"
        >
          <LayoutList size={13} />
          <span className="hidden xl:inline">分析方案</span>
        </div>
        <div
          role="button"
          tabIndex={0}
          onClick={() => onNavigate?.("solution-execution")}
          onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onNavigate?.("solution-execution"); } }}
          title="查看执行方案"
          className="inline-flex items-center gap-1.5 h-8 px-2 xl:px-3 rounded-lg text-xs font-semibold transition-colors cursor-pointer select-none text-muted-foreground hover:bg-white/5 hover:text-foreground"
        >
          <ClipboardCheck size={13} />
          <span className="hidden xl:inline">执行方案</span>
        </div>
      </div>

      {/* 每日方案分析：全站唯一生成入口（2026-11-04），每日每用户仅可执行一次 */}
      <button
        onClick={onGenerateAll}
        disabled={genAllState !== "idle"}
        title={
          genAllState === "done"
            ? "今日方案分析已完成，明日可再次生成"
            : genAllState === "running"
              ? "正在生成全部分析报告，请稍候"
              : "一键生成全部分析报告（每日仅限一次）"
        }
        className={`hidden lg:inline-flex shrink-0 items-center gap-1.5 px-3 h-9 rounded-xl text-xs font-semibold transition-colors ${
          genAllState === "done"
            ? "bg-emerald-500/10 text-emerald-400 border border-emerald-500/30 cursor-default"
            : genAllState === "running"
              ? "bg-indigo-500/15 text-indigo-300 border border-indigo-500/30 cursor-wait"
              : "bg-indigo-500 text-white hover:bg-indigo-600"
        }`}
      >
        {genAllState === "running" ? (
          <>
            <Loader2 size={14} className="animate-spin" />
            <span className="tabular-nums">
              {genAllProgress ? `${genAllProgress.done}/${genAllProgress.total}` : "生成中"}
            </span>
          </>
        ) : genAllState === "done" ? (
          <>
            <CheckCircle2 size={14} />
            <span>今日已生成</span>
          </>
        ) : (
          <>
            <Sparkles size={14} />
            <span>一键生成全部</span>
          </>
        )}
      </button>

      {/* 右侧操作区：固定不收缩；按宽度逐级隐藏次要控件（余额/字号/文案/Logo） */}
      <div className="flex items-center gap-2 xl:gap-3 shrink-0 justify-end ml-auto">
        {/* 余额显示（窄屏隐藏，避免挤占） */}
        {balance !== null && balance !== undefined && (
          <button
            onClick={onRefreshBalance}
            title="点击刷新余额"
            className="hidden xl:flex items-center gap-2 px-3 h-9 rounded-xl bg-muted border border-border hover:bg-accent transition-colors"
          >
              <span className="text-[11.5px] text-muted-foreground leading-none">余额</span>
              <span className="text-sm font-semibold text-foreground leading-none tabular-nums">
                ¥{balance.toFixed(2)}
              </span>
          </button>
        )}

        {/* 用户套餐等级标识 */}
        <PlanBadge name={userName} plan={planName} expired={planExpired} expiredAt={planExpiredAt} />

        {/* 明暗主题切换（localStorage 记忆，/app 与 /login 共用） */}
        <button
          onClick={toggleTheme}
          title={isDark ? "切换为浅色模式" : "切换为深色模式"}
          aria-label="切换明暗主题"
          className="flex h-9 w-9 items-center justify-center rounded-xl bg-muted border border-border text-muted-foreground hover:text-foreground hover:bg-accent transition-colors"
        >
          {isDark ? <Sun size={15} /> : <Moon size={15} />}
        </button>

        {/* 页面字体大小调整（窄屏隐藏） */}
        <div className="hidden lg:flex items-center gap-1 rounded-xl bg-muted border border-border px-1 h-9">
          <button
            onClick={() => onFontZoom?.(Math.max(0.85, +(fontZoom - 0.05).toFixed(2)))}
            disabled={fontZoom <= 0.85}
            title="减小字体"
            className="w-7 h-7 rounded-lg flex items-center justify-center text-xs font-bold text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            A⁻
          </button>
          <span className="w-9 text-center text-[11.5px] text-muted-foreground tabular-nums leading-none">
            {Math.round(fontZoom * 100)}%
          </span>
          <button
            onClick={() => onFontZoom?.(Math.min(1.8, +(fontZoom + 0.05).toFixed(2)))}
            disabled={fontZoom >= 1.8}
            title="增大字体"
            className="w-7 h-7 rounded-lg flex items-center justify-center text-xs font-bold text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            A⁺
          </button>
        </div>

        {/* 网页端采集入口已下线（2026-10-01）：采集统一由桌面客户端完成。
            常驻「下载客户端」入口，点击进入客户端下载页（client-download）；
            窄屏只显示图标，保留操作能力又节省宽度 */}
        <button
          onClick={() => onNavigate?.("client-download")}
          title="下载安装 Windows 桌面客户端"
          aria-label="下载安装 Windows 桌面客户端"
          className={`flex items-center gap-1.5 px-2.5 xl:px-3 h-9 rounded-xl transition-colors ${
            activePage === "client-download"
              ? "bg-indigo-500 text-white"
              : "bg-indigo-500/10 text-indigo-400 hover:bg-indigo-500/20"
          }`}
        >
          <Download size={14} />
          <span className="hidden xl:inline text-xs font-semibold">下载客户端</span>
        </button>

        {/* Logo（窄屏隐藏，避免与中间切换器争抢空间） */}
        <div className="hidden xl:flex items-center gap-2">
          <img
            src={isDark ? logoCropped : logoLight}
            alt="京策云图 Datum Nebula"
            className="select-none block h-8 w-auto opacity-80"
            draggable={false}
          />
        </div>
      </div>
    </div>
  );
};

export default TopBar;
