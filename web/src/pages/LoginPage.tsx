import { useState, type FormEvent } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { ApiError } from '../api/client'
import type { Role, User } from '../api/types'
import { homeFor } from '../nav'
import { useAuth } from '../auth/AuthContext'
import { Loading } from '../components/States'

const DEMO_ROLES: { role: Role; label: string; sees: string }[] = [
  { role: 'karyawan', label: 'Masuk sebagai Karyawan', sees: 'Status PC sendiri dan laporan masalah.' },
  { role: 'teknisi', label: 'Masuk sebagai Teknisi', sees: '40 PC, antrean tiket, dan penanganan.' },
  { role: 'admin', label: 'Masuk sebagai Admin', sees: 'Semua akses teknisi plus pendaftaran PC.' },
]

function target(from: unknown, user: User): string {
  if (typeof from === 'string' && from.startsWith('/') && !from.startsWith('//') && from !== '/masuk') {
    // A karyawan sent back to a staff page would bounce anyway; go home.
    if (user.role !== 'karyawan' || from.startsWith('/tiket') || from === '/saya') return from
  }
  return homeFor(user.role)
}

export function LoginPage() {
  const { user, demoEnabled, login, demoLogin } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const from: unknown = (location.state as { from?: unknown } | null)?.from
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (user === undefined) return <Loading label="Memeriksa sesi…" />
  if (user) return <Navigate to={homeFor(user.role)} replace />

  const run = async (action: () => Promise<User>) => {
    setBusy(true)
    setError('')
    try {
      const u = await action()
      navigate(target(from, u), { replace: true })
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Gagal masuk. Coba lagi.')
      setBusy(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void run(() => login(email.trim(), password))
  }

  return (
    <div className="login">
      <div className="login__intro">
        <div className="brand">
          <span className="brand__mark" aria-hidden="true">
            MB
          </span>
          <span className="brand__name">Meja Bantu</span>
        </div>
        <h1 className="login__title">Helpdesk dan pemantauan PC untuk tim TI.</h1>
        <p className="login__lead">
          Tiket masalah, status setiap PC kantor, dan peringatan RAM atau disk yang hampir penuh, di satu layar.
        </p>
      </div>

      <div className="login__panels">
        {demoEnabled && (
          <section className="panel login__demo" aria-labelledby="demo-title">
            <div className="panel__body stack">
              <p className="alert alert--info">Ini demo. Data di-reset setiap malam.</p>
              <h2 id="demo-title">Coba tanpa akun</h2>
              <p className="panel__note">PT Sinar Nusantara, perusahaan fiktif dengan 40 PC di 4 divisi.</p>
              <div className="login__roles">
                {DEMO_ROLES.map((d) => (
                  <button
                    key={d.role}
                    type="button"
                    className="role-btn"
                    disabled={busy}
                    onClick={() => void run(() => demoLogin(d.role))}
                  >
                    <span className="role-btn__label">{d.label}</span>
                    <span className="role-btn__sees">{d.sees}</span>
                  </button>
                ))}
              </div>
            </div>
          </section>
        )}

        <section className="panel" aria-labelledby="login-title">
          <form className="panel__body form-grid" onSubmit={submit} noValidate>
            <h2 id="login-title">Masuk dengan akun</h2>
            {error && (
              <p className="alert" role="alert">
                {error}
              </p>
            )}
            <div className="field">
              <label htmlFor="email">Email</label>
              <input
                id="email"
                className="input"
                type="email"
                autoComplete="username"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
            <div className="field">
              <label htmlFor="password">Kata sandi</label>
              <input
                id="password"
                className="input"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            <div className="form-actions">
              <button type="submit" className="btn btn--primary" disabled={busy || !email || !password}>
                Masuk
              </button>
            </div>
          </form>
        </section>
      </div>
    </div>
  )
}
