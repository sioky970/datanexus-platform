import { Routes, Route, Navigate } from "react-router-dom"

import { RequireAuth } from "@/components/RequireAuth"
import { AdminLayout } from "@/layouts/AdminLayout"
import { UserLayout } from "@/layouts/UserLayout"
import { RootPage } from "@/pages/RootPage"
import { AdminLogin } from "@/pages/admin/AdminLogin"
import { AdminDashboard } from "@/pages/admin/AdminDashboard"
import { AdminUsers } from "@/pages/admin/AdminUsers"
import { UserLogin } from "@/pages/user/UserLogin"
import { UserDashboard } from "@/pages/user/UserDashboard"
import { MarketIndex } from "@/pages/user/MarketIndex"
import { JdTraffic } from "@/pages/user/JdTraffic"
import { AdPlan } from "@/pages/user/AdPlan"
import { ProductCopy } from "@/pages/user/ProductCopy"
import { SkuMonitor } from "@/pages/user/SkuMonitor"

function App() {
  return (
    <Routes>
      {/* 根路由：根据登录状态重定向 */}
      <Route path="/" element={<RootPage />} />

      {/* 管理员登录页（独立）*/}
      <Route path="/admin/login" element={<AdminLogin />} />

      {/* 管理后台（需 admin 角色）*/}
      <Route
        path="/admin"
        element={
          <RequireAuth role="admin">
            <AdminLayout />
          </RequireAuth>
        }
      >
        <Route index element={<Navigate to="/admin/dashboard" replace />} />
        <Route path="dashboard" element={<AdminDashboard />} />
        <Route path="users" element={<AdminUsers />} />
      </Route>

      {/* 用户登录页（独立）*/}
      <Route path="/user/login" element={<UserLogin />} />

      {/* 用户前台（需 user 角色）*/}
      <Route
        path="/user"
        element={
          <RequireAuth role="user">
            <UserLayout />
          </RequireAuth>
        }
      >
        <Route index element={<Navigate to="/user/dashboard" replace />} />
        <Route path="dashboard" element={<UserDashboard />} />
        <Route path="market-index" element={<MarketIndex />} />
        <Route path="jd-traffic" element={<JdTraffic />} />
        <Route path="ad-plan" element={<AdPlan />} />
        <Route path="product-copy" element={<ProductCopy />} />
        <Route path="sku-monitor" element={<SkuMonitor />} />
      </Route>

      {/* 兜底：未知路由重定向到根 */}
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

export default App
