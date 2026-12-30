import { useState, type FormEvent } from 'react'
import { ApiError, api } from '../api/client'
import { DIVISIONS, type EnrollToken } from '../api/types'
import { useUser } from '../auth/AuthContext'
import { PageHead } from '../components/States'
import { formatDateTime } from '../format'

const DEFAULT_DAYS = 7
const MAX_DAYS = 365

/** agentCommand is the line the admin runs on the Windows PC. */
export function agentCommand(origin: string, token: string, division: string): string {
  const div = division ? ` --division ${division}` : ''
  return `meja-bantu-agent.exe enroll --server ${origin} --token ${token}${div}`
}

function CopyBox({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }
  return (
    <div className="copy-box">
      <pre tabIndex={0} aria-label="Perintah pendaftaran agen">
        <code>{text}</code>
      </pre>
      <button type="button" className="btn btn--small" onClick={() => void copy()}>
        {copied ? 'Tersalin' : 'Salin'}
      </button>
    </div>
  )
}

export function AdminTokenPage() {
  const user = useUser()
  const [label, setLabel] = useState('')
  const [days, setDays] = useState(String(DEFAULT_DAYS))
  const [division, setDivision] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [created, setCreated] = useState<{ token: EnrollToken; division: string } | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const token = await api.post<EnrollToken>('/api/enroll-tokens', { label: label.trim(), days: Number(days) })
      setCreated({ token, division })
      setLabel('')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Token gagal dibuat.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <PageHead title="Daftarkan PC" sub="Buat token sekali pakai untuk memasang agen Meja Bantu di PC Windows." />
      <div className="token-page">
        <form className="panel panel__body form-grid" onSubmit={submit}>
          <h2>Token baru</h2>
          {user.isDemo && (
            <p className="alert alert--info">Akun demo tidak bisa membuat token, karena token mendaftarkan PC asli.</p>
          )}
          {error && (
            <p className="alert" role="alert">
              {error}
            </p>
          )}
          <div className="field">
            <label htmlFor="tk-label">Keterangan</label>
            <input
              id="tk-label"
              className="input"
              required
              maxLength={100}
              placeholder="mis. Laptop baru staf Keuangan"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </div>
          <div className="form-row">
            <div className="field">
              <label htmlFor="tk-days">Berlaku (hari)</label>
              <input
                id="tk-days"
                className="input"
                type="number"
                min={1}
                max={MAX_DAYS}
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            </div>
            <div className="field">
              <label htmlFor="tk-div">Divisi PC</label>
              <select id="tk-div" className="select" value={division} onChange={(e) => setDivision(e.target.value)}>
                <option value="">Tidak diisi</option>
                {DIVISIONS.map((d) => (
                  <option key={d}>{d}</option>
                ))}
              </select>
            </div>
          </div>
          <div className="form-actions">
            <button type="submit" className="btn btn--primary" disabled={busy || user.isDemo || !label.trim()}>
              Buat token
            </button>
          </div>
        </form>

        {created && (
          <section className="panel panel__body stack" aria-labelledby="tk-done">
            <h2 id="tk-done">Token untuk {created.token.label}</h2>
            <p className="alert alert--info">
              Token hanya ditampilkan sekali. Salin sekarang; setelah halaman ini ditutup token tidak bisa dilihat lagi.
            </p>
            <p>
              Jalankan di PC Windows, di terminal Administrator, dari folder <code>C:\Program Files\MejaBantu</code>:
            </p>
            <CopyBox text={agentCommand(window.location.origin, created.token.token, created.division)} />
            <p>Lalu pasang sebagai layanan agar berjalan saat PC menyala:</p>
            <CopyBox text="meja-bantu-agent.exe install-service" />
            <p className="panel__note">Berlaku sampai {formatDateTime(created.token.expiresAt)}.</p>
          </section>
        )}
      </div>
    </>
  )
}
