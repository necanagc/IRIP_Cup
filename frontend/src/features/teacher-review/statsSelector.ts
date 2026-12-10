import type { StudentSubmissionListItem } from '@/api/types'

export interface TeacherTopicSummary {
  total: number
  submitted: number
  ungraded: number
  evaluated: number
}

// Isolated selector over items[] so it can be swapped for a dedicated stats endpoint later
export function selectTeacherTopicSummary(items: StudentSubmissionListItem[]): TeacherTopicSummary {
  let submitted = 0
  let ungraded = 0
  let evaluated = 0

  for (const item of items) {
    if (item.display_status !== 'not_submitted') {
      submitted += 1
    }
    if (item.display_status === 'ungraded') {
      ungraded += 1
    } else if (item.display_status === 'evaluated') {
      evaluated += 1
    }
  }

  return {
    total: items.length,
    submitted,
    ungraded,
    evaluated,
  }
}
