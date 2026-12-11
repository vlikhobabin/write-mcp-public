package aidatawrite

import (
	"bytes"
	"encoding/json"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// OperationObjectCreate creates one element or group of an exact catalog or
	// one element of an exact chart of characteristic types. The target is read
	// from the connected infobase metadata; the operation is not a per-catalog
	// command and never executes user code.
	OperationObjectCreate = "object.create"

	// TargetCatalogFamilyMarker and TargetChartFamilyMarker are the fixed
	// descriptor targets for object.create. They are family markers, not
	// enumerated metadata names: the exact target is admitted per request from
	// the connected metadata.
	TargetCatalogFamilyMarker = "Справочник.*"
	TargetChartFamilyMarker   = "ПланВидовХарактеристик.*"

	// ObjectKindElement and ObjectKindGroup are the only admitted created
	// object shapes. A chart of characteristic types admits only an element.
	ObjectKindElement = "element"
	ObjectKindGroup   = "group"

	// FieldName, FieldCode, FieldParent, FieldOwner, and FieldValueType are the
	// only standard attributes admitted by object.create. Everything else must
	// be a metadata attribute of the exact target.
	FieldName      = "Наименование"
	FieldCode      = "Код"
	FieldParent    = "Родитель"
	FieldOwner     = "Владелец"
	FieldValueType = "ТипЗначения"

	maxObjectFieldNameLength = 128
	maxObjectFields          = 64
	maxObjectNumberLength    = 64
	maxTargetNameLength      = 128
	maxTechnicalTypes        = 64
	// maxResultReferenceLength is the AIR_WriteOperation.ResultReference
	// attribute length. A target whose "ТипСсылки:<uuid>" receipt cannot fit is
	// rejected before preview; it is never truncated.
	maxResultReferenceLength = 128
)

// ObjectField is one typed field value for object.create. Exactly one of the
// value members is set. Types is a non-empty list for the PВХ standard
// attribute ТипЗначения.
type ObjectField struct {
	Name      string
	String    *string
	Bool      *bool
	Number    *json.Number
	Reference *Reference
	Types     []string
}

// ObjectFields is the ordered set of fields for one object.create operation.
type ObjectFields struct {
	Entries []ObjectField
}

// Len reports the number of fields.
func (f *ObjectFields) Len() int {
	if f == nil {
		return 0
	}
	return len(f.Entries)
}

// kind returns the unique field kind or an empty string when the shape is
// ambiguous or empty.
func (f ObjectField) kind() string {
	count := 0
	kind := ""
	if f.String != nil {
		count++
		kind = "string"
	}
	if f.Bool != nil {
		count++
		kind = "bool"
	}
	if f.Number != nil {
		count++
		kind = "number"
	}
	if f.Reference != nil {
		count++
		kind = "reference"
	}
	if f.Types != nil {
		count++
		kind = "typeDescriptions"
	}
	if count != 1 {
		return ""
	}
	return kind
}

type objectTarget struct {
	root          string
	name          string
	referenceType string
}

// ValidLegacyObjectCreateTarget validates only the supported legacy target syntax.
func ValidLegacyObjectCreateTarget(target string) bool {
	_, ok := objectTargetFor(target)
	return ok
}

func objectTargetFor(target string) (objectTarget, bool) {
	if len(target) > maxTargetNameLength+len("ПланВидовХарактеристик.") {
		return objectTarget{}, false
	}
	switch {
	case strings.HasPrefix(target, "Справочник."):
		name := strings.TrimPrefix(target, "Справочник.")
		if !validMetadataName(name) || isServiceMetadataName(name) {
			return objectTarget{}, false
		}
		refType := "СправочникСсылка." + name
		if !validResultReference(refType) {
			return objectTarget{}, false
		}
		return objectTarget{root: "catalog", name: name, referenceType: refType}, true
	case strings.HasPrefix(target, "ПланВидовХарактеристик."):
		name := strings.TrimPrefix(target, "ПланВидовХарактеристик.")
		if !validMetadataName(name) || isServiceMetadataName(name) {
			return objectTarget{}, false
		}
		refType := "ПланВидовХарактеристикСсылка." + name
		if !validResultReference(refType) {
			return objectTarget{}, false
		}
		return objectTarget{root: "chart", name: name, referenceType: refType}, true
	default:
		return objectTarget{}, false
	}
}

