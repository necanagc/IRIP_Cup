import { useQuery } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, ArrowUpDown, Calendar } from 'lucide-react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import type { DisplaySubmissionStatus, GostStatus, StudentSubmissionListItem } from '@/api/types'
import { useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { selectTeacherTopicSummary } from '@/features/teacher-review/statsSelector'
import { TeacherSubmissionPanel } from '@/features/teacher-review/TeacherSubmissionPanel'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell, type NavTab } from '@/shared/components/AppShell'
import { LoadingSkeleton } from '@/shared/components/LoadingSkeleton'
import { AI_HIGH_THRESHOLD, AI_REVIEW_THRESHOLD } from '@/shared/lib/aiThresholds'
import { cn } from '@/shared/lib/cn'
import { extractApiError } from '@/shared/lib/errors'
import { formatAiProbability, formatDateTime, formatDeadline } from '@/shared/lib/format'

const teacherTabs: NavTab[] = [{ to: '/teacher/submissions', label: 'Работы студентов' }]

const gostShortMeta: Record<GostStatus, { label: string; colorClass: string }> = {
  passed: { label: 'Пройден', colorClass: 'font-medium text-sdo-text' },
  warnings: { label: 'Замечания', colorClass: 'font-medium text-sdo-warning' },
  failed: { label: 'Ошибки', colorClass: 'font-medium text-sdo-danger' },
}

type SortField = 'student' | 'group' | 'ai' | 'uploaded_at'
type SortDir = 'asc' | 'desc'
type AiFilter = 'all' | 'review' | 'high' | 'queued'

function SortIcon({ active, dir }: { active: boolean; dir: SortDir }) {
  if (!active) return <ArrowUpDown className="size-3.5 opacity-50" aria-hidden="true" />
  return dir === 'asc' ? (
    <ArrowUp className="size-3.5 text-sdo-blue" aria-hidden="true" />
  ) : (
    <ArrowDown className="size-3.5 text-sdo-blue" aria-hidden="true" />
  )
}

