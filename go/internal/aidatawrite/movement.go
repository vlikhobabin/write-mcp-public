package aidatawrite

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	OperationAccumulationAppend  = "accumulation_register.set.append"
	OperationAccumulationReplace = "accumulation_register.set.replace"
	OperationAccountingAppend    = "accounting_register.set.append"
	OperationAccountingReplace   = "accounting_register.set.replace"
	AccumulationFormat           = "accumulation-register-set-v1"
	AccountingFormat             = "accounting-register-set-v1"
	MaxMovementRecords           = 100
	MaxMovementLineNumber        = 2147483647
	MaxAccountingSubkonto        = 99
)

func IsMovementOperation(kind string) bool {
	switch kind {
	case OperationAccumulationAppend, OperationAccumulationReplace, OperationAccountingAppend, OperationAccountingReplace:
		return true
	}
	return false
}
func ValidAccumulationTarget(target string) bool {
	return qualifiedTarget(target, "РегистрНакопления.")
}
func ValidAccountingTarget(target string) bool {
	return qualifiedTarget(target, "РегистрБухгалтерии.")
}
func accountingKind(kind string) bool {
	return kind == OperationAccountingAppend || kind == OperationAccountingReplace
}
func movementAppend(kind string) bool {
	return kind == OperationAccumulationAppend || kind == OperationAccountingAppend
}
func movementTarget(kind, target string) bool {
	if accountingKind(kind) {
		return ValidAccountingTarget(target)
	}
	return ValidAccumulationTarget(target)
}

// References and movement-kind tags local to these families must not broaden
// the scalar vocabulary of constants or other existing operations.
func movementScalar(raw any, role constantValueRole, input, accounting bool) (constantScalar, bool) {
	if v, ok := parseConstantScalar(raw, role, input); ok {
		return v, v.set
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return constantScalar{}, false
	}
	tag, _ := stringField(obj, "type")
	keys := []string{"type", "value"}
	if set, exists := obj["set"]; exists {
		if set != true || role == constantValue {
			return constantScalar{}, false
		}
		keys = append(keys, "set")
	} else if role == constantSnapshot {
		return constantScalar{}, false
	}
	if !exactKeys(obj, keys...) {
		return constantScalar{}, false
	}
	v, ok := obj["value"].(string)
	if !ok {
		return constantScalar{}, false
	}
	if !accounting && tag == "ВидДвиженияНакопления" && (v == "Приход" || v == "Расход") {
		return constantScalar{set: true, tag: tag, value: v}, true
	}
	if accounting && qualifiedTarget(tag, "ПланСчетовСсылка.") && isUUID(v) && (input || v == strings.ToLower(v)) && v != "00000000-0000-0000-0000-000000000000" {
		return constantScalar{set: true, tag: tag, value: strings.ToLower(v)}, true
	}
	return constantScalar{}, false
}
func movementReference(raw any, prefix string, input bool) bool {
	obj, ok := raw.(map[string]any)
	if !ok || !exactKeys(obj, "type", "value") {
		return false
	}
	tag, _ := stringField(obj, "type")
	v, _ := stringField(obj, "value")
	return qualifiedTarget(tag, prefix) && isUUID(v) && (input || v == strings.ToLower(v)) && v != "00000000-0000-0000-0000-000000000000"
}
func movementInt(raw any) (int64, bool) {
	n, ok := raw.(json.Number)
	if !ok {
		return 0, false
	}
	v := boundedRational(n.String())
	if v == nil || !v.IsInt() || !v.Num().IsInt64() || v.Sign() < 0 {
		return 0, false
	}
	return v.Num().Int64(), true
}

type movementRow struct {
	line          int64
	adjustment    bool
	fields        map[string]constantScalar
	debit, credit map[constantScalar]constantScalar
}

