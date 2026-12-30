import { Link } from 'react-router'
import { isRedacted, type AnyDevice } from '../api/types'

/** DeviceName links to the device and marks a real (agent) PC as "PC asli". */
export function DeviceName({ device }: { device: AnyDevice }) {
  const real = !device.isSimulated
  return (
    <span className="device-name">
      {isRedacted(device) ? (
        <span className="table__main">{device.alias}</span>
      ) : (
        <Link className="table__main" to={`/perangkat/${device.id}`}>
          {device.alias}
        </Link>
      )}
      {real && <span className="tag">PC asli</span>}
    </span>
  )
}
