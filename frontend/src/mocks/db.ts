import type {
  AdminDashboardStats,
  DraftCheckMode,
  DraftCheckResponse,
  StudentSubmissionListItem,
  SubmissionDetail,
  Topic,
  User,
} from '@/api/types'

export interface MockAccount {
  password: string
  user: User
}

export const MOCK_ACCOUNTS: Record<string, MockAccount> = {
  student: {
    password: 'student',
    user: {
      id: '11111111-1111-4111-8111-111111111111',
      login: 'student',
      role: 'student',
      display_name: 'Иванов Иван Алексеевич',
      group_name: 'ДЕМО-01-00',
      created_at: '2026-09-01T09:00:00Z',
    },
  },
  teacher: {
    password: 'teacher',
    user: {
      id: '22222222-2222-4222-8222-222222222222',
      login: 'teacher',
      role: 'teacher',
      display_name: 'Петров Алексей Сергеевич',
      group_name: null,
      created_at: '2026-09-01T09:00:00Z',
    },
  },
  admin: {
    password: 'admin',
    user: {
      id: '33333333-3333-4333-8333-333333333333',
      login: 'admin',
      role: 'admin',
      display_name: 'Смирнова Елена Викторовна',
      group_name: null,
      created_at: '2026-09-01T09:00:00Z',
    },
  },
}

export const MOCK_TOPIC: Topic = {
  id: '44444444-4444-4444-8444-444444444444',
  title: 'Курсовая работа / ВКР (осенний семестр)',
  deadline_at: '2026-12-20T23:59:00+03:00',
  is_deadline_passed: false,
  gost_profile: {
    id: '55555555-5555-4555-8555-555555555555',
    code: 'gost_7_32_base',
    name: 'ГОСТ 7.32-2017 (базовый)',
    department: 'Кафедра индустриального программирования (ИРИП РТУ МИРЭА)',
    updated_at: '2026-11-15T10:00:00Z',
  },
  created_at: '2026-09-01T09:00:00Z',
}

export interface StoredDraft {
  data: DraftCheckResponse
  aiReadyAt: number
}

export const mockDrafts = new Map<string, StoredDraft>()

const initialSubmissions: Record<string, SubmissionDetail> = {
  '66666666-6666-4666-8666-666666666601': {
    id: '66666666-6666-4666-8666-666666666601',
    topic_id: MOCK_TOPIC.id,
    student: {
      id: MOCK_ACCOUNTS.student.user.id,
      display_name: MOCK_ACCOUNTS.student.user.display_name,
      group_name: MOCK_ACCOUNTS.student.user.group_name,
    },
    file_name: 'kursovaya_ivanov_v2.docx',
    file_format: 'docx',
    status: 'evaluated',
    display_status: 'evaluated',
    upload_count: 2,
    uploaded_at: '2026-12-08T12:15:00Z',
    created_at: '2026-12-06T10:00:00Z',
    updated_at: '2026-12-08T14:20:00Z',
    gost_report: {
      status: 'passed',
      errors_count: 0,
      warnings_count: 0,
      issues: [],
    },
    ai_report: {
      status: 'done',
      ai_probability_score: 0.14,
      band: 'low',
      confidence: 'normal',
      model_version: 'onnx-v1.0',
      flagged_chunks: [],
    },
    comments: [
      {
        id: '77777777-7777-4777-8777-777777777700',
        submission_id: '66666666-6666-4666-8666-666666666601',
        teacher_id: MOCK_ACCOUNTS.teacher.user.id,
        teacher_display_name: 'Петров А.С.',
        comment_text:
          'По первой версии работы: необходимо исправить левое поле (должно быть 30 мм) и привести шрифт во втором разделе к Times New Roman 14 пт.\nТакже проверьте подписи под рисунками — после номера должно стоять длинное тире, а не пробел.',
        submission_uploaded_at: '2026-12-06T10:00:00Z',
        is_for_current_version: false,
        created_at: '2026-12-07T11:30:00Z',
      },
      {
        id: '77777777-7777-4777-8777-777777777702',
        submission_id: '66666666-6666-4666-8666-666666666601',
        teacher_id: MOCK_ACCOUNTS.teacher.user.id,
        teacher_display_name: 'Петров А.С.',
        comment_text: 'Замечание по списку литературы: оформите источники по ГОСТ 7.0.100 (пронумеруйте без точек после скобок).',
        submission_uploaded_at: '2026-12-06T10:00:00Z',
        is_for_current_version: false,
        created_at: '2026-12-07T16:45:00Z',
      },
      {
        id: '77777777-7777-4777-8777-777777777701',
        submission_id: '66666666-6666-4666-8666-666666666601',
        teacher_id: MOCK_ACCOUNTS.teacher.user.id,
        teacher_display_name: 'Петров А.С.',
        comment_text: 'Оформление соответствует ГОСТ 7.32. Предыдущие замечания исправлены, работа зачтена.',
        submission_uploaded_at: '2026-12-08T12:15:00Z',
        is_for_current_version: true,
        created_at: '2026-12-08T14:20:00Z',
      },
    ],
  },
  '66666666-6666-4666-8666-666666666602': {
    id: '66666666-6666-4666-8666-666666666602',
    topic_id: MOCK_TOPIC.id,
    student: {
      id: '11111111-1111-4111-8111-111111111112',
      display_name: 'Сидорова Мария Викторовна',
      group_name: 'ДЕМО-01-00',
    },
    file_name: 'sidorova_kr.docx',
    file_format: 'docx',
    status: 'checked',
    display_status: 'ungraded',
    upload_count: 1,
    uploaded_at: '2026-12-09T11:04:00Z',
    created_at: '2026-12-09T11:04:00Z',
    updated_at: '2026-12-09T11:04:30Z',
    gost_report: {
      status: 'failed',
      errors_count: 1,
      warnings_count: 1,
      issues: [
        {
          rule_code: 'GOST_MARGINS_LEFT',
          severity: 'error',
          message: 'Левое поле страницы не соответствует стандарту',
          chapter: 'Весь документ',
          quote: null,
          expected: '30 мм',
          actual: '20 мм',
          paragraph_index: 0,
        },
        {
          rule_code: 'GOST_CAPTION_DASH',
          severity: 'warning',
          message: 'В подписи рисунка отсутствует тире после номера',
          chapter: '2. Архитектура',
          quote: 'Рисунок 1 Схема архитектуры системы',
          expected: 'Рисунок 1 — ...',
          actual: 'Рисунок 1 ...',
          paragraph_index: 42,
        },
      ],
    },
    ai_report: {
      status: 'done',
      ai_probability_score: 0.64,
      band: 'review',
      confidence: 'normal',
      model_version: 'onnx-v1.0',
      flagged_chunks: [
        {
          start_char: 1420,
          end_char: 1680,
          quote:
            'В современной практике разработки программного обеспечения ключевую роль играет модульность и разделение ответственности между слоями.',
          ai_probability: 0.68,
        },
      ],
    },
    comments: [],
  },
}

