package mcpserver

import (
	"strings"
	"write-mcp-for-1c/internal/aidatawrite"
)

func movementWriteShapes() []writeShape {
	var shapes []writeShape
	for _, kind := range []string{aidatawrite.OperationAccumulationAppend, aidatawrite.OperationAccumulationReplace, aidatawrite.OperationAccountingAppend, aidatawrite.OperationAccountingReplace} {
		accounting := strings.HasPrefix(kind, "accounting_register.")
		format, target, valid := aidatawrite.AccumulationFormat, "РегистрНакопления.Пример", aidatawrite.ValidAccumulationTarget
		note := "Every expected record includes its actual positive lineNumber and full typed fields, without set. New records omit lineNumber. Pериод uses full date-time, Активность is boolean. Include ВидДвижения only for balances (Приход/Расход)."
		if accounting {
			format, target, valid = aidatawrite.AccountingFormat, "РегистрБухгалтерии.Пример", aidatawrite.ValidAccountingTarget
			note = "Every expected record includes its actual positive lineNumber and periodAdjustment:0 only if the register has period adjustment; snapshots with set:true or plain values are accepted. New records omit both. Include both subkontoDebit and subkontoCredit arrays, with all configured kinds and nonempty values. Include all applicable fields, including account references from the attached chart; no inapplicable side fields."
		}
		note += " Use the exact document registrar reference, full expected area (explicit [] if empty), and every applicable field from metadata. Append preserves existing row numbers; replace may change row numbers and records:[] explicitly clears this registrar's area. Ordinary mode only, not document posting. Examples are synthetic, not proof of admission."
		shapes = append(shapes, writeShape{kind, format, aidatawrite.TypedV1, "ordinary", 1, valid, func() map[string]any { return movementParametersSchema(kind, accounting) }, target, func(target string) map[string]any { return movementExample(target, accounting) }, note})
	}
	return shapes
}
func movementExample(target string, accounting bool) map[string]any {
	fields := map[string]any{"Период": map[string]any{"type": "Дата", "value": "2026-01-02T03:04:05"}, "Активность": map[string]any{"type": "Булево", "value": true}, "Сумма": map[string]any{"type": "Число", "value": "1.25"}}
	row := map[string]any{"fields": fields}
	if accounting {
		fields["СчетДт"] = exampleReference("ПланСчетовСсылка.Пример")
		fields["СчетКт"] = map[string]any{"type": "ПланСчетовСсылка.Пример", "value": "22222222-2222-4222-8222-222222222222"}
		row["subkontoDebit"] = []any{map[string]any{"kind": exampleReference("ПланВидовХарактеристикСсылка.Пример"), "value": exampleReference("СправочникСсылка.Пример")}}
		row["subkontoCredit"] = []any{}
	}
	return map[string]any{"mode": "ordinary", "target": target, "registrar": exampleReference("ДокументСсылка.Пример"), "expectedRecords": []any{}, "records": []any{row}}
}
func movementParameterScalar(expected, accounting, noClear bool) map[string]any {
	base := typedConstantValueSchema(expected)
	forms := base["oneOf"].([]any)
	out := make([]any, 0, len(forms)+1)
	for _, raw := range forms {
		form := raw.(map[string]any)
		props := form["properties"].(map[string]any)
		if _, ok := props["type"]; !ok {
			continue
		}
		if _, ok := props["clear"]; ok && noClear {
			continue
		}
		out = append(out, form)
	}
	if !accounting {
		out = append(out, movementSpecificScalar(enumSchema("ВидДвиженияНакопления"), enumSchemaValues("Приход", "Расход"), expected))
	}
	return map[string]any{"type": "object", "oneOf": out}
}
func movementSpecificScalar(tag, value map[string]any, expected bool) map[string]any {
	props := map[string]any{"type": tag, "value": value}
	if expected {
		props["set"] = map[string]any{"const": true}
	}
	return previewParameterSchema(props, []any{"type", "value"})
}
func movementReferenceSchema(prefix string, expected bool) map[string]any {
	return movementSpecificScalar(map[string]any{"type": "string", "pattern": `^` + prefix + `\.` + metadataIdentifierPattern + `$`}, map[string]any{"type": "string", "pattern": `^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`, "not": map[string]any{"const": "00000000-0000-0000-0000-000000000000"}}, expected)
}
func movementRowSchema(numbered, accounting bool) map[string]any {
	expected := numbered && accounting
	fields := map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": `^` + metadataIdentifierPattern + `$`, "not": map[string]any{"enum": []any{"Регистратор", "НомерСтроки", "УточнениеПериода"}}}, "additionalProperties": movementParameterScalar(expected, accounting, false), "properties": map[string]any{"Период": movementSpecificScalar(enumSchema("Дата"), map[string]any{"type": "string", "pattern": `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$`}, expected), "Активность": movementSpecificScalar(enumSchema("Булево"), map[string]any{"type": "boolean"}, expected)}, "required": []any{"Период", "Активность"}}
	props := map[string]any{"fields": fields}
	required := []any{"fields"}
	if numbered {
		props["lineNumber"] = map[string]any{"type": "integer", "minimum": 1, "maximum": aidatawrite.MaxMovementLineNumber}
		required = append(required, "lineNumber")
	}
	if accounting {
		fields["propertyNames"].(map[string]any)["not"] = map[string]any{"enum": []any{"Регистратор", "НомерСтроки", "УточнениеПериода", "ВидДвижения"}}
		fieldProps := fields["properties"].(map[string]any)
		fieldProps["СчетДт"] = movementReferenceSchema("ПланСчетовСсылка", expected)
		fieldProps["СчетКт"] = movementReferenceSchema("ПланСчетовСсылка", expected)
		fields["required"] = []any{"Период", "Активность", "СчетДт", "СчетКт"}
		sub := map[string]any{"type": "array", "maxItems": aidatawrite.MaxAccountingSubkonto, "items": previewParameterSchema(map[string]any{"kind": movementReferenceSchema("ПланВидовХарактеристикСсылка", expected), "value": movementParameterScalar(expected, true, true)}, []any{"kind", "value"})}
		props["subkontoDebit"], props["subkontoCredit"] = sub, sub
		required = append(required, "subkontoDebit", "subkontoCredit")
		if numbered {
			props["periodAdjustment"] = map[string]any{"type": "integer", "const": 0}
		}
	} else {
		fields["properties"].(map[string]any)["ВидДвижения"] = movementSpecificScalar(enumSchema("ВидДвиженияНакопления"), enumSchemaValues("Приход", "Расход"), false)
	}
	return previewParameterSchema(props, required)
}
func movementParametersSchema(kind string, accounting bool) map[string]any {
	prefix := "РегистрНакопления"
	if accounting {
		prefix = "РегистрБухгалтерии"
	}
	expected := map[string]any{"type": "array", "maxItems": aidatawrite.MaxMovementRecords, "items": movementRowSchema(true, accounting)}
	records := map[string]any{"type": "array", "maxItems": aidatawrite.MaxMovementRecords, "items": movementRowSchema(false, accounting)}
	if strings.HasSuffix(kind, ".append") {
		records["minItems"] = 1
	}
	return previewParameterSchema(map[string]any{"target": ordinaryTargetSchema(prefix), "mode": enumSchema("ordinary"), "registrar": movementReferenceSchema("ДокументСсылка", false), "expectedRecords": expected, "records": records}, []any{"target", "mode", "registrar", "expectedRecords", "records"})
}
