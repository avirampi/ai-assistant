# AI Personal Assistant

A self-hosted AI assistant that runs on Telegram. Claude (claude-sonnet-4-6) is the reasoning brain, using tool-calling to interact with Google Calendar, Gmail, Google Tasks, web search, and a persistent memory store.

---

## Features

- **Conversational memory** — remembers facts across sessions (SQLite)
- **Web search** — via Tavily, used automatically for current events
- **Google Calendar** — read and create events by chatting
- **Gmail** — search, read, send emails, and create drafts
- **Google Tasks** — manage your task list
- **Morning briefing** — `/brief` gives you calendar + tasks + unread email count
- **Trial signup automation** — `scripts/trial_signup.py` automates account registration flows via HTTP (no browser required)

---

## Quick Start

### 1. Clone & install

```bash
git clone https://github.com/AviramPiletzki/ai-assistant.git
cd ai-assistant
python -m venv .venv
.venv\Scripts\activate        # Windows
# source .venv/bin/activate   # macOS/Linux
pip install -r requirements.txt
```

### 2. Configure

```bash
copy .env.example .env   # Windows
# cp .env.example .env   # macOS/Linux
```

Fill in `.env`:

```env
TELEGRAM_BOT_TOKEN=...        # from @BotFather on Telegram
ANTHROPIC_API_KEY=...         # from console.anthropic.com
TAVILY_API_KEY=...            # from app.tavily.com (free tier available)
USER_NAME=YourName
USER_TIMEZONE=Asia/Jerusalem  # any pytz timezone string
```

### 3. Google OAuth (first run only)

```bash
python main.py
```

The first run opens your browser for Google consent (Calendar + Gmail + Tasks). After that, `credentials/google_token.json` is reused automatically.

### 4. Talk to the bot

Find your bot on Telegram and start chatting.

| Command | Description |
|---------|-------------|
| `/start` | Introduction and usage |
| `/help` | List capabilities |
| `/clear` | Reset conversation history |
| `/brief` | Morning briefing: calendar + tasks + unread emails |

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

Claude keeps running until it has a final answer, which may involve chaining multiple tool calls.

### Memory

Facts are stored per-user in SQLite (`data/assistant.db`). Claude decides when to save or recall things. You can also ask directly:

- *"Remember that my wife's name is Sarah"*
- *"What do you know about me?"*
- *"Forget my job title"*

### Web Search

Powered by [Tavily](https://tavily.com). Used automatically for questions about current events, news, or anything time-sensitive.

---

## Project Structure

```
ai-assistant/
├── main.py                  # Entry point — wires Telegram + DB init
├── agent/
│   ├── claude_client.py     # Tool-use loop (run_agent)
│   ├── tool_registry.py     # All tool schemas + dispatcher
│   └── system_prompt.py     # Dynamic system prompt (rebuilt each request)
├── bot/
│   ├── telegram_handler.py  # Telegram command/message handlers
│   └── conversation.py      # Per-user history in SQLite
├── tools/
│   ├── memory_tool.py       # save_memory, recall_memory, delete_memory
│   ├── search_tool.py       # web_search via Tavily
│   ├── calendar_tool.py     # Google Calendar
│   ├── gmail_tool.py        # Gmail search + read
│   └── tasks_tool.py        # Google Tasks
├── scripts/
│   └── trial_signup.py      # Account registration automation (pure HTTP, no browser)
├── auth/
│   └── google_auth.py       # Shared Google OAuth credentials
├── storage/
│   └── database.py          # SQLite schema
└── credentials/             # google_token.json (git-ignored)
```

---

## Adding a New Tool

1. Create `tools/your_tool.py` with an `async def` function returning `str`
2. Open `agent/tool_registry.py`:
   - Import your function
   - Add a JSON schema to `TOOL_DEFINITIONS`
   - Add a dispatch case in `dispatch()`

```python
# tools/your_tool.py
async def do_something(user_id: int, param: str) -> str:
    return "result"
```

```python
# agent/tool_registry.py

from tools.your_tool import do_something

# Add to TOOL_DEFINITIONS:
{
    "name": "do_something",
    "description": "What this does and when to use it.",
    "input_schema": {
        "type": "object",
        "properties": {"param": {"type": "string"}},
        "required": ["param"],
    },
},

# Add to dispatch():
if tool_name == "do_something":
    return await do_something(user_id, tool_input["param"])
```

---

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `TELEGRAM_BOT_TOKEN` | Yes | From @BotFather |
| `ANTHROPIC_API_KEY` | Yes | From console.anthropic.com |
| `TAVILY_API_KEY` | No | From app.tavily.com — enables web search |
| `USER_NAME` | No | Used in system prompt greeting (default: `there`) |
| `USER_TIMEZONE` | No | pytz timezone string (default: `UTC`) |
| `LOG_LEVEL` | No | Python logging level (default: `INFO`) |
| `TRIAL_EMAIL_LOCAL` | No | Email prefix for trial signup script |
| `TRIAL_EMAIL_DOMAIN` | No | Email domain (default: `gmail.com`) |
| `TRIAL_PASSWORD` | No | Password for trial accounts |
| `TRIAL_FIRST_NAME` | No | First name for trial signup |
| `TRIAL_LAST_NAME` | No | Last name for trial signup |
| `TRIAL_USERNAME_PREFIX` | No | Username prefix (default: `embyai`) |

---

## Development

```bash
pip install -r requirements-dev.txt
make test      # run tests
make lint      # ruff check
make format    # ruff format
```

---

## Requirements

- Python 3.11+
- A Telegram bot token (free, from @BotFather)
- An Anthropic API key
- A Google Cloud project with Calendar, Gmail, and Tasks APIs enabled (for Google integrations)
