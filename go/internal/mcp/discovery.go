package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"write-mcp-for-1c/internal/aidatawrite"
)

func metadataToolSchema(argument string, maxLength int) map[string]any {
	return previewParameterSchema(map[string]any{
		argument: map[string]any{"type": "string", "minLength": 1, "maxLength": maxLength},
	}, []any{argument})
}

func metadataTool(ctx context.Context, client *aidatawrite.Client, name string, request *mcp.CallToolRequest) *mcp.CallToolResult {
	if request == nil || request.Params == nil {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	var arguments struct {
		Class        *string `json:"class"`
		MetadataName *string `json:"metadataName"`
	}
	argument := "class"
	if name == ToolGetMetadataDescription {
		argument = "metadataName"
	}
	if err := decodeStrict(request.Params.Arguments, &arguments, map[string]any{argument: nil}); err != nil {
		return toolResult(err.Envelope())
	}
	var payload any
	var localError *aidatawrite.LocalError
	switch {
	case name == ToolListMetadata && arguments.Class != nil:
		payload, localError = client.ListMetadataObjects(ctx, *arguments.Class)
	case name == ToolGetMetadataDescription && arguments.MetadataName != nil:
		payload, localError = client.GetMetadataDescription(ctx, *arguments.MetadataName)
	default:
		localError = writeArgumentsInvalid()
	}
	if localError != nil {
		return toolResult(localError.Envelope())
	}
	return toolResult(payload)
}

func writeSchemaToolSchema() map[string]any {
	return previewParameterSchema(map[string]any{
		"operationKind":     enumSchemaValues(supportedOperationKinds()...),
		"descriptorVersion": map[string]any{"type": "integer", "enum": []any{1, 2}},
		"mode":              enumSchemaValues("ordinary", "load"),
		"target":            map[string]any{"type": "string", "minLength": 1, "maxLength": 256},
		"valueEncoding":     enumSchema(aidatawrite.TypedV1),
	}, []any{"operationKind"})
}

var writeSchemaArgumentSpec = map[string]any{
	"operationKind": nil, "descriptorVersion": nil, "mode": nil, "target": nil, "valueEncoding": nil,
}

func writeSchemaTool(request *mcp.CallToolRequest) *mcp.CallToolResult {
	if request == nil || request.Params == nil {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	var arguments struct {
		OperationKind     string  `json:"operationKind"`
		DescriptorVersion *int    `json:"descriptorVersion"`
		Mode              *string `json:"mode"`
		Target            *string `json:"target"`
		ValueEncoding     *string `json:"valueEncoding"`
	}
	if err := decodeStrict(request.Params.Arguments, &arguments, writeSchemaArgumentSpec); err != nil {
		return toolResult(err.Envelope())
	}
	version := 1
	if arguments.DescriptorVersion != nil {
		version = *arguments.DescriptorVersion
	}
	mode := "ordinary"
	if arguments.Mode != nil {
		mode = *arguments.Mode
	}
	encoding := ""
	if arguments.ValueEncoding != nil {
		encoding = *arguments.ValueEncoding
		if encoding == "" {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
	}
	matches := func(shape writeShape) bool {
		specialized := aidatawrite.IsSpecializedObjectOperation(shape.kind, shape.exampleTarget)
		fixedEncoding := shape.variant == "catalog-row-v1" || aidatawrite.IsOrdinaryOperation(shape.kind) || specialized
		if shape.kind != arguments.OperationKind || shape.version != version || (shape.encoding != encoding && !(fixedEncoding && arguments.ValueEncoding == nil)) || mode != shape.mode {
			return false
		}
		if shape.kind == aidatawrite.OperationObjectCreate && ((arguments.Mode != nil) != (shape.variant == aidatawrite.MetadataCreateFormat)) {
			return false
		}
		return (!specialized || arguments.Mode == nil) && (arguments.Target == nil || shape.validTarget(*arguments.Target))
	}
	if arguments.Target == nil && strings.HasPrefix(arguments.OperationKind, "object.") && arguments.Mode == nil {
		var variants []any
		for _, shape := range writeShapes {
			if matches(shape) {
				variants = append(variants, writeShapeDescriptor(shape))
			}
		}
		if len(variants) != 0 {
			return toolResult(map[string]any{"success": true, "operationKind": arguments.OperationKind,
				"requiresTarget": true, "variants": variants, "notes": []string{
					"Pass an exact target to select one preview schema. A catalog object.create with explicit mode selects metadata-create instead.",
					"These are local MCP variants, not advertised service capabilities or write admission.",
				}})
		}
	}
	for _, shape := range writeShapes {
		if !matches(shape) {
			continue
		}
		target := shape.exampleTarget
		parameters := shape.parameters()
		if arguments.Target != nil {
			if !shape.validTarget(*arguments.Target) {
				continue
			}
			target = *arguments.Target
			props := parameters["properties"].(map[string]any)
			props["target"] = enumSchema(target)
			if aidatawrite.ValidCatalogTarget(target) {
				referenceType := "СправочникСсылка." + strings.TrimPrefix(target, "Справочник.")
				specializeReferenceType(props, "reference", referenceType)
				if fields, has := props["fields"].(map[string]any); has {
					if fp, has := fields["properties"].(map[string]any); has && strings.HasSuffix(shape.kind, ".update") {
						specializeReferenceType(fp, "Родитель", referenceType)
					}
				}
			}
			if aidatawrite.ValidDocumentTarget(target) {
				specializeReferenceType(props, "reference", "ДокументСсылка."+strings.TrimPrefix(target, "Документ."))
			}
			if aidatawrite.IsSpecializedObjectOperation(shape.kind, target) {
				class, name, _ := strings.Cut(target, ".")
				specializeReferenceType(props, "reference", class+"Ссылка."+name)
			}
		}
		example := shape.exampleParameters(target)
		schema := previewEnvelopeSchema(enumSchema(shape.kind), parameters)
		envelope := map[string]any{"schemaVersion": 1, "operationKind": shape.kind, "parameters": example}
		if version == 2 {
			schema["properties"].(map[string]any)["descriptorVersion"] = map[string]any{"type": "integer", "enum": []any{2}}
			schema["required"] = append(schema["required"].([]any), "descriptorVersion")
			envelope["descriptorVersion"] = 2
		}

		out := writeShapeDescriptor(shape)
		out["success"] = true
		out["previewSchema"] = schema
		out["example"] = envelope
		if arguments.Target != nil && objectShapeClasses(shape) != nil {
			class, _, _ := strings.Cut(target, ".")
			out["targetClasses"] = []string{class}
		}
		out["notes"] = []string{
			"This is a local MCP argument schema, not a target lookup, service compatibility check, or write admission.",
			"Follow the example discriminator: omit descriptorVersion for v1 and submit mode when required by this preview schema. Use get_metadata_description for actual target types; the example is illustrative.",
			"Portable identifier and date patterns describe the shape only. Preview checks exact syntax and calendar dates; AIDataWrite checks target applicability, metadata qualifiers and permissions.",
			shape.note,
		}
		return toolResult(out)
	}
	return toolResult((&aidatawrite.LocalError{
		ErrorKind: "invalid_argument", Message: "This operation, descriptor version, mode, encoding or target is not supported by this MCP server.",
	}).Envelope())
}

func specializeReferenceType(properties map[string]any, field, tag string) {
	if schema, ok := properties[field].(map[string]any); ok {
		schema["properties"].(map[string]any)["type"] = enumSchema(tag)
	}
}

func optionalEncoding(encoding string) any {
	if encoding == "" {
		return nil
	}
	return encoding
}

func mcpSupport(enableApply bool) map[string]any {
	shapes := make([]any, 0, len(writeShapes))
	for _, shape := range writeShapes {
		shapes = append(shapes, writeShapeDescriptor(shape))
	}
	return map[string]any{
		"source": "local-mcp", "applyEnabled": enableApply,
		"metadataTools":   []string{ToolListMetadata, ToolGetMetadataDescription},
		"writeSchemaTool": ToolGetWriteSchema, "previewVariants": shapes,
	}
}
