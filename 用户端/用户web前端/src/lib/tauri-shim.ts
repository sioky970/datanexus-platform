import { withApiPrefix } from "./build-env";
/**
 * Tauri Shim —— 让前端业务代码无感知地从 Tauri 切换到 HTTP/SSE。
 *
 * 通过 vite resolve.alias 将
 *   import { invoke } from "@tauri-apps/api/core"
 *   import { listen } from "@tauri-apps/api/event"
 * 重定向到本文件。
 *
 * 所有 invoke(cmd, args) 调用都会转发到 POST /api/cmd/<cmd>。
 * 所有 listen(topic, cb) 调用都会建立 SSE 长连接到 GET /api/events/<topic>。
 *
 * 同时在加载时注入 (window as any).__TAURI__ = {}，让前端代码中
 * `"__TAURI__" in window` 形式的环境检测在 Web 模式下也判定为真，
 * 使数据加载/事件监听等关键路径正常运行。
 */

if (typeof window !== "undefined" && !("__TAURI__" in window)) {
  // 注入伪 __TAURI__ 标记，骗过环境探测；
  // 标记本身置 isWeb 让有需要的页面区分平台。
  (window as any).__TAURI__ = { isWeb: true };
  (window as any).__TAURI_INTERNALS__ = (window as any).__TAURI_INTERNALS__ ?? {};
}

// ============================================================================
// invoke
// ============================================================================

export type InvokeArgs = Record<string, unknown> | undefined;

export interface InvokeOptions {
  headers?: Record<string, string>;
}

/**
 * 转发 Tauri 命令到后端 HTTP 接口。
 * 后端约定的返回结构：
 *   成功：{ result: any }
 *   失败：{ __error: string }   （HTTP 200 / 4xx / 5xx 都可能）
 */
export async function invoke<T = unknown>(
  cmd: string,
  args?: InvokeArgs,
  _options?: InvokeOptions
): Promise<T> {
  let res: Response;
  try {
    const token = localStorage.getItem("datanexus-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    res = await fetch(withApiPrefix(`/api/cmd/${encodeURIComponent(cmd)}`), {
      method: "POST",
      headers,
      body: JSON.stringify(args ?? {}),
      credentials: "include",
    });
  } catch (e: any) {
    throw `网络错误：${e?.message || e}`;
  }

  let data: any = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      // 非 JSON 响应
      if (!res.ok) throw text || `命令 ${cmd} 失败: HTTP ${res.status}`;
      return text as unknown as T;
    }
  }

  if (!res.ok) {
    const msg =
      (data && (data.__error || data.error || data.message)) ||
      `命令 ${cmd} 失败: HTTP ${res.status}`;
    throw msg;
  }
  if (data && typeof data === "object" && "__error" in data) {
    throw data.__error;
  }
  if (data && typeof data === "object" && "result" in data) {
    return data.result as T;
  }
  return data as T;
}

// 兼容 Tauri convertFileSrc / Channel 等少数 API（占位，避免 import 报错）
export function convertFileSrc(filePath: string): string {
  return filePath;
}

// ============================================================================
// event API（listen / emit）—— 通过 SSE 实现
// ============================================================================

export type UnlistenFn = () => void;

export interface Event<T> {
  event: string;
  windowLabel?: string;
  id: number;
  payload: T;
}

export type EventCallback<T> = (event: Event<T>) => void;

let eventIdSeq = 0;

/**
 * 监听后端通过 progress-bus 发送的事件。
 * 后端 SSE 端点：GET /api/events/:topic
 * 每条 message 的 data 是 JSON 字符串，对应 Tauri event payload。
 */
export function listen<T = unknown>(
  topic: string,
  cb: EventCallback<T>
): Promise<UnlistenFn> {
  if (typeof window === "undefined" || typeof EventSource === "undefined") {
    return Promise.resolve(() => {});
  }
  const es = new EventSource(withApiPrefix(`/api/events/${encodeURIComponent(topic)}`), {
    withCredentials: true,
  });
  const id = ++eventIdSeq;
  es.onmessage = (ev: MessageEvent) => {
    let payload: any = ev.data;
    try {
      payload = JSON.parse(ev.data);
    } catch {
      // payload 不是 JSON，按原样
    }
    try {
      cb({ event: topic, id, payload: payload as T });
    } catch {
      // ignore consumer errors
    }
  };
  es.onerror = () => {
    // 浏览器会自动重连，这里不主动关闭
  };
  return Promise.resolve(() => {
    try {
      es.close();
    } catch {
      // ignore
    }
  });
}

/** Tauri once：监听一次后取消 */
export function once<T = unknown>(
  topic: string,
  cb: EventCallback<T>
): Promise<UnlistenFn> {
  let unlistenFn: UnlistenFn | null = null;
  const wrapped: EventCallback<T> = (e) => {
    cb(e);
    if (unlistenFn) unlistenFn();
  };
  return listen<T>(topic, wrapped).then((un) => {
    unlistenFn = un;
    return un;
  });
}

/** Tauri emit：Web 端通过 POST /api/emit/:topic 转发到后端总线 */
export async function emit(topic: string, payload?: unknown): Promise<void> {
  try {
    await fetch(withApiPrefix(`/api/emit/${encodeURIComponent(topic)}`), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ payload: payload ?? null }),
      credentials: "include",
    });
  } catch {
    // 静默失败，前端 emit 一般无关紧要
  }
}

// 默认导出兼容 `import core from "@tauri-apps/api/core"`
export default { invoke, convertFileSrc };
