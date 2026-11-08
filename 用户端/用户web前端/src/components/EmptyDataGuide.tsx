/**
 * 空数据引导组件
 *
 * 当页面没有运营数据时，展示引导用户获取数据的空状态。
 * 2026-10-01 起数据获取统一为桌面客户端采集（网页端扫码采集已下线）：
 * 引导用户下载安装 Windows 桌面客户端，登录京东后一键采集，
 * 采集结果自动同步到平台，完成后数据自动展示在本页面。
 */

import { useEffect, useState } from "react";
import { Download, RefreshCw, Loader2 } from "lucide-react";
import { fetchClientVersion } from "../lib/client-api";

interface EmptyDataGuideProps {
  isDark?: boolean;
  /** 主标题 */
  title?: string;
  /** 副标题/说明文字 */
  description?: string;
  /** 兼容保留：网页端采集下线后不再跳转，调用方可保留传入（组件内不再使用） */
  onNavigate?: (page: string) => void;
  /** 点击刷新按钮的回调 */
  onReload?: () => void;
}

const EmptyDataGuide = ({
  isDark = false,
  title = "暂无运营数据",
  description = "数据由系统自动采集。请下载并安装 Windows 桌面客户端，登录京东商家后台后一键采集，采集结果自动同步到平台后，数据将展示在本页面。",
  onReload,
}: EmptyDataGuideProps) => {
  const [downloadUrl, setDownloadUrl] = useState<string>("");
  const [clientVer, setClientVer] = useState<string>("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let stopped = false;
    (async () => {
      try {
        const v = await fetchClientVersion();
        if (stopped) return;
        setClientVer(v?.version || "");
        setDownloadUrl(v?.downloadUrl || "");
      } catch {
        // 拉取失败：隐藏下载按钮，避免死链
      } finally {
        if (!stopped) setLoading(false);
      }
    })();
    return () => {
      stopped = true;
    };
  }, []);

  const cardCls = `rounded-2xl border p-8 text-center ${isDark ? "bg-slate-900/60 border-slate-800" : "bg-white border-slate-200"}`;
  const iconBoxCls = `w-20 h-20 rounded-2xl flex items-center justify-center mx-auto mb-5 ${isDark ? "bg-slate-800" : "bg-slate-100"}`;
  const titleCls = `text-base font-bold mb-2 ${isDark ? "text-white" : "text-slate-900"}`;
  const descCls = `text-xs leading-relaxed mb-5 ${isDark ? "text-slate-400" : "text-slate-500"}`;
  const footCls = `text-center text-[11.5px] mt-4 ${isDark ? "text-slate-600" : "text-slate-400"}`;

  return (
    <div className={`h-full flex items-center justify-center ${isDark ? "bg-slate-950" : "bg-slate-50"}`}>
      <div className="max-w-md w-full mx-auto p-8">
        <div className={cardCls}>
          <div className={iconBoxCls}>
            <Download size={36} className={isDark ? "text-indigo-400" : "text-indigo-500"} />
          </div>
          <h3 className={titleCls}>{title}</h3>
          <p className={descCls}>{description}</p>

          {downloadUrl ? (
            <a
              href={downloadUrl}
              className="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl gradient-primary text-primary-foreground text-sm font-semibold hover:opacity-90 transition-all shadow-md mb-2"
            >
              <Download size={15} />
              下载桌面客户端{clientVer ? ` ${clientVer}` : ""}
            </a>
          ) : loading ? (
            <div className="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-muted text-muted-foreground text-sm font-semibold mb-2">
              <Loader2 size={15} className="animate-spin" />
              获取下载地址中...
            </div>
          ) : null}

          {onReload && (
            <button
              onClick={onReload}
              className={`w-full flex items-center justify-center gap-1.5 px-4 py-2 rounded-xl text-xs font-medium transition-colors ${isDark ? "bg-slate-800 text-slate-400 hover:bg-slate-700 hover:text-slate-200" : "bg-slate-100 text-slate-500 hover:bg-slate-200"}`}
            >
              <RefreshCw size={12} />
              刷新数据
            </button>
          )}
        </div>

        <p className={footCls}>
          在客户端登录京东后一键采集，采集完成后数据自动同步展示在本页面
        </p>
      </div>
    </div>
  );
};

export default EmptyDataGuide;