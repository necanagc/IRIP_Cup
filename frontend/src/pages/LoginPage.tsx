import { Eye, EyeOff } from 'lucide-react'
import { useId, useState } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { getHomeRouteForRole, useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { AppShell } from '@/shared/components/AppShell'
import { extractApiError } from '@/shared/lib/errors'

export function LoginPage() {
  const { user, isBootstrapping } = useAuthState()
  const { login } = useAuthActions()
  const navigate = useNavigate()

  const loginInputId = useId()
  const passwordInputId = useId()
  const errorId = useId()

  const [loginValue, setLoginValue] = useState('')
  const [passwordValue, setPasswordValue] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  if (!isBootstrapping && user) {
    return <Navigate to={getHomeRouteForRole(user.role)} replace />
  }

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (isSubmitting) return

    const trimmedLogin = loginValue.trim()
    if (!trimmedLogin || !passwordValue.trim()) {
      setErrorMessage('Введите логин и пароль')
      return
    }

    setIsSubmitting(true)
    setErrorMessage(null)

    try {
      const signedInUser = await login({ login: trimmedLogin, password: passwordValue })
      navigate(getHomeRouteForRole(signedInUser.role), { replace: true })
    } catch (err) {
      setErrorMessage(extractApiError(err, 'Не удалось выполнить вход').message)
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <AppShell>
      <div className="mx-auto mt-10 max-w-[420px] rounded-md border border-sdo-border bg-white p-6 sm:mt-16 sm:p-8">
        <h1 className="text-[22px] font-bold text-sdo-text text-balance">Вход в систему</h1>

        <form onSubmit={handleSubmit} noValidate className="mt-6 space-y-4">
          <div className="space-y-1.5">
            <label htmlFor={loginInputId} className="block text-sm font-semibold text-sdo-text">
              Логин
            </label>
            <input
              id={loginInputId}
              type="text"
              autoComplete="username"
              maxLength={128}
              required
              value={loginValue}
              onChange={(e) => setLoginValue(e.target.value)}
              aria-invalid={errorMessage ? true : undefined}
              aria-describedby={errorMessage ? errorId : undefined}
              placeholder="Введите логин"
              className="h-10 w-full rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text placeholder:text-sdo-muted focus:border-sdo-blue focus:outline-none"
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor={passwordInputId} className="block text-sm font-semibold text-sdo-text">
              Пароль
            </label>
            <div className="relative">
              <input
                id={passwordInputId}
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                maxLength={256}
                required
                value={passwordValue}
                onChange={(e) => setPasswordValue(e.target.value)}
                aria-invalid={errorMessage ? true : undefined}
                aria-describedby={errorMessage ? errorId : undefined}
                placeholder="••••••••"
                className="h-10 w-full rounded border border-sdo-input-border bg-white pr-10 pl-3 text-sm text-sdo-text placeholder:text-sdo-muted focus:border-sdo-blue focus:outline-none"
              />
              <button
                type="button"
                onClick={() => setShowPassword((v) => !v)}
                aria-label={showPassword ? 'Скрыть пароль' : 'Показать пароль'}
                className="absolute top-1/2 right-2 -translate-y-1/2 rounded p-1 text-sdo-muted hover:text-sdo-text"
              >
                {showPassword ? <EyeOff className="size-4" aria-hidden="true" /> : <Eye className="size-4" aria-hidden="true" />}
              </button>
            </div>
          </div>

          {errorMessage ? (
            <p id={errorId} role="alert" className="text-sm font-medium text-sdo-danger">
              {errorMessage}
            </p>
          ) : null}

          <button
            type="submit"
            disabled={isSubmitting}
            className="inline-flex h-10 w-full items-center justify-center rounded bg-sdo-blue px-4 text-sm font-semibold text-white hover:bg-sdo-blue-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sdo-blue disabled:cursor-not-allowed disabled:opacity-60"
          >
            {isSubmitting ? 'Вход…' : 'Войти'}
          </button>
        </form>

        {import.meta.env.DEV && import.meta.env.VITE_ENABLE_MOCKS === 'true' ? (
          <div className="mt-5 border-t border-sdo-border pt-4">
            <p className="mb-2 text-[11px] font-semibold uppercase text-sdo-muted">
              Dev-режим (моки): быстрый вход
            </p>
            <div className="grid grid-cols-3 gap-2">
              {(
                [
                  { label: 'Студент', cred: 'student' },
                  { label: 'Препод', cred: 'teacher' },
                  { label: 'Админ', cred: 'admin' },
                ] as const
              ).map((preset) => (
                <button
                  key={preset.cred}
                  type="button"
                  onClick={() => {
                    setLoginValue(preset.cred)
                    setPasswordValue(preset.cred)
                    setErrorMessage(null)
                  }}
                  className="h-8 rounded border border-sdo-input-border bg-sdo-surface px-2 text-xs font-medium text-sdo-text hover:bg-[#E9ECEF]"
                >
                  {preset.label}
                </button>
              ))}
            </div>
          </div>
        ) : null}
      </div>
    </AppShell>
  )
}
