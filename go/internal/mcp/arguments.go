package mcpserver

import (
	"bytes"
	"encoding/json"

	"write-mcp-for-1c/internal/aidatawrite"
	"write-mcp-for-1c/internal/strictjson"
)

type previewArguments struct {
	DescriptorVersion *int               `json:"descriptorVersion"`
	SchemaVersion     *int               `json:"schemaVersion"`
	OperationKind     *string            `json:"operationKind"`
	Parameters        *previewParameters `json:"parameters"`
	CorrelationID     *string            `json:"correlationId"`
}

type previewParameters struct {
	Target          *string            `json:"target"`
	Value           json.RawMessage    `json:"value"`
	ExpectedValue   json.RawMessage    `json:"expectedValue"`
	Reference       *referenceArgument `json:"reference"`
	ObjectKind      *string            `json:"objectKind"`
	Fields          json.RawMessage    `json:"fields"`
	Mode            *string            `json:"mode"`
	TabularSection  *string            `json:"tabularSection"`
	Selector        json.RawMessage    `json:"selector"`
	Sections        json.RawMessage    `json:"tabularSections"`
	Key             json.RawMessage    `json:"key"`
	Filter          json.RawMessage    `json:"filter"`
	Records         json.RawMessage    `json:"records"`
	Registrar       json.RawMessage    `json:"registrar"`
	ExpectedRecords json.RawMessage    `json:"expectedRecords"`
}

type referenceArgument struct {
	Type  *string `json:"type"`
	Value *string `json:"value"`
}

type fieldsArgument struct {
	Name   *string            `json:"Наименование"`
	Weight *json.Number       `json:"Вес"`
	Owner  *referenceArgument `json:"Владелец"`
	Parent *referenceArgument `json:"Родитель"`
}

type applyArguments struct {
	SchemaVersion  *int    `json:"schemaVersion"`
	OperationID    *string `json:"operationId"`
	PreviewToken   *string `json:"previewToken"`
	IdempotencyKey *string `json:"idempotencyKey"`
	CorrelationID  *string `json:"correlationId"`
}

type operationArguments struct {
	OperationID   *string `json:"operationId"`
	CorrelationID *string `json:"correlationId"`
}

// Exact member-name specs for write-tool arguments. The Go struct decoder is
// case-insensitive, so these specs are what make an alias such as
// "parameters.ExpectedValue" invalid instead of silently becoming a missing
// CAS field. nil marks a non-nullable leaf.
var previewArgumentSpec = map[string]any{
	"schemaVersion":     nil,
	"descriptorVersion": nil,
	"operationKind":     nil,
	"parameters": map[string]any{
		"target":        nil,
		"value":         strictjson.DynamicValue{},
		"expectedValue": strictjson.DynamicValue{},
		"reference": map[string]any{
			"type":  nil,
			"value": nil,
		},
		"objectKind":      nil,
		"fields":          strictjson.DynamicValue{},
		"mode":            nil,
		"tabularSection":  nil,
		"selector":        strictjson.DynamicValue{},
		"tabularSections": strictjson.DynamicValue{},
		"key":             strictjson.DynamicValue{},
		"filter":          strictjson.DynamicValue{},
		"records":         strictjson.DynamicValue{},
		"registrar":       strictjson.DynamicValue{},
		"expectedRecords": strictjson.DynamicValue{},
	},
	"correlationId": nil,
}

// narrowFieldsSpec is the exact member list for the four catalog.element.*
// fields. object.create uses the metadata-driven dynamic schema instead.
var narrowFieldsSpec = map[string]any{
	"Наименование": nil,
	"Вес":          strictjson.NumberToken{},
	"Владелец": map[string]any{
		"type":  nil,
		"value": nil,
	},
	"Родитель": map[string]any{
		"type":  nil,
		"value": nil,
	},
}

var applyArgumentSpec = map[string]any{
	"schemaVersion":  nil,
	"operationId":    nil,
	"previewToken":   nil,
	"idempotencyKey": nil,
	"correlationId":  nil,
}

var operationArgumentSpec = map[string]any{
	"operationId":   nil,
	"correlationId": nil,
}

func hasPreviewFields(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) > 0
}

func decodeNarrowPreviewFields(raw json.RawMessage) (*fieldsArgument, *aidatawrite.LocalError) {
	var fields fieldsArgument
	if localError := decodeStrict(raw, &fields, narrowFieldsSpec); localError != nil {
		return nil, localError
	}
	return &fields, nil
}

func previewReference(raw *referenceArgument, expectedType string) (*aidatawrite.Reference, *aidatawrite.LocalError) {
	if raw == nil || raw.Type == nil || raw.Value == nil || *raw.Type != expectedType {
		return nil, writeArgumentsInvalid()
	}
	return &aidatawrite.Reference{Type: *raw.Type, Value: *raw.Value}, nil
}

func previewElementFields(raw fieldsArgument, create bool) (*aidatawrite.ElementFields, *aidatawrite.LocalError) {
	fields := &aidatawrite.ElementFields{Name: raw.Name, Weight: raw.Weight}
	if create {
		if raw.Owner == nil || raw.Parent == nil {
			return nil, writeArgumentsInvalid()
		}
		owner, localError := previewReference(raw.Owner, aidatawrite.OwnerCatalogRefType)
		if localError != nil {
			return nil, localError
		}
		parent, localError := previewReference(raw.Parent, aidatawrite.TargetCatalogRefType)
		if localError != nil {
			return nil, localError
		}
		fields.Owner = owner
		fields.Parent = parent
	} else if raw.Owner != nil || raw.Parent != nil {
		return nil, writeArgumentsInvalid()
	}
	if !create && raw.Name == nil && raw.Weight == nil {
		return nil, writeArgumentsInvalid()
	}
	return fields, nil
}
