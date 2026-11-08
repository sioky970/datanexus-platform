// ==================== 采集流程编辑器（采集组模式） ====================
// 三级结构：采集组（平台 collect_flow_groups）→ 组内 URL 清单 → 单 URL 六阶段流水线。
//   - 组操作与平台后端打通：列表 / 详情 / 新建 / 改名 / 修改 / 复制 / 删除 / 保存
//   - 组内 URL 为工作副本，编辑后「保存到平台」整组提交（保存后组回到草稿态）
//   - 每个 URL 六阶段全部可视化，便于调试定位问题：
//     1. 访问 URL（sidecar goto）2. 日期过滤（选昨日）3. 采集文本 4. 过滤纯文本
//     5. DeepSeek 总结 6. 总结入库

import { useEffect, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  Plus,
  Pencil,
  Trash2,
  Play,
  Loader2,
  CheckCircle2,
  XCircle,
  Globe,
  CalendarDays,
  FileText,
  Filter,
  Sparkles,
  Database,
  ListChecks,
  ChevronDown,
  ChevronUp,
  FolderOpen,
  Copy,
  Save,
  RotateCcw,
  Table2,
} from "lucide-react";

// ---------------- 类型 ----------------

interface GroupItem {
  id: string;
  flowCode: string;
  flowName: string;
  description: string;
  status: string;
  versionNo: number;
  pageCount: number;
  createdAt: string;
  updatedAt: string;
  publishedAt: string;
}

// 组内页面（平台 flowPage 的编辑器子集；seq 由前端按序号自动维护）
// dateFilter：日期过滤口径（""=不改日期 / "昨日"=采集前自动切昨日），随组下发到采集引擎
interface PageItem {
  seq: number;
  url: string;
  pageType: string;
  sourceType: string;
  dateFilter: string;
}

interface StageState {
  status: "idle" | "running" | "ok" | "err";
  data?: any;
  error?: string;
  ms?: number;
}

const IDLE: StageState = { status: "idle" };
const emptyStages = (): StageState[] => Array.from({ length: STAGE_DEFS.length }, () => ({ ...IDLE }));

const STAGE_DEFS = [
  { no: 1, key: "visit", title: "访问 URL", icon: Globe, desc: "打开页面：load 事件 + innerText 稳定判定（动态内容落地后再继续）" },
  { no: 2, key: "datefilter", title: "日期过滤", icon: CalendarDays, desc: "点开日期弹窗选「昨日」（商智点粒度标签「天」→ 弹窗点昨日），再进入采集" },
  { no: 3, key: "extract", title: "采集组件文本", icon: FileText, desc: "智能提取：噪声剪枝 + 视觉行重建 + 表格键值化" },
  { no: 4, key: "filter", title: "过滤纯文本", icon: Filter, desc: "剔除无意义文本（符号/UI碎片/版权/重复），输出 AI 友好格式" },
  { no: 5, key: "summarize", title: "大模型总结", icon: Sparkles, desc: "DeepSeek 直连（Key 由平台下发），产出结构化 JSON 数据表" },
  { no: 6, key: "upload", title: "总结入库", icon: Database, desc: "POST /api/client/flow-summary → 平台用户数据库" },
];

// 服务端 pages（含脚本字段等）→ 编辑器工作副本（仅保留可编辑字段，seq 重排）
const toWorkPages = (raw: any[]): PageItem[] =>
  (raw || []).map((p, i) => ({
    seq: i + 1,
    url: String(p?.url ?? ""),
    pageType: String(p?.pageType ?? ""),
    sourceType: String(p?.sourceType ?? ""),
    dateFilter: String(p?.dateFilter ?? ""),
  }));

const pagesJson = (pages: PageItem[]) => JSON.stringify(pages.map((p, i) => ({ ...p, seq: i + 1 })));

