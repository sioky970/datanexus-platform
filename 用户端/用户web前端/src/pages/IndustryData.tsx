﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿﻿/**
 * IndustryData —— 电商行业数据综合页（十一大章节）
 *
 * 业务流程：
 * 1. 检查用户是否已绑定行业 → 未绑定则展示 28 个京东一级类目供选择
 * 2. 已绑定但当日无数据 → 展示「生成今日行业数据」按钮
 * 3. 已有数据 → 按十一大章节 Tab 展示（含动态图表 + 数据列表 + Markdown 文本）
 *
 * 生成流程（流式传输，无超时）：
 * - 用户点击生成 → POST /api/industry/data/generate
 *   · 若返回 data（共享/已就绪）→ 直接展示
 *   · 若返回 status=generating → 进入 SSE 流式模式
 * - SSE 订阅 GET /api/industry/data/progress?token=...
 *   · batch_start / batch_progress / batch_done / complete / error / close
 * - 7 批章节渐进出现：每收到 batch_done 即合并数据并解锁对应章节 Tab
 * - 收到 complete → 拉取权威最终数据并结束等待；全程无超时，由数据引擎主动结束
 *
 * 数据来源：DeepSeek 基于公开宏观信息与该用户采集数据推理，数据按用户隔离。
 */

import { useState, useEffect, useCallback, useRef, useMemo } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  Loader2, AlertCircle, RefreshCw, Sparkles, CheckCircle2,
  TrendingUp, TrendingDown, Minus, Newspaper, Lightbulb, ClipboardList, Package,
  Megaphone, Users, Swords, Scale, DollarSign, Headphones, MapPin,
  Tag, X, Database, MousePointerClick, Settings2, Plus, Layers,
} from "lucide-react";
import {
  fetchUserBinding,
  generateIndustryData, fetchLatestIndustryData, regenerateIndustryChapter,
  subscribeIndustryProgress, mergeBatchIntoData,
  fetchCompetitorBrands, saveCompetitorBrands,
  INDUSTRY_BATCHES,
  type UserIndustryBinding,
  type IndustryDailyData, type IndustryChart, type IndustryDataList,
  type ChartCategory, type IndustryProgressEvent, type IndustryRankProductRow, type IndustryRankBrandRow,
} from "@/lib/industry-api";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from "@/components/ui/dialog";
import DynamicChart from "@/components/industry/DynamicChart";
import DataTable from "@/components/industry/DataTable";
import { DataHint } from "@/components/DataHint";
import { formatDateTime } from "@/lib/date-format";
import { useSectionScroll } from "@/hooks/useSectionScroll";
import logoBrand from "../assets/logo-dark-horizontal.png";
import logoBrandLight from "../assets/logo-horizontal.png";

interface IndustryDataPageProps {
  isDark?: boolean;
  onNavigate?: (page: string) => void;
}

// ===== 行业榜单商品表 / 品牌表（采集真实数据，禁止编造） =====
// 「竞品分析-主要竞品」用商品行（取自商智「行业商品榜」）；「行业商机-热门品牌深度分析」
// 用品牌行：优先客户端采集的同页「行业品牌榜」真实品牌条目（含真实榜单名次，已过滤
// 「无品牌」兜底行），该用户暂无品牌榜采集数据时回退商品榜按品牌聚合（同品牌仅一行，
// 指标为区间求和）；前端不做任何推算补值，后端无采集数据时返回空数组（表格不渲染）。

function rankChangeClass(v: string): string {
  if (!v) return "text-muted-foreground";
  if (v.includes("新入榜") || v.includes("升")) return "text-emerald-400";
  if (v.includes("降") || v.includes("跌")) return "text-red-400";
  return "text-muted-foreground";
}

