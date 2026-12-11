import { apiClient, unwrapOrThrow } from '@/api/client'
import type { AdminDashboardStats } from '@/api/types'

export async function getAdminStats(): Promise<AdminDashboardStats> {
  const res = await apiClient.GET('/api/v1/admin/stats')
  return unwrapOrThrow(res, 'Не удалось загрузить статистику')
}
