"""
Smoke check for Python-vs-Go parity on migrated tools.

Usage (from repo root):
  PYTHONPATH=. .venv/Scripts/python scripts/go_parity_smoke.py
  PYTHONPATH=. .venv/Scripts/python scripts/go_parity_smoke.py --memory-only
  PYTHONPATH=. .venv/Scripts/python scripts/go_parity_smoke.py --require-go

This script assumes:
- GO services are running (when GO_*_ENABLED=true)
- TAVILY_API_KEY is set for web search checks
"""

from __future__ import annotations

import argparse
import asyncio
import os
from typing import Any

from agent.tool_registry import dispatch
from storage.database import init_db

USER_ID = 999_001


async def _dispatch(tool_name: str, tool_input: dict[str, Any]) -> str:
    return await dispatch(tool_name, tool_input, USER_ID)


async def _run_case(
    name: str, tool_name: str, payload: dict[str, Any]
) -> tuple[str, str, str]:
    # Restore the flag on exit even if an exception is raised mid-case.
    original = os.environ.get("GO_SERVICES_ENABLED", "")
    try:
        os.environ["GO_SERVICES_ENABLED"] = "false"
        python_result = await _dispatch(tool_name, payload)

        # Run Go path (specific tool flags are controlled by the caller's env).
        os.environ["GO_SERVICES_ENABLED"] = "true"
        go_result = await _dispatch(tool_name, payload)
    finally:
        os.environ["GO_SERVICES_ENABLED"] = original

    return name, python_result, go_result


def _is_deleted(s: str) -> bool:
    return "deleted" in s.lower() or "no memory found" in s.lower()


def _is_compatible(case_name: str, python_result: str, go_result: str) -> bool:
    if case_name == "web_search":
        # Web search content can vary by provider timing/order; compare shape.
        return bool(python_result.strip()) and bool(go_result.strip())
    if case_name == "delete_memory":
        # Python deletes first (same shared DB), so Go may legitimately find the
        # record already gone. Both "deleted" and "not found" mean the key is absent.
        return _is_deleted(python_result) and _is_deleted(go_result)
    return python_result == go_result


async def main() -> int:
    parser = argparse.ArgumentParser(description="Python-vs-Go parity smoke checks.")
    parser.add_argument("--memory-only", action="store_true", help="Run memory parity checks only.")
    parser.add_argument(
        "--require-go",
        action="store_true",
        help="Fail immediately if required Go tool flags are not enabled.",
    )
    parser.add_argument(
        "--include-web",
        action="store_true",
        help="Attempt web_search parity if TAVILY_API_KEY and GO_WEB_SEARCH_ENABLED are set.",
    )
    args = parser.parse_args()

    await init_db()

    missing_flags: list[str] = []
    mem_flag = os.getenv("GO_MEMORY_ENABLED", "").strip().lower()
    if mem_flag not in {"1", "true", "yes", "on"}:
        missing_flags.append("GO_MEMORY_ENABLED=true")
    if args.include_web:
        web_flag = os.getenv("GO_WEB_SEARCH_ENABLED", "").strip().lower()
        if web_flag not in {"1", "true", "yes", "on"}:
            missing_flags.append("GO_WEB_SEARCH_ENABLED=true")
    if args.require_go and missing_flags:
        print("Missing required Go flags:")
        for flag in missing_flags:
            print(f"  - {flag}")
        return 2

    # Ensure memory state is deterministic for the smoke run.
    await _dispatch("delete_memory", {"key": "parity_city"})

    cases: list[tuple[str, str, dict[str, Any]]] = [
        ("save_memory", "save_memory", {
            "key": "parity_city", "value": "Jerusalem", "category": "personal",
        }),
        ("recall_memory", "recall_memory", {"query": "parity_city"}),
        ("list_memories", "list_memories", {"category": "personal"}),
        ("delete_memory", "delete_memory", {"key": "parity_city"}),
    ]

    should_run_web = (
        (not args.memory_only) and args.include_web and bool(os.getenv("TAVILY_API_KEY"))
    )
    if should_run_web:
        cases.insert(0, ("web_search", "web_search", {
            "query": "latest golang release", "max_results": 3,
        }))
    elif args.include_web and not os.getenv("TAVILY_API_KEY"):
        print("Skipping web_search parity (TAVILY_API_KEY not set).")

    failed = 0
    print("Running Python-vs-Go parity smoke checks...\n")
    for case_name, tool_name, payload in cases:
        name, py_out, go_out = await _run_case(case_name, tool_name, payload)
        ok = _is_compatible(case_name, py_out, go_out)
        status = "PASS" if ok else "FAIL"
        print(f"[{status}] {name}")
        if not ok:
            failed += 1
            print("  Python:", py_out[:250].replace("\n", "\\n"))
            print("  Go    :", go_out[:250].replace("\n", "\\n"))

    if failed:
        print(f"\nParity smoke failed: {failed} case(s).")
        return 1
    print("\nParity smoke passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(asyncio.run(main()))
