// ==================== 分析生成（采集完成后继续生成分析内容） ====================
// 按需求：数据获取完成后，把「继续生成分析内容」的步骤过程完整可视化，并支持手动触发。
// 两段结构（两段都可点可看）：
//   ① 数据准备：行业数据 / 日报总结 / 总体分析 三阶段
//      —— GET /api/data-preparation/status、POST /api/data-preparation/ensure（幂等）
//   ② 页面分析生成：用户前端各业务页面的分析维度（按页面分组）
//      —— GET /api/analysis/entries（清单）、GET .../latest-all?shopId=（生成状态）、
//         POST /api/analysis/entries/{code}/execute（触发生成，成功即写平台报告缓存）
//
// 口径说明：触发时发送**通用提示词**（与 Go 后端自动生成路径同源），维度结构与字数由
// 后端 system prompt 决定；生成是同步阻塞调用，故批量进度 = 已完成数，无需轮询推断。

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  DatabaseZap,
  Loader2,
  Play,
  RefreshCw,
  Sparkles,
  CheckCircle2,
  XCircle,
  Clock,
  Layers,
} from "lucide-react";
import {
  ANALYSIS_PAGE_GROUPS,
  CODE_TO_PAGE,
  OTHER_GROUP_LABEL,
  PREP_STAGE_LABELS,
  PREP_STATUS_LABELS,
} from "../lib/analysisPages";

interface EntryRow {
  entryCode: string;
  entryName: string;
}

interface PrepStage {
  key: string;
  status: string;
  progress: number;
  message: string;
}

interface BatchState {
  running: boolean;
  done: number;
  total: number;
  currentCode: string;
  currentLabel: string;
  failed: number;
}

const IDLE_BATCH: BatchState = { running: false, done: 0, total: 0, currentCode: "", currentLabel: "", failed: 0 };

