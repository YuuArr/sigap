import { act, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, test, vi } from 'vitest'
import { AuthProvider } from '../auth/AuthContext'
import { LoginPage } from './LoginPage'

function serverWithDemo(demo: boolean) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (path: string) =>
      path === '/api/config'
        ? new Response(JSON.stringify({ demo }), { status: 200 })
        : new Response(JSON.stringify({ error: 'Silakan masuk.' }), { status: 401 }),
    ),
  )
}

function renderLogin() {
  render(
    <MemoryRouter initialEntries={['/masuk']}>
      <AuthProvider>
        <LoginPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('LoginPage', () => {
  afterEach(() => vi.unstubAllGlobals())

  test('offers the three demo roles when the server runs the demo', async () => {
    serverWithDemo(true)
    renderLogin()

    expect(await screen.findByText('Ini demo. Data di-reset setiap malam.')).toBeTruthy()
    for (const role of ['Karyawan', 'Teknisi', 'Admin']) {
      expect(screen.getByRole('button', { name: new RegExp(`Masuk sebagai ${role}`) })).toBeTruthy()
    }
  })

  test('shows only the account form without the demo', async () => {
    serverWithDemo(false)
    renderLogin()

    expect(await screen.findByRole('heading', { name: 'Masuk dengan akun' })).toBeTruthy()
    // Let the /api/config answer arrive before checking that nothing appeared.
    await act(() => new Promise((resolve) => setTimeout(resolve, 20)))
    expect(screen.queryByText(/Masuk sebagai/)).toBeNull()
  })
})
