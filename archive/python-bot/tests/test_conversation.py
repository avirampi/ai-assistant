"""
Tests for bot/conversation.py — especially the _sanitize() logic.

These are pure unit tests: no database, no external calls.
"""
import pytest
from bot.conversation import _sanitize, save_history, load_history, clear_history


# ---------------------------------------------------------------------------
# _sanitize() — pure logic, no DB needed
# ---------------------------------------------------------------------------

def _user(content):
    return {"role": "user", "content": content}

def _assistant(content):
    return {"role": "assistant", "content": content}

def _tool_result(tool_use_id="tu_1"):
    return _user([{"type": "tool_result", "tool_use_id": tool_use_id, "content": "ok"}])

def _tool_use(tool_use_id="tu_1"):
    return _assistant([{"type": "tool_use", "id": tool_use_id, "name": "web_search", "input": {}}])


class TestSanitize:
    def test_empty_list(self):
        assert _sanitize([]) == []

    def test_clean_conversation_unchanged(self):
        msgs = [_user("hello"), _assistant("hi")]
        assert _sanitize(msgs) == msgs

    def test_drops_leading_tool_result(self):
        msgs = [_tool_result(), _user("hello"), _assistant("hi")]
        result = _sanitize(msgs)
        assert result == [_user("hello"), _assistant("hi")]

    def test_drops_multiple_leading_tool_results(self):
        msgs = [_tool_result("tu_1"), _tool_result("tu_2"), _user("hello")]
        result = _sanitize(msgs)
        assert result == [_user("hello")]

    def test_drops_leading_assistant_message(self):
        msgs = [_assistant("hi"), _user("hello"), _assistant("world")]
        result = _sanitize(msgs)
        assert result == [_user("hello"), _assistant("world")]

    def test_drops_trailing_tool_use_without_result(self):
        msgs = [_user("hello"), _tool_use()]
        result = _sanitize(msgs)
        assert result == [_user("hello")]

    def test_keeps_valid_tool_exchange(self):
        msgs = [
            _user("search for x"),
            _tool_use("tu_1"),
            _tool_result("tu_1"),
            _assistant("here are results"),
        ]
        assert _sanitize(msgs) == msgs

    def test_all_garbage_returns_empty(self):
        msgs = [_tool_result(), _assistant("hi")]
        assert _sanitize(msgs) == []


# ---------------------------------------------------------------------------
# save_history / load_history / clear_history — need DB fixture
# ---------------------------------------------------------------------------

USER_ID = 42


@pytest.mark.asyncio
async def test_save_and_load(memory_db):
    msgs = [_user("hello"), _assistant("hi")]
    await save_history(USER_ID, msgs)
    loaded = await load_history(USER_ID)
    assert len(loaded) == 2
    assert loaded[0]["role"] == "user"


@pytest.mark.asyncio
async def test_load_empty_returns_empty(memory_db):
    result = await load_history(USER_ID)
    assert result == []


@pytest.mark.asyncio
async def test_clear_history(memory_db):
    await save_history(USER_ID, [_user("hello")])
    await clear_history(USER_ID)
    result = await load_history(USER_ID)
    assert result == []


@pytest.mark.asyncio
async def test_history_trimmed_to_max_turns(memory_db):
    from bot.conversation import MAX_TURNS
    msgs = [_user(f"msg {i}") for i in range(MAX_TURNS + 10)]
    await save_history(USER_ID, msgs)
    loaded = await load_history(USER_ID)
    assert len(loaded) <= MAX_TURNS


@pytest.mark.asyncio
async def test_corrupted_history_sanitized_on_load(memory_db):
    """Orphaned tool_result at start of history should be stripped on load."""
    import json
    import aiosqlite
    from storage.database import DB_PATH

    # Write corrupt history directly to DB, bypassing save_history's sanitize
    bad = [_tool_result("orphan"), _user("hello"), _assistant("hi")]
    async with aiosqlite.connect(DB_PATH) as db:
        await db.execute(
            "INSERT INTO conversations (user_id, messages) VALUES (?, ?)",
            (USER_ID, json.dumps(bad)),
        )
        await db.commit()

    loaded = await load_history(USER_ID)
    # The orphaned tool_result should be gone
    assert loaded[0]["role"] == "user"
    assert loaded[0]["content"] == "hello"
