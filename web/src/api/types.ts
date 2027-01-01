export type Role = 'karyawan' | 'teknisi' | 'admin'
export type DeviceStatus = 'online' | 'peringatan' | 'offline'
export type TicketStatus = 'baru' | 'dikerjakan' | 'menunggu' | 'selesai'
export type Priority = 'rendah' | 'sedang' | 'tinggi' | 'kritis'

export const TICKET_STATUSES: TicketStatus[] = ['baru', 'dikerjakan', 'menunggu', 'selesai']
/** OPEN_FILTER lists every ticket that is not done; it is a filter, not a status. */
export const OPEN_FILTER = 'terbuka'
export const PRIORITIES: Priority[] = ['rendah', 'sedang', 'tinggi', 'kritis']
export const DEVICE_STATUSES: DeviceStatus[] = ['online', 'peringatan', 'offline']
export const DIVISIONS = ['Keuangan', 'Pemasaran', 'Operasional', 'SDM'] as const

export interface User {
  id: number
  email: string
  name: string
  role: Role
  division: string
  isDemo: boolean
}

export interface Session {
  user: User
  csrfToken: string
}

export interface MetricPoint {
  at: string
  cpuPct: number
  ramPct: number
  diskPct: number
}

/** A real PC seen by a demo account: only these four fields. */
export interface RedactedDevice {
  id: number
  alias: string
  status: DeviceStatus
  isSimulated: false
}

export interface DeviceItem {
  id: number
  alias: string
  status: DeviceStatus
  isSimulated: boolean
  division: string
  hostnameAlias: string
  ownerName: string | null
  osVersion: string
  ipLocal: string
  lastSeenAt: string | null
  metrics: MetricPoint | null
  openTickets: number
}

export interface Disk {
  mount: string
  totalGb: number
  usedPct: number
}

export interface LatestMetrics {
  at: string
  cpuPct: number
  ramPct: number
  ramTotalMb: number
  disks: Disk[]
  uptimeS: number
  startupCount: number
  services: Record<string, string>
}

export interface DeviceDetail extends DeviceItem {
  latest: LatestMetrics | null
  history: MetricPoint[]
  tickets: Ticket[]
}

export type AnyDevice = DeviceItem | RedactedDevice

export function isRedacted(d: AnyDevice | DeviceDetail): d is RedactedDevice {
  return !('division' in d)
}

export interface Summary {
  devices: Record<DeviceStatus, number>
  openTickets: Record<Priority, number>
}

export interface Ticket {
  id: number
  number: number
  title: string
  body: string
  status: TicketStatus
  priority: Priority
  category: string
  requesterId: number
  requesterName: string
  assigneeId: number | null
  assigneeName: string | null
  deviceId: number | null
  deviceAlias: string | null
  isDemo: boolean
  createdAt: string
  updatedAt: string
  closedAt: string | null
}

export interface TicketPage {
  tickets: Ticket[]
  total: number
  page: number
  pageSize: number
}

export interface Comment {
  id: number
  ticketId: number
  authorId: number
  authorName: string
  authorRole: Role
  body: string
  createdAt: string
}

export interface FromTo<T> {
  from: T
  to: T
}

export interface TicketEvent {
  id: number
  actorId: number | null
  actorName: string | null
  kind: 'created' | 'updated' | 'comment'
  data: {
    status?: TicketStatus | FromTo<TicketStatus>
    priority?: Priority | FromTo<Priority>
    assigneeId?: FromTo<number | null>
    deviceId?: number | null
    commentId?: number
  }
  at: string
}

export interface TicketThread {
  ticket: Ticket
  comments: Comment[]
  events: TicketEvent[]
}

export interface StaffMember {
  id: number
  name: string
  role: Role
}

export interface EnrollToken {
  id: number
  token: string
  label: string
  expiresAt: string
}

export type EnrollTokenStatus = 'aktif' | 'terpakai' | 'dicabut' | 'kedaluwarsa'

/** EnrollTokenRow is a token in the admin list; the secret itself is never sent again. */
export interface EnrollTokenRow {
  id: number
  label: string
  status: EnrollTokenStatus
  createdAt: string
  expiresAt: string
  usedAt: string | null
  deviceId: number | null
  deviceAlias: string | null
}
