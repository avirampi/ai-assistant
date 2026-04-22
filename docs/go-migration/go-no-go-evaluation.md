# Go Pilot Evaluation and Go/No-Go

## Scope evaluated
- Phase 1 pilot: `web_search` via `go-services/cmd/searchsvc`
- Phase 2 candidate: memory CRUD via `go-services/cmd/memorysvc`
- Python adapters/fallback:
  - `tools/go_bridge.py`
  - `agent/tool_registry.py`

## Decision criteria
- Proceed if at least 2 criteria improve without regressions:
  - p95 latency
  - failure rate / timeout rate
  - operability (debugging, rollout, rollback)
  - delivery throughput for feature changes

## Current status
- Contract parity shape implemented for pilot tools.
- Feature-flag fallback implemented for safe rollback.
- Go services scaffolded and wired at adapter level.
- Python regression tests updated for routing behavior.

## Initial recommendation
- **Go (continue selective migration)**, conditional on benchmark and staging validation:
  - Keep default flags off in production until smoke tests pass.
  - Enable `web_search` first, observe metrics, then enable memory path.

## Rollback triggers
- Increased timeout/error rate after enabling Go path.
- Contract mismatch in responses consumed by agent loop.
- Operational instability in Go services.

## Rollback action
- Set `GO_SERVICES_ENABLED=false` to route all calls back to Python implementations.
