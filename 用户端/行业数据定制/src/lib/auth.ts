/**
 * 行业数据认证与用户管理 API
 *
 * 管理员与用户使用各自独立的登录端点：
 * - 管理员：POST /api/admin/auth/login（拒绝 role=user）
 * - 用户：  POST /api/user/auth/login（拒绝 role=admin）
 *
 * 刷新 token 两个端点共用同一 handler，使用 /api/admin/auth/refresh 即可。
 * 登出端点有角色校验，需根据当前用户角色调用对应端点。
 */

import { apiFetch, apiJSON, setTokens, clearTokens, getAuthToken } from "./api"

// ── 类型 ──

export interface IndustryUser {
  id: string
  username: string
  name: string
  role: "admin" | "user"
  status: "active" | "disabled"
  email: string
  phone: string
  mustChangePassword: boolean
  createdAt?: string
  updatedAt?: string
}

export interface LoginResult {
  token: string
  refreshToken: string
  expiresAt: string
  refreshExpiresAt: string
  user: IndustryUser
}

export interface UserListResult {
  rows: IndustryUser[]
}

// ── localStorage 用户信息 ──

const USER_KEY = "industry-user"

export function getStoredUser(): IndustryUser | null {
  const raw = localStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as IndustryUser
  } catch {
    return null
  }
}

export function setStoredUser(user: IndustryUser) {
  localStorage.setItem(USER_KEY, JSON.stringify(user))
}

export function clearStoredUser() {
  localStorage.removeItem(USER_KEY)
}

// ── 登录 / 登出 / 刷新 ──

/**
 * 管理员登录
 */
export async function loginAdmin(
  username: string,
  password: string
): Promise<LoginResult> {
  const result = await apiJSON<LoginResult>("/api/admin/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  })
  setTokens(result.token, result.refreshToken)
  setStoredUser(result.user)
  return result
}

/**
 * 用户登录
 */
export async function loginUser(
  username: string,
  password: string
): Promise<LoginResult> {
  const result = await apiJSON<LoginResult>("/api/user/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  })
  setTokens(result.token, result.refreshToken)
  setStoredUser(result.user)
  return result
}

/**
 * 登出（根据当前用户角色调用对应端点）
 */
export async function logout(): Promise<void> {
  const user = getStoredUser()
  const endpoint =
    user?.role === "admin" ? "/api/admin/auth/logout" : "/api/user/auth/logout"
  try {
    await apiFetch(endpoint, { method: "POST" })
  } finally {
    clearTokens()
    clearStoredUser()
  }
}

/**
 * 获取当前登录用户信息（从后端拉取权威数据）
 */
export async function getMe(): Promise<IndustryUser> {
  const user = getStoredUser()
  const endpoint =
    user?.role === "admin" ? "/api/admin/auth/me" : "/api/user/auth/me"
  const me = await apiJSON<IndustryUser>(endpoint)
  setStoredUser(me)
  return me
}

// ── 用户管理 CRUD（仅管理员）──

export interface CreateUserPayload {
  username: string
  password: string
  name: string
  role?: "admin" | "user"
  status?: "active" | "disabled"
  email?: string
  phone?: string
}

export type UpdateUserPayload = Partial<{
  name: string
  role: "admin" | "user"
  status: "active" | "disabled"
  email: string
  phone: string
  password: string
}>

export async function listUsers(): Promise<IndustryUser[]> {
  const result = await apiJSON<UserListResult>("/api/admin/users")
  return result.rows
}

export async function createUser(payload: CreateUserPayload): Promise<IndustryUser> {
  return apiJSON<IndustryUser>("/api/admin/users", {
    method: "POST",
    body: JSON.stringify(payload),
  })
}

export async function updateUser(
  id: string,
  payload: UpdateUserPayload
): Promise<IndustryUser> {
  return apiJSON<IndustryUser>(`/api/admin/users/${id}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  })
}

export async function deleteUser(id: string): Promise<void> {
  await apiJSON<{ message: string }>(`/api/admin/users/${id}`, {
    method: "DELETE",
  })
}

// ── 认证状态检查 ──

export function isAuthenticated(): boolean {
  return !!getAuthToken()
}
