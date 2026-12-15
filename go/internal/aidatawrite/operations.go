package aidatawrite

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// PreviewPath posts one preview request.
	PreviewPath = "/v1/operations/preview/"
	// ApplyPath posts one apply request.
	ApplyPath = "/v1/operations/apply/"
	// OperationPathPrefix is the fixed prefix of the status route.
	OperationPathPrefix = "/v1/operations/"

	// OperationConstantSet writes an existing constant.
	OperationConstantSet = "constant.set"
	// OperationElementCreate creates one catalog element.
	OperationElementCreate = "catalog.element.create"
	// OperationElementUpdate changes fields of one catalog element.
	OperationElementUpdate = "catalog.element.update"
	// OperationElementMarkDeleted marks one catalog element for deletion.
	OperationElementMarkDeleted = "catalog.element.mark_deleted"
	// OperationElementDelete deletes one exact catalog element. A deletion
	// mark is optional; the platform delete is the only integrity decision.
	OperationElementDelete = "catalog.element.delete"
	// TargetConstantHeader is the original MCP string-form target.
	TargetConstantHeader = "Константа.ЗаголовокСистемы"
	// TargetCatalogValues is the only admitted catalog target.
	TargetCatalogValues = "Справочник.ЗначенияСвойствОбъектов"
	// TargetCatalogRefType is the exact reference type of that catalog.
	TargetCatalogRefType = "СправочникСсылка.ЗначенияСвойствОбъектов"
	// OwnerCatalogRefType is the exact owner reference type.
	OwnerCatalogRefType = "ПланВидовХарактеристикСсылка.ДополнительныеРеквизитыИСведения"
	// OwnerCatalogName is the exact owner metadata name.
	OwnerCatalogName = "ПланВидовХарактеристик.ДополнительныеРеквизитыИСведения"

	// MaxPreviewTokenLength is the character limit shared by preview, apply and the MCP schema.
	MaxPreviewTokenLength = 256

	maxRequestBytes = 262144
	maxValueLength  = 65536
	maxKeyLength    = 128
)

var canonicalOperationOrder = []string{
	OperationConstantSet,
	OperationElementCreate,
	OperationElementUpdate,
	OperationElementMarkDeleted,
	OperationElementDelete,
	OperationObjectCreate,
}

// Reference is one exact typed reference, not a presentation.
type Reference struct {
	Type  string
	Value string
}

// ElementFields carries only the fields admitted for an element operation.
// Nil means "not provided"; update/mark never clear a field.
type ElementFields struct {
	Name   *string
	Weight *json.Number
	Owner  *Reference
	Parent *Reference
}

// PreviewRequest is the preview input for one of the supported
// operation kinds. Only the members relevant to OperationKind may be set.
type PreviewRequest struct {
	OperationKind string
	// DescriptorVersion is zero (omitted) for v1, or explicitly 2.
	DescriptorVersion int
	Target            string
	Value             string
	ExpectedValue     *string
	// TypedConstant is the alternative to Value/ExpectedValue for constant.set.
	TypedConstant  *TypedConstantInput
	Reference      *Reference
	Fields         *ElementFields
	ObjectKind     string
	ObjectFields   *ObjectFields
	Catalog        *CatalogInput
	MetadataCreate *MetadataCreateInput
	Ordinary       *OrdinaryInput
	// SpecializedFields carries the original fields for a specialized object.* operation.
	SpecializedFields json.RawMessage
	CorrelationID     string
}

// ApplyRequest is the validated apply input. It never carries operationKind or
// parameters: the server uses the immutable saved preview plan.
type ApplyRequest struct {
	OperationID    string
	PreviewToken   string
	IdempotencyKey string
	CorrelationID  string
}

