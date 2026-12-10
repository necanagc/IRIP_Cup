import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import type { DisplaySubmissionStatus, GostStatus, StudentSubmissionListItem } from '@/api/types'
import { useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { selectTeacherTopicSummary } from '@/features/teacher-review/statsSelector'
import { TeacherSubmissionPanel } from '@/features/teacher-review/TeacherSubmissionPanel'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell, type NavTab } from '@/shared/components/AppShell'
import { cn } from '@/shared/lib/cn'
import { extractApiError } from '@/shared/lib/errors'
import { formatAiProbability, formatDateTime, formatDeadline } from '@/shared/lib/format'

const teacherTabs: NavTab[] = [{ to: '/teacher/submissions', label: 'Работы студентов' }]

const gostShortMeta: Record<GostStatus, { label: string; colorClass: string }> = {
  passed: { label: 'Пройден', colorClass: 'font-medium text-[#157347]' },
  warnings: { label: 'Замечания', colorClass: 'font-medium text-[#9A6700]' },
  failed: { label: 'Замечания', colorClass: 'font-medium text-[#B91C1C]' },
}

export function TeacherSubmissionsPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const { submissionId } = useParams<{ submissionId?: string }>()
  const navigate = useNavigate()

  const [groupFilter, setGroupFilter] = useState<string>('all')
  const [statusFilter, setStatusFilter] = useState<'all' | DisplaySubmissionStatus>('all')
  const [searchQuery, setSearchQuery] = useState<string>('')

  const listQuery = useQuery({
    queryKey: queryKeys.submissionsList,
    queryFn: submissionsApi.listSubmissions,
  })

  const items = listQuery.data?.items ?? []
  const topic = listQuery.data?.topic
  const summary = selectTeacherTopicSummary(items)

  const groups = Array.from(
    new Set(items.map((i) => i.student_group_name).filter((g): g is string => Boolean(g))),
  ).sort()

  const normalizedSearch = searchQuery.trim().toLowerCase()
  const filteredItems = items.filter((item) => {
    if (groupFilter !== 'all' && item.student_group_name !== groupFilter) return false
    if (statusFilter !== 'all' && item.display_status !== statusFilter) return false
    if (
      normalizedSearch &&
      !item.student_display_name.toLowerCase().includes(normalizedSearch) &&
      !(item.student_group_name ?? '').toLowerCase().includes(normalizedSearch)
    ) {
      return false
    }
    return true
  })

  const handleSelectItem = (item: StudentSubmissionListItem) => {
    if (!item.submission_id) return
    navigate(`/teacher/submissions/${item.submission_id}`)
  }

  return (
    <AppShell
      tabs={teacherTabs}
      userDisplayName={user?.display_name}
      userSubtitle="Преподаватель"
      onLogout={logout}
    >
      <div className={cn('grid grid-cols-1 gap-6', submissionId ? 'lg:grid-cols-[1fr_436px]' : '')}>
        <div
          className={cn(
            'space-y-4 rounded-md border border-[#DEE2E6] bg-white p-5 sm:p-6',
            submissionId ? 'hidden md:block' : '',
          )}
        >
          <div className="space-y-1">
            <h1 className="text-xl font-bold text-[#212529] text-balance">
              Работы студентов{topic ? ` — ${topic.title}` : ''}
            </h1>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-[#6C757D] tabular-nums">
              <span>Сдано: {summary.submitted} из {summary.total}</span>
              <span>Ожидают оценки: {summary.ungraded}</span>
              <span>Оценено: {summary.evaluated}</span>
              {topic ? <span>Дедлайн: {formatDeadline(topic.deadline_at)}</span> : null}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <select
              aria-label="Фильтр по учебной группе"
              value={groupFilter}
              onChange={(e) => setGroupFilter(e.target.value)}
              className="h-9 rounded border border-[#CED4DA] bg-white px-3 text-sm text-[#212529] focus:border-[#2B509A] focus:outline-none"
            >
              <option value="all">Все группы</option>
              {groups.map((g) => (
                <option key={g} value={g}>
                  {g}
                </option>
              ))}
            </select>

            <select
              aria-label="Фильтр по статусу сдачи"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value as 'all' | DisplaySubmissionStatus)}
              className="h-9 rounded border border-[#CED4DA] bg-white px-3 text-sm text-[#212529] focus:border-[#2B509A] focus:outline-none"
            >
              <option value="all">Все статусы</option>
              <option value="ungraded">Не оценена</option>
              <option value="evaluated">Оценена</option>
              <option value="not_submitted">Не сдана</option>
            </select>

            <input
              type="search"
              aria-label="Поиск студента по ФИО или группе"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Поиск по ФИО…"
              className="h-9 min-w-[220px] flex-1 rounded border border-[#CED4DA] bg-white px-3 text-sm text-[#212529] placeholder:text-[#6C757D] focus:border-[#2B509A] focus:outline-none sm:max-w-xs"
            />
          </div>

          {listQuery.isLoading ? (
            <p className="py-6 text-sm text-[#6C757D]">Загрузка списка студентов…</p>
          ) : listQuery.isError ? (
            <AlertBanner variant="error" title="Ошибка" role="alert">
              {extractApiError(listQuery.error).message}
            </AlertBanner>
          ) : filteredItems.length === 0 ? (
            <div className="rounded-md border border-[#DEE2E6] bg-[#F8F9FA] px-4 py-6 text-center text-sm text-[#6C757D]">
              По выбранным фильтрам студенты не найдены.
            </div>
          ) : (
            <>
              <div className="hidden overflow-x-auto rounded-md border border-[#DEE2E6] md:block">
                <table className="w-full border-collapse text-left text-sm">
                  <thead className="bg-[#F3F4F6] text-[11px] font-bold uppercase text-[#6C757D]">
                    <tr>
                      <th className="px-4 py-2.5">Студент</th>
                      <th className="px-4 py-2.5">Группа</th>
                      <th className="px-4 py-2.5">Статус</th>
                      <th className="px-4 py-2.5">ГОСТ 7.32</th>
                      <th className="px-4 py-2.5">ИИ %</th>
                      <th className="px-4 py-2.5">Дата загрузки</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#E5E8EB] bg-white">
                    {filteredItems.map((item) => {
                      const isSelected = Boolean(submissionId && item.submission_id === submissionId)
                      const isClickable = Boolean(item.submission_id)

                      return (
                        <tr
                          key={item.student_id}
                          onClick={() => handleSelectItem(item)}
                          className={cn(
                            'transition-colors',
                            isClickable ? 'cursor-pointer hover:bg-[#F8F9FA]' : 'opacity-80',
                            isSelected ? 'bg-[#F4F7FC]' : '',
                          )}
                        >
                          <td className="px-4 py-3 font-medium text-[#212529]">
                            {isClickable ? (
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation()
                                  handleSelectItem(item)
                                }}
                                className={cn(
                                  'text-left hover:underline',
                                  isSelected ? 'font-bold text-[#2B509A]' : 'text-[#212529]',
                                )}
                              >
                                {item.student_display_name}
                              </button>
                            ) : (
                              item.student_display_name
                            )}
                          </td>
                          <td className="px-4 py-3 text-[#6C757D]">{item.student_group_name ?? '—'}</td>
                          <td className="px-4 py-3">
                            <SubmissionStatusPill status={item.display_status} />
                          </td>
                          <td className="px-4 py-3">
                            {item.gost_status ? (
                              <span className={gostShortMeta[item.gost_status].colorClass}>
                                {gostShortMeta[item.gost_status].label}
                              </span>
                            ) : (
                              <span className="text-[#6C757D]">—</span>
                            )}
                          </td>
                          <td
                            className={cn(
                              'px-4 py-3 tabular-nums',
                              item.ai_probability_score !== null && item.ai_probability_score >= 0.5
                                ? 'font-bold text-[#9A6700]'
                                : 'font-medium text-[#212529]',
                            )}
                          >
                            {item.ml_status === 'queued'
                              ? 'В очереди'
                              : formatAiProbability(item.ai_probability_score)}
                          </td>
                          <td className="px-4 py-3 text-xs tabular-nums text-[#6C757D]">
                            {formatDateTime(item.uploaded_at)}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>

              <ul className="divide-y divide-[#E5E8EB] rounded-md border border-[#DEE2E6] bg-white md:hidden">
                {filteredItems.map((item) => (
                  <li key={item.student_id} className="p-4">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <p className="font-semibold text-[#212529]">{item.student_display_name}</p>
                        <p className="text-xs text-[#6C757D]">{item.student_group_name ?? 'Без группы'}</p>
                      </div>
                      <SubmissionStatusPill status={item.display_status} />
                    </div>
                    {item.submission_id ? (
                      <div className="mt-2.5 flex items-center justify-between text-xs text-[#6C757D] tabular-nums">
                        <span>
                          ГОСТ: {item.gost_status ? gostShortMeta[item.gost_status].label : '—'} · ИИ:{' '}
                          {item.ml_status === 'queued'
                            ? 'в очереди'
                            : formatAiProbability(item.ai_probability_score)}
                        </span>
                        <button
                          type="button"
                          onClick={() => handleSelectItem(item)}
                          className="font-semibold text-[#2B509A] underline"
                        >
                          Открыть
                        </button>
                      </div>
                    ) : null}
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>

        {submissionId ? (
          <TeacherSubmissionPanel
            key={submissionId}
            submissionId={submissionId}
            onBack={() => navigate('/teacher/submissions')}
          />
        ) : null}
      </div>
    </AppShell>
  )
}
