/**
 * 明暗主题（客户端全页面共用）
 *
 * 与 Web 端保持同一口径：存储键 datanexus-theme（"dark" | "light"，默认 dark），
 * 切换后写 <html>.dark + localStorage，并通过自定义事件 + storage 事件同步到
 * 登录页 / 主界面等所有订阅组件。
 */

import { useCallback, useEffect, useState } from "react";

export type ThemeMode = "light" | "dark";

const STORAGE_KEY = "datanexus-theme";
const CHANGE_EVENT = "datanexus-theme-change";

export function readTheme(): ThemeMode {
  try {
    return localStorage.getItem(STORAGE_KEY) === "light" ? "light" : "dark";
  } catch {
    return "dark";
  }
}

export function applyTheme(mode: ThemeMode) {
  document.documentElement.classList.toggle("dark", mode === "dark");
  try {
    localStorage.setItem(STORAGE_KEY, mode);
  } catch {
    /* 忽略存储异常（隐私模式等） */
  }
  window.dispatchEvent(new CustomEvent<ThemeMode>(CHANGE_EVENT, { detail: mode }));
}

export function useTheme() {
  const [mode, setMode] = useState<ThemeMode>(readTheme);

  useEffect(() => {
    const sync = () => setMode(readTheme());
    window.addEventListener(CHANGE_EVENT, sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener(CHANGE_EVENT, sync);
      window.removeEventListener("storage", sync);
    };
  }, []);

  const setTheme = useCallback((next: ThemeMode) => {
    applyTheme(next);
    setMode(next);
  }, []);

  const toggleTheme = useCallback(() => {
    setTheme(readTheme() === "dark" ? "light" : "dark");
  }, [setTheme]);

  return { mode, isDark: mode === "dark", setTheme, toggleTheme };
}
