import { useState, useEffect } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { z } from "zod"
import { Plus, Pencil, Trash2, Loader2, Users } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/contexts/AuthContext"
import {
  listUsers,
  createUser,
  updateUser,
  deleteUser,
  type IndustryUser,
  type CreateUserPayload,
  type UpdateUserPayload,
} from "@/lib/auth"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Badge } from "@/components/ui/badge"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form"

// ── 创建用户表单 Schema ──
const createSchema = z.object({
  username: z
    .string()
    .min(3, "用户名至少 3 个字符")
    .max(64, "用户名最多 64 个字符")
    .regex(/^[a-zA-Z0-9_]+$/, "仅支持字母、数字、下划线"),
  password: z
    .string()
    .min(6, "密码至少 6 个字符")
    .max(128, "密码最多 128 个字符"),
  name: z
    .string()
    .min(1, "姓名不能为空")
    .max(64, "姓名最多 64 个字符"),
  role: z.enum(["admin", "user"]),
  status: z.enum(["active", "disabled"]),
  email: z
    .string()
    .max(128, "邮箱最多 128 个字符")
    .email("邮箱格式不正确")
    .optional()
    .or(z.literal("")),
  phone: z
    .string()
    .max(32, "手机号最多 32 个字符")
    .optional()
    .or(z.literal("")),
})

type CreateFormValues = z.infer<typeof createSchema>

// ── 编辑用户表单 Schema ──
const editSchema = z.object({
  name: z
    .string()
    .min(1, "姓名不能为空")
    .max(64, "姓名最多 64 个字符"),
  role: z.enum(["admin", "user"]),
  status: z.enum(["active", "disabled"]),
  email: z
    .string()
    .max(128, "邮箱最多 128 个字符")
    .email("邮箱格式不正确")
    .optional()
    .or(z.literal("")),
  phone: z
    .string()
    .max(32, "手机号最多 32 个字符")
    .optional()
    .or(z.literal("")),
  password: z
    .string()
    .max(128, "密码最多 128 个字符")
    .optional()
    .or(z.literal("")),
})

type EditFormValues = z.infer<typeof editSchema>

