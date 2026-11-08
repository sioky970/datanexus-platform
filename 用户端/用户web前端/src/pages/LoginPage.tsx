import { useCallback } from "react";
import { useNavigate } from "react-router-dom";
import Login from "./Login";
import { useTheme } from "@/hooks/useTheme";

interface UserInfo {
  name: string;
  phone: string;
  plan: string;
}

export default function LoginPage() {
  const navigate = useNavigate();
  const { isDark, toggleTheme } = useTheme();

  const handleLogin = useCallback(
    (info: UserInfo) => {
      localStorage.setItem("datanexus-user", JSON.stringify(info));
      navigate("/app");
    },
    [navigate]
  );

  return <Login onLogin={handleLogin} isDark={isDark} onToggleTheme={toggleTheme} />;
}
