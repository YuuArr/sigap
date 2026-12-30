package devices_test

import (
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/devices"
)

var now = time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)

func TestStatusOfflineAfter3Min(t *testing.T) {
	warn := &devices.Metrics{RAMPct: 99}
	tests := []struct {
		name     string
		lastSeen time.Time
		latest   *devices.Metrics
		want     string
	}{
		{"never seen", time.Time{}, nil, "offline"},
		{"just now, no metrics", now, nil, "online"},
		{"exactly 3 minutes", now.Add(-3 * time.Minute), nil, "online"},
		{"over 3 minutes", now.Add(-3*time.Minute - time.Second), nil, "offline"},
		{"offline beats warning", now.Add(-time.Hour), warn, "offline"},
	}
	for _, tt := range tests {
		if got := devices.Status(tt.lastSeen, tt.latest, now); got != tt.want {
			t.Errorf("%s: status = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestStatusWarningRAM90(t *testing.T) {
	for pct, want := range map[float64]string{89.9: "online", 90: "peringatan", 100: "peringatan"} {
		if got := devices.Status(now, &devices.Metrics{RAMPct: pct}, now); got != want {
			t.Errorf("ram %v: status = %q, want %q", pct, got, want)
		}
	}
}

func TestStatusWarningDisk90(t *testing.T) {
	for pct, want := range map[float64]string{89.9: "online", 90: "peringatan"} {
		m := &devices.Metrics{Disks: []devices.Disk{{Mount: "C:", UsedPct: 10}, {Mount: "D:", UsedPct: pct}}}
		if got := devices.Status(now, m, now); got != want {
			t.Errorf("disk %v: status = %q, want %q", pct, got, want)
		}
	}
}
