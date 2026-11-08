import { NavLink, Outlet, useNavigate } from "react-router-dom"
import { LayoutDashboard, LogOut, BarChart3, TrendingUp, Activity, Megaphone, FileText, Eye } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/contexts/AuthContext"
import { cn } from "@/lib/utils"
import { Button } from "@/components/ui/button"
import { Separator } from "@/components/ui/separator"

const navItems = [
  { to: "/user/dashboard", label: "数据总览", icon: LayoutDashboard },
  { to: "/user/market-index", label: "市场指数", icon: TrendingUp },
  { to: "/user/jd-traffic", label: "单日流量分布", icon: Activity },
  { to: "/user/ad-plan", label: "广告投放计划", icon: Megaphone },
  { to: "/user/product-copy", label: "产品文本方案", icon: FileText },
  { to: "/user/sku-monitor", label: "SKU监控", icon: Eye },
]

export function UserLayout() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  const handleLogout = async () => {
    try {
      await logout()
      toast.success("已退出登录")
      navigate("/user/login", { replace: true })
    } catch {
      toast.error("退出登录失败")
    }
  }

  return (
    <div className="flex min-h-screen bg-background">
      {/* 侧边栏 */}
      <aside className="bg-sidebar text-sidebar-foreground flex w-60 flex-col border-r">
        <div className="flex h-16 items-center gap-2.5 border-b px-5">
          <div className="bg-sidebar-primary text-sidebar-primary-foreground flex size-8 items-center justify-center rounded-lg">
            <BarChart3 className="size-4.5" />
          </div>
          <div className="flex flex-col">
            <span className="text-sm font-semibold leading-tight">行业数据定制</span>
            <span className="text-muted-foreground text-[11px] leading-tight">
              用户前台
            </span>
          </div>
        </div>

        <nav className="flex-1 space-y-1 p-3">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors",
                  isActive
                    ? "bg-sidebar-primary text-sidebar-primary-foreground"
                    : "text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
                )
              }
            >
              <item.icon className="size-4" />
              {item.label}
            </NavLink>
          ))}
        </nav>

        <Separator />
        <div className="p-3">
          <div className="flex items-center gap-2.5 rounded-md px-3 py-2">
            <div className="bg-sidebar-accent text-sidebar-accent-foreground flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold uppercase">
              {user?.name?.charAt(0) || "U"}
            </div>
            <div className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-sm font-medium">{user?.name}</span>
              <span className="text-muted-foreground truncate text-xs">
                {user?.username}
              </span>
            </div>
          </div>
          <Button
            variant="ghost"
            size="sm"
            className="mt-1 w-full justify-start text-muted-foreground hover:text-foreground"
            onClick={handleLogout}
          >
            <LogOut className="size-4" />
            退出登录
          </Button>
        </div>
      </aside>

      {/* 主内容区 */}
      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  )
}
