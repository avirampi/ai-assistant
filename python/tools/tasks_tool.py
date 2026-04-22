from googleapiclient.discovery import build

from auth.google_auth import get_google_credentials


def _service():
    return build("tasks", "v1", credentials=get_google_credentials())


def _default_tasklist(service) -> str:
    """Return the ID of the user's primary task list."""
    lists = service.tasklists().list(maxResults=1).execute()
    items = lists.get("items", [])
    if not items:
        raise RuntimeError("No task lists found.")
    return items[0]["id"]


async def get_tasks(include_completed: bool = False) -> str:
    service = _service()
    tasklist_id = _default_tasklist(service)

    result = service.tasks().list(
        tasklist=tasklist_id,
        showCompleted=include_completed,
        showHidden=include_completed,
    ).execute()

    tasks = result.get("items", [])
    if not tasks:
        return "No tasks found."

    lines = []
    for t in tasks:
        status = "✓" if t.get("status") == "completed" else "○"
        due = f" (due {t['due'][:10]})" if t.get("due") else ""
        notes = f"\n  {t['notes']}" if t.get("notes") else ""
        lines.append(f"[{t['id']}] {status} {t['title']}{due}{notes}")

    return "\n".join(lines)


async def create_task(title: str, notes: str = "", due: str = "") -> str:
    """
    Create a task.
    due should be an RFC 3339 timestamp, e.g. '2026-04-15T00:00:00.000Z'
    """
    service = _service()
    tasklist_id = _default_tasklist(service)

    body = {"title": title}
    if notes:
        body["notes"] = notes
    if due:
        body["due"] = due

    task = service.tasks().insert(tasklist=tasklist_id, body=body).execute()
    return f"Task created: {task['title']} (id: {task['id']})"


async def complete_task(task_id: str) -> str:
    service = _service()
    tasklist_id = _default_tasklist(service)

    task = service.tasks().get(tasklist=tasklist_id, task=task_id).execute()
    task["status"] = "completed"

    updated = service.tasks().update(
        tasklist=tasklist_id, task=task_id, body=task
    ).execute()
    return f"Task completed: {updated['title']}"


async def delete_task(task_id: str) -> str:
    service = _service()
    tasklist_id = _default_tasklist(service)
    service.tasks().delete(tasklist=tasklist_id, task=task_id).execute()
    return f"Task {task_id} deleted."
