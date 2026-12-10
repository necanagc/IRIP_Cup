import { apiClient, unwrapOrThrow } from '@/api/client'
import type { Topic } from '@/api/types'

export async function getTopic(): Promise<Topic> {
  const res = await apiClient.GET('/api/v1/topic')
  return unwrapOrThrow(res, 'Не удалось загрузить информацию о топике')
}
