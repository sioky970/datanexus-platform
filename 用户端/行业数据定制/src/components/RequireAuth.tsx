import { type ReactNode } from "react"
import { Navigate, useLocation } from "react-router-dom"

import { useAuth } from "@/contexts/AuthContext"
import type { IndustryUser } from "@/lib/auth"

interface RequireAuthProps {
  children: ReactNode
  role: IndustryUser["role"]
}

/**
 * 路由守卫：校验用户已登录且角色匹配。
 * - 未登录 → 重定向到对应角色的登录页
 * - 角色不匹配 → 重定向到对应角色的登录页（防止用户访问管理后台、反之亦然）
 * - 初始化加载中 → 显示加载状态
 */
export function RequireAuth({ children, role }: RequireAuthProps) {
  const { user, loading } = useAuth()
  const location = useLocation()

  const loginPath = role === "admin" ? "/admin/login" : "/user/login"

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background">
        <div className="text-muted-foreground text-sm">加载中…</div>
      </div>
    )
  }

  if (!user) {
    return <Navigate to={loginPath} replace state={{ from: location }} />
  }

  if (user.role !== role) {
    // 角色不匹配，重定向到该角色对应的登录页
    return <Navigate to={loginPath} replace />
  }

  return <>{children}</>
}
