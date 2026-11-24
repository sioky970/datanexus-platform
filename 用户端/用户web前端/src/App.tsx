import { useEffect } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter, Routes, Route, useLocation } from "react-router-dom";
import Index from "./pages/Index";
import HomePage from "./pages/HomePage";
import LoginPage from "./pages/LoginPage";
import InfoPage from "./pages/InfoPage";
import InviteRegister from "./pages/InviteRegister";
import ClientDownload from "./pages/ClientDownload";
import { readTheme } from "./hooks/useTheme";
import AppUpdatePrompt from "./components/AppUpdatePrompt";
import TestBadge from "./components/TestBadge";
import { ROUTER_BASENAME } from "./lib/build-env";

const queryClient = new QueryClient();

const AppContent = () => {
  const location = useLocation();

  useEffect(() => {
    // /app 与 /login 跟随用户保存的明暗设置；其余公开页面固定浅色
    const themed =
      location.pathname.startsWith("/app") ||
      location.pathname.startsWith("/login");
    document.documentElement.classList.toggle("dark", themed && readTheme() === "dark");
  }, [location.pathname]);

  return (
    <>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/invite/:token" element={<InviteRegister />} />
        <Route path="/app" element={<Index />} />
        <Route path="/download" element={<ClientDownload />} />
        <Route path="/page/:slug" element={<InfoPage />} />
      </Routes>
      {/* 前端版本更新提示（检测到新构建后弹出，用户确认才刷新） */}
      <AppUpdatePrompt />
      {/* 测试版角标（仅测试版构建渲染） */}
      <TestBadge />
    </>
  );
};

const App = () => (
  <QueryClientProvider client={queryClient}>
    {/* 测试版部署在 /test/ 子路径，basename 必须跟随构建基路径，否则路由全部 404 */}
    <BrowserRouter basename={ROUTER_BASENAME}>
      <AppContent />
    </BrowserRouter>
  </QueryClientProvider>
);

export default App;
