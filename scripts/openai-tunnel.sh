#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -f "$repo_root/.env" ]]; then
  set -a
  source "$repo_root/.env"
  set +a
fi

: "${CONTROL_PLANE_TUNNEL_ID:?Set CONTROL_PLANE_TUNNEL_ID in .env or the environment}"
: "${CONTROL_PLANE_API_KEY:?Set CONTROL_PLANE_API_KEY in .env or the environment}"
: "${MCP_SERVER_URL:?Set MCP_SERVER_URL to the local MCPlug HTTP endpoint}"

for binary in plug tunnel-client; do
  if ! command -v "$binary" >/dev/null; then
    printf '%s must be on PATH\n' "$binary" >&2
    exit 127
  fi
done

export HEALTH_LISTEN_ADDR="${HEALTH_LISTEN_ADDR:-127.0.0.1:8081}"
export MCP_STARTUP_WAIT_TIMEOUT="${MCP_STARTUP_WAIT_TIMEOUT:-120s}"

plug_pid=""
tunnel_pid=""
cleanup() {
  trap '' INT TERM
  local pid
  for pid in "$plug_pid" "$tunnel_pid"; do
    if [[ -n "$pid" ]]; then
      kill -TERM "$pid" 2>/dev/null || true
    fi
  done
  wait
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

(
  unset CONTROL_PLANE_API_KEY
  exec plug "$@"
) &
plug_pid=$!

tunnel-client run &
tunnel_pid=$!

# Keep both PIDs waitable even if a process fails immediately after launch.
while kill -0 "$plug_pid" 2>/dev/null && kill -0 "$tunnel_pid" 2>/dev/null; do
  sleep 0.2
done

if kill -0 "$plug_pid" 2>/dev/null; then
  wait "$tunnel_pid"
else
  wait "$plug_pid"
fi
