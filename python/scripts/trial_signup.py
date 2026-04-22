#!/usr/bin/env python3
"""
scripts/trial_signup.py

Registers a new free trial account on https://client.embyiltv.io/sign-up
using direct HTTP calls (no browser automation required).

Usage:
    python scripts/trial_signup.py [--timeout 180]

Requirements:
    httpx (pip install httpx)

Can also be imported and used by Telegram bot via:
    from scripts.trial_signup import run_trial
"""

import argparse
import asyncio
import json
import logging
import os
import re
import sys
from collections.abc import Callable
from datetime import date
from pathlib import Path

import httpx
from dotenv import load_dotenv

# --- Standalone import bootstrap ---
# python/scripts/trial_signup.py → parent = python/scripts, parent.parent = python/
PYTHON_ROOT = Path(__file__).parent.parent          # python/
REPO_ROOT   = PYTHON_ROOT.parent                    # repo root (for .env, data/)
sys.path.insert(0, str(PYTHON_ROOT))                # makes `auth`, `tools`, `scripts` importable

load_dotenv(REPO_ROOT / ".env")

from auth.google_auth import get_google_credentials  # noqa: E402
from tools.gmail_tool import read_email, search_emails  # noqa: E402

logger = logging.getLogger(__name__)

# ---------------------------------------------------------------------------
# Constants
# ---------------------------------------------------------------------------

BASE_API = "https://emby.embyiltv.io/api"

COUNTER_FILE = REPO_ROOT / "data" / "trial_counter.json"

# Read at call time so that importing this module doesn't require these vars to be set.
# KeyError is raised only when build_identity() or run_trial() is actually called.
def _cfg() -> dict:
    return {
        "password": os.environ["TRIAL_PASSWORD"],
        "first_name": os.environ["TRIAL_FIRST_NAME"],
        "last_name": os.environ["TRIAL_LAST_NAME"],
        "email_domain": os.getenv("TRIAL_EMAIL_DOMAIN", "gmail.com"),
        "email_local": os.environ["TRIAL_EMAIL_LOCAL"],
        "username_prefix": os.getenv("TRIAL_USERNAME_PREFIX", "embyai"),
    }

CONFIRMATION_SENDER = "noreply@embyiltv.io"
CONFIRMATION_SUBJECT = "אישור הרשמה"

POLL_INTERVAL_SEC = 10
POLL_MAX_ATTEMPTS = 18  # 3 minutes total


# ---------------------------------------------------------------------------
# Counter helpers
# ---------------------------------------------------------------------------


def read_counter() -> int:
    if COUNTER_FILE.exists():
        try:
            data = json.loads(COUNTER_FILE.read_text())
            return int(data.get("counter", 200))
        except (json.JSONDecodeError, ValueError):
            logger.warning("Counter file corrupt, resetting to 200")
            return 200
    else:
        logger.info("Counter file not found, creating with default 200")
        return 200


def write_counter(n: int) -> None:
    COUNTER_FILE.write_text(json.dumps({"counter": n}) + "\n")
    logger.info(f"Counter updated to {n}")


# ---------------------------------------------------------------------------
# Identity derivation
# ---------------------------------------------------------------------------


def build_identity(n: int) -> dict:
    cfg = _cfg()
    return {
        "email": f"{cfg['email_local']}{n}@{cfg['email_domain']}",
        "username": f"{cfg['username_prefix']}{n}",
        "password": cfg["password"],
        "first_name": cfg["first_name"],
        "last_name": cfg["last_name"],
    }


# ---------------------------------------------------------------------------
# Status reporting
# ---------------------------------------------------------------------------


async def noop_status(msg: str) -> None:
    pass


# ---------------------------------------------------------------------------
# HTTP API steps
# ---------------------------------------------------------------------------


async def api_signup(client: httpx.AsyncClient, identity: dict) -> dict:
    """POST /api/auth/signup — creates the account, triggers confirmation email."""
    resp = await client.post(
        f"{BASE_API}/auth/signup",
        json={
            "email": identity["email"],
            "password": identity["password"],
            "firstName": identity["first_name"],
            "lastName": identity["last_name"],
        },
    )
    resp.raise_for_status()
    data = resp.json()
    logger.info(f"Signup response: {data}")
    return data


