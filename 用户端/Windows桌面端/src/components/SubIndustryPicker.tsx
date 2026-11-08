/**
 * SubIndustryPicker · 行业 + 细分行业（京东品类）设置
 *
 * 背景：采集流程组中「行业榜单」类页面用 {{subIndustry}} 占位符填商智的品类筛选，
 * 平台未设置细分行业时这些页面会被直接跳过（采集结果缺行业榜数据）。
 * 平台侧原本只能由客服在管理后台设置（web 前端明写「请联系客服协助设置」），
 * 这里让商户自己在客户端完成设置——含首次绑定行业。
 *
 * 数据来源：
 *   - 行业：平台行业目录 GET /api/industry/catalog（保证 industryCode 是正规目录项，
 *     AI 行业数据分析不受影响）
 *   - 细分行业：复用采集引擎 category_probe.js（与服务端无头浏览器方案同一份真源），
 *     由 sidecar 用本机京东登录态遍历商智「行业大盘」页的类目级联（一级/二级/三级），
 *     取最深选中段。
 *
 * ⚠️ 品类名必须取自京东商智实采值：采集脚本按「品类筛选命中绑定细分行业」判定，
 *    手填名称对不上同样会被跳过。
 * ⚠️ 枚举走 sidecar 自己的 Playwright Chromium（jd-profiles/u_<userId>），
 *    与内置浏览器 WebView2 的登录态物理隔离，必须先在 sidecar 窗口登录京东。
 * ⚠️ 平台规则：行业绑定后不可自助更改（仅「全类目数据」权限用户可切换），
 *    故首次绑定请选准。
 */
