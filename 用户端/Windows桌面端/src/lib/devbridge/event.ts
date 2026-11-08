/**
 * 浏览器开发模式 · @tauri-apps/api/event 替身
 *
 * listen() 通过 SSE（/__bridge/events）接收 Rust 侧转发的 Tauri 事件；
 * emit() 经 /__bridge/emit 转发回 Tauri 事件总线。
 */

export type UnlistenFn = () => void;

export interface Event<T> {
  event: string;
  id: number;
  payload: T;
}

export type EventCallback<T> = (event: Event<T>) => void;

let eventIdSeq = 0;
let es: EventSource | null = null;
const topicListeners = new Map<string, Set<EventCallback<any>>>();

function ensureEventSource(): void {
  if (es || typeof window === "undefined" || typeof EventSource === "undefined") return;
  es = new EventSource("/__bridge/events");
  es.onmessage = (ev: MessageEvent) => {
    try {
      const raw = JSON.parse(ev.data) as { event: string; payload: unknown };
      const subs = topicListeners.get(raw.event);
      if (!subs) return;
      for (const cb of Array.from(subs)) {
        try {
          cb({ event: raw.event, id: ++eventIdSeq, payload: raw.payload });
        } catch {
          /* 忽略消费者异常 */
        }
      }
    } catch {
      /* 非 JSON 帧忽略 */
    }
  };
  // onerror：EventSource 会自动重连，无需处理
}

export function listen<T = unknown>(topic: string, cb: EventCallback<T>): Promise<UnlistenFn> {
  if (typeof window === "undefined" || typeof EventSource === "undefined") {
    return Promise.resolve(() => {});
  }
  ensureEventSource();
  let subs = topicListeners.get(topic);
  if (!subs) {
    subs = new Set();
    topicListeners.set(topic, subs);
  }
  subs.add(cb as EventCallback<any>);
  return Promise.resolve(() => {
    subs!.delete(cb as EventCallback<any>);
  });
}

export function once<T = unknown>(topic: string, cb: EventCallback<T>): Promise<UnlistenFn> {
  let unlisten: UnlistenFn | null = null;
  const wrapped: EventCallback<T> = (e) => {
    cb(e);
    if (unlisten) unlisten();
  };
  return listen<T>(topic, wrapped).then((un) => {
    unlisten = un;
    return un;
  });
}

export async function emit(topic: string, payload?: unknown): Promise<void> {
  try {
    await fetch("/__bridge/emit", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "x-datanexus-devbridge": "1",
      },
      body: JSON.stringify({ event: topic, payload: payload ?? null }),
    });
  } catch {
    /* 静默失败 */
  }
}