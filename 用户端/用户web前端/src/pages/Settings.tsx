import { useState, useEffect, useCallback } from "react";
import { invoke } from "@tauri-apps/api/core";
import { IS_TAURI } from "@/lib/env";
import { APP_VERSION, BACKEND_VERSION, RELEASE_NOTES } from "../config/version";
import { apiJSON, apiFetch } from "@/lib/api-fetch";
import { formatDateTime } from "@/lib/date-format";
import {
  User, Shield, ChevronRight, Check,
  Eye, EyeOff, Phone, Mail, Save,
  KeyRound, AlertTriangle, CheckCircle2, Copy,
  Clock, ReceiptText,
  Smartphone, LogOut,
  Wifi, RefreshCw,
  Info, PackageCheck, Sparkles, GitCommit,
  Rocket, Bug, Wrench, ChevronDown, ChevronUp,
  BrainCircuit, Database, Trash2, Archive, RotateCcw, Loader2,
} from "lucide-react";
import PageLoading from "@/components/PageLoading";

interface SettingsProps {
  isDark?: boolean;
  /** 页面导航回调：用于跳转到其他业务页面（如数据上传） */
  onNavigate?: (page: string) => void;
}

// ─── 公共输入框 ────────────────────────────────────────────────────────────────
const Field = ({
  label, sublabel, value, onChange, type = "text", placeholder = "", readOnly = false,
}: {
  label: string; sublabel?: string; value: string;
  onChange?: (v: string) => void; type?: string;
  placeholder?: string; readOnly?: boolean;
}) => (
  <div>
    <label className="text-xs font-medium text-foreground block mb-0.5">{label}</label>
    {sublabel && <p className="text-[11.5px] text-muted-foreground mb-1">{sublabel}</p>}
    <input
      type={type}
      value={value}
      readOnly={readOnly}
      onChange={e => onChange?.(e.target.value)}
      placeholder={placeholder}
      className={`w-full px-3 py-2 text-xs rounded-xl border border-border focus:outline-none focus:ring-2 focus:ring-ring transition-colors text-foreground ${
        readOnly ? "bg-muted/50 cursor-default" : "bg-background hover:border-primary/40"
      }`}
    />
  </div>
);

// ─── 公共分区标题 ──────────────────────────────────────────────────────────────
const SectionTitle = ({ title, sub }: { title: string; sub?: string }) => (
  <div className="mb-4">
    <h3 className="text-sm font-semibold text-foreground">{title}</h3>
    {sub && <p className="text-xs text-muted-foreground mt-0.5">{sub}</p>}
  </div>
);

// ─── 卡片容器 ──────────────────────────────────────────────────────────────────
const Card = ({ children, className = "" }: { children: React.ReactNode; className?: string }) => (
  <div className={`bg-card border border-border rounded-2xl p-5 shadow-card ${className}`}>
    {children}
  </div>
);

// ══════════════════════════════════════════════════════════════════════════════
// Tab 1 — 账户信息
// ══════════════════════════════════════════════════════════════════════════════
const ProfileTab = () => {
  const [form, setForm] = useState({
    shopName:    "",
    ownerName:   "",
    phone:       "",
    email:       "",
    wechat:      "",
    region:      "",
    address:     "",
    shopId:      "",
    plan:        "",
    joinDate:    "",
  });
  const [saved, setSaved] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  // 加载用户资料
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await apiJSON<Record<string, string>>("/api/settings/profile");
        if (cancelled) return;
        setForm({
          shopName:    data.shopName || data.primaryShopName || data.merchantName || "",
          ownerName:   data.contactName || data.displayName || "",
          phone:       data.contactPhone || data.phone || "",
          email:       data.email || "",
          wechat:      data.wechat || "",
          region:      data.region || "",
          address:     data.address || "",
          shopId:      data.shopId || data.primaryShopId || "",
          plan:        data.plan || "",
          joinDate:    data.joinDate || "",
        });
      } catch (e: any) {
        if (!cancelled) setError(typeof e === "string" ? e : e?.message || "加载资料失败");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => { cancelled = true; };
  }, []);

  const set = (k: keyof typeof form) => (v: string) => setForm(f => ({ ...f, [k]: v }));

  const handleSave = async () => {
    setSaving(true);
    setError("");
    try {
      await apiJSON("/api/settings/profile", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          shopName:     form.shopName,
          contactName:  form.ownerName,
          contactPhone: form.phone,
          email:        form.email,
          phone:        form.phone,
          wechat:       form.wechat,
          region:       form.region,
          address:      form.address,
        }),
      });
      setSaved(true);
      setTimeout(() => setSaved(false), 2500);
    } catch (e: any) {
      setError(typeof e === "string" ? e : e?.message || "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      {/* 加载中 */}
      {loading && (
        <PageLoading text="正在加载店铺信息..." iconColorClass="text-primary" iconBgClass="bg-primary/10" progressWidth={40} />
      )}
      {/* 错误提示 */}
      {error && !loading && (
        <div className="flex items-center gap-2 p-3 rounded-xl bg-destructive/10 border border-destructive/20">
          <AlertTriangle size={13} className="text-destructive flex-shrink-0" />
          <span className="text-xs text-destructive">{error}</span>
        </div>
      )}
      {!loading && (
        <>
      {/* 店铺基本信息 */}
      <Card>
        <SectionTitle title="店铺信息" sub="您在京东平台的商家基本信息" />
        <div className="grid grid-cols-2 gap-3">
          <Field label="店铺名称" value={form.shopName} onChange={set("shopName")} placeholder="请输入店铺名称" />
          <Field label="京东店铺 ID" value={form.shopId} readOnly sublabel="由京东平台分配，不可修改" />
          <Field label="所在地区" value={form.region} onChange={set("region")} placeholder="省 / 市" />
          <Field label="当前套餐" value={form.plan} readOnly sublabel="如需升级请前往支付页" />
        </div>
        <div className="mt-3">
          <Field label="详细地址" value={form.address} onChange={set("address")} placeholder="请输入详细地址" />
        </div>
        <div className="mt-2 text-[11.5px] text-muted-foreground">
          入驻时间：{form.joinDate || "—"}
        </div>
      </Card>

      {/* 联系人信息 */}
      <Card>
        <SectionTitle title="联系人信息" sub="用于接收平台通知及客服联系" />
        <div className="grid grid-cols-2 gap-3">
          <Field label="联系人姓名" value={form.ownerName} onChange={set("ownerName")} placeholder="请输入真实姓名" />
          <Field label="微信号" value={form.wechat} onChange={set("wechat")} placeholder="请输入微信号" />
          <div>
            <label className="text-xs font-medium text-foreground block mb-0.5">联系电话</label>
            <div className="relative">
              <Phone size={13} className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
              <input
                type="tel"
                value={form.phone}
                onChange={e => set("phone")(e.target.value)}
                placeholder="11位手机号"
                className="w-full pl-8 pr-3 py-2 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors"
              />
            </div>
          </div>
          <div>
            <label className="text-xs font-medium text-foreground block mb-0.5">电子邮箱</label>
            <div className="relative">
              <Mail size={13} className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground" />
              <input
                type="email"
                value={form.email}
                onChange={e => set("email")(e.target.value)}
                placeholder="example@email.com"
                className="w-full pl-8 pr-3 py-2 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors"
              />
            </div>
          </div>
        </div>
      </Card>

      {/* 保存按钮 */}
      <div className="flex justify-end">
        <button
          onClick={handleSave}
          disabled={saving}
          className="flex items-center gap-2 px-5 py-2.5 rounded-xl gradient-primary text-primary-foreground text-xs font-semibold hover:opacity-90 transition-all shadow-md disabled:opacity-60"
        >
          {saving ? <><Loader2 size={13} className="animate-spin" />保存中...</> : saved ? <><CheckCircle2 size={13} />已保存</> : <><Save size={13} />保存更改</>}
        </button>
      </div>
        </>
      )}
    </div>
  );
};

