// Package mcpconfig writes an MCP server into the project configuration the
// clients read: .mcp.json for Claude Code and opencode.json for OpenCode.
//
// The two clients spell the same server differently. Claude Code keeps a
// command and its arguments apart ("command" and "args") and names an HTTP
// server with "type": "http". OpenCode keeps the command as one array, names a
// local server "local" and an HTTP one "remote", and nests both under
// "mcp"."servers". This package is the one place that knows that.
//
// Every write preserves the servers and keys already in the file, and a file
// that already holds the entry is left byte for byte as it was, so a repeated
// install changes nothing.
package mcpconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// Tool is a client whose project configuration this package writes.
type Tool string

const (
	// ClaudeCode writes .mcp.json, under "mcpServers".
	ClaudeCode Tool = "claude-code"
	// OpenCode writes opencode.json, under "mcp"."servers".
	OpenCode Tool = "opencode"
)

const (
	claudeFile   = ".mcp.json"
	claudeKey    = "mcpServers"
	openCodeFile = "opencode.json"
	openCodeKey  = "mcp"
	// serversKey is the key OpenCode nests its servers under, as its own
	// `opencode mcp add` writes them.
	serversKey = "servers"
	fileMode   = 0o644
)

// Server is one MCP server: local when it carries a Command, remote when it
// carries a URL.
type Server struct {
	// Name is the key the client registers the server under.
	Name string
	// Command is the program the client launches, with its arguments. It is
	// the local (stdio) form.
	Command []string
	// URL is the streamable HTTP endpoint of a remote server.
	URL string
	// Headers are extra request headers for a remote server, optional.
	Headers map[string]string
}

// Validate reports whether the server can be written: it needs a name and
// either a command or a URL, not both.
func (s Server) Validate() error {
	switch {
	case s.Name == "":
		return errors.New("mcpconfig: a server needs a name")
	case s.URL != "" && len(s.Command) > 0:
		return fmt.Errorf("mcpconfig: %s is local (a command) or remote (a URL), not both", s.Name)
	case s.URL == "" && len(s.Command) == 0:
		return fmt.Errorf("mcpconfig: %s needs a command or a URL", s.Name)
	}
	return nil
}

// Install writes the server into the configuration of every tool in tools and
// returns the paths it touched, in the order of tools. An empty tools slice
// means both.
func Install(dir string, tools []Tool, server Server) ([]string, error) {
	if err := server.Validate(); err != nil {
		return nil, err
	}
	if len(tools) == 0 {
		tools = []Tool{ClaudeCode, OpenCode}
	}

	paths := make([]string, 0, len(tools))
	for _, t := range tools {
		var (
			path, key string
			entry     map[string]any
			nested    bool
			err       error
		)
		switch t {
		case ClaudeCode:
			path, key = filepath.Join(dir, claudeFile), claudeKey
			entry = claudeEntry(server)
		case OpenCode:
			path, key, nested = filepath.Join(dir, openCodeFile), openCodeKey, true
			entry = openCodeEntry(server)
		default:
			return nil, fmt.Errorf("mcpconfig: unknown tool %q: use %s or %s", t, ClaudeCode, OpenCode)
		}
		if err = write(path, key, nested, server.Name, entry); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// claudeEntry is the .mcp.json shape: "command" and "args" apart for a local
// server, "type": "http" and "url" for a remote one.
func claudeEntry(s Server) map[string]any {
	if s.URL != "" {
		entry := map[string]any{"type": "http", "url": s.URL}
		if len(s.Headers) > 0 {
			entry["headers"] = headers(s.Headers)
		}
		return entry
	}
	entry := map[string]any{"command": s.Command[0]}
	if len(s.Command) > 1 {
		entry["args"] = anySlice(s.Command[1:])
	}
	return entry
}

// openCodeEntry is the opencode.json shape: the command as one array under
// "type": "local", or "type": "remote" with a URL.
func openCodeEntry(s Server) map[string]any {
	if s.URL != "" {
		entry := map[string]any{"type": "remote", "url": s.URL}
		if len(s.Headers) > 0 {
			entry["headers"] = headers(s.Headers)
		}
		return entry
	}
	return map[string]any{"type": "local", "command": anySlice(s.Command)}
}

func headers(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func anySlice(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

// write puts entry under key[name] in the file at path, nesting it under
// "servers" for OpenCode, and leaves the file alone when the entry is already
// there.
func write(path, key string, nested bool, name string, entry map[string]any) error {
	cfg, err := read(path)
	if err != nil {
		return err
	}
	servers := serversOf(cfg, key)
	if reflect.DeepEqual(servers[name], entry) {
		return nil
	}
	servers[name] = entry
	if nested {
		cfg[key] = map[string]any{serversKey: servers}
	} else {
		cfg[key] = servers
	}
	return writeConfig(path, cfg)
}

// serversOf returns the map of servers under key, accepting both the nested
// shape this package writes and the flat one OpenCode still reads.
func serversOf(cfg map[string]any, key string) map[string]any {
	block, ok := cfg[key].(map[string]any)
	if !ok {
		return map[string]any{}
	}
	if nested, ok := block[serversKey].(map[string]any); ok {
		return nested
	}
	// Flat: every key under "mcp" is a server. OpenCode normalises this shape
	// on load, and a file written by an older tool may still have it.
	flat := make(map[string]any, len(block))
	for k, v := range block {
		flat[k] = v
	}
	return flat
}

// read decodes a JSON object and returns an empty one when the file does not
// exist. Numbers are kept as written.
func read(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("mcpconfig: read %s: %w", path, err)
	}
	cfg := map[string]any{}
	if len(bytes.TrimSpace(data)) == 0 {
		return cfg, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err = dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("mcpconfig: %s is not a JSON object: %w", path, err)
	}
	return cfg, nil
}

func writeConfig(path string, cfg map[string]any) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("mcpconfig: encode %s: %w", path, err)
	}
	if err = os.WriteFile(path, append(data, '\n'), fileMode); err != nil {
		return fmt.Errorf("mcpconfig: write %s: %w", path, err)
	}
	return nil
}
