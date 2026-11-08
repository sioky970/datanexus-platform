import { useQuery } from "@tanstack/react-query"
import { Users, UserCheck, Shield, UserX, BarChart3 } from "lucide-react"

import { listUsers } from "@/lib/auth"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Separator } from "@/components/ui/separator"

export function AdminDashboard() {
  const { data: users = [], isLoading } = useQuery({
    queryKey: ["admin", "users"],
    queryFn: listUsers,
  })

  const totalUsers = users.length
  const activeUsers = users.filter((u) => u.status === "active").length
  const adminCount = users.filter((u) => u.role === "admin").length
  const disabledUsers = users.filter((u) => u.status === "disabled").length

  const stats = [
    {
      label: "总用户数",
      value: totalUsers,
      icon: Users,
      color: "text-indigo-400",
    },
    {
      label: "活跃用户",
      value: activeUsers,
      icon: UserCheck,
      color: "text-emerald-400",
    },
    {
      label: "管理员",
      value: adminCount,
      icon: Shield,
      color: "text-amber-400",
    },
    {
      label: "已禁用",
      value: disabledUsers,
      icon: UserX,
      color: "text-red-400",
    },
  ]

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">管理后台仪表盘</h1>
            <p className="text-muted-foreground text-xs">
              Admin Dashboard · 行业数据定制
            </p>
          </div>
        </div>
      </header>

      <div className="space-y-6 p-6">
        {/* 统计卡片 */}
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {stats.map((stat) => (
            <Card key={stat.label}>
              <CardContent className="flex items-center gap-4">
                <div className={`rounded-lg bg-muted p-2.5`}>
                  <stat.icon className={`size-5 ${stat.color}`} />
                </div>
                <div className="flex flex-col">
                  <span className="text-muted-foreground text-xs">
                    {stat.label}
                  </span>
                  <span className="text-2xl font-semibold tabular-nums">
                    {isLoading ? "—" : stat.value}
                  </span>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>

        {/* 最近用户 */}
        <Card>
          <CardHeader>
            <CardTitle className="text-base">最近注册用户</CardTitle>
            <CardDescription>展示最新的 5 位用户</CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <p className="text-muted-foreground py-8 text-center text-sm">
                加载中…
              </p>
            ) : users.length === 0 ? (
              <p className="text-muted-foreground py-8 text-center text-sm">
                暂无用户
              </p>
            ) : (
              <div className="space-y-1">
                {users.slice(-5).reverse().map((u) => (
                  <div
                    key={u.id}
                    className="hover:bg-muted/50 flex items-center gap-3 rounded-md px-3 py-2.5 transition-colors"
                  >
                    <div className="bg-muted text-muted-foreground flex size-9 items-center justify-center rounded-full text-sm font-semibold uppercase">
                      {u.name.charAt(0)}
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-medium truncate">
                          {u.name}
                        </span>
                        <Badge
                          variant={u.role === "admin" ? "default" : "secondary"}
                          className="text-[10px]"
                        >
                          {u.role === "admin" ? "管理员" : "用户"}
                        </Badge>
                      </div>
                      <span className="text-muted-foreground text-xs">
                        @{u.username}
                      </span>
                    </div>
                    <Badge
                      variant={u.status === "active" ? "outline" : "destructive"}
                      className="text-[10px]"
                    >
                      {u.status === "active" ? "正常" : "禁用"}
                    </Badge>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <Separator />

        {/* 功能占位 */}
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <BarChart3 className="size-4" />
              行业数据功能
            </CardTitle>
            <CardDescription>
              行业数据生成与查看功能将在此处集成
            </CardDescription>
          </CardHeader>
          <CardContent>
            <p className="text-muted-foreground text-sm">
              该管理后台当前提供用户管理能力。行业数据的配置、生成与统计分析功能将在后续版本中接入。
            </p>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