const fmtTime = (iso?: string) => {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

// ---------------- 小组件 ----------------

function PreBox({ text, max = 20000 }: { text?: string | null; max?: number }) {
  const t = text ?? "";
  if (!t) return <div className="text-xs text-muted-foreground italic px-1">（空）</div>;
  const shown =
    t.length > max ? t.slice(0, max) + `\n…（仅显示前 ${max} 字符，共 ${t.length} 字符）` : t;
  return (
    <pre className="max-h-56 overflow-auto scrollbar-thin whitespace-pre-wrap break-all rounded-lg bg-muted/40 border border-border/60 p-3 text-xs font-mono text-foreground/90">
      {shown}
    </pre>
  );
}

// 智能提取结果格式化展示：元信息徽标 + 单元格 pill 化 + 键值对齐 + 原文切换
function SmartTextBox({ data }: { data: any }) {
  const [raw, setRaw] = useState(false);
  const [copied, setCopied] = useState(false);
  const text: string = data.text || "";
  const lines = text.split("\n");
  const isSmart = (data.mode || "smart") === "smart";

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* 剪贴板不可用则静默 */
    }
  };

  return (
    <div className="space-y-2">
      {/* 元信息条 */}
      <div className="flex flex-wrap items-center gap-2">
        <span
          className={`text-[11px] px-2 py-0.5 rounded-md font-medium ${
            isSmart ? "bg-primary/10 text-primary" : "bg-amber-500/10 text-amber-600"
          }`}
        >
          {isSmart ? "智能提取" : data.mode === "raw" ? "原始 innerText" : "提取降级"}
        </span>
        <span className="text-[11px] text-muted-foreground">{text.length} 字符</span>
        {data.lines != null && data.lines > 0 && (
          <span className="text-[11px] text-muted-foreground">{data.lines} 行</span>
        )}
        {data.tables != null && data.tables > 0 && (
          <span className="text-[11px] text-muted-foreground">{data.tables} 个表格</span>
        )}
        {data.root && (
          <span className="text-[11px] text-muted-foreground truncate max-w-48">主区 {data.root}</span>
        )}
        <div className="flex-1" />
        <button
          onClick={() => setRaw(!raw)}
          className="text-[11px] px-2 py-1 rounded-md border border-border text-muted-foreground hover:text-foreground hover:bg-muted shrink-0"
        >
          {raw ? "格式化视图" : "原始文本"}
        </button>
        <button
          onClick={copy}
          className="text-[11px] px-2 py-1 rounded-md border border-border text-muted-foreground hover:text-foreground hover:bg-muted shrink-0"
        >
          {copied ? "已复制" : "复制"}
        </button>
      </div>

      {raw ? (
        <PreBox text={text} />
      ) : (
        <div className="max-h-72 overflow-auto scrollbar-thin rounded-lg bg-muted/30 border border-border/60 p-3 space-y-1">
          {lines.map((ln, i) => {
            const t = ln.trim();
            if (!t) return <div key={i} className="h-2" />;
            if (t === "[结构化表格]")
              return (
                <div
                  key={i}
                  className="pt-2 pb-1 text-[11px] font-semibold text-primary flex items-center gap-1.5"
                >
                  <Table2 size={12} /> 结构化表格（表头: 值 配对）
                </div>
              );
            if (t.includes(" | ")) {
              const cells = t
                .split(" | ")
                .map((c) => c.trim())
                .filter(Boolean);
              return (
                <div key={i} className="flex flex-wrap items-start gap-1.5 py-0.5">
                  {cells.map((c, j) => {
                    // 键值单元格（表头: 值 / 指标名: 数值），键淡值亮；URL 等非键值保持整块
                    const m = c.match(/^([^\s:：]{1,10})[：:]\s*(.+)$/);
                    const isKv = m && !m[2].startsWith("//");
                    return isKv ? (
                      <span
                        key={j}
                        className="inline-flex items-baseline gap-1 rounded-md bg-background/80 border border-border/60 px-2 py-0.5 max-w-full"
                      >
                        <span className="text-[10px] text-muted-foreground shrink-0">{m![1]}</span>
                        <span className="text-[11px] text-foreground break-all">{m![2]}</span>
                      </span>
                    ) : (
                      <span
                        key={j}
                        className="text-[11px] text-foreground/90 rounded-md bg-background/80 border border-border/60 px-2 py-0.5 break-all"
                      >
                        {c}
                      </span>
                    );
                  })}
                </div>
              );
            }
            return (
              <div key={i} className="text-[11px] text-foreground/90 leading-relaxed break-all">
                {t}
              </div>
            );
          })}
          {lines.length === 0 && (
            <div className="text-xs text-muted-foreground italic px-1">（空）</div>
          )}
        </div>
      )}
    </div>
  );
}

function StatusBadge({ st }: { st: StageState }) {
  if (st.status === "running")
    return (
      <span className="flex items-center gap-1 text-xs text-primary animate-pulse">
        <Loader2 size={12} className="animate-spin" /> 运行中
      </span>
    );
  if (st.status === "ok")
    return (
      <span className="flex items-center gap-1 text-xs text-primary">
        <CheckCircle2 size={12} /> 成功{st.ms != null ? ` · ${(st.ms / 1000).toFixed(1)}s` : ""}
      </span>
    );
  if (st.status === "err")
    return (
      <span className="flex items-center gap-1 text-xs text-destructive">
        <XCircle size={12} /> 失败
      </span>
    );
  return <span className="text-xs text-muted-foreground">待执行</span>;
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <div className="text-[11px] font-medium text-muted-foreground">{label}</div>
      {children}
    </div>
  );
}

// 组状态徽标：draft=琥珀 / published=绿
function GroupStatusBadge({ status, versionNo }: { status: string; versionNo: number }) {
  if (status === "published")
    return (
      <span className="text-[10px] px-1.5 py-0.5 rounded-md bg-primary/15 text-primary font-medium shrink-0">
        已发布 v{versionNo}
      </span>
    );
  return (
    <span className="text-[10px] px-1.5 py-0.5 rounded-md bg-amber-500/15 text-amber-600 dark:text-amber-400 font-medium shrink-0">
      草稿
    </span>
  );
}

// ---------------- 阶段卡片 ----------------

