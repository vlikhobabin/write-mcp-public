package aidatawrite

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	OperationDocumentCreate      = "document.create"
	OperationDocumentUpdate      = "document.update"
	OperationDocumentMarkDeleted = "document.mark_deleted"
	OperationDocumentDelete      = "document.delete"
	OperationDocumentPost        = "document.post"
	DocumentFormat               = "document-v1"
	DocumentPostFormat           = "document-post-v1"
	documentPrefix               = "Документ."
)

func documentOperation(kind string) string {
	switch kind {
	case OperationDocumentCreate, OperationDocumentUpdate, OperationDocumentMarkDeleted, OperationDocumentDelete, OperationDocumentPost:
		return strings.TrimPrefix(kind, "document.")
	}
	return ""
}

func ValidDocumentTarget(target string) bool { return qualifiedTarget(target, documentPrefix) }

func documentRefType(target string) string {
	return "ДокументСсылка." + strings.TrimPrefix(target, documentPrefix)
}

// Posting has no editable-field projection or movement prediction. Its plan
// exposes only the identity and the state used to guard the saved preview.
func sanitizeDocumentPostPlan(plan map[string]any) (map[string]any, *LocalError) {
	target, _ := stringField(plan, "target")
	pre, p := objectField(plan, "precondition")
	post, s := objectField(plan, "postconditions")
	_, posted := pre["posted"].(bool)
	if !exactKeys(plan, "format", "mode", "target", "reference", "precondition", "postconditions") ||
		plan["format"] != DocumentPostFormat || plan["mode"] != "ordinary" ||
		!validDocumentPostReference(plan["reference"], target) ||
		!p || !exactKeys(pre, "version", "posted") || !validDocumentVersion(pre["version"]) || !posted ||
		!s || !exactFlag(post, "posted", true) {
		return nil, invalidEnvelope()
	}
	return plan, nil
}

func sanitizeDocumentPostResult(target string, result map[string]any) (map[string]any, *LocalError) {
	if !exactKeys(result, "target", "reference", "posted") ||
		!validDocumentPostReference(result["reference"], target) || !sanitizeExactBool(result, "posted", true) {
		return nil, invalidEnvelope()
	}
	return result, nil
}

func validDocumentPostReference(raw any, target string) bool {
	return ValidDocumentTarget(target) && validWireReference(raw, documentRefType(target), false) &&
		raw.(map[string]any)["value"] != "00000000-0000-0000-0000-000000000000"
}

func documentParameters(req PreviewRequest) (map[string]any, *LocalError) {
	in := req.Ordinary
	if !ValidDocumentTarget(req.Target) || in.Key != nil || in.Filter != nil || in.Records != nil {
		return nil, invalidArgument("Expected exact document target and document parameters.")
	}
	operation := documentOperation(req.OperationKind)
	params := map[string]any{"target": req.Target, "mode": in.Mode}
	if operation == "create" {
		if req.Reference != nil {
			return nil, invalidArgument("document.create does not accept a reference.")
		}
	} else {
		if req.Reference == nil {
			return nil, invalidArgument("An exact document reference is required.")
		}
		ref := map[string]any{"type": req.Reference.Type, "value": req.Reference.Value}
		if !validWireReference(ref, documentRefType(req.Target), true) {
			return nil, invalidArgument("An exact nonempty document reference is required.")
		}
		params["reference"] = ref
	}
	if operation == "post" {
		if in.Fields != nil || in.TabularSections != nil {
			return nil, invalidArgument("document.post does not accept fields or tabularSections.")
		}
		return params, nil
	}
	if operation == "mark_deleted" || operation == "delete" {
		if in.Fields != nil || in.TabularSections != nil {
			return nil, invalidArgument("Mark and delete do not accept fields or tabularSections.")
		}
		return params, nil
	}
	if in.Fields != nil {
		fields, decoded := decodeJSONObject(in.Fields)
		if _, ok := typedMap(fields, constantValue, true, true, true); !decoded || !ok {
			return nil, invalidArgument("fields must be a nonempty typed header map.")
		}
		for name := range fields {
			if isServiceMetadataName(name) {
				return nil, invalidArgument("Service metadata is not writable.")
			}
			switch name {
			case "Ссылка", "ВерсияДанных", "ПометкаУдаления", "Проведен":
				return nil, invalidArgument("Document identity and status fields are not writable.")
			}
		}
		params["fields"] = fields
	}
	var sections []any
	if in.TabularSections != nil {
		var ok bool
		sections, ok = decodeJSONArray(in.TabularSections)
		if !ok || !validDocumentRequests(sections, operation, true) {
			return nil, invalidArgument("Invalid document tabularSections, rows or selectors.")
		}
		params["tabularSections"] = sections
	}
	if operation == "update" && in.Fields == nil && len(sections) == 0 {
		return nil, invalidArgument("document.update requires header fields or tabular section changes.")
	}
	return params, nil
}

