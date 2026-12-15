package aidatawrite

import (
	"encoding/json"
	"strings"
)

const (
	OperationInformationRecordCreate = "information_register.record.create"
	OperationInformationRecordUpdate = "information_register.record.update"
	OperationInformationRecordDelete = "information_register.record.delete"
	OperationInformationSetAppend    = "information_register.set.append"
	OperationInformationSetReplace   = "information_register.set.replace"
	InformationRecordFormat          = "information-register-record-v1"
	InformationSetFormat             = "information-register-set-v1"
	MaxInformationSetRecords         = 100
)

func informationOperation(kind string) string {
	switch kind {
	case OperationInformationRecordCreate, OperationInformationRecordUpdate, OperationInformationRecordDelete,
		OperationInformationSetAppend, OperationInformationSetReplace:
		return kind[strings.LastIndexByte(kind, '.')+1:]
	}
	return ""
}

func ValidInformationRegisterTarget(target string) bool {
	return qualifiedTarget(target, "РегистрСведений.")
}

func informationParameters(req PreviewRequest) (map[string]any, *LocalError) {
	in := req.Ordinary
	op := informationOperation(req.OperationKind)
	if op == "" || !ValidInformationRegisterTarget(req.Target) || req.Reference != nil || in.TabularSections != nil {
		return nil, invalidArgument("Expected exact information register target and register parameters.")
	}
	params := map[string]any{"target": req.Target, "mode": in.Mode}
	if op == "append" || op == "replace" {
		filter, f := decodeJSONObject(in.Filter)
		records, r := decodeJSONArray(in.Records)
		if in.Key != nil || in.Fields != nil || !f || !validInformationKey(filter, true) || !r || (op == "append" && len(records) == 0) {
			return nil, invalidArgument("Set operations require a nonempty typed filter and a records array; only replace allows an empty array.")
		}
		if _, ok := informationRows(records, filter, "fields", true); !ok {
			return nil, invalidArgument("Invalid bounded set records, keys or fields.")
		}
		params["filter"], params["records"] = filter, records
		return params, nil
	}
	key, k := decodeJSONObject(in.Key)
	if in.Filter != nil || in.Records != nil || !k || !validInformationKey(key, true) {
		return nil, invalidArgument("Record operations require a complete typed key.")
	}
	params["key"] = key
	if op == "delete" {
		if in.Fields != nil {
			return nil, invalidArgument("Record delete does not accept fields.")
		}
	} else {
		fields, decoded := decodeJSONObject(in.Fields)
		if _, f := typedMap(fields, constantValue, true, op == "update", true); !decoded || !f || !disjointMaps(fields, key) {
			return nil, invalidArgument("fields must contain typed resources and attributes, not key fields.")
		}
		params["fields"] = fields
	}
	return params, nil
}

func validInformationKey(key map[string]any, input bool) bool {
	if _, ok := typedMap(key, constantValue, input, true, true); !ok {
		return false
	}
	if raw, hasPeriod := key["Период"]; hasPeriod {
		period, _ := parseConstantScalar(raw, constantValue, input)
		date, ok := period.value.(string)
		if !ok || period.tag != "Дата" || len(date) != len("YYYY-MM-DDTHH:MM:SS") || date == "0001-01-01T00:00:00" {
			return false
		}
	}
	return true
}

func validInformationPeriodicity(raw any) bool {
	switch raw {
	case "nonperiodic", "withinSecond", "withinDay", "withinMonth", "withinQuarter", "withinYear":
		return true
	}
	return false
}

func disjointMaps(a, b map[string]any) bool {
	for name := range a {
		if _, ok := b[name]; ok {
			return false
		}
	}
	return true
}

func informationRowFields(obj map[string]any, key map[string]any, member string, role constantValueRole, input, nonempty, requireSet bool) (map[string]any, bool) {
	fields, ok := typedMap(obj[member], role, input, nonempty, requireSet)
	return fields, ok && disjointMaps(fields, key)
}

