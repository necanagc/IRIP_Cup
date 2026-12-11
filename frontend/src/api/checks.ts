import { apiClient, unwrapOrThrow } from '@/api/client'
import type { DraftCheckMode, DraftCheckResponse } from '@/api/types'

export async function createDraftCheck(file: File, mode: DraftCheckMode): Promise<DraftCheckResponse> {
  const formData = new FormData()
  formData.append('file', file)
  formData.append('mode', mode)

  const res = await apiClient.POST('/api/v1/checks/draft', {
    // openapi-fetch expects serialized multipart type, FormData works natively at runtime
    body: formData as unknown as { file: string; mode: DraftCheckMode },
  })
  return unwrapOrThrow(res, 'Не удалось запустить черновую проверку')
}

export async function getDraftCheck(checkId: string): Promise<DraftCheckResponse> {
  const res = await apiClient.GET('/api/v1/checks/draft/{checkId}', {
    params: { path: { checkId } },
  })
  return unwrapOrThrow(res, 'Черновая проверка не найдена или срок её хранения истёк')
}
