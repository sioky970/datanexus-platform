import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react"

import {
  getStoredUser,
  setStoredUser,
  clearStoredUser,
  loginAdmin,
  loginUser,
  logout as authLogout,
  getMe,
  isAuthenticated,
  type IndustryUser,
} from "@/lib/auth"

interface AuthContextValue {
  user: IndustryUser | null
  loading: boolean
  loginAsAdmin: (username: string, password: string) => Promise<IndustryUser>
  loginAsUser: (username: string, password: string) => Promise<IndustryUser>
  logout: () => Promise<void>
  refreshUser: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<IndustryUser | null>(() => getStoredUser())
  const [loading, setLoading] = useState(true)

  // 初始化时如果有 token，尝试拉取 /me 验证有效性
  useEffect(() => {
    let cancelled = false
    async function init() {
      if (!isAuthenticated()) {
        setLoading(false)
        return
      }
      try {
        const me = await getMe()
        if (!cancelled) {
          setUser(me)
        }
      } catch {
        // token 无效，清理本地状态
        clearStoredUser()
        if (!cancelled) {
          setUser(null)
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }
    init()
    return () => {
      cancelled = true
    }
  }, [])

  const loginAsAdmin = async (username: string, password: string) => {
    const result = await loginAdmin(username, password)
    setUser(result.user)
    return result.user
  }

  const loginAsUser = async (username: string, password: string) => {
    const result = await loginUser(username, password)
    setUser(result.user)
    return result.user
  }

  const logout = async () => {
    await authLogout()
    setUser(null)
  }

  const refreshUser = async () => {
    const me = await getMe()
    setStoredUser(me)
    setUser(me)
  }

  return (
    <AuthContext.Provider
      value={{ user, loading, loginAsAdmin, loginAsUser, logout, refreshUser }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider")
  }
  return ctx
}