function StageCard({
  def,
  index,
  st,
  busy,
  onRun,
}: {
  def: (typeof STAGE_DEFS)[number];
  index: number;
  st: StageState;
  busy: boolean;
  onRun: () => void;
}) {
  const [open, setOpen] = useState(true);
  const Icon = def.icon;
  const hasBody = st.data != null || st.error;
  return (
    <div
      className={`rounded-2xl border bg-card overflow-hidden transition-colors ${
        st.status === "err" ? "border-destructive/40" : "border-border"
      }`}
    >
      {/* 阶段头 */}
      <div className="flex items-center gap-3 px-4 py-3">
        <span className="w-6 h-6 rounded-lg bg-primary/15 text-primary text-xs font-bold flex items-center justify-center shrink-0">
          {def.no}
        </span>
        <Icon size={15} className="text-muted-foreground shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-semibold text-foreground">{def.title}</div>
          <div className="text-[11px] text-muted-foreground truncate">{def.desc}</div>
        </div>
        <StatusBadge st={st} />
        {hasBody && (
          <button
            onClick={() => setOpen(!open)}
            className="p-1.5 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted"
          >
            {open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
          </button>
        )}
        <button
          onClick={onRun}
          disabled={busy}
          className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-40 disabled:cursor-not-allowed shrink-0"
        >
          <Play size={11} />
          {index === 0 ? "执行" : "执行（含上游）"}
        </button>
      </div>

      {/* 阶段体（结果可视化） */}
      {open && hasBody && (
        <div className="px-4 pb-4 pt-1 border-t border-border/40 space-y-3">
          {st.status === "err" && (
            <div className="text-xs text-destructive bg-destructive/5 border border-destructive/20 rounded-lg px-3 py-2 break-all">
              {st.error}
            </div>
          )}

          {/* 1. 访问 URL */}
          {def.key === "visit" && st.data && (
            <div className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <Field label="最终 URL">
                  <div className="text-xs text-foreground break-all">{st.data.url || "-"}</div>
                </Field>
                <Field label="页面标题">
                  <div className="text-xs text-foreground truncate">{st.data.title || "-"}</div>
                </Field>
              </div>
              {typeof st.data.png === "string" && st.data.png.length > 100 && (
                <Field label="页面截图">
                  <img
                    src={`data:image/png;base64,${st.data.png}`}
                    alt="页面截图"
                    className="max-h-72 rounded-lg border border-border object-contain bg-white"
                  />
                </Field>
              )}
            </div>
          )}

          {/* 2. 日期过滤（选择「昨日」） */}
          {def.key === "datefilter" && st.data && (
            <div className="space-y-3">
              <div className="grid grid-cols-2 gap-3">
                <Field label="目标日期">
                  <div className="text-xs text-foreground">{st.data.date || "-"}</div>
                </Field>
                <Field label="是否已执行">
                  <div
                    className={`text-xs font-semibold ${
                      st.data.applied ? "text-primary" : "text-amber-600"
                    }`}
                  >
                    {st.data.applied ? "已执行日期选择" : "未命中日期控件"}
                  </div>
                </Field>
              </div>
              <Field label="执行结果">
                <div className="text-xs text-foreground break-all">{st.data.result || "-"}</div>
              </Field>
              {typeof st.data.png === "string" && st.data.png.length > 100 && (
                <Field label="切换后截图（确认日期已生效）">
                  <img
                    src={`data:image/png;base64,${st.data.png}`}
                    alt="日期切换后截图"
                    className="max-h-72 rounded-lg border border-border object-contain bg-white"
                  />
                </Field>
              )}
            </div>
          )}

          {/* 3. 采集文本（智能提取 · 格式化展示） */}
          {def.key === "extract" && st.data && <SmartTextBox data={st.data} />}

          {/* 4. 过滤（AI 友好格式化） */}
          {def.key === "filter" && st.data && (
            <>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="text-muted-foreground">
                  {st.data.inChars} 字符 → <span className="text-primary font-semibold">{st.data.outChars}</span> 字符
                </span>
                {st.data.stats && (
                  <>
                    <span className="px-2 py-0.5 rounded-md bg-muted/60 text-muted-foreground" title="纯符号/装饰行">
                      符号 {st.data.stats.symbol}
                    </span>
                    <span className="px-2 py-0.5 rounded-md bg-muted/60 text-muted-foreground" title="界面孤行碎片（详情/操作/数字残片等）">
                      UI 碎片 {st.data.stats.ui}
                    </span>
                    <span className="px-2 py-0.5 rounded-md bg-muted/60 text-muted-foreground" title="版权/法务声明行">
                      版权 {st.data.stats.copyright}
                    </span>
                    <span className="px-2 py-0.5 rounded-md bg-muted/60 text-muted-foreground" title="紧邻重复行">
                      重复 {st.data.stats.duplicate}
                    </span>
                    <span className="px-2 py-0.5 rounded-md bg-muted/60 text-muted-foreground" title="压缩的多余空行">
                      空行 {st.data.stats.blank}
                    </span>
                  </>
                )}
                <span className="text-[11px] text-muted-foreground/70">只删不改 · 正文逐字保留</span>
              </div>
              <Field label="AI 分析输入（阶段 4 的输入）">
                <PreBox text={st.data.cleanText} />
              </Field>
            </>
          )}

          {/* 5. 大模型总结 */}
          {def.key === "summarize" && st.data && (
            <>
              <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
                <span className="px-2 py-0.5 rounded-md bg-primary/10 text-primary font-medium">
                  {st.data.model}
                </span>
                {st.data.durationMs != null && <span>{(st.data.durationMs / 1000).toFixed(1)}s</span>}
                {st.data.usage?.total_tokens != null && (
                  <span>
                    tokens {st.data.usage.prompt_tokens ?? "?"} 入 / {st.data.usage.completion_tokens ?? "?"} 出
                  </span>
                )}
              </div>
              <Field label="调用模型的提示词（完整）">
                <PreBox text={st.data.prompt} max={40000} />
              </Field>
              <Field label="模型响应（结构化 JSON，入库内容）">
                <PreBox
                  text={
                    st.data.parsed != null
                      ? JSON.stringify(st.data.parsed, null, 2)
                      : st.data.content
                  }
                  max={40000}
                />
              </Field>
            </>
          )}

          {/* 6. 入库 */}
          {def.key === "upload" && st.data && (
            <div className="grid grid-cols-2 gap-3">
              <Field label="平台记录 ID">
                <div className="text-xs text-primary font-semibold">#{st.data.id}</div>
              </Field>
              <Field label="入库时间（UTC）">
                <div className="text-xs text-foreground">{st.data.createdAt || "-"}</div>
              </Field>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// ---------------- 通用确认弹窗 ----------------
// 不用原生 window.confirm：它会阻塞 webview 主线程，浏览器开发模式（dev bridge /
// 自动化）下会卡死整个会话；统一走此非阻塞弹窗。

function ConfirmDialog({
  text,
  onOk,
  onClose,
}: {
  text: string;
  onOk: () => void;
  onClose: () => void;
}) {
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center" onClick={onClose}>
      <div
        className="w-[360px] max-w-[90vw] rounded-2xl border border-border bg-card shadow-xl p-5 space-y-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="text-[13px] text-foreground leading-relaxed break-all">{text}</div>
        <div className="flex justify-end gap-2">
          <button
            onClick={onClose}
            className="text-xs px-3 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground"
          >
            取消
          </button>
          <button
            onClick={onOk}
            className="text-xs px-3 py-1.5 rounded-lg bg-primary text-primary-foreground hover:opacity-90"
          >
            确定
          </button>
        </div>
      </div>
    </div>
  );
}

// ---------------- 组 新建/改名 弹窗 ----------------

function GroupFormModal({
  mode,
  initName,
  initDesc,
  err,
  busy,
  onSubmit,
  onClose,
}: {
  mode: "create" | "rename";
  initName: string;
  initDesc: string;
  err: string;
  busy: boolean;
  onSubmit: (name: string, desc: string) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState(initName);
  const [desc, setDesc] = useState(initDesc);
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center" onClick={onClose}>
      <div
        className="w-[400px] max-w-[90vw] rounded-2xl border border-border bg-card shadow-xl p-5 space-y-3"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <FolderOpen size={15} className="text-primary" />
          {mode === "create" ? "新建采集组" : "重命名采集组"}
        </div>
        <input
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="组名称（必填，如：店铺经营日报采集）"
          className="w-full text-xs px-3 py-2 rounded-lg bg-background border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-primary/50"
        />
        <input
          value={desc}
          onChange={(e) => setDesc(e.target.value)}
          placeholder="备注（选填）"
          className="w-full text-xs px-3 py-2 rounded-lg bg-background border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-primary/50"
        />
        {err && <div className="text-xs text-destructive">{err}</div>}
        <div className="flex justify-end gap-2 pt-1">
          <button
            onClick={onClose}
            className="text-xs px-3 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground"
          >
            取消
          </button>
          <button
            onClick={() => onSubmit(name, desc)}
            disabled={busy}
            className="text-xs px-3 py-1.5 rounded-lg bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-40"
          >
            {mode === "create" ? "创建" : "保存到平台"}
          </button>
        </div>
      </div>
    </div>
  );
}

// ---------------- 主组件 ----------------

export default function FlowEditor() {
  // ---- 组 ----
  const [groups, setGroups] = useState<GroupItem[]>([]);
  const [groupsLoading, setGroupsLoading] = useState(true);
  const [groupsErr, setGroupsErr] = useState("");
  const [selGroupId, setSelGroupId] = useState<string | null>(null);

  // ---- 选中组的详情与工作副本 ----
  const [gName, setGName] = useState("");
  const [gDesc, setGDesc] = useState("");
  const [gStatus, setGStatus] = useState("");
  const [gVersion, setGVersion] = useState(0);
  const [pages, setPages] = useState<PageItem[]>([]);
  const [savedJson, setSavedJson] = useState("[]");
  const dirty = pagesJson(pages) !== savedJson;

  const [selIdx, setSelIdx] = useState<number | null>(null);
  const [stages, setStages] = useState<StageState[]>(emptyStages());
  const [busy, setBusy] = useState(false);

  // ---- URL 表单 ----
  const [urlFormOpen, setUrlFormOpen] = useState(false);
  const [editIdx, setEditIdx] = useState<number | null>(null);
  const [fUrl, setFUrl] = useState("");
  const [fPageType, setFPageType] = useState("");
  const [fSourceType, setFSourceType] = useState("");
  // 日期过滤口径："" = 默认（采集前自动切昨日）/ "不改" = 跳过日期过滤
  const [fDateFilter, setFDateFilter] = useState("");
  const [formErr, setFormErr] = useState("");

  // ---- 组弹窗 / 操作状态 ----
  const [groupModal, setGroupModal] = useState<"create" | "rename" | null>(null);
  const [groupErr, setGroupErr] = useState("");
  const [groupBusy, setGroupBusy] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState("");
  // 非阻塞确认弹窗（替代原生 confirm）
  const [confirmBox, setConfirmBox] = useState<{ text: string; onOk: () => void } | null>(null);

  const stagesRef = useRef(stages);
  stagesRef.current = stages;
  const busyRef = useRef(false);
  const sel = selIdx != null ? pages[selIdx] : undefined;

  const loadGroups = async (keepSel?: string | null) => {
    setGroupsLoading(true);
    setGroupsErr("");
    try {
      const data = await invoke<{ list: GroupItem[] }>("platform_group_list");
      const list = data?.list ?? [];
      setGroups(list);
      setSelGroupId((prev) => {
        const want = keepSel !== undefined ? keepSel : prev;
        if (want && list.some((g) => g.id === want)) return want;
        return list[0]?.id ?? null;
      });
    } catch (e: any) {
      setGroupsErr(String(e));
    } finally {
      setGroupsLoading(false);
    }
  };

  // 选中组 → 拉详情
  const loadDetail = async (id: string) => {
    try {
      const d = await invoke<any>("platform_group_get", { id });
      const wp = toWorkPages(d?.pages ?? []);
      setGName(String(d?.flowName ?? ""));
      setGDesc(String(d?.description ?? ""));
      setGStatus(String(d?.status ?? ""));
      setGVersion(Number(d?.versionNo ?? 0));
      setPages(wp);
      setSavedJson(pagesJson(wp));
      setSelIdx(wp.length > 0 ? 0 : null);
      setSaveErr("");
    } catch (e: any) {
      setSaveErr(String(e));
      setPages([]);
      setSavedJson("[]");
      setSelIdx(null);
    }
  };

  useEffect(() => {
    loadGroups();
  }, []);

  useEffect(() => {
    if (selGroupId) loadDetail(selGroupId);
  }, [selGroupId]);

  // 选中 URL 变化 → 重置阶段
  useEffect(() => {
    setStages(emptyStages());
  }, [selIdx, selGroupId]);

  const patchStage = (i: number, patch: Partial<StageState>) => {
    setStages((s) => s.map((st, idx) => (idx === i ? { ...st, ...patch } : st)));
  };

  // ---------------- 组操作 ----------------

  const switchGroup = (id: string) => {
    if (id === selGroupId) return;
    if (dirty) {
      setConfirmBox({
        text: "当前组有未保存的修改，切换后将丢失，确认切换？",
        onOk: () => {
          setConfirmBox(null);
          setSelGroupId(id);
        },
      });
      return;
    }
    setSelGroupId(id);
  };

  const submitGroupModal = async (name: string, desc: string) => {
    setGroupErr("");
    if (!name.trim()) return setGroupErr("组名称不能为空");
    setGroupBusy(true);
    try {
      if (groupModal === "create") {
        const r = await invoke<{ id: string }>("platform_group_create", {
          flowName: name.trim(),
          description: desc.trim(),
          pages: [],
        });
        setGroupModal(null);
        await loadGroups(r.id);
      } else if (groupModal === "rename" && selGroupId) {
        // 重命名 = 保存整组（新名称 + 当前页面内容；未修改时工作副本与平台一致）
        await invoke("platform_group_update", {
          id: selGroupId,
          flowName: name.trim(),
          description: desc.trim(),
          pages: pages.map((p, i) => ({
              seq: i + 1,
              url: p.url,
              pageType: p.pageType,
              sourceType: p.sourceType,
              ...(p.dateFilter ? { dateFilter: p.dateFilter } : {}),
            })),
        });
        setGroupModal(null);
        await loadGroups(selGroupId);
        await loadDetail(selGroupId);
      }
    } catch (e: any) {
      setGroupErr(String(e));
    } finally {
      setGroupBusy(false);
    }
  };

  const copyGroup = async (g: GroupItem) => {
    try {
      const r = await invoke<{ id: string }>("platform_group_copy", { id: g.id });
      await loadGroups(r.id);
    } catch (e: any) {
      setGroupsErr(String(e));
    }
  };

  const deleteGroup = (g: GroupItem) => {
    setConfirmBox({
      text: `删除采集组「${g.flowName}」？该操作不可恢复。`,
      onOk: () => {
        setConfirmBox(null);
        void (async () => {
          try {
            await invoke("platform_group_delete", { id: g.id });
            const rest = groups.filter((x) => x.id !== g.id);
            setGroups(rest);
            if (selGroupId === g.id) setSelGroupId(rest[0]?.id ?? null);
          } catch (e: any) {
            setGroupsErr(String(e));
          }
        })();
      },
    });
  };

  // ---------------- URL（工作副本）操作 ----------------

  const openAddUrl = () => {
    setEditIdx(null);
    setFUrl("");
    setFPageType("");
    setFSourceType("");
    setFDateFilter("");
    setFormErr("");
    setUrlFormOpen(true);
  };

  const openEditUrl = (i: number) => {
    const p = pages[i];
    setEditIdx(i);
    setFUrl(p.url);
    setFPageType(p.pageType);
    setFSourceType(p.sourceType);
    setFDateFilter(p.dateFilter);
    setFormErr("");
    setUrlFormOpen(true);
  };

  const submitUrlForm = () => {
    setFormErr("");
    const url = fUrl.trim();
    if (!url) return setFormErr("URL 不能为空");
    if (!url.startsWith("http://") && !url.startsWith("https://"))
      return setFormErr("URL 必须以 http:// 或 https:// 开头");
    const item: PageItem = {
      seq: 0,
      url,
      pageType: fPageType.trim(),
      sourceType: fSourceType.trim(),
      dateFilter: fDateFilter,
    };
    setPages((prev) => {
      const next = [...prev];
      if (editIdx != null) next[editIdx] = item;
      else next.push(item);
      return next.map((p, i) => ({ ...p, seq: i + 1 }));
    });
    if (editIdx == null) setSelIdx(pages.length);
    setUrlFormOpen(false);
  };

  const removeUrl = (i: number) => {
    const p = pages[i];
    setConfirmBox({
      text: `从组中移除「${p.pageType || p.url}」？（保存到平台后生效）`,
      onOk: () => {
        setConfirmBox(null);
        setPages((prev) => prev.filter((_, idx) => idx !== i).map((x, idx) => ({ ...x, seq: idx + 1 })));
        if (selIdx === i) setSelIdx(null);
        else if (selIdx != null && selIdx > i) setSelIdx(selIdx - 1);
      },
    });
  };

  const revertPages = () => {
    setConfirmBox({
      text: "放弃未保存的修改，恢复为平台当前内容？",
      onOk: () => {
        setConfirmBox(null);
        setPages(JSON.parse(savedJson));
        setSaveErr("");
      },
    });
  };

  const saveGroup = async () => {
    if (!selGroupId || !dirty) return;
    setSaving(true);
    setSaveErr("");
    try {
      await invoke("platform_group_update", {
        id: selGroupId,
        flowName: gName,
        description: gDesc,
        pages: pages.map((p, i) => ({
              seq: i + 1,
              url: p.url,
              pageType: p.pageType,
              sourceType: p.sourceType,
              ...(p.dateFilter ? { dateFilter: p.dateFilter } : {}),
            })),
      });
      await loadGroups(selGroupId);
      await loadDetail(selGroupId);
    } catch (e: any) {
      setSaveErr(String(e));
    } finally {
      setSaving(false);
    }
  };

  // ---------------- 流水线执行 ----------------

  const runStageSingle = async (i: number) => {
    if (!sel || busyRef.current) return;
    // 上游未完成 → 先递归补跑
    for (let k = 0; k < i; k++) {
      if (stagesRef.current[k].status !== "ok") {
        await runStageSingle(k);
        if (stagesRef.current[k].status !== "ok") return; // 上游失败，中止
      }
    }
    busyRef.current = true;
    setBusy(true);
    const started = Date.now();
    patchStage(i, { status: "running", error: undefined, data: undefined });
    try {
      let data: any;
      if (i === 0) {
        data = await invoke("flow_stage_visit", { url: sel.url });
      } else if (i === 1) {
        // 日期过滤：URL 配置为「不改日期」时跳过（其余走引擎内置策略选昨日）
        if (sel.dateFilter === "不改") {
          patchStage(i, { status: "ok", data: { skipped: true, result: "该 URL 配置为「不改日期」，已跳过日期过滤" }, ms: 0 });
          return;
        }
        data = await invoke("flow_stage_datefilter", { date: "", dateScript: "" });
      } else if (i === 2) {
        data = await invoke("flow_stage_extract");
      } else if (i === 3) {
        data = await invoke("flow_stage_filter", { rawText: stagesRef.current[2].data?.text ?? "" });
      } else if (i === 4) {
        data = await invoke("flow_stage_summarize", { cleanText: stagesRef.current[3].data?.cleanText ?? "" });
      } else {
        const v = stagesRef.current[0].data;
        const s5 = stagesRef.current[4].data;
        data = await invoke("flow_stage_upload", {
          url: sel.url,
          pageTitle: v?.title ?? "",
          model: s5?.model ?? "",
          prompt: s5?.prompt ?? "",
          summaryMd: s5?.content ?? "",
          sourceChars: Number(stagesRef.current[3].data?.inChars ?? 0),
        });
      }
      patchStage(i, { status: "ok", data, ms: Date.now() - started });
    } catch (e: any) {
      patchStage(i, { status: "err", error: String(e), ms: Date.now() - started });
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };

  const runAll = async () => {
    if (!sel || busyRef.current) return;
    for (let i = 0; i < STAGE_DEFS.length; i++) {
      await runStageSingle(i);
      if (stagesRef.current[i].status === "err") break; // 失败即停
    }
  };

  // ---------------- 渲染 ----------------

  return (
    <div className="h-full flex bg-background">
      {/* ===== 左侧：采集组 + 组内 URL ===== */}
      <div className="w-[340px] shrink-0 border-r border-border flex flex-col bg-card/30">
        {/* —— 采集组列表 —— */}
        <div className="px-4 py-3 border-b border-border/60 flex items-center justify-between">
          <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
            <FolderOpen size={15} className="text-primary" /> 采集组
            <span className="text-[11px] font-normal text-muted-foreground">（平台同步）</span>
          </div>
          <button
            onClick={() => {
              setGroupErr("");
              setGroupModal("create");
            }}
            className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg bg-primary text-primary-foreground hover:opacity-90 transition-opacity"
          >
            <Plus size={13} /> 新建组
          </button>
        </div>

        <div className="max-h-[38%] overflow-y-auto scrollbar-thin px-2 py-2 space-y-1 border-b border-border/60">
          {groupsLoading && (
            <div className="flex items-center justify-center gap-2 text-xs text-muted-foreground py-6">
              <Loader2 size={14} className="animate-spin" /> 加载中…
            </div>
          )}
          {!groupsLoading && groupsErr && (
            <div className="px-3 py-2 space-y-2">
              <div className="text-xs text-destructive break-all">{groupsErr}</div>
              <button
                onClick={() => loadGroups()}
                className="text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground"
              >
                重试
              </button>
            </div>
          )}
          {!groupsLoading && !groupsErr && groups.length === 0 && (
            <div className="text-xs text-muted-foreground text-center py-6">
              平台暂无采集组，点击右上角「新建组」
            </div>
          )}
          {groups.map((g) => (
            <div
              key={g.id}
              onClick={() => switchGroup(g.id)}
              className={`group px-3 py-2.5 rounded-xl cursor-pointer border transition-colors ${
                selGroupId === g.id
                  ? "bg-primary/10 border-primary/40"
                  : "border-transparent hover:bg-muted/50"
              }`}
            >
              <div className="flex items-center gap-2">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5">
                    <span className="text-[13px] font-medium text-foreground truncate">{g.flowName}</span>
                    <GroupStatusBadge status={g.status} versionNo={g.versionNo} />
                  </div>
                  <div className="text-[11px] text-muted-foreground truncate">
                    {g.pageCount} 个 URL · 更新于 {fmtTime(g.updatedAt) || "-"}
                  </div>
                </div>
                <div className="hidden group-hover:flex items-center gap-1 shrink-0">
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      setGroupErr("");
                      setGroupModal("rename");
                    }}
                    className="p-1.5 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted"
                    title="重命名"
                  >
                    <Pencil size={13} />
                  </button>
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      copyGroup(g);
                    }}
                    className="p-1.5 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted"
                    title="复制为新组"
                  >
                    <Copy size={13} />
                  </button>
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      deleteGroup(g);
                    }}
                    className="p-1.5 rounded-md text-muted-foreground hover:text-destructive hover:bg-muted"
                    title="删除"
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>

        {/* —— 组内 URL 清单（工作副本） —— */}
        <div className="px-4 py-3 flex items-center justify-between shrink-0">
          <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
            <ListChecks size={15} className="text-primary" /> URL 清单
            {selGroupId && (
              <span className="text-[11px] font-normal text-muted-foreground">
                {pages.length} 个{dirty ? " · 未保存" : ""}
              </span>
            )}
          </div>
          {selGroupId && (
            <button
              onClick={openAddUrl}
              className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
            >
              <Plus size={13} /> 新增
            </button>
          )}
        </div>

        {/* 新增 / 编辑 URL 表单 */}
        {urlFormOpen && (
          <div className="px-4 py-3 border-y border-border/60 space-y-2 bg-muted/20 shrink-0">
            <input
              value={fUrl}
              onChange={(e) => setFUrl(e.target.value)}
              placeholder="https://…（必填）"
              className="w-full text-xs px-3 py-2 rounded-lg bg-card border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-primary/50"
            />
            <input
              value={fPageType}
              onChange={(e) => setFPageType(e.target.value)}
              placeholder="页面名称 pageType（选填，如：商智-行业大盘）"
              className="w-full text-xs px-3 py-2 rounded-lg bg-card border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-primary/50"
            />
            <input
              value={fSourceType}
              onChange={(e) => setFSourceType(e.target.value)}
              placeholder="来源类型 sourceType（选填）"
              className="w-full text-xs px-3 py-2 rounded-lg bg-card border border-border text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-primary/50"
            />
            <select
              value={fDateFilter}
              onChange={(e) => setFDateFilter(e.target.value)}
              className="w-full text-xs px-3 py-2 rounded-lg bg-card border border-border text-foreground outline-none focus:ring-1 focus:ring-primary/50"
            >
              <option value="">日期过滤：默认（采集前自动切「昨日」）</option>
              <option value="不改">日期过滤：不改日期（保持页面默认口径）</option>
            </select>
            {formErr && <div className="text-xs text-destructive">{formErr}</div>}
            <div className="flex gap-2">
              <button
                onClick={submitUrlForm}
                className="text-xs px-3 py-1.5 rounded-lg bg-primary text-primary-foreground hover:opacity-90"
              >
                确定
              </button>
              <button
                onClick={() => setUrlFormOpen(false)}
                className="text-xs px-3 py-1.5 rounded-lg border border-border text-muted-foreground hover:text-foreground"
              >
                取消
              </button>
            </div>
          </div>
        )}

        <div className="flex-1 overflow-y-auto scrollbar-thin px-2 py-2 space-y-1 min-h-0">
          {!selGroupId && (
            <div className="text-xs text-muted-foreground text-center py-8">请先选择或新建一个采集组</div>
          )}
          {selGroupId && pages.length === 0 && !urlFormOpen && (
            <div className="text-xs text-muted-foreground text-center py-8">
              组内暂无 URL，点击右上角「新增」
            </div>
          )}
          {pages.map((p, i) => (
            <div
              key={`${i}-${p.url}`}
              onClick={() => setSelIdx(i)}
              className={`group px-3 py-2.5 rounded-xl cursor-pointer border transition-colors ${
                selIdx === i
                  ? "bg-primary/10 border-primary/40"
                  : "border-transparent hover:bg-muted/50"
              }`}
            >
              <div className="flex items-center gap-2">
                <span className="w-5 h-5 rounded-md bg-muted text-muted-foreground text-[10px] font-bold flex items-center justify-center shrink-0">
                  {i + 1}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[13px] font-medium text-foreground truncate">
                    {p.pageType || p.url}
                  </div>
                  <div className="text-[11px] text-muted-foreground truncate">{p.url}</div>
                </div>
                <div className="hidden group-hover:flex items-center gap-1 shrink-0">
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      openEditUrl(i);
                    }}
                    className="p-1.5 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted"
                    title="编辑"
                  >
                    <Pencil size={13} />
                  </button>
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      removeUrl(i);
                    }}
                    className="p-1.5 rounded-md text-muted-foreground hover:text-destructive hover:bg-muted"
                    title="移除"
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>

        {/* 保存 / 放弃（有修改时显示） */}
        {selGroupId && dirty && (
          <div className="px-4 py-3 border-t border-border/60 space-y-2 shrink-0 bg-muted/20">
            {saveErr && <div className="text-xs text-destructive break-all">{saveErr}</div>}
            <div className="flex gap-2">
              <button
                onClick={saveGroup}
                disabled={saving}
                className="flex-1 flex items-center justify-center gap-1.5 text-xs px-3 py-2 rounded-lg bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-40 transition-opacity"
              >
                {saving ? <Loader2 size={13} className="animate-spin" /> : <Save size={13} />}
                保存到平台
              </button>
              <button
                onClick={revertPages}
                disabled={saving}
                className="flex items-center gap-1.5 text-xs px-3 py-2 rounded-lg border border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
              >
                <RotateCcw size={13} /> 放弃
              </button>
            </div>
          </div>
        )}
      </div>

      {/* ===== 右侧：五阶段流水线可视化 ===== */}
      <div className="flex-1 min-w-0 flex flex-col">
        {/* 头部：当前组 / URL + 运行控制 */}
        <div className="px-5 py-3 border-b border-border/60 flex items-center gap-3 shrink-0">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold text-foreground truncate">
                {selGroupId ? gName || "未命名组" : "采集流程编辑器"}
              </span>
              {selGroupId && gStatus && (
                <GroupStatusBadge status={gStatus} versionNo={gVersion} />
              )}
              {dirty && (
                <span className="text-[10px] px-1.5 py-0.5 rounded-md bg-amber-500/15 text-amber-600 dark:text-amber-400 font-medium">
                  未保存
                </span>
              )}
            </div>
            <div className="text-[11px] text-muted-foreground truncate">
              {sel
                ? sel.url
                : selGroupId
                  ? "从左侧选择一个 URL，按 1→5 顺序执行各阶段"
                  : "从左侧选择一个采集组开始"}
            </div>
          </div>
          <button
            onClick={runAll}
            disabled={!sel || busy}
            className="flex items-center gap-1.5 text-xs px-3 py-2 rounded-lg bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-40 disabled:cursor-not-allowed transition-opacity shrink-0"
          >
            <Play size={13} /> 运行全部
          </button>
        </div>

        {/* 阶段卡片列表 */}
        <div className="flex-1 overflow-y-auto scrollbar-thin px-5 py-4 space-y-3">
          {!sel && (
            <div className="h-full flex items-center justify-center text-sm text-muted-foreground">
              {selGroupId
                ? pages.length === 0
                  ? "当前组内还没有 URL，先在左侧「新增」并保存到平台"
                  : "请先在左侧选择一个 URL"
                : "请先在左侧选择一个采集组"}
            </div>
          )}
          {sel &&
            STAGE_DEFS.map((def, i) => (
              <StageCard
                key={def.key}
                def={def}
                index={i}
                st={stages[i]}
                busy={busy}
                onRun={() => runStageSingle(i)}
              />
            ))}
        </div>
      </div>

      {/* 确认弹窗 */}
      {confirmBox && (
        <ConfirmDialog text={confirmBox.text} onOk={confirmBox.onOk} onClose={() => setConfirmBox(null)} />
      )}

      {/* 组 新建/改名 弹窗 */}
      {groupModal && (
        <GroupFormModal
          mode={groupModal}
          initName={groupModal === "rename" ? gName : ""}
          initDesc={groupModal === "rename" ? gDesc : ""}
          err={groupErr}
          busy={groupBusy}
          onSubmit={submitGroupModal}
          onClose={() => setGroupModal(null)}
        />
      )}
    </div>
  );
}
