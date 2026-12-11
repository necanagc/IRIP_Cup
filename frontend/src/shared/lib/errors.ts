export interface ApiErrorPayload {
  code?: string
  message?: string
  details?: Record<string, unknown>
}

export class ApiRequestError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiRequestError'
    this.status = status
    this.code = code
  }
}

export function extractApiError(error: unknown, fallback = 'Произошла ошибка при обращении к серверу'): ApiRequestError {
  if (error instanceof ApiRequestError) return error
  if (error && typeof error === 'object') {
    const payload = error as ApiErrorPayload & { status?: number }
    if (typeof payload.message === 'string' && payload.message.trim() !== '') {
      return new ApiRequestError(
        typeof payload.status === 'number' ? payload.status : 500,
        typeof payload.code === 'string' ? payload.code : 'UNKNOWN_ERROR',
        payload.message,
      )
    }
  }
  if (error instanceof Error && error.message) {
    return new ApiRequestError(500, 'CLIENT_ERROR', error.message)
  }
  return new ApiRequestError(500, 'UNKNOWN_ERROR', fallback)
}
