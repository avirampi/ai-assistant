// Package agent implements the Claude tool-use loop.
// It mirrors agent/claude_client.py::run_agent.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/AviramPiletzki/ai-assistant/internal/conversation"
)

const (
	model         = anthropic.ModelClaudeSonnet4_6
	maxTokens     = 4096
	maxToolRounds = 10
)

// Dispatcher routes a tool call to its implementation and returns a string result.
// Implementations call memorysvc, searchsvc, toolsvc (Python Google bridge), etc.
type Dispatcher interface {
	Dispatch(ctx context.Context, toolName string, input json.RawMessage, userID int64) (string, error)
}

// Runner holds the Anthropic client and tool definitions.
type Runner struct {
	client     anthropic.Client
	tools      []anthropic.ToolUnionParam
	systemFn   func() string // called fresh each request (injects current time/date)
	dispatcher Dispatcher
}

// New creates a Runner. apiKey is read from ANTHROPIC_API_KEY if empty.
func New(apiKey string, tools []anthropic.ToolParam, systemFn func() string, d Dispatcher) *Runner {
	opts := []option.RequestOption{}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	// Wrap each ToolParam in a ToolUnionParam (the SDK's params expect the union type).
	wrapped := make([]anthropic.ToolUnionParam, len(tools))
	for i, t := range tools {
		tool := t // copy to avoid loop-variable capture
		wrapped[i] = anthropic.ToolUnionParam{OfTool: &tool}
	}
	return &Runner{
		client:     anthropic.NewClient(opts...),
		tools:      wrapped,
		systemFn:   systemFn,
		dispatcher: d,
	}
}

// Run executes the Claude tool-use loop.
//
// messages is the existing conversation history (without system prompt).
// Returns (finalText, updatedMessages).
// updatedMessages can be persisted back to the conversation store.
func (r *Runner) Run(
	ctx context.Context,
	userID int64,
	messages []conversation.Message,
) (string, []conversation.Message, error) {
	working := make([]conversation.Message, len(messages))
	copy(working, messages)

	toolRounds := 0

	for {
		params, err := buildParams(r.systemFn(), r.tools, working)
		if err != nil {
			return "", working, fmt.Errorf("build params: %w", err)
		}

		resp, err := r.client.Messages.New(ctx, params)
		if err != nil {
			return "", working, fmt.Errorf("claude api: %w", err)
		}

		// Serialize assistant content blocks and append to history.
		assistantContent, err := marshalContent(resp.Content)
		if err != nil {
			return "", working, fmt.Errorf("marshal assistant content: %w", err)
		}
		working = append(working, conversation.Message{
			Role:    "assistant",
			Content: assistantContent,
		})

		switch resp.StopReason {
		case anthropic.StopReasonEndTurn, anthropic.StopReasonMaxTokens:
			return extractText(resp.Content), working, nil

		case anthropic.StopReasonToolUse:
			toolRounds++
			if toolRounds > maxToolRounds {
				return "I seem to be going in circles. Please try rephrasing your request.", working, nil
			}

			results, err := r.dispatchTools(ctx, userID, resp.Content)
			if err != nil {
				return "", working, fmt.Errorf("dispatch tools: %w", err)
			}

			toolResultContent, err := json.Marshal(results)
			if err != nil {
				return "", working, fmt.Errorf("marshal tool results: %w", err)
			}
			working = append(working, conversation.Message{
				Role:    "user",
				Content: toolResultContent,
			})

		default:
			return extractText(resp.Content), working, nil
		}
	}
}

// dispatchTools fans out all tool_use blocks and returns the tool_result list.
// Always returns a non-nil slice so json.Marshal produces "[]" not "null".
func (r *Runner) dispatchTools(
	ctx context.Context,
	userID int64,
	content []anthropic.ContentBlockUnion,
) ([]map[string]any, error) {
	results := make([]map[string]any, 0, len(content))
	for _, block := range content {
		if block.Type != "tool_use" {
			continue
		}
		tu := block.AsToolUse()

		result, err := r.dispatcher.Dispatch(ctx, tu.Name, tu.Input, userID)
		if err != nil {
			log.Printf("tool %s error: %v", tu.Name, err)
			result = fmt.Sprintf("Error running %s: %v", tu.Name, err)
		}

		results = append(results, map[string]any{
			"type":        "tool_result",
			"tool_use_id": tu.ID,
			"content":     result,
		})
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("stop_reason was tool_use but no tool_use blocks found in response")
	}
	return results, nil
}

// buildParams converts the working history to the SDK's MessageNewParams.
func buildParams(
	system string,
	tools []anthropic.ToolUnionParam,
	messages []conversation.Message,
) (anthropic.MessageNewParams, error) {
	var params anthropic.MessageNewParams
	params.Model = model
	params.MaxTokens = maxTokens
	params.System = []anthropic.TextBlockParam{{Text: system}}
	params.Tools = tools // already []ToolUnionParam

	for _, m := range messages {
		var mp anthropic.MessageParam
		// Re-encode to JSON and let the SDK unmarshal into its typed structs.
		raw, err := json.Marshal(map[string]any{
			"role":    m.Role,
			"content": json.RawMessage(m.Content),
		})
		if err != nil {
			return params, err
		}
		if err := json.Unmarshal(raw, &mp); err != nil {
			return params, fmt.Errorf("unmarshal message (role=%s): %w", m.Role, err)
		}
		params.Messages = append(params.Messages, mp)
	}
	return params, nil
}

// marshalContent serializes the response content blocks to raw JSON for storage.
// We store the raw JSON so the format stays compatible with the Python implementation.
func marshalContent(blocks []anthropic.ContentBlockUnion) (json.RawMessage, error) {
	// Collect each block as its raw JSON representation.
	var raws []json.RawMessage
	for _, block := range blocks {
		raw := []byte(block.RawJSON())
		if len(raw) == 0 {
			// Fallback: re-encode via the public fields.
			var err error
			raw, err = json.Marshal(block)
			if err != nil {
				return nil, err
			}
		}
		raws = append(raws, raw)
	}
	return json.Marshal(raws)
}

// extractText pulls the first text block from the response content.
func extractText(blocks []anthropic.ContentBlockUnion) string {
	for _, block := range blocks {
		if block.Type == "text" {
			return block.AsText().Text
		}
	}
	return ""
}
