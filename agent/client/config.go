package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Config is what enrollment leaves on the PC.
type Config struct {
	Server   string `json:"server"`
	DeviceID int64  `json:"deviceId"`
	AgentKey string `json:"agentKey"`
	// Alias stands in for the host name in everything the agent reports.
	Alias string `json:"alias"`
}

// PrepareConfigDir creates the folder of path and locks it down, so that a
// missing permission shows up before a device is enrolled.
func PrepareConfigDir(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config folder: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("check config folder: %w", err)
	}
	// A link planted here would send the agent key elsewhere.
	if !info.IsDir() {
		return fmt.Errorf("%s bukan folder biasa", dir)
	}
	if err := restrict(dir, true); err != nil {
		return fmt.Errorf("protect config folder: %w", err)
	}
	return nil
}

// SaveConfig writes cfg to path, readable by its owner only (on Windows:
// SYSTEM and Administrators).
func SaveConfig(path string, cfg Config) error {
	if err := PrepareConfigDir(path); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "agent-*.tmp")
	if err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	defer os.Remove(tmp.Name()) // Fails harmlessly after the rename.
	// Protected while still empty.
	err = restrict(tmp.Name(), false)
	if err == nil {
		_, err = tmp.Write(raw)
	}
	if err := errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}

// LoadConfig reads the file SaveConfig wrote. A missing file matches
// fs.ErrNotExist.
func LoadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	if cfg.Server == "" || cfg.AgentKey == "" {
		return Config{}, fmt.Errorf("config %s belum lengkap: %w", path, fs.ErrNotExist)
	}
	return cfg, nil
}
