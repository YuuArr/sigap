import { render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'
import { MetricChart } from './MetricChart'

const now = Date.parse('2026-12-30T10:00:00Z')
const at = (minutesAgo: number) => new Date(now - minutesAgo * 60_000).toISOString()

describe('MetricChart', () => {
  test('summarises average and peak', () => {
    const points = [
      { at: at(20), cpuPct: 10, ramPct: 0, diskPct: 0 },
      { at: at(15), cpuPct: 50, ramPct: 0, diskPct: 0 },
      { at: at(10), cpuPct: 30, ramPct: 0, diskPct: 0 },
    ]
    render(<MetricChart title="CPU" field="cpuPct" points={points} now={now} />)

    expect(screen.getByText(/Rata-rata 30%, puncak 50%/)).toBeTruthy()
    expect(screen.getByText('30% sekarang')).toBeTruthy()
  })

  test('says so when there is no data', () => {
    render(<MetricChart title="RAM" field="ramPct" points={[]} now={now} />)

    expect(screen.getByText('Belum ada data 24 jam terakhir')).toBeTruthy()
  })

  test('breaks the line across gaps', () => {
    const points = [
      { at: at(120), cpuPct: 10, ramPct: 0, diskPct: 0 },
      { at: at(115), cpuPct: 10, ramPct: 0, diskPct: 0 },
      { at: at(30), cpuPct: 10, ramPct: 0, diskPct: 0 },
    ]
    const { container } = render(<MetricChart title="CPU" field="cpuPct" points={points} now={now} />)

    const d = container.querySelector('.chart__line')?.getAttribute('d') ?? ''
    expect(d.match(/M/g)).toHaveLength(2)
  })
})
