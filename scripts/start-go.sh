#!/usr/bin/env bash
# scripts/start-go.sh — build and start all services
# Run from repo root: bash scripts/start-go.sh
# Logs written to logs/

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

# Load .env
if [[ -f .env ]]; then
  set -a; . .env; set +a
else
  echo "ERROR: .env not found. Copy .env.example and fill in your keys." >&2
  exit 1
fi

mkdir -p bin logs data

echo "[start] Building Go services..."
go build -o bin/memorysvc.exe ./cmd/memorysvc
go build -o bin/searchsvc.exe ./cmd/searchsvc
go build -o bin/agentsvc.exe  ./cmd/agentsvc
echo "[start] Build complete."

echo "[start] Starting memorysvc on :8082..."
GO_MEMORY_PORT=8082 GO_MEMORY_DB_PATH=data/assistant.db \
  bin/memorysvc.exe > logs/memorysvc.log 2>&1 &
echo $! > logs/memorysvc.pid

echo "[start] Starting searchsvc on :8081..."
GO_WEB_SEARCH_PORT=8081 \
  bin/searchsvc.exe > logs/searchsvc.log 2>&1 &
echo $! > logs/searchsvc.pid

echo "[start] Starting toolsvc (Python) on :8083..."
PYTHONPATH=python GO_TOOLSVC_PORT=8083 \
  .venv/Scripts/python python/toolsvc.py > logs/toolsvc.log 2>&1 &
echo $! > logs/toolsvc.pid

# Brief pause for backend services to bind
sleep 1

echo "[start] Starting agentsvc (Telegram bot)..."
GO_MEMORY_URL=http://localhost:8082 \
GO_SEARCH_URL=http://localhost:8081 \
GO_TOOLSVC_URL=http://localhost:8083 \
GO_MEMORY_DB_PATH=data/assistant.db \
  bin/agentsvc.exe > logs/agentsvc.log 2>&1 &
echo $! > logs/agentsvc.pid

echo ""
echo "All services started. PIDs saved in logs/*.pid"
echo "Tail logs:  tail -f logs/agentsvc.log logs/toolsvc.log"
echo "Stop:       bash scripts/stop-go.sh"
