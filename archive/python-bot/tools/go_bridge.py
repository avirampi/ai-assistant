from __future__ import annotations

import asyncio
import json
import os
from typing import Any
from urllib import error, request


def _env_flag(name: str, default: str = "false") -> bool:
    return os.getenv(name, default).strip().lower() in {"1", "true", "yes", "on"}


def go_services_enabled() -> bool:
    return _env_flag("GO_SERVICES_ENABLED", "false")


def go_web_search_enabled() -> bool:
    return _env_flag("GO_WEB_SEARCH_ENABLED", "false")


def go_memory_enabled() -> bool:
    return _env_flag("GO_MEMORY_ENABLED", "false")


def _service_timeout() -> float:
    raw = os.getenv("GO_SERVICE_TIMEOUT_SECONDS", "8")
    try:
        return max(1.0, float(raw))
    except ValueError:
        return 8.0


def _post_json(url: str, payload: dict[str, Any], timeout: float) -> dict[str, Any]:
    body = json.dumps(payload).encode("utf-8")
    req = request.Request(
        url,
        data=body,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with request.urlopen(req, timeout=timeout) as response:
        raw = response.read().decode("utf-8")
    return json.loads(raw)


async def _call_json(url: str, payload: dict[str, Any]) -> dict[str, Any]:
    timeout = _service_timeout()
    return await asyncio.to_thread(_post_json, url, payload, timeout)


def _extract_result(data: dict[str, Any]) -> str:
    value = data.get("result")
    if isinstance(value, str):
        return value
    raise RuntimeError("Go service response missing string 'result'")


def _extract_error(data: dict[str, Any]) -> str:
    error_data = data.get("error")
    if isinstance(error_data, dict):
        code = error_data.get("code", "service_error")
        message = error_data.get("message", "unknown error")
        return f"{code}: {message}"
    if isinstance(error_data, str):
        return error_data
    return "service_error: unknown error"


async def web_search_via_go(query: str, max_results: int = 5) -> str:
    base_url = os.getenv("GO_WEB_SEARCH_URL", "http://127.0.0.1:8081")
    try:
        data = await _call_json(
            f"{base_url.rstrip('/')}/v1/web-search",
            {"query": query, "max_results": max_results},
        )
    except (error.URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise RuntimeError(f"go_web_search_unavailable: {exc}") from exc

    if data.get("ok") is True:
        return _extract_result(data)
    raise RuntimeError(_extract_error(data))


async def save_memory_via_go(user_id: int, key: str, value: str, category: str = "general") -> str:
    base_url = os.getenv("GO_MEMORY_URL", "http://127.0.0.1:8082")
    try:
        data = await _call_json(
            f"{base_url.rstrip('/')}/v1/memory/save",
            {"user_id": user_id, "key": key, "value": value, "category": category},
        )
    except (error.URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise RuntimeError(f"go_memory_unavailable: {exc}") from exc
    if data.get("ok") is True:
        return _extract_result(data)
    raise RuntimeError(_extract_error(data))


async def recall_memory_via_go(user_id: int, query: str) -> str:
    base_url = os.getenv("GO_MEMORY_URL", "http://127.0.0.1:8082")
    try:
        data = await _call_json(
            f"{base_url.rstrip('/')}/v1/memory/recall",
            {"user_id": user_id, "query": query},
        )
    except (error.URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise RuntimeError(f"go_memory_unavailable: {exc}") from exc
    if data.get("ok") is True:
        return _extract_result(data)
    raise RuntimeError(_extract_error(data))


async def delete_memory_via_go(user_id: int, key: str) -> str:
    base_url = os.getenv("GO_MEMORY_URL", "http://127.0.0.1:8082")
    try:
        data = await _call_json(
            f"{base_url.rstrip('/')}/v1/memory/delete",
            {"user_id": user_id, "key": key},
        )
    except (error.URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise RuntimeError(f"go_memory_unavailable: {exc}") from exc
    if data.get("ok") is True:
        return _extract_result(data)
    raise RuntimeError(_extract_error(data))


async def list_memories_via_go(user_id: int, category: str | None = None) -> str:
    base_url = os.getenv("GO_MEMORY_URL", "http://127.0.0.1:8082")
    try:
        data = await _call_json(
            f"{base_url.rstrip('/')}/v1/memory/list",
            {"user_id": user_id, "category": category},
        )
    except (error.URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise RuntimeError(f"go_memory_unavailable: {exc}") from exc
    if data.get("ok") is True:
        return _extract_result(data)
    raise RuntimeError(_extract_error(data))
