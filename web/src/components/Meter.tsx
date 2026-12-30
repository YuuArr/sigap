import { pct } from '../format'
import type { Tone } from './StatusBadge'

// Same thresholds as the server's warning status (devices.RAMWarnPct, DiskWarnPct).
export const WARN_PCT = 90
const NOTICE_PCT = 75

export function usageTone(value: number): Tone {
  if (value >= WARN_PCT) return 'bad'
  if (value >= NOTICE_PCT) return 'warn'
  return 'muted'
}

export function Meter({ value, label }: { value: number; label: string }) {
  const clamped = Math.max(0, Math.min(100, value))
  return (
    <div className="meter" data-tone={usageTone(value)}>
      <div
        className="meter__track"
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(clamped)}
      >
        <div className="meter__fill" style={{ width: `${clamped}%` }} />
      </div>
      <span className="meter__value">{pct(value)}</span>
    </div>
  )
}
