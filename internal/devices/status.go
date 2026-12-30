package devices

import "time"

// Device statuses.
const (
	StatusOnline  = "online"
	StatusWarning = "peringatan"
	StatusOffline = "offline"
)

const (
	// OfflineAfter is how old the last heartbeat may be before the device
	// counts as offline; agents report every minute.
	OfflineAfter = 3 * time.Minute
	RAMWarnPct   = 90
	DiskWarnPct  = 90
)

// Status derives a device's status. A zero lastSeen means never seen; latest is
// the newest metrics row and may be nil.
func Status(lastSeen time.Time, latest *Metrics, now time.Time) string {
	switch {
	case lastSeen.IsZero() || now.Sub(lastSeen) > OfflineAfter:
		return StatusOffline
	case latest != nil && (latest.RAMPct >= RAMWarnPct || MaxDiskPct(latest.Disks) >= DiskWarnPct):
		return StatusWarning
	default:
		return StatusOnline
	}
}