type applyRequestBody struct {
	SchemaVersion  int    `json:"schemaVersion"`
	OperationID    string `json:"operationId"`
	PreviewToken   string `json:"previewToken"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// Measure the exact JSON body before entering the HTTP path. A local size
// rejection must never be classified as an unconfirmed apply.
func encodeOperationRequest(value any) ([]byte, *LocalError) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, requestEncodingError()
	}
	// Encode appends a newline that is not part of the compact request.
	body := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	if len(body) > maxRequestBytes {
		return nil, invalidArgument("The JSON request body exceeds " + strconv.Itoa(maxRequestBytes) + " bytes.")
	}
	return body, nil
}

// Preview asks AIDataWrite for a new immutable plan. It never mutates data and
// never retries.
func (c *Client) Preview(ctx context.Context, request PreviewRequest) (any, *LocalError) {
	parameters, localError := previewParametersFor(request)
	if localError != nil {
		return nil, localError
	}
	if request.CorrelationID != "" && !validCorrelationID(request.CorrelationID) {
		return nil, invalidArgument("correlationId must be 1..128 characters of [A-Za-z0-9._:-].")
	}

	// Use decoded parameters throughout. A nested json.RawMessage would keep
	// the MCP client's escaping even when the HTTP encoder disables it.
	wire := map[string]any{
		"schemaVersion": 1,
		"operationKind": request.OperationKind,
		"parameters":    parameters,
	}
	if request.DescriptorVersion != 0 {
		wire["descriptorVersion"] = request.DescriptorVersion
	}
	body, localError := encodeOperationRequest(wire)
	if localError != nil {
		return nil, localError
	}

	response, localError := c.do(ctx, http.MethodPost, PreviewPath, body, request.CorrelationID)
	if localError != nil {
		return nil, readFailure(localError)
	}
	return classifyPreview(response, request)
}

func previewParametersFor(request PreviewRequest) (map[string]any, *LocalError) {
	if request.DescriptorVersion != 0 && (request.DescriptorVersion != 2 || !catalogLifecycleKind(request.OperationKind)) {
		return nil, invalidArgument("Only catalog update, mark_deleted and delete support explicit descriptorVersion 2.")
	}
	if IsSpecializedObjectOperation(request.OperationKind, request.Target) || request.SpecializedFields != nil || objectLifecycleKind(request.OperationKind) {
		return specializedObjectParameters(request)
	}
	if request.Ordinary != nil || IsOrdinaryOperation(request.OperationKind) {
		return ordinaryParameters(request)
	}
	if request.Catalog != nil || request.DescriptorVersion != 0 || catalogRowKind(request.OperationKind) || catalogGroupKind(request.OperationKind) {
		return catalogParameters(request)
	}
	if request.MetadataCreate != nil {
		return metadataCreateParameters(request)
	}
	if request.TypedConstant != nil && request.OperationKind != OperationConstantSet {
		return nil, invalidArgument("Typed constant values belong only to constant.set.")
	}
	if request.OperationKind != OperationObjectCreate &&
		(request.ObjectKind != "" || request.ObjectFields != nil) {
		return nil, invalidArgument("objectKind and object fields belong only to object.create.")
	}
	switch request.OperationKind {
	case OperationConstantSet:
		if request.Reference != nil || request.Fields != nil {
			return nil, invalidArgument("constant.set does not accept reference or fields.")
		}
		if request.TypedConstant != nil {
			return typedConstantParameters(request)
		}
		if !ValidTypedConstantTarget(request.Target) {
			return nil, invalidArgument("constant.set requires an exact Константа.<Имя> target.")
		}
		if !validConstantValue(request.Value) {
			return nil, invalidArgument("The constant value is not a valid string within the limit.")
		}
		if request.ExpectedValue != nil && !validConstantValue(*request.ExpectedValue) {
			return nil, invalidArgument("The expected constant value is not a valid string within the limit.")
		}
		parameters := map[string]any{
			"target": request.Target,
			"value":  request.Value,
		}
		if request.ExpectedValue != nil {
			parameters["expectedValue"] = *request.ExpectedValue
		}
		return parameters, nil
	case OperationElementCreate:
		if request.Target != TargetCatalogValues {
			return nil, invalidArgument("The only available catalog target is Справочник.ЗначенияСвойствОбъектов.")
		}
		if request.Reference != nil || request.ExpectedValue != nil || request.Value != "" {
			return nil, invalidArgument("catalog.element.create accepts only fields.")
		}
		fields, localError := elementFieldsForCreate(request.Fields)
		if localError != nil {
			return nil, localError
		}
		return map[string]any{"target": request.Target, "fields": fields}, nil
	case OperationElementUpdate:
		if !ValidCatalogTarget(request.Target) {
			return nil, invalidArgument("Expected exact catalog target.")
		}
		if request.ExpectedValue != nil || request.Value != "" {
			return nil, invalidArgument("catalog.element.update accepts only reference and fields.")
		}
		reference, localError := elementReference(request.Reference, catalogRefType(request.Target))
		if localError != nil {
			return nil, localError
		}
		fields, localError := elementFieldsForUpdate(request.Fields)
		if localError != nil {
			return nil, localError
		}
		return map[string]any{
			"target":    request.Target,
			"reference": reference,
			"fields":    fields,
		}, nil
	case OperationElementMarkDeleted, OperationElementDelete:
		if request.Target != TargetCatalogValues {
			return nil, invalidArgument("The only available catalog target is Справочник.ЗначенияСвойствОбъектов.")
		}
		if request.ExpectedValue != nil || request.Value != "" || request.Fields != nil {
			return nil, invalidArgument("This operation accepts only reference.")
		}
		reference, localError := elementReference(request.Reference, TargetCatalogRefType)
		if localError != nil {
			return nil, localError
		}
		return map[string]any{"target": request.Target, "reference": reference}, nil
	case OperationObjectCreate:
		return objectCreateParametersFor(request)
	default:
		return nil, invalidArgument("The operation kind is not supported by this MCP client.")
	}
}

func elementReference(reference *Reference, expectedType string) (map[string]any, *LocalError) {
	if reference == nil {
		return nil, invalidArgument("reference is required.")
	}
	if reference.Type != expectedType {
		return nil, invalidArgument("reference.type must be the exact target reference type.")
	}
	if !isCanonicalUUID(reference.Value) {
		return nil, invalidArgument("reference.value must be a canonical UUID.")
	}
	return map[string]any{
		"type":  expectedType,
		"value": strings.ToLower(reference.Value),
	}, nil
}

func elementFieldsForCreate(fields *ElementFields) (map[string]any, *LocalError) {
	if fields == nil {
		return nil, invalidArgument("fields is required.")
	}
	if fields.Name == nil || !validElementName(*fields.Name) {
		return nil, invalidArgument("fields.Наименование must contain 1..100 characters.")
	}
	if fields.Weight != nil {
		if !validWeight(fields.Weight.String()) {
			return nil, invalidArgument("fields.Вес must fit Number(10,2) with at most two decimal places.")
		}
	}
	owner, localError := elementReference(fields.Owner, OwnerCatalogRefType)
	if localError != nil {
		return nil, invalidArgument("fields.Владелец must be an exact owner reference.")
	}
	parent, localError := elementReference(fields.Parent, TargetCatalogRefType)
	if localError != nil {
		return nil, invalidArgument("fields.Родитель must be an exact catalog reference.")
	}
	result := map[string]any{
		"Наименование": *fields.Name,
		"Владелец":     owner,
		"Родитель":     parent,
	}
	if fields.Weight != nil {
		result["Вес"] = *fields.Weight
	}
	return result, nil
}

func elementFieldsForUpdate(fields *ElementFields) (map[string]any, *LocalError) {
	if fields == nil {
		return nil, invalidArgument("fields is required.")
	}
	result := map[string]any{}
	if fields.Name != nil {
		if !validElementName(*fields.Name) {
			return nil, invalidArgument("fields.Наименование must contain 1..100 characters.")
		}
		result["Наименование"] = *fields.Name
	}
	if fields.Weight != nil {
		if !validWeight(fields.Weight.String()) {
			return nil, invalidArgument("fields.Вес must fit Number(10,2) with at most two decimal places.")
		}
		result["Вес"] = *fields.Weight
	}
	if fields.Owner != nil || fields.Parent != nil {
		return nil, invalidArgument("catalog.element.update does not accept owner or parent.")
	}
	if len(result) == 0 {
		return nil, invalidArgument("fields must contain at least Наименование or Вес.")
	}
	return result, nil
}

// Apply applies one saved preview exactly once. The caller is responsible for
// the local ENABLE_APPLY guard; this method never retries and never turns an
// unconfirmed response into a rejection or a success.
func (c *Client) Apply(ctx context.Context, request ApplyRequest) (any, *LocalError) {
	operationID, ok := normalizeOperationID(request.OperationID)
	if !ok {
		return nil, invalidArgument("operationId must be a canonical UUID.")
	}
	if !validPreviewToken(request.PreviewToken) {
		return nil, invalidArgument("previewToken must contain 1.." + strconv.Itoa(MaxPreviewTokenLength) + " characters without whitespace or control characters.")
	}
	if !validIdempotencyKey(request.IdempotencyKey) {
		return nil, invalidArgument("idempotencyKey must be 1..128 characters of [A-Za-z0-9._:-].")
	}
	if request.CorrelationID != "" && !validCorrelationID(request.CorrelationID) {
		return nil, invalidArgument("correlationId must be 1..128 characters of [A-Za-z0-9._:-].")
	}

	body, localError := encodeOperationRequest(applyRequestBody{
		SchemaVersion:  1,
		OperationID:    operationID,
		PreviewToken:   request.PreviewToken,
		IdempotencyKey: request.IdempotencyKey,
	})
	if localError != nil {
		return nil, localError
	}

	response, localError := c.do(ctx, http.MethodPost, ApplyPath, body, request.CorrelationID)
	if localError != nil {
		// A request that was possibly sent and whose response was not
		// confirmed must never look like a rejection or a rollback.
		return nil, applyUnconfirmed(operationID, localError.HTTPStatus)
	}
	return classifyApply(response, operationID)
}

// OperationStatus reads the saved status/result/audit receipt. It never reads
// the current target state and it is safe to repeat.
func (c *Client) OperationStatus(
	ctx context.Context,
	operationID, correlationID string,
) (any, *LocalError) {
	normalized, ok := normalizeOperationID(operationID)
	if !ok {
		return nil, invalidArgument("operationId must be a canonical UUID.")
	}
	if correlationID != "" && !validCorrelationID(correlationID) {
		return nil, invalidArgument("correlationId must be 1..128 characters of [A-Za-z0-9._:-].")
	}
	path := OperationPathPrefix + normalized + "/"
	response, localError := c.do(ctx, http.MethodGet, path, nil, correlationID)
	if localError != nil {
		return nil, readFailure(localError)
	}
	return classifyOperationStatus(response, normalized)
}

func classifyPreview(response *rawResponse, request PreviewRequest) (any, *LocalError) {
	if response.status == http.StatusOK {
		object, ok := decodeJSONObject(response.body)
		if !ok {
			return nil, invalidResponseStatus(response.status)
		}
		payload, localError := sanitizePreviewEnvelope(object)
		if localError != nil {
			return nil, invalidResponseStatus(response.status)
		}
		if !previewMatchesRequest(payload, request) {
			// Do not expose a token for a plan that differs from the request.
			return nil, invalidResponseStatus(response.status)
		}
		return payload, nil
	}
	return nil, classifyScopedRefusal(response, routePreview, "", accountingKind(request.OperationKind))
}

func previewMatchesRequest(payload any, request PreviewRequest) bool {
	object, ok := payload.(map[string]any)
	if !ok || object["operationKind"] != request.OperationKind {
		return false
	}
	version := "1"
	if request.DescriptorVersion == 2 {
		version = "2"
	}
	if !jsonNumberEquals(object["descriptorVersion"], version) {
		return false
	}
	plan, ok := object["plan"].(map[string]any)
	if !ok || plan["target"] != request.Target {
		return false
	}
	if request.OperationKind == OperationDocumentPost {
		return (request.CorrelationID == "" || object["correlationId"] == request.CorrelationID) &&
			referencesMatch(plan["reference"], request.Reference)
	}
	changes, ok := plan["changes"].(map[string]any)
	if !ok {
		return false
	}
	if IsSpecializedObjectOperation(request.OperationKind, request.Target) {
		return (request.CorrelationID == "" || object["correlationId"] == request.CorrelationID) && specializedObjectPlanMatches(plan, request)
	}
	if request.Catalog != nil {
		return catalogPlanMatches(plan, request)
	}
	if request.MetadataCreate != nil {
		return metadataCreatePlanMatches(plan, request)
	}
	if request.Ordinary != nil {
		if IsMovementOperation(request.OperationKind) {
			return movementPlanMatches(plan, request)
		}
		if documentOperation(request.OperationKind) != "" {
			return documentPlanMatches(plan, request)
		}
		return informationPlanMatches(plan, request)
	}
	if _, present := plan["format"]; present {
		return false
	}
	switch request.OperationKind {
	case OperationConstantSet:
		if request.TypedConstant != nil {
			return (request.CorrelationID == "" || object["correlationId"] == request.CorrelationID) &&
				typedConstantPlanMatches(plan, request.TypedConstant)
		}
		_, typed := plan["valueEncoding"]
		return !typed && changes["value"] == request.Value &&
			(request.ExpectedValue == nil ||
				plan["precondition"].(map[string]any)["expectedValue"] == *request.ExpectedValue)
	case OperationElementCreate:
		if request.Fields == nil {
			return false
		}
		if !sameElementFields(changes, request.Fields) {
			return false
		}
		precondition, ok := plan["precondition"].(map[string]any)
		if !ok {
			return false
		}
		return referencesMatch(precondition["owner"], request.Fields.Owner) &&
			referencesMatch(precondition["parent"], request.Fields.Parent) &&
			precondition["parentIsFolder"] == true &&
			precondition["parentOwnerMatches"] == true &&
			precondition["parentDeletionMark"] == false
	case OperationElementUpdate:
		if !sameElementFields(changes, request.Fields) {
			return false
		}
		precondition, ok := plan["precondition"].(map[string]any)
		return ok && referencesMatch(precondition["reference"], request.Reference)
	case OperationElementMarkDeleted, OperationElementDelete:
		precondition, ok := plan["precondition"].(map[string]any)
		return ok && referencesMatch(precondition["reference"], request.Reference)
	case OperationObjectCreate:
		if request.ObjectFields == nil {
			return false
		}
		if !objectFieldsMatchChanges(request.ObjectFields, changes) {
			return false
		}
		precondition, ok := plan["precondition"].(map[string]any)
		if !ok || !objectCreatePreconditionMatches(precondition, request.ObjectKind, request.ObjectFields) {
			return false
		}
		postconditions, ok := plan["postconditions"].(map[string]any)
		return ok &&
			sanitizeExactObjectKind(postconditions, request.ObjectKind) &&
			sanitizeExactBool(postconditions, "referenceReturned", true)
	default:
		return false
	}
}

func sameElementFields(changes map[string]any, fields *ElementFields) bool {
	if fields == nil {
		return false
	}
	seen := 0
	if fields.Name != nil {
		if changes["Наименование"] != *fields.Name {
			return false
		}
		seen++
	}
	if fields.Weight != nil {
		weight, ok := changes["Вес"].(json.Number)
		if !ok || !weightsEqual(weight, *fields.Weight) {
			return false
		}
		seen++
	}
	if fields.Owner != nil {
		if !referencesMatch(changes["Владелец"], fields.Owner) {
			return false
		}
		seen++
	}
	if fields.Parent != nil {
		if !referencesMatch(changes["Родитель"], fields.Parent) {
			return false
		}
		seen++
	}
	return seen == len(changes)
}

func referencesMatch(raw any, reference *Reference) bool {
	if reference == nil {
		return false
	}
	object, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	value, ok := object["value"].(string)
	return ok && object["type"] == reference.Type &&
		strings.EqualFold(value, reference.Value)
}

func classifyApply(response *rawResponse, operationID string) (any, *LocalError) {
	object, objectOK := decodeJSONObject(response.body)
	if objectOK && isOperationEnvelope(object) {
		payload, meta, localError := sanitizeOperationEnvelope(object, operationID, true)
		if localError == nil {
			switch meta.Status {
			case "applied":
				if response.status == http.StatusOK {
					return payload, nil
				}
			case "failed":
				if (response.status == http.StatusConflict && meta.ErrorCode == "conflict") ||
					(response.status == http.StatusInternalServerError && meta.ErrorCode == "apply_failed") ||
					(response.status == http.StatusForbidden && (meta.ErrorCode == "user_not_admitted" || meta.ErrorCode == "operation_not_allowed")) {
					return nil, operationFailed(meta, response.status)
				}
			case "in_progress":
				if response.status == http.StatusConflict {
					retryAfter := retryAfterSeconds(response.header)
					if retryAfter > 0 {
						return nil, operationInProgress(meta, response.status, retryAfter)
					}
				}
			case "unknown":
				if response.status == http.StatusInternalServerError {
					return nil, operationUnknown(meta, response.status)
				}
			}
		}
		// A malformed or internally inconsistent operation envelope after a
		// possibly accepted apply is never a rejection.
		return nil, applyUnconfirmed(operationID, intPointer(response.status))
	}
	if response.status == http.StatusOK {
		// 200 is reserved for the applied operation envelope. An error or
		// proxy-shaped body on 200 is not a pre-reservation refusal.
		return nil, applyUnconfirmed(operationID, intPointer(response.status))
	}
	return nil, classifyRefusal(response, routeApply, operationID)
}

func classifyOperationStatus(response *rawResponse, operationID string) (any, *LocalError) {
	if response.status == http.StatusOK {
		object, ok := decodeJSONObject(response.body)
		if !ok || !isOperationEnvelope(object) {
			return nil, invalidResponseStatus(response.status)
		}
		payload, _, localError := sanitizeOperationEnvelope(object, operationID, false)
		if localError != nil {
			return nil, invalidResponseStatus(response.status)
		}
		return payload, nil
	}
	return nil, classifyRefusal(response, routeStatus, operationID)
}

type routeKind int

const (
	routePreview routeKind = iota
	routeApply
	routeStatus
	routeMetadata
)

// refusalStatusCodes is the exact §6.7 route/state mapping. A valid refusal
// envelope outside this table (for example a GET 403
// write_disabled) must not be reported as a pre-reservation refusal.
var refusalStatusCodes = map[routeKind]map[int]map[string]bool{
	routePreview: {
		400: {"invalid_request": true, "invalid_parameter": true},
		401: {"unauthenticated": true},
		403: {"write_disabled": true, "operation_not_allowed": true, "user_not_admitted": true},
		404: {"target_not_found": true},
		409: {"conflict": true},
		413: {"request_too_large": true, "response_limit_exceeded": true},
		500: {"internal_error": true},
	},
	routeApply: {
		400: {"invalid_request": true, "invalid_parameter": true},
		401: {"unauthenticated": true},
		403: {"write_disabled": true, "operation_not_allowed": true, "user_not_admitted": true},
		404: {"unknown_operation": true, "target_not_found": true},
		409: {"preview_expired": true, "preview_mismatch": true, "idempotency_conflict": true, "conflict": true},
		413: {"request_too_large": true},
		500: {"internal_error": true},
	},
	routeStatus: {
		400: {"invalid_request": true},
		401: {"unauthenticated": true},
		404: {"unknown_operation": true},
		413: {"response_limit_exceeded": true},
		500: {"internal_error": true},
	},
	routeMetadata: {
		400: {"invalid_request": true, "invalid_parameter": true},
		401: {"unauthenticated": true},
		403: {"user_not_admitted": true, "operation_not_allowed": true},
		404: {"target_not_found": true},
		413: {"response_limit_exceeded": true},
		500: {"internal_error": true},
	},
}

func classifyRefusal(response *rawResponse, route routeKind, operationID string) *LocalError {
	return classifyScopedRefusal(response, route, operationID, false)
}

func classifyScopedRefusal(response *rawResponse, route routeKind, operationID string, accountingPreview bool) *LocalError {
	object, objectOK := decodeJSONObject(response.body)
	if objectOK {
		code, envelopeOperationID, ok := parseErrorEnvelope(object)
		if ok && refusalMatches(route, response.status, code) &&
			refusalOperationMatches(route, code, object, envelopeOperationID, operationID) {
			details := map[string]any{"code": code}
			reportedOperationID := envelopeOperationID
			if reportedOperationID == "" {
				reportedOperationID = operationID
			}
			if reportedOperationID != "" && isUUID(reportedOperationID) {
				details["operationId"] = strings.ToLower(reportedOperationID)
			}
			if accountingPreview && route == routePreview {
				if path := accountingRefusalPath(code, object["details"]); path != "" {
					details["path"] = path
				}
			}
			return &LocalError{
				ErrorKind:  "request_rejected",
				Message:    messageForCode(code),
				HTTPStatus: intPointer(response.status),
				Details:    details,
			}
		}
		return refusalFallback(route, operationID, response.status)
	}
	if (response.status == http.StatusUnauthorized || response.status == http.StatusForbidden) &&
		!looksLikeJSON(response) {
		if response.status == http.StatusUnauthorized {
			return &LocalError{
				ErrorKind:  "unauthenticated",
				Message:    "AIDataWrite authentication failed.",
				HTTPStatus: intPointer(response.status),
			}
		}
		return &LocalError{
			ErrorKind:  "forbidden",
			Message:    "AIDataWrite permission denied.",
			HTTPStatus: intPointer(response.status),
		}
	}
	return refusalFallback(route, operationID, response.status)
}

func refusalOperationMatches(route routeKind, code string, object map[string]any, envelopeID, requestedID string) bool {
	if route == routeMetadata {
		return envelopeID == ""
	}
	if route == routeApply {
		// Only the exact §6.3 refusal proves that this apply was rejected.
		// Even a partial receipt alongside it leaves the outcome unknown.
		keys := []string{"success", "schemaVersion", "code", "message", "details", "correlationId"}
		if envelopeID != "" {
			keys = append(keys, "operationId")
		} else if code == "target_not_found" || code == "conflict" {
			// These pre-binding checks always concern a known operation.
			return false
		}
		return requestedID != "" && operationMatches(envelopeID, requestedID) && exactKeys(object, keys...)
	}
	return operationMatches(envelopeID, requestedID)
}

func refusalMatches(route routeKind, status int, code string) bool {
	codes, ok := refusalStatusCodes[route][status]
	if !ok {
		return false
	}
	return codes[code]
}

func refusalFallback(route routeKind, operationID string, status int) *LocalError {
	if route == routeApply {
		return applyUnconfirmed(operationID, intPointer(status))
	}
	return invalidResponseStatus(status)
}

func operationMatches(envelopeOperationID, operationID string) bool {
	if envelopeOperationID == "" || operationID == "" {
		return true
	}
	return strings.EqualFold(envelopeOperationID, operationID)
}

// looksLikeJSON distinguishes a malformed advertised/JSON-looking 401/403 from
// a genuine platform denial that carries no JSON. Only the latter is normalized
// to unauthenticated/forbidden.
func looksLikeJSON(response *rawResponse) bool {
	contentType := strings.ToLower(response.header.Get("Content-Type"))
	if strings.Contains(contentType, "json") {
		// Covers application/json and structured syntax suffixes such as
		// application/problem+json.
		return true
	}
	trimmed := bytes.TrimSpace(response.body)
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	if len(trimmed) == 0 {
		return false
	}
	switch trimmed[0] {
	case '{', '[', '"':
		// A truncated JSON object/array/string still proves the peer tried to
		// answer in JSON; it is not a bare platform denial.
		return true
	}
	// Complete JSON scalars (true/false/null/number) are JSON-looking too;
	// plaintext words such as "forbidden" or "not allowed" are not.
	return json.Valid(trimmed)
}

func isOperationEnvelope(object map[string]any) bool {
	status, ok := object["status"].(string)
	if !ok {
		return false
	}
	switch status {
	case "previewed", "in_progress", "applied", "failed", "expired", "unknown":
		return true
	default:
		return false
	}
}

func readFailure(localError *LocalError) *LocalError {
	switch localError.ErrorKind {
	case "response_too_large":
		return invalidResponseWithStatus(localError.HTTPStatus)
	case "transport_error", "request_build_error":
		return &LocalError{
			ErrorKind:  "transport_error",
			Message:    "The AIDataWrite request or response was not readable.",
			HTTPStatus: localError.HTTPStatus,
		}
	default:
		return invalidResponseWithStatus(localError.HTTPStatus)
	}
}

func invalidArgument(message string) *LocalError {
	return &LocalError{ErrorKind: "invalid_argument", Message: message}
}

func requestEncodingError() *LocalError {
	return &LocalError{
		ErrorKind: "internal_error",
		Message:   "Could not encode the AIDataWrite request.",
	}
}

func invalidResponseStatus(status int) *LocalError {
	return invalidResponseWithStatus(intPointer(status))
}

func invalidResponseWithStatus(status *int) *LocalError {
	return &LocalError{
		ErrorKind:  "invalid_response",
		Message:    "AIDataWrite returned an unexpected response.",
		HTTPStatus: status,
	}
}

func applyUnconfirmed(operationID string, status *int) *LocalError {
	return &LocalError{
		ErrorKind:  "outcome_unknown",
		Message:    "The apply response was not confirmed; the operation outcome is unknown.",
		HTTPStatus: status,
		Details: map[string]any{
			"operationId": operationID,
			"status":      nil,
		},
	}
}

func operationFailed(meta *operationMeta, status int) *LocalError {
	return &LocalError{
		ErrorKind:  "operation_failed",
		Message:    "AIDataWrite confirmed that the operation failed without committing.",
		HTTPStatus: intPointer(status),
		Details: map[string]any{
			"code":        meta.ErrorCode,
			"operationId": meta.OperationID,
			"status":      "failed",
			"mutation":    "none",
		},
	}
}

func operationInProgress(meta *operationMeta, status, retryAfter int) *LocalError {
	details := map[string]any{
		"code":        "operation_in_progress",
		"operationId": meta.OperationID,
		"status":      "in_progress",
		"mutation":    "unknown",
	}
	if retryAfter > 0 {
		details["retryAfterSeconds"] = retryAfter
	}
	return &LocalError{
		ErrorKind:  "operation_in_progress",
		Message:    "The write operation is already in progress.",
		HTTPStatus: intPointer(status),
		Details:    details,
	}
}

func operationUnknown(meta *operationMeta, status int) *LocalError {
	return &LocalError{
		ErrorKind:  "outcome_unknown",
		Message:    "AIDataWrite confirmed that the operation outcome is unknown.",
		HTTPStatus: intPointer(status),
		Details: map[string]any{
			"code":        "outcome_unknown",
			"operationId": meta.OperationID,
			"status":      "unknown",
			"mutation":    "unknown",
		},
	}
}

func retryAfterSeconds(header http.Header) int {
	if header == nil {
		return 0
	}
	value, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After")))
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func messageForCode(code string) string {
	switch code {
	case "invalid_request", "invalid_parameter":
		return "AIDataWrite rejected the request as invalid."
	case "unauthenticated":
		return "AIDataWrite authentication failed."
	case "write_disabled", "operation_not_allowed", "user_not_admitted":
		return "The requested AIDataWrite operation is not allowed."
	case "target_not_found":
		return "The requested AIDataWrite target was not found."
	case "unknown_operation":
		return "The write operation is unknown or no longer stored."
	case "conflict":
		return "The write operation conflicted with the current target state."
	case "preview_expired":
		return "The preview has expired."
	case "preview_mismatch":
		return "The preview token does not match the operation."
	case "idempotency_conflict":
		return "The idempotency key is already bound to another request."
	case "request_too_large", "response_limit_exceeded":
		return "The write request or response exceeds a configured limit."
	case "apply_failed":
		return "AIDataWrite reported that the write operation failed."
	case "outcome_unknown":
		return "AIDataWrite reported that the operation outcome is unknown."
	case "internal_error":
		return "AIDataWrite reported an internal error."
	default:
		return "AIDataWrite rejected the request."
	}
}

func validConstantValue(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maxValueLength
}

func validElementName(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	length := utf8.RuneCountInString(value)
	return length >= 1 && length <= 100
}

func weightsEqual(left, right json.Number) bool {
	leftNumber, leftOK := new(big.Rat).SetString(left.String())
	rightNumber, rightOK := new(big.Rat).SetString(right.String())
	return leftOK && rightOK && leftNumber.Cmp(rightNumber) == 0
}

func validWeight(value string) bool {
	if value == "" {
		return false
	}
	number, ok := new(big.Rat).SetString(value)
	if !ok {
		return false
	}
	scaled := new(big.Rat).Mul(number, new(big.Rat).SetInt64(100))
	if !scaled.IsInt() {
		return false
	}
	absolute := new(big.Int).Abs(scaled.Num())
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil)
	return absolute.Cmp(limit) < 0
}

func isCanonicalUUID(value string) bool {
	return isUUID(value) && value == strings.ToLower(value)
}

func validPreviewToken(value string) bool {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxPreviewTokenLength {
		return false
	}
	for _, character := range value {
		// The token is opaque: preserve it byte-for-byte, but never accept
		// whitespace/control text that could leak into headers or logs.
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func validIdempotencyKey(value string) bool {
	return validBoundedToken(value, maxKeyLength)
}

func validCorrelationID(value string) bool {
	return validBoundedToken(value, maxKeyLength)
}

func validBoundedToken(value string, max int) bool {
	if len(value) == 0 || len(value) > max {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		switch {
		case character >= 'A' && character <= 'Z':
		case character >= 'a' && character <= 'z':
		case character >= '0' && character <= '9':
		case character == '.', character == '_', character == ':', character == '-':
		default:
			return false
		}
	}
	return true
}

func normalizeOperationID(value string) (string, bool) {
	if !isUUID(value) {
		return "", false
	}
	return strings.ToLower(value), true
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
			continue
		}
		if !isHex(character) {
			return false
		}
	}
	return true
}

func isHex(character byte) bool {
	return (character >= '0' && character <= '9') ||
		(character >= 'a' && character <= 'f') ||
		(character >= 'A' && character <= 'F')
}
