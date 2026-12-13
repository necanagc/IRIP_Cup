import { useCallback, useEffect, useState } from 'react'
import type { MlStatus } from '@/api/types'

export const QUEUE_POLL_INTERVAL_MS = 2000
const QUEUE_POLL_TIMEOUT_MS = 90_000

export interface QueueGate {
  activeKey: string
  isTimedOut: boolean
  setTimedOutKey: (key: string | null) => void
}

export function useQueueGate(resetKey?: string | null): QueueGate {
  const [timedOutKey, setTimedOutKey] = useState<string | null>(null)
  const activeKey = resetKey ?? 'queued'
  const isTimedOut = timedOutKey === activeKey

  return { activeKey, isTimedOut, setTimedOutKey }
}

export function useQueuePolling(
  gate: QueueGate,
  status: MlStatus | undefined,
  refetch: () => Promise<unknown>,
) {
  const isQueued = status === 'queued'
  const isPollingTimedOut = isQueued && gate.isTimedOut
  const { activeKey, isTimedOut, setTimedOutKey } = gate

  useEffect(() => {
    if (!isQueued || isTimedOut) {
      return
    }
    const timer = window.setTimeout(() => {
      setTimedOutKey(activeKey)
    }, QUEUE_POLL_TIMEOUT_MS)
    return () => window.clearTimeout(timer)
  }, [isQueued, isTimedOut, activeKey, setTimedOutKey])

  const refreshStatus = useCallback(() => {
    setTimedOutKey(null)
    void refetch()
  }, [refetch, setTimedOutKey])

  return { isPollingTimedOut, refreshStatus }
}
