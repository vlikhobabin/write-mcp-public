// Package strictjson validates and decodes JSON documents under the strict
// rules shared by AIDataWrite HTTP envelopes and MCP tool arguments.
//
// ValidDocument rejects malformed UTF-8, unpaired escaped surrogates, invalid
// JSON, trailing data, and duplicate object member names anywhere in the
// document. Decode additionally applies an exact member spec: unknown or
// case-aliased names, explicit nulls, and non-number tokens for number members
// are rejected. Validation rejects malformed input before JSON decoding can
// replace it with U+FFFD, and preserves number tokens without float64 coercion.
// Decode uses the standard JSON decoding semantics of the supplied target type.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

// errInvalid is the single failure result of Decode; callers map it to their
// own contract-shaped error without exposing parser text.
var errInvalid = errors.New("invalid JSON document")

// NumberToken asks Decode to accept only an unquoted JSON number token for this
// member. json.Number alone would also accept a quoted string.
type NumberToken struct{}

// DynamicValue asks Decode to accept one non-null JSON value at this member
// without fixing its shape; the route-specific parser validates the shape
// strictly afterwards.
type DynamicValue struct{}

// Decode validates raw as one strict JSON document, checks its object member
// names against spec, and decodes it into target with unknown struct fields
// rejected. A nil return means the document is acceptable.
func Decode(raw []byte, target any, spec map[string]any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errInvalid
	}
	if !ValidDocument(trimmed) {
		return errInvalid
	}
	if !validateMembers(trimmed, spec) {
		return errInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errInvalid
	}
	return nil
}

// ValidDocument rejects malformed UTF-8, unpaired escaped surrogates,
// invalid JSON, trailing data, and duplicate object member names anywhere in
// the document. It is shared by HTTP envelopes and MCP tool arguments so Go's
// encoding/json replacement of malformed input with U+FFFD cannot authorize or
// confirm an operation. A literal U+FFFD and valid surrogate pairs remain
// valid.
func ValidDocument(body []byte) bool {
	if !utf8.Valid(body) {
		return false
	}
	if !validEscapedSurrogates(body) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if !scanJSONValue(decoder) {
		return false
	}
	var extra any
	return decoder.Decode(&extra) == io.EOF
}

func validEscapedSurrogates(body []byte) bool {
	inString := false
	for index := 0; index < len(body); index++ {
		character := body[index]
		if !inString {
			if character == '"' {
				inString = true
			}
			continue
		}
		if character == '"' {
			inString = false
			continue
		}
		if character != '\\' {
			continue
		}
		if index+1 >= len(body) {
			return true
		}
		index++
		if body[index] != 'u' {
			continue
		}
		if index+4 >= len(body) {
			return true
		}
		code, ok := parseHex4(body[index+1 : index+5])
		if !ok {
			return true
		}
		index += 4
		if code >= 0xD800 && code <= 0xDBFF {
			if index+6 >= len(body) || body[index+1] != '\\' || body[index+2] != 'u' {
				return false
			}
			low, ok := parseHex4(body[index+3 : index+7])
			if !ok || low < 0xDC00 || low > 0xDFFF {
				return false
			}
			index += 6
			continue
		}
		if code >= 0xDC00 && code <= 0xDFFF {
			return false
		}
	}
	return true
}

func parseHex4(raw []byte) (int, bool) {
	if len(raw) != 4 {
		return 0, false
	}
	value := 0
	for _, character := range raw {
		value <<= 4
		switch {
		case character >= '0' && character <= '9':
			value += int(character - '0')
		case character >= 'a' && character <= 'f':
			value += int(character-'a') + 10
		case character >= 'A' && character <= 'F':
			value += int(character-'A') + 10
		default:
			return 0, false
		}
	}
	return value, true
}

func scanJSONValue(decoder *json.Decoder) bool {
	token, err := decoder.Token()
	if err != nil {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return false
			}
			key, ok := keyToken.(string)
			if !ok || seen[key] {
				return false
			}
			seen[key] = true
			if !scanJSONValue(decoder) {
				return false
			}
		}
		end, err := decoder.Token()
		return err == nil && end == json.Delim('}')
	case '[':
		for decoder.More() {
			if !scanJSONValue(decoder) {
				return false
			}
		}
		end, err := decoder.Token()
		return err == nil && end == json.Delim(']')
	default:
		return false
	}
}

// validateMembers walks the request with a schema-like spec, rejecting
// unknown/alias member names and explicit nulls. Syntax, UTF-8, surrogates and
// duplicate members are already covered by the shared ValidDocument.
func validateMembers(raw []byte, spec map[string]any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return validateObject(decoder, spec)
}

func validateObject(decoder *json.Decoder, spec map[string]any) bool {
	token, err := decoder.Token()
	if err != nil {
		return false
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return false
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return false
		}
		key, ok := keyToken.(string)
		if !ok {
			return false
		}
		nested, allowed := spec[key]
		if !allowed {
			return false
		}
		if nestedSpec, ok := nested.(map[string]any); ok {
			if !validateObject(decoder, nestedSpec) {
				return false
			}
			continue
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return false
		}
		trimmed := bytes.TrimSpace(value)
		if bytes.Equal(trimmed, []byte("null")) {
			return false
		}
		if _, dynamic := nested.(DynamicValue); dynamic {
			continue
		}
		if _, isNumber := nested.(NumberToken); isNumber {
			if !isJSONNumberToken(trimmed) {
				return false
			}
		}
	}
	end, err := decoder.Token()
	return err == nil && end == json.Delim('}')
}

func isJSONNumberToken(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	switch raw[0] {
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
	default:
		return false
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return false
	}
	return number.String() != ""
}
