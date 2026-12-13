import { useCallback, useEffect, useRef, useState } from 'react'
import type { MlStatus } from '@/api/types'

export const QUEUE_POLL_INTERVAL_MS = 2000
const QUEUE_POLL_TIMEOUT_MS = 90_000

export function useQueuePolling(
  status: MlStatus | undefined,
  refetch: () => Promise<unknown>,
  resetKey?: string | null,
) {
  const activeKey = status === 'queued' ? (resetKey ?? 'queued') : null
  const [timedOutKey, setTimedOutKey] = useState<string | null>(null)
  const isPollingTimedOut = activeKey !== null && timedOutKey === activeKey

  const canPollRef = useRef(true)

  useEffect(() => {
    canPollRef.current = activeKey !== null && !isPollingTimedOut
  }, [activeKey, isPollingTimedOut])

  useEffect(() => {
    if (activeKey === null || timedOutKey === activeKey) {
      return
    }
    const timer = window.setTimeout(() => {
      setTimedOutKey(activeKey)
    }, QUEUE_POLL_TIMEOUT_MS)
    return () => window.clearTimeout(timer)
  }, [activeKey, timedOutKey])

  const getRefetchInterval = useCallback(
    (nextStatus: MlStatus | undefined): number | false =>
      nextStatus === 'queued' && canPollRef.current ? QUEUE_POLL_INTERVAL_MS : false,
    [],
  )

  const refreshStatus = useCallback(() => {
    canPollRef.current = true
    setTimedOutKey(null)
    void refetch()
  }, [refetch])

  return { getRefetchInterval, isPollingTimedOut, refreshStatus }
}
