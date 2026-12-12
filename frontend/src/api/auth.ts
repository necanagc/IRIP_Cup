import { apiClient, unwrapOrThrow } from '@/api/client'
import type { AuthTokenResponse, LoginRequest, User } from '@/api/types'

export async function login(body: LoginRequest): Promise<AuthTokenResponse> {
  const res = await apiClient.POST('/api/v1/auth/login', { body })
  return unwrapOrThrow(res, 'Неверный логин или пароль')
}

export async function refreshToken(): Promise<AuthTokenResponse> {
  const res = await apiClient.POST('/api/v1/auth/refresh')
  return unwrapOrThrow(res, 'Сессия истекла')
}

export async function logout(): Promise<void> {
  await apiClient.POST('/api/v1/auth/logout')
}

export async function getMe(): Promise<User> {
  const res = await apiClient.GET('/api/v1/auth/me')
  return unwrapOrThrow(res, 'Не удалось получить профиль пользователя')
}
