package aidatawrite

import (
	"encoding/json"
	"strings"
	"time"
)

// operationMeta is the small, typed part of a validated operation envelope that
// the MCP error mapping needs.
type operationMeta struct {
	Status      string
	ErrorCode   string
	OperationID string
}

type operationShape struct {
	final    bool
	mutation string
}

var operationShapes = map[string]operationShape{
	"previewed":   {final: false, mutation: "none"},
	"in_progress": {final: false, mutation: "unknown"},
	"applied":     {final: true, mutation: "committed"},
	"failed":      {final: true, mutation: "none"},
	"expired":     {final: true, mutation: "none"},
	"unknown":     {final: true, mutation: "unknown"},
}

var errorEnvelopeCodes = map[string]bool{
	"invalid_request":         true,
	"invalid_parameter":       true,
	"unauthenticated":         true,
	"write_disabled":          true,
	"operation_not_allowed":   true,
	"user_not_admitted":       true,
	"target_not_found":        true,
	"unknown_operation":       true,
	"conflict":                true,
	"preview_expired":         true,
	"preview_mismatch":        true,
	"idempotency_conflict":    true,
	"request_too_large":       true,
	"response_limit_exceeded": true,
	"apply_failed":            true,
	"outcome_unknown":         true,
	"internal_error":          true,
}

// parseErrorEnvelope accepts only the contract-shaped refusal of §6.3. Anything
// else, including HTML, proxy text and an unknown code, is not a structured
// rejection.
func parseErrorEnvelope(object map[string]any) (string, string, bool) {
	if object == nil {
		return "", "", false
	}
	success, ok := object["success"].(bool)
	if !ok || success {
		return "", "", false
	}
	if !jsonNumberEquals(object["schemaVersion"], "1") {
		return "", "", false
	}
	code, ok := object["code"].(string)
	if !ok || !errorEnvelopeCodes[code] {
		return "", "", false
	}
	if _, ok := object["message"].(string); !ok {
		return "", "", false
	}
	rawDetails, detailsPresent := object["details"]
	if !detailsPresent {
		return "", "", false
	}
	if _, ok := rawDetails.(map[string]any); !ok {
		return "", "", false
	}
	// The refusal envelope never carries operation status fields. If they are
	// present, the body is not a trustworthy structured refusal.
	for _, key := range []string{"status", "final", "mutation"} {
		if _, present := object[key]; present {
			return "", "", false
		}
	}
	operationID := ""
	if rawOperationID, present := object["operationId"]; present {
		value, ok := rawOperationID.(string)
		if !ok || !isUUID(value) {
			return "", "", false
		}
		operationID = strings.ToLower(value)
	}
	rawCorrelation, correlationPresent := object["correlationId"]
	if !correlationPresent {
		return "", "", false
	}
	if value, ok := rawCorrelation.(string); !ok || !isCorrelationID(value) {
		return "", "", false
	}
	return code, operationID, true
}

func sanitizePreviewEnvelope(object map[string]any) (any, *LocalError) {
	if success, ok := object["success"].(bool); !ok || !success {
		return nil, invalidEnvelope()
	}
	if !jsonNumberEquals(object["schemaVersion"], "1") {
		return nil, invalidEnvelope()
	}
	operationID, ok := stringField(object, "operationId")
	if !ok || !isUUID(operationID) {
		return nil, invalidEnvelope()
	}
	operationKind, ok := stringField(object, "operationKind")
	if !ok {
		return nil, invalidEnvelope()
	}
	version, valid := operationDescriptor(operationKind, object["descriptorVersion"])
	if !valid {
		return nil, invalidEnvelope()
	}
	if status, ok := stringField(object, "status"); !ok || status != "previewed" {
		return nil, invalidEnvelope()
	}
	previewToken, ok := stringField(object, "previewToken")
	if !ok || !validPreviewToken(previewToken) {
		return nil, invalidEnvelope()
	}
	expiresAt, ok := stringField(object, "expiresAt")
	if !ok || !isUTCStamp(expiresAt) {
		return nil, invalidEnvelope()
	}
	correlationID, ok := stringField(object, "correlationId")
	if !ok || !isCorrelationID(correlationID) {
		return nil, invalidEnvelope()
	}

	plan, ok := objectField(object, "plan")
	if !ok {
		return nil, invalidEnvelope()
	}
	sanitizedPlan, localError := sanitizePlan(operationKind, version, plan)
	if localError != nil {
		return nil, localError
	}

	preview := map[string]any{
		"success":           true,
		"schemaVersion":     json.Number("1"),
		"operationId":       strings.ToLower(operationID),
		"operationKind":     operationKind,
		"descriptorVersion": object["descriptorVersion"],
		"status":            "previewed",
		"previewToken":      previewToken,
		"expiresAt":         expiresAt,
		"correlationId":     correlationID,
		"plan":              sanitizedPlan,
	}
	if operationKind == OperationDocumentUpdate {
		// Derive the warning from the validated snapshot. Never forward upstream text.
		precondition, _ := objectField(sanitizedPlan, "precondition")
		flags, _ := objectField(precondition, "flags")
		if sanitizeExactBool(flags, "posted", true) {
			preview["warnings"] = []any{map[string]any{
				"code":    "document_movements_not_recalculated",
				"message": "Сервис не перепроводит документ и не гарантирует согласованность его движений после изменения.",
			}}
		}
	}
	return preview, nil
}

