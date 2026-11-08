import { Navigate } from "react-router-dom"

import { useAuth } from "@/contexts/AuthContext"

/**
 * 根路由：根据当前登录状态与角色重定向。
 * - 管理员已登录 → /admin/dashboard
 * - 用户已登录 → /user/dashboard
 * - 未登录 → /user/login（默认入口为用户登录）
 */
export function RootPage() {
  const { user, loading } = useAuth()

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background">
        <div className="text-muted-foreground text-sm">加载中…</div>
      </div>
    )
  }

  if (user?.role === "admin") {
    return <Navigate to="/admin/dashboard" replace />
  }

  if (user?.role === "user") {
    return <Navigate to="/user/dashboard" replace />
  }

  return <Navigate to="/user/login" replace />
}
