import { useQuery } from '@tanstack/react-query'
import * as adminApi from '@/api/admin'
import { queryKeys } from '@/api/queryKeys'
import { useAuthActions, useAuthState } from '@/app/auth/AuthContext'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell, type NavTab } from '@/shared/components/AppShell'
import { extractApiError } from '@/shared/lib/errors'
import { formatDeadline, formatPercent } from '@/shared/lib/format'

const adminTabs: NavTab[] = [{ to: '/admin/stats', label: 'Сводная статистика' }]

function ProgressBar({ percent, colorClass }: { percent: number | null; colorClass: string }) {
  if (percent === null) return null
  const clamped = Math.min(100, Math.max(0, percent))
  return (
    <div className="h-2 w-24 shrink-0 overflow-hidden rounded-full bg-[#E9ECEF]">
      <div className={`h-full rounded-full ${colorClass}`} style={{ width: `${clamped}%` }} />
    </div>
  )
}

export function AdminDashboardPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()

  const statsQuery = useQuery({
    queryKey: queryKeys.adminStats,
    queryFn: adminApi.getAdminStats,
  })

  const stats = statsQuery.data

  return (
    <AppShell
      tabs={adminTabs}
      userDisplayName={user?.display_name}
      userSubtitle="Администратор"
      onLogout={logout}
    >
      <div className="space-y-5">
        <div>
          <h1 className="text-[22px] font-bold text-[#212529] text-balance">
            Сводная статистика{stats ? ` — ${stats.topic_title}` : ''}
          </h1>
          {stats ? (
            <p className="mt-1 text-xs text-[#6C757D] tabular-nums">
              Дедлайн приёма: {formatDeadline(stats.deadline_at)}
            </p>
          ) : null}
        </div>

        {statsQuery.isLoading ? (
          <p className="text-sm text-[#6C757D]">Загрузка статистики…</p>
        ) : statsQuery.isError ? (
          <AlertBanner variant="error" title="Ошибка" role="alert">
            {extractApiError(statsQuery.error).message}
          </AlertBanner>
        ) : stats ? (
          <>
            <div className="grid grid-cols-1 divide-y divide-[#DEE2E6] rounded-md border border-[#DEE2E6] bg-white sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-4 lg:divide-x">
              <div className="space-y-1 p-5 sm:px-7">
                <p className="text-[28px] font-bold text-[#212529] tabular-nums">
                  {stats.overall.total_students}
                </p>
                <p className="text-xs font-medium text-[#6C757D] tabular-nums">
                  Всего студентов · оценено {stats.overall.evaluated_count} работ
                </p>
              </div>

              <div className="space-y-1 p-5 sm:px-7">
                <p className="text-[28px] font-bold text-[#2B509A] tabular-nums">
                  {formatPercent(stats.overall.submitted_percent)}
                </p>
                <p className="text-xs font-medium text-[#6C757D] tabular-nums">
                  Сдали работы ({stats.overall.submitted_count} из {stats.overall.total_students})
                </p>
              </div>

              <div className="space-y-1 p-5 sm:px-7">
                <p className="text-[28px] font-bold text-[#157347] tabular-nums">
                  {formatPercent(stats.overall.gost_passed_percent)}
                </p>
                <p className="text-xs font-medium text-[#6C757D] tabular-nums">
                  Соответствуют ГОСТ ({stats.overall.gost_passed_count} из {stats.overall.submitted_count})
                </p>
              </div>

              <div className="space-y-1 p-5 sm:px-7">
                <p className="text-[28px] font-bold text-[#495057] tabular-nums">
                  {formatPercent(stats.overall.average_ai_percent)}
                </p>
                <p className="text-xs font-medium text-[#6C757D] tabular-nums">
                  Средний ИИ-индикатор ({stats.overall.ai_checked_count} проверено)
                </p>
              </div>
            </div>

            <section className="space-y-4 rounded-md border border-[#DEE2E6] bg-white p-5 sm:p-6">
              <h2 className="text-base font-bold text-[#212529]">Статистика по учебным группам</h2>

              {stats.groups.length === 0 ? (
                <p className="text-sm text-[#6C757D]">Нет данных по учебным группам.</p>
              ) : (
                <>
                  <div className="hidden overflow-x-auto rounded-md border border-[#DEE2E6] md:block">
                    <table className="w-full border-collapse text-left text-sm">
                      <thead className="bg-[#F3F4F6] text-[11px] font-bold uppercase text-[#6C757D]">
                        <tr>
                          <th className="px-5 py-2.5">Учебная группа</th>
                          <th className="px-5 py-2.5">Студентов</th>
                          <th className="px-5 py-2.5">Сдали работы (%)</th>
                          <th className="px-5 py-2.5">ГОСТ 7.32 (%)</th>
                          <th className="px-5 py-2.5">Средний ИИ (%)</th>
                          <th className="px-5 py-2.5">Оценено</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[#E5E8EB] bg-white">
                        {stats.groups.map((group) => {
                          const m = group.metrics
                          return (
                            <tr key={group.group_name}>
                              <td className="px-5 py-3.5 font-semibold text-[#212529]">
                                {group.group_name}
                              </td>
                              <td className="px-5 py-3.5 tabular-nums text-[#212529]">
                                {m.total_students}
                              </td>
                              <td className="px-5 py-3.5">
                                <div className="flex items-center gap-2.5 tabular-nums">
                                  <ProgressBar percent={m.submitted_percent} colorClass="bg-[#2B509A]" />
                                  <span className="font-semibold text-[#2B509A]">
                                    {formatPercent(m.submitted_percent)}
                                  </span>
                                  <span className="text-xs text-[#6C757D]">({m.submitted_count})</span>
                                </div>
                              </td>
                              <td className="px-5 py-3.5">
                                <div className="flex items-center gap-2.5 tabular-nums">
                                  <ProgressBar percent={m.gost_passed_percent} colorClass="bg-[#157347]" />
                                  <span className="font-semibold text-[#157347]">
                                    {formatPercent(m.gost_passed_percent)}
                                  </span>
                                  {m.gost_passed_percent !== null ? (
                                    <span className="text-xs text-[#6C757D]">({m.gost_passed_count})</span>
                                  ) : null}
                                </div>
                              </td>
                              <td className="px-5 py-3.5 tabular-nums text-[#212529]">
                                {formatPercent(m.average_ai_percent)}
                                {m.average_ai_percent !== null ? (
                                  <span className="ml-1.5 text-xs text-[#6C757D]">
                                    ({m.ai_checked_count} проверено)
                                  </span>
                                ) : null}
                              </td>
                              <td className="px-5 py-3.5 tabular-nums text-[#212529]">
                                {m.evaluated_count} / {m.submitted_count}
                              </td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
                  </div>

                  <ul className="divide-y divide-[#E5E8EB] rounded-md border border-[#DEE2E6] bg-white md:hidden">
                    {stats.groups.map((group) => {
                      const m = group.metrics
                      return (
                        <li key={group.group_name} className="space-y-1.5 p-4 text-sm">
                          <div className="flex items-center justify-between">
                            <span className="font-bold text-[#212529]">{group.group_name}</span>
                            <span className="text-xs text-[#6C757D] tabular-nums">
                              Студентов: {m.total_students}
                            </span>
                          </div>
                          <div className="grid grid-cols-2 gap-1 text-xs text-[#6C757D] tabular-nums">
                            <span>Сдали: {formatPercent(m.submitted_percent)} ({m.submitted_count})</span>
                            <span>ГОСТ: {formatPercent(m.gost_passed_percent)}</span>
                            <span>Средний ИИ: {formatPercent(m.average_ai_percent)}</span>
                            <span>Оценено: {m.evaluated_count} / {m.submitted_count}</span>
                          </div>
                        </li>
                      )
                    })}
                  </ul>
                </>
              )}
            </section>
          </>
        ) : null}
      </div>
    </AppShell>
  )
}
