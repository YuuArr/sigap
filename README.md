# Sigap

A small IT support tool in the style of the ones companies run: a helpdesk
with tickets, plus live health monitoring of Windows PCs through a lightweight
agent. The interface is in Bahasa Indonesia ("sigap" means "quick to respond").

I built it as a portfolio project for IT Support, Technical Support and
Application Support roles, and to practise the backend side: Go, PostgreSQL,
deployment and troubleshooting. It is not a commercial or multi-tenant product.

**Live demo:** https://sigap-n9icb1v6.back4.app (free hosting: the first load
can take a minute, and the link may move; the screenshots below always work)

![Demo: technician signs in, checks the dashboard, opens a PC and a ticket](docs/img/demo.gif)

![Technician dashboard with PC status by division and open tickets](docs/img/dashboard.png)

## Demo accounts

The login page has one button per role. No password is needed.

| Button | Role | What to try |
|---|---|---|
| Masuk sebagai Karyawan | Employee | See your PC's health, report a problem, follow your ticket |
| Masuk sebagai Teknisi | Technician | Find PCs with full RAM or disk, take a ticket, comment, close it |
| Masuk sebagai Admin | Admin | Everything a technician does, plus the enrollment token page (disabled for demo accounts) |

The demo company, "PT Sinar Nusantara", has 40 simulated PCs in four divisions.
Demo data is rebuilt every night at 03:00 Jakarta time. The free server sleeps
when idle, so the first page load can take up to a minute.

![Login page with the three demo buttons](docs/img/login.png)

## Screenshots

| | |
|---|---|
| ![Device list with status filters](docs/img/devices.png) | ![One PC: 24 hour CPU, RAM and disk charts, disks and Windows services](docs/img/device.png) |
| Device list, filtered by status, division or name | One PC: 24 h charts, disks, Windows services, linked tickets |
| ![Ticket queue with status and priority](docs/img/tickets.png) | ![Ticket with history, comments and handling controls](docs/img/ticket.png) |
| Ticket queue | A ticket: history, comments, status, priority, assignee |
| ![Employee view: own PC health and own reports](docs/img/karyawan.png) | ![Technician dashboard on a phone](docs/img/mobile.png) |
| Employee view: own PC and own reports | Works on a phone (360 px and up) |

## Features

- Tickets with status, priority, assignee, comments and a history of changes
- Three roles (`karyawan`, `teknisi`, `admin`), checked on the server
- Windows agent: one `.exe` that enrolls with a one-time-shown token and reports
  CPU, RAM, disks, uptime, startup programs and Windows services every minute
- Device status: online, warning (RAM or a drive at 90% or more), offline
  (no heartbeat for 3 minutes)
- Live updates over WebSocket
- 24-hour charts per PC, and tickets linked to the PC they are about
- Privacy mode in the agent, on by default

Remote fix actions, software inventory and SLA rules are planned for later
stages and are not built yet.

## Architecture

```
 Windows PC (agent .exe)        Render (free)                        Neon (free)
 +-------------------+  HTTPS  +-------------------------------+   +------------+
 | collect metrics   | ------> | Go: REST API + WebSocket      |-->| PostgreSQL |
 | send heartbeat    |         | + embedded React dashboard    |   +------------+
 +-------------------+         | + demo PC simulator           |
                               +-------------------------------+
                                       ^  HTTPS + WebSocket
                              Browser: technician / employee / admin
```

The agent only makes outbound requests, so no port is opened on the PC. Details
are in [docs/arsitektur.md](docs/arsitektur.md) (Indonesian).

## Tech stack

- Go with `chi`, `pgx` and hand-written SQL; `goose` migrations; `gopsutil` in the agent
- React, TypeScript and Vite, embedded into the server with `go:embed`
- PostgreSQL 16
- Tests: `go test` against a real PostgreSQL, Vitest, Playwright
- GitHub Actions for CI, keep-alive pings and agent releases; Docker on Render

## Local development

Needs Go (see `go.mod`), Node 22 and PostgreSQL 16.

