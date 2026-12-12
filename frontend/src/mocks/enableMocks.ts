import type { CreateCommentRequest, DraftCheckMode, LoginRequest, User } from '@/api/types'
import {
  MOCK_ACCOUNTS,
  MOCK_TOPIC,
  buildAdminStats,
  buildMockDraftReport,
  buildTeacherListItems,
  mockDrafts,
  mockSubmissions,
} from '@/mocks/db'

const STORAGE_SESSION_KEY = 'gostcontrol_dev_mock_login'
const submissionAiReadyAt = new Map<string, number>()

function jsonResponse(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function getActiveUser(): User | null {
  const savedLogin = window.localStorage.getItem(STORAGE_SESSION_KEY)
  if (!savedLogin) return null
  return MOCK_ACCOUNTS[savedLogin]?.user ?? null
}

function refreshPendingAiStatuses() {
  const now = Date.now()

  for (const [, stored] of mockDrafts) {
    if (stored.data.ai_report?.status === 'queued' && now >= stored.aiReadyAt) {
      stored.data.ai_report = {
        status: 'done',
        ai_probability_score: 0.34,
        band: 'low',
        confidence: 'normal',
        model_version: 'onnx-v1.0',
        flagged_chunks: [
          {
            start_char: 1420,
            end_char: 1680,
            quote:
              'В заключении следует отметить, что предложенный подход демонстрирует высокую эффективность при решении поставленных задач.',
            ai_probability: 0.37,
          },
          {
            start_char: 2150,
            end_char: 2430,
            quote:
              'Комплексный анализ предметной области позволяет выделить ключевые факторы, влияющие на производительность и надёжность информационной системы в условиях высокой нагрузки.',
            ai_probability: 0.62,
          },
        ],
      }
    }
  }

  for (const [id, sub] of mockSubmissions) {
    const readyAt = submissionAiReadyAt.get(id)
    if (sub.ai_report.status === 'queued' && readyAt && now >= readyAt) {
      sub.ai_report = {
        status: 'done',
        ai_probability_score: 0.56,
        band: 'review',
        confidence: 'normal',
        model_version: 'onnx-v1.0',
        flagged_chunks: [
          {
            start_char: 940,
            end_char: 1210,
            quote:
              'Таким образом, внедрение автоматизированного контроля оформления позволяет существенно сократить трудозатраты преподавателей и повысить качество выпускных квалификационных работ.',
            ai_probability: 0.74,
          },
          {
            start_char: 2040,
            end_char: 2310,
            quote:
              'Архитектурная модель строится на принципах слабой связанности компонентов, что обеспечивает гибкость масштабирования и простоту сопровождения программного комплекса.',
            ai_probability: 0.58,
          },
        ],
      }
      if (sub.status === 'pending') {
        sub.status = 'checked'
      }
      submissionAiReadyAt.delete(id)
    }
  }
}

export function enableDevMocks() {
  const originalFetch = window.fetch.bind(window)

  window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const request = input instanceof Request ? input : new Request(input, init)
    const url = new URL(request.url, window.location.origin)

    if (!url.pathname.startsWith('/api/v1/')) {
      return originalFetch(input, init)
    }

    refreshPendingAiStatuses()
    const path = url.pathname
    const method = request.method.toUpperCase()

    // Health
    if (path === '/api/v1/health' && method === 'GET') {
      return jsonResponse({ status: 'ok' })
    }

    // Auth
    if (path === '/api/v1/auth/login' && method === 'POST') {
      const body = (await request.json()) as LoginRequest
      const account = MOCK_ACCOUNTS[body.login.trim()]
      if (!account || account.password !== body.password) {
        return jsonResponse({ code: 'INVALID_CREDENTIALS', message: 'Неверный логин или пароль' }, 401)
      }
      window.localStorage.setItem(STORAGE_SESSION_KEY, account.user.login)
      return jsonResponse({
        access_token: `mock-jwt-${account.user.role}`,
        token_type: 'Bearer',
        expires_in: 900,
        user: account.user,
      })
    }

    if (path === '/api/v1/auth/refresh' && method === 'POST') {
      const user = getActiveUser()
      if (!user) {
        return jsonResponse({ code: 'UNAUTHORIZED', message: 'Сессия отсутствует' }, 401)
      }
      return jsonResponse({
        access_token: `mock-jwt-${user.role}`,
        token_type: 'Bearer',
        expires_in: 900,
        user,
      })
    }

    if (path === '/api/v1/auth/logout' && method === 'POST') {
      window.localStorage.removeItem(STORAGE_SESSION_KEY)
      return new Response(null, { status: 204 })
    }

    const currentUser = getActiveUser()
    if (!currentUser) {
      return jsonResponse({ code: 'UNAUTHORIZED', message: 'Требуется авторизация' }, 401)
    }

    if (path === '/api/v1/auth/me' && method === 'GET') {
      return jsonResponse(currentUser)
    }

    // Topic
    if (path === '/api/v1/topic' && method === 'GET') {
      return jsonResponse(MOCK_TOPIC)
    }

    // Draft checks
    if (path === '/api/v1/checks/draft' && method === 'POST') {
      const formData = await request.formData()
      const file = formData.get('file')
      const mode = (formData.get('mode') as DraftCheckMode | null) ?? 'gost_and_ai'
      const fileName = file instanceof File ? file.name : 'draft.docx'
      const stored = buildMockDraftReport(fileName, mode)
      mockDrafts.set(stored.data.id, stored)
      return jsonResponse(stored.data, 200)
    }

    const draftMatch = path.match(/^\/api\/v1\/checks\/draft\/([^/]+)$/)
    if (draftMatch && method === 'GET') {
      const stored = mockDrafts.get(draftMatch[1])
      if (!stored) {
        return jsonResponse({ code: 'NOT_FOUND', message: 'Черновик не найден' }, 404)
      }
      return jsonResponse(stored.data)
    }

    // Submissions
    if (path === '/api/v1/submissions' && method === 'GET') {
      if (currentUser.role !== 'teacher') {
        return jsonResponse({ code: 'FORBIDDEN', message: 'Доступно только преподавателю' }, 403)
      }
      const groupFilter = url.searchParams.get('group_name')
      const statusFilter = url.searchParams.get('display_status')
      const allItems = buildTeacherListItems()
      const items = allItems.filter((item) => {
        if (groupFilter && item.student_group_name !== groupFilter) return false
        if (statusFilter && item.display_status !== statusFilter) return false
        return true
      })
      return jsonResponse({
        topic: MOCK_TOPIC,
        items,
      })
    }

    if (path === '/api/v1/submissions' && method === 'POST') {
      if (currentUser.role !== 'student') {
        return jsonResponse({ code: 'FORBIDDEN', message: 'Доступно только студенту' }, 403)
      }
      const formData = await request.formData()
      const file = formData.get('file')
      const fileName = file instanceof File ? file.name : 'work.docx'
      const nowIso = new Date().toISOString()

      const existing = Array.from(mockSubmissions.values()).find((s) => s.student.id === currentUser.id)
      const id = existing?.id ?? crypto.randomUUID()
      const next = {
        id,
        topic_id: MOCK_TOPIC.id,
        student: {
          id: currentUser.id,
          display_name: currentUser.display_name,
          group_name: currentUser.group_name,
        },
        file_name: fileName,
        file_format: 'docx' as const,
        status: 'pending' as const,
        display_status: 'ungraded' as const,
        upload_count: (existing?.upload_count ?? 0) + 1,
        uploaded_at: nowIso,
        created_at: existing?.created_at ?? nowIso,
        updated_at: nowIso,
        gost_report: {
          status: 'failed' as const,
          errors_count: 4,
          warnings_count: 3,
          issues: [
            {
              rule_code: 'GOST_MARGINS_LEFT',
              severity: 'error' as const,
              message: 'Левое поле страницы меньше требуемого по стандарту',
              chapter: 'Весь документ',
              quote: null,
              expected: '30 мм',
              actual: '20 мм',
              paragraph_index: 0,
            },
            {
              rule_code: 'GOST_FONT_FAMILY',
              severity: 'error' as const,
              message: 'Шрифт основного текста отличается от Times New Roman 14 пт',
              chapter: '1. Анализ предметной области',
              quote:
                'В рамках данного исследования проводится сравнительный анализ существующих систем автоматической проверки академических текстов и их применимости в вузовской практике.',
              expected: 'Times New Roman, 14 пт',
              actual: 'Calibri, 11 пт',
              paragraph_index: 14,
            },
            {
              rule_code: 'GOST_LINE_SPACING',
              severity: 'error' as const,
              message: 'Межстрочный интервал не соответствует полуторному',
              chapter: '2. Проектирование системы',
              quote:
                'Модуль извлечения текста читает структуру документа и формирует плоский индекс абзацев с сохранением стилей.',
              expected: '1.5',
              actual: '1.15',
              paragraph_index: 33,
            },
            {
              rule_code: 'GOST_REQUIRED_SECTION',
              severity: 'error' as const,
              message: 'Отсутствует обязательный раздел «Список использованных источников»',
              chapter: 'Структура документа',
              quote: null,
              expected: 'Раздел «Список использованных источников»',
              actual: 'Не найден',
              paragraph_index: 95,
            },
            {
              rule_code: 'GOST_CAPTION_DASH',
              severity: 'warning' as const,
              message: 'В подписи рисунка рекомендуется поставить тире после номера',
              chapter: '1. Анализ предметной области',
              quote: 'Рисунок 1 Диаграмма вариантов использования',
              expected: 'Рисунок 1 — ...',
              actual: 'Рисунок 1 ...',
              paragraph_index: 18,
            },
            {
              rule_code: 'GOST_FIRST_LINE_INDENT',
              severity: 'warning' as const,
              message: 'Абзацный отступ отличается от стандартного значения',
              chapter: '2. Проектирование системы',
              quote:
                'Для взаимодействия между сервисами используется контракт gRPC с типизированными сообщениями.',
              expected: '1.25 см',
              actual: '1.0 см',
              paragraph_index: 41,
            },
            {
              rule_code: 'GOST_HEADING_DOT',
              severity: 'warning' as const,
              message: 'В конце заголовка раздела не ставится точка',
              chapter: '3. Заключение',
              quote: '3. Заключение.',
              expected: 'Без точки в конце',
              actual: '3. Заключение.',
              paragraph_index: 88,
            },
          ],
        },
        ai_report: {
          status: 'queued' as const,
          ai_probability_score: null,
          flagged_chunks: [],
        },
        comments: existing?.comments.map((c) => ({ ...c, is_for_current_version: false })) ?? [],
      }

      mockSubmissions.set(id, next)
      submissionAiReadyAt.set(id, Date.now() + 2500)
      return jsonResponse(next)
    }

    if (path === '/api/v1/submissions/me' && method === 'GET') {
      const sub = Array.from(mockSubmissions.values()).find((s) => s.student.id === currentUser.id)
      if (!sub) {
        return jsonResponse({ code: 'NOT_FOUND', message: 'Работа не сдана' }, 404)
      }
      return jsonResponse(sub)
    }

    const subDetailMatch = path.match(/^\/api\/v1\/submissions\/([^/]+)$/)
    if (subDetailMatch && method === 'GET') {
      const sub = mockSubmissions.get(subDetailMatch[1])
      if (!sub) {
        return jsonResponse({ code: 'NOT_FOUND', message: 'Работа не найдена' }, 404)
      }
      if (currentUser.role === 'student' && sub.student.id !== currentUser.id) {
        return jsonResponse({ code: 'FORBIDDEN', message: 'Нет доступа к чужой работе' }, 403)
      }
      return jsonResponse(sub)
    }

    const subFileMatch = path.match(/^\/api\/v1\/submissions\/([^/]+)\/file$/)
    if (subFileMatch && method === 'GET') {
      const sub = mockSubmissions.get(subFileMatch[1])
      if (!sub) {
        return jsonResponse({ code: 'NOT_FOUND', message: 'Файл не найден' }, 404)
      }
      return new Response(new Blob(['Mock DOCX content for testing'], { type: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document' }), {
        status: 200,
        headers: {
          'Content-Disposition': `attachment; filename*=UTF-8''${encodeURIComponent(sub.file_name)}`,
        },
      })
    }

    const commentMatch = path.match(/^\/api\/v1\/submissions\/([^/]+)\/comments$/)
    if (commentMatch && method === 'POST') {
      if (currentUser.role !== 'teacher') {
        return jsonResponse({ code: 'FORBIDDEN', message: 'Доступно только преподавателю' }, 403)
      }
      const sub = mockSubmissions.get(commentMatch[1])
      if (!sub) {
        return jsonResponse({ code: 'NOT_FOUND', message: 'Работа не найдена' }, 404)
      }
      const body = (await request.json()) as CreateCommentRequest
      if (body.submission_uploaded_at !== sub.uploaded_at) {
        return jsonResponse(
          { code: 'VERSION_CONFLICT', message: 'Студент обновил файл. Обновите страницу.' },
          409,
        )
      }
      const comment = {
        id: crypto.randomUUID(),
        submission_id: sub.id,
        teacher_id: currentUser.id,
        teacher_display_name: currentUser.display_name,
        comment_text: body.comment_text,
        submission_uploaded_at: sub.uploaded_at,
        is_for_current_version: true,
        created_at: new Date().toISOString(),
      }
      sub.comments.push(comment)
      sub.status = 'evaluated'
      sub.display_status = 'evaluated'
      return jsonResponse(comment, 201)
    }

    // Admin stats
    if (path === '/api/v1/admin/stats' && method === 'GET') {
      if (currentUser.role !== 'admin') {
        return jsonResponse({ code: 'FORBIDDEN', message: 'Доступно только администратору' }, 403)
      }
      return jsonResponse(buildAdminStats())
    }

    return originalFetch(input, init)
  }

  console.info('[DEV MOCKS] Локальные моки API активны. Учётки: student/student, teacher/teacher, admin/admin')
}
