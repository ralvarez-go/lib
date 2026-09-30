// Package mcpkit holds the small helpers an MCP server built on the official
// go-sdk needs and the SDK does not provide: panic recovery, agent-safe error
// messages, delegated backend token verification and per-caller state.
package mcpkit

import (
	"context"
	"fmt"
	"log"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RecoverMiddleware converts a panic in any request handler (a tool call,
// but also initialize/list, etc.) into a JSON-RPC error response instead of
// crashing the whole process — one buggy tool call must not take down every
// other in-flight MCP session.
func RecoverMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	//nolint:nonamedreturns // the deferred recover() below sets err after the panicking call unwinds; requires a named return
	return func(ctx context.Context, method string, req mcp.Request) (result mcp.Result, err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic handling %s: %v", method, r)
				err = fmt.Errorf("internal error handling %s", method)
			}
		}()

		return next(ctx, method, req)
	}
}
