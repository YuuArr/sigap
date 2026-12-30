import { describe, expect, test } from 'vitest'
import type { DeviceItem, RedactedDevice } from './api/types'
import { groupByDivision, problemText, sortByUrgency } from './devices'

function device(over: Partial<DeviceItem>): DeviceItem {
  return {
    id: 1,
    alias: 'PC-KEU-01',
    status: 'online',
    isSimulated: true,
    division: 'Keuangan',
    hostnameAlias: 'SN-KEU-01',
    ownerName: null,
    osVersion: 'Windows 11',
    ipLocal: '192.168.10.21',
    lastSeenAt: new Date().toISOString(),
    metrics: { at: new Date().toISOString(), cpuPct: 10, ramPct: 50, diskPct: 50 },
    openTickets: 0,
    ...over,
  }
}

const real: RedactedDevice = { id: 99, alias: 'Laptop pemilik', status: 'online', isSimulated: false }

describe('devices', () => {
  test('problemText names the full resource', () => {
    const d = device({ status: 'peringatan', metrics: { at: '', cpuPct: 5, ramPct: 94, diskPct: 91 } })
    expect(problemText(d)).toBe('RAM 94%, Disk 91% terpakai')
    expect(problemText(device({}))).toBe('')
    expect(problemText(device({ status: 'offline', lastSeenAt: null }))).toBe('Belum pernah mengirim data')
    expect(problemText(real)).toBe('')
  })

  test('sortByUrgency puts offline first', () => {
    const list = [device({ id: 1, alias: 'B' }), device({ id: 2, alias: 'C', status: 'offline' }), device({ id: 3, alias: 'A', status: 'peringatan' })]
    expect(sortByUrgency(list).map((d) => d.alias)).toEqual(['C', 'A', 'B'])
  })

  test('groupByDivision keeps real PCs last under "PC asli"', () => {
    const groups = groupByDivision([real, device({ division: 'SDM' }), device({ division: 'Keuangan' })])
    expect(groups.map((g) => g.name)).toEqual(['Keuangan', 'SDM', 'PC asli'])
  })
})
