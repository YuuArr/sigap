import { Link } from 'react-router'
import type { DeviceDetail, TicketPage } from '../api/types'
import { useApi } from '../api/useApi'
import { useUser } from '../auth/AuthContext'
import { Meter } from '../components/Meter'
import { StatusBadge } from '../components/StatusBadge'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { TicketTable } from '../components/TicketList'
import { problemText } from '../devices'
import { formatUptime, timeAgo } from '../format'
import { eventId, useLiveRefresh } from '../live/LiveContext'

const HEADLINE = {
  online: 'PC Anda dalam kondisi baik.',
  peringatan: 'PC Anda perlu perhatian.',
  offline: 'PC Anda tidak mengirim kabar.',
} as const

function MyDevice() {
  const res = useApi<DeviceDetail>('/api/my-device')
  useLiveRefresh(res.reload, (e) => e.type === 'device.updated' && eventId(e) === res.data?.id, 3000)

  if (res.error?.status === 404) {
    return (
      <Empty title="Belum ada PC atas nama Anda">
        Minta tim TI memasang agen Meja Bantu di PC Anda. Anda tetap bisa melaporkan masalah.
      </Empty>
    )
  }
  if (res.error) return <ErrorBox error={res.error} onRetry={res.reload} />
  const d = res.data
  if (!d) return <Loading />
  const m = d.latest
  return (
    <div className="my-pc">
      <div className="my-pc__status">
        <StatusBadge status={d.status} />
        <p className="my-pc__headline">{HEADLINE[d.status]}</p>
        <p className="panel__note">
          {d.alias}
          {problemText(d) ? `, ${problemText(d)}` : ''}
          {d.lastSeenAt ? `. Kabar terakhir ${timeAgo(d.lastSeenAt)}.` : ''}
        </p>
      </div>
      {m && (
        <dl className="my-pc__meters">
          {[
            { label: 'CPU', value: m.cpuPct },
            { label: 'RAM', value: m.ramPct },
            ...m.disks.map((disk) => ({ label: `Disk ${disk.mount}`, value: disk.usedPct })),
          ].map((row) => (
            <div key={row.label} className="my-pc__pair">
              <dt>{row.label}</dt>
              <dd>
                <Meter value={row.value} label={row.label} />
              </dd>
            </div>
          ))}
          <div className="my-pc__pair">
            <dt>Menyala</dt>
            <dd>{formatUptime(m.uptimeS)}</dd>
          </div>
        </dl>
      )}
    </div>
  )
}

export function MyPage() {
  const user = useUser()
  const tickets = useApi<TicketPage>('/api/tickets')
  useLiveRefresh(tickets.reload, (e) => e.type === 'ticket.updated')
  const open = tickets.data?.tickets.filter((t) => t.status !== 'selesai').length ?? 0

  return (
    <>
      <PageHead
        title={`Halo, ${user.name.split(' ')[0]}`}
        sub={tickets.data ? (open ? `${open} laporan Anda masih ditangani.` : 'Tidak ada laporan yang masih terbuka.') : undefined}
        actions={
          <Link to="/tiket/baru" className="btn btn--primary">
            Laporkan masalah
          </Link>
        }
      />
      <div className="stack">
        <section className="panel" aria-labelledby="pc-title">
          <div className="panel__head">
            <h2 id="pc-title">PC saya</h2>
          </div>
          <div className="panel__body">
            <MyDevice />
          </div>
        </section>
        <section className="panel" aria-labelledby="mt-title">
          <div className="panel__head">
            <h2 id="mt-title">Laporan saya</h2>
            {tickets.data && <span className="panel__note">{tickets.data.total} total</span>}
          </div>
          {tickets.error && <ErrorBox error={tickets.error} onRetry={tickets.reload} />}
          {!tickets.data && !tickets.error && <Loading />}
          {tickets.data &&
            (tickets.data.tickets.length ? (
              <TicketTable tickets={tickets.data.tickets} showRequester={false} caption="Laporan saya" />
            ) : (
              <Empty title="Belum ada laporan">Ada yang tidak beres dengan PC atau aplikasi? Laporkan di sini.</Empty>
            ))}
        </section>
      </div>
    </>
  )
}
