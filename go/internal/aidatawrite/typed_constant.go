package aidatawrite

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const TypedV1 = "typed-v1"

// TypedConstantInput stores the wire values unchanged. The typed-v1 codec
// separately derives their canonical comparison forms.
type TypedConstantInput struct {
	Value         json.RawMessage
	ExpectedValue json.RawMessage
}

const constantTargetPrefix = "Константа."

// ValidTypedConstantTarget checks syntax only, never existence or admission.
func ValidTypedConstantTarget(target string) bool {
	name, ok := strings.CutPrefix(target, constantTargetPrefix)
	return ok && technicalIdentifier(name) && !isServiceMetadataName(name)
}

func technicalIdentifier(name string) bool {
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > 128 {
		return false
	}
	for i, r := range name {
		if r != '_' && unicode.ToUpper(r) == unicode.ToLower(r) && !(i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func typedConstantParameters(request PreviewRequest) (map[string]any, *LocalError) {
	if !ValidTypedConstantTarget(request.Target) || request.Value != "" || request.ExpectedValue != nil {
		return nil, invalidArgument("typed-v1 constant.set requires an exact Константа.<Имя> target and typed values.")
	}
	input := request.TypedConstant
	value, _, ok := parseConstantInput(input.Value, constantValue)
	if !ok {
		return nil, invalidArgument("parameters.value must be a supported typed-v1 value.")
	}
	parameters := map[string]any{"target": request.Target, "value": value}
	if len(input.ExpectedValue) != 0 {
		expected, _, ok := parseConstantInput(input.ExpectedValue, constantExpected)
		if !ok {
			return nil, invalidArgument("parameters.expectedValue must be a supported typed-v1 value or snapshot.")
		}
		parameters["expectedValue"] = expected
	}
	return parameters, nil
}

type constantValueRole int

const (
	constantValue    constantValueRole = iota // requested change, no set member
	constantExpected                          // expected value, set member is optional
	constantSnapshot                          // stored precondition/result, set is required
)

// constantScalar contains only comparable scalar members, never raw JSON.
// All instances represent the semantic snapshot, including explicit unset.
type constantScalar struct {
	set   bool
	tag   string
	clear bool
	value any // string or bool
}

// Send the decoded object, keeping normalization confined to plan comparisons.
func parseConstantInput(raw json.RawMessage, role constantValueRole) (map[string]any, constantScalar, bool) {
	object, ok := decodeJSONObject(raw)
	if !ok {
		return nil, constantScalar{}, false
	}
	scalar, valid := parseConstantScalar(object, role, true)
	return object, scalar, valid
}

func parseConstantScalar(raw any, role constantValueRole, input bool) (constantScalar, bool) {
	object, ok := raw.(map[string]any)
	if !ok {
		return constantScalar{}, false
	}
	keys := []string{"type"}
	if member, present := object["set"]; present {
		set, ok := member.(bool)
		if !ok || role == constantValue {
			return constantScalar{}, false
		}
		if !set {
			return constantScalar{}, exactKeys(object, "set")
		}
		keys = append(keys, "set")
	} else if role == constantSnapshot {
		return constantScalar{}, false
	}
	tag, ok := stringField(object, "type")
	if !ok {
		return constantScalar{}, false
	}
	kind := constantTagKind(tag)
	if kind == "" {
		return constantScalar{}, false
	}
	if clear, present := object["clear"]; present {
		return constantScalar{set: true, tag: tag, clear: true},
			clear == true && (kind == "reference" || kind == "enum") && exactKeys(object, append(keys, "clear")...)
	}
	if !exactKeys(object, append(keys, "value")...) {
		return constantScalar{}, false
	}
	value, valid := constantScalarValue(kind, object["value"], input)
	return constantScalar{set: true, tag: tag, value: value}, valid
}

func constantTagKind(tag string) string {
	switch tag {
	case "Строка":
		return "string"
	case "Число":
		return "number"
	case "Булево":
		return "boolean"
	case "Дата":
		return "date"
	}
	prefix, name, found := strings.Cut(tag, ".")
	if !found || !technicalIdentifier(name) {
		return ""
	}
	switch prefix {
	case "СправочникСсылка", "ДокументСсылка", "ПланВидовХарактеристикСсылка":
		return "reference"
	case "ПеречислениеСсылка":
		return "enum"
	}
	return ""
}

var constantDecimalPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func constantScalarValue(kind string, raw any, input bool) (any, bool) {
	if kind == "boolean" {
		value, ok := raw.(bool)
		return value, ok
	}
	value, ok := raw.(string)
	if !ok {
		return nil, false
	}
	switch kind {
	case "string":
		// The input limit is not the limit for an existing stored snapshot.
		return value, !input || validConstantValue(value)
	case "number":
		if len(value) > 64 || !constantDecimalPattern.MatchString(value) {
			return nil, false
		}
		// BSL removes trailing fractional zeroes and normalizes signed zero.
		canonical := value
		if strings.Contains(canonical, ".") {
			canonical = strings.TrimSuffix(strings.TrimRight(canonical, "0"), ".")
		}
		if canonical == "-0" {
			canonical = "0"
		}
		return canonical, input || value == canonical
	case "date":
		for _, layout := range []string{"2006-01-02", "15:04:05", "2006-01-02T15:04:05"} {
			if parsed, err := time.Parse(layout, value); err == nil && parsed.Format(layout) == value &&
				(layout == "15:04:05" || parsed.Year() > 0) {
				return value, true
			}
		}
	case "reference":
		canonical := strings.ToLower(value)
		return canonical, isUUID(value) && canonical != "00000000-0000-0000-0000-000000000000" &&
			(input || value == canonical)
	case "enum":
		return value, technicalIdentifier(value)
	}
	return nil, false
}

func sanitizeTypedConstantPlan(plan map[string]any) (map[string]any, *LocalError) {
	target, ok := stringField(plan, "target")
	if !ok || !ValidTypedConstantTarget(target) || plan["mode"] != "ordinary" || plan["valueEncoding"] != TypedV1 ||
		!exactKeys(plan, "mode", "target", "valueEncoding", "precondition", "changes", "postconditions") {
		return nil, invalidEnvelope()
	}
	pre, preOK := objectField(plan, "precondition")
	changes, changesOK := objectField(plan, "changes")
	post, postOK := objectField(plan, "postconditions")
	if !preOK || !changesOK || !postOK || !exactKeys(pre, "expectedValue") ||
		!exactKeys(changes, "value") || !exactKeys(post, "value") {
		return nil, invalidEnvelope()
	}
	_, expectedOK := parseConstantScalar(pre["expectedValue"], constantSnapshot, false)
	value, valueOK := parseConstantScalar(changes["value"], constantValue, false)
	postValue, postValueOK := parseConstantScalar(post["value"], constantValue, false)
	if !expectedOK || !valueOK || !postValueOK || value != postValue {
		return nil, invalidEnvelope()
	}
	// Every member and nested scalar has an exact, validated shape.
	return plan, nil
}

func typedConstantPlanMatches(plan map[string]any, input *TypedConstantInput) bool {
	if plan["valueEncoding"] != TypedV1 {
		return false
	}
	value, _ := parseConstantScalar(plan["changes"].(map[string]any)["value"], constantValue, false)
	_, requested, ok := parseConstantInput(input.Value, constantValue)
	if !ok || value != requested {
		return false
	}
	if len(input.ExpectedValue) == 0 {
		return true
	}
	pre, _ := parseConstantScalar(plan["precondition"].(map[string]any)["expectedValue"], constantSnapshot, false)
	_, expected, ok := parseConstantInput(input.ExpectedValue, constantExpected)
	return ok && pre == expected
}

func sanitizeTypedConstantResult(result map[string]any) (map[string]any, *LocalError) {
	target, ok := stringField(result, "target")
	if !ok || !ValidTypedConstantTarget(target) || result["valueEncoding"] != TypedV1 ||
		!exactKeys(result, "target", "valueEncoding", "previousValue", "value") {
		return nil, invalidEnvelope()
	}
	_, previousOK := parseConstantScalar(result["previousValue"], constantSnapshot, false)
	value, valueOK := parseConstantScalar(result["value"], constantSnapshot, false)
	if !previousOK || !valueOK || !value.set {
		return nil, invalidEnvelope()
	}
	return result, nil
}
