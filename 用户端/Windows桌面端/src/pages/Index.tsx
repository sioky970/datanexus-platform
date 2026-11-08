import { useState, useCallback, useEffect } from "react";
import { invoke } from "@tauri-apps/api/core";
import { useTheme } from "../hooks/useTheme";
import {
  LogOut,
  Settings as SettingsIcon,
  UserCircle2,
  DatabaseZap,
  Radar,
  Sun,
  Moon,
  ListChecks,
  Sparkles,
} from "lucide-react";
import Login from "./Login";
import Settings from "./Settings";
import DataFetchCenter from "./DataFetchCenter";
import FlowEditor from "./FlowEditor";
import AnalysisGeneration from "./AnalysisGeneration";
import ReleaseHome from "./ReleaseHome";
import AutoCollectPrompt from "../components/AutoCollectPrompt";
import { APP_VERSION } from "../config/version";
import logoDarkHorizontal from "../assets/logo-dark-horizontal.png";
import logoLightHorizontal from "../assets/logo-light-horizontal.png";

// 客户端定位：数据采集工具 + 采集完成后的分析生成过程展示
// （采集结果与分析内容的查看仍在网页端）
type TabId = "fetch" | "analysis" | "flow" | "settings";

interface SessionState {
  logged_in: boolean;
  user?: any;
  pageIds?: string[];
  permissions?: string[];
  server_url?: string;
}

