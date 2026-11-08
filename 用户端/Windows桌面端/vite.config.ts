import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import path from "path";
import tailwindcss from "@tailwindcss/vite";
import fs from "fs";
import AutoImport from "unplugin-auto-import/vite";
import checker from "vite-plugin-checker";
import * as lucideIcons from "lucide-react";

// 获取所有 lucide-react 导出的符号名
const allLucideExports = Object.keys(lucideIcons).filter(
  (key) => key !== "default"
);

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

        // 匹配 JSX 标签和标识符使用
        for (const icon of allLucideExports) {
          // 匹配: <IconName、{IconName、= IconName、: IconName 等
          const patterns = [
            new RegExp(`<${icon}[\\s/>]`, "g"),
            new RegExp(`[{\\s,=:]${icon}[\\s,})]`, "g"),
          ];

          if (patterns.some((pattern) => pattern.test(content))) {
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

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // ============================================================
  // 浏览器开发模式（npm run dev:browser → vite --mode browserdev）
  // ------------------------------------------------------------
  // UI 在真实浏览器中运行调试：@tauri-apps/* 经 alias 重定向到本地 shim
  // （src/lib/devbridge/*），invoke 经 vite 代理 /__bridge 转发到 Rust 侧
  // 开发桥（src-tauri/src/dev_bridge.rs），与打包版共用同一份命令实现。
  // 正式构建（tauri build）与 tauri dev（WebView 内运行）不启用 alias。
  // ============================================================
  const browserDev = mode === "browserdev";

  return {
    plugins: [
      react(),
      tailwindcss(),
      AutoImport({
        dts: "auto-imports.d.ts",
        include: [/\.[tj]sx?$/],
        imports: [
          "react",
          {
            "lucide-react": usedLucideIcons,
          },
        ],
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
        ...(browserDev
          ? {
              "@tauri-apps/api/core": path.resolve(__dirname, "./src/lib/devbridge/core.ts"),
              "@tauri-apps/api/event": path.resolve(__dirname, "./src/lib/devbridge/event.ts"),
              "@tauri-apps/plugin-updater": path.resolve(
                __dirname,
                "./src/lib/devbridge/updater.ts"
              ),
            }
          : {}),
      },
    },
    // Tauri 配置
    clearScreen: false,
    server: {
      host: true,
      // 浏览器开发模式用独立端口，避免与 tauri dev 的 1420 冲突（两者可并行）
      port: browserDev ? 1520 : 1420,
      strictPort: browserDev ? false : true,
      watch: {
        // sidecar（采集引擎宿主，含 node_modules 与 .debug 产物）独立于前端，
        // 由 node --watch 自行热重启，前端无需监听
        ignored: ["**/src-tauri/**", "**/AI分析UI/**", "**/sidecar/**"],
      },
      ...(browserDev
        ? {
            // 把开发桥请求代理到 Rust 侧（同源、免跨域；端口可用环境变量调整）
            proxy: {
              "/__bridge": {
                target: process.env.DATANEXUS_DEV_BRIDGE_URL || "http://127.0.0.1:19223",
                changeOrigin: false,
                ws: false,
              },
            },
          }
        : {}),
    },
    envPrefix: ["VITE_", "TAURI_"],
    build: {
      target: process.env.TAURI_PLATFORM === "windows" ? "chrome105" : "safari13",
      minify: !process.env.TAURI_DEBUG ? "esbuild" : false,
      sourcemap: !!process.env.TAURI_DEBUG,
    },
  };
});