// A complete key is metadata-defined. Within a set the same projection is
// required in every row, and each row must belong to the exact filter. The
// canonical ID is only for comparing projections, never the server's hash.
func informationRows(raw []any, filter map[string]any, member string, input bool) (map[string]map[string]any, bool) {
	if len(raw) > MaxInformationSetRecords {
		return nil, false
	}
	rows := make(map[string]map[string]any, len(raw))
	role := constantValue
	if member == "record" {
		role = constantSnapshot
	}
	var firstKey, firstFields map[string]any
	for _, entry := range raw {
		row, ok := entry.(map[string]any)
		key, k := objectField(row, "key")
		fields, f := informationRowFields(row, key, member, role, input, false, true)
		if !ok || !k || !f || !exactKeys(row, "key", member) || !validInformationKey(key, input) || !keyContainsFilter(key, filter, input) ||
			(firstKey != nil && (!sameFieldNames(key, firstKey) || !sameFieldNames(fields, firstFields))) {
			return nil, false
		}
		firstKey, firstFields = key, fields
		id := informationKeyID(key, input)
		if _, duplicate := rows[id]; duplicate {
			return nil, false
		}
		rows[id] = fields
	}
	return rows, true
}

func keyContainsFilter(key, filter map[string]any, input bool) bool {
	for field, v := range filter {
		a, ok := parseConstantScalar(key[field], constantValue, input)
		b, valid := parseConstantScalar(v, constantValue, input)
		if !ok || !valid || a != b {
			return false
		}
	}
	return true
}

func informationKeyID(key map[string]any, input bool) string {
	forms := make(map[string]any, len(key))
	for name, raw := range key {
		v, _ := parseConstantScalar(raw, constantValue, input)
		forms[name] = []any{v.tag, v.clear, v.value}
	}
	canonical, _ := json.Marshal(forms) // validated form contains only JSON scalars; map keys are sorted
	return string(canonical)
}

func informationArea(area map[string]any, filter map[string]any) (map[string]map[string]any, bool) {
	rows, ok := arrayField(area, "records")
	if !ok || !countEquals(area["count"], len(rows)) {
		return nil, false
	}
	return informationRows(rows, filter, "record", false)
}

func sanitizeInformationPlan(kind string, plan map[string]any) (map[string]any, *LocalError) {
	op := informationOperation(kind)
	isSet := op == "append" || op == "replace"
	extra := []string{"format", "valueEncoding"}
	if p, present := plan["periodicity"]; present {
		if !validInformationPeriodicity(p) {
			return nil, invalidEnvelope()
		}
		extra = append(extra, "periodicity")
	} else if isSet {
		return nil, invalidEnvelope()
	}
	format := InformationRecordFormat
	if isSet {
		format = InformationSetFormat
		extra = append(extra, "filter", "filterFields")
	} else {
		extra = append(extra, "key")
	}
	target, pre, changes, post, ok := ordinaryPlan(plan, extra...)
	if !ok || !ValidInformationRegisterTarget(target) || plan["format"] != format || plan["valueEncoding"] != TypedV1 {
		return nil, invalidEnvelope()
	}
	if isSet {
		if !validInformationSetPlan(op, plan, pre, changes, post) {
			return nil, invalidEnvelope()
		}
	} else if !validInformationRecordPlan(op, plan, pre, changes, post) {
		return nil, invalidEnvelope()
	}
	return plan, nil
}

func validInformationRecordPlan(op string, plan, pre, changes, post map[string]any) bool {
	key, ok := objectField(plan, "key")
	if !ok || !validInformationKey(key, false) {
		return false
	}
	_, hasPeriod := key["Период"]
	if hasPeriod != (plan["periodicity"] != nil && plan["periodicity"] != "nonperiodic") {
		return false
	}
	var before map[string]any
	if op == "create" {
		if !exactFlag(pre, "exists", false) {
			return false
		}
	} else {
		before, ok = informationRowFields(pre, key, "record", constantSnapshot, false, false, op == "update")
		if !ok || !exactKeys(pre, "exists", "record") || pre["exists"] != true {
			return false
		}
	}
	if op == "delete" {
		return exactFlag(changes, "exists", false) && exactFlag(post, "exists", false)
	}
	fields, f := informationRowFields(changes, key, "fields", constantValue, false, op == "update", true)
	after, a := informationRowFields(post, key, "record", constantSnapshot, false, false, true)
	if !f || !a || !exactKeys(changes, "fields") || !exactKeys(post, "exists", "record") || post["exists"] != true {
		return false
	}
	if op == "create" {
		return scalarMapsMatch(after, fields, constantSnapshot, constantValue, false)
	}
	if !sameFieldNames(before, after) || !scalarMapContains(after, fields, constantSnapshot, constantValue, false) {
		return false
	}
	for name, v := range before {
		if _, changed := fields[name]; !changed && !scalarMapContains(after, map[string]any{name: v}, constantSnapshot, constantSnapshot, false) {
			return false
		}
	}
	return true
}

