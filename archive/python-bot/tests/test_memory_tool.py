"""
Tests for tools/memory_tool.py — requires the memory_db fixture (isolated SQLite).
"""
import pytest
from tools.memory_tool import save_memory, recall_memory, list_memories, delete_memory

USER_ID = 99


@pytest.mark.asyncio
async def test_save_and_recall(memory_db):
    await save_memory(USER_ID, "favorite_color", "blue", "preferences")
    result = await recall_memory(USER_ID, "color")
    assert "blue" in result
    assert "favorite_color" in result


@pytest.mark.asyncio
async def test_recall_no_match(memory_db):
    result = await recall_memory(USER_ID, "nonexistent_xyz")
    assert "No memories found" in result


@pytest.mark.asyncio
async def test_save_overwrites_existing_key(memory_db):
    await save_memory(USER_ID, "city", "Tel Aviv")
    await save_memory(USER_ID, "city", "Jerusalem")
    result = await recall_memory(USER_ID, "city")
    assert "Jerusalem" in result
    assert "Tel Aviv" not in result


@pytest.mark.asyncio
async def test_list_memories_all(memory_db):
    await save_memory(USER_ID, "name", "Avir", "personal")
    await save_memory(USER_ID, "theme", "dark", "preferences")
    result = await list_memories(USER_ID)
    assert "name" in result
    assert "theme" in result


@pytest.mark.asyncio
async def test_list_memories_by_category(memory_db):
    await save_memory(USER_ID, "name", "Avir", "personal")
    await save_memory(USER_ID, "theme", "dark", "preferences")
    result = await list_memories(USER_ID, category="personal")
    assert "name" in result
    assert "theme" not in result


@pytest.mark.asyncio
async def test_list_memories_empty(memory_db):
    result = await list_memories(USER_ID)
    assert "No memories" in result


@pytest.mark.asyncio
async def test_delete_memory(memory_db):
    await save_memory(USER_ID, "temp_key", "temp_value")
    result = await delete_memory(USER_ID, "temp_key")
    assert "deleted" in result.lower()

    recalled = await recall_memory(USER_ID, "temp_key")
    assert "No memories found" in recalled


@pytest.mark.asyncio
async def test_delete_nonexistent_memory(memory_db):
    result = await delete_memory(USER_ID, "does_not_exist")
    assert "No memory found" in result


@pytest.mark.asyncio
async def test_memories_are_user_scoped(memory_db):
    """Memories for one user must not appear for another."""
    await save_memory(USER_ID, "secret", "my secret")
    other_result = await recall_memory(USER_ID + 1, "secret")
    assert "No memories found" in other_result