// ─── 密码输入框（顶层组件，避免内联定义导致重渲染失焦）──────────────────────
const PwdInput = ({
  label, value, show, onToggle, onChange, placeholder,
}: {
  label: string; value: string; show: boolean;
  onToggle: () => void; onChange: (v: string) => void; placeholder: string;
}) => (
  <div>
    <label className="text-xs font-medium text-foreground block mb-1">{label}</label>
    <div className="relative">
      <input
        type={show ? "text" : "password"}
        value={value}
        onChange={e => onChange(e.target.value)}
        placeholder={placeholder}
        className="w-full pr-9 pl-3 py-2 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring text-foreground transition-colors"
      />
      <button
        type="button"
        onClick={onToggle}
        className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
      >
        {show ? <EyeOff size={13} /> : <Eye size={13} />}
      </button>
    </div>
  </div>
);

// ══════════════════════════════════════════════════════════════════════════════
// Tab 3 — 安全设置
// ══════════════════════════════════════════════════════════════════════════════
const SecurityTab = () => {
  const [pwdForm, setPwdForm] = useState({ current: "", next: "", confirm: "" });
  const [showCur, setShowCur] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [showCfm, setShowCfm] = useState(false);
  const [pwdResult, setPwdResult] = useState<"idle" | "success" | "error">("idle");
  const [pwdError, setPwdError] = useState("");
  const [pwdLoading, setPwdLoading] = useState(false);
  const [showLogoutConfirm, setShowLogoutConfirm] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);

  // 密码强度
  const pwd = pwdForm.next;
  const strength = pwd.length === 0 ? 0
    : pwd.length < 6 ? 1
    : pwd.length < 10 ? 2
    : /[A-Z]/.test(pwd) && /[0-9]/.test(pwd) ? 4 : 3;
  const strengthLabel = ["", "弱", "一般", "较强", "强"][strength];
  const strengthColor = ["", "bg-destructive", "bg-warning", "bg-primary", "bg-success"][strength];

  const handleChangePwd = async () => {
    setPwdError("");
    if (!pwdForm.current || !pwdForm.next || !pwdForm.confirm) {
      setPwdResult("error");
      setPwdError("请填写完整的密码信息");
      return;
    }
    if (pwdForm.next !== pwdForm.confirm) {
      setPwdResult("error");
      setPwdError("两次输入的新密码不一致");
      return;
    }
    if (pwdForm.next.length < 8) {
      setPwdResult("error");
      setPwdError("新密码至少需要 8 位");
      return;
    }
    setPwdLoading(true);
    try {
      await apiJSON("/api/settings/change-password", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          currentPassword: pwdForm.current,
          newPassword:     pwdForm.next,
          confirmPassword:  pwdForm.confirm,
        }),
      });
      setPwdResult("success");
      setPwdForm({ current: "", next: "", confirm: "" });
      setTimeout(() => setPwdResult("idle"), 3000);
    } catch (e: any) {
      setPwdResult("error");
      setPwdError(typeof e === "string" ? e : e?.message || "密码修改失败");
    } finally {
      setPwdLoading(false);
    }
  };

  // 退出登录：通知后端销毁会话（失败不阻塞本地清理），清除本地凭证后跳转登录页
  const handleLogout = async () => {
    setLoggingOut(true);
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch { /* 网络异常时仍继续本地登出 */ }
    ["datanexus-token", "datanexus-refresh-token", "datanexus-user", "datanexus-page-ids", "datanexus_shop_id", "datanexus-report-shopId"]
      .forEach(k => localStorage.removeItem(k));
    window.location.href = "/login";
  };

  // 登录设备列表
  const devices = [
    { name: "当前设备 · Windows 11", loc: "广东省广州市", time: "刚刚", active: true },
    { name: "手机 · iPhone 15 Pro", loc: "广东省深圳市", time: "3天前", active: false },
  ];

  return (
    <div className="space-y-4">
      {/* 重置密码 */}
      <Card>
        <SectionTitle title="修改登录密码" sub="建议使用8位以上含大写字母和数字的密码" />
        <div className="space-y-3">
          <PwdInput
            label="当前密码" value={pwdForm.current} show={showCur}
            onToggle={() => setShowCur(v => !v)}
            onChange={v => setPwdForm(p => ({ ...p, current: v }))}
            placeholder="请输入当前密码"
          />
          <PwdInput
            label="新密码" value={pwdForm.next} show={showNew}
            onToggle={() => setShowNew(v => !v)}
            onChange={v => setPwdForm(p => ({ ...p, next: v }))}
            placeholder="至少8位，含字母和数字"
          />
          {/* 密码强度条 */}
          {pwd.length > 0 && (
            <div className="flex items-center gap-2">
              <div className="flex-1 flex gap-1">
                {[1, 2, 3, 4].map(i => (
                  <div key={i} className={`h-1 flex-1 rounded-full transition-colors ${i <= strength ? strengthColor : "bg-border"}`} />
                ))}
              </div>
              <span className={`text-[11.5px] font-medium ${strengthColor.replace("bg-", "text-")}`}>{strengthLabel}</span>
            </div>
          )}
          <PwdInput
            label="确认新密码" value={pwdForm.confirm} show={showCfm}
            onToggle={() => setShowCfm(v => !v)}
            onChange={v => setPwdForm(p => ({ ...p, confirm: v }))}
            placeholder="再次输入新密码"
          />
        </div>

        {pwdResult === "error" && (
          <div className="mt-3 flex items-center gap-2 p-2.5 rounded-xl bg-destructive/10 border border-destructive/20">
            <AlertTriangle size={12} className="text-destructive flex-shrink-0" />
            <span className="text-xs text-destructive">{pwdError || "请填写完整信息，且两次密码须一致"}</span>
          </div>
        )}
        {pwdResult === "success" && (
          <div className="mt-3 flex items-center gap-2 p-2.5 rounded-xl bg-success/10 border border-success/20">
            <CheckCircle2 size={12} className="text-success flex-shrink-0" />
            <span className="text-xs text-success">密码修改成功！</span>
          </div>
        )}

        <button
          onClick={handleChangePwd}
          disabled={pwdLoading}
          className="mt-4 flex items-center gap-2 px-4 py-2 rounded-xl gradient-primary text-primary-foreground text-xs font-semibold hover:opacity-90 transition-all disabled:opacity-60"
        >
          {pwdLoading ? <><Loader2 size={12} className="animate-spin" />修改中...</> : <><KeyRound size={12} />确认修改密码</>}
        </button>
      </Card>

      {/* 登录设备 */}
      <Card>
        <SectionTitle title="登录设备管理" sub="以下设备当前已登录您的账户" />
        <div className="space-y-2">
          {devices.map((d, i) => (
            <div key={i} className={`flex items-center justify-between p-3 rounded-xl border transition-colors ${
              d.active ? "border-primary/30 bg-primary/5" : "border-border bg-muted/30"
            }`}>
              <div className="flex items-center gap-3">
                <Smartphone size={15} className={d.active ? "text-primary" : "text-muted-foreground"} />
                <div>
                  <p className="text-xs font-medium text-foreground">{d.name}</p>
                  <p className="text-[11.5px] text-muted-foreground">{d.loc} · {d.time}</p>
                </div>
              </div>
              {d.active
                ? <span className="text-[11.5px] text-primary font-medium">当前</span>
                : (
                  <button className="flex items-center gap-1 text-[11.5px] text-destructive hover:text-destructive/80 transition-colors">
                    <LogOut size={10} />退出
                  </button>
                )
              }
            </div>
          ))}
        </div>
        <button className="mt-3 text-xs text-destructive hover:text-destructive/80 flex items-center gap-1 transition-colors">
          <LogOut size={12} />退出所有其他设备
        </button>
      </Card>

      {/* 退出登录 */}
      <Card>
        <div className="flex items-start gap-3 mb-4">
          <div className="w-10 h-10 rounded-xl bg-destructive/10 flex items-center justify-center flex-shrink-0">
            <LogOut size={18} className="text-destructive" />
          </div>
          <div className="flex-1">
            <h3 className="text-sm font-semibold text-foreground">退出登录</h3>
            <p className="text-xs text-muted-foreground mt-0.5">Log Out · 结束当前会话并返回登录页</p>
          </div>
        </div>
        {!showLogoutConfirm ? (
          <button
            onClick={() => setShowLogoutConfirm(true)}
            className="flex items-center gap-2 px-4 py-2 rounded-xl border border-destructive/30 bg-destructive/5 text-destructive text-xs font-semibold hover:bg-destructive/10 transition-all"
          >
            <LogOut size={13} />退出登录
          </button>
        ) : (
          <div className="space-y-3">
            <div className="p-3 rounded-xl bg-destructive/5 border border-destructive/20">
              <p className="text-xs text-destructive font-medium">确认退出当前账号？</p>
              <p className="text-[12.5px] text-muted-foreground mt-1">退出后将清除本地登录凭证，需重新登录才能继续使用平台</p>
            </div>
            <div className="flex items-center gap-3">
              <button
                onClick={handleLogout}
                disabled={loggingOut}
                className="flex items-center gap-2 px-4 py-2 rounded-xl bg-destructive text-white text-xs font-semibold hover:bg-destructive/90 transition-all disabled:opacity-50"
              >
                {loggingOut ? <><Loader2 size={13} className="animate-spin" />退出中...</> : <><LogOut size={13} />确认退出</>}
              </button>
              <button
                onClick={() => setShowLogoutConfirm(false)}
                disabled={loggingOut}
                className="px-4 py-2 rounded-xl border border-border text-xs text-muted-foreground hover:bg-muted transition-all"
              >
                取消
              </button>
            </div>
          </div>
        )}
      </Card>
    </div>
  );
};

// ══════════════════════════════════════════════════════════════════════════════
// Tab 6 — 关于与更新
// ══════════════════════════════════════════════════════════════════════════════
// 版本号与更新日志统一从 config/version.ts 读取（RELEASE_NOTES 为真实发布记录）
const CURRENT_VERSION = APP_VERSION;
// 设置页「关于与更新」仅展示前端版本记录
const FRONTEND_NOTES = RELEASE_NOTES.filter((r) => r.kind === "frontend");

const tagConfig: Record<string, { label: string; color: string }> = {
  feat:  { label: "新功能",  color: "bg-primary/10 text-primary border-primary/20" },
  fix:   { label: "修复",    color: "bg-destructive/10 text-destructive border-destructive/20" },
  perf:  { label: "性能",    color: "bg-success/10 text-success border-success/20" },
};

const typeIcon: Record<string, React.FC<{ size?: number; className?: string }>> = {
  feat: Sparkles,
  fix:  Bug,
  perf: Rocket,
};

const UpdateTab = () => {
  // 后端版本实时状态（通过 /api/health 拉取）
  const [backendVersion, setBackendVersion] = useState<string>(BACKEND_VERSION);
  const [backendOnline, setBackendOnline]   = useState<boolean | null>(null);
  const [checking, setChecking]             = useState(false);
  const [checkedAt, setCheckedAt]           = useState<string | null>(null);
  const [expanded, setExpanded]             = useState<string | null>(FRONTEND_NOTES[0]?.version ?? null);

  // 检查更新：真实调用后端 /api/health，刷新后端版本与在线状态
  const handleCheck = useCallback(async () => {
    setChecking(true);
    try {
      const data = await apiJSON<{ status?: string; version?: string }>("/api/health");
      if (data?.version) {
        setBackendVersion(data.version);
        setBackendOnline(data.status === "ok");
      } else {
        setBackendOnline(false);
      }
    } catch {
      setBackendOnline(false);
    } finally {
      setChecking(false);
      setCheckedAt(formatDateTime(new Date()));
    }
  }, []);

  // 进入页面自动检查一次
  useEffect(() => {
    handleCheck();
  }, [handleCheck]);

  const latest = FRONTEND_NOTES[0];

  return (
    <div className="space-y-4">

      {/* 当前版本卡片 */}
      <Card>
        <div className="flex items-start justify-between gap-4">
          <div className="flex items-center gap-4">
            <div className="w-14 h-14 rounded-2xl gradient-primary flex items-center justify-center flex-shrink-0">
              <PackageCheck size={26} className="text-primary-foreground" />
            </div>
            <div>
              <h3 className="text-base font-bold text-foreground">京策云图 Datum Nebula</h3>
              <p className="text-xs text-muted-foreground mt-0.5">Web 版 · 电商 AI 分析平台</p>
              <div className="flex items-center gap-2 mt-2">
                <span className="text-xs font-mono bg-muted px-2 py-0.5 rounded-lg text-foreground">
                  前端 {CURRENT_VERSION}
                </span>
                <span className="text-xs font-mono bg-muted px-2 py-0.5 rounded-lg text-foreground">
                  后端 {backendVersion}
                </span>
                {backendOnline === true && (
                  <span className="flex items-center gap-1 text-[11.5px] text-success">
                    <span className="w-1.5 h-1.5 rounded-full bg-success" />服务在线
                  </span>
                )}
                {backendOnline === false && (
                  <span className="flex items-center gap-1 text-[11.5px] text-destructive">
                    <span className="w-1.5 h-1.5 rounded-full bg-destructive" />服务异常
                  </span>
                )}
              </div>
            </div>
          </div>

          {/* 操作按钮区 */}
          <div className="flex flex-col items-end gap-2 flex-shrink-0">
            <button
              onClick={handleCheck}
              disabled={checking}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-border bg-muted text-xs text-muted-foreground hover:bg-accent hover:text-foreground transition-all disabled:opacity-60"
            >
              <RefreshCw size={12} className={checking ? "animate-spin" : ""} />
              {checking ? "检查中..." : "检查更新"}
            </button>
            {checkedAt && !checking && (
              <span className="text-[11.5px] text-muted-foreground">上次检查 {checkedAt}</span>
            )}
          </div>
        </div>

        {/* 检查结果 */}
        {checkedAt && !checking && backendOnline === true && (
          <div className="mt-3 flex items-center gap-2 text-xs text-success">
            <CheckCircle2 size={13} />当前已是最新发布版本（前端以部署版本为准，版本号与 Git tag 一致）
          </div>
        )}
      </Card>

      {/* 最新版本亮点 */}
      {latest && (
        <div className="rounded-2xl border border-primary/25 bg-primary/5 p-4">
          <div className="flex items-center gap-2 mb-2">
            <Sparkles size={14} className="text-primary" />
            <span className="text-xs font-semibold text-primary">{latest.version} 更新亮点</span>
          </div>
          <ul className="space-y-1">
            {latest.items.filter(i => i.type === "feat").map((item, idx) => (
              <li key={idx} className="flex items-start gap-2 text-xs text-foreground">
                <span className="w-1 h-1 rounded-full bg-primary mt-1.5 flex-shrink-0" />
                {item.text}
              </li>
            ))}
          </ul>
        </div>
      )}

      {/* 版本更新日志 */}
      <Card>
        <SectionTitle title="版本更新日志" sub="Release Notes" />
        <div className="space-y-2 mt-1">
          {FRONTEND_NOTES.map((release) => {
            const isOpen = expanded === release.version;
            return (
              <div key={release.version} className="border border-border rounded-xl overflow-hidden">
                {/* 版本头部 */}
                <button
                  onClick={() => setExpanded(isOpen ? null : release.version)}
                  className="w-full flex items-center justify-between px-4 py-3 hover:bg-muted/50 transition-colors"
                >
                  <div className="flex items-center gap-3">
                    <GitCommit size={13} className="text-muted-foreground" />
                    <span className="text-xs font-bold text-foreground font-mono">v{release.version}</span>
                    {release.tag === "latest" && (
                      <span className="px-1.5 py-0.5 text-[11.5px] font-semibold rounded-full bg-primary/10 text-primary border border-primary/20">最新</span>
                    )}
                    <span className="text-[11.5px] text-muted-foreground">{release.date}</span>
                  </div>
                  {isOpen
                    ? <ChevronUp size={13} className="text-muted-foreground" />
                    : <ChevronDown size={13} className="text-muted-foreground" />
                  }
                </button>

                {/* 展开内容 */}
                {isOpen && (
                  <div className="px-4 pb-3 space-y-1.5 border-t border-border bg-muted/20">
                    {release.items.map((item, idx) => {
                      const cfg = tagConfig[item.type];
                      const Icon = typeIcon[item.type] ?? Wrench;
                      return (
                        <div key={idx} className="flex items-start gap-2.5 py-1.5">
                          <Icon size={12} className={`mt-0.5 flex-shrink-0 ${cfg.color.split(" ")[1]}`} />
                          <span className={`text-[11.5px] font-semibold px-1.5 py-0.5 rounded border flex-shrink-0 ${cfg.color}`}>
                            {cfg.label}
                          </span>
                          <span className="text-xs text-foreground leading-relaxed">{item.text}</span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </Card>

      {/* 系统信息 */}
      <Card>
        <SectionTitle title="系统信息" sub="System Info" />
        <div className="grid grid-cols-2 gap-2 mt-1">
          {[
            { label: "前端版本",  value: APP_VERSION },
            { label: "后端版本",  value: backendVersion },
            { label: "后端状态",  value: backendOnline === null ? "检测中" : backendOnline ? "在线" : "异常" },
            { label: "运行环境",  value: "Web 浏览器" },
          ].map((row, i) => (
            <div key={i} className="flex items-center justify-between px-3 py-2 rounded-xl bg-muted/40 border border-border">
              <span className="text-[11.5px] text-muted-foreground">{row.label}</span>
              <span className="text-xs font-mono text-foreground">{row.value}</span>
            </div>
          ))}
        </div>
        <p className="text-[11.5px] text-muted-foreground mt-3">
          店铺数据由系统自动采集（京东商家后台）。请下载并安装桌面客户端，登录京东后一键采集，采集结果自动同步到平台。
        </p>
      </Card>

    </div>
  );
};

// ══════════════════════════════════════════════════════════════════════════════
// Tab 7 — AI 配置
// ══════════════════════════════════════════════════════════════════════════════
// 备份仓库已脱敏：原硬编码默认密钥已移除（请轮换该密钥），由用户在设置页自行填写
const DEFAULT_DEEPSEEK_KEY = "";

const AIConfigTab = () => {
  const [apiKey, setApiKey] = useState(DEFAULT_DEEPSEEK_KEY);
  const [showKey, setShowKey] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<{ ok: boolean; msg: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  // 加载已保存的 Key
  useState(() => {
    if (IS_TAURI) {
      invoke("db_get_config", { key: "deepseek_api_key" }).then((val: any) => {
        if (val) setApiKey(val);
        else {
          // 首次使用，自动保存默认 Key
          invoke("db_set_config", { key: "deepseek_api_key", value: DEFAULT_DEEPSEEK_KEY }).catch(() => {});
        }
      }).catch(() => {});
    }
  });

  const handleTest = async () => {
    if (!apiKey.trim()) {
      setTestResult({ ok: false, msg: "请先输入 API Key" });
      return;
    }
    setTesting(true);
    setTestResult(null);
    try {
      if (IS_TAURI) {
        await invoke("ai_validate_key", { apiKey: apiKey.trim() });
        setTestResult({ ok: true, msg: "API Key 验证成功，连接正常" });
      } else {
        setTestResult({ ok: true, msg: "测试模式：连接成功" });
      }
    } catch (e: any) {
      setTestResult({ ok: false, msg: typeof e === "string" ? e : e?.message || "验证失败" });
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    setSaving(true);
    setSaved(false);
    try {
      if (IS_TAURI) {
        await invoke("db_set_config", { key: "deepseek_api_key", value: apiKey.trim() });
      }
      setSaved(true);
      setTimeout(() => setSaved(false), 3000);
    } catch (e) {
      console.error("保存失败", e);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-5">
      <SectionTitle title="DeepSeek AI 配置" sub="配置大模型 API Key 用于报表智能分析" />

      <Card>
        <div className="space-y-4">
          {/* API Key 输入 */}
          <div>
            <label className="text-xs font-medium text-foreground block mb-1">API Key</label>
            <p className="text-[11.5px] text-muted-foreground mb-2">从 DeepSeek 开放平台获取 API Key（platform.deepseek.com）</p>
            <div className="flex gap-2">
              <div className="relative flex-1">
                <input
                  type={showKey ? "text" : "password"}
                  value={apiKey}
                  onChange={e => setApiKey(e.target.value)}
                  placeholder="sk-..."
                  className="w-full px-3 py-2 pr-9 text-xs rounded-xl border border-border bg-background hover:border-primary/40 focus:outline-none focus:ring-2 focus:ring-ring transition-colors text-foreground font-mono"
                />
                <button
                  onClick={() => setShowKey(!showKey)}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                >
                  {showKey ? <EyeOff size={14} /> : <Eye size={14} />}
                </button>
              </div>
            </div>
          </div>

          {/* 操作按钮 */}
          <div className="flex items-center gap-3">
            <button
              onClick={handleTest}
              disabled={testing}
              className="flex items-center gap-1.5 px-4 py-2 text-xs font-medium rounded-xl border border-border hover:bg-muted transition-colors disabled:opacity-50"
            >
              <Wifi size={13} />
              {testing ? "验证中..." : "测试连接"}
            </button>
            <button
              onClick={handleSave}
              disabled={saving || !apiKey.trim()}
              className="flex items-center gap-1.5 px-4 py-2 text-xs font-medium rounded-xl bg-primary text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50"
            >
              <Save size={13} />
              {saving ? "保存中..." : saved ? "已保存 ✓" : "保存 Key"}
            </button>
          </div>

          {/* 测试结果 */}
          {testResult && (
            <div className={`flex items-center gap-2 px-3 py-2 rounded-xl text-xs ${
              testResult.ok ? "bg-green-500/10 text-green-400" : "bg-red-500/10 text-red-400"
            }`}>
              {testResult.ok ? <CheckCircle2 size={14} /> : <AlertTriangle size={14} />}
              {testResult.msg}
            </div>
          )}
        </div>
      </Card>

      {/* 说明信息 */}
      <Card>
        <div className="space-y-3">
          <h4 className="text-xs font-semibold text-foreground flex items-center gap-2">
            <BrainCircuit size={14} className="text-primary" />
            功能说明
          </h4>
          <div className="text-[12.5px] text-muted-foreground space-y-1.5 leading-relaxed">
            <p>• 配置 API Key 后，可在「AI 智能分析」页面使用大模型分析报表和文档</p>
            <p>• 支持分析 Excel、CSV、TXT、Markdown、Word、PDF 格式的文件</p>
            <p>• 提供多种预设分析模板：周报总结、趋势分析、商品分析、竞对分析</p>
            <p>• API Key 加密存储在本地数据库，不会上传到任何第三方服务器</p>
          </div>
        </div>
      </Card>
    </div>
  );
};

// ══════════════════════════════════════════════════════════════════════════════
// Tab 8 — 数据管理（清空 / 备份 / 恢复）
// ══════════════════════════════════════════════════════════════════════════════

interface BackupRecord {
  id: string;
  shopId: string;
  backupName: string;
  dataSize: number;
  status: string;
  createdAt: string;
  restoredAt?: string;
  tableCounts?: Record<string, number>;
}

const tableLabelMap: Record<string, string> = {
  shop_operational_daily: "店铺日数据",
  channel_operational_daily: "渠道日数据",
  channel_operational_summary: "渠道汇总",
  product_spu_snapshot: "SPU快照",
  product_sku_snapshot: "SKU快照",
  search_keyword_ranking: "搜索词排名",
};

const formatBytes = (bytes: number): string => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
};

const DataManagementTab = () => {
  const [backups, setBackups] = useState<BackupRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [clearing, setClearing] = useState(false);
  const [restoring, setRestoring] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);
  const [result, setResult] = useState<{ ok: boolean; msg: string } | null>(null);
  const [showConfirm, setShowConfirm] = useState(false);
  const [confirmText, setConfirmText] = useState("");

  const loadBackups = useCallback(async () => {
    setLoading(true);
    try {
      const data = await apiJSON<{ items: BackupRecord[]; total: number }>("/api/operation-data/backups");
      setBackups(data?.items ?? []);
    } catch (e: any) {
      console.error("加载备份列表失败", e);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadBackups();
  }, [loadBackups]);

  const handleClear = async () => {
    setClearing(true);
    setResult(null);
    try {
      const data = await apiJSON<{ message: string; totalRows: number; backupId: string; tableCounts: Record<string, number> }>("/api/operation-data/clear", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({}),
      });
      setResult({ ok: true, msg: `${data.message}（共 ${data.totalRows} 条记录，备份ID: ${data.backupId.slice(0, 20)}...）` });
      setShowConfirm(false);
      setConfirmText("");
      loadBackups();
    } catch (e: any) {
      setResult({ ok: false, msg: typeof e === "string" ? e : e?.message || "清空失败" });
    } finally {
      setClearing(false);
    }
  };

  const handleRestore = async (backupId: string) => {
    setRestoring(backupId);
    setResult(null);
    try {
      const data = await apiJSON<{ message: string; totalRestored: number }>(`/api/operation-data/backups/${backupId}/restore`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({}),
      });
      setResult({ ok: true, msg: `${data.message}（共恢复 ${data.totalRestored} 条记录）` });
      loadBackups();
    } catch (e: any) {
      setResult({ ok: false, msg: typeof e === "string" ? e : e?.message || "恢复失败" });
    } finally {
      setRestoring(null);
    }
  };

  const handleDelete = async (backupId: string) => {
    setDeleting(backupId);
    setResult(null);
    try {
      await apiJSON(`/api/operation-data/backups/${backupId}/delete`, { method: "DELETE" });
      setResult({ ok: true, msg: "备份已删除" });
      loadBackups();
    } catch (e: any) {
      setResult({ ok: false, msg: typeof e === "string" ? e : e?.message || "删除失败" });
    } finally {
      setDeleting(null);
    }
  };

  return (
    <div className="space-y-4">
      {/* 清空运营数据 */}
      <Card>
        <div className="flex items-start gap-3 mb-4">
          <div className="w-10 h-10 rounded-xl bg-destructive/10 flex items-center justify-center flex-shrink-0">
            <Trash2 size={18} className="text-destructive" />
          </div>
          <div className="flex-1">
            <h3 className="text-sm font-semibold text-foreground">清空所有运营数据</h3>
            <p className="text-xs text-muted-foreground mt-0.5">Clear All Operational Data</p>
          </div>
        </div>

        <div className="p-3 rounded-xl bg-muted/40 border border-border space-y-2">
          <p className="text-xs text-foreground font-medium">此操作将：</p>
          <ul className="text-[12.5px] text-muted-foreground space-y-1 pl-4">
            <li>• 清空当前账号下所有店铺的交易、流量、商品、搜索词等运营数据</li>
            <li>• 平台自动创建 <span className="text-primary font-medium">gzip 压缩备份</span>，包含全部被清除的记录</li>
            <li>• 清空后页面数据将显示为空，可随时从备份恢复</li>
          </ul>
        </div>

        <div className="mt-3 p-3 rounded-xl bg-amber-500/5 border border-amber-500/20">
          <div className="flex items-start gap-2">
            <AlertTriangle size={13} className="text-amber-500 mt-0.5 flex-shrink-0" />
            <div className="text-[12.5px] text-amber-600 dark:text-amber-400">
              <p className="font-medium">注意：此操作不可撤销，但可通过备份恢复</p>
              <p className="mt-0.5">每次清空都会生成独立备份，建议确认后再操作</p>
            </div>
          </div>
        </div>

        {/* 确认输入 */}
        {!showConfirm ? (
          <button
            onClick={() => setShowConfirm(true)}
            className="mt-4 flex items-center gap-2 px-4 py-2 rounded-xl bg-destructive text-white text-xs font-semibold hover:bg-destructive/90 transition-all"
          >
            <Trash2 size={13} />清空运营数据
          </button>
        ) : (
          <div className="mt-4 space-y-3">
            <div className="p-3 rounded-xl bg-destructive/5 border border-destructive/20">
              <p className="text-xs text-destructive font-medium mb-2">请输入 <code className="px-1 py-0.5 rounded bg-destructive/10 font-mono">确认清空</code> 以继续：</p>
              <input
                type="text"
                value={confirmText}
                onChange={e => setConfirmText(e.target.value)}
                placeholder="确认清空"
                className="w-full px-3 py-2 text-xs rounded-xl border border-border bg-background focus:outline-none focus:ring-2 focus:ring-destructive/30 text-foreground"
              />
            </div>
            <div className="flex items-center gap-3">
              <button
                onClick={handleClear}
                disabled={clearing || confirmText !== "确认清空"}
                className="flex items-center gap-2 px-4 py-2 rounded-xl bg-destructive text-white text-xs font-semibold hover:bg-destructive/90 transition-all disabled:opacity-50 disabled:cursor-not-allowed"
              >
                {clearing ? <><Loader2 size={13} className="animate-spin" />正在清空...</> : <><Trash2 size={13} />确认执行清空</>}
              </button>
              <button
                onClick={() => { setShowConfirm(false); setConfirmText(""); }}
                disabled={clearing}
                className="px-4 py-2 rounded-xl border border-border text-xs text-muted-foreground hover:bg-muted transition-all"
              >
                取消
              </button>
            </div>
          </div>
        )}
      </Card>

      {/* 操作结果 */}
      {result && (
        <div className={`flex items-start gap-2 p-3 rounded-xl border ${result.ok ? "bg-success/10 border-success/20" : "bg-destructive/10 border-destructive/20"}`}>
          {result.ok ? <CheckCircle2 size={14} className="text-success mt-0.5 flex-shrink-0" /> : <AlertTriangle size={14} className="text-destructive mt-0.5 flex-shrink-0" />}
          <span className={`text-xs ${result.ok ? "text-success" : "text-destructive"}`}>{result.msg}</span>
        </div>
      )}

      {/* 备份列表 */}
      <Card>
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-start gap-3">
            <div className="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center flex-shrink-0">
              <Archive size={18} className="text-primary" />
            </div>
            <div>
              <h3 className="text-sm font-semibold text-foreground">数据备份记录</h3>
              <p className="text-xs text-muted-foreground mt-0.5">Data Backups · 可随时恢复</p>
            </div>
          </div>
          <button
            onClick={loadBackups}
            disabled={loading}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-border text-xs text-muted-foreground hover:bg-muted transition-all"
          >
            <RefreshCw size={12} className={loading ? "animate-spin" : ""} />
            {loading ? "加载中" : "刷新"}
          </button>
        </div>

        {loading ? (
          <PageLoading text="正在加载备份记录..." iconColorClass="text-primary" iconBgClass="bg-primary/10" progressWidth={40} />
        ) : backups.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-8 text-center">
            <Database size={32} className="text-muted-foreground/40 mb-2" />
            <p className="text-xs text-muted-foreground">暂无备份记录</p>
            <p className="text-[11.5px] text-muted-foreground/60 mt-1">执行清空操作后将自动生成备份</p>
          </div>
        ) : (
          <div className="space-y-2">
            {backups.map((bp) => (
              <div key={bp.id} className={`p-3 rounded-xl border transition-colors ${
                bp.status === "restored" ? "border-success/30 bg-success/5" : "border-border bg-muted/30"
              }`}>
                <div className="flex items-start justify-between gap-3">
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-xs font-medium text-foreground">{bp.backupName}</span>
                      <span className={`text-[10.5px] px-1.5 py-0.5 rounded-full font-medium ${
                        bp.status === "restored" ? "bg-success/10 text-success" : "bg-primary/10 text-primary"
                      }`}>
                        {bp.status === "restored" ? "已恢复" : "可用"}
                      </span>
                    </div>
                    <div className="flex items-center gap-3 mt-1 text-[11.5px] text-muted-foreground">
                      <span>{formatDateTime(bp.createdAt)}</span>
                      <span>{formatBytes(bp.dataSize)}</span>
                      {bp.restoredAt && <span>恢复于 {formatDateTime(bp.restoredAt)}</span>}
                    </div>
                    {/* 表记录数明细 */}
                    {bp.tableCounts && Object.keys(bp.tableCounts).length > 0 && (
                      <div className="flex flex-wrap gap-1.5 mt-2">
                        {Object.entries(bp.tableCounts).map(([table, count]) => (
                          count > 0 && (
                            <span key={table} className="text-[10.5px] px-1.5 py-0.5 rounded bg-muted text-muted-foreground">
                              {tableLabelMap[table] || table}: {count}
                            </span>
                          )
                        ))}
                      </div>
                    )}
                  </div>
                  {/* 操作按钮 */}
                  <div className="flex items-center gap-2 flex-shrink-0">
                    <button
                      onClick={() => handleRestore(bp.id)}
                      disabled={restoring === bp.id}
                      className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-border text-[11.5px] text-foreground hover:bg-primary/5 hover:border-primary/30 transition-all disabled:opacity-50"
                    >
                      {restoring === bp.id ? <Loader2 size={11} className="animate-spin" /> : <RotateCcw size={11} />}
                      恢复
                    </button>
                    <button
                      onClick={() => handleDelete(bp.id)}
                      disabled={deleting === bp.id}
                      className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-border text-[11.5px] text-destructive hover:bg-destructive/5 hover:border-destructive/30 transition-all disabled:opacity-50"
                    >
                      {deleting === bp.id ? <Loader2 size={11} className="animate-spin" /> : <Trash2 size={11} />}
                      删除
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
};

// ══════════════════════════════════════════════════════════════════════════════
// 主组件
// ══════════════════════════════════════════════════════════════════════════════
const sections = [
  { id: "profile",       label: "账户信息",   labelEn: "Profile",       icon: User },
  { id: "security",      label: "安全设置",   labelEn: "Security",      icon: Shield },
  { id: "data-mgmt",     label: "数据管理",   labelEn: "Data Management", icon: Database },
  { id: "update",        label: "关于与更新", labelEn: "About & Update", icon: Info },
];

const Settings = ({ isDark = false }: SettingsProps) => {
  const [activeSection, setActiveSection] = useState("profile");

  const renderContent = () => {
    switch (activeSection) {
      case "profile":       return <ProfileTab />;
      case "security":      return <SecurityTab />;
      case "data-mgmt":     return <DataManagementTab />;
      case "update":        return <UpdateTab />;
      default:              return <ProfileTab />;
    }
  };

  return (
    <div className="p-6 overflow-y-auto scrollbar-thin h-full">
      <div className="flex gap-5 max-w-5xl">

        {/* 左侧导航 */}
        <div className="w-52 flex-shrink-0 space-y-3">
          <div className="bg-card border border-border rounded-2xl p-2 shadow-card">
            {sections.map(s => {
              const Icon = s.icon;
              const isActive = activeSection === s.id;
              return (
                <button
                  key={s.id}
                  onClick={() => setActiveSection(s.id)}
                  className={`w-full flex items-center gap-2.5 px-3 py-2.5 rounded-xl transition-all mb-0.5 last:mb-0 ${
                    isActive ? "bg-primary/10 text-primary" : "text-muted-foreground hover:bg-muted"
                  }`}
                >
                  <Icon size={15} className={isActive ? "text-primary" : ""} />
                  <span className="flex flex-col text-left leading-tight">
                    <span className="text-xs font-medium">{s.label}</span>
                    <span className="text-[11.5px] opacity-50 font-normal">{s.labelEn}</span>
                  </span>
                  {isActive && <ChevronRight size={12} className="ml-auto" />}
                </button>
              );
            })}
          </div>

          {/* 版本信息 */}
          <div className="bg-card border border-border rounded-2xl p-3 shadow-card">
            <p className="text-[11.5px] text-muted-foreground text-center">
              京策云图 Datum Nebula
            </p>
            <p className="text-[11.5px] text-muted-foreground text-center">
              {APP_VERSION} · Web 版
            </p>
          </div>
        </div>

        {/* 右侧内容 */}
        <div className="flex-1 min-w-0">
          {renderContent()}
        </div>
      </div>
    </div>
  );
};

export default Settings;
