import { API_BASE_URL, apiClient, getAccessToken, unwrapOrThrow } from '@/api/client'
import type {
  CreateCommentRequest,
  StudentSubmissionListResponse,
  SubmissionDetail,
  TeacherComment,
} from '@/api/types'
import { ApiRequestError } from '@/shared/lib/errors'

export async function listSubmissions(): Promise<StudentSubmissionListResponse> {
  const res = await apiClient.GET('/api/v1/submissions')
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

export async function downloadSubmissionFile(submissionId: string, fallbackFileName: string): Promise<void> {
  const token = getAccessToken()
  const response = await fetch(`${API_BASE_URL}/api/v1/submissions/${submissionId}/file`, {
    method: 'GET',
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  })

  if (!response.ok) {
    throw new ApiRequestError(response.status, `HTTP_${response.status}`, 'Не удалось скачать файл работы')
  }

  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fallbackFileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}
