package aidatawrite

import (
	"bytes"
	"encoding/json"

	"write-mcp-for-1c/internal/strictjson"
)

func decodeJSONObject(body []byte) (map[string]any, bool) {
	if !ValidJSONDocument(body) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var payload any
	if err := decoder.Decode(&payload); err != nil {
		return nil, false
	}
	object, ok := payload.(map[string]any)
	return object, ok
}

// ValidJSONDocument rejects malformed UTF-8, unpaired escaped surrogates,
// invalid JSON, trailing data, and duplicate object member names anywhere in
// the document. It is shared by HTTP envelopes and MCP tool arguments so Go's
// encoding/json replacement of malformed input with U+FFFD cannot authorize or
// confirm an operation. A literal U+FFFD and valid surrogate pairs remain
// valid.
func ValidJSONDocument(body []byte) bool {
	return strictjson.ValidDocument(body)
}
