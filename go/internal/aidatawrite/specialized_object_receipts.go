package aidatawrite

import "encoding/json"

func sanitizeSpecializedObjectPlan(kind string, plan map[string]any) (map[string]any, *LocalError) {
	target, _ := stringField(plan, "target")
	f, ok := specializedObjectFamily(kind, target)
	if !ok || plan["format"] != f.PlanFormat || plan["mode"] != "ordinary" || plan["valueEncoding"] != TypedV1 || plan["operation"] != kind[len("object."):] {
		return nil, invalidEnvelope()
	}
	keys := []string{"format", "mode", "valueEncoding", "target", "operation", "precondition", "changes", "postconditions"}
	var kinds map[string]any
	switch f.PlanFormat {
	case calculationFormat, workflowFormat:
		keys = append(keys, "attributeKinds")
		if kinds, ok = objectField(plan, "attributeKinds"); !ok {
			return nil, invalidEnvelope()
		}
		if f.PlanFormat == calculationFormat {
			keys = append(keys, "codeType")
			if plan["codeType"] != "string" {
				return nil, invalidEnvelope()
			}
		} else {
			keys = append(keys, "family")
			if plan["family"] != f.workflowFamily {
				return nil, invalidEnvelope()
			}
		}
	case exchangeFormat:
		keys = append(keys, "codeType", "codeLength", "codeAllowedLength", "descriptionLength")
		if plan["codeType"] != "string" || !objectInteger(plan["codeLength"], true) || !objectInteger(plan["descriptionLength"], true) || !knownLabelValue(plan["codeAllowedLength"], "fixed", "variable") {
			return nil, invalidEnvelope()
		}
	}
	pre, preOK := objectField(plan, "precondition")
	changes, changesOK := objectField(plan, "changes")
	post, postOK := objectField(plan, "postconditions")
	if !exactKeys(plan, keys...) || !preOK || !changesOK || !postOK || !f.validPostconditions(kind, post) {
		return nil, invalidEnvelope()
	}
	switch kind {
	case OperationObjectCreate, OperationObjectUpdate:
		if !f.validFields(kind, changes, kinds, false) {
			return nil, invalidEnvelope()
		}
	case OperationObjectMarkDeleted, OperationObjectDelete:
		var expected map[string]bool
		if f.PlanFormat != workflowFormat {
			if kind == OperationObjectDelete {
				expected = map[string]bool{"exists": false}
			} else {
				expected = map[string]bool{deletionMark: true}
			}
		}
		if len(kinds) != 0 || !exactObjectBools(changes, expected) {
			return nil, invalidEnvelope()
		}
	}
	if kind == OperationObjectCreate {
		if f.PlanFormat == workflowFormat {
			if len(pre) != 0 {
				return nil, invalidEnvelope()
			}
		} else if !exactKeys(pre, objectCode) || pre[objectCode] != changes[objectCode] {
			return nil, invalidEnvelope()
		}
	} else {
		state, ok := objectField(pre, "state")
		if !ok || !exactKeys(pre, "reference", "state") || !objectExactReference(pre["reference"], f.referenceType(target)) ||
			!f.validState(kind, state, kinds, changes, true) {
			return nil, invalidEnvelope()
		}
	}
	return plan, nil
}

