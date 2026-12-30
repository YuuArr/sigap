import { createContext, useCallback, useContext, useEffect, useRef, type ReactNode } from 'react'
import { useLiveEvents, type LiveEvent, type LiveStatus } from './useLiveEvents'

type Listener = (e: LiveEvent | 'reconnect') => void

interface LiveValue {
  status: LiveStatus
  subscribe: (l: Listener) => () => void
}

const LiveContext = createContext<LiveValue | null>(null)

/** LiveProvider holds the one socket of the signed-in app. */
export function LiveProvider({ children }: { children: ReactNode }) {
  const listeners = useRef(new Set<Listener>())
  const emit = useCallback((e: LiveEvent | 'reconnect') => {
    for (const l of listeners.current) l(e)
  }, [])
  const status = useLiveEvents(emit, () => emit('reconnect'))
  const subscribe = useCallback((l: Listener) => {
    listeners.current.add(l)
    return () => {
      listeners.current.delete(l)
    }
  }, [])
  return <LiveContext.Provider value={{ status, subscribe }}>{children}</LiveContext.Provider>
}

export function useLiveStatus(): LiveStatus {
  return useContext(LiveContext)?.status ?? 'connecting'
}

const DEFAULT_THROTTLE_MS = 800

/**
 * useLiveRefresh calls refresh after a reconnect and after events that match,
 * at most once per throttleMs (forty demo PCs report every minute, so device
 * pages pass a longer window). Without a LiveProvider it does nothing.
 */
export function useLiveRefresh(
  refresh: () => void,
  matches: (e: LiveEvent) => boolean,
  throttleMs = DEFAULT_THROTTLE_MS,
): void {
  const ctx = useContext(LiveContext)
  const latest = useRef({ refresh, matches })
  latest.current = { refresh, matches }

  useEffect(() => {
    if (!ctx) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const unsubscribe = ctx.subscribe((e) => {
      if (e !== 'reconnect' && !latest.current.matches(e)) return
      if (timer !== undefined) return
      timer = setTimeout(() => {
        timer = undefined
        latest.current.refresh()
      }, throttleMs)
    })
    return () => {
      clearTimeout(timer)
      unsubscribe()
    }
  }, [ctx, throttleMs])
}

export function eventId(e: LiveEvent): number | undefined {
  const d = e.data
  if (typeof d !== 'object' || d === null) return undefined
  if (e.type === 'ticket.comment' && 'ticketId' in d) return Number(d.ticketId)
  return 'id' in d ? Number(d.id) : undefined
}
