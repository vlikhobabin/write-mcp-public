package aidatawrite

import (
	"encoding/json"
	"strconv"
	"strings"
)

type infoForm int

const (
	infoFormUnknown infoForm = iota
	infoFormScaffold
	infoFormPreviewOnly
	infoFormActive
)

type endpointSpec struct {
	method  string
	path    string
	purpose string
}

var infoEndpoints = map[string]endpointSpec{
	"GET /ping/": {
		method:  "GET",
		path:    "/ping/",
		purpose: "Service availability check",
	},
	"GET /info/": {
		method:  "GET",
		path:    "/info/",
		purpose: "Service information",
	},
	"POST /v1/operations/preview/": {
		method:  "POST",
		path:    "/v1/operations/preview/",
		purpose: "Preview without writing",
	},
	"POST /v1/operations/apply/": {
		method:  "POST",
		path:    "/v1/operations/apply/",
		purpose: "Apply a previewed operation",
	},
	"GET /v1/operations/{operationId}/": {
		method:  "GET",
		path:    "/v1/operations/{operationId}/",
		purpose: "Operation status and audit",
	},
}

var infoEndpointForms = []struct {
	form  infoForm
	order []string
}{
	{infoFormScaffold, []string{"GET /ping/", "GET /info/"}},
	{infoFormPreviewOnly, []string{"GET /ping/", "GET /info/", "POST /v1/operations/preview/"}},
	{infoFormActive, []string{
		"GET /ping/",
		"GET /info/",
		"POST /v1/operations/preview/",
		"POST /v1/operations/apply/",
		"GET /v1/operations/{operationId}/",
	}},
}

// sanitizePayload reconstructs a bounded view of a successful AIDataWrite
// response. Unknown fields are dropped; known text fields are either fixed by
// the contract or restricted to the documented character set. Three info forms
// are accepted: the 0.1.0 scaffold, the preview-only slice, and the narrow
// active constant.set prototype. The active form may report either the legacy
// admin_writes admission, which described a global write toggle, or a
// session-specific mode (bsp_full_rights or extension_operator_role), which
// must carry the complete documented active shape. Any other admitted
// business operation is rejected rather than advertised.
func sanitizePayload(object map[string]any) (any, *LocalError) {
	success, ok := object["success"].(bool)
	if !ok || !success {
		return nil, invalidInfoResponse()
	}

	result := map[string]any{
		"success": true,
		"service": ServiceName,
	}
	if err := copyCheckedString(result, object, "version", 64, isVersion); err != nil {
		return nil, err
	}
	if err := copyCheckedString(result, object, "utc", 32, isUTC); err != nil {
		return nil, err
	}
	if err := copyExactString(result, object, "status", "ok"); err != nil {
		return nil, err
	}
	if err := copyExactString(result, object, "vendor", "ai for 1c"); err != nil {
		return nil, err
	}
	if err := copyExactString(result, object, "compatibilityMode", "8.3.27"); err != nil {
		return nil, err
	}
	if err := copyCheckedString(result, object, "platformVersion", 64, isPlatformVersion); err != nil {
		return nil, err
	}
	if err := copyNumber(result, object, "specVersion"); err != nil {
		return nil, err
	}
	if raw, present := object["writeEnabled"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, invalidInfoResponse()
		}
		result["writeEnabled"] = value
	}

	if raw, present := object["timings"]; present {
		value, err := sanitizeTimings(raw)
		if err != nil {
			return nil, err
		}
		result["timings"] = value
	}
	if raw, present := object["capabilities"]; present {
		value, err := sanitizeCapabilities(raw)
		if err != nil {
			return nil, err
		}
		result["capabilities"] = value
	}
	if raw, present := object["admission"]; present {
		value, err := sanitizeAdmission(raw)
		if err != nil {
			return nil, err
		}
		result["admission"] = value
	}
	if raw, present := object["auth"]; present {
		value, err := sanitizeAuth(raw)
		if err != nil {
			return nil, err
		}
		result["auth"] = value
	}
	if raw, present := object["limits"]; present {
		value, err := sanitizeLimits(raw)
		if err != nil {
			return nil, err
		}
		result["limits"] = value
	}

	form := infoFormUnknown
	if raw, present := object["endpoints"]; present {
		value, detected, err := sanitizeEndpoints(raw)
		if err != nil {
			return nil, err
		}
		form = detected
		result["endpoints"] = value
	}
	if raw, present := object["operations"]; present {
		value, err := sanitizeOperations(raw)
		if err != nil {
			return nil, err
		}
		result["operations"] = value
	}
	return validateInfo(result, form)
}

