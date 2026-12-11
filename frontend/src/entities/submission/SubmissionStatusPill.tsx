import type { DisplaySubmissionStatus } from '@/api/types'
import { StatusPill, type PillTone } from '@/shared/components/StatusPill'

const statusMeta: Record<DisplaySubmissionStatus, { label: string; tone: PillTone }> = {
  not_submitted: { label: 'Не сдана', tone: 'neutral' },
  ungraded: { label: 'Не оценена', tone: 'warning' },
  evaluated: { label: 'Оценена', tone: 'success' },
}

export function SubmissionStatusPill({ status }: { status: DisplaySubmissionStatus }) {
  const meta = statusMeta[status]
  return <StatusPill tone={meta.tone}>{meta.label}</StatusPill>
}
