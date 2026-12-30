// Command agent is the Meja Bantu PC agent: it enrolls a PC and reports its
// health to the server. It only makes outbound HTTPS requests.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/YuuArr/meja-bantu/agent/client"
	"github.com/YuuArr/meja-bantu/agent/collect"
	"github.com/YuuArr/meja-bantu/agent/privacy"
)

const maxNameLen = 64

// A variable because client.Version is stamped at build time.
var usage = `Agen Meja Bantu (` + client.Version + `)

Pemakaian:
  meja-bantu-agent enroll --server https://... --token TOKEN [--division NAMA] [--alias NAMA] [--privacy=false]
  meja-bantu-agent run [--privacy=false]
  meja-bantu-agent install-service [--privacy=false]
  meja-bantu-agent uninstall-service

Mode privasi aktif secara bawaan: nama komputer diganti alias dan nama pengguna
disamarkan. Di Windows, jalankan sebagai Administrator.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout)
	stop()
	os.Exit(code)
}

// run executes one command and returns the exit code.
func run(ctx context.Context, args []string, out io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return 2
	}
	var err error
	switch command, rest := args[0], args[1:]; command {
	case "enroll":
		err = enroll(ctx, rest, out)
	case "run":
		err = runAgent(ctx, rest, out)
	case "install-service":
		err = install(rest, out)
	case "uninstall-service":
		if err = parse(newFlags(command), rest); err == nil {
			err = uninstallService(out)
		}
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
	default:
		err = fmt.Errorf("perintah %q tidak dikenal", command)
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(out, usage)
		return 0
	}
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			err = fmt.Errorf("%w (jalankan sebagai Administrator)", err)
		}
		fmt.Fprintf(out, "Gagal: %v\n", err)
		return 1
	}
	return 0
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parse(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("argumen tidak valid: %w", err)
	}
	// Catches "--privacy false", which would otherwise be silently ignored.
	if flags.NArg() > 0 {
		return fmt.Errorf("argumen tidak dikenal: %q", flags.Arg(0))
	}
	return nil
}

func enroll(ctx context.Context, args []string, out io.Writer) error {
	flags := newFlags("enroll")
	server := flags.String("server", "", "")
	token := flags.String("token", "", "")
	division := flags.String("division", "", "")
	alias := flags.String("alias", "", "")
	private := flags.Bool("privacy", true, "")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *server == "" || *token == "" {
		return errors.New("--server dan --token wajib diisi")
	}
	address, err := client.ParseServerURL(*server)
	if err != nil {
		return err
	}
	name := *alias
	if name == "" {
		if name, err = defaultAlias(*private); err != nil {
			return err
		}
	}
	path, err := client.ConfigPath()
	if err != nil {
		return fmt.Errorf("cari lokasi konfigurasi: %w", err)
	}
	if err := client.PrepareConfigDir(path); err != nil {
		return fmt.Errorf("%w (di Windows, jalankan sebagai Administrator)", err)
	}

	got, err := client.New(address, "").Enroll(ctx, *token, name, *division)
	var se *client.StatusError
	if errors.As(err, &se) && se.Code == 401 {
		return errors.New("Token pendaftaran tidak valid atau kedaluwarsa")
	}
	if err != nil {
		return fmt.Errorf("pendaftaran: %w", err)
	}
	err = client.SaveConfig(path, client.Config{Server: address, DeviceID: got.DeviceID, AgentKey: got.AgentKey, Alias: name})
	if err != nil {
		return fmt.Errorf("perangkat terdaftar tetapi konfigurasi gagal disimpan: %w", err)
	}
	fmt.Fprintf(out, "Terdaftar sebagai %q (perangkat %d). Konfigurasi: %s\n", name, got.DeviceID, path)
	return nil
}

// defaultAlias is random in privacy mode, because host names often contain the
// owner's name.
func defaultAlias(private bool) (string, error) {
	if !private {
		host, err := os.Hostname()
		if err != nil {
			return "", fmt.Errorf("baca nama komputer: %w", err)
		}
		runes := []rune(host)
		return string(runes[:min(len(runes), maxNameLen)]), nil
	}
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("buat alias: %w", err)
	}
	return fmt.Sprintf("PC-%X", b), nil
}

func loadConfig() (client.Config, error) {
	path, err := client.ConfigPath()
	if err != nil {
		return client.Config{}, fmt.Errorf("cari lokasi konfigurasi: %w", err)
	}
	cfg, err := client.LoadConfig(path)
	if errors.Is(err, fs.ErrNotExist) {
		return client.Config{}, errors.New("PC ini belum terdaftar, jalankan perintah enroll dulu")
	}
	if err != nil {
		return client.Config{}, err
	}
	// The file may have been edited by hand.
	if cfg.Server, err = client.ParseServerURL(cfg.Server); err != nil {
		return client.Config{}, err
	}
	return cfg, nil
}

// privacyFlag parses the only option of run and install-service.
func privacyFlag(command string, args []string) (bool, error) {
	flags := newFlags(command)
	private := flags.Bool("privacy", true, "")
	err := parse(flags, args)
	return *private, err
}

// loop sends heartbeats until ctx ends.
func loop(ctx context.Context, cfg client.Config, private bool, logf func(string, ...any)) {
	client.New(cfg.Server, cfg.AgentKey).Loop(ctx, client.LoopOptions{
		Collect: func() (client.Heartbeat, error) {
			hb, err := collect.Collect()
			if err != nil || !private {
				return hb, err
			}
			return privacy.Scrub(hb, cfg.Alias), nil
		},
		Wait: client.Sleep,
		Logf: logf,
	})
}

func runAgent(ctx context.Context, args []string, out io.Writer) error {
	private, err := privacyFlag("run", args)
	if err != nil {
		return err
	}
	// Loading the config is part of start, so that under the service manager
	// its errors reach the event log.
	start := func(ctx context.Context, logf func(string, ...any)) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logf("Agen berjalan untuk %s (server %s, mode privasi %t).", cfg.Alias, cfg.Server, private)
		loop(ctx, cfg, private, logf)
		return nil
	}
	if handled, err := runAsService(start); handled {
		return err
	}
	return start(ctx, log.New(out, "", log.LstdFlags).Printf)
}

func install(args []string, out io.Writer) error {
	private, err := privacyFlag("install-service", args)
	if err != nil {
		return err
	}
	if _, err := loadConfig(); err != nil {
		return err
	}
	return installService(private, out)
}
