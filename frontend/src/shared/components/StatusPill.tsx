import { cn } from '@/shared/lib/cn'

export type PillTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'

const toneClasses: Record<PillTone, { box: string; dot: string }> = {
  neutral: {
    box: 'border-sdo-border bg-sdo-surface text-[#495057]',
    dot: 'bg-[#ADB5BD]',
  },
  success: {
    box: 'border-sdo-border bg-sdo-surface text-sdo-text',
    dot: 'bg-[#6C757D]',
  },
  warning: {
    box: 'border-sdo-border bg-sdo-surface text-[#6B4F00]',
    dot: 'bg-[#B78103]',
  },
  danger: {
    box: 'border-sdo-border bg-sdo-surface text-[#842029]',
    dot: 'bg-sdo-danger',
  },
  info: {
    box: 'border-sdo-border bg-sdo-surface text-sdo-blue-hover',
    dot: 'bg-sdo-blue',
  },
}

interface StatusPillProps {
  tone?: PillTone
  children: React.ReactNode
  className?: string
}

export function StatusPill({ tone = 'neutral', children, className }: StatusPillProps) {
  const styles = toneClasses[tone]
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded border px-2 py-0.5 text-xs font-semibold tabular-nums whitespace-nowrap',
        styles.box,
        className,
      )}
    >
      <span className={cn('size-1.5 shrink-0 rounded-full', styles.dot)} aria-hidden="true" />
      {children}
    </span>
  )
}
