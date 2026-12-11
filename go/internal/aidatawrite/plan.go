package aidatawrite

import (
	"encoding/json"
)

func sanitizePlan(operationKind string, version int, plan map[string]any) (map[string]any, *LocalError) {
	if IsMovementOperation(operationKind) {
		return sanitizeMovementPlan(operationKind, plan)
	}
	if operationKind == OperationDocumentPost {
		return sanitizeDocumentPostPlan(plan)
	}
	if documentOperation(operationKind) != "" {
		return sanitizeDocumentPlan(operationKind, plan)
	}
	if informationOperation(operationKind) != "" {
		return sanitizeInformationPlan(operationKind, plan)
	}
	if catalogRowKind(operationKind) {
		return sanitizeRowPlan(operationKind, plan)
	}
	if version == 2 || catalogGroupKind(operationKind) || operationKind == OperationElementUpdate {
		return sanitizeCatalogPlan(operationKind, version, plan)
	}
	target, targetOK := stringField(plan, "target")
	if objectLifecycleKind(operationKind) || IsSpecializedObjectOperation(operationKind, target) {
		return sanitizeSpecializedObjectPlan(operationKind, plan)
	}
	if operationKind == OperationObjectCreate {
		if _, present := plan["format"]; present {
			return sanitizeMetadataCreatePlan(plan)
		}
	}
	if _, typed := plan["valueEncoding"]; operationKind == OperationConstantSet && typed {
		return sanitizeTypedConstantPlan(plan)
	}
	if mode, ok := stringField(plan, "mode"); !ok || mode != "ordinary" {
		return nil, invalidEnvelope()
	}
	if !targetOK {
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
	if !ok || !exactKeys(plan, "mode", "target", "precondition", "changes", "postconditions") {
		return nil, invalidEnvelope()
	}

	switch operationKind {
	case OperationConstantSet:
		if !ValidTypedConstantTarget(target) {
			return nil, invalidEnvelope()
		}
		expectedValue, ok := stringField(precondition, "expectedValue")
		// The service may have captured an existing string that could not be
		// supplied as a request value. Only its stored shape is checked here.
		if !ok || !exactKeys(precondition, "expectedValue") {
			return nil, invalidEnvelope()
		}
		value, ok := stringField(changes, "value")
		if !ok || !validConstantValue(value) || !exactKeys(changes, "value") {
			return nil, invalidEnvelope()
		}
		postconditionValue, ok := stringField(postconditions, "value")
		if !ok || postconditionValue != value || !exactKeys(postconditions, "value") {
			return nil, invalidEnvelope()
		}
		return map[string]any{
			"mode":           "ordinary",
			"target":         target,
			"precondition":   map[string]any{"expectedValue": expectedValue},
			"changes":        map[string]any{"value": value},
			"postconditions": map[string]any{"value": postconditionValue},
		}, nil
	case OperationElementCreate:
		if target != TargetCatalogValues {
			return nil, invalidEnvelope()
		}
		owner, err := sanitizeRefField(precondition, "owner", OwnerCatalogRefType)
		if err != nil {
			return nil, err
		}
		parent, err := sanitizeRefField(precondition, "parent", TargetCatalogRefType)
		if err != nil {
			return nil, err
		}
		if value, ok := precondition["parentIsFolder"].(bool); !ok || !value {
			return nil, invalidEnvelope()
		}
		if value, ok := precondition["parentOwnerMatches"].(bool); !ok || !value {
			return nil, invalidEnvelope()
		}
		if value, ok := precondition["parentDeletionMark"].(bool); !ok || value {
			return nil, invalidEnvelope()
		}
		if !exactKeys(precondition, "owner", "parent", "parentIsFolder", "parentOwnerMatches", "parentDeletionMark") {
			return nil, invalidEnvelope()
		}
		fields, err := sanitizeFields(changes, true)
		if err != nil {
			return nil, err
		}
		if !sanitizeExactBool(postconditions, "ЭтоГруппа", false) ||
			!sanitizeExactBool(postconditions, "ПометкаУдаления", false) ||
			!sanitizeExactBool(postconditions, "referenceReturned", true) ||
			!exactKeys(postconditions, "ЭтоГруппа", "ПометкаУдаления", "referenceReturned") {
			return nil, invalidEnvelope()
		}
		return map[string]any{
			"mode":           "ordinary",
			"target":         TargetCatalogValues,
			"precondition":   map[string]any{"owner": owner, "parent": parent, "parentIsFolder": true, "parentOwnerMatches": true, "parentDeletionMark": false},
			"changes":        fields,
			"postconditions": map[string]any{"ЭтоГруппа": false, "ПометкаУдаления": false, "referenceReturned": true},
		}, nil
	case OperationElementMarkDeleted:
		if target != TargetCatalogValues {
			return nil, invalidEnvelope()
		}
		reference, err := sanitizeRefField(precondition, "reference", TargetCatalogRefType)
		if err != nil {
			return nil, err
		}
		state, err := sanitizeStateField(precondition, "state")
		if err != nil || state["ЭтоГруппа"] != false || state["ПометкаУдаления"] != false ||
			!exactKeys(precondition, "reference", "state") {
			return nil, invalidEnvelope()
		}
		if !sanitizeExactBool(changes, "ПометкаУдаления", true) || !exactKeys(changes, "ПометкаУдаления") {
			return nil, invalidEnvelope()
		}
		if !exactKeys(postconditions, "ПометкаУдаления") ||
			!sanitizeExactBool(postconditions, "ПометкаУдаления", true) {
			return nil, invalidEnvelope()
		}
		return map[string]any{
			"mode":           "ordinary",
			"target":         TargetCatalogValues,
			"precondition":   map[string]any{"reference": reference, "state": state},
			"changes":        map[string]any{"ПометкаУдаления": true},
			"postconditions": map[string]any{"ПометкаУдаления": true},
		}, nil
	case OperationElementDelete:
		if target != TargetCatalogValues {
			return nil, invalidEnvelope()
		}
		reference, err := sanitizeRefField(precondition, "reference", TargetCatalogRefType)
		if err != nil {
			return nil, err
		}
		normalizedPrecondition := map[string]any{"reference": reference}
		switch {
		case exactKeys(precondition, "reference", "state"):
			// Current plan shape: strict typed raw read-only state. The
			// deletion mark is optional, and write restrictions on name and
			// weight do not apply to a snapshot.
			state, stateErr := sanitizeDeleteElementState(precondition["state"])
			if stateErr != nil {
				return nil, stateErr
			}
			normalizedPrecondition["state"] = state
		case exactKeys(precondition, "reference", "state", "references", "children"):
			// Legacy preview from an older server: keep its strict state
			// sanitizer, marked=true and both zero counters. Raw read-only
			// relaxation is only for the current {reference,state} shape.
			state, stateErr := sanitizeStateField(precondition, "state")
			if stateErr != nil {
				return nil, stateErr
			}
			if state["ЭтоГруппа"] != false ||
				state["ПометкаУдаления"] != true ||
				!jsonNumberEquals(precondition["references"], "0") ||
				!jsonNumberEquals(precondition["children"], "0") {
				return nil, invalidEnvelope()
			}
			normalizedPrecondition["state"] = state
			normalizedPrecondition["references"] = json.Number("0")
			normalizedPrecondition["children"] = json.Number("0")
		default:
			return nil, invalidEnvelope()
		}
		if exists, ok := changes["exists"].(bool); !ok || exists || !exactKeys(changes, "exists") {
			return nil, invalidEnvelope()
		}
		if exists, ok := postconditions["exists"].(bool); !ok || exists || !exactKeys(postconditions, "exists") {
			return nil, invalidEnvelope()
		}
		return map[string]any{
			"mode":           "ordinary",
			"target":         TargetCatalogValues,
			"precondition":   normalizedPrecondition,
			"changes":        map[string]any{"exists": false},
			"postconditions": map[string]any{"exists": false},
		}, nil
	case OperationObjectCreate:
		return sanitizeObjectCreatePlan(plan)
	default:
		return nil, invalidEnvelope()
	}
}

func sanitizeRefField(object map[string]any, key, expectedType string) (map[string]any, *LocalError) {
	raw, present := object[key]
	if !present {
		return nil, invalidEnvelope()
	}
	return sanitizeReference(raw, expectedType)
}

func sanitizeStateField(object map[string]any, key string) (map[string]any, *LocalError) {
	raw, present := object[key]
	if !present {
		return nil, invalidEnvelope()
	}
	return sanitizeElementState(raw)
}

func sanitizeDeleteElementState(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok || !exactKeys(
		object,
		"Наименование", "Вес", "Владелец", "Родитель", "ЭтоГруппа", "ПометкаУдаления",
	) {
		return nil, invalidEnvelope()
	}
	name, ok := object["Наименование"].(string)
	if !ok {
		return nil, invalidEnvelope()
	}
	weight, ok := object["Вес"].(json.Number)
	if !ok {
		return nil, invalidEnvelope()
	}
	owner, err := sanitizeRefField(object, "Владелец", OwnerCatalogRefType)
	if err != nil {
		return nil, err
	}
	parent, err := sanitizeRefField(object, "Родитель", TargetCatalogRefType)
	if err != nil {
		return nil, err
	}
	isFolder, ok := object["ЭтоГруппа"].(bool)
	if !ok || isFolder {
		return nil, invalidEnvelope()
	}
	deletionMark, ok := object["ПометкаУдаления"].(bool)
	if !ok {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"Наименование":    name,
		"Вес":             weight,
		"Владелец":        owner,
		"Родитель":        parent,
		"ЭтоГруппа":       false,
		"ПометкаУдаления": deletionMark,
	}, nil
}

func sanitizeElementState(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok || !exactKeys(
		object,
		"Наименование", "Вес", "Владелец", "Родитель", "ЭтоГруппа", "ПометкаУдаления",
	) {
		return nil, invalidEnvelope()
	}
	name, ok := stringField(object, "Наименование")
	if !ok || !validElementName(name) {
		return nil, invalidEnvelope()
	}
	weight, ok := object["Вес"].(json.Number)
	if !ok || !validWeight(weight.String()) {
		return nil, invalidEnvelope()
	}
	owner, err := sanitizeRefField(object, "Владелец", OwnerCatalogRefType)
	if err != nil {
		return nil, err
	}
	parent, err := sanitizeRefField(object, "Родитель", TargetCatalogRefType)
	if err != nil {
		return nil, err
	}
	isFolder, ok := object["ЭтоГруппа"].(bool)
	if !ok {
		return nil, invalidEnvelope()
	}
	deletionMark, ok := object["ПометкаУдаления"].(bool)
	if !ok {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"Наименование":    name,
		"Вес":             weight,
		"Владелец":        owner,
		"Родитель":        parent,
		"ЭтоГруппа":       isFolder,
		"ПометкаУдаления": deletionMark,
	}, nil
}

func sanitizeFields(raw map[string]any, create bool) (map[string]any, *LocalError) {
	allowed := []string{"Наименование", "Вес"}
	if create {
		allowed = []string{"Наименование", "Вес", "Владелец", "Родитель"}
	}
	for key := range raw {
		found := false
		for _, candidate := range allowed {
			if key == candidate {
				found = true
				break
			}
		}
		if !found {
			return nil, invalidEnvelope()
		}
	}
	result := map[string]any{}
	if _, present := raw["Наименование"]; present {
		name, ok := stringField(raw, "Наименование")
		if !ok || !validElementName(name) {
			return nil, invalidEnvelope()
		}
		result["Наименование"] = name
	} else if create {
		return nil, invalidEnvelope()
	}
	if weightRaw, present := raw["Вес"]; present {
		weight, ok := weightRaw.(json.Number)
		if !ok || !validWeight(weight.String()) {
			return nil, invalidEnvelope()
		}
		result["Вес"] = weight
	}
	if create {
		owner, err := sanitizeRefField(raw, "Владелец", OwnerCatalogRefType)
		if err != nil {
			return nil, err
		}
		parent, err := sanitizeRefField(raw, "Родитель", TargetCatalogRefType)
		if err != nil {
			return nil, err
		}
		result["Владелец"] = owner
		result["Родитель"] = parent
	}
	if !create && len(result) == 0 {
		return nil, invalidEnvelope()
	}
	return result, nil
}
