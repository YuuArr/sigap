//go:build !windows

package main

import (
	"context"
	"errors"
	"io"
)

var errWindowsOnly = errors.New("layanan hanya tersedia di Windows")

func runAsService(func(context.Context, func(string, ...any)) error) (bool, error) {
	return false, nil
}

func installService(bool, io.Writer) error { return errWindowsOnly }

func uninstallService(io.Writer) error { return errWindowsOnly }
