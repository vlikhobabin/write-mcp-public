package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"write-mcp-for-1c/internal/aidatawrite"
)

func previewTool(
	ctx context.Context,
	client *aidatawrite.Client,
	request *mcp.CallToolRequest,
) *mcp.CallToolResult {
	if request == nil || request.Params == nil {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	var arguments previewArguments
	if localError := decodeStrict(request.Params.Arguments, &arguments, previewArgumentSpec); localError != nil {
		return toolResult(localError.Envelope())
	}
	if arguments.SchemaVersion == nil || *arguments.SchemaVersion != 1 ||
		arguments.OperationKind == nil || arguments.Parameters == nil ||
		(arguments.CorrelationID != nil && *arguments.CorrelationID == "") {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	parameters := arguments.Parameters
	preview := aidatawrite.PreviewRequest{OperationKind: *arguments.OperationKind}
	if arguments.DescriptorVersion != nil {
		if *arguments.DescriptorVersion != 2 {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		preview.DescriptorVersion = 2
	}
	ordinary := aidatawrite.IsOrdinaryOperation(preview.OperationKind)
	if !aidatawrite.IsMovementOperation(preview.OperationKind) && (parameters.Registrar != nil || parameters.ExpectedRecords != nil) {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	if !ordinary && ((parameters.Mode != nil && preview.OperationKind != aidatawrite.OperationObjectCreate) ||
		parameters.Sections != nil || parameters.Key != nil || parameters.Filter != nil || parameters.Records != nil) {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	row := preview.OperationKind == aidatawrite.OperationRowAdd || preview.OperationKind == aidatawrite.OperationRowUpdate || preview.OperationKind == aidatawrite.OperationRowDelete
	if !row && (parameters.TabularSection != nil || parameters.Selector != nil) {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	if arguments.CorrelationID != nil {
		preview.CorrelationID = *arguments.CorrelationID
	}
	if parameters.Target != nil && aidatawrite.IsSpecializedObjectOperation(preview.OperationKind, *parameters.Target) {
		if parameters.Mode != nil || parameters.ObjectKind != nil || parameters.Value != nil || parameters.ExpectedValue != nil {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		preview.Target, preview.SpecializedFields = *parameters.Target, parameters.Fields
		if ref := parameters.Reference; ref != nil {
			if ref.Type == nil || ref.Value == nil {
				return toolResult(writeArgumentsInvalid().Envelope())
			}
			preview.Reference = &aidatawrite.Reference{Type: *ref.Type, Value: *ref.Value}
		}
		return requestPreview(ctx, client, preview)
	}
	switch *arguments.OperationKind {
	case aidatawrite.OperationConstantSet:
		if parameters.Target == nil ||
			parameters.Value == nil || parameters.Reference != nil ||
			parameters.ObjectKind != nil || hasPreviewFields(parameters.Fields) {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		preview.Target = *parameters.Target
		if json.Unmarshal(parameters.Value, &preview.Value) == nil {
			if parameters.ExpectedValue != nil && json.Unmarshal(parameters.ExpectedValue, &preview.ExpectedValue) != nil {
				return toolResult(writeArgumentsInvalid().Envelope())
			}
		} else {
			preview.TypedConstant = &aidatawrite.TypedConstantInput{
				Value: parameters.Value, ExpectedValue: parameters.ExpectedValue,
			}
		}
	case aidatawrite.OperationElementCreate:
		if parameters.Target == nil || *parameters.Target != aidatawrite.TargetCatalogValues ||
			parameters.Value != nil || parameters.ExpectedValue != nil ||
			parameters.Reference != nil || parameters.ObjectKind != nil ||
			!hasPreviewFields(parameters.Fields) {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		rawFields, localError := decodeNarrowPreviewFields(parameters.Fields)
		if localError != nil {
			return toolResult(localError.Envelope())
		}
		fields, localError := previewElementFields(*rawFields, true)
		if localError != nil {
			return toolResult(localError.Envelope())
		}
		preview.Target = *parameters.Target
		preview.Fields = fields
	case aidatawrite.OperationElementUpdate, aidatawrite.OperationElementMarkDeleted, aidatawrite.OperationElementDelete,
		aidatawrite.OperationGroupUpdate, aidatawrite.OperationGroupMarkDeleted, aidatawrite.OperationGroupDelete,
		aidatawrite.OperationRowAdd, aidatawrite.OperationRowUpdate, aidatawrite.OperationRowDelete:
		if parameters.Target == nil || parameters.Reference == nil || parameters.Reference.Type == nil || parameters.Reference.Value == nil || parameters.Value != nil || parameters.ExpectedValue != nil || parameters.ObjectKind != nil {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		preview.Target = *parameters.Target
		preview.Reference = &aidatawrite.Reference{Type: *parameters.Reference.Type, Value: *parameters.Reference.Value}
		preview.Catalog = &aidatawrite.CatalogInput{Fields: parameters.Fields, Selector: parameters.Selector}
		if parameters.TabularSection != nil {
			if *parameters.TabularSection == "" {
				return toolResult(writeArgumentsInvalid().Envelope())
			}
			preview.Catalog.TabularSection = *parameters.TabularSection
		}
	case aidatawrite.OperationObjectCreate:
		if parameters.Target == nil || parameters.ObjectKind == nil ||
			parameters.Value != nil || parameters.ExpectedValue != nil ||
			parameters.Reference != nil || !hasPreviewFields(parameters.Fields) {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		if parameters.Mode != nil {
			preview.Target = *parameters.Target
			preview.ObjectKind = *parameters.ObjectKind
			preview.MetadataCreate = &aidatawrite.MetadataCreateInput{Mode: *parameters.Mode, Fields: parameters.Fields}
			break
		}
		fields, localError := aidatawrite.ParseObjectFields(parameters.Fields)
		if localError != nil {
			return toolResult(localError.Envelope())
		}
		preview.Target = *parameters.Target
		preview.ObjectKind = *parameters.ObjectKind
		preview.ObjectFields = fields
	default:
		if !ordinary || parameters.Target == nil || parameters.Mode == nil || parameters.Value != nil || parameters.ExpectedValue != nil || parameters.ObjectKind != nil {
			return toolResult(writeArgumentsInvalid().Envelope())
		}
		preview.Target = *parameters.Target
		preview.Ordinary = &aidatawrite.OrdinaryInput{
			Mode: *parameters.Mode, Fields: parameters.Fields, TabularSections: parameters.Sections,
			Key: parameters.Key, Filter: parameters.Filter, Records: parameters.Records,
			Registrar: parameters.Registrar, ExpectedRecords: parameters.ExpectedRecords,
		}
		if ref := parameters.Reference; ref != nil {
			if ref.Type == nil || ref.Value == nil {
				return toolResult(writeArgumentsInvalid().Envelope())
			}
			preview.Reference = &aidatawrite.Reference{Type: *ref.Type, Value: *ref.Value}
		}
	}
	return requestPreview(ctx, client, preview)
}

func requestPreview(ctx context.Context, client *aidatawrite.Client, preview aidatawrite.PreviewRequest) *mcp.CallToolResult {
	payload, localError := client.Preview(ctx, preview)
	if localError != nil {
		return toolResult(localError.Envelope())
	}
	return toolResult(payload)
}

func applyTool(
	ctx context.Context,
	client *aidatawrite.Client,
	enableApply bool,
	request *mcp.CallToolRequest,
) *mcp.CallToolResult {
	if !enableApply {
		return toolResult(applyDisabled().Envelope())
	}
	if request == nil || request.Params == nil {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	var arguments applyArguments
	if localError := decodeStrict(request.Params.Arguments, &arguments, applyArgumentSpec); localError != nil {
		return toolResult(localError.Envelope())
	}
	if arguments.SchemaVersion == nil || *arguments.SchemaVersion != 1 ||
		arguments.OperationID == nil || *arguments.OperationID == "" ||
		arguments.PreviewToken == nil || *arguments.PreviewToken == "" ||
		arguments.IdempotencyKey == nil || *arguments.IdempotencyKey == "" ||
		(arguments.CorrelationID != nil && *arguments.CorrelationID == "") {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	correlationID := ""
	if arguments.CorrelationID != nil {
		correlationID = *arguments.CorrelationID
	}
	payload, localError := client.Apply(ctx, aidatawrite.ApplyRequest{
		OperationID:    *arguments.OperationID,
		PreviewToken:   *arguments.PreviewToken,
		IdempotencyKey: *arguments.IdempotencyKey,
		CorrelationID:  correlationID,
	})
	if localError != nil {
		return toolResult(localError.Envelope())
	}
	return toolResult(payload)
}

func operationTool(
	ctx context.Context,
	client *aidatawrite.Client,
	request *mcp.CallToolRequest,
) *mcp.CallToolResult {
	if request == nil || request.Params == nil {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	var arguments operationArguments
	if localError := decodeStrict(request.Params.Arguments, &arguments, operationArgumentSpec); localError != nil {
		return toolResult(localError.Envelope())
	}
	if arguments.OperationID == nil || *arguments.OperationID == "" ||
		(arguments.CorrelationID != nil && *arguments.CorrelationID == "") {
		return toolResult(writeArgumentsInvalid().Envelope())
	}
	correlationID := ""
	if arguments.CorrelationID != nil {
		correlationID = *arguments.CorrelationID
	}
	payload, localError := client.OperationStatus(
		ctx,
		*arguments.OperationID,
		correlationID,
	)
	if localError != nil {
		return toolResult(localError.Envelope())
	}
	return toolResult(payload)
}
