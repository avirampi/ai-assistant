import os
import anthropic
from agent.system_prompt import build_system_prompt
from agent.tool_registry import TOOL_DEFINITIONS, dispatch

MODEL = "claude-sonnet-4-6"
MAX_TOKENS = 4096
MAX_TOOL_ROUNDS = 10  # prevent runaway tool loops

_client: anthropic.AsyncAnthropic | None = None


def get_client() -> anthropic.AsyncAnthropic:
    global _client
    if _client is None:
        _client = anthropic.AsyncAnthropic(api_key=os.environ["ANTHROPIC_API_KEY"])
    return _client


async def run_agent(user_id: int, messages: list) -> tuple[str, list]:
    """
    Run the Claude tool-use loop.

    Args:
        user_id: Telegram user ID (for tool context)
        messages: Current conversation history (without system prompt)

    Returns:
        (final_text_response, updated_messages)
    """
    client = get_client()
    system = build_system_prompt()

    # Working copy of messages — we'll append to this during tool loops
    working_messages = list(messages)
    tool_rounds = 0

    while True:
        kwargs = {
            "model": MODEL,
            "max_tokens": MAX_TOKENS,
            "system": system,
            "messages": working_messages,
        }
        if TOOL_DEFINITIONS:
            kwargs["tools"] = TOOL_DEFINITIONS

        response = await client.messages.create(**kwargs)

        # Collect all content blocks from this response
        assistant_content = response.content

        # Append assistant turn to working messages (convert Pydantic objects to dicts for JSON serialization)
        working_messages.append({"role": "assistant", "content": [block.model_dump() for block in assistant_content]})

        if response.stop_reason == "end_turn":
            # Extract the final text response
            text = next(
                (block.text for block in assistant_content if hasattr(block, "text")),
                "",
            )
            return text, working_messages

        if response.stop_reason == "tool_use":
            tool_rounds += 1
            if tool_rounds > MAX_TOOL_ROUNDS:
                return "I seem to be going in circles. Please try rephrasing your request.", working_messages

            # Dispatch all tool calls and collect results
            tool_results = []
            for block in assistant_content:
                if block.type == "tool_use":
                    try:
                        result = await dispatch(block.name, block.input, user_id)
                    except Exception as e:
                        result = f"Error running {block.name}: {e}"
                    tool_results.append({
                        "type": "tool_result",
                        "tool_use_id": block.id,
                        "content": str(result),
                    })

            # Feed results back to Claude and continue the loop
            working_messages.append({"role": "user", "content": tool_results})
            continue

        # Unexpected stop reason — bail out
        text = next(
            (block.text for block in assistant_content if hasattr(block, "text")),
            "Sorry, something went wrong.",
        )
        return text, working_messages