function RankProductTable({ rows }: { rows: IndustryRankProductRow[] }) {
  return (
    <DataHint>
    {/* 窄屏：卡片列表，避免 9 列商品表被压缩成单字换行 / 横向溢出 */}
    <div className="sm:hidden space-y-2.5">
      {rows.map((p, i) => (
        <div key={i} className="rounded-xl border border-border/60 bg-background/40 p-3 space-y-2">
          <p className="text-xs font-semibold text-foreground leading-relaxed break-words">{p.name || "—"}</p>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted-foreground">
            <span>品牌 <span className="text-foreground/80">{p.brand || "—"}</span></span>
            <span>店铺 <span className="text-foreground/80">{p.shop || "—"}</span></span>
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-1.5 text-[11px]">
            {[
              { label: "成交金额", value: p.gmv, cls: "text-emerald-400" },
              { label: "成交单量", value: p.orders, cls: "text-foreground" },
              { label: "访客数", value: p.visitors, cls: "text-foreground" },
              { label: "浏览量", value: p.views, cls: "text-foreground" },
              { label: "搜索点击", value: p.search_clicks, cls: "text-foreground" },
            ].map((m) => (
              <div key={m.label} className="min-w-0">
                <div className="text-[10.5px] leading-4 text-muted-foreground">{m.label}</div>
                <div className={`font-mono tabular-nums leading-4 break-words ${m.cls}`}>{m.value || "—"}</div>
              </div>
            ))}
          </div>
          <p className={`text-[11px] ${rankChangeClass(p.rank_change)}`}>排名变化：{p.rank_change || "—"}</p>
        </div>
      ))}
    </div>

    <div className="hidden sm:block overflow-x-auto -mx-2">
      <table className="w-full min-w-[860px] table-fixed text-xs">
        <colgroup>
          <col style={{ width: "31%" }} />
          <col style={{ width: "8%" }} />
          <col style={{ width: "13%" }} />
          <col style={{ width: "11%" }} />
          <col style={{ width: "8%" }} />
          <col style={{ width: "7.5%" }} />
          <col style={{ width: "7.5%" }} />
          <col style={{ width: "7%" }} />
          <col style={{ width: "7%" }} />
        </colgroup>
        <thead>
          <tr className="border-b border-border">
            <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap sticky left-0 bg-card z-10">产品</th>
            <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">品牌</th>
            <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">店铺</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">成交金额</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">成交单量</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">访客数</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">浏览量</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">搜索点击</th>
            <th className="text-center font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">排名变化</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p, i) => (
            <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors align-top">
              <td className="px-2 py-2.5 font-semibold text-foreground sticky left-0 bg-card z-10 break-words">{p.name || "—"}</td>
              <td className="px-2 py-2.5 text-muted-foreground whitespace-nowrap">{p.brand || "—"}</td>
              <td className="px-2 py-2.5 text-muted-foreground">{p.shop || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-emerald-400 whitespace-nowrap">{p.gmv || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{p.orders || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{p.visitors || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{p.views || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{p.search_clicks || "—"}</td>
              <td className={`px-2 py-2.5 text-center whitespace-nowrap ${rankChangeClass(p.rank_change)}`}>{p.rank_change || "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
    </DataHint>
  );
}

function RankBrandTable({ rows }: { rows: IndustryRankBrandRow[] }) {
  return (
    <DataHint>
    {/* 窄屏：卡片列表，避免 9 列品牌榜在 390px 下横向溢出 */}
    <div className="sm:hidden space-y-2.5">
      {rows.map((b, i) => (
        <div key={i} className="rounded-xl border border-border/60 bg-background/40 p-3 space-y-2">
          <div className="flex items-center gap-2">
            <span className="text-xs font-semibold text-foreground break-words">{b.brand || "—"}</span>
            <span className="ml-auto shrink-0 text-[11px] text-muted-foreground">排名 {b.rank || "—"}</span>
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-1.5 text-[11px]">
            {[
              { label: "上榜商品数", value: b.product_count, cls: "text-foreground" },
              { label: "成交金额", value: b.gmv, cls: "text-emerald-400" },
              { label: "成交单量", value: b.orders, cls: "text-foreground" },
              { label: "访客数", value: b.visitors, cls: "text-foreground" },
              { label: "浏览量", value: b.views, cls: "text-foreground" },
              { label: "搜索点击", value: b.search_clicks, cls: "text-foreground" },
            ].map((m) => (
              <div key={m.label} className="min-w-0">
                <div className="text-[10.5px] leading-4 text-muted-foreground">{m.label}</div>
                <div className={`font-mono tabular-nums leading-4 break-words ${m.cls}`}>{m.value || "—"}</div>
              </div>
            ))}
          </div>
          <p className={`text-[11px] ${rankChangeClass(b.rank_change)}`}>排名较上期：{b.rank_change || "—"}</p>
        </div>
      ))}
    </div>

    <div className="hidden sm:block overflow-x-auto -mx-2">
      <table className="w-full min-w-[860px] table-fixed text-xs">
        <colgroup>
          <col style={{ width: "22%" }} />
          <col style={{ width: "8%" }} />
          <col style={{ width: "10%" }} />
          <col style={{ width: "12%" }} />
          <col style={{ width: "9%" }} />
          <col style={{ width: "9%" }} />
          <col style={{ width: "10%" }} />
          <col style={{ width: "10%" }} />
          <col style={{ width: "10%" }} />
        </colgroup>
        <thead>
          <tr className="border-b border-border">
            <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap sticky left-0 bg-card z-10">品牌</th>
            <th className="text-center font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">排名</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">上榜商品数</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">成交金额</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">成交单量</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">访客数</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">浏览量</th>
            <th className="text-right font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">搜索点击</th>
            <th className="text-center font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">排名较上期</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((b, i) => (
            <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors align-top">
              <td className="px-2 py-2.5 font-semibold text-foreground sticky left-0 bg-card z-10 whitespace-nowrap">{b.brand || "—"}</td>
              <td className="px-2 py-2.5 text-center font-mono text-foreground whitespace-nowrap">{b.rank || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{b.product_count || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-emerald-400 whitespace-nowrap">{b.gmv || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{b.orders || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{b.visitors || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{b.views || "—"}</td>
              <td className="px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{b.search_clicks || "—"}</td>
              <td className={`px-2 py-2.5 text-center whitespace-nowrap ${rankChangeClass(b.rank_change)}`}>{b.rank_change || "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
    </DataHint>
  );
}

// ===== 简易 Markdown 渲染 + 逐字打字机效果（模拟 AI 流式输出） =====

function MarkdownText({ text: raw, className = "", typewriter = true }: { text?: string; className?: string; typewriter?: boolean }) {
  const [revealed, setRevealed] = useState(0);

  // 兼容历史数据：AI 过度转义产生的字面 \n / \t（两个字符的文本）还原为真实控制符
  // 容错：AI 生成的 JSON 可能缺失某些字段，undefined 时按空字符串处理，避免渲染崩溃
  const text = (raw ?? "").replace(/\\n/g, "\n").replace(/\\t/g, "\t");

  useEffect(() => {
    if (!typewriter) return; // 非新数据 → 不启动打字机
    setRevealed(0);
    if (!text) return;
    // 根据文本长度动态调整速率，保持总时长约 3-5 秒
    const charsPerTick = Math.max(3, Math.ceil(text.length / 200));
    const tickMs = 15;
    let i = 0;
    const timer = setInterval(() => {
      i += charsPerTick;
      if (i >= text.length) {
        setRevealed(text.length);
        clearInterval(timer);
      } else {
        setRevealed(i);
      }
    }, tickMs);
    return () => clearInterval(timer);
  }, [text, typewriter]);

  if (!text) return null;

  // typewriter=false 时直接显示全文，typewriter=true 时显示已揭示部分
  const visibleText = typewriter ? text.slice(0, revealed) : text;
  const isTyping = typewriter && revealed < text.length;

  // 按 \n\n 分段，段内逐行解析：标题 / 小标题 / 列表 / 段落，增强长文本层次
  const blocks = visibleText.split(/\n\n+/);
  return (
    <div className={`text-sm leading-relaxed text-foreground/75 ${className}`}>
      {blocks.map((block, i) => (
        <BlockContent key={i} block={block} />
      ))}
      {isTyping && (
        <span className="inline-block w-[2px] h-4 bg-indigo-400 ml-0.5 align-middle animate-pulse" />
      )}
    </div>
  );
}

/** 渲染单个文本块：逐行识别标题、小标题、列表项与段落，组合输出 */
function BlockContent({ block }: { block: string }) {
  const trimmed = block.trim();
  if (!trimmed) return null;

  const lines = trimmed.split(/\n/);
  const nodes: React.ReactNode[] = [];
  let listItems: string[] = []; // 连续列表项聚合

  const flushList = (keyBase: number) => {
    if (listItems.length === 0) return;
    const items = listItems;
    listItems = [];
    nodes.push(
      <ul key={`ul-${keyBase}-${nodes.length}`} className="list-disc pl-5 space-y-1.5 my-1.5 marker:text-indigo-400/70">
        {items.map((l, j) => (
          <li key={j} className="text-sm leading-relaxed">{renderInline(l)}</li>
        ))}
      </ul>
    );
  };

  lines.forEach((rawLine, idx) => {
    const line = rawLine.trim();
    if (!line) return;

    // ① Markdown 标题行（# / ## / ###）
    const headingMatch = line.match(/^(#{1,4})\s+(.+)$/);
    if (headingMatch) {
      flushList(idx);
      const level = headingMatch[1].length;
      const content = headingMatch[2].replace(/\*\*/g, "");
      nodes.push(
        level === 1 ? (
          <div key={`h-${idx}`} className="flex items-center gap-2.5 mt-5 mb-2.5 first:mt-0">
            <span className="w-1 h-5 rounded-full bg-indigo-500 shrink-0" />
            <span className="text-lg font-bold text-foreground tracking-tight">{renderInline(content)}</span>
          </div>
        ) : level === 2 ? (
          <div key={`h-${idx}`} className="flex items-center gap-2 mt-4 mb-2 first:mt-0">
            <span className="w-1 h-4 rounded-full bg-indigo-500 shrink-0" />
            <span className="text-base font-bold text-foreground">{renderInline(content)}</span>
          </div>
        ) : (
          <div key={`h-${idx}`} className="text-[17.5px] font-semibold text-indigo-300 mt-3 mb-1.5 first:mt-0">
            {renderInline(content)}
          </div>
        )
      );
      return;
    }

    // ② 列表项（- / * / 1. 开头）
    const listMatch = line.match(/^([-*]|\d+\.)\s+(.+)$/);
    if (listMatch) {
      listItems.push(listMatch[2]);
      return;
    }

    // ③ 小标题行：整行为 **xxx**（可带冒号结尾）
    const boldTitleMatch = line.match(/^\*\*([^*]+)\*\*[：:]?$/);
    if (boldTitleMatch) {
      flushList(idx);
      nodes.push(
        <div key={`st-${idx}`} className="text-[17.5px] font-semibold text-indigo-300 mt-3 mb-1 first:mt-0">
          {boldTitleMatch[1]}
        </div>
      );
      return;
    }

    // ④ 中文序号小标题：一、 / （一） / 【一、xxx】 等短行
    if (/^[一二三四五六七八九十]+[、.][^，。；]{1,30}$/.test(line) || /^（[一二三四五六七八九十]+）[^，。；]{1,30}$/.test(line)) {
      flushList(idx);
      nodes.push(
        <div key={`ct-${idx}`} className="text-[17.5px] font-semibold text-indigo-300 mt-3 mb-1 first:mt-0">
          {renderInline(line)}
        </div>
      );
      return;
    }

    // ⑤ 普通段落行
    flushList(idx);
    nodes.push(
      <p key={`p-${idx}`} className="my-1.5 text-foreground/75">{renderInline(line)}</p>
    );
  });
  flushList(lines.length);

  return <div className="my-2 first:my-0">{nodes}</div>;
}

function renderInline(text: string) {
  // 处理 **加粗**
  const parts = text.split(/(\*\*[^*]+\*\*)/g);
  return parts.map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**")) {
      return <strong key={i} className="font-semibold text-foreground">{part.slice(2, -2)}</strong>;
    }
    return <span key={i}>{part}</span>;
  });
}

// ===== 章节配置 =====

interface ChapterConfig {
  id: string;
  label: string;
  labelEn: string;
  icon: React.FC<{ size?: number; className?: string }>;
  category: ChartCategory;
  /** 隐藏章节：仍保留章节配置与渲染逻辑，仅不在前端导航中展示 */
  hidden?: boolean;
}

const CHAPTERS: ChapterConfig[] = [
  { id: "history", label: "历史数据", labelEn: "History", icon: TrendingUp, category: "history" },
  { id: "recent", label: "近期分析", labelEn: "Recent", icon: Newspaper, category: "recent" },
  { id: "future", label: "未来建议", labelEn: "Future", icon: Lightbulb, category: "future" },
  { id: "summary", label: "综合总结", labelEn: "Summary", icon: ClipboardList, category: "summary" },
  { id: "product", label: "行业商机", labelEn: "Opportunity", icon: Package, category: "product" },
  { id: "ad", label: "广告投放", labelEn: "Ad Plan", icon: Megaphone, category: "ad", hidden: true },
  { id: "persona", label: "用户画像", labelEn: "Persona", icon: Users, category: "persona" },
  { id: "competitor", label: "竞品分析", labelEn: "Competitor", icon: Swords, category: "competitor" },
  { id: "policy", label: "政策合规", labelEn: "Policy", icon: Scale, category: "policy" },
  { id: "financial", label: "财务利润", labelEn: "Financial", icon: DollarSign, category: "financial" },
  { id: "after_sales", label: "售后服务", labelEn: "After-sales", icon: Headphones, category: "after_sales" },
  { id: "regional", label: "区域营销", labelEn: "Regional", icon: MapPin, category: "regional" },
];

// 广告投放板块隐藏（2026-11-11 用户要求：只隐藏不删除，把 ad 的 hidden 去掉即可恢复）
const VISIBLE_CHAPTERS = CHAPTERS.filter((c) => !c.hidden);

// ===== 行业设置引导（联系客服） =====

// 行业/细分行业由平台统一维护，用户端不再提供自助绑定/切换/修改，
// 未绑定行业时整页提示联系客服协助设置。
function IndustryBindingView({
  isDark,
}: {
  isDark?: boolean;
}) {
  return (
    <div className="h-full overflow-y-auto">
      <div className="min-h-full flex flex-col items-center justify-center px-6 py-16 text-center">
        <div className="flex items-center gap-3 mb-8">
          {/* 品牌 logo */}
          <img
            src={isDark ? logoBrand : logoBrandLight}
            alt="京策云图 Datum Nebula"
            className="h-10 w-auto select-none opacity-95"
            draggable={false}
          />
          <span className="w-px h-9 bg-border shrink-0" />
          <span className="text-sm font-semibold text-foreground">行业数据</span>
        </div>

        <div className={`inline-flex items-center justify-center w-16 h-16 rounded-2xl mb-5 ${isDark ? "bg-indigo-500/15" : "bg-indigo-500/10"}`}>
          <Headphones className="text-indigo-400" size={30} />
        </div>
        <h2 className={`text-2xl font-bold mb-3 ${isDark ? "text-white" : "text-slate-900"}`}>
          请联系客服协助设置行业与细分行业
        </h2>
        <p className={`text-sm max-w-md leading-relaxed ${isDark ? "text-slate-400" : "text-slate-500"}`}>
          如需使用行业数据，请联系客服协助配置您的行业与细分行业。配置完成后刷新本页即可查看对应行业的每日 AI 分析数据。
        </p>
      </div>
    </div>
  );
}

// ===== 联系客服弹窗（已绑定行业后修改/切换行业） =====

// 行业/细分行业的修改、切换统一由客服在管理后台维护，用户端仅展示联系客服提示。
function ContactSupportDialog({
  open, onClose, isDark,
}: {
  open: boolean;
  onClose: () => void;
  isDark?: boolean;
}) {
  if (!open) return null;

  return (
    <div className={`fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/60 backdrop-blur-sm ${isDark ? "dark" : ""}`} onClick={onClose}>
      <div
        className="w-full max-w-md max-h-[85vh] overflow-hidden flex flex-col rounded-2xl border shadow-2xl"
        style={{ backgroundColor: isDark ? "rgba(15,23,42,0.98)" : "#ffffff", borderColor: isDark ? "rgba(51,65,85,1)" : "rgba(226,232,240,1)" }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* 头部：品牌 logo */}
        <div className="flex items-center justify-between px-6 py-4" style={{ borderBottom: isDark ? "1px solid rgba(51,65,85,1)" : "1px solid rgba(226,232,240,1)" }}>
          <div className="flex items-center gap-3.5">
            <img
              src={isDark ? logoBrand : logoBrandLight}
              alt="京策云图 Datum Nebula"
              className="h-8 w-auto select-none opacity-95 shrink-0"
              draggable={false}
            />
            <span className="w-px h-9 shrink-0" style={{ backgroundColor: isDark ? "rgba(51,65,85,1)" : "rgba(226,232,240,1)" }} />
            <div>
              <h3 className={`text-base font-bold ${isDark ? "text-white" : "text-slate-900"}`}>行业设置</h3>
              <p className={`text-xs mt-0.5 ${isDark ? "text-slate-400" : "text-slate-500"}`}>由平台统一维护 · 请联系客服</p>
            </div>
          </div>
          <button
            onClick={onClose}
            className={`p-2 rounded-lg transition-colors ${isDark ? "text-slate-400 hover:text-white hover:bg-slate-800" : "text-slate-500 hover:text-slate-900 hover:bg-slate-100"}`}
            aria-label="关闭"
          >
            <X size={18} />
          </button>
        </div>

        {/* 主体 */}
        <div className="flex-1 overflow-y-auto px-6 py-8 text-center">
          <div className={`inline-flex items-center justify-center w-16 h-16 rounded-2xl mb-4 ${isDark ? "bg-indigo-500/15" : "bg-indigo-500/10"}`}>
            <Headphones size={28} className="text-indigo-400" />
          </div>
          <h4 className={`text-base font-semibold mb-2 ${isDark ? "text-white" : "text-slate-900"}`}>
            请联系客服协助设置行业与细分行业
          </h4>
          <p className={`text-sm leading-relaxed ${isDark ? "text-slate-400" : "text-slate-500"}`}>
            行业与细分行业由平台统一配置，暂不提供自助修改入口。如需变更，请联系客服协助处理。
          </p>
        </div>

        {/* 底部操作 */}
        <div className="flex justify-end gap-2 px-6 py-4" style={{ borderTop: isDark ? "1px solid rgba(51,65,85,1)" : "1px solid rgba(226,232,240,1)" }}>
          <button
            onClick={onClose}
            className={`inline-flex items-center gap-2 px-6 py-2 rounded-xl text-sm font-semibold transition-colors ${
              isDark
                ? "bg-indigo-600 text-white hover:bg-indigo-500"
                : "bg-indigo-500 text-white hover:bg-indigo-600"
            }`}
          >
            我知道了
          </button>
        </div>
      </div>
    </div>
  );
}

// ===== 「刷新今日数据」二次确认弹窗 =====

// 「刷新今日数据」会覆盖全部标签页内容，点击后需二次确认。
function ConfirmReloadDialog({
  open, onClose, onConfirm, isDark,
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
  isDark?: boolean;
}) {
  if (!open) return null;

  return (
    <div
      className={`fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/60 backdrop-blur-sm ${isDark ? "dark" : ""}`}
      onClick={onClose}
    >
      <div
        className="w-full max-w-sm rounded-2xl border p-6 shadow-2xl"
        style={{ backgroundColor: isDark ? "rgba(15,23,42,0.98)" : "#ffffff", borderColor: isDark ? "rgba(51,65,85,1)" : "rgba(226,232,240,1)" }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2.5 mb-3">
          <AlertCircle size={18} className="text-amber-400 shrink-0" />
          <h4 className="text-base font-semibold text-foreground">确认重新生成全部内容？</h4>
        </div>
        <p className="text-sm leading-relaxed text-muted-foreground mb-5">
          将重新生成<strong className="text-foreground">全部标签页</strong>的今日行业数据（覆盖所有章节内容），并联动刷新市场指数与流量关键词。生成全程约数分钟，期间页面进入生成进度视图。
        </p>
        <div className="flex justify-end gap-2">
          <button
            onClick={onClose}
            className="px-4 py-2 rounded-xl bg-muted text-foreground text-sm hover:bg-muted/70 transition-colors"
          >
            取消
          </button>
          <button
            onClick={() => { onClose(); onConfirm(); }}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-gradient-to-r from-indigo-600 to-purple-600 text-white text-sm font-semibold hover:opacity-90 transition-opacity"
          >
            <RefreshCw size={14} /> 确认重新生成
          </button>
        </div>
      </div>
    </div>
  );
}

// ===== 财务板块表格工具 =====

// 百分比兜底：AI 返回 "42" 或 "42%" 均正常显示，避免 "42%%"
function pct(v: string | undefined): string {
  if (!v) return "-";
  return v.endsWith("%") ? v : `${v}%`;
}

// 兼容历史数据：字面 \n / \t（AI 过度转义产物）还原为真实控制符
function cleanEscapes(v: string | undefined): string {
  if (!v) return "";
  return v.replace(/\\n/g, "\n").replace(/\\t/g, "\t");
}

// 「成本拆解」原始数据是一整串顿号分隔的文本（如“采购成本39%、物流配送8%…”），
// 直接塞进单元格会按单字换行、把行高撑到十几行。这里拆成「名称 + 占比」结构展示。
const COST_BREAKDOWN_COLORS = [
  "bg-sky-500",
  "bg-violet-500",
  "bg-amber-500",
  "bg-emerald-500",
  "bg-rose-500",
  "bg-cyan-500",
  "bg-slate-400",
];

interface CostBreakdownItem {
  label: string;
  value: string;
  percent: number | null;
}

function parseCostBreakdown(raw: string | undefined): CostBreakdownItem[] {
  const text = cleanEscapes(raw).trim();
  if (!text) return [];
  return text
    .split(/[、;；,，]/)
    .map((part) => part.trim())
    .filter(Boolean)
    .map((part) => {
      const matched = part.match(/^(.*?)([0-9]+(?:\.[0-9]+)?\s*%)\s*$/);
      if (!matched) return { label: part, value: "", percent: null };
      const value = matched[2].replace(/\s+/g, "");
      return { label: matched[1].trim(), value, percent: parseFloat(value) };
    });
}

function CostBreakdownCell({ text }: { text?: string }) {
  const items = parseCostBreakdown(text);
  if (!items.length) return <span className="text-muted-foreground">-</span>;
  const hasPercent = items.some((item) => item.percent !== null);
  return (
    <div className="min-w-0">
      {hasPercent && (
        <div className="mb-2 flex h-1.5 w-full overflow-hidden rounded-full bg-muted" aria-hidden="true">
          {items.map((item, i) =>
            item.percent === null ? null : (
              <div
                key={`${item.label}-${i}`}
                className={`h-full ${COST_BREAKDOWN_COLORS[i % COST_BREAKDOWN_COLORS.length]}`}
                style={{ width: `${Math.min(Math.max(item.percent, 0), 100)}%` }}
              />
            ),
          )}
        </div>
      )}
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {items.map((item, i) => (
          <span
            key={`${item.label}-${i}`}
            className="inline-flex items-baseline gap-1 whitespace-nowrap text-[11px] text-muted-foreground"
          >
            <span
              className={`h-1.5 w-1.5 shrink-0 self-center rounded-full ${COST_BREAKDOWN_COLORS[i % COST_BREAKDOWN_COLORS.length]}`}
            />
            <span>{item.label}</span>
            {item.value && (
              <span className="font-mono font-semibold tabular-nums text-foreground">{item.value}</span>
            )}
          </span>
        ))}
      </div>
    </div>
  );
}

// 趋势着色：升/涨→绿，降/跌→红，其余→灰
function trendMeta(trend: string): { Icon: typeof TrendingUp; color: string } {
  const lower = trend.toLowerCase();
  const isUp = lower.includes("up") || trend.includes("升") || trend.includes("涨");
  const isDown = lower.includes("down") || trend.includes("降") || trend.includes("跌");
  if (isUp) return { Icon: TrendingUp, color: "text-emerald-600 dark:text-emerald-400" };
  if (isDown) return { Icon: TrendingDown, color: "text-red-600 dark:text-red-400" };
  return { Icon: Minus, color: "text-muted-foreground" };
}

// ===== 章节重算进度占位：清空原内容位置，仅显示生成进度（字数），完成后才展示新内容 =====

function RegenProgressPanel({ chapterLabel, charCount }: { chapterLabel: string; charCount: number }) {
  return (
    <div className="flex flex-col items-center justify-center py-16 text-center">
      <Loader2 className="text-indigo-400 animate-spin mb-3" size={24} />
      <p className="text-sm text-muted-foreground">正在重新生成「{chapterLabel}」章节，完成后自动展示</p>
      <p className="mt-1 text-xs text-muted-foreground/70">已生成 {charCount.toLocaleString()} 字</p>
    </div>
  );
}

// ===== 竞品分析标签页顶部：竞品品牌管理 =====

const COMPETITOR_BRAND_LIMIT = 20;

function CompetitorNoticeCard() {
  const [open, setOpen] = useState(false);
  const [brands, setBrands] = useState<string[]>([]);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const openDialog = () => {
    setOpen(true);
    setLoading(true);
    fetchCompetitorBrands()
      .then((list) => setBrands(list))
      .catch(() => setBrands([]))
      .finally(() => setLoading(false));
  };

  const addBrand = () => {
    const v = input.trim();
    if (!v || brands.includes(v) || brands.length >= COMPETITOR_BRAND_LIMIT) return;
    setBrands([...brands, v]);
    setInput("");
  };

  const save = async () => {
    setSaving(true);
    try {
      const saved = await saveCompetitorBrands(brands);
      setBrands(saved);
      setOpen(false);
    } catch {
      // 保存失败保持弹窗打开，用户可重试
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <div className="bg-sky-500/5 border border-sky-500/25 rounded-2xl px-4 py-3 flex items-center justify-end gap-4">
        <button
          onClick={openDialog}
          className="shrink-0 inline-flex items-center gap-1.5 text-xs px-3 py-1.5 rounded-lg border border-sky-500/40 text-sky-300 hover:bg-sky-500/10 transition-colors"
        >
          <Settings2 size={13} />
          竞品品牌
        </button>
      </div>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>竞品品牌设置</DialogTitle>
            <DialogDescription>
              最多设置 {COMPETITOR_BRAND_LIMIT} 个竞品品牌，将作为「竞品分析」章节的重点监控对象，与采集榜单数据相互参考后生成分析结果。
            </DialogDescription>
          </DialogHeader>

          <div className="flex gap-2">
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  addBrand();
                }
              }}
              placeholder="输入竞品品牌名称，如：喜临门"
              maxLength={50}
              className="flex-1 h-9 px-3 rounded-lg bg-background border border-input text-sm text-foreground placeholder:text-muted-foreground/60 outline-none focus:ring-1 focus:ring-ring"
            />
            <button
              onClick={addBrand}
              disabled={!input.trim() || brands.length >= COMPETITOR_BRAND_LIMIT}
              className="shrink-0 inline-flex items-center gap-1 text-xs px-3 rounded-lg bg-primary text-primary-foreground disabled:opacity-40 transition-opacity"
            >
              <Plus size={13} />
              添加
            </button>
          </div>

          <div className="min-h-[72px] max-h-52 overflow-y-auto rounded-lg border border-border p-2.5">
            {loading ? (
              <div className="flex items-center justify-center py-4 text-muted-foreground text-xs">
                <Loader2 size={14} className="animate-spin mr-1.5" />
                加载中…
              </div>
            ) : brands.length === 0 ? (
              <p className="text-center text-xs text-muted-foreground/70 py-4">
                暂未设置竞品品牌，可不设置（分析将基于行业榜单真实主体）
              </p>
            ) : (
              <div className="flex flex-wrap gap-1.5">
                {brands.map((b) => (
                  <span
                    key={b}
                    className="inline-flex items-center gap-1 text-xs px-2.5 py-1 rounded-full bg-muted text-foreground"
                  >
                    {b}
                    <button
                      onClick={() => setBrands(brands.filter((x) => x !== b))}
                      className="text-muted-foreground hover:text-red-400 transition-colors"
                      aria-label={`删除 ${b}`}
                    >
                      <X size={12} />
                    </button>
                  </span>
                ))}
              </div>
            )}
          </div>
          <p className="text-[12.5px] text-muted-foreground/70">{brands.length}/{COMPETITOR_BRAND_LIMIT} 个品牌</p>

          <DialogFooter>
            <button
              onClick={() => setOpen(false)}
              className="h-9 px-4 rounded-lg border border-input text-sm text-foreground hover:bg-muted/50 transition-colors"
            >
              取消
            </button>
            <button
              onClick={save}
              disabled={saving}
              className="h-9 px-4 rounded-lg bg-primary text-primary-foreground text-sm disabled:opacity-50 inline-flex items-center gap-1.5"
            >
              {saving && <Loader2 size={13} className="animate-spin" />}
              保存
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

// ===== 章节内容渲染 =====

function ChapterContent({
  chapter, data, typewriter = false,
}: {
  chapter: ChapterConfig;
  data: IndustryDailyData;
  typewriter?: boolean;
}) {
  const charts = (data.chartsJson ?? []).filter((c: IndustryChart) => c.category === chapter.category);
  const lists = (data.dataListsJson ?? []).filter((l: IndustryDataList) => l.category === chapter.category);

  return (
    <div className="grid grid-cols-1 gap-4 items-start">
      {/* 章节专属文本内容 */}
      {chapter.id === "history" && data.historySummaryText && (
        <SectionCard title="历史走势综述"><MarkdownText typewriter={typewriter} text={data.historySummaryText} /></SectionCard>
      )}
      {chapter.id === "history" && data.extraSectionsJson && (
        <ExtraSectionGrid typewriter={typewriter} sections={[
          { title: "关键里程碑", text: data.extraSectionsJson.history_milestones },
          { title: "品类演变", text: data.extraSectionsJson.category_evolution },
          { title: "渠道变迁", text: data.extraSectionsJson.channel_changes },
          { title: "技术进步", text: data.extraSectionsJson.technology_progress },
          { title: "品牌格局", text: data.extraSectionsJson.brand_landscape },
        ]} />
      )}
      {chapter.id === "recent" && data.newsText && (
        <SectionCard title="近期资讯汇总"><MarkdownText typewriter={typewriter} text={data.newsText} /></SectionCard>
      )}
      {chapter.id === "recent" && data.extraSectionsJson && (
        <ExtraSectionGrid typewriter={typewriter} sections={[
          { title: "近期政策动态", text: data.extraSectionsJson.recent_policies },
          { title: "企业战略动作", text: data.extraSectionsJson.enterprise_actions },
          { title: "新品上市趋势", text: data.extraSectionsJson.product_launches },
          { title: "市场格局变化", text: data.extraSectionsJson.market_changes },
          { title: "消费趋势变化", text: data.extraSectionsJson.consumer_trends },
          { title: "供应链动态", text: data.extraSectionsJson.supply_chain_dynamics },
        ]} />
      )}
      {chapter.id === "future" && data.adviceJson && (
        <div className="flex flex-col gap-4">
          <SectionCard title="选品方向"><MarkdownText typewriter={typewriter} text={data.adviceJson.product_direction} /></SectionCard>
          <SectionCard title="定价策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.pricing_strategy} /></SectionCard>
          <SectionCard title="营销时机"><MarkdownText typewriter={typewriter} text={data.adviceJson.marketing_timing} /></SectionCard>
          <SectionCard title="库存策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.inventory_strategy} /></SectionCard>
          <SectionCard title="渠道策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.channel_strategy} /></SectionCard>
          <SectionCard title="品牌策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.brand_strategy} /></SectionCard>
          <SectionCard title="客户策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.customer_strategy} /></SectionCard>
          <SectionCard title="技术策略"><MarkdownText typewriter={typewriter} text={data.adviceJson.technology_strategy} /></SectionCard>
        </div>
      )}
      {chapter.id === "future" && data.extraSectionsJson && (
        <ExtraSectionGrid typewriter={typewriter} sections={[
          { title: "市场预测", text: data.extraSectionsJson.future_market_forecast },
          { title: "技术趋势", text: data.extraSectionsJson.future_technology_trends },
          { title: "消费演变", text: data.extraSectionsJson.future_consumer_evolution },
          { title: "渠道演变", text: data.extraSectionsJson.future_channel_evolution },
          { title: "竞争动态", text: data.extraSectionsJson.future_competitive_dynamics },
          { title: "增长机会", text: data.extraSectionsJson.future_growth_opportunities },
        ]} />
      )}
      {chapter.id === "summary" && (
        <>
          {data.summary && <SectionCard title="核心总结"><MarkdownText typewriter={typewriter} text={data.summary} /></SectionCard>}
          {data.trendJudgment && <SectionCard title="趋势研判"><MarkdownText typewriter={typewriter} text={data.trendJudgment} /></SectionCard>}
          {data.riskWarningText && (
            <SectionCard title="风险预警" accent="amber">
              <MarkdownText typewriter={typewriter} text={data.riskWarningText} />
            </SectionCard>
          )}
          {data.extraSectionsJson && (
            <ExtraSectionGrid typewriter={typewriter} sections={[
              { title: "机会分析", text: data.extraSectionsJson.opportunity_analysis },
              { title: "市场定位", text: data.extraSectionsJson.market_position },
              { title: "战略优先级", text: data.extraSectionsJson.strategic_priorities },
            ]} />
          )}
        </>
      )}
      {chapter.id === "product" && data.productAnalysisJson && (
        <>
          <SectionCard title="热门品牌深度分析">
            {data.productAnalysisJson.brands?.length > 0 ? (
              <RankBrandTable rows={data.productAnalysisJson.brands} />
            ) : (
              <p className="text-xs text-muted-foreground py-4 text-center">暂无行业榜单采集数据，完成采集后本表将展示真实行业品牌榜（无品牌榜数据时回退商品榜按品牌汇总）。</p>
            )}
          </SectionCard>
          {data.productAnalysisJson.summary && (
            <SectionCard title="细分行业选品总结"><MarkdownText typewriter={typewriter} text={data.productAnalysisJson.summary} /></SectionCard>
          )}
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "细分行业蓝海选品机会", text: data.productAnalysisJson.niche_opportunities },
            { title: "生命周期分析", text: data.productAnalysisJson.lifecycle_analysis },
            { title: "品类矩阵", text: data.productAnalysisJson.category_matrix },
            { title: "价格带分布", text: data.productAnalysisJson.pricing_bands },
            { title: "差异化方向", text: data.productAnalysisJson.differentiation },
            { title: "细分行业季节性选品", text: data.productAnalysisJson.seasonal_recommendations },
            { title: "供应链考量", text: data.productAnalysisJson.supply_chain },
            { title: "细分行业选品风险评估", text: data.productAnalysisJson.risk_assessment },
          ]} />
        </>
      )}
      {chapter.id === "ad" && data.adPlanJson && (
        <>
          <SectionCard title="投放策略（京东站内）"><MarkdownText typewriter={typewriter} text={data.adPlanJson.strategy} /></SectionCard>
          <SectionCard title="投放节奏"><MarkdownText typewriter={typewriter} text={data.adPlanJson.rhythm} /></SectionCard>
          {data.adPlanJson.channels?.length > 0 && (
            <SectionCard title="渠道分配">
              <DataHint>
              <div className="overflow-x-auto">
                <table className="w-full text-xs">
                  <thead><tr className="border-b border-border">
                    <th className="text-left font-semibold text-muted-foreground px-2 py-2">渠道</th>
                    <th className="text-left font-semibold text-muted-foreground px-2 py-2">预算占比</th>
                    <th className="text-left font-semibold text-muted-foreground px-2 py-2">预期ROI</th>
                    <th className="text-left font-semibold text-muted-foreground px-2 py-2">周期</th>
                  </tr></thead>
                  <tbody>
                    {data.adPlanJson.channels.map((c, i) => (
                      <tr key={i} className="border-b border-border/50">
                        <td className="px-2 py-2 text-foreground">{c.channel}</td>
                        <td className="px-2 py-2 text-amber-400">{c.budget_share}</td>
                        <td className="px-2 py-2 text-emerald-400">{c.expected_roi}</td>
                        <td className="px-2 py-2 text-muted-foreground">{c.period}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              </DataHint>
            </SectionCard>
          )}
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "预算优化", text: data.adPlanJson.budget_optimization },
            { title: "创意方向", text: data.adPlanJson.creative_direction },
            { title: "人群定向", text: data.adPlanJson.audience_targeting },
            { title: "时段分析", text: data.adPlanJson.timing_analysis },
            { title: "ROI预测", text: data.adPlanJson.roi_forecast },
            { title: "竞品投放分析", text: data.adPlanJson.competitor_analysis },
            { title: "全年投放日历", text: data.adPlanJson.seasonal_calendar },
          ]} />
        </>
      )}
      {chapter.id === "persona" && data.userPersonaJson && (
        <>
          <SectionCard title="用户画像分析"><MarkdownText typewriter={typewriter} text={data.userPersonaJson.analysis} /></SectionCard>
          {data.userPersonaJson.personas?.length > 0 && (
            <div className="flex flex-col gap-4">
              {data.userPersonaJson.personas.map((p, i) => (
                <SectionCard key={i} title={p.name}>
                  <div className="space-y-1.5 text-xs text-muted-foreground">
                    <p><span className="text-foreground/70">年龄段：</span>{p.age_range}</p>
                    <p><span className="text-foreground/70">性别：</span>{p.gender}</p>
                    <p><span className="text-foreground/70">职业：</span>{p.occupation}</p>
                    <p><span className="text-foreground/70">收入：</span>{p.income_level}</p>
                    <p><span className="text-foreground/70">动机：</span>{p.purchase_motivation}</p>
                    <p><span className="text-foreground/70">痛点：</span>{p.pain_points}</p>
                    <p><span className="text-foreground/70">客单：</span>{p.avg_spending}</p>
                  </div>
                </SectionCard>
              ))}
            </div>
          )}
          {data.userPersonaJson.trend && (
            <SectionCard title="人群趋势"><MarkdownText typewriter={typewriter} text={data.userPersonaJson.trend} /></SectionCard>
          )}
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "购买路径", text: data.userPersonaJson.purchase_path },
            { title: "核心痛点", text: data.userPersonaJson.pain_points },
            { title: "偏好分析", text: data.userPersonaJson.preference_analysis },
            { title: "生命周期", text: data.userPersonaJson.life_cycle },
            { title: "人群分层", text: data.userPersonaJson.segmentation },
            { title: "行为模式", text: data.userPersonaJson.behavior_patterns },
            { title: "忠诚度分析", text: data.userPersonaJson.loyalty_analysis },
          ]} />
        </>
      )}
      {chapter.id === "competitor" && <CompetitorNoticeCard />}
      {chapter.id === "competitor" && data.competitorAnalysisJson && (
        <>
          <SectionCard title="竞品分析"><MarkdownText typewriter={typewriter} text={data.competitorAnalysisJson.analysis ?? data.competitorAnalysisJson.strategy_analysis} /></SectionCard>
          <SectionCard title="价格跟踪"><MarkdownText typewriter={typewriter} text={data.competitorAnalysisJson.price_tracking} /></SectionCard>
          {data.competitorAnalysisJson.competitors?.length > 0 && (
            <SectionCard title="主要竞品">
              <RankProductTable rows={data.competitorAnalysisJson.competitors} />
            </SectionCard>
          )}
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "战略分析", text: data.competitorAnalysisJson.strategy_analysis },
            { title: "产品对比", text: data.competitorAnalysisJson.product_comparison },
            { title: "营销手段", text: data.competitorAnalysisJson.marketing_tactics },
            { title: "SWOT分析", text: data.competitorAnalysisJson.strength_weakness },
            { title: "市场份额", text: data.competitorAnalysisJson.market_share },
            { title: "反应预测", text: data.competitorAnalysisJson.response_prediction },
            { title: "标杆学习", text: data.competitorAnalysisJson.benchmarking },
          ]} />
        </>
      )}
      {chapter.id === "policy" && data.policyComplianceJson && (
        <>
          <SectionCard title="合规风险"><MarkdownText typewriter={typewriter} text={data.policyComplianceJson.risks} /></SectionCard>
          <SectionCard title="合规要求"><MarkdownText typewriter={typewriter} text={data.policyComplianceJson.requirements} /></SectionCard>
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "政策影响分析", text: data.policyComplianceJson.impact_analysis },
            { title: "合规检查清单", text: data.policyComplianceJson.compliance_checklist },
            { title: "政策趋势预测", text: data.policyComplianceJson.trend_prediction },
            { title: "行业标准", text: data.policyComplianceJson.industry_standards },
            { title: "平台规则", text: data.policyComplianceJson.platform_rules },
            { title: "风险缓解", text: data.policyComplianceJson.risk_mitigation },
            { title: "审计准备", text: data.policyComplianceJson.audit_preparation },
          ]} />
        </>
      )}
      {chapter.id === "financial" && data.financialAnalysisJson && (
        <>
          {/* 品类利润分析表 */}
          {data.financialAnalysisJson.category_profit?.length > 0 && (
            <DataHint>
            <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
              <h4 className="text-sm font-semibold text-foreground mb-3">品类利润分析表</h4>
              {/* 窄屏改用卡片列表，避免 5 列表格被挤成横向滚动条 */}
              <div className="sm:hidden divide-y divide-border/60">
                {data.financialAnalysisJson.category_profit.map((row, i) => {
                  const { Icon: TrendIcon, color } = trendMeta(row.profit_trend ?? "");
                  return (
                    <div key={i} className="py-3 first:pt-0 last:pb-0 space-y-2">
                      <div className="flex items-baseline justify-between gap-2">
                        <span className="text-xs font-semibold text-foreground">{cleanEscapes(row.category)}</span>
                        <span className="flex shrink-0 items-baseline gap-2 text-[11px] text-muted-foreground">
                          <span>毛利 <b className="font-mono text-amber-600 dark:text-amber-400">{pct(row.gross_margin)}</b></span>
                          <span>净利 <b className="font-mono text-amber-600 dark:text-amber-400">{pct(row.net_margin)}</b></span>
                        </span>
                      </div>
                      <CostBreakdownCell text={row.cost_breakdown} />
                      <div className={`flex items-start gap-1 text-[11px] leading-relaxed ${color}`}>
                        <TrendIcon size={13} className="mt-[3px] shrink-0" />
                        <span>{row.profit_trend || "-"}</span>
                      </div>
                    </div>
                  );
                })}
              </div>

              <div className="hidden sm:block overflow-x-auto">
                <table className="w-full min-w-[620px] table-fixed text-xs">
                  <colgroup>
                    <col style={{ width: "15%" }} />
                    <col style={{ width: "9%" }} />
                    <col style={{ width: "9%" }} />
                    <col style={{ width: "42%" }} />
                    <col style={{ width: "25%" }} />
                  </colgroup>
                  <thead>
                    <tr className="border-b border-border">
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">品类</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">毛利率</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">净利率</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2">成本拆解</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2">利润趋势</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.financialAnalysisJson.category_profit.map((row, i) => {
                      const { Icon: TrendIcon, color } = trendMeta(row.profit_trend ?? "");
                      return (
                        <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors">
                          <td className="px-2 py-2.5 align-top text-foreground font-semibold whitespace-nowrap">{cleanEscapes(row.category)}</td>
                          <td className="px-2 py-2.5 align-top font-mono text-amber-600 dark:text-amber-400 whitespace-nowrap">{pct(row.gross_margin)}</td>
                          <td className="px-2 py-2.5 align-top font-mono text-amber-600 dark:text-amber-400 whitespace-nowrap">{pct(row.net_margin)}</td>
                          <td className="px-2 py-2.5 align-top">
                            <CostBreakdownCell text={row.cost_breakdown} />
                          </td>
                          <td className={`px-2 py-2.5 align-top leading-relaxed ${color}`}>
                            <span className="flex items-start gap-1">
                              <TrendIcon size={14} className="mt-[3px] shrink-0" />
                              <span>{row.profit_trend || "-"}</span>
                            </span>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>
            </DataHint>
          )}

          {/* 成本结构拆解表 */}
          {data.financialAnalysisJson.cost_structure?.length > 0 && (
            <DataHint>
            <div className="bg-card border border-border rounded-2xl p-5 shadow-card">
              <h4 className="text-sm font-semibold text-foreground mb-3">成本结构拆解表</h4>
              {/* 窄屏：卡片列表，避免「成本项」被趋势列挤压成单字换行 */}
              <div className="sm:hidden divide-y divide-border/60">
                {data.financialAnalysisJson.cost_structure.map((row, i) => {
                  const shareNum = parseFloat(row.share) || 0;
                  const { Icon: TrendIcon, color } = trendMeta(row.trend ?? "");
                  return (
                    <div key={i} className="py-3 first:pt-0 last:pb-0 space-y-1.5">
                      <div className="flex items-baseline justify-between gap-2">
                        <span className="text-xs font-semibold text-foreground">{cleanEscapes(row.cost_item)}</span>
                        <span className="font-mono text-xs text-amber-400">{pct(row.share)}</span>
                      </div>
                      <div className="h-1.5 w-full rounded-full bg-muted overflow-hidden">
                        <div
                          className="h-full rounded-full bg-gradient-to-r from-amber-500/80 to-orange-500/80"
                          style={{ width: `${Math.min(Math.max(shareNum, 0), 100)}%` }}
                        />
                      </div>
                      <div className={`flex items-start gap-1 text-[11px] leading-relaxed ${color}`}>
                        <TrendIcon size={13} className="mt-[3px] shrink-0" />
                        <span>{row.trend || "-"}</span>
                      </div>
                      <p className="text-[11px] leading-relaxed text-muted-foreground">{cleanEscapes(row.optimization)}</p>
                    </div>
                  );
                })}
              </div>

              <div className="hidden sm:block overflow-x-auto">
                <table className="w-full min-w-[660px] table-fixed text-xs">
                  <colgroup>
                    <col style={{ width: "20%" }} />
                    <col style={{ width: "26%" }} />
                    <col style={{ width: "26%" }} />
                    <col style={{ width: "28%" }} />
                  </colgroup>
                  <thead>
                    <tr className="border-b border-border">
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">成本项</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">占比</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">趋势</th>
                      <th className="text-left font-semibold text-muted-foreground px-2 py-2 whitespace-nowrap">优化方向</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.financialAnalysisJson.cost_structure.map((row, i) => {
                      const shareNum = parseFloat(row.share) || 0;
                      const { Icon: TrendIcon, color } = trendMeta(row.trend ?? "");
                      return (
                        <tr key={i} className="border-b border-border/50 hover:bg-muted/30 transition-colors">
                          <td className="px-2 py-2.5 text-foreground font-semibold whitespace-nowrap">{cleanEscapes(row.cost_item)}</td>
                          <td className="px-2 py-2.5 whitespace-nowrap">
                            <div className="flex items-center gap-2">
                              <span className="font-mono text-amber-400 w-12">{pct(row.share)}</span>
                              <div className="h-1.5 w-20 rounded-full bg-muted overflow-hidden">
                                <div
                                  className="h-full rounded-full bg-gradient-to-r from-amber-500/80 to-orange-500/80"
                                  style={{ width: `${Math.min(Math.max(shareNum, 0), 100)}%` }}
                                />
                              </div>
                            </div>
                          </td>
                          <td className={`px-2 py-2.5 ${color}`}>
                            <span className="inline-flex items-start gap-1"><TrendIcon size={14} className="mt-[3px] shrink-0" />{row.trend || "-"}</span>
                          </td>
                          <td className="px-2 py-2.5 text-muted-foreground">{cleanEscapes(row.optimization)}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>
            </DataHint>
          )}

          <SectionCard title="成本分析"><MarkdownText typewriter={typewriter} text={data.financialAnalysisJson.cost_analysis} /></SectionCard>
          <SectionCard title="利润预测"><MarkdownText typewriter={typewriter} text={data.financialAnalysisJson.profit_forecast} /></SectionCard>
          <SectionCard title="ROI 分析"><MarkdownText typewriter={typewriter} text={data.financialAnalysisJson.roi_analysis} /></SectionCard>
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "定价财务模型", text: data.financialAnalysisJson.pricing_strategy },
            { title: "现金流分析", text: data.financialAnalysisJson.cash_flow },
            { title: "预算分配", text: data.financialAnalysisJson.budget_allocation },
            { title: "成本优化", text: data.financialAnalysisJson.cost_optimization },
            { title: "盈亏平衡", text: data.financialAnalysisJson.break_even },
            { title: "投资优先级", text: data.financialAnalysisJson.investment_priority },
          ]} />
        </>
      )}
      {chapter.id === "after_sales" && data.afterSalesServiceJson && (
        <>
          <SectionCard title="投诉分析"><MarkdownText typewriter={typewriter} text={data.afterSalesServiceJson.complaint_analysis} /></SectionCard>
          <SectionCard title="服务标准"><MarkdownText typewriter={typewriter} text={data.afterSalesServiceJson.service_standards} /></SectionCard>
          <SectionCard title="差异化建议"><MarkdownText typewriter={typewriter} text={data.afterSalesServiceJson.differentiation} /></SectionCard>
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "流程优化", text: data.afterSalesServiceJson.process_optimization },
            { title: "售后成本分析", text: data.afterSalesServiceJson.cost_analysis },
            { title: "质量提升", text: data.afterSalesServiceJson.quality_improvement },
            { title: "客户满意度", text: data.afterSalesServiceJson.customer_satisfaction },
            { title: "风险管理", text: data.afterSalesServiceJson.risk_management },
            { title: "行业对标", text: data.afterSalesServiceJson.benchmarking },
          ]} />
        </>
      )}

      {chapter.id === "regional" && data.regionalAnalysisJson && (
        <>
          {data.regionalAnalysisJson.region_profiles?.length > 0 && (
            <SectionCard title="七大区域市场画像">
              <div className="flex flex-col gap-4">
                {data.regionalAnalysisJson.region_profiles.map((r, i) => {
                  const potential = r.growth_potential || "";
                  const potentialColor = potential.includes("高") ? "bg-emerald-500/15 text-emerald-400 border-emerald-500/25"
                    : potential.includes("低") ? "bg-red-500/15 text-red-400 border-red-500/25"
                    : "bg-amber-500/15 text-amber-400 border-amber-500/25";
                  return (
                    <div key={i} className="rounded-xl border border-border bg-background/50 p-4 flex flex-col gap-3 hover:border-indigo-500/40 transition-colors">
                      {/* 头部：区域名 + 增长潜力 */}
                      <div className="flex items-center justify-between gap-2">
                        <span className="inline-flex items-center gap-1.5 text-sm font-bold text-foreground">
                          <MapPin size={14} className="text-indigo-400" />{r.region_name}
                        </span>
                        {potential && (
                          <span className={`text-[11.5px] px-2 py-0.5 rounded-full border ${potentialColor} whitespace-nowrap`}>{potential}</span>
                        )}
                      </div>
                      {/* 省份标签 */}
                      {r.provinces?.length > 0 && (
                        <div className="flex flex-wrap gap-1">
                          {r.provinces.map((p, j) => (
                            <span key={j} className="px-1.5 py-0.5 rounded-full text-[11.5px] bg-muted text-muted-foreground whitespace-nowrap">{p}</span>
                          ))}
                        </div>
                      )}
                      {/* 核心指标行 */}
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                        {r.market_scale && (
                          <span className="text-muted-foreground">市场规模：<span className="font-mono text-amber-400 font-semibold">{r.market_scale}</span></span>
                        )}
                        {r.seasonal_peaks && (
                          <span className="text-muted-foreground">季节高峰：<span className="text-foreground">{r.seasonal_peaks}</span></span>
                        )}
                      </div>
                      {/* 长文本字段 */}
                      {r.consumer_characteristics && (
                        <div className="text-xs text-muted-foreground leading-relaxed">
                          <span className="text-foreground/80 font-medium">消费特征：</span>{r.consumer_characteristics}
                        </div>
                      )}
                      {r.channel_preferences && (
                        <div className="text-xs text-muted-foreground leading-relaxed">
                          <span className="text-foreground/80 font-medium">渠道偏好：</span>{r.channel_preferences}
                        </div>
                      )}
                      {r.marketing_strategy && (
                        <div className="text-xs text-muted-foreground leading-relaxed mt-auto pt-2 border-t border-border/40">
                          <span className="text-foreground/80 font-medium">营销策略：</span>{r.marketing_strategy}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </SectionCard>
          )}

          {data.regionalAnalysisJson.monthly_strategy?.length > 0 && (
            <SectionCard title="全年各月营销方向">
              <div className="flex flex-col gap-4">
                {data.regionalAnalysisJson.monthly_strategy.map((m, i) => (
                  <div key={i} className="rounded-xl border border-border bg-background/50 p-4 flex flex-col gap-2.5 hover:border-indigo-500/40 transition-colors">
                    {/* 头部：月份 + ROI */}
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-sm font-bold text-foreground">{m.month}</span>
                      {m.expected_roi && (
                        <span className="text-[11.5px] px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400 border border-emerald-500/25 font-mono whitespace-nowrap">
                          ROI {m.expected_roi}
                        </span>
                      )}
                    </div>
                    {/* 全国主题 */}
                    {m.national_theme && (
                      <div className="text-xs text-indigo-400 font-medium leading-relaxed">{m.national_theme}</div>
                    )}
                    {/* 优先区域 */}
                    {m.priority_regions?.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {m.priority_regions.map((r, j) => (
                          <span key={j} className="px-1.5 py-0.5 rounded-full text-[11.5px] bg-indigo-500/15 text-indigo-400 border border-indigo-500/20 whitespace-nowrap">{r}</span>
                        ))}
                      </div>
                    )}
                    {/* 关键动作 */}
                    {m.key_actions && (
                      <div className="text-xs text-muted-foreground leading-relaxed">
                        <span className="text-foreground/80 font-medium">关键动作：</span>{m.key_actions}
                      </div>
                    )}
                    {/* 预算分配 */}
                    {m.budget_allocation?.length > 0 && (
                      <div className="mt-auto pt-2 border-t border-border/40 space-y-1">
                        <div className="text-[11.5px] text-muted-foreground/70 font-medium">预算分配</div>
                        {m.budget_allocation.map((b, j) => (
                          <div key={j} className="flex items-center gap-2 text-[12.5px]">
                            <span className="text-muted-foreground whitespace-nowrap min-w-[3rem]">{b.region}</span>
                            <span className="font-mono text-amber-400 whitespace-nowrap font-semibold">{b.share}</span>
                            {b.focus && <span className="text-muted-foreground/70 truncate">{b.focus}</span>}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </SectionCard>
          )}

          {data.regionalAnalysisJson.summary && (
            <SectionCard title="区域营销总结"><MarkdownText typewriter={typewriter} text={data.regionalAnalysisJson.summary} /></SectionCard>
          )}
          <ExtraSectionGrid typewriter={typewriter} sections={[
            { title: "市场潜力评估", text: data.regionalAnalysisJson.market_potential },
            { title: "区域消费差异", text: data.regionalAnalysisJson.consumer_differences },
            { title: "物流考量", text: data.regionalAnalysisJson.logistics_considerations },
            { title: "区域竞争分析", text: data.regionalAnalysisJson.regional_competitor },
            { title: "区域渠道策略", text: data.regionalAnalysisJson.channel_strategy },
            { title: "预算优先级", text: data.regionalAnalysisJson.budget_priority },
            { title: "区域扩张计划", text: data.regionalAnalysisJson.expansion_plan },
          ]} />
        </>
      )}

      {/* 动态图表 */}
      {charts.length > 0 && (
        <div className="grid grid-cols-1 gap-4">
          {charts.map((chart) => (
            <DynamicChart key={chart.id} chart={chart} />
          ))}
        </div>
      )}

      {/* 动态数据列表 */}
      {lists.length > 0 && (
        <div className="grid grid-cols-1 gap-4">
          {lists.map((list) => (
            <DataTable key={list.id} list={list} />
          ))}
        </div>
      )}

      {charts.length === 0 && lists.length === 0 && !hasChapterText(chapter, data) && (
        <div className="text-center py-12 text-muted-foreground text-sm">该章节暂无数据</div>
      )}
    </div>
  );
}

function hasChapterText(chapter: ChapterConfig, data: IndustryDailyData): boolean {
  switch (chapter.id) {
    case "history": return !!data.historySummaryText;
    case "recent": return !!data.newsText;
    case "future": return !!data.adviceJson;
    case "summary": return !!(data.summary || data.trendJudgment || data.riskWarningText);
    case "product": return !!data.productAnalysisJson;
    case "ad": return !!data.adPlanJson;
    case "persona": return !!data.userPersonaJson;
    case "competitor": return !!data.competitorAnalysisJson;
    case "policy": return !!data.policyComplianceJson;
    case "financial": return !!data.financialAnalysisJson;
    case "after_sales": return !!data.afterSalesServiceJson;
    case "regional": return !!data.regionalAnalysisJson;
    default: return false;
  }
}

function SectionCard({ title, description, children, accent, className = "" }: { title: string; description?: string; children: React.ReactNode; accent?: "amber"; className?: string }) {
  return (
    <div className={`bg-card border rounded-2xl p-5 shadow-card ${
      accent === "amber" ? "border-amber-500/30 bg-amber-500/5" : "border-border"
    } ${className}`}>
      <h3 className="text-sm font-semibold text-foreground mb-3 flex items-center gap-2">
        {accent === "amber" && <AlertCircle size={14} className="text-amber-400" />}
        {title}
      </h3>
      {description && (
        <p className="text-muted-foreground text-xs leading-relaxed -mt-1.5 mb-3">{description}</p>
      )}
      {children}
    </div>
  );
}

// 扩展小节网格：批量渲染 Markdown 文本类小节，自动跳过空值。
// 用于各章节新增的 5-10 个小节，避免重复 JSX。
function ExtraSectionGrid({
  sections,
  typewriter,
  columns = 2,
}: {
  sections: { title: string; text?: string }[];
  typewriter?: boolean;
  columns?: 1 | 2;
}) {
  const valid = sections.filter((s) => s.text && s.text.trim());
  if (valid.length === 0) return null;
  return (
    <div className={columns === 2 ? "flex flex-col gap-4" : "space-y-4"}>
      {valid.map((s, i) => (
        <SectionCard key={i} title={s.title}>
          <MarkdownText typewriter={typewriter} text={s.text!} />
        </SectionCard>
      ))}
    </div>
  );
}

// ===== 生成状态持久化（刷新恢复等待状态） =====
//
// 仅持久化「是否在生成中」标记，供刷新后恢复 SSE 订阅。
// 不再记录假进度/超时；真实进度全部来自 SSE 事件。

const GENERATING_KEY = "industry-generating";

function saveGeneratingState() {
  localStorage.setItem(GENERATING_KEY, JSON.stringify({ startedAt: Date.now() }));
}
function clearGeneratingState() {
  localStorage.removeItem(GENERATING_KEY);
}
function isGeneratingStored(): boolean {
  try {
    const raw = localStorage.getItem(GENERATING_KEY);
    if (!raw) return false;
    const { startedAt } = JSON.parse(raw);
    // 超过 30 分钟视为残留，忽略（后端早已结束）
    return Date.now() - startedAt < 30 * 60 * 1000;
  } catch {
    return false;
  }
}

// ===== 章节副导航（左栏，形式对齐订单分析页各维度侧边栏） =====
//
// 十二大章节在左栏纵向排列：图标 + 名称 + 生成状态圆点，激活项高亮；
// 头部由调用方传入（生成/重新分析按钮与进度文案），右栏为当前章节正文。
function ChapterSideNav({
  activeId,
  onSelect,
  header,
  readySet,
  dotSet,
}: {
  activeId: string;
  onSelect: (id: string) => void;
  header: React.ReactNode;
  /** 可点击章节集合；不传表示全部可点击（非生成态） */
  readySet?: Set<string>;
  /** 显示“已生成”圆点的章节集合；默认与 readySet 一致 */
  dotSet?: Set<string>;
}) {
  return (
    <div className="w-44 flex-shrink-0 border-r border-border bg-card/50 overflow-y-auto scrollbar-thin">
      <div className="p-3">
        <div className="flex items-center gap-2 mb-3 px-1">
          <Layers size={14} className="text-primary" />
          <span className="text-xs font-bold text-foreground">行业章节</span>
        </div>

        <div className="mb-3">{header}</div>

        <div className="space-y-1">
          {VISIBLE_CHAPTERS.map((ch) => {
            const Icon = ch.icon;
            const active = ch.id === activeId;
            const enabled = readySet ? readySet.has(ch.id) : true;
            const generated = dotSet ? dotSet.has(ch.id) : enabled;
            return (
              <button
                key={ch.id}
                onClick={() => enabled && onSelect(ch.id)}
                disabled={!enabled}
                className={`w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-[12.5px] font-medium transition-all ${
                  active
                    ? "bg-indigo-500/10 text-indigo-400 border border-indigo-500/30"
                    : enabled
                    ? "text-muted-foreground hover:bg-muted/50 hover:text-foreground border border-transparent"
                    : "text-muted-foreground/30 border border-transparent cursor-not-allowed"
                }`}
              >
                {enabled ? (
                  <Icon size={13} className={`flex-shrink-0 ${active ? "text-indigo-400" : ""}`} />
                ) : (
                  <Loader2 size={13} className="text-indigo-400/60 animate-spin flex-shrink-0" />
                )}
                <span className="flex-1 text-left truncate">{ch.label}</span>
                {enabled && !generated && (
                  <span className="w-1.5 h-1.5 rounded-full bg-muted-foreground/30 flex-shrink-0" />
                )}
                {enabled && generated && (
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 flex-shrink-0" />
                )}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

// ===== 主页面 =====

export default function IndustryData({ isDark }: IndustryDataPageProps) {
  const queryClient = useQueryClient();
  const [loading, setLoading] = useState(true);
  const [binding, setBinding] = useState<UserIndustryBinding | null>(null);
  const [data, setData] = useState<IndustryDailyData | null>(null);
  const [error, setError] = useState("");
  // 采集驱动标志：行业暂无平台自动采集的真实榜单快照，展示等待平台覆盖的引导空态
  const [needCollect, setNeedCollect] = useState(false);
  const [activeChapter, setActiveChapter] = useState("history");

  // 行业相关设置统一由客服在管理后台维护，用户端不再提供切换入口
  // 联系客服弹窗显隐（点击「切换/修改行业」时展示）
  const [contactDialogOpen, setContactDialogOpen] = useState(false);

  // 单章节（标签页）重新分析：regenRef 供 SSE 回调读取（避免闭包捕获旧值）
  const [regenChapter, setRegenChapter] = useState<string | null>(null);
  const regenRef = useRef<string | null>(null);
  // 章节重算进度：regenChars 为后端推送的已生成字数（提示条与占位面板同步显示）
  const [regenChars, setRegenChars] = useState(0);
  const [regenError, setRegenError] = useState("");
  // 「刷新今日数据」二次确认弹窗
  const [confirmRefreshOpen, setConfirmRefreshOpen] = useState(false);

  // 生成中状态（SSE 流式）
  const [generating, setGenerating] = useState(() => isGeneratingStored());
  // 正在生成的批次索引集合（后端为受限并发，同一时间可有多个批次并行生成）
  const [runningBatches, setRunningBatches] = useState<Set<number>>(new Set());
  // 各批次已接收字符数（实时进度指示器）
  const [batchChars, setBatchChars] = useState<Record<number, number>>({});
  // 已就绪章节 id 集合（batch_done 解锁对应章节 Tab）
  const [readyChapters, setReadyChapters] = useState<Set<string>>(new Set());
  // SSE 错误信息（与 `error` 分离，避免覆盖业务错误）
  const [streamError, setStreamError] = useState("");

  const [chargeMsg, setChargeMsg] = useState("");
  // isFresh: 标记数据是否为"刚生成"（true=打字机效果，false=直接显示全文）
  const [isFresh, setIsFresh] = useState(false);
  // 生成请求 POST 进行中（防止重复点击导致重复扣额度 / 重复触发 goroutine）
  const [submitting, setSubmitting] = useState(false);

  // 防止 complete/error 之后 EventSource 重连重复触发
  const doneRef = useRef(false);

  // 「正在准备生成…」等待计时：SSE 长时间收不到任何 batch 事件时给出可操作提示，
  // 避免后端生成协程已中断、但记录仍是 generating 时前端无限等待。
  const [prepareWaitSecs, setPrepareWaitSecs] = useState(0);
  useEffect(() => {
    if (!generating || runningBatches.size > 0 || readyChapters.size > 0) {
      setPrepareWaitSecs(0);
      return;
    }
    setPrepareWaitSecs(0);
    const timer = window.setInterval(() => setPrepareWaitSecs((s) => s + 1), 1000);
    return () => window.clearInterval(timer);
  }, [generating, runningBatches.size, readyChapters.size]);

  const loadInitial = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const bnd = await fetchUserBinding();
      setBinding(bnd);
      if (bnd) {
        const latest = await fetchLatestIndustryData();
        if (latest?.generateStatus === "succeeded" && latest.data) {
          setData(latest.data);
          setNeedCollect(false);
          setIsFresh(false);
          clearGeneratingState();
          setGenerating(false);
        } else if (latest?.generateStatus === "generating") {
          // 后端正在生成中 → 恢复 SSE 流式订阅（不重新触发 POST）
          setNeedCollect(false);
          setGenerating(true);
          if (!isGeneratingStored()) saveGeneratingState();
        } else if (latest?.generateStatus === "failed") {
          clearGeneratingState();
          setGenerating(false);
          setNeedCollect(Boolean(latest?.needCollect));
          // 业务约定（2026-09-16）：今日生成失败时仍回退展示最近一次成功结果
          if (latest?.data) {
            setData(latest.data);
            setIsFresh(false);
          }
          setError("行业数据生成失败，请稍后重试");
        } else {
          clearGeneratingState();
          setGenerating(false);
          // 业务约定（2026-09-16）：新一日尚无生成记录时，回退展示最近一次
          // 成功分析结果，而不是清空页面；needCollect 引导后续采集/生成。
          if (latest?.data) {
            setData(latest.data);
            setIsFresh(false);
          }
          setNeedCollect(Boolean(latest?.needCollect));
        }
      }
    } catch (e: any) {
      // 轻量读取超时（AbortSignal.timeout）→ 提示重试，避免长期停在「加载中」。
      // AbortSignal.timeout 抛出的错误名是 TimeoutError（消息 "signal timed out"），
      // 与手动 abort 的 AbortError 需一并识别，不能把原始报错直接抛给用户。
      const aborted = e?.name === "AbortError" || e?.name === "TimeoutError";
      setError(aborted ? "加载超时，请检查网络后点击重试" : String(e?.message ?? e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { loadInitial(); }, [loadInitial]);

  // SSE 订阅：generating（全量）或 regenChapter（单章节重算）为 true 时订阅生成进度。
  // 完全无超时，由 DeepSeek 主动结束 → 后端推送 complete/error → 前端结束等待。
  useEffect(() => {
    if (!generating && !regenChapter) return;
    doneRef.current = false;
    setStreamError("");

    const unsubscribe = subscribeIndustryProgress({
      onEvent: (ev: IndustryProgressEvent) => {
        if (doneRef.current) return;
        handleProgressEvent(ev);
      },
      onError: () => {
        // EventSource 自动重连，静默处理；若后端已结束会在重连时收到 complete/error
      },
    });

    // 轮询兜底：全量生成与章节重算均启用。章节重算期间记录状态为 generating（B008 起），
    // 轮询仅在 DB 真正终态时触发，不会误判；SSE 连接可能因静默期被中间层断开且重连失败，
    // 每 15s 轮询 /api/industry/data/latest，若 DB 已终态则直接结束等待。
    // doneRef 防止与 SSE 的 complete/error 重复触发。
    let pollFallback: ReturnType<typeof setInterval> | null = null;
    pollFallback = setInterval(() => {
      if (doneRef.current) return;
      fetchLatestIndustryData()
        .then((latest) => {
          if (doneRef.current) return;
          if (latest?.generateStatus === "succeeded") {
            handleProgressEvent({
              type: "complete",
              dataId: latest.data?.id ?? "",
              modelName: "",
              timestamp: new Date().toISOString(),
            });
          } else if (latest?.generateStatus === "failed") {
            handleProgressEvent({
              type: "error",
              message: "行业数据生成失败",
              timestamp: new Date().toISOString(),
            });
          }
        })
        .catch(() => {
          // 轮询失败静默处理，下次继续
        });
    }, 15000);

    return () => {
      unsubscribe();
      if (pollFallback) clearInterval(pollFallback);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [generating, regenChapter]);

  const handleProgressEvent = useCallback((ev: IndustryProgressEvent) => {
    // 章节重算（单标签页）：batch_progress 仅用于字数进度显示；重算期间该章节保持清空占位，
    // 生成完全成功（complete）后拉取权威数据一次性刷新，不做半成品正文渐进合并。
    const regening = regenRef.current;
    if (regening) {
      if (ev.type === "batch_start") {
        // 新批次开始 → 重置字数进度
        setRegenChars(0);
        return;
      }
      if (ev.type === "batch_progress") {
        setRegenChars(ev.charsReceived || 0);
        // 提示条同步显示生成字数进度
        const chLabel = VISIBLE_CHAPTERS.find((c) => c.id === regening)?.label ?? regening;
        setChargeMsg(`正在重新分析「${chLabel}」章节…已生成 ${(ev.charsReceived || 0).toLocaleString()} 字`);
        return;
      }
      if (ev.type === "batch_done") {
        return;
      }
      if (ev.type === "complete") {
        doneRef.current = true;
        // 章节提示统一用中文标签（CHAPTERS.label），避免向用户暴露英文章节 id
        const chName = VISIBLE_CHAPTERS.find((c) => c.id === regening)?.label ?? regening;
        const applyLatest = (latest: { data?: IndustryDailyData | null } | null) => {
          if (latest?.data) {
            setData(latest.data);
            setIsFresh(false);
            setChargeMsg(`「${chName}」章节已重新分析`);
          }
        };
        fetchLatestIndustryData()
          .then(applyLatest)
          .catch(() => {
            // 首次拉取失败（网络抖动/超时）→ 3s 后重试一次，仍失败保留现有数据
            setTimeout(() => {
              fetchLatestIndustryData().then(applyLatest).catch(() => { /* 保留现有数据 */ });
            }, 3000);
          })
          .finally(() => {
            setRegenChapter(null);
            regenRef.current = null;
            setStreamError("");
          });
        return;
      }
      if (ev.type === "error") {
        doneRef.current = true;
        setRegenError(ev.message || "章节重新分析失败");
        setRegenChapter(null);
        regenRef.current = null;
        return;
      }
      return;
    }

    switch (ev.type) {
      case "batch_start":
        // 标记该批为“正在生成”（与后端受限并发一致，可多批同时进行）
        setRunningBatches((prev) => {
          const next = new Set(prev);
          next.add(ev.batchIndex);
          return next;
        });
        break;
      case "batch_progress":
        // 兜底标记该批为生成中（防止错过 batch_start）
        setRunningBatches((prev) => {
          if (prev.has(ev.batchIndex)) return prev;
          const next = new Set(prev);
          next.add(ev.batchIndex);
          return next;
        });
        setBatchChars((prev) => ({ ...prev, [ev.batchIndex]: ev.charsReceived }));
        break;
      case "batch_done": {
        // 合并本批数据 → 解锁对应章节 Tab；并将该批移出“生成中”
        setData((prev) => mergeBatchIntoData(prev, ev.data));
        setReadyChapters((prev) => {
          const next = new Set(prev);
          for (const ch of ev.chapters) next.add(ch);
          return next;
        });
        setBatchChars((prev) => ({ ...prev, [ev.batchIndex]: (ev as { charsReceived?: number }).charsReceived ?? prev[ev.batchIndex] ?? 0 }));
        setRunningBatches((prev) => {
          const next = new Set(prev);
          next.delete(ev.batchIndex);
          return next;
        });
        break;
      }
      case "complete":
        doneRef.current = true;
        // 权限用户重新生成时，后端已联动重建市场指数并清除京东流量关键词缓存 → 失效相关页面缓存，切换页面时自动拉取新数据
        queryClient.invalidateQueries({ queryKey: ["market-index"] });
        queryClient.invalidateQueries({ queryKey: ["jd-traffic"] });
        // 拉取权威最终数据（含正确 id/dataDate/generatedAt 等元字段）
        fetchLatestIndustryData()
          .then((latest) => {
            if (latest?.generateStatus === "succeeded" && latest.data) {
              setData(latest.data);
              setIsFresh(true); // 刚生成完成 → 启用打字机效果
              setChargeMsg("数据已就绪");
            }
          })
          .catch(() => {
            // 拉取失败不影响已有渐进数据
          })
          .finally(() => {
            setGenerating(false);
            setRunningBatches(new Set());
            clearGeneratingState();
          });
        break;
      case "error":
        doneRef.current = true;
        setStreamError(ev.message || "行业数据生成失败");
        setGenerating(false);
        setRunningBatches(new Set());
        clearGeneratingState();
        break;
      case "close":
        // 服务端主动关闭；complete/error 已处理结束逻辑，此处无需操作
        break;
    }
  }, [queryClient]);

  // 自动切换到首个就绪章节：生成中若当前 Tab 尚未就绪，跳到第一个已就绪章节
  useEffect(() => {
    if (!generating) return;
    if (readyChapters.size === 0) return;
    if (readyChapters.has(activeChapter)) return;
    const firstReady = VISIBLE_CHAPTERS.find((c) => readyChapters.has(c.id));
    if (firstReady) setActiveChapter(firstReady.id);
  }, [readyChapters, generating, activeChapter]);

  const handleGenerate = async () => {
    if (submitting || generating) return;
    setSubmitting(true);
    setError("");
    setStreamError("");
    setChargeMsg("");
    setReadyChapters(new Set());
    setBatchChars({});
    setRunningBatches(new Set());
    setData(null);
    setIsFresh(false);

    try {
      const result = await generateIndustryData();
      if (result.data) {
        // 共享数据 / 今日已就绪 → 同步返回，直接展示，不走 SSE
        setData(result.data);
        setIsFresh(false);
        setChargeMsg(result.message || "");
        clearGeneratingState();
        setGenerating(false);
        return;
      }
      if (result.status === "generating") {
        // 异步生成中 → 进入 SSE 流式模式（effect 会自动订阅）
        setGenerating(true);
        saveGeneratingState();
        setChargeMsg(result.message || "已开始生成今日行业数据");
        return;
      }
      if (result.message) setChargeMsg(result.message);
    } catch (e: any) {
      setError(String(e?.message ?? e));
      setGenerating(false);
      clearGeneratingState();
    } finally {
      setSubmitting(false);
    }
  };

  // 单章节（标签页）重新分析：只重产出当前章节，同批其他章节保留原数据。
  // 触发后保持主视图展示，SSE complete 后拉取最新数据刷新该章节内容。
  const handleRegenChapter = async (chapter: string) => {
    if (submitting || generating || regenRef.current) return;
    setRegenError("");
    setStreamError("");
    // 清空当前章节内容展示（切换为进度占位），生成完全成功后再显示新内容
    setRegenChars(0);
    regenRef.current = chapter;
    setRegenChapter(chapter);
    try {
      const res = await regenerateIndustryChapter(chapter);
      if (res.status === "generating") {
        // 提示用中文标签（CHAPTERS.label），不直接透出后端 message 中的英文章节 id
        const chLabel = VISIBLE_CHAPTERS.find((c) => c.id === chapter)?.label ?? chapter;
        setChargeMsg(`正在重新分析「${chLabel}」章节，请稍候`);
        return;
      }
      // 同步返回（理论不发生）：直接刷新数据并结束状态
      setRegenError(res.message || "重新分析失败，请稍后重试");
      setRegenChapter(null);
      regenRef.current = null;
    } catch (e: any) {
      const msg = String(e?.message ?? e);
      // 另一页面/会话已在生成同一行业时，后端会以「正在生成中」拒绝本次点击；
      // 此时保持订阅等待完成信号而非报错中断，完成后 SSE/轮询会把最新数据刷进本页面。
      if (msg.includes("正在生成") || msg.includes("生成中")) {
        const chLabel = VISIBLE_CHAPTERS.find((c) => c.id === chapter)?.label ?? chapter;
        setChargeMsg(`正在重新分析「${chLabel}」章节，请稍候`);
        return;
      }
      setRegenError(msg);
      setRegenChapter(null);
      regenRef.current = null;
    }
  };

  // 单页长滚动：章节纵向排布，左侧目录吸顶跟随（生成中的进度页仍为独立瞬态视图）
  const { containerRef, register, activeIndex, scrollTo } = useSectionScroll(VISIBLE_CHAPTERS.length, {
    offset: 96,
    ready: !!data,
  });

  // ===== 生成中：实时进度面板 + 已就绪章节渐进展示 =====
  if (generating) {
    const completedBatches = INDUSTRY_BATCHES.filter(
      (b) => readyChapters.size > 0 &&
        b.chapters.every((ch) => readyChapters.has(ch))
    ).length;
    const progressPct = Math.round((completedBatches / INDUSTRY_BATCHES.length) * 100);
    // 多线程并发模式：后端受限并发，多个批次可同时生成。并集 = 完成 + 生成中
    const activeBatches = INDUSTRY_BATCHES.filter(
      (b) => runningBatches.has(b.index)
    );
    const activeTotalChars = activeBatches.reduce(
      (sum, b) => sum + (batchChars[b.index] ?? 0), 0
    );

    const activeChapterConfig = VISIBLE_CHAPTERS.find((c) => c.id === activeChapter) ?? VISIBLE_CHAPTERS[0];
    const chapterReady = readyChapters.has(activeChapterConfig.id);

    return (
      <div className="h-full flex overflow-hidden">
        {/* 章节副导航（左栏）：生成进度 + 章节列表 */}
        <ChapterSideNav
          activeId={activeChapterConfig.id}
          onSelect={setActiveChapter}
          readySet={readyChapters}
          header={
            <>
              <div className="rounded-xl border border-indigo-500/30 bg-indigo-500/5 p-2.5 space-y-2">
                <div className="flex items-center gap-2">
                  <Layers size={12} className="text-indigo-400 animate-pulse" />
                  <span className="text-[11.5px] font-medium text-indigo-400">批量生成中...</span>
                </div>
                <div className="h-1 bg-muted rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-indigo-500 transition-all duration-300"
                    style={{ width: `${progressPct}%` }}
                  />
                </div>
                <div className="text-[10.5px] text-muted-foreground text-center">
                  {completedBatches}/{INDUSTRY_BATCHES.length} 批 · 已接收 {activeTotalChars.toLocaleString()} 字
                </div>
              </div>
              <div className="text-[10.5px] text-muted-foreground text-center mt-1">
                {readyChapters.size}/{VISIBLE_CHAPTERS.length} 已生成
              </div>
            </>
          }
        />

        {/* 右栏：生成进度面板 + 当前章节正文 */}
        <div className="max-w-5xl w-full mx-auto min-w-0 overflow-y-auto px-6 py-6">
          {/* 进度面板 */}
          <div className="bg-card border border-border rounded-2xl p-6 shadow-card mb-6">
            <div className="flex items-center gap-3 mb-4">
              <div className="relative w-12 h-12 shrink-0">
                <div className="absolute inset-0 rounded-full border-4 border-muted/20" />
                <div
                  className="absolute inset-0 rounded-full border-4 border-transparent border-t-indigo-500 border-r-purple-500 animate-spin"
                  style={{ animationDuration: "1.5s" }}
                />
                <Sparkles className="absolute inset-0 m-auto text-indigo-400" size={16} />
              </div>
              <div className="min-w-0 flex-1">
                <p className="text-sm font-semibold text-foreground">
                  {activeBatches.length > 0
                    ? `并发生成 ${activeBatches.length} 个批次`
                    : "正在准备生成…"}
                </p>
                <p className="text-xs text-muted-foreground">
                  {activeBatches.length > 0
                    ? `当前并发生成 ${activeBatches.length} 批 · 已接收 ${activeTotalChars.toLocaleString()} 字`
                    : prepareWaitSecs >= 60
                      ? `已等待 ${prepareWaitSecs} 秒仍未收到生成进度，任务可能已中断，请点击「重新生成」重试`
                      : "数据引擎并行分析中，全程无超时，请耐心等待"}
                </p>
              </div>
              <span className="text-xs tabular-nums text-muted-foreground shrink-0">
                {completedBatches}/{INDUSTRY_BATCHES.length} 批完成
              </span>
            </div>

            {/* 进度条 */}
            <div className="w-full h-1.5 rounded-full bg-muted/30 overflow-hidden mb-4">
              <div
                className="h-full rounded-full bg-gradient-to-r from-indigo-500 to-purple-500 transition-all duration-500 ease-out"
                style={{ width: `${progressPct}%` }}
              />
            </div>

            {/* 批次清单 */}
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {INDUSTRY_BATCHES.map((b) => {
                const isDone = b.chapters.every((ch) => readyChapters.has(ch));
                const isRunning = runningBatches.has(b.index);
                const chars = batchChars[b.index] ?? 0;
                return (
                  <div
                    key={b.index}
                    className={`flex items-center gap-2.5 p-2.5 rounded-xl border text-xs ${
                      isDone
                        ? "border-emerald-500/30 bg-emerald-500/5"
                        : isRunning
                        ? "border-indigo-500/40 bg-indigo-500/5"
                        : "border-border bg-muted/20"
                    }`}
                  >
                    {isDone ? (
                      <CheckCircle2 size={15} className="text-emerald-400 shrink-0" />
                    ) : isRunning ? (
                      <Loader2 size={15} className="text-indigo-400 shrink-0 animate-spin" />
                    ) : (
                      <div className="w-[15px] h-[15px] rounded-full border border-muted-foreground/30 shrink-0" />
                    )}
                    <div className="min-w-0 flex-1">
                      <p className={`truncate ${
                        isDone ? "text-muted-foreground line-through"
                        : isRunning ? "text-foreground font-medium"
                        : "text-muted-foreground/60"
                      }`}>
                        {b.name}
                      </p>
                    </div>
                    {isRunning && chars > 0 && (
                      <span className="tabular-nums text-[11.5px] text-muted-foreground shrink-0">
                        {chars.toLocaleString()} 字
                      </span>
                    )}
                  </div>
                );
              })}
            </div>

            {streamError && (
              <div className="mt-4 p-3 rounded-xl bg-red-500/10 border border-red-500/30 text-red-400 text-xs flex items-center gap-2">
                <AlertCircle size={14} /> {streamError}
              </div>
            )}
            {chargeMsg && !streamError && (
              <p className="mt-3 text-[12.5px] text-muted-foreground">{chargeMsg}</p>
            )}
          </div>

          {/* 当前章节正文（章节切换见左侧副导航，仅已就绪章节可点击） */}
          {readyChapters.size > 0 && data ? (
            <>
              {chapterReady ? (
                regenChapter === activeChapter ? (
                  // 章节重算中：原内容清空为进度占位，生成完全成功后自动展示新内容
                  <RegenProgressPanel
                    chapterLabel={activeChapterConfig.label}
                    charCount={regenChars}
                  />
                ) : (
                  <ChapterContent chapter={activeChapterConfig} data={data} typewriter={isFresh} />
                )
              ) : (
                <div className="flex flex-col items-center justify-center py-16 text-center">
                  <Loader2 className="text-indigo-400 animate-spin mb-3" size={24} />
                  <p className="text-sm text-muted-foreground">该章节正在生成中，请稍候…</p>
                </div>
              )}
            </>
          ) : (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <p className="text-sm text-muted-foreground">
                正在分析行业数据，首批章节即将呈现…
              </p>
            </div>
          )}
        </div>
      </div>
    );
  }

  // 加载中
  if (loading) {
    return (
      <div className="flex items-center justify-center h-full">
        <Loader2 className="animate-spin text-indigo-400" size={32} />
        <span className="ml-3 text-muted-foreground text-sm">加载中…</span>
      </div>
    );
  }

  // 错误
  if (error && !binding) {
    return (
      <div className="flex flex-col items-center justify-center h-full px-6">
        <AlertCircle className="text-red-400 mb-3" size={32} />
        <p className="text-sm text-foreground mb-3">{error}</p>
        <button onClick={loadInitial} className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-muted text-foreground text-sm hover:bg-muted/70">
          <RefreshCw size={14} /> 重试
        </button>
      </div>
    );
  }

  // 未绑定行业 → 整页提示联系客服协助设置
  if (!binding) {
    return <IndustryBindingView isDark={isDark} />;
  }

  // 已生成章节集合：供目录显示状态圆点与「x/12 已生成」进度
  const generatedChapters = new Set(
    data ? VISIBLE_CHAPTERS.filter((c) => hasChapterText(c, data)).map((c) => c.id) : []
  );

  return (
    <>
    <div ref={containerRef} className="dnx-scroll-root h-full overflow-y-auto">
      <div className="max-w-7xl w-full mx-auto min-w-0 px-6 py-6 pb-24">
        {/* 窄屏：吸顶横向章节条 */}
        {data && (
          <div className="dnx-mobile-nav lg:hidden">
            <div className="dnx-mobile-nav-track">
              {VISIBLE_CHAPTERS.map((c, i) => (
                <button
                  key={c.id}
                  onClick={() => scrollTo(i)}
                  className={`dnx-mobile-nav-chip ${activeIndex === i ? "is-active" : ""}`}
                >
                  <span className="dnx-nav-dot" />
                  {c.label}
                </button>
              ))}
            </div>
          </div>
        )}
        {/* 头部：行业信息 + 生成按钮 */}
        <div className="flex items-center justify-between mb-6">
          <div>
            <div className="flex items-center gap-2 mb-1">
              <h2 className="text-lg font-bold text-foreground">{binding.industryName}</h2>
              {binding.subIndustry && (
                <span className="text-sm text-muted-foreground/80 ml-1">
                  · 细分：{binding.subIndustry}
                </span>
              )}
              <span className="px-2 py-0.5 rounded-full text-[11.5px] bg-indigo-500/15 text-indigo-400 border border-indigo-500/20">
                已绑定
              </span>
              <button
                onClick={() => setContactDialogOpen(true)}
                className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[12.5px] bg-teal-500/15 text-teal-400 border border-teal-500/25 hover:bg-teal-500/25 hover:text-teal-300 transition-all"
                title="行业与细分行业由平台统一维护，变更请点击联系客服"
              >
                <Tag size={11} /> 设置/修改行业
              </button>
            </div>
            <p className="text-xs text-muted-foreground">
              {data ? `数据日期：${data.dataDate} · 生成时间：${formatDateTime(data.generatedAt)}` : "暂无数据，点击右侧按钮生成今日行业数据"}
            </p>
          </div>
          {/* 生成按钮：有数据时生成操作已收敛到左栏副导航，此处仅在无数据引导时展示 */}
          {!data && (
            <button
              onClick={() => setConfirmRefreshOpen(true)}
              disabled={submitting || !!regenChapter}
              className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-gradient-to-r from-indigo-600 to-purple-600 text-white text-sm font-semibold disabled:opacity-50 hover:shadow-lg hover:shadow-indigo-500/25 transition-all"
            >
              {submitting ? <Loader2 size={16} className="animate-spin" /> : <Sparkles size={16} />}
              {submitting ? "生成中…" : "生成今日行业数据"}
            </button>
          )}
        </div>

        {/* 计费提示 */}
        {chargeMsg && (
          <div className="mb-4 p-3 rounded-xl bg-indigo-500/10 border border-indigo-500/30 text-indigo-300 text-sm flex items-center gap-2">
            <CheckCircle2 size={16} /> {chargeMsg}
          </div>
        )}
        {(error || streamError || regenError) && (
          <div className="mb-4 p-3 rounded-xl bg-red-500/10 border border-red-500/30 text-red-400 text-sm flex items-center gap-2">
            <AlertCircle size={16} className="shrink-0" />
            <span className="flex-1">
              {regenError ? `重新分析失败：${regenError}` : streamError || error}
            </span>
            {error && !streamError && (
              <button
                onClick={loadInitial}
                className="shrink-0 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-red-500/15 border border-red-500/30 text-red-300 text-xs hover:bg-red-500/25 transition-colors"
              >
                <RefreshCw size={13} /> 重试
              </button>
            )}
          </div>
        )}

        {/* 空状态：行业榜单数据尚未采集（采集驱动，平台自动获取） */}
        {!data && !generating && needCollect && (
          <div className="flex flex-col items-center justify-center py-16 text-center">
            <div className="inline-flex items-center justify-center w-16 h-16 rounded-2xl bg-gradient-to-br from-teal-500/10 to-emerald-500/10 mb-4">
              <Database className="text-teal-400/70" size={32} />
            </div>
            <h3 className="text-base font-semibold text-foreground mb-2">行业榜单数据尚未采集</h3>
            <p className="text-sm text-muted-foreground max-w-lg mb-5 leading-relaxed">
              行业数据分析基于平台自动采集的真实行业榜单（品牌榜 / 店铺榜 / 商品榜）生成。
              当前采集流程尚未包含行业榜单页面，待平台采集服务覆盖后即可生成分析报告。
            </p>
            <div className="flex flex-col gap-2.5 w-full max-w-sm mb-6">
              {[
                "店铺经营数据已通过商家后台扫码自动采集入库，无需操作",
                "行业榜单页面由平台采集服务统一获取，将随服务升级逐步覆盖",
                "数据就绪后点击下方按钮刷新并生成今日行业数据",
              ].map((step, i) => (
                <div key={i} className="flex items-start gap-3 rounded-xl bg-card border border-border p-3 text-left">
                  <span className="inline-flex items-center justify-center w-6 h-6 shrink-0 rounded-full bg-teal-500/15 text-teal-400 text-xs font-bold">
                    {i + 1}
                  </span>
                  <span className="text-sm text-foreground/90">{step}</span>
                </div>
              ))}
            </div>
            <button
              onClick={loadInitial}
              className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-gradient-to-r from-teal-600 to-emerald-600 text-white text-sm font-semibold hover:shadow-lg hover:shadow-teal-500/25 transition-all"
            >
              <RefreshCw size={16} /> 刷新
            </button>
          </div>
        )}

        {/* 空状态：常规生成引导 */}
        {!data && !generating && !needCollect && (
          <div className="flex flex-col items-center justify-center py-20 text-center">
            <div className="inline-flex items-center justify-center w-16 h-16 rounded-2xl bg-gradient-to-br from-indigo-500/10 to-purple-500/10 mb-4">
              <Sparkles className="text-indigo-400/60" size={32} />
            </div>
            <h3 className="text-base font-semibold text-foreground mb-2">需获取最新行业数据</h3>
            <p className="text-sm text-muted-foreground max-w-md">
              点击右上角按钮生成今日行业分析报告，涵盖历史走势、选品建议、竞品分析、政策合规等十一大维度。
            </p>
          </div>
        )}

        {/* 数据展示：左侧目录 + 全部章节连续长滚动 */}
        {data && (
          <div className="lg:flex lg:gap-8">
            {/* 桌面：左侧目录吸顶 */}
            <aside className="hidden lg:block w-52 flex-shrink-0">
              <div className="dnx-section-nav pt-4">
                <div className="mb-1 px-1.5 text-xs font-bold text-foreground">行业章节</div>
                <div className="mb-3 px-1.5 text-[10.5px] text-muted-foreground">
                  {generatedChapters.size}/{VISIBLE_CHAPTERS.length} 已生成
                </div>
                <nav className="space-y-1">
                  {VISIBLE_CHAPTERS.map((c, i) => {
                    const CIcon = c.icon;
                    const isGenerated = generatedChapters.has(c.id);
                    const isRegening = regenChapter === c.id;
                    return (
                      <button
                        key={c.id}
                        onClick={() => scrollTo(i)}
                        className={`dnx-nav-item ${activeIndex === i ? "is-active" : ""}`}
                      >
                        <span className="dnx-nav-dot" />
                        <span className="dnx-nav-index">{String(i + 1).padStart(2, "0")}</span>
                        <CIcon size={12} className="flex-shrink-0 opacity-70" />
                        <span className="dnx-nav-label">{c.label}</span>
                        {isRegening ? (
                          <Loader2 size={10} className="animate-spin text-primary" />
                        ) : isGenerated ? (
                          <span className="dnx-nav-state bg-emerald-400" />
                        ) : null}
                      </button>
                    );
                  })}
                </nav>
              </div>
            </aside>

            {/* 章节流 */}
            <div className="min-w-0 flex-1">
              {data.metricsJson && (
                <div className="grid grid-cols-2 md:grid-cols-4 gap-3 mb-8">
                  {renderMetrics(data.metricsJson)}
                </div>
              )}
              {VISIBLE_CHAPTERS.map((c, i) => {
                const CIcon = c.icon;
                const hasText = hasChapterText(c, data);
                const isRegening = regenChapter === c.id;
                return (
                  <section key={c.id} ref={register(i)} className="dnx-reveal scroll-mt-24 pb-10 lg:pb-14">
                    <div className="mb-3 flex items-center gap-2 text-muted-foreground">
                      <span className="font-mono text-[10.5px]">{String(i + 1).padStart(2, "0")}</span>
                      <CIcon size={14} className="text-primary" />
                      <h3 className="text-sm font-bold text-foreground">{c.label}</h3>
                      <span className="h-px flex-1 bg-border" />
                      <span className="text-[10.5px] uppercase tracking-wider">{c.labelEn}</span>
                      {isRegening ? (
                        <span className="text-[10.5px] text-primary">重新分析中</span>
                      ) : hasText ? (
                        <span className="text-[10.5px] text-emerald-400">已生成</span>
                      ) : (
                        <span className="text-[10.5px] text-muted-foreground">未生成</span>
                      )}
                    </div>
                    {isRegening ? (
                      <RegenProgressPanel chapterLabel={c.label} charCount={regenChars} />
                    ) : hasText ? (
                      <ChapterContent chapter={c} data={data} typewriter={isFresh} />
                    ) : (
                      <div className="text-center py-12 text-muted-foreground text-sm bg-card border border-border rounded-2xl">
                        该章节暂无数据
                      </div>
                    )}
                  </section>
                );
              })}
            </div>
          </div>
        )}
      </div>
    </div>

    {/* 联系客服弹窗：行业/细分行业变更由客服维护 */}
    <ContactSupportDialog
      open={contactDialogOpen}
      onClose={() => setContactDialogOpen(false)}
      isDark={isDark}
    />

    {/* 刷新今日数据二次确认 */}
    <ConfirmReloadDialog
      open={confirmRefreshOpen}
      onClose={() => setConfirmRefreshOpen(false)}
      onConfirm={handleGenerate}
      isDark={isDark}
    />
    </>
  );
}

function renderMetrics(metrics: Record<string, unknown>) {
  const items: { label: string; value: string; hint?: string }[] = [];
  const m = metrics as any;
  if (m.heat_index) items.push({ label: "行业热度", value: String(m.heat_index), hint: m.heat_trend });
  if (m.avg_order_value) items.push({ label: "平均客单价", value: `¥${m.avg_order_value}` });
  if (m.yoy_growth) items.push({ label: "同比增长", value: m.yoy_growth });
  if (m.mom_growth) items.push({ label: "环比增长", value: m.mom_growth });
  if (m.competitor_count) items.push({ label: "竞品数量", value: String(m.competitor_count) });
  if (m.seasonal_index) items.push({ label: "季节指数", value: String(m.seasonal_index) });

  return items.slice(0, 4).map((item, i) => (
    <div key={i} className="bg-card border border-border rounded-2xl p-4 shadow-card">
      <p className="text-xs text-muted-foreground mb-1">{item.label}</p>
      <p className="text-xl font-bold text-foreground">{item.value}</p>
      {item.hint && <p className="text-[11.5px] text-muted-foreground mt-0.5">{item.hint}</p>}
    </div>
  ));
}