func validInformationSetPlan(op string, plan, pre, changes, post map[string]any) bool {
	filter, f := objectField(plan, "filter")
	filterFields, ff := arrayField(plan, "filterFields")
	if !f || !ff || !validInformationKey(filter, false) || len(filterFields) != len(filter) ||
		!exactKeys(pre, "count", "records") || !exactKeys(post, "count", "records") || !exactKeys(changes, "operation", "records") || changes["operation"] != op {
		return false
	}
	seen := make(map[string]bool)
	for _, raw := range filterFields {
		name, named := raw.(string)
		if _, present := filter[name]; !named || !present || seen[name] {
			return false
		}
		seen[name] = true
	}
	before, b := informationArea(pre, filter)
	after, a := informationArea(post, filter)
	items, i := arrayField(changes, "records")
	delta, d := informationRows(items, filter, "fields", false)
	if !b || !a || !i || !d || (op == "append" && len(delta) == 0) {
		return false
	}
	wantCount := len(delta)
	if op == "append" {
		wantCount += len(before)
		for id, fields := range before {
			_, overlaps := delta[id]
			actual, exists := after[id]
			if overlaps || !exists || !scalarMapsMatch(actual, fields, constantSnapshot, constantSnapshot, false) {
				return false
			}
		}
	}
	if wantCount != len(after) {
		return false
	}
	for id, fields := range delta {
		if _, exists := after[id]; !exists || !scalarMapsMatch(after[id], fields, constantSnapshot, constantValue, false) {
			return false
		}
	}
	return true
}

func informationPlanMatches(plan map[string]any, req PreviewRequest) bool {
	in := req.Ordinary
	changes, _ := objectField(plan, "changes")
	if in.Filter == nil {
		key, _ := objectField(plan, "key")
		inputKey, _ := decodeJSONObject(in.Key)
		fields, _ := objectField(changes, "fields")
		inputFields, _ := decodeJSONObject(in.Fields)
		return scalarMapsMatch(key, inputKey, constantValue, constantValue, true) && scalarMapsMatch(fields, inputFields, constantValue, constantValue, true)
	}
	filter, _ := objectField(plan, "filter")
	inputFilter, _ := decodeJSONObject(in.Filter)
	if !scalarMapsMatch(filter, inputFilter, constantValue, constantValue, true) {
		return false
	}
	items, _ := arrayField(changes, "records")
	inputRecords, _ := decodeJSONArray(in.Records)
	got, _ := informationRows(items, filter, "fields", false)
	want, _ := informationRows(inputRecords, inputFilter, "fields", true)
	if len(got) != len(want) {
		return false
	}
	for id, fields := range want {
		if _, exists := got[id]; !exists || !scalarMapsMatch(got[id], fields, constantValue, constantValue, true) {
			return false
		}
	}
	return true
}

func sanitizeInformationResult(kind, target string, result map[string]any) (map[string]any, *LocalError) {
	if !ValidInformationRegisterTarget(target) {
		return nil, invalidEnvelope()
	}
	op := informationOperation(kind)
	if op == "append" || op == "replace" {
		filter, ok := objectField(result, "filter")
		if !exactKeys(result, "target", "filter", "count", "records") || !ok || !validInformationKey(filter, false) {
			return nil, invalidEnvelope()
		}
		if rows, ok := informationArea(result, filter); !ok || (op == "append" && len(rows) == 0) {
			return nil, invalidEnvelope()
		}
		return result, nil
	}
	key, ok := objectField(result, "key")
	if !ok || !validInformationKey(key, false) {
		return nil, invalidEnvelope()
	}
	if op == "delete" {
		if !exactKeys(result, "target", "key", "exists") || result["exists"] != false {
			return nil, invalidEnvelope()
		}
	} else if _, ok := informationRowFields(result, key, "record", constantSnapshot, false, false, true); !ok || !exactKeys(result, "target", "key", "record") {
		return nil, invalidEnvelope()
	}
	return result, nil
}