func validateInfo(result map[string]any, form infoForm) (any, *LocalError) {
	writeEnabled, writePresent := result["writeEnabled"].(bool)
	admission, admissionPresent := result["admission"].(map[string]any)
	capabilities, capsPresent := result["capabilities"].(map[string]any)
	operations, opsPresent := result["operations"].([]any)

	effectiveWrite := false
	effectivePresent := false
	if writePresent {
		effectiveWrite = writeEnabled
		effectivePresent = true
	}
	mode := ""
	if admissionPresent {
		mode, _ = admission["mode"].(string)
		if value, ok := admission["writeEnabled"].(bool); ok {
			if effectivePresent && value != effectiveWrite {
				return nil, invalidInfoResponse()
			}
			effectiveWrite = value
			effectivePresent = true
		}
	}

	enabledOps := opsPresent && len(operations) > 0
	if enabledOps {
		if !effectivePresent || !effectiveWrite {
			return nil, invalidInfoResponse()
		}
		if form == infoFormScaffold {
			return nil, invalidInfoResponse()
		}
	} else if effectivePresent && effectiveWrite {
		return nil, invalidInfoResponse()
	}

	if admissionPresent {
		// The allowlist arrays must describe exactly the same known operation
		// kinds as the descriptors; no unadvertised operation may pass.
		operationKinds := operationKindsFromDescriptors(operations)
		for _, key := range []string{"operations", "operationAllowlist"} {
			raw, present := admission[key]
			if !present {
				continue
			}
			values, ok := raw.([]any)
			if !ok {
				return nil, invalidInfoResponse()
			}
			if enabledOps {
				if !sameStringSet(values, operationKinds) {
					return nil, invalidInfoResponse()
				}
			} else if len(values) != 0 {
				return nil, invalidInfoResponse()
			}
		}
	}

	switch mode {
	case "scaffold_no_writes":
		if effectivePresent && effectiveWrite {
			return nil, invalidInfoResponse()
		}
		if form != infoFormUnknown && form != infoFormScaffold {
			return nil, invalidInfoResponse()
		}
		if capsPresent && anyEnabled(capabilities, "writes", "preview", "apply") {
			return nil, invalidInfoResponse()
		}
	case "preview_only":
		if form != infoFormUnknown && form != infoFormPreviewOnly {
			return nil, invalidInfoResponse()
		}
		if capsPresent {
			if value, ok := capabilities["preview"].(bool); ok && !value {
				return nil, invalidInfoResponse()
			}
			if anyEnabled(capabilities, "writes", "apply") {
				return nil, invalidInfoResponse()
			}
		}
	case "admin_writes":
		// Legacy active mode: it described a global write toggle, not the
		// current HTTP session. Keep its historical optional shape for client
		// compatibility; it is not a fallback that grants writes.
		if form != infoFormUnknown && form != infoFormActive {
			return nil, invalidInfoResponse()
		}
		if capsPresent {
			for _, key := range []string{"writes", "preview", "apply"} {
				if value, ok := capabilities[key].(bool); ok && !value {
					return nil, invalidInfoResponse()
				}
			}
		}
	case "bsp_full_rights", "extension_operator_role":
		// Both modes describe the current HTTP session. Require the full
		// documented active shape instead of inferring admission from partial
		// or misleading optional fields.
		if err := requireSessionAdmissionShape(result, form); err != nil {
			return nil, err
		}
	}

	switch form {
	case infoFormScaffold:
		if capsPresent && anyEnabled(capabilities, "writes", "preview", "apply") {
			return nil, invalidInfoResponse()
		}
	case infoFormPreviewOnly:
		if capsPresent {
			if value, ok := capabilities["preview"].(bool); ok && !value {
				return nil, invalidInfoResponse()
			}
			if anyEnabled(capabilities, "writes", "apply") {
				return nil, invalidInfoResponse()
			}
		}
	case infoFormActive:
		if capsPresent {
			for _, key := range []string{"writes", "preview", "apply"} {
				if value, ok := capabilities[key].(bool); ok && !value {
					return nil, invalidInfoResponse()
				}
			}
		}
	}
	return result, nil
}