func movementSubkonto(raw any, role constantValueRole, input bool) (map[constantScalar]constantScalar, bool) {
	a, ok := raw.([]any)
	if !ok || len(a) > MaxAccountingSubkonto {
		return nil, false
	}
	out := make(map[constantScalar]constantScalar, len(a))
	for _, entry := range a {
		obj, ok := entry.(map[string]any)
		if !ok || !exactKeys(obj, "kind", "value") {
			return nil, false
		}
		k, kOK := movementScalar(obj["kind"], role, input, true)
		v, vOK := parseConstantScalar(obj["value"], role, input)
		if !kOK || !vOK || !v.set || k.clear || v.clear || !strings.HasPrefix(k.tag, "ПланВидовХарактеристикСсылка.") {
			return nil, false
		}
		if _, exists := out[k]; exists {
			return nil, false
		}
		out[k] = v
	}
	return out, true
}
func movementRows(raw any, accounting, numbered bool, role constantValueRole, input bool) ([]movementRow, bool) {
	a, ok := raw.([]any)
	if !ok || len(a) > MaxMovementRecords {
		return nil, false
	}
	out := make([]movementRow, 0, len(a))
	seen := map[int64]bool{}
	for _, entry := range a {
		obj, ok := entry.(map[string]any)
		if !ok {
			return nil, false
		}
		keys := []string{"fields"}
		r := movementRow{}
		if numbered {
			keys = append(keys, "lineNumber")
			n, ok := movementInt(obj["lineNumber"])
			if !ok || n == 0 || n > MaxMovementLineNumber || seen[n] {
				return nil, false
			}
			r.line = n
			seen[n] = true
		}
		if accounting {
			keys = append(keys, "subkontoDebit", "subkontoCredit")
			if r.debit, ok = movementSubkonto(obj["subkontoDebit"], role, input); !ok {
				return nil, false
			}
			if r.credit, ok = movementSubkonto(obj["subkontoCredit"], role, input); !ok {
				return nil, false
			}
			if v, exists := obj["periodAdjustment"]; exists {
				if !numbered || !countEquals(v, 0) {
					return nil, false
				}
				keys = append(keys, "periodAdjustment")
				r.adjustment = true
			}
		}
		fields, ok := objectField(obj, "fields")
		if !ok || !exactKeys(obj, keys...) {
			return nil, false
		}
		r.fields = make(map[string]constantScalar, len(fields))
		for name, raw := range fields {
			if !technicalIdentifier(name) || name == "Регистратор" || name == "НомерСтроки" || (accounting && (name == "УточнениеПериода" || name == "ВидДвижения")) {
				return nil, false
			}
			v, ok := movementScalar(raw, role, input, accounting)
			if !ok {
				return nil, false
			}
			if (v.tag == "ВидДвиженияНакопления" && name != "ВидДвижения") || (strings.HasPrefix(v.tag, "ПланСчетовСсылка.") && name != "СчетДт" && name != "СчетКт") {
				return nil, false
			}
			r.fields[name] = v
		}
		p := r.fields["Период"]
		date, ok := p.value.(string)
		if p.tag != "Дата" || !ok || len(date) != 19 || r.fields["Активность"].tag != "Булево" {
			return nil, false
		}
		if v, exists := r.fields["ВидДвижения"]; exists && v.tag != "ВидДвиженияНакопления" {
			return nil, false
		}
		if accounting {
			for _, name := range []string{"СчетДт", "СчетКт"} {
				v := r.fields[name]
				if v.clear || !strings.HasPrefix(v.tag, "ПланСчетовСсылка.") {
					return nil, false
				}
			}
		}
		if !accounting && len(out) > 0 && !reflect.DeepEqual(movementNames(r.fields), movementNames(out[0].fields)) {
			return nil, false
		}
		if numbered && len(out) > 0 && r.adjustment != out[0].adjustment {
			return nil, false
		}
		if numbered && role == constantSnapshot && len(out) > 0 && r.line <= out[len(out)-1].line {
			return nil, false
		}
		out = append(out, r)
	}
	return out, true
}
func movementNames(fields map[string]constantScalar) map[string]bool {
	m := make(map[string]bool, len(fields))
	for name := range fields {
		m[name] = true
	}
	return m
}
func movementRowsEqual(a, b []movementRow, numbered bool) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, x := range a {
		found := false
		for i, y := range b {
			if used[i] {
				continue
			}
			if !numbered {
				x.line = 0
				y.line = 0
			}
			if reflect.DeepEqual(x, y) {
				used[i] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func movementParameters(req PreviewRequest) (map[string]any, *LocalError) {
	in := req.Ordinary
	accounting := accountingKind(req.OperationKind)
	registrar, ok := decodeJSONObject(in.Registrar)
	if !movementTarget(req.OperationKind, req.Target) || req.Reference != nil || in.Fields != nil || in.TabularSections != nil || in.Key != nil || in.Filter != nil || !ok || !movementReference(registrar, "ДокументСсылка.", true) {
		return nil, invalidArgument("Registrar-scoped sets require an exact register target and nonempty document registrar UUID.")
	}
	expected, e := decodeJSONArray(in.ExpectedRecords)
	records, r := decodeJSONArray(in.Records)
	expectedRole := constantValue
	if accounting {
		expectedRole = constantExpected
	}
	before, b := movementRows(expected, accounting, true, expectedRole, true)
	delta, d := movementRows(records, accounting, false, constantValue, true)
	if !e || !r || !b || !d || (movementAppend(req.OperationKind) && (len(delta) == 0 || len(before)+len(delta) > MaxMovementRecords)) {
		return nil, invalidArgument("Supply complete expectedRecords and records arrays; only replace permits an empty records array.")
	}
	if !accounting && len(before) > 0 && len(delta) > 0 && !reflect.DeepEqual(movementNames(before[0].fields), movementNames(delta[0].fields)) {
		return nil, invalidArgument("All movement rows must use the same full field projection.")
	}
	return map[string]any{"target": req.Target, "mode": in.Mode, "registrar": in.Registrar, "expectedRecords": in.ExpectedRecords, "records": in.Records}, nil
}

func sanitizeMovementPlan(kind string, plan map[string]any) (map[string]any, *LocalError) {
	accounting := accountingKind(kind)
	appendOp := movementAppend(kind)
	op := "replace"
	if appendOp {
		op = "append"
	}
	format := AccumulationFormat
	extra := []string{"format", "valueEncoding", "registrar", "filter", "filterFields", "schema", "requested", "registerKind"}
	if accounting {
		format = AccountingFormat
		extra = []string{"format", "valueEncoding", "registrar", "filter", "filterFields", "schema", "requested", "correspondence", "chartOfAccounts", "subkontoPlan", "maxSubkonto"}
	}
	target, pre, changes, post, ok := ordinaryPlan(plan, extra...)
	if !ok || !movementTarget(kind, target) || plan["format"] != format || plan["valueEncoding"] != TypedV1 || !movementReference(plan["registrar"], "ДокументСсылка.", false) {
		return nil, invalidEnvelope()
	}
	filter, f := objectField(plan, "filter")
	filterFields, ff := arrayField(plan, "filterFields")
	if !f || !ff || !exactKeys(filter, "Регистратор") || !reflect.DeepEqual(filter["Регистратор"], plan["registrar"]) || len(filterFields) != 1 || filterFields[0] != "Регистратор" {
		return nil, invalidEnvelope()
	}
	requested, r := objectField(plan, "requested")
	state, s := objectField(pre, "registrarState")
	if !r || !s || !exactKeys(state, "version", "posted", "markedForDeletion") || !validDocumentVersion(state["version"]) || !exactKeys(pre, "count", "registrarState", "records") || !exactKeys(requested, "expectedRecords", "records") || !exactKeys(changes, "operation", "records") || !exactKeys(post, "count", "operation", "retained", "desired") || changes["operation"] != op || post["operation"] != op {
		return nil, invalidEnvelope()
	}
	if _, ok := state["posted"].(bool); !ok {
		return nil, invalidEnvelope()
	}
	if _, ok := state["markedForDeletion"].(bool); !ok {
		return nil, invalidEnvelope()
	}
	before, b := movementRows(pre["records"], accounting, true, constantSnapshot, false)
	expect, e := movementRows(requested["expectedRecords"], accounting, true, constantValue, false)
	delta, d := movementRows(requested["records"], accounting, false, constantValue, false)
	change, c := movementRows(changes["records"], accounting, false, constantValue, false)
	desired, w := movementRows(post["desired"], accounting, false, constantValue, false)
	retained, t := movementRows(post["retained"], accounting, true, constantSnapshot, false)
	if !b || !e || !d || !c || !w || !t || !countEquals(pre["count"], len(before)) || !movementRowsEqual(before, expect, true) || !movementRowsEqual(delta, change, false) || !movementRowsEqual(delta, desired, false) {
		return nil, invalidEnvelope()
	}
	count := len(delta)
	if appendOp {
		count += len(before)
		if len(delta) == 0 || !movementRowsEqual(before, retained, true) {
			return nil, invalidEnvelope()
		}
	} else if len(retained) != 0 {
		return nil, invalidEnvelope()
	}
	if count > MaxMovementRecords || !countEquals(post["count"], count) || !validMovementSchema(plan, append(before, delta...), accounting) {
		return nil, invalidEnvelope()
	}
	return plan, nil
}
func movementPlanMatches(plan map[string]any, req PreviewRequest) bool {
	in := req.Ordinary
	accounting := accountingKind(req.OperationKind)
	reg, _ := decodeJSONObject(in.Registrar)
	want, _ := parseConstantScalar(reg, constantValue, true)
	got, _ := parseConstantScalar(plan["registrar"], constantValue, false)
	if want != got {
		return false
	}
	requested, _ := objectField(plan, "requested")
	e, _ := decodeJSONArray(in.ExpectedRecords)
	d, _ := decodeJSONArray(in.Records)
	role := constantValue
	if accounting {
		role = constantExpected
	}
	before, b := movementRows(e, accounting, true, role, true)
	delta, c := movementRows(d, accounting, false, constantValue, true)
	gotBefore, g := movementRows(requested["expectedRecords"], accounting, true, constantValue, false)
	gotDelta, h := movementRows(requested["records"], accounting, false, constantValue, false)
	return b && c && g && h && movementRowsEqual(before, gotBefore, true) && movementRowsEqual(delta, gotDelta, false)
}
func sanitizeMovementResult(kind, target string, result map[string]any) (map[string]any, *LocalError) {
	accounting := accountingKind(kind)
	if !movementTarget(kind, target) || !movementReference(result["registrar"], "ДокументСсылка.", false) {
		return nil, invalidEnvelope()
	}
	rows, ok := movementRows(result["records"], accounting, true, constantSnapshot, false)
	if !ok || !countEquals(result["count"], len(rows)) || (movementAppend(kind) && len(rows) == 0) {
		return nil, invalidEnvelope()
	}
	if accounting {
		chart, _ := stringField(result, "chartOfAccounts")
		if !exactKeys(result, "target", "chartOfAccounts", "correspondence", "registrar", "count", "records") || result["correspondence"] != true || !qualifiedTarget(chart, "ПланСчетов.") {
			return nil, invalidEnvelope()
		}
		tag := "ПланСчетовСсылка." + strings.TrimPrefix(chart, "ПланСчетов.")
		for _, r := range rows {
			if r.fields["СчетДт"].tag != tag || r.fields["СчетКт"].tag != tag {
				return nil, invalidEnvelope()
			}
		}
	} else {
		if !exactKeys(result, "target", "registerKind", "registrar", "count", "records") || !validRegisterKind(result["registerKind"], rows) {
			return nil, invalidEnvelope()
		}
	}
	return result, nil
}
func validRegisterKind(kind any, rows []movementRow) bool {
	if kind != "balances" && kind != "turnovers" {
		return false
	}
	for _, r := range rows {
		_, has := r.fields["ВидДвижения"]
		if has != (kind == "balances") {
			return false
		}
	}
	return true
}

var accountingDiagnosticPath = regexp.MustCompile(`^(?:records|expectedRecords)\[[1-9][0-9]{0,8}\](?:\.fields\.(.+)|\.subkonto(?:Debit|Credit)\[[1-9][0-9]{0,8}\](?:\.(?:kind|value))?)?$`)

// Only the accounting preview parser emits a contextual path. Preserve the
// bounded grammar, not any other details or the upstream error message.
func accountingRefusalPath(code string, raw any) string {
	switch code {
	case "invalid_parameter", "operation_not_allowed", "user_not_admitted", "conflict", "request_too_large", "internal_error":
	default:
		return ""
	}
	details, _ := raw.(map[string]any)
	path, ok := details["path"].(string)
	if !ok || utf8.RuneCountInString(path) > 256 {
		return ""
	}
	parts := accountingDiagnosticPath.FindStringSubmatch(path)
	if len(parts) == 0 || (parts[1] != "" && !technicalIdentifier(parts[1])) {
		return ""
	}
	return path
}