import { useCallback, useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { Layers, Loader2, RefreshCw, LogIn, CheckCircle2, AlertTriangle } from "lucide-react";

/** 平台行业绑定（GET /api/industry/binding） */
interface IndustryBinding {
  industryCode?: string;
  industryName?: string;
  subIndustry?: string;
}

/** 平台行业目录项（GET /api/industry/catalog） */
interface CatalogItem {
  industryCode: string;
  industryName: string;
}

/** 类目项：一级只有 name；二/三级带 parentName（用于级联过滤） */
interface CategoryItem {
  id?: string;
  name: string;
  parentName?: string;
}

/** 枚举状态（引擎 category_probe.js getEnrichState） */
interface EnrichState {
  state: "none" | "running" | "done" | "failed";
  permission: boolean | null;
  level1?: CategoryItem[];
  level2?: CategoryItem[];
  level3?: CategoryItem[];
  reason?: string;
  error?: string;
  loginRequired?: boolean;
  source?: string;
}

interface SidecarStatus {
  running: boolean;
  healthy: boolean;
}

interface JdStatus {
  account?: string;
  loginState?: string;
  shopId?: string;
  shopName?: string;
  lastError?: string;
}

export default function SubIndustryPicker() {
  const isTauri = typeof window !== "undefined" && "__TAURI__" in window;

  const [loading, setLoading] = useState(true);
  const [binding, setBinding] = useState<IndustryBinding | null>(null);
  const [catalog, setCatalog] = useState<CatalogItem[]>([]);
  const [open, setOpen] = useState(false);
  const [enrich, setEnrich] = useState<EnrichState | null>(null);
  const [probing, setProbing] = useState(false);
  const [needLogin, setNeedLogin] = useState(false);
  const [busy, setBusy] = useState(false);
  const [industryCode, setIndustryCode] = useState("");
  const [sel, setSel] = useState({ l1: "", l2: "", l3: "" });
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState<string | null>(null);

  const loadBinding = useCallback(async () => {
    if (!isTauri) {
      setLoading(false);
      return;
    }
    try {
      const d = await invoke<{ binding: IndustryBinding | null }>("platform_industry_binding");
      setBinding(d?.binding ?? null);
      setError(null);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }, [isTauri]);

  useEffect(() => {
    void loadBinding();
  }, [loadBinding]);

  /** 首次绑定才需要行业目录（已绑定后行业不可自助更改） */
  const loadCatalog = useCallback(async () => {
    try {
      const d = await invoke<{ catalog: CatalogItem[] }>("platform_industry_catalog");
      setCatalog(d?.catalog ?? []);
    } catch (e) {
      setError(String(e));
    }
  }, []);

  // 枚举为异步受理（完整三级遍历可达数分钟）：轮询 sidecar 状态直至 done/failed
  useEffect(() => {
    if (!probing || !isTauri) return;
    let stopped = false;
    const tick = async () => {
      try {
        const st = await invoke<EnrichState>("sidecar_category_status");
        if (stopped) return;
        setEnrich(st);
        if (st.state === "done" || st.state === "failed") setProbing(false);
      } catch {
        // sidecar 未就绪等瞬时失败：保留上一状态，下次轮询重试
      }
    };
    void tick();
    const timer = window.setInterval(() => void tick(), 2000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [probing, isTauri]);

  /** 启动枚举：确保 sidecar 运行 + 京东已登录，再触发类目遍历 */
  const startProbe = async (force: boolean) => {
    setBusy(true);
    setError(null);
    setSaved(null);
    setNeedLogin(false);
    setEnrich(null);
    setSel({ l1: "", l2: "", l3: "" });
    try {
      if (!binding) await loadCatalog();
      const status = await invoke<SidecarStatus>("sidecar_status");
      if (!status.running) await invoke("sidecar_start");
      const jd = await invoke<JdStatus>("sidecar_jd_status");
      const loggedIn = jd.loginState === "logged_in" || !!(jd.shopName || jd.shopId);
      setOpen(true);
      if (!loggedIn) {
        setNeedLogin(true);
        return;
      }
      await invoke("sidecar_category_probe", { force });
      setProbing(true);
    } catch (e) {
      setError(String(e));
      setOpen(true);
    } finally {
      setBusy(false);
    }
  };

  /** 唤起 sidecar 的京东扫码登录（真窗口） */
  const handleJdLogin = async () => {
    setBusy(true);
    setError(null);
    try {
      await invoke("sidecar_jd_login");
      setNeedLogin(true);
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  };

  const handleSave = async () => {
    const chosen = sel.l3 || sel.l2;
    if (!chosen) {
      setError("请至少选择到二级类目");
      return;
    }
    if (!binding && !industryCode) {
      setError("请先选择所属行业");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      if (binding) {
        // 已绑定：只更新细分行业（平台允许，不要求全类目权限）
        await invoke("platform_set_sub_industry", { subIndustry: chosen });
      } else {
        // 首次绑定：行业取平台目录项，细分行业取京东实采品类最深段
        const item = catalog.find((c) => c.industryCode === industryCode);
        await invoke("platform_bind_industry", {
          industryCode,
          industryName: item?.industryName ?? "",
          subIndustry: chosen,
        });
      }
      setSaved(chosen);
      setOpen(false);
      setEnrich(null);
      await loadBinding();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  };

  if (!isTauri || loading) return null;

  const sub = (binding?.subIndustry || "").trim();
  const l2Options = (enrich?.level2 || []).filter((x) => x.parentName === sel.l1);
  const l3Options = (enrich?.level3 || []).filter((x) => x.parentName === sel.l2);
  const chosen = sel.l3 || sel.l2;

  const buttonClass =
    "flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-xl border border-border hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed";
  const selectClass =
    "bg-muted/40 border border-border rounded-xl px-2 py-1.5 text-xs text-foreground disabled:opacity-50";

  return (
    <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2">
          <Layers size={14} className="text-primary" />
          <span className="text-xs font-semibold text-foreground">行业 / 细分行业（京东品类）</span>
          <span className="text-[12px] text-muted-foreground">
            行业榜单页按细分行业筛选，未设置会被跳过
          </span>
        </div>
        <div className="flex items-center gap-2">
          <button onClick={() => void loadBinding()} className={buttonClass}>
            <RefreshCw size={13} />
            刷新
          </button>
          <button onClick={() => void startProbe(false)} disabled={busy} className={buttonClass}>
            {busy ? <Loader2 size={13} className="animate-spin" /> : <Layers size={13} />}
            {!binding ? "设置行业与细分行业" : sub ? "修改细分行业" : "获取可选品类"}
          </button>
        </div>
      </div>

      <div className="px-3 py-2 rounded-xl bg-muted/40 text-[13px] leading-relaxed">
        {binding ? (
          <>
            <div className="text-muted-foreground">
              行业：{binding.industryName || binding.industryCode || "—"}
            </div>
            {sub ? (
              <div className="text-emerald-400">细分行业：{sub}</div>
            ) : (
              <div className="text-amber-400">
                未设置细分行业——「行业榜单 / 商家榜单 / 商品榜单」等页面会用该值做商智品类筛选，
                未设置时会被跳过（采集结果缺行业榜数据）。请点右上角「获取可选品类」选择。
              </div>
            )}
          </>
        ) : (
          <div className="text-amber-400">
            尚未绑定行业与细分行业。点右上角「设置行业与细分行业」：先选平台行业目录中的行业，
            再从京东商智实采类目中级联选出细分行业（建议选到三级）。
            <span className="text-muted-foreground">
              {" "}
              注意：行业绑定后不可自助更改，请选准。
            </span>
          </div>
        )}
        {saved && (
          <div className="flex items-center gap-1 text-emerald-400 mt-1">
            <CheckCircle2 size={12} />
            已保存：{saved}（下次采集生效）
          </div>
        )}
      </div>

      {/* 选择面板 */}
      {open && (
        <div className="mt-3 px-3 py-3 rounded-xl border border-border text-[13px] leading-relaxed space-y-2">
          {/* 首次绑定：行业取自平台行业目录 */}
          {!binding && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-muted-foreground">① 所属行业（平台行业目录）：</span>
              <select
                className={selectClass}
                value={industryCode}
                onChange={(e) => setIndustryCode(e.target.value)}
              >
                <option value="">
                  {catalog.length ? "请选择行业" : "行业目录加载中…"}
                </option>
                {catalog.map((c) => (
                  <option key={c.industryCode} value={c.industryCode}>
                    {c.industryName}
                  </option>
                ))}
              </select>
            </div>
          )}

          {needLogin && (
            <div className="text-amber-400 space-y-2">
              <div>
                采集引擎尚未登录京东——点「登录京东」在弹出的 Chromium 真实窗口中扫码；
                登录态与内置浏览器隔离，在内置窗口扫码对采集无效。
              </div>
              <div className="flex items-center gap-2">
                <button onClick={handleJdLogin} disabled={busy} className={buttonClass}>
                  {busy ? <Loader2 size={13} className="animate-spin" /> : <LogIn size={13} />}
                  登录京东
                </button>
                <button onClick={() => void startProbe(false)} disabled={busy} className={buttonClass}>
                  已扫码完成，开始获取品类
                </button>
              </div>
            </div>
          )}

          {!needLogin && probing && (
            <div className="flex items-center gap-2 text-foreground">
              <Loader2 size={13} className="animate-spin text-primary" />
              正在遍历商智「行业大盘」页的类目级联（完整三级遍历可能需要数分钟，
              请勿关闭弹出的浏览器窗口）…
            </div>
          )}

          {!needLogin && !probing && enrich?.state === "done" && enrich.permission === false && (
            <div className="flex items-start gap-1.5 text-red-400">
              <AlertTriangle size={12} className="mt-0.5 shrink-0" />
              <div>
                未能取到类目：{enrich.reason || enrich.error || "未知原因"}
                {enrich.loginRequired && "（京东登录态已失效，请重新「登录京东」后再试）"}
              </div>
            </div>
          )}

          {!needLogin && !probing && enrich?.state === "failed" && (
            <div className="text-red-400">枚举失败：{enrich.error || "未知错误"}</div>
          )}

          {!needLogin && !probing && enrich?.state === "done" && enrich.permission === true && (
            <>
              <div className="text-muted-foreground">
                {!binding && "② "}细分行业——类目来自京东商智实采（一级{" "}
                {enrich.level1?.length || 0} / 二级 {enrich.level2?.length || 0} / 三级{" "}
                {enrich.level3?.length || 0}），请逐级选择：
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  className={selectClass}
                  value={sel.l1}
                  onChange={(e) => setSel({ l1: e.target.value, l2: "", l3: "" })}
                >
                  <option value="">一级类目</option>
                  {(enrich.level1 || []).map((x) => (
                    <option key={x.name} value={x.name}>
                      {x.name}
                    </option>
                  ))}
                </select>
                <select
                  className={selectClass}
                  value={sel.l2}
                  disabled={!sel.l1 || l2Options.length === 0}
                  onChange={(e) => setSel((s) => ({ ...s, l2: e.target.value, l3: "" }))}
                >
                  <option value="">二级类目</option>
                  {l2Options.map((x) => (
                    <option key={x.name} value={x.name}>
                      {x.name}
                    </option>
                  ))}
                </select>
                {l3Options.length > 0 && (
                  <select
                    className={selectClass}
                    value={sel.l3}
                    disabled={!sel.l2}
                    onChange={(e) => setSel((s) => ({ ...s, l3: e.target.value }))}
                  >
                    <option value="">三级类目（可选，建议选到三级）</option>
                    {l3Options.map((x) => (
                      <option key={x.name} value={x.name}>
                        {x.name}
                      </option>
                    ))}
                  </select>
                )}
              </div>
              <div className="flex items-center gap-2">
                <span className="text-muted-foreground">
                  将保存为细分行业：
                  <span className="text-foreground font-medium">{chosen || "（未选择）"}</span>
                </span>
                <button onClick={handleSave} disabled={busy || !chosen} className={buttonClass}>
                  {busy ? <Loader2 size={13} className="animate-spin" /> : <CheckCircle2 size={13} />}
                  {binding ? "保存" : "绑定并保存"}
                </button>
                <button
                  onClick={() => void startProbe(true)}
                  disabled={busy}
                  className={buttonClass}
                  title="强制重新遍历商智类目（默认使用 24 小时内缓存）"
                >
                  重新获取
                </button>
                <button
                  onClick={() => {
                    setOpen(false);
                    setEnrich(null);
                    setError(null);
                  }}
                  className={buttonClass}
                >
                  取消
                </button>
              </div>
            </>
          )}

          {!needLogin && !probing && !enrich && (
            <div className="text-muted-foreground">正在准备枚举…</div>
          )}
        </div>
      )}

      {error && <div className="mt-2 text-[13px] text-red-400">{error}</div>}
    </div>
  );
}