# AI Personal Assistant

A personal AI assistant that runs on Telegram. Claude (claude-sonnet-4-6) is the reasoning brain, using tool-calling to interact with web search, a persistent memory store, Google Calendar, Gmail, and Google Tasks.

---

## Features

| Phase | Feature | Status |
|-------|---------|--------|
| 1 | Telegram chatbot with conversation history | ✅ Done |
| 2 | Persistent memory (save/recall facts) | ✅ Done |
| 3 | Web search via Tavily | ✅ Done |
| 4 | Google Calendar | 🔜 Next |
| 5 | Gmail + Google Tasks | 🔜 Planned |
| 6 | Polish & user commands | 🔜 Planned |

---

## Quick Start

### 1. Clone & install

```bash
git clone <repo-url>
cd ai-assistant
python -m venv .venv
.venv\Scripts\activate       # Windows
# source .venv/bin/activate  # macOS/Linux
pip install -r requirements.txt
```

### 2. Configure

```bash
copy .env.example .env   # Windows
# cp .env.example .env   # macOS/Linux
```

Fill in `.env`:

```env
TELEGRAM_BOT_TOKEN=...   # from @BotFather on Telegram
ANTHROPIC_API_KEY=...    # from console.anthropic.com
TAVILY_API_KEY=...       # from app.tavily.com (free tier available)
USER_NAME=YourName
USER_TIMEZONE=Asia/Jerusalem  # any pytz timezone string
```

### 3. Run

```bash
python main.py
```

The first time you add Google integrations, the bot will open your browser for OAuth consent. After that, `credentials/google_token.json` is reused automatically.

### 4. Talk to the bot

Find your bot on Telegram and start chatting. Available commands:

| Command | Description |
|---------|-------------|
| `/start` | Introduction and usage |
| `/help` | List capabilities |
| `/clear` | Reset conversation history |

---

## How It Works

### Agent loop

Every message goes through a `while True` tool-use loop in `agent/claude_client.py`:

```
User message
    → load conversation history
    → call Claude with tools
    → if tool_use: dispatch tool → feed result back → call Claude again
    → if end_turn: send reply to Telegram
    → save updated history
```

This loop is what makes Claude "agentic" — it keeps running until Claude decides it has a final answer, which may involve chaining multiple tool calls.

### Memory

Facts are stored per-user in SQLite (`data/assistant.db`). Claude decides when to save or look things up. You can also ask it directly:

- *"Remember that my wife's name is Sarah"*
- *"What do you know about me?"*
- *"Forget my job title"* ← not yet implemented — coming in Phase 6

### Web Search

Powered by [Tavily](https://tavily.com). Claude uses it automatically for questions about current events, news, weather, or anything that may have changed recently.

---

## Developer Guide

### Project structure

```
ai-assistant/
├── main.py                  # Entry point — wires Telegram + DB init
├── agent/
│   ├── claude_client.py     # Tool-use loop (run_agent)
│   ├── tool_registry.py     # All tool schemas + dispatcher ← edit this to add tools
│   └── system_prompt.py     # Dynamic system prompt (rebuilt each request)
├── bot/
│   ├── telegram_handler.py  # Telegram handlers → calls run_agent
│   └── conversation.py      # Load/save/clear per-user history in SQLite
├── tools/
│   ├── memory_tool.py       # save_memory, recall_memory, list_memories
│   └── search_tool.py       # web_search via Tavily
├── storage/
│   └── database.py          # SQLite schema + DB_PATH (data/assistant.db)
├── auth/
│   └── google_auth.py       # (Phase 4) shared Google OAuth credentials
└── credentials/             # google_token.json lives here (git-ignored)
```

### Adding a new tool

1. Create `tools/your_tool.py` with one or more `async def` functions
2. Open `agent/tool_registry.py` and:
   - Import your functions at the top
   - Add a JSON schema entry to `TOOL_DEFINITIONS`
   - Add a dispatch case in `dispatch()`

Example skeleton:

```python
# tools/your_tool.py
async def do_something(user_id: int, param: str) -> str:
    # ... implementation
    return "result string"
```

```python
# agent/tool_registry.py

# 1. Import
from tools.your_tool import do_something

# 2. Add to TOOL_DEFINITIONS
{
    "name": "do_something",
    "description": "What this tool does and when Claude should use it.",
    "input_schema": {
        "type": "object",
        "properties": {
            "param": {"type": "string", "description": "..."},
        },
        "required": ["param"],
    },
},

# 3. Add to dispatch()
if tool_name == "do_something":
    return await do_something(user_id, tool_input["param"])
```

### Key constraints

- **All tool handlers must be `async def`** — the whole stack (Telegram, Anthropic SDK, SQLite) is async.
- `user_id` is always passed to `dispatch()` — use it to scope any per-user data.
- The system prompt is rebuilt on every request (never stored) — put per-user personalization there by reading from the DB if needed.
- Conversation history is trimmed to the last 40 messages on each save.

### Environment variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `TELEGRAM_BOT_TOKEN` | Yes | — | From @BotFather |
| `ANTHROPIC_API_KEY` | Yes | — | From console.anthropic.com |
| `TAVILY_API_KEY` | Phase 3+ | — | From app.tavily.com |
| `USER_NAME` | No | `there` | Used in system prompt greeting |
| `USER_TIMEZONE` | No | `UTC` | pytz timezone, e.g. `Asia/Jerusalem` |
| `LOG_LEVEL` | No | `INFO` | Python logging level |

---

## For Newcomers

### What is this project?

This is a personal AI assistant you control entirely — your data stays on your machine (SQLite), you use your own API keys, and you can extend it however you like.

### What do I need to know?

- **Python basics** — the codebase uses `async/await` throughout. If you haven't used async Python before, the key idea is: use `async def` for functions that wait on I/O (network, database), and `await` when calling them.
- **No framework magic** — there's no web server, no ORM. Just a Telegram polling loop, direct SQLite queries, and direct Anthropic API calls.

### How does Claude use tools?

When you send a message, Claude receives the conversation history plus a list of tool "schemas" (JSON descriptions of what tools exist and what they do). Claude decides whether to respond directly or call a tool. If it calls a tool, the code runs it and feeds the result back to Claude, which then decides what to do next. This loop repeats until Claude gives a final answer.

You never need to tell Claude "use web search" — it figures out when to use it based on the tool descriptions.

### What should I build first?

The lowest-effort, highest-value next steps:
1. **Google Calendar (Phase 4)** — ask the bot what's on your schedule
2. **A `delete_memory` tool** — so the bot can forget things you tell it to
3. **A daily briefing command** — `/brief` that runs search + calendar + tasks at once
