// Package collect reads the measurements of the PC the agent runs on.
package collect

import (
	"fmt"
	"math"
	"net"
	"os"
	"strings"
	"time"

	"github.com/YuuArr/meja-bantu/agent/client"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

const (
	cpuSample = time.Second
	bytesInMB = 1 << 20
	bytesInGB = 1 << 30
	// Smaller volumes are boot or virtual ones, and "full" by design.
	minDiskBytes = bytesInGB / 2
)

// Collect takes one measurement. It blocks for about a second to sample the CPU.
func Collect() (client.Heartbeat, error) {
	cpuPct, err := cpu.Percent(cpuSample, false)
	if err != nil || len(cpuPct) == 0 {
		return client.Heartbeat{}, fmt.Errorf("read cpu: %w", err)
	}
	ram, err := mem.VirtualMemory()
	if err != nil {
		return client.Heartbeat{}, fmt.Errorf("read memory: %w", err)
	}
	info, err := host.Info()
	if err != nil {
		return client.Heartbeat{}, fmt.Errorf("read host: %w", err)
	}
	hostname, err := os.Hostname()
	if err != nil {
		return client.Heartbeat{}, fmt.Errorf("read host name: %w", err)
	}
	return client.Heartbeat{
		Hostname:     hostname,
		OSVersion:    strings.TrimSpace(info.Platform + " " + info.PlatformVersion),
		IPLocal:      localIP(),
		CPUPct:       round(cpuPct[0]),
		RAMPct:       round(ram.UsedPercent),
		RAMTotalMB:   int(ram.Total / bytesInMB),
		Disks:        disks(),
		UptimeS:      int64(info.Uptime),
		StartupCount: startupCount(),
		Services:     services(),
	}, nil
}

// disks skips drives that cannot be read, such as an empty card reader.
func disks() []client.Disk {
	partitions, err := disk.Partitions(false)
	if err != nil && len(partitions) == 0 {
		return nil
	}
	var out []client.Disk
	seen := map[string]bool{}
	for _, p := range partitions {
		// Optical discs are always "full".
		if seen[p.Mountpoint] || strings.EqualFold(p.Fstype, "cdfs") || strings.EqualFold(p.Fstype, "udf") {
			continue
		}
		seen[p.Mountpoint] = true
		usage, err := disk.Usage(p.Mountpoint)
		if err != nil || usage.Total < minDiskBytes {
			continue
		}
		out = append(out, client.Disk{
			Mount:   p.Mountpoint,
			TotalGB: round(float64(usage.Total) / bytesInGB),
			UsedPct: round(usage.UsedPercent),
		})
	}
	return out
}

// localIP is the private IPv4 address of this PC, or "" without one. Public
// addresses are never reported.
func localIP() string {
	// Connecting UDP sends nothing; it only picks the default route's address.
	// 192.0.2.1 is reserved for documentation.
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		defer conn.Close()
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && a.IP.IsPrivate() {
			return a.IP.String()
		}
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

// round keeps one decimal.
func round(v float64) float64 {
	return math.Round(v*10) / 10
}