export const mockSubmissions = new Map<string, SubmissionDetail>(Object.entries(initialSubmissions))

export const mockExtraStudents: { id: string; display_name: string; group_name: string }[] = [
  {
    id: '11111111-1111-4111-8111-111111111113',
    display_name: 'Козлов Дмитрий Сергеевич',
    group_name: 'ДЕМО-02-00',
  },
  {
    id: '11111111-1111-4111-8111-111111111114',
    display_name: 'Соколова Анна Павловна',
    group_name: 'ДЕМО-02-00',
  },
]

export function buildMockDraftReport(fileName: string, mode: DraftCheckMode): StoredDraft {
  const id = crypto.randomUUID()
  const now = new Date()
  const expires = new Date(now.getTime() + 15 * 60_000)

  const includeGost = mode === 'gost_only' || mode === 'gost_and_ai'
  const includeAi = mode === 'ai_only' || mode === 'gost_and_ai'

  const data: DraftCheckResponse = {
    id,
    owner_user_id: MOCK_ACCOUNTS.student.user.id,
    mode,
    file_name: fileName,
    gost_report: includeGost
      ? {
          status: 'failed',
          errors_count: 3,
          warnings_count: 3,
          issues: [
            {
              rule_code: 'GOST_FONT_FAMILY',
              severity: 'error',
              message: 'Шрифт основного текста отличается от Times New Roman 14 пт',
              chapter: '1. Введение',
              quote:
                'В данной курсовой работе рассматривается архитектура автоматизированной системы нормоконтроля и её интеграция с учебным порталом.',
              expected: 'Times New Roman, 14 пт',
              actual: 'Arial, 12 пт',
              paragraph_index: 12,
            },
            {
              rule_code: 'GOST_MARGINS_LEFT',
              severity: 'error',
              message: 'Левое поле страницы меньше допустимого',
              chapter: 'Весь документ',
              quote: null,
              expected: '30 мм',
              actual: '20 мм',
              paragraph_index: 0,
            },
            {
              rule_code: 'GOST_LINE_SPACING',
              severity: 'error',
              message: 'Межстрочный интервал не соответствует полуторному',
              chapter: '2. Архитектура',
              quote:
                'Сервис обработки документов построен по модульному принципу и изолирует разбор XML-структуры от бизнес-логики проверки.',
              expected: '1.5',
              actual: '1.15',
              paragraph_index: 29,
            },
            {
              rule_code: 'GOST_CAPTION_DASH',
              severity: 'warning',
              message: 'Отсутствует тире после номера рисунка',
              chapter: '2. Архитектура',
              quote: 'Рисунок 1 Схема архитектуры системы',
              expected: 'Рисунок 1 — ...',
              actual: 'Рисунок 1 ...',
              paragraph_index: 38,
            },
            {
              rule_code: 'GOST_FIRST_LINE_INDENT',
              severity: 'warning',
              message: 'Абзацный отступ отличается от стандартного',
              chapter: '3. Реализация',
              quote: 'Для хранения временных проверок используется кэш с ограниченным сроком жизни записей.',
              expected: '1.25 см',
              actual: '1.0 см',
              paragraph_index: 54,
            },
            {
              rule_code: 'GOST_HEADING_DOT',
              severity: 'warning',
              message: 'Точка в конце заголовка раздела не допускается',
              chapter: '4. Заключение',
              quote: '4. Заключение.',
              expected: 'Без точки в конце',
              actual: '4. Заключение.',
              paragraph_index: 81,
            },
          ],
        }
      : undefined,
    ai_report: includeAi
      ? {
          status: 'queued',
          ai_probability_score: null,
          flagged_chunks: [],
        }
      : undefined,
    created_at: now.toISOString(),
    expires_at: expires.toISOString(),
  }

  return {
    data,
    aiReadyAt: Date.now() + 2500,
  }
}

