import { useId, useState, type PointerEvent } from 'react'
import type { MetricPoint } from '../api/types'
import { formatClock, pct } from '../format'

const WINDOW_MS = 24 * 60 * 60 * 1000
// History comes in 5-minute buckets; a longer hole means no data, so the line breaks.
const GAP_MS = 12 * 60 * 1000
const W = 600
const H = 100
const TICK_LABELS = ['24 jam lalu', '18 jam', '12 jam', '6 jam', 'sekarang']

type Key = 'cpuPct' | 'ramPct' | 'diskPct'

interface Props {
  title: string
  points: MetricPoint[]
  field: Key
  /** Draw the warning line (RAM and disk). */
  threshold?: number
  now?: number
}

function toX(at: number, start: number): number {
  return ((at - start) / WINDOW_MS) * W
}

function toY(v: number): number {
  return H - (Math.max(0, Math.min(100, v)) / 100) * H
}

/** isolated lists points with no neighbour inside GAP_MS: a line cannot show them. */
function isolated(points: MetricPoint[]): MetricPoint[] {
  const at = points.map((p) => Date.parse(p.at))
  return points.filter((_, i) => {
    const prev = i > 0 ? at[i]! - at[i - 1]! : Infinity
    const next = i < at.length - 1 ? at[i + 1]! - at[i]! : Infinity
    return prev > GAP_MS && next > GAP_MS
  })
}

function linePath(points: MetricPoint[], field: Key, start: number): string {
  let d = ''
  let prev = -Infinity
  for (const p of points) {
    const at = Date.parse(p.at)
    const cmd = at - prev > GAP_MS ? 'M' : 'L'
    d += `${cmd}${toX(at, start).toFixed(1)},${toY(p[field]).toFixed(1)}`
    prev = at
  }
  return d
}

/** MetricChart is a 24-hour line of one metric, 0-100%, with a hover readout. */
export function MetricChart({ title, points, field, threshold, now = Date.now() }: Props) {
  const id = useId()
  const [hover, setHover] = useState<MetricPoint | null>(null)
  const start = now - WINDOW_MS
  const visible = points.filter((p) => Date.parse(p.at) >= start)
  const values = visible.map((p) => p[field])
  const avg = values.length ? values.reduce((a, b) => a + b, 0) / values.length : 0
  const peak = visible.reduce<MetricPoint | null>((m, p) => (!m || p[field] > m[field] ? p : m), null)
  const summary = peak
    ? `Rata-rata ${pct(avg)}, puncak ${pct(peak[field])} pukul ${formatClock(peak.at)}`
    : 'Belum ada data 24 jam terakhir'

  const onMove = (e: PointerEvent<HTMLDivElement>) => {
    if (!visible.length) return
    const box = e.currentTarget.getBoundingClientRect()
    const at = start + ((e.clientX - box.left) / box.width) * WINDOW_MS
    let best = visible[0]!
    for (const p of visible) {
      if (Math.abs(Date.parse(p.at) - at) < Math.abs(Date.parse(best.at) - at)) best = p
    }
    setHover(best)
  }

  const last = visible.at(-1)
  return (
    <figure className="chart" aria-labelledby={`${id}-t`}>
      <figcaption className="chart__head">
        <span id={`${id}-t`} className="chart__title">
          {title}
        </span>
        <span className="chart__now">{hover ? `${pct(hover[field])} pukul ${formatClock(hover.at)}` : last ? `${pct(last[field])} sekarang` : ''}</span>
      </figcaption>
      <div className="chart__plot">
        <div className="chart__y" aria-hidden="true">
          <span>100%</span>
          <span>50%</span>
          <span>0%</span>
        </div>
        <div className="chart__area" onPointerMove={onMove} onPointerLeave={() => setHover(null)}>
          <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={`${title}: ${summary}`}>
            {[0, 50, 100].map((v) => (
              <line key={v} className="chart__grid" x1={0} x2={W} y1={toY(v)} y2={toY(v)} />
            ))}
            {threshold !== undefined && (
              <line className="chart__threshold" x1={0} x2={W} y1={toY(threshold)} y2={toY(threshold)} />
            )}
            <path className="chart__line" d={linePath(visible, field, start)} />
            {hover && (
              <line
                className="chart__cursor"
                x1={toX(Date.parse(hover.at), start)}
                x2={toX(Date.parse(hover.at), start)}
                y1={0}
                y2={H}
              />
            )}
          </svg>
          {isolated(visible).map((p) => (
            <span
              key={p.at}
              className="chart__dot"
              style={{ left: `${(toX(Date.parse(p.at), start) / W) * 100}%`, top: `${(toY(p[field]) / H) * 100}%` }}
            />
          ))}
        </div>
      </div>
      <div className="chart__x" aria-hidden="true">
        {TICK_LABELS.map((label) => (
          <span key={label}>{label}</span>
        ))}
      </div>
      <p className="chart__summary">{summary}</p>
    </figure>
  )
}
