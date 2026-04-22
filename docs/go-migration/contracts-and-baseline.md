# Tool Contracts and Baseline Inventory

## Contract inventory

## `web_search`
- Schema source: `agent/tool_registry.py`
- Input:
  - `query` (required string)
  - `max_results` (optional integer, default 5, max 10)
- Output contract:
  - Success: markdown blocks joined by `---`
  - Empty: `No results found for '<query>'.`

## `save_memory`
- Input:
  - `key` (required string)
  - `value` (required string)
  - `category` (optional string default `general`)
- Output:
  - `Remembered: <key> = <value>`

## `recall_memory`
- Input:
  - `query` (required string)
- Output:
  - Matches: newline list of `[category] key: value`
  - No match: `No memories found matching '<query>'.`

## `delete_memory`
- Input:
  - `key` (required string)
- Output:
  - Deleted: `Memory '<key>' deleted.`
  - Missing: `No memory found with key '<key>'.`

## `list_memories`
- Input:
  - `category` (optional string)
- Output:
  - Entries: newline list of `[category] key: value`
  - Empty: `No memories stored yet.`

## Baseline behavior (Python path)
- Web search implementation: `tools/search_tool.py` via Tavily SDK.
- Memory implementation: `tools/memory_tool.py` with SQLite in `data/assistant.db`.
- Existing tests covering contracts:
  - `tests/test_tool_registry.py`
  - `tests/test_memory_tool.py`

## Baseline metrics collection plan
- Use a fixed corpus of representative tool calls.
- Capture per-call:
  - latency (ms)
  - success/failure
  - error type
- Compare Python-only vs Go-enabled (feature flags on), same corpus and environment.
