package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	installDir = "MejaBantu"
	installExe = "meja-bantu-agent.exe"
)

// installTarget is where install-service puts the program: under
// %ProgramFiles%, which ordinary users cannot write to, because the service
// runs it as LocalSystem. copyNeeded is false when exe already is that file.
// Paths are Windows paths; the function is pure so that it is tested anywhere.
func installTarget(exe, programFiles string) (target string, copyNeeded bool, err error) {
	if programFiles == "" {
		return "", false, errors.New("variabel ProgramFiles kosong")
	}
	target = strings.TrimRight(programFiles, `\/`) + `\` + installDir + `\` + installExe
	normalize := func(p string) string { return strings.ReplaceAll(p, "/", `\`) }
	return target, !strings.EqualFold(normalize(exe), target), nil
}

// copyProgram copies src to dst, creating dst's folder and replacing an older
// copy.
func copyProgram(src, dst string) (err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("buat folder program: %w", err)
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("buka program: %w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("salin program ke %s (hapus dulu layanan lama dengan uninstall-service): %w", dst, err)
	}
	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("salin program: %w", cerr)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("salin program: %w", err)
	}
	return nil
}
