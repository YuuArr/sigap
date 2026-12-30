package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The release workflow stamps the tag into the binary with this linker flag.
func TestVersionCanBeSetAtBuildTime(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the agent")
	}
	out, err := exec.Command("go", "run",
		"-ldflags", "-X github.com/YuuArr/meja-bantu/agent/client.Version=agent/9.9.9",
		".", "help").CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v: %s", err, out)
	}
	if !strings.Contains(string(out), "(agent/9.9.9)") {
		t.Fatalf("usage does not show the stamped version:\n%s", out)
	}
}
