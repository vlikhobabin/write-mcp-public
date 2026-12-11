package mcpserver

import (
	"strings"

	"write-mcp-for-1c/internal/aidatawrite"
)

func ordinaryWriteShapes() []writeShape {
	var shapes []writeShape
	for _, kind := range []string{aidatawrite.OperationDocumentCreate, aidatawrite.OperationDocumentUpdate, aidatawrite.OperationDocumentMarkDeleted, aidatawrite.OperationDocumentDelete} {
		shapes = append(shapes, writeShape{kind, aidatawrite.DocumentFormat, aidatawrite.TypedV1, "ordinary", 1,
			aidatawrite.ValidDocumentTarget, func() map[string]any { return documentParametersSchema(kind) }, "Документ.Пример",
			func(target string) map[string]any {
				p := map[string]any{"target": target, "mode": "ordinary"}
				if kind != aidatawrite.OperationDocumentCreate {
					p["reference"] = exampleReference("ДокументСсылка." + strings.TrimPrefix(target, "Документ."))
				}
				if kind == aidatawrite.OperationDocumentCreate || kind == aidatawrite.OperationDocumentUpdate {
					p["fields"] = map[string]any{"Комментарий": map[string]any{"type": "Строка", "value": "Example comment"}}
				}
				return p
			}, "Ordinary mode does not post or unpost a document. Update can preserve an existing posted flag; mark/delete are for unposted documents. Use exact metadata names, 1-based positions with expectedFields, and replace with rows:[] for explicit clearing."})
	}
	shapes = append(shapes, writeShape{aidatawrite.OperationDocumentPost, aidatawrite.DocumentPostFormat, "", "ordinary", 1,
		aidatawrite.ValidDocumentTarget, func() map[string]any { return documentParametersSchema(aidatawrite.OperationDocumentPost) }, "Документ.Пример",
		func(target string) map[string]any {
			return map[string]any{"target": target, "mode": "ordinary", "reference": exampleReference("ДокументСсылка." + strings.TrimPrefix(target, "Документ."))}
		}, "Posts or reposts one existing document by exact typed reference. Preview shows the document's version and posted flag, not predicted movements. Apply uses native posting and may run configuration handlers."})
	for _, kind := range []string{aidatawrite.OperationInformationRecordCreate, aidatawrite.OperationInformationRecordUpdate, aidatawrite.OperationInformationRecordDelete,
		aidatawrite.OperationInformationSetAppend, aidatawrite.OperationInformationSetReplace} {
		isSet := strings.HasPrefix(kind, "information_register.set.")
		format := aidatawrite.InformationRecordFormat
		note := "Use every key dimension (and full date-time Период for periodic registers) with exact metadata names; create supplies all resources and attributes, update a nonempty subset."
		if isSet {
			format = aidatawrite.InformationSetFormat
			note = "Use a nonempty subset of the register's main filter fields. Every submitted record must have a complete key within the filter and all resources and attributes. An explicit records:[] replaces the bounded area with an empty set; omission is invalid. No expectedRecords member."
		}
		shapes = append(shapes, writeShape{kind, format, aidatawrite.TypedV1, "ordinary", 1,
			aidatawrite.ValidInformationRegisterTarget, func() map[string]any { return informationParametersSchema(kind, isSet) }, "РегистрСведений.Пример",
			func(target string) map[string]any {
				p := map[string]any{"target": target, "mode": "ordinary"}
				key := map[string]any{"Измерение": map[string]any{"type": "Строка", "value": "Example key"}}
				fields := map[string]any{"Ресурс": map[string]any{"type": "Число", "value": "1.25"}}
				if isSet {
					p["filter"] = key
					p["records"] = []any{map[string]any{"key": key, "fields": fields}}
				} else {
					p["key"] = key
					if kind != aidatawrite.OperationInformationRecordDelete {
						p["fields"] = fields
					}
				}
				return p
			}, note})
	}
	return shapes
}

func ordinaryTargetSchema(prefix string) map[string]any {
	return map[string]any{"type": "string", "pattern": `^` + prefix + `\.` + metadataIdentifierPattern + `$`,
		"not": map[string]any{"pattern": `^` + prefix + `\.[Aa][Ii][Rr]_`}}
}

