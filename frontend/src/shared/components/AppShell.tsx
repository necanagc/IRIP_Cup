import { HeaderSdo, type NavTab } from '@/shared/components/HeaderSdo'
export type { NavTab }

interface AppShellProps {
  tabs?: NavTab[]
  userDisplayName?: string
  userSubtitle?: string
  rightHint?: string
  onLogout?: () => void
  children: React.ReactNode
}

export function AppShell({
  tabs,
  userDisplayName,
  userSubtitle,
  rightHint,
  onLogout,
  children,
}: AppShellProps) {
  return (
    <div className="flex min-h-dvh flex-col bg-[#F8F9FA] text-[#212529]">
      <HeaderSdo
        tabs={tabs}
        userDisplayName={userDisplayName}
        userSubtitle={userSubtitle}
        rightHint={rightHint}
        onLogout={onLogout}
      />
      <main className="mx-auto w-full max-w-[1440px] flex-1 px-4 py-6 sm:px-8">
        {children}
      </main>
    </div>
  )
}
