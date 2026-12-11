package aidatawrite

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
)

const (
	OperationGroupUpdate      = "catalog.group.update"
	OperationGroupMarkDeleted = "catalog.group.mark_deleted"
	OperationGroupDelete      = "catalog.group.delete"
	OperationRowAdd           = "catalog.row.add"
	OperationRowUpdate        = "catalog.row.update"
	OperationRowDelete        = "catalog.row.delete"
)

// CatalogInput carries the metadata-owned portions of catalog parameters. The
// client validates wire shapes, not applicability, qualifiers or existence.
type CatalogInput struct {
	Fields         json.RawMessage
	TabularSection string
	Selector       json.RawMessage
}

func ValidCatalogTarget(target string) bool {
	name, ok := strings.CutPrefix(target, "Справочник.")
	return ok && technicalIdentifier(name) && !isServiceMetadataName(name)
}
func catalogRefType(target string) string {
	return "СправочникСсылка." + strings.TrimPrefix(target, "Справочник.")
}
func catalogGroupKind(kind string) bool {
	return kind == OperationGroupUpdate || kind == OperationGroupMarkDeleted || kind == OperationGroupDelete
}
func catalogLifecycleKind(kind string) bool {
	return catalogGroupKind(kind) || kind == OperationElementUpdate || kind == OperationElementMarkDeleted || kind == OperationElementDelete
}
func catalogRowKind(kind string) bool {
	return kind == OperationRowAdd || kind == OperationRowUpdate || kind == OperationRowDelete
}
func catalogUpdateKind(kind string) bool {
	return kind == OperationElementUpdate || kind == OperationGroupUpdate
}
func catalogMarkKind(kind string) bool {
	return kind == OperationElementMarkDeleted || kind == OperationGroupMarkDeleted
}
func catalogDeleteKind(kind string) bool {
	return kind == OperationElementDelete || kind == OperationGroupDelete
}
func catalogTargetAllowed(kind, target string, version int) bool {
	if !ValidCatalogTarget(target) {
		return false
	}
	if version == 1 && (kind == OperationElementMarkDeleted || kind == OperationElementDelete) {
		return target == TargetCatalogValues
	}
	return true
}

func catalogParameters(req PreviewRequest) (map[string]any, *LocalError) {
	if req.Catalog == nil || req.Fields != nil || req.ObjectFields != nil || req.ObjectKind != "" || req.MetadataCreate != nil || req.TypedConstant != nil || req.Value != "" || req.ExpectedValue != nil || (!catalogLifecycleKind(req.OperationKind) && !catalogRowKind(req.OperationKind)) || !catalogTargetAllowed(req.OperationKind, req.Target, effectiveDescriptor(req.DescriptorVersion)) {
		return nil, invalidArgument("Invalid catalog operation parameters.")
	}
	if req.Reference == nil || req.Reference.Type != catalogRefType(req.Target) || !isUUID(req.Reference.Value) || strings.EqualFold(req.Reference.Value, "00000000-0000-0000-0000-000000000000") {
		return nil, invalidArgument("reference must be an exact catalog reference.")
	}
	ref := map[string]any{"type": req.Reference.Type, "value": strings.ToLower(req.Reference.Value)}
	p := map[string]any{"target": req.Target, "reference": ref}
	in := req.Catalog
	if catalogRowKind(req.OperationKind) {
		if !validFieldIdentifier(in.TabularSection) {
			return nil, invalidArgument("tabularSection must be an exact metadata name.")
		}
		p["tabularSection"] = in.TabularSection
		if req.OperationKind != OperationRowAdd {
			selector, ok := decodeJSONObject(in.Selector)
			if !ok || !validRowSelector(selector, true) {
				return nil, invalidArgument("Invalid row selector.")
			}
			p["selector"] = in.Selector
		} else if len(in.Selector) != 0 {
			return nil, invalidArgument("Row add does not accept selector.")
		}
		if req.OperationKind != OperationRowDelete {
			fields, ok := decodeJSONObject(in.Fields)
			if !ok || !validTypedFields(fields, constantValue, true, false, true) {
				return nil, invalidArgument("Expected nonempty typed row fields.")
			}
			p["fields"] = in.Fields
		} else if len(in.Fields) != 0 {
			return nil, invalidArgument("Row delete does not accept fields.")
		}
	} else {
		if in.TabularSection != "" || len(in.Selector) != 0 {
			return nil, invalidArgument("Not a row operation.")
		}
		if catalogUpdateKind(req.OperationKind) {
			fields, ok := decodeJSONObject(in.Fields)
			if !ok || !validCatalogChanges(fields, req.Target, req.OperationKind, effectiveDescriptor(req.DescriptorVersion), true) {
				return nil, invalidArgument("Invalid catalog update fields.")
			}
			p["fields"] = in.Fields
		} else if len(in.Fields) != 0 {
			return nil, invalidArgument("This operation does not accept fields.")
		}
	}
	return p, nil
}
func effectiveDescriptor(v int) int {
	if v == 0 {
		return 1
	}
	return v
}

