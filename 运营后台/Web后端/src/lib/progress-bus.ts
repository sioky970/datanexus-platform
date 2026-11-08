/**
 * 进度事件总线
 *
 * 职责：
 *  - 业务模块（如 deepseek 编排）通过 publish(topic, payload) 发布事件
 *  - SSE 路由通过 subscribe(topic, fn) 订阅，把事件推给浏览器
 *
 * 设计：进程内 EventEmitter 即可（单进程 Node 后端）。
 * topic 与 Tauri event 名称一致，例如 "analysis_progress"、"guard_log"。
 */
import { EventEmitter } from "node:events";

const bus = new EventEmitter();
// 调高上限，避免多页 SSE 时报警告
bus.setMaxListeners(100);

export type ProgressListener = (payload: any) => void;

export function publish(topic: string, payload: any): void {
  bus.emit(topic, payload);
  // 同时广播到通配 topic "*"，便于调试
  bus.emit("*", { topic, payload });
}

export function subscribe(topic: string, fn: ProgressListener): () => void {
  bus.on(topic, fn);
  return () => bus.off(topic, fn);
}
