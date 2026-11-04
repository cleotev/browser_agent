//go:build ignore

// Spike of 2026-11-03: a receiving middleware on the official Go MCP SDK (v1.8.0).
// It counts failed tools/call requests with the same name and arguments.
// After 3 failures it returns "stop: repeated failure" and the handler does not run.
// The "ignore" build tag keeps this file out of "go build ./..." for the future module.
// To run it:
//   mkdir /tmp/spike && cp go_middleware_spike.go /tmp/spike/main.go && cd /tmp/spike
//   sed -i "" "1,2d" main.go   (remove the build tag)
//   go mod init spike && go get github.com/modelcontextprotocol/go-sdk@v1.8.0 && go run .
// Limits: one global count, no lock, in-memory transport. LBA needs a count per client and per tab.
// mcp.HasParams is not in v1.8.0; this code checks r.Params == nil instead.

package main

import (
	"context"
	"fmt"
	"log"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type EchoIn struct {
	Text string `json:"text" jsonschema:"text to echo"`
}
type EchoOut struct {
	Text string `json:"text"`
}

func main() {
	ctx := context.Background()
	server := mcp.NewServer(&mcp.Implementation{Name: "spike", Version: "0.0.1"},
		&mcp.ServerOptions{Capabilities: &mcp.ServerCapabilities{}})
	mcp.AddTool(server, &mcp.Tool{Name: "echo", Description: "echo text"},
		func(ctx context.Context, req *mcp.CallToolRequest, in EchoIn) (*mcp.CallToolResult, EchoOut, error) {
			fmt.Println("    handler ran with:", in.Text)
			if in.Text == "fail" {
				return nil, EchoOut{}, fmt.Errorf("simulated failure")
			}
			return nil, EchoOut{Text: in.Text}, nil
		})

	failures := map[string]int{}
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, req)
			}
			r, ok := req.(*mcp.CallToolRequest)
			if !ok || r.Params == nil {
				return next(ctx, method, req)
			}
			key := r.Params.Name + string(r.Params.Arguments)
			fmt.Printf("    middleware sees %s %s (failures so far: %d)\n", method, key, failures[key])
			if failures[key] >= 3 {
				return &mcp.CallToolResult{IsError: true,
					Content: []mcp.Content{&mcp.TextContent{Text: "stop: repeated failure"}}}, nil
			}
			res, err := next(ctx, method, req)
			if cr, ok := res.(*mcp.CallToolResult); (ok && cr.IsError) || err != nil {
				failures[key]++
			}
			return res, err
		}
	})

	ct, st := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		log.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		log.Fatal(err)
	}
	for i, text := range []string{"fail", "fail", "fail", "fail", "fail", "ok"} {
		fmt.Printf("call %d: echo(%q)\n", i+1, text)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"text": text}})
		if err != nil {
			fmt.Println("    client error:", err)
			continue
		}
		msg := ""
		for _, c := range res.Content {
			if t, ok := c.(*mcp.TextContent); ok {
				msg = t.Text
			}
		}
		fmt.Printf("    result: isError=%v text=%q\n", res.IsError, msg)
	}
}