export function TeacherSubmissionsPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const { submissionId } = useParams<{ submissionId?: string }>()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const groupFilter = searchParams.get('group') ?? 'all'
  const statusFilter = (searchParams.get('status') as 'all' | DisplaySubmissionStatus | null) ?? 'all'
  const gostFilter = (searchParams.get('gost') as 'all' | GostStatus | null) ?? 'all'
  const aiFilter = (searchParams.get('ai') as AiFilter | null) ?? 'all'
  const searchQuery = searchParams.get('q') ?? ''
  const sortField = (searchParams.get('sort') as SortField | null) ?? 'student'
  const sortDir = (searchParams.get('dir') as SortDir | null) ?? 'asc'

  const updateParam = (key: string, value: string, defaultValue = 'all') => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (!value || value === defaultValue) {
          next.delete(key)
        } else {
          next.set(key, value)
        }
        return next
      },
      { replace: true },
    )
  }

  const listQuery = useQuery({
    queryKey: queryKeys.submissionsList,
    queryFn: () => submissionsApi.listSubmissions(),
    refetchInterval: (query) => {
      const hasQueued = query.state.data?.items.some((item) => item.ml_status === 'queued')
      return hasQueued ? 4000 : false
    },
  })

  const items = listQuery.data?.items ?? []
  const topic = listQuery.data?.topic
  const summary = selectTeacherTopicSummary(items)

  const groups = Array.from(
    new Set(items.map((i) => i.student_group_name).filter((g): g is string => Boolean(g))),
  ).sort()

  const normalizedSearch = searchQuery.trim().toLowerCase()
  const hasActiveFilters =
    groupFilter !== 'all' ||
    statusFilter !== 'all' ||
    gostFilter !== 'all' ||
    aiFilter !== 'all' ||
    normalizedSearch !== ''

  const filteredItems = items
    .filter((item) => {
      if (groupFilter !== 'all' && item.student_group_name !== groupFilter) return false
      if (statusFilter !== 'all' && item.display_status !== statusFilter) return false
      if (gostFilter !== 'all' && item.gost_status !== gostFilter) return false
      if (aiFilter === 'queued' && item.ml_status !== 'queued') return false
      if (aiFilter === 'review' && (item.ai_probability_score === null || item.ai_probability_score < AI_REVIEW_THRESHOLD)) {
        return false
      }
      if (aiFilter === 'high' && (item.ai_probability_score === null || item.ai_probability_score < AI_HIGH_THRESHOLD)) {
        return false
      }
      if (
        normalizedSearch &&
        !item.student_display_name.toLowerCase().includes(normalizedSearch) &&
        !(item.student_group_name ?? '').toLowerCase().includes(normalizedSearch)
      ) {
        return false
      }
      return true
    })
    .sort((a, b) => {
      const factor = sortDir === 'asc' ? 1 : -1
      switch (sortField) {
        case 'student':
          return a.student_display_name.localeCompare(b.student_display_name, 'ru') * factor
        case 'group':
          return (a.student_group_name ?? '').localeCompare(b.student_group_name ?? '', 'ru') * factor
        case 'ai': {
          const sa = a.ai_probability_score ?? -1
          const sb = b.ai_probability_score ?? -1
          return (sa - sb) * factor
        }
        case 'uploaded_at': {
          const da = a.uploaded_at ? Date.parse(a.uploaded_at) : 0
          const db = b.uploaded_at ? Date.parse(b.uploaded_at) : 0
          return (da - db) * factor
        }
      }
    })

  const toggleSort = (field: SortField) => {
    const nextDir: SortDir =
      sortField === field
        ? sortDir === 'asc'
          ? 'desc'
          : 'asc'
        : field === 'ai' || field === 'uploaded_at'
          ? 'desc'
          : 'asc'

    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (field === 'student' && nextDir === 'asc') {
          next.delete('sort')
          next.delete('dir')
        } else {
          next.set('sort', field)
          next.set('dir', nextDir)
        }
        return next
      },
      { replace: true },
    )
  }

  const resetFilters = () => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.delete('group')
        next.delete('status')
        next.delete('gost')
        next.delete('ai')
        next.delete('q')
        return next
      },
      { replace: true },
    )
  }

  const handleSelectItem = (item: StudentSubmissionListItem) => {
    if (!item.submission_id) return
    const query = searchParams.toString()
    navigate(`/teacher/submissions/${item.submission_id}${query ? `?${query}` : ''}`)
  }

  return (
    <AppShell
      tabs={teacherTabs}
      userDisplayName={user?.display_name}
      userSubtitle="Преподаватель"
      onLogout={logout}
    >
      <div className={cn('grid grid-cols-1 gap-6', submissionId ? 'lg:grid-cols-[minmax(0,1fr)_400px] xl:grid-cols-[minmax(0,1fr)_436px]' : '')}>
        <div
          className={cn(
            'min-w-0 space-y-4 rounded-md border border-sdo-border bg-white p-5 sm:p-6',
            submissionId ? 'hidden md:block' : '',
          )}
        >
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="space-y-1">
              <h1 className="text-xl font-bold text-sdo-text text-balance">
                Работы студентов{topic ? ` — ${topic.title}` : ''}
              </h1>
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-sdo-muted tabular-nums">
                <span>Сдано: {summary.submitted} из {summary.total}</span>
                <span>Ожидают оценки: {summary.ungraded}</span>
                <span>Оценено: {summary.evaluated}</span>
              </div>
            </div>
            {topic ? (
              <div className="inline-flex items-center gap-2 rounded border border-sdo-border bg-sdo-surface px-3 py-1.5 text-xs font-medium text-sdo-text tabular-nums">
                <Calendar className="size-3.5 text-sdo-muted" aria-hidden="true" />
                <span>Срок сдачи: {formatDeadline(topic.deadline_at)}</span>
              </div>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <select
              aria-label="Фильтр по учебной группе"
              value={groupFilter}
              onChange={(e) => updateParam('group', e.target.value)}
              className="h-9 rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text focus:border-sdo-blue focus:outline-none"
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
              onChange={(e) => updateParam('status', e.target.value)}
              className="h-9 rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text focus:border-sdo-blue focus:outline-none"
            >
              <option value="all">Все статусы</option>
              <option value="ungraded">Не оценена</option>
              <option value="evaluated">Оценена</option>
              <option value="not_submitted">Не сдана</option>
            </select>

            <select
              aria-label="Фильтр по статусу ГОСТ 7.32"
              value={gostFilter}
              onChange={(e) => updateParam('gost', e.target.value)}
              className="h-9 rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text focus:border-sdo-blue focus:outline-none"
            >
              <option value="all">ГОСТ: все</option>
              <option value="passed">ГОСТ: пройден</option>
              <option value="warnings">ГОСТ: требует доработки</option>
              <option value="failed">ГОСТ: ошибки</option>
            </select>

            <select
              aria-label="Фильтр по уровню ИИ"
              value={aiFilter}
              onChange={(e) => updateParam('ai', e.target.value)}
              className="h-9 rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text focus:border-sdo-blue focus:outline-none"
            >
              <option value="all">ИИ: все</option>
              <option value="review">ИИ: от {Math.round(AI_REVIEW_THRESHOLD * 100)}% (проверка)</option>
              <option value="high">ИИ: от {Math.round(AI_HIGH_THRESHOLD * 100)}% (высокий)</option>
              <option value="queued">ИИ: в очереди</option>
            </select>

            <input
              type="search"
              aria-label="Поиск студента по ФИО или группе"
              value={searchQuery}
              onChange={(e) => updateParam('q', e.target.value, '')}
              placeholder="Поиск по ФИО…"
              className="h-9 min-w-[220px] flex-1 rounded border border-sdo-input-border bg-white px-3 text-sm text-sdo-text placeholder:text-sdo-muted focus:border-sdo-blue focus:outline-none sm:max-w-xs"
            />
          </div>

          {listQuery.isLoading ? (
            <div className="py-4">
              <LoadingSkeleton lines={5} />
            </div>
          ) : listQuery.isError ? (
            <AlertBanner variant="error" title="Ошибка" role="alert">
              {extractApiError(listQuery.error).message}
            </AlertBanner>
          ) : filteredItems.length === 0 ? (
            <div className="space-y-2 rounded-md border border-sdo-border bg-sdo-surface px-4 py-6 text-center text-sm text-sdo-muted">
              <p>По выбранным фильтрам студенты не найдены.</p>
              {hasActiveFilters ? (
                <button
                  type="button"
                  onClick={resetFilters}
                  className="text-xs font-semibold text-sdo-blue hover:underline"
                >
                  Сбросить фильтры
                </button>
              ) : null}
            </div>
          ) : (
            <>
              <div className="hidden overflow-x-auto rounded-md border border-sdo-border md:block">
                <table className="w-full border-collapse text-left text-sm">
                  <thead className="bg-sdo-surface-subtle text-[11px] font-bold uppercase text-sdo-muted">
                    <tr>
                      <th className="px-4 py-2.5">
                        <button
                          type="button"
                          onClick={() => toggleSort('student')}
                          className="inline-flex items-center gap-1 uppercase hover:text-sdo-text"
                        >
                          Студент
                          <SortIcon active={sortField === 'student'} dir={sortDir} />
                        </button>
                      </th>
                      <th className={cn('px-4 py-2.5', submissionId ? 'hidden xl:table-cell' : '')}>
                        <button
                          type="button"
                          onClick={() => toggleSort('group')}
                          className="inline-flex items-center gap-1 uppercase hover:text-sdo-text"
                        >
                          Группа
                          <SortIcon active={sortField === 'group'} dir={sortDir} />
                        </button>
                      </th>
                      <th className="px-4 py-2.5">Статус</th>
                      <th className="px-4 py-2.5">ГОСТ 7.32</th>
                      <th className="px-4 py-2.5">
                        <button
                          type="button"
                          onClick={() => toggleSort('ai')}
                          className="inline-flex items-center gap-1 uppercase hover:text-sdo-text"
                        >
                          ИИ %
                          <SortIcon active={sortField === 'ai'} dir={sortDir} />
                        </button>
                      </th>
                      <th className={cn('px-4 py-2.5', submissionId ? 'hidden xl:table-cell' : '')}>
                        <button
                          type="button"
                          onClick={() => toggleSort('uploaded_at')}
                          className="inline-flex items-center gap-1 uppercase hover:text-sdo-text"
                        >
                          Дата загрузки
                          <SortIcon active={sortField === 'uploaded_at'} dir={sortDir} />
                        </button>
                      </th>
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
                            isClickable ? 'cursor-pointer hover:bg-sdo-surface' : 'opacity-80',
                            isSelected ? 'bg-sdo-blue-tint' : '',
                          )}
                        >
                          <td className="px-4 py-3 font-medium text-sdo-text">
                            {isClickable ? (
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation()
                                  handleSelectItem(item)
                                }}
                                className={cn(
                                  'text-left hover:underline',
                                  isSelected ? 'font-bold text-sdo-blue' : 'text-sdo-text',
                                )}
                              >
                                {item.student_display_name}
                              </button>
                            ) : (
                              item.student_display_name
                            )}
                          </td>
                          <td className={cn('px-4 py-3 text-sdo-muted', submissionId ? 'hidden xl:table-cell' : '')}>
                            {item.student_group_name ?? '—'}
                          </td>
                          <td className="px-4 py-3">
                            <SubmissionStatusPill status={item.display_status} />
                          </td>
                          <td className="px-4 py-3">
                            {item.gost_status ? (
                              <span className={gostShortMeta[item.gost_status].colorClass}>
                                {gostShortMeta[item.gost_status].label}
                              </span>
                            ) : (
                              <span className="text-sdo-muted">—</span>
                            )}
                          </td>
                          <td
                            className={cn(
                              'px-4 py-3 tabular-nums',
                              item.ai_probability_score !== null && item.ai_probability_score >= AI_HIGH_THRESHOLD
                                ? 'font-bold text-sdo-danger'
                                : item.ai_probability_score !== null && item.ai_probability_score >= AI_REVIEW_THRESHOLD
                                  ? 'font-bold text-sdo-warning'
                                  : 'font-medium text-sdo-text',
                            )}
                          >
                            {item.ml_status === 'queued'
                              ? 'В очереди'
                              : formatAiProbability(item.ai_probability_score)}
                          </td>
                          <td className={cn('px-4 py-3 text-xs tabular-nums text-sdo-muted', submissionId ? 'hidden xl:table-cell' : '')}>
                            {formatDateTime(item.uploaded_at)}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>

              <ul className="divide-y divide-[#E5E8EB] rounded-md border border-sdo-border bg-white md:hidden">
                {filteredItems.map((item) => (
                  <li key={item.student_id} className="p-4">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <p className="font-semibold text-sdo-text">{item.student_display_name}</p>
                        <p className="text-xs text-sdo-muted">{item.student_group_name ?? 'Без группы'}</p>
                      </div>
                      <SubmissionStatusPill status={item.display_status} />
                    </div>
                    {item.submission_id ? (
                      <div className="mt-2.5 flex items-center justify-between text-xs text-sdo-muted tabular-nums">
                        <div className="flex items-center gap-3">
                          <span>ГОСТ: {item.gost_status ? gostShortMeta[item.gost_status].label : '—'}</span>
                          <span>
                            ИИ:{' '}
                            {item.ml_status === 'queued'
                              ? 'в очереди'
                              : formatAiProbability(item.ai_probability_score)}
                          </span>
                        </div>
                        <button
                          type="button"
                          onClick={() => handleSelectItem(item)}
                          className="font-semibold text-sdo-blue underline"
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
            onBack={() => {
              const query = searchParams.toString()
              navigate(`/teacher/submissions${query ? `?${query}` : ''}`)
            }}
          />
        ) : null}
      </div>
    </AppShell>
  )
}
