# Adding a New Tool

This guide walks through adding a tool end-to-end. The example adds a `get_weather` tool.

---

## Step 1 — Implement the tool

Create `tools/weather_tool.py`:

```python
async def get_weather(city: str) -> str:
    # call your weather API here
    return f"Weather in {city}: 22°C, sunny"
```

Rules:
- Must be `async def` — the entire stack is async
- Must return a `str` — Claude receives this as the tool result
- Use `user_id: int` as a parameter if you need to scope data per user
- Raise exceptions freely — the agent loop catches them and reports to Claude as an error string

---

## Step 2 — Register the schema

Open `agent/tool_registry.py` and add two things:

**At the top — import:**
```python
from tools.weather_tool import get_weather
```

**In `TOOL_DEFINITIONS` — JSON schema:**
```python
{
    "name": "get_weather",
    "description": "Get current weather for a city. Use when the user asks about weather.",
    "input_schema": {
        "type": "object",
        "properties": {
            "city": {
                "type": "string",
                "description": "City name, e.g. 'Tel Aviv'",
            },
        },
        "required": ["city"],
    },
},
```

**The description is critical** — Claude decides whether and when to call the tool based entirely on this text. Be specific about when to use it.

---

## Step 3 — Add a dispatch case

In `dispatch()` at the bottom of `agent/tool_registry.py`:

```python
if tool_name == "get_weather":
    return await get_weather(tool_input["city"])
```

---

## Step 4 — Write tests

Add to `tests/test_tool_registry.py`:

```python
@pytest.mark.asyncio
async def test_dispatch_get_weather():
    with patch("agent.tool_registry.get_weather", new=AsyncMock(return_value="22°C")) as mock:
        result = await _dispatch("get_weather", {"city": "Tel Aviv"})
        mock.assert_called_once_with("Tel Aviv")
        assert result == "22°C"
```

Update the `test_all_tool_names_have_dispatch` set:
```python
dispatched_names = {
    ...,
    "get_weather",
}
```

---

## Step 5 — Restart the bot

```bash
# Ctrl+C to stop, then:
python main.py
```

The new tool is live immediately.

---

## Design guidelines for tool descriptions

Claude uses tool descriptions to decide **when** to call a tool, and the parameter descriptions to decide **what to pass**. Good descriptions are specific and include examples of user phrasing.

| Bad | Good |
|-----|------|
| "Gets weather" | "Get current weather for a city. Use when user asks about weather, temperature, or forecast." |
| "city: a city" | "city: City name, e.g. 'Tel Aviv' or 'New York'" |

## Irreversible actions

For tools that send emails, delete events, or perform any irreversible action, add this to the description:

```
"Always confirm the details with the user before calling this."
```

Claude will ask for confirmation before executing.

---

## Tools that need Google auth

Import `get_google_credentials` from `auth/google_auth` and call `build()`:

```python
from googleapiclient.discovery import build
from auth.google_auth import get_google_credentials

def _service():
    return build("your_api", "v1", credentials=get_google_credentials())
```

The auth is shared — if the user has already authorized Calendar, Gmail, and Tasks scopes are already granted.
