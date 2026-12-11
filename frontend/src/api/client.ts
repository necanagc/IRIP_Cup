import createClient, { type Middleware } from 'openapi-fetch'
import type { paths } from '@/api/generated/schema'
import { ApiRequestError } from '@/shared/lib/errors'
import type { AuthTokenResponse } from '@/api/types'

function resolveBaseUrl(): string {
  const raw = (import.meta.env.VITE_API_URL as string | undefined)?.trim() ?? ''
  if (!raw || raw === '/api/v1' || raw === '/api/v1/') {
    return ''
  }
  return raw.replace(/\/api\/v1\/?$/, '').replace(/\/$/, '')
}

export const API_BASE_URL = resolveBaseUrl()

let accessToken: string | null = null
let onUnauthorizedHandler: (() => void) | null = null
let refreshInFlight: Promise<string | null> | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
}

export function getAccessToken(): string | null {
  return accessToken
}

export function setOnUnauthorized(handler: (() => void) | null) {
  onUnauthorizedHandler = handler
}

async function performSingleFlightRefresh(): Promise<string | null> {
  if (refreshInFlight) {
    return refreshInFlight
  }

  refreshInFlight = (async () => {
    try {
      const response = await fetch(`${API_BASE_URL}/api/v1/auth/refresh`, {
        method: 'POST',
        credentials: 'include',
      })
      if (!response.ok) {
        setAccessToken(null)
        return null
      }
      const data = (await response.json()) as AuthTokenResponse
      setAccessToken(data.access_token)
      return data.access_token
    } catch {
      setAccessToken(null)
      return null
    } finally {
      refreshInFlight = null
    }
  })()

  return refreshInFlight
}

const authMiddleware: Middleware = {
  onRequest({ request }) {
    if (accessToken) {
      request.headers.set('Authorization', `Bearer ${accessToken}`)
    }
    return request
  },
  async onResponse({ request, response }) {
    if (response.status !== 401) {
      return response
    }

    const url = new URL(request.url, window.location.origin)
    if (
      url.pathname.endsWith('/auth/login') ||
      url.pathname.endsWith('/auth/refresh') ||
      url.pathname.endsWith('/auth/logout')
    ) {
      return response
    }

    const nextToken = await performSingleFlightRefresh()
    if (!nextToken) {
      onUnauthorizedHandler?.()
      return response
    }

    const retried = new Request(request, {
      headers: new Headers(request.headers),
    })
    retried.headers.set('Authorization', `Bearer ${nextToken}`)
    return fetch(retried)
  },
}

export const apiClient = createClient<paths>({
  baseUrl: API_BASE_URL,
  credentials: 'include',
  fetch: (...args) => globalThis.fetch(...args),
})

apiClient.use(authMiddleware)

export function unwrapOrThrow<T>(
  result: { data?: T; error?: unknown; response: Response },
  fallbackMessage = 'Ошибка при выполнении запроса',
): T {
  if (result.data !== undefined) {
    return result.data
  }
  const errObj = result.error as { code?: string; message?: string } | undefined
  throw new ApiRequestError(
    result.response.status,
    errObj?.code ?? `HTTP_${result.response.status}`,
    errObj?.message ?? fallbackMessage,
  )
}
