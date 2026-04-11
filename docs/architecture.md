# Architecture

## Overview

```
Telegram user
    │
    ▼
bot/telegram_handler.py      ← receives message, sends reply
    │
    ▼
bot/conversation.py           ← loads/saves per-user message history (SQLite)
    │
    ▼
agent/claude_client.py        ← tool-use loop (the core of the system)
    │  ├── agent/system_prompt.py   ← builds system prompt with date/time
    │  └── agent/tool_registry.py  ← all tool schemas + dispatcher
    │              │
    │              ▼
    │         tools/*.py           ← actual tool implementations
    │         auth/google_auth.py  ← shared Google OAuth
    │
    ▼
storage/database.py           ← SQLite schema, DB_PATH
data/assistant.db             ← runtime data (git-ignored)
```

---

## The Agent Loop (`agent/claude_client.py`)

`run_agent(user_id, messages)` is a `while True` loop that drives Claude's tool use:

```
1. Build kwargs (model, system, messages, tools)
2. POST to Anthropic API
3. Append assistant response to working_messages (as dicts, not Pydantic objects)
4. if stop_reason == "end_turn"  → extract text → return
5. if stop_reason == "tool_use"  → dispatch each tool_use block
                                  → append tool_results to working_messages
                                  → loop back to step 1
6. if tool_rounds > MAX_TOOL_ROUNDS → bail out (safety valve)
```

**Why this loop matters:** Claude doesn't decide what to do in one shot. It may call `recall_memory`, read the result, then call `get_upcoming_events`, read that result, then compose a final response. Each iteration is a full round-trip to the Anthropic API.

**Key constraint:** The assistant message content must be stored as plain dicts (`.model_dump()`), not Pydantic objects — `json.dumps` will fail on Pydantic objects when saving history.

---

## Conversation History (`bot/conversation.py`)

- Stored per-user as a JSON array in `conversations.messages` (SQLite)
- Trimmed to last `MAX_TURNS = 40` messages on every save
- System prompt is **never stored** — it's rebuilt fresh on each request (contains live date/time)
- `_sanitize()` strips invalid message sequences (orphaned tool_result blocks, leading assistant messages) that can appear after trimming or errors

### Valid vs. invalid sequences

The Anthropic API requires:
- Conversations must start with a `user` message
- A `tool_result` (user turn) must immediately follow a `tool_use` (assistant turn)
- Cannot end with a dangling `tool_use` with no result

`_sanitize()` enforces these invariants on load and save.

---

## Tool System (`agent/tool_registry.py`)

Single source of truth for all tools. Three things per tool:

1. **Implementation** in `tools/your_tool.py` — `async def` functions
2. **JSON schema** in `TOOL_DEFINITIONS` — tells Claude what the tool does and what parameters it takes
3. **Dispatch case** in `dispatch()` — routes Claude's tool call to the implementation

Claude never calls tool code directly. It outputs a `tool_use` block with a name + input dict, the loop calls `dispatch()`, and the result is fed back as a `tool_result` block.

---

## Google Auth (`auth/google_auth.py`)

Single `get_google_credentials()` function shared by Calendar, Gmail, and Tasks tools.

- First run: opens browser for OAuth consent, saves token to `credentials/google_token.json`
- Subsequent runs: loads token from file, refreshes automatically if expired
- Scopes requested upfront: Calendar + Gmail + Tasks (one consent screen covers all three)

**Note:** `get_google_credentials()` is synchronous (Google's library is not async). The calendar/gmail/tasks tool functions are `async def` but call the Google SDK synchronously inside. For a high-traffic bot this would be a problem (blocks the event loop), but for a single-user personal assistant it's fine.

---

## Database Schema (`storage/database.py`)

```sql
conversations (
    user_id    INTEGER PRIMARY KEY,
    messages   TEXT    NOT NULL DEFAULT '[]',   -- JSON array
    updated_at DATETIME
)

memories (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL,
    key        TEXT    NOT NULL,
    value      TEXT    NOT NULL,
    category   TEXT    DEFAULT 'general',
    created_at DATETIME
)

users (
    user_id    INTEGER PRIMARY KEY,
    name       TEXT,
    timezone   TEXT    DEFAULT 'UTC',
    created_at DATETIME
)
```

DB file lives at `data/assistant.db` (created on first run, git-ignored).

---

## Telegram Commands

| Command | Handler | Description |
|---------|---------|-------------|
| `/start` | `start` | Greeting + usage |
| `/help` | `help_command` | Capability list |
| `/clear` | `clear` | Wipe conversation history |
| `/brief` | `brief` | Morning briefing: calendar + tasks + unread email count |
| _(text)_ | `handle_message` | Normal chat → agent loop |
