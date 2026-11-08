/**
 * 浏览器开发模式 · @tauri-apps/api/core 替身
 *
 * 仅在 `npm run dev:browser`（vite --mode browserdev）下经 vite alias 生效；
 * 正式构建与 `tauri dev`（WebView 内运行）不启用 alias，走真实 Tauri IPC。
 *
 * invoke() 经 vite 代理 /__bridge/invoke 转发到 Rust 侧开发桥
 * （src-tauri/src/dev_bridge.rs），由 Tauri 原生命令分发执行 ——
 * 与打包版执行同一份命令实现，无第二份逻辑。
 */

export type InvokeArgs = Record<string, unknown> | undefined | null;

export interface InvokeOptions {
  headers?: Record<string, string>;
}

import { listen, emit } from "./event";

/** 与 Tauri invoke 语义一致：成功 resolve 结果，失败 reject（字符串/对象） */
export async function invoke<T = unknown>(
  cmd: string,
  args?: InvokeArgs,
  _options?: InvokeOptions
): Promise<T> {
  // Rust 重编译/重启窗口期，vite 代理连不上桥会返回 500（响应体非桥 JSON）。
  // 此类瞬态失败自动重试一次（2.5s 后），多数场景可无感度过重启窗口。
  const once = async (): Promise<Response> => {
    return fetch("/__bridge/invoke", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "x-datanexus-devbridge": "1",
      },
      body: JSON.stringify({ cmd, args: args ?? {} }),
    });
  };
  let res: Response;
  try {
    res = await once();
    if (!res.ok) {
      const probe = await res.text();
      const looksBridge = probe.includes('"ok"');
      if (!looksBridge) {
        await new Promise((r) => setTimeout(r, 2500));
        res = await once();
        if (!res.ok && !(await res.text()).includes('"ok"')) {
          throw `开发桥暂不可达（Rust 正在重编译或刚重启，请稍候几秒重试）`;
        }
      }
      res = new Response(probe, { status: res.status, headers: res.headers });
    }
  } catch (e: any) {
    if (typeof e === "string") throw e;
    throw `开发桥不可达（请确认 tauri dev 正在运行）: ${e?.message || e}`;
  }
  const text = await res.text();
  let data: any = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      /* 非 JSON 响应 */
    }
  }
  if (!res.ok) {
    throw (data && data.error) || `开发桥 HTTP ${res.status}`;
  }
  if (data && data.ok) {
    return data.data as T;
  }
  const msg = data?.error;
  if (typeof msg === "string") throw msg;
  if (msg !== undefined) throw JSON.stringify(msg);
  throw `命令 ${cmd} 执行失败`;
}

/** 兼容 Tauri convertFileSrc（浏览器开发模式下不做转换） */
export function convertFileSrc(filePath: string): string {
  return filePath;
}

// 注入 __TAURI__ 标记：让 UI 中 `"__TAURI__" in window` 的环境检测走「客户端」分支
// （数据加载/事件监听等关键路径得以执行，实际经开发桥落到真实 Rust 命令）
if (typeof window !== "undefined" && !("__TAURI__" in window)) {
  (window as any).__TAURI__ = {
    isWeb: false,
    core: { invoke, convertFileSrc },
    event: { listen, emit },
  };
}

export default { invoke, convertFileSrc };