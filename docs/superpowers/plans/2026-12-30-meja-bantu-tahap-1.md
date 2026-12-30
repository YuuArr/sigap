# Meja Bantu Tahap 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship Meja Bantu stage 1 live: login with roles, full tickets, Windows agent (enroll + heartbeat), real-time PC dashboard, demo company simulator, CI/CD and keep-alive.

**Architecture:** One Go program serves the REST API, a WebSocket hub, the embedded React dashboard and the demo simulator, backed by PostgreSQL. The Windows agent only makes outbound HTTPS calls (enroll, heartbeat every 60 s). Simulated PCs use the same agent API as the real agent.

**Tech Stack:** Go 1.23+, chi, pgx/v5, goose, argon2id (`golang.org/x/crypto/argon2`), `github.com/coder/websocket`, gopsutil/v4; React + Vite + TypeScript, Vitest, Playwright; Docker, Render (free), Neon PostgreSQL (free), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-30-meja-bantu-design.md`

## Global Constraints

- Cost Rp0, no service that requires a card. Hosting: Render free web service + Neon free PostgreSQL.
- Go module path: `github.com/YuuArr/meja-bantu`. Repo name `meja-bantu`, created by the owner.
- UI text in Bahasa Indonesia. README in English; Indonesian guide in `docs/`.
- Roles exactly: `karyawan`, `teknisi`, `admin`.
- Ticket statuses exactly: `baru`, `dikerjakan`, `menunggu`, `selesai`. Priorities: `rendah`, `sedang`, `tinggi`, `kritis`.
- Heartbeat interval 60 s. Device is `offline` when last heartbeat is older than 3 minutes. `peringatan` when RAM used ≥ 90% or any drive used ≥ 90% (builder's call, spec leaves thresholds open; make them constants).
- `device_metrics` rows older than 7 days are deleted.
- Demo company "PT Sinar Nusantara": 40 simulated PCs in 4 divisions (Keuangan, Pemasaran, Operasional, SDM). Demo data resets nightly.
- Demo accounts (`is_demo = true`) never see details of, or act on, non-simulated devices.
- Agent privacy mode on by default: Windows user names and personal paths are stripped, hostname replaced with an alias.
- Passwords: argon2id. Session cookie `HttpOnly`, `Secure`, `SameSite=Lax`; CSRF token on every state-changing request. Rate limit on login and agent endpoints.
- Secrets only in Render env vars / GitHub Secrets. Never in the repo.
- Keep-alive: GitHub Actions hits `/livez` (no database access) every 10 minutes; `/healthz` keeps its database check for diagnosis.
- Commits: Conventional Commits, Indonesian description, ending with the session trailer line. No model names in commits or files.

## Review Focus

1. A demo account calls the API directly with a real device's ID (`GET /api/devices/{id}`, metrics, tickets linked to it) → it gets only the summary fields, never details. Test in Task 6.
2. A `karyawan` opens another employee's ticket by guessing its ID → 404 (not 403, so IDs are not confirmed). Test in Task 4.
3. Neon drops idle connections or Render wakes from sleep → the first request after waking still succeeds; `/healthz` reports DB state. Test in Task 1 (pool reconnect) and Task 9 (healthz).
4. An agent sends a malformed or oversized heartbeat (bad JSON, > 64 KB, negative numbers) → 400, nothing stored, other agents unaffected. Test in Task 5.
5. The nightly demo reset runs → simulated PCs, demo users and demo tickets are rebuilt, while the real device, real users and the audit log are untouched. Test in Task 7.

---

## File Structure

```
cmd/server/main.go            wiring: config, DB, router, hub, simulator, jobs
cmd/agent/main.go             agent CLI (enroll, run)
internal/config/config.go     env config
internal/db/db.go             pgx pool + goose migrations (embedded)
internal/db/migrations/*.sql
internal/testutil/pg.go       per-test schema on TEST_DATABASE_URL
internal/auth/                password.go, session.go, csrf.go, middleware.go, ratelimit.go, handler.go
internal/audit/audit.go
internal/tickets/             model.go, store.go, handler.go
internal/devices/             model.go, store.go, status.go, handler.go
internal/agentapi/handler.go  enroll + heartbeat endpoints
internal/realtime/hub.go
internal/demo/                seed.go, simulator.go, reset.go
internal/httpapi/router.go    routes + static embed
agent/collect/                collect.go, collect_windows.go, collect_other.go
agent/privacy/privacy.go
agent/client/client.go
web/                          Vite React app; web/embed.go embeds web/dist
Dockerfile, render.yaml
.github/workflows/ci.yml, keepalive.yml, release-agent.yml
README.md, docs/panduan.md, docs/arsitektur.md
```

---

### Task 1: Project skeleton, config, DB and migrations

**Files:**
- Create: `go.mod`, `cmd/server/main.go`, `internal/config/config.go`, `internal/db/db.go`, `internal/db/migrations/0001_init.sql`, `internal/testutil/pg.go`
- Test: `internal/db/db_test.go`, `internal/config/config_test.go`

**Interfaces:**
- Produces:
  - `config.Load() (config.Config, error)` with fields `Port string`, `DatabaseURL string`, `SessionKey []byte`, `BaseURL string`, `DemoEnabled bool`, `CookieSecure bool`. Missing `DATABASE_URL` or `SESSION_KEY` (< 32 bytes) → error.
  - `db.Open(ctx, url string) (*pgxpool.Pool, error)` runs embedded migrations.
  - `testutil.NewDB(t *testing.T) *pgxpool.Pool` creates a throwaway schema on `TEST_DATABASE_URL`, skips the test when unset.
- Schema (`0001_init.sql`): `users(id, email unique, name, password_hash, role, division, is_demo bool, created_at)`, `sessions(token_hash pk, user_id, csrf_token, expires_at)`, `enroll_tokens(id, token_hash, label, expires_at, revoked bool, created_by)`, `devices(id, alias, hostname_alias, division, owner_user_id null, agent_key_hash, is_simulated bool, os_version, ip_local, last_seen_at, created_at)`, `device_metrics(id, device_id, at, cpu_pct, ram_pct, ram_total_mb, disks jsonb, uptime_s, startup_count, services jsonb)`, `tickets(id, number serial, title, body, status, priority, category, requester_id, assignee_id null, device_id null, is_demo bool, created_at, updated_at, closed_at null)`, `ticket_comments(id, ticket_id, author_id, body, created_at)`, `ticket_events(id, ticket_id, actor_id, kind, data jsonb, at)`, `audit_log(id, actor_id null, action, target, data jsonb, at)`. CHECK constraints on role, status, priority.

- [ ] **Step 1:** Write `TestLoadRequiresDatabaseURL`, `TestLoadRejectsShortSessionKey` and `TestOpenRunsMigrations` (after `Open`, table `tickets` exists; `Open` twice is idempotent).
- [ ] **Step 2:** Run `go test ./internal/...`. Expected: FAIL (packages missing).
- [ ] **Step 3:** Implement config, `db.Open` (pool `MaxConnLifetime` 30 min, `HealthCheckPeriod` 30 s so Neon idle drops recover), migrations, testutil, and `main.go` serving `GET /healthz` → `200 {"ok":true,"db":"up"}` or `503 {"ok":false,"db":"down"}`.
- [ ] **Step 4:** Run `TEST_DATABASE_URL=postgres://... go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit `chore: kerangka proyek, konfigurasi, dan migrasi database`.

### Task 2: Authentication, sessions, CSRF, roles

**Files:**
- Create: `internal/auth/password.go`, `session.go`, `csrf.go`, `middleware.go`, `ratelimit.go`, `handler.go`, `internal/audit/audit.go`
- Test: `internal/auth/*_test.go`, `internal/audit/audit_test.go`

**Interfaces:**
- Consumes: `testutil.NewDB`, schema from Task 1.
- Produces:
  - `auth.HashPassword(pw string) (string, error)`, `auth.CheckPassword(hash, pw string) bool`
  - `type auth.User struct{ ID int64; Email, Name, Role, Division string; IsDemo bool }`
  - `auth.UserFrom(ctx) (auth.User, bool)`
  - Middleware: `auth.RequireUser`, `auth.RequireRole(roles ...string)`, `auth.CSRF`
  - Routes: `POST /api/login {email,password}`, `POST /api/login/demo {role}` (only when `DemoEnabled`), `POST /api/logout`, `GET /api/me` → `{user, csrfToken}`
  - `audit.Log(ctx, q pgx.Tx|*pgxpool.Pool, actorID *int64, action, target string, data any) error`
- Session lifetime 7 days. Login rate limit: 5 failed attempts per IP per 15 min → 429.

- [ ] **Step 1:** Tests: `TestHashAndCheck`, `TestLoginWrongPasswordIs401`, `TestLoginSetsSecureCookie` (flags `HttpOnly`, `SameSite=Lax`), `TestPostWithoutCSRFIs403`, `TestRequireRoleBlocksKaryawan`, `TestLoginRateLimitAfterFiveFailures` (6th → 429), `TestDemoLoginDisabledWhenDemoOff` (404), `TestLoginWritesAudit`.
- [ ] **Step 2:** Run `go test ./internal/auth/... ./internal/audit/...`. Expected: FAIL.
- [ ] **Step 3:** Implement. Store only SHA-256 hashes of session tokens.
- [ ] **Step 4:** Run tests. Expected: PASS.
- [ ] **Step 5:** Commit `feat: login, sesi, CSRF, dan peran pengguna`.

### Task 3: Real-time hub

**Files:**
- Create: `internal/realtime/hub.go`
- Test: `internal/realtime/hub_test.go`

**Interfaces:**
- Produces:
  - `realtime.NewHub() *Hub`; `(*Hub).Publish(ev Event)`; `(*Hub).Handler() http.Handler` mounted at `GET /api/ws` behind `auth.RequireUser`.
  - `type Event struct{ Type string; Data any; Audience Audience }` where `Type` is one of `device.updated`, `ticket.updated`, `ticket.comment`.
  - `type Audience struct{ Roles []string; UserID int64; ExcludeDemo bool }`. Empty audience means all users. `ExcludeDemo` hides the event from demo sessions (used for real-device events).
- [ ] **Step 1:** Tests: `TestPublishReachesSubscriber`, `TestAudienceByUserID` (karyawan only gets own ticket events), `TestExcludeDemoSkipsDemoSession`, `TestSlowClientDropped` (a client that doesn't read is disconnected, never blocks `Publish`).
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Per-client buffered channel of 32, drop the client when full, ping every 30 s.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `feat: hub WebSocket untuk pembaruan real-time`.

### Task 4: Tickets

**Files:**
- Create: `internal/tickets/model.go`, `store.go`, `handler.go`
- Test: `internal/tickets/store_test.go`, `handler_test.go`

**Interfaces:**
- Consumes: `auth.User`, `auth.UserFrom`, `audit.Log`, `realtime.Hub.Publish`.
- Produces routes:
  - `GET /api/tickets?status=&priority=&assignee=&q=&page=` (karyawan: own only; 25 per page)
  - `POST /api/tickets {title, body, priority, category, deviceId?}`. A karyawan's ticket links automatically to the device whose `owner_user_id` is them, when `deviceId` is empty.
  - `GET /api/tickets/{id}` → ticket + comments + events
  - `PATCH /api/tickets/{id} {status?, priority?, assigneeId?}` teknisi/admin only
  - `POST /api/tickets/{id}/comments {body}`
- Allowed status moves: any → any, except `selesai` requires the actor to be teknisi/admin. Setting `selesai` sets `closed_at`. Moving away from `selesai` clears it.
- Every change writes `ticket_events`, `audit_log` and publishes `ticket.updated`.
- Validation: title 5–120 chars, body ≤ 5000 chars, unknown status/priority → 400.
- [ ] **Step 1:** Tests: `TestKaryawanCreatesTicketLinkedToOwnDevice`, `TestKaryawanCannotSeeOthersTicket` (404), `TestKaryawanCannotPatch` (403), `TestTeknisiClosesTicketSetsClosedAt`, `TestReopenClearsClosedAt`, `TestInvalidStatus400`, `TestListFiltersAndPaging`, `TestPatchWritesEventAndAudit`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement with handwritten SQL via pgx.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `feat: tiket helpdesk dengan status, komentar, dan riwayat`.

### Task 5: Agent API and device status (server side)

**Files:**
- Create: `internal/devices/model.go`, `store.go`, `status.go`, `internal/agentapi/handler.go`
- Test: `internal/devices/status_test.go`, `internal/agentapi/handler_test.go`

**Interfaces:**
- Consumes: `audit.Log`, `realtime.Hub.Publish`.
- Produces:
  - `devices.Status(lastSeen time.Time, latest *Metrics, now time.Time) string` → `online` | `peringatan` | `offline` (constants `OfflineAfter = 3*time.Minute`, `RAMWarnPct = 90`, `DiskWarnPct = 90`).
  - `type devices.Heartbeat struct{ OSVersion, IPLocal string; CPUPct, RAMPct float64; RAMTotalMB int; Disks []Disk; UptimeS int64; StartupCount int; Services map[string]string }`, `type Disk struct{ Mount string; TotalGB, UsedPct float64 }`.
  - `POST /agent/enroll {token, hostnameAlias, division}` → `{deviceId, agentKey}`. Token valid if not revoked and not expired. Reusable (one token enrolls many PCs).
  - `POST /agent/heartbeat` header `Authorization: Bearer <agentKey>`, body `Heartbeat` → `204`. Updates `last_seen_at`, inserts a metrics row, publishes `device.updated` (with `ExcludeDemo` when the device is not simulated).
  - `POST /api/enroll-tokens {label, days}` admin only → plain token shown once; default 7 days.
  - `devices.RecordHeartbeat(ctx, pool *pgxpool.Pool, deviceID int64, hb Heartbeat) (status string, err error)` is the shared write path used by the HTTP handler and the simulator. It validates, stores, and returns the new status. Publishing is done by the caller.
  - `devices.PruneMetrics(ctx, pool, olderThan time.Duration) (int64, error)`.
- Request body limit 64 KB. Validation: percentages 0–100, non-negative sizes. Agent endpoints rate-limited to 10 req/min per agent key.
- [ ] **Step 1:** Tests: `TestStatusOfflineAfter3Min`, `TestStatusWarningRAM90`, `TestStatusWarningDisk90`, `TestEnrollWithExpiredToken401`, `TestEnrollReturnsKeyStoredHashed`, `TestHeartbeatUnknownKey401`, `TestHeartbeatOversized400`, `TestHeartbeatNegativeValues400`, `TestHeartbeatPublishesDeviceUpdated`, `TestPruneMetricsOlderThan7Days`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Agent keys: 32 random bytes, base64url, stored as SHA-256.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `feat: API agen untuk pendaftaran dan heartbeat`.

### Task 6: Devices dashboard API and demo isolation

**Files:**
- Create: `internal/devices/handler.go`
- Test: `internal/devices/handler_test.go`

**Interfaces:**
- Consumes: Task 5 store/status, `auth`.
- Produces:
  - `GET /api/devices?status=&division=&q=` teknisi/admin → list with `status`, latest metrics summary, open ticket count, `isSimulated`.
  - `GET /api/devices/{id}` → detail + last 24 h metrics (downsampled to ≤ 288 points) + linked tickets.
  - `GET /api/my-device` karyawan → their own device detail.
  - `GET /api/summary` → counts per status, open tickets per priority.
- Demo isolation: for a demo user, a non-simulated device appears in lists with only `{id, alias, status, isSimulated:false}`. Detail returns the same summary. Metrics and linked tickets are omitted.
- [ ] **Step 1:** Tests: `TestKaryawanCannotListDevices` (403), `TestDemoTeknisiSeesRealDeviceSummaryOnly` (no `ipLocal`, `osVersion`, metrics, tickets), `TestRealTeknisiSeesFullDetail`, `TestDetailDownsamplesTo288`, `TestSummaryCounts`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `feat: API dashboard perangkat dengan isolasi akun demo`.

### Task 7: Demo company, simulator and nightly reset

**Files:**
- Create: `internal/demo/seed.go`, `simulator.go`, `reset.go`
- Test: `internal/demo/*_test.go`

**Interfaces:**
- Consumes: agent API from Task 5 (simulator calls the same store functions the HTTP handler uses: `devices.RecordHeartbeat(ctx, pool, deviceID int64, hb Heartbeat) (string, error)`), tickets store.
- Produces:
  - `demo.Seed(ctx, pool) error`: 3 demo users (`karyawan@demo.mejabantu`, `teknisi@demo.mejabantu`, `admin@demo.mejabantu`, `is_demo=true`) plus 12 demo employees; 40 simulated PCs across the 4 divisions; about 25 demo tickets in all statuses. At seed time 4 PCs have RAM ≥ 90%, 3 have disk ≥ 90% and 3 are offline.
  - `demo.NewSimulator(pool, hub, rng *rand.Rand) *Simulator`; `(*Simulator).Run(ctx)` sends a heartbeat for each online simulated PC every 60 s with values drifting smoothly. Problem PCs stay problematic. Every 10–20 min a random employee opens a realistic ticket from a fixed list of 20 templates (e.g., "Laptop lemot sejak pagi", "Tidak bisa print ke printer lantai 2").
  - `demo.Reset(ctx, pool) error`: inside one transaction, delete rows where `is_demo` or `is_simulated`, then `Seed`. Scheduled daily 03:00 WIB in `main.go`.
- [ ] **Step 1:** Tests: `TestSeedCreates40PCsIn4Divisions`, `TestSeedProblemCounts`, `TestSimulatorTickUsesRecordHeartbeat`, `TestResetKeepsRealDeviceUsersAndAudit`, `TestResetIsIdempotent`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement with a seeded `rand.Rand` so tests are deterministic.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `feat: perusahaan demo PT Sinar Nusantara dengan PC simulasi`.

### Task 8: Windows agent

**Files:**
- Create: `cmd/agent/main.go`, `agent/collect/collect.go`, `collect_windows.go`, `collect_other.go`, `agent/privacy/privacy.go`, `agent/client/client.go`
- Test: `agent/privacy/privacy_test.go`, `agent/client/client_test.go`, `agent/collect/collect_test.go`

**Interfaces:**
- Consumes: `devices.Heartbeat` JSON shape (Task 5). Duplicate the struct in `agent/client` to keep the agent free of server packages, and add a test that marshals both and compares keys.
- Produces CLI:
  - `meja-bantu-agent enroll --server https://... --token XXX --division Operasional [--alias "Laptop Yudis"]` stores `{server, deviceId, agentKey}` in `%ProgramData%\MejaBantu\agent.json` (file ACL: owner only).
  - `meja-bantu-agent run [--privacy=true]` loops every 60 s, retrying with backoff up to 5 min on network errors.
  - `meja-bantu-agent install-service` / `uninstall-service` registers a Windows service (`golang.org/x/sys/windows/svc`).
- `privacy.Scrub(hb Heartbeat, alias string) Heartbeat` replaces the hostname with the alias, drops user names, and strips any path under `C:\Users\<name>`.
- `collect.Collect() (Heartbeat, error)` uses gopsutil. Services checked: `Spooler`, `wuauserv`. Startup count comes from registry Run keys + Startup folders on Windows (logic from the old PembersihAplikasi script); it returns 0 on other OSes.
- [ ] **Step 1:** Tests: `TestScrubRemovesUserPaths`, `TestScrubUsesAlias`, `TestClientSendsBearerKey` (httptest server), `TestClientBacksOffOnError`, `TestHeartbeatJSONKeysMatchServer`, `TestCollectReturnsSaneRanges` (runs on Linux CI via `collect_other.go`).
- [ ] **Step 2:** Run `go test ./agent/...`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run tests, then `GOOS=windows GOARCH=amd64 go build -o dist/meja-bantu-agent.exe ./cmd/agent`. Expected: PASS, exe builds.
- [ ] **Step 5:** Commit `feat: agen Windows dengan mode privasi`.

### Task 9: Dashboard (React) embedded in the server

**Files:**
- Create: `web/` (Vite React TS), `web/embed.go`, `internal/httpapi/router.go`
- Test: `web/src/**/*.test.tsx`, `web/e2e/*.spec.ts`, `internal/httpapi/router_test.go`

**Interfaces:**
- Consumes: all `/api/*` routes and `/api/ws` events above.
- Produces pages (Indonesian):
  - `/masuk`: email/password form plus 3 buttons "Masuk sebagai Karyawan / Teknisi / Admin" (only when demo is on) and a banner "Ini demo. Data di-reset setiap malam."
  - `/` teknisi/admin: summary cards (Online/Peringatan/Offline, tiket terbuka per prioritas), problem PCs, newest tickets.
  - `/perangkat`, `/perangkat/:id`: table with status badges, filters; detail with CPU/RAM/disk charts for 24 h and linked tickets. A real device shows the label "PC asli".
  - `/tiket`, `/tiket/:id`, `/tiket/baru`: list with filters, detail with timeline, comments, status/assignee controls for teknisi.
  - `/saya` karyawan: my PC status, my tickets, button "Laporkan masalah".
  - `/admin/token`: create an enrollment token, shown once with the copy-paste agent command.
- Live updates via `/api/ws`. Reconnect with backoff; show "Terputus, menyambung ulang…" while disconnected.
- Router: `/api/*` → API, `/agent/*` → agent API, everything else → SPA `index.html`. `/healthz` stays as in Task 1.
- Visual direction: dense, calm, work-tool look; status colors limited to green/amber/red/grey; works at 360 px width.
- [ ] **Step 1:** Tests: Vitest `StatusBadge` renders the right label per status; `useLiveEvents` reconnects after close. Go: `TestSPAFallbackServesIndex`, `TestUnknownAPIRouteIs404JSON`. Playwright (against server + seeded DB): `demo teknisi closes a ticket and karyawan sees it selesai`, `karyawan reports a problem and it appears on teknisi dashboard live`, `dashboard usable at 360px`.
- [ ] **Step 2:** Run `npm --prefix web test` and `go test ./internal/httpapi/...`. Expected: FAIL.
- [ ] **Step 3:** Implement. Use the `frontend-design` skill for the visual pass.
- [ ] **Step 4:** Run unit tests, then `npm --prefix web run build && go build ./cmd/server`, then Playwright `npx --prefix web playwright test --trace off`. Expected: PASS.
- [ ] **Step 5:** Commit `feat: dashboard teknisi, karyawan, dan admin`.

### Task 10: Deploy, CI/CD, keep-alive, agent release, docs

**Files:**
- Create: `Dockerfile`, `render.yaml`, `.github/workflows/ci.yml`, `keepalive.yml`, `release-agent.yml`, `README.md`, `docs/panduan.md`, `docs/arsitektur.md`
- Modify: `cmd/server/main.go` (metrics pruning job daily, demo reset 03:00 WIB)

**Interfaces:**
- `Dockerfile`: multi-stage (node build web → go build with embed → distroless static), listens on `$PORT`.
- `render.yaml`: one free web service, health check `/livez`, env vars `DATABASE_URL`, `SESSION_KEY`, `BASE_URL`, `DEMO_ENABLED=true` (secret values set in the Render dashboard by the owner).
- `ci.yml`: on push/PR: `go vet`, `go test ./...` with a `postgres:16` service, web unit tests, Playwright e2e, Windows agent cross-build.
- `keepalive.yml`: `schedule: cron "*/10 * * * *"` runs `curl -fsS $BASE_URL/livez`, with `BASE_URL` from repo variables.
- `release-agent.yml`: on tag `v*`, build `meja-bantu-agent.exe`, attach to the GitHub Release with SHA-256.
- README (English): what it is, GIF, live demo link + demo accounts, architecture diagram, how to install the agent, tech stack, "what I learned". `docs/panduan.md` is the Indonesian guide for enrolling a real PC.
- [ ] **Step 1:** Run `docker build .` and `docker run` with a local Postgres. Expected: `/healthz` 200 and `/masuk` loads.
- [ ] **Step 2:** Push. Expected: CI green.
- [ ] **Step 3:** Owner creates the Neon DB and Render service (guided step by step in `docs/panduan.md`). Expected: live URL answers `/healthz`.
- [ ] **Step 4:** Tag `v0.1.0`. Expected: Release has the `.exe`. Owner enrolls their laptop. Expected: "PC asli" shows Online on the live dashboard.
- [ ] **Step 5:** Commit `ci: deploy Render, keep-alive, dan rilis agen` and update the portfolio site card (separate repo `YuuArr/CV`).