// requireSessionAdmissionShape enforces the active info shape for both
// session-specific admission modes.
// The service keeps the five active endpoints and active capabilities for every
// authenticated session; writeEnabled (top-level and admission) and the
// operation arrays describe whether that session is admitted. All of them must
// be present so a partial payload cannot be mistaken for a complete one.
func requireSessionAdmissionShape(result map[string]any, form infoForm) *LocalError {
	if form != infoFormActive {
		return invalidInfoResponse()
	}
	if _, ok := result["writeEnabled"].(bool); !ok {
		return invalidInfoResponse()
	}
	if _, ok := result["operations"].([]any); !ok {
		return invalidInfoResponse()
	}
	admission, ok := result["admission"].(map[string]any)
	if !ok {
		return invalidInfoResponse()
	}
	if _, ok := admission["writeEnabled"].(bool); !ok {
		return invalidInfoResponse()
	}
	for _, key := range []string{"operations", "operationAllowlist"} {
		if _, ok := admission[key].([]any); !ok {
			return invalidInfoResponse()
		}
	}
	capabilities, ok := result["capabilities"].(map[string]any)
	if !ok {
		return invalidInfoResponse()
	}
	for _, key := range []string{"writes", "preview", "apply"} {
		if value, ok := capabilities[key].(bool); !ok || !value {
			return invalidInfoResponse()
		}
	}
	return nil
}

func anyEnabled(capabilities map[string]any, keys ...string) bool {
	for _, key := range keys {
		if value, ok := capabilities[key].(bool); ok && value {
			return true
		}
	}
	return false
}

func sanitizeCapabilities(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidInfoResponse()
	}
	result := map[string]any{}
	for _, key := range []string{
		"writes", "preview", "apply", "bsl", "epf", "odata", "com",
	} {
		rawValue, present := object[key]
		if !present {
			continue
		}
		value, ok := rawValue.(bool)
		if !ok {
			return nil, invalidInfoResponse()
		}
		result[key] = value
	}
	for _, key := range []string{"bsl", "epf", "odata", "com"} {
		if enabled, ok := result[key].(bool); ok && enabled {
			return nil, invalidInfoResponse()
		}
	}
	return result, nil
}

func sanitizeAdmission(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidInfoResponse()
	}
	result := map[string]any{}
	if rawMode, present := object["mode"]; present {
		mode, ok := rawMode.(string)
		if !ok {
			return nil, invalidInfoResponse()
		}
		switch mode {
		case "scaffold_no_writes", "preview_only", "admin_writes", "bsp_full_rights", "extension_operator_role":
			result["mode"] = mode
		default:
			return nil, invalidInfoResponse()
		}
	}
	if err := copyExactString(result, object, "unknownOperations", "reject"); err != nil {
		return nil, err
	}
	for _, key := range []string{
		"writeEnabled", "previewRequired", "idempotencyRequired",
		"arbitraryBsl", "arbitraryEpf", "genericCrud", "odata", "com",
	} {
		rawValue, present := object[key]
		if !present {
			continue
		}
		value, ok := rawValue.(bool)
		if !ok {
			return nil, invalidInfoResponse()
		}
		if (key == "previewRequired" || key == "idempotencyRequired") && !value {
			return nil, invalidInfoResponse()
		}
		result[key] = value
	}
	for _, key := range []string{
		"arbitraryBsl", "arbitraryEpf", "genericCrud", "odata", "com",
	} {
		if enabled, ok := result[key].(bool); ok && enabled {
			return nil, invalidInfoResponse()
		}
	}

	var operations []any
	var allowlist []any
	var operationsPresent, allowlistPresent bool
	var err *LocalError
	operations, operationsPresent, err = sanitizeOperationKinds(object, "operations")
	if err != nil {
		return nil, err
	}
	allowlist, allowlistPresent, err = sanitizeOperationKinds(object, "operationAllowlist")
	if err != nil {
		return nil, err
	}
	if operationsPresent {
		result["operations"] = operations
	}
	if allowlistPresent {
		result["operationAllowlist"] = allowlist
	}
	if operationsPresent && allowlistPresent && !sameStrings(operations, allowlist) {
		return nil, invalidInfoResponse()
	}
	return result, nil
}

func sanitizeOperationKinds(
	object map[string]any,
	key string,
) ([]any, bool, *LocalError) {
	raw, present := object[key]
	if !present {
		return nil, false, nil
	}
	values, ok := raw.([]any)
	if !ok || len(values) > len(canonicalOperationOrder) {
		return nil, false, invalidInfoResponse()
	}
	result := make([]any, 0, len(values))
	seen := map[string]bool{}
	for _, entry := range values {
		kind, ok := entry.(string)
		if !ok || !knownOperationKind(kind) || seen[kind] {
			return nil, false, invalidInfoResponse()
		}
		seen[kind] = true
		result = append(result, kind)
	}
	return result, true, nil
}

