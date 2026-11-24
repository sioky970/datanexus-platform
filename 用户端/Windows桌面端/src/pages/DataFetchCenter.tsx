import { useState, useEffect, useRef, useMemo } from "react";
import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { Rocket, Loader2, CheckCircle2, Activity, ListChecks, Clock, ChevronDown, RefreshCw, AlertTriangle, ClipboardList } from "lucide-react";
import EngineStatusBar from "../components/EngineStatusBar";
import FetchGuide, { GuideStep } from "../components/FetchGuide";
import ResultSummary from "../components/ResultSummary";
import SubIndustryPicker from "../components/SubIndustryPicker";
import { CollectFailureDialog, CollectFailureInfo } from "../components/CollectFailureDialog";

interface LastRun {
  ok?: boolean;
  startedAt?: string;
  finishedAt?: string;
  elapsedSec?: number;
  error?: string;
  result?: {
    flowName?: string;
    date?: string;
    pageTotal?: number;
    pageSuccess?: number;
    pageFailed?: number;
    pageSkipped?: number;
  };
}

interface LogEntry {
  id: number;
  time: string;
  level: "info" | "ok" | "warn" | "error";
  message: string;
  channel?: string;
}

interface FlowListItem {
  id: string;
  flowCode: string;
  flowName: string;
  versionNo: number;
  pageCount: number;
}

interface FlowRunResult {
  runId: string;
  flowCode: string;
  flowName: string;
  date: string;
  pageTotal: number;
  pageSuccess: number;
  pageFailed: number;
  status: string;
  error?: string;
  pages?: any[];
  summary?: any;
}

let logSeq = 0;
function pushLog(logs: LogEntry[], level: LogEntry["level"], message: string, channel?: string): LogEntry[] {
  logSeq += 1;
  return [
    ...logs,
    {
      id: logSeq,
      time: new Date().toLocaleTimeString("zh-CN", { hour12: false }),
      level,
      message,
      channel,
    },
  ].slice(-200);
}

