package mcpserver

import (
	"write-mcp-for-1c/internal/aidatawrite"
)

func enumSchema(value string) map[string]any {
	return map[string]any{
		"type": "string",
		"enum": []any{value},
	}
}

func referenceSchema(referenceType string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"type":  enumSchema(referenceType),
			"value": map[string]any{"type": "string", "minLength": 36, "maxLength": 36},
		},
		"required":             []any{"type", "value"},
		"additionalProperties": false,
	}
}

func previewParameterSchema(properties map[string]any, required []any) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func createFieldsSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"Наименование": map[string]any{"type": "string", "minLength": 1, "maxLength": 100},
			"Вес":          map[string]any{"type": "number"},
			"Владелец":     referenceSchema(aidatawrite.OwnerCatalogRefType),
			"Родитель":     referenceSchema(aidatawrite.TargetCatalogRefType),
		},
		"required":             []any{"Наименование", "Владелец", "Родитель"},
		"additionalProperties": false,
	}
}

func updateFieldsSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"Наименование": map[string]any{"type": "string", "minLength": 1, "maxLength": 100},
			"Вес":          map[string]any{"type": "number"},
		},
		"minProperties":        1,
		"additionalProperties": false,
	}
}

func previewToolSchema() map[string]any {
	schema := previewEnvelopeSchema(enumSchemaValues(supportedOperationKinds()...), map[string]any{"type": "object"})
	schema["properties"].(map[string]any)["descriptorVersion"] = map[string]any{"type": "integer", "enum": []any{2}}
	return schema
}

func previewEnvelopeSchema(kind, parameters map[string]any) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"schemaVersion": map[string]any{
				"type": "integer",
				"enum": []any{1},
			},
			"operationKind": kind,
			"parameters":    parameters,
			"correlationId": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 128,
			},
		},
		"required":             []any{"schemaVersion", "operationKind", "parameters"},
		"additionalProperties": false,
	}
}

func constantParametersSchema() map[string]any {
	return previewParameterSchema(
		map[string]any{
			"target":        constantTargetSchema(),
			"value":         map[string]any{"type": "string", "maxLength": 65536},
			"expectedValue": map[string]any{"type": "string", "maxLength": 65536},
		},
		[]any{"target", "value"},
	)
}

func createParametersSchema() map[string]any {
	return previewParameterSchema(
		map[string]any{
			"target": enumSchema(aidatawrite.TargetCatalogValues),
			"fields": createFieldsSchema(),
		},
		[]any{"target", "fields"},
	)
}

func updateParametersSchema() map[string]any {
	return previewParameterSchema(
		map[string]any{
			"target":    enumSchema(aidatawrite.TargetCatalogValues),
			"reference": referenceSchema(aidatawrite.TargetCatalogRefType),
			"fields":    updateFieldsSchema(),
		},
		[]any{"target", "reference", "fields"},
	)
}

func markDeleteParametersSchema() map[string]any {
	reference := catalogReferenceSchema()
	reference["properties"].(map[string]any)["type"] = enumSchema(aidatawrite.TargetCatalogRefType)
	return previewParameterSchema(
		map[string]any{
			"target":    enumSchema(aidatawrite.TargetCatalogValues),
			"reference": reference,
		},
		[]any{"target", "reference"},
	)
}

func objectCreateParametersSchema() map[string]any {
	schema := previewParameterSchema(
		map[string]any{
			"target": map[string]any{
				"type":      "string",
				"minLength": 12,
				"maxLength": 256,
				"pattern":   `^(Справочник|ПланВидовХарактеристик)\.` + metadataIdentifierPattern + `$`,
			},
			"objectKind": enumSchemaValues(
				aidatawrite.ObjectKindElement,
				aidatawrite.ObjectKindGroup,
			),
			"fields": objectCreateFieldsSchema(),
		},
		[]any{"target", "objectKind", "fields"},
	)
	schema["if"] = map[string]any{"properties": map[string]any{
		"target": map[string]any{"pattern": `^ПланВидовХарактеристик\.`},
	}}
	schema["then"] = map[string]any{"properties": map[string]any{
		"objectKind": enumSchema(aidatawrite.ObjectKindElement),
		"fields": map[string]any{
			"required":   []any{aidatawrite.FieldValueType},
			"properties": map[string]any{aidatawrite.FieldValueType: objectCreateTypeDescriptionSchema()},
		},
	}}
	schema["else"] = map[string]any{"properties": map[string]any{
		"fields": map[string]any{"properties": map[string]any{
			aidatawrite.FieldValueType: map[string]any{"not": map[string]any{"type": "array"}},
		}},
	}}
	return schema
}

