import asyncio
import logging
import os
from pathlib import Path
from dotenv import load_dotenv
from telegram.ext import Application, CommandHandler, MessageHandler, filters
from telegram import BotCommand
from storage.database import init_db
from bot.telegram_handler import start, help_command, clear, brief, embyil, counter, handle_message

# Load .env from the project root
load_dotenv(Path(__file__).parent / ".env")

logging.basicConfig(
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
    level=os.getenv("LOG_LEVEL", "INFO"),
)
logger = logging.getLogger(__name__)


async def post_init(application: Application):
    await init_db()
    logger.info("Database initialized.")

    # Set bot commands so they appear in Telegram's command menu
    commands = [
        BotCommand("start", "Start the bot"),
        BotCommand("help", "Show available commands"),
        BotCommand("brief", "Morning briefing (calendar + tasks + email)"),
        BotCommand("embyil", "Run EmbyIL trial signup automation"),
        BotCommand("counter", "Check current counter and test credentials"),
        BotCommand("clear", "Start a fresh conversation"),
    ]
    await application.bot.set_my_commands(commands)
    logger.info("Bot commands registered with Telegram.")


def main():
    token = os.environ.get("TELEGRAM_BOT_TOKEN")
    if not token:
        raise RuntimeError("TELEGRAM_BOT_TOKEN is not set in .env")

    app = (
        Application.builder()
        .token(token)
        .post_init(post_init)
        .build()
    )

    app.add_handler(CommandHandler("start", start))
    app.add_handler(CommandHandler("help", help_command))
    app.add_handler(CommandHandler("clear", clear))
    app.add_handler(CommandHandler("brief", brief))
    app.add_handler(CommandHandler("embyil", embyil))
    app.add_handler(CommandHandler("counter", counter))
    app.add_handler(MessageHandler(filters.TEXT & ~filters.COMMAND, handle_message))

    logger.info("Bot is running. Press Ctrl+C to stop.")
    app.run_polling(drop_pending_updates=True)


if __name__ == "__main__":
    main()