func validDocumentRequests(sections []any, operation string, input bool) bool {
	seen := make(map[string]bool)
	for _, raw := range sections {
		section, ok := raw.(map[string]any)
		name, named := stringField(section, "name")
		action, _ := stringField(section, "action")
		rows, listed := arrayField(section, "rows")
		if !ok || !named || !validFieldIdentifier(name) || seen[name] || !listed || !exactKeys(section, "name", "action", "rows") ||
			(action != "append" && action != "replace" && !(action == "update" && operation == "update")) || (action != "replace" && len(rows) == 0) {
			return false
		}
		seen[name] = true
		positions := make(map[string]bool)
		for _, rawRow := range rows {
			row, ok := rawRow.(map[string]any)
			if _, fields := typedMap(row["fields"], constantValue, input, true, true); !ok || !fields {
				return false
			}
			if action != "update" {
				if !exactKeys(row, "fields") {
					return false
				}
				continue
			}
			selector, ok := objectField(row, "selector")
			if !ok || !exactKeys(row, "selector", "fields") || !exactKeys(selector, "rowNumber", "expectedFields") || !positiveRowNumber(selector["rowNumber"]) {
				return false
			}
			pos := boundedRational(selector["rowNumber"].(json.Number).String()).RatString()
			fields, ok := typedMap(selector["expectedFields"], constantExpected, input, true, false)
			if !ok || positions[pos] {
				return false
			}
			positions[pos] = true
			if !input {
				for _, v := range fields {
					if v.(map[string]any)["set"] == true {
						return false // canonical expected requests strip set:true
					}
				}
			}
			if input {
				for field := range fields {
					if isServiceMetadataName(field) || field == "НомерСтроки" {
						return false
					}
				}
			}
		}
	}
	return true
}

func validDocumentRequested(requested map[string]any, operation string) bool {
	if operation == "mark_deleted" || operation == "delete" {
		return exactKeys(requested, "operation") && requested["operation"] == operation
	}
	header, h := typedMap(requested["header"], constantValue, false, false, true)
	sections, s := arrayField(requested, "tabularSections")
	return exactKeys(requested, "header", "tabularSections") && h && s && validDocumentRequests(sections, operation, false) &&
		(operation != "update" || len(header)+len(sections) != 0)
}

func validDocumentFlags(raw any) bool {
	flags, ok := raw.(map[string]any)
	_, posted := flags["posted"].(bool)
	_, marked := flags["markedForDeletion"].(bool)
	return ok && posted && marked && exactKeys(flags, "posted", "markedForDeletion")
}

func validDocumentVersion(raw any) bool {
	v, ok := raw.(string)
	return ok && v != "" && utf8.RuneCountInString(v) <= 128
}

func countEquals(raw any, count int) bool {
	n, ok := raw.(json.Number)
	return ok && numbersEqual(n.String(), strconv.Itoa(count))
}

