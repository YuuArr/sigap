import { Link, useSearchParams } from 'react-router'
import { query } from '../api/client'
import { OPEN_FILTER, PRIORITIES, TICKET_STATUSES, type StaffMember, type TicketPage } from '../api/types'
import { useApi } from '../api/useApi'
import { isStaff, useUser } from '../auth/AuthContext'
import { badgeLabel } from '../components/StatusBadge'
import { SearchInput } from '../components/SearchInput'
import { Empty, ErrorBox, Loading, PageHead } from '../components/States'
import { TicketTable } from '../components/TicketList'
import { useLiveRefresh } from '../live/LiveContext'

export function TicketsPage() {
  const user = useUser()
  const staff = isStaff(user)
  const [params, setParams] = useSearchParams()
  const filters = {
    status: params.get('status') ?? '',
    priority: params.get('priority') ?? '',
    assignee: params.get('assignee') ?? '',
    q: params.get('q') ?? '',
  }
  const page = Math.max(1, Number(params.get('page')) || 1)
  const res = useApi<TicketPage>(`/api/tickets${query({ ...filters, page: page > 1 ? page : undefined })}`, { keepPrevious: true })
  const people = useApi<StaffMember[]>(staff ? '/api/staff' : null)
  useLiveRefresh(res.reload, (e) => e.type === 'ticket.updated')

  const set = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    if (key !== 'page') next.delete('page')
    setParams(next, { replace: key !== 'page' })
  }

  const data = res.data
  const pages = data ? Math.max(1, Math.ceil(data.total / data.pageSize)) : 1

  return (
    <>
      <PageHead
        title={staff ? 'Tiket' : 'Tiket saya'}
        sub={data ? `${data.total} tiket` : undefined}
        actions={
          <Link to="/tiket/baru" className="btn btn--primary">
            {staff ? 'Buat tiket' : 'Laporkan masalah'}
          </Link>
        }
      />
      <section className="panel">
        <form className="filters" role="search" onSubmit={(e) => e.preventDefault()}>
          <div className="field field--grow">
            <label htmlFor="t-q">Cari judul</label>
            <SearchInput id="t-q" value={filters.q} onSearch={(v) => set('q', v)} />
          </div>
          <div className="field">
            <label htmlFor="t-status">Status</label>
            <select id="t-status" className="select" value={filters.status} onChange={(e) => set('status', e.target.value)}>
              <option value="">Semua status</option>
              <option value={OPEN_FILTER}>Belum selesai</option>
              {TICKET_STATUSES.map((s) => (
                <option key={s} value={s}>
                  {badgeLabel(s)}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor="t-prio">Prioritas</label>
            <select id="t-prio" className="select" value={filters.priority} onChange={(e) => set('priority', e.target.value)}>
              <option value="">Semua prioritas</option>
              {PRIORITIES.map((p) => (
                <option key={p} value={p}>
                  {badgeLabel(p)}
                </option>
              ))}
            </select>
          </div>
          {staff && (
            <div className="field">
              <label htmlFor="t-assignee">Teknisi</label>
              <select
                id="t-assignee"
                className="select"
                value={filters.assignee}
                onChange={(e) => set('assignee', e.target.value)}
              >
                <option value="">Semua teknisi</option>
                <option value={String(user.id)}>Saya</option>
                {(people.data ?? [])
                  .filter((p) => p.id !== user.id)
                  .map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.name}
                    </option>
                  ))}
              </select>
            </div>
          )}
        </form>
        {res.error && <ErrorBox error={res.error} onRetry={res.reload} />}
        {!data && !res.error && <Loading />}
        {data && data.tickets.length === 0 && (
          <Empty title="Tidak ada tiket yang cocok">
            {Object.values(filters).some(Boolean) ? 'Ubah atau kosongkan filter di atas.' : 'Belum ada tiket.'}
          </Empty>
        )}
        {data && data.tickets.length > 0 && (
          <>
            <TicketTable tickets={data.tickets} showRequester={staff} caption="Daftar tiket" />
            {pages > 1 && (
              <nav className="pager" aria-label="Halaman">
                <button type="button" className="btn btn--small" disabled={page <= 1} onClick={() => set('page', String(page - 1))}>
                  Sebelumnya
                </button>
                <span>
                  Halaman {page} dari {pages}
                </span>
                <button
                  type="button"
                  className="btn btn--small"
                  disabled={page >= pages}
                  onClick={() => set('page', String(page + 1))}
                >
                  Berikutnya
                </button>
              </nav>
            )}
          </>
        )}
      </section>
    </>
  )
}
