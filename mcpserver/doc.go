// Package mcpserver builds an MCP server over a backend port: it registers tools
// from explicit JSON Schemas, maps a errkind typed error to an agent-safe tool
// result once, and retries a read-only call when the backend is unavailable.
//
// The backend is reached through the Handler each tool supplies, so the package
// imports no client and no database: the composition root decides whether a tool
// drives an in-process service or a remote proxy.
//
// It lives in its own subpackage because it brings errkind and resilience; the
// root mcpserver stays lean.
package mcpserver
