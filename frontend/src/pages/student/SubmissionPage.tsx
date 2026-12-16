import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { useState } from 'react'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import * as topicApi from '@/api/topic'
import { useAuthActions, useAuthState } from '@/app/auth/useAuth'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { TeacherCommentsList } from '@/entities/submission/TeacherCommentsList'
import { studentTabs } from '@/pages/student/studentTabs'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell } from '@/shared/components/AppShell'
import { FileDropzone } from '@/shared/components/FileDropzone'
import { LoadingSkeleton } from '@/shared/components/LoadingSkeleton'
import { extractApiError } from '@/shared/lib/errors'
import { formatDateTime, formatDeadline } from '@/shared/lib/format'
import { QUEUE_POLL_INTERVAL_MS, useQueueGate, useQueuePolling } from '@/shared/lib/polling'

export function SubmissionPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const queryClient = useQueryClient()
  const [pendingReplaceFile, setPendingReplaceFile] = useState<File | null>(null)
  const [downloadError, setDownloadError] = useState<string | null>(null)
  const [isDownloading, setIsDownloading] = useState(false)

  const [uploadedAtKey, setUploadedAtKey] = useState<string | null>(null)
  const queueGate = useQueueGate(uploadedAtKey)

  const topicQuery = useQuery({
    queryKey: queryKeys.topic,
    queryFn: topicApi.getTopic,
  })

  const submissionQuery = useQuery({
    queryKey: queryKeys.mySubmission,
    queryFn: submissionsApi.getMySubmission,
    refetchInterval: (query) =>
      query.state.data?.ai_report.status === 'queued' && !queueGate.isTimedOut
        ? QUEUE_POLL_INTERVAL_MS
        : false,
  })

  const { isPollingTimedOut, refreshStatus } = useQueuePolling(
    queueGate,
    submissionQuery.data?.ai_report.status,
    submissionQuery.refetch,
  )

  const uploadMutation = useMutation({
    mutationFn: submissionsApi.submitWork,
    onSuccess: (data) => {
      setUploadedAtKey(data.uploaded_at)
      queryClient.setQueryData(queryKeys.mySubmission, data)
      setPendingReplaceFile(null)
    },
  })

  const topic = topicQuery.data
  const submission = submissionQuery.data
  const isDeadlinePassed = topic?.is_deadline_passed ?? false
  const uploadError = uploadMutation.error ? extractApiError(uploadMutation.error).message : null

  const handleFileSelect = (file: File) => {
    if (submission) {
      setPendingReplaceFile(file)
      return
    }
    uploadMutation.mutate(file)
  }

  const handleDownload = async () => {
    if (!submission || isDownloading) return
    setIsDownloading(true)
    setDownloadError(null)
    try {
      await submissionsApi.downloadSubmissionFile(submission.id, submission.file_name)
    } catch (err) {
      setDownloadError(extractApiError(err, 'Не удалось скачать файл').message)
    } finally {
      setIsDownloading(false)
    }
  }

  return (
    <AppShell
      tabs={studentTabs}
      userDisplayName={user?.display_name}
      userSubtitle={user?.group_name ?? 'Студент'}
      onLogout={logout}
    >
      <div className="space-y-6">
        {topicQuery.isError ? (
          <AlertBanner variant="error" title="Ошибка" role="alert">
            {extractApiError(topicQuery.error, 'Не удалось загрузить данные о сроке сдачи').message}
          </AlertBanner>
        ) : topic ? (
          <AlertBanner
            variant={isDeadlinePassed ? 'error' : 'deadline'}
            title={topic.title}
          >
            {isDeadlinePassed
              ? `Срок сдачи истёк (${formatDeadline(topic.deadline_at)}). Загрузка и редактирование работы закрыты.`
              : `Приём работ открыт до ${formatDeadline(topic.deadline_at)}`}
          </AlertBanner>
        ) : null}

        <div className="grid grid-cols-1 gap-7 lg:grid-cols-[minmax(0,1fr)_328px]">
          <div className="min-w-0 space-y-6">
            <section className="space-y-5 rounded-md border border-sdo-border bg-white p-5 sm:p-7">
              <h1 className="text-[22px] font-bold text-sdo-text text-balance">
                Сдача работы
              </h1>

              {submissionQuery.isLoading ? (
                <LoadingSkeleton lines={4} />
              ) : submissionQuery.isError ? (
                <AlertBanner variant="error" title="Ошибка" role="alert">
                  {extractApiError(submissionQuery.error).message}
                </AlertBanner>
              ) : null}

              {submission ? (
                <div className="space-y-3 border-b border-sdo-border pb-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <SubmissionStatusPill status={submission.display_status} />
                    <button
                      type="button"
                      disabled={isDownloading}
                      onClick={handleDownload}
                      className="inline-flex h-8 items-center gap-1.5 rounded border border-sdo-border bg-white px-3 text-xs font-semibold text-sdo-text hover:bg-sdo-surface-subtle disabled:opacity-50"
                    >
                      <Download className="size-3.5 text-sdo-blue" aria-hidden="true" />
                      {isDownloading ? 'Скачивание…' : 'Скачать файл'}
                    </button>
                  </div>

                  <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-3">
                    <div className="min-w-0">
                      <dt className="text-xs font-medium text-sdo-muted">Файл</dt>
                      <dd className="truncate font-semibold text-sdo-text" title={submission.file_name}>
                        {submission.file_name}
                      </dd>
                    </div>
                    <div className="min-w-0">
                      <dt className="text-xs font-medium text-sdo-muted">Дата загрузки</dt>
                      <dd className="text-sdo-text tabular-nums">{formatDateTime(submission.uploaded_at)}</dd>
                    </div>
                    <div className="min-w-0">
                      <dt className="text-xs font-medium text-sdo-muted">Попытка</dt>
                      <dd className="text-sdo-text tabular-nums">№{submission.upload_count}</dd>
                    </div>
                  </dl>

                  {downloadError ? (
                    <p role="alert" className="text-xs font-medium text-sdo-danger">
                      {downloadError}
                    </p>
                  ) : null}
                </div>
              ) : null}

              <FileDropzone
                title={submission ? 'Заменить сданную работу (.docx)' : 'Загрузить итоговую работу (.docx)'}
                hint={
                  submission
                    ? 'Новая отправка до срока сдачи заменит текущий файл (до 25 МБ)'
                    : 'Файл .docx, до 25 МБ'
                }
                buttonLabel={submission ? 'Заменить файл (.docx)' : 'Отправить преподавателю'}
                disabled={isDeadlinePassed}
                isLoading={uploadMutation.isPending}
                externalError={uploadError}
                onFileSelected={handleFileSelect}
              />

              {!submission && !submissionQuery.isLoading ? (
                <p className="text-sm text-sdo-muted">
                  Работа пока не отправлена.
                </p>
              ) : null}
            </section>

            {submission ? (
              <section
                aria-label="Результаты проверки"
                className="space-y-6 rounded-md border border-sdo-border bg-white p-5 sm:p-7"
              >
                <h2 className="text-lg font-bold text-sdo-text">Результаты проверки</h2>
                <GostReportView report={submission.gost_report} />
                <AiReportView
                  report={submission.ai_report}
                  isPollingTimedOut={isPollingTimedOut}
                  onRefreshStatus={refreshStatus}
                />
              </section>
            ) : null}
          </div>

          <aside className="h-fit min-w-0 space-y-4 rounded-md border border-sdo-border bg-white p-5">
            <h2 className="text-base font-bold text-sdo-text">Комментарии преподавателя</h2>
            <TeacherCommentsList comments={submission?.comments ?? []} />
          </aside>
        </div>
      </div>

      <AlertDialog.Root
        open={Boolean(pendingReplaceFile)}
        onOpenChange={(open) => {
          if (!open) setPendingReplaceFile(null)
        }}
      >
        <AlertDialog.Portal>
          <AlertDialog.Backdrop className="fixed inset-0 z-40 bg-black/40" />
          <AlertDialog.Popup className="fixed top-1/2 left-1/2 z-50 w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 space-y-4 rounded-md border border-sdo-border bg-white p-6 shadow-lg">
            <AlertDialog.Title className="text-lg font-bold text-sdo-text">
              {submission?.display_status === 'evaluated'
                ? 'Перезаписать оценённую работу?'
                : 'Заменить загруженную работу?'}
            </AlertDialog.Title>
            <AlertDialog.Description className="text-sm text-sdo-muted text-pretty wrap-anywhere">
              {submission?.display_status === 'evaluated'
                ? `Преподаватель уже оценил текущую версию. Если вы загрузите новый файл «${pendingReplaceFile?.name}», старый файл будет заменён, а статус сбросится в «Не оценена».`
                : `Текущий файл «${submission?.file_name}» будет безвозвратно заменён на «${pendingReplaceFile?.name}».`}
            </AlertDialog.Description>
            <div className="flex justify-end gap-2 pt-2">
              <AlertDialog.Close className="inline-flex h-9 items-center rounded border border-sdo-input-border bg-white px-4 text-sm font-medium text-sdo-text hover:bg-sdo-surface">
                Отмена
              </AlertDialog.Close>
              <button
                type="button"
                onClick={() => {
                  if (pendingReplaceFile) {
                    uploadMutation.mutate(pendingReplaceFile)
                  }
                }}
                className="inline-flex h-9 items-center rounded bg-sdo-blue px-4 text-sm font-semibold text-white hover:bg-sdo-blue-hover"
              >
                Перезаписать файл
              </button>
            </div>
          </AlertDialog.Popup>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </AppShell>
  )
}
