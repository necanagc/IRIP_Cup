import { Link, Navigate, Outlet } from 'react-router-dom'
import type { UserRole } from '@/api/types'
import { getHomeRouteForRole, useAuthActions, useAuthState } from '@/app/auth/AuthContext'
import { AppShell } from '@/shared/components/AppShell'

interface ProtectedRouteProps {
  allowedRoles: UserRole[]
}

export function ProtectedRoute({ allowedRoles }: ProtectedRouteProps) {
  const { user, isBootstrapping } = useAuthState()
  const { logout } = useAuthActions()

  if (isBootstrapping) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[#F8F9FA] text-sm text-[#6C757D]">
        Загрузка сессии…
      </div>
    )
  }

  if (!user) {
    return <Navigate to="/login" replace />
  }

  if (!allowedRoles.includes(user.role)) {
    return (
      <AppShell
        userDisplayName={user.display_name}
        userSubtitle={user.group_name ?? undefined}
        onLogout={logout}
      >
        <div className="mx-auto max-w-lg space-y-4 rounded-md border border-[#DEE2E6] bg-white p-6">
          <h1 className="text-xl font-bold text-[#212529]">Доступ ограничен (403)</h1>
          <p className="text-sm text-[#6C757D] text-pretty">
            У вашей учётной записи нет прав для просмотра этого раздела.
          </p>
          <Link
            to={getHomeRouteForRole(user.role)}
            className="inline-flex h-9 items-center rounded bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A]"
          >
            Перейти в свой раздел
          </Link>
        </div>
      </AppShell>
    )
  }

  return <Outlet />
}
