import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, api } from './client'

export interface ApiState<T> {
  data: T | undefined
  error: ApiError | null
  loading: boolean
  /** reload fetches again, keeping the old data on screen meanwhile. */
  reload: () => void
}

/**
 * useApi GETs path whenever it changes. A null path fetches nothing. With
 * keepPrevious the old data stays visible while a new path loads (filters);
 * otherwise it is cleared so one record never shows under another's URL.
 */
export function useApi<T>(path: string | null, { keepPrevious = false } = {}): ApiState<T> {
  const [data, setData] = useState<T>()
  const [error, setError] = useState<ApiError | null>(null)
  const [loading, setLoading] = useState(path !== null)
  const [nonce, setNonce] = useState(0)
  const lastPath = useRef(path)

  useEffect(() => {
    if (path === null) return
    let cancelled = false
    if (lastPath.current !== path) {
      lastPath.current = path
      // An error belongs to the old path; never show it under the new one.
      setError(null)
      if (!keepPrevious) setData(undefined)
    }
    setLoading(true)
    api
      .get<T>(path)
      .then((d) => {
        if (cancelled) return
        setData(d)
        setError(null)
      })
      .catch((e: unknown) => {
        if (cancelled) return
        setError(e instanceof ApiError ? e : new ApiError(String(e), 0))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [path, nonce, keepPrevious])

  const reload = useCallback(() => setNonce((n) => n + 1), [])
  return { data, error, loading, reload }
}
