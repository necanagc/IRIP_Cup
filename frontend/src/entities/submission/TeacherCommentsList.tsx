import type { TeacherComment } from '@/api/types'
import { StatusPill } from '@/shared/components/StatusPill'
import { formatDateTime } from '@/shared/lib/format'

interface TeacherCommentsListProps {
  comments: TeacherComment[]
}

export function TeacherCommentsList({ comments }: TeacherCommentsListProps) {
  if (comments.length === 0) {
    return (
      <p className="text-sm text-[#6C757D] text-pretty">
        Комментариев преподавателя пока нет.
      </p>
    )
  }

  return (
    <ul className="space-y-3">
      {comments.map((comment) => (
        <li
          key={comment.id}
          className="space-y-2 rounded-md border border-[#DEE2E6] bg-[#F8F9FA] p-3.5"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm font-bold text-[#212529]">
              {comment.teacher_display_name}
            </span>
            <StatusPill tone={comment.is_for_current_version ? 'success' : 'neutral'}>
              {comment.is_for_current_version ? 'К текущей версии' : 'К прошлой версии'}
            </StatusPill>
          </div>
          <p className="text-xs text-[#6C757D] tabular-nums">
            {formatDateTime(comment.created_at)}
          </p>
          <p className="whitespace-pre-wrap text-sm text-[#212529] text-pretty">
            {comment.comment_text}
          </p>
        </li>
      ))}
    </ul>
  )
}
