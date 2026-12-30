import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { backoffDelay, useLiveEvents } from './useLiveEvents'

class FakeSocket {
  static instances: FakeSocket[] = []
  onopen: (() => void) | null = null
  onclose: (() => void) | null = null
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
  drop() {
    this.onclose?.()
  }
  send(data: unknown) {
    this.onmessage?.({ data: JSON.stringify(data) })
  }
}

describe('useLiveEvents', () => {
  beforeEach(() => {
    FakeSocket.instances = []
    vi.useFakeTimers()
    vi.stubGlobal('WebSocket', FakeSocket)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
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
