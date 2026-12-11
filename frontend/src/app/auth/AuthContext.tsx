import { useCallback, useEffect, useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import * as authApi from '@/api/auth'
import { setAccessToken, setOnUnauthorized } from '@/api/client'
import type { LoginRequest, User } from '@/api/types'
import {
  AuthActionsContext,
  AuthStateContext,
  type AuthActions,
  type AuthState,
} from '@/app/auth/useAuth'

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient()
  const [user, setUser] = useState<User | null>(null)
  const [isBootstrapping, setIsBootstrapping] = useState(true)

  useEffect(() => {
    setOnUnauthorized(() => {
      void queryClient.cancelQueries()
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
      await queryClient.cancelQueries()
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
