import os
from tavily import TavilyClient

_client: TavilyClient | None = None


def get_client() -> TavilyClient:
    global _client
    if _client is None:
        api_key = os.environ.get("TAVILY_API_KEY")
        if not api_key:
            raise RuntimeError("TAVILY_API_KEY is not set in .env")
        _client = TavilyClient(api_key=api_key)
    return _client


async def web_search(query: str, max_results: int = 5) -> str:
    client = get_client()
    response = client.search(query, max_results=max_results)

    results = response.get("results", [])
    if not results:
        return f"No results found for '{query}'."

    lines = []
    for r in results:
        title = r.get("title", "No title")
        url = r.get("url", "")
        content = r.get("content", "").strip()
        lines.append(f"**{title}**\n{url}\n{content}")

    return "\n\n---\n\n".join(lines)
