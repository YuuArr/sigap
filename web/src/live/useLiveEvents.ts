import { useEffect, useRef, useState } from 'react'
import { ApiError, api, reportUnauthorized } from '../api/client'

export type LiveEvent =
  | { type: 'device.updated'; data: unknown }
  | { type: 'ticket.updated'; data: unknown }
  | { type: 'ticket.comment'; data: unknown }

/** connecting: first attempt; open: live; down: lost, retrying. */
export type LiveStatus = 'connecting' | 'open' | 'down'

const FIRST_DELAY_MS = 1000
const MAX_DELAY_MS = 30_000
/** A tab hidden this long gives up its socket until it is shown again. */
const HIDDEN_CLOSE_MS = 5 * 60_000
/** The server closed this socket because the account has too many tabs open. */
const TOO_MANY_TABS = 4008
/** After TOO_MANY_TABS, wait this long (or until the tab is shown again). */
const TOO_MANY_TABS_DELAY_MS = 30_000
const KNOWN_TYPES = new Set(['device.updated', 'ticket.updated', 'ticket.comment'])

/** backoffDelay is the wait before retry number attempt (0-based). */
export function backoffDelay(attempt: number): number {
  return Math.min(FIRST_DELAY_MS * 2 ** attempt, MAX_DELAY_MS)
}

function socketURL(): string {
  const scheme = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${scheme}//${window.location.host}/api/ws`
}

function parse(raw: unknown): LiveEvent | null {
  if (typeof raw !== 'string') return null
  try {
    const msg: unknown = JSON.parse(raw)
    if (typeof msg === 'object' && msg !== null && 'type' in msg && KNOWN_TYPES.has(String(msg.type))) {
      return msg as LiveEvent
    }
  } catch {
    // The server only sends JSON; anything else is ignored.
  }
  return null
}

/**
 * useLiveEvents keeps one WebSocket to /api/ws open while mounted. After a
 * drop it retries with backoff (1 s doubling to 30 s). Events are not
 * replayed by the server, so onReconnect runs after every successful
 * reconnection to let the page refetch. When a connection attempt fails it
 * asks /api/me whether the session still exists; if not, it stops and signs
 * the user out. A tab hidden for more than 5 minutes closes its socket and
 * reconnects (with a refetch) once it is visible again. A socket closed for
 * too many tabs (4008) waits 30 s, or until the tab is shown again, so that
 * tabs sharing a demo account do not push each other out in a loop.
 */
export function useLiveEvents(onEvent: (e: LiveEvent) => void, onReconnect?: () => void): LiveStatus {
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const handlers = useRef({ onEvent, onReconnect })
  handlers.current = { onEvent, onReconnect }

  useEffect(() => {
    let socket: WebSocket | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let hiddenTimer: ReturnType<typeof setTimeout> | undefined
    let attempt = 0
    let wasDown = false
    let stopped = false
    let paused = false
    let crowded = false

    const closeSocket = () => {
      clearTimeout(timer)
      if (socket) {
        socket.onclose = null
        socket.close()
        socket = null
      }
    }

    // A failed attempt may mean the session is gone; then retrying is pointless.
    const checkSession = () => {
      api.get('/api/me').catch((e: unknown) => {
        if (stopped || !(e instanceof ApiError) || e.status !== 401) return
        stopped = true
        closeSocket()
        setStatus('down')
        reportUnauthorized()
      })
    }

    const connect = () => {
      const ws = new WebSocket(socketURL())
      socket = ws
      let opened = false
      ws.onopen = () => {
        opened = true
        attempt = 0
        setStatus('open')
        if (wasDown) {
          wasDown = false
          handlers.current.onReconnect?.()
        }
      }
      ws.onmessage = (e: MessageEvent) => {
        const event = parse(e.data)
        if (event) handlers.current.onEvent(event)
      }
      ws.onclose = (e: CloseEvent) => {
        if (stopped || paused) return
        wasDown = true
        setStatus('down')
        crowded = e.code === TOO_MANY_TABS
        if (crowded) {
          timer = setTimeout(() => {
            crowded = false
            connect()
          }, TOO_MANY_TABS_DELAY_MS)
          return
        }
        timer = setTimeout(connect, backoffDelay(attempt))
        attempt += 1
        if (!opened) checkSession()
      }
    }

    const onVisibility = () => {
      if (stopped) return
      if (document.hidden) {
        clearTimeout(hiddenTimer)
        hiddenTimer = setTimeout(() => {
          paused = true
          wasDown = true
          closeSocket()
          setStatus('down')
        }, HIDDEN_CLOSE_MS)
        return
      }
      clearTimeout(hiddenTimer)
      if (paused || crowded) {
        paused = false
        crowded = false
        clearTimeout(timer)
        attempt = 0
        connect()
      }
    }

    connect()
    document.addEventListener('visibilitychange', onVisibility)
    if (document.hidden) onVisibility()

    return () => {
      stopped = true
      clearTimeout(hiddenTimer)
      document.removeEventListener('visibilitychange', onVisibility)
      closeSocket()
    }
  }, [])

  return status
}
