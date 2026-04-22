package agent

import (
	"fmt"
	"os"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/param"
)

// BuildSystemPrompt mirrors agent/system_prompt.py::build_system_prompt.
func BuildSystemPrompt() string {
	userName := os.Getenv("USER_NAME")
	if userName == "" {
		userName = "there"
	}
	tzName := os.Getenv("USER_TIMEZONE")
	if tzName == "" {
		tzName = "UTC"
	}

	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
		tzName = "UTC"
	}
	now := time.Now().In(loc)

	return fmt.Sprintf(`You are a personal AI assistant for %s.

## Current Context
- Today: %s
- Time: %s (%s)

## Your Capabilities
You have access to the following tools:
- **Memory**: Save and recall personal facts the user tells you
- **Web Search**: Look up current information, news, weather, facts
- **Google Calendar**: View, create, and manage calendar events
- **Gmail**: Read, search, and draft emails
- **Google Tasks**: Manage to-do lists and tasks

## Guidelines
- Be concise — this is a chat interface, not a document
- Use plain text; avoid heavy markdown (Telegram renders *bold* and _italic_)
- For lists, use simple numbered or bulleted lists
- Proactively use memory to recall relevant facts about the user
- Always confirm before sending emails or deleting events
- When using multiple tools, chain them naturally without over-explaining
- If you don't have a tool for something, say so honestly

## Personality
You are helpful, direct, and efficient. You know the user well over time through memory.
You anticipate needs and take initiative, but always confirm irreversible actions.`,
		userName,
		now.Format("Monday, January 02, 2006"),
		now.Format("03:04 PM"),
		tzName,
	)
}

// ToolDefinitions returns the full tool schema list, matching TOOL_DEFINITIONS
// in agent/tool_registry.py. Required arrays mirror the Python definitions exactly.
func ToolDefinitions() []anthropic.ToolParam {
	str := func(s string) param.Opt[string] { return param.NewOpt(s) }

	return []anthropic.ToolParam{
		{
			Name:        "save_memory",
			Description: str("Save a fact or piece of information about the user for future reference."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"key":      map[string]any{"type": "string", "description": "Short label for the memory, e.g. 'favorite_color' or 'wife_name'"},
					"value":    map[string]any{"type": "string", "description": "The value to remember"},
					"category": map[string]any{"type": "string", "description": "Optional category to group memories, e.g. 'personal', 'preferences', 'work'"},
				},
				Required: []string{"key", "value"},
			},
		},
		{
			Name:        "recall_memory",
			Description: str("Search saved memories by keyword. Use this to look up facts you've stored about the user."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"query": map[string]any{"type": "string", "description": "Keyword to search for in memory keys and values"},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "web_search",
			Description: str("Search the web for current information, news, weather, facts, or anything that may have changed recently."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"query":       map[string]any{"type": "string", "description": "The search query"},
					"max_results": map[string]any{"type": "integer", "description": "Number of results to return (default 5, max 10)"},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "get_upcoming_events",
			Description: str("Get the user's upcoming Google Calendar events."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"max_results": map[string]any{"type": "integer", "description": "Maximum number of events to return (default 10)"},
				},
			},
		},
		{
			Name:        "create_event",
			Description: str("Create a new event on the user's Google Calendar. Always confirm the details with the user before calling this."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"summary":     map[string]any{"type": "string", "description": "Event title"},
					"start":       map[string]any{"type": "string", "description": "Start time as ISO 8601"},
					"end":         map[string]any{"type": "string", "description": "End time as ISO 8601"},
					"description": map[string]any{"type": "string", "description": "Optional event description"},
					"location":    map[string]any{"type": "string", "description": "Optional location"},
					"attendees":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Email addresses to invite"},
				},
				Required: []string{"summary", "start", "end"},
			},
		},
		{
			Name:        "update_event",
			Description: str("Update an existing Google Calendar event by its ID."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"event_id":    map[string]any{"type": "string", "description": "The event ID from get_upcoming_events"},
					"summary":     map[string]any{"type": "string"},
					"start":       map[string]any{"type": "string"},
					"end":         map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"location":    map[string]any{"type": "string"},
					"attendees":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				Required: []string{"event_id"},
			},
		},
		{
			Name:        "delete_event",
			Description: str("Delete a Google Calendar event by its ID. Always confirm with the user before calling this."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"event_id": map[string]any{"type": "string", "description": "The event ID to delete"},
				},
				Required: []string{"event_id"},
			},
		},
		{
			Name:        "search_emails",
			Description: str("Search Gmail messages. Supports Gmail search operators like 'from:', 'subject:', 'is:unread'."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"query":       map[string]any{"type": "string", "description": "Gmail search query"},
					"max_results": map[string]any{"type": "integer", "description": "Max emails to return (default 10)"},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "read_email",
			Description: str("Read the full content of an email by its message ID (from search_emails)."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"message_id": map[string]any{"type": "string", "description": "The email message ID"},
				},
				Required: []string{"message_id"},
			},
		},
		{
			Name:        "send_email",
			Description: str("Send an email. Always confirm the recipient, subject, and body with the user before sending."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"to":          map[string]any{"type": "string"},
					"subject":     map[string]any{"type": "string"},
					"body":        map[string]any{"type": "string"},
					"reply_to_id": map[string]any{"type": "string", "description": "Optional message ID to reply to"},
				},
				Required: []string{"to", "subject", "body"},
			},
		},
		{
			Name:        "create_draft",
			Description: str("Save an email as a draft in Gmail without sending it."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"to":      map[string]any{"type": "string"},
					"subject": map[string]any{"type": "string"},
					"body":    map[string]any{"type": "string"},
				},
				Required: []string{"to", "subject", "body"},
			},
		},
		{
			Name:        "get_tasks",
			Description: str("Get the user's Google Tasks list."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"include_completed": map[string]any{"type": "boolean", "description": "Include completed tasks (default false)"},
				},
			},
		},
		{
			Name:        "create_task",
			Description: str("Create a new task in Google Tasks."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"title": map[string]any{"type": "string"},
					"notes": map[string]any{"type": "string"},
					"due":   map[string]any{"type": "string"},
				},
				Required: []string{"title"},
			},
		},
		{
			Name:        "complete_task",
			Description: str("Mark a task as completed by its ID."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"task_id": map[string]any{"type": "string"},
				},
				Required: []string{"task_id"},
			},
		},
		{
			Name:        "delete_task",
			Description: str("Delete a task by its ID. Confirm with the user before deleting."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"task_id": map[string]any{"type": "string"},
				},
				Required: []string{"task_id"},
			},
		},
		{
			Name:        "delete_memory",
			Description: str("Delete a saved memory by its key. Use when the user asks to forget something."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"key": map[string]any{"type": "string", "description": "The memory key to delete"},
				},
				Required: []string{"key"},
			},
		},
		{
			Name:        "list_memories",
			Description: str("List all saved memories, optionally filtered by category."),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"category": map[string]any{"type": "string", "description": "Optional category filter"},
				},
			},
		},
	}
}
