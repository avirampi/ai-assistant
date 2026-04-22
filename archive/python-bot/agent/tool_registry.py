"""
Central registry for all Claude tools.
To add a new tool:
  1. Implement it in tools/your_tool.py
  2. Import and add its definition to TOOL_DEFINITIONS
  3. Add a dispatch case in dispatch()
"""

from __future__ import annotations

from tools.memory_tool import save_memory, recall_memory, list_memories, delete_memory
from tools.search_tool import web_search
from tools.go_bridge import (
    delete_memory_via_go,
    go_memory_enabled,
    go_services_enabled,
    go_web_search_enabled,
    list_memories_via_go,
    recall_memory_via_go,
    save_memory_via_go,
    web_search_via_go,
)
from tools.calendar_tool import get_upcoming_events, create_event, update_event, delete_event
from tools.gmail_tool import search_emails, read_email, send_email, create_draft
from tools.tasks_tool import get_tasks, create_task, complete_task, delete_task

TOOL_DEFINITIONS: list[dict] = [
    {
        "name": "save_memory",
        "description": "Save a fact or piece of information about the user for future reference.",
        "input_schema": {
            "type": "object",
            "properties": {
                "key": {
                    "type": "string",
                    "description": "Short label for the memory, e.g. 'favorite_color' or 'wife_name'",
                },
                "value": {
                    "type": "string",
                    "description": "The value to remember",
                },
                "category": {
                    "type": "string",
                    "description": "Optional category to group memories, e.g. 'personal', 'preferences', 'work'",
                },
            },
            "required": ["key", "value"],
        },
    },
    {
        "name": "recall_memory",
        "description": "Search saved memories by keyword. Use this to look up facts you've stored about the user.",
        "input_schema": {
            "type": "object",
            "properties": {
                "query": {
                    "type": "string",
                    "description": "Keyword to search for in memory keys and values",
                },
            },
            "required": ["query"],
        },
    },
    {
        "name": "web_search",
        "description": "Search the web for current information, news, weather, facts, or anything that may have changed recently.",
        "input_schema": {
            "type": "object",
            "properties": {
                "query": {
                    "type": "string",
                    "description": "The search query",
                },
                "max_results": {
                    "type": "integer",
                    "description": "Number of results to return (default 5, max 10)",
                },
            },
            "required": ["query"],
        },
    },
    {
        "name": "get_upcoming_events",
        "description": "Get the user's upcoming Google Calendar events.",
        "input_schema": {
            "type": "object",
            "properties": {
                "max_results": {
                    "type": "integer",
                    "description": "Maximum number of events to return (default 10)",
                },
            },
            "required": [],
        },
    },
    {
        "name": "create_event",
        "description": "Create a new event on the user's Google Calendar. Always confirm the details with the user before calling this.",
        "input_schema": {
            "type": "object",
            "properties": {
                "summary": {"type": "string", "description": "Event title"},
                "start": {"type": "string", "description": "Start time as ISO 8601, e.g. '2026-04-15T10:00:00+03:00'"},
                "end": {"type": "string", "description": "End time as ISO 8601, e.g. '2026-04-15T11:00:00+03:00'"},
                "description": {"type": "string", "description": "Optional event description"},
                "location": {"type": "string", "description": "Optional location"},
                "attendees": {
                    "type": "array",
                    "items": {"type": "string"},
                    "description": "List of email addresses to invite. They will receive an invitation email.",
                },
            },
            "required": ["summary", "start", "end"],
        },
    },
    {
        "name": "update_event",
        "description": "Update an existing Google Calendar event by its ID. Use get_upcoming_events to find the event ID first.",
        "input_schema": {
            "type": "object",
            "properties": {
                "event_id": {"type": "string", "description": "The event ID from get_upcoming_events"},
                "summary": {"type": "string", "description": "New event title"},
                "start": {"type": "string", "description": "New start time as ISO 8601"},
                "end": {"type": "string", "description": "New end time as ISO 8601"},
                "description": {"type": "string", "description": "New description"},
                "location": {"type": "string", "description": "New location"},
                "attendees": {
                    "type": "array",
                    "items": {"type": "string"},
                    "description": "Email addresses to add as attendees. Merges with existing attendees.",
                },
            },
            "required": ["event_id"],
        },
    },
    {
        "name": "delete_event",
        "description": "Delete a Google Calendar event by its ID. Always confirm with the user before calling this.",
        "input_schema": {
            "type": "object",
            "properties": {
                "event_id": {"type": "string", "description": "The event ID to delete"},
            },
            "required": ["event_id"],
        },
    },
    {
        "name": "search_emails",
        "description": "Search Gmail messages. Supports Gmail search operators like 'from:', 'subject:', 'is:unread', 'after:2026/01/01'.",
        "input_schema": {
            "type": "object",
            "properties": {
                "query": {"type": "string", "description": "Gmail search query"},
                "max_results": {"type": "integer", "description": "Max emails to return (default 10)"},
            },
            "required": ["query"],
        },
    },
    {
        "name": "read_email",
        "description": "Read the full content of an email by its message ID (from search_emails).",
        "input_schema": {
            "type": "object",
            "properties": {
                "message_id": {"type": "string", "description": "The email message ID"},
            },
            "required": ["message_id"],
        },
    },
    {
        "name": "send_email",
        "description": "Send an email. Always confirm the recipient, subject, and body with the user before sending.",
        "input_schema": {
            "type": "object",
            "properties": {
                "to": {"type": "string", "description": "Recipient email address"},
                "subject": {"type": "string", "description": "Email subject"},
                "body": {"type": "string", "description": "Email body (plain text)"},
                "reply_to_id": {"type": "string", "description": "Optional message ID to reply to (keeps thread)"},
            },
            "required": ["to", "subject", "body"],
        },
    },
    {
        "name": "create_draft",
        "description": "Save an email as a draft in Gmail without sending it.",
        "input_schema": {
            "type": "object",
            "properties": {
                "to": {"type": "string", "description": "Recipient email address"},
                "subject": {"type": "string", "description": "Email subject"},
                "body": {"type": "string", "description": "Email body (plain text)"},
            },
            "required": ["to", "subject", "body"],
        },
    },
    {
        "name": "get_tasks",
        "description": "Get the user's Google Tasks list.",
        "input_schema": {
            "type": "object",
            "properties": {
                "include_completed": {"type": "boolean", "description": "Include completed tasks (default false)"},
            },
            "required": [],
        },
    },
    {
        "name": "create_task",
        "description": "Create a new task in Google Tasks.",
        "input_schema": {
            "type": "object",
            "properties": {
                "title": {"type": "string", "description": "Task title"},
                "notes": {"type": "string", "description": "Optional task notes"},
                "due": {"type": "string", "description": "Optional due date as RFC 3339, e.g. '2026-04-15T00:00:00.000Z'"},
            },
            "required": ["title"],
        },
    },
    {
        "name": "complete_task",
        "description": "Mark a task as completed by its ID (from get_tasks).",
        "input_schema": {
            "type": "object",
            "properties": {
                "task_id": {"type": "string", "description": "The task ID"},
            },
            "required": ["task_id"],
        },
    },
    {
        "name": "delete_task",
        "description": "Delete a task by its ID. Confirm with the user before deleting.",
        "input_schema": {
            "type": "object",
            "properties": {
                "task_id": {"type": "string", "description": "The task ID to delete"},
            },
            "required": ["task_id"],
        },
    },
    {
        "name": "delete_memory",
        "description": "Delete a saved memory by its key. Use when the user asks to forget something.",
        "input_schema": {
            "type": "object",
            "properties": {
                "key": {"type": "string", "description": "The memory key to delete"},
            },
            "required": ["key"],
        },
    },
    {
        "name": "list_memories",
        "description": "List all saved memories, optionally filtered by category.",
        "input_schema": {
            "type": "object",
            "properties": {
                "category": {
                    "type": "string",
                    "description": "Optional category filter, e.g. 'personal', 'preferences', 'work'",
                },
            },
            "required": [],
        },
    },
]


