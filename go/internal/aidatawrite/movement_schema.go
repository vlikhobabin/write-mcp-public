package aidatawrite

import "strings"

// Only the metadata projection emitted in the immutable plan is checked here.
// Live schema, rights, qualitative restrictions and platform behavior remain
// the HTTP service's responsibility. Historical results need no such lookup.
func movementRefTag(tag string) (string, bool) {
	prefix, name, ok := strings.Cut(tag, ".")
	if !ok || !technicalIdentifier(name) {
		return "", false
	}
	switch prefix {
	case "СправочникСсылка", "ДокументСсылка", "ПланВидовХарактеристикСсылка", "ПланСчетовСсылка", "ПеречислениеСсылка":
		return strings.TrimSuffix(prefix, "Ссылка") + "." + name, true
	}
	return "", false
}
func movementType(raw any, accounting bool) (string, bool) {
	m, ok := raw.(map[string]any)
	if !ok {
		return "", false
	}
	tag, _ := stringField(m, "tag")
	kind, _ := stringField(m, "kind")
	k := constantTagKind(tag)
	if k == "" && accounting && qualifiedTarget(tag, "ПланСчетовСсылка.") {
		k = "reference"
	}
	if !accounting && tag == "ВидДвиженияНакопления" {
		k = "movementKind"
	}
	if k == "" || k != kind {
		return "", false
	}
	switch k {
	case "string":
		_, n := nonNegativeInt64(m["length"])
		ok = n && exactKeys(m, "kind", "tag", "length", "allowedLength") && knownLabelString(m["allowedLength"], "fixed", "variable")
	case "number":
		digits, d := nonNegativeInt64(m["digits"])
		frac, f := nonNegativeInt64(m["fractionDigits"])
		ok = d && f && digits >= frac && exactKeys(m, "kind", "tag", "digits", "fractionDigits", "allowedSign") && knownLabelString(m["allowedSign"], "nonNegative", "any")
	case "boolean":
		ok = exactKeys(m, "kind", "tag")
	case "date":
		ok = exactKeys(m, "kind", "tag", "dateFractions") && knownLabelString(m["dateFractions"], "date", "time", "dateTime")
	case "reference", "enum":
		meta, r := movementRefTag(tag)
		ok = r && m["metadataName"] == meta
		if k == "reference" {
			prefix, _, _ := strings.Cut(tag, ".")
			ok = ok && m["referenceType"] == prefix && exactKeys(m, "kind", "tag", "referenceType", "metadataName")
		} else {
			ok = ok && exactKeys(m, "kind", "tag", "metadataName")
		}
	case "movementKind":
		v, a := arrayField(m, "values")
		ok = a && len(v) == 2 && v[0] == "Приход" && v[1] == "Расход" && exactKeys(m, "kind", "tag", "values")
	}
	return tag, ok
}
func knownLabelString(raw any, labels ...string) bool {
	s, ok := raw.(string)
	return ok && knownLabel(s, labels)
}
func movementTypes(raw any, accounting bool) (map[string]bool, bool) {
	a, ok := raw.([]any)
	if !ok || len(a) == 0 {
		return nil, false
	}
	tags := map[string]bool{}
	for _, item := range a {
		tag, ok := movementType(item, accounting)
		if !ok || tags[tag] {
			return nil, false
		}
		tags[tag] = true
	}
	return tags, true
}
func movementFlagNames(raw any) (map[string]bool, bool) {
	a, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	names := map[string]bool{}
	for _, r := range a {
		name, ok := r.(string)
		if !ok || !technicalIdentifier(name) || names[name] {
			return nil, false
		}
		names[name] = true
	}
	return names, true
}
func movementFlags(raw any, names map[string]bool) (map[string]bool, bool) {
	m, ok := raw.(map[string]any)
	if !ok || len(m) != len(names) {
		return nil, false
	}
	flags := map[string]bool{}
	for name, v := range m {
		flag, b := v.(bool)
		if !b || !names[name] {
			return nil, false
		}
		flags[name] = flag
	}
	return flags, true
}

type movementFieldSchema struct {
	tags       map[string]bool
	side, flag string
}
type movementAccountSchema struct {
	flags    map[string]bool
	subkonto map[constantScalar]map[string]bool
}

