/**
 * 客户端（Windows 桌面端）状态相关 API 封装
 * 对接 Go 后端：
 *   - GET  /api/client/status      查询该账号是否登录过客户端（心跳识别）
 *   - GET  /api/app/client-version 拉取客户端最新版本清单（下载/更新引导用）
 */

import { apiJSON } from "./api-fetch";
import { formatDateTime } from "./date-format";

export interface ClientStatus {
  loggedIn: boolean;
  clientVersion?: string;
  platform?: string;
  lastSeen?: string | null;
}

export interface ClientVersionInfo {
  version: string;
  downloadUrl: string;
  notes?: string;
}

/**
 * 查询当前登录账号的 Windows 客户端在线状态。
 * 客户端登录后会上报心跳（client_last_seen_at），web 前端据此判断
 * 「是否已登录过客户端」以决定展示下载安装引导还是等待采集完成。
 */
export async function fetchClientStatus(): Promise<ClientStatus> {
  const data = await apiJSON<ClientStatus>("/api/client/status");
  return {
    loggedIn: !!data?.loggedIn,
    clientVersion: data?.clientVersion || "",
    platform: data?.platform || "",
    lastSeen: data?.lastSeen || null,
  };
}

/**
 * 拉取客户端最新版本清单（下载地址等），用于「下载安装/检查更新」引导按钮。
 */
export async function fetchClientVersion(): Promise<ClientVersionInfo> {
  const data = await apiJSON<ClientVersionInfo>("/api/app/client-version");
  return {
    version: data?.version || "",
    downloadUrl: data?.downloadUrl || "",
    notes: data?.notes || "",
  };
}

/** 格式化最近登录时间，展示给用户看。 */
export function formatClientLastSeen(lastSeen?: string | null): string {
  if (!lastSeen) return "";
  const d = new Date(lastSeen);
  if (isNaN(d.getTime())) return lastSeen;
  const now = new Date().getTime();
  const diffMin = Math.round((now - d.getTime()) / 60000);
  if (diffMin < 1) return "刚刚";
  if (diffMin < 60) return `${diffMin} 分钟前`;
  const diffHour = Math.round(diffMin / 60);
  if (diffHour < 24) return `${diffHour} 小时前`;
  const diffDay = Math.round(diffHour / 24);
  if (diffDay < 7) return `${diffDay} 天前`;
  return formatDateTime(d);
}

/**
 * 判断客户端是否「今日已登录」。
 * lastSeen 与本地当前时区的自然日相同即视为今日登录。
 */
export function isClientLoggedInToday(lastSeen?: string | null): boolean {
  if (!lastSeen) return false;
  const d = new Date(lastSeen);
  if (isNaN(d.getTime())) return false;
  const now = new Date();
  return (
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate()
  );
}

/**
 * 检查店铺是否已有平台自动采集入库的数据。
 * 以采集流程组汇总数据（flow_daily）为准：存在任一日期记录即视为已上传过。
 *
 * 返回三态（2026-10-18 修正）：
 *   - true  ：接口成功且存在日期记录
 *   - false ：接口成功且确实没有任何日期记录（新用户）
 *   - null  ：接口失败/未授权/网络异常 —— 「未知」，**绝不等于「无数据」**
 *
 * ⚠️ 历史缺陷：早期把 catch 也当作 false，导致真实故障（token 失效、401、
 * 后端瞬时故障）被误判成「新用户无数据」，界面被欢迎页覆盖、导航被隐藏，
 * 问题现场被掩盖、难以定位。未知态交由调用方保持不遮挡（见 Index.tsx）。
 */
export async function checkStoreDataExists(): Promise<boolean | null> {
  try {
    // 不传 shopId：服务端缺省按用户绑定店铺（primary_shop_id）查询，
    // 避免本地缓存旧口径（管理后台改绑前后不一致）导致误判「无数据」
    const data = await apiJSON<{ dates?: unknown[] }>(
      "/api/operation-data/daily-raw/dates?sourceType=flow_daily&limit=1"
    );
    const dates = data?.dates ?? [];
    return dates.length > 0;
  } catch (e) {
    // 接口异常 → 未知（不是「无数据」）；调用方据此继续轮询重试且不弹欢迎页
    console.warn("[checkStoreDataExists] 查询失败，按「未知」处理（不视为无数据）：", e);
    return null;
  }
}