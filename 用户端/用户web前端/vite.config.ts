import { defineConfig, loadEnv } from "vite";
import type { Plugin } from "vite";
import react from "@vitejs/plugin-react";
import path from "path";
import tailwindcss from "@tailwindcss/vite";
import fs from "fs";
import AutoImport from "unplugin-auto-import/vite";
import * as lucideIcons from "lucide-react";

// 获取所有 lucide-react 导出的符号名
const allLucideExports = Object.keys(lucideIcons).filter(
  (key) => key !== "default"
);

// JavaScript 内置全局名称 —— 这些名称若被 lucide-react 图标自动导入覆盖，
// 会导致 `new Map()` / `new Set()` 等全局构造函数失效（运行时报 "X is not a constructor"）。
// 凡是真正需要使用同名图标的文件，应手动显式 import（如 `import { Map as MapIcon } from "lucide-react"`）。
const JS_BUILTIN_NAMES = new Set([
  "Map", "Set", "WeakMap", "WeakSet", "Promise", "Symbol",
  "Array", "Object", "Number", "String", "Boolean", "Function",
  "Date", "RegExp", "Error", "JSON", "Math", "Reflect", "Proxy",
  "Image", "Audio", "Video", "URL", "URLSearchParams",
  "Intl", "BigInt", "WeakRef", "FinalizationRegistry",
]);

// 扫描 src 目录，找出实际使用的 lucide 图标
function getUsedLucideIcons() {
  const usedIcons = new Set<string>();
  const srcPath = path.resolve(__dirname, "./src");

  function scanDirectory(dir: string) {
    if (!fs.existsSync(dir)) return;
    const files = fs.readdirSync(dir);
    for (const file of files) {
      const filePath = path.join(dir, file);
      const stat = fs.statSync(filePath);
      if (stat.isDirectory()) {
        scanDirectory(filePath);
      } else if (/\.(tsx?|jsx?)$/.test(file)) {
        const content = fs.readFileSync(filePath, "utf-8");
        for (const icon of allLucideExports) {
          // 跳过与 JS 内置名称冲突的图标，避免 auto-import 覆盖全局构造函数
          if (JS_BUILTIN_NAMES.has(icon)) continue;
          const patterns = [
            new RegExp(`<${icon}[\\s/>]`, "g"),
            new RegExp(`[{\\s,=:]${icon}[\\s,})]`, "g"),
          ];
          if (patterns.some((p) => p.test(content))) {
            usedIcons.add(icon);
          }
        }
      }
    }
  }

  scanDirectory(srcPath);
  return Array.from(usedIcons);
}

const usedLucideIcons = getUsedLucideIcons();

// 构建标识：每次 build 唯一。页面运行期拉取 /version.json 与之比对，
// 不一致说明服务器已发布新前端版本 → 弹窗提示用户确认后刷新载入（不自动刷新）。
const BUILD_ID = `${Date.now().toString(36)}`;

function versionManifest(buildId: string): Plugin {
  return {
    name: "datanexus-version-manifest",
    apply: "build",
    generateBundle() {
      this.emitFile({
        type: "asset",
        fileName: "version.json",
        source: JSON.stringify({ buildId, builtAt: new Date().toISOString() }),
      });
    },
  };
}

// https://vite.dev/config/
// 双轨构建（2026-11-24）：
//   npm run build      → mode=production → base=/      → dist/       正式版
//   npm run build:test → mode=test       → base=/test/ → dist-test/  测试版（同域子路径共存）
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "VITE_");
  const isTest = env.VITE_APP_ENV === "test";
  const base = env.VITE_APP_BASE || "/";

  return {
  define: {
    __APP_BUILD_ID__: JSON.stringify(BUILD_ID),
  },
  base,
  plugins: [
    react(),
    tailwindcss(),
    versionManifest(BUILD_ID),
    AutoImport({
      dts: "auto-imports.d.ts",
      include: [/\.[tj]sx?$/],
      imports: [
        "react",
        {
          "lucide-react": usedLucideIcons,
        },
      ],
      eslintrc: { enabled: false },
    }),
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
      // 拦截 Tauri SDK 调用，全部走 HTTP/SSE
      "@tauri-apps/api/core": path.resolve(__dirname, "./src/lib/tauri-shim.ts"),
      "@tauri-apps/api/event": path.resolve(__dirname, "./src/lib/tauri-shim.ts"),
      "@tauri-apps/plugin-dialog": path.resolve(__dirname, "./src/lib/dialog-shim.ts"),
    },
  },
  clearScreen: false,
  server: {
    host: true,
    // 测试版 dev 用 5174，可与正式版 dev（5173）同时开
    port: isTest ? 5174 : 5173,
    strictPort: false,
    proxy: {
      // /api 代理到服务器 Go 后端。默认走平台主域名（经 Cloudflare 边缘 + nginx 回源，
      // 新生产机 8080 未对外开放，故必须走域名而非直连 IP）；后端接口自带 JWT 鉴权，
      // 且浏览器侧仅访问 localhost:5173，代理发生在 node 进程内。
      // 如需切换目标，设置环境变量 VITE_API_TARGET（如直连后端 http://<host>:8080）。
      // SSE 端点（/api/industry/data/progress）与长 AI 调用均经此代理：http-proxy
      // 默认流式透传响应（不缓冲），故 SSE 可正常推送。
      // 不设置 timeout / proxyTimeout —— 行业数据流式生成完全无超时，由 DeepSeek
      // 主动结束，避免 5min 超时切断 SSE 连接（详见《行业数据流式传输实现方案.md》）。
      "/api": {
        target: process.env.VITE_API_TARGET || "https://www.datanexus-agent.com",
        changeOrigin: true,
        ws: false,
        secure: true,
      },
    },
  },
  envPrefix: ["VITE_"],
  build: {
    target: "es2020",
    minify: "esbuild",
    sourcemap: false,
    // 测试版独立产物目录，与正式版 dist/ 物理隔离，互不覆盖
    outDir: isTest ? "dist-test" : "dist",
    emptyOutDir: true,
  },
  };
});