func snapshotSections(raw any, fullOnly bool) (map[string]map[string]any, bool) {
	sections, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	byName := make(map[string]map[string]any)
	for _, raw := range sections {
		s, ok := raw.(map[string]any)
		name, _ := stringField(s, "name")
		if !ok || !technicalIdentifier(name) || byName[name] != nil {
			return nil, false
		}
		byName[name] = s
		if rows, ok := arrayField(s, "rows"); ok && exactKeys(s, "name", "rows") {
			for _, row := range rows {
				if _, ok := typedMap(row, constantSnapshot, false, false, false); !ok {
					return nil, false
				}
			}
		} else if fullOnly || !exactKeys(s, "name", "rowCount", "digest") || !validSectionDigest(s) {
			return nil, false
		}
	}
	return byName, true
}

func validSectionDigest(section map[string]any) bool {
	digest, _ := stringField(section, "digest")
	return (countEquals(section["rowCount"], 0) || positiveRowNumber(section["rowCount"])) && isSHA256Hash(digest)
}

func sanitizeDocumentPlan(kind string, plan map[string]any) (map[string]any, *LocalError) {
	target, pre, changes, post, ok := ordinaryPlan(plan, "format", "valueEncoding", "operation", "requested")
	op := documentOperation(kind)
	requested, r := objectField(plan, "requested")
	if !ok || !r || !ValidDocumentTarget(target) || plan["format"] != DocumentFormat || plan["valueEncoding"] != TypedV1 || plan["operation"] != op || !validDocumentRequested(requested, op) {
		return nil, invalidEnvelope()
	}
	before := map[string]map[string]any{}
	if op == "create" {
		if !exactFlag(pre, "exists", false) {
			return nil, invalidEnvelope()
		}
	} else if !validWireReference(pre["reference"], documentRefType(target), false) || pre["reference"].(map[string]any)["value"] == "00000000-0000-0000-0000-000000000000" || !validDocumentVersion(pre["version"]) || !validDocumentFlags(pre["flags"]) {
		return nil, invalidEnvelope()
	}
	if op == "mark_deleted" || op == "delete" {
		if !exactKeys(pre, "reference", "version", "flags") || pre["flags"].(map[string]any)["posted"] != false || !validDocumentRequested(changes, op) {
			return nil, invalidEnvelope()
		}
		if op == "delete" && !exactFlag(post, "exists", false) || op == "mark_deleted" && (!exactKeys(post, "flags") || !validDocumentFlags(post["flags"]) || post["flags"].(map[string]any)["posted"] != false || post["flags"].(map[string]any)["markedForDeletion"] != true) {
			return nil, invalidEnvelope()
		}
		return plan, nil
	}
	requestedHeader, _ := objectField(requested, "header")
	if op == "update" {
		h, valid := typedMap(pre["header"], constantSnapshot, false, false, false)
		before, ok = snapshotSections(pre["tabularSections"], false)
		if !exactKeys(pre, "reference", "version", "flags", "header", "tabularSections") || !valid || !sameFieldNames(h, requestedHeader) || !ok {
			return nil, invalidEnvelope()
		}
	}
	ch, c := objectField(changes, "header")
	ph, p := typedMap(post["header"], constantSnapshot, false, false, true)
	if !c || !p || !exactKeys(changes, "header", "tabularSections") || !exactKeys(post, "flags", "header", "tabularSections") ||
		!scalarMapsMatch(ch, requestedHeader, constantValue, constantValue, false) || !scalarMapsMatch(ph, requestedHeader, constantSnapshot, constantValue, false) || !validDocumentFlags(post["flags"]) {
		return nil, invalidEnvelope()
	}
	flags := post["flags"].(map[string]any)
	if op == "create" && (flags["posted"] != false || flags["markedForDeletion"] != false) ||
		op == "update" && (flags["posted"] != pre["flags"].(map[string]any)["posted"] || flags["markedForDeletion"] != pre["flags"].(map[string]any)["markedForDeletion"]) {
		return nil, invalidEnvelope()
	}
	if !validDocumentProjectedSections(requested, changes, post, before, op) {
		return nil, invalidEnvelope()
	}
	return plan, nil
}

