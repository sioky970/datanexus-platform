import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import path from "path";
import tailwindcss from "@tailwindcss/vite";
import AutoImport from "unplugin-auto-import/vite";
import checker from "vite-plugin-checker";

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    AutoImport({
      dts: "auto-imports.d.ts",
      include: [/\.[tj]sx?$/],
      imports: ["react"],
      eslintrc: {
        enabled: false,
      },
    }),
    checker({
      typescript: {
        tsconfigPath: "tsconfig.app.json",
      },
      enableBuild: true,
    }),
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  // Tauri 配置
  clearScreen: false,
  server: {
    host: true,
    port: 1421,
    strictPort: true,
    watch: {
      ignored: ["**/src-tauri/**"],
    },
    // 开发期将 /industry-api 代理到生产服务器行业数据后端（经 nginx /industry/ 反代到 :8082）。
    // 按 AGENTS.md 约定：后端运行在生产服务器，本地启动前端 dev server 并连接服务器 API。
    // 生产期由 Tauri 桌面端直接请求 VITE_INDUSTRY_API_BASE（.env.production 配置）。
    proxy: {
      "/industry-api": {
        target: "https://www.datanexus-agent.com/industry",
        changeOrigin: true,
        secure: true,
        rewrite: (p) => p.replace(/^\/industry-api/, ""),
      },
    },
  },
  envPrefix: ["VITE_", "TAURI_"],
  base: process.env.VITE_BASE_PATH || "/",
  build: {
    target: process.env.TAURI_PLATFORM === "windows" ? "chrome105" : "safari13",
    minify: !process.env.TAURI_DEBUG ? "esbuild" : false,
    sourcemap: !!process.env.TAURI_DEBUG,
  },
});
