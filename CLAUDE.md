# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What This Is
An AI personal assistant that runs on Telegram. Claude (claude-sonnet-4-6) is the reasoning brain, using tool-calling to interact with Google Calendar, Gmail, Google Tasks, web search (Tavily), and a persistent SQLite memory store.

## Commands

### Setup (first time)
```bash
python -m venv .venv
.venv\Scripts\activate        # Windows
pip install -r requirements.txt
copy .env.example .env        # then fill in your keys
```

### Run
```bash
python main.py
# or
make run
```

### Dev
```bash
pip install -r requirements-dev.txt
make test          # run all tests
make lint          # ruff check
make format        # ruff format
make check         # lint + format check (CI)
```

### First-time Google OAuth
Run `python main.py` once manually — it will open your browser for Google consent.
After login, `credentials/google_token.json` is created and reused automatically.

## Architecture

### Core Loop (`agent/claude_client.py`)
`run_agent(user_id, messages)` is the heart of the system — a `while True` loop:
1. Call Claude with current messages + tool definitions
2. If `stop_reason == "tool_use"` → dispatch all tool calls → append `tool_result` → loop
3. If `stop_reason == "end_turn"` → extract text and return `(text, updated_messages)`

The caller (`bot/telegram_handler.py`) appends the user message before calling and persists the returned messages after. The system prompt is never stored in the DB — it's rebuilt fresh each call via `agent/system_prompt.py` (includes current date/time from `USER_TIMEZONE`). MAX_TOOL_ROUNDS=10 prevents runaway loops.

### Tool Registration (`agent/tool_registry.py`)
Single source of truth. To add a new tool:
1. Implement in `tools/your_tool.py` as `async def` returning `str`
2. Add JSON schema to `TOOL_DEFINITIONS` list
3. Add dispatch case in `dispatch()`

Use `@tool-builder` sub-agent for this — it knows the full pattern.

### Conversation History (`bot/conversation.py`)
Stored per-user as a JSON array in the `conversations` table (SQLite at `data/assistant.db`). Trimmed to the last 40 messages on each save. `_sanitize()` strips orphaned tool blocks that can appear after trimming. Three tables: `conversations`, `memories`, `users`.

### Google Auth (`auth/google_auth.py`)
Single `get_google_credentials()` function shared by Calendar, Gmail, and Tasks tools. Handles first-run OAuth browser flow and automatic token refresh. Synchronous by design (OAuth flow requirement).

## Environment Variables
See `.env.example`. All variables:
- `TELEGRAM_BOT_TOKEN` — required
- `ANTHROPIC_API_KEY` — required
- `TAVILY_API_KEY` — optional, for web search
- `USER_NAME` — used in system prompt greeting (default: "there")
- `USER_TIMEZONE` — pytz timezone string, e.g. `Asia/Jerusalem` (default: UTC)
- `LOG_LEVEL` — Python logging level (default: INFO)

## Telegram Bot Commands
Registered in `main.py` and handled in `bot/telegram_handler.py`:
- `/start` — greeting + usage
- `/help` — capability list
- `/clear` — wipes conversation history for that user
- `/brief` — morning briefing: calendar + tasks + unread email count

## Build Phases
- **Phase 1** (done): Claude chatbot with conversation history
- **Phase 2** (done): Memory tool (`tools/memory_tool.py`)
- **Phase 3** (done): Web search (`tools/search_tool.py` via Tavily)
- **Phase 4** (done): Google Calendar (`tools/calendar_tool.py`)
- **Phase 5** (done): Gmail + Tasks (`tools/gmail_tool.py`, `tools/tasks_tool.py`)
- **Phase 6** (done): Polish — `/brief`, `delete_memory`, error handling, tests, docs, Makefile

## AI Developer Team
Specialized sub-agents live in `.claude/agents/`. Invoke with `@agent-name` in Claude Code.

**Start here:** `@team-lead` — your primary contact. Routes tasks, runs briefings, proposes features, and discusses strategy.

| Agent | When to use |
|-------|-------------|
| `@team-lead` | Everything — briefings, strategy, feature ideas, delegation to specialists |
| `@project-manager` | Planning features, architecture decisions, phase breakdown |
| `@python-developer` | Implementing features, fixing bugs, editing source files |
| `@tool-builder` | Adding new tool integrations to the registry |
| `@test-engineer` | Writing or running tests, checking coverage |
| `@code-reviewer` | Code review, async correctness audit, ruff check |

## Windows / Async Notes
- Use `.venv\Scripts\activate` (not `source .venv/bin/activate`)
- The entire stack is async: `aiosqlite`, `anthropic.AsyncAnthropic`, python-telegram-bot v20+. All tool handlers must be `async def`.
- Use `pathlib.Path` for all file paths — already used throughout.