func validResultReference(referenceType string) bool {
	return utf8.RuneCountInString(referenceType)+1+36 <= maxResultReferenceLength
}

func validMetadataName(name string) bool {
	if name == "" || !utf8.ValidString(name) {
		return false
	}
	runes := []rune(name)
	if len(runes) > maxTargetNameLength {
		return false
	}
	if !unicode.IsLetter(runes[0]) && runes[0] != '_' {
		return false
	}
	for _, r := range runes[1:] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func isServiceMetadataName(name string) bool {
	return strings.HasPrefix(strings.ToUpper(name), "AIR_")
}

func validObjectReferenceType(referenceType string) bool {
	switch {
	case strings.HasPrefix(referenceType, "СправочникСсылка."):
		name := strings.TrimPrefix(referenceType, "СправочникСсылка.")
		return validMetadataName(name) && !isServiceMetadataName(name)
	case strings.HasPrefix(referenceType, "ПланВидовХарактеристикСсылка."):
		name := strings.TrimPrefix(referenceType, "ПланВидовХарактеристикСсылка.")
		return validMetadataName(name) && !isServiceMetadataName(name)
	default:
		return false
	}
}

// PVH create describes types, not scalar reference values. The supported
// tags follow ТегТипаПВХ and are narrower than arbitrary metadata types.
func validTechnicalTypeName(value string) bool {
	if utf8.RuneCountInString(value) > maxTargetNameLength {
		return false
	}
	switch value {
	case "Строка", "Число", "Дата", "Булево", "ДвоичныеДанные", "УникальныйИдентификатор", "ХранилищеЗначения":
		return true
	}
	class, name, ok := strings.Cut(value, ".")
	if !ok || !technicalIdentifier(name) || isServiceMetadataName(name) {
		return false
	}
	switch class {
	case "СправочникСсылка", "ДокументСсылка", "ПланВидовХарактеристикСсылка", "ПланСчетовСсылка",
		"ПланВидовРасчетаСсылка", "ПланОбменаСсылка", "ПеречислениеСсылка":
		return true
	default:
		return false
	}
}

func validObjectFieldName(name string) bool {
	return validMetadataName(name)
}

// reservedObjectField rejects system/service fields and delegation or handler
// state that object.create never claims to support. It is a fixed family list,
// not a per-catalog command: the exact metadata check still decides which
// business names exist.
func reservedObjectField(name string) bool {
	switch name {
	case "Ссылка",
		"ВерсияДанных",
		"ЭтоГруппа",
		"ПометкаУдаления",
		"Предопределённый",
		"Уровень",
		"ИмяПредопределённыхДанных",
		"ВладелецДополнительныхЗначений",
		"ИдентификаторДляФормул":
		return true
	default:
		return isServiceMetadataName(name)
	}
}

// ParseObjectFields decodes the dynamic fields object of object.create
// strictly: no unknown nested shapes, no nulls, no duplicate members, and only
// the documented scalar/reference/typeDescription values.
func ParseObjectFields(raw []byte) (*ObjectFields, *LocalError) {
	if len(bytes.TrimSpace(raw)) == 0 || !ValidJSONDocument(raw) {
		return nil, invalidArgument("fields must be one valid JSON object.")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var payload any
	if err := decoder.Decode(&payload); err != nil {
		return nil, invalidArgument("fields must be one valid JSON object.")
	}
	object, ok := payload.(map[string]any)
	if !ok || len(object) == 0 || len(object) > maxObjectFields {
		return nil, invalidArgument("fields must contain 1..64 supported fields.")
	}
	fields := &ObjectFields{}
	for name, value := range object {
		if !validObjectFieldName(name) {
			return nil, invalidArgument("fields contains an invalid field name.")
		}
		if reservedObjectField(name) {
			return nil, invalidArgument("fields contains a system or service field.")
		}
		field, localError := objectFieldFromJSON(name, value)
		if localError != nil {
			return nil, localError
		}
		fields.Entries = append(fields.Entries, field)
	}
	return fields, nil
}

func objectFieldFromJSON(name string, value any) (ObjectField, *LocalError) {
	switch typed := value.(type) {
	case string:
		if !utf8.ValidString(typed) || utf8.RuneCountInString(typed) > maxValueLength {
			return ObjectField{}, invalidArgument("A string field is invalid or too long.")
		}
		if name == FieldName {
			if typed == "" {
				return ObjectField{}, invalidArgument("Наименование must contain at least one character.")
			}
		} else if name == FieldParent || name == FieldOwner {
			return ObjectField{}, invalidArgument("A reference field must be a typed reference object.")
		}
		return ObjectField{Name: name, String: &typed}, nil
	case bool:
		if name == FieldName || name == FieldParent || name == FieldOwner {
			return ObjectField{}, invalidArgument("The standard field has the wrong JSON type.")
		}
		return ObjectField{Name: name, Bool: &typed}, nil
	case json.Number:
		if !validJSONDecimal(typed.String()) {
			return ObjectField{}, invalidArgument("A number field must be a plain decimal without exponent.")
		}
		if name == FieldName || name == FieldParent || name == FieldOwner {
			return ObjectField{}, invalidArgument("The standard field has the wrong JSON type.")
		}
		return ObjectField{Name: name, Number: &typed}, nil
	case map[string]any:
		reference, ok := objectReferenceFromJSON(typed)
		if !ok {
			return ObjectField{}, invalidArgument("A reference must contain exactly type and value.")
		}
		if name == FieldName || name == FieldCode || name == FieldValueType {
			return ObjectField{}, invalidArgument("The standard field has the wrong JSON type.")
		}
		return ObjectField{Name: name, Reference: reference}, nil
	case []any:
		if name != FieldValueType {
			return ObjectField{}, invalidArgument("Only ТипЗначения accepts a type description list.")
		}
		if len(typed) == 0 || len(typed) > maxTechnicalTypes {
			return ObjectField{}, invalidArgument("ТипЗначения must contain 1..64 technical types.")
		}
		types := make([]string, 0, len(typed))
		seen := map[string]bool{}
		for _, entry := range typed {
			typeName, ok := entry.(string)
			if !ok || !validTechnicalTypeName(typeName) || seen[typeName] {
				return ObjectField{}, invalidArgument("ТипЗначения contains an unsupported or duplicate type.")
			}
			seen[typeName] = true
			types = append(types, typeName)
		}
		return ObjectField{Name: name, Types: types}, nil
	default:
		return ObjectField{}, invalidArgument("A field value has an unsupported JSON shape.")
	}
}

func objectReferenceFromJSON(raw map[string]any) (*Reference, bool) {
	if len(raw) != 2 {
		return nil, false
	}
	refType, typeOK := raw["type"].(string)
	value, valueOK := raw["value"].(string)
	if !typeOK || !valueOK || !validObjectReferenceType(refType) || !isCanonicalUUID(value) {
		return nil, false
	}
	return &Reference{Type: refType, Value: value}, true
}

func validJSONDecimal(value string) bool {
	if value == "" || len(value) > maxObjectNumberLength {
		return false
	}
	index := 0
	if value[0] == '-' {
		index++
		if index == len(value) {
			return false
		}
	}
	digits := 0
	for index < len(value) && value[index] >= '0' && value[index] <= '9' {
		index++
		digits++
	}
	if digits == 0 {
		return false
	}
	if index < len(value) && value[index] == '.' {
		index++
		fraction := 0
		for index < len(value) && value[index] >= '0' && value[index] <= '9' {
			index++
			fraction++
		}
		if fraction == 0 {
			return false
		}
	}
	return index == len(value)
}

func decimalEqual(left, right json.Number) bool {
	leftNumber, leftOK := new(big.Rat).SetString(left.String())
	rightNumber, rightOK := new(big.Rat).SetString(right.String())
	return leftOK && rightOK && leftNumber.Cmp(rightNumber) == 0
}

func objectFieldValue(field ObjectField) (any, bool) {
	switch field.kind() {
	case "string":
		return *field.String, true
	case "bool":
		return *field.Bool, true
	case "number":
		return *field.Number, true
	case "reference":
		return map[string]any{"type": field.Reference.Type, "value": strings.ToLower(field.Reference.Value)}, true
	case "typeDescriptions":
		return append([]string(nil), field.Types...), true
	default:
		return nil, false
	}
}

func objectFieldsJSON(fields *ObjectFields) (map[string]any, bool) {
	if fields == nil || len(fields.Entries) == 0 {
		return nil, false
	}
	result := map[string]any{}
	for _, field := range fields.Entries {
		value, ok := objectFieldValue(field)
		if !ok {
			return nil, false
		}
		result[field.Name] = value
	}
	return result, true
}

func objectCreateParametersFor(request PreviewRequest) (map[string]any, *LocalError) {
	target, ok := objectTargetFor(request.Target)
	if !ok {
		return nil, invalidArgument("object.create target must be one exact non-service catalog or chart of characteristic types name.")
	}
	switch request.ObjectKind {
	case ObjectKindElement:
	case ObjectKindGroup:
		if target.root != "catalog" {
			return nil, invalidArgument("objectKind group is available only for a hierarchical catalog.")
		}
	default:
		return nil, invalidArgument("objectKind must be element or group.")
	}
	if request.Fields != nil {
		return nil, invalidArgument("object.create accepts only target, objectKind and fields.")
	}
	if request.Reference != nil || request.ExpectedValue != nil || request.Value != "" {
		return nil, invalidArgument("object.create accepts only target, objectKind and fields.")
	}
	if request.ObjectFields == nil || len(request.ObjectFields.Entries) == 0 {
		return nil, invalidArgument("fields is required for object.create.")
	}
	if len(request.ObjectFields.Entries) > maxObjectFields {
		return nil, invalidArgument("fields contains too many entries.")
	}
	seen := map[string]bool{}
	for _, field := range request.ObjectFields.Entries {
		if !validObjectFieldName(field.Name) || reservedObjectField(field.Name) || seen[field.Name] {
			return nil, invalidArgument("fields contains an invalid, service or duplicate field.")
		}
		seen[field.Name] = true
		if _, ok := objectFieldValue(field); !ok {
			return nil, invalidArgument("fields contains an ambiguous or unsupported value.")
		}
		if localError := validateObjectFieldForCreate(field); localError != nil {
			return nil, localError
		}
		if field.Types != nil && (field.Name != FieldValueType || target.root != "chart") {
			return nil, invalidArgument("ТипЗначения is available only for a chart of characteristic types.")
		}
		if field.Name == FieldOwner && target.root != "catalog" {
			return nil, invalidArgument("Владелец is not available for a chart of characteristic types.")
		}
		if field.Name == FieldParent || field.Name == FieldOwner {
			if field.Reference == nil || (field.Name == FieldParent && field.Reference.Type != target.referenceType) {
				return nil, invalidArgument("The parent or owner reference has the wrong type.")
			}
		}
		if field.Name == FieldName && (field.String == nil || *field.String == "") {
			return nil, invalidArgument("Наименование must contain at least one character.")
		}
		if field.Name == FieldCode && field.Reference != nil {
			return nil, invalidArgument("Код must be a string or a number.")
		}
	}
	if !seen[FieldName] {
		return nil, invalidArgument("fields.Наименование is required.")
	}
	changes, ok := objectFieldsJSON(request.ObjectFields)
	if !ok {
		return nil, invalidArgument("fields cannot be encoded.")
	}
	return map[string]any{
		"target":     request.Target,
		"objectKind": request.ObjectKind,
		"fields":     changes,
	}, nil
}

func validateObjectFieldForCreate(field ObjectField) *LocalError {
	switch field.kind() {
	case "string":
		if !utf8.ValidString(*field.String) || utf8.RuneCountInString(*field.String) > maxValueLength {
			return invalidArgument("A string field is invalid or too long.")
		}
	case "bool":
	case "number":
		if !validJSONDecimal(field.Number.String()) {
			return invalidArgument("A number field must be a plain decimal without exponent.")
		}
	case "reference":
		if !validObjectReferenceType(field.Reference.Type) || !isCanonicalUUID(field.Reference.Value) {
			return invalidArgument("A reference field must be one exact catalog or chart reference.")
		}
	case "typeDescriptions":
		if len(field.Types) == 0 || len(field.Types) > maxTechnicalTypes {
			return invalidArgument("ТипЗначения must contain 1..64 technical types.")
		}
		seen := map[string]bool{}
		for _, typeName := range field.Types {
			if !validTechnicalTypeName(typeName) || seen[typeName] {
				return invalidArgument("ТипЗначения contains an unsupported or duplicate type.")
			}
			seen[typeName] = true
		}
	default:
		return invalidArgument("fields contains an ambiguous or unsupported value.")
	}
	return nil
}

func objectFieldsMatchChanges(fields *ObjectFields, changes map[string]any) bool {
	if fields == nil || len(fields.Entries) != len(changes) {
		return false
	}
	for _, field := range fields.Entries {
		raw, present := changes[field.Name]
		if !present || !objectFieldMatchesRaw(field, raw) {
			return false
		}
	}
	return true
}

func objectFieldMatchesRaw(field ObjectField, raw any) bool {
	switch field.kind() {
	case "string":
		value, ok := raw.(string)
		return ok && value == *field.String
	case "bool":
		value, ok := raw.(bool)
		return ok && value == *field.Bool
	case "number":
		value, ok := raw.(json.Number)
		return ok && decimalEqual(value, *field.Number)
	case "reference":
		return referencesMatch(raw, field.Reference)
	case "typeDescriptions":
		values, ok := raw.([]any)
		if !ok || len(values) != len(field.Types) {
			return false
		}
		seen := map[string]bool{}
		for _, entry := range values {
			value, ok := entry.(string)
			if !ok || seen[value] {
				return false
			}
			seen[value] = true
		}
		for _, expected := range field.Types {
			if !seen[expected] {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func objectCreatePreconditionMatches(
	precondition map[string]any,
	objectKind string,
	fields *ObjectFields,
) bool {
	if value, ok := precondition["objectKind"].(string); !ok || value != objectKind {
		return false
	}
	ownerPresent := false
	parentPresent := false
	if fields != nil {
		for _, field := range fields.Entries {
			switch field.Name {
			case FieldOwner:
				ownerPresent = true
				if !referencesMatch(precondition["owner"], field.Reference) {
					return false
				}
			case FieldParent:
				parentPresent = true
				if !referencesMatch(precondition["parent"], field.Reference) {
					return false
				}
			}
		}
	}
	if ownerPresent {
		if value, ok := precondition["ownerTypeAllowsTarget"].(bool); !ok || !value {
			return false
		}
	} else if _, present := precondition["owner"]; present {
		return false
	}
	if parentPresent {
		if value, ok := precondition["parentKindMatches"].(bool); !ok || !value {
			return false
		}
	} else if _, present := precondition["parent"]; present {
		return false
	}
	return true
}

func sanitizeObjectCreatePlan(plan map[string]any) (map[string]any, *LocalError) {
	targetValue, ok := stringField(plan, "target")
	if !ok {
		return nil, invalidEnvelope()
	}
	target, ok := objectTargetFor(targetValue)
	if !ok {
		return nil, invalidEnvelope()
	}
	precondition, ok := objectField(plan, "precondition")
	if !ok {
		return nil, invalidEnvelope()
	}
	changes, ok := objectField(plan, "changes")
	if !ok {
		return nil, invalidEnvelope()
	}
	postconditions, ok := objectField(plan, "postconditions")
	if !ok {
		return nil, invalidEnvelope()
	}
	objectKind, ok := stringField(precondition, "objectKind")
	if !ok || !validObjectKindForTarget(objectKind, target) {
		return nil, invalidEnvelope()
	}
	cleanPrecondition, localError := sanitizeObjectPrecondition(precondition, target)
	if localError != nil {
		return nil, localError
	}
	cleanChanges, localError := sanitizeObjectChanges(changes, target)
	if localError != nil {
		return nil, localError
	}
	if !sanitizeExactObjectKind(postconditions, objectKind) ||
		!sanitizeExactBool(postconditions, "referenceReturned", true) ||
		!exactKeys(postconditions, "objectKind", "referenceReturned") {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"mode":           "ordinary",
		"target":         targetValue,
		"precondition":   cleanPrecondition,
		"changes":        cleanChanges,
		"postconditions": map[string]any{"objectKind": objectKind, "referenceReturned": true},
	}, nil
}

func validObjectKindForTarget(objectKind string, target objectTarget) bool {
	switch objectKind {
	case ObjectKindElement:
		return true
	case ObjectKindGroup:
		return target.root == "catalog"
	default:
		return false
	}
}

func sanitizeObjectPrecondition(precondition map[string]any, target objectTarget) (map[string]any, *LocalError) {
	allowed := map[string]bool{
		"objectKind":            true,
		"owner":                 true,
		"parent":                true,
		"ownerTypeAllowsTarget": true,
		"parentKindMatches":     true,
	}
	for key := range precondition {
		if !allowed[key] {
			return nil, invalidEnvelope()
		}
	}
	objectKind, ok := stringField(precondition, "objectKind")
	if !ok || !validObjectKindForTarget(objectKind, target) {
		return nil, invalidEnvelope()
	}
	result := map[string]any{"objectKind": objectKind}
	if raw, present := precondition["owner"]; present {
		if target.root != "catalog" {
			return nil, invalidEnvelope()
		}
		reference, err := sanitizeGenericObjectReference(raw)
		if err != nil {
			return nil, err
		}
		if !sanitizeExactBool(precondition, "ownerTypeAllowsTarget", true) {
			return nil, invalidEnvelope()
		}
		result["owner"] = reference
		result["ownerTypeAllowsTarget"] = true
	} else if _, present := precondition["ownerTypeAllowsTarget"]; present {
		return nil, invalidEnvelope()
	}
	if raw, present := precondition["parent"]; present {
		reference, err := sanitizeReference(raw, target.referenceType)
		if err != nil {
			return nil, err
		}
		if !sanitizeExactBool(precondition, "parentKindMatches", true) {
			return nil, invalidEnvelope()
		}
		result["parent"] = reference
		result["parentKindMatches"] = true
	} else if _, present := precondition["parentKindMatches"]; present {
		return nil, invalidEnvelope()
	}
	return result, nil
}

func sanitizeObjectChanges(changes map[string]any, target objectTarget) (map[string]any, *LocalError) {
	if len(changes) == 0 || len(changes) > maxObjectFields {
		return nil, invalidEnvelope()
	}
	result := map[string]any{}
	for name, raw := range changes {
		if !validObjectFieldName(name) || reservedObjectField(name) {
			return nil, invalidEnvelope()
		}
		if name == FieldName || name == FieldCode || name == FieldParent || name == FieldOwner {
			if _, ok := sanitizeStandardObjectField(name, raw, target); !ok {
				return nil, invalidEnvelope()
			}
		}
		switch typed := raw.(type) {
		case string:
			if !utf8.ValidString(typed) || utf8.RuneCountInString(typed) > maxValueLength {
				return nil, invalidEnvelope()
			}
			if name == FieldName && typed == "" {
				return nil, invalidEnvelope()
			}
			if name == FieldOwner || name == FieldParent || name == FieldValueType {
				return nil, invalidEnvelope()
			}
			result[name] = typed
		case bool:
			if name == FieldName || name == FieldCode || name == FieldOwner || name == FieldParent || name == FieldValueType {
				return nil, invalidEnvelope()
			}
			result[name] = typed
		case json.Number:
			if !validJSONDecimal(typed.String()) {
				return nil, invalidEnvelope()
			}
			if name == FieldName || name == FieldOwner || name == FieldParent || name == FieldValueType {
				return nil, invalidEnvelope()
			}
			result[name] = typed
		case map[string]any:
			reference, err := sanitizeGenericObjectReference(typed)
			if err != nil {
				return nil, err
			}
			if name == FieldParent {
				if reference["type"] != target.referenceType {
					return nil, invalidEnvelope()
				}
			}
			if name == FieldOwner && target.root != "catalog" {
				return nil, invalidEnvelope()
			}
			if name == FieldValueType || name == FieldName || name == FieldCode {
				return nil, invalidEnvelope()
			}
			result[name] = reference
		case []any:
			if name != FieldValueType || target.root != "chart" {
				return nil, invalidEnvelope()
			}
			types, ok := sanitizeTechnicalTypes(typed)
			if !ok {
				return nil, invalidEnvelope()
			}
			result[name] = types
		default:
			return nil, invalidEnvelope()
		}
	}
	if _, present := result[FieldName]; !present {
		return nil, invalidEnvelope()
	}
	return result, nil
}

func sanitizeStandardObjectField(name string, raw any, target objectTarget) (any, bool) {
	switch name {
	case FieldName:
		value, ok := raw.(string)
		return value, ok && value != "" && utf8.ValidString(value)
	case FieldCode:
		switch typed := raw.(type) {
		case string:
			return typed, utf8.ValidString(typed)
		case json.Number:
			return typed, validJSONDecimal(typed.String())
		default:
			return nil, false
		}
	case FieldParent:
		reference, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		clean, err := sanitizeReference(reference, target.referenceType)
		return clean, err == nil
	case FieldOwner:
		if target.root != "catalog" {
			return nil, false
		}
		reference, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		clean, err := sanitizeGenericObjectReference(reference)
		return clean, err == nil
	default:
		return raw, true
	}
}

func sanitizeGenericObjectReference(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok || !exactKeys(object, "type", "value") {
		return nil, invalidEnvelope()
	}
	refType, ok := stringField(object, "type")
	if !ok || !validObjectReferenceType(refType) {
		return nil, invalidEnvelope()
	}
	value, ok := stringField(object, "value")
	if !ok || !isUUID(value) || value != strings.ToLower(value) {
		return nil, invalidEnvelope()
	}
	return map[string]any{"type": refType, "value": value}, nil
}

func sanitizeTechnicalTypes(values []any) ([]any, bool) {
	if len(values) == 0 || len(values) > maxTechnicalTypes {
		return nil, false
	}
	result := make([]any, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		value, ok := raw.(string)
		if !ok || !validTechnicalTypeName(value) || seen[value] {
			return nil, false
		}
		seen[value] = true
		result = append(result, value)
	}
	return result, true
}

func sanitizeExactObjectKind(object map[string]any, expected string) bool {
	value, ok := object["objectKind"].(string)
	return ok && value == expected
}

func sanitizeObjectCreateResult(raw map[string]any, targetValue string) (map[string]any, *LocalError) {
	target, ok := objectTargetFor(targetValue)
	// The metadata-create result has the same shape as legacy object.create.
	// Its larger exact catalog element reference is admitted without live metadata.
	if !ok && raw["objectKind"] == ObjectKindElement && ValidCatalogTarget(targetValue) && utf8.RuneCountInString(strings.TrimPrefix(targetValue, "Справочник.")) <= 80 {
		target = objectTarget{root: "catalog", name: strings.TrimPrefix(targetValue, "Справочник."), referenceType: catalogRefType(targetValue)}
		ok = true
	}
	if !ok {
		return nil, invalidEnvelope()
	}
	reference, err := sanitizeReference(raw["reference"], target.referenceType)
	if err != nil {
		return nil, err
	}
	objectKind, ok := stringField(raw, "objectKind")
	if !ok || !validObjectKindForTarget(objectKind, target) {
		return nil, invalidEnvelope()
	}
	if !exactKeys(raw, "target", "reference", "objectKind") {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"target":     targetValue,
		"reference":  reference,
		"objectKind": objectKind,
	}, nil
}
