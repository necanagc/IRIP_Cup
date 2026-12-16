import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, X } from 'lucide-react'
import { useId, useState } from 'react'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { TeacherCommentsList } from '@/entities/submission/TeacherCommentsList'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { LoadingSkeleton } from '@/shared/components/LoadingSkeleton'
import { ProgressBar } from '@/shared/components/ProgressBar'
import { ApiRequestError, extractApiError } from '@/shared/lib/errors'
import { formatAiProbability, formatDateTime } from '@/shared/lib/format'
import { QUEUE_POLL_INTERVAL_MS, useQueueGate, useQueuePolling } from '@/shared/lib/polling'

const MAX_COMMENT_LENGTH = 5000

interface TeacherSubmissionPanelProps {
  submissionId: string
  onBack?: () => void
}

export function TeacherSubmissionPanel({ submissionId, onBack }: TeacherSubmissionPanelProps) {
  const queryClient = useQueryClient()
  const textareaId = useId()
  const errorId = useId()

  const [commentText, setCommentText] = useState('')
  const [downloadError, setDownloadError] = useState<string | null>(null)
  const [isDownloading, setIsDownloading] = useState(false)
  const [showFullReports, setShowFullReports] = useState(false)

  const queueGate = useQueueGate(submissionId)

  const detailQuery = useQuery({
    queryKey: queryKeys.submissionDetail(submissionId),
    queryFn: () => submissionsApi.getSubmission(submissionId),
    refetchInterval: (query) =>
      query.state.data?.ai_report.status === 'queued' && !queueGate.isTimedOut
        ? QUEUE_POLL_INTERVAL_MS
        : false,
  })

  const { isPollingTimedOut, refreshStatus } = useQueuePolling(
    queueGate,
    detailQuery.data?.ai_report.status,
    detailQuery.refetch,
  )

  const commentMutation = useMutation({
    mutationFn: ({ text, uploadedAt }: { text: string; uploadedAt: string }) =>
      submissionsApi.addComment(submissionId, {
        comment_text: text,
        submission_uploaded_at: uploadedAt,
      }),
    onSuccess: async () => {
      setCommentText('')
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.submissionDetail(submissionId) }),
        queryClient.invalidateQueries({ queryKey: queryKeys.submissionsList }),
      ])
    },
  })

  if (detailQuery.isLoading) {
    return (
      <div className="rounded-md border border-sdo-border bg-white p-6">
        <LoadingSkeleton lines={6} />
      </div>
    )
  }

  if (detailQuery.isError || !detailQuery.data) {
    return (
      <div className="rounded-md border border-sdo-border bg-white p-6">
        <AlertBanner variant="error" title="Ошибка" role="alert">
          {extractApiError(detailQuery.error, 'Не удалось загрузить работу').message}
        </AlertBanner>
      </div>
    )
  }

  const detail = detailQuery.data
  const commentErr = commentMutation.error ? extractApiError(commentMutation.error) : null
  const isConflict = commentErr instanceof ApiRequestError && commentErr.status === 409

  const handleDownload = async () => {
    if (isDownloading) return
    setIsDownloading(true)
    setDownloadError(null)
    try {
      await submissionsApi.downloadSubmissionFile(detail.id, detail.file_name)
    } catch (err) {
      setDownloadError(extractApiError(err, 'Не удалось скачать файл').message)
    } finally {
      setIsDownloading(false)
    }
  }

  const handleCommentSubmit = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (commentMutation.isPending || isConflict) return
    const trimmed = commentText.trim()
    if (!trimmed) return
    commentMutation.mutate({ text: trimmed, uploadedAt: detail.uploaded_at })
  }

  const aiPercent =
    detail.ai_report.ai_probability_score !== null
      ? Math.round(detail.ai_report.ai_probability_score * 100)
      : null

  return (
    <div className="min-w-0 space-y-5 rounded-md border border-sdo-border bg-white p-5">
      <div className="space-y-2 border-b border-sdo-border pb-4">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            {onBack ? (
              <button
                type="button"
                onClick={onBack}
                className="mb-2 text-sm font-semibold text-sdo-blue hover:underline md:hidden"
              >
                ← Назад к списку студентов
              </button>
            ) : null}
            <h2 className="text-lg font-bold text-sdo-text wrap-anywhere">
              {detail.student.display_name}
            </h2>
            {detail.student.group_name ? (
              <p className="text-xs font-medium text-sdo-muted">{detail.student.group_name}</p>
            ) : null}
          </div>

          <div className="flex shrink-0 items-center gap-2">
            <SubmissionStatusPill status={detail.display_status} />
            {onBack ? (
              <button
                type="button"
                onClick={onBack}
                aria-label="Закрыть панель работы"
                className="hidden size-7 items-center justify-center rounded text-sdo-muted hover:bg-sdo-surface hover:text-sdo-text md:inline-flex"
              >
                <X className="size-4" aria-hidden="true" />
              </button>
            ) : null}
          </div>
        </div>

        <dl className="grid grid-cols-1 gap-2.5 text-xs sm:grid-cols-2">
          <div className="min-w-0 sm:col-span-2">
            <dt className="text-[11px] font-medium text-sdo-muted">Файл</dt>
            <dd className="truncate font-semibold text-sdo-text" title={detail.file_name}>
              {detail.file_name}
            </dd>
          </div>
          <div>
            <dt className="text-[11px] font-medium text-sdo-muted">Дата загрузки</dt>
            <dd className="text-sdo-text tabular-nums">{formatDateTime(detail.uploaded_at)}</dd>
          </div>
          <div>
            <dt className="text-[11px] font-medium text-sdo-muted">Попытка</dt>
            <dd className="text-sdo-text tabular-nums">№{detail.upload_count}</dd>
          </div>
        </dl>

        <div className="pt-1">
          <button
            type="button"
            disabled={isDownloading}
            onClick={handleDownload}
            className="inline-flex h-9 items-center gap-2 rounded border border-sdo-blue bg-sdo-blue-tint px-3.5 text-xs font-semibold text-sdo-blue hover:bg-[#E8EEF9] disabled:opacity-50"
          >
            <Download className="size-3.5" aria-hidden="true" />
            {isDownloading ? 'Скачивание…' : `Скачать .${detail.file_format}`}
          </button>
        </div>
        {downloadError ? (
          <p role="alert" className="text-xs font-medium text-sdo-danger">
            {downloadError}
          </p>
        ) : null}
      </div>

      <div className="space-y-3">
        {!showFullReports ? (
          <>
            <div className="space-y-2 rounded-md border border-sdo-border bg-sdo-surface p-3.5">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-sm font-bold text-sdo-text">Отчёт ГОСТ 7.32</h3>
                <span
                  className={
                    detail.gost_report.status === 'passed'
                      ? 'text-xs font-semibold text-sdo-text tabular-nums'
                      : detail.gost_report.status === 'warnings'
                        ? 'text-xs font-semibold text-sdo-warning tabular-nums'
                        : 'text-xs font-semibold text-sdo-danger tabular-nums'
                  }
                >
                  {detail.gost_report.status === 'passed'
                    ? 'Оформление в норме'
                    : `Ошибок: ${detail.gost_report.errors_count}, недочётов: ${detail.gost_report.warnings_count}`}
                </span>
              </div>
              {detail.gost_report.issues[0] ? (
                <p className="text-xs text-sdo-muted text-pretty wrap-anywhere">
                  {detail.gost_report.issues[0].chapter || 'Весь документ'}: {detail.gost_report.issues[0].message}
                </p>
              ) : null}
            </div>

            <div className="space-y-2 rounded-md border border-sdo-border bg-sdo-surface p-3.5" aria-live="polite">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-sm font-bold text-sdo-text">Проверка на ИИ</h3>
                <span
                  className={
                    detail.ai_report.status === 'queued'
                      ? 'text-xs font-semibold text-sdo-blue'
                      : detail.ai_report.band === 'high'
                        ? 'text-xs font-bold text-sdo-danger tabular-nums'
                        : detail.ai_report.band === 'review'
                          ? 'text-xs font-bold text-sdo-warning tabular-nums'
                          : 'text-xs font-bold text-sdo-text tabular-nums'
                  }
                >
                  {detail.ai_report.status === 'queued'
                    ? 'В очереди…'
                    : detail.ai_report.status === 'done'
                      ? `${formatAiProbability(detail.ai_report.ai_probability_score)} (${
                          detail.ai_report.band === 'high'
                            ? 'высокий уровень'
                            : detail.ai_report.band === 'review'
                              ? 'средний уровень'
                              : 'низкий уровень'
                        })`
                      : detail.ai_report.status === 'failed'
                        ? 'Ошибка анализа'
                        : 'Недоступен'}
                </span>
              </div>
              {detail.ai_report.status === 'done' ? (
                <ProgressBar
                  percent={aiPercent}
                  colorClass={
                    detail.ai_report.band === 'high'
                      ? 'bg-sdo-danger'
                      : detail.ai_report.band === 'review'
                        ? 'bg-[#D9A441]'
                        : 'bg-sdo-blue'
                  }
                />
              ) : null}
              {detail.ai_report.flagged_chunks[0] ? (
                <p className="line-clamp-2 text-xs text-sdo-muted wrap-anywhere">
                  Фрагмент: «{detail.ai_report.flagged_chunks[0].quote}»
                </p>
              ) : null}
            </div>
          </>
        ) : (
          <div className="space-y-4">
            <GostReportView report={detail.gost_report} compact />
            <AiReportView
              report={detail.ai_report}
              isPollingTimedOut={isPollingTimedOut}
              onRefreshStatus={refreshStatus}
            />
          </div>
        )}

        <button
          type="button"
          onClick={() => setShowFullReports((v) => !v)}
          className="text-xs font-semibold text-sdo-blue hover:underline"
        >
          {showFullReports ? 'Свернуть подробный отчёт' : 'Показать подробные отчёты ГОСТ и ИИ'}
        </button>
      </div>

      <div className="space-y-3 border-t border-sdo-border pt-4">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-base font-bold text-sdo-text">Комментарии и оценка</h3>
          {detail.comments.length > 0 ? (
            <span className="text-xs font-medium text-sdo-muted tabular-nums">
              {detail.comments.length}
            </span>
          ) : null}
        </div>
        <TeacherCommentsList comments={detail.comments} maxHeightClass="max-h-[340px]" />

        {isConflict ? (
          <AlertBanner
            variant="error"
            title="Работа обновлена студентом"
            role="alert"
            action={
              <button
                type="button"
                onClick={() => {
                  commentMutation.reset()
                  void detailQuery.refetch()
                }}
                className="text-xs font-semibold underline"
              >
                Обновить данные
              </button>
            }
          >
            Загружена новая версия файла. Обновите карточку перед отправкой комментария.
          </AlertBanner>
        ) : commentErr ? (
          <p id={errorId} role="alert" className="text-xs font-medium text-sdo-danger">
            {commentErr.message}
          </p>
        ) : null}

        <form onSubmit={handleCommentSubmit} className="space-y-3 pt-1">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <label htmlFor={textareaId} className="block text-xs font-semibold text-sdo-text">
                Новый комментарий
              </label>
              {commentText.length > 4000 ? (
                <span className="text-[11px] text-sdo-muted tabular-nums">
                  {commentText.length} / {MAX_COMMENT_LENGTH}
                </span>
              ) : null}
            </div>
            <textarea
              id={textareaId}
              rows={3}
              maxLength={MAX_COMMENT_LENGTH}
              required
              value={commentText}
              onChange={(e) => setCommentText(e.target.value)}
              aria-invalid={commentErr ? true : undefined}
              aria-describedby={commentErr ? errorId : undefined}
              placeholder="Напишите замечание или отзыв к работе…"
              className="w-full rounded border border-sdo-input-border bg-white p-3 text-sm text-sdo-text placeholder:text-sdo-muted focus:border-sdo-blue focus:outline-none"
            />
          </div>

          <button
            type="submit"
            disabled={commentMutation.isPending || isConflict || commentText.trim().length === 0}
            className="inline-flex h-10 w-full items-center justify-center rounded bg-sdo-blue px-4 text-sm font-semibold text-white hover:bg-sdo-blue-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sdo-blue disabled:cursor-not-allowed disabled:opacity-50"
          >
            {commentMutation.isPending ? 'Сохранение…' : 'Сохранить комментарий и оценить'}
          </button>
        </form>
      </div>
    </div>
  )
}