func knownOperationKind(kind string) bool {
	switch kind {
	case OperationConstantSet, OperationElementCreate, OperationElementUpdate,
		OperationElementMarkDeleted, OperationElementDelete, OperationObjectCreate:
		return true
	default:
		return false
	}
}

func exactKeys(object map[string]any, keys ...string) bool {
	if len(object) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, present := object[key]; !present {
			return false
		}
	}
	return true
}

func sanitizeReference(raw any, expectedType string) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok || !exactKeys(object, "type", "value") {
		return nil, invalidEnvelope()
	}
	refType, ok := stringField(object, "type")
	if !ok || refType != expectedType {
		return nil, invalidEnvelope()
	}
	value, ok := stringField(object, "value")
	if !ok || !isUUID(value) || value != strings.ToLower(value) {
		return nil, invalidEnvelope()
	}
	return map[string]any{"type": expectedType, "value": value}, nil
}

func sanitizeExactBool(object map[string]any, key string, expected bool) bool {
	value, ok := object[key].(bool)
	return ok && value == expected
}

func sanitizeOperationEnvelope(
	object map[string]any,
	expectedOperationID string,
	forApply bool,
) (map[string]any, *operationMeta, *LocalError) {
	if _, present := object["code"]; present {
		// code belongs to the refusal envelope, never to an operation
		// envelope (including in_progress).
		return nil, nil, invalidEnvelope()
	}
	successField, ok := object["success"].(bool)
	if !ok {
		return nil, nil, invalidEnvelope()
	}
	if !jsonNumberEquals(object["schemaVersion"], "1") {
		return nil, nil, invalidEnvelope()
	}
	operationID, ok := stringField(object, "operationId")
	if !ok || !isUUID(operationID) {
		return nil, nil, invalidEnvelope()
	}
	operationID = strings.ToLower(operationID)
	if expectedOperationID != "" && !strings.EqualFold(operationID, expectedOperationID) {
		return nil, nil, invalidEnvelope()
	}
	operationKind, ok := stringField(object, "operationKind")
	if !ok {
		return nil, nil, invalidEnvelope()
	}
	version, valid := operationDescriptor(operationKind, object["descriptorVersion"])
	if !valid {
		return nil, nil, invalidEnvelope()
	}
	status, ok := stringField(object, "status")
	if !ok {
		return nil, nil, invalidEnvelope()
	}
	shape, known := operationShapes[status]
	if !known {
		return nil, nil, invalidEnvelope()
	}
	if final, ok := object["final"].(bool); !ok || final != shape.final {
		return nil, nil, invalidEnvelope()
	}
	if mutation, ok := stringField(object, "mutation"); !ok || mutation != shape.mutation {
		return nil, nil, invalidEnvelope()
	}
	createdAt, ok := stringField(object, "createdAt")
	if !ok || !isUTCStamp(createdAt) {
		return nil, nil, invalidEnvelope()
	}
	updatedAt, ok := stringField(object, "updatedAt")
	if !ok || !isUTCStamp(updatedAt) {
		return nil, nil, invalidEnvelope()
	}
	previewExpiresAt, ok := stringField(object, "previewExpiresAt")
	if !ok || !isUTCStamp(previewExpiresAt) {
		return nil, nil, invalidEnvelope()
	}
	correlationID, ok := stringField(object, "correlationId")
	if !ok || !isCorrelationID(correlationID) {
		return nil, nil, invalidEnvelope()
	}

	if forApply {
		switch status {
		case "applied":
			if !successField {
				return nil, nil, invalidEnvelope()
			}
		case "failed", "in_progress", "unknown":
			if successField {
				return nil, nil, invalidEnvelope()
			}
		default:
			// A saved apply result can only be applied/failed/in_progress/
			// unknown; the other statuses belong to GET.
			return nil, nil, invalidEnvelope()
		}
	} else {
		// GET success describes reading a known operation and is true even
		// when the saved outcome is failed/unknown/expired.
		if !successField {
			return nil, nil, invalidEnvelope()
		}
		if _, present := object["deduplicated"]; present {
			return nil, nil, invalidEnvelope()
		}
	}

	var resultValue any
	expectedResultReference := ""
	if status == "applied" {
		rawResult, present := object["result"]
		if !present {
			return nil, nil, invalidEnvelope()
		}
		sanitized, localError := sanitizeResult(operationKind, version, rawResult)
		if localError != nil {
			return nil, nil, localError
		}
		resultValue = sanitized
		expectedResultReference = resultReferenceFor(operationKind, sanitized)
	} else {
		rawResult, present := object["result"]
		if !present || rawResult != nil {
			return nil, nil, invalidEnvelope()
		}
		resultValue = nil
	}

	var errorValue any
	switch status {
	case "applied", "previewed", "in_progress":
		rawError, present := object["error"]
		if !present || rawError != nil {
			return nil, nil, invalidEnvelope()
		}
		errorValue = nil
	default:
		rawError, present := object["error"]
		if !present {
			return nil, nil, invalidEnvelope()
		}
		sanitized, localError := sanitizeOperationError(rawError, operationKind, status)
		if localError != nil {
			return nil, nil, localError
		}
		errorValue = sanitized
	}

	rawAudit, present := object["audit"]
	if !present {
		return nil, nil, invalidEnvelope()
	}
	audit, localError := sanitizeAudit(rawAudit, operationKind, version, status, expectedResultReference)
	if localError != nil {
		return nil, nil, localError
	}
	if status == "failed" || status == "unknown" || status == "expired" {
		operationError, _ := errorValue.(map[string]any)
		errorCode, _ := operationError["code"].(string)
		auditErrorCode, _ := audit["errorCode"].(string)
		if errorCode != auditErrorCode {
			return nil, nil, invalidEnvelope()
		}
	}

	deduplicated := false
	if forApply {
		value, ok := object["deduplicated"].(bool)
		if !ok {
			return nil, nil, invalidEnvelope()
		}
		if status == "in_progress" && value {
			// in_progress is not a saved terminal outcome; its exact replay is
			// an operation_in_progress response, never deduplicated:true.
			return nil, nil, invalidEnvelope()
		}
		deduplicated = value
	}

	payload := map[string]any{
		"success":           successField,
		"schemaVersion":     json.Number("1"),
		"operationId":       operationID,
		"operationKind":     operationKind,
		"descriptorVersion": object["descriptorVersion"],
		"status":            status,
		"final":             shape.final,
		"mutation":          shape.mutation,
		"createdAt":         createdAt,
		"updatedAt":         updatedAt,
		"previewExpiresAt":  previewExpiresAt,
		"correlationId":     correlationID,
		"result":            resultValue,
		"error":             errorValue,
		"audit":             audit,
	}
	if forApply {
		payload["deduplicated"] = deduplicated
	}

	meta := &operationMeta{Status: status, OperationID: operationID}
	if errorObject, ok := errorValue.(map[string]any); ok {
		if code, ok := errorObject["code"].(string); ok {
			meta.ErrorCode = code
		}
	}
	return payload, meta, nil
}

