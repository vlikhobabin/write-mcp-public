package mcpserver

import (
	"strings"

	"write-mcp-for-1c/internal/aidatawrite"
)

// writeShapes describes what this MCP binary implements, not what the HTTP
// service advertises. Add an entry only alongside its preview and receipt codec.
// A kind may have more than one shape (format, target family, version or mode).
type writeShape struct {
	kind, variant, encoding, mode string
	version                       int
	validTarget                   func(string) bool
	parameters                    func() map[string]any
	exampleTarget                 string
	exampleParameters             func(string) map[string]any
	note                          string
}

var writeShapes = append([]writeShape{
	{aidatawrite.OperationConstantSet, "legacy-string", "", "ordinary", 1,
		aidatawrite.ValidTypedConstantTarget, constantParametersSchema, aidatawrite.TargetConstantHeader,
		func(target string) map[string]any { return map[string]any{"target": target, "value": "Example title"} },
		"Use the exact Константа.<Имя> target whose metadata type is only Строка. Omitted expectedValue captures current state. For typed constant.set, request valueEncoding: typed-v1 separately."},
	{aidatawrite.OperationConstantSet, aidatawrite.TypedV1, aidatawrite.TypedV1, "ordinary", 1,
		aidatawrite.ValidTypedConstantTarget, typedConstantParametersSchema, aidatawrite.TargetConstantHeader,
		func(target string) map[string]any {
			return map[string]any{"target": target, "value": map[string]any{"type": "Строка", "value": "Example title"}}
		},
		"Pick the exact tag and qualifiers from metadata; Число uses a decimal string. Omitted expectedValue captures current state; {set:false} requires unset; clear:true explicitly clears a reference or enum."},
	{aidatawrite.OperationElementCreate, "legacy-catalog-element", "", "ordinary", 1,
		exactTarget(aidatawrite.TargetCatalogValues), createParametersSchema, aidatawrite.TargetCatalogValues,
		func(target string) map[string]any {
			return map[string]any{"target": target, "fields": map[string]any{
				"Наименование": "Example element", "Владелец": exampleReference(aidatawrite.OwnerCatalogRefType),
				"Родитель": exampleReference(aidatawrite.TargetCatalogRefType),
			}}
		}, "Replace example references with exact references from the connected infobase."},
	{aidatawrite.OperationElementUpdate, "structural-catalog-v1", "", "ordinary", 1,
		aidatawrite.ValidCatalogTarget, catalogParametersSchema(aidatawrite.OperationElementUpdate, 1), aidatawrite.TargetCatalogValues,
		func(target string) map[string]any {
			p := exampleCatalogReferenceParameters(target)
			p["fields"] = map[string]any{"Наименование": "Example name"}
			return p
		}, "Replace the example reference with an exact reference from the connected infobase."},
	{aidatawrite.OperationElementMarkDeleted, "legacy-catalog-element", "", "ordinary", 1,
		exactTarget(aidatawrite.TargetCatalogValues), markDeleteParametersSchema, aidatawrite.TargetCatalogValues,
		exampleCatalogReferenceParameters, "Replace the example reference with an exact reference from the connected infobase."},
	{aidatawrite.OperationElementDelete, "legacy-catalog-element", "", "ordinary", 1,
		exactTarget(aidatawrite.TargetCatalogValues), markDeleteParametersSchema, aidatawrite.TargetCatalogValues,
		exampleCatalogReferenceParameters, "Replace the example reference with an exact reference from the connected infobase."},
	{aidatawrite.OperationObjectCreate, "legacy-object-create", "", "ordinary", 1,
		aidatawrite.ValidLegacyObjectCreateTarget, objectCreateParametersSchema, "Справочник.Пример",
		func(target string) map[string]any {
			fields := map[string]any{"Наименование": "Example element"}
			if strings.HasPrefix(target, "ПланВидовХарактеристик.") {
				fields["ТипЗначения"] = []string{"Строка"}
			}
			return map[string]any{"target": target, "objectKind": "element",
				"fields": fields}
		},
		"Catalogs also allow applicable group creation; the target may require additional metadata-driven fields. A characteristic type target requires ТипЗначения."},
}, append(append(append(catalogWriteShapes(), ordinaryWriteShapes()...), movementWriteShapes()...), specializedWriteShapes()...)...)

func supportedOperationKinds() []string {
	seen := make(map[string]bool)
	var kinds []string
	for _, shape := range writeShapes {
		if !seen[shape.kind] {
			seen[shape.kind] = true
			kinds = append(kinds, shape.kind)
		}
	}
	return kinds
}

func exactTarget(want string) func(string) bool {
	return func(got string) bool { return got == want }
}

func exampleReference(tag string) map[string]any {
	return map[string]any{"type": tag, "value": "11111111-1111-4111-8111-111111111111"}
}