func validFieldIdentifier(name string) bool {
	return technicalIdentifier(name) && !isServiceMetadataName(name)
}
func validCatalogOwnField(name string) bool {
	if !validFieldIdentifier(name) {
		return false
	}
	switch strings.ToLower(name) {
	case "наименование", "родитель", "владелец", "этогруппа", "пометкаудаления", "код", "ссылка", "предопределенный", "предопределённый", "имяпредопределенныхданных", "имяпредопределённыхданных", "версияданных", "уровень", "владелецдополнительныхзначений", "идентификатордляформул":
		return false
	}
	return true
}
func validTypedFields(fields map[string]any, role constantValueRole, input, v2, nonempty bool) bool {
	if nonempty && len(fields) == 0 {
		return false
	}
	for name, raw := range fields {
		if !validTypedFieldName(name, v2, role) {
			return false
		}
		scalar, ok := parseConstantScalar(raw, role, input)
		if !ok {
			return false
		}
		if v2 && scalar.set {
			k := constantTagKind(scalar.tag)
			if k == "date" || k == "enum" || (role == constantValue && scalar.clear) {
				return false
			}
		}
	}
	return true
}

func validTypedFieldName(name string, v2 bool, role constantValueRole) bool {
	if v2 {
		return validCatalogOwnField(name)
	}
	if role == constantSnapshot {
		// A full row receipt contains all metadata attributes, including
		// columns that could not be addressed by a change or selector.
		return technicalIdentifier(name)
	}
	return validFieldIdentifier(name) && !strings.EqualFold(name, "НомерСтроки")
}
func validWireReference(raw any, tag string, input bool) bool {
	if !input {
		_, err := sanitizeReference(raw, tag)
		return err == nil
	}
	obj, ok := raw.(map[string]any)
	if !ok || !exactKeys(obj, "type", "value") || obj["type"] != tag {
		return false
	}
	v, ok := obj["value"].(string)
	return ok && isUUID(v) && !strings.EqualFold(v, "00000000-0000-0000-0000-000000000000")
}
func validCatalogTargetReference(raw any, target string) bool {
	if !validWireReference(raw, catalogRefType(target), false) {
		return false
	}
	return raw.(map[string]any)["value"] != "00000000-0000-0000-0000-000000000000"
}
func validCatalogChanges(fields map[string]any, target, kind string, version int, input bool) bool {
	if len(fields) == 0 || (version == 2 && len(fields) > 64) {
		return false
	}
	for name, raw := range fields {
		switch name {
		case "Наименование":
			if _, ok := raw.(string); !ok {
				return false
			}
		case "Родитель":
			if !validWireReference(raw, catalogRefType(target), input) || raw.(map[string]any)["value"] == "00000000-0000-0000-0000-000000000000" {
				return false
			}
		default:
			if version == 1 {
				if name != "Вес" || catalogGroupKind(kind) {
					return false
				}
				if _, ok := raw.(json.Number); !ok {
					return false
				}
			} else if !validTypedFields(map[string]any{name: raw}, constantValue, input, true, true) {
				return false
			}
		}
	}
	return true
}