```sh
createdb sigap
npm --prefix web ci

export DATABASE_URL='postgres://postgres:postgres@localhost:5432/sigap'
export SESSION_KEY='change-me-to-at-least-32-random-characters'
export DEMO_ENABLED=true
export COOKIE_SECURE=false   # plain HTTP on localhost only
go run ./cmd/server          # http://localhost:8080

npm --prefix web run dev     # second terminal: dashboard with hot reload
```

`go run ./cmd/server` serves the dashboard only after `npm --prefix web run build`.

| Variable | Required | Meaning |
|---|---|---|
| `DATABASE_URL` | yes | PostgreSQL URL |
| `SESSION_KEY` | yes | At least 32 characters |
| `BASE_URL` | no | Public address of the server |
| `PORT` | no | Listen port, default 8080 |
| `DEMO_ENABLED` | no | Demo company and demo login buttons, default false |
| `COOKIE_SECURE` | no | Default true |
| `TRUST_PROXY` | no | Take the client address from `X-Forwarded-For`, default false |
| `PROXY_HOPS` | no | How many proxies append to `X-Forwarded-For` (1 to 5), default 1 |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | no | Create your own admin account at startup (password of 12+ characters) |

`GET /livez` says the process is up without touching the database.
`GET /healthz` also checks the database.

## Tests

```sh
createdb sigap_test
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/sigap_test'
go test ./...                  # database tests are skipped without the variable
npm --prefix web test
npm --prefix web run typecheck
(cd web && npx playwright install chromium)   # once
npm --prefix web run e2e
```

## Installing the agent

Download `sigap-agent.exe` from the repository's Releases page and verify
its SHA-256. In an Administrator terminal in the download folder:

```powershell
.\sigap-agent.exe enroll --server https://YOUR-SERVER --token TOKEN --alias "Laptop A"
.\sigap-agent.exe install-service
```

The token comes from `/admin/token`, signed in with your own admin account.
`install-service` copies the program to
`%ProgramFiles%\Sigap\sigap-agent.exe` and registers the service from
there: the service runs as LocalSystem, so it must not run from a folder
ordinary users can write to. The downloaded file can be deleted afterwards.
The step-by-step guide, including deployment, is [docs/panduan.md](docs/panduan.md) (Indonesian).

## Security notes

- **Demo isolation.** Demo accounts see real PCs only as a name and status,
  cannot see real tickets and cannot create enrollment tokens. Real accounts do
  not see the simulated company. The server enforces this and tests cover it.
- **Privacy mode.** The agent replaces the computer name with an alias and masks
  Windows user names in what it sends.
- **Keys are stored hashed.** Agent keys, enrollment tokens and session tokens
  are kept as SHA-256 hashes; passwords as argon2id.
- Session cookies are `HttpOnly`, `Secure` and `SameSite=Lax`; state-changing
  requests need a CSRF token and a JSON body (`415` otherwise); login, agent
  endpoints (per key and per IP) and ticket writes are rate limited, the shared
  demo accounts per client address.
- Responses carry `X-Content-Type-Options: nosniff`, and HSTS behind HTTPS.
- Secrets live only in the hosting provider's environment variables.
- The agent has no way to run commands sent by the server.

## What I learned

- Authorization belongs in the server's queries. Hiding a button does nothing
  against someone calling the API with another record's ID, so each isolation
  rule has a test that does exactly that.
- "Offline" is something you infer. A dead PC sends nothing, so the server has
  to decide from the age of the last heartbeat and announce the change itself.
- Free tiers shape the design. Health checks that skip the database and a
  simulator that rests when nobody is looking let the database go to sleep.
- A support agent collects personal data by accident: computer names and file
  paths often contain the owner's name. Scrubbing has to happen on the PC,
  before anything is sent.
- A Windows service has its own security questions: which account it runs as,
  who can overwrite its `.exe`, and who can read its stored key.
- Deployment is part of the feature. It is not done until someone else can set
  it up from written steps.

## Author

Yudis Jalu Wicaksono ([@YuuArr](https://github.com/YuuArr)),
[portfolio and CV](https://yuuarr.github.io/CV).
