package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName = "MejaBantuAgent"
	displayName = "Meja Bantu Agent"

	eventID       = 1
	restartDelay  = time.Minute
	recoveryReset = 24 * 60 * 60 // seconds
	stopTimeout   = 20 * time.Second
)

type service struct {
	start func(context.Context, func(string, ...any)) error
	logf  func(string, ...any)
}

// runAsService runs start under the service manager, logging to the Windows
// event log. It reports false when the program was started from a console.
func runAsService(start func(context.Context, func(string, ...any)) error) (bool, error) {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return true, fmt.Errorf("periksa mode layanan: %w", err)
	}
	if !isService {
		return false, nil
	}
	logf := func(string, ...any) {}
	if events, err := eventlog.Open(serviceName); err == nil {
		defer events.Close()
		logf = func(format string, args ...any) {
			// Nowhere else to report a failing log.
			_ = events.Info(eventID, fmt.Sprintf(format, args...))
		}
	}
	return true, svc.Run(serviceName, &service{start: start, logf: logf})
}

// Execute implements svc.Handler.
func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.start(ctx, s.logf) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case err := <-done:
			if err != nil {
				s.logf("Agen berhenti: %v", err)
				return true, 1
			}
			return false, 0
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			}
		}
	}
}

// installService copies the program to %ProgramFiles%\MejaBantu, then
// registers and starts the service from there. It runs as LocalSystem, so the
// program must sit in a folder ordinary users cannot write to.
func installService(private bool, out io.Writer) error {
	running, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cari lokasi program: %w", err)
	}
	exe, copyNeeded, err := installTarget(running, os.Getenv("ProgramFiles"))
	if err != nil {
		return err
	}
	if copyNeeded {
		if err := copyProgram(running, exe); err != nil {
			return err
		}
		fmt.Fprintf(out, "Program disalin ke %s.\n", exe)
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("buka pengelola layanan: %w", err)
	}
	defer manager.Disconnect()

	s, err := manager.CreateService(serviceName, exe, mgr.Config{
		DisplayName: displayName,
		Description: "Melaporkan kondisi PC ini ke server Meja Bantu.",
		StartType:   mgr.StartAutomatic,
	}, "run", "--privacy="+strconv.FormatBool(private))
	if err != nil {
		return fmt.Errorf("pasang layanan: %w", err)
	}
	defer s.Close()

	// The source may be left over from an earlier install.
	if err := eventlog.InstallAsEventCreate(serviceName, eventlog.Error|eventlog.Warning|eventlog.Info); err != nil {
		fmt.Fprintf(out, "Peringatan: log peristiwa tidak didaftarkan: %v\n", err)
	}
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: restartDelay}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, recoveryReset); err != nil {
		fmt.Fprintf(out, "Peringatan: mulai ulang otomatis tidak diatur: %v\n", err)
	}
	if err := s.Start(); err != nil {
		return fmt.Errorf("layanan terpasang tetapi gagal dimulai: %w", err)
	}
	fmt.Fprintf(out, "Layanan %q terpasang dan berjalan dari %s. File unduhan boleh dihapus.\n", displayName, exe)
	return nil
}

func uninstallService(out io.Writer) error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("buka pengelola layanan: %w", err)
	}
	defer manager.Disconnect()

	s, err := manager.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("layanan tidak ditemukan: %w", err)
	}
	defer s.Close()

	stopErr := stopService(s)
	if err := s.Delete(); err != nil {
		return fmt.Errorf("hapus layanan: %w", errors.Join(err, stopErr))
	}
	if err := eventlog.Remove(serviceName); err != nil {
		fmt.Fprintf(out, "Peringatan: sumber log peristiwa tidak dihapus: %v\n", err)
	}
	fmt.Fprintf(out, "Layanan %q dihapus. Program di Program Files\\%s dan konfigurasi di ProgramData dibiarkan.\n", displayName, installDir)
	return nil
}

// stopService waits for the process to end, so its file can be replaced.
func stopService(s *mgr.Service) error {
	status, err := s.Control(svc.Stop)
	deadline := time.Now().Add(stopTimeout)
	for err == nil && status.State != svc.Stopped && time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		status, err = s.Query()
	}
	return err
}
