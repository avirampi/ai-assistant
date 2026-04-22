# CLAUDE.md

This file provides guidance to Claude Code when working with code in this repository.

## What This Is

A self-hosted AI assistant on Telegram. **Claude (claude-sonnet-4-6)** is the reasoning brain, calling tools for Google Calendar, Gmail, Google Tasks, web search, and persistent memory. The bot is written in **Go**. Google tool integrations are bridged by a small Python service (`python/toolsvc.py`).

## Commands

### Setup
```bash
python -m venv .venv
.venv\Scripts\activate        # Windows
pip install -r python/requirements.txt
copy .env.example .env        # then fill in keys
```

### Run
```bash
make run        # build + start all 4 services
make stop       # stop all services
make logs       # tail agentsvc + toolsvc
```

### Dev
```bash
make build      # compile Go services to bin/
make test-go    # go test ./...
make vet        # go vet ./...
make check-go   # test + vet
make lint       # ruff check Python
make check      # full CI gate
```

## Architecture

### Four services

| Service | Port | Language | Entry point |
|---------|------|----------|-------------|
| agentsvc | — | Go | `cmd/agentsvc/main.go` |
| memorysvc | 8082 | Go | `cmd/memorysvc/main.go` |
| searchsvc | 8081 | Go | `cmd/searchsvc/main.go` |
| toolsvc | 8083 | Python | `python/toolsvc.py` |

### Agent loop (`internal/agent/agent.go`)

`Run(ctx, userID, messages)` — a `for` loop:
1. Call Claude with current messages + tool definitions
2. If `stop_reason == "tool_use"` → dispatch all tool calls → append `tool_result` → loop
3. If `stop_reason == "end_turn"` → return text + updated messages

`cmd/agentsvc/main.go` loads history, appends the user message, calls `Run`, saves updated history. Per-user mutex serialises Load→Run→Save. Goroutine semaphore limits to 20 concurrent Anthropic requests. Max 10 tool rounds per message.

### Tool dispatch (`internal/agent/dispatcher.go`)

HTTP dispatcher calls:
- `memorysvc` for memory tools (save/recall/list/delete)
- `searchsvc` for web_search
- `toolsvc` for all Google tools and EmbyIL

### Tool definitions (`internal/agent/systemprompt.go`)

Single source of truth for all 17+ tool schemas. Every tool has `Required` arrays set. System prompt is rebuilt fresh each call (injects current date/time from `USER_TIMEZONE`).

### Conversation history (`internal/conversation/`)

Stored per-user as `json.RawMessage` in the `conversations` table (SQLite). Trimmed to last 40 messages on save. `Sanitize()` strips orphaned tool blocks.

### Google Auth (`python/auth/google_auth.py`)

Shared `get_google_credentials()` used by Calendar, Gmail, and Tasks tools. First run opens browser for OAuth consent. Token saved to `credentials/google_token.json`.

### Python toolsvc (`python/toolsvc.py`)

aiohttp HTTP server at `:8083`. Each endpoint accepts JSON and returns:
```json
{"ok": true,  "result": "<string>"}
{"ok": false, "error": {"code": "...", "message": "...", "retryable": false}}
```
EmbyIL endpoints (`/v1/embyil/run`, `/v1/embyil/counter`) return JSON directly.
Must be run with `PYTHONPATH=python` from repo root.

## Go Project Layout

```
├── cmd/            Service entry points (main packages only — wiring, no logic)
├── internal/       All shared packages — not importable outside this module
│   ├── agent/      Claude loop, dispatcher, tool schemas, system prompt
│   ├── conversation/
│   ├── contracts/  Shared HTTP request/response types
│   ├── memory/
│   ├── search/
│   └── platform/   httpapi helpers, sqlite wrapper
├── go.mod          module github.com/AviramPiletzki/ai-assistant
└── go.sum
```

## Python Layout

```
python/
├── toolsvc.py          HTTP bridge for Go agent
├── tools/              Google API implementations
├── auth/               Google OAuth
├── scripts/
│   └── trial_signup.py EmbyIL automation
├── requirements.txt
└── pyproject.toml      ruff config
```

Run with `PYTHONPATH=python` so `tools`, `auth`, `scripts` are importable as top-level packages.

## Environment Variables

See `.env.example`. Required: `TELEGRAM_BOT_TOKEN`, `ANTHROPIC_API_KEY`, `TAVILY_API_KEY`.
For EmbyIL: `TRIAL_PASSWORD`, `TRIAL_FIRST_NAME`, `TRIAL_LAST_NAME`, `TRIAL_EMAIL_LOCAL`.

## Adding a New Tool

**Go tool (new service endpoint):**
1. Implement endpoint in the appropriate service
2. Add dispatch case in `internal/agent/dispatcher.go`
3. Add JSON schema in `internal/agent/systemprompt.go` (`ToolDefinitions()`)

**Python tool (via toolsvc):**
1. Implement in `python/tools/your_tool.py`
2. Add handler + route in `python/toolsvc.py`
3. Add dispatch in `internal/agent/dispatcher.go` + schema in `internal/agent/systemprompt.go`

## Versioning

See `docs/go-migration/versioning.md`. Current version: **v1.0.0**.
Tag releases: `git tag -a vX.Y.Z -m "..."` from master after PR merges.

## Archived Python Bot

Original Python bot lives in `archive/python-bot/`. Do not delete — used for rollback reference.
See `docs/go-migration/rollback-runbook.md` for rollback instructions.

## AI Developer Team

Sub-agents in `.claude/agents/`. Use `@team-lead` as primary contact.

| Agent | When to use |
|-------|-------------|
| `@team-lead` | Everything — routes to specialists |
| `@python-developer` | Fixing bugs, editing Python files |
| `@tool-builder` | Adding new tool integrations |
| `@test-engineer` | Writing or running tests |
| `@code-reviewer` | Code review, async audit, ruff check |
