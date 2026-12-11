// Package mcpserver exposes the write-mcp MCP tools over stdio.
//
// The diagnostic tools ping_service and get_service_info remain compatible with
// the 0.1.0 scaffold and with the preview-only and active info forms. The write
// tools preview_write, apply_write and get_write_operation share one lifecycle
// for the locally implemented operation variants.
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"write-mcp-for-1c/internal/aidatawrite"
	"write-mcp-for-1c/internal/config"
)

const (
	// ServerName is the MCP serverInfo name.
	ServerName = "write-mcp"

	ToolPing                   = "ping_service"
	ToolInfo                   = "get_service_info"
	ToolListMetadata           = "list_metadata_objects"
	ToolGetMetadataDescription = "get_metadata_description"
	ToolGetWriteSchema         = "get_write_operation_schema"
	ToolPreview                = "preview_write"
	ToolApply                  = "apply_write"
	ToolGetOperation           = "get_write_operation"
)

type toolSpec struct {
	name        string
	description string
	schema      map[string]any
}

var toolSpecs = []toolSpec{
	{
		name:        ToolPing,
		description: "Check AIDataWrite service availability through GET /ping/.",
		schema:      noArgumentsSchema(),
	},
	{
		name:        ToolInfo,
		description: "Read AIDataWrite diagnostics. Service advertisements (including static directHttp labels), session admission and local MCP support are separate.",
		schema:      noArgumentsSchema(),
	},
	{
		name:        ToolListMetadata,
		description: "List root metadata objects by class: Константа, Справочник, Документ, РегистрСведений, РегистрНакопления, РегистрБухгалтерии, ПланВидовХарактеристик, ПланСчетов, ПланВидовРасчета, ПланОбмена, БизнесПроцесс, Задача. Does not read data or grant write admission.",
		schema:      metadataToolSchema("class", 64),
	},
	{
		name:        ToolGetMetadataDescription,
		description: "Describe a root object and its published types/fields by metadataName (Класс.Имя). Does not read values or grant write admission.",
		schema:      metadataToolSchema("metadataName", 256),
	},
	{
		name:        ToolGetWriteSchema,
		description: "Get the exact preview argument schema for one supported MCP operation and variant. For object.* pass the exact target to select its family, or omit it to list local variants. Select descriptorVersion: 2 for catalog V2, explicit mode for metadata-create, or valueEncoding: typed-v1 for typed constant.set. Does not probe the target or grant admission.",
		schema:      writeSchemaToolSchema(),
	},
	{
		name: ToolPreview,
		description: "Preview one locally supported write operation without writing: " +
			"constants, catalog elements/groups/rows, documents, information/accumulation/accounting registers, " +
			"and object.* for supported metadata families. " +
			"Use get_write_operation_schema for the exact parameters. " +
			"Returns the immutable plan, operationId and previewToken.",
		schema: previewToolSchema(),
	},
	{
		name: ToolApply,
		description: "Apply a previously previewed write operation exactly once. " +
			"Disabled unless WRITE_MCP_FOR_1C_ENABLE_APPLY=true; this tool never previews or retries.",
		schema: applyToolSchema(),
	},
	{
		name: ToolGetOperation,
		description: "Read the saved status, result and sanitized audit receipt of one " +
			"write operation by operationId.",
		schema: operationToolSchema(),
	},
}

// New builds the stdio MCP server for one explicit AIDataWrite connection.
func New(settings config.Settings, version string) *mcp.Server {
	client := aidatawrite.New(settings)
	server := mcp.NewServer(
		&mcp.Implementation{Name: ServerName, Version: version},
		nil,
	)
	for _, spec := range toolSpecs {
		spec := spec
		server.AddTool(
			&mcp.Tool{
				Name:        spec.name,
				Description: spec.description,
				InputSchema: spec.schema,
			},
			func(
				ctx context.Context,
				request *mcp.CallToolRequest,
			) (*mcp.CallToolResult, error) {
				switch spec.name {
				case ToolListMetadata, ToolGetMetadataDescription:
					return metadataTool(ctx, client, spec.name, request), nil
				case ToolGetWriteSchema:
					return writeSchemaTool(request), nil
				case ToolPreview:
					return previewTool(ctx, client, request), nil
				case ToolApply:
					return applyTool(ctx, client, settings.EnableApply, request), nil
				case ToolGetOperation:
					return operationTool(ctx, client, request), nil
				}

				if request == nil || request.Params == nil ||
					!emptyArguments(request.Params.Arguments) {
					return toolResult(invalidArguments().Envelope()), nil
				}

				var payload any
				var localError *aidatawrite.LocalError
				switch spec.name {
				case ToolPing:
					payload, localError = client.Ping(ctx)
				case ToolInfo:
					payload, localError = client.Info(ctx)
				default:
					return toolResult(internalError().Envelope()), nil
				}
				if localError != nil {
					return toolResult(localError.Envelope()), nil
				}
				if spec.name == ToolInfo {
					payload.(map[string]any)["mcpSupport"] = mcpSupport(settings.EnableApply)
				}
				return toolResult(payload), nil
			},
		)
	}
	return server
}