func exampleCatalogReferenceParameters(target string) map[string]any {
	return map[string]any{"target": target, "reference": exampleReference("СправочникСсылка." + strings.TrimPrefix(target, "Справочник."))}
}

// Portable coarse identifier shape. Exact Unicode identifier rules remain in
// the runtime codec; using a Unicode regex class here breaks Python clients.
const metadataIdentifierPattern = `[^.\r\n]{1,128}`

func constantTargetSchema() map[string]any {
	return map[string]any{
		"type": "string", "pattern": `^Константа\.` + metadataIdentifierPattern + `$`,
		"not": map[string]any{"pattern": `^Константа\.[Aa][Ii][Rr]_`},
	}
}

func typedConstantParametersSchema() map[string]any {
	return previewParameterSchema(map[string]any{
		"target":        constantTargetSchema(),
		"value":         typedConstantValueSchema(false),
		"expectedValue": typedConstantValueSchema(true),
	}, []any{"target", "value"})
}

func typedConstantValueSchema(expected bool) map[string]any {
	stringPattern := func(pattern string) map[string]any {
		return map[string]any{"type": "string", "pattern": pattern}
	}
	referenceTag := stringPattern(`^(СправочникСсылка|ДокументСсылка|ПланВидовХарактеристикСсылка)\.` + metadataIdentifierPattern + `$`)
	enumTag := stringPattern(`^ПеречислениеСсылка\.` + metadataIdentifierPattern + `$`)
	uuid := stringPattern(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)
	uuid["not"] = map[string]any{"const": "00000000-0000-0000-0000-000000000000"}
	form := func(tag map[string]any, member string, spec map[string]any) map[string]any {
		properties := map[string]any{"type": tag, member: spec}
		if expected {
			properties["set"] = map[string]any{"const": true}
		}
		return previewParameterSchema(properties, []any{"type", member})
	}
	forms := []any{
		form(enumSchema("Строка"), "value", map[string]any{"type": "string", "maxLength": 65536}),
		form(enumSchema("Число"), "value", map[string]any{"type": "string", "maxLength": 64, "pattern": `^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`}),
		form(enumSchema("Булево"), "value", map[string]any{"type": "boolean"}),
		form(enumSchema("Дата"), "value", stringPattern(`^([0-9]{4}-[0-9]{2}-[0-9]{2}([T][0-9]{2}:[0-9]{2}:[0-9]{2})?|[0-9]{2}:[0-9]{2}:[0-9]{2})$`)),
		form(referenceTag, "value", uuid),
		form(enumTag, "value", stringPattern(`^`+metadataIdentifierPattern+`$`)),
		form(map[string]any{"anyOf": []any{referenceTag, enumTag}}, "clear", map[string]any{"const": true}),
	}
	if expected {
		forms = append(forms, previewParameterSchema(map[string]any{"set": map[string]any{"const": false}}, []any{"set"}))
	}
	return map[string]any{"type": "object", "oneOf": forms}
}

