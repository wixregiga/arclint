package mcpfactory

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/delivery/mcp"
	"github.com/wixregiga/arclint/internal/delivery/mcp/adapters/gosdk"
)

func Select(name mcp.ServerName) (mcp.Server, error) {
	switch name {
	case mcp.ServerGoSDK:
		return gosdk.New(), nil
	}
	return nil, fmt.Errorf("mcp adapter %q: unknown", name)
}
