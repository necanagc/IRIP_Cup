import type { AiBand, AiReport } from '@/api/types'
import { ProgressBar } from '@/shared/components/ProgressBar'
import { StatusPill, type PillTone } from '@/shared/components/StatusPill'
import { AI_HIGH_THRESHOLD } from '@/shared/lib/aiThresholds'
import { formatAiProbability } from '@/shared/lib/format'

const bandMeta: Record<AiBand, { label: string; tone: PillTone; barColor: string }> = {
  low: { label: 'Низкий', tone: 'success', barColor: 'bg-sdo-blue' },
  review: { label: 'Средний', tone: 'warning', barColor: 'bg-[#D9A441]' },
  high: { label: 'Высокий', tone: 'danger', barColor: 'bg-sdo-danger' },
}

interface AiReportViewProps {
  report: AiReport
  isPollingTimedOut?: boolean
  onRefreshStatus?: () => void
}

export function AiReportView({
  report,
  isPollingTimedOut = false,
  onRefreshStatus,
}: AiReportViewProps) {
  const percent = report.ai_probability_score !== null ? Math.round(report.ai_probability_score * 100) : null
  const band = report.band ? bandMeta[report.band] : null

  return (
    <section
      aria-label="Проверка на ИИ"
      aria-live="polite"
      className="space-y-3 border-t border-sdo-border pt-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2.5">
          <h3 className="text-base font-bold text-sdo-text">Проверка на ИИ</h3>
          {report.status === 'done' && band ? (
            <StatusPill tone={band.tone}>{band.label}</StatusPill>
          ) : null}
        </div>

        {report.status === 'queued' ? (
          <StatusPill tone="info">Анализ в очереди…</StatusPill>
        ) : report.status === 'unavailable' ? (
          <StatusPill tone="neutral">Временно недоступен</StatusPill>
        ) : report.status === 'failed' ? (
          <StatusPill tone="danger">Ошибка анализа</StatusPill>
        ) : report.status === 'done' ? (
          <span className="text-base font-bold text-sdo-text tabular-nums">
            {formatAiProbability(report.ai_probability_score)}
          </span>
        ) : null}
      </div>

      {report.status === 'queued' ? (
        <div className="space-y-2 py-1">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-sdo-muted">
              {isPollingTimedOut
                ? 'Проверка занимает больше обычного. Вы можете обновить статус вручную.'
                : 'Выполняется анализ текста. Результат обновится автоматически.'}
            </p>
            {isPollingTimedOut && onRefreshStatus ? (
              <button
                type="button"
                onClick={onRefreshStatus}
                className="text-xs font-semibold text-sdo-blue hover:underline"
              >
                Обновить статус
              </button>
            ) : null}
          </div>
          {!isPollingTimedOut ? (
            <div className="h-1.5 w-full overflow-hidden rounded-[2px] bg-[#E9ECEF]">
              <div className="h-full w-1/3 animate-pulse rounded-[2px] bg-sdo-blue" />
            </div>
          ) : null}
        </div>
      ) : null}

      {(report.status === 'unavailable' || report.status === 'failed') ? (
        <p className="text-sm text-sdo-muted text-pretty wrap-anywhere">
          {report.message || 'ИИ-модуль временно недоступен. Проверка по ГОСТ 7.32 и сдача работы работают в обычном режиме.'}
        </p>
      ) : null}

      {report.status === 'done' ? (
        <div className="space-y-4">
          <div className="space-y-1.5">
            <ProgressBar
              percent={percent}
              colorClass={band?.barColor ?? 'bg-sdo-blue'}
              className="h-2.5"
            />
            {report.confidence === 'low' ? (
              <p className="text-xs text-sdo-muted">
                Мало текста — результат ориентировочный.
              </p>
            ) : null}
          </div>

          {report.flagged_chunks.length > 0 ? (
            <div className="space-y-2">
              <p className="text-xs font-semibold uppercase text-sdo-muted">
                Выделенные фрагменты ({report.flagged_chunks.length})
              </p>
              <ul className="max-h-[420px] divide-y divide-[#E5E8EB] overflow-y-auto pr-1">
                {report.flagged_chunks.map((chunk, idx) => (
                  <li
                    key={`${chunk.start_char}-${chunk.end_char}-${idx}`}
                    className="min-w-0 py-3 text-sm first:pt-1 last:pb-1"
                  >
                    <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
                      <span className="text-xs font-semibold text-sdo-muted tabular-nums">
                        Фрагмент №{idx + 1}
                      </span>
                      <StatusPill tone={chunk.ai_probability >= AI_HIGH_THRESHOLD ? 'danger' : 'warning'}>
                        Вероятность: {formatAiProbability(chunk.ai_probability)}
                      </StatusPill>
                    </div>
                    <p className="text-sm leading-relaxed text-sdo-text text-pretty wrap-anywhere">«{chunk.quote}»</p>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="text-sm text-sdo-muted">
              Отдельных фрагментов не выделено.
            </p>
          )}
        </div>
      ) : null}
    </section>
  )
}
