import logging
import json
from pathlib import Path
from telegram import Update
from telegram.ext import ContextTypes
from bot.conversation import load_history, save_history, clear_history
from agent.claude_client import run_agent
from scripts.trial_signup import run_trial, read_counter

logger = logging.getLogger(__name__)

_HELP_TEXT = (
    "Just chat with me naturally! I can:\n"
    "- Answer questions and search the web\n"
    "- Remember things you tell me\n"
    "- Manage your Google Calendar\n"
    "- Read and send Gmail\n"
    "- Manage Google Tasks\n"
    "- Run EmbyIL trial signup automation\n\n"
    "Commands:\n"
    "/brief — morning briefing (calendar + tasks + email)\n"
    "/embyil — run EmbyIL trial signup automation\n"
    "/counter — check current counter and test credentials\n"
    "/clear — start a fresh conversation\n"
    "/help — show this message"
)


async def start(update: Update, context: ContextTypes.DEFAULT_TYPE):
    await update.message.reply_text(
        "Hi! I'm your personal AI assistant powered by Claude.\n\n"
        + _HELP_TEXT
    )


async def help_command(update: Update, context: ContextTypes.DEFAULT_TYPE):
    await update.message.reply_text(_HELP_TEXT)


async def clear(update: Update, context: ContextTypes.DEFAULT_TYPE):
    user_id = update.effective_user.id
    await clear_history(user_id)
    await update.message.reply_text("Conversation cleared. Fresh start!")


async def brief(update: Update, context: ContextTypes.DEFAULT_TYPE):
    user_id = update.effective_user.id
    await context.bot.send_chat_action(chat_id=update.effective_chat.id, action="typing")

    messages = await load_history(user_id)
    messages.append({
        "role": "user",
        "content": (
            "Give me a morning briefing. Check: "
            "(1) my upcoming events for today and tomorrow, "
            "(2) my open tasks, "
            "(3) how many unread emails I have. "
            "Keep it concise."
        ),
    })

    try:
        response_text, updated_messages = await run_agent(user_id, messages)
    except Exception as e:
        logger.error(f"Error in /brief for user {user_id}: {e}", exc_info=True)
        await update.message.reply_text("Sorry, couldn't generate your briefing. Try again.")
        return

    await save_history(user_id, updated_messages)
    await update.message.reply_text(response_text)


async def embyil(update: Update, context: ContextTypes.DEFAULT_TYPE):
    user_id = update.effective_user.id
    chat_id = update.effective_chat.id

    await update.message.reply_text("🔄 Starting trial signup... I'll update you as it progresses.")

    # Status callback posts each step back to the Telegram chat
    async def status(msg: str):
        await context.bot.send_message(chat_id=chat_id, text=msg)

    try:
        await context.bot.send_chat_action(chat_id=chat_id, action="typing")
        result = await run_trial(status_callback=status)

        if result["status"] == "success":
            await update.message.reply_text(
                f"✅ REGISTRATION SUCCEEDED\n\n"
                f"Email: `{result['email']}`\n"
                f"Username: `{result['username']}`\n"
                f"Password: `{result['password']}`\n"
                f"Next N: {result['n'] + 1}",
                parse_mode="Markdown"
            )
        else:
            await update.message.reply_text(
                f"❌ REGISTRATION FAILED\n\n"
                f"Email: `{result['email']}`\n"
                f"Error: {result.get('error', 'Unknown error')}"
            )
    except Exception as e:
        logger.error(f"Trial signup failed for user {user_id}: {e}", exc_info=True)
        await update.message.reply_text(f"❌ REGISTRATION FAILED\n\nError: {e}")


async def counter(update: Update, context: ContextTypes.DEFAULT_TYPE):
    """Show current counter and test info."""
    try:
        n = read_counter()
        email = f"avirampi+emby{n}@gmail.com"
        username = f"embyai{n}"
        password = "Aviram1208!"

        msg = (
            f"📊 **Counter Status**\n\n"
            f"Current N: `{n}`\n"
            f"Next N: `{n + 1}`\n\n"
            f"**Current Test Credentials:**\n"
            f"Email: `{email}`\n"
            f"Username: `{username}`\n"
            f"Password: `{password}`\n\n"
            f"Run `/embyil` to execute registration with these credentials."
        )
        await update.message.reply_text(msg, parse_mode="Markdown")
    except Exception as e:
        logger.error(f"Counter command failed: {e}", exc_info=True)
        await update.message.reply_text(f"Error reading counter: {e}")


async def handle_message(update: Update, context: ContextTypes.DEFAULT_TYPE):
    user_id = update.effective_user.id
    user_text = update.message.text

    await context.bot.send_chat_action(chat_id=update.effective_chat.id, action="typing")

    messages = await load_history(user_id)
    messages.append({"role": "user", "content": user_text})

    try:
        response_text, updated_messages = await run_agent(user_id, messages)
    except Exception as e:
        logger.error(f"Error running agent for user {user_id}: {e}", exc_info=True)
        error_msg = _user_facing_error(e)
        await update.message.reply_text(error_msg)
        return

    await save_history(user_id, updated_messages)
    await update.message.reply_text(response_text)


def _user_facing_error(exc: Exception) -> str:
    """Convert internal exceptions to friendly user messages."""
    msg = str(exc).lower()
    if "credit balance" in msg or "billing" in msg:
        return "API credits exhausted. Please top up at console.anthropic.com."
    if "authentication" in msg or "invalid api key" in msg:
        return "API key issue. Please check your configuration."
    if "rate limit" in msg or "overloaded" in msg:
        return "The AI is overloaded right now. Please try again in a moment."
    if "google" in msg or "calendar" in msg or "gmail" in msg:
        return "Google API error. You may need to re-authorize — try again or restart the bot."
    return "Something went wrong. Please try again."