func validMovementSchema(plan map[string]any, rows []movementRow, accounting bool) bool {
	schema, ok := objectField(plan, "schema")
	if !ok || schema["lineNumber"] != "read-only-positive-integer" {
		return false
	}
	fields, f := arrayField(schema, "fields")
	registrars, r := arrayField(schema, "registrarTypes")
	if !f || !r || len(registrars) == 0 {
		return false
	}
	registrarTag := plan["registrar"].(map[string]any)["type"]
	seenRegistrar := map[string]bool{}
	found := false
	for _, raw := range registrars {
		m, ok := raw.(map[string]any)
		tag, _ := stringField(m, "tag")
		meta, valid := movementRefTag(tag)
		if !ok || !valid || !exactKeys(m, "tag", "referenceType", "metadataName") || m["referenceType"] != "ДокументСсылка" || !strings.HasPrefix(tag, "ДокументСсылка.") || m["metadataName"] != meta || seenRegistrar[tag] {
			return false
		}
		seenRegistrar[tag] = true
		if tag == registrarTag {
			found = true
		}
	}
	if !found {
		return false
	}
	var accountFlags, subFlags map[string]bool
	var chartTag, subTag string
	var adjustment bool
	var max int64
	if accounting {
		if !exactKeys(schema, "correspondence", "chartOfAccounts", "subkontoPlan", "maxSubkonto", "periodAdjustmentLength", "registrarTypes", "accountingFlags", "subkontoAccountingFlags", "lineNumber", "periodAdjustment", "fields", "accounts") || schema["correspondence"] != true || plan["correspondence"] != true {
			return false
		}
		chart, _ := stringField(schema, "chartOfAccounts")
		sub, _ := stringField(schema, "subkontoPlan")
		if !qualifiedTarget(chart, "ПланСчетов.") || !qualifiedTarget(sub, "ПланВидовХарактеристик.") || plan["chartOfAccounts"] != chart || plan["subkontoPlan"] != sub {
			return false
		}
		chartTag = "ПланСчетовСсылка." + strings.TrimPrefix(chart, "ПланСчетов.")
		subTag = "ПланВидовХарактеристикСсылка." + strings.TrimPrefix(sub, "ПланВидовХарактеристик.")
		var m bool
		max, m = nonNegativeInt64(schema["maxSubkonto"])
		length, l := nonNegativeInt64(schema["periodAdjustmentLength"])
		if !m || max == 0 || max > MaxAccountingSubkonto || !l || length > 3 || !countEquals(plan["maxSubkonto"], int(max)) {
			return false
		}
		adjustment = length > 0
		if (adjustment && schema["periodAdjustment"] != "read-only-zero") || (!adjustment && schema["periodAdjustment"] != nil) {
			return false
		}
		accountFlags, ok = movementFlagNames(schema["accountingFlags"])
		if !ok {
			return false
		}
		subFlags, ok = movementFlagNames(schema["subkontoAccountingFlags"])
		if !ok {
			return false
		}
	} else if !exactKeys(schema, "lineNumber", "fields", "registrarTypes") || !validRegisterKind(plan["registerKind"], rows) {
		return false
	}
	byName := map[string]movementFieldSchema{}
	for _, raw := range fields {
		field, ok := raw.(map[string]any)
		name, _ := stringField(field, "name")
		role, _ := stringField(field, "role")
		tags, t := movementTypes(field["types"], accounting)
		if !ok || !t || !technicalIdentifier(name) || name == "Регистратор" || name == "НомерСтроки" || name == "УточнениеПериода" {
			return false
		}
		if _, duplicate := byName[name]; duplicate {
			return false
		}
		descriptor := movementFieldSchema{tags: tags}
		switch role {
		case "period":
			if name != "Период" || len(tags) != 1 || !tags["Дата"] {
				return false
			}
		case "active":
			if name != "Активность" || len(tags) != 1 || !tags["Булево"] {
				return false
			}
		case "movementKind":
			if accounting || name != "ВидДвижения" || len(tags) != 1 || !tags["ВидДвиженияНакопления"] {
				return false
			}
		case "debitAccount", "creditAccount":
			if !accounting || len(tags) != 1 || !tags[chartTag] || (role == "debitAccount" && name != "СчетДт") || (role == "creditAccount" && name != "СчетКт") {
				return false
			}
		case "dimension", "resource", "attribute":
			if name == "Период" || name == "Активность" || name == "ВидДвижения" || (accounting && (name == "СчетДт" || name == "СчетКт")) {
				return false
			}
		default:
			return false
		}
		if accounting {
			if !exactKeys(field, "name", "role", "balance", "side", "accountingFlag", "subkontoAccountingFlag", "types") {
				return false
			}
			if field["balance"] != nil {
				if _, ok := field["balance"].(bool); !ok {
					return false
				}
			}
			if field["side"] != nil {
				if !knownLabelString(field["side"], "debit", "credit") {
					return false
				}
				descriptor.side = field["side"].(string)
			}
			if field["accountingFlag"] != nil {
				flag, ok := stringField(field, "accountingFlag")
				if !ok || !accountFlags[flag] {
					return false
				}
				descriptor.flag = flag
			}
			if field["subkontoAccountingFlag"] != nil {
				flag, ok := stringField(field, "subkontoAccountingFlag")
				if !ok || !subFlags[flag] {
					return false
				}
			}
			// Accounts themselves are always applicable, despite their side marker.
			if role == "debitAccount" || role == "creditAccount" {
				descriptor.side = ""
			}
			if descriptor.side != "" && descriptor.flag == "" {
				return false
			}
		} else if !exactKeys(field, "name", "role", "types") {
			return false
		}
		byName[name] = descriptor
	}
	if byName["Период"].tags == nil || byName["Активность"].tags == nil {
		return false
	}
	if !accounting {
		if (byName["ВидДвижения"].tags != nil) != (plan["registerKind"] == "balances") {
			return false
		}
		for _, row := range rows {
			if !movementProjection(row, byName, nil, nil) {
				return false
			}
		}
		return true
	}
	if byName["СчетДт"].tags == nil || byName["СчетКт"].tags == nil {
		return false
	}
	accounts, a := arrayField(schema, "accounts")
	if !a {
		return false
	}
	byAccount := map[constantScalar]movementAccountSchema{}
	for _, raw := range accounts {
		m, ok := raw.(map[string]any)
		ref, r := movementScalar(m["reference"], constantValue, false, true)
		flags, f := movementFlags(m["flags"], accountFlags)
		sub, s := arrayField(m, "subkonto")
		if !ok || !r || !f || !s || !exactKeys(m, "reference", "markedForDeletion", "offBalance", "flags", "subkonto") || ref.tag != chartTag || m["markedForDeletion"] != false || m["offBalance"] != false || int64(len(sub)) > max {
			return false
		}
		if _, duplicate := byAccount[ref]; duplicate {
			return false
		}
		descriptor := movementAccountSchema{flags: flags, subkonto: map[constantScalar]map[string]bool{}}
		for _, raw := range sub {
			v, ok := raw.(map[string]any)
			kind, k := movementScalar(v["kind"], constantValue, false, true)
			tags, t := movementTypes(v["types"], true)
			_, flag := movementFlags(v["flags"], subFlags)
			_, turn := v["turnoversOnly"].(bool)
			if !ok || !k || !t || !flag || !turn || kind.tag != subTag || kind.clear || !exactKeys(v, "kind", "turnoversOnly", "flags", "types") {
				return false
			}
			if _, duplicate := descriptor.subkonto[kind]; duplicate {
				return false
			}
			descriptor.subkonto[kind] = tags
		}
		byAccount[ref] = descriptor
	}
	seen := map[constantScalar]bool{}
	for _, row := range rows {
		debit, d := byAccount[row.fields["СчетДт"]]
		credit, c := byAccount[row.fields["СчетКт"]]
		if !d || !c || (row.line > 0 && row.adjustment != adjustment) || !movementProjection(row, byName, debit.flags, credit.flags) || !movementSubkontoProjection(row.debit, debit.subkonto) || !movementSubkontoProjection(row.credit, credit.subkonto) {
			return false
		}
		seen[row.fields["СчетДт"]] = true
		seen[row.fields["СчетКт"]] = true
	}
	return len(seen) == len(byAccount)
}
func movementProjection(row movementRow, fields map[string]movementFieldSchema, debit, credit map[string]bool) bool {
	count := 0
	for name, field := range fields {
		applicable := true
		if field.side == "debit" {
			applicable = debit[field.flag]
		} else if field.side == "credit" {
			applicable = credit[field.flag]
		}
		if applicable {
			count++
			if !field.tags[row.fields[name].tag] {
				return false
			}
		}
	}
	return len(row.fields) == count
}
func movementSubkontoProjection(got map[constantScalar]constantScalar, want map[constantScalar]map[string]bool) bool {
	if len(got) != len(want) {
		return false
	}
	for kind, value := range got {
		if !want[kind][value.tag] {
			return false
		}
	}
	return true
}
