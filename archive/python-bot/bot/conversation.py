import json
import aiosqlite
from storage.database import DB_PATH

MAX_TURNS = 40  # keep last 40 messages (20 exchanges) in the active window


def _is_tool_result_message(msg: dict) -> bool:
    """Return True if this is a user message that contains only tool_result blocks."""
    content = msg.get("content")
    if msg.get("role") != "user" or not isinstance(content, list):
        return False
    return all(
        (isinstance(block, dict) and block.get("type") == "tool_result")
        for block in content
    )


def _is_tool_use_message(msg: dict) -> bool:
    """Return True if this is an assistant message that contains any tool_use blocks."""
    content = msg.get("content")
    if msg.get("role") != "assistant" or not isinstance(content, list):
        return False
    return any(
        (isinstance(block, dict) and block.get("type") == "tool_use")
        for block in content
    )


def _sanitize(messages: list) -> list:
    """
    Strip leading messages that would produce an invalid conversation.
    The API requires that:
    - tool_result messages must be preceded by a tool_use message
    - Conversations must start with a user message (non-tool_result)
    """
    while messages:
        first = messages[0]
        # Drop leading tool_result user messages (orphaned results)
        if _is_tool_result_message(first):
            messages = messages[1:]
            continue
        # Drop leading assistant messages
        if first.get("role") == "assistant":
            messages = messages[1:]
            continue
        break

    # Also drop any tool_use assistant message at the end with no following tool_result
    while messages and _is_tool_use_message(messages[-1]):
        messages = messages[:-1]

    return messages


async def load_history(user_id: int) -> list:
    async with aiosqlite.connect(DB_PATH) as db:
        async with db.execute(
            "SELECT messages FROM conversations WHERE user_id = ?", (user_id,)
        ) as cursor:
            row = await cursor.fetchone()
            if row:
                return _sanitize(json.loads(row[0]))
            return []


async def save_history(user_id: int, messages: list):
    # Trim to MAX_TURNS, then sanitize to avoid storing a broken history
    trimmed = messages[-MAX_TURNS:] if len(messages) > MAX_TURNS else messages
    trimmed = _sanitize(trimmed)
    async with aiosqlite.connect(DB_PATH) as db:
        await db.execute(
            """
            INSERT INTO conversations (user_id, messages, updated_at)
            VALUES (?, ?, CURRENT_TIMESTAMP)
            ON CONFLICT(user_id) DO UPDATE SET
                messages = excluded.messages,
                updated_at = excluded.updated_at
            """,
            (user_id, json.dumps(trimmed)),
        )
        await db.commit()


async def clear_history(user_id: int):
    async with aiosqlite.connect(DB_PATH) as db:
        await db.execute(
            "INSERT INTO conversations (user_id, messages) VALUES (?, '[]') "
            "ON CONFLICT(user_id) DO UPDATE SET messages = '[]', updated_at = CURRENT_TIMESTAMP",
            (user_id,),
        )
        await db.commit()
