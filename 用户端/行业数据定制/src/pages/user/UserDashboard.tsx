import { BarChart3, TrendingUp, Database, FileBarChart } from "lucide-react"
import { Link } from "react-router-dom"

import { useAuth } from "@/contexts/AuthContext"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Separator } from "@/components/ui/separator"

export function UserDashboard() {
  const { user } = useAuth()

  const features: Array<{
    icon: typeof Database
    title: string
    description: string
    status: string
    to?: string
  }> = [
    {
      icon: Database,
      title: "行业数据配置",
      description: "配置关注的行业类目与数据采集范围",
      status: "即将上线",
    },
    {
      icon: TrendingUp,
      title: "SKU 排名检测",
      description: "检测商品 SKU 在行业内的排名变化趋势",
      status: "即将上线",
    },
    {
      icon: FileBarChart,
      title: "行业统计分析",
      description: "查看行业数据统计分析结果与可视化报表",
      status: "已上线",
      to: "/user/market-index",
    },
  ]

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">数据总览</h1>
            <p className="text-muted-foreground text-xs">
              Dashboard · 行业数据定制
            </p>
          </div>
        </div>
      </header>

      <div className="space-y-6 p-6">
        {/* 欢迎卡片 */}
        <Card>
          <CardContent className="flex items-center gap-4">
            <div className="bg-primary text-primary-foreground flex size-12 items-center justify-center rounded-xl">
              <BarChart3 className="size-6" />
            </div>
            <div className="flex-1">
              <h2 className="text-lg font-semibold">
                欢迎回来，{user?.name}
              </h2>
              <p className="text-muted-foreground text-sm">
                行业数据定制平台 · SKU 排名检测与行业数据统计分析
              </p>
            </div>
            <Badge variant="outline">v0.2.0</Badge>
          </CardContent>
        </Card>

        <Separator />

        {/* 功能列表 */}
        <div>
          <h3 className="mb-3 text-sm font-semibold">功能模块</h3>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((feature) => {
              const card = (
                <Card
                  key={feature.title}
                  className={feature.to ? "cursor-pointer transition hover:border-indigo-500/50" : ""}
                >
                  <CardHeader>
                    <div className="flex items-center justify-between">
                      <div className="bg-muted rounded-lg p-2.5">
                        <feature.icon className="size-5 text-indigo-400" />
                      </div>
                      <Badge variant="secondary" className="text-[10px]">
                        {feature.status}
                      </Badge>
                    </div>
                    <CardTitle className="mt-2 text-sm">
                      {feature.title}
                    </CardTitle>
                    <CardDescription className="text-xs">
                      {feature.description}
                    </CardDescription>
                  </CardHeader>
                </Card>
              )
              return feature.to ? (
                <Link key={feature.title} to={feature.to}>
                  {card}
                </Link>
              ) : (
                card
              )
            })}
          </div>
        </div>

        {/* 说明卡片 */}
        <Card>
          <CardHeader>
            <CardTitle className="text-base">关于行业数据定制</CardTitle>
            <CardDescription>
              独立于主平台的专供业务线
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-muted-foreground space-y-2 text-sm">
              <p>
                行业数据定制是 DataNexus 的独立业务线，提供 SKU 排名检测与行业数据统计分析结果查看功能。
              </p>
              <p>
                该业务线与主平台（数联千机 / 京策云图）独立演进，仅共享 MySQL 实例（独立库 datanexus_industry）与 DeepSeek API 配额。
              </p>
              <p>
                您的账号由管理员创建分配，如需修改密码或个人信息，请联系管理员。
              </p>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
