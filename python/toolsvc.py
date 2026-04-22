"""
HTTP bridge exposing Google Calendar, Gmail, Tasks, and EmbyIL tools for the Go agent.

Run (from repo root):
  PYTHONPATH=python .venv/Scripts/python python/toolsvc.py

Each endpoint accepts a JSON body and returns:
  {"ok": true,  "result": "<string>"}
  {"ok": false, "error": {"code": "<str>", "message": "<str>", "retryable": false}}

EmbyIL endpoints return JSON directly (not the ok/result envelope):
  POST /v1/embyil/run     → runs full trial signup, returns {"status":..., "email":..., ...}
  GET  /v1/embyil/counter → returns {"n":..., "email":..., "username":..., "password":...}

Port: GO_TOOLSVC_PORT (default 8083).
"""

from __future__ import annotations

import asyncio
import logging
import os
from collections.abc import Awaitable, Callable
from pathlib import Path
from typing import Any

from aiohttp import web
from dotenv import load_dotenv

# Load .env before importing trial_signup, which reads env vars at module level.
load_dotenv(Path(__file__).parent.parent / ".env")

# These imports must follow load_dotenv() — trial_signup reads env vars at module level.
from scripts.trial_signup import build_identity, read_counter, run_trial  # noqa: E402
from tools.calendar_tool import (  # noqa: E402
    create_event,
    delete_event,
    get_upcoming_events,
    update_event,
)
from tools.gmail_tool import (  # noqa: E402
    create_draft,
    read_email,
    search_emails,
    send_email,
)
from tools.tasks_tool import complete_task, create_task, delete_task, get_tasks  # noqa: E402

logger = logging.getLogger(__name__)

Handler = Callable[[dict[str, Any]], Awaitable[str]]


def _ok(result: str) -> web.Response:
    return web.json_response({"ok": True, "result": result})


def _err(code: str, message: str, *, retryable: bool = False, status: int = 400) -> web.Response:
    return web.json_response(
        {"ok": False, "error": {"code": code, "message": message, "retryable": retryable}},
        status=status,
    )


def make_handler(fn: Handler) -> Callable[[web.Request], Awaitable[web.Response]]:
    """Wrap an async tool function: decode JSON, call fn, return ServiceResponse."""
    async def handler(request: web.Request) -> web.Response:
        try:
            body = await request.json()
        except Exception:
            return _err("bad_request", "Invalid JSON body")
        try:
            result = await fn(body)
            return _ok(result)
        except Exception as exc:
            logger.exception("tool error")
            return _err("tool_error", str(exc), retryable=True, status=502)
    return handler


# ── Calendar ──────────────────────────────────────────────────────────────────

async def _get_events(body: dict) -> str:
    return await get_upcoming_events(body.get("max_results", 10))


async def _create_event(body: dict) -> str:
    return await create_event(
        body["summary"],
        body["start"],
        body["end"],
        body.get("description", ""),
        body.get("location", ""),
        body.get("attendees"),
    )


async def _update_event(body: dict) -> str:
    return await update_event(
        body["event_id"],
        body.get("summary"),
        body.get("start"),
        body.get("end"),
        body.get("description"),
        body.get("location"),
        body.get("attendees"),
    )


async def _delete_event(body: dict) -> str:
    return await delete_event(body["event_id"])


# ── Gmail ─────────────────────────────────────────────────────────────────────

async def _search_emails(body: dict) -> str:
    return await search_emails(body["query"], body.get("max_results", 10))


async def _read_email(body: dict) -> str:
    return await read_email(body["message_id"])


async def _send_email(body: dict) -> str:
    return await send_email(
        body["to"],
        body["subject"],
        body["body"],
        body.get("reply_to_id", ""),
    )


async def _create_draft(body: dict) -> str:
    return await create_draft(body["to"], body["subject"], body["body"])


# ── Tasks ─────────────────────────────────────────────────────────────────────

async def _get_tasks(body: dict) -> str:
    return await get_tasks(body.get("include_completed", False))


async def _create_task(body: dict) -> str:
    return await create_task(
        body["title"],
        body.get("notes", ""),
        body.get("due", ""),
    )


async def _complete_task(body: dict) -> str:
    return await complete_task(body["task_id"])


async def _delete_task(body: dict) -> str:
    return await delete_task(body["task_id"])


# ── EmbyIL ───────────────────────────────────────────────────────────────────

_EMBYIL_TIMEOUT = 240  # seconds — hard cap on trial signup; Go ctx is 5 min


async def _embyil_run(request: web.Request) -> web.Response:  # noqa: ARG001
    """POST /v1/embyil/run — run full trial signup, return JSON result."""
    try:
        result = await asyncio.wait_for(run_trial(), timeout=_EMBYIL_TIMEOUT)
        return web.json_response(result)
    except TimeoutError:
        logger.error("embyil run timed out after %ds", _EMBYIL_TIMEOUT)
        return web.json_response(
            {"status": "failed", "error": f"timed out after {_EMBYIL_TIMEOUT}s"}, status=504
        )
    except Exception as exc:
        logger.exception("embyil run error")
        return web.json_response(
            {"status": "failed", "error": str(exc)}, status=502
        )


async def _embyil_counter(request: web.Request) -> web.Response:  # noqa: ARG001
    """GET /v1/embyil/counter — return current counter + next test credentials."""
    try:
        # read_counter / build_identity do file I/O — offload to thread pool.
        n = await asyncio.to_thread(read_counter)
        identity = await asyncio.to_thread(build_identity, n)
        return web.json_response({
            "n": n,
            "email": identity["email"],
            "username": identity["username"],
            "password": identity["password"],
        })
    except Exception as exc:
        logger.exception("embyil counter error")
        return web.json_response({"error": str(exc)}, status=500)


# ── App wiring ────────────────────────────────────────────────────────────────

def build_app() -> web.Application:
    app = web.Application()
    routes = [
        ("/v1/calendar/get-events",   make_handler(_get_events)),
        ("/v1/calendar/create-event", make_handler(_create_event)),
        ("/v1/calendar/update-event", make_handler(_update_event)),
        ("/v1/calendar/delete-event", make_handler(_delete_event)),
        ("/v1/gmail/search",          make_handler(_search_emails)),
        ("/v1/gmail/read",            make_handler(_read_email)),
        ("/v1/gmail/send",            make_handler(_send_email)),
        ("/v1/gmail/draft",           make_handler(_create_draft)),
        ("/v1/tasks/get",             make_handler(_get_tasks)),
        ("/v1/tasks/create",          make_handler(_create_task)),
        ("/v1/tasks/complete",        make_handler(_complete_task)),
        ("/v1/tasks/delete",          make_handler(_delete_task)),
    ]
    for path, handler in routes:
        app.router.add_post(path, handler)
    app.router.add_post("/v1/embyil/run", _embyil_run)
    app.router.add_get("/v1/embyil/counter", _embyil_counter)
    app.router.add_get("/healthz", _healthz)
    return app


async def _healthz(request: web.Request) -> web.Response:  # noqa: ARG001
    return web.json_response({"status": "ok"})


if __name__ == "__main__":
    logging.basicConfig(
        format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
        level=os.getenv("LOG_LEVEL", "INFO"),
    )
    port = int(os.getenv("GO_TOOLSVC_PORT", "8083"))
    logger.info("toolsvc listening on :%d", port)
    web.run_app(build_app(), port=port)