// Requested sections are already in metadata order. Changes and postconditions
// cover that same projection, plus untouched sections on update.
func validDocumentProjectedSections(requested, changes, post map[string]any, before map[string]map[string]any, operation string) bool {
	reqs, _ := arrayField(requested, "tabularSections")
	cs, c := arrayField(changes, "tabularSections")
	ps, p := arrayField(post, "tabularSections")
	if !c || !p || len(cs) != len(ps) || operation == "create" && len(cs) != len(reqs) || operation == "update" && len(cs) != len(before) {
		return false
	}
	next := 0
	seen := make(map[string]bool)
	for i, raw := range cs {
		change, cok := raw.(map[string]any)
		after, aok := ps[i].(map[string]any)
		name, _ := stringField(change, "name")
		action, _ := stringField(change, "action")
		if !cok || !aok || !technicalIdentifier(name) || seen[name] || after["name"] != name || after["action"] != action || operation == "update" && before[name] == nil {
			return false
		}
		seen[name] = true
		prior := before[name]
		if action == "unchanged" {
			if prior == nil || !exactKeys(change, "name", "action") || !exactKeys(after, "name", "action", "rowCount", "digest") ||
				!validSectionDigest(after) || after["rowCount"] != prior["rowCount"] || after["digest"] != prior["digest"] {
				return false
			}
			continue
		}
		if next >= len(reqs) {
			return false
		}
		req := reqs[next].(map[string]any)
		next++
		if req["name"] != name || req["action"] != action {
			return false
		}
		priorRows, full := arrayField(prior, "rows")
		if operation == "update" && !full {
			return false
		}
		requestRows, _ := arrayField(req, "rows")
		if action == "update" && !documentSelectorsMatch(requestRows, priorRows) {
			return false
		}
		for _, projection := range []map[string]any{change, after} {
			rows, ok := arrayField(projection, "rows")
			if !ok || len(rows) != len(requestRows) {
				return false
			}
			if action == "update" {
				if !exactKeys(projection, "name", "action", "rows") {
					return false
				}
			} else {
				wantAfter := len(rows)
				if action == "append" {
					wantAfter += len(priorRows)
				}
				if !exactKeys(projection, "name", "action", "rowCountBefore", "rowCountAfter", "rows") || !countEquals(projection["rowCountBefore"], len(priorRows)) || !countEquals(projection["rowCountAfter"], wantAfter) {
					return false
				}
			}
			for j, rawRow := range rows {
				row, ok := rawRow.(map[string]any)
				original := requestRows[j].(map[string]any)
				fields, f := objectField(row, "fields")
				if !ok || !f || !scalarMapsMatch(fields, original["fields"].(map[string]any), constantValue, constantValue, false) {
					return false
				}
				if action == "update" {
					if !exactKeys(row, "rowNumber", "fields") || !equalRowNumber(row["rowNumber"], original["selector"].(map[string]any)["rowNumber"]) {
						return false
					}
				} else if !exactKeys(row, "fields") {
					return false
				}
			}
		}
	}
	return next == len(reqs)
}