func sanitizeOperationError(raw any, operationKind, status string) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidEnvelope()
	}
	code, ok := stringField(object, "code")
	if !ok {
		return nil, invalidEnvelope()
	}
	switch status {
	case "failed":
		if !validFailedCode(operationKind, code) {
			return nil, invalidEnvelope()
		}
	case "unknown":
		if code != "outcome_unknown" {
			return nil, invalidEnvelope()
		}
	case "expired":
		if code != "preview_expired" {
			return nil, invalidEnvelope()
		}
	default:
		return nil, invalidEnvelope()
	}
	if _, ok := object["message"].(string); !ok {
		return nil, invalidEnvelope()
	}
	return map[string]any{
		"code":    code,
		"message": messageForCode(code),
	}, nil
}

type auditExpectation struct {
	outcome         string
	errorCode       string
	accepted        bool
	applyReceipt    bool
	resultValueHash bool
}

var auditExpectations = map[string]auditExpectation{
	"previewed":   {outcome: "", errorCode: "", accepted: false, applyReceipt: false, resultValueHash: false},
	"in_progress": {outcome: "", errorCode: "", accepted: true, applyReceipt: true, resultValueHash: false},
	"applied":     {outcome: "applied", errorCode: "", accepted: true, applyReceipt: true, resultValueHash: true},
	"failed":      {outcome: "failed", errorCode: "", accepted: true, applyReceipt: true, resultValueHash: false},
	"expired":     {outcome: "expired", errorCode: "preview_expired", accepted: false, applyReceipt: false, resultValueHash: false},
	"unknown":     {outcome: "unknown", errorCode: "outcome_unknown", accepted: true, applyReceipt: true, resultValueHash: false},
}

