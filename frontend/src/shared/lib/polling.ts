import { useCallback, useEffect, useState } from 'react'
import type { MlStatus } from '@/api/types'

const QUEUE_POLL_INTERVAL_MS = 2000
const QUEUE_POLL_TIMEOUT_MS = 90_000

export function useQueuePolling(status: MlStatus | undefined, refetch: () => Promise<unknown>) {
  const [timedOut, setTimedOut] = useState(false)

  useEffect(() => {
    if (status !== 'queued') {
      return
    }
    const timer = window.setTimeout(() => {
      setTimedOut(true)
    }, QUEUE_POLL_TIMEOUT_MS)
    return () => window.clearTimeout(timer)
  }, [status])

  const isPollingTimedOut = status === 'queued' && timedOut
  const refetchInterval: number | false =
    status === 'queued' && !timedOut ? QUEUE_POLL_INTERVAL_MS : false

  const refreshStatus = useCallback(() => {
    setTimedOut(false)
    void refetch()
  }, [refetch])

  return { refetchInterval, isPollingTimedOut, refreshStatus }
}