func enumSchemaValues(values ...string) map[string]any {
	raw := make([]any, 0, len(values))
	for _, value := range values {
		raw = append(raw, value)
	}
	return map[string]any{"type": "string", "enum": raw}
}

// objectCreateFieldsSchema is the exact dynamic sub-schema of object.create:
// field names are metadata attribute names, not a hardcoded catalog list, and
// values are limited to the supported scalar/reference/type-description shapes.
func objectCreateFieldsSchema() map[string]any {
	return map[string]any{
		"type":          "object",
		"maxProperties": 64,
		"required":      []any{aidatawrite.FieldName},
		"properties": map[string]any{
			aidatawrite.FieldName: map[string]any{"type": "string", "minLength": 1, "maxLength": 65536},
			aidatawrite.FieldValueType: map[string]any{"anyOf": []any{
				map[string]any{"type": "string", "maxLength": 65536},
				map[string]any{"type": "boolean"},
				map[string]any{"type": "number"},
				objectCreateTypeDescriptionSchema(),
			}},
		},
		"propertyNames": map[string]any{
			"type":      "string",
			"minLength": 1,
			"maxLength": 128,
		},
		"additionalProperties": map[string]any{
			"oneOf": []any{
				map[string]any{"type": "string", "maxLength": 65536},
				map[string]any{"type": "boolean"},
				map[string]any{"type": "number"},
				map[string]any{
					"type": "object",
					"properties": map[string]any{
						"type":  objectCreateReferenceTypeSchema(),
						"value": map[string]any{"type": "string", "minLength": 36, "maxLength": 36},
					},
					"required":             []any{"type", "value"},
					"additionalProperties": false,
				},
			},
		},
	}
}

func objectCreateReferenceTypeSchema() map[string]any {
	return map[string]any{
		"type":    "string",
		"pattern": `^(СправочникСсылка|ПланВидовХарактеристикСсылка)\.` + metadataIdentifierPattern + `$`,
	}
}

func objectCreateTypeDescriptionSchema() map[string]any {
	return map[string]any{
		"type": "array", "minItems": 1, "maxItems": 64, "uniqueItems": true,
		"items": map[string]any{"anyOf": []any{
			enumSchemaValues("Строка", "Число", "Дата", "Булево", "ДвоичныеДанные", "УникальныйИдентификатор", "ХранилищеЗначения"),
			map[string]any{
				"type": "string", "maxLength": 128,
				"pattern": `^(Справочник|Документ|ПланВидовХарактеристик|ПланСчетов|ПланВидовРасчета|ПланОбмена|Перечисление)Ссылка\.` + metadataIdentifierPattern + `$`,
				"not":     map[string]any{"pattern": `\.[Aa][Ii][Rr]_`},
			},
		}},
	}
}

func noArgumentsSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           map[string]any{},
		"additionalProperties": false,
	}
}

func applyToolSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"schemaVersion": map[string]any{
				"type": "integer",
				"enum": []any{1},
			},
			"operationId": map[string]any{
				"type":      "string",
				"minLength": 36,
				"maxLength": 36,
			},
			"previewToken": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": aidatawrite.MaxPreviewTokenLength,
			},
			"idempotencyKey": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 128,
			},
			"correlationId": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 128,
			},
		},
		"required": []any{
			"schemaVersion", "operationId", "previewToken", "idempotencyKey",
		},
		"additionalProperties": false,
	}
}

func operationToolSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"operationId": map[string]any{
				"type":      "string",
				"minLength": 36,
				"maxLength": 36,
			},
			"correlationId": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 128,
			},
		},
		"required":             []any{"operationId"},
		"additionalProperties": false,
	}
}
