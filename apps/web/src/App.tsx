import { Routes, Route, Navigate, Outlet } from 'react-router-dom'
import { Layout } from '@/components/Layout'
import { HomePage } from '@/modules/links/pages/HomePage'
import { DashboardPage } from '@/modules/links/pages/DashboardPage'
import { LinkDetailPage } from '@/modules/links/pages/LinkDetailPage'
import { LoginPage } from '@/modules/auth/pages/LoginPage'
import { RegisterPage } from '@/modules/auth/pages/RegisterPage'
import { SettingsPage } from '@/modules/auth/pages/SettingsPage'
import { NotFoundPage } from '@/components/NotFoundPage'
import { PrivateLinkPage } from '@/modules/links/pages/PrivateLinkPage'
import { useAuth } from '@/modules/auth/hooks/useAuth'

function ProtectedRoute() {
  const { user, loading } = useAuth()

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="animate-spin rounded-full h-12 w-12 border-4 border-primary-600 border-t-transparent"></div>
      </div>
    )
  }

  if (!user) {
    return <Navigate to="/login" replace />
  }

  return <Outlet />
}

function PublicRoute() {
  const { user, loading } = useAuth()

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="animate-spin rounded-full h-12 w-12 border-4 border-primary-600 border-t-transparent"></div>
      </div>
    )
  }

  if (user) {
    return <Navigate to="/dashboard" replace />
  }

  return <Outlet />
}

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Layout />}>
        <Route index element={<HomePage />} />
        
        {/* Public auth routes */}
        <Route element={<PublicRoute />}>
          <Route path="login" element={<LoginPage />} />
          <Route path="register" element={<RegisterPage />} />
        </Route>
        
        {/* Protected routes */}
        <Route element={<ProtectedRoute />}>
          <Route path="dashboard" element={<DashboardPage />} />
          <Route path="links/:id" element={<LinkDetailPage />} />
          <Route path="settings" element={<SettingsPage />} />
        </Route>
        
        {/* Private link intermediate page (no auth required, but needs fragment key) */}
        <Route path="r/:code" element={<PrivateLinkPage />} />
      </Route>
      
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}