package aidatawrite

func sanitizeResult(operationKind string, version int, raw any) (map[string]any, *LocalError) {
	if operationKind == OperationConstantSet {
		return sanitizeConstantResult(raw)
	}
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidEnvelope()
	}
	target, ok := stringField(object, "target")
	if !ok {
		return nil, invalidEnvelope()
	}
	if operationKind == OperationDocumentPost {
		return sanitizeDocumentPostResult(target, object)
	}
	if documentOperation(operationKind) != "" {
		return sanitizeDocumentResult(operationKind, target, object)
	}
	if informationOperation(operationKind) != "" {
		return sanitizeInformationResult(operationKind, target, object)
	}
	if IsMovementOperation(operationKind) {
		return sanitizeMovementResult(operationKind, target, object)
	}
	if catalogRowKind(operationKind) {
		return sanitizeRowResult(operationKind, object, target)
	}
	if version == 2 || catalogGroupKind(operationKind) || operationKind == OperationElementUpdate {
		return sanitizeCatalogResult(operationKind, version, object, target)
	}
	if objectLifecycleKind(operationKind) || IsSpecializedObjectOperation(operationKind, target) {
		return sanitizeSpecializedObjectResult(operationKind, target, object)
	}
	if operationKind == OperationObjectCreate {
		return sanitizeObjectCreateResult(object, target)
	}
	if target != TargetCatalogValues {
		return nil, invalidEnvelope()
	}
	reference, err := sanitizeRefField(object, "reference", TargetCatalogRefType)
	if err != nil {
		return nil, err
	}
	if operationKind == OperationElementDelete {
		if !exactKeys(object, "target", "reference", "exists") {
			return nil, invalidEnvelope()
		}
		exists, ok := object["exists"].(bool)
		if !ok || exists {
			return nil, invalidEnvelope()
		}
		return map[string]any{
			"target":    TargetCatalogValues,
			"reference": reference,
			"exists":    false,
		}, nil
	}
	if !exactKeys(object, "target", "reference", "state") {
		return nil, invalidEnvelope()
	}
	state, err := sanitizeElementState(object["state"])
	if err != nil || state["ЭтоГруппа"] != false {
		return nil, invalidEnvelope()
	}
	if operationKind == OperationElementMarkDeleted {
		if state["ПометкаУдаления"] != true {
			return nil, invalidEnvelope()
		}
	} else if state["ПометкаУдаления"] != false {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"target":    TargetCatalogValues,
		"reference": reference,
		"state":     state,
	}, nil
}

func resultReferenceFor(operationKind string, result map[string]any) string {
	if operationKind == OperationConstantSet || informationOperation(operationKind) != "" || IsMovementOperation(operationKind) {
		return ""
	}
	reference, ok := result["reference"].(map[string]any)
	if !ok {
		return ""
	}
	refType, typeOK := reference["type"].(string)
	value, valueOK := reference["value"].(string)
	if !typeOK || !valueOK {
		return ""
	}
	return refType + ":" + value
}

func sanitizeConstantResult(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidEnvelope()
	}
	if _, typed := object["valueEncoding"]; typed {
		return sanitizeTypedConstantResult(object)
	}
	target, ok := stringField(object, "target")
	if !ok || !ValidTypedConstantTarget(target) {
		return nil, invalidEnvelope()
	}
	previousValue, ok := stringField(object, "previousValue")
	if !ok {
		return nil, invalidEnvelope()
	}
	value, ok := stringField(object, "value")
	if !ok || !validConstantValue(value) {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"target":        target,
		"previousValue": previousValue,
		"value":         value,
	}, nil
}