func catalogWriteShapes() []writeShape {
	var shapes []writeShape
	for _, kind := range []string{aidatawrite.OperationElementUpdate, aidatawrite.OperationElementMarkDeleted, aidatawrite.OperationElementDelete, aidatawrite.OperationGroupUpdate, aidatawrite.OperationGroupMarkDeleted, aidatawrite.OperationGroupDelete} {
		for _, version := range []int{1, 2} {
			if version == 1 && strings.HasPrefix(kind, "catalog.element.") {
				continue
			}
			variant := "structural-catalog-v1"
			if version == 2 {
				variant = "catalog-v2"
			}
			shapes = append(shapes, writeShape{kind, variant, "", "ordinary", version, aidatawrite.ValidCatalogTarget, catalogParametersSchema(kind, version), "Справочник.Пример", func(target string) map[string]any {
				p := exampleCatalogReferenceParameters(target)
				if strings.HasSuffix(kind, ".update") {
					p["fields"] = map[string]any{"Наименование": "Example name"}
				}
				return p
			}, "Use the exact target reference type and applicable fields; owner changes are not supported. V1 structural admission and V2 metadata applicability are decided by the service."})
		}
	}
	for _, kind := range []string{aidatawrite.OperationRowAdd, aidatawrite.OperationRowUpdate, aidatawrite.OperationRowDelete} {
		shapes = append(shapes, writeShape{kind, "catalog-row-v1", aidatawrite.TypedV1, "ordinary", 1, aidatawrite.ValidCatalogTarget, catalogParametersSchema(kind, 1), "Справочник.Пример", func(target string) map[string]any {
			p := exampleCatalogReferenceParameters(target)
			p["tabularSection"] = "Строки"
			if kind != aidatawrite.OperationRowDelete {
				p["fields"] = map[string]any{"Сумма": map[string]any{"type": "Число", "value": "1.5"}}
			}
			if kind != aidatawrite.OperationRowAdd {
				p["selector"] = map[string]any{"rowNumber": 1, "expectedFields": map[string]any{"Сумма": map[string]any{"type": "Число", "value": "2"}}}
			}
			return p
		}, "Select a unique row by 1-based position and expected fields, not by persistent row identity. Use applicable metadata column names; set:false is an expectation, not a write."})
	}
	for _, mode := range []string{"ordinary", "load"} {
		shapes = append(shapes, writeShape{aidatawrite.OperationObjectCreate, aidatawrite.MetadataCreateFormat, "", mode, 1, aidatawrite.ValidCatalogTarget, metadataCreateParametersSchema(mode), "Справочник.Пример", func(target string) map[string]any {
			return map[string]any{"target": target, "objectKind": "element", "mode": mode, "fields": map[string]any{"Наименование": "Example element"}}
		}, "Explicit mode opts in to metadata-create. Inspect skipped fields before applying. Scalar vs typed form depends on metadata; load is never a fallback."})
	}
	return shapes
}
func catalogTargetSchema() map[string]any {
	return map[string]any{"type": "string", "pattern": `^Справочник\.` + metadataIdentifierPattern + `$`, "not": map[string]any{"pattern": `^Справочник\.[Aa][Ii][Rr]_`}}
}
func catalogReferenceSchema() map[string]any {
	return previewParameterSchema(map[string]any{
		"type": map[string]any{"type": "string", "pattern": `^СправочникСсылка\.` + metadataIdentifierPattern + `$`},
		"value": map[string]any{
			"type": "string", "minLength": 36, "maxLength": 36,
			"pattern": `^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`,
			"not":     map[string]any{"const": "00000000-0000-0000-0000-000000000000"},
		},
	}, []any{"type", "value"})
}
func typedFieldMapSchema(expected bool) map[string]any {
	return map[string]any{"type": "object", "minProperties": 1, "propertyNames": map[string]any{"type": "string", "pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"pattern": `^([Aa][Ii][Rr]_|НомерСтроки$)`}}, "additionalProperties": typedConstantValueSchema(expected)}
}
func catalogParametersSchema(kind string, version int) func() map[string]any {
	return func() map[string]any {
		props := map[string]any{"target": catalogTargetSchema(), "reference": catalogReferenceSchema()}
		required := []any{"target", "reference"}
		if strings.HasPrefix(kind, "catalog.row.") {
			props["tabularSection"] = map[string]any{"type": "string", "pattern": `^` + metadataIdentifierPattern + `$`}
			required = append(required, "tabularSection")
			if kind != aidatawrite.OperationRowDelete {
				props["fields"] = typedFieldMapSchema(false)
				required = append(required, "fields")
			}
			if kind != aidatawrite.OperationRowAdd {
				props["selector"] = previewParameterSchema(map[string]any{"rowNumber": map[string]any{"type": "integer", "minimum": 1}, "expectedFields": typedFieldMapSchema(true)}, []any{"rowNumber", "expectedFields"})
				required = append(required, "selector")
			}
		} else if strings.HasSuffix(kind, ".update") {
			fields := map[string]any{"type": "object", "minProperties": 1, "properties": map[string]any{"Наименование": map[string]any{"type": "string"}, "Родитель": catalogReferenceSchema()}, "additionalProperties": false}
			if version == 1 && kind == aidatawrite.OperationElementUpdate {
				fields["properties"].(map[string]any)["Вес"] = map[string]any{"type": "number"}
			}
			if version == 2 {
				forms := typedConstantValueSchema(false)["oneOf"].([]any)
				fields["additionalProperties"] = map[string]any{"oneOf": []any{forms[0], forms[1], forms[2], forms[4]}}
				fields["maxProperties"] = 64
				fields["propertyNames"] = map[string]any{"pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"anyOf": []any{map[string]any{"enum": []any{"Владелец", "Код", "Ссылка", "ЭтоГруппа", "ПометкаУдаления", "Предопределенный", "Предопределённый", "ИмяПредопределенныхДанных", "ИмяПредопределённыхДанных", "ВерсияДанных", "Уровень"}}, map[string]any{"pattern": `^[Aa][Ii][Rr]_`}}}}
			}
			props["fields"] = fields
			required = append(required, "fields")
		}
		return previewParameterSchema(props, required)
	}
}
func metadataCreateParametersSchema(mode string) func() map[string]any {
	return func() map[string]any {
		return previewParameterSchema(map[string]any{"target": catalogTargetSchema(), "objectKind": enumSchema("element"), "mode": enumSchema(mode), "fields": map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"pattern": `^[Aa][Ii][Rr]_`}}, "additionalProperties": true, "description": "Metadata-owned values: scalar strings/numbers/booleans or exact {type,value}; dates and enum names may be scalar; typed numbers use decimal strings. Known optional locally unsuitable values may be skipped by service."}}, []any{"target", "objectKind", "mode", "fields"})
	}
}