// A selector must identify exactly one pre-write row at its one-based
// position. Index typed values once per section so that updates to many
// distinct rows need not scan the entire section for each selector.
func documentSelectorsMatch(requested, before []any) bool {
	if len(requested) > len(before) {
		return false
	}
	type cell struct {
		name  string
		value constantScalar
	}
	positions := make(map[cell][]int)
	for i, raw := range before {
		for name, field := range raw.(map[string]any) {
			value, _ := parseConstantScalar(field, constantSnapshot, false)
			key := cell{name, value}
			positions[key] = append(positions[key], i)
		}
	}
	for _, raw := range requested {
		selector := raw.(map[string]any)["selector"].(map[string]any)
		position, ok := nonNegativeInt64(selector["rowNumber"])
		if !ok || position < 1 || position > int64(len(before)) {
			return false
		}
		expected := selector["expectedFields"].(map[string]any)
		if !scalarMapContains(before[position-1].(map[string]any), expected, constantSnapshot, constantExpected, false) {
			return false
		}
		// Any second match must also share the least common expected value.
		var candidates []int
		for name, field := range expected {
			value, _ := parseConstantScalar(field, constantExpected, false)
			indices := positions[cell{name, value}]
			if candidates == nil || len(indices) < len(candidates) {
				candidates = indices
			}
		}
		for _, i := range candidates {
			if int64(i+1) != position && scalarMapContains(before[i].(map[string]any), expected, constantSnapshot, constantExpected, false) {
				return false
			}
		}
	}
	return true
}

func equalRowNumber(a, b any) bool {
	n, ok := a.(json.Number)
	m, mok := b.(json.Number)
	return ok && mok && numbersEqual(n.String(), m.String())
}

func sameFieldNames(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if _, ok := b[key]; !ok {
			return false
		}
	}
	return true
}

func documentPlanMatches(plan map[string]any, req PreviewRequest) bool {
	op := documentOperation(req.OperationKind)
	pre, _ := objectField(plan, "precondition")
	if op != "create" && !referencesMatch(pre["reference"], req.Reference) {
		return false
	}
	if op == "delete" || op == "mark_deleted" {
		return true
	}
	requested, _ := objectField(plan, "requested")
	header, _ := objectField(requested, "header")
	fields, _ := decodeJSONObject(req.Ordinary.Fields)
	if !scalarMapsMatch(header, fields, constantValue, constantValue, true) {
		return false
	}
	got, _ := arrayField(requested, "tabularSections")
	want, _ := decodeJSONArray(req.Ordinary.TabularSections)
	if len(got) != len(want) {
		return false
	}
	byName := make(map[string]map[string]any)
	for _, item := range got {
		section := item.(map[string]any)
		byName[section["name"].(string)] = section
	}
	for _, item := range want {
		s := item.(map[string]any)
		a := byName[s["name"].(string)]
		if a["action"] != s["action"] {
			return false
		}
		ar, _ := arrayField(a, "rows")
		sr, _ := arrayField(s, "rows")
		if len(ar) != len(sr) {
			return false
		}
		for i, item := range sr {
			x, y := ar[i].(map[string]any), item.(map[string]any)
			if !scalarMapsMatch(x["fields"].(map[string]any), y["fields"].(map[string]any), constantValue, constantValue, true) {
				return false
			}
			if s["action"] == "update" {
				as, bs := x["selector"].(map[string]any), y["selector"].(map[string]any)
				if !equalRowNumber(as["rowNumber"], bs["rowNumber"]) || !scalarMapsMatch(as["expectedFields"].(map[string]any), bs["expectedFields"].(map[string]any), constantExpected, constantExpected, true) {
					return false
				}
			}
		}
	}
	return true
}

