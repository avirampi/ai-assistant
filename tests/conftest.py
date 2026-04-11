"""
Shared pytest fixtures.
"""
import pytest
import pytest_asyncio
from pathlib import Path


@pytest_asyncio.fixture
async def memory_db(tmp_path: Path, monkeypatch):
    """
    Provides an isolated SQLite database for memory tool tests.
    Patches DB_PATH in both storage.database and tools.memory_tool
    so no test ever touches data/assistant.db.
    """
    db_path = tmp_path / "test_assistant.db"

    monkeypatch.setattr("storage.database.DB_PATH", db_path)
    monkeypatch.setattr("tools.memory_tool.DB_PATH", db_path)
    monkeypatch.setattr("bot.conversation.DB_PATH", db_path)

    from storage.database import init_db
    await init_db()

    return db_path
