// Package mcp defines the framework-neutral Model Context Protocol surface for ArcLint.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// ServerName identifies one sealed MCP transport implementation.
type ServerName string

// ServerGoSDK selects the sealed Go MCP SDK adapter.
const ServerGoSDK ServerName = "gosdk"

// Implementation identifies the MCP server to connecting clients.
type Implementation struct {
	Name    string
	Version string
}

// ToolHints advertises read-only and idempotency hints for a tool.
type ToolHints struct {
	ReadOnly    bool
	Destructive bool
	Idempotent  bool
}

// ToolResult is the serialized outcome of one tool invocation.
type ToolResult struct {
	Text    string
	IsError bool
}

// ToolHandler executes one MCP tool call with raw JSON arguments.
type ToolHandler func(ctx context.Context, rawArgs json.RawMessage) ToolResult

// Tool describes one registered MCP tool and its handler.
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Hints       ToolHints
	Handler     ToolHandler
}

// Server serves registered MCP tools over an input/output byte stream.
type Server interface {
	Serve(ctx context.Context, info Implementation, tools []Tool, r io.Reader, w io.Writer) error
}

// BoundServer binds an Implementation and Tool set to a sealed Server.
type BoundServer struct {
	server Server
	info   Implementation
	tools  []Tool
}

// Bind creates a BoundServer ready to serve streams directly.
func Bind(server Server, info Implementation, tools []Tool) BoundServer {
	return BoundServer{server: server, info: info, tools: tools}
}

// Serve handles MCP JSON-RPC frames on r and w until EOF or cancellation.
func (b BoundServer) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	if err := b.server.Serve(ctx, b.info, b.tools, r, w); err != nil {
		return fmt.Errorf("serve mcp: %w", err)
	}
	return nil
}
