package devices

import (
	"time"

	"github.com/YuuArr/meja-bantu/internal/realtime"
)

// Ref is what an update needs to know about a device.
type Ref struct {
	ID          int64
	Alias       string
	IsSimulated bool
	OwnerID     *int64
}

// Update is the data of a device.updated event.
type Update struct {
	ID          int64   `json:"id"`
	Alias       string  `json:"alias"`
	Status      string  `json:"status"`
	IsSimulated bool    `json:"isSimulated"`
	Metrics     Summary `json:"metrics"`
}

// Summary is the part of a measurement that lists and dashboards show.
type Summary struct {
	At      time.Time `json:"at"`
	CPUPct  float64   `json:"cpuPct"`
	RAMPct  float64   `json:"ramPct"`
	DiskPct float64   `json:"diskPct"`
}

// UpdatedEvent announces a recorded heartbeat to the staff and the device's
// owner. Real devices never reach demo sessions, and simulated ones reach only
// them. Call it after RecordHeartbeat has returned.
func UpdatedEvent(d Ref, status string, hb Heartbeat, at time.Time) realtime.Event {
	var owner int64
	if d.OwnerID != nil {
		owner = *d.OwnerID
	}
	return realtime.Event{
		Type: "device.updated",
		Data: Update{ID: d.ID, Alias: d.Alias, Status: status, IsSimulated: d.IsSimulated,
			Metrics: Summary{At: at, CPUPct: hb.CPUPct, RAMPct: hb.RAMPct, DiskPct: MaxDiskPct(hb.Disks)}},
		Audience: realtime.Audience{
			Roles:       []string{"teknisi", "admin"},
			UserID:      owner,
			ExcludeDemo: !d.IsSimulated,
			DemoOnly:    d.IsSimulated,
		},
	}
}
