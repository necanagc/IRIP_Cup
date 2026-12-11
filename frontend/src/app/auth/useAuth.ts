import { createContext, useContext } from 'react'
import type { LoginRequest, User, UserRole } from '@/api/types'

export interface AuthState {
  user: User | null
  isBootstrapping: boolean
}

export interface AuthActions {
  login: (credentials: LoginRequest) => Promise<User>
  logout: () => Promise<void>
}

export const AuthStateContext = createContext<AuthState | null>(null)
export const AuthActionsContext = createContext<AuthActions | null>(null)

export function getHomeRouteForRole(role: UserRole): string {
  switch (role) {
    case 'student':
      return '/student/draft'
    case 'teacher':
      return '/teacher/submissions'
    case 'admin':
      return '/admin/stats'
  }
}

export function useAuthState(): AuthState {
  const ctx = useContext(AuthStateContext)
  if (!ctx) throw new Error('useAuthState must be used within AuthProvider')
  return ctx
}

export function useAuthActions(): AuthActions {
  const ctx = useContext(AuthActionsContext)
  if (!ctx) throw new Error('useAuthActions must be used within AuthProvider')
  return ctx
}
