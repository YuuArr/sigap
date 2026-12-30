package privacy

import (
	"reflect"
	"testing"

	"github.com/YuuArr/meja-bantu/agent/client"
)

func TestScrubRemovesUserPaths(t *testing.T) {
	t.Setenv("USERNAME", "budi")
	t.Setenv("USER", "budi")
	in := client.Heartbeat{
		OSVersion: "Windows 11 (budi)",
		Disks: []client.Disk{
			{Mount: `C:\Users\budi\AppData\Local\vhd`},
			{Mount: `d:/users/Siti Aminah/data`},
			{Mount: "/home/budi/mnt"},
		},
		Services: map[string]string{"Spooler": `C:\Users\budi\spool.exe`},
	}

	got := Scrub(in, "PC-1")

	want := []string{`C:\Users\<user>\AppData\Local\vhd`, `d:/users/<user>/data`, "/home/<user>/mnt"}
	for i, mount := range want {
		if got.Disks[i].Mount != mount {
			t.Errorf("mount = %q, want %q", got.Disks[i].Mount, mount)
		}
	}
	if got.Services["Spooler"] != `C:\Users\<user>\spool.exe` {
		t.Errorf("service = %q", got.Services["Spooler"])
	}
	if got.OSVersion != "Windows 11 (<user>)" {
		t.Errorf("osVersion = %q", got.OSVersion)
	}
	if in.Disks[0].Mount != `C:\Users\budi\AppData\Local\vhd` || in.Services["Spooler"] != `C:\Users\budi\spool.exe` {
		t.Error("Scrub changed its input")
	}
}

func TestScrubUsesAlias(t *testing.T) {
	in := client.Heartbeat{
		Hostname:  "DESKTOP-BUDI01",
		OSVersion: "Windows 11 on desktop-budi01",
		Disks:     []client.Disk{{Mount: `\\DESKTOP-BUDI01\share`}},
		IPLocal:   "192.168.1.5",
	}

	got := Scrub(in, "Laptop Yudis")

	want := client.Heartbeat{
		Hostname:  "Laptop Yudis",
		OSVersion: "Windows 11 on Laptop Yudis",
		Disks:     []client.Disk{{Mount: `\\Laptop Yudis\share`}},
		IPLocal:   "192.168.1.5",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