/** 时间格式化：把平台返回的 UTC 时间串成可比对的短格式 */
function fmtTime(raw?: string) {
  if (!raw) return "";
  const s = String(raw).trim();
  if (!s) return "";
  const d = new Date(s.includes("T") ? s : s.replace(" ", "T"));
  if (isNaN(d.getTime())) return s.slice(0, 16);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** 状态徽标 */
function Pill({ tone, children }: { tone: "ok" | "run" | "idle" | "err" | "skip"; children: React.ReactNode }) {
  const cls =
    tone === "ok"
      ? "bg-primary/10 text-primary"
      : tone === "run"
        ? "bg-amber-500/15 text-amber-600"
        : tone === "err"
          ? "bg-destructive/10 text-destructive"
          : tone === "skip"
            ? "bg-muted text-muted-foreground"
            : "bg-muted/60 text-muted-foreground";
  return <span className={`text-[11px] px-2 py-0.5 rounded-md font-medium shrink-0 ${cls}`}>{children}</span>;
}

export default function AnalysisGeneration() {
  const [shopId, setShopId] = useState("");
  const [shopName, setShopName] = useState("");
  const [entries, setEntries] = useState<EntryRow[]>([]);
  const [latest, setLatest] = useState<Record<string, any>>({});
  const [prep, setPrep] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState("");
  const [prepBusy, setPrepBusy] = useState(false);
  const [batch, setBatch] = useState<BatchState>(IDLE_BATCH);
  const [dimErrors, setDimErrors] = useState<Record<string, string>>({});
  const [logLine, setLogLine] = useState("");

  const batchRef = useRef(batch);
  batchRef.current = batch;

  // ── 会话：取主店铺（平台分析接口需 shopId；服务端会再归一到用户绑定店铺） ──
  const loadSession = useCallback(async () => {
    try {
      const s = await invoke<any>("platform_session");
      const u = s?.user || {};
      const sid = String(u.primaryShopId || u.primaryShopID || u.shopId || "").trim();
      setShopId(sid);
      setShopName(String(u.primaryShopName || u.merchantName || ""));
      return sid;
    } catch (e: any) {
      setErr(String(e));
      return "";
    }
  }, []);

  // ── 维度清单（后端权威，自动跟随平台配置，不随前端漂移） ──
  const loadEntries = useCallback(async () => {
    try {
      const r = await invoke<any>("platform_analysis_entries");
      const rows: any[] = Array.isArray(r?.rows) ? r.rows : Array.isArray(r) ? r : [];
      const mapped: EntryRow[] = rows
        .filter((x) => !x?.status || String(x.status) === "enabled")
        .map((x) => ({
          entryCode: String(x.entryCode || x.entry_code || ""),
          entryName: String(x.entryName || x.entry_name || x.defaultTitle || x.default_title || ""),
        }))
        .filter((x) => x.entryCode);
      setEntries(mapped);
      return mapped;
    } catch (e: any) {
      setErr((prev) => prev || String(e));
      return [];
    }
  }, []);

  // ── 生成状态：一次性拉全部维度是否已生成（返回 map：{code: {found, generatedAt, ...}}） ──
  const loadLatest = useCallback(async (sid: string) => {
    if (!sid) return;
    try {
      const r = await invoke<any>("platform_analysis_latest_all", { shopId: sid });
      setLatest(r && typeof r === "object" ? r : {});
    } catch (e: any) {
      setErr(String(e));
    }
  }, []);

  const loadPrep = useCallback(async () => {
    try {
      const r = await invoke<any>("platform_prep_status");
      setPrep(r || null);
      return r;
    } catch (e: any) {
      setErr((prev) => prev || String(e));
      return null;
    }
  }, []);

  // ── 初次加载 ──
  useEffect(() => {
    let alive = true;
    (async () => {
      setLoading(true);
      setErr("");
      const sid = await loadSession();
      if (!alive) return;
      await Promise.all([loadEntries(), loadPrep()]);
      if (sid) await loadLatest(sid);
      if (alive) setLoading(false);
    })();
    return () => {
      alive = false;
    };
  }, [loadSession, loadEntries, loadPrep, loadLatest]);

  // ── 数据准备未完成时轮询（4s）；完成即停 ──
  useEffect(() => {
    if (!prep) return;
    const pending = !prep.done;
    if (!pending && !prepBusy) return;
    const t = setInterval(() => {
      void loadPrep();
    }, 4000);
    return () => clearInterval(t);
  }, [prep, prepBusy, loadPrep]);

  // ── 组合分组：按用户前端页面分组，未收录的归「其他分析维度」 ──
  const groups = useMemo(() => {
    const byCode = new Map(entries.map((e) => [e.entryCode, e]));
    const used = new Set<string>();
    const out: { pageLabel: string; rows: EntryRow[] }[] = [];
    for (const g of ANALYSIS_PAGE_GROUPS) {
      const rows = g.codes.map((c) => byCode.get(c)).filter(Boolean) as EntryRow[];
      rows.forEach((r) => used.add(r.entryCode));
      if (rows.length) out.push({ pageLabel: g.pageLabel, rows });
    }
    const rest = entries.filter((e) => !used.has(e.entryCode));
    if (rest.length) out.push({ pageLabel: OTHER_GROUP_LABEL, rows: rest });
    return out;
  }, [entries]);

  const isGenerated = (code: string) => !!(latest[code] && latest[code].found !== false);
  const allCodes = entries.map((e) => e.entryCode);
  const generatedCount = allCodes.filter(isGenerated).length;

  // ── 单维度生成 ──
  const runOne = useCallback(
    async (row: EntryRow, skipRefresh = false) => {
      if (!shopId) return false;
      try {
        setDimErrors((prev) => {
          const n = { ...prev };
          delete n[row.entryCode];
          return n;
        });
        await invoke("platform_analysis_execute", { entryCode: row.entryCode, shopId });
        if (!skipRefresh) await loadLatest(shopId);
        return true;
      } catch (e: any) {
        setDimErrors((prev) => ({ ...prev, [row.entryCode]: String(e) }));
        return false;
      }
    },
    [shopId, loadLatest],
  );

  // ── 批量生成（顺序执行；进度 = 已完成数 / 总数） ──
  const runBatch = useCallback(
    async (codes: string[], title: string) => {
      if (!shopId || batchRef.current.running) return;
      const rows = codes
        .map((c) => entries.find((e) => e.entryCode === c))
        .filter(Boolean) as EntryRow[];
      if (!rows.length) return;
      setBatch({ running: true, done: 0, total: rows.length, currentCode: "", currentLabel: "", failed: 0 });
      let done = 0;
      let failed = 0;
      for (const row of rows) {
        const pageLabel = CODE_TO_PAGE[row.entryCode] || OTHER_GROUP_LABEL;
        const label = `${pageLabel} · ${row.entryName || row.entryCode}`;
        setBatch((b) => ({ ...b, currentCode: row.entryCode, currentLabel: label }));
        setLogLine(`${title}：正在生成「${label}」（${done + 1}/${rows.length}）`);
        // eslint-disable-next-line no-await-in-loop
        const ok = await runOne(row, true);
        if (!ok) failed += 1;
        done += 1;
        setBatch((b) => ({ ...b, done, failed }));
      }
      setBatch({ running: false, done, total: rows.length, currentCode: "", currentLabel: "", failed });
      setLogLine(`${title}：完成 ${done - failed}/${rows.length}${failed ? `，失败 ${failed}` : ""}`);
      await loadLatest(shopId);
    },
    [shopId, entries, runOne, loadLatest],
  );

  const missingCodes = allCodes.filter((c) => !isGenerated(c));
  const generatedCodes = allCodes.filter(isGenerated);

  const prepStages: PrepStage[] = Array.isArray(prep?.stages) ? prep.stages : [];
  const prepOverall = Number(prep?.overall ?? 0);
  const prepDone = !!prep?.done;

  return (
    <div className="h-full overflow-y-auto scrollbar-thin bg-background">
      <div className="max-w-[1100px] mx-auto px-6 py-5 space-y-4">
        {/* ===== 页头 ===== */}
        <div className="flex items-start gap-3">
          <div className="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center shrink-0">
            <Sparkles size={18} className="text-primary" />
          </div>
          <div className="min-w-0 flex-1">
            <div className="text-[15px] font-semibold text-foreground">分析生成</div>
            <div className="text-[11px] text-muted-foreground mt-0.5">
              数据获取完成后，继续生成分析内容的步骤过程：先补齐数据准备三阶段，再按页面生成各维度分析报告
              {shopName ? `　·　当前店铺：${shopName}` : ""}
            </div>
          </div>
          <button
            onClick={async () => {
              setErr("");
              await Promise.all([loadEntries(), loadPrep()]);
              if (shopId) await loadLatest(shopId);
            }}
            disabled={loading || batch.running}
            className="flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-40 shrink-0"
          >
            <RefreshCw size={12} /> 刷新
          </button>
        </div>

        {err && (
          <div className="text-xs text-destructive bg-destructive/5 border border-destructive/20 rounded-lg px-3 py-2 break-all">
            {err}
          </div>
        )}
        {!shopId && !loading && (
          <div className="text-xs text-amber-600 bg-amber-500/10 border border-amber-500/20 rounded-lg px-3 py-2">
            未取到平台主店铺 ID（primaryShopId）：请先在「设置」确认已登录平台账号；分析生成接口需要店铺归属。
          </div>
        )}

        {/* ===== 第 1 段：数据准备（三阶段） ===== */}
        <section className="rounded-2xl border border-border bg-card overflow-hidden">
          <div className="flex items-center gap-3 px-4 py-3">
            <span className="w-6 h-6 rounded-lg bg-primary/15 text-primary text-xs font-bold flex items-center justify-center shrink-0">
              1
            </span>
            <DatabaseZap size={15} className="text-muted-foreground shrink-0" />
            <div className="min-w-0 flex-1">
              <div className="text-[13px] font-semibold text-foreground">数据准备</div>
              <div className="text-[11px] text-muted-foreground truncate">
                行业数据 · 日报总结 · 总体分析（采集入库后由平台编排，缺失可在此补齐）
              </div>
            </div>
            {prep && (
              <Pill tone={prepDone ? "ok" : prep?.waitingData ? "idle" : "run"}>
                {prepDone ? "已就绪" : prep?.waitingData ? "等待采集数据" : `进行中 ${prepOverall}%`}
              </Pill>
            )}
            <button
              onClick={async () => {
                setPrepBusy(true);
                setErr("");
                try {
                  const r = await invoke<any>("platform_prep_ensure");
                  setPrep(r || null);
                  setLogLine("已触发数据准备补齐（幂等，仅补缺失阶段）");
                } catch (e: any) {
                  setErr(String(e));
                } finally {
                  setPrepBusy(false);
                }
              }}
              disabled={prepBusy || loading}
              className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-40 shrink-0"
            >
              {prepBusy ? <Loader2 size={11} className="animate-spin" /> : <Play size={11} />}
              补齐缺失
            </button>
          </div>

          <div className="px-4 pb-4 pt-1 border-t border-border/40 space-y-3">
            {/* 总进度条 */}
            <div className="flex items-center gap-3">
              <div className="flex-1 h-2 rounded-full bg-muted overflow-hidden">
                <div
                  className="h-full bg-primary transition-all"
                  style={{ width: `${prepDone ? 100 : Math.max(0, Math.min(100, prepOverall))}%` }}
                />
              </div>
              <span className="text-[11px] text-muted-foreground w-12 text-right">
                {prepDone ? 100 : Math.max(0, Math.min(100, prepOverall))}%
              </span>
            </div>
            {prep?.latestFlowDate && (
              <div className="text-[11px] text-muted-foreground">最新经营日报数据日：{prep.latestFlowDate}</div>
            )}
            {prepStages.length === 0 && (
              <div className="text-xs text-muted-foreground italic px-1">
                {loading ? "加载中…" : "（平台未返回阶段状态）"}
              </div>
            )}
            {prepStages.map((st) => (
              <div key={st.key} className="flex items-center gap-3 text-xs">
                <span className="w-20 shrink-0 text-foreground">{PREP_STAGE_LABELS[st.key] || st.key}</span>
                <Pill tone={st.status === "done" ? "ok" : st.status === "running" ? "run" : st.status === "failed" ? "err" : st.status === "skipped" ? "skip" : "idle"}>
                  {PREP_STATUS_LABELS[st.status] || st.status}
                </Pill>
                <div className="flex-1 h-1.5 rounded-full bg-muted overflow-hidden">
                  <div className="h-full bg-primary transition-all" style={{ width: `${Math.max(0, Math.min(100, st.progress || 0))}%` }} />
                </div>
                <span className="w-8 text-right text-muted-foreground">{st.progress || 0}%</span>
                <span className="flex-1 min-w-0 truncate text-muted-foreground">{st.message || ""}</span>
              </div>
            ))}
          </div>
        </section>

        {/* ===== 第 2 段：页面分析生成 ===== */}
        <section className="rounded-2xl border border-border bg-card overflow-hidden">
          <div className="flex flex-wrap items-center gap-3 px-4 py-3">
            <span className="w-6 h-6 rounded-lg bg-primary/15 text-primary text-xs font-bold flex items-center justify-center shrink-0">
              2
            </span>
            <Layers size={15} className="text-muted-foreground shrink-0" />
            <div className="min-w-0 flex-1">
              <div className="text-[13px] font-semibold text-foreground">页面分析生成</div>
              <div className="text-[11px] text-muted-foreground truncate">
                用户前端各业务页面的分析维度：已生成 {generatedCount}/{allCodes.length}
              </div>
            </div>
            <button
              onClick={() => void runBatch(missingCodes, "生成全部缺失")}
              disabled={!shopId || batch.running || loading || missingCodes.length === 0}
              className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-40 shrink-0"
            >
              {batch.running ? <Loader2 size={11} className="animate-spin" /> : <Play size={11} />}
              生成全部缺失{missingCodes.length ? `（${missingCodes.length}）` : ""}
            </button>
            <button
              onClick={() => void runBatch(generatedCodes, "重新生成已生成")}
              disabled={!shopId || batch.running || loading || generatedCodes.length === 0}
              className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-40 shrink-0"
            >
              <RefreshCw size={11} /> 重新生成已生成{generatedCodes.length ? `（${generatedCodes.length}）` : ""}
            </button>
          </div>

          {/* 批量进度 */}
          {batch.running && (
            <div className="px-4 pb-3 space-y-2 border-t border-border/40 pt-3">
              <div className="flex items-center gap-3">
                <div className="flex-1 h-2 rounded-full bg-muted overflow-hidden">
                  <div
                    className="h-full bg-primary transition-all"
                    style={{ width: `${batch.total ? (batch.done / batch.total) * 100 : 0}%` }}
                  />
                </div>
                <span className="text-[11px] text-muted-foreground w-16 text-right">
                  {batch.done}/{batch.total}
                </span>
              </div>
              <div className="text-[11px] text-muted-foreground truncate">
                正在生成：{batch.currentLabel || "—"}
                {batch.failed ? `　（已失败 ${batch.failed}）` : ""}
              </div>
            </div>
          )}
          {!batch.running && logLine && (
            <div className="px-4 pb-3 pt-3 border-t border-border/40 text-[11px] text-muted-foreground truncate">{logLine}</div>
          )}

          {/* 分组清单 */}
          <div className="px-4 pb-4 pt-1 border-t border-border/40 space-y-3">
            {loading && entries.length === 0 && (
              <div className="flex items-center gap-2 text-xs text-muted-foreground py-6 justify-center">
                <Loader2 size={13} className="animate-spin" /> 正在拉取分析维度清单…
              </div>
            )}
            {!loading && entries.length === 0 && (
              <div className="text-xs text-muted-foreground text-center py-6">平台未返回任何分析维度</div>
            )}
            {groups.map((g) => (
              <div key={g.pageLabel} className="rounded-xl border border-border/60 overflow-hidden">
                <div className="px-3 py-2 bg-muted/40 text-[12px] font-semibold text-foreground flex items-center gap-2">
                  {g.pageLabel}
                  <span className="text-[11px] font-normal text-muted-foreground">
                    {g.rows.filter((r) => isGenerated(r.entryCode)).length}/{g.rows.length}
                  </span>
                </div>
                <div className="divide-y divide-border/40">
                  {g.rows.map((row) => {
                    const gen = latest[row.entryCode];
                    const generated = isGenerated(row.entryCode);
                    const running = batch.running && batch.currentCode === row.entryCode;
                    const errMsg = dimErrors[row.entryCode];
                    return (
                      <div key={row.entryCode} className="flex items-center gap-3 px-3 py-2">
                        <div className="min-w-0 flex-1">
                          <div className="text-xs text-foreground truncate">{row.entryName || row.entryCode}</div>
                          <div className="text-[10px] text-muted-foreground/70 truncate">
                            {row.entryCode}
                            {generated && gen?.generatedAt ? `　·　生成于 ${fmtTime(gen.generatedAt)}` : ""}
                            {errMsg ? `　·　${errMsg}` : ""}
                          </div>
                        </div>
                        {running ? (
                          <Pill tone="run">
                            <span className="inline-flex items-center gap-1">
                              <Loader2 size={10} className="animate-spin" /> 生成中
                            </span>
                          </Pill>
                        ) : errMsg ? (
                          <Pill tone="err">失败</Pill>
                        ) : generated ? (
                          <Pill tone="ok">
                            <span className="inline-flex items-center gap-1">
                              <CheckCircle2 size={10} /> 已生成
                            </span>
                          </Pill>
                        ) : (
                          <Pill tone="idle">
                            <span className="inline-flex items-center gap-1">
                              <Clock size={10} /> 未生成
                            </span>
                          </Pill>
                        )}
                        <button
                          onClick={() => void runOne(row)}
                          disabled={!shopId || batch.running}
                          className="text-[11px] px-2 py-1 rounded-md border border-border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-40 shrink-0"
                        >
                          {generated ? "重新生成" : "生成"}
                        </button>
                      </div>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        </section>

        {/* 失败明细 */}
        {Object.keys(dimErrors).length > 0 && (
          <div className="rounded-2xl border border-destructive/30 bg-destructive/5 px-4 py-3 space-y-1">
            <div className="text-[12px] font-semibold text-destructive flex items-center gap-1.5">
              <XCircle size={13} /> 生成失败明细
            </div>
            {Object.entries(dimErrors).map(([code, msg]) => (
              <div key={code} className="text-[11px] text-destructive/90 break-all">
                {code}：{msg}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