const Index = () => {
  const [activeTab, setActiveTab] = useState<TabId>("fetch");
  // 登录会话：null=加载中
  const [session, setSession] = useState<SessionState | null>(null);
  // 主题：与 Web 端共用 datanexus-theme（默认暗色，切换即持久化并广播）
  const { isDark, toggleTheme } = useTheme();

  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  // 开发模式：保留开关状态（设置页可切换），但不再门控任何导航（采集面板已正式可见）
  const [devMode, setDevMode] = useState(false);

  // 构建类型：调试构建（tauri dev / debug exe）保留完整 UI；
  // 发布构建登录后仅保留「一键采集」极简界面（2026-11-01）。
  const [debugBuild, setDebugBuild] = useState<boolean | null>(null);
  useEffect(() => {
    if (!isTauri) {
      setDebugBuild(true);
      return;
    }
    invoke<boolean>("app_is_debug_build")
      .then((v) => setDebugBuild(!!v))
      .catch(() => setDebugBuild(false));
  }, [isTauri]);

  // 读取开发模式开关，并监听设置页切换开发模式后的事件（即时生效，无需重启）
  useEffect(() => {
    if (!isTauri) return;
    invoke<boolean>("get_dev_mode").then(setDevMode).catch(() => {});
    const onDevModeChanged = (e: Event) => {
      setDevMode(Boolean((e as CustomEvent).detail));
    };
    window.addEventListener("dev-mode-changed", onDevModeChanged);
    return () => window.removeEventListener("dev-mode-changed", onDevModeChanged);
  }, [isTauri]);

  // 启动时校验持久化登录态（platform_session 会调用 /api/auth/me 校验并自动刷新）；
  // 未登录时尝试「打开程序自动登录」（开启记住密码并保存凭据后自动登录）
  useEffect(() => {
    if (!isTauri) {
      setSession({ logged_in: false, server_url: "" });
      return;
    }
    invoke<SessionState>("platform_session")
      .then((s) => {
        if (s.logged_in) {
          setSession(s);
          return;
        }
        // 未登录 → 尝试自动登录（platform_auto_login 读取本地保存的凭据）
        invoke<any>("platform_auto_login")
          .then((r) => {
            if (r?.attempted && r?.logged_in) {
              setSession({
                logged_in: true,
                user: r?.data?.user,
                pageIds: r?.data?.pageIds || [],
                permissions: r?.data?.permissions || [],
                server_url: r?.data?.server_url || s.server_url,
              });
            } else {
              setSession({ logged_in: false, server_url: s.server_url });
            }
          })
          .catch(() => setSession({ logged_in: false, server_url: s.server_url }));
      })
      .catch(() => setSession({ logged_in: false }));
  }, []);

  // 登录后若已启用定时采集则自动启动后台任务（到点自动采集并上传）
  useEffect(() => {
    if (!isTauri || !session?.logged_in) return;
    invoke<any>("platform_get_collect_schedule")
      .then((s) => {
        if (s?.enabled) {
          invoke("platform_collect_schedule_toggle", { action: "start" }).catch(() => {});
        }
      })
      .catch(() => {});
  }, [isTauri, session?.logged_in]);

  // 每次显示采集中心时，用当前 token 重新拉取客户信息，
  // 保证信息框展示的用户资料/权限始终最新（platform_session 内部会校验并刷新 token）
  useEffect(() => {
    if (!isTauri || !session?.logged_in || activeTab !== "fetch") return;
    let cancelled = false;
    invoke<SessionState>("platform_session")
      .then((s) => {
        if (!cancelled && s.logged_in) setSession(s);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [isTauri, activeTab, session?.logged_in]);

  // 登录状态续期统一由 Rust 端「会话保活」后台任务维护（每 30 分钟校验并刷新 token，见 lib.rs 的
  // ensure_datanexus_token_arc），前端不再自行轮询 platform_session，
  // 避免与后台保活并发消费同一 refreshToken 导致误判登出。
  // 这里仅作占位注释，无实际定时器。

  // 登录成功回调：写入会话状态
  const handleLogin = useCallback((data: any) => {
    setSession({
      logged_in: true,
      user: data?.user,
      pageIds: data?.pageIds || [],
      permissions: data?.permissions || [],
      server_url: data?.server_url,
    });
    setActiveTab("fetch");
  }, []);

  // 退出登录
  const handleLogout = useCallback(async () => {
    if (isTauri) {
      try {
        await invoke("platform_collect_schedule_toggle", { action: "stop" });
      } catch {}
      try {
        await invoke("platform_logout");
      } catch {}
    }
    setSession({ logged_in: false });
  }, []);

  // 渲染主体内容（加载中 / 登录页 / 主工作区）
  const renderBody = () => {
    // 会话/构建类型加载中
    if (session === null || debugBuild === null) {
      return (
        <div className="h-screen w-full flex flex-col items-center justify-center gap-3 bg-background">
          <div className="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center">
            <Radar size={20} className="text-primary animate-pulse" />
          </div>
          <p className="text-xs text-muted-foreground">正在校验登录状态...</p>
        </div>
      );
    }

    // 未登录 → 登录页
    if (!session.logged_in) {
      return <Login onLogin={handleLogin} serverUrl={session.server_url} />;
    }

    // 发布版：登录后仅保留「一键采集」极简界面
    if (debugBuild === false) {
      return <ReleaseHome session={session} onLogout={handleLogout} />;
    }

    const user = session.user || {};
    const displayName = user.displayName || user.merchantName || user.username || "商户";
    const merchantName = user.merchantName || "";
    const primaryShop = user.primaryShopName || "";

    // 导航项（采集 + 采集后的分析生成；设置归入「通用」组）
    const navItems: { id: TabId; label: string; icon: React.FC<{ size?: number; className?: string }>; group: string }[] = [
      { id: "fetch", label: "数据采集", icon: DatabaseZap, group: "采集" },
      { id: "analysis", label: "分析生成", icon: Sparkles, group: "采集" },
      { id: "flow", label: "采集流程编辑器", icon: ListChecks, group: "采集" },
      { id: "settings", label: "设置", icon: SettingsIcon, group: "通用" },
    ];
    const groups = ["采集", "通用"];

    return (
      <div className="flex h-screen w-full overflow-hidden bg-background">
        {/* ============ 侧边栏（宽度随窗口自适应：窗口越窄占比越小，限制最小/最大） ============ */}
        <aside className="flex flex-col w-[19vw] min-w-[240px] max-w-[330px] shrink-0 border-r border-border bg-card/40">
          {/* Logo：暗色用白字版，亮色用深字版（品牌资源同系列） */}
          <div className="flex items-center gap-2.5 px-4 h-14 border-b border-border/60 shrink-0">
            <img
              src={isDark ? logoDarkHorizontal : logoLightHorizontal}
              alt="京策云图"
              className="select-none block h-6 w-auto transition-all"
              draggable={false}
            />
          </div>

          {/* 导航（分组） */}
          <nav className="flex-1 min-h-0 px-3 py-4 overflow-y-auto scrollbar-thin">
            {groups.map((g) => (
              <div key={g} className="mb-2">
                <div className="px-2 mb-1 text-[11px] font-semibold text-muted-foreground/70 uppercase tracking-wider">
                  {g}
                </div>
                <div className="space-y-1">
                  {navItems
                    .filter((t) => t.group === g)
                    .map((t) => {
                      const Icon = t.icon;
                      const active = activeTab === t.id;
                      return (
                        <button
                          key={t.id}
                          onClick={() => setActiveTab(t.id)}
                          className={`flex items-center gap-2.5 w-full px-3 py-2.5 rounded-xl text-[14px] font-medium transition-colors ${
                            active
                              ? "bg-primary/15 text-primary"
                              : "text-muted-foreground hover:text-foreground hover:bg-muted/60"
                          }`}
                        >
                          <span className={`w-1 h-4 rounded-full transition-colors ${active ? "bg-primary" : "bg-transparent"}`} />
                          <Icon size={15} />
                          {t.label}
                        </button>
                      );
                    })}
                </div>
              </div>
            ))}
          </nav>

          {/* 底部：主题切换 + 用户 + 版本 + 退出 */}
          <div className="px-3 py-3 border-t border-border/60 shrink-0 space-y-2">
            {/* 主题切换（当前为暗色，可切亮色） */}
            <button
              onClick={toggleTheme}
              className="flex items-center justify-center gap-1.5 w-full px-3 py-2 rounded-xl border border-border hover:bg-muted text-[13px] text-muted-foreground hover:text-foreground transition-colors"
              title={isDark ? "切换到亮色模式" : "切换到暗色模式"}
            >
              {isDark ? <Sun size={12} /> : <Moon size={12} />}
              {isDark ? "切换亮色模式" : "切换暗色模式"}
            </button>

            {/* 用户信息 */}
            <div className="flex items-center gap-2.5 px-2 py-1.5 rounded-lg bg-muted/40 border border-border/50">
              <div className="w-9 h-9 rounded-lg bg-primary/10 flex items-center justify-center flex-shrink-0">
                <UserCircle2 size={17} className="text-primary" />
              </div>
              <div className="leading-snug min-w-0 flex-1">
                <div className="text-[14px] font-semibold text-foreground break-words">{displayName}</div>
                {(merchantName || primaryShop) && (
                  <div className="text-[12px] text-muted-foreground break-words">
                    {merchantName}{primaryShop ? ` · ${primaryShop}` : ""}
                  </div>
                )}
              </div>
            </div>

            {/* 版本 */}
            <div className="px-1 text-[11px] text-muted-foreground/60">{APP_VERSION}</div>

            {/* 退出 */}
            <button
              onClick={handleLogout}
              className="flex items-center justify-center gap-1.5 w-full px-3 py-2 rounded-xl border border-border hover:bg-muted text-[13px] text-muted-foreground hover:text-foreground transition-colors"
            >
              <LogOut size={12} />
              退出登录
            </button>
          </div>
        </aside>

        {/* ============ 主工作区（页面保持挂载，切换标签仅切换显示，不卸载重载） ============ */}
        <main className="relative flex-1 min-h-0 overflow-hidden">
          <div className={activeTab === "fetch" ? "h-full" : "hidden"}>
            <DataFetchCenter />
          </div>
          <div className={activeTab === "analysis" ? "h-full" : "hidden"}>
            <AnalysisGeneration />
          </div>
          <div className={activeTab === "flow" ? "h-full" : "hidden"}>
            <FlowEditor />
          </div>
          <div className={activeTab === "settings" ? "h-full" : "hidden"}>
            <Settings
              session={session}
              onLogout={handleLogout}
              onRefreshSession={setSession}
            />
          </div>
        </main>
      </div>
    );
  };

  return (
    <>
      {/* 定时自动采集提醒（10 秒倒计时，确认立即采集 / 取消本轮） */}
      <AutoCollectPrompt />
      {renderBody()}
    </>
  );
};

export default Index;