export function buildTeacherListItems(): StudentSubmissionListItem[] {
  const byStudentId = new Map<string, SubmissionDetail>()
  for (const sub of mockSubmissions.values()) {
    byStudentId.set(sub.student.id, sub)
  }

  const allStudents = [
    {
      id: MOCK_ACCOUNTS.student.user.id,
      display_name: MOCK_ACCOUNTS.student.user.display_name,
      group_name: MOCK_ACCOUNTS.student.user.group_name ?? 'ДЕМО-01-00',
    },
    {
      id: '11111111-1111-4111-8111-111111111112',
      display_name: 'Сидорова Мария Викторовна',
      group_name: 'ДЕМО-01-00',
    },
    ...mockExtraStudents,
  ]

  return allStudents.map((st) => {
    const sub = byStudentId.get(st.id)
    if (!sub) {
      return {
        student_id: st.id,
        student_display_name: st.display_name,
        student_group_name: st.group_name,
        display_status: 'not_submitted',
        submission_id: null,
        file_name: null,
        upload_count: 0,
        uploaded_at: null,
        ai_probability_score: null,
      }
    }
    return {
      student_id: st.id,
      student_display_name: st.display_name,
      student_group_name: st.group_name,
      display_status: sub.display_status,
      submission_id: sub.id,
      submission_status: sub.status,
      file_name: sub.file_name,
      upload_count: sub.upload_count,
      uploaded_at: sub.uploaded_at,
      gost_status: sub.gost_report.status,
      ml_status: sub.ai_report.status,
      ai_probability_score: sub.ai_report.ai_probability_score,
    }
  })
}

export function buildAdminStats(): AdminDashboardStats {
  const items = buildTeacherListItems()
  const calc = (subset: StudentSubmissionListItem[]) => {
    const total = subset.length
    const submitted = subset.filter((i) => i.display_status !== 'not_submitted')
    const evaluated = subset.filter((i) => i.display_status === 'evaluated')
    const gostPassed = submitted.filter((i) => i.gost_status === 'passed')
    const aiChecked = submitted.filter((i) => i.ml_status === 'done' && i.ai_probability_score !== null)

    const avgAi =
      aiChecked.length > 0
        ? (aiChecked.reduce((acc, cur) => acc + (cur.ai_probability_score ?? 0), 0) / aiChecked.length) * 100
        : null

    return {
      total_students: total,
      submitted_count: submitted.length,
      evaluated_count: evaluated.length,
      gost_passed_count: gostPassed.length,
      ai_checked_count: aiChecked.length,
      submitted_percent: total > 0 ? (submitted.length / total) * 100 : null,
      gost_passed_percent: submitted.length > 0 ? (gostPassed.length / submitted.length) * 100 : null,
      average_ai_percent: avgAi,
    }
  }

  const groupNames = Array.from(new Set(items.map((i) => i.student_group_name ?? 'Без группы'))).sort()

  return {
    topic_id: MOCK_TOPIC.id,
    topic_title: MOCK_TOPIC.title,
    deadline_at: MOCK_TOPIC.deadline_at,
    overall: calc(items),
    groups: groupNames.map((group_name) => ({
      group_name,
      metrics: calc(items.filter((i) => (i.student_group_name ?? 'Без группы') === group_name)),
    })),
  }
}
