"""
Tests for agent/tool_registry.py — dispatch routing.

All actual tool functions are mocked so these tests verify routing only,
not the underlying tool implementations.
"""
import pytest
from unittest.mock import AsyncMock, patch

USER_ID = 1


async def _dispatch(name, input_):
    from agent.tool_registry import dispatch
    return await dispatch(name, input_, USER_ID)


@pytest.mark.asyncio
async def test_dispatch_web_search():
    with patch("agent.tool_registry.web_search", new=AsyncMock(return_value="results")) as mock:
        result = await _dispatch("web_search", {"query": "test"})
        mock.assert_called_once_with("test", 5)
        assert result == "results"


@pytest.mark.asyncio
async def test_dispatch_web_search_custom_max():
    with patch("agent.tool_registry.web_search", new=AsyncMock(return_value="r")) as mock:
        await _dispatch("web_search", {"query": "x", "max_results": 3})
        mock.assert_called_once_with("x", 3)


@pytest.mark.asyncio
async def test_dispatch_web_search_go_enabled(monkeypatch):
    monkeypatch.setenv("GO_SERVICES_ENABLED", "true")
    monkeypatch.setenv("GO_WEB_SEARCH_ENABLED", "true")
    with patch("agent.tool_registry.web_search_via_go", new=AsyncMock(return_value="go-results")) as go_mock:
        with patch("agent.tool_registry.web_search", new=AsyncMock(return_value="py-results")) as py_mock:
            result = await _dispatch("web_search", {"query": "test"})
            go_mock.assert_called_once_with("test", 5)
            py_mock.assert_not_called()
            assert result == "go-results"


@pytest.mark.asyncio
async def test_dispatch_web_search_go_fallback(monkeypatch):
    monkeypatch.setenv("GO_SERVICES_ENABLED", "true")
    monkeypatch.setenv("GO_WEB_SEARCH_ENABLED", "true")
    with patch("agent.tool_registry.web_search_via_go", new=AsyncMock(side_effect=RuntimeError("down"))):
        with patch("agent.tool_registry.web_search", new=AsyncMock(return_value="py-results")) as py_mock:
            result = await _dispatch("web_search", {"query": "test"})
            py_mock.assert_called_once_with("test", 5)
            assert result == "py-results"


@pytest.mark.asyncio
async def test_dispatch_save_memory():
    with patch("agent.tool_registry.save_memory", new=AsyncMock(return_value="Saved")) as mock:
        result = await _dispatch("save_memory", {"key": "k", "value": "v", "category": "personal"})
        mock.assert_called_once_with(USER_ID, "k", "v", "personal")
        assert result == "Saved"


@pytest.mark.asyncio
async def test_dispatch_save_memory_default_category():
    with patch("agent.tool_registry.save_memory", new=AsyncMock(return_value="Saved")) as mock:
        await _dispatch("save_memory", {"key": "k", "value": "v"})
        mock.assert_called_once_with(USER_ID, "k", "v", "general")


@pytest.mark.asyncio
async def test_dispatch_memory_go_enabled(monkeypatch):
    monkeypatch.setenv("GO_SERVICES_ENABLED", "true")
    monkeypatch.setenv("GO_MEMORY_ENABLED", "true")
    with patch("agent.tool_registry.save_memory_via_go", new=AsyncMock(return_value="go-saved")) as go_mock:
        with patch("agent.tool_registry.save_memory", new=AsyncMock(return_value="py-saved")) as py_mock:
            result = await _dispatch("save_memory", {"key": "k", "value": "v"})
            go_mock.assert_called_once_with(USER_ID, "k", "v", "general")
            py_mock.assert_not_called()
            assert result == "go-saved"


@pytest.mark.asyncio
async def test_dispatch_memory_go_fallback(monkeypatch):
    monkeypatch.setenv("GO_SERVICES_ENABLED", "true")
    monkeypatch.setenv("GO_MEMORY_ENABLED", "true")
    with patch("agent.tool_registry.recall_memory_via_go", new=AsyncMock(side_effect=RuntimeError("down"))):
        with patch("agent.tool_registry.recall_memory", new=AsyncMock(return_value="py-recall")) as py_mock:
            result = await _dispatch("recall_memory", {"query": "color"})
            py_mock.assert_called_once_with(USER_ID, "color")
            assert result == "py-recall"


@pytest.mark.asyncio
async def test_dispatch_recall_memory():
    with patch("agent.tool_registry.recall_memory", new=AsyncMock(return_value="Found")) as mock:
        result = await _dispatch("recall_memory", {"query": "color"})
        mock.assert_called_once_with(USER_ID, "color")
        assert result == "Found"


@pytest.mark.asyncio
async def test_dispatch_delete_memory():
    with patch("agent.tool_registry.delete_memory", new=AsyncMock(return_value="Deleted")) as mock:
        result = await _dispatch("delete_memory", {"key": "old_key"})
        mock.assert_called_once_with(USER_ID, "old_key")
        assert result == "Deleted"


@pytest.mark.asyncio
async def test_dispatch_list_memories():
    with patch("agent.tool_registry.list_memories", new=AsyncMock(return_value="List")) as mock:
        await _dispatch("list_memories", {"category": "work"})
        mock.assert_called_once_with(USER_ID, "work")


@pytest.mark.asyncio
async def test_dispatch_get_upcoming_events():
    with patch("agent.tool_registry.get_upcoming_events", new=AsyncMock(return_value="Events")) as mock:
        await _dispatch("get_upcoming_events", {"max_results": 5})
        mock.assert_called_once_with(5)


@pytest.mark.asyncio
async def test_dispatch_create_event_with_attendees():
    with patch("agent.tool_registry.create_event", new=AsyncMock(return_value="Created")) as mock:
        await _dispatch("create_event", {
            "summary": "Meeting",
            "start": "2026-04-15T10:00:00+03:00",
            "end": "2026-04-15T11:00:00+03:00",
            "attendees": ["a@b.com"],
        })
        mock.assert_called_once_with("Meeting", "2026-04-15T10:00:00+03:00", "2026-04-15T11:00:00+03:00", "", "", ["a@b.com"])


@pytest.mark.asyncio
async def test_dispatch_unknown_tool():
    result = await _dispatch("does_not_exist", {})
    assert "not yet implemented" in result


@pytest.mark.asyncio
async def test_all_tool_names_have_dispatch():
    """Every tool defined in TOOL_DEFINITIONS must have a dispatch case (no silent no-ops)."""
    from agent.tool_registry import TOOL_DEFINITIONS
    defined_names = {t["name"] for t in TOOL_DEFINITIONS}
    # These are the ones we know are dispatched — update this set when adding tools
    dispatched_names = {
        "web_search", "save_memory", "recall_memory", "delete_memory", "list_memories",
        "get_upcoming_events", "create_event", "update_event", "delete_event",
        "search_emails", "read_email", "send_email", "create_draft",
        "get_tasks", "create_task", "complete_task", "delete_task",
    }
    missing = defined_names - dispatched_names
    assert not missing, f"Tools defined but not accounted for in test: {missing}"
