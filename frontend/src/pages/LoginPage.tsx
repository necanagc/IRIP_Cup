import { useId, useState } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { getHomeRouteForRole, useAuthActions, useAuthState } from '@/app/auth/AuthContext'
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
    <AppShell rightHint="Автономный сервис нормоконтроля · РТУ МИРЭА">
      <div className="mx-auto mt-10 max-w-[420px] rounded-md border border-[#DEE2E6] bg-white p-6 sm:mt-16 sm:p-8">
        <h1 className="text-[22px] font-bold text-[#212529] text-balance">Вход в систему</h1>
        <p className="mt-1 text-sm text-[#6C757D] text-pretty">
          Учебная учётная запись (студент, преподаватель или администратор)
        </p>

        <form onSubmit={handleSubmit} noValidate className="mt-6 space-y-4">
          <div className="space-y-1.5">
            <label htmlFor={loginInputId} className="block text-sm font-semibold text-[#212529]">
              Логин
            </label>
            <input
              id={loginInputId}
              type="text"
              autoComplete="username"
              required
              value={loginValue}
              onChange={(e) => setLoginValue(e.target.value)}
              aria-invalid={errorMessage ? true : undefined}
              aria-describedby={errorMessage ? errorId : undefined}
              placeholder="Например, student_01"
              className="h-10 w-full rounded border border-[#CED4DA] bg-white px-3 text-sm text-[#212529] placeholder:text-[#6C757D] focus:border-[#2B509A] focus:outline-none"
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor={passwordInputId} className="block text-sm font-semibold text-[#212529]">
              Пароль
            </label>
            <input
              id={passwordInputId}
              type="password"
              autoComplete="current-password"
              required
              value={passwordValue}
              onChange={(e) => setPasswordValue(e.target.value)}
              aria-invalid={errorMessage ? true : undefined}
              aria-describedby={errorMessage ? errorId : undefined}
              placeholder="••••••••"
              className="h-10 w-full rounded border border-[#CED4DA] bg-white px-3 text-sm text-[#212529] placeholder:text-[#6C757D] focus:border-[#2B509A] focus:outline-none"
            />
          </div>

          {errorMessage ? (
            <p id={errorId} role="alert" className="text-sm font-medium text-[#B91C1C]">
              {errorMessage}
            </p>
          ) : null}

          <button
            type="submit"
            disabled={isSubmitting}
            className="inline-flex h-10 w-full items-center justify-center rounded bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#2B509A] disabled:cursor-not-allowed disabled:opacity-60"
          >
            {isSubmitting ? 'Вход…' : 'Войти'}
          </button>
        </form>

        <p className="mt-5 text-xs text-[#6C757D] text-pretty">
          Проверка ГОСТ 7.32 и ИИ-индикатор работают полностью локально без отправки файлов наружу.
        </p>

        {import.meta.env.DEV && import.meta.env.VITE_ENABLE_MOCKS === 'true' ? (
          <div className="mt-5 border-t border-[#DEE2E6] pt-4">
            <p className="mb-2 text-[11px] font-semibold uppercase text-[#6C757D]">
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
                  className="h-8 rounded border border-[#CED4DA] bg-[#F8F9FA] px-2 text-xs font-medium text-[#212529] hover:bg-[#E9ECEF]"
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
