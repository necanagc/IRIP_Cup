import { AlertTriangle, Info } from 'lucide-react'
import { cn } from '@/shared/lib/cn'

type BannerVariant = 'deadline' | 'error' | 'info'

const variantClasses: Record<BannerVariant, string> = {
  deadline: 'bg-[#FDF4DF] border-[#D9A441] text-[#7C5814]',
  error: 'bg-[#FEE2E2] border-[#FCA5A5] text-[#B91C1C]',
  info: 'bg-[#F4F7FC] border-[#8EA8DB] text-[#1F3D7A]',
}

interface AlertBannerProps {
  variant?: BannerVariant
  title?: string
  children: React.ReactNode
  action?: React.ReactNode
  className?: string
  role?: 'alert' | 'status'
}

export function AlertBanner({
  variant = 'info',
  title,
  children,
  action,
  className,
  role = 'status',
}: AlertBannerProps) {
  const Icon = variant === 'info' ? Info : AlertTriangle
  return (
    <div
      role={role}
      className={cn(
        'flex flex-col gap-2 rounded-md border px-4 py-3 text-sm sm:flex-row sm:items-center sm:justify-between',
        variantClasses[variant],
        className,
      )}
    >
      <div className="flex min-w-0 items-start gap-2.5">
        <Icon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0 text-pretty wrap-anywhere">
          {title ? <span className="font-semibold">{title}: </span> : null}
          <span>{children}</span>
        </div>
      </div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </div>
  )
}
