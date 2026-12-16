import { useState } from 'react'
import type { GostReport, GostStatus, IssueSeverity } from '@/api/types'
import { StatusPill, type PillTone } from '@/shared/components/StatusPill'
import { cn } from '@/shared/lib/cn'

const statusMap: Record<GostStatus, { label: string; tone: PillTone }> = {
  passed: { label: 'Оформление в норме', tone: 'success' },
  warnings: { label: 'Есть недочёты', tone: 'warning' },
  failed: { label: 'Есть ошибки оформления', tone: 'danger' },
}

interface GostReportViewProps {
  report: GostReport
  compact?: boolean
}

export function GostReportView({ report, compact = false }: GostReportViewProps) {
  const meta = statusMap[report.status]
  const [severityFilter, setSeverityFilter] = useState<'all' | IssueSeverity>('all')

  const showFilter = report.errors_count > 0 && report.warnings_count > 0
  const activeFilter = showFilter ? severityFilter : 'all'

  const filteredIssues =
    activeFilter === 'all'
      ? report.issues
      : report.issues.filter((issue) => issue.severity === activeFilter)

  return (
    <section aria-label="Отчёт по ГОСТ 7.32" className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <h3 className="text-base font-bold text-sdo-text">Проверка по ГОСТ 7.32</h3>
          <StatusPill tone={meta.tone}>{meta.label}</StatusPill>
        </div>
        <div className="flex items-center gap-4 text-xs font-medium text-sdo-muted tabular-nums">
          <span>Ошибок: {report.errors_count}</span>
          <span>Недочётов: {report.warnings_count}</span>
        </div>
      </div>

      {showFilter ? (
        <div className="flex flex-wrap items-center gap-1.5">
          {(
            [
              { value: 'all', label: `Все (${report.issues.length})` },
              { value: 'error', label: `Ошибки (${report.errors_count})` },
              { value: 'warning', label: `Недочёты (${report.warnings_count})` },
            ] as const
          ).map((item) => (
            <button
              key={item.value}
              type="button"
              onClick={() => setSeverityFilter(item.value)}
              className={cn(
                'rounded border px-2.5 py-1 text-xs font-medium transition-colors',
                activeFilter === item.value
                  ? 'border-sdo-blue bg-sdo-blue-tint font-semibold text-sdo-blue'
                  : 'border-sdo-border bg-white text-sdo-muted hover:text-sdo-text',
              )}
            >
              {item.label}
            </button>
          ))}
        </div>
      ) : null}

      {report.issues.length === 0 ? (
        <p className="py-2 text-sm font-medium text-sdo-text">
          Нарушений оформления по ГОСТ 7.32 не обнаружено.
        </p>
      ) : (
        <>
          {!compact ? (
            <div className="hidden max-h-[540px] overflow-auto rounded-md border border-sdo-border md:block">
              <table className="w-full table-fixed border-collapse text-left text-sm">
                <thead className="sticky top-0 z-10 bg-sdo-surface-subtle text-[11px] font-bold uppercase text-sdo-muted shadow-[inset_0_-1px_0_var(--color-sdo-border)]">
                  <tr>
                    <th className="w-32 px-4 py-2.5">Уровень</th>
                    <th className="w-52 px-4 py-2.5">Раздел</th>
                    <th className="px-4 py-2.5">Описание и фрагмент</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#E5E8EB] bg-white">
                  {filteredIssues.map((issue, idx) => (
                    <tr key={`${issue.rule_code}-${issue.paragraph_index ?? 'doc'}-${idx}`}>
                      <td className="px-4 py-3.5 align-top">
                        <StatusPill tone={issue.severity === 'error' ? 'danger' : 'warning'}>
                          {issue.severity === 'error' ? 'Ошибка' : 'Недочёт'}
                        </StatusPill>
                      </td>
                      <td className="space-y-1 px-4 py-3.5 align-top wrap-anywhere">
                        <div className="font-semibold text-sdo-text">
                          {issue.chapter || 'Весь документ'}
                        </div>
                        {issue.paragraph_index !== undefined ? (
                          <div className="text-xs font-medium text-sdo-muted tabular-nums">
                            Абзац {issue.paragraph_index + 1}
                          </div>
                        ) : null}
                      </td>
                      <td className="space-y-2 px-4 py-3.5 align-top wrap-anywhere">
                        <p className="font-semibold leading-snug text-sdo-text text-pretty">
                          {issue.message}
                        </p>
                        {(issue.expected || issue.actual) ? (
                          <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-sdo-muted tabular-nums">
                            {issue.expected ? (
                              <span className="wrap-anywhere">
                                Ожидалось: <strong className="font-medium text-sdo-text">{issue.expected}</strong>
                              </span>
                            ) : null}
                            {issue.actual ? (
                              <span className="wrap-anywhere">
                                Фактически: <strong className="font-medium text-sdo-text">{issue.actual}</strong>
                              </span>
                            ) : null}
                          </div>
                        ) : null}
                        {issue.quote ? (
                          <blockquote className="border-l-2 border-sdo-border pl-3 text-[13px] leading-relaxed text-sdo-muted wrap-anywhere">
                            «{issue.quote}»
                          </blockquote>
                        ) : null}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : null}

          <ul
            className={cn(
              'max-h-[540px] divide-y divide-[#E5E8EB] overflow-y-auto',
              compact ? 'block' : 'md:hidden',
            )}
          >
            {filteredIssues.map((issue, idx) => (
              <li key={`${issue.rule_code}-${issue.paragraph_index ?? 'doc'}-${idx}`} className="min-w-0 space-y-2 py-3.5 text-sm first:pt-1 last:pb-1">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <StatusPill tone={issue.severity === 'error' ? 'danger' : 'warning'}>
                    {issue.severity === 'error' ? 'Ошибка' : 'Недочёт'}
                  </StatusPill>
                  <div className="flex min-w-0 flex-wrap items-center gap-2 text-xs tabular-nums">
                    <span className="font-semibold text-sdo-text wrap-anywhere">{issue.chapter || 'Весь документ'}</span>
                    {issue.paragraph_index !== undefined ? (
                      <span className="text-sdo-muted">Абзац {issue.paragraph_index + 1}</span>
                    ) : null}
                  </div>
                </div>
                <p className="font-semibold leading-snug text-sdo-text text-pretty wrap-anywhere">{issue.message}</p>
                {(issue.expected || issue.actual) ? (
                  <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-sdo-muted tabular-nums">
                    {issue.expected ? (
                      <span className="wrap-anywhere">
                        Ожидалось: <strong className="font-medium text-sdo-text">{issue.expected}</strong>
                      </span>
                    ) : null}
                    {issue.actual ? (
                      <span className="wrap-anywhere">
                        Фактически: <strong className="font-medium text-sdo-text">{issue.actual}</strong>
                      </span>
                    ) : null}
                  </div>
                ) : null}
                {issue.quote ? (
                  <blockquote className="border-l-2 border-sdo-border pl-3 text-[13px] leading-relaxed text-sdo-muted wrap-anywhere">
                    «{issue.quote}»
                  </blockquote>
                ) : null}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}
