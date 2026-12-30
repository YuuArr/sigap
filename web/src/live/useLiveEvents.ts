import { useEffect, useRef, useState } from 'react'

export type LiveEvent =
  | { type: 'device.updated'; data: unknown }
  | { type: 'ticket.updated'; data: unknown }
  | { type: 'ticket.comment'; data: unknown }

/** connecting: first attempt; open: live; down: lost, retrying. */
export type LiveStatus = 'connecting' | 'open' | 'down'

const FIRST_DELAY_MS = 1000
const MAX_DELAY_MS = 30_000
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
 * reconnection to let the page refetch.
 */
export function useLiveEvents(onEvent: (e: LiveEvent) => void, onReconnect?: () => void): LiveStatus {
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const handlers = useRef({ onEvent, onReconnect })
  handlers.current = { onEvent, onReconnect }

  useEffect(() => {
    let socket: WebSocket | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let attempt = 0
    let wasDown = false
    let stopped = false

    const connect = () => {
      const ws = new WebSocket(socketURL())
      socket = ws
      ws.onopen = () => {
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
      ws.onclose = () => {
        if (stopped) return
        wasDown = true
        setStatus('down')
        timer = setTimeout(connect, backoffDelay(attempt))
        attempt += 1
      }
    }
    connect()

    return () => {
      stopped = true
      clearTimeout(timer)
      if (socket) {
        socket.onclose = null
        socket.close()
      }
    }
  }, [])

  return status
}
