import { useQuery } from '@tanstack/react-query'
import { Calendar } from 'lucide-react'
import * as adminApi from '@/api/admin'
import { queryKeys } from '@/api/queryKeys'
import { useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell, type NavTab } from '@/shared/components/AppShell'
import { LoadingSkeleton } from '@/shared/components/LoadingSkeleton'
import { ProgressBar } from '@/shared/components/ProgressBar'
import { extractApiError } from '@/shared/lib/errors'
import { formatDeadline, formatPercent } from '@/shared/lib/format'

const adminTabs: NavTab[] = [{ to: '/admin/stats', label: 'Сводная статистика' }]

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
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <h1 className="text-[22px] font-bold text-sdo-text text-balance">
            Сводная статистика{stats ? ` — ${stats.topic_title}` : ''}
          </h1>
          {stats ? (
            <div className="inline-flex w-fit items-center gap-2 rounded-md border border-sdo-border bg-white px-3.5 py-2 text-sm font-medium text-sdo-text tabular-nums">
              <Calendar className="size-4 shrink-0 text-sdo-blue" aria-hidden="true" />
              <span>Срок сдачи: {formatDeadline(stats.deadline_at)}</span>
            </div>
          ) : null}
        </div>

        {statsQuery.isLoading ? (
          <div className="rounded-md border border-sdo-border bg-white p-6">
            <LoadingSkeleton lines={5} />
          </div>
        ) : statsQuery.isError ? (
          <AlertBanner variant="error" title="Ошибка" role="alert">
            {extractApiError(statsQuery.error).message}
          </AlertBanner>
        ) : stats ? (
          <>
            <div className="grid grid-cols-1 gap-px overflow-hidden rounded-md border border-sdo-border bg-sdo-border sm:grid-cols-2 lg:grid-cols-4">
              <div className="space-y-1 bg-white p-5 sm:px-7">
                <p className="text-[28px] font-bold text-sdo-text tabular-nums">
                  {stats.overall.total_students}
                </p>
                <p className="text-xs font-medium text-sdo-muted tabular-nums">
                  Всего студентов
                </p>
                <p className="text-xs text-sdo-muted tabular-nums">
                  Оценено работ: {stats.overall.evaluated_count}
                </p>
              </div>

              <div className="space-y-1 bg-white p-5 sm:px-7">
                <p className="text-[28px] font-bold text-sdo-blue tabular-nums">
                  {formatPercent(stats.overall.submitted_percent)}
                </p>
                <p className="text-xs font-medium text-sdo-muted tabular-nums">
                  Сдали работы ({stats.overall.submitted_count} из {stats.overall.total_students})
                </p>
              </div>

              <div className="space-y-1 bg-white p-5 sm:px-7">
                <p className="text-[28px] font-bold text-sdo-text tabular-nums">
                  {formatPercent(stats.overall.gost_passed_percent)}
                </p>
                <p className="text-xs font-medium text-sdo-muted tabular-nums">
                  Соответствуют ГОСТ ({stats.overall.gost_passed_count} из {stats.overall.submitted_count})
                </p>
              </div>

              <div className="space-y-1 bg-white p-5 sm:px-7">
                <p className="text-[28px] font-bold text-[#495057] tabular-nums">
                  {formatPercent(stats.overall.average_ai_percent)}
                </p>
                <p className="text-xs font-medium text-sdo-muted tabular-nums">
                  Средний ИИ-индикатор ({stats.overall.ai_checked_count} проверено)
                </p>
              </div>
            </div>

            <section className="space-y-4 rounded-md border border-sdo-border bg-white p-5 sm:p-6">
              <h2 className="text-base font-bold text-sdo-text">Статистика по учебным группам</h2>

              {stats.groups.length === 0 ? (
                <p className="text-sm text-sdo-muted">Нет данных по учебным группам.</p>
              ) : (
                <>
                  <div className="hidden overflow-x-auto rounded-md border border-sdo-border md:block">
                    <table className="w-full border-collapse text-left text-sm">
                      <thead className="bg-sdo-surface-subtle text-[11px] font-bold uppercase text-sdo-muted">
                        <tr>
                          <th className="px-5 py-2.5">Учебная группа</th>
                          <th className="px-5 py-2.5">Студентов</th>
                          <th className="px-5 py-2.5">Сдали работы</th>
                          <th className="px-5 py-2.5">ГОСТ 7.32</th>
                          <th className="px-5 py-2.5">Средний ИИ</th>
                          <th className="px-5 py-2.5">Оценено</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[#E5E8EB] bg-white">
                        {stats.groups.map((group) => {
                          const m = group.metrics
                          return (
                            <tr key={group.group_name}>
                              <td className="px-5 py-3.5 font-semibold text-sdo-text">
                                {group.group_name}
                              </td>
                              <td className="px-5 py-3.5 tabular-nums text-sdo-text">
                                {m.total_students}
                              </td>
                              <td className="px-5 py-3.5">
                                <div className="flex items-center gap-2.5 tabular-nums">
                                  <ProgressBar percent={m.submitted_percent} colorClass="bg-sdo-blue" className="w-24 shrink-0" />
                                  <span className="font-semibold text-sdo-blue">
                                    {formatPercent(m.submitted_percent)}
                                  </span>
                                  <span className="text-xs text-sdo-muted">({m.submitted_count})</span>
                                </div>
                              </td>
                              <td className="px-5 py-3.5">
                                <div className="flex items-center gap-2.5 tabular-nums">
                                  <ProgressBar percent={m.gost_passed_percent} colorClass="bg-sdo-blue" className="w-24 shrink-0" />
                                  <span className="font-semibold text-sdo-text">
                                    {formatPercent(m.gost_passed_percent)}
                                  </span>
                                  {m.gost_passed_percent !== null ? (
                                    <span className="text-xs text-sdo-muted">({m.gost_passed_count})</span>
                                  ) : null}
                                </div>
                              </td>
                              <td className="px-5 py-3.5">
                                <div className="flex items-center gap-2.5 tabular-nums">
                                  <ProgressBar
                                    percent={m.average_ai_percent}
                                    colorClass={
                                      m.average_ai_percent !== null && m.average_ai_percent >= 50
                                        ? 'bg-[#D9A441]'
                                        : 'bg-[#6C757D]'
                                    }
                                    className="w-20 shrink-0"
                                  />
                                  <span className="font-medium text-sdo-text">
                                    {formatPercent(m.average_ai_percent)}
                                  </span>
                                  {m.average_ai_percent !== null ? (
                                    <span className="text-xs text-sdo-muted">
                                      ({m.ai_checked_count})
                                    </span>
                                  ) : null}
                                </div>
                              </td>
                              <td className="px-5 py-3.5 tabular-nums text-sdo-text">
                                {m.evaluated_count} / {m.submitted_count}
                              </td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
                  </div>

                  <ul className="divide-y divide-[#E5E8EB] rounded-md border border-sdo-border bg-white md:hidden">
                    {stats.groups.map((group) => {
                      const m = group.metrics
                      return (
                        <li key={group.group_name} className="space-y-1.5 p-4 text-sm">
                          <div className="flex items-center justify-between">
                            <span className="font-bold text-sdo-text">{group.group_name}</span>
                            <span className="text-xs text-sdo-muted tabular-nums">
                              Студентов: {m.total_students}
                            </span>
                          </div>
                          <div className="grid grid-cols-2 gap-1 text-xs text-sdo-muted tabular-nums">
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
