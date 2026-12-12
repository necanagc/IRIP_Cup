import { apiClient, unwrapOrThrow } from '@/api/client'
import type {
  CreateCommentRequest,
  DisplaySubmissionStatus,
  StudentSubmissionListResponse,
  SubmissionDetail,
  TeacherComment,
} from '@/api/types'

export interface ListSubmissionsParams {
  group_name?: string
  display_status?: DisplaySubmissionStatus
}

export async function listSubmissions(
  params?: ListSubmissionsParams,
): Promise<StudentSubmissionListResponse> {
  const res = await apiClient.GET('/api/v1/submissions', {
    params: params ? { query: params } : undefined,
  })
  return unwrapOrThrow(res, 'Не удалось загрузить список работ студентов')
}

export async function submitWork(file: File): Promise<SubmissionDetail> {
  const formData = new FormData()
  formData.append('file', file)

  const res = await apiClient.POST('/api/v1/submissions', {
    body: formData as unknown as { file: string },
  })
  return unwrapOrThrow(res, 'Не удалось отправить работу')
}

export async function getMySubmission(): Promise<SubmissionDetail | null> {
  const res = await apiClient.GET('/api/v1/submissions/me')
  if (res.response.status === 404) {
    return null
  }
  return unwrapOrThrow(res, 'Не удалось загрузить вашу работу')
}

export async function getSubmission(submissionId: string): Promise<SubmissionDetail> {
  const res = await apiClient.GET('/api/v1/submissions/{submissionId}', {
    params: { path: { submissionId } },
  })
  return unwrapOrThrow(res, 'Не удалось загрузить карточку работы')
}

export async function addComment(
  submissionId: string,
  body: CreateCommentRequest,
): Promise<TeacherComment> {
  const res = await apiClient.POST('/api/v1/submissions/{submissionId}/comments', {
    params: { path: { submissionId } },
    body,
  })
  return unwrapOrThrow(res, 'Не удалось сохранить комментарий')
}

function parseFilenameFromContentDisposition(header: string | null): string | null {
  if (!header) return null
  const utf8Match = header.match(/filename\*\s*=\s*UTF-8''([^;]+)/i)
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].trim().replace(/^"|"$/g, ''))
    } catch {
      return utf8Match[1].trim()
    }
  }
  const asciiMatch = header.match(/filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;]+)/i)
  const raw = asciiMatch?.[1] ?? asciiMatch?.[2]
  return raw ? raw.trim() : null
}

export async function downloadSubmissionFile(submissionId: string, fallbackFileName: string): Promise<void> {
  const res = await apiClient.GET('/api/v1/submissions/{submissionId}/file', {
    params: { path: { submissionId } },
    parseAs: 'blob',
  })

  const blob = unwrapOrThrow(res, 'Не удалось скачать файл работы')
  const fileName =
    parseFilenameFromContentDisposition(res.response.headers.get('Content-Disposition')) ?? fallbackFileName

  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}