func sameStringSet(left []any, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	seen := map[string]bool{}
	for _, entry := range left {
		kind, ok := entry.(string)
		if !ok || !knownOperationKind(kind) || seen[kind] {
			return false
		}
		seen[kind] = true
	}
	for _, kind := range right {
		if !seen[kind] {
			return false
		}
	}
	return true
}

func operationKindsFromDescriptors(operations []any) []string {
	kinds := make([]string, 0, len(operations))
	for _, raw := range operations {
		descriptor, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if kind, ok := descriptor["operationKind"].(string); ok {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func sameStrings(left, right []any) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sanitizeAuth(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidInfoResponse()
	}
	result := map[string]any{}
	if err := copyExactString(result, object, "mode", "platform_authenticated_user"); err != nil {
		return nil, err
	}
	if err := copyExactString(result, object, "requestedUserRole", "diagnostic_request_hint"); err != nil {
		return nil, err
	}
	for _, key := range []string{
		"requestedUserApplied", "requestedUserIsImpersonation",
	} {
		rawValue, present := object[key]
		if !present {
			continue
		}
		value, ok := rawValue.(bool)
		if !ok {
			return nil, invalidInfoResponse()
		}
		if value {
			return nil, invalidInfoResponse()
		}
		result[key] = false
	}
	return result, nil
}

func sanitizeLimits(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidInfoResponse()
	}
	result := map[string]any{}
	if err := copyExactString(result, object, "scope", "per_request_response_shape"); err != nil {
		return nil, err
	}
	for _, fixed := range []struct {
		key   string
		value string
	}{
		{"previewTokenTtlSeconds", "300"},
		{"operationRetentionSeconds", "86400"},
	} {
		rawValue, present := object[fixed.key]
		if !present {
			continue
		}
		number, ok := rawValue.(json.Number)
		if !ok || number.String() != fixed.value {
			return nil, invalidInfoResponse()
		}
		result[fixed.key] = number
	}
	// These additive BSP labels were absent from historical info. Keep
	// that response valid and do not infer a limit or relay a foreign value.
	if jsonNumberEquals(object["applyLeaseSeconds"], "600") {
		result["applyLeaseSeconds"] = object["applyLeaseSeconds"]
	}
	if rawCaps, present := object["hardCaps"]; present {
		caps, ok := rawCaps.(map[string]any)
		if !ok {
			return nil, invalidInfoResponse()
		}
		cleanCaps := map[string]any{}
		for _, key := range []string{
			"maxRequestBytes", "maxResponseBytes", "maxParameters",
			"maxStringLength", "maxOperations", "maxOperationIdLength",
		} {
			if err := copyNumber(cleanCaps, caps, key); err != nil {
				return nil, err
			}
		}
		for key, value := range map[string]string{
			"maxTokenLength": strconv.Itoa(MaxPreviewTokenLength), "maxIdempotencyKeyLength": "128", "maxRegisterSetRecords": "100",
		} {
			if jsonNumberEquals(caps[key], value) {
				cleanCaps[key] = caps[key]
			}
		}
		result["hardCaps"] = cleanCaps
	}
	// Unknown limits and the service's free-text note are not relayed.
	if rawTimeout, present := object["executionTimeout"]; present {
		timeout, ok := rawTimeout.(map[string]any)
		if !ok {
			return nil, invalidInfoResponse()
		}
		cleanTimeout := map[string]any{}
		for _, key := range []string{
			"supported", "timeoutCancelsServerExecution",
		} {
			rawValue, present := timeout[key]
			if !present {
				continue
			}
			value, ok := rawValue.(bool)
			if !ok {
				return nil, invalidInfoResponse()
			}
			cleanTimeout[key] = value
		}
		result["executionTimeout"] = cleanTimeout
	}
	return result, nil
}

func sanitizeEndpoints(raw any) ([]any, infoForm, *LocalError) {
	values, ok := raw.([]any)
	if !ok || len(values) == 0 {
		return nil, infoFormUnknown, invalidInfoResponse()
	}
	seen := map[string]bool{}
	for _, rawEndpoint := range values {
		endpoint, ok := rawEndpoint.(map[string]any)
		if !ok {
			return nil, infoFormUnknown, invalidInfoResponse()
		}
		method, _ := endpoint["method"].(string)
		path, _ := endpoint["path"].(string)
		key := method + " " + path
		if _, known := infoEndpoints[key]; !known || seen[key] {
			return nil, infoFormUnknown, invalidInfoResponse()
		}
		seen[key] = true
	}
	for _, candidate := range infoEndpointForms {
		if len(values) != len(candidate.order) {
			continue
		}
		matches := true
		for _, key := range candidate.order {
			if !seen[key] {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		result := make([]any, 0, len(candidate.order))
		for _, key := range candidate.order {
			spec := infoEndpoints[key]
			result = append(result, map[string]any{
				"method":  spec.method,
				"path":    spec.path,
				"purpose": spec.purpose,
			})
		}
		return result, candidate.form, nil
	}
	return nil, infoFormUnknown, invalidInfoResponse()
}

func sanitizeOperations(raw any) ([]any, *LocalError) {
	values, ok := raw.([]any)
	if !ok || len(values) > len(canonicalOperationOrder) {
		return nil, invalidInfoResponse()
	}
	byKind := map[string]map[string]any{}
	for _, rawDescriptor := range values {
		descriptor, ok := rawDescriptor.(map[string]any)
		if !ok {
			return nil, invalidInfoResponse()
		}
		kind, ok := descriptor["operationKind"].(string)
		if !ok || !knownOperationKind(kind) {
			return nil, invalidInfoResponse()
		}
		if _, duplicate := byKind[kind]; duplicate {
			return nil, invalidInfoResponse()
		}
		if !jsonNumberEquals(descriptor["descriptorVersion"], "1") {
			return nil, invalidInfoResponse()
		}
		targets, ok := descriptor["targets"].([]any)
		expectedTargets := operationTargets(kind)
		if !ok || len(targets) != len(expectedTargets) {
			return nil, invalidInfoResponse()
		}
		for index, target := range expectedTargets {
			if targets[index] != target {
				return nil, invalidInfoResponse()
			}
		}
		if mode, ok := descriptor["mode"].(string); !ok || mode != "ordinary" {
			return nil, invalidInfoResponse()
		}
		if previewRequired, ok := descriptor["previewRequired"].(bool); !ok || !previewRequired {
			return nil, invalidInfoResponse()
		}
		cleanTargets := make([]any, 0, len(expectedTargets))
		for _, target := range expectedTargets {
			cleanTargets = append(cleanTargets, target)
		}
		byKind[kind] = map[string]any{
			"operationKind":     kind,
			"descriptorVersion": json.Number("1"),
			"targets":           cleanTargets,
			"mode":              "ordinary",
			"previewRequired":   true,
		}
	}
	result := make([]any, 0, len(byKind))
	for _, kind := range canonicalOperationOrder {
		if descriptor, present := byKind[kind]; present {
			result = append(result, descriptor)
		}
	}
	return result, nil
}

func operationTargets(kind string) []string {
	switch kind {
	case OperationConstantSet:
		return []string{TargetConstantHeader}
	case OperationObjectCreate:
		return []string{TargetCatalogFamilyMarker, TargetChartFamilyMarker}
	default:
		return []string{TargetCatalogValues}
	}
}

func invalidInfoResponse() *LocalError {
	return &LocalError{
		ErrorKind: "invalid_response",
		Message:   "AIDataWrite returned an unexpected response shape.",
	}
}

func copyCheckedString(
	dst, src map[string]any,
	key string,
	max int,
	check func(string) bool,
) *LocalError {
	raw, ok := src[key]
	if !ok {
		return nil
	}
	text, ok := raw.(string)
	if !ok || len(text) > max || !check(text) {
		return invalidInfoResponse()
	}
	dst[key] = text
	return nil
}

func copyExactString(dst, src map[string]any, key string, expected string) *LocalError {
	return copyCheckedString(
		dst,
		src,
		key,
		len(expected),
		func(text string) bool { return text == expected },
	)
}

func copyNumber(dst, src map[string]any, key string) *LocalError {
	raw, ok := src[key]
	if !ok {
		return nil
	}
	number, ok := raw.(json.Number)
	if !ok {
		return invalidInfoResponse()
	}
	if key == "specVersion" && number.String() != "1" {
		return invalidInfoResponse()
	}
	dst[key] = number
	return nil
}

func isVersion(text string) bool {
	if text == "" || len(text) > 64 || strings.Count(text, ".") < 1 {
		return false
	}
	if text[0] < '0' || text[0] > '9' {
		return false
	}
	for _, character := range text {
		switch {
		case character >= '0' && character <= '9':
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character == '.', character == '-':
		default:
			return false
		}
	}
	return true
}

func isUTC(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
		case r == '-', r == ':', r == ' ', r == 'T':
		default:
			return false
		}
	}
	return true
}

func isPlatformVersion(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

func sanitizeTimings(raw any) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidInfoResponse()
	}
	result := map[string]any{}
	if err := copyNumber(result, object, "totalMs"); err != nil {
		return nil, err
	}
	return result, nil
}
