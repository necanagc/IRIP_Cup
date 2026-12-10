import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { queryKeys } from '@/api/queryKeys'
import * as submissionsApi from '@/api/submissions'
import * as topicApi from '@/api/topic'
import { useAuthActions, useAuthState } from '@/app/auth/AuthContext'
import { AiReportView } from '@/entities/report/AiReportView'
import { GostReportView } from '@/entities/report/GostReportView'
import { SubmissionStatusPill } from '@/entities/submission/SubmissionStatusPill'
import { TeacherCommentsList } from '@/entities/submission/TeacherCommentsList'
import { studentTabs } from '@/pages/student/DraftCheckPage'
import { AlertBanner } from '@/shared/components/AlertBanner'
import { AppShell } from '@/shared/components/AppShell'
import { FileDropzone } from '@/shared/components/FileDropzone'
import { extractApiError } from '@/shared/lib/errors'
import { formatDateTime, formatDeadline } from '@/shared/lib/format'

export function SubmissionPage() {
  const { user } = useAuthState()
  const { logout } = useAuthActions()
  const queryClient = useQueryClient()
  const [pendingReplaceFile, setPendingReplaceFile] = useState<File | null>(null)

  const topicQuery = useQuery({
    queryKey: queryKeys.topic,
    queryFn: topicApi.getTopic,
  })

  const submissionQuery = useQuery({
    queryKey: queryKeys.mySubmission,
    queryFn: submissionsApi.getMySubmission,
    refetchInterval: (query) => {
      const status = query.state.data?.ai_report.status
      return status === 'queued' ? 2000 : false
    },
  })

  const uploadMutation = useMutation({
    mutationFn: submissionsApi.submitWork,
    onSuccess: (data) => {
      queryClient.setQueryData(queryKeys.mySubmission, data)
      setPendingReplaceFile(null)
    },
  })

  const topic = topicQuery.data
  const submission = submissionQuery.data
  const isDeadlinePassed = topic?.is_deadline_passed ?? false
  const uploadError = uploadMutation.error ? extractApiError(uploadMutation.error).message : null

  const handleFileSelect = (file: File) => {
    if (submission?.display_status === 'evaluated') {
      setPendingReplaceFile(file)
      return
    }
    uploadMutation.mutate(file)
  }

  return (
    <AppShell
      tabs={studentTabs}
      userDisplayName={user?.display_name}
      userSubtitle={user?.group_name ?? 'Студент'}
      onLogout={logout}
    >
      <div className="space-y-5">
        {topic ? (
          <AlertBanner
            variant={isDeadlinePassed ? 'error' : 'deadline'}
            title={topic.title}
          >
            {isDeadlinePassed
              ? `Срок сдачи истёк (${formatDeadline(topic.deadline_at)}). Загрузка и редактирование работы закрыты.`
              : `Приём работ открыт до ${formatDeadline(topic.deadline_at)}`}
          </AlertBanner>
        ) : null}

        <div className="grid grid-cols-1 gap-7 lg:grid-cols-[1fr_328px]">
          <div className="space-y-6 rounded-md border border-[#DEE2E6] bg-white p-5 sm:p-7">
            <h1 className="text-[22px] font-bold text-[#212529] text-balance">
              Сдача итоговой работы
            </h1>

            {submissionQuery.isLoading ? (
              <p className="text-sm text-[#6C757D]">Загрузка данных о сдаче…</p>
            ) : submissionQuery.isError ? (
              <AlertBanner variant="error" title="Ошибка" role="alert">
                {extractApiError(submissionQuery.error).message}
              </AlertBanner>
            ) : null}

            {submission ? (
              <div className="space-y-3 rounded-md border border-[#DEE2E6] bg-[#F8F9FA] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <span className="text-sm font-bold text-[#212529]">{submission.file_name}</span>
                    <SubmissionStatusPill status={submission.display_status} />
                  </div>
                  <span className="text-xs text-[#6C757D] tabular-nums">
                    Загружено: {formatDateTime(submission.uploaded_at)} (попытка №{submission.upload_count})
                  </span>
                </div>
              </div>
            ) : null}

            <FileDropzone
              title={submission ? 'Заменить сданную работу (.docx)' : 'Загрузить итоговую работу (.docx)'}
              hint={
                submission
                  ? 'Повторная отправка до дедлайна перезапишет файл и сбросит статус в «Не оценена» · до 25 МБ'
                  : 'Перетащите файл .docx сюда или выберите на компьютере · до 25 МБ'
              }
              buttonLabel={submission ? 'Заменить файл (.docx)' : 'Отправить преподавателю'}
              disabled={isDeadlinePassed}
              isLoading={uploadMutation.isPending}
              externalError={uploadError}
              onFileSelected={handleFileSelect}
            />

            {submission ? (
              <div className="space-y-6 border-t border-[#DEE2E6] pt-6">
                <GostReportView report={submission.gost_report} />
                <AiReportView report={submission.ai_report} />
              </div>
            ) : !submissionQuery.isLoading ? (
              <div className="rounded-md border border-[#DEE2E6] bg-[#F8F9FA] px-4 py-5 text-sm text-[#6C757D] text-pretty">
                Работа ещё не сдана. Загрузите готовый `.docx` выше — отчёт по ГОСТ 7.32 появится сразу, а ИИ-индикатор догрузится следом.
              </div>
            ) : null}
          </div>

          <aside className="h-fit space-y-4 rounded-md border border-[#DEE2E6] bg-white p-5">
            <h2 className="text-base font-bold text-[#212529]">Комментарии преподавателя</h2>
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
          <AlertDialog.Popup className="fixed top-1/2 left-1/2 z-50 w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 space-y-4 rounded-md border border-[#DEE2E6] bg-white p-6 shadow-lg">
            <AlertDialog.Title className="text-lg font-bold text-[#212529]">
              Перезаписать оценённую работу?
            </AlertDialog.Title>
            <AlertDialog.Description className="text-sm text-[#6C757D] text-pretty">
              Преподаватель уже оценил текущую версию. Если вы загрузите новый файл «{pendingReplaceFile?.name}», старый файл будет заменён, а статус сбросится в «Не оценена».
            </AlertDialog.Description>
            <div className="flex justify-end gap-2 pt-2">
              <AlertDialog.Close className="inline-flex h-9 items-center rounded border border-[#CED4DA] bg-white px-4 text-sm font-medium text-[#212529] hover:bg-[#F8F9FA]">
                Отмена
              </AlertDialog.Close>
              <button
                type="button"
                onClick={() => {
                  if (pendingReplaceFile) {
                    uploadMutation.mutate(pendingReplaceFile)
                  }
                }}
                className="inline-flex h-9 items-center rounded bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A]"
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
