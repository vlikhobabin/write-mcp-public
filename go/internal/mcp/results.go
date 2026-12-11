package mcpserver

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"write-mcp-for-1c/internal/aidatawrite"
)

func invalidArguments() *aidatawrite.LocalError {
	return &aidatawrite.LocalError{
		ErrorKind: "invalid_argument",
		Message:   "These tools take no arguments.",
	}
}

func writeArgumentsInvalid() *aidatawrite.LocalError {
	return &aidatawrite.LocalError{
		ErrorKind: "invalid_argument",
		Message:   "The write tool arguments do not match the documented write operation schema.",
	}
}

func applyDisabled() *aidatawrite.LocalError {
	return &aidatawrite.LocalError{
		ErrorKind: "apply_disabled",
		Message:   "apply_write is disabled by WRITE_MCP_FOR_1C_ENABLE_APPLY.",
	}
}

func internalError() *aidatawrite.LocalError {
	return &aidatawrite.LocalError{
		ErrorKind: "internal_error",
		Message:   "The tool is not implemented in this build.",
	}
}

func toolResult(payload any) *mcp.CallToolResult {
	text, err := json.Marshal(payload)
	if err != nil {
		text = []byte(`{"ok":false,"error_kind":"internal_error","message":"Could not serialize the result.","http_status":null,"details":{}}`)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(text)}},
	}
}
