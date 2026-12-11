package aidatawrite

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	OperationObjectUpdate      = "object.update"
	OperationObjectMarkDeleted = "object.mark_deleted"
	OperationObjectDelete      = "object.delete"
)

const (
	characteristicFormat = "characteristic-type-v1"
	accountFormat        = "account-v1"
	calculationFormat    = "calculation-type-v1"
	exchangeFormat       = "exchange-node-v1"
	workflowFormat       = "workflow-object-v1"
	zeroUUID             = "00000000-0000-0000-0000-000000000000"
	objectCode           = "Код"
	deletionMark         = "ПометкаУдаления"
)

// SpecializedObjectFamily identifies a wire variant, not target admission.
type SpecializedObjectFamily struct {
	TargetClass    string
	PlanFormat     string
	workflowFamily string
}

var specializedObjectFamilies = [...]SpecializedObjectFamily{
	{"ПланВидовХарактеристик", characteristicFormat, ""},
	{"ПланСчетов", accountFormat, ""},
	{"ПланВидовРасчета", calculationFormat, ""},
	{"ПланОбмена", exchangeFormat, ""},
	{"БизнесПроцесс", workflowFormat, "business-process"},
	{"Задача", workflowFormat, "task"},
}

func SpecializedObjectFamilies() []SpecializedObjectFamily {
	return append([]SpecializedObjectFamily(nil), specializedObjectFamilies[:]...)
}

func objectLifecycleKind(kind string) bool {
	return kind == OperationObjectUpdate || kind == OperationObjectMarkDeleted || kind == OperationObjectDelete
}

func specializedObjectFamily(kind, target string) (SpecializedObjectFamily, bool) {
	if kind == OperationObjectCreate || objectLifecycleKind(kind) {
		for _, family := range specializedObjectFamilies {
			if (kind != OperationObjectCreate || family.PlanFormat != characteristicFormat) && qualifiedTarget(target, family.TargetClass+".") {
				return family, true
			}
		}
	}
	return SpecializedObjectFamily{}, false
}

func IsSpecializedObjectOperation(kind, target string) bool {
	_, ok := specializedObjectFamily(kind, target)
	return ok
}

func (f SpecializedObjectFamily) referenceType(target string) string {
	return f.TargetClass + "Ссылка." + strings.TrimPrefix(target, f.TargetClass+".")
}

func specializedObjectParameters(req PreviewRequest) (map[string]any, *LocalError) {
	family, ok := specializedObjectFamily(req.OperationKind, req.Target)
	if !ok || req.Ordinary != nil || req.TypedConstant != nil || req.Catalog != nil || req.MetadataCreate != nil ||
		req.Fields != nil || req.ObjectKind != "" || req.ObjectFields != nil || req.Value != "" || req.ExpectedValue != nil {
		return nil, invalidArgument("Use an exact specialized object target and omit mode and objectKind.")
	}
	parameters := map[string]any{"target": req.Target}
	if req.OperationKind != OperationObjectCreate {
		ref, err := elementReference(req.Reference, family.referenceType(req.Target))
		if err != nil || ref["value"] == zeroUUID {
			return nil, invalidArgument("reference must contain the exact target tag and a non-empty UUID.")
		}
		parameters["reference"] = ref
	} else if req.Reference != nil {
		return nil, invalidArgument("object.create does not accept reference.")
	}
	if req.OperationKind == OperationObjectCreate || req.OperationKind == OperationObjectUpdate {
		fields, valid := decodeJSONObject(req.SpecializedFields)
		if !valid || !family.validFields(req.OperationKind, fields, nil, true) {
			return nil, invalidArgument("fields must be a non-empty object with values supported by this target class and operation.")
		}
		parameters["fields"] = fields
	} else if req.SpecializedFields != nil {
		return nil, invalidArgument("Marking and deleting a specialized object do not accept fields.")
	}
	return parameters, nil
}

func accountKind(raw any, input bool) (string, bool) {
	if obj, ok := raw.(map[string]any); ok {
		if !exactKeys(obj, "type", "value") || obj["type"] != "ВидСчета" {
			return "", false
		}
		raw = obj["value"]
	} else if !input {
		return "", false
	}
	value, _ := raw.(string)
	switch value {
	case "Активный", "Пассивный", "АктивноПассивный":
		return value, true
	case "Active":
		return "Активный", input
	case "Passive":
		return "Пассивный", input
	case "ActivePassive":
		return "АктивноПассивный", input
	}
	return "", false
}

func objectText(raw any, input, nonempty bool) bool {
	value, ok := raw.(string)
	return ok && (!nonempty || value != "") && (!input || validConstantValue(value))
}