func ordinaryTypedMapSchema(expected, nonempty bool) map[string]any {
	m := map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": `^` + metadataIdentifierPattern + `$`}, "additionalProperties": typedConstantValueSchema(expected)}
	if nonempty {
		m["minProperties"] = 1
	}
	return m
}

func documentParametersSchema(kind string) map[string]any {
	props := map[string]any{"target": ordinaryTargetSchema("Документ"), "mode": enumSchema("ordinary")}
	required := []any{"target", "mode"}
	if kind != aidatawrite.OperationDocumentCreate {
		ref := catalogReferenceSchema()
		ref["properties"].(map[string]any)["type"] = map[string]any{"type": "string", "pattern": `^ДокументСсылка\.` + metadataIdentifierPattern + `$`}
		props["reference"] = ref
		required = append(required, "reference")
	}
	if kind != aidatawrite.OperationDocumentCreate && kind != aidatawrite.OperationDocumentUpdate {
		return previewParameterSchema(props, required)
	}
	header := ordinaryTypedMapSchema(false, true)
	header["propertyNames"].(map[string]any)["not"] = map[string]any{"enum": []any{"Ссылка", "ВерсияДанных", "ПометкаУдаления", "Проведен"}}
	props["fields"] = header
	var sections []any
	for _, action := range []string{"append", "replace", "update"} {
		if action == "update" && kind == aidatawrite.OperationDocumentCreate {
			continue
		}
		row := map[string]any{"fields": ordinaryTypedMapSchema(false, true)}
		rowRequired := []any{"fields"}
		if action == "update" {
			row["selector"] = previewParameterSchema(map[string]any{"rowNumber": map[string]any{"type": "integer", "minimum": 1}, "expectedFields": ordinaryTypedMapSchema(true, true)}, []any{"rowNumber", "expectedFields"})
			rowRequired = append(rowRequired, "selector")
		}
		rows := map[string]any{"type": "array", "items": previewParameterSchema(row, rowRequired)}
		if action != "replace" {
			rows["minItems"] = 1
		}
		sections = append(sections, previewParameterSchema(map[string]any{
			"name":   map[string]any{"type": "string", "pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"pattern": `^[Aa][Ii][Rr]_`}},
			"action": enumSchema(action), "rows": rows,
		}, []any{"name", "action", "rows"}))
	}
	props["tabularSections"] = map[string]any{"type": "array", "items": map[string]any{"oneOf": sections}}
	schema := previewParameterSchema(props, required)
	if kind == aidatawrite.OperationDocumentUpdate {
		schema["anyOf"] = []any{map[string]any{"required": []any{"fields"}}, map[string]any{"required": []any{"tabularSections"}, "properties": map[string]any{"tabularSections": map[string]any{"minItems": 1}}}}
	}
	return schema
}

func informationKeySchema() map[string]any {
	key := ordinaryTypedMapSchema(false, true)
	key["properties"] = map[string]any{"Период": previewParameterSchema(map[string]any{"type": enumSchema("Дата"), "value": map[string]any{"type": "string", "pattern": `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$`, "not": map[string]any{"const": "0001-01-01T00:00:00"}}}, []any{"type", "value"})}
	return key
}

func informationParametersSchema(kind string, isSet bool) map[string]any {
	props := map[string]any{"target": ordinaryTargetSchema("РегистрСведений"), "mode": enumSchema("ordinary")}
	required := []any{"target", "mode"}
	if isSet {
		props["filter"] = informationKeySchema()
		rows := map[string]any{"type": "array", "maxItems": aidatawrite.MaxInformationSetRecords,
			"items": previewParameterSchema(map[string]any{"key": informationKeySchema(), "fields": ordinaryTypedMapSchema(false, false)}, []any{"key", "fields"})}
		if kind == aidatawrite.OperationInformationSetAppend {
			rows["minItems"] = 1
		}
		props["records"] = rows
		required = append(required, "filter", "records")
	} else {
		props["key"] = informationKeySchema()
		required = append(required, "key")
		if kind != aidatawrite.OperationInformationRecordDelete {
			props["fields"] = ordinaryTypedMapSchema(false, kind == aidatawrite.OperationInformationRecordUpdate)
			required = append(required, "fields")
		}
	}
	return previewParameterSchema(props, required)
}
