package aidatawrite

import "encoding/json"

// copyDiscovery adds only validated advertisements to the legacy info view.
// A missing/unknown advertisement does not change legacy info validity and
// cannot enable a tool, choose an HTTP route, or grant admission.
func copyDiscovery(result, source map[string]any) {
	if items, ok := source["metadataEndpoints"].([]any); ok {
		var endpoints = make([]any, 0, 2)
		for _, spec := range []endpointSpec{
			{"GET", MetadataObjectsPath, "Metadata objects of a class"},
			{"GET", MetadataDescriptionPath, "Metadata object description"},
		} {
			for _, item := range items {
				endpoint, ok := item.(map[string]any)
				if ok && endpoint["method"] == spec.method && endpoint["path"] == spec.path {
					clean := map[string]any{"method": spec.method, "path": spec.path}
					copyKnownLabel(clean, endpoint, "purpose", spec.purpose)
					endpoints = append(endpoints, clean)
					break
				}
			}
		}
		result["metadataEndpoints"] = endpoints
	}
	if object, ok := objectField(source, "directHttp"); ok && jsonNumberEquals(object["schemaVersion"], "1") {
		result["directHttp"] = directHTTPAdvertisement(object)
	}
}

type directFamily struct {
	version string
	kinds   []string
	format  string
}

var directGroupKinds = []string{"catalog.group.update", "catalog.group.mark_deleted", "catalog.group.delete"}
var directObjectKinds = []string{OperationObjectCreate, "object.update", "object.mark_deleted", "object.delete"}
var directFamilies = map[string]directFamily{
	"constantSet":   {version: "1", kinds: []string{OperationConstantSet}},
	"catalogGroups": {version: "1", kinds: directGroupKinds},
	"catalogRows":   {version: "1", kinds: []string{"catalog.row.add", "catalog.row.update", "catalog.row.delete"}},
	"catalogV2": {version: "2", kinds: []string{OperationElementUpdate, OperationElementMarkDeleted, OperationElementDelete,
		"catalog.group.update", "catalog.group.mark_deleted", "catalog.group.delete"}},
	"objectCreate":               {version: "1", kinds: []string{OperationObjectCreate}, format: "object-create-metadata-v1"},
	"informationRegisterRecords": {"1", []string{"information_register.record.create", "information_register.record.update", "information_register.record.delete"}, "information-register-record-v1"},
	"informationRegisterSets":    {"1", []string{"information_register.set.append", "information_register.set.replace"}, "information-register-set-v1"},
	"accumulationRegisterSets":   {"1", []string{"accumulation_register.set.append", "accumulation_register.set.replace"}, "accumulation-register-set-v1"},
	"accountingRegisterSets":     {"1", []string{"accounting_register.set.append", "accounting_register.set.replace"}, "accounting-register-set-v1"},
	"documents":                  {"1", []string{"document.create", "document.update", "document.mark_deleted", "document.delete"}, "document-v1"},
	"documentPost":               {"1", []string{OperationDocumentPost}, DocumentPostFormat},
	"characteristicTypes":        {"1", directObjectKinds, "characteristic-type-v1"},
	"accounts":                   {"1", directObjectKinds, "account-v1"},
	"calculationTypes":           {"1", directObjectKinds, "calculation-type-v1"},
	"exchangeNodes":              {kinds: directObjectKinds, format: "exchange-node-v1"},
	"workflowObjects":            {"1", directObjectKinds, "workflow-object-v1"},
}

