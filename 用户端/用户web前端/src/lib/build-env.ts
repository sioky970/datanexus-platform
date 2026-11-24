/**
 * 构建环境标识（2026-11-24）
 *
 * 测试版与正式版共用同一份源码、同一个后端，仅靠构建模式区分：
 *   npm run build        → mode=production → base=/      → dist/       （正式）
 *   npm run build:test   → mode=test       → base=/test/ → dist-test/  （测试）
 *
 * 所有「测试版专有行为」必须走这里的开关，禁止在业务代码里写死 /test/ 之类的路径。
 * 与 env.ts（判断 Web / Tauri 平台）职责不同，勿混用。
 */

/** 构建环境：test = 测试版，其余视为正式版 */
export const APP_ENV: string = (import.meta.env.VITE_APP_ENV as string) || "production";

/** 是否测试版构建 */
export const IS_TEST: boolean = APP_ENV === "test";

/**
 * 应用部署基路径（含尾部斜杠，Vite 保证）。
 * 正式版 "/"，测试版 "/test/"。用于静态资源、路由 basename、version.json 定位。
 */
export const APP_BASE: string = import.meta.env.BASE_URL || "/";

/** 路由 basename（去掉尾部斜杠，根路径统一为 "/"） */
export const ROUTER_BASENAME: string = APP_BASE.replace(/\/+$/, "") || "/";

/**
 * 浏览器存储命名空间。
 * 测试版与正式版同源（同域名不同路径），localStorage 默认共享 ——
 * 不加命名空间会导致测试版登录覆盖正式版的 token / 店铺选择。
 * 正式版保持空前缀，线上行为与改动前完全一致。
 *
 * 例外：显式设置 VITE_TEST_SHARE_STORAGE=1 构建时关闭隔离（两端共用登录态，
 * 互相覆盖）。仅用于"只想少登录一次"的临时验收，绝不可用于对外可访问的测试入口。
 */
export const SHARE_STORAGE: boolean =
  IS_TEST && (import.meta.env.VITE_TEST_SHARE_STORAGE as string) === "1";

export const STORAGE_NS: string = IS_TEST && !SHARE_STORAGE ? "__dnx_test__:" : "";

/**
 * 后端 API 前缀（2026-11-24）
 *
 * 测试版需要连「测试版后端」（独立进程 :8081 + 独立库），而测试前端仍在
 * www.datanexus-agent.com/test/ 下、与正式站同源。因此测试构建把 /api/*
 * 整体改走 /test/api/*，由 nginx 反代到 8081。
 *
 * 正式构建为空串：请求 URL 与改动前逐字节一致，线上行为零变化。
 * 未配置 VITE_API_PREFIX 时不加前缀，避免测试构建意外打到 404。
 */
export const API_PREFIX: string = IS_TEST
  ? String(import.meta.env.VITE_API_PREFIX ?? "").replace(/\/+$/, "")
  : "";

/**
 * 把 "/api/xxx" 换成 "<前缀>/xxx"。
 *
 * 注意是「替换 /api」而不是「在 /api 前面再拼一层」：
 * 前缀本身就是 /test/api，直接前置会得到 /test/api/api/xxx（已踩过）。
 * 只处理以 /api 开头的相对路径，完整 URL / 其它路径原样返回。
 */
export function withApiPrefix(path: string): string {
  if (!API_PREFIX) return path;
  if (path !== "/api" && !path.startsWith("/api/") && !path.startsWith("/api?")) return path;
  if (path.startsWith(`${API_PREFIX}/`)) return path;
  return API_PREFIX + path.slice("/api".length);
}

/**
 * 星图外壳开关（2026-11-24）
 *
 * 只在测试版构建启用新的「星图导航」外壳，正式版继续走侧边栏管理台骨架。
 * 目的：老板在 /test/app 审核新 UI，正式用户零感知。
 * 验收通过后把这里改成常量 true（并同步清理 Sidebar 分支）即可全量。
 */
export const USE_STAR_MAP: boolean = IS_TEST;
