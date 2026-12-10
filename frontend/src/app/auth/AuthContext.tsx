import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react'
import { useQueryClient } from '@tanstack/react-query'
import * as authApi from '@/api/auth'
import { setAccessToken, setOnUnauthorized } from '@/api/client'
import type { LoginRequest, User, UserRole } from '@/api/types'

interface AuthState {
  user: User | null
  isBootstrapping: boolean
}

interface AuthActions {
  login: (credentials: LoginRequest) => Promise<User>
  logout: () => Promise<void>
}

const AuthStateContext = createContext<AuthState | null>(null)
const AuthActionsContext = createContext<AuthActions | null>(null)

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

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient()
  const [user, setUser] = useState<User | null>(null)
  const [isBootstrapping, setIsBootstrapping] = useState(true)

  useEffect(() => {
    setOnUnauthorized(() => {
      setAccessToken(null)
      setUser(null)
      queryClient.clear()
    })
    return () => setOnUnauthorized(null)
  }, [queryClient])

  useEffect(() => {
    let active = true
    authApi
      .refreshToken()
      .then((res) => {
        if (!active) return
        setAccessToken(res.access_token)
        setUser(res.user)
      })
      .catch(() => {
        if (!active) return
        setAccessToken(null)
        setUser(null)
      })
      .finally(() => {
        if (active) setIsBootstrapping(false)
      })
    return () => {
      active = false
    }
  }, [])

  const login = useCallback(async (credentials: LoginRequest) => {
    const res = await authApi.login(credentials)
    setAccessToken(res.access_token)
    setUser(res.user)
    return res.user
  }, [])

  const logout = useCallback(async () => {
    try {
      await authApi.logout()
    } finally {
      setAccessToken(null)
      setUser(null)
      queryClient.clear()
    }
  }, [queryClient])

  const stateValue = useMemo<AuthState>(() => ({ user, isBootstrapping }), [user, isBootstrapping])
  const actionsValue = useMemo<AuthActions>(() => ({ login, logout }), [login, logout])

  return (
    <AuthActionsContext.Provider value={actionsValue}>
      <AuthStateContext.Provider value={stateValue}>{children}</AuthStateContext.Provider>
    </AuthActionsContext.Provider>
  )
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
