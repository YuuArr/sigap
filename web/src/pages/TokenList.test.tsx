import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, test, vi } from 'vitest'
import type { EnrollTokenRow } from '../api/types'
import { TokenList } from './AdminTokenPage'

const base = { createdAt: '2026-12-31T05:00:00Z', expiresAt: '2027-01-07T05:00:00Z' }

function rows(activeRevoked = false): EnrollTokenRow[] {
  return [
    { ...base, id: 3, label: 'Laptop baru', status: activeRevoked ? 'dicabut' : 'aktif', usedAt: null, deviceId: null, deviceAlias: null },
    { ...base, id: 2, label: 'Laptop Admin', status: 'terpakai', usedAt: base.createdAt, deviceId: 81, deviceAlias: 'Laptop Admin' },
    { ...base, id: 1, label: 'Lama', status: 'kedaluwarsa', usedAt: null, deviceId: null, deviceAlias: null },
  ]
}

function server() {
  let revoked = false
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === '/api/enroll-tokens/3/revoke' && init?.method === 'POST') {
      revoked = true
      return new Response(null, { status: 204 })
    }
    if (path === '/api/enroll-tokens') return new Response(JSON.stringify(rows(revoked)), { status: 200 })
    return new Response(JSON.stringify({ error: 'tidak ada' }), { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

function renderList() {
  render(
    <MemoryRouter>
      <TokenList version={0} />
    </MemoryRouter>,
  )
}

describe('TokenList', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  test('shows each token with its status and the PC it enrolled', async () => {
    server()
    renderList()

    expect(await screen.findByText('Laptop baru')).toBeTruthy()
    for (const status of ['Aktif', 'Terpakai', 'Kedaluwarsa']) expect(screen.getByText(status)).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Laptop Admin' }).getAttribute('href')).toBe('/perangkat/81')
    // Only an active token can be revoked.
    expect(screen.getAllByRole('button', { name: /Cabut token/ })).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Cabut token Laptop baru' })).toBeTruthy()
  })

  test('revokes an active token after confirmation, then reloads', async () => {
    const fetch = server()
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    renderList()

    await userEvent.click(await screen.findByRole('button', { name: 'Cabut token Laptop baru' }))

    expect(fetch).toHaveBeenCalledWith('/api/enroll-tokens/3/revoke', expect.objectContaining({ method: 'POST' }))
    await waitFor(() => expect(screen.getByText('Dicabut')).toBeTruthy())
    expect(screen.queryByRole('button', { name: /Cabut token/ })).toBeNull()
  })

  test('does nothing when the confirmation is declined', async () => {
    const fetch = server()
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderList()

    await userEvent.click(await screen.findByRole('button', { name: 'Cabut token Laptop baru' }))

    expect(fetch).not.toHaveBeenCalledWith('/api/enroll-tokens/3/revoke', expect.anything())
    expect(screen.getByText('Aktif')).toBeTruthy()
  })
})
