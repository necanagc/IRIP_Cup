import { cn } from '@/shared/lib/cn'

interface ProgressBarProps {
  percent: number | null | undefined
  colorClass?: string
  className?: string
}

export function ProgressBar({
  percent,
  colorClass = 'bg-sdo-blue',
  className,
}: ProgressBarProps) {
  if (percent === null || percent === undefined || Number.isNaN(percent)) {
    return null
  }
  const clamped = Math.min(100, Math.max(0, percent))
  return (
    <div className={cn('h-1.5 w-full overflow-hidden rounded-[2px] bg-[#E9ECEF]', className)}>
      <div className={cn('h-full rounded-[2px]', colorClass)} style={{ width: `${clamped}%` }} />
    </div>
  )
}
