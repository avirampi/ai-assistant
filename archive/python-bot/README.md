# Archived: Python Telegram Bot

This directory contains the original Python implementation of the AI assistant Telegram bot, archived when the Go rewrite (`go-services/`) went live on 2026-04-22.

## What's here

| Path | What it was |
|------|-------------|
| `main.py` | Entry point — started the python-telegram-bot app |
| `bot/telegram_handler.py` | Telegram command + message handlers |
| `bot/conversation.py` | SQLite conversation history (load/save/clear) |
| `agent/claude_client.py` | Claude tool-use loop (`run_agent`) |
| `agent/system_prompt.py` | System prompt builder |
| `agent/tool_registry.py` | Tool definitions + dispatch (with Go feature-flag routing) |
| `tools/go_bridge.py` | HTTP bridge used during the hybrid migration phase |
| `tools/memory_tool.py` | SQLite memory tool (replaced by Go memorysvc) |
| `tools/search_tool.py` | Tavily web search tool (replaced by Go searchsvc) |
| `tests/` | Unit tests for the above |

## What replaced it

The Go implementation in `go-services/cmd/agentsvc` is now the live Telegram bot.
Google tools (Calendar, Gmail, Tasks) are still served by `tools/toolsvc.py` over HTTP.

## Do not delete

Keep this archive for reference and rollback context.
See `docs/go-migration/rollback-runbook.md` for rollback instructions.
