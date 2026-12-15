package aidatawrite

import (
	"encoding/json"
	"strings"
)

// OrdinaryInput preserves metadata-owned payloads, including absent members
// versus explicit empty arrays, until the operation-specific wire validation.
type OrdinaryInput struct {
	Mode            string
	Fields          json.RawMessage
	TabularSections json.RawMessage
	Key             json.RawMessage
	Filter          json.RawMessage
	Records         json.RawMessage
	Registrar       json.RawMessage
	ExpectedRecords json.RawMessage
}

func IsOrdinaryOperation(kind string) bool {
	return documentOperation(kind) != "" || informationOperation(kind) != "" || IsMovementOperation(kind)
}

func ordinaryParameters(req PreviewRequest) (map[string]any, *LocalError) {
	in := req.Ordinary
	if in == nil || in.Mode != "ordinary" || req.TypedConstant != nil || req.Catalog != nil || req.MetadataCreate != nil || req.Fields != nil || req.ObjectFields != nil || req.ObjectKind != "" || req.Value != "" || req.ExpectedValue != nil {
		return nil, invalidArgument("This operation requires explicit ordinary mode and its own parameter shape.")
	}
	if IsMovementOperation(req.OperationKind) {
		return movementParameters(req)
	}
	if in.Registrar != nil || in.ExpectedRecords != nil {
		return nil, invalidArgument("registrar and expectedRecords belong only to registrar-scoped sets.")
	}
	if documentOperation(req.OperationKind) != "" {
		return documentParameters(req)
	}
	return informationParameters(req)
}

func qualifiedTarget(target, prefix string) bool {
	name, ok := strings.CutPrefix(target, prefix)
	return ok && technicalIdentifier(name) && !isServiceMetadataName(name)
}

// typedMap validates the scalar envelope, not metadata eligibility or
// qualifiers of a particular column. Historical projections can include
// technical names that would not be writable in an input operation.
func typedMap(raw any, role constantValueRole, input, nonempty, requireSet bool) (map[string]any, bool) {
	m, ok := raw.(map[string]any)
	if !ok || (nonempty && len(m) == 0) {
		return nil, false
	}
	for name, v := range m {
		s, valid := parseConstantScalar(v, role, input)
		if !technicalIdentifier(name) || !valid || (requireSet && !s.set) {
			return nil, false
		}
	}
	return m, true
}

func scalarMapsMatch(a, b map[string]any, aRole, bRole constantValueRole, bInput bool) bool {
	return len(a) == len(b) && scalarMapContains(a, b, aRole, bRole, bInput)
}

func scalarMapContains(a, b map[string]any, aRole, bRole constantValueRole, bInput bool) bool {
	for key, raw := range b {
		x, xOK := parseConstantScalar(a[key], aRole, false)
		y, yOK := parseConstantScalar(raw, bRole, bInput)
		if !xOK || !yOK || x != y {
			return false
		}
	}
	return true
}

func nonNegativeInt64(raw any) (int64, bool) {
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

func arrayField(obj map[string]any, key string) ([]any, bool) {
	a, ok := obj[key].([]any)
	return a, ok
}

func decodeJSONArray(raw json.RawMessage) ([]any, bool) {
	// Reuse strict JSON validation (including uniqueness of buried member
	// names) and UseNumber; a null array is not an empty array.
	wrapped := append([]byte(`{"array":`), raw...)
	wrapped = append(wrapped, '}')
	o, ok := decodeJSONObject(wrapped)
	if !ok || len(o) != 1 {
		return nil, false
	}
	return arrayField(o, "array")
}
