import { describe, expect, test } from 'vitest'
import { formatUptime, timeAgo } from './format'

describe('format', () => {
  test('timeAgo speaks Indonesian', () => {
    const now = Date.parse('2026-12-30T10:00:00Z')
    expect(timeAgo('2026-12-30T09:59:40Z', now)).toBe('baru saja')
    expect(timeAgo('2026-12-30T09:55:00Z', now)).toBe('5 menit yang lalu')
  })

  test('formatUptime picks the two largest units', () => {
    expect(formatUptime(3 * 86_400 + 2 * 3600)).toBe('3 hari 2 jam')
    expect(formatUptime(3700)).toBe('1 jam 1 menit')
    expect(formatUptime(59)).toBe('0 menit')
  })
})
