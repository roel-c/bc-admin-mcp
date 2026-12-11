package shared

import (
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
)

// ToolError returns a CallToolResult flagged as an error with a formatted message.
func ToolError(format string, args ...any) *mcp.CallToolResult {
	msg := fmt.Sprintf(format, args...)
	if len(msg) > 1000 {
		msg = msg[:1000] + "... (truncated)"
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			mcp.TextContent{Type: "text", Text: msg},
		},
	}
}

// ToolErrorJSON returns data as a JSON payload flagged as an error. Unlike
// ToolError it does not truncate, so callers must bound the payload size
// themselves (e.g. a capped list of validation errors).
func ToolErrorJSON(data any) *mcp.CallToolResult {
	raw, err := json.Marshal(data)
	if err != nil {
		return ToolError("failed to marshal error response: %v", err)
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			mcp.TextContent{Type: "text", Text: string(raw)},
		},
	}
}

// ToolJSON marshals data and returns it as a CallToolResult text payload.
// Compact JSON is used intentionally to minimise token consumption.
func ToolJSON(data any) (*mcp.CallToolResult, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return ToolError("failed to marshal response: %v", err), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{Type: "text", Text: string(raw)},
		},
	}, nil
}
