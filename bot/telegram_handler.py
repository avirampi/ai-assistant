import logging
from telegram import Update
from telegram.ext import ContextTypes
from bot.conversation import load_history, save_history, clear_history
from agent.claude_client import run_agent

logger = logging.getLogger(__name__)

_HELP_TEXT = (
    "Just chat with me naturally! I can:\n"
    "- Answer questions and search the web\n"
    "- Remember things you tell me\n"
    "- Manage your Google Calendar\n"
    "- Read and send Gmail\n"
    "- Manage Google Tasks\n\n"
    "Commands:\n"
    "/brief — morning briefing (calendar + tasks + email)\n"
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
