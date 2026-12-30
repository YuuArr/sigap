import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError, api } from '../api/client'
import {
  PRIORITIES,
  TICKET_STATUSES,
  type Comment,
  type Priority,
  type StaffMember,
  type Ticket,
  type TicketEvent,
  type TicketStatus,
  type TicketThread,
} from '../api/types'
import { useApi } from '../api/useApi'
import { isStaff, useUser } from '../auth/AuthContext'
import { badgeLabel, StatusBadge } from '../components/StatusBadge'
import { ErrorBox, Loading, PageHead } from '../components/States'
import { formatDateTime, ticketCode, timeAgo } from '../format'
import { eventId, useLiveRefresh } from '../live/LiveContext'

type Patch = { status?: TicketStatus; priority?: Priority; assigneeId?: number | null }

const ROLE_NOTE: Record<string, string> = { teknisi: 'Teknisi', admin: 'Admin', karyawan: 'Pelapor' }

function nameOf(id: number | null, staff: StaffMember[]): string {
  if (id === null) return 'tidak ada'
  return staff.find((s) => s.id === id)?.name ?? 'teknisi lain'
}

function isFromTo<T>(v: unknown): v is { from: T; to: T } {
  return typeof v === 'object' && v !== null && 'from' in v && 'to' in v
}

/** describe turns a history row into a sentence. */
export function describe(e: TicketEvent, staff: StaffMember[]): string[] {
  if (e.kind === 'created') return ['membuat tiket']
  const out: string[] = []
  const { status, priority, assigneeId } = e.data
  if (isFromTo<TicketStatus>(status)) out.push(`mengubah status dari ${badgeLabel(status.from)} ke ${badgeLabel(status.to)}`)
  if (isFromTo<Priority>(priority)) {
    out.push(`mengubah prioritas dari ${badgeLabel(priority.from)} ke ${badgeLabel(priority.to)}`)
  }
  if (assigneeId) {
    out.push(assigneeId.to === null ? 'melepas penugasan' : `menugaskan ke ${nameOf(assigneeId.to, staff)}`)
  }
  return out
}

type Entry = { kind: 'event'; at: string; event: TicketEvent } | { kind: 'comment'; at: string; comment: Comment }

function Timeline({ thread, staff }: { thread: TicketThread; staff: StaffMember[] }) {
  const entries: Entry[] = [
    ...thread.events.filter((e) => e.kind !== 'comment').map((event) => ({ kind: 'event' as const, at: event.at, event })),
    ...thread.comments.map((comment) => ({ kind: 'comment' as const, at: comment.createdAt, comment })),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at))

  return (
    <ol className="timeline">
      {entries.map((entry) =>
        entry.kind === 'comment' ? (
          <li key={`c${entry.comment.id}`} className="timeline__comment">
            <div className="timeline__meta">
              <strong>{entry.comment.authorName}</strong>
              <span className="tag">{ROLE_NOTE[entry.comment.authorRole]}</span>
              <time dateTime={entry.at} title={formatDateTime(entry.at)}>
                {timeAgo(entry.at)}
              </time>
            </div>
            <p className="timeline__body">{entry.comment.body}</p>
          </li>
        ) : (
          describe(entry.event, staff).map((text, i) => (
            <li key={`e${entry.event.id}-${i}`} className="timeline__event">
              <span>
                <strong>{entry.event.actorName ?? 'Sistem'}</strong> {text}
              </span>
              <time dateTime={entry.at} title={formatDateTime(entry.at)}>
                {timeAgo(entry.at)}
              </time>
            </li>
          ))
        ),
      )}
    </ol>
  )
}

