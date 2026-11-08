/**
 * 浏览器开发模式 · @tauri-apps/plugin-updater 替身
 *
 * 开发期不做真实更新检查（check() 恒返回 null，避免浏览器里误弹更新框）；
 * 更新流程请在 Tauri 窗口内验证。
 */

export interface Update {
  version: string;
  currentVersion?: string;
  body?: string;
  date?: string;
  downloadAndInstall: (
    onEvent?: (event: unknown) => void,
    options?: unknown
  ) => Promise<void>;
}

export async function check(): Promise<Update | null> {
  return null;
}

export default { check };