func sanitizeAudit(raw any, operationKind string, version int, status, expectedResultReference string) (map[string]any, *LocalError) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, invalidEnvelope()
	}
	expectation, known := auditExpectations[status]
	if !known {
		return nil, invalidEnvelope()
	}
	actor, ok := stringField(object, "actor")
	if !ok || !isUUID(actor) || strings.EqualFold(actor, "00000000-0000-0000-0000-000000000000") {
		// bsl-author confirmed the stable platform-user UUID, not a username.
		// The zero UUID means "no user" and is not a stable actor identity.
		return nil, invalidEnvelope()
	}
	actor = strings.ToLower(actor)
	previewedAt, ok := stringField(object, "previewedAt")
	if !ok || !isUTCStamp(previewedAt) {
		return nil, invalidEnvelope()
	}

	rawAcceptedAt, acceptedPresent := object["acceptedAt"]
	if !acceptedPresent {
		return nil, invalidEnvelope()
	}
	var acceptedAt any
	if expectation.accepted {
		value, ok := rawAcceptedAt.(string)
		if !ok || !isUTCStamp(value) {
			return nil, invalidEnvelope()
		}
		acceptedAt = value
	} else if rawAcceptedAt != nil {
		return nil, invalidEnvelope()
	}

	auditKind, ok := stringField(object, "operationKind")
	if !ok || auditKind != operationKind {
		return nil, invalidEnvelope()
	}
	if v, valid := operationDescriptor(operationKind, object["descriptorVersion"]); !valid || v != version {
		return nil, invalidEnvelope()
	}
	requestHash, ok := stringField(object, "requestHash")
	if !ok || !isSHA256Hash(requestHash) {
		return nil, invalidEnvelope()
	}

	rawApplyRequestHash, applyHashPresent := object["applyRequestHash"]
	if !applyHashPresent {
		return nil, invalidEnvelope()
	}
	var applyRequestHash any
	if expectation.applyReceipt {
		value, ok := rawApplyRequestHash.(string)
		if !ok || !isSHA256Hash(value) {
			return nil, invalidEnvelope()
		}
		applyRequestHash = value
	} else if rawApplyRequestHash != nil {
		return nil, invalidEnvelope()
	}

	previewCorrelationID, ok := stringField(object, "previewCorrelationId")
	if !ok || !isCorrelationID(previewCorrelationID) {
		return nil, invalidEnvelope()
	}

	rawApplyCorrelationID, applyCorrelationPresent := object["applyCorrelationId"]
	if !applyCorrelationPresent {
		return nil, invalidEnvelope()
	}
	var applyCorrelationID any
	if expectation.applyReceipt {
		value, ok := rawApplyCorrelationID.(string)
		if !ok || !isCorrelationID(value) {
			return nil, invalidEnvelope()
		}
		applyCorrelationID = value
	} else if rawApplyCorrelationID != nil {
		return nil, invalidEnvelope()
	}

	outcome, ok := optionalNullableString(object, "outcome")
	if !ok || outcome != expectation.outcome {
		return nil, invalidEnvelope()
	}
	errorCode, ok := optionalNullableString(object, "errorCode")
	if !ok {
		return nil, invalidEnvelope()
	}
	if status == "failed" {
		if !validFailedCode(operationKind, errorCode) {
			return nil, invalidEnvelope()
		}
	} else if errorCode != expectation.errorCode {
		return nil, invalidEnvelope()
	}

	rawResultReference, resultReferencePresent := object["resultReference"]
	if !resultReferencePresent {
		return nil, invalidEnvelope()
	}
	var resultReference any
	if expectedResultReference != "" {
		value, ok := rawResultReference.(string)
		if !ok || value != expectedResultReference {
			return nil, invalidEnvelope()
		}
		resultReference = value
	} else if rawResultReference != nil {
		return nil, invalidEnvelope()
	}

	rawResultValueHash, valueHashPresent := object["resultValueHash"]
	if !valueHashPresent {
		return nil, invalidEnvelope()
	}
	var resultValueHash any
	if expectation.resultValueHash {
		value, ok := rawResultValueHash.(string)
		if !ok || !isSHA256Hash(value) {
			return nil, invalidEnvelope()
		}
		resultValueHash = value
	} else if rawResultValueHash != nil {
		return nil, invalidEnvelope()
	}

	return map[string]any{
		"actor":                actor,
		"previewedAt":          previewedAt,
		"acceptedAt":           acceptedAt,
		"operationKind":        operationKind,
		"descriptorVersion":    object["descriptorVersion"],
		"requestHash":          requestHash,
		"applyRequestHash":     applyRequestHash,
		"previewCorrelationId": previewCorrelationID,
		"applyCorrelationId":   applyCorrelationID,
		"outcome":              nullableString(outcome),
		"errorCode":            nullableString(errorCode),
		"resultReference":      resultReference,
		"resultValueHash":      resultValueHash,
	}, nil
}

