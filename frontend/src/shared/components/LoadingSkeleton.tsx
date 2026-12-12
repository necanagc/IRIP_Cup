import { cn } from '@/shared/lib/cn'

interface LoadingSkeletonProps {
  lines?: number
  className?: string
}

export function LoadingSkeleton({ lines = 3, className }: LoadingSkeletonProps) {
  return (
    <div aria-busy="true" aria-label="Загрузка данных" className={cn('space-y-3 animate-pulse', className)}>
      {Array.from({ length: lines }).map((_, idx) => (
        <div
          key={idx}
          className={cn(
            'h-4 rounded bg-[#E9ECEF]',
            idx === 0 ? 'w-2/3' : idx === lines - 1 ? 'w-1/2' : 'w-full',
          )}
        />
      ))}
    </div>
  )
}
