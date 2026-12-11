// Command write-mcp-for-1c runs the standalone Write MCP for 1C server over
// stdio.
//
// It exposes the diagnostic tools ping_service and get_service_info plus the
// typed write tools preview_write, apply_write and get_write_operation.
// MCP is spoken on stdout while diagnostics go to stderr. Connection settings
// come from the process environment. apply_write stays disabled until
// WRITE_MCP_FOR_1C_ENABLE_APPLY=true. It is a stdio child of an MCP client, not
// a network daemon.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"write-mcp-for-1c/internal/config"
	mcpserver "write-mcp-for-1c/internal/mcp"
)

const version = "0.1.0"

func main() {
	settings, err := config.Load(os.Environ())
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"%s: configuration error: %v\n",
			mcpserver.ServerName,
			err,
		)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	server := mcpserver.New(settings, version)
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		fmt.Fprintf(
			os.Stderr,
			"%s: fatal error: %v\n",
			mcpserver.ServerName,
			err,
		)
		os.Exit(1)
	}
}
