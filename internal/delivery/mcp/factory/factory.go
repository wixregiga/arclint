// Package mcpfactory selects a sealed MCP server adapter by ArcLint-owned identity.
package mcpfactory

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/delivery/mcp"
	"github.com/wixregiga/arclint/internal/delivery/mcp/adapters/gosdk"
)

// Select returns the sealed MCP server for one ArcLint-owned ServerName.
func Select(name mcp.ServerName) (mcp.Server, error) {
	switch name {
	case mcp.ServerGoSDK:
		return gosdk.New(), nil
	}
	return nil, fmt.Errorf("mcp adapter %q: unknown", name)
}
