import { useState } from 'react'
import { NavLink } from 'react-router-dom'
import { Menu, X } from 'lucide-react'
import { cn } from '@/shared/lib/cn'

export interface NavTab {
  to: string
  label: string
}

interface HeaderSdoProps {
  tabs?: NavTab[]
  userDisplayName?: string
  userSubtitle?: string
  rightHint?: string
  onLogout?: () => void
}

export function HeaderSdo({
  tabs = [],
  userDisplayName,
  userSubtitle,
  rightHint,
  onLogout,
}: HeaderSdoProps) {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  return (
    <header className="sticky top-0 z-30 bg-sdo-blue text-white">
      <div className="mx-auto flex h-15 max-w-[1440px] items-center justify-between gap-4 px-4 sm:px-8">
        <div className="flex items-center gap-8">
          <span className="text-base font-bold tracking-normal whitespace-nowrap">
            МИРЭА Нормоконтроль
          </span>

          {tabs.length > 0 ? (
            <nav aria-label="Основная навигация" className="hidden items-center gap-6 md:flex">
              {tabs.map((tab) => (
                <NavLink
                  key={tab.to}
                  to={tab.to}
                  className={({ isActive }) =>
                    cn(
                      'flex h-15 items-center border-b-[3px] px-1 text-sm transition-colors whitespace-nowrap',
                      isActive
                        ? 'border-white font-semibold text-white'
                        : 'border-transparent text-white/80 hover:text-white',
                    )
                  }
                >
                  {tab.label}
                </NavLink>
              ))}
            </nav>
          ) : null}
        </div>

        <div className="flex items-center gap-3">
          {rightHint ? (
            <span className="hidden text-xs text-white/85 sm:inline">{rightHint}</span>
          ) : null}

          {userDisplayName ? (
            <span className="hidden max-w-xs truncate text-[13px] font-medium text-white/95 sm:inline">
              {userDisplayName}
              {userSubtitle ? ` (${userSubtitle})` : ''}
            </span>
          ) : null}

          {onLogout ? (
            <button
              type="button"
              onClick={onLogout}
              className="hidden h-[30px] items-center rounded bg-white/15 px-3 text-xs font-medium text-white hover:bg-white/25 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white sm:inline-flex"
            >
              Выйти
            </button>
          ) : null}

          {(tabs.length > 0 || onLogout) ? (
            <button
              type="button"
              aria-label={mobileMenuOpen ? 'Закрыть меню' : 'Открыть меню'}
              aria-expanded={mobileMenuOpen}
              onClick={() => setMobileMenuOpen((v) => !v)}
              className="inline-flex size-9 items-center justify-center rounded bg-white/15 text-white hover:bg-white/25 md:hidden"
            >
              {mobileMenuOpen ? <X className="size-5" aria-hidden="true" /> : <Menu className="size-5" aria-hidden="true" />}
            </button>
          ) : null}
        </div>
      </div>

      {mobileMenuOpen ? (
        <div className="border-t border-white/15 bg-sdo-blue-hover px-4 py-3 md:hidden">
          {userDisplayName ? (
            <div className="mb-3 border-b border-white/15 pb-2.5 text-xs">
              <div className="font-semibold text-white">{userDisplayName}</div>
              {userSubtitle ? <div className="text-white/75">{userSubtitle}</div> : null}
            </div>
          ) : null}

          {tabs.length > 0 ? (
            <nav aria-label="Мобильная навигация" className="flex flex-col gap-1">
              {tabs.map((tab) => (
                <NavLink
                  key={tab.to}
                  to={tab.to}
                  onClick={() => setMobileMenuOpen(false)}
                  className={({ isActive }) =>
                    cn(
                      'rounded px-3 py-2 text-sm',
                      isActive ? 'bg-white/15 font-semibold text-white' : 'text-white/80 hover:bg-white/10',
                    )
                  }
                >
                  {tab.label}
                </NavLink>
              ))}
            </nav>
          ) : null}

          {onLogout ? (
            <button
              type="button"
              onClick={() => {
                setMobileMenuOpen(false)
                onLogout()
              }}
              className="mt-2 w-full rounded bg-white/15 px-3 py-2 text-left text-sm font-medium text-white hover:bg-white/25"
            >
              Выйти
            </button>
          ) : null}
        </div>
      ) : null}
    </header>
  )
}
