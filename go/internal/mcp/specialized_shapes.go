package mcpserver

import (
	"strings"

	"write-mcp-for-1c/internal/aidatawrite"
)

func specializedWriteShapes() []writeShape {
	var shapes []writeShape
	for _, family := range aidatawrite.SpecializedObjectFamilies() {
		target := family.TargetClass + ".Пример"
		for _, kind := range []string{aidatawrite.OperationObjectCreate, aidatawrite.OperationObjectUpdate, aidatawrite.OperationObjectMarkDeleted, aidatawrite.OperationObjectDelete} {
			if !aidatawrite.IsSpecializedObjectOperation(kind, target) {
				continue
			}
			shapes = append(shapes, writeShape{kind, family.PlanFormat, aidatawrite.TypedV1, "ordinary", 1,
				func(target string) bool {
					return strings.HasPrefix(target, family.TargetClass+".") && aidatawrite.IsSpecializedObjectOperation(kind, target)
				},
				specializedParameterSchema(kind, family), target,
				func(target string) map[string]any {
					out := map[string]any{"target": target}
					if kind != aidatawrite.OperationObjectCreate {
						out["reference"] = exampleReference(family.TargetClass + "Ссылка." + strings.TrimPrefix(target, family.TargetClass+"."))
					}
					if kind == aidatawrite.OperationObjectCreate || kind == aidatawrite.OperationObjectUpdate {
						fields := map[string]any{"Наименование": "Example name"}
						if kind == aidatawrite.OperationObjectCreate {
							switch family.PlanFormat {
							case "workflow-object-v1":
								fields["Дата"] = "2026-01-02T03:04:05"
							case "account-v1":
								fields["Код"], fields["Вид"] = "099", "Активный"
							default:
								fields["Код"] = "ExampleCode"
							}
						}
						out["fields"] = fields
					}
					return out
				}, "Ordinary mode is implicit; do not send mode, objectKind or valueEncoding. Replace synthetic fields/references with ones from applicable metadata; the service determines permissions, locking, applicability and postconditions."})
		}
	}
	return shapes
}

func specializedParameterSchema(kind string, family aidatawrite.SpecializedObjectFamily) func() map[string]any {
	return func() map[string]any {
		class := family.TargetClass
		props := map[string]any{"target": map[string]any{
			"type": "string", "pattern": `^` + class + `\.` + metadataIdentifierPattern + `$`,
			"not": map[string]any{"pattern": `^` + class + `\.[Aa][Ii][Rr]_`},
		}}
		required := []any{"target"}
		if kind != aidatawrite.OperationObjectCreate {
			props["reference"] = objectReferenceSchema(class + "Ссылка")
			required = append(required, "reference")
		}
		if kind == aidatawrite.OperationObjectUpdate || kind == aidatawrite.OperationObjectCreate {
			props["fields"] = specializedFieldsSchema(kind, family)
			required = append(required, "fields")
		}
		return previewParameterSchema(props, required)
	}
}

func objectReferenceSchema(prefix string) map[string]any {
	ref := catalogReferenceSchema()
	ref["properties"].(map[string]any)["type"] = map[string]any{"type": "string", "pattern": `^` + prefix + `\.` + metadataIdentifierPattern + `$`}
	return ref
}

