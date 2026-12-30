import { Link, useParams } from 'react-router'
import { isRedacted, type DeviceDetail, type RedactedDevice } from '../api/types'
import { useApi } from '../api/useApi'
import { Meter, WARN_PCT } from '../components/Meter'
import { MetricChart } from '../components/MetricChart'
import { StatusBadge } from '../components/StatusBadge'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { TicketTable } from '../components/TicketList'
import { problemText } from '../devices'
import { formatDateTime, formatUptime, timeAgo } from '../format'
import { eventId, useLiveRefresh } from '../live/LiveContext'

const SERVICE_LABEL: Record<string, string> = {
  Spooler: 'Print Spooler',
  wuauserv: 'Windows Update',
}

function Badges({ d }: { d: DeviceDetail | RedactedDevice }) {
  return (
    <span className="title-row">
      <StatusBadge status={d.status} />
      {!d.isSimulated && <span className="tag">PC asli</span>}
    </span>
  )
}

function Facts({ d }: { d: DeviceDetail }) {
  const l = d.latest
  return (
    <dl className="facts">
      <dt>Pengguna</dt>
      <dd>{d.ownerName ?? 'Tanpa pemilik'}</dd>
      <dt>Divisi</dt>
      <dd>{d.division || '-'}</dd>
      <dt>Nama host</dt>
      <dd>{d.hostnameAlias || '-'}</dd>
      <dt>Sistem operasi</dt>
      <dd>{d.osVersion || '-'}</dd>
      <dt>IP lokal</dt>
      <dd>{d.ipLocal || '-'}</dd>
      <dt>Kabar terakhir</dt>
      <dd>{d.lastSeenAt ? `${timeAgo(d.lastSeenAt)} (${formatDateTime(d.lastSeenAt)})` : 'Belum pernah'}</dd>
      {l && (
        <>
          <dt>Menyala selama</dt>
          <dd>{formatUptime(l.uptimeS)}</dd>
          <dt>RAM terpasang</dt>
          <dd>{(l.ramTotalMb / 1024).toFixed(1)} GB</dd>
          <dt>Program saat startup</dt>
          <dd>{l.startupCount}</dd>
        </>
      )}
    </dl>
  )
}

function Hardware({ d }: { d: DeviceDetail }) {
  const l = d.latest
  if (!l) return <Empty title="Belum ada data">PC ini belum mengirim heartbeat.</Empty>
  const services = Object.entries(l.services)
  return (
    <div className="stack">
      <div>
        <h3 className="sub-title">Disk</h3>
        <ul className="disk-list">
          {l.disks.map((disk) => (
            <li key={disk.mount}>
              <span>
                {disk.mount} <span className="panel__note">{Math.round(disk.totalGb)} GB</span>
              </span>
              <Meter value={disk.usedPct} label={`Disk ${disk.mount} terpakai`} />
            </li>
          ))}
        </ul>
      </div>
      {services.length > 0 && (
        <div>
          <h3 className="sub-title">Layanan Windows</h3>
          <ul className="service-list">
            {services.map(([name, state]) => (
              <li key={name}>
                <span>{SERVICE_LABEL[name] ?? name}</span>
                <span className={state === 'running' ? 'service-ok' : 'service-off'}>
                  {state === 'running' ? 'Berjalan' : state === 'stopped' ? 'Berhenti' : state}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

export function DeviceDetailPage() {
  const { id } = useParams()
  const res = useApi<DeviceDetail | RedactedDevice>(`/api/devices/${id}`)
  useLiveRefresh(
    res.reload,
    (e) => (e.type === 'device.updated' && eventId(e) === Number(id)) || e.type === 'ticket.updated',
    3000,
  )

  if (res.error) {
    return (
      <>
        <Link to="/perangkat" className="back-link">
          Kembali ke perangkat
        </Link>
        <ErrorBox error={res.error} onRetry={res.reload} />
      </>
    )
  }
  const d = res.data
  if (!d) return <Loading />

  if (isRedacted(d)) {
    return (
      <>
        <Link to="/perangkat" className="back-link">
          Kembali ke perangkat
        </Link>
        <PageHead title={d.alias} sub={<Badges d={d} />} />
        <div className="panel">
          <Empty title="Detail tidak ditampilkan">
            Ini PC asli milik pemilik demo. Akun demo hanya melihat nama dan statusnya.
          </Empty>
        </div>
      </>
    )
  }

  const problem = problemText(d)
  return (
    <>
      <Link to="/perangkat" className="back-link">
        Kembali ke perangkat
      </Link>
      <PageHead
        title={d.alias}
        sub={
          <>
            <Badges d={d} />
            {problem && <span className="problem-note">{problem}</span>}
          </>
        }
        actions={
          <Link to={`/tiket/baru?device=${d.id}`} className="btn btn--primary">
            Buat tiket untuk PC ini
          </Link>
        }
      />
      <div className="detail">
        <section className="panel detail__charts" aria-labelledby="chart-title">
          <div className="panel__head">
            <h2 id="chart-title">24 jam terakhir</h2>
            <span className="panel__note">Rata-rata per 5 menit</span>
          </div>
          <div className="panel__body charts">
            <MetricChart title="CPU" field="cpuPct" points={d.history} />
            <MetricChart title="RAM" field="ramPct" points={d.history} threshold={WARN_PCT} />
            <MetricChart title="Disk (terpenuh)" field="diskPct" points={d.history} threshold={WARN_PCT} />
          </div>
        </section>
        <section className="panel" aria-labelledby="info-title">
          <div className="panel__head">
            <h2 id="info-title">Info PC</h2>
          </div>
          <div className="panel__body stack">
            <Facts d={d} />
            <Hardware d={d} />
          </div>
        </section>
        <section className="panel detail__tickets" aria-labelledby="dt-title">
          <div className="panel__head">
            <h2 id="dt-title">Tiket terkait</h2>
            <span className="panel__note">{d.openTickets} terbuka</span>
          </div>
          {d.tickets.length ? (
            <TicketTable tickets={d.tickets} caption={`Tiket untuk ${d.alias}`} />
          ) : (
            <Empty title="Belum ada tiket untuk PC ini" />
          )}
        </section>
      </div>
    </>
  )
}
