import { useCallback, useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  AlertCircle,
  ArrowLeftRight,
  Building2,
  CheckCircle2,
  Clock,
  Download,
  Info,
  Lock,
  LogOut,
  RefreshCw,
  ShieldCheck,
  SquareTerminal,
  UserCircle2,
} from "lucide-react";
import { APP_VERSION, isVersionOlder } from "../config/version";
import EngineStatusPanel from "../components/EngineStatusPanel";

interface SettingsProps {
  session: {
    logged_in: boolean;
    user?: any;
    pageIds?: string[];
    permissions?: string[];
    server_url?: string;
  };
  onLogout: () => void;
  onRefreshSession: (s: any) => void;
}

interface UpdateInfo {
  version: string;
  downloadUrl: string;
  notes?: string;
}

const Settings = ({ session, onLogout }: SettingsProps) => {
  const user = session?.user || {};
  const displayName = user.displayName || user.merchantName || user.username || "商户";

  // 后端版本
  const [backendVersion, setBackendVersion] = useState<string>("");
  // 检查更新状态：idle | checking | latest | update | error
  const [updateState, setUpdateState] = useState<"idle" | "checking" | "latest" | "update" | "error">("idle");
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updateMsg, setUpdateMsg] = useState("");

  // 定时获取配置：{ enabled: boolean }（默认开启；客户端启动即查，缺数据自动获取）
  const [schedule, setSchedule] = useState<{ enabled: boolean }>({
    enabled: true,
  });
  const [scheduleStatus, setScheduleStatus] = useState<"stopped" | "running" | "unknown">("unknown");
  const [scheduleMsg, setScheduleMsg] = useState("");

  // 开发模式（内置浏览器地址栏）
  const [devMode, setDevMode] = useState(false);
  const [devModeMsg, setDevModeMsg] = useState("");

  // 开发模式开启密码校验（密码在管理后台配置，所有用户通用）
  const [devPassVisible, setDevPassVisible] = useState(false);
  const [devPassInput, setDevPassInput] = useState("");
  const [devPassLoading, setDevPassLoading] = useState(false);
  const [devPassError, setDevPassError] = useState("");

  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  // 登录状态迁移（京东登录态跨设备导出/导入，免重复扫码）
  const [jdMigrating, setJdMigrating] = useState<"export" | "import" | null>(null);
  const [jdMigrateMsg, setJdMigrateMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // 导出京东登录状态：选保存路径 → sidecar 取 storageState 写盘
  const handleExportJdState = async () => {
    if (!isTauri || jdMigrating) return;
    setJdMigrating("export");
    setJdMigrateMsg(null);
    try {
      const { save } = await import("@tauri-apps/plugin-dialog");
      const now = new Date();
      const stamp = `${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, "0")}${String(now.getDate()).padStart(2, "0")}`;
      const path = await save({
        title: "导出京东登录状态",
        defaultPath: `jd-login-state-${stamp}.json`,
        filters: [{ name: "登录状态文件", extensions: ["json"] }],
      });
      if (!path) return; // 用户取消
      const r = await invoke<any>("sidecar_jd_export", { filePath: path });
      setJdMigrateMsg({ ok: true, text: `已导出到：${r?.file || path}。拷贝到其他设备后用「导入登录状态」恢复。` });
    } catch (e: any) {
      setJdMigrateMsg({ ok: false, text: typeof e === "string" ? e : e?.message || "导出失败" });
    } finally {
      setJdMigrating(null);
    }
  };

  // 导入京东登录状态：选文件 → 注入本机持久化登录环境 → 自动校验是否有效
  const handleImportJdState = async () => {
    if (!isTauri || jdMigrating) return;
    setJdMigrating("import");
    setJdMigrateMsg(null);
    try {
      const { open } = await import("@tauri-apps/plugin-dialog");
      const picked = await open({
        title: "选择登录状态文件",
        multiple: false,
        filters: [{ name: "登录状态文件", extensions: ["json"] }],
      });
      if (!picked || Array.isArray(picked)) return;
      const r = await invoke<any>("sidecar_jd_import", { filePath: picked });
      if (r?.loggedIn) {
        setJdMigrateMsg({
          ok: true,
          text: `导入成功，登录态有效：${r.shopName || "京东商家"}（已注入本机，可直接采集）`,
        });
      } else if (r?.imported) {
        setJdMigrateMsg({
          ok: false,
          text: `文件已导入（cookies ${r.cookies ?? 0} 条），但登录态校验未通过（可能已过期），请重新扫码登录`,
        });
      } else {
        setJdMigrateMsg({ ok: false, text: "导入结果未知，请重试" });
      }
    } catch (e: any) {
      setJdMigrateMsg({ ok: false, text: typeof e === "string" ? e : e?.message || "导入失败" });
    } finally {
      setJdMigrating(null);
    }
  };

  // 加载时拉取定时采集配置与运行状态
  useEffect(() => {
    if (!isTauri) return;
    invoke<any>("platform_get_collect_schedule")
      .then((s) => {
        if (s) {
          setSchedule({
            enabled: !!s.enabled,
          });
        }
      })
      .catch(() => {});
    invoke<string>("platform_collect_schedule_toggle", { action: "status" })
      .then((st) => setScheduleStatus(st === "running" ? "running" : "stopped"))
      .catch(() => setScheduleStatus("unknown"));
  }, [isTauri]);

  // 加载时拉取开发模式开关
  useEffect(() => {
    if (!isTauri) return;
    invoke<boolean>("get_dev_mode")
      .then(setDevMode)
      .catch(() => {});
  }, [isTauri]);

  // 切换开发模式：开启需先输入管理后台配置的开发模式密码
  const handleToggleDevMode = useCallback(async () => {
    if (!isTauri) {
      setDevModeMsg("当前为浏览器调试模式，无法切换");
      return;
    }
    const next = !devMode;
    if (next) {
      // 开启开发模式：弹出密码校验
      setDevPassInput("");
      setDevPassError("");
      setDevPassVisible(true);
      return;
    }
    // 关闭开发模式无需密码
    try {
      const msg = await invoke<string>("set_dev_mode", { enabled: false });
      setDevMode(false);
      setDevModeMsg(msg);
      // 广播开发模式变更：侧边栏导航（采集工作台/截图分析调试的显隐）即时生效
      window.dispatchEvent(new CustomEvent("dev-mode-changed", { detail: false }));
    } catch (e: any) {
      setDevModeMsg(typeof e === "string" ? e : e?.message || "切换失败");
    }
  }, [isTauri, devMode]);

  // 提交开发模式密码：先校验，通过后再开启
  const handleConfirmDevPass = useCallback(async () => {
    const pwd = devPassInput.trim();
    if (!pwd) {
      setDevPassError("请输入开发模式密码");
      return;
    }
    setDevPassLoading(true);
    setDevPassError("");
    try {
      const res = await invoke<{ ok: boolean; message?: string }>("dev_mode_verify", {
        password: pwd,
      });
      if (!res?.ok) {
        setDevPassError(res?.message || "开发模式密码错误");
        return;
      }
      const msg = await invoke<string>("set_dev_mode", { enabled: true });
      setDevPassVisible(false);
      setDevMode(true);
      setDevModeMsg(msg);
      // 广播开发模式变更：侧边栏导航（采集工作台/截图分析调试的显隐）即时生效
      window.dispatchEvent(new CustomEvent("dev-mode-changed", { detail: true }));
    } catch (e: any) {
      setDevPassError(typeof e === "string" ? e : e?.message || "开发模式密码校验失败");
    } finally {
      setDevPassLoading(false);
    }
  }, [devPassInput]);

  // 取消密码输入
  const handleCancelDevPass = useCallback(() => {
    if (devPassLoading) return;
    setDevPassVisible(false);
    setDevPassInput("");
    setDevPassError("");
  }, [devPassLoading]);

  // 加载时拉取后端版本
  useEffect(() => {
    if (!isTauri) return;
    invoke<string>("platform_backend_version")
      .then(setBackendVersion)
      .catch(() => setBackendVersion(""));
  }, [isTauri]);

  // 检查更新
  const handleCheckUpdate = useCallback(async () => {
    if (!isTauri) {
      setUpdateState("error");
      setUpdateMsg("当前为浏览器调试模式，无法检查更新");
      return;
    }
    setUpdateState("checking");
    setUpdateMsg("");
    try {
      const info = await invoke<UpdateInfo>("platform_check_update");
      const latest = info?.version || "";
      if (latest && isVersionOlder(APP_VERSION, latest)) {
        setUpdateInfo(info);
        setUpdateState("update");
      } else {
        setUpdateInfo(null);
        setUpdateState("latest");
      }
    } catch (e: any) {
      setUpdateState("error");
      setUpdateMsg(typeof e === "string" ? e : String(e?.message || e));
    }
  }, [isTauri]);

  // 跳转下载页
  const handleOpenDownload = useCallback(async () => {
    if (!isTauri || !updateInfo?.downloadUrl) return;
    try {
      await invoke("platform_open_external", { url: updateInfo.downloadUrl });
    } catch {}
  }, [isTauri, updateInfo]);

  // 保存定时获取配置，并按启用状态启动/停止后台定时任务
  const handleSaveSchedule = useCallback(async () => {
    if (!isTauri) {
      setScheduleMsg("当前为浏览器调试模式，无法保存");
      return;
    }
    const normalized = { enabled: schedule.enabled };
    try {
      await invoke("platform_set_collect_schedule", { schedule: normalized });
      if (normalized.enabled) {
        await invoke("platform_collect_schedule_toggle", { action: "start" });
        setScheduleStatus("running");
        setScheduleMsg("已启用：客户端启动时自动检查，今日数据未提交则按平台排期自动获取（采集时刻与每日次数由平台按用户配置，默认 10:00 / 不限）");
      } else {
        await invoke("platform_collect_schedule_toggle", { action: "stop" });
        setScheduleStatus("stopped");
        setScheduleMsg("已停用定时获取");
      }
    } catch (e: any) {
      setScheduleMsg(typeof e === "string" ? e : e?.message || "保存失败");
    }
  }, [isTauri, schedule]);

  // 用户信息字段列表
  const infoFields: { label: string; value: string }[] = [
    { label: "账号", value: user.username || "" },
    { label: "显示名", value: user.displayName || "" },
    { label: "商户号", value: user.merchantNo || "" },
    { label: "联系人", value: user.contactName || "" },
    { label: "联系电话", value: user.contactPhone || user.phone || "" },
    { label: "邮箱", value: user.email || "" },
    { label: "微信", value: user.wechat || "" },
    { label: "地区", value: user.region || "" },
    { label: "地址", value: user.address || "" },
    {
      label: "商户状态",
      value:
        user.merchantStatus !== undefined && user.merchantStatus !== null
          ? String(user.merchantStatus)
          : user.status !== undefined && user.status !== null
            ? String(user.status)
            : "",
    },
  ];

  return (
    <div className="p-4 lg:p-6 overflow-y-auto scrollbar-thin h-full">
      <div className="max-w-5xl space-y-5">
        {/* 标题 */}
        <div className="flex items-center gap-3 mb-2">
          <div className="w-9 h-9 rounded-xl bg-primary/10 flex items-center justify-center">
            <Info size={18} className="text-primary" />
          </div>
          <div>
            <h2 className="text-sm font-bold text-foreground">设置</h2>
            <p className="text-[12px] text-muted-foreground">登录态 / 用户信息 / 版本 / 更新 · Settings</p>
          </div>
        </div>

        {/* 当前登录 + 退出 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <UserCircle2 size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">当前登录</h3>
          </div>
          <div className="flex items-center gap-3 p-3 rounded-xl bg-muted/40 border border-border">
            <div className="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center flex-shrink-0">
              <UserCircle2 size={18} className="text-primary" />
            </div>
            <div className="flex-1 min-w-0">
              <p className="text-xs font-bold text-foreground break-words">{displayName}</p>
              <p className="text-[12px] text-muted-foreground mt-0.5 break-words">
                {user.merchantName || ""}
                {user.primaryShopName ? ` · ${user.primaryShopName}` : ""}
              </p>
            </div>
            <button
              onClick={onLogout}
              className="flex items-center gap-1.5 px-3 py-1.5 text-[13px] font-medium rounded-xl border border-border hover:bg-muted text-muted-foreground hover:text-foreground transition-colors flex-shrink-0"
            >
              <LogOut size={11} />
              退出登录
            </button>
          </div>
          <p className="text-[12px] text-muted-foreground mt-2">
            页面权限（{session?.pageIds?.length ?? 0} 个页面）：{session?.permissions?.join(" / ") || "—"}
          </p>
        </div>

        {/* 用户信息 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <Building2 size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">用户信息</h3>
            {user.roleCode && (
              <span className="ml-auto text-[11px] px-2 py-0.5 rounded-full bg-primary/10 text-primary">
                角色：{user.roleCode}
              </span>
            )}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
            {infoFields
              .filter((f) => f.value)
              .map((f) => (
                <div key={f.label} className="px-3 py-2 rounded-xl bg-muted/40 border border-border min-w-0">
                  <p className="text-[11px] text-muted-foreground">{f.label}</p>
                  <p className="text-[13px] text-foreground mt-0.5 break-words">{f.value}</p>
                </div>
              ))}
          </div>
        </div>

        {/* 定时获取 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <Clock size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">定时获取数据</h3>
            <span
              className={`ml-auto flex items-center gap-1.5 text-[11px] px-2 py-0.5 rounded-full font-medium ${
                scheduleStatus === "running"
                  ? "bg-emerald-500/10 text-emerald-400"
                  : scheduleStatus === "stopped"
                    ? "bg-muted text-muted-foreground"
                    : "bg-amber-500/10 text-amber-400"
              }`}
            >
              <span className={`w-1.5 h-1.5 rounded-full ${scheduleStatus === "running" ? "bg-emerald-400 animate-pulse" : "bg-current"}`} />
              {scheduleStatus === "running" ? "任务运行中" : scheduleStatus === "stopped" ? "任务未运行" : "状态未知"}
            </span>
          </div>

          {/* 启用开关 */}
          <div className="flex items-center justify-between px-3 py-2.5 rounded-xl bg-muted/40 border border-border mb-3">
            <div className="min-w-0">
              <p className="text-[13px] font-medium text-foreground">自动获取每日经营数据</p>
              <p className="text-[12px] text-muted-foreground mt-0.5">
                客户端启动时自动检查：今日数据未提交则按平台排期自动获取（打开内置浏览器开始，到获取结束）；
                采集开始时刻与每日次数由平台按用户配置（默认 10:00 / 不限），今日已成功获取时次日再自动获取
              </p>
            </div>
            <button
              onClick={() => setSchedule((s) => ({ ...s, enabled: !s.enabled }))}
              className={`relative w-10 h-[22px] rounded-full transition-colors shrink-0 ml-3 ${
                schedule.enabled ? "bg-primary" : "bg-muted border border-border"
              }`}
              aria-label="启用定时获取"
            >
              <span
                className={`absolute top-[2px] w-[18px] h-[18px] rounded-full bg-white shadow transition-all ${
                  schedule.enabled ? "left-[20px]" : "left-[2px]"
                }`}
              />
            </button>
          </div>

          {/* 保存 */}
          <div className="flex items-center gap-3">
            <button
              onClick={handleSaveSchedule}
              className="flex items-center gap-1.5 px-4 py-2 text-[13px] font-semibold rounded-xl bg-primary text-primary-foreground hover:bg-primary/90 transition-colors"
            >
              <CheckCircle2 size={12} />
              保存并{schedule.enabled ? "启动" : "停用"}
            </button>
            {scheduleMsg && <p className="text-[12px] text-muted-foreground break-words flex-1">{scheduleMsg}</p>}
          </div>
        </div>

        {/* 采集引擎（完整技术面板：启停/引擎详情，供排查问题；页面级精简状态条在数据采集页） */}
        <EngineStatusPanel />

        {/* 登录状态迁移：京东登录态跨设备导出/导入，换机免重复扫码 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <ArrowLeftRight size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">登录状态迁移</h3>
          </div>
          <p className="text-[12px] text-muted-foreground leading-relaxed mb-3">
            将本设备的京东登录状态（Cookie）导出为文件，拷贝到其他电脑后在客户端「导入登录状态」即可恢复登录，无需重新扫码。
            <span className="text-amber-400 font-medium">导出文件包含登录凭证，请妥善保管，切勿外传。</span>
          </p>
          <div className="flex items-center gap-3 flex-wrap">
            <button
              onClick={handleExportJdState}
              disabled={!isTauri || jdMigrating !== null}
              className="flex items-center gap-1.5 px-4 py-2 text-[13px] font-semibold rounded-xl bg-primary text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <Download size={12} />
              {jdMigrating === "export" ? "导出中..." : "导出登录状态"}
            </button>
            <button
              onClick={handleImportJdState}
              disabled={!isTauri || jdMigrating !== null}
              className="flex items-center gap-1.5 px-4 py-2 text-[13px] font-semibold rounded-xl border border-border hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <ArrowLeftRight size={12} />
              {jdMigrating === "import" ? "导入中（含登录校验，约需数秒）..." : "导入登录状态"}
            </button>
          </div>
          {jdMigrateMsg && (
            <p
              className={`mt-3 flex items-start gap-1.5 text-[12px] leading-relaxed break-words ${
                jdMigrateMsg.ok ? "text-emerald-400" : "text-red-400"
              }`}
            >
              {jdMigrateMsg.ok ? <CheckCircle2 size={13} className="shrink-0 mt-0.5" /> : <AlertCircle size={13} className="shrink-0 mt-0.5" />}
              {jdMigrateMsg.text}
            </p>
          )}
        </div>

        {/* 开发模式 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <SquareTerminal size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">开发模式</h3>
          </div>
          <div className="flex items-center justify-between px-3 py-2.5 rounded-xl bg-muted/40 border border-border">
            <div className="min-w-0">
              <p className="text-[13px] font-medium text-foreground">内置浏览器地址栏</p>
              <p className="text-[12px] text-muted-foreground mt-0.5">
                开启需输入开发模式密码（管理后台配置，所有用户通用）；开启后内置浏览器窗口顶部显示地址栏，可手动输入地址跳转
              </p>
            </div>
            <button
              onClick={handleToggleDevMode}
              className={`relative w-10 h-[22px] rounded-full transition-colors shrink-0 ml-3 ${
                devMode ? "bg-primary" : "bg-muted border border-border"
              }`}
              aria-label="启用开发模式"
            >
              <span
                className={`absolute top-[2px] w-[18px] h-[18px] rounded-full bg-white shadow transition-all ${
                  devMode ? "left-[20px]" : "left-[2px]"
                }`}
              />
            </button>
          </div>
          {devModeMsg && <p className="mt-2 text-[12px] text-muted-foreground break-words">{devModeMsg}</p>}
        </div>

        {/* 版本信息 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <ShieldCheck size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">版本信息</h3>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-muted/40 border border-border">
              <span className="text-[12px] text-muted-foreground">客户端版本</span>
              <span className="text-xs font-mono text-foreground">{APP_VERSION}</span>
            </div>
            <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-muted/40 border border-border">
              <span className="text-[12px] text-muted-foreground">后端版本</span>
              <span className="text-xs font-mono text-foreground">{backendVersion || "—"}</span>
            </div>
            <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-muted/40 border border-border">
              <span className="text-[12px] text-muted-foreground">客户端定位</span>
              <span className="text-xs text-foreground">采集与上传工具</span>
            </div>
            <div className="flex items-center justify-between px-3 py-2 rounded-xl bg-muted/40 border border-border">
              <span className="text-[12px] text-muted-foreground">数据服务</span>
              <span className="text-[12px] text-foreground">平台后端 · 数据分析请到平台查看</span>
            </div>
          </div>
        </div>

        {/* 检查更新 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <RefreshCw size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">检查更新</h3>
            <button
              onClick={handleCheckUpdate}
              disabled={updateState === "checking"}
              className="ml-auto flex items-center gap-1.5 px-3 py-1.5 text-[13px] font-medium rounded-xl border border-border hover:bg-muted text-muted-foreground hover:text-foreground transition-colors disabled:opacity-50"
            >
              <RefreshCw size={11} className={updateState === "checking" ? "animate-spin" : ""} />
              {updateState === "checking" ? "检查中…" : "检查更新"}
            </button>
          </div>

          {updateState === "checking" && (
            <p className="text-[13px] text-muted-foreground">正在从平台拉取最新版本信息…</p>
          )}

          {updateState === "latest" && (
            <div className="flex items-center gap-2 text-[13px] text-foreground">
              <CheckCircle2 size={14} className="text-green-500 flex-shrink-0" />
              <span>已是最新版本（{APP_VERSION}）</span>
            </div>
          )}

          {updateState === "update" && updateInfo && (
            <div className="p-3 rounded-xl bg-primary/5 border border-primary/20 space-y-2">
              <div className="flex items-center gap-2 text-[13px] font-semibold text-primary">
                <Download size={14} className="flex-shrink-0" />
                <span>发现新版本 {updateInfo.version}（当前 {APP_VERSION}）</span>
              </div>
              {updateInfo.notes && (
                <p className="text-[13px] text-muted-foreground whitespace-pre-wrap break-words">
                  {updateInfo.notes}
                </p>
              )}
              {updateInfo.downloadUrl && (
                <div className="flex flex-wrap items-center gap-2 pt-1">
                  <button
                    onClick={() => window.dispatchEvent(new CustomEvent("datanexus-check-update"))}
                    className="flex items-center gap-1.5 px-3 py-1.5 text-[13px] font-medium rounded-xl bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
                  >
                    <Download size={11} />
                    立即更新
                  </button>
                  <button
                    onClick={handleOpenDownload}
                    className="flex items-center gap-1.5 px-3 py-1.5 text-[13px] font-medium rounded-xl border border-primary/30 text-primary hover:bg-primary/10 transition-colors"
                  >
                    <Download size={11} />
                    打开下载页
                  </button>
                </div>
              )}
            </div>
          )}

          {updateState === "error" && (
            <div className="flex items-center gap-2 text-[13px] text-red-500">
              <AlertCircle size={14} className="flex-shrink-0" />
              <span>检查更新失败：{updateMsg || "请稍后重试"}</span>
            </div>
          )}

          {updateState === "idle" && (
            <p className="text-[13px] text-muted-foreground">
              点击「检查更新」从平台获取最新客户端版本；发现新版本后可跳转下载页获取安装包。
            </p>
          )}
        </div>

        {/* 说明 */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <div className="flex items-center gap-2 mb-3">
            <Info size={14} className="text-primary" />
            <h3 className="text-xs font-semibold text-foreground">说明</h3>
          </div>
          <p className="text-[12px] text-muted-foreground leading-relaxed">
            客户端仅提供采集、上传与记录功能，数据分析请在平台查看。登录账号、页面权限由平台统一管理。
          </p>
        </div>
      </div>

      {/* 开发模式密码校验模态 */}
      {devPassVisible && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
          onClick={handleCancelDevPass}
        >
          <div
            className="w-full max-w-sm bg-card border border-border rounded-2xl p-5 shadow-card"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-2 mb-3">
              <Lock size={14} className="text-primary" />
              <h3 className="text-xs font-semibold text-foreground">开启开发模式</h3>
            </div>
            <p className="text-[12px] text-muted-foreground mb-3">
              请输入开发模式密码（管理后台配置，所有用户通用），校验通过后开启。
            </p>
            <input
              type="password"
              value={devPassInput}
              onChange={(e) => setDevPassInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !devPassLoading) handleConfirmDevPass();
              }}
              placeholder="请输入开发模式密码"
              autoFocus
              className="w-full px-3 py-2 text-[14px] rounded-xl bg-muted/40 border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:border-primary transition-colors"
            />
            {devPassError && (
              <p className="mt-2 flex items-center gap-1.5 text-[12px] text-red-500 break-words">
                <AlertCircle size={11} className="flex-shrink-0" />
                {devPassError}
              </p>
            )}
            <div className="flex items-center justify-end gap-2 mt-4">
              <button
                onClick={handleCancelDevPass}
                disabled={devPassLoading}
                className="px-3 py-1.5 text-[13px] font-medium rounded-xl border border-border hover:bg-muted text-muted-foreground hover:text-foreground transition-colors disabled:opacity-50"
              >
                取消
              </button>
              <button
                onClick={handleConfirmDevPass}
                disabled={devPassLoading}
                className="flex items-center gap-1.5 px-3 py-1.5 text-[13px] font-medium rounded-xl bg-primary text-primary-foreground hover:opacity-90 transition-opacity disabled:opacity-50"
              >
                <Lock size={11} />
                {devPassLoading ? "校验中…" : "校验并开启"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default Settings;
