import type { AnyDevice, DeviceItem } from './api/types'
import { isRedacted } from './api/types'
import { WARN_PCT } from './components/Meter'
import { pct, timeAgo } from './format'

/** problemText explains in a few words why a device needs attention. */
export function problemText(d: AnyDevice): string {
  if (isRedacted(d)) return ''
  if (d.status === 'offline') {
    return d.lastSeenAt ? `Kabar terakhir ${timeAgo(d.lastSeenAt)}` : 'Belum pernah mengirim data'
  }
  if (d.status !== 'peringatan' || !d.metrics) return ''
  const parts: string[] = []
  if (d.metrics.ramPct >= WARN_PCT) parts.push(`RAM ${pct(d.metrics.ramPct)}`)
  if (d.metrics.diskPct >= WARN_PCT) parts.push(`Disk ${pct(d.metrics.diskPct)}`)
  return parts.length ? `${parts.join(', ')} terpakai` : 'Pemakaian tinggi'
}

/** sortByUrgency: offline first, then peringatan, then online; alias within. */
export function sortByUrgency<T extends AnyDevice>(list: T[]): T[] {
  const rank = { offline: 0, peringatan: 1, online: 2 } as const
  return [...list].sort((a, b) => rank[a.status] - rank[b.status] || a.alias.localeCompare(b.alias, 'id'))
}

export function isReal(d: AnyDevice): boolean {
  return !d.isSimulated
}

export function groupByDivision(list: AnyDevice[]): { name: string; devices: AnyDevice[] }[] {
  const groups = new Map<string, AnyDevice[]>()
  for (const d of list) {
    const key = isRedacted(d) ? 'PC asli' : (d as DeviceItem).division || 'Tanpa divisi'
    groups.set(key, [...(groups.get(key) ?? []), d])
  }
  return [...groups.entries()]
    .sort(([a], [b]) => (a === 'PC asli' ? 1 : b === 'PC asli' ? -1 : a.localeCompare(b, 'id')))
    .map(([name, devices]) => ({ name, devices }))
}
