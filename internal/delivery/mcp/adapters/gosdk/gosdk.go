// Package gosdk is the sealed adapter isolating github.com/modelcontextprotocol/go-sdk.
package gosdk

import (
	"context"
	"fmt"
	"io"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wixregiga/arclint/internal/delivery/mcp"
)

// Adapter implements mcp.Server backed by the official Go MCP SDK.
type Adapter struct{}

// New returns a sealed Go MCP SDK server adapter.
func New() Adapter { return Adapter{} }

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// Serve runs the MCP server over r and w using newline-delimited JSON-RPC frames.
func (Adapter) Serve(ctx context.Context, info mcp.Implementation, tools []mcp.Tool, r io.Reader, w io.Writer) error {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: info.Name, Version: info.Version}, nil)
	openWorld := false
	for _, tool := range tools {
		destructive := tool.Hints.Destructive
		handler := tool.Handler
		srv.AddTool(&sdkmcp.Tool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
			Annotations: &sdkmcp.ToolAnnotations{
				ReadOnlyHint:    tool.Hints.ReadOnly,
				DestructiveHint: &destructive,
				IdempotentHint:  tool.Hints.Idempotent,
				OpenWorldHint:   &openWorld,
			},
		}, func(callCtx context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
			out := handler(callCtx, req.Params.Arguments)
			return &sdkmcp.CallToolResult{
				Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: out.Text}},
				IsError: out.IsError,
			}, nil
		})
	}
	transport := &sdkmcp.IOTransport{
		Reader: io.NopCloser(r),
		Writer: nopWriteCloser{Writer: w},
	}
	if err := srv.Run(ctx, transport); err != nil {
		return fmt.Errorf("serve mcp: %w", err)
	}
	return nil
}