async def dispatch(tool_name: str, tool_input: dict, user_id: int) -> str:
    """Route a tool call from Claude to the correct handler."""
    if tool_name == "get_upcoming_events":
        return await get_upcoming_events(tool_input.get("max_results", 10))
    if tool_name == "create_event":
        return await create_event(
            tool_input["summary"],
            tool_input["start"],
            tool_input["end"],
            tool_input.get("description", ""),
            tool_input.get("location", ""),
            tool_input.get("attendees"),
        )
    if tool_name == "update_event":
        return await update_event(
            tool_input["event_id"],
            tool_input.get("summary"),
            tool_input.get("start"),
            tool_input.get("end"),
            tool_input.get("description"),
            tool_input.get("location"),
            tool_input.get("attendees"),
        )
    if tool_name == "delete_event":
        return await delete_event(tool_input["event_id"])
    if tool_name == "search_emails":
        return await search_emails(tool_input["query"], tool_input.get("max_results", 10))
    if tool_name == "read_email":
        return await read_email(tool_input["message_id"])
    if tool_name == "send_email":
        return await send_email(
            tool_input["to"],
            tool_input["subject"],
            tool_input["body"],
            tool_input.get("reply_to_id", ""),
        )
    if tool_name == "create_draft":
        return await create_draft(tool_input["to"], tool_input["subject"], tool_input["body"])
    if tool_name == "get_tasks":
        return await get_tasks(tool_input.get("include_completed", False))
    if tool_name == "create_task":
        return await create_task(
            tool_input["title"],
            tool_input.get("notes", ""),
            tool_input.get("due", ""),
        )
    if tool_name == "complete_task":
        return await complete_task(tool_input["task_id"])
    if tool_name == "delete_task":
        return await delete_task(tool_input["task_id"])
    if tool_name == "web_search":
        if go_services_enabled() and go_web_search_enabled():
            try:
                return await web_search_via_go(
                    tool_input["query"],
                    tool_input.get("max_results", 5),
                )
            except RuntimeError:
                # Fail open to Python implementation for safe rollback.
                pass
        return await web_search(
            tool_input["query"],
            tool_input.get("max_results", 5),
        )
    if tool_name == "save_memory":
        if go_services_enabled() and go_memory_enabled():
            try:
                return await save_memory_via_go(
                    user_id,
                    tool_input["key"],
                    tool_input["value"],
                    tool_input.get("category", "general"),
                )
            except RuntimeError:
                pass
        return await save_memory(
            user_id,
            tool_input["key"],
            tool_input["value"],
            tool_input.get("category", "general"),
        )
    if tool_name == "recall_memory":
        if go_services_enabled() and go_memory_enabled():
            try:
                return await recall_memory_via_go(user_id, tool_input["query"])
            except RuntimeError:
                pass
        return await recall_memory(user_id, tool_input["query"])
    if tool_name == "delete_memory":
        if go_services_enabled() and go_memory_enabled():
            try:
                return await delete_memory_via_go(user_id, tool_input["key"])
            except RuntimeError:
                pass
        return await delete_memory(user_id, tool_input["key"])
    if tool_name == "list_memories":
        if go_services_enabled() and go_memory_enabled():
            try:
                return await list_memories_via_go(user_id, tool_input.get("category"))
            except RuntimeError:
                pass
        return await list_memories(user_id, tool_input.get("category"))

    return f"Tool '{tool_name}' is not yet implemented."
