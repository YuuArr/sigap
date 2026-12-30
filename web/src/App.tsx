import type { ReactNode } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router'
import type { Role } from './api/types'
import { AuthProvider, useAuth } from './auth/AuthContext'
import { Layout } from './components/Layout'
import { Loading } from './components/States'
import { LiveProvider } from './live/LiveContext'
import { homeFor } from './nav'
import { AdminTokenPage } from './pages/AdminTokenPage'
import { DashboardPage } from './pages/DashboardPage'
import { DeviceDetailPage } from './pages/DeviceDetailPage'
import { DevicesPage } from './pages/DevicesPage'
import { LoginPage } from './pages/LoginPage'
import { MyPage } from './pages/MyPage'
import { NewTicketPage } from './pages/NewTicketPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { TicketDetailPage } from './pages/TicketDetailPage'
import { TicketsPage } from './pages/TicketsPage'

function RequireAuth({ children }: { children: ReactNode }) {
  const { user } = useAuth()
  const location = useLocation()
  if (user === undefined) return <Loading label="Memeriksa sesi…" />
  if (user === null) {
    return <Navigate to="/masuk" replace state={{ from: location.pathname + location.search }} />
  }
  return <LiveProvider>{children}</LiveProvider>
}

/** Only renders children for the given roles; others go to their home page. */
function Only({ roles, children }: { roles: Role[]; children: ReactNode }) {
  const { user } = useAuth()
  if (!user) return null
  if (!roles.includes(user.role)) return <Navigate to={homeFor(user.role)} replace />
  return children
}

const STAFF: Role[] = ['teknisi', 'admin']

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/masuk" element={<LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <Layout />
          </RequireAuth>
        }
      >
        <Route index element={<Only roles={STAFF}><DashboardPage /></Only>} />
        <Route path="perangkat" element={<Only roles={STAFF}><DevicesPage /></Only>} />
        <Route path="perangkat/:id" element={<Only roles={STAFF}><DeviceDetailPage /></Only>} />
        <Route path="tiket" element={<TicketsPage />} />
        <Route path="tiket/baru" element={<NewTicketPage />} />
        <Route path="tiket/:id" element={<TicketDetailPage />} />
        <Route path="saya" element={<Only roles={['karyawan']}><MyPage /></Only>} />
        <Route path="admin/token" element={<Only roles={['admin']}><AdminTokenPage /></Only>} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </BrowserRouter>
  )
}
