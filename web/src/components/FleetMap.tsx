import { Link } from 'react-router'
import { isRedacted, type AnyDevice } from '../api/types'
import { groupByDivision, problemText } from '../devices'
import { badgeLabel } from './StatusBadge'

/**
 * FleetMap draws every PC as one tile, grouped by division, so a technician
 * sees at a glance where the problems are. Each tile is a link with a full
 * text label; colour is backed by a shape (warn: diamond notch, offline: cross).
 */
export function FleetMap({ devices }: { devices: AnyDevice[] }) {
  return (
    <div className="fleet">
      {groupByDivision(devices).map((g) => (
        <div key={g.name} className="fleet__group">
          <h3 className="fleet__name">
            {g.name}
            <span className="fleet__count">{g.devices.length}</span>
          </h3>
          <ul className="fleet__tiles">
            {g.devices.map((d) => {
              const label = `${d.alias}: ${badgeLabel(d.status)}${problemText(d) ? `, ${problemText(d)}` : ''}`
              return (
                <li key={d.id}>
                  {isRedacted(d) ? (
                    <span className="fleet__tile" data-status={d.status} title={label} aria-label={label} role="img" />
                  ) : (
                    <Link
                      to={`/perangkat/${d.id}`}
                      className="fleet__tile"
                      data-status={d.status}
                      title={label}
                      aria-label={label}
                    />
                  )}
                </li>
              )
            })}
          </ul>
        </div>
      ))}
    </div>
  )
}
