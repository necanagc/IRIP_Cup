import { useMutation, useQuery } from '@tanstack/react-query'
import { Tabs } from '@base-ui/react/tabs'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import * as checksApi from '@/api/checks'
import { queryKeys } from '@/api/queryKeys'
import * as topicApi from '@/api/topic'
import type { DraftCheckMode } from '@/api/types'
import { useAuthActions, useAuthState } from '@/app/auth/AuthContext'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell, type NavTab } from '@/shared/components/AppShell'
import { FileDropzone } from '@/shared/components/FileDropzone'
import { StatusPill } from '@/shared/components/StatusPill'
import { ApiRequestError, extractApiError } from '@/shared/lib/errors'
import { formatAiProbability, formatDateTime } from '@/shared/lib/format'
import { cn } from '@/shared/lib/cn'

export const studentTabs: NavTab[] = [
  { to: '/student/draft', label: 'Самопроверка' },
  { to: '/student/submission', label: 'Сдача работы' },
]

const modes: { value: DraftCheckMode; label: string }[] = [
  { value: 'gost_and_ai', label: 'ГОСТ 7.32 + ИИ' },
  { value: 'gost_only', label: 'Только ГОСТ 7.32' },
  { value: 'ai_only', label: 'Только ИИ-индикатор' },
]

export function DraftCheckPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const [searchParams, setSearchParams] = useSearchParams()
  const checkId = searchParams.get('checkId')

  const [mode, setMode] = useState<DraftCheckMode>('gost_and_ai')

  const topicQuery = useQuery({
    queryKey: queryKeys.topic,
    queryFn: topicApi.getTopic,
  })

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
    refetchInterval: (query) => {
      const status = query.state.data?.ai_report?.status
      return status === 'queued' ? 2000 : false
    },
  })

  const uploadMutation = useMutation({
    mutationFn: ({ file, selectedMode }: { file: File; selectedMode: DraftCheckMode }) =>
      checksApi.createDraftCheck(file, selectedMode),
    onSuccess: (data) => {
      setSearchParams({ checkId: data.id }, { replace: true })
    },
  })

  const uploadError = uploadMutation.error ? extractApiError(uploadMutation.error).message : null
  const checkError = checkQuery.error ? extractApiError(checkQuery.error) : null
  const report = checkQuery.data

  return (
    <AppShell
      tabs={studentTabs}
      userDisplayName={user?.display_name}
      userSubtitle={user?.group_name ?? 'Студент'}
      onLogout={logout}
    >
      <div className="grid grid-cols-1 gap-7 lg:grid-cols-[1fr_328px]">
        <div className="space-y-6 rounded-md border border-[#DEE2E6] bg-white p-5 sm:p-7">
          <div>
            <h1 className="text-[22px] font-bold text-[#212529] text-balance">
              Самопроверка черновика
            </h1>
            <p className="mt-1 text-sm text-[#6C757D] text-pretty">
              Безлимитная проверка оформления по ГОСТ 7.32 и признаков ИИ-генерации до отправки преподавателю
            </p>
          </div>

          <Tabs.Root
            value={mode}
            onValueChange={(val) => setMode(val as DraftCheckMode)}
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
                    'rounded px-3.5 py-1.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-[#2B509A]',
                    mode === m.value
                      ? 'bg-white font-semibold text-[#2B509A]'
                      : 'text-[#6C757D] hover:text-[#212529]',
                  )}
                >
                  {m.label}
                </Tabs.Tab>
              ))}
            </Tabs.List>
          </Tabs.Root>

          <FileDropzone
            title="Перетащите .docx сюда для проверки"
            hint="Или выберите файл на компьютере · формат .docx до 25 МБ"
            buttonLabel="Выбрать .docx и проверить"
            isLoading={uploadMutation.isPending}
            externalError={uploadError}
            onFileSelected={(file) => uploadMutation.mutate({ file, selectedMode: mode })}
          />

          {checkError ? (
            <AlertBanner
              variant={checkError.status === 404 ? 'info' : 'error'}
              title={checkError.status === 404 ? 'Черновик удалён' : 'Ошибка'}
              role="alert"
              action={
                <button
                  type="button"
                  onClick={() => setSearchParams({}, { replace: true })}
                  className="text-xs font-semibold underline"
                >
                  Сбросить
                </button>
              }
            >
              {checkError.status === 404
                ? 'Срок хранения черновика (15 минут) истёк. Загрузите файл повторно.'
                : checkError.message}
            </AlertBanner>
          ) : null}

          {report ? (
            <div className="space-y-6 border-t border-[#DEE2E6] pt-6">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h2 className="text-base font-bold text-[#212529]">
                    Отчёт: {report.file_name}
                  </h2>
                  <p className="text-xs text-[#6C757D] tabular-nums">
                    Проверено: {formatDateTime(report.created_at)}
                  </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  {report.gost_report ? (
                    <StatusPill
                      tone={
                        report.gost_report.status === 'passed'
                          ? 'success'
                          : report.gost_report.status === 'warnings'
                            ? 'warning'
                            : 'danger'
                      }
                    >
                      ГОСТ: {report.gost_report.errors_count} ошибок, {report.gost_report.warnings_count} замечаний
                    </StatusPill>
                  ) : null}
                  {report.ai_report ? (
                    <StatusPill
                      tone={
                        report.ai_report.status === 'queued'
                          ? 'info'
                          : report.ai_report.band === 'high'
                            ? 'danger'
                            : report.ai_report.band === 'review'
                              ? 'warning'
                              : 'success'
                      }
                    >
                      {report.ai_report.status === 'queued'
                        ? 'ИИ: в очереди…'
                        : `ИИ-индикатор: ${formatAiProbability(report.ai_report.ai_probability_score)}`}
                    </StatusPill>
                  ) : null}
                </div>
              </div>

              {report.gost_report ? <GostReportView report={report.gost_report} /> : null}
              {report.ai_report ? <AiReportView report={report.ai_report} /> : null}
            </div>
          ) : null}
        </div>

        <aside className="h-fit space-y-4 rounded-md border border-[#DEE2E6] bg-white p-5">
          <h2 className="text-base font-bold text-[#212529]">Условия проверки</h2>
          <dl className="space-y-3 text-sm">
            <div>
              <dt className="text-xs font-medium text-[#6C757D]">Эталон</dt>
              <dd className="font-medium text-[#212529]">
                {topicQuery.data?.gost_profile.name ?? 'ГОСТ 7.32 (базовый)'}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-medium text-[#6C757D]">Кафедра</dt>
              <dd className="text-[#212529]">
                {topicQuery.data?.gost_profile.department ?? 'ИП (ИРИП РТУ МИРЭА)'}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-medium text-[#6C757D]">Приватность черновика</dt>
              <dd className="text-[#6C757D] text-pretty">
                Черновик виден только вам и автоматически удаляется через 15 минут. Итоговую работу загружайте во вкладке «Сдача работы».
              </dd>
            </div>
          </dl>
        </aside>
      </div>
    </AppShell>
  )
}