function Controls({ ticket, staff, onSaved }: { ticket: Ticket; staff: StaffMember[]; onSaved: () => void }) {
  const user = useUser()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const save = async (patch: Patch) => {
    setBusy(true)
    setError('')
    try {
      await api.patch<Ticket>(`/api/tickets/${ticket.id}`, patch)
      onSaved()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Gagal menyimpan perubahan.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel" aria-labelledby="ctl-title">
      <div className="panel__head">
        <h2 id="ctl-title">Penanganan</h2>
      </div>
      <div className="panel__body form-grid">
        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <div className="quick-actions">
          {ticket.assigneeId !== user.id && ticket.status !== 'selesai' && (
            <button
              type="button"
              className="btn"
              disabled={busy}
              onClick={() =>
                void save({ assigneeId: user.id, ...(ticket.status === 'baru' ? { status: 'dikerjakan' } : {}) })
              }
            >
              Ambil tiket
            </button>
          )}
          {ticket.status !== 'selesai' ? (
            <button type="button" className="btn btn--primary" disabled={busy} onClick={() => void save({ status: 'selesai' })}>
              Tandai selesai
            </button>
          ) : (
            <button type="button" className="btn" disabled={busy} onClick={() => void save({ status: 'dikerjakan' })}>
              Buka kembali
            </button>
          )}
        </div>
        <div className="field">
          <label htmlFor="c-status">Status</label>
          <select
            id="c-status"
            className="select"
            value={ticket.status}
            disabled={busy}
            onChange={(e) => void save({ status: e.target.value as TicketStatus })}
          >
            {TICKET_STATUSES.map((s) => (
              <option key={s} value={s}>
                {badgeLabel(s)}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="c-prio">Prioritas</label>
          <select
            id="c-prio"
            className="select"
            value={ticket.priority}
            disabled={busy}
            onChange={(e) => void save({ priority: e.target.value as Priority })}
          >
            {PRIORITIES.map((p) => (
              <option key={p} value={p}>
                {badgeLabel(p)}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="c-assignee">Teknisi</label>
          <select
            id="c-assignee"
            className="select"
            value={ticket.assigneeId === null ? '' : String(ticket.assigneeId)}
            disabled={busy}
            onChange={(e) => void save({ assigneeId: e.target.value ? Number(e.target.value) : null })}
          >
            <option value="">Belum ditugaskan</option>
            {staff.map((s) => (
              <option key={s.id} value={String(s.id)}>
                {s.name}
                {s.id === user.id ? ' (saya)' : ''}
              </option>
            ))}
          </select>
        </div>
      </div>
    </section>
  )
}

function CommentForm({ ticketId, onSent }: { ticketId: number; onSent: () => void }) {
  const [body, setBody] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!body.trim()) return
    setBusy(true)
    setError('')
    try {
      await api.post<Comment>(`/api/tickets/${ticketId}/comments`, { body: body.trim() })
      setBody('')
      onSent()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Komentar gagal dikirim.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form-grid comment-form" onSubmit={submit}>
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="field">
        <label htmlFor="comment">Tulis komentar</label>
        <textarea
          id="comment"
          className="textarea"
          maxLength={5000}
          value={body}
          onChange={(e) => setBody(e.target.value)}
        />
      </div>
      <div className="form-actions">
        <button type="submit" className="btn btn--primary" disabled={busy || !body.trim()}>
          Kirim komentar
        </button>
      </div>
    </form>
  )
}

export function TicketDetailPage() {
  const { id } = useParams()
  const user = useUser()
  const staffUser = isStaff(user)
  const res = useApi<TicketThread>(`/api/tickets/${id}`)
  const staff = useApi<StaffMember[]>(staffUser ? '/api/staff' : null)
  useLiveRefresh(
    res.reload,
    (e) => (e.type === 'ticket.updated' || e.type === 'ticket.comment') && eventId(e) === Number(id),
    300,
  )

  const back = (
    <Link to={staffUser ? '/tiket' : '/saya'} className="back-link">
      {staffUser ? 'Kembali ke tiket' : 'Kembali ke halaman saya'}
    </Link>
  )
  if (res.error && !res.data) {
    return (
      <>
        {back}
        <ErrorBox error={res.error} onRetry={res.reload} />
      </>
    )
  }
  if (!res.data) return <Loading />
  const { ticket } = res.data

  return (
    <>
      {back}
      <PageHead
        title={ticket.title}
        sub={
          <span className="title-row">
            <span className="panel__note">{ticketCode(ticket.number)}</span>
            <StatusBadge status={ticket.status} />
            <StatusBadge status={ticket.priority} />
          </span>
        }
      />
      <div className="ticket">
        <div className="stack">
          <section className="panel" aria-labelledby="desc-title">
            <div className="panel__head">
              <h2 id="desc-title">Laporan</h2>
              <span className="panel__note">
                {ticket.requesterName}, {formatDateTime(ticket.createdAt)}
              </span>
            </div>
            <div className="panel__body">
              <p className="ticket__body">{ticket.body || 'Tidak ada keterangan tambahan.'}</p>
            </div>
          </section>
          <section className="panel" aria-labelledby="tl-title">
            <div className="panel__head">
              <h2 id="tl-title">Riwayat dan komentar</h2>
            </div>
            <div className="panel__body stack">
              <Timeline thread={res.data} staff={staff.data ?? []} />
              <CommentForm ticketId={ticket.id} onSent={res.reload} />
            </div>
          </section>
        </div>
        <div className="stack">
          {staffUser && <Controls ticket={ticket} staff={staff.data ?? []} onSaved={res.reload} />}
          <section className="panel" aria-labelledby="facts-title">
            <div className="panel__head">
              <h2 id="facts-title">Detail</h2>
            </div>
            <div className="panel__body">
              <dl className="facts">
                <dt>Pelapor</dt>
                <dd>{ticket.requesterName}</dd>
                <dt>Teknisi</dt>
                <dd>{ticket.assigneeName ?? 'Belum ditugaskan'}</dd>
                <dt>Kategori</dt>
                <dd>{ticket.category || '-'}</dd>
                <dt>Perangkat</dt>
                <dd>
                  {ticket.deviceId && ticket.deviceAlias ? (
                    staffUser ? (
                      <Link to={`/perangkat/${ticket.deviceId}`}>{ticket.deviceAlias}</Link>
                    ) : (
                      ticket.deviceAlias
                    )
                  ) : (
                    '-'
                  )}
                </dd>
                <dt>Dibuat</dt>
                <dd>{formatDateTime(ticket.createdAt)}</dd>
                <dt>Diperbarui</dt>
                <dd>{timeAgo(ticket.updatedAt)}</dd>
                {ticket.closedAt && (
                  <>
                    <dt>Selesai</dt>
                    <dd>{formatDateTime(ticket.closedAt)}</dd>
                  </>
                )}
              </dl>
            </div>
          </section>
        </div>
      </div>
    </>
  )
}
