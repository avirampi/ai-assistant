from datetime import datetime, timezone
from googleapiclient.discovery import build
from auth.google_auth import get_google_credentials


def _service():
    return build("calendar", "v3", credentials=get_google_credentials())


async def get_upcoming_events(max_results: int = 10) -> str:
    service = _service()
    now = datetime.now(timezone.utc).isoformat()

    events_result = (
        service.events()
        .list(
            calendarId="primary",
            timeMin=now,
            maxResults=max_results,
            singleEvents=True,
            orderBy="startTime",
        )
        .execute()
    )
    events = events_result.get("items", [])

    if not events:
        return "No upcoming events found."

    lines = []
    for e in events:
        start = e["start"].get("dateTime", e["start"].get("date", ""))
        summary = e.get("summary", "No title")
        location = e.get("location", "")
        event_id = e["id"]
        loc_str = f" @ {location}" if location else ""
        lines.append(f"[{event_id}] {start} — {summary}{loc_str}")

    return "\n".join(lines)


async def create_event(
    summary: str,
    start: str,
    end: str,
    description: str = "",
    location: str = "",
    attendees: list[str] | None = None,
) -> str:
    """
    Create a calendar event.
    start/end should be ISO 8601 strings, e.g. '2026-04-15T10:00:00+03:00'
    attendees is a list of email addresses to invite.
    """
    service = _service()
    body = {
        "summary": summary,
        "start": {"dateTime": start},
        "end": {"dateTime": end},
    }
    if description:
        body["description"] = description
    if location:
        body["location"] = location
    if attendees:
        body["attendees"] = [{"email": email} for email in attendees]

    event = service.events().insert(
        calendarId="primary",
        body=body,
        sendUpdates="all",  # sends invite emails to attendees
    ).execute()
    return f"Event created: {event.get('htmlLink', event['id'])}"


async def update_event(
    event_id: str,
    summary: str | None = None,
    start: str | None = None,
    end: str | None = None,
    description: str | None = None,
    location: str | None = None,
    attendees: list[str] | None = None,
) -> str:
    service = _service()
    event = service.events().get(calendarId="primary", eventId=event_id).execute()

    if summary is not None:
        event["summary"] = summary
    if start is not None:
        event["start"] = {"dateTime": start}
    if end is not None:
        event["end"] = {"dateTime": end}
    if description is not None:
        event["description"] = description
    if location is not None:
        event["location"] = location
    if attendees is not None:
        # Merge with existing attendees, avoiding duplicates
        existing = {a["email"] for a in event.get("attendees", [])}
        new_attendees = [{"email": e} for e in attendees if e not in existing]
        event["attendees"] = event.get("attendees", []) + new_attendees

    updated = (
        service.events()
        .update(calendarId="primary", eventId=event_id, body=event, sendUpdates="all")
        .execute()
    )
    return f"Event updated: {updated.get('summary', event_id)}"


async def delete_event(event_id: str) -> str:
    service = _service()
    service.events().delete(calendarId="primary", eventId=event_id).execute()
    return f"Event {event_id} deleted."