const DataFetchCenter = () => {
  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  // 执行状态
  const [running, setRunning] = useState(false);
  const [currentStep, setCurrentStep] = useState<string>("");
  const [stepProgress, setStepProgress] = useState<string>("");
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const logBoxRef = useRef<HTMLDivElement>(null);
  // 日志折叠：默认收起，点一键采集后自动展开
  const [logsOpen, setLogsOpen] = useState(false);

  // 引导步骤状态：京东登录态 / 行业绑定
  const [jdLoggedIn, setJdLoggedIn] = useState(false);
  const [subIndustryReady, setSubIndustryReady] = useState(false);
  const [jobDone, setJobDone] = useState(false);

  // 行业榜单类目（本机缓存）：未选择时先弹窗确认，再到商智页面人工指引选择
  const [industryCategory, setIndustryCategory] = useState<{ cached: boolean; category: string; categoryPath?: string }>({
    cached: false,
    category: "",
  });
  const [categoryPromptOpen, setCategoryPromptOpen] = useState(false);
  const [categoryGuiding, setCategoryGuiding] = useState(false);

  // 定时自动采集（2026-11-05）：调度器发 collect-auto-start 后，走与手动点击同一套流程；
  // 完成后回报调度器（决定成功日期 / 30 分钟退避）
  const autoRunRef = useRef(false);
  const oneClickRef = useRef<(() => Promise<void>) | null>(null);
  // 自动采集待开始/进行中：禁用「一键采集」，避免手动与自动双重启动
  const [autoActive, setAutoActive] = useState(false);
  const reportAutoResult = (ok: boolean, message: string) => {
    if (!autoRunRef.current) return;
    autoRunRef.current = false;
    invoke("platform_auto_collect_report", { ok, message }).catch(() => {});
  };

  // 上次采集上传时间（读取本地 upload_records，取最近一次成功上传）
  const [lastUploadTime, setLastUploadTime] = useState<string>("");
  const refreshLastUpload = async () => {
    try {
      const data = await invoke<any>("platform_upload_records");
      const rows = Array.isArray(data?.rows) ? data.rows : [];
      const okRow = rows.find((r: any) => r?.status === "ok");
      setLastUploadTime(okRow?.created_at || "");
    } catch {
      setLastUploadTime("");
    }
  };

  // M8-4 回执到期提醒：GET /api/plan-feedbacks 取待回执/逾期最近一条，
  // 文案与网页端运营计划页提示条一致（填报仍在网页端回执中心完成）
  const [feedbackDue, setFeedbackDue] = useState<{ status: string; dueAt: string; planTitle: string } | null>(null);
  const refreshFeedbackDue = async () => {
    if (!isTauri) return;
    try {
      const data = await invoke<any>("platform_plan_feedbacks");
      const rows = Array.isArray(data?.rows) ? data.rows : [];
      const due = rows.find((r: any) => r?.status === "overdue") || rows.find((r: any) => r?.status === "pending");
      setFeedbackDue(due ? { status: due.status, dueAt: due.dueAt || "", planTitle: due.planTitle || "" } : null);
    } catch {
      setFeedbackDue(null);
    }
  };

  // 已加载的流程组列表（用于选择默认）
  const [flows, setFlows] = useState<FlowListItem[]>([]);
  const [defaultFlow, setDefaultFlow] = useState<FlowListItem | null>(null);
  const [savedDefaultFlowCode, setSavedDefaultFlowCode] = useState<string>("");
  // 流程组列表加载状态（失败可自动/手动重试，避免瞬时网络或平台重启窗口把用户卡死）
  const [flowsLoading, setFlowsLoading] = useState(false);
  const [flowsError, setFlowsError] = useState<string>("");

  // 最终执行结果
  const [result, setResult] = useState<FlowRunResult | null>(null);
  // 最近一次 sidecar lastRun（供 ResultSummary + 引导步骤使用）
  const [lastRun, setLastRun] = useState<LastRun | null>(null);
  // 采集失败提示（弹窗询问是否查看采集日志）
  const [failureInfo, setFailureInfo] = useState<CollectFailureInfo | null>(null);
  // 已弹过失败提示的运行（按 finishedAt 去重，避免自动轮询重复弹窗）
  const lastFailureShownRef = useRef<string>("");

  // 定时自动采集（Rust 调度器触发，不经过本页 run）失败时同样弹窗：
  // 空闲时轮询 sidecar 最近一次结果，出现新的失败运行则提示查看日志。
  useEffect(() => {
    if (!("__TAURI__" in window)) return;
    const timer = window.setInterval(async () => {
      if (running) return;
      const s = await invoke<any>("sidecar_run_status").catch(() => null);
      const last = s?.lastRun;
      if (!last || s?.busy) return;
      const ok = last.ok && !(last.result?.pageFailed > 0);
      const key = String(last.finishedAt || "");
      if (ok || !key || lastFailureShownRef.current === key) return;
      lastFailureShownRef.current = key;
      setLastRun(last as LastRun);
      setFailureInfo({
        error: last.error || "采集完成，但存在失败页面",
        failedPages: last.result?.pageFailed ?? 0,
        totalPages: last.result?.pageTotal ?? 0,
      });
    }, 4000);
    return () => window.clearInterval(timer);
  }, [running]);

  // 日志自动滚动到底部
  useEffect(() => {
    if (logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [logs]);

  // 监听采集日志
  useEffect(() => {
    if (!isTauri) return;
    let un: (() => void) | undefined;
    listen<{ task?: string; step?: string; channel?: string; level?: string; message: string }>("collect_log", (e) => {
      const p = e.payload;
      const isFlowChannel = p.channel === "collect_flow";
      const isAutoFetch = p.task === "auto_fetch" || p.task === "shop_data";
      if (!isFlowChannel && !isAutoFetch) return;
      const rawLevel = p.level ?? p.step ?? "info";
      const level =
        rawLevel === "error" ? "error" :
        rawLevel === "warn" || rawLevel === "warning" ? "warn" :
        "info";
      setLogs((prev) => pushLog(prev, level, p.message, p.channel || p.task));
    }).then((fn) => { un = fn; });
    return () => un?.();
  }, [isTauri]);

  // 拉取已发布流程组列表：失败自动重试（共 3 次尝试，间隔 3s），
  // 用于自愈「平台重启窗口/瞬时网络抖动」；重试仍失败则展示手动重试入口
  const reloadFlows = () => {
    if (!isTauri || flowsLoading) return;
    setFlowsLoading(true);
    setFlowsError("");
    const attempt = (left: number) => {
      invoke<any>("platform_collect_flow_list")
        .then((data) => {
          const list = Array.isArray(data?.list) ? data.list : [];
          setFlows(list);
          setFlowsLoading(false);
          setLogs((prev) => pushLog(prev, "info", `已加载 ${list.length} 个已发布采集流程组`, "init"));
        })
        .catch((e: any) => {
          const err = typeof e === "string" ? e : e?.message || "拉取流程组列表失败";
          if (left > 0) {
            setLogs((prev) => pushLog(prev, "warn", `${err}，3 秒后自动重试（剩余 ${left} 次）`, "init"));
            window.setTimeout(() => attempt(left - 1), 3000);
          } else {
            setFlowsLoading(false);
            setFlowsError(err);
            setLogs((prev) => pushLog(prev, "error", `${err}（可点击「重试」重新拉取）`, "init"));
          }
        });
    };
    attempt(2);
  };

  // 加载已发布流程组列表 + 读取保存的默认流程组
  useEffect(() => {
    if (!isTauri) return;

    reloadFlows();

    // 读取本地保存的默认流程组code
    invoke<string | null>("db_get_config", { key: "default_collect_flow_code" })
      .then((code) => {
        if (code) {
          setSavedDefaultFlowCode(code);
        }
      })
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isTauri]);

  // 根据已加载流程组与保存的默认值，解析当前默认采集组
  useEffect(() => {
    if (flows.length === 0) return;
    if (savedDefaultFlowCode && flows.some((f) => f.flowCode === savedDefaultFlowCode)) {
      const found = flows.find((f) => f.flowCode === savedDefaultFlowCode)!;
      setDefaultFlow(found);
      setLogs((prev) => pushLog(prev, "ok", `当前默认采集组：${found.flowName}（${found.flowCode}）`, "init"));
    } else {
      setDefaultFlow(flows[0]);
      setLogs((prev) =>
        pushLog(
          prev,
          "info",
          savedDefaultFlowCode
            ? `保存的默认组「${savedDefaultFlowCode}」不可用，使用第一个已发布组：${flows[0].flowName}`
            : `未设置默认组，使用第一个已发布组：${flows[0].flowName}`,
          "init",
        ),
      );
    }
  }, [flows, savedDefaultFlowCode]);

  // 挂载时读取上次采集上传时间 + M8-4 提示数据（回执待办）
  useEffect(() => {
    if (isTauri) {
      refreshLastUpload();
      refreshFeedbackDue();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isTauri]);

  // 引导状态：轮询京东登录态（采集引擎是否已登录京东）
  useEffect(() => {
    if (!isTauri) return;
    const tick = async () => {
      try {
        const jd = await invoke<any>("sidecar_jd_status");
        const loggedIn = jd?.loginState === "logged_in" || !!(jd?.shopName || jd?.shopId);
        setJdLoggedIn(!!loggedIn);
      } catch {
        setJdLoggedIn(false);
      }
      const auto = await invoke<any>("platform_auto_collect_state").catch(() => null);
      if (auto) {
        setAutoActive(!!auto.pending || !!auto.running);
        // 自动采集进行中且本页尚未启动 → 走与手动点击同一套流程
        if (auto.running && !autoRunRef.current) {
          autoRunRef.current = true;
          void oneClickRef.current?.();
        }
      }
    };
    void tick();
    const timer = window.setInterval(tick, 4000);
    return () => window.clearInterval(timer);
  }, [isTauri]);

  // 引导状态：读取行业/细分行业绑定（未设置时引导用户先完成）
  const refreshIndustryReady = () => {
    if (!isTauri) return;
    invoke<any>("platform_industry_binding")
      .then((d) => {
        const b = d?.binding;
        setSubIndustryReady(!!b && !!(b.subIndustry || "").trim());
      })
      .catch(() => setSubIndustryReady(false));
    // 行业榜单类目：读取本机缓存（未选择时采集前会弹窗引导）
    invoke<any>("sidecar_industry_category")
      .then((d) => {
        const info = d?.data ?? d;
        setIndustryCategory({
          cached: !!info?.cached,
          category: String(info?.category || ""),
          categoryPath: String(info?.categoryPath || ""),
        });
      })
      .catch(() => setIndustryCategory({ cached: false, category: "" }));
  };
  useEffect(() => {
    refreshIndustryReady();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isTauri]);

  // 执行采集流程（前置校验通过后由 handleOneClickFetch / 类目引导完成后调用）
  const runFetchFlow = async () => {
    if (!defaultFlow) {
      setLogs((prev) => pushLog(prev, "error", "没有已发布的采集流程组，请先在管理后台创建并发布流程组", "main"));
      return;
    }
    // 采集不再依赖服务端店铺身份判定：客户端已在本机完成京东登录，直接发起采集

    setRunning(true);
    setResult(null);
    setLogsOpen(true); // 采集开始：自动展开执行日志
    setLogs((prev) => pushLog(prev, "info", `===== 开始一键数据获取 =====`, "main"));
    setLogs((prev) => pushLog(prev, "info", `默认采集流程组：${defaultFlow.flowName}（${defaultFlow.flowCode}）`, "main"));
    setCurrentStep("run_flow");
    setStepProgress("正在采集引擎（sidecar）中发起采集...");

    try {
      // sidecar_run 内部会先确保 sidecar 已启动（Rust 侧），异步采集，结果经轮询读取
      await invoke("sidecar_run", {
        flowCode: defaultFlow.flowCode,
        source: autoRunRef.current ? "auto" : undefined,
      });
      setLogs((prev) => pushLog(prev, "ok", "采集已在引擎（sidecar）中启动，正在轮询进度...", "main"));
    } catch (e: any) {
      const err = typeof e === "string" ? e : e?.message || "执行失败";
      setLogs((prev) => pushLog(prev, "error", `发起采集失败：${err}`, "main"));
      if (err.startsWith("NOT_LOGGED_IN:")) {
        setLogs((prev) => pushLog(prev, "error", "提示：检测到商户后台未登录，请先在弹出的 Chromium 窗口中完成扫码登录后再重试。", "hint"));
      }
      setRunning(false);
      setCurrentStep("");
      setStepProgress("");
      refreshLastUpload();
      reportAutoResult(false, err);
      return;
    }

    // 轮询 sidecar 运行状态直至完成（busy=false）
    const timer = window.setInterval(async () => {
      try {
        const s = await invoke<any>("sidecar_run_status");
        if (s?.busy) return; // 仍在采集中
        window.clearInterval(timer);
        setRunning(false);
        setCurrentStep("");
        setStepProgress("");
        const last = s?.lastRun;
        if (last) {
          const ok = last.ok && !(last.result?.pageFailed > 0);
          setLastRun(last as LastRun);
          setResult({
            runId: last.runId || "",
            flowCode: last.result?.flowCode || defaultFlow.flowCode,
            flowName: last.result?.flowName || defaultFlow.flowName,
            date: last.result?.date || "",
            pageTotal: last.result?.pageTotal ?? 0,
            pageSuccess: last.result?.pageSuccess ?? 0,
            pageFailed: last.result?.pageFailed ?? 0,
            status: last.ok ? "success" : "failed",
            error: last.error,
          } as FlowRunResult);
          setLogs((prev) =>
            pushLog(
              prev,
              ok ? "ok" : "warn",
              `一键数据获取${ok ? "完成" : "结束（部分失败）"}：${last.result?.flowName || defaultFlow.flowName}（成功 ${last.result?.pageSuccess ?? 0}/${last.result?.pageTotal ?? 0} 页，失败 ${last.result?.pageFailed ?? 0}，用时 ${last.elapsedSec ?? 0}s）`,
              "main"
            )
          );
          if (last.error) setLogs((prev) => pushLog(prev, "error", `执行失败：${last.error}`, "main"));
          // 采集失败 / 部分失败：弹窗询问是否查看采集日志（非阻塞弹窗）
          if (!ok) {
            lastFailureShownRef.current = String(last.finishedAt || "");
            setFailureInfo({
              error: last.error || "采集完成，但存在失败页面",
              failedPages: last.result?.pageFailed ?? 0,
              totalPages: last.result?.pageTotal ?? 0,
            });
          }
          // 自动采集：回报调度器结果
          reportAutoResult(
            !!ok,
            ok
              ? `成功 ${last.result?.pageSuccess ?? 0}/${last.result?.pageTotal ?? 0} 页`
              : last.error || `存在失败页面 ${last.result?.pageFailed ?? 0} 页`
          );
        } else {
          setLogs((prev) => pushLog(prev, "warn", "未取到本次采集结果", "main"));
          reportAutoResult(false, "未取到本次采集结果");
        }
        setLogs((prev) => pushLog(prev, "ok", "===== 一键数据获取结束 =====", "main"));
        refreshLastUpload();
        refreshFeedbackDue();
        // 完成标记（采集数据已由引擎侧落库并上传平台）
        setJobDone(true);
        setTimeout(refreshIndustryReady, 1500);
      } catch {
        // 轮询瞬时失败不中断，等待下一轮
      }
    }, 2000);
  };

  // 一键采集前置：行业榜单类目未缓存时先弹窗确认，确认后进入页面指引
  const handleOneClickFetch = async () => {
    if (!isTauri) return;
    if (!defaultFlow) {
      setLogs((prev) => pushLog(prev, "error", "没有已发布的采集流程组，请先在管理后台创建并发布流程组", "main"));
      reportAutoResult(false, "没有已发布的采集流程组");
      return;
    }
    // 套餐校验（2026-11-05）：未设置套餐 / 已到期时在采集前直接提示，不进入采集
    const plan = await invoke<any>("platform_plan_status").catch(() => null);
    if (plan && plan.active === false) {
      const msg = String(plan.message || "当前账号未设置套餐，请联系客服开通后再采集");
      setLogs((prev) => pushLog(prev, "error", msg, "main"));
      reportAutoResult(false, msg);
      return;
    }
    try {
      await invoke("sidecar_start");
      const d = await invoke<any>("sidecar_industry_category");
      const info = d?.data ?? d;
      setIndustryCategory({
        cached: !!info?.cached,
        category: String(info?.category || ""),
        categoryPath: String(info?.categoryPath || ""),
      });
      if (!info?.cached) {
        setCategoryPromptOpen(true);
        return;
      }
    } catch {
      // 读取缓存失败不阻断采集：引擎侧会按缓存缺失跳过行业榜单页
    }
    await runFetchFlow();
  };

  // 用户确认后：打开商智行业榜单页，在页面绘制文字 + 气泡指引，等待选择类目并点击查询
  const handleConfirmCategoryGuide = async () => {
    setCategoryPromptOpen(false);
    setCategoryGuiding(true);
    setRunning(true);
    setCurrentStep("industry_category");
    setStepProgress("请在采集浏览器中选择行业类目并点击「查询」…");
    setLogsOpen(true);
    setLogs((prev) => pushLog(prev, "info", "行业榜单尚未选择类目：已打开商智页面，请按页面指引选择类目并点击「查询」", "hint"));
    try {
      const d = await invoke<any>("sidecar_industry_category_guide", { timeoutMs: 300000 });
      const info = d?.data ?? d;
      if (!info?.category) throw new Error("未获取到已选择的类目");
      setIndustryCategory({ cached: true, category: info.category, categoryPath: info.categoryPath });
      setLogs((prev) => pushLog(prev, "ok", `行业榜单类目已保存：${info.categoryPath || info.category}（后续采集自动沿用）`, "hint"));
      // 类目已同步到平台「行业选择」数据（user_industry_bindings.sub_industry）
      const platform = info?.platform;
      if (platform?.saved) {
        setSubIndustryReady(true);
        setLogs((prev) => pushLog(prev, "ok", `类目已同步到平台行业数据（细分行业）：${platform.subIndustry || info.category}`, "hint"));
      } else if (platform && !platform.saved) {
        setLogs((prev) => pushLog(prev, "warn", `类目已保存在本机，但同步到平台失败：${platform.error || "未知原因"}（不影响本次采集）`, "hint"));
      }
      setCategoryGuiding(false);
      await runFetchFlow();
    } catch (e: any) {
      const err = typeof e === "string" ? e : e?.message || "类目选择失败";
      setLogs((prev) => pushLog(prev, "error", `行业榜单类目选择失败：${err}`, "hint"));
      setRunning(false);
      setCategoryGuiding(false);
      setCurrentStep("");
      setStepProgress("");
      reportAutoResult(false, err);
    }
  };

  // 取消类目引导（同时通知 sidecar 结束等待）
  const handleCancelCategoryGuide = async () => {
    setCategoryPromptOpen(false);
    try {
      await invoke("sidecar_industry_category_cancel");
    } catch {
      /* 忽略 */
    }
    setCategoryGuiding(false);
    setRunning(false);
    setCurrentStep("");
    setStepProgress("");
    reportAutoResult(false, "用户取消类目设置");
  };

  // 定时自动采集启动：调用与手动点击相同的 handleOneClickFetch（不做第二套流程）
  oneClickRef.current = handleOneClickFetch;
  useEffect(() => {
    if (!isTauri) return;
    let un: (() => void) | undefined;
    listen("collect-auto-start", () => {
      if (autoRunRef.current) return;
      autoRunRef.current = true;
      void oneClickRef.current?.();
    })
      .then((fn) => {
        un = fn;
      })
      .catch(() => {});
    return () => un?.();
  }, [isTauri]);

  // 保存当前选择为默认流程组（持久化到本地 DB）
  const saveAsDefault = async (flow: FlowListItem) => {
    if (!isTauri) return;
    try {
      await invoke("db_set_config", { key: "default_collect_flow_code", value: flow.flowCode });
      setDefaultFlow(flow);
      setSavedDefaultFlowCode(flow.flowCode);
      setLogs((prev) => pushLog(prev, "ok", `已将「${flow.flowName}（${flow.flowCode}）」保存为默认采集组`, "config"));
    } catch (e: any) {
      const err = typeof e === "string" ? e : e?.message || "保存失败";
      setLogs((prev) => pushLog(prev, "error", `保存默认采集组失败：${err}`, "config"));
    }
  };

  // 清空日志
  const clearLogs = () => setLogs([]);

  // 日志颜色映射
  const levelColor: Record<LogEntry["level"], string> = {
    info: "text-slate-400",
    ok: "text-emerald-400",
    warn: "text-amber-400",
    error: "text-red-400",
  };
  const levelDot: Record<LogEntry["level"], string> = {
    info: "bg-slate-400",
    ok: "bg-emerald-400",
    warn: "bg-amber-400",
    error: "bg-red-400",
  };

  const primaryButtonClass =
    "flex items-center justify-center gap-2 px-6 py-3 text-sm font-semibold rounded-xl bg-gradient-to-r from-primary to-primary/80 text-primary-foreground hover:opacity-90 transition-opacity disabled:opacity-50 disabled:cursor-not-allowed w-full";

  // 采集引导四步状态（对齐前台 ShopLogin）：
  // ① 登录京东 ② 设置行业/细分 ③ 一键采集 ④ 查看结果
  const jdDone = jdLoggedIn || !!lastRun?.result?.date;
  const indDone = subIndustryReady;
  const collectActive = running;
  const resultDone = !!lastRun && !running;
  const guideSteps = useMemo<GuideStep[]>(() => {
    return [
      {
        key: "jd",
        title: "登录京东",
        desc: jdDone
          ? "已登录京东商家后台"
          : "在上方「连接状态」条点击「登录京东」，在弹出的窗口中扫码",
        state: jdDone ? "done" : jdLoggedIn === false && jobDone ? "pending" : "pending",
      },
      {
        key: "industry",
        title: "设置行业与细分行业",
        desc: indDone
          ? `行业与细分行业已设置；行业榜单类目${industryCategory.cached ? `已选择（${industryCategory.categoryPath || industryCategory.category}）` : "首次采集时会引导选择"}`
          : "未设置时热搜词页会被跳过，请在下方「行业 / 细分行业」卡片中设置",
        state: indDone ? "done" : "pending",
      },
      {
        key: "collect",
        title: "一键采集",
        desc: collectActive
          ? `正在执行流程组采集（${stepProgress || "..."}）`
          : defaultFlow
          ? `当前默认流程组：${defaultFlow.flowName}（${defaultFlow.flowCode}）`
          : "暂无已发布流程组",
        state: collectActive ? "active" : resultDone ? "done" : "pending",
      },
      {
        key: "result",
        title: "采集完成",
        desc: lastRun
          ? lastRun.ok
            ? `采集完成：${lastRun.result?.date || ""} 成功 ${lastRun.result?.pageSuccess ?? 0}/${lastRun.result?.pageTotal ?? 0} 页，已自动上传平台`
            : `采集失败：${lastRun.error || "未知错误"}`
          : "采集完成后自动上传平台；分析内容需在「分析生成」页手动发起",
        state: resultDone ? (lastRun?.ok ? "done" : "error") : "pending",
      },
    ];
  }, [jdDone, indDone, running, subIndustryReady, jobDone, lastRun, defaultFlow, stepProgress, jdLoggedIn, industryCategory.cached, industryCategory.categoryPath]);

  return (
    <div className="p-4 lg:p-6 overflow-y-auto scrollbar-thin h-full">
      <div className="max-w-4xl space-y-5">

        {/* 标题 + 上次上传时间 */}
        <div className="flex items-end justify-between gap-4 flex-wrap mb-2">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-primary/20 to-indigo-500/20 flex items-center justify-center">
              <Rocket size={20} className="text-primary" />
            </div>
            <div>
              <h2 className="text-base font-bold text-foreground">数据采集</h2>
              <p className="text-xs text-muted-foreground">一键采集京东店铺经营数据，完成后自动上传至平台</p>
            </div>
          </div>
          <div className="text-right">
            <div className="flex items-center justify-end gap-1.5 text-[12px] text-muted-foreground">
              <Clock size={12} className="text-primary/70" />
              <span>上次采集上传</span>
            </div>
            <div className={`mt-0.5 text-[14px] font-semibold ${lastUploadTime ? "text-emerald-400" : "text-muted-foreground"}`}>
              {lastUploadTime || "暂无记录"}
            </div>
          </div>
        </div>

        {/* M8-4 回执到期提醒：方案执行到期后需回填回执，逾期将影响后续方案质量（填报在网页端回执中心） */}
        {feedbackDue && (
          <div className="flex items-start gap-2 px-3 py-2.5 rounded-xl bg-amber-500/10 border border-amber-500/25 text-xs">
            <ClipboardList size={14} className="text-amber-500 shrink-0 mt-0.5" />
            <span className="leading-relaxed flex-1 min-w-0 text-foreground/90">
              {feedbackDue.planTitle ? `「${feedbackDue.planTitle}」` : "本期方案"}有待填写回执
              {feedbackDue.dueAt ? `（应填时间 ${feedbackDue.dueAt.slice(0, 16).replace("T", " ")}）` : ""}
              ，请及时回填执行情况；
              {feedbackDue.status === "overdue"
                ? "已逾期，后续方案将标注「未收到回执」。"
                : "逾期未填将标注「未收到回执」。"}
              请在网页端「回执中心」完成填报。
            </span>
          </div>
        )}

        {/* 连接状态条：采集引擎 + 京东登录态 + 登录入口（技术细节在设置页） */}
        <EngineStatusBar />

        {/* 采集引导四步 */}
        <FetchGuide steps={guideSteps} />

        {/* 细分行业（京东品类）：热搜词等页面用 {{subIndustry}} 做商智品类筛选；
            行业榜单页（industry-top）改为使用本机选择并缓存的类目（首次采集时引导） */}
        <SubIndustryPicker />

        {/* 一键执行卡片 */}
        <div className="bg-card border border-border rounded-2xl p-6 shadow-card">
          <div className="space-y-4">
            <div className="flex items-start gap-3">
              <div className="w-8 h-8 rounded-lg bg-primary/10 flex items-center justify-center flex-shrink-0">
                <Rocket size={16} className="text-primary" />
              </div>
              <div className="flex-1 min-w-0">
                <h3 className="text-sm font-semibold text-foreground mb-1">一键采集</h3>
                <p className="text-xs text-muted-foreground leading-relaxed">
                  点击下方按钮自动完成：<span className="text-foreground/80 font-medium">登录校验 → 采集昨日经营数据 → 上传平台</span>。
                  若提示未登录京东，请先在上方状态条完成扫码登录。
                </p>
              </div>
            </div>

            {/* 默认采集组显示 */}
            <div className="px-4 py-3 rounded-xl bg-muted/40 border border-border/50">
              <div className="flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <div className="text-[13px] text-muted-foreground mb-0.5">当前默认采集流程组</div>
                  {defaultFlow ? (
                    <div className="text-sm font-semibold text-foreground truncate">
                      {defaultFlow.flowName}（{defaultFlow.flowCode}） · {defaultFlow.pageCount} 页
                    </div>
                  ) : flowsError ? (
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-1.5 text-sm text-destructive min-w-0">
                        <AlertTriangle size={14} className="shrink-0" />
                        <span className="truncate">流程组列表拉取失败：{flowsError}</span>
                      </div>
                      <button
                        onClick={reloadFlows}
                        disabled={flowsLoading}
                        className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary/10 text-primary text-xs font-semibold hover:bg-primary/20 transition-colors shrink-0 disabled:opacity-50"
                      >
                        {flowsLoading ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
                        重试
                      </button>
                    </div>
                  ) : (
                    <div className="flex items-center gap-2 text-sm text-muted-foreground">
                      {flowsLoading && <Loader2 size={13} className="animate-spin" />}
                      {flowsLoading ? "正在拉取已发布流程组..." : "暂无已发布采集流程组"}
                    </div>
                  )}
                </div>
              </div>
            </div>

            {/* 可选：切换默认采集组 */}
            {flows.length > 1 && (
              <div className="space-y-2">
                <div className="text-[13px] font-semibold text-muted-foreground uppercase tracking-wide px-1">选择其他作为默认</div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  {flows.map((f) => (
                    <button
                      key={f.flowCode}
                      onClick={() => saveAsDefault(f)}
                      disabled={running || (defaultFlow?.flowCode === f.flowCode)}
                      className={`flex items-center justify-between gap-2 px-3 py-2 text-xs rounded-xl border transition-colors ${
                        defaultFlow?.flowCode === f.flowCode
                          ? "border-primary bg-primary/10 text-primary"
                          : "border-border bg-background/60 text-foreground hover:bg-muted/60 disabled:opacity-50"
                      }`}
                    >
                      <span className="truncate">{f.flowName}（{f.flowCode}）</span>
                      {defaultFlow?.flowCode === f.flowCode && <CheckCircle2 size={12} />}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* 当前步骤提示 */}
            {running && currentStep && (
              <div className="flex items-start gap-2 px-3 py-2 rounded-lg bg-primary/10 border border-primary/20 text-primary text-xs">
                <Loader2 size={14} className="animate-spin mt-0.5 shrink-0" />
                <div className="leading-relaxed">
                  <div className="font-semibold">当前执行：{stepProgress}</div>
                </div>
              </div>
            )}

            {/* 一键开始按钮（自动采集即将开始/进行中时禁用，避免双重启动） */}
            <button
              onClick={handleOneClickFetch}
              disabled={running || autoActive || !defaultFlow || !isTauri}
              className={primaryButtonClass}
            >
              {running ? (
                <>
                  <Loader2 size={16} className="animate-spin" />
                  正在执行流程组采集...
                </>
              ) : autoActive ? (
                <>
                  <Loader2 size={16} className="animate-spin" />
                  自动采集进行中...
                </>
              ) : (
                <>
                  <Rocket size={16} />
                  一键开始获取数据
                </>
              )}
            </button>
          </div>
        </div>

        {/* 采集执行概览（最近一次执行：成功/失败页数统计，属采集过程反馈） */}
        {lastRun ? (
          <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
            <div className="flex items-center gap-2 mb-3">
              <ListChecks size={14} className="text-primary" />
              <h3 className="text-xs font-semibold text-foreground">最近一次采集</h3>
            </div>
            <ResultSummary lastRun={lastRun} />
          </div>
        ) : null}

        {/* 执行日志（可折叠） */}
        <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
          <button
            onClick={() => setLogsOpen(!logsOpen)}
            className="w-full flex items-center gap-2 text-left"
          >
            <Activity size={14} className="text-primary shrink-0" />
            <span className="text-xs font-semibold text-foreground">执行日志</span>
            <span className="text-[12px] text-muted-foreground flex-1">实时推送</span>
            <ChevronDown size={14} className={`text-muted-foreground transition-transform ${logsOpen ? "" : "-rotate-90"}`} />
            <span
              onClick={(e) => {
                e.stopPropagation();
                clearLogs();
              }}
              className="text-[12px] px-2 py-1 rounded-lg border border-border hover:bg-muted transition-colors text-muted-foreground"
            >
              清空
            </span>
          </button>
          {logsOpen && (
            <div ref={logBoxRef} className="mt-3 h-[360px] overflow-y-auto scrollbar-thin bg-background/60 rounded-xl border border-border/50 p-3 space-y-1 font-mono text-[13px]">
              {logs.length === 0 ? (
                <p className="text-muted-foreground/60 text-center py-8">等待执行，点击「一键开始获取数据」后将实时显示进度</p>
              ) : (
                logs.map((l) => (
                  <div key={l.id} className="flex items-start gap-2 leading-relaxed">
                    <span className="text-muted-foreground/60 shrink-0">{l.time}</span>
                    <span className={`shrink-0 w-1.5 h-1.5 rounded-full mt-1.5 ${levelDot[l.level]}`} />
                    {l.channel && (
                      <span className="text-muted-foreground/70 shrink-0 max-w-[80px] truncate">{l.channel}</span>
                    )}
                    <span className={levelColor[l.level]}>{l.message}</span>
                  </div>
                ))
              )}
            </div>
          )}
        </div>

        {/* 行业榜单类目：首次未选择时的确认弹窗（页面内非阻塞弹窗，禁用原生 confirm） */}
        {categoryPromptOpen && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
            <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
              <div className="flex items-center gap-2">
                <AlertTriangle size={18} className="text-amber-400" />
                <h3 className="text-sm font-bold text-foreground">需要先选择行业榜单类目</h3>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
                检测到本机还没有保存行业榜单页的「类目」选择。确认后会自动打开商智「行业榜单」页，并用半透明遮罩 + 动态箭头指引操作；请选择与店铺一致的类目并点击「查询」。选择会保存到本机并同步到平台行业数据，后续采集直接沿用。
              </p>
              <div className="mt-5 flex items-center justify-end gap-2">
                <button
                  onClick={handleCancelCategoryGuide}
                  className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors"
                >
                  取消
                </button>
                <button
                  onClick={handleConfirmCategoryGuide}
                  className="px-4 py-2 text-xs font-semibold rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
                >
                  开始选择类目
                </button>
              </div>
            </div>
          </div>
        )}

        {/* 行业榜单类目：等待用户在采集浏览器中完成选择的提示 */}
        {categoryGuiding && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4">
            <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 shadow-2xl">
              <div className="flex items-center gap-2">
                <Loader2 size={18} className="text-primary animate-spin" />
                <h3 className="text-sm font-bold text-foreground">等待您在商智页面选择类目</h3>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
                已打开行业榜单页并绘制遮罩指引：页面其余区域变暗，「类目」筛选框与「查询」按钮处透亮并有动态箭头指向。请先选择与店铺一致的类目，再点击「查询」。完成后会自动保存并继续采集。
              </p>
              <div className="mt-5 flex items-center justify-end">
                <button
                  onClick={handleCancelCategoryGuide}
                  className="px-4 py-2 text-xs font-semibold rounded-lg border border-border text-muted-foreground hover:text-foreground transition-colors"
                >
                  取消
                </button>
              </div>
            </div>
          </div>
        )}

      </div>

      {/* 采集失败提示：询问是否查看采集日志（弹窗内直接展示采集引擎最近 500 条日志，可复制） */}
      <CollectFailureDialog
        info={failureInfo}
        onClose={() => setFailureInfo(null)}
      />
    </div>
  );
};

export default DataFetchCenter;