async def api_confirm(client: httpx.AsyncClient, token: str) -> None:
    """GET /api/confirmation-token?token=<uuid> — verifies the email."""
    resp = await client.get(f"{BASE_API}/confirmation-token", params={"token": token})
    resp.raise_for_status()
    logger.info(f"Confirmation response: {resp.status_code}")


async def api_login(client: httpx.AsyncClient, identity: dict) -> dict:
    """POST /api/auth/signin — returns accessToken + userUuid."""
    resp = await client.post(
        f"{BASE_API}/auth/signin",
        json={
            "login": identity["email"],
            "password": identity["password"],
        },
    )
    resp.raise_for_status()
    data = resp.json()
    logger.info(f"Login response: userUuid={data.get('userUuid')}, role={data.get('userRole')}")
    return data


async def api_activate_trial(
    client: httpx.AsyncClient, user_uuid: str, access_token: str, identity: dict
) -> dict:
    """
    POST /api/subscriptions/users/{userUuid}/trial
    Sets the Emby username + password and activates the 3-day free trial.
    Requires Bearer token from login.
    """
    resp = await client.post(
        f"{BASE_API}/subscriptions/users/{user_uuid}/trial",
        json={
            "login": identity["username"],
            "password": identity["password"],
            "confirmPassword": identity["password"],
        },
        headers={"Authorization": f"Bearer {access_token}"},
    )
    resp.raise_for_status()
    data = resp.json() if resp.content else {}
    logger.info(f"Trial activation response: status={resp.status_code}, body={data}")
    return data


# ---------------------------------------------------------------------------
# Gmail polling
# ---------------------------------------------------------------------------


async def poll_for_confirmation_email(
    identity: dict,
    since_date: date,
    status_callback: Callable[[str], asyncio.coroutine],
    max_attempts: int = POLL_MAX_ATTEMPTS,
    interval_sec: int = POLL_INTERVAL_SEC,
) -> str:
    query = (
        f"from:{CONFIRMATION_SENDER} "
        f"subject:{CONFIRMATION_SUBJECT} "
        f"to:{identity['email']} "
        f"after:{since_date.strftime('%Y/%m/%d')}"
    )

    for attempt in range(1, max_attempts + 1):
        await status_callback(f"[gmail] Poll attempt {attempt}/{max_attempts}...")
        result_text = await search_emails(query, max_results=1)

        if "No emails found" not in result_text:
            match = re.match(r"\[([^\]]+)\]", result_text.strip())
            if match:
                msg_id = match.group(1)
                await status_callback(f"[gmail] Found confirmation email, id={msg_id}")
                logger.info(f"Found confirmation email, id={msg_id}")
                return msg_id

        if attempt < max_attempts:
            await asyncio.sleep(interval_sec)

    raise TimeoutError(
        f"Confirmation email not received after {max_attempts * interval_sec}s"
    )


async def extract_confirmation_token(message_id: str) -> str:
    """
    Extract the confirmation token UUID from the email link.
    Link format: https://client.embyiltv.io/confirmation-token/<uuid>
    """
    import base64

    from googleapiclient.discovery import build

    creds = get_google_credentials()
    service = build("gmail", "v1", credentials=creds)
    message = service.users().messages().get(userId="me", id=message_id, format="full").execute()

    payload = message.get("payload", {})
    body_data = payload.get("body", {}).get("data", "")

    email_content = ""
    if body_data:
        email_content = base64.urlsafe_b64decode(body_data).decode("utf-8", errors="ignore")

    if not email_content:
        email_content = await read_email(message_id)

    urls = re.findall(r"https?://[^\s\)\"'<>]+", email_content)
    confirmation_urls = [u for u in urls if "confirmation-token" in u.lower()]

    if not confirmation_urls:
        raise ValueError(f"No confirmation link found in email {message_id}.")

    url = confirmation_urls[0]
    # Extract the UUID token from the URL path
    match = re.search(r"confirmation-token/([0-9a-f-]{36})", url)
    if not match:
        raise ValueError(f"Could not parse token from URL: {url}")

    return match.group(1)


# ---------------------------------------------------------------------------
# Main orchestrator
# ---------------------------------------------------------------------------


