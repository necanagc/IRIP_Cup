import { cn } from '@/shared/lib/cn'

export type PillTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'

const toneClasses: Record<PillTone, string> = {
  neutral: 'bg-[#F3F4F6] text-[#4B5563]',
  success: 'bg-[#E6F4EA] text-[#157347]',
  warning: 'bg-[#FFF8C5] text-[#9A6700]',
  danger: 'bg-[#FEE2E2] text-[#B91C1C]',
  info: 'bg-[#EEF2FA] text-[#2B509A]',
}

interface StatusPillProps {
  tone?: PillTone
  children: React.ReactNode
  className?: string
}

export function StatusPill({ tone = 'neutral', children, className }: StatusPillProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold tabular-nums whitespace-nowrap',
        toneClasses[tone],
        className,
      )}
    >
      {children}
    </span>
  )
}
