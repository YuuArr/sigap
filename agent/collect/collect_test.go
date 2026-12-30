package collect

import (
	"os"
	"testing"
)

func TestCollectReturnsSaneRanges(t *testing.T) {
	hb, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if hb.CPUPct < 0 || hb.CPUPct > 100 || hb.RAMPct <= 0 || hb.RAMPct > 100 {
		t.Errorf("cpu = %v, ram = %v", hb.CPUPct, hb.RAMPct)
	}
	if hb.RAMTotalMB <= 0 || hb.UptimeS <= 0 || hb.StartupCount < 0 || hb.OSVersion == "" {
		t.Errorf("heartbeat = %+v", hb)
	}
	for _, d := range hb.Disks {
		if d.UsedPct < 0 || d.UsedPct > 100 || d.TotalGB <= 0 {
			t.Errorf("disk = %+v", d)
		}
	}
	if host, _ := os.Hostname(); hb.Hostname != host {
		t.Errorf("hostname = %q, want %q", hb.Hostname, host)
	}
}