func (f SpecializedObjectFamily) validFields(kind string, fields, kinds map[string]any, input bool) bool {
	if len(fields) == 0 {
		return false
	}
	if kind == OperationObjectCreate && f.PlanFormat != workflowFormat {
		if !objectText(fields[objectCode], input, true) || !objectText(fields[FieldName], input, true) || len(kinds) != 0 {
			return false
		}
		if f.PlanFormat == accountFormat {
			_, ok := accountKind(fields["Вид"], input)
			return ok && exactKeys(fields, objectCode, FieldName, "Вид")
		}
		return exactKeys(fields, objectCode, FieldName)
	}
	if f.PlanFormat == accountFormat || f.PlanFormat == exchangeFormat {
		return exactKeys(fields, FieldName) && objectText(fields[FieldName], input, true)
	}
	if f.PlanFormat == characteristicFormat && len(fields) > 64 {
		return false
	}
	count := 0
	for name, raw := range fields {
		if !f.writableField(kind, name) {
			return false
		}
		switch {
		case f.PlanFormat == characteristicFormat:
			if name == FieldName {
				if !objectText(raw, input, true) {
					return false
				}
			} else if !validTypedFields(map[string]any{name: raw}, constantValue, input, true, true) {
				return false
			}
		case name == FieldName:
			if !objectText(raw, input, true) {
				return false
			}
			if f.PlanFormat == workflowFormat {
				count++
				if !input && kinds[name] != "string" {
					return false
				}
			}
		case name == "Дата" && f.PlanFormat == workflowFormat:
			count++
			if _, ok := constantScalarValue("date", raw, input); !ok || (!input && kinds[name] != "date") {
				return false
			}
		default:
			count++
			if input {
				switch raw.(type) {
				case string:
					if !objectText(raw, true, false) {
						return false
					}
				case bool:
				case json.Number:
					if f.PlanFormat != workflowFormat {
						return false
					}
				case map[string]any:
					if f.PlanFormat != workflowFormat || !workflowReference(raw, "", true, false) {
						return false
					}
				default:
					return false
				}
			} else {
				valueKind, ok := kinds[name].(string)
				if !ok || !f.validScalar(valueKind, raw, false) {
					return false
				}
			}
		}
	}
	return input || len(kinds) == count
}

func (f SpecializedObjectFamily) writableField(kind, name string) bool {
	if name == FieldName {
		return true
	}
	if !technicalIdentifier(name) || name == "exists" {
		return false
	}
	if f.PlanFormat != characteristicFormat && (name == "Версия" || name == "reference" || name == "state") {
		return false
	}
	switch f.PlanFormat {
	case characteristicFormat:
		return !strings.EqualFold(name, FieldValueType) && validCatalogOwnField(name)
	case calculationFormat:
		switch name {
		case objectCode, "Ссылка", deletionMark, "Предопределенный", "Предопределённый", "ИмяПредопределенныхДанных", "ИмяПредопределённыхДанных", "ВерсияДанных":
			return false
		}
	case workflowFormat:
		switch name {
		case "Ссылка", "ВерсияДанных", deletionMark, "Номер":
			return false
		case "Дата":
			return kind == OperationObjectCreate
		case "Стартован", "Завершен", "ВедущаяЗадача":
			return f.workflowFamily != "business-process"
		case "Выполнена", "БизнесПроцесс", "ТочкаМаршрута":
			return f.workflowFamily != "task"
		}
	}
	return true
}

func (f SpecializedObjectFamily) validScalar(kind string, raw any, nullableReference bool) bool {
	switch kind {
	case "string", "number", "boolean":
		_, ok := constantScalarValue(kind, raw, false)
		return ok
	case "date":
		_, ok := constantScalarValue(kind, raw, false)
		return f.PlanFormat == workflowFormat && ok
	case "reference":
		return f.PlanFormat == workflowFormat && workflowReference(raw, "", false, nullableReference)
	default:
		return false
	}
}

var workflowRefClasses = [...]string{"Справочник", "Документ", "ПланВидовХарактеристик", "ПланСчетов", "ПланВидовРасчета", "ПланОбмена", "Задача", "БизнесПроцесс"}

func workflowReference(raw any, class string, input, nullable bool) bool {
	if raw == nil {
		return nullable
	}
	obj, ok := raw.(map[string]any)
	if !ok || !exactKeys(obj, "type", "value") {
		return false
	}
	tag, ok := stringField(obj, "type")
	if !ok {
		return false
	}
	if class == "ТочкаМаршрутаБизнесПроцесса" {
		name, _ := stringField(obj, "value")
		return qualifiedTarget(tag, class+"Ссылка.") && technicalIdentifier(name)
	}
	for _, candidate := range workflowRefClasses {
		if (class == "" || class == candidate) && qualifiedTarget(tag, candidate+"Ссылка.") {
			return validWireReference(raw, tag, input) && obj["value"] != zeroUUID
		}
	}
	return false
}

// Compare JSON numbers admitted for workflow fields without float64 or an
// unbounded exponent expansion. The canonical server string has <=64 bytes.
func workflowNumberMatches(want string, raw json.Number) bool {
	before, exp, found := strings.Cut(strings.ToLower(raw.String()), "e")
	power := 0
	if found {
		var err error
		power, err = strconv.Atoi(exp)
		if err != nil || power < -2*maxValueLength || power > 2*maxValueLength {
			return false
		}
	}
	negative := strings.HasPrefix(before, "-")
	whole, frac, _ := strings.Cut(strings.TrimPrefix(before, "-"), ".")
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return want == "0"
	}
	shift := power - len(frac)
	trimmed := strings.TrimRight(digits, "0")
	shift += len(digits) - len(trimmed)
	digits = trimmed
	if len(digits) > 64 || shift < -64 || shift > 64 {
		return false
	}
	point := len(digits) + shift
	switch {
	case shift >= 0:
		digits += strings.Repeat("0", shift)
	case point <= 0:
		digits = "0." + strings.Repeat("0", -point) + digits
	default:
		digits = digits[:point] + "." + digits[point:]
	}
	if negative {
		digits = "-" + digits
	}
	return digits == want
}
