/**
 * 平台环境检测
 *
 * tauri-shim 会注入 window.__TAURI__ = { isWeb: true }，
 * 因此仅检查 "__TAURI__" in window 会误判 Web 模式为 Tauri 环境。
 * 统一使用此模块判断平台。
 */

/** 是否为 Web 模式（浏览器环境，非 Tauri 原生桌面端） */
export const IS_WEB =
  typeof window !== "undefined" && Boolean((window as any).__TAURI__?.isWeb);

/** 是否为 Tauri 原生桌面端环境 */
export const IS_TAURI = !IS_WEB;
