import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { useId, useState } from 'react'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { TeacherCommentsList } from '@/entities/submission/TeacherCommentsList'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { ApiRequestError, extractApiError } from '@/shared/lib/errors'
import { formatAiProbability, formatDateTime } from '@/shared/lib/format'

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

  const detailQuery = useQuery({
    queryKey: queryKeys.submissionDetail(submissionId),
    queryFn: () => submissionsApi.getSubmission(submissionId),
    refetchInterval: (query) => {
      const status = query.state.data?.ai_report.status
      return status === 'queued' ? 2000 : false
    },
  })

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
      <div className="rounded-md border border-[#DEE2E6] bg-white p-6 text-sm text-[#6C757D]">
        Загрузка карточки работы…
      </div>
    )
  }

  if (detailQuery.isError || !detailQuery.data) {
    return (
      <div className="rounded-md border border-[#DEE2E6] bg-white p-6">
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
    if (commentMutation.isPending) return
    const trimmed = commentText.trim()
    if (!trimmed) return
    commentMutation.mutate({ text: trimmed, uploadedAt: detail.uploaded_at })
  }

  return (
    <div className="space-y-5 rounded-md border border-[#DEE2E6] bg-white p-5">
      {onBack ? (
        <button
          type="button"
          onClick={onBack}
          className="text-sm font-semibold text-[#2B509A] hover:underline md:hidden"
        >
          ← Назад к списку студентов
        </button>
      ) : null}

      <div className="space-y-2 border-b border-[#DEE2E6] pb-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-lg font-bold text-[#212529]">
            {detail.student.display_name}
            {detail.student.group_name ? ` · ${detail.student.group_name}` : ''}
          </h2>
          <SubmissionStatusPill status={detail.display_status} />
        </div>
        <p className="text-xs text-[#6C757D] tabular-nums">
          {detail.file_name} · загружено {formatDateTime(detail.uploaded_at)}
        </p>
        <div className="pt-1">
          <button
            type="button"
            disabled={isDownloading}
            onClick={handleDownload}
            className="inline-flex h-9 items-center gap-2 rounded border border-[#2B509A] bg-[#F4F7FC] px-3.5 text-xs font-semibold text-[#2B509A] hover:bg-[#E8EEF9] disabled:opacity-50"
          >
            <Download className="size-3.5" aria-hidden="true" />
            {isDownloading ? 'Скачивание…' : 'Скачать .docx'}
          </button>
        </div>
        {downloadError ? (
          <p role="alert" className="text-xs font-medium text-[#B91C1C]">
            {downloadError}
          </p>
        ) : null}
      </div>

      <div className="space-y-3">
        <div className="space-y-2 rounded-md border border-[#DEE2E6] bg-[#F8F9FA] p-3.5">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-bold text-[#212529]">Отчёт ГОСТ 7.32</h3>
            <span
              className={
                detail.gost_report.status === 'passed'
                  ? 'text-xs font-semibold text-[#157347] tabular-nums'
                  : detail.gost_report.status === 'warnings'
                    ? 'text-xs font-semibold text-[#9A6700] tabular-nums'
                    : 'text-xs font-semibold text-[#B91C1C] tabular-nums'
              }
            >
              {detail.gost_report.status === 'passed'
                ? 'Пройден без замечаний'
                : `${detail.gost_report.errors_count} ошиб. · ${detail.gost_report.warnings_count} замеч.`}
            </span>
          </div>
          {detail.gost_report.issues[0] ? (
            <p className="text-xs text-[#6C757D] text-pretty">
              • {detail.gost_report.issues[0].chapter || 'Весь документ'}: {detail.gost_report.issues[0].message}
            </p>
          ) : null}
        </div>

        <div className="space-y-2 rounded-md border border-[#DEE2E6] bg-[#F8F9FA] p-3.5" aria-live="polite">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-bold text-[#212529]">ИИ-индикатор</h3>
            <span
              className={
                detail.ai_report.status === 'queued'
                  ? 'text-xs font-semibold text-[#2B509A]'
                  : detail.ai_report.band === 'high'
                    ? 'text-xs font-bold text-[#B91C1C] tabular-nums'
                    : detail.ai_report.band === 'review'
                      ? 'text-xs font-bold text-[#9A6700] tabular-nums'
                      : 'text-xs font-bold text-[#157347] tabular-nums'
              }
            >
              {detail.ai_report.status === 'queued'
                ? 'В очереди…'
                : detail.ai_report.status === 'done'
                  ? `${formatAiProbability(detail.ai_report.ai_probability_score)} · ${
                      detail.ai_report.band === 'high'
                        ? 'Высокий'
                        : detail.ai_report.band === 'review'
                          ? 'Требует внимания'
                          : 'Низкий'
                    }`
                  : 'Недоступен'}
            </span>
          </div>
          {detail.ai_report.status === 'done' ? (
            <div className="h-2 w-full overflow-hidden rounded bg-[#E5E8EB]">
              <div
                className={
                  detail.ai_report.band === 'high'
                    ? 'h-full rounded bg-[#B91C1C]'
                    : detail.ai_report.band === 'review'
                      ? 'h-full rounded bg-[#D9A441]'
                      : 'h-full rounded bg-[#157347]'
                }
                style={{
                  width: `${Math.min(100, Math.max(0, Math.round((detail.ai_report.ai_probability_score ?? 0) * 100)))}%`,
                }}
              />
            </div>
          ) : null}
          {detail.ai_report.flagged_chunks[0] ? (
            <p className="line-clamp-2 text-xs text-[#6C757D]">
              Фрагмент: «{detail.ai_report.flagged_chunks[0].quote}»
            </p>
          ) : null}
        </div>

        <button
          type="button"
          onClick={() => setShowFullReports((v) => !v)}
          className="text-xs font-semibold text-[#2B509A] hover:underline"
        >
          {showFullReports ? 'Скрыть подробный отчёт' : 'Показать подробные отчёты ГОСТ и ИИ'}
        </button>

        {showFullReports ? (
          <div className="space-y-4 pt-1">
            <GostReportView report={detail.gost_report} />
            <AiReportView report={detail.ai_report} />
          </div>
        ) : null}
      </div>

      <div className="space-y-3 border-t border-[#DEE2E6] pt-4">
        <h3 className="text-base font-bold text-[#212529]">Комментарии и оценка</h3>
        <TeacherCommentsList comments={detail.comments} />

        {isConflict ? (
          <AlertBanner
            variant="error"
            title="Работа была обновлена студентом"
            role="alert"
            action={
              <button
                type="button"
                onClick={() => {
                  commentMutation.reset()
                  detailQuery.refetch()
                }}
                className="text-xs font-semibold underline"
              >
                Обновить данные
              </button>
            }
          >
            Студент загрузил новую версию файла, пока карточка была открыта. Обновите данные перед отправкой комментария.
          </AlertBanner>
        ) : commentErr ? (
          <p id={errorId} role="alert" className="text-xs font-medium text-[#B91C1C]">
            {commentErr.message}
          </p>
        ) : null}

        <form onSubmit={handleCommentSubmit} className="space-y-3 pt-1">
          <div className="space-y-1.5">
            <label htmlFor={textareaId} className="block text-xs font-semibold text-[#212529]">
              Новый комментарий (переведёт работу в статус «Оценена»)
            </label>
            <textarea
              id={textareaId}
              rows={3}
              required
              value={commentText}
              onChange={(e) => setCommentText(e.target.value)}
              aria-invalid={commentErr ? true : undefined}
              aria-describedby={commentErr ? errorId : undefined}
              placeholder="Напишите замечание или отзыв к работе…"
              className="w-full rounded border border-[#CED4DA] bg-white p-3 text-sm text-[#212529] placeholder:text-[#6C757D] focus:border-[#2B509A] focus:outline-none"
            />
          </div>

          <button
            type="submit"
            disabled={commentMutation.isPending || commentText.trim().length === 0}
            className="inline-flex h-10 w-full items-center justify-center rounded bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#2B509A] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {commentMutation.isPending ? 'Сохранение…' : 'Сохранить комментарий и оценить'}
          </button>
        </form>
      </div>
    </div>
  )
}
