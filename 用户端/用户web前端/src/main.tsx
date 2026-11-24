// 测试版隔离必须是第一个副作用导入：ES 模块按 import 顺序求值，
// 这样能保证在任何业务模块读取 localStorage 之前完成存储命名空间替换。
// 正式版构建下该模块是空操作。
import "./lib/test-isolation";
import { createRoot } from "react-dom/client";
// 字体自托管（2026-09-15）：替代 fonts.googleapis.com 外链。
// 大陆网络访问 Google Fonts 不稳定且 <link rel=stylesheet> 会阻塞首屏，
// 加载失败后各系统回退字体不同（PingFang vs 雅黑）导致跨平台观感不一致。
// 仅加载实际用到的 latin 子集（中文回退系统字体，无需打包）。
import "@fontsource/inter/latin-400.css";
import "@fontsource/inter/latin-500.css";
import "@fontsource/inter/latin-600.css";
import "@fontsource/jetbrains-mono/latin-400.css";
import App from "./App.tsx";
import "./index.css";

createRoot(document.getElementById("root")!).render(<App />);
