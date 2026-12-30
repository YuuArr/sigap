import { useSearchParams } from 'react-router'
import { query } from '../api/client'
import { DEVICE_STATUSES, DIVISIONS, isRedacted, type AnyDevice } from '../api/types'
import { useApi } from '../api/useApi'
import { DeviceName } from '../components/DeviceName'
import { Meter } from '../components/Meter'
import { badgeLabel, StatusBadge } from '../components/StatusBadge'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { problemText } from '../devices'
import { timeAgo } from '../format'
import { useLiveRefresh } from '../live/LiveContext'

const DEVICE_THROTTLE_MS = 5000

function DeviceRow({ d }: { d: AnyDevice }) {
  if (isRedacted(d)) {
    return (
      <tr>
        <td data-wide>
          <DeviceName device={d} />
          <span className="table__sub">Detail PC asli tidak ditampilkan untuk akun demo.</span>
        </td>
        <td>
          <StatusBadge status={d.status} />
        </td>
        <td data-hide-narrow colSpan={6} />
      </tr>
    )
  }
  const m = d.metrics
  return (
    <tr>
      <td data-wide>
        <DeviceName device={d} />
        <span className="table__sub">
          {d.ownerName ?? 'Tanpa pemilik'}
          {problemText(d) ? `, ${problemText(d)}` : ''}
        </span>
      </td>
      <td>
        <StatusBadge status={d.status} />
      </td>
      <td data-hide-narrow>{d.division}</td>
      <td data-hide-narrow>{m ? <Meter value={m.cpuPct} label={`CPU ${d.alias}`} /> : '-'}</td>
      <td data-hide-narrow>{m ? <Meter value={m.ramPct} label={`RAM ${d.alias}`} /> : '-'}</td>
      <td data-hide-narrow>{m ? <Meter value={m.diskPct} label={`Disk ${d.alias}`} /> : '-'}</td>
      <td className="num panel__note" data-hide-narrow>
        {d.lastSeenAt ? <time dateTime={d.lastSeenAt}>{timeAgo(d.lastSeenAt)}</time> : 'Belum pernah'}
      </td>
      <td className="num" data-hide-narrow>
        {d.openTickets}
      </td>
    </tr>
  )
}

export function DevicesPage() {
  const [params, setParams] = useSearchParams()
  const status = params.get('status') ?? ''
  const division = params.get('division') ?? ''
  const q = params.get('q') ?? ''
  const res = useApi<{ devices: AnyDevice[] }>(`/api/devices${query({ status, division, q })}`, { keepPrevious: true })
  useLiveRefresh(res.reload, (e) => e.type === 'device.updated', DEVICE_THROTTLE_MS)

  const set = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace: true })
  }
  const list = res.data?.devices ?? []

  return (
    <>
      <PageHead title="Perangkat" sub={res.data ? `${list.length} perangkat` : undefined} />
      <section className="panel">
        <form className="filters" role="search" onSubmit={(e) => e.preventDefault()}>
          <div className="field field--grow">
            <label htmlFor="f-q">Cari nama PC</label>
            <input
              id="f-q"
              className="input"
              type="search"
              value={q}
              placeholder="mis. PC-KEU-03"
              onChange={(e) => set('q', e.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="f-status">Status</label>
            <select id="f-status" className="select" value={status} onChange={(e) => set('status', e.target.value)}>
              <option value="">Semua status</option>
              {DEVICE_STATUSES.map((s) => (
                <option key={s} value={s}>
                  {badgeLabel(s)}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor="f-div">Divisi</label>
            <select id="f-div" className="select" value={division} onChange={(e) => set('division', e.target.value)}>
              <option value="">Semua divisi</option>
              {DIVISIONS.map((d) => (
                <option key={d} value={d}>
                  {d}
                </option>
              ))}
            </select>
          </div>
        </form>
        {res.error && <ErrorBox error={res.error} onRetry={res.reload} />}
        {!res.data && !res.error && <Loading />}
        {res.data && list.length === 0 && (
          <Empty title="Tidak ada perangkat yang cocok">Ubah atau kosongkan filter di atas.</Empty>
        )}
        {list.length > 0 && (
          <div className="table-wrap">
            <table className="table table--stack">
              <caption className="sr-only">Daftar perangkat</caption>
              <thead>
                <tr>
                  <th scope="col">Perangkat</th>
                  <th scope="col">Status</th>
                  <th scope="col">Divisi</th>
                  <th scope="col">CPU</th>
                  <th scope="col">RAM</th>
                  <th scope="col">Disk</th>
                  <th scope="col" className="num">
                    Kabar terakhir
                  </th>
                  <th scope="col" className="num">
                    Tiket
                  </th>
                </tr>
              </thead>
              <tbody>
                {list.map((d) => (
                  <DeviceRow key={d.id} d={d} />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  )
}
