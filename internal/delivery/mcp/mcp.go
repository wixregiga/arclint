package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

type ServerName string

const ServerGoSDK ServerName = "gosdk"

type Implementation struct {
	Name    string
	Version string
}

type ToolHints struct {
	ReadOnly    bool
	Destructive bool
	Idempotent  bool
}

type ToolResult struct {
	Text    string
	IsError bool
}

type ToolHandler func(ctx context.Context, rawArgs json.RawMessage) ToolResult

type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Hints       ToolHints
	Handler     ToolHandler
}

type Server interface {
	Serve(ctx context.Context, info Implementation, tools []Tool, r io.Reader, w io.Writer) error
}

type BoundServer struct {
	server Server
	info   Implementation
	tools  []Tool
}

func Bind(server Server, info Implementation, tools []Tool) BoundServer {
	return BoundServer{server: server, info: info, tools: tools}
}

func (b BoundServer) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	if err := b.server.Serve(ctx, b.info, b.tools, r, w); err != nil {
		return fmt.Errorf("serve mcp: %w", err)
	}
	return nil
}
