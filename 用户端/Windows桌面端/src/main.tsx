import { createRoot } from "react-dom/client";
import App from "./App.tsx";
import "./index.css";
import { readTheme } from "./hooks/useTheme.ts";

// 主题初始化：默认暗色；读取持久化偏好（datanexus-theme: "dark" | "light"）
document.documentElement.classList.toggle("dark", readTheme() === "dark");

createRoot(document.getElementById("root")!).render(<App />);
