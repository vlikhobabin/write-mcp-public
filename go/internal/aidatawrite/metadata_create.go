package aidatawrite

import (
	"encoding/json"
	"strings"
)

const MetadataCreateFormat = "object-create-metadata-v1"

type MetadataCreateInput struct {
	Mode   string
	Fields json.RawMessage
}

func validMetadataCreateMode(mode string) bool { return mode == "ordinary" || mode == "load" }
func metadataCreateParameters(req PreviewRequest) (map[string]any, *LocalError) {
	in := req.MetadataCreate
	if req.OperationKind != OperationObjectCreate || !ValidCatalogTarget(req.Target) || req.ObjectKind != ObjectKindElement || !validMetadataCreateMode(in.Mode) || req.ObjectFields != nil || req.Reference != nil || req.Fields != nil || req.TypedConstant != nil || req.Value != "" || req.ExpectedValue != nil {
		return nil, invalidArgument("Explicit mode requires object.create of a catalog element.")
	}
	fields, ok := decodeJSONObject(in.Fields)
	if !ok {
		return nil, invalidArgument("fields must be an object.")
	}
	for name := range fields {
		if !validMetadataCreateFieldName(name) {
			return nil, invalidArgument("Invalid field name.")
		}
	}
	// Known optional fields with unsuitable values can be individually skipped by
	// AIDataWrite. Do not preempt that policy by validating values against an
	// invented schema or the older ObjectFields codec.
	return map[string]any{"target": req.Target, "mode": in.Mode, "objectKind": req.ObjectKind, "fields": in.Fields}, nil
}

func metadataCreateScalar(raw any, input bool) (constantScalar, bool) {
	if obj, ok := raw.(map[string]any); ok {
		tag, _ := stringField(obj, "type")
		if constantTagKind(tag) == "" {
			prefix, name, found := strings.Cut(tag, ".")
			if found && technicalIdentifier(name) && (prefix == "ПланСчетовСсылка" || prefix == "ПланВидовРасчетаСсылка" || prefix == "ПланОбменаСсылка") && exactKeys(obj, "type", "value") {
				v, valid := constantScalarValue("reference", obj["value"], input)
				return constantScalar{set: true, tag: tag, value: v}, valid
			}
		}
	}
	s, ok := parseConstantScalar(raw, constantValue, input)
	return s, ok && !s.clear
}

func sanitizeMetadataCreatePlan(plan map[string]any) (map[string]any, *LocalError) {
	target, t := stringField(plan, "target")
	mode, m := stringField(plan, "mode")
	pre, p := objectField(plan, "precondition")
	changes, c := objectField(plan, "changes")
	post, s := objectField(plan, "postconditions")
	skipped, k := plan["skipped"].([]any)
	if !t || !m || !p || !c || !s || !k || !validMetadataCreateMode(mode) || !ValidCatalogTarget(target) || plan["format"] != MetadataCreateFormat || !exactKeys(plan, "format", "mode", "target", "precondition", "changes", "postconditions", "skipped") || !exactKeys(pre, "objectKind") || pre["objectKind"] != ObjectKindElement || !exactKeys(post, "objectKind", "referenceReturned") || post["objectKind"] != ObjectKindElement || !sanitizeExactBool(post, "referenceReturned", true) {
		return nil, invalidEnvelope()
	}
	for name, raw := range changes {
		if !validMetadataCreateFieldName(name) {
			return nil, invalidEnvelope()
		}
		if _, ok := metadataCreateScalar(raw, false); !ok {
			return nil, invalidEnvelope()
		}
	}
	seen := map[string]bool{}
	for _, raw := range skipped {
		o, ok := raw.(map[string]any)
		if !ok || !exactKeys(o, "field", "code", "reason") || o["code"] != "invalid_parameter" {
			return nil, invalidEnvelope()
		}
		name, ok := stringField(o, "field")
		if !ok || !validMetadataCreateFieldName(name) || seen[name] || !validMetadataCreateSkipReason(name, o["reason"]) {
			return nil, invalidEnvelope()
		}
		if _, has := changes[name]; has {
			return nil, invalidEnvelope()
		}
		seen[name] = true
	}
	return plan, nil
}

// These are the four fixed public reasons in the metadata-create preview.
// Never expose arbitrary diagnostics through the skipped-field entries.
func validMetadataCreateSkipReason(field string, raw any) bool {
	reason, ok := raw.(string)
	if !ok {
		return false
	}
	switch reason {
	case "Значение не соответствует типу или квалификаторам поля.", "Тип поля не поддерживается.":
		return field != FieldOwner // structural when applicable; never skipped
	case "Пустой код при автонумерации не применяется; опустите поле.":
		return field == FieldCode
	case "Родитель несовместим с целью по виду или владельцу.":
		return field == FieldParent
	default:
		return false
	}
}

func metadataCreatePlanMatches(plan map[string]any, req PreviewRequest) bool {
	if plan["format"] != MetadataCreateFormat || plan["mode"] != req.MetadataCreate.Mode {
		return false
	}
	fields, _ := decodeJSONObject(req.MetadataCreate.Fields)
	changes, _ := objectField(plan, "changes")
	skipped, _ := plan["skipped"].([]any)
	if len(fields) != len(changes)+len(skipped) {
		return false
	}
	for _, raw := range skipped {
		o := raw.(map[string]any)
		name := o["field"].(string)
		if _, has := fields[name]; !has {
			return false
		}
	}
	for name, raw := range changes {
		requested, has := fields[name]
		if !has {
			return false
		}
		scalar, _ := metadataCreateScalar(raw, false)
		switch v := requested.(type) {
		case string:
			if scalar.value != v || (scalar.tag != "Строка" && scalar.tag != "Дата" && constantTagKind(scalar.tag) != "enum") {
				return false
			}
		case bool:
			if scalar.tag != "Булево" || scalar.value != v {
				return false
			}
		case json.Number:
			sv, ok := scalar.value.(string)
			if !ok || scalar.tag != "Число" || !numbersEqual(v.String(), sv) {
				return false
			}
		case map[string]any:
			rs, ok := metadataCreateScalar(v, true)
			if !ok || rs != scalar {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validMetadataCreateFieldName(name string) bool {
	if !validFieldIdentifier(name) {
		return false
	}
	switch strings.ToLower(name) {
	case "ссылка", "версияданных", "этогруппа", "пометкаудаления", "предопределённый", "предопределенный", "уровень", "имяпредопределённыхданных", "имяпредопределенныхданных":
		return false
	}
	return true
}
