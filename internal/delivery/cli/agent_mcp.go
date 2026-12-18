package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

type MCPServer interface {
	Serve(ctx context.Context, r io.Reader, w io.Writer) error
}

func NewMCPCommand(server MCPServer) Command {
	return Command{
		Name:    "mcp",
		Short:   "serve the deterministic DDD domain workbench over stdio MCP",
		MaxArgs: 1,
		Run: func(ctx Context) error {
			if server == nil {
				return ConfigError(fmt.Errorf("agents mcp: missing server"))
			}
			runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			if err := server.Serve(runCtx, ctx.Stdin, ctx.Stdout); err != nil {
				return fmt.Errorf("agents mcp: %w", err)
			}
			return nil
		},
	}
}
