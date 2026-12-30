import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { setUnauthorizedHandler } from '../api/client'
import { backoffDelay, useLiveEvents } from './useLiveEvents'

class FakeSocket {
  static instances: FakeSocket[] = []
  onopen: (() => void) | null = null
  onclose: ((e: { code: number }) => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  closed = false
  constructor(public url: string) {
    FakeSocket.instances.push(this)
  }
  close() {
    this.closed = true
  }
  open() {
    this.onopen?.()
  }
  drop(code = 1006) {
    this.onclose?.({ code })
  }
  send(data: unknown) {
    this.onmessage?.({ data: JSON.stringify(data) })
  }
}

let hidden = false
function setHidden(v: boolean) {
  hidden = v
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden })
  document.dispatchEvent(new Event('visibilitychange'))
}

describe('useLiveEvents', () => {
  beforeEach(() => {
    FakeSocket.instances = []
    vi.useFakeTimers()
    vi.stubGlobal('WebSocket', FakeSocket)
    vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 200 })))
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    setUnauthorizedHandler(null)
    setHidden(false)
  })

  test('reconnects after close and reports the outage', () => {
    const onReconnect = vi.fn()
    const { result } = renderHook(() => useLiveEvents(() => {}, onReconnect))
    expect(FakeSocket.instances).toHaveLength(1)
    expect(FakeSocket.instances[0]!.url).toMatch(/\/api\/ws$/)

    act(() => FakeSocket.instances[0]!.open())
    expect(result.current).toBe('open')

    act(() => FakeSocket.instances[0]!.drop())
    expect(result.current).toBe('down')
    expect(FakeSocket.instances).toHaveLength(1)

    act(() => vi.advanceTimersByTime(1000))
    expect(FakeSocket.instances).toHaveLength(2)

    act(() => FakeSocket.instances[1]!.open())
    expect(result.current).toBe('open')
    expect(onReconnect).toHaveBeenCalledTimes(1)
  })

  test('backs off between failed attempts', () => {
    renderHook(() => useLiveEvents(() => {}))
    act(() => FakeSocket.instances[0]!.drop())
    act(() => vi.advanceTimersByTime(1000))
    act(() => FakeSocket.instances[1]!.drop())
    act(() => vi.advanceTimersByTime(1999))
    expect(FakeSocket.instances).toHaveLength(2)
    act(() => vi.advanceTimersByTime(1))
    expect(FakeSocket.instances).toHaveLength(3)
  })

  test('delivers parsed events', () => {
    const onEvent = vi.fn()
    renderHook(() => useLiveEvents(onEvent))
    act(() => FakeSocket.instances[0]!.open())
    act(() => FakeSocket.instances[0]!.send({ type: 'ticket.updated', data: { id: 1 } }))

    expect(onEvent).toHaveBeenCalledWith({ type: 'ticket.updated', data: { id: 1 } })
  })

  test('stops retrying and signs out when the session is gone', async () => {
    const fetchMock = vi.fn(async () => new Response('{"error":"Silakan masuk."}', { status: 401 }))
    vi.stubGlobal('fetch', fetchMock)
    const signedOut = vi.fn()
    setUnauthorizedHandler(signedOut)
    renderHook(() => useLiveEvents(() => {}))

    act(() => FakeSocket.instances[0]!.drop())
    await vi.waitFor(() => expect(signedOut).toHaveBeenCalledTimes(1))
    expect(fetchMock).toHaveBeenCalledWith('/api/me', expect.anything())

    act(() => vi.advanceTimersByTime(60_000))
    expect(FakeSocket.instances).toHaveLength(1)
  })

  test('keeps retrying when the session is fine', async () => {
    renderHook(() => useLiveEvents(() => {}))
    act(() => FakeSocket.instances[0]!.drop())
    await act(async () => {
      await Promise.resolve()
    })
    act(() => vi.advanceTimersByTime(1000))
    expect(FakeSocket.instances).toHaveLength(2)
  })

  test('closes while hidden for 5 minutes and reconnects on return', () => {
    const onReconnect = vi.fn()
    const { result } = renderHook(() => useLiveEvents(() => {}, onReconnect))
    act(() => FakeSocket.instances[0]!.open())

    act(() => setHidden(true))
    act(() => vi.advanceTimersByTime(5 * 60_000 - 1))
    expect(FakeSocket.instances[0]!.closed).toBe(false)
    act(() => vi.advanceTimersByTime(1))
    expect(FakeSocket.instances[0]!.closed).toBe(true)
    act(() => vi.advanceTimersByTime(10 * 60_000))
    expect(FakeSocket.instances).toHaveLength(1)

    act(() => setHidden(false))
    expect(FakeSocket.instances).toHaveLength(2)
    act(() => FakeSocket.instances[1]!.open())
    expect(result.current).toBe('open')
    expect(onReconnect).toHaveBeenCalledTimes(1)
  })

  test('a short absence keeps the socket', () => {
    renderHook(() => useLiveEvents(() => {}))
    act(() => FakeSocket.instances[0]!.open())
    act(() => setHidden(true))
    act(() => vi.advanceTimersByTime(60_000))
    act(() => setHidden(false))
    act(() => vi.advanceTimersByTime(10 * 60_000))
    expect(FakeSocket.instances[0]!.closed).toBe(false)
    expect(FakeSocket.instances).toHaveLength(1)
  })

  test('waits 30 s before reconnecting when closed for too many tabs', () => {
    renderHook(() => useLiveEvents(() => {}))
    act(() => FakeSocket.instances[0]!.open())
    act(() => FakeSocket.instances[0]!.drop(4008))

    act(() => vi.advanceTimersByTime(29_999))
    expect(FakeSocket.instances).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1))
    expect(FakeSocket.instances).toHaveLength(2)
  })

  test('after a too-many-tabs close, coming back to the tab reconnects at once', () => {
    renderHook(() => useLiveEvents(() => {}))
    act(() => FakeSocket.instances[0]!.open())
    act(() => FakeSocket.instances[0]!.drop(4008))
    act(() => setHidden(true))
    act(() => vi.advanceTimersByTime(10_000))
    expect(FakeSocket.instances).toHaveLength(1)

    act(() => setHidden(false))
    expect(FakeSocket.instances).toHaveLength(2)
    act(() => vi.advanceTimersByTime(60_000))
    expect(FakeSocket.instances).toHaveLength(2)
  })

  test('closes without reconnecting on unmount', () => {
    const { unmount } = renderHook(() => useLiveEvents(() => {}))
    unmount()
    expect(FakeSocket.instances[0]!.closed).toBe(true)
    act(() => vi.advanceTimersByTime(60_000))
    expect(FakeSocket.instances).toHaveLength(1)
  })
})

describe('backoffDelay', () => {
  test('doubles from 1 s and stops at 30 s', () => {
    expect([0, 1, 2, 3, 4, 5, 9].map(backoffDelay)).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000])
  })
})
