package mcpfactory_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/delivery/mcp"
	mcpfactory "github.com/wixregiga/arclint/internal/delivery/mcp/factory"
)

func TestSelectAndServeSealedMCPAdapter(t *testing.T) {
	t.Parallel()
	if _, err := mcpfactory.Select("unknown"); err == nil {
		t.Fatalf("expected error for unknown MCP server name")
	}
	adapter, err := mcpfactory.Select(mcp.ServerGoSDK)
	if err != nil {
		t.Fatalf("select gosdk: %v", err)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	bound := mcp.Bind(adapter, mcp.Implementation{Name: "arclint-test", Version: "0.0.0"}, []mcp.Tool{{
		Name:        "ping",
		Description: "Echo test tool.",
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"msg":{"type":"string"}}}`),
		Hints:       mcp.ToolHints{ReadOnly: true, Idempotent: true},
		Handler: func(_ context.Context, raw json.RawMessage) mcp.ToolResult {
			return mcp.ToolResult{Text: `{"echo":` + string(raw) + `}`}
		},
	}})

	done := make(chan error, 1)
	go func() {
		done <- bound.Serve(context.Background(), inR, outW)
		_ = outW.Close()
	}()

	reader := bufio.NewReader(outR)
	send := func(frame string) {
		t.Helper()
		if _, err := io.WriteString(inW, frame+"\n"); err != nil {
			t.Fatalf("write frame: %v", err)
		}
	}
	recv := func() string {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read frame: %v", err)
		}
		return strings.TrimSpace(line)
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`)
	initResp := recv()
	if !strings.Contains(initResp, `"serverInfo"`) || !strings.Contains(initResp, `"arclint-test"`) {
		t.Fatalf("unexpected initialize response: %s", initResp)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listResp := recv()
	if !strings.Contains(listResp, `"name":"ping"`) {
		t.Fatalf("unexpected tools/list response: %s", listResp)
	}
	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ping","arguments":{"msg":"ok"}}}`)
	callResp := recv()
	if !strings.Contains(callResp, `\"ok\"`) {
		t.Fatalf("unexpected tools/call response: %s", callResp)
	}

	_ = inW.Close()
	if err := <-done; err != nil {
		t.Fatalf("serve exited with error: %v", err)
	}
}
