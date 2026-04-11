import aiosqlite
from storage.database import DB_PATH


async def save_memory(user_id: int, key: str, value: str, category: str = "general") -> str:
    async with aiosqlite.connect(DB_PATH) as db:
        # Upsert: if same user+key exists, update it
        await db.execute(
            """
            INSERT INTO memories (user_id, key, value, category)
            VALUES (?, ?, ?, ?)
            ON CONFLICT DO NOTHING
            """,
            (user_id, key, value, category),
        )
        # If it already existed, update the value
        await db.execute(
            """
            UPDATE memories SET value = ?, category = ?
            WHERE user_id = ? AND key = ?
            """,
            (value, category, user_id, key),
        )
        await db.commit()
    return f"Remembered: {key} = {value}"


async def recall_memory(user_id: int, query: str) -> str:
    async with aiosqlite.connect(DB_PATH) as db:
        async with db.execute(
            """
            SELECT key, value, category FROM memories
            WHERE user_id = ? AND (key LIKE ? OR value LIKE ?)
            ORDER BY created_at DESC
            """,
            (user_id, f"%{query}%", f"%{query}%"),
        ) as cursor:
            rows = await cursor.fetchall()

    if not rows:
        return f"No memories found matching '{query}'."
    return "\n".join(f"[{cat}] {k}: {v}" for k, v, cat in rows)


async def delete_memory(user_id: int, key: str) -> str:
    async with aiosqlite.connect(DB_PATH) as db:
        cursor = await db.execute(
            "DELETE FROM memories WHERE user_id = ? AND key = ?",
            (user_id, key),
        )
        await db.commit()
        if cursor.rowcount == 0:
            return f"No memory found with key '{key}'."
    return f"Memory '{key}' deleted."


async def list_memories(user_id: int, category: str | None = None) -> str:
    async with aiosqlite.connect(DB_PATH) as db:
        if category:
            async with db.execute(
                "SELECT key, value, category FROM memories WHERE user_id = ? AND category = ? ORDER BY created_at DESC",
                (user_id, category),
            ) as cursor:
                rows = await cursor.fetchall()
        else:
            async with db.execute(
                "SELECT key, value, category FROM memories WHERE user_id = ? ORDER BY category, created_at DESC",
                (user_id,),
            ) as cursor:
                rows = await cursor.fetchall()

    if not rows:
        return "No memories stored yet."
    return "\n".join(f"[{cat}] {k}: {v}" for k, v, cat in rows)
