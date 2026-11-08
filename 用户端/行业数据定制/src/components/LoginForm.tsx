import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { z } from "zod"
import { BarChart3, Loader2 } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/contexts/AuthContext"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form"

const loginSchema = z.object({
  username: z
    .string()
    .min(3, "用户名至少 3 个字符")
    .max(64, "用户名最多 64 个字符"),
  password: z
    .string()
    .min(6, "密码至少 6 个字符")
    .max(128, "密码最多 128 个字符"),
})

type LoginFormValues = z.infer<typeof loginSchema>

interface LoginFormProps {
  variant: "admin" | "user"
}

export function LoginForm({ variant }: LoginFormProps) {
  const { loginAsAdmin, loginAsUser } = useAuth()
  const navigate = useNavigate()
  const [submitting, setSubmitting] = useState(false)

  const isAdmin = variant === "admin"
  const title = isAdmin ? "管理后台登录" : "用户登录"
  const subtitle = isAdmin
    ? "Industry Data · Admin Console"
    : "Industry Data · User Portal"
  const successRedirect = isAdmin ? "/admin/dashboard" : "/user/dashboard"
  // 仅管理员登录页保留「用户登录入口」跳转；用户登录页不暴露管理员入口
  const switchPath = "/user/login"
  const switchLabel = "用户登录入口"

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { username: "", password: "" },
  })

  const onSubmit = async (values: LoginFormValues) => {
    setSubmitting(true)
    try {
      if (isAdmin) {
        await loginAsAdmin(values.username, values.password)
      } else {
        await loginAsUser(values.username, values.password)
      }
      toast.success("登录成功")
      navigate(successRedirect, { replace: true })
    } catch (err) {
      const msg = err instanceof Error ? err.message : "登录失败"
      toast.error(msg)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-sm">
        <div className="mb-8 flex flex-col items-center gap-3">
          <div className="bg-primary text-primary-foreground flex size-12 items-center justify-center rounded-xl">
            <BarChart3 className="size-6" />
          </div>
          <div className="text-center">
            <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
            <p className="text-muted-foreground mt-0.5 text-xs">{subtitle}</p>
          </div>
        </div>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">账号登录</CardTitle>
            <CardDescription>
              请输入管理员分配的账号和密码
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Form {...form}>
              <form
                onSubmit={form.handleSubmit(onSubmit)}
                className="space-y-4"
              >
                <FormField
                  control={form.control}
                  name="username"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>用户名</FormLabel>
                      <FormControl>
                        <Input
                          placeholder="请输入用户名"
                          autoComplete="username"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name="password"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>密码</FormLabel>
                      <FormControl>
                        <Input
                          type="password"
                          placeholder="请输入密码"
                          autoComplete="current-password"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <Button
                  type="submit"
                  className="w-full"
                  disabled={submitting}
                >
                  {submitting && (
                    <Loader2 className="size-4 animate-spin" />
                  )}
                  {submitting ? "登录中…" : "登录"}
                </Button>
              </form>
            </Form>

            {isAdmin && (
              <div className="mt-4 text-center">
                <a
                  href={switchPath}
                  className="text-muted-foreground hover:text-foreground text-xs transition-colors"
                >
                  {switchLabel} →
                </a>
              </div>
            )}
          </CardContent>
        </Card>

        <p className="text-muted-foreground mt-6 text-center text-xs">
          行业数据定制 · DataNexus
        </p>
      </div>
    </div>
  )
}
