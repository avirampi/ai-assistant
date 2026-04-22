#!/usr/bin/env bash
# scripts/stop-go.sh — stop all services
# Run from repo root: bash scripts/stop-go.sh

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

stop_pid() {
  local name="$1"
  local pidfile="logs/${name}.pid"
  if [[ -f "$pidfile" ]]; then
    local pid
    pid=$(cat "$pidfile")
    if kill -0 "$pid" 2>/dev/null; then
      kill "$pid" && echo "[stop] $name (pid $pid) stopped."
    else
      echo "[stop] $name (pid $pid) was already stopped."
    fi
    rm -f "$pidfile"
  else
    echo "[stop] No PID file for $name — skipping."
  fi
}

stop_pid agentsvc
stop_pid toolsvc
stop_pid searchsvc
stop_pid memorysvc

echo "[stop] Done."
