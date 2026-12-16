import type { TeacherComment } from '@/api/types'
import { StatusPill } from '@/shared/components/StatusPill'
import { cn } from '@/shared/lib/cn'
import { formatDateTime } from '@/shared/lib/format'

interface TeacherCommentsListProps {
  comments: TeacherComment[]
  maxHeightClass?: string
}

export function TeacherCommentsList({
  comments,
  maxHeightClass = 'max-h-[460px]',
}: TeacherCommentsListProps) {
  if (comments.length === 0) {
    return (
      <p className="text-sm text-sdo-muted text-pretty">
        Комментариев преподавателя пока нет.
      </p>
    )
  }

  const sorted = [...comments].sort(
    (a, b) => Date.parse(b.created_at) - Date.parse(a.created_at),
  )

  return (
    <ul className={cn('divide-y divide-[#E5E8EB] overflow-y-auto pr-1', maxHeightClass)}>
      {sorted.map((comment) => (
        <li
          key={comment.id}
          className={cn(
            'min-w-0 space-y-2 py-3.5 first:pt-1 last:pb-1',
            comment.is_for_current_version ? '' : 'opacity-75',
          )}
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
              <span className="text-sm font-bold text-sdo-text">
                {comment.teacher_display_name}
              </span>
              <span className="text-xs text-sdo-muted tabular-nums">
                {formatDateTime(comment.created_at)}
              </span>
            </div>
            <StatusPill tone={comment.is_for_current_version ? 'info' : 'neutral'}>
              {comment.is_for_current_version ? 'К текущей версии' : 'К прошлой версии'}
            </StatusPill>
          </div>
          <p className="whitespace-pre-wrap text-sm leading-relaxed text-sdo-text text-pretty wrap-anywhere">
            {comment.comment_text}
          </p>
        </li>
      ))}
    </ul>
  )
}