func specializedObjectPlanMatches(plan map[string]any, req PreviewRequest) bool {
	f, _ := specializedObjectFamily(req.OperationKind, req.Target)
	if plan["format"] != f.PlanFormat {
		return false
	}
	if req.OperationKind != OperationObjectCreate {
		pre, _ := objectField(plan, "precondition")
		if !referencesMatch(pre["reference"], req.Reference) {
			return false
		}
	}
	if req.OperationKind == OperationObjectMarkDeleted || req.OperationKind == OperationObjectDelete {
		return true
	}
	fields, _ := decodeJSONObject(req.SpecializedFields)
	changes, _ := objectField(plan, "changes")
	kinds, _ := objectField(plan, "attributeKinds")
	if len(fields) != len(changes) {
		return false
	}
	for name, raw := range fields {
		got, present := changes[name]
		if !present {
			return false
		}
		switch {
		case f.PlanFormat == accountFormat && name == "Вид":
			x, _ := accountKind(raw, true)
			y, _ := accountKind(got, false)
			if x != y {
				return false
			}
		case f.PlanFormat == characteristicFormat && name != FieldName:
			x, xOK := parseConstantScalar(raw, constantValue, true)
			y, yOK := parseConstantScalar(got, constantValue, false)
			if !xOK || !yOK || x != y {
				return false
			}
		case kinds[name] == "reference":
			ref, ok := raw.(map[string]any)
			if !ok || !referencesMatch(got, &Reference{Type: ref["type"].(string), Value: ref["value"].(string)}) {
				return false
			}
		case kinds[name] == "number":
			want, ok := got.(string)
			if !ok {
				return false
			}
			if n, ok := raw.(json.Number); ok {
				if !workflowNumberMatches(want, n) {
					return false
				}
			} else if canonical, ok := constantScalarValue("number", raw, true); !ok || canonical != want {
				return false
			}
		default:
			// With a validated plan these fields are scalars; raw may be a
			// rejected candidate type and therefore non-comparable in Go.
			switch value := raw.(type) {
			case string:
				if got != value {
					return false
				}
			case bool:
				if got != value {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

func (f SpecializedObjectFamily) validPostconditions(kind string, post map[string]any) bool {
	mark := kind == OperationObjectMarkDeleted
	if kind == OperationObjectDelete {
		return exactObjectBools(post, map[string]bool{"exists": false})
	}
	switch f.PlanFormat {
	case characteristicFormat:
		return exactObjectBools(post, map[string]bool{"referenceUnchanged": true, "typeUnchanged": true, "ЭтоГруппа": false, deletionMark: mark})
	case accountFormat:
		if kind == OperationObjectCreate {
			return exactObjectBools(post, map[string]bool{"exists": true, "codeUnchanged": true, "kindUnchanged": true, "predefined": false})
		}
		return exactObjectBools(post, map[string]bool{"referenceUnchanged": true, "codeUnchanged": true, "kindUnchanged": true, "mark": mark, "predefined": false})
	case calculationFormat:
		if kind == OperationObjectCreate {
			return exactObjectBools(post, map[string]bool{"exists": true, "predefined": false})
		}
		return exactObjectBools(post, map[string]bool{"referenceUnchanged": true, "codeUnchanged": true, "mark": mark, "predefined": false})
	case exchangeFormat:
		if kind == OperationObjectCreate {
			return exactObjectBools(post, map[string]bool{"exists": true, "current": false, "countersUnchanged": true})
		}
		return exactObjectBools(post, map[string]bool{"referenceUnchanged": true, "codeUnchanged": true, "flagCountersPreserved": true})
	case workflowFormat:
		if kind == OperationObjectCreate {
			numberAuto, ok := post["numberAuto"].(bool)
			return ok && exactObjectBools(post, map[string]bool{"exists": true, "standardState": true, "numberAuto": numberAuto})
		}
		action := "fieldsExact"
		if mark {
			action = "mark"
		}
		return exactObjectBools(post, map[string]bool{"referenceUnchanged": true, "standardStatePreserved": true, action: true})
	}
	return false
}

func exactObjectBools(raw map[string]any, want map[string]bool) bool {
	if len(raw) != len(want) {
		return false
	}
	for key, value := range want {
		if !sanitizeExactBool(raw, key, value) {
			return false
		}
	}
	return true
}

func objectExactReference(raw any, tag string) bool {
	ref, err := sanitizeReference(raw, tag)
	return err == nil && ref["value"] != zeroUUID
}

func sanitizeSpecializedObjectResult(kind, target string, result map[string]any) (map[string]any, *LocalError) {
	f, ok := specializedObjectFamily(kind, target)
	if !ok || !objectExactReference(result["reference"], f.referenceType(target)) {
		return nil, invalidEnvelope()
	}
	if kind == OperationObjectDelete {
		if !exactKeys(result, "target", "reference", "exists") || !sanitizeExactBool(result, "exists", false) {
			return nil, invalidEnvelope()
		}
	} else {
		state, ok := objectField(result, "state")
		if !ok || !exactKeys(result, "target", "reference", "state") || !f.validState(kind, state, nil, nil, false) {
			return nil, invalidEnvelope()
		}
	}
	return result, nil
}

func (f SpecializedObjectFamily) validState(kind string, state, kinds, changes map[string]any, precondition bool) bool {
	mark, ok := state[deletionMark].(bool)
	if !ok || (kind != OperationObjectDelete && mark != (!precondition && kind == OperationObjectMarkDeleted)) {
		return false
	}
	keys := []string{deletionMark}
	if precondition && f.PlanFormat != characteristicFormat {
		keys = append(keys, "Версия")
		if !objectText(state["Версия"], false, true) {
			return false
		}
	}
	if f.PlanFormat != workflowFormat {
		keys = append(keys, FieldName)
		if !objectText(state[FieldName], false, false) {
			return false
		}
		if f.PlanFormat != characteristicFormat {
			keys = append(keys, objectCode)
			if !objectText(state[objectCode], false, false) {
				return false
			}
		}
	}
	switch f.PlanFormat {
	case characteristicFormat:
		keys = append(keys, FieldValueType, "ЭтоГруппа")
		if !sanitizeExactBool(state, "ЭтоГруппа", false) || !validCharacteristicTypeDescription(state[FieldValueType]) {
			return false
		}
		attributes, hasAttributes := state["Реквизиты"]
		if hasAttributes {
			keys = append(keys, "Реквизиты")
			attrs, ok := attributes.(map[string]any)
			if kind != OperationObjectUpdate || !ok || !validTypedFields(attrs, constantSnapshot, false, true, true) {
				return false
			}
			for name := range attrs {
				if name == FieldName || !f.writableField(kind, name) {
					return false
				}
				if precondition {
					if _, present := changes[name]; !present {
						return false
					}
				}
			}
		}
		if precondition && kind == OperationObjectUpdate {
			attrs, _ := attributes.(map[string]any)
			count := len(changes)
			if _, present := changes[FieldName]; present {
				count--
			}
			if count != len(attrs) {
				return false
			}
		}
	case accountFormat, calculationFormat:
		keys = append(keys, "Предопределенный")
		if !sanitizeExactBool(state, "Предопределенный", false) {
			return false
		}
		if f.PlanFormat == accountFormat {
			keys = append(keys, "Вид")
			if _, ok := accountKind(state["Вид"], false); !ok {
				return false
			}
		}
	case exchangeFormat:
		keys = append(keys, "ЭтотУзел", "НомерОтправленного", "НомерПринятого")
		if _, ok := state["ЭтотУзел"].(bool); !ok || !objectInteger(state["НомерОтправленного"], false) || !objectInteger(state["НомерПринятого"], false) {
			return false
		}
		if kind == OperationObjectCreate && (state["ЭтотУзел"] != false || !jsonNumberEquals(state["НомерОтправленного"], "0") || !jsonNumberEquals(state["НомерПринятого"], "0")) {
			return false
		}
	case workflowFormat:
		keys = append(keys, "Номер", "Дата")
		number, ok := objectField(state, "Номер")
		numberKind, _ := stringField(number, "kind")
		if !ok || !exactKeys(number, "kind", "value") || !knownLabel(numberKind, []string{"string", "number"}) || !f.validScalar(numberKind, number["value"], false) || !f.validScalar("date", state["Дата"], false) {
			return false
		}
		var flags []string
		var refs map[string]string
		if f.workflowFamily == "business-process" {
			flags = []string{"Стартован", "Завершен"}
			refs = map[string]string{"ВедущаяЗадача": "Задача"}
		} else {
			flags = []string{"Выполнена"}
			refs = map[string]string{"БизнесПроцесс": "БизнесПроцесс", "ТочкаМаршрута": "ТочкаМаршрутаБизнесПроцесса"}
		}
		keys = append(keys, flags...)
		for _, flag := range flags {
			if _, ok := state[flag].(bool); !ok || (kind == OperationObjectCreate && state[flag] != false) {
				return false
			}
		}
		for name, class := range refs {
			keys = append(keys, name)
			if !workflowReference(state[name], class, false, true) || (kind == OperationObjectCreate && state[name] != nil) {
				return false
			}
		}
	}
	if f.PlanFormat == workflowFormat || f.PlanFormat == calculationFormat {
		if precondition {
			for name, rawKind := range kinds {
				keys = append(keys, name) // attributeKinds was checked against changes.
				if raw, present := state[name]; !present || !f.validScalar(rawKind.(string), raw, true) {
					return false
				}
			}
		} else if kind == OperationObjectUpdate || (kind == OperationObjectCreate && f.PlanFormat == workflowFormat) {
			// The public archival receipt carries a state projection but not
			// its saved attributeKinds. Dynamic strings could be strings,
			// dates or numbers; the server already verified the saved kinds.
			base := make(map[string]bool, len(keys))
			for _, name := range keys {
				base[name] = true
			}
			for name, raw := range state {
				if base[name] {
					continue
				}
				if !f.writableField(kind, name) {
					return false
				}
				if name == FieldName {
					if !objectText(raw, false, false) {
						return false
					}
				} else if !f.validScalar("string", raw, false) && !f.validScalar("boolean", raw, false) && !f.validScalar("reference", raw, false) {
					return false
				}
				keys = append(keys, name)
			}
			// Update has at least one requested field and cannot write any
			// field from the standard state. Create may write just Дата.
			if f.PlanFormat == workflowFormat && kind == OperationObjectUpdate && len(keys) == len(base) {
				return false
			}
		}
	}
	return exactKeys(state, keys...)
}

func objectInteger(raw any, positive bool) bool {
	n, ok := raw.(json.Number)
	if !ok || n == "" || (positive && n == "0") {
		return false
	}
	for _, c := range string(n) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func knownLabelValue(raw any, labels ...string) bool {
	s, _ := raw.(string)
	return knownLabel(s, labels)
}

func validCharacteristicTypeDescription(raw any) bool {
	desc, ok := raw.(map[string]any)
	if !ok || !exactKeys(desc, "types") {
		return false
	}
	types, ok := arrayField(desc, "types")
	if !ok {
		return false
	}
	seen := make(map[string]bool)
	for _, rawVariant := range types {
		variant, ok := rawVariant.(map[string]any)
		if !ok {
			return false
		}
		tag, tagOK := stringField(variant, "tag")
		kind, _ := stringField(variant, "kind")
		if !tagOK || seen[tag] {
			return false
		}
		seen[tag] = true
		switch kind {
		case "string", "binary":
			if (kind == "string" && tag != "Строка") || (kind == "binary" && tag != "ДвоичныеДанные") ||
				!exactKeys(variant, "kind", "tag", "length", "allowedLength") || !objectInteger(variant["length"], false) || !knownLabelValue(variant["allowedLength"], "fixed", "variable") {
				return false
			}
		case "number":
			if tag != "Число" || !exactKeys(variant, "kind", "tag", "digits", "fractionDigits", "allowedSign") || !knownLabelValue(variant["allowedSign"], "any", "nonNegative") ||
				!objectInteger(variant["digits"], false) || !objectInteger(variant["fractionDigits"], false) {
				return false
			}
			digits, fraction := variant["digits"].(json.Number).String(), variant["fractionDigits"].(json.Number).String()
			if len(fraction) > len(digits) || (len(fraction) == len(digits) && fraction > digits) {
				return false
			}
		case "date":
			if tag != "Дата" || !exactKeys(variant, "kind", "tag", "dateFractions") || !knownLabelValue(variant["dateFractions"], "date", "time", "dateTime") {
				return false
			}
		case "boolean", "uuid", "valueStorage":
			if !exactKeys(variant, "kind", "tag") || (kind == "boolean" && tag != "Булево") || (kind == "uuid" && tag != "УникальныйИдентификатор") || (kind == "valueStorage" && tag != "ХранилищеЗначения") {
				return false
			}
		case "reference", "enum":
			if !exactKeys(variant, "kind", "tag") {
				return false
			}
			if kind == "enum" {
				if !qualifiedTarget(tag, "ПеречислениеСсылка.") {
					return false
				}
			} else {
				valid := false
				for _, class := range workflowRefClasses[:6] {
					valid = valid || qualifiedTarget(tag, class+"Ссылка.")
				}
				if !valid {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}
