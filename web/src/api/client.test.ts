import { afterEach, describe, expect, test, vi } from 'vitest'
import { ApiError, api, query, setCsrfToken, setUnauthorizedHandler } from './client'

function respond(status: number, body: unknown) {
  const fetchMock = vi.fn(async () => new Response(JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

describe('api client', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    setCsrfToken('')
    setUnauthorizedHandler(null)
  })

  test('sends the CSRF token on writes only', async () => {
    setCsrfToken('tok')
    const fetchMock = respond(200, {})
    await api.post('/api/tickets', { title: 'x' })
    await api.get('/api/tickets')

    const headers = (call: number) => (fetchMock.mock.calls[call] as unknown as [string, RequestInit])[1].headers
    expect(headers(0)).toMatchObject({ 'X-CSRF-Token': 'tok', 'Content-Type': 'application/json' })
    expect(headers(1)).not.toHaveProperty('X-CSRF-Token')
  })

  test('raises the server message and reports a lost session', async () => {
    const lost = vi.fn()
    setUnauthorizedHandler(lost)
    respond(401, { error: 'Silakan masuk terlebih dahulu.' })

    await expect(api.get('/api/tickets')).rejects.toEqual(new ApiError('Silakan masuk terlebih dahulu.', 401))
    expect(lost).toHaveBeenCalledOnce()
  })

  test('a failed login is not a lost session', async () => {
    const lost = vi.fn()
    setUnauthorizedHandler(lost)
    respond(401, { error: 'Email atau kata sandi salah.' })

    await expect(api.post('/api/login', {})).rejects.toBeInstanceOf(ApiError)
    expect(lost).not.toHaveBeenCalled()
  })

  test('query skips empty values', () => {
    expect(query({ status: 'baru', q: '', page: undefined, assignee: 3 })).toBe('?status=baru&assignee=3')
    expect(query({ q: '' })).toBe('')
  })
})
