import base64
from email.mime.multipart import MIMEMultipart
from email.mime.text import MIMEText

from googleapiclient.discovery import build

from auth.google_auth import get_google_credentials


def _service():
    return build("gmail", "v1", credentials=get_google_credentials())


def _decode_body(payload: dict) -> str:
    """Recursively extract plain text from a message payload."""
    mime_type = payload.get("mimeType", "")
    if mime_type == "text/plain":
        data = payload.get("body", {}).get("data", "")
        if data:
            return base64.urlsafe_b64decode(data + "==").decode("utf-8", errors="replace")
    if mime_type.startswith("multipart/"):
        for part in payload.get("parts", []):
            text = _decode_body(part)
            if text:
                return text
    return ""


async def search_emails(query: str, max_results: int = 10) -> str:
    service = _service()
    result = service.users().messages().list(
        userId="me", q=query, maxResults=max_results
    ).execute()

    messages = result.get("messages", [])
    if not messages:
        return f"No emails found for query: '{query}'"

    lines = []
    for m in messages:
        msg = service.users().messages().get(
            userId="me", id=m["id"], format="metadata",
            metadataHeaders=["From", "Subject", "Date"]
        ).execute()
        headers = {h["name"]: h["value"] for h in msg["payload"]["headers"]}
        lines.append(
            f"[{m['id']}] {headers.get('Date', '')} | "
            f"From: {headers.get('From', '')} | "
            f"Subject: {headers.get('Subject', '(no subject)')}"
        )
    return "\n".join(lines)


async def read_email(message_id: str) -> str:
    service = _service()
    msg = service.users().messages().get(
        userId="me", id=message_id, format="full"
    ).execute()

    headers = {h["name"]: h["value"] for h in msg["payload"]["headers"]}
    body = _decode_body(msg["payload"])

    return (
        f"From: {headers.get('From', '')}\n"
        f"To: {headers.get('To', '')}\n"
        f"Date: {headers.get('Date', '')}\n"
        f"Subject: {headers.get('Subject', '(no subject)')}\n\n"
        f"{body[:3000]}"  # cap at 3000 chars to avoid huge messages
    )


async def send_email(to: str, subject: str, body: str, reply_to_id: str = "") -> str:
    service = _service()

    message = MIMEMultipart()
    message["to"] = to
    message["subject"] = subject
    message.attach(MIMEText(body, "plain"))

    raw = base64.urlsafe_b64encode(message.as_bytes()).decode()
    payload = {"raw": raw}

    if reply_to_id:
        # Get the original thread ID
        original = service.users().messages().get(
            userId="me", id=reply_to_id, format="metadata",
            metadataHeaders=["Message-ID"]
        ).execute()
        thread_id = original.get("threadId")
        if thread_id:
            payload["threadId"] = thread_id

    service.users().messages().send(userId="me", body=payload).execute()
    return f"Email sent to {to}."


async def create_draft(to: str, subject: str, body: str) -> str:
    service = _service()

    message = MIMEMultipart()
    message["to"] = to
    message["subject"] = subject
    message.attach(MIMEText(body, "plain"))

    raw = base64.urlsafe_b64encode(message.as_bytes()).decode()
    draft = service.users().drafts().create(
        userId="me", body={"message": {"raw": raw}}
    ).execute()
    return f"Draft saved (id: {draft['id']})."