func specializedFieldsSchema(kind string, family aidatawrite.SpecializedObjectFamily) map[string]any {
	text := map[string]any{"type": "string", "maxLength": 65536}
	name := map[string]any{"type": "string", "minLength": 1, "maxLength": 65536}
	props := map[string]any{"Наименование": name}
	if kind == aidatawrite.OperationObjectCreate && family.PlanFormat != "workflow-object-v1" {
		props["Код"] = name
		required := []any{"Код", "Наименование"}
		if family.PlanFormat == "account-v1" {
			values := enumSchemaValues("Активный", "Пассивный", "АктивноПассивный", "Active", "Passive", "ActivePassive")
			props["Вид"] = map[string]any{"oneOf": []any{values, previewParameterSchema(map[string]any{"type": enumSchema("ВидСчета"), "value": values}, []any{"type", "value"})}}
			required = append(required, "Вид")
		}
		return previewParameterSchema(props, required)
	}
	if family.PlanFormat == "account-v1" || family.PlanFormat == "exchange-node-v1" {
		return previewParameterSchema(props, []any{"Наименование"})
	}
	fields := map[string]any{"type": "object", "minProperties": 1, "properties": props}
	var forbidden []any
	var additional []any
	switch family.PlanFormat {
	case "characteristic-type-v1":
		forms := typedConstantValueSchema(false)["oneOf"].([]any)
		additional = []any{forms[0], forms[1], forms[2], forms[4]}
		fields["maxProperties"] = 64
		forbidden = []any{"ТипЗначения", "Родитель", "Владелец", "Код", "Ссылка", "ЭтоГруппа", "ПометкаУдаления", "Предопределенный", "Предопределённый", "ИмяПредопределенныхДанных", "ИмяПредопределённыхДанных", "ВерсияДанных", "Уровень", "ВладелецДополнительныхЗначений", "ИдентификаторДляФормул", "exists"}
	case "calculation-type-v1":
		additional = []any{text, map[string]any{"type": "boolean"}}
		forbidden = []any{"Код", "Ссылка", "ПометкаУдаления", "Предопределенный", "Предопределённый", "ИмяПредопределенныхДанных", "ИмяПредопределённыхДанных", "ВерсияДанных", "Версия", "reference", "state", "exists"}
		fields["description"] = "Own scalar attributes only. A number is supplied as an exact decimal string; strings and booleans use scalars."
	case "workflow-object-v1":
		additional = []any{text, map[string]any{"type": "boolean"}, map[string]any{"type": "number"}, objectReferenceSchema(`(Справочник|Документ|ПланВидовХарактеристик|ПланСчетов|ПланВидовРасчета|ПланОбмена|БизнесПроцесс|Задача)Ссылка`)}
		forbidden = []any{"Ссылка", "ВерсияДанных", "ПометкаУдаления", "Номер", "Версия", "reference", "state", "exists"}
		if family.TargetClass == "Задача" {
			forbidden = append(forbidden, "Выполнена", "БизнесПроцесс", "ТочкаМаршрута")
		} else {
			forbidden = append(forbidden, "Стартован", "Завершен", "ВедущаяЗадача")
		}
		if kind == aidatawrite.OperationObjectUpdate {
			forbidden = append(forbidden, "Дата")
		} else {
			props["Дата"] = map[string]any{"type": "string", "pattern": `^([0-9]{4}-[0-9]{2}-[0-9]{2}(T[0-9]{2}:[0-9]{2}:[0-9]{2})?|[0-9]{2}:[0-9]{2}:[0-9]{2})$`}
		}
		fields["description"] = "Own fields and task addressing use scalars or exact typed references as metadata permits. Prefer decimal strings for numbers. Route points are read-only and use names in receipts."
	}
	forbiddenNames := []any{map[string]any{"enum": forbidden}}
	if family.PlanFormat == "characteristic-type-v1" {
		forbiddenNames = append(forbiddenNames, map[string]any{"pattern": `^[Aa][Ii][Rr]_`})
	}
	fields["propertyNames"] = map[string]any{"pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"anyOf": forbiddenNames}}
	fields["additionalProperties"] = map[string]any{"oneOf": additional}
	return fields
}

func objectShapeClasses(shape writeShape) []string {
	switch shape.variant {
	case aidatawrite.MetadataCreateFormat:
		return []string{"Справочник"}
	case "legacy-object-create":
		return []string{"Справочник", "ПланВидовХарактеристик"}
	}
	if aidatawrite.IsSpecializedObjectOperation(shape.kind, shape.exampleTarget) {
		class, _, _ := strings.Cut(shape.exampleTarget, ".")
		return []string{class}
	}
	return nil
}

func writeShapeDescriptor(shape writeShape) map[string]any {
	out := map[string]any{
		"operationKind": shape.kind, "descriptorVersion": shape.version, "mode": shape.mode,
		"variant": shape.variant, "valueEncoding": optionalEncoding(shape.encoding),
	}
	if classes := objectShapeClasses(shape); classes != nil {
		out["targetClasses"] = classes
		out["modeInput"] = shape.variant == aidatawrite.MetadataCreateFormat
		if strings.HasPrefix(shape.kind, "object.") {
			switch {
			case shape.variant == aidatawrite.MetadataCreateFormat || shape.variant == "legacy-object-create":
				out["resultShape"] = "target,reference,objectKind"
			case shape.kind == aidatawrite.OperationObjectDelete:
				out["resultShape"] = "target,reference,exists:false"
			default:
				out["resultShape"] = "target,reference,state"
			}
		}
	}
	return out
}
