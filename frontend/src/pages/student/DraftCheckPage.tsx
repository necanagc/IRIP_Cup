import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Tabs } from '@base-ui/react/tabs'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import * as checksApi from '@/api/checks'
import { queryKeys } from '@/api/queryKeys'
import * as topicApi from '@/api/topic'
import type { DraftCheckMode, DraftCheckResponse } from '@/api/types'
import { useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { studentTabs } from '@/pages/student/studentTabs'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell } from '@/shared/components/AppShell'
import { FileDropzone } from '@/shared/components/FileDropzone'
import { LoadingSkeleton } from '@/shared/components/LoadingSkeleton'
import { cn } from '@/shared/lib/cn'
import { ApiRequestError, extractApiError } from '@/shared/lib/errors'
import { formatDateTime } from '@/shared/lib/format'
import { useQueuePolling } from '@/shared/lib/polling'

const modes: { value: DraftCheckMode; label: string }[] = [
  { value: 'gost_and_ai', label: 'ГОСТ 7.32 + ИИ' },
  { value: 'gost_only', label: 'Только ГОСТ 7.32' },
  { value: 'ai_only', label: 'Только ИИ-индикатор' },
]

export function DraftCheckPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const checkId = searchParams.get('checkId')

  const [modeOverride, setModeOverride] = useState<DraftCheckMode | null>(null)
  const [inlineReport, setInlineReport] = useState<DraftCheckResponse | null>(null)

  const topicQuery = useQuery({
    queryKey: queryKeys.topic,
    queryFn: topicApi.getTopic,
  })

  const [pollInterval, setPollInterval] = useState<number | false>(2000)

  const checkQuery = useQuery({
    queryKey: checkId ? queryKeys.draftCheck(checkId) : ['checks', 'draft', 'none'],
    queryFn: () => checksApi.getDraftCheck(checkId!),
    enabled: Boolean(checkId),
    retry: (failureCount, err) => {
      if (err instanceof ApiRequestError && (err.status === 404 || err.status === 403)) {
        return false
      }
      return failureCount < 2
    },
    refetchInterval: (query) =>
      query.state.data?.ai_report?.status === 'queued' ? pollInterval : false,
  })

  const { refetchInterval, isPollingTimedOut, refreshStatus } = useQueuePolling(
    checkQuery.data?.ai_report?.status,
    checkQuery.refetch,
  )

  if (pollInterval !== refetchInterval) {
    setPollInterval(refetchInterval)
  }

  const uploadMutation = useMutation({
    mutationFn: ({ file, selectedMode }: { file: File; selectedMode: DraftCheckMode }) =>
      checksApi.createDraftCheck(file, selectedMode),
    onSuccess: (data) => {
      if (data.expires_at) {
        setInlineReport(null)
        queryClient.setQueryData(queryKeys.draftCheck(data.id), data)
        setSearchParams({ checkId: data.id }, { replace: true })
        return
      }
      setInlineReport(data)
      setSearchParams({}, { replace: true })
    },
  })

  const clearReport = () => {
    setInlineReport(null)
    setSearchParams({}, { replace: true })
  }

  const uploadError = uploadMutation.error ? extractApiError(uploadMutation.error).message : null
  const checkError = checkId && checkQuery.error ? extractApiError(checkQuery.error) : null
  const report = checkId ? checkQuery.data : inlineReport
  const mode = modeOverride ?? report?.mode ?? 'gost_and_ai'

  return (
    <AppShell
      tabs={studentTabs}
      userDisplayName={user?.display_name}
      userSubtitle={user?.group_name ?? 'Студент'}
      onLogout={logout}
    >
      <div className="grid grid-cols-1 gap-7 lg:grid-cols-[1fr_328px]">
        <div className="space-y-6 rounded-md border border-sdo-border bg-white p-5 sm:p-7">
          <h1 className="text-[22px] font-bold text-sdo-text text-balance">
            Самопроверка черновика
          </h1>

          <Tabs.Root
            value={mode}
            onValueChange={(val) => setModeOverride(val as DraftCheckMode)}
          >
            <Tabs.List
              aria-label="Режим проверки черновика"
              className="inline-flex flex-wrap gap-1 rounded-md bg-[#F1F3F5] p-1"
            >
              {modes.map((m) => (
                <Tabs.Tab
                  key={m.value}
                  value={m.value}
                  className={cn(
                    'rounded px-3.5 py-1.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-sdo-blue',
                    mode === m.value
                      ? 'bg-white font-semibold text-sdo-blue'
                      : 'text-sdo-muted hover:text-sdo-text',
                  )}
                >
                  {m.label}
                </Tabs.Tab>
              ))}
            </Tabs.List>
          </Tabs.Root>

          <FileDropzone
            title="Загрузите файл .docx для проверки"
            hint="Файл .docx, до 25 МБ"
            buttonLabel="Выбрать .docx и проверить"
            isLoading={uploadMutation.isPending}
            externalError={uploadError}
            onFileSelected={(file) => uploadMutation.mutate({ file, selectedMode: mode })}
          />

          {checkQuery.isLoading && !report ? (
            <div className="border-t border-sdo-border pt-6">
              <LoadingSkeleton lines={4} />
            </div>
          ) : null}

          {checkError ? (
            <AlertBanner
              variant={checkError.status === 404 ? 'info' : 'error'}
              title={checkError.status === 404 ? 'Черновик удалён' : 'Ошибка'}
              role="alert"
              action={
                <button
                  type="button"
                  onClick={clearReport}
                  className="text-xs font-semibold underline"
                >
                  Сбросить
                </button>
              }
            >
              {checkError.status === 404
                ? 'Срок хранения черновика истёк. Загрузите файл повторно.'
                : checkError.message}
            </AlertBanner>
          ) : null}

          {report ? (
            <div className="space-y-6 border-t border-sdo-border pt-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-3">
                  <div>
                    <dt className="text-xs font-medium text-sdo-muted">Файл</dt>
                    <dd className="font-semibold text-sdo-text">{report.file_name}</dd>
                  </div>
                  <div>
                    <dt className="text-xs font-medium text-sdo-muted">Проверено</dt>
                    <dd className="text-sdo-text tabular-nums">{formatDateTime(report.created_at)}</dd>
                  </div>
                  {report.expires_at ? (
                    <div>
                      <dt className="text-xs font-medium text-sdo-muted">Хранится до</dt>
                      <dd className="text-sdo-text tabular-nums">{formatDateTime(report.expires_at)}</dd>
                    </div>
                  ) : null}
                </dl>

                <button
                  type="button"
                  onClick={clearReport}
                  className="text-xs font-medium text-sdo-muted hover:text-sdo-text hover:underline"
                >
                  Очистить
                </button>
              </div>

              {report.gost_report ? <GostReportView report={report.gost_report} /> : null}
              {report.ai_report ? (
                <AiReportView
                  report={report.ai_report}
                  isPollingTimedOut={isPollingTimedOut}
                  onRefreshStatus={refreshStatus}
                />
              ) : null}
            </div>
          ) : null}
        </div>

        <aside className="h-fit space-y-4 rounded-md border border-sdo-border bg-white p-5">
          <h2 className="text-base font-bold text-sdo-text">Условия проверки</h2>
          {topicQuery.isLoading ? (
            <LoadingSkeleton lines={3} />
          ) : topicQuery.isError ? (
            <AlertBanner variant="error" title="Ошибка">
              {extractApiError(topicQuery.error, 'Не удалось загрузить параметры топика').message}
            </AlertBanner>
          ) : topicQuery.data ? (
            <dl className="space-y-3 text-sm">
              <div>
                <dt className="text-xs font-medium text-sdo-muted">Эталон</dt>
                <dd className="font-medium text-sdo-text">
                  {topicQuery.data.gost_profile.name}
                </dd>
              </div>
              {topicQuery.data.gost_profile.department ? (
                <div>
                  <dt className="text-xs font-medium text-sdo-muted">Кафедра</dt>
                  <dd className="text-sdo-text">
                    {topicQuery.data.gost_profile.department}
                  </dd>
                </div>
              ) : null}
              <div>
                <dt className="text-xs font-medium text-sdo-muted">Доступность</dt>
                <dd className="text-sdo-muted text-pretty">
                  Черновик не отправляется преподавателю и хранится временно.
                </dd>
              </div>
            </dl>
          ) : null}
        </aside>
      </div>
    </AppShell>
  )
}