func directHTTPAdvertisement(source map[string]any) map[string]any {
	result := map[string]any{"schemaVersion": json.Number("1")}
	copyKnownLabel(result, source, "valueEncoding", TypedV1)
	if types, ok := source["valueTypes"].([]any); ok {
		values := make([]any, 0, len(types))
		for _, raw := range types {
			object, ok := raw.(map[string]any)
			if ok {
				if row := directValueType(object); row != nil {
					values = append(values, row)
				}
			}
		}
		result["valueTypes"] = values
	}
	for name, spec := range directFamilies {
		family, ok := objectField(source, name)
		if !ok || (spec.version != "" && !jsonNumberEquals(family["descriptorVersion"], spec.version)) ||
			(spec.format != "" && family["planFormat"] != spec.format) {
			continue
		}
		descriptor := map[string]any{}
		if len(spec.kinds) == 1 {
			copyKnownLabel(descriptor, family, "operationKind", spec.kinds[0])
		} else {
			copyKnownLabels(descriptor, family, "operationKinds", spec.kinds...)
			if kinds, _ := descriptor["operationKinds"].([]string); len(kinds) == 0 {
				continue
			}
		}
		if len(descriptor) == 0 {
			continue
		}
		if spec.version != "" {
			descriptor["descriptorVersion"] = json.Number(spec.version)
		}
		if spec.format != "" {
			descriptor["planFormat"] = spec.format
		}
		copyDirectFields(descriptor, family, directFieldRules[name])
		result[name] = descriptor
	}
	return result
}

func copyDirectFields(target, source map[string]any, rules directFields) {
	for key, rule := range rules {
		switch expected := rule.(type) {
		case string:
			copyKnownLabel(target, source, key, expected)
		case []string:
			copyKnownLabels(target, source, key, expected...)
		case bool:
			if value, ok := source[key].(bool); ok && value == expected {
				target[key] = value
			}
		case json.Number:
			if jsonNumberEquals(source[key], expected.String()) {
				target[key] = expected
			}
		case directFields:
			if object, ok := objectField(source, key); ok {
				clean := map[string]any{}
				copyDirectFields(clean, object, expected)
				if len(clean) != 0 {
					target[key] = clean
				}
			}
		}
	}
}

func directValueType(source map[string]any) map[string]any {
	kind, _ := source["kind"].(string)
	descriptor := map[string]any{"kind": kind}
	switch kind {
	case "string":
		copyKnownLabel(descriptor, source, "tag", "Строка")
	case "number":
		copyKnownLabel(descriptor, source, "tag", "Число")
		copyKnownLabel(descriptor, source, "canonical", "decimal-string")
	case "boolean":
		copyKnownLabel(descriptor, source, "tag", "Булево")
	case "date":
		copyKnownLabel(descriptor, source, "tag", "Дата")
		copyKnownLabel(descriptor, source, "canonical", "YYYY-MM-DD|HH:MM:SS|YYYY-MM-DDTHH:MM:SS")
	case "reference":
		copyKnownLabels(descriptor, source, "tagPrefixes", "СправочникСсылка.<Имя>", "ДокументСсылка.<Имя>", "ПланВидовХарактеристикСсылка.<Имя>")
	case "enum":
		copyKnownLabel(descriptor, source, "tagPrefix", "ПеречислениеСсылка.<Имя>")
		copyKnownLabel(descriptor, source, "value", "metadata value name")
	case "movementKind":
		copyKnownLabel(descriptor, source, "tag", "ВидДвиженияНакопления")
		copyKnownLabels(descriptor, source, "values", "Приход", "Расход")
	default:
		return nil
	}
	return descriptor
}

func copyKnownLabel(target, source map[string]any, key string, allowed ...string) {
	value, _ := source[key].(string)
	if knownLabel(value, allowed) {
		target[key] = value
	}
}

func copyKnownLabels(target, source map[string]any, key string, allowed ...string) {
	if items, ok := source[key].([]any); ok {
		projected := make([]string, 0, len(allowed))
		seen := make(map[string]bool)
		for _, raw := range items {
			value, _ := raw.(string)
			if !seen[value] && knownLabel(value, allowed) {
				projected = append(projected, value)
				seen[value] = true
			}
		}
		if len(projected) != 0 || len(items) == 0 {
			target[key] = projected
		}
	}
}

func knownLabel(value string, allowed []string) bool {
	if value == "" {
		return false
	}
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