async def run_trial(
    status_callback: Callable[[str], asyncio.coroutine] | None = None,
    timeout_sec: int = 180,
) -> dict:
    """
    Full registration flow (no browser):
    1. Read counter N
    2. Build identity
    3. HTTP: POST signup
    4. Gmail: poll for confirmation email, extract token
    5. HTTP: GET confirmation-token (verifies email)
    6. HTTP: POST signin
    7. Increment and save counter
    8. Return summary

    Returns:
        {"status": "success"|"failed", "n": N, "email": ..., "username": ..., ...}
    """
    if status_callback is None:
        status_callback = noop_status

    max_attempts = max(1, timeout_sec // POLL_INTERVAL_SEC)

    n = read_counter()
    identity = build_identity(n)
    since_date = date.today()

    msg = (
        "=" * 60 + "\n"
        f"Trial signup starting for N={n}\n"
        f"  Email:    {identity['email']}\n"
        f"  Username: {identity['username']}\n"
        + "=" * 60
    )
    logger.info(msg)
    await status_callback(msg)

    try:
        get_google_credentials()
        await status_callback("[auth] Google credentials ready.")
        logger.info("Google credentials ready.")
    except Exception as e:
        raise RuntimeError(f"Failed to initialize Google credentials: {e}") from e

    headers = {
        "User-Agent": (
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
            "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
        ),
        "Origin": "https://client.embyiltv.io",
        "Referer": "https://client.embyiltv.io/sign-up",
        "Content-Type": "application/json",
    }
    async with httpx.AsyncClient(timeout=30, headers=headers) as client:
        try:
            # Step 3 — signup
            await status_callback("[api] Signing up...")
            logger.info("Signing up...")
            await api_signup(client, identity)
            await status_callback("[api] Signup complete.")

            # Step 4 — wait for confirmation email
            await status_callback("[gmail] Waiting for confirmation email...")
            msg_id = await poll_for_confirmation_email(
                identity, since_date, status_callback, max_attempts=max_attempts
            )

            await status_callback("[gmail] Extracting confirmation token...")
            token = await extract_confirmation_token(msg_id)
            logger.info(f"Confirmation token: {token}")

            # Step 5 — confirm email
            await status_callback("[api] Confirming email...")
            await api_confirm(client, token)
            await status_callback("[api] Email confirmed.")

            # Step 6 — login
            await status_callback("[api] Logging in...")
            login_data = await api_login(client, identity)
            await status_callback("[api] Login complete.")

            # Step 7 — activate trial (sets Emby username + password)
            await status_callback("[api] Activating trial...")
            await api_activate_trial(
                client,
                login_data["userUuid"],
                login_data["accessToken"],
                identity,
            )
            await status_callback("[api] Trial activated.")

        except Exception as e:
            error_msg = str(e)
            logger.error(f"Registration failed: {error_msg}")
            await status_callback(f"\n❌ REGISTRATION FAILED\n  Error: {error_msg}\n")
            return {
                "status": "failed",
                "n": n,
                "email": identity["email"],
                "username": identity["username"],
                "password": identity["password"],
                "error": error_msg,
            }

    # Step 7 — persist counter only on full success
    write_counter(n + 1)

    result = {
        "status": "success",
        "n": n,
        "email": identity["email"],
        "username": identity["username"],
        "password": identity["password"],
        "access_token": login_data.get("accessToken", ""),
        "user_uuid": login_data.get("userUuid", ""),
    }

    msg = (
        "\n" + "=" * 60 + "\n"
        "✅ REGISTRATION SUCCEEDED\n"
        f"  N:           {n}\n"
        f"  Email:       {identity['email']}\n"
        f"  Username:    {identity['username']}\n"
        f"  Password:    {identity['password']}\n"
        f"  UserUUID:    {result['user_uuid']}\n"
        f"  Next N:      {n + 1}\n"
        + "=" * 60
    )
    logger.info(msg)
    await status_callback(msg)

    return result


# ---------------------------------------------------------------------------
# CLI entry point
# ---------------------------------------------------------------------------


async def main_async(timeout_sec: int = 180) -> None:
    async def print_status(msg: str) -> None:
        print(msg)

    await run_trial(status_callback=print_status, timeout_sec=timeout_sec)


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Automate free trial signup on client.embyiltv.io"
    )
    parser.add_argument(
        "--timeout",
        type=int,
        default=180,
        help="Max seconds to wait for confirmation email (default: 180)",
    )
    args = parser.parse_args()

    logging.basicConfig(
        level=logging.INFO,
        format="%(name)s - %(levelname)s - %(message)s",
    )

    asyncio.run(main_async(timeout_sec=args.timeout))


if __name__ == "__main__":
    main()
