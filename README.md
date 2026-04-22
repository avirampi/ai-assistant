# AI Personal Assistant

A self-hosted AI assistant on Telegram. **Claude (claude-sonnet-4-6)** is the reasoning brain — it calls tools to interact with Google Calendar, Gmail, Google Tasks, web search, persistent memory, and custom automations.

The bot is written in **Go**. Google tool integrations are served by a small Python bridge (`python/toolsvc.py`) over HTTP.

---

## Features

| Capability | How |
|------------|-----|
| Conversational memory | SQLite via Go memorysvc |
| Web search | Tavily via Go searchsvc |
| Google Calendar | Read/create/update/delete events |
| Gmail | Search, read, send, draft |
| Google Tasks | List, create, complete, delete |
| Morning briefing | `/brief` — calendar + tasks + unread email |
| EmbyIL trial automation | `/embyil` — account signup via HTTP |

---

## Quick Start

### 1. Prerequisites

- Go 1.23+
- Python 3.11+ (for Google tool bridge)
- A Telegram bot token (from [@BotFather](https://t.me/BotFather))
- An [Anthropic API key](https://console.anthropic.com)
- A [Tavily API key](https://app.tavily.com) (free tier)
- A Google Cloud project with Calendar, Gmail, and Tasks APIs enabled

### 2. Clone & configure

```bash
git clone https://github.com/AviramPiletzki/ai-assistant.git
cd ai-assistant

copy .env.example .env   # Windows
# cp .env.example .env   # macOS/Linux
```

Fill in `.env` — see [Environment Variables](#environment-variables) below.

### 3. Install Python dependencies

```bash
python -m venv .venv
.venv\Scripts\activate        # Windows
pip install -r python/requirements.txt
```

### 4. Google OAuth (first run only)

```bash
PYTHONPATH=python .venv/Scripts/python python/toolsvc.py
```

The first startup opens your browser for Google consent (Calendar + Gmail + Tasks).
After approval, `credentials/google_token.json` is saved and reused automatically.

### 5. Run

```bash
make run
```

This builds the Go services and starts all four processes. Logs go to `logs/`.

To stop:

```bash
make stop
```

### 6. Talk to the bot

Find your bot on Telegram and start chatting.

| Command | Description |
|---------|-------------|
| `/start` | Introduction and usage |
| `/help` | List all capabilities |
| `/brief` | Morning briefing: calendar + tasks + unread emails |
| `/embyil` | Run EmbyIL trial signup automation |
| `/counter` | Show current trial counter and next credentials |
| `/clear` | Reset conversation history |

---

## Project Structure

```
ai-assistant/
├── cmd/                     # Go service entry points
│   ├── agentsvc/            # Telegram bot — Claude loop, tool dispatch, conv history
│   ├── memorysvc/           # Memory CRUD over HTTP (SQLite)
│   └── searchsvc/           # Web search over HTTP (Tavily)
├── internal/                # Shared Go packages (not exported)
│   ├── agent/               # Claude tool-use loop + HTTP dispatcher + tool schemas
│   ├── conversation/        # Per-user conversation history (load/save/clear)
│   ├── contracts/           # Shared request/response types
│   ├── memory/              # SQLite memory store
│   ├── platform/
│   │   ├── httpapi/         # DecodeJSON, WriteJSON, WriteError, request logging
│   │   └── sqlite/          # SQLite connection wrapper
│   └── search/              # Tavily search client
├── python/                  # Python Google tool bridge (still required for Google APIs)
│   ├── toolsvc.py           # aiohttp HTTP server — exposes Calendar, Gmail, Tasks, EmbyIL
│   ├── tools/               # Google API tool implementations
│   │   ├── calendar_tool.py
│   │   ├── gmail_tool.py
│   │   └── tasks_tool.py
│   ├── auth/
│   │   └── google_auth.py   # Shared Google OAuth credentials
│   ├── scripts/
│   │   └── trial_signup.py  # EmbyIL account registration automation
│   ├── requirements.txt
│   └── pyproject.toml       # ruff config
├── scripts/
│   ├── start-go.sh          # Start all four services
│   └── stop-go.sh           # Stop all four services
├── docs/
│   └── go-migration/        # Migration history and runbooks
├── archive/
│   └── python-bot/          # Original Python bot implementation (reference only)
├── go.mod
├── go.sum
├── Makefile
└── .env.example
```

---

## Architecture

### Agent loop (`cmd/agentsvc`)

```
Telegram message
  → load conversation history (SQLite)
  → call Claude with tool definitions
  → if tool_use: dispatch to memorysvc / searchsvc / toolsvc → feed result back → repeat
  → if end_turn: send reply → save updated history
```

Up to 10 tool rounds per message. Per-user mutex serialises Load→Run→Save.

### Services

| Service | Port | Language | Responsibility |
|---------|------|----------|----------------|
| agentsvc | — | Go | Telegram long-polling bot |
| memorysvc | 8082 | Go | Memory tool (save/recall/list/delete) |
| searchsvc | 8081 | Go | Web search via Tavily |
| toolsvc | 8083 | Python | Google Calendar, Gmail, Tasks, EmbyIL |

### Data

All persistent state lives in `data/assistant.db` (SQLite). Three tables:

| Table | Contents |
|-------|----------|
| `conversations` | Per-user message history (JSON array, last 40 messages) |
| `memories` | Key-value facts per user with optional category |
| `users` | User metadata (timezone etc.) |

---

## Development

```bash
make build        # compile all Go services to bin/
make test-go      # go test ./...
make vet          # go vet ./...
make check-go     # test + vet
make lint         # ruff check Python files
make check        # full CI gate (Go + Python)
make clean        # remove bin/ and caches
```

### Adding a new Go tool

1. Add the HTTP call in `internal/agent/dispatcher.go`
2. Add the tool schema in `internal/agent/systemprompt.go` (`ToolDefinitions()`)
3. Add the implementation endpoint in the appropriate service (`memorysvc`, `searchsvc`, or `python/toolsvc.py`)

### Adding a Python tool to toolsvc

1. Implement in `python/tools/your_tool.py`
2. Add a handler in `python/toolsvc.py`
3. Wire it in `internal/agent/dispatcher.go` and add a schema in `internal/agent/systemprompt.go`

---

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `TELEGRAM_BOT_TOKEN` | Yes | From @BotFather |
| `ANTHROPIC_API_KEY` | Yes | From console.anthropic.com |
| `TAVILY_API_KEY` | Yes | From app.tavily.com |
| `USER_NAME` | No | Used in system prompt greeting (default: `there`) |
| `USER_TIMEZONE` | No | pytz timezone string (default: `UTC`) |
| `LOG_LEVEL` | No | Python logging level (default: `INFO`) |
| `GO_MEMORY_DB_PATH` | No | SQLite path (default: `data/assistant.db`) |
| `GO_MEMORY_PORT` | No | memorysvc port (default: `8082`) |
| `GO_WEB_SEARCH_PORT` | No | searchsvc port (default: `8081`) |
| `GO_TOOLSVC_PORT` | No | toolsvc port (default: `8083`) |
| `GO_MEMORY_URL` | No | memorysvc URL seen by agentsvc (default: `http://localhost:8082`) |
| `GO_SEARCH_URL` | No | searchsvc URL seen by agentsvc (default: `http://localhost:8081`) |
| `GO_TOOLSVC_URL` | No | toolsvc URL seen by agentsvc (default: `http://localhost:8083`) |
| `TRIAL_EMAIL_LOCAL` | No | Email prefix for EmbyIL signup (e.g. `john+emby`) |
| `TRIAL_EMAIL_DOMAIN` | No | Email domain (default: `gmail.com`) |
| `TRIAL_PASSWORD` | No | Password for trial accounts |
| `TRIAL_FIRST_NAME` | No | First name for trial signup |
| `TRIAL_LAST_NAME` | No | Last name for trial signup |
| `TRIAL_USERNAME_PREFIX` | No | Username prefix (default: `embyai`) |

---

## Rollback

See [`docs/go-migration/rollback-runbook.md`](docs/go-migration/rollback-runbook.md).

The original Python bot is archived in [`archive/python-bot/`](archive/python-bot/).
