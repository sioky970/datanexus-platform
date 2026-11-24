import { useEffect, useState } from "react";
import {
  Store,
  ArrowRight,
  TrendingUp,
  Newspaper,
  Activity,
  BarChart3,
  Loader2,
  AlertTriangle,
  Download,
} from "lucide-react";
import { fetchClientVersion } from "../lib/client-api";

interface WelcomePageProps {
  isDark: boolean;
  onNavigate: (page: string) => void;
}

/**
 * 新用户欢迎页：当店铺尚未采集任何数据时作为默认落地页展示。
 * 2026-10-01 起网页端采集下线（采集统一由桌面客户端完成），本页主推
 * 「下载桌面客户端 → 在客户端采集 → 返回网页查看分析」：
 *   - 顶部：客户端下载提示框（醒目卡片 + 下载按钮，下载地址来自平台 /api/app/client-version）
 *   - 上手三步：下载安装 → 客户端登录京东一键采集 → 返回网页查看分析
 * 采集入库后由 Index.tsx 接管（隐藏欢迎页 → 显示业务页面）。
 */
const WelcomePage = ({ isDark, onNavigate }: WelcomePageProps) => {
  const d = isDark;

  // 桌面客户端版本/下载信息（平台免鉴权接口）
  const [clientVer, setClientVer] = useState<string>("");
  const [downloadUrl, setDownloadUrl] = useState<string>("");
  const [verLoading, setVerLoading] = useState(true);

  useEffect(() => {
    let stopped = false;
    const load = async () => {
      try {
        const v = await fetchClientVersion();
        if (stopped) return;
        setClientVer(v?.version || "");
        setDownloadUrl(v?.downloadUrl || "");
      } catch {
        if (!stopped) setDownloadUrl(""); // 拉取失败：隐藏下载按钮，避免死链
      } finally {
        if (!stopped) setVerLoading(false);
      }
    };
    void load();
    return () => {
      stopped = true;
    };
  }, []);

  const steps = [
    {
      icon: Download,
      title: "下载安装桌面客户端",
      desc: "采集已迁移到桌面客户端（Windows）。点击上方按钮下载安装，约 200MB。",
    },
    {
      icon: Store,
      title: "客户端登录京东并一键采集",
      desc: "在客户端登录京东商家后台、设置行业与细分行业，点击「一键采集」自动采集经营数据。",
    },
    {
      icon: TrendingUp,
      title: "返回平台查看 AI 分析",
      desc: "采集入库后按需一键生成行业数据、市场指数、关键词分析等经营洞察。",
    },
  ];
  const features = [
    { icon: BarChart3, title: "AI 报表分析", desc: "自动采集经营数据，AI 生成分析报告" },
    { icon: Newspaper, title: "行业数据", desc: "行业大盘与竞品分析" },
    { icon: TrendingUp, title: "市场指数", desc: "市场趋势与热词洞察" },
    { icon: Activity, title: "京东流量", desc: "流量结构与转化分析" },
  ];

  return (
    <div className={`h-full overflow-auto ${d ? "bg-slate-950" : "bg-slate-50"}`}>
      <div className="p-6 sm:p-10 max-w-4xl mx-auto">
        {/* 品牌与欢迎 */}
        <div className="text-center pt-6 pb-8">
          <h1 className={`text-2xl sm:text-3xl font-bold ${d ? "text-white" : "text-slate-900"}`}>欢迎使用京策云图</h1>
          <p className={`text-sm mt-2 ${d ? "text-slate-400" : "text-slate-500"}`}>面向京东电商商家的 AI 赋能平台</p>
        </div>

        {/* 客户端下载提示框（醒目） */}
        <div
          className={`mb-8 rounded-2xl border-2 border-indigo-500/40 bg-gradient-to-br p-6 sm:p-7 ${
            d
              ? "from-indigo-950/60 via-slate-900/60 to-purple-950/50 text-white"
              : "from-indigo-50 via-white to-purple-50 text-slate-900"
          }`}
        >
          <div className="flex items-start gap-4">
            <div
              className={`w-12 h-12 rounded-2xl flex items-center justify-center shrink-0 ${
                d ? "bg-indigo-500/20" : "bg-indigo-500/10"
              }`}
            >
              <Download size={24} className="text-indigo-400" />
            </div>
            <div className="min-w-0 flex-1">
              <h2 className="text-base font-bold">数据采集已迁移至桌面客户端</h2>
              <p className={`mt-1.5 text-xs leading-relaxed ${d ? "text-slate-300" : "text-slate-600"}`}>
                网页端扫码采集已下线。请下载并安装 Windows 桌面客户端，登录京东商家后台后
                <span className="font-semibold">一键采集</span>经营数据，采集结果自动同步到平台，
                随后即可在网页端查看行业数据、市场指数等分析。
              </p>
              <div className="mt-4 flex flex-wrap items-center gap-3">
                {downloadUrl ? (
                  <a
                    href={downloadUrl}
                    className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-indigo-500 text-white text-sm font-semibold hover:bg-indigo-600 transition-colors shadow-lg shadow-indigo-500/25"
                  >
                    <Download size={15} />
                    下载桌面客户端{clientVer ? ` ${clientVer}` : ""}
                  </a>
                ) : verLoading ? (
                  <span className={`inline-flex items-center gap-2 px-5 py-2.5 rounded-xl text-sm font-semibold ${d ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-500"}`}>
                    <Loader2 size={15} className="animate-spin" />
                    获取下载地址中...
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-red-500/10 text-red-400 text-xs">
                    <AlertTriangle size={13} />
                    暂无法获取下载地址，请稍后重试
                  </span>
                )}
                <span className={`text-[11.5px] ${d ? "text-slate-400" : "text-slate-500"}`}>
                  Windows 客户端 · 离线安装 · 采集引擎随包内置
                </span>
              </div>
            </div>
          </div>
        </div>

        {/* 上手三步 */}
        <div className="grid sm:grid-cols-3 gap-4 mb-8">
          {steps.map((s, i) => (
            <div key={s.title} className={`rounded-2xl border p-5 ${d ? "border-slate-800 bg-slate-900/60" : "border-slate-200 bg-white"}`}>
              <div className="flex items-center gap-2 mb-3">
                <span className={`w-8 h-8 rounded-xl flex items-center justify-center ${d ? "bg-slate-800" : "bg-slate-100"}`}>
                  <s.icon size={16} className="text-indigo-400" />
                </span>
                <span className={`text-xs font-bold ${d ? "text-slate-500" : "text-slate-400"}`}>第 {i + 1} 步</span>
              </div>
              <h3 className={`text-sm font-semibold mb-2 ${d ? "text-white" : "text-slate-900"}`}>{s.title}</h3>
              <p className={`text-xs leading-relaxed ${d ? "text-slate-400" : "text-slate-500"}`}>{s.desc}</p>
            </div>
          ))}
        </div>

        {/* 行动按钮 */}
        <div className="flex flex-col sm:flex-row items-center justify-center gap-3 mb-10">
          {downloadUrl ? (
            <a
              href={downloadUrl}
              className="w-full sm:w-auto flex items-center justify-center gap-2 px-6 py-3 rounded-xl bg-indigo-500 text-white text-sm font-semibold hover:bg-indigo-600 transition-colors shadow-lg shadow-indigo-500/25"
            >
              <Download size={16} /> 下载桌面客户端
            </a>
          ) : (
            <button
              disabled
              className="w-full sm:w-auto flex items-center justify-center gap-2 px-6 py-3 rounded-xl bg-indigo-500/60 text-white text-sm font-semibold cursor-not-allowed"
            >
              <Loader2 size={16} className="animate-spin" /> 获取下载地址中...
            </button>
          )}
          <button
            onClick={() => onNavigate("industry-data")}
            className={`w-full sm:w-auto flex items-center justify-center gap-2 px-6 py-3 rounded-xl text-sm font-semibold transition-colors ${d ? "bg-slate-800 text-slate-200 hover:bg-slate-700" : "bg-white border border-slate-200 text-slate-700 hover:bg-slate-50"}`}
          >
            查看行业数据 <ArrowRight size={15} />
          </button>
        </div>

        {/* 平台能力一览 */}
        <div className={`rounded-2xl border p-5 ${d ? "border-slate-800 bg-slate-900/40" : "border-slate-200 bg-white"}`}>
          <p className={`text-xs font-medium mb-4 ${d ? "text-slate-500" : "text-slate-400"}`}>平台能力一览</p>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            {features.map((f) => (
              <div key={f.title} className={`rounded-xl p-3 text-center ${d ? "bg-slate-800/50" : "bg-slate-50"}`}>
                <f.icon size={18} className="mx-auto mb-2 text-indigo-400" />
                <p className={`text-xs font-semibold mb-1 ${d ? "text-white" : "text-slate-900"}`}>{f.title}</p>
                <p className={`text-[11.5px] leading-snug ${d ? "text-slate-400" : "text-slate-500"}`}>{f.desc}</p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
};

export default WelcomePage;