func sanitizeDocumentResult(kind, target string, result map[string]any) (map[string]any, *LocalError) {
	op := documentOperation(kind)
	requested, r := objectField(result, "requested")
	actual, a := objectField(result, "actual")
	computed, c := objectField(result, "computed")
	computedHeader, ch := typedMap(computed["header"], constantSnapshot, false, false, false)
	if !r || !a || !c || !ch || !exactKeys(computed, "header") || !exactKeys(result, "target", "reference", "operation", "requested", "actual", "computed") ||
		!ValidDocumentTarget(target) || result["operation"] != op || !validWireReference(result["reference"], documentRefType(target), false) || result["reference"].(map[string]any)["value"] == "00000000-0000-0000-0000-000000000000" || !validDocumentRequested(requested, op) {
		return nil, invalidEnvelope()
	}
	if op == "delete" {
		if !exactFlag(actual, "exists", false) || len(computedHeader) != 0 {
			return nil, invalidEnvelope()
		}
		return result, nil
	}
	keys := []string{"header", "flags", "version"}
	changed := map[string]map[string]any{}
	if op != "mark_deleted" {
		keys = append(keys, "tabularSections")
		var ok bool
		changed, ok = snapshotSections(actual["tabularSections"], true)
		if !ok || !documentResultProjectionMatches(op, requested, actual) {
			return nil, invalidEnvelope()
		}
	}
	if op != "create" {
		keys = append(keys, "unchangedTabularSections")
		unchanged, ok := snapshotSections(actual["unchangedTabularSections"], false)
		if !ok {
			return nil, invalidEnvelope()
		}
		for name, section := range unchanged {
			if changed[name] != nil || !exactKeys(section, "name", "rowCount", "digest") {
				return nil, invalidEnvelope()
			}
		}
	}
	header, ok := typedMap(actual["header"], constantSnapshot, false, false, false)
	if !ok || !exactKeys(actual, keys...) || !validDocumentFlags(actual["flags"]) || !validDocumentVersion(actual["version"]) {
		return nil, invalidEnvelope()
	}
	flags := actual["flags"].(map[string]any)
	if op == "create" && (flags["posted"] != false || flags["markedForDeletion"] != false) || op == "mark_deleted" && (flags["posted"] != false || flags["markedForDeletion"] != true) {
		return nil, invalidEnvelope()
	}
	requestedHeader, _ := objectField(requested, "header")
	if !scalarMapsMatch(header, requestedHeader, constantSnapshot, constantValue, false) || !disjointMaps(computedHeader, requestedHeader) {
		return nil, invalidEnvelope()
	}
	return result, nil
}

// The receipt includes full snapshots of the requested sections in metadata
// order, but no pre-write snapshot. Validate only what the receipt can prove.
func documentResultProjectionMatches(operation string, requested, actual map[string]any) bool {
	requests, _ := arrayField(requested, "tabularSections")
	readback, _ := arrayField(actual, "tabularSections")
	if len(requests) != len(readback) {
		return false
	}
	// Both arrays have already been structurally validated.
	for i, raw := range requests {
		section := raw.(map[string]any)
		got := readback[i].(map[string]any)
		if section["name"] != got["name"] {
			return false
		}
		if !documentResultRowsMatch(operation, section["action"].(string), section["rows"].([]any), got["rows"].([]any)) {
			return false
		}
	}
	return true
}

func documentResultRowsMatch(operation, action string, requested, actual []any) bool {
	if action == "update" {
		for _, raw := range requested {
			row := raw.(map[string]any)
			selector := row["selector"].(map[string]any)
			position, ok := nonNegativeInt64(selector["rowNumber"])
			if !ok || position < 1 || position > int64(len(actual)) {
				return false
			}
			// New values supersede overlapping selector fields. Keep the
			// original selector intact in the receipt returned to the caller.
			want := maps.Clone(selector["expectedFields"].(map[string]any))
			maps.Copy(want, row["fields"].(map[string]any))
			if !scalarMapContains(actual[position-1].(map[string]any), want, constantSnapshot, constantExpected, false) {
				return false
			}
		}
		return true
	}

	// Only an append to an existing document may have a pre-existing prefix.
	if action == "append" && operation == "update" && len(actual) >= len(requested) {
		actual = actual[len(actual)-len(requested):]
	}
	if len(actual) != len(requested) {
		return false
	}
	for i, raw := range requested {
		fields := raw.(map[string]any)["fields"].(map[string]any)
		if !scalarMapContains(actual[i].(map[string]any), fields, constantSnapshot, constantValue, false) {
			return false
		}
	}
	return true
}
