# Rollback Runbook — Go → Python Telegram Bot

Use this when the Go `agentsvc` is misbehaving in staging or production and you need to restore the Python bot quickly.

---

## Trigger criteria (roll back if any apply)

| Symptom | How to detect |
|---------|---------------|
| Bot stops responding to Telegram messages | Send a message; no reply after 30 s |
| Conversation history corrupted (wrong user sees wrong history) | Test with two Telegram accounts |
| Tool calls silently failing (calendar/search/memory returning empty) | Send "remember test123", then "what did I ask you to remember?" |
| Crash loop / agentsvc process exits repeatedly | `ps aux \| grep agentsvc`; check logs |
| High error rate in logs | `grep "ERROR\|FATAL" agentsvc.log \| tail -50` |

---

## Fast rollback — Python bot only (< 2 min)

> Use this when only the Telegram-facing layer is broken.
> memorysvc/searchsvc can stay running — they are stateless and share the same SQLite DB.

1. **Kill agentsvc**
   ```bash
   pkill -f agentsvc   # Linux/Mac
   # Windows: taskkill /IM agentsvc.exe /F
   ```

2. **Start the Python bot** (it reads `TELEGRAM_BOT_TOKEN` from `.env`)
   ```bash
   cd /path/to/ai-assistant
   source .venv/bin/activate          # Linux/Mac
   # .venv\Scripts\activate           # Windows
   python main.py
   ```

3. **Verify** — send a Telegram message; confirm reply arrives.

4. **Disable Go feature flags** (prevents accidental re-routing through Go services)
   In `.env`:
   ```
   GO_SERVICES_ENABLED=false
   GO_MEMORY_ENABLED=false
   GO_WEB_SEARCH_ENABLED=false
   ```
   Restart `python main.py`.

---

## Full rollback — all Go services (< 5 min)

> Use this when memorysvc or searchsvc are also broken.

1. Kill all Go services:
   ```bash
   pkill -f agentsvc
   pkill -f memorysvc
   pkill -f searchsvc
   ```

2. Start Python bot with Go flags disabled:
   ```bash
   GO_SERVICES_ENABLED=false \
   GO_MEMORY_ENABLED=false \
   GO_WEB_SEARCH_ENABLED=false \
   python main.py
   ```

3. Verify core tools work end-to-end:
   - Memory: "remember rollback test" → "what did I ask you to remember?"
   - Search: "search for today's Go news"
   - Calendar: "what's on my calendar today?"

---

## Data integrity check after rollback

The SQLite database (`data/assistant.db`) is shared by both Python and Go.
Both use the same schema and JSON conversation format — there is no migration needed.

If you suspect conversation corruption:

```bash
sqlite3 data/assistant.db "SELECT user_id, length(messages) FROM conversations;"
```

A corrupt entry will have `length(messages)` that is 0 or abnormally large (> 500 KB).
To wipe a specific user's history (they can `/clear` themselves via Telegram):

```bash
sqlite3 data/assistant.db "DELETE FROM conversations WHERE user_id = <id>;"
```

---

## Re-enabling Go after investigation

Once the root cause is fixed and validated:

1. Re-run gates:
   ```bash
   cd go-services && go test ./... && go vet ./...
   cd .. && python -m pytest -q
   ```

2. Re-run parity smoke:
   ```bash
   GO_SERVICES_ENABLED=true GO_MEMORY_ENABLED=true \
   GO_MEMORY_URL=http://localhost:8082 \
   PYTHONPATH=. python scripts/go_parity_smoke.py --memory-only --require-go
   ```

3. Re-start services in order: memorysvc → searchsvc → toolsvc → agentsvc.

4. Soak for at least 1 hour before re-enabling fully.
