import { Link } from 'react-router'
import type { Ticket } from '../api/types'
import { ticketCode, timeAgo } from '../format'
import { StatusBadge } from './StatusBadge'

interface Props {
  tickets: Ticket[]
  /** Hide the requester column (a karyawan only sees own tickets). */
  showRequester?: boolean
  caption: string
}

export function TicketTable({ tickets, showRequester = true, caption }: Props) {
  return (
    <div className="table-wrap">
      <table className="table table--stack">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>
            <th scope="col">Tiket</th>
            <th scope="col">Status</th>
            <th scope="col">Prioritas</th>
            {showRequester && <th scope="col">Pelapor</th>}
            <th scope="col">Teknisi</th>
            <th scope="col" className="num">
              Diperbarui
            </th>
          </tr>
        </thead>
        <tbody>
          {tickets.map((t) => (
            <tr key={t.id}>
              <td data-wide>
                <Link className="table__main" to={`/tiket/${t.id}`}>
                  {t.title}
                </Link>
                <span className="table__sub">
                  {ticketCode(t.number)}
                  {t.deviceAlias ? `, ${t.deviceAlias}` : ''}
                  {t.category ? `, ${t.category}` : ''}
                </span>
              </td>
              <td>
                <StatusBadge status={t.status} />
              </td>
              <td>
                <StatusBadge status={t.priority} />
              </td>
              {showRequester && <td data-hide-narrow>{t.requesterName}</td>}
              <td data-hide-narrow>{t.assigneeName ?? <span className="panel__note">Belum ada</span>}</td>
              <td className="num panel__note">
                <time dateTime={t.updatedAt}>{timeAgo(t.updatedAt)}</time>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
