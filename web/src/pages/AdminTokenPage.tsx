import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ApiError, api } from '../api/client'
import { DIVISIONS, type EnrollToken, type EnrollTokenRow } from '../api/types'
import { useApi } from '../api/useApi'
import { useUser } from '../auth/AuthContext'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { StatusBadge } from '../components/StatusBadge'
import { formatDateTime } from '../format'

const DEFAULT_DAYS = 7
const MAX_DAYS = 365

/** agentCommand is the line the admin runs on the Windows PC. */
export function agentCommand(origin: string, token: string, division: string): string {
  const div = division ? ` --division ${division}` : ''
  return `sigap-agent.exe enroll --server ${origin} --token ${token}${div}`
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

/** TokenList shows the tokens made so far and revokes an active one. */
export function TokenList({ version }: { version: number }) {
  const { data, error, loading, reload } = useApi<EnrollTokenRow[]>('/api/enroll-tokens')
  const [busyId, setBusyId] = useState<number | null>(null)
  // A token made on this page shows up in the list at once.
  useEffect(() => {
    if (version > 0) reload()
  }, [version, reload])
  const [revokeError, setRevokeError] = useState('')

  const revoke = async (t: EnrollTokenRow) => {
    if (!window.confirm(`Cabut token "${t.label}"? Token ini tidak bisa dipakai lagi untuk mendaftarkan PC.`)) return
    setBusyId(t.id)
    setRevokeError('')
    try {
      await api.post(`/api/enroll-tokens/${t.id}/revoke`)
    } catch (err) {
      setRevokeError(err instanceof ApiError ? err.message : 'Token gagal dicabut.')
    } finally {
      setBusyId(null)
      reload()
    }
  }

  return (
    <section className="panel token-list" aria-labelledby="tk-list">
      <div className="panel__body stack">
        <h2 id="tk-list">Token yang sudah dibuat</h2>
        <p className="panel__note">
          Setiap token hanya bisa mendaftarkan satu PC. Cabut token yang bocor atau tidak jadi dipakai.
        </p>
        {revokeError && (
          <p className="alert" role="alert">
            {revokeError}
          </p>
        )}
        {error && <ErrorBox error={error} onRetry={reload} />}
        {loading && !data && <Loading />}
        {data && data.length === 0 && <Empty title="Belum ada token" />}
      </div>
      {data && data.length > 0 && (
        <div className="table-wrap">
          <table className="table table--stack">
            <thead>
              <tr>
                <th scope="col">Keterangan</th>
                <th scope="col">Status</th>
                <th scope="col">Dibuat</th>
                <th scope="col">Berlaku sampai</th>
                <th scope="col">Dipakai oleh</th>
                <th scope="col">
                  <span className="sr-only">Aksi</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {data.map((t) => (
                <tr key={t.id}>
                  <td data-wide>{t.label}</td>
                  <td>
                    <StatusBadge status={t.status} />
                  </td>
                  <td className="panel__note">{formatDateTime(t.createdAt)}</td>
                  <td className="panel__note">{formatDateTime(t.expiresAt)}</td>
                  <td>
                    {t.deviceId !== null ? (
                      <Link to={`/perangkat/${t.deviceId}`}>{t.deviceAlias ?? `Perangkat ${t.deviceId}`}</Link>
                    ) : t.usedAt ? (
                      'Perangkat sudah dihapus'
                    ) : (
                      '-'
                    )}
                  </td>
                  <td>
                    {t.status === 'aktif' && (
                      <button
                        type="button"
                        className="btn btn--small"
                        disabled={busyId !== null}
                        aria-label={`Cabut token ${t.label}`}
                        onClick={() => void revoke(t)}
                      >
                        {busyId === t.id ? 'Mencabut…' : 'Cabut'}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

export function AdminTokenPage() {
  const user = useUser()
  const [listVersion, setListVersion] = useState(0)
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
      setListVersion((v) => v + 1)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Token gagal dibuat.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <PageHead title="Daftarkan PC" sub="Buat token sekali pakai untuk memasang agen Sigap di PC Windows." />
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
              Jalankan di PC Windows, di terminal Administrator, dari folder <code>C:\Program Files\Sigap</code>:
            </p>
            <CopyBox text={agentCommand(window.location.origin, created.token.token, created.division)} />
            <p>Lalu pasang sebagai layanan agar berjalan saat PC menyala:</p>
            <CopyBox text="sigap-agent.exe install-service" />
            <p className="panel__note">
              Berlaku sampai {formatDateTime(created.token.expiresAt)}, untuk satu PC saja.
            </p>
          </section>
        )}

        {!user.isDemo && <TokenList version={listVersion} />}
      </div>
    </>
  )
}
