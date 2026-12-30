import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { ApiError, api } from '../api/client'
import { PRIORITIES, isRedacted, type AnyDevice, type DeviceDetail, type Priority, type Ticket } from '../api/types'
import { useApi } from '../api/useApi'
import { isStaff, useUser } from '../auth/AuthContext'
import { badgeLabel } from '../components/StatusBadge'
import { PageHead } from '../components/States'

const CATEGORIES = ['Perangkat keras', 'Aplikasi', 'Jaringan', 'Printer', 'Akun', 'Lainnya']
const MIN_TITLE = 5
const MAX_TITLE = 120
const MAX_BODY = 5000

const PRIORITY_HINT: Record<Priority, string> = {
  rendah: 'Bisa menunggu',
  sedang: 'Mengganggu, masih bisa bekerja',
  tinggi: 'Pekerjaan terhambat',
  kritis: 'Tidak bisa bekerja sama sekali',
}

export function NewTicketPage() {
  const user = useUser()
  const staff = isStaff(user)
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [category, setCategory] = useState(CATEGORIES[0]!)
  const [priority, setPriority] = useState<Priority>('sedang')
  const [deviceId, setDeviceId] = useState(params.get('device') ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const devices = useApi<{ devices: AnyDevice[] }>(staff ? '/api/devices' : null)
  const mine = useApi<DeviceDetail>(staff ? null : '/api/my-device')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const t = await api.post<Ticket>('/api/tickets', {
        title: title.trim(),
        body: body.trim(),
        category,
        priority,
        ...(staff && deviceId ? { deviceId: Number(deviceId) } : {}),
      })
      navigate(`/tiket/${t.id}`, { replace: true })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Tiket gagal dikirim.')
      setBusy(false)
    }
  }

  const selectable = (devices.data?.devices ?? []).filter((d) => !isRedacted(d))
  return (
    <>
      <Link to={staff ? '/tiket' : '/saya'} className="back-link">
        Batal
      </Link>
      <PageHead
        title={staff ? 'Buat tiket' : 'Laporkan masalah'}
        sub={staff ? 'Catat masalah atas nama tim TI.' : 'Tim TI akan melihat laporan ini dan menghubungi Anda.'}
      />
      <form className="panel panel__body form-grid narrow" onSubmit={submit}>
        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <div className="field">
          <label htmlFor="n-title">Apa masalahnya?</label>
          <input
            id="n-title"
            className="input"
            required
            maxLength={MAX_TITLE}
            placeholder="mis. Tidak bisa print ke printer lantai 2"
            value={title}
            aria-describedby="n-title-hint"
            onChange={(e) => setTitle(e.target.value)}
          />
          <span id="n-title-hint" className="field__hint">
            Minimal {MIN_TITLE} karakter.
          </span>
        </div>
        <div className="field">
          <label htmlFor="n-body">Keterangan</label>
          <textarea
            id="n-body"
            className="textarea"
            maxLength={MAX_BODY}
            aria-describedby="n-body-hint"
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
          <span id="n-body-hint" className="field__hint">
            Sejak kapan, pesan error yang muncul, dan apa yang sudah dicoba.
          </span>
        </div>
        <div className="form-row">
          <div className="field">
            <label htmlFor="n-cat">Kategori</label>
            <select id="n-cat" className="select" value={category} onChange={(e) => setCategory(e.target.value)}>
              {CATEGORIES.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor="n-prio">Seberapa mendesak?</label>
            <select
              id="n-prio"
              className="select"
              value={priority}
              onChange={(e) => setPriority(e.target.value as Priority)}
            >
              {PRIORITIES.map((p) => (
                <option key={p} value={p}>
                  {badgeLabel(p)}: {PRIORITY_HINT[p]}
                </option>
              ))}
            </select>
          </div>
        </div>
        {staff ? (
          <div className="field">
            <label htmlFor="n-dev">Perangkat terkait</label>
            <select id="n-dev" className="select" value={deviceId} onChange={(e) => setDeviceId(e.target.value)}>
              <option value="">Tidak ada</option>
              {selectable.map((d) => (
                <option key={d.id} value={String(d.id)}>
                  {d.alias}
                </option>
              ))}
            </select>
          </div>
        ) : (
          mine.data && (
            <p className="panel__note">
              Laporan ini otomatis ditautkan ke PC Anda, <strong>{mine.data.alias}</strong>.
            </p>
          )
        )}
        <div className="form-actions">
          <button type="submit" className="btn btn--primary" disabled={busy || title.trim().length < MIN_TITLE}>
            {staff ? 'Buat tiket' : 'Kirim laporan'}
          </button>
        </div>
      </form>
    </>
  )
}
