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
    <Routes>
      <Route path="/" element={<HomePage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="/invite/:token" element={<InviteRegister />} />
      <Route path="/app" element={<Index />} />
      <Route path="/download" element={<ClientDownload />} />
      <Route path="/page/:slug" element={<InfoPage />} />
    </Routes>
  );
};

const App = () => (
  <QueryClientProvider client={queryClient}>
    <BrowserRouter>
      <AppContent />
    </BrowserRouter>
  </QueryClientProvider>
);

export default App;