func invalidEnvelope() *LocalError {
	return &LocalError{
		ErrorKind: "invalid_response",
		Message:   "AIDataWrite returned an unexpected response shape.",
	}
}

func objectField(object map[string]any, key string) (map[string]any, bool) {
	raw, present := object[key]
	if !present {
		return nil, false
	}
	value, ok := raw.(map[string]any)
	return value, ok
}

func stringField(object map[string]any, key string) (string, bool) {
	raw, present := object[key]
	if !present {
		return "", false
	}
	value, ok := raw.(string)
	return value, ok
}

func jsonNumberEquals(raw any, expected string) bool {
	number, ok := raw.(json.Number)
	return ok && number.String() == expected
}

func optionalNullableString(object map[string]any, key string) (string, bool) {
	raw, present := object[key]
	if !present {
		return "", false
	}
	if raw == nil {
		return "", true
	}
	value, ok := raw.(string)
	if !ok || value == "" {
		// Nullable enums use explicit null for "absent"; an empty string is
		// not an alias for null and could otherwise weaken the audit check.
		return "", false
	}
	return value, true
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func isUTCStamp(value string) bool {
	if len(value) != 20 || value[19] != 'Z' {
		return false
	}
	_, err := time.Parse("2006-01-02T15:04:05", value[:19])
	return err == nil
}

func isSHA256Hash(value string) bool {
	if len(value) != len("sha256:")+64 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	for index := len("sha256:"); index < len(value); index++ {
		character := value[index]
		if !(character >= '0' && character <= '9') &&
			!(character >= 'a' && character <= 'f') {
			return false
		}
	}
	return true
}

func isCorrelationID(value string) bool {
	return validBoundedToken(value, maxKeyLength)
}

// The original info.operations list remains legacy-only; the lifecycle has its
// own admitted kind/version combinations.
func operationDescriptor(kind string, raw any) (int, bool) {
	if jsonNumberEquals(raw, "1") && (knownOperationKind(kind) || catalogGroupKind(kind) || catalogRowKind(kind) || IsOrdinaryOperation(kind) || objectLifecycleKind(kind)) {
		return 1, true
	}
	if jsonNumberEquals(raw, "2") && catalogLifecycleKind(kind) {
		return 2, true
	}
	return 0, false
}
func validFailedCode(kind, code string) bool {
	// Metadata-create documents terminal admission failures. Its receipt
	// shares the legacy object.create kind/version and carries no mode or format;
	// do not invent that discriminator or require prior preview in this process.
	return code == "conflict" || code == "apply_failed" ||
		((kind == OperationObjectCreate || IsOrdinaryOperation(kind) || objectLifecycleKind(kind)) && (code == "user_not_admitted" || code == "operation_not_allowed"))
}
