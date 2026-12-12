import type { GostReport, GostStatus } from '@/api/types'
import { StatusPill, type PillTone } from '@/shared/components/StatusPill'

const statusMap: Record<GostStatus, { label: string; tone: PillTone }> = {
  passed: { label: 'Соответствует ГОСТ 7.32', tone: 'success' },
  warnings: { label: 'Есть предупреждения', tone: 'warning' },
  failed: { label: 'Не соответствует ГОСТ 7.32', tone: 'danger' },
}

interface GostReportViewProps {
  report: GostReport
}

export function GostReportView({ report }: GostReportViewProps) {
  const meta = statusMap[report.status]

  return (
    <section aria-label="Отчёт по ГОСТ 7.32" className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <h3 className="text-base font-bold text-[#212529]">Проверка по ГОСТ 7.32</h3>
          <StatusPill tone={meta.tone}>{meta.label}</StatusPill>
        </div>
        <div className="flex items-center gap-3 text-xs font-medium text-[#6C757D] tabular-nums">
          <span>Ошибок: {report.errors_count}</span>
          <span>Предупреждений: {report.warnings_count}</span>
        </div>
      </div>

      {report.issues.length === 0 ? (
        <div className="rounded-md border border-[#DEE2E6] bg-[#F8F9FA] px-4 py-3 text-sm text-[#157347]">
          Нарушений оформления по ГОСТ 7.32 не обнаружено.
        </div>
      ) : (
        <>
          <div className="hidden overflow-x-auto rounded-md border border-[#DEE2E6] md:block">
            <table className="w-full border-collapse text-left text-sm">
              <thead className="bg-[#F3F4F6] text-[11px] font-bold uppercase text-[#6C757D]">
                <tr>
                  <th className="w-32 px-4 py-2.5">Уровень</th>
                  <th className="w-48 px-4 py-2.5">Раздел</th>
                  <th className="px-4 py-2.5">Замечание и фрагмент</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#E5E8EB] bg-white">
                {report.issues.map((issue, idx) => (
                  <tr key={`${issue.rule_code}-${issue.paragraph_index ?? idx}`}>
                    <td className="px-4 py-3 align-top">
                      <StatusPill tone={issue.severity === 'error' ? 'danger' : 'warning'}>
                        {issue.severity === 'error' ? 'Ошибка' : 'Замечание'}
                      </StatusPill>
                    </td>
                    <td className="px-4 py-3 align-top font-medium text-[#212529]">
                      {issue.chapter || 'Весь документ'}
                    </td>
                    <td className="px-4 py-3 align-top">
                      <p className="font-semibold text-[#212529] text-pretty">{issue.message}</p>
                      {(issue.expected || issue.actual) ? (
                        <p className="mt-1 text-xs text-[#6C757D] tabular-nums">
                          {issue.expected ? `Ожидалось: ${issue.expected}` : null}
                          {issue.expected && issue.actual ? ' · ' : null}
                          {issue.actual ? `Найдено: ${issue.actual}` : null}
                        </p>
                      ) : null}
                      {issue.quote ? (
                        <blockquote className="mt-1.5 border-l-2 border-[#DEE2E6] pl-2.5 text-xs text-[#6C757D]">
                          «{issue.quote}»
                        </blockquote>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <ul className="divide-y divide-[#E5E8EB] rounded-md border border-[#DEE2E6] bg-white md:hidden">
            {report.issues.map((issue, idx) => (
              <li key={`${issue.rule_code}-${issue.paragraph_index ?? idx}`} className="space-y-1.5 px-4 py-3 text-sm">
                <div className="flex items-center justify-between gap-2">
                  <StatusPill tone={issue.severity === 'error' ? 'danger' : 'warning'}>
                    {issue.severity === 'error' ? 'Ошибка' : 'Замечание'}
                  </StatusPill>
                  <span className="text-xs font-medium text-[#6C757D]">
                    {issue.chapter || 'Весь документ'}
                  </span>
                </div>
                <p className="font-semibold text-[#212529] text-pretty">{issue.message}</p>
                {issue.quote ? (
                  <p className="text-xs text-[#6C757D]">«{issue.quote}»</p>
                ) : null}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}
