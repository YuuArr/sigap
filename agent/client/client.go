// Package client is the agent's side of the agent API. It deliberately repeats
// the server's JSON shapes so that the agent binary links no server code.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Version is sent as the User-Agent. Release builds set it from the tag with
// -ldflags "-X github.com/YuuArr/meja-bantu/agent/client.Version=agent/1.2.3".
var Version = "agent/0.1.0"

const (
	// Interval is how often a heartbeat is sent.
	Interval   = time.Minute
	maxBackoff = 5 * time.Minute

	// The server refuses heartbeats beyond these (internal/devices).
	maxTextLen  = 200
	maxDisks    = 32
	maxServices = 64

	requestTimeout   = 30 * time.Second
	maxResponseBytes = 4 << 10
)

// Disk is one drive.
type Disk struct {
	Mount   string  `json:"mount"`
	TotalGB float64 `json:"totalGb"`
	UsedPct float64 `json:"usedPct"`
}

// Heartbeat is what the agent reports every minute.
type Heartbeat struct {
	// Hostname is used for privacy scrubbing only and is never sent.
	Hostname     string            `json:"-"`
	OSVersion    string            `json:"osVersion"`
	IPLocal      string            `json:"ipLocal"`
	CPUPct       float64           `json:"cpuPct"`
	RAMPct       float64           `json:"ramPct"`
	RAMTotalMB   int               `json:"ramTotalMb"`
	Disks        []Disk            `json:"disks"`
	UptimeS      int64             `json:"uptimeS"`
	StartupCount int               `json:"startupCount"`
	Services     map[string]string `json:"services"`
}

// Enrollment is the identity the server gives a new device.
type Enrollment struct {
	DeviceID int64  `json:"deviceId"`
	AgentKey string `json:"agentKey"`
}

// StatusError is an answer from the server other than the expected one.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("server menjawab %d: %s", e.Code, e.Message)
}

// Client talks to one server.
type Client struct {
	server string
	key    string
	http   *http.Client
}

// New returns a client; key may be empty for enrollment. server should come
// from ParseServerURL.
func New(server, key string) *Client {
	return &Client{server: server, key: key, http: &http.Client{
		Timeout: requestTimeout,
		// A redirect could send the key or token somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ParseServerURL checks a server address and returns it without a trailing
// slash. Plain http is allowed for local testing only.
func ParseServerURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("alamat server tidak valid, contoh: https://meja.example.com")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("alamat server harus diawali https:// (http:// hanya untuk localhost)")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// Enroll registers this PC with an enrollment token.
func (c *Client) Enroll(ctx context.Context, token, alias, division string) (Enrollment, error) {
	var out Enrollment
	body := map[string]string{"token": token, "hostnameAlias": alias, "division": division}
	if err := c.post(ctx, "/agent/enroll", body, http.StatusCreated, &out); err != nil {
		return Enrollment{}, err
	}
	if out.AgentKey == "" {
		return Enrollment{}, errors.New("jawaban server tidak berisi kunci agen")
	}
	return out, nil
}

// SendHeartbeat sends one heartbeat, cut down to what the server accepts.
func (c *Client) SendHeartbeat(ctx context.Context, hb Heartbeat) error {
	return c.post(ctx, "/agent/heartbeat", clamp(hb), http.StatusNoContent, nil)
}

func (c *Client) post(ctx context.Context, path string, body any, want int, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", Version)
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data := io.LimitReader(res.Body, maxResponseBytes)
	if res.StatusCode != want {
		var e struct {
			Error string `json:"error"`
		}
		// The message is optional: a proxy may answer with HTML.
		if json.NewDecoder(data).Decode(&e) != nil || e.Error == "" {
			e.Error = http.StatusText(res.StatusCode)
		}
		return &StatusError{Code: res.StatusCode, Message: e.Error}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(data).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// LoopOptions are what Loop needs from its caller.
type LoopOptions struct {
	Collect func() (Heartbeat, error)
	// Wait pauses for d and reports whether to go on.
	Wait func(ctx context.Context, d time.Duration) bool
	Logf func(format string, args ...any)
}

// Sleep is the Wait used outside tests.
func Sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Loop sends heartbeats until Wait returns false.
func (c *Client) Loop(ctx context.Context, opts LoopOptions) {
	failures, connected := 0, false
	for ctx.Err() == nil {
		delay := Interval
		hb, err := opts.Collect()
		if err != nil {
			opts.Logf("Gagal membaca data PC: %v", err)
		} else if err = c.SendHeartbeat(ctx, hb); err == nil {
			if !connected {
				opts.Logf("Terhubung ke server, mengirim data tiap %v.", Interval)
			}
			failures, connected = 0, true
		} else if ctx.Err() == nil {
			connected = false
			delay, failures = afterError(err, failures, opts.Logf)
		}
		if !opts.Wait(ctx, delay) {
			return
		}
	}
}

// afterError logs a failed heartbeat and picks the pause before the next one.
func afterError(err error, failures int, logf func(string, ...any)) (time.Duration, int) {
	var se *StatusError
	code := 0
	if errors.As(err, &se) {
		code = se.Code
	}
	switch code {
	case http.StatusUnauthorized:
		logf("Agen tidak dikenali server, daftar ulang dengan perintah enroll")
		return maxBackoff, 0
	case http.StatusBadRequest:
		logf("Data ditolak server: %s", se.Message)
		return Interval, 0
	}
	failures++
	delay := Interval
	if code == http.StatusTooManyRequests {
		delay = 2 * Interval
	}
	for i := 1; i < failures && delay < maxBackoff; i++ {
		delay *= 2
	}
	delay = min(delay, maxBackoff)
	logf("Gagal mengirim data, coba lagi dalam %v: %v", delay, err)
	return delay, failures
}

// clamp returns a copy of hb within the server's limits.
func clamp(hb Heartbeat) Heartbeat {
	out := hb
	out.OSVersion, out.IPLocal = clampText(hb.OSVersion), clampText(hb.IPLocal)
	out.CPUPct, out.RAMPct = clampPct(hb.CPUPct), clampPct(hb.RAMPct)
	out.RAMTotalMB = min(max(hb.RAMTotalMB, 0), math.MaxInt32)
	out.UptimeS = max(hb.UptimeS, 0)
	out.StartupCount = min(max(hb.StartupCount, 0), math.MaxInt32)

	out.Disks = make([]Disk, 0, min(len(hb.Disks), maxDisks))
	for _, d := range hb.Disks[:min(len(hb.Disks), maxDisks)] {
		total := d.TotalGB
		if !(total >= 0 && total <= math.MaxFloat64) {
			total = 0
		}
		out.Disks = append(out.Disks, Disk{Mount: clampText(d.Mount), TotalGB: total, UsedPct: clampPct(d.UsedPct)})
	}

	names := slices.Sorted(maps.Keys(hb.Services))
	out.Services = make(map[string]string, min(len(names), maxServices))
	for _, name := range names[:min(len(names), maxServices)] {
		out.Services[clampText(name)] = clampText(hb.Services[name])
	}
	return out
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return min(max(v, 0), 100)
}

// clampText makes s valid UTF-8 without NUL, at most maxTextLen bytes.
func clampText(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if len(s) <= maxTextLen {
		return s
	}
	end := maxTextLen
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
