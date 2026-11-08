/**
 * 管理端透传 handler（批次 4）
 *
 *  - admin_login(username, password) → POST {base}/api/auth/login
 *  - admin_logout()                  → 清空本地 SQLite config 中 token
 *  - admin_session()                 → 读取本地 config，返回会话快照
 *  - admin_balance()                 → GET  {base}/api/auth/me/balance
 *  - admin_get_server_url() / admin_set_server_url(url) → 服务器地址管理
 *
 * Token 持久化在 SQLite config 表（与 Windows 客户端一致），随后端进程共享。
 * 注意：Web 端没有"用户隔离"——多个浏览器共享同一台后端的同一份 token，
 *       与 Windows 单机客户端语义保持一致即可。
 */
import type { HandlerMap } from "../routes/cmd.js";
import { getConfig, setConfig } from "../lib/db.js";

const DEFAULT_ADMIN_SERVER_URL = "http://124.223.90.124:8081";

interface ApiEnvelope<T> {
  code: number;
  msg?: string;
  data?: T;
}

interface AdminUser {
  id: number;
  username: string;
  display_name?: string;
  role?: string;
  status?: number;
  owner_admin_id?: number | null;
}

interface LoginResp {
  token: string;
  user: AdminUser;
}

interface BalanceResp {
  balance: number;
  [k: string]: any;
}

function readAdminBase(): string {
  const v = getConfig("admin_server_url");
  if (v && v.trim()) return v.trim().replace(/\/+$/, "");
  return DEFAULT_ADMIN_SERVER_URL;
}

function readAdminToken(): { token: string; uid: string } {
  const token = (getConfig("admin_token") || "").trim();
  const uid = (getConfig("admin_user_id") || "").trim();
  return { token, uid };
}

async function fetchJson<T>(
  url: string,
  init: RequestInit,
  errPrefix: string
): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(url, init);
  } catch (e: any) {
    throw `${errPrefix}: ${e?.message || e}`;
  }
  let env: ApiEnvelope<T>;
  try {
    env = (await resp.json()) as ApiEnvelope<T>;
  } catch (e: any) {
    throw `解析响应失败 (HTTP ${resp.status}): ${e?.message || e}`;
  }
  if (env.code !== 0) {
    throw env.msg && env.msg.trim()
      ? env.msg
      : `${errPrefix} code=${env.code}`;
  }
  if (env.data === undefined || env.data === null) {
    throw `${errPrefix}：响应缺少 data`;
  }
  return env.data;
}

export const handlers: HandlerMap = {
  /** 商家登录 */
  admin_login: async (args) => {
    const username = String(args?.username || "").trim();
    const password = String(args?.password || "");
    if (!username || !password) throw "用户名或密码不能为空";
    const base = readAdminBase();
    const data = await fetchJson<LoginResp>(
      `${base}/api/auth/login`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username, password }),
      },
      "连接管理端失败"
    );
    if (data.user?.role !== "merchant") {
      throw "该账号不是商家账号，请联系管理员";
    }
    // 持久化
    setConfig("admin_token", data.token);
    setConfig("admin_user_id", String(data.user.id));
    setConfig("admin_username", data.user.username || "");
    if (data.user.display_name) {
      setConfig("admin_display_name", data.user.display_name);
    }
    return data;
  },

  /** 退出登录：清空 token */
  admin_logout: async () => {
    setConfig("admin_token", "");
    setConfig("admin_user_id", "");
    return null;
  },

  /** 当前会话快照 */
  admin_session: async () => {
    const token = (getConfig("admin_token") || "").trim();
    const uid = (getConfig("admin_user_id") || "").trim();
    const username = getConfig("admin_username") || "";
    const display_name = getConfig("admin_display_name") || "";
    return {
      logged_in: !!token && !!uid,
      username,
      display_name,
      user_id: uid,
      server_url: readAdminBase(),
    };
  },

  /** 查询余额 */
  admin_balance: async () => {
    const { token } = readAdminToken();
    if (!token) throw "未登录";
    const base = readAdminBase();
    const data = await fetchJson<BalanceResp>(
      `${base}/api/auth/me/balance`,
      {
        method: "GET",
        headers: { Authorization: `Bearer ${token}` },
      },
      "查询余额失败"
    );
    return data.balance;
  },

  /** 获取当前管理端 URL */
  admin_get_server_url: async () => readAdminBase(),

  /** 设置管理端 URL（管理员配置项） */
  admin_set_server_url: async (args) => {
    const url = String(args?.url || "").trim();
    if (!url) throw "URL 不能为空";
    if (!/^https?:\/\//i.test(url)) throw "URL 必须以 http:// 或 https:// 开头";
    setConfig("admin_server_url", url.replace(/\/+$/, ""));
    return null;
  },
};
