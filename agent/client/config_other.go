//go:build !windows

package client

import (
	"os"
	"path/filepath"
)

// ConfigPath is $XDG_CONFIG_HOME (or ~/.config)/meja-bantu/agent.json.
func ConfigPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "meja-bantu", "agent.json"), nil
}

func restrict(path string, dir bool) error {
	if dir {
		return os.Chmod(path, 0o700)
	}
	return os.Chmod(path, 0o600)
}
