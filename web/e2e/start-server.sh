#!/usr/bin/env bash
# Builds the dashboard and the server, then runs the server with demo data on
# a fresh schema of TEST_DATABASE_URL. The schema is dropped on exit.
# Usage: E2E_PORT=18080 TEST_DATABASE_URL=postgres://... web/e2e/start-server.sh
set -euo pipefail

: "${TEST_DATABASE_URL:?TEST_DATABASE_URL is required (postgres://...)}"
: "${E2E_PORT:?E2E_PORT is required}"

root="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
schema="e2e_$(date +%s)_$$"

cleanup() {
  if [[ -n "${server_pid:-}" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  psql "$TEST_DATABASE_URL" -q -c "DROP SCHEMA IF EXISTS $schema CASCADE" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 0' INT TERM

if [[ "${E2E_SKIP_WEB_BUILD:-}" != "1" ]]; then
  npm --prefix "$root/web" run build >/dev/null
fi
(cd "$root" && go build -o "$work/server" ./cmd/server)

psql "$TEST_DATABASE_URL" -q -c "CREATE SCHEMA $schema" >/dev/null
sep='?'
[[ "$TEST_DATABASE_URL" == *\?* ]] && sep='&'

DATABASE_URL="${TEST_DATABASE_URL}${sep}search_path=${schema}" \
  SESSION_KEY="e2e-session-key-not-secret-0123456789abcdef" \
  PORT="$E2E_PORT" \
  BASE_URL="http://127.0.0.1:$E2E_PORT" \
  DEMO_ENABLED=true \
  COOKIE_SECURE=false \
  "$work/server" &
server_pid=$!
wait "$server_pid"
