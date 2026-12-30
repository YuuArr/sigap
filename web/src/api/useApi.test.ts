import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'
import { useApi } from './useApi'

describe('useApi', () => {
  afterEach(() => vi.unstubAllGlobals())

  test('loads, reloads and reports errors', async () => {
    let n = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        n += 1
        return n < 3
          ? new Response(JSON.stringify({ n }), { status: 200 })
          : new Response(JSON.stringify({ error: 'Gagal.' }), { status: 500 })
      }),
    )
    const { result } = renderHook(() => useApi<{ n: number }>('/api/x'))
    await waitFor(() => expect(result.current.data).toEqual({ n: 1 }))

    act(() => result.current.reload())
    await waitFor(() => expect(result.current.data).toEqual({ n: 2 }))

    act(() => result.current.reload())
    await waitFor(() => expect(result.current.error?.message).toBe('Gagal.'))
    expect(result.current.data).toEqual({ n: 2 })
  })

  test('fetches nothing for a null path', () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const { result } = renderHook(() => useApi(null))
    expect(result.current.loading).toBe(false)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