// Snapshot validation is distinct from request validation: no live metadata,
// command qualifiers, or assumptions about present values in deleted objects.
func validCatalogState(state map[string]any, target, kind string, version int, marked *bool) bool {
	group := catalogGroupKind(kind)
	if _, ok := state["Наименование"].(string); !ok || state["ЭтоГруппа"] != group {
		return false
	}
	mark, ok := state["ПометкаУдаления"].(bool)
	if !ok || (marked != nil && mark != *marked) {
		return false
	}
	if version == 1 {
		keys := []string{"Наименование", "Владелец", "Родитель", "ЭтоГруппа", "ПометкаУдаления"}
		if !group {
			keys = append(keys, "Вес")
			if _, ok := state["Вес"].(json.Number); !ok {
				return false
			}
		}
		if !exactKeys(state, keys...) || !validWireReference(state["Родитель"], catalogRefType(target), false) {
			return false
		}
		owner, ok := objectField(state, "Владелец")
		if !ok {
			return false
		}
		tag, ok := stringField(owner, "type")
		return ok && strings.HasPrefix(tag, "ПланВидовХарактеристикСсылка.") && constantTagKind(tag) == "reference" && validWireReference(owner, tag, false)
	}
	if group {
		if _, has := state["Родитель"]; !has {
			return false
		}
	}
	for key, raw := range state {
		switch key {
		case "Наименование", "ЭтоГруппа", "ПометкаУдаления":
		case "Родитель":
			if raw != nil && !validWireReference(raw, catalogRefType(target), false) {
				return false
			}
		case "Владелец":
			// Update and group mark check the actual owner when that metadata
			// attribute applies. Element mark and delete do not.
			requiresOwner := catalogUpdateKind(kind) || (group && catalogMarkKind(kind))
			if requiresOwner && raw == nil {
				return false
			}
			if raw != nil {
				owner, ok := raw.(map[string]any)
				if !ok {
					return false
				}
				tag, ok := stringField(owner, "type")
				if !ok || constantTagKind(tag) != "reference" || !validWireReference(raw, tag, false) {
					return false
				}
				if requiresOwner && owner["value"] == "00000000-0000-0000-0000-000000000000" {
					return false
				}
			}
		case "Реквизиты":
			attrs, ok := raw.(map[string]any)
			if !catalogUpdateKind(kind) || !ok || !validTypedFields(attrs, constantSnapshot, false, true, true) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func ordinaryPlan(plan map[string]any, extra ...string) (string, map[string]any, map[string]any, map[string]any, bool) {
	target, t := stringField(plan, "target")
	pre, p := objectField(plan, "precondition")
	changes, c := objectField(plan, "changes")
	post, s := objectField(plan, "postconditions")
	keys := append([]string{"mode", "target", "precondition", "changes", "postconditions"}, extra...)
	return target, pre, changes, post, t && p && c && s && plan["mode"] == "ordinary" && exactKeys(plan, keys...)
}
func exactFlag(obj map[string]any, key string, value bool) bool {
	return exactKeys(obj, key) && sanitizeExactBool(obj, key, value)
}
func sanitizeCatalogPlan(kind string, version int, plan map[string]any) (map[string]any, *LocalError) {
	target, pre, changes, post, ok := ordinaryPlan(plan)
	if !ok || !catalogTargetAllowed(kind, target, version) || !validCatalogTargetReference(pre["reference"], target) {
		return nil, invalidEnvelope()
	}
	state, ok := objectField(pre, "state")
	if !ok {
		return nil, invalidEnvelope()
	}
	marked := false
	var wantMark *bool = &marked
	if catalogDeleteKind(kind) {
		wantMark = nil
	}
	if !exactKeys(pre, "reference", "state") {
		// Older v1 plans carried zero dependency counters and required a mark.
		if version != 1 || !catalogDeleteKind(kind) || !exactKeys(pre, "reference", "state", "references", "children") || !jsonNumberEquals(pre["references"], "0") || !jsonNumberEquals(pre["children"], "0") {
			return nil, invalidEnvelope()
		}
		marked = true
		wantMark = &marked
	}
	if !validCatalogState(state, target, kind, version, wantMark) {
		return nil, invalidEnvelope()
	}
	switch {
	case catalogUpdateKind(kind):
		if !validCatalogChanges(changes, target, kind, version, false) {
			return nil, invalidEnvelope()
		}
		keys := []string{"referenceUnchanged", "ЭтоГруппа", "ПометкаУдаления"}
		if !sanitizeExactBool(post, "referenceUnchanged", true) || !sanitizeExactBool(post, "ЭтоГруппа", catalogGroupKind(kind)) || !sanitizeExactBool(post, "ПометкаУдаления", false) {
			return nil, invalidEnvelope()
		}
		if _, has := state["Владелец"]; has {
			keys = append(keys, "ownerUnchanged")
			if !sanitizeExactBool(post, "ownerUnchanged", true) {
				return nil, invalidEnvelope()
			}
		}
		if _, has := state["Родитель"]; has {
			if _, changed := changes["Родитель"]; !changed {
				keys = append(keys, "parentUnchanged")
				if !sanitizeExactBool(post, "parentUnchanged", true) {
					return nil, invalidEnvelope()
				}
			}
		} else if _, changed := changes["Родитель"]; changed {
			return nil, invalidEnvelope()
		}
		if !exactKeys(post, keys...) {
			return nil, invalidEnvelope()
		}
		if version == 2 {
			attrs, _ := objectField(state, "Реквизиты")
			n := 0
			for key := range changes {
				if key != "Наименование" && key != "Родитель" {
					n++
					if _, has := attrs[key]; !has {
						return nil, invalidEnvelope()
					}
				}
			}
			if len(attrs) != n {
				return nil, invalidEnvelope()
			}
		}
	case catalogMarkKind(kind):
		if !exactFlag(changes, "ПометкаУдаления", true) || !exactFlag(post, "ПометкаУдаления", true) {
			return nil, invalidEnvelope()
		}
	case catalogDeleteKind(kind):
		if !exactFlag(changes, "exists", false) || !exactFlag(post, "exists", false) {
			return nil, invalidEnvelope()
		}
	default:
		return nil, invalidEnvelope()
	}
	return plan, nil
}
func sanitizeCatalogResult(kind string, version int, obj map[string]any, target string) (map[string]any, *LocalError) {
	if !catalogTargetAllowed(kind, target, version) || !validCatalogTargetReference(obj["reference"], target) {
		return nil, invalidEnvelope()
	}
	if catalogDeleteKind(kind) {
		if !exactKeys(obj, "target", "reference", "exists") || !sanitizeExactBool(obj, "exists", false) {
			return nil, invalidEnvelope()
		}
		return obj, nil
	}
	state, ok := objectField(obj, "state")
	marked := catalogMarkKind(kind)
	if !ok || !exactKeys(obj, "target", "reference", "state") || !validCatalogState(state, target, kind, version, &marked) {
		return nil, invalidEnvelope()
	}
	if version == 2 && catalogUpdateKind(kind) {
		// A successful result has the values of the requested changes, not
		// the unset/cleared values allowed in the previous state snapshot.
		attrs, _ := objectField(state, "Реквизиты")
		for _, raw := range attrs {
			value, _ := parseConstantScalar(raw, constantSnapshot, false)
			if !value.set || value.clear {
				return nil, invalidEnvelope()
			}
		}
	}
	return obj, nil
}

func positiveRowNumber(raw any) bool {
	n, ok := raw.(json.Number)
	if !ok {
		return false
	}
	v := boundedRational(n.String())
	return v != nil && v.Sign() > 0 && v.IsInt()
}
func validRowSelector(selector map[string]any, input bool) bool {
	fields, ok := objectField(selector, "expectedFields")
	if !ok || !exactKeys(selector, "rowNumber", "expectedFields") || !positiveRowNumber(selector["rowNumber"]) || !validTypedFields(fields, constantExpected, input, false, true) {
		return false
	}
	if !input {
		// Public preview stores canonical expected *request* forms, not the
		// private expected snapshots. set:false is retained; set:true is stripped.
		for _, raw := range fields {
			if raw.(map[string]any)["set"] == true {
				return false
			}
		}
	}
	return true
}
func sanitizeRowPlan(kind string, plan map[string]any) (map[string]any, *LocalError) {
	target, pre, changes, post, ok := ordinaryPlan(plan, "valueEncoding")
	section, s := stringField(pre, "tabularSection")
	if !ok || plan["valueEncoding"] != TypedV1 || !ValidCatalogTarget(target) || !s || !validFieldIdentifier(section) || !validCatalogTargetReference(pre["reference"], target) {
		return nil, invalidEnvelope()
	}
	if kind == OperationRowAdd {
		if !exactKeys(pre, "reference", "tabularSection") || !exactFlag(post, "append", true) {
			return nil, invalidEnvelope()
		}
	} else {
		selector, s := objectField(pre, "selector")
		if !s || !exactKeys(pre, "reference", "tabularSection", "selector") || !validRowSelector(selector, false) {
			return nil, invalidEnvelope()
		}
		if kind == OperationRowUpdate && !exactFlag(post, "rowNumberUnchanged", true) {
			return nil, invalidEnvelope()
		}
	}
	if kind == OperationRowDelete {
		if !exactFlag(changes, "exists", false) || !exactFlag(post, "exists", false) {
			return nil, invalidEnvelope()
		}
	} else {
		fields, f := objectField(changes, "fields")
		if !f || !exactKeys(changes, "fields") || !validTypedFields(fields, constantValue, false, false, true) {
			return nil, invalidEnvelope()
		}
	}
	return plan, nil
}
func sanitizeRowResult(kind string, obj map[string]any, target string) (map[string]any, *LocalError) {
	section, s := stringField(obj, "tabularSection")
	if !ValidCatalogTarget(target) || !s || !validFieldIdentifier(section) || !positiveRowNumber(obj["rowNumber"]) || !validCatalogTargetReference(obj["reference"], target) {
		return nil, invalidEnvelope()
	}
	if kind == OperationRowDelete {
		if !exactKeys(obj, "target", "reference", "tabularSection", "rowNumber", "exists") || !sanitizeExactBool(obj, "exists", false) {
			return nil, invalidEnvelope()
		}
	} else {
		row, r := objectField(obj, "row")
		if !r || !exactKeys(obj, "target", "reference", "tabularSection", "rowNumber", "row") || !validTypedFields(row, constantSnapshot, false, false, true) {
			return nil, invalidEnvelope()
		}
	}
	return obj, nil
}

func typedFieldsMatch(actual, requested map[string]any, role constantValueRole) bool {
	if len(actual) != len(requested) {
		return false
	}
	for key, raw := range requested {
		a, aok := parseConstantScalar(actual[key], role, false)
		b, bok := parseConstantScalar(raw, role, true)
		if !aok || !bok || a != b {
			return false
		}
	}
	return true
}
func catalogPlanMatches(plan map[string]any, req PreviewRequest) bool {
	pre, _ := objectField(plan, "precondition")
	changes, _ := objectField(plan, "changes")
	if !referencesMatch(pre["reference"], req.Reference) {
		return false
	}
	in := req.Catalog
	if catalogRowKind(req.OperationKind) {
		if plan["valueEncoding"] != TypedV1 || pre["tabularSection"] != in.TabularSection {
			return false
		}
		if req.OperationKind != OperationRowAdd {
			a, _ := objectField(pre, "selector")
			b, _ := decodeJSONObject(in.Selector)
			if !numbersEqual(a["rowNumber"].(json.Number).String(), b["rowNumber"].(json.Number).String()) {
				return false
			}
			af, _ := objectField(a, "expectedFields")
			bf, _ := objectField(b, "expectedFields")
			if !typedFieldsMatch(af, bf, constantExpected) {
				return false
			}
		}
		if req.OperationKind != OperationRowDelete {
			a, _ := objectField(changes, "fields")
			b, _ := decodeJSONObject(in.Fields)
			return typedFieldsMatch(a, b, constantValue)
		}
		return true
	}
	if !catalogUpdateKind(req.OperationKind) {
		return true
	}
	fields, _ := decodeJSONObject(in.Fields)
	if len(fields) != len(changes) {
		return false
	}
	for name, raw := range fields {
		a, found := changes[name]
		if !found {
			return false
		}
		switch name {
		case "Наименование":
			if a != raw {
				return false
			}
		case "Родитель":
			r, _ := raw.(map[string]any)
			if !referencesMatch(a, &Reference{Type: r["type"].(string), Value: r["value"].(string)}) {
				return false
			}
		default:
			if req.DescriptorVersion == 2 {
				if !typedFieldsMatch(map[string]any{name: a}, map[string]any{name: raw}, constantValue) {
					return false
				}
			} else {
				an, aok := a.(json.Number)
				bn, bok := raw.(json.Number)
				if !aok || !bok || !numbersEqual(an.String(), bn.String()) {
					return false
				}
			}
		}
	}
	return true
}
func boundedRational(v string) *big.Rat {
	// Bound conversion work independently of caller-controlled exponents.
	if len(v) > 4096 {
		return nil
	}
	if i := strings.IndexAny(v, "eE"); i >= 0 {
		e, err := strconv.Atoi(v[i+1:])
		if err != nil || e > 4096 || e < -4096 {
			return nil
		}
	}
	n, ok := new(big.Rat).SetString(v)
	if !ok {
		return nil
	}
	return n
}
func numbersEqual(a, b string) bool {
	x, y := boundedRational(a), boundedRational(b)
	return x != nil && y != nil && x.Cmp(y) == 0
}