export function AdminUsers() {
  const queryClient = useQueryClient()
  const { user: currentUser } = useAuth()

  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<IndustryUser | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<IndustryUser | null>(null)

  const { data: users = [], isLoading } = useQuery({
    queryKey: ["admin", "users"],
    queryFn: listUsers,
  })

  const createMutation = useMutation({
    mutationFn: (payload: CreateUserPayload) => createUser(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "users"] })
      toast.success("用户创建成功")
      setCreateOpen(false)
    },
    onError: (err: Error) => {
      toast.error(err.message || "创建失败")
    },
  })

  const editMutation = useMutation({
    mutationFn: ({ id, payload }: { id: string; payload: UpdateUserPayload }) =>
      updateUser(id, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "users"] })
      toast.success("用户信息已更新")
      setEditTarget(null)
    },
    onError: (err: Error) => {
      toast.error(err.message || "更新失败")
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteUser(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "users"] })
      toast.success("用户已删除")
      setDeleteTarget(null)
    },
    onError: (err: Error) => {
      toast.error(err.message || "删除失败")
    },
  })

  return (
    <div className="flex flex-col">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">用户管理</h1>
            <p className="text-muted-foreground text-xs">
              User Management · 增删改查
            </p>
          </div>
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="size-4" />
            新建用户
          </Button>
        </div>
      </header>

      <div className="p-6">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <Users className="size-4" />
              全部用户
            </CardTitle>
            <CardDescription>
              共 {users.length} 位用户（管理员{" "}
              {users.filter((u) => u.role === "admin").length} 人 · 用户{" "}
              {users.filter((u) => u.role === "user").length} 人）
            </CardDescription>
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <div className="flex items-center justify-center py-12">
                <Loader2 className="text-muted-foreground size-5 animate-spin" />
              </div>
            ) : users.length === 0 ? (
              <p className="text-muted-foreground py-12 text-center text-sm">
                暂无用户，点击「新建用户」创建第一个账号
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>姓名</TableHead>
                    <TableHead>用户名</TableHead>
                    <TableHead>角色</TableHead>
                    <TableHead>状态</TableHead>
                    <TableHead>邮箱</TableHead>
                    <TableHead>手机</TableHead>
                    <TableHead>创建时间</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {users.map((u) => (
                    <TableRow key={u.id}>
                      <TableCell className="font-medium">
                        <div className="flex items-center gap-2">
                          <div className="bg-muted text-muted-foreground flex size-7 items-center justify-center rounded-full text-xs font-semibold uppercase">
                            {u.name.charAt(0)}
                          </div>
                          {u.name}
                          {currentUser?.id === u.id && (
                            <Badge variant="outline" className="text-[10px]">
                              我
                            </Badge>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        @{u.username}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={u.role === "admin" ? "default" : "secondary"}
                          className="text-[10px]"
                        >
                          {u.role === "admin" ? "管理员" : "用户"}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            u.status === "active" ? "outline" : "destructive"
                          }
                          className="text-[10px]"
                        >
                          {u.status === "active" ? "正常" : "禁用"}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {u.email || "—"}
                      </TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {u.phone || "—"}
                      </TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {u.createdAt
                          ? new Date(u.createdAt).toLocaleString("zh-CN", {
                              year: "numeric",
                              month: "2-digit",
                              day: "2-digit",
                              hour: "2-digit",
                              minute: "2-digit",
                            })
                          : "—"}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="size-8"
                            onClick={() => setEditTarget(u)}
                          >
                            <Pencil className="size-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="text-destructive hover:text-destructive size-8"
                            disabled={currentUser?.id === u.id}
                            onClick={() => setDeleteTarget(u)}
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>

      {/* 创建用户弹窗 */}
      <CreateUserDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        onSubmit={(payload) => createMutation.mutate(payload)}
        submitting={createMutation.isPending}
      />

      {/* 编辑用户弹窗 */}
      <EditUserDialog
        target={editTarget}
        onOpenChange={(open) => !open && setEditTarget(null)}
        onSubmit={(id, payload) => editMutation.mutate({ id, payload })}
        submitting={editMutation.isPending}
      />

      {/* 删除确认弹窗 */}
      <Dialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>确认删除用户</DialogTitle>
            <DialogDescription>
              确定要删除用户「{deleteTarget?.name}」（@{deleteTarget?.username}
              ）吗？此操作不可撤销。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setDeleteTarget(null)}
            >
              取消
            </Button>
            <Button
              variant="destructive"
              disabled={deleteMutation.isPending}
              onClick={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
            >
              {deleteMutation.isPending && (
                <Loader2 className="size-4 animate-spin" />
              )}
              确认删除
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

// ── 创建用户弹窗 ──

function CreateUserDialog({
  open,
  onOpenChange,
  onSubmit,
  submitting,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (payload: CreateUserPayload) => void
  submitting: boolean
}) {
  const form = useForm<CreateFormValues>({
    resolver: zodResolver(createSchema),
    defaultValues: {
      username: "",
      password: "",
      name: "",
      role: "user",
      status: "active",
      email: "",
      phone: "",
    },
  })

  // 每次打开时重置表单
  const handleOpenChange = (v: boolean) => {
    if (v) {
      form.reset({
        username: "",
        password: "",
        name: "",
        role: "user",
        status: "active",
        email: "",
        phone: "",
      })
    }
    onOpenChange(v)
  }

  // 将表单值转换为 CreateUserPayload（空字符串可选字段转为 undefined）
  const handleFormSubmit = (values: CreateFormValues) => {
    onSubmit({
      username: values.username,
      password: values.password,
      name: values.name,
      role: values.role,
      status: values.status,
      email: values.email || undefined,
      phone: values.phone || undefined,
    })
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>新建用户</DialogTitle>
          <DialogDescription>
            创建一个新的管理员或用户账号。密码至少 6 位。
          </DialogDescription>
        </DialogHeader>
        <Form {...form}>
              <form
                onSubmit={form.handleSubmit(handleFormSubmit)}
                className="space-y-4"
              >
            <FormField
              control={form.control}
              name="username"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>用户名</FormLabel>
                  <FormControl>
                    <Input placeholder="3-64 位字母数字下划线" {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                control={form.control}
                name="password"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>密码</FormLabel>
                    <FormControl>
                      <Input
                        type="password"
                        placeholder="至少 6 位"
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="name"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>姓名</FormLabel>
                    <FormControl>
                      <Input placeholder="显示名称" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                control={form.control}
                name="role"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>角色</FormLabel>
                    <Select
                      value={field.value}
                      onValueChange={field.onChange}
                    >
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="user">用户</SelectItem>
                        <SelectItem value="admin">管理员</SelectItem>
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="status"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>状态</FormLabel>
                    <Select
                      value={field.value}
                      onValueChange={field.onChange}
                    >
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="active">正常</SelectItem>
                        <SelectItem value="disabled">禁用</SelectItem>
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                control={form.control}
                name="email"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>邮箱（可选）</FormLabel>
                    <FormControl>
                      <Input
                        type="email"
                        placeholder="user@example.com"
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="phone"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>手机（可选）</FormLabel>
                    <FormControl>
                      <Input placeholder="13800138000" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <DialogFooter className="pt-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenChange(false)}
              >
                取消
              </Button>
              <Button type="submit" disabled={submitting}>
                {submitting && <Loader2 className="size-4 animate-spin" />}
                创建用户
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}

// ── 编辑用户弹窗 ──

function EditUserDialog({
  target,
  onOpenChange,
  onSubmit,
  submitting,
}: {
  target: IndustryUser | null
  onOpenChange: (open: boolean) => void
  onSubmit: (id: string, payload: UpdateUserPayload) => void
  submitting: boolean
}) {
  const form = useForm<EditFormValues>({
    resolver: zodResolver(editSchema),
    defaultValues: {
      name: "",
      role: "user",
      status: "active",
      email: "",
      phone: "",
      password: "",
    },
  })

  // 当 target 变化时填充表单
  useEffect(() => {
    if (target) {
      form.reset({
        name: target.name,
        role: target.role,
        status: target.status,
        email: target.email,
        phone: target.phone,
        password: "",
      })
    }
  }, [target, form])

  const handleSubmit = (values: EditFormValues) => {
    if (!target) return
    // 密码为空时不传
    const payload: UpdateUserPayload = {
      name: values.name,
      role: values.role,
      status: values.status,
      email: values.email || undefined,
      phone: values.phone || undefined,
    }
    if (values.password) {
      payload.password = values.password
    }
    onSubmit(target.id, payload)
  }

  return (
    <Dialog
      open={!!target}
      onOpenChange={onOpenChange}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>编辑用户</DialogTitle>
          <DialogDescription>
            修改「{target?.name}」（@{target?.username}）的信息。密码留空表示不修改。
          </DialogDescription>
        </DialogHeader>
        <Form {...form}>
          <form onSubmit={form.handleSubmit(handleSubmit)} className="space-y-4">
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>姓名</FormLabel>
                  <FormControl>
                    <Input {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                control={form.control}
                name="role"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>角色</FormLabel>
                    <Select value={field.value} onValueChange={field.onChange}>
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="user">用户</SelectItem>
                        <SelectItem value="admin">管理员</SelectItem>
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="status"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>状态</FormLabel>
                    <Select value={field.value} onValueChange={field.onChange}>
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="active">正常</SelectItem>
                        <SelectItem value="disabled">禁用</SelectItem>
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                control={form.control}
                name="email"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>邮箱（可选）</FormLabel>
                    <FormControl>
                      <Input type="email" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="phone"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>手机（可选）</FormLabel>
                    <FormControl>
                      <Input {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <FormField
              control={form.control}
              name="password"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>重置密码（可选）</FormLabel>
                  <FormControl>
                    <Input
                      type="password"
                      placeholder="留空表示不修改密码"
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    填写新密码将重置该用户的密码（至少 6 位）
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter className="pt-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenChange(false)}
              >
                取消
              </Button>
              <Button type="submit" disabled={submitting}>
                {submitting && <Loader2 className="size-4 animate-spin" />}
                保存修改
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}
