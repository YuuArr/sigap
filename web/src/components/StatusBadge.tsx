import type { DeviceStatus, EnrollTokenStatus, Priority, TicketStatus } from '../api/types'

export type Tone = 'ok' | 'warn' | 'bad' | 'muted'
type BadgeStatus = DeviceStatus | TicketStatus | Priority | EnrollTokenStatus

const BADGES: Record<BadgeStatus, { label: string; tone: Tone }> = {
  online: { label: 'Online', tone: 'ok' },
  peringatan: { label: 'Peringatan', tone: 'warn' },
  offline: { label: 'Offline', tone: 'bad' },
  baru: { label: 'Baru', tone: 'warn' },
  dikerjakan: { label: 'Dikerjakan', tone: 'muted' },
  menunggu: { label: 'Menunggu', tone: 'muted' },
  selesai: { label: 'Selesai', tone: 'ok' },
  rendah: { label: 'Rendah', tone: 'muted' },
  sedang: { label: 'Sedang', tone: 'muted' },
  tinggi: { label: 'Tinggi', tone: 'warn' },
  kritis: { label: 'Kritis', tone: 'bad' },
  aktif: { label: 'Aktif', tone: 'ok' },
  terpakai: { label: 'Terpakai', tone: 'muted' },
  dicabut: { label: 'Dicabut', tone: 'bad' },
  kedaluwarsa: { label: 'Kedaluwarsa', tone: 'muted' },
}

export function badgeLabel(status: BadgeStatus): string {
  return BADGES[status].label
}

/** StatusBadge shows a status or priority as a word plus a shape, never colour alone. */
export function StatusBadge({ status }: { status: BadgeStatus }) {
  const { label, tone } = BADGES[status]
  return (
    <span className="badge" data-tone={tone}>
      <span className="badge__mark" aria-hidden="true" />
      {label}
    </span>
  )
}
