import type { AiBand, AiReport } from '@/api/types'
import { StatusPill, type PillTone } from '@/shared/components/StatusPill'
import { formatAiProbability } from '@/shared/lib/format'
import { cn } from '@/shared/lib/cn'

const bandMeta: Record<AiBand, { label: string; tone: PillTone; barColor: string }> = {
  low: { label: 'Низкая вероятность', tone: 'success', barColor: 'bg-[#157347]' },
  review: { label: 'Требует внимания', tone: 'warning', barColor: 'bg-[#D9A441]' },
  high: { label: 'Высокая вероятность', tone: 'danger', barColor: 'bg-[#B91C1C]' },
}

interface AiReportViewProps {
  report: AiReport
}

export function AiReportView({ report }: AiReportViewProps) {
  const percent = report.ai_probability_score !== null ? Math.round(report.ai_probability_score * 100) : null
  const band = report.band ? bandMeta[report.band] : null

  return (
    <section
      aria-label="ИИ-индикатор"
      aria-live="polite"
      className="space-y-3 rounded-md border border-[#DEE2E6] bg-white p-4 sm:p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-base font-bold text-[#212529]">ИИ-индикатор</h3>

        {report.status === 'queued' ? (
          <StatusPill tone="info">Анализ в очереди…</StatusPill>
        ) : report.status === 'unavailable' ? (
          <StatusPill tone="neutral">Временно недоступен</StatusPill>
        ) : report.status === 'failed' ? (
          <StatusPill tone="danger">Ошибка анализа</StatusPill>
        ) : band ? (
          <StatusPill tone={band.tone}>
            {formatAiProbability(report.ai_probability_score)} · {band.label}
          </StatusPill>
        ) : null}
      </div>

      {report.status === 'queued' ? (
        <div className="space-y-2 py-1">
          <p className="text-sm text-[#6C757D]">
            Текст отправлен на локальную проверку. Результат обновится автоматически.
          </p>
          <div className="h-2 w-full overflow-hidden rounded-full bg-[#E9ECEF]">
            <div className="h-full w-1/3 animate-pulse rounded-full bg-[#2B509A]" />
          </div>
        </div>
      ) : null}

      {(report.status === 'unavailable' || report.status === 'failed') ? (
        <p className="text-sm text-[#6C757D] text-pretty">
          {report.message || 'ИИ-модуль сейчас недоступен. Проверка по ГОСТ 7.32 и сдача работы работают в обычном режиме.'}
        </p>
      ) : null}

      {report.status === 'done' ? (
        <div className="space-y-4">
          <div className="space-y-1.5">
            <div className="h-2.5 w-full overflow-hidden rounded-full bg-[#E9ECEF]">
              <div
                className={cn('h-full rounded-full', band?.barColor ?? 'bg-[#2B509A]')}
                style={{ width: `${Math.min(100, Math.max(0, percent ?? 0))}%` }}
              />
            </div>
            {report.confidence === 'low' ? (
              <p className="text-xs text-[#6C757D]">
                Недостаточный объём текста для высокой точности — оценка ориентировочная.
              </p>
            ) : null}
          </div>

          {report.flagged_chunks.length > 0 ? (
            <div className="space-y-2">
              <p className="text-xs font-semibold uppercase text-[#6C757D]">
                Выделенные фрагменты ({report.flagged_chunks.length})
              </p>
              <ul className="space-y-2">
                {report.flagged_chunks.map((chunk, idx) => (
                  <li
                    key={`${chunk.start_char}-${chunk.end_char}-${idx}`}
                    className="rounded-md border border-[#DEE2E6] bg-[#F8F9FA] p-3 text-sm"
                  >
                    <div className="mb-1.5 flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold text-[#6C757D] tabular-nums">
                        Фрагмент №{idx + 1} · символы {chunk.start_char}–{chunk.end_char}
                      </span>
                      <StatusPill tone={chunk.ai_probability >= 0.7 ? 'danger' : 'warning'}>
                        {formatAiProbability(chunk.ai_probability)} ИИ
                      </StatusPill>
                    </div>
                    <p className="text-sm text-[#212529] text-pretty">«{chunk.quote}»</p>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="text-sm text-[#6C757D]">
              Подозрительных фрагментов с признаками ИИ-генерации не выделено.
            </p>
          )}
        </div>
      ) : null}
    </section>
  )
}
