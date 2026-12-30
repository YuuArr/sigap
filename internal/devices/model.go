// Package devices stores the monitored PCs and their measurements.
package devices

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Limits on what one heartbeat may carry. Agents are trusted with their own
// numbers only, not with how much of the free database they fill.
const (
	maxTextLen  = 200
	maxDisks    = 32
	maxServices = 64
)

var (
	// ErrInvalid marks a heartbeat that was refused; nothing was stored.
	ErrInvalid = errors.New("invalid heartbeat")
	// ErrNotFound means there is no device with that ID.
	ErrNotFound = errors.New("device not found")
)

// Disk is one drive.
type Disk struct {
	Mount   string  `json:"mount"`
	TotalGB float64 `json:"totalGb"`
	UsedPct float64 `json:"usedPct"`
}

// Heartbeat is what an agent reports every minute.
type Heartbeat struct {
	OSVersion    string            `json:"osVersion"`
	IPLocal      string            `json:"ipLocal"`
	CPUPct       float64           `json:"cpuPct"`
	RAMPct       float64           `json:"ramPct"`
	RAMTotalMB   int               `json:"ramTotalMb"`
	Disks        []Disk            `json:"disks"`
	UptimeS      int64             `json:"uptimeS"`
	StartupCount int               `json:"startupCount"`
	Services     map[string]string `json:"services"`
}

// Metrics is one device_metrics row.
type Metrics struct {
	At           time.Time         `json:"at"`
	CPUPct       float64           `json:"cpuPct"`
	RAMPct       float64           `json:"ramPct"`
	RAMTotalMB   int               `json:"ramTotalMb"`
	Disks        []Disk            `json:"disks"`
	UptimeS      int64             `json:"uptimeS"`
	StartupCount int               `json:"startupCount"`
	Services     map[string]string `json:"services"`
}

// MaxDiskPct is the usage of the fullest drive, or 0 without drives.
func MaxDiskPct(disks []Disk) float64 {
	var highest float64
	for _, d := range disks {
		highest = max(highest, d.UsedPct)
	}
	return highest
}

// Validate reports the first thing wrong with hb, wrapping ErrInvalid.
func (hb Heartbeat) Validate() error {
	// Written so that NaN fails too.
	pct := func(v float64) bool { return v >= 0 && v <= 100 }
	// PostgreSQL stores no NUL.
	text := func(s string) bool { return len(s) <= maxTextLen && !strings.ContainsRune(s, 0) }
	invalid := func(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

	switch {
	case !pct(hb.CPUPct):
		return invalid("cpuPct")
	case !pct(hb.RAMPct):
		return invalid("ramPct")
	case hb.RAMTotalMB < 0 || hb.RAMTotalMB > math.MaxInt32:
		return invalid("ramTotalMb")
	case hb.UptimeS < 0:
		return invalid("uptimeS")
	case hb.StartupCount < 0 || hb.StartupCount > math.MaxInt32:
		return invalid("startupCount")
	case !text(hb.OSVersion):
		return invalid("osVersion")
	case !text(hb.IPLocal):
		return invalid("ipLocal")
	case len(hb.Disks) > maxDisks:
		return invalid("disks")
	case len(hb.Services) > maxServices:
		return invalid("services")
	}
	for _, d := range hb.Disks {
		if !text(d.Mount) || !pct(d.UsedPct) || !(d.TotalGB >= 0 && d.TotalGB <= math.MaxFloat64) {
			return invalid("disks")
		}
	}
	for name, state := range hb.Services {
		if !text(name) || !text(state) {
			return invalid("services")
		}
	}
	return nil
}
