/**
 * 发布版极简首页（2026-11-01）
 *
 * 发布版登录后仅保留一个「一键采集」按钮，点击后按顺序完成：
 *   1. 检查京东商家后台登录态；未登录 → 打开登录页并绘制扫码指引，等待扫码；
 *   2. 检查行业榜单类目缓存；未设置 → 打开行业榜单页并绘制遮罩指引，等待选择；
 *   3. 发起采集并轮询到完成。
 * 调试版（tauri dev）不使用该页面，仍为完整客户端 UI。
 *
 * 2026-11-02：
 *   - 顶部补充商户账户 / 店铺名称 / 店铺ID 展示；
 *   - 定时自动采集（由 Rust 调度器触发，不经过本页 run()）也会同步展示进度与结果。
 *
 * 2026-11-05：
 *   - 采集前校验京东登录店铺：必须能取到店铺名称与店铺ID，且名称与平台「设置」中的店铺名称完全一致；
 *   - 定时自动采集由调度器只负责判定与提醒，本页轮询自动采集状态并调用与手动采集同一套 run() 流程，
 *     自动采集待开始/进行中时禁用「一键采集」按钮，避免手动与自动双重启动。
 */
import { useEffect, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { DatabaseZap, Loader2, CheckCircle2, AlertTriangle, LogOut } from "lucide-react";
import { useTheme } from "../hooks/useTheme";
import { APP_VERSION } from "../config/version";
import logoDarkHorizontal from "../assets/logo-dark-horizontal.png";
import logoLightHorizontal from "../assets/logo-light-horizontal.png";
import { CollectFailureDialog, CollectFailureInfo } from "../components/CollectFailureDialog";
import AutoCollectPrompt from "../components/AutoCollectPrompt";

type Phase = "idle" | "login" | "category" | "collecting" | "done" | "error";

interface Props {
  session?: any;
  onLogout: () => void | Promise<void>;
}

interface RunProgress {
  done: number;
  total: number;
  failed: number;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// 平台店铺名称是否为默认值（新建用户写入「默认店铺」，老数据可能为空串）。
// 默认值场景允许客户端用京麦实采店铺名称确认一次。
const isDefaultShopName = (name: string) => {
  const t = String(name || "").trim();
  return !t || t === "默认店铺";
};

export default function ReleaseHome({ session, onLogout }: Props) {
  const { isDark } = useTheme();
  const [busy, setBusy] = useState(false);
  const [phase, setPhase] = useState<Phase>("idle");
  const [message, setMessage] = useState("点击下方按钮开始采集店铺数据");
  const [summary, setSummary] = useState("");
  // 类目缺失时的客户端内确认弹窗（明确征询用户后再打开商智页面选择）
  const [categoryPromptOpen, setCategoryPromptOpen] = useState(false);
  const [categoryGuiding, setCategoryGuiding] = useState(false);
  const categoryResolveRef = useRef<((ok: boolean) => void) | null>(null);
  // 平台店铺名称为默认值时，用京东实采店铺名称征询用户确认（每用户仅一次机会）
  const [shopNamePromptOpen, setShopNamePromptOpen] = useState(false);
  const shopNameResolveRef = useRef<((ok: boolean) => void) | null>(null);
  // 采集进度（手动 / 自动采集都展示）
  const [progress, setProgress] = useState<RunProgress | null>(null);
  const busyRef = useRef(false);
  // 京东实采店铺信息（登录后可取，优先于平台资料展示）
  const [jdShop, setJdShop] = useState<{ shopId: string; shopName: string }>({ shopId: "", shopName: "" });
  // 采集失败提示（询问是否查看采集日志）
  const [failureInfo, setFailureInfo] = useState<CollectFailureInfo | null>(null);
  // 定时自动采集状态（pending=即将开始，running=进行中）：用于禁用手动按钮，避免双重启动
  const [autoState, setAutoState] = useState<{ pending: boolean; running: boolean; message?: string }>({
    pending: false,
    running: false,
  });
  // 防止自动采集被重复启动（轮询与事件都只允许一次）
  const autoStartedRef = useRef(false);
  // 定时采集排期（平台按用户配置，默认 10:00）：顶部展示「自动采集时间」
  const [autoSchedule, setAutoSchedule] = useState<{ enabled: boolean; time: string } | null>(null);

  useEffect(() => {
    let alive = true;
    invoke<any>("platform_collect_schedule_info")
      .then((r) => {
        if (alive && r) {
          setAutoSchedule({ enabled: r.enabled !== false, time: String(r.time || "10:00") });
        }
      })
      .catch(() => {
        /* 排期读取失败不阻断页面，保持占位 */
      });
    return () => {
      alive = false;
    };
  }, []);

  const user = session?.user || {};
  const accountName = user.displayName || user.merchantName || user.username || "商户";
  const shopName = jdShop.shopName || user.primaryShopName || "—";
  const shopId = jdShop.shopId || user.primaryShopId || "—";

  const refreshJdShop = async () => {
    const st = await invoke<any>("sidecar_jd_status").catch(() => null);
    if (st) {
      setJdShop({ shopId: String(st.shopId || ""), shopName: String(st.shopName || "") });
    }
  };

  const applyRunResult = (lastRun: any): { ok: boolean; message: string } => {
    if (!lastRun) return { ok: false, message: "采集未返回结果" };
    const errText = String(lastRun.error || "");
    // 定时自动采集在京东未登录时会快速失败：提示用户手动点「一键采集」完成扫码登录
    if (/NOT_LOGGED_IN|未登录/i.test(errText)) {
      setPhase("error");
      setMessage("京东商家后台未登录，请点击「一键采集」并在弹出的浏览器中扫码登录");
      setSummary("");
      return { ok: false, message: "京东商家后台未登录" };
    }
    const total = lastRun.result?.pageTotal ?? 0;
    const success = lastRun.result?.pageSuccess ?? 0;
    const failed = lastRun.result?.pageFailed ?? 0;
    if (lastRun.ok && failed === 0) {
      setPhase("done");
      setMessage("采集完成");
      setSummary(`成功 ${success}/${total} 页 · 用时 ${lastRun.elapsedSec ?? 0}s`);
      return { ok: true, message: `采集完成：成功 ${success}/${total} 页` };
    } else {
      setPhase("error");
      setMessage(lastRun.error || "采集完成但存在失败页面");
      setSummary(`成功 ${success}/${total} 页 · 失败 ${failed} 页`);
      // 采集失败 / 部分失败：弹窗询问是否查看采集日志（失败现场已自动上报平台）
      setFailureInfo({
        error: lastRun.error || "采集完成，但存在失败页面",
        failedPages: failed,
        totalPages: total,
      });
      return {
        ok: false,
        message: lastRun.error || `采集完成但存在失败页面（失败 ${failed} 页）`,
      };
    }
  };

  // 以本机类目缓存为准提交平台：一级类目（主下拉）= 行业，最后一级（末级下拉）= 细分行业
  const syncIndustryToPlatform = async () => {
    const cat = await invoke<any>("sidecar_industry_category").catch(() => null);
    const info = cat?.data ?? cat;
    if (!info?.category) return;
    const segs = String(info.categoryPath || "")
      .split(/[>＞]/)
      .map((s: string) => s.trim())
      .filter(Boolean);
    const industryName = segs[0] || "";
    const subIndustry = String(info.category);
    await invoke("platform_set_sub_industry", { subIndustry, industryName }).catch(() => {});
  };

  // 进入页面时若引擎未启动则预启动，并读取一次京东店铺信息
  useEffect(() => {
    if (!("__TAURI__" in window)) return;
    invoke("sidecar_start")
      .then(async () => {
        await refreshJdShop();
        // 本机已选行业类目 → 同步到平台行业绑定（平台未绑定时按其自动建档）；
        // 否则用户 web 端「行业数据」页会一直提示「联系客服协助设置行业与细分行业」。
        await syncIndustryToPlatform();
      })
      .catch(() => {});
  }, []);

  // 定时自动采集由 Rust 调度器触发：调度器只判定「条件满足」并发出 collect-auto-start，
  // 实际采集走与手动采集相同的 run()；本 effect 轮询运行状态与自动采集状态。
  useEffect(() => {
    if (!("__TAURI__" in window)) return;
    let stopped = false;
    let sawBusy = false;
    const tick = async () => {
      const s = await invoke<any>("sidecar_run_status").catch(() => null);
      const auto = await invoke<any>("platform_auto_collect_state").catch(() => null);
      if (stopped) return;
      if (auto) {
        setAutoState({
          pending: !!auto.pending,
          running: !!auto.running,
          message: String(auto.message || ""),
        });
      }
      if (!s || busyRef.current) return;
      // 自动采集进行中且本页尚未启动 → 调用同一套 run()（autoStartedRef 保证只启动一次）
      if (auto?.running && !autoStartedRef.current && !busyRef.current) {
        void startAutoRun();
      }
      if (s.busy) {
        sawBusy = true;
        const p = s.progress || {};
        setPhase("collecting");
        setProgress({
          done: Number(p.pagesDone || 0),
          total: Number(p.pageTotal || 0),
          failed: Number(p.pagesFailed || 0),
        });
        setMessage(p.message || "正在自动采集店铺数据…");
      } else if (sawBusy) {
        sawBusy = false;
        setProgress(null);
        applyRunResult(s.lastRun);
        refreshJdShop();
      }
    };
    const id = window.setInterval(tick, 2000);
    tick();
    return () => {
      stopped = true;
      window.clearInterval(id);
    };
  }, []);

  // 自动采集启动：调用与手动点击完全相同的 run()，完成后回报调度器（决定成功日期/退避）。
  // 采用「轮询自动采集状态」触发（而不是仅靠一次事件），保证页面挂载较晚也不会漏掉自动采集。
  const runRef = useRef<(opts?: { auto?: boolean }) => Promise<{ ok: boolean; message: string }>>(
    async () => ({ ok: false, message: "" }),
  );
  const startAutoRun = async () => {
    if (autoStartedRef.current) return;
    autoStartedRef.current = true;
    try {
      const res = await runRef.current({ auto: true });
      await invoke("platform_auto_collect_report", {
        ok: res.ok,
        message: res.message,
      }).catch(() => {});
    } finally {
      autoStartedRef.current = false;
    }
  };

  const run = async (opts?: { auto?: boolean }): Promise<{ ok: boolean; message: string }> => {
    if (busyRef.current) return { ok: false, message: "采集正在进行中" };
    // 手动点击：自动采集即将开始/进行中时不允许启动（避免双重启动）
    if (!opts?.auto && (autoState.pending || autoState.running)) {
      setPhase("error");
      setMessage("自动采集即将开始或正在进行，请稍候…");
      return { ok: false, message: "自动采集即将开始或正在进行" };
    }
    busyRef.current = true;
    setBusy(true);
    setSummary("");
    setProgress(null);
    setPhase("login");
    setMessage("正在检查京东商家后台登录状态…");
    try {
      // ⓪ 套餐校验（2026-11-05）：未设置套餐 / 已到期时在采集前直接提示，不进入采集
      setMessage("正在校验账号套餐…");
      const plan = await invoke<any>("platform_plan_status").catch(() => null);
      if (plan && plan.active === false) {
        throw new Error(plan.message || "当前账号未设置套餐，请联系客服开通后再采集");
      }
      // 先确保引擎已启动（按钮点击时立即拉起，避免依赖挂载时预启动是否完成）
      await invoke("sidecar_start").catch(() => {});
      // ① 京东商家后台登录态：未登录则打开登录页（登录页会绘制扫码指引）
      const jd = await invoke<any>("sidecar_jd_status");
      let logged = jd?.loginState === "logged_in" || !!(jd?.shopName || jd?.shopId);
      if (!logged) {
        await invoke("sidecar_jd_login");
        setMessage("请在弹出的浏览器窗口中使用京东APP扫码登录，登录后会自动继续…");
        const deadline = Date.now() + 5 * 60 * 1000;
        while (Date.now() < deadline) {
          await sleep(2000);
          const st = await invoke<any>("sidecar_jd_status").catch(() => null);
          if (st?.loginState === "logged_in") {
            logged = true;
            break;
          }
          if (st?.loginState === "failed") {
            throw new Error(st?.lastError || "京东扫码登录失败，请重试");
          }
        }
        if (!logged) throw new Error("等待扫码登录超时，请重新点击一键采集");
        await sleep(1200);
      }

      // ①.5 店铺身份校验（2026-11-05）：必须取到京东店铺名称与店铺ID，且名称与平台设置一致。
      // 平台名称仍为默认值（默认店铺/空）时，用京麦实采店铺名征询用户确认，确认后写入平台
      //（每用户仅一次机会，由平台 default_shop_name_confirmed 标记保证）。
      let jdNow = jd;
      if (!jdNow?.shopName || !jdNow?.shopId) {
        jdNow = await invoke<any>("sidecar_jd_status").catch(() => jdNow);
      }
      const jdShopName = String(jdNow?.shopName || "").trim();
      const jdShopId = String(jdNow?.shopId || "").trim();
      const jdMerchantId = String(jdNow?.merchantId || "").trim();
      // 店铺ID口径：商家ID 优先、店铺ID 兜底（部分账号商智页不渲染店铺ID，只取到商家ID）
      const jdEffectiveId = jdMerchantId || jdShopId;
      if (!jdShopName || !jdEffectiveId) {
        throw new Error("未能获取京东店铺名称或店铺ID，已停止采集，请重新扫码登录后重试");
      }
      setJdShop({ shopName: jdShopName, shopId: jdEffectiveId });
      let platformShopName = String(user.primaryShopName || "").trim();
      // 平台绑定店铺的京东数字ID（/api/auth/me 的 jdShopId；旧数据 primaryShopId 可能就是数字ID）
      let platformJdShopId = String(user.jdShopId || "").trim();
      const sessionPrimaryShopId = String(user.primaryShopId || "").trim();
      if (!platformJdShopId && /^\d+$/.test(sessionPrimaryShopId)) {
        platformJdShopId = sessionPrimaryShopId;
      }
      try {
        const ps = await invoke<any>("platform_session");
        if (ps?.logged_in && ps?.user) {
          platformShopName = String(ps.user.primaryShopName || "").trim() || platformShopName;
          platformJdShopId = String(ps.user.jdShopId || "").trim() || platformJdShopId;
          const primaryShopId = String(ps.user.primaryShopId || "").trim();
          if (!platformJdShopId && /^\d+$/.test(primaryShopId)) {
            platformJdShopId = primaryShopId;
          }
        }
      } catch {
        /* 取最新资料失败时回退登录态里的店铺名称 */
      }
      if (isDefaultShopName(platformShopName)) {
        setMessage(`检测到平台店铺名称仍为默认值，是否将京东当前店铺「${jdShopName}」设为平台店铺名称？`);
        const confirmed = await new Promise<boolean>((resolve) => {
          shopNameResolveRef.current = resolve;
          setShopNamePromptOpen(true);
        });
        if (!confirmed) {
          throw new Error(
            "已取消：平台店铺名称仍为默认值，请先在用户后台「设置 → 账户信息」填写与京东一致的店铺名称后再采集",
          );
        }
        setMessage("正在同步店铺名称到平台…");
        try {
          await invoke("platform_confirm_default_shop", {
            shopName: jdShopName,
            shopId: jdShopId,
            merchantId: jdMerchantId,
          });
        } catch (e: any) {
          const err = typeof e === "string" ? e : e?.message || "同步店铺名称失败";
          throw new Error(`同步平台店铺名称失败：${err}`);
        }
        platformShopName = jdShopName;
      }
      if (jdShopName !== platformShopName) {
        throw new Error(
          `店铺名称不一致：京东当前登录店铺为「${jdShopName}」，平台设置为「${platformShopName}」，已停止采集`,
        );
      }
      // 平台绑定店铺有京东数字ID时，采集浏览器实际店铺ID必须与之一致（名称相同但换店同样终止）
      if (platformJdShopId && jdShopId !== platformJdShopId && jdMerchantId !== platformJdShopId) {
        throw new Error(
          `店铺身份不一致：采集浏览器当前店铺为「${jdShopName}」（店铺ID：${jdShopId}${
            jdMerchantId ? `，商家ID：${jdMerchantId}` : ""
          }），平台绑定店铺ID为「${platformJdShopId}」，已终止采集。请确认采集浏览器登录的是平台绑定店铺，或联系客服核对绑定。`,
        );
      }

      // ② 行业榜单类目：本机未保存时打开行业榜单页并绘制遮罩指引
      setPhase("category");
      setMessage("正在检查行业榜单类目…");
      const cat = await invoke<any>("sidecar_industry_category");
      const catInfo = cat?.data ?? cat;
      if (!catInfo?.cached) {
        // 先在客户端内明确征询用户，确认后再打开商智页面并绘制遮罩指引
        setMessage("检测到尚未设置行业榜单类目，等待确认…");
        const proceed = await new Promise<boolean>((resolve) => {
          categoryResolveRef.current = resolve;
          setCategoryPromptOpen(true);
        });
        if (!proceed) throw new Error("已取消类目设置");
        setMessage("采集流程已暂停：请按浏览器页面指引选择行业类目并点击「查询」…");
        setCategoryGuiding(true);
        try {
          const r = await invoke<any>("sidecar_industry_category_guide", { timeoutMs: 300000 });
          const d = r?.data ?? r;
          if (!d?.category) throw new Error(d?.error || "行业类目选择未完成，请重试");
        } finally {
          setCategoryGuiding(false);
        }
        await sleep(800);
      }

      // 每次采集开始前：以本机类目（缓存命中或刚刚选择）为准，提交/更新平台行业与细分行业
      setMessage("正在同步行业与细分行业到平台…");
      await syncIndustryToPlatform();

      // ③ 取默认已发布流程组并发起采集
      setPhase("collecting");
      setMessage("正在采集店铺数据…");
      const flowsRes = await invoke<any>("platform_collect_flow_list");
      const list = Array.isArray(flowsRes?.list) ? flowsRes.list : [];
      if (!list.length) throw new Error("没有已发布的采集流程组，请联系管理员");
      const savedCode = await invoke<string | null>("db_get_config", { key: "default_collect_flow_code" }).catch(
        () => null,
      );
      const flow = list.find((f: any) => f.flowCode === savedCode) || list[0];
      await invoke("sidecar_run", {
        flowCode: flow.flowCode,
        source: opts?.auto ? "auto" : undefined,
      });

      const deadline = Date.now() + 30 * 60 * 1000;
      let lastRun: any = null;
      while (Date.now() < deadline) {
        const s = await invoke<any>("sidecar_run_status").catch(() => null);
        if (s?.busy) {
          const p = s.progress || {};
          setProgress({
            done: Number(p.pagesDone || 0),
            total: Number(p.pageTotal || 0),
            failed: Number(p.pagesFailed || 0),
          });
          if (p.message) setMessage(p.message);
        } else {
          lastRun = s?.lastRun || null;
          break;
        }
        await sleep(2000);
      }
      if (!lastRun) throw new Error("采集超时或未返回结果，请重试");
      setProgress(null);
      const r = applyRunResult(lastRun);
      refreshJdShop();
      return r;
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "执行失败，请重试";
      setPhase("error");
      setMessage(msg);
      return { ok: false, message: msg };
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };
  // 自动采集事件读取最新的 run（同一套流程，不做第二份实现）
  runRef.current = run;

  const phaseLabel: Record<Phase, string> = {
    idle: "",
    login: "步骤 1 / 3 · 登录京东商家后台",
    category: "步骤 2 / 3 · 设置行业榜单类目",
    collecting: "步骤 3 / 3 · 采集数据",
    done: "已完成",
    error: "执行失败",
  };

  const collectingByAuto = !!progress && !busy;
  // 自动采集待开始/进行中：手动按钮禁用，避免与自动采集双重启动
  const autoActive = autoState.pending || autoState.running;
  const manualDisabled = busy || !!progress || autoActive;
  const buttonLabel = autoState.running
    ? "自动采集中…"
    : autoState.pending
      ? "自动采集即将开始…"
      : busy || progress
        ? "采集中…"
        : "一键采集";

  return (
    <div className="h-screen w-full flex flex-col bg-background">
      {/* 顶栏：仅品牌 Logo（不展示账号/店铺等调试信息） */}
      <header className="h-14 shrink-0 flex items-center px-6 border-b border-border/60">
        <img
          src={isDark ? logoDarkHorizontal : logoLightHorizontal}
          alt="京策云图"
          className="h-6 w-auto select-none"
          draggable={false}
        />
      </header>

      {/* 商户信息条：账户 / 店铺名称 / 店铺ID（京东实采值优先，未取到时回退平台资料） */}
      <div className="shrink-0 flex flex-wrap items-center gap-x-6 gap-y-1 px-6 py-2 border-b border-border/40 text-[11.5px] text-muted-foreground">
        <span>
          账户：<span className="font-medium text-foreground/85">{accountName}</span>
        </span>
        <span>
          店铺名称：<span className="font-medium text-foreground/85">{shopName}</span>
        </span>
        <span>
          店铺ID：<span className="font-medium text-foreground/85">{shopId}</span>
        </span>
        <span>
          自动采集：
          <span className="font-medium text-foreground/85">
            {autoSchedule ? (autoSchedule.enabled ? `每日 ${autoSchedule.time}` : "已关闭") : "—"}
          </span>
        </span>
      </div>

      <main className="flex-1 min-h-0 flex items-center justify-center px-6">
        <div className="w-full max-w-xl flex flex-col items-center text-center">
          <div className="w-16 h-16 rounded-2xl bg-primary/10 flex items-center justify-center">
            <DatabaseZap size={28} className="text-primary" />
          </div>
          <h1 className="mt-6 text-2xl font-bold text-foreground tracking-tight">一键采集</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            自动完成京东登录校验、类目设置与数据采集，无需其他操作
          </p>

          {(collectingByAuto ? "定时自动采集进行中" : phase !== "idle" && phaseLabel[phase]) && (
            <div className="mt-6 text-[12px] font-medium text-primary/80">
              {collectingByAuto ? "定时自动采集进行中" : phaseLabel[phase]}
            </div>
          )}

          <button
            onClick={() => void run()}
            disabled={manualDisabled}
            className={`mt-4 w-full max-w-sm h-14 rounded-2xl text-base font-semibold flex items-center justify-center gap-2 transition-all ${
              manualDisabled
                ? "bg-primary/60 text-primary-foreground cursor-not-allowed"
                : "bg-primary text-primary-foreground hover:opacity-90 active:scale-[0.99] shadow-lg shadow-primary/25"
            }`}
          >
            {manualDisabled ? <Loader2 size={18} className="animate-spin" /> : <DatabaseZap size={18} />}
            {buttonLabel}
          </button>

          {/* 采集进度：定时自动采集与手动采集都展示 */}
          {progress && (
            <div className="mt-4 w-full max-w-sm">
              <div className="h-1.5 w-full rounded-full bg-border/70 overflow-hidden">
                <div
                  className="h-full rounded-full bg-primary transition-all duration-500"
                  style={{
                    width: `${
                      progress.total ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 10
                    }%`,
                  }}
                />
              </div>
              <div className="mt-2 flex items-center justify-between text-[11px] text-muted-foreground">
                <span>{progress.total ? `${progress.done}/${progress.total} 页` : "准备中…"}</span>
                {progress.failed > 0 && <span className="text-amber-400">失败 {progress.failed} 页</span>}
              </div>
            </div>
          )}

          <div className="mt-5 flex items-start gap-2 max-w-md">
            {phase === "done" ? (
              <CheckCircle2 size={16} className="text-emerald-400 shrink-0 mt-0.5" />
            ) : phase === "error" ? (
              <AlertTriangle size={16} className="text-amber-400 shrink-0 mt-0.5" />
            ) : busy || progress ? (
              <Loader2 size={16} className="text-primary animate-spin shrink-0 mt-0.5" />
            ) : (
              <span className="w-4 h-4 shrink-0" />
            )}
            <p className="text-left text-[13px] leading-relaxed text-muted-foreground">
              {message}
              {summary && <span className="block mt-1 text-foreground/80">{summary}</span>}
            </p>
          </div>
          {autoState.pending && phase === "idle" && (
            <p className="mt-2 text-[11.5px] text-primary/70">
              自动采集条件已满足，即将自动开始，期间无需手动点击
            </p>
          )}
        </div>
      </main>

      {categoryPromptOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
            <div className="flex items-center gap-2">
              <AlertTriangle size={18} className="text-amber-400" />
              <h3 className="text-sm font-bold text-foreground">需要先选择行业榜单类目</h3>
            </div>
            <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
              检测到本机还没有保存行业榜单页的类目。确认后会打开商智「行业榜单」页面，并用遮罩 + 箭头指引您选择与店铺一致的类目，点「查询」后自动保存并继续采集。
            </p>
            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                onClick={() => {
                  setCategoryPromptOpen(false);
                  categoryResolveRef.current?.(false);
                  categoryResolveRef.current = null;
                }}
                className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors"
              >
                取消
              </button>
              <button
                onClick={() => {
                  setCategoryPromptOpen(false);
                  categoryResolveRef.current?.(true);
                  categoryResolveRef.current = null;
                }}
                className="px-4 py-2 text-xs font-semibold rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
              >
                开始选择类目
              </button>
            </div>
          </div>
        </div>
      )}

      {shopNamePromptOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
            <div className="flex items-center gap-2">
              <AlertTriangle size={18} className="text-amber-400" />
              <h3 className="text-sm font-bold text-foreground">确认平台店铺名称</h3>
            </div>
            <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
              检测到当前京东登录店铺为「{jdShop.shopName || "…"}」，平台店铺名称仍为默认值。是否将该店铺名称同步为平台店铺名称？
            </p>
            <p className="mt-2 text-[11.5px] leading-relaxed text-muted-foreground/70">
              每个用户仅有一次修改默认店铺的机会，确认后不可再次修改。
            </p>
            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                onClick={() => {
                  setShopNamePromptOpen(false);
                  shopNameResolveRef.current?.(false);
                  shopNameResolveRef.current = null;
                }}
                className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors"
              >
                暂不设置
              </button>
              <button
                onClick={() => {
                  setShopNamePromptOpen(false);
                  shopNameResolveRef.current?.(true);
                  shopNameResolveRef.current = null;
                }}
                className="px-4 py-2 text-xs font-semibold rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
              >
                确认是该店铺
              </button>
            </div>
          </div>
        </div>
      )}

      {categoryGuiding && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
            <div className="flex items-center gap-2">
              <Loader2 size={18} className="text-primary animate-spin" />
              <h3 className="text-sm font-bold text-foreground">等待您在采集浏览器中选择类目</h3>
            </div>
            <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
              采集流程已暂停。请在弹出的商智「行业榜单」页面中按遮罩指引选择与店铺一致的行业类目，然后点击「查询」。完成后会自动保存并继续采集。
            </p>
            <p className="mt-2 text-[11.5px] leading-relaxed text-muted-foreground/70">
              如页面提示已选好但仍未继续，可点击下方「我已选好并点击查询」手动确认。
            </p>
            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                onClick={() => {
                  setCategoryGuiding(false);
                  invoke("sidecar_industry_category_cancel").catch(() => {});
                }}
                className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors"
              >
                取消
              </button>
              <button
                onClick={() => invoke("sidecar_industry_category_force").catch(() => {})}
                className="px-4 py-2 text-xs font-semibold rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
              >
                我已选好并点击查询
              </button>
            </div>
          </div>
        </div>
      )}

      {/* 定时自动采集提醒（10 秒倒计时；与调试版共用同一组件） */}
      <AutoCollectPrompt />

      {/* 采集失败提示：询问是否查看采集日志（日志在此弹窗内查看与复制） */}
      <CollectFailureDialog info={failureInfo} onClose={() => setFailureInfo(null)} />

      <footer className="h-12 shrink-0 flex items-center justify-between px-6 border-t border-border/40">
        <span className="text-[11px] text-muted-foreground/60">{APP_VERSION}</span>
        <button
          onClick={onLogout}
          disabled={busy}
          className="flex items-center gap-1 text-[12px] text-muted-foreground/70 hover:text-foreground transition-colors disabled:opacity-40"
        >
          <LogOut size={12} />
          退出登录
        </button>
      </footer>
    </div>
  );
}
