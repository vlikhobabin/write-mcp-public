package mcpserver

import (
	"bytes"
	"encoding/json"

	"write-mcp-for-1c/internal/aidatawrite"
	"write-mcp-for-1c/internal/strictjson"
)

func decodeStrict(
	raw json.RawMessage,
	target any,
	spec map[string]any,
) *aidatawrite.LocalError {
	if strictjson.Decode(raw, target, spec) != nil {
		return writeArgumentsInvalid()
	}
	return nil
}

func emptyArguments(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	if len(trimmed) < 2 || trimmed[0] != '{' {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	token, err := decoder.Token()
	if err != nil {
		return false
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return false
	}
	if decoder.More() {
		return false
	}
	_, err = decoder.Token()
	return err == nil
}
