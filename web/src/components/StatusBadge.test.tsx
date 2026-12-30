import { render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'
import { StatusBadge } from './StatusBadge'

describe('StatusBadge', () => {
  test.each([
    ['online', 'Online', 'ok'],
    ['peringatan', 'Peringatan', 'warn'],
    ['offline', 'Offline', 'bad'],
    ['baru', 'Baru', 'warn'],
    ['dikerjakan', 'Dikerjakan', 'muted'],
    ['menunggu', 'Menunggu', 'muted'],
    ['selesai', 'Selesai', 'ok'],
  ] as const)('shows %s as "%s" with the %s tone', (status, label, tone) => {
    render(<StatusBadge status={status} />)

    const badge = screen.getByText(label)
    expect(badge.closest('[data-tone]')?.getAttribute('data-tone')).toBe(tone)
  })

  test('shows the priority label for priorities', () => {
    render(<StatusBadge status="kritis" />)

    expect(screen.getByText('Kritis').closest('[data-tone]')?.getAttribute('data-tone')).toBe('bad')
  })
})
