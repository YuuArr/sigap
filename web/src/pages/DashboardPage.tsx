import { Link } from 'react-router'
import { OPEN_FILTER, PRIORITIES, isRedacted, type AnyDevice, type Summary, type TicketPage } from '../api/types'
import { useApi } from '../api/useApi'
import { FleetMap } from '../components/FleetMap'
import { badgeLabel, StatusBadge } from '../components/StatusBadge'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { TicketTable } from '../components/TicketList'
import { problemText, sortByUrgency } from '../devices'
import { useLiveRefresh } from '../live/LiveContext'

const DEVICE_THROTTLE_MS = 5000
const RECENT_TICKETS = 8

function DeviceCounts({ summary }: { summary: Summary }) {
  const tiles = [
    { status: 'online', hint: 'Mengirim data normal' },
    { status: 'peringatan', hint: 'RAM atau disk ≥ 90%' },
    { status: 'offline', hint: 'Tanpa kabar > 3 menit' },
  ] as const
  return (
    <section className="counts" aria-label="Status perangkat">
      {tiles.map((t) => (
        <Link key={t.status} to={`/perangkat?status=${t.status}`} className="count" data-status={t.status}>
          <span className="count__value">{summary.devices[t.status]}</span>
          <span className="count__label">
            <StatusBadge status={t.status} />
          </span>
          <span className="count__hint">{t.hint}</span>
        </Link>
      ))}
    </section>
  )
}

function OpenTickets({ summary }: { summary: Summary }) {
  const total = PRIORITIES.reduce((n, p) => n + summary.openTickets[p], 0)
  return (
    <section className="panel dash__open" aria-labelledby="open-title">
      <div className="panel__head">
        <h2 id="open-title">Tiket terbuka</h2>
        <span className="panel__note">{total} total</span>
      </div>
      <ul className="prio-list">
        {[...PRIORITIES].reverse().map((p) => (
          <li key={p}>
            <Link to={`/tiket?status=${OPEN_FILTER}&priority=${p}`} className="prio-list__row">
              <StatusBadge status={p} />
              <span className="prio-list__value">{summary.openTickets[p]}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}

function ProblemDevices({ devices }: { devices: AnyDevice[] }) {
  const problems = sortByUrgency(devices.filter((d) => d.status !== 'online'))
  return (
    <section className="panel dash__problems" aria-labelledby="problem-title">
      <div className="panel__head">
        <h2 id="problem-title">PC bermasalah</h2>
        <Link to="/perangkat" className="panel__note">
          Semua perangkat
        </Link>
      </div>
      {problems.length === 0 ? (
        <Empty title="Semua PC sehat">Tidak ada PC yang offline atau hampir penuh.</Empty>
      ) : (
        <ul className="problem-list">
          {problems.map((d) => (
            <li key={d.id} className="problem-list__row">
              <StatusBadge status={d.status} />
              <div className="problem-list__main">
                {isRedacted(d) ? (
                  <span className="table__main">{d.alias}</span>
                ) : (
                  <Link className="table__main" to={`/perangkat/${d.id}`}>
                    {d.alias}
                  </Link>
                )}
                <span className="table__sub">
                  {isRedacted(d) ? 'PC asli, detail tidak ditampilkan di demo' : `${d.division}, ${problemText(d)}`}
                </span>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export function DashboardPage() {
  const summary = useApi<Summary>('/api/summary')
  const devices = useApi<{ devices: AnyDevice[] }>('/api/devices')
  const tickets = useApi<TicketPage>('/api/tickets')

  useLiveRefresh(
    () => {
      summary.reload()
      devices.reload()
    },
    (e) => e.type === 'device.updated',
    DEVICE_THROTTLE_MS,
  )
  useLiveRefresh(
    () => {
      summary.reload()
      tickets.reload()
    },
    (e) => e.type === 'ticket.updated',
  )

  const error = summary.error ?? devices.error ?? tickets.error
  const list = devices.data?.devices ?? []
  const problems = list.filter((d) => d.status !== 'online').length

  return (
    <>
      <PageHead
        title="Ringkasan"
        sub={
          devices.data
            ? `${list.length} perangkat dipantau, ${problems ? `${problems} perlu dicek` : 'semuanya sehat'}`
            : undefined
        }
        actions={
          <Link to="/tiket/baru" className="btn btn--primary">
            Buat tiket
          </Link>
        }
      />
      {error && <ErrorBox error={error} onRetry={() => window.location.reload()} />}
      {!summary.data || !devices.data ? (
        !error && <Loading />
      ) : (
        <div className="dash">
          <DeviceCounts summary={summary.data} />
          <section className="panel dash__fleet" aria-labelledby="fleet-title">
            <div className="panel__head">
              <h2 id="fleet-title">Peta perangkat</h2>
              <span className="panel__note fleet-legend">
                {(['online', 'peringatan', 'offline'] as const).map((s) => (
                  <span key={s} className="fleet-legend__item">
                    <span className="fleet__tile fleet__tile--legend" data-status={s} aria-hidden="true" />
                    {badgeLabel(s)}
                  </span>
                ))}
              </span>
            </div>
            <div className="panel__body">
              <FleetMap devices={list} />
            </div>
          </section>
          <OpenTickets summary={summary.data} />
          <ProblemDevices devices={list} />
          <section className="panel dash__tickets" aria-labelledby="recent-title">
            <div className="panel__head">
              <h2 id="recent-title">Tiket terbaru</h2>
              <Link to="/tiket" className="panel__note">
                Semua tiket
              </Link>
            </div>
            {tickets.data && tickets.data.tickets.length > 0 ? (
              <TicketTable tickets={tickets.data.tickets.slice(0, RECENT_TICKETS)} caption="Tiket terbaru" />
            ) : (
              <Empty title="Belum ada tiket">Tiket baru dari karyawan akan muncul di sini.</Empty>
            )}
          </section>
        </div>
      )}
    </>
  )
}
