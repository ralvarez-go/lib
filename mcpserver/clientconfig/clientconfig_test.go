package clientconfig

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var v map[string]any
	if err = json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%s is not JSON: %v", path, err)
	}
	return v
}

func TestInstallLocalWritesBothShapes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := Server{Name: "rbg", Command: []string{"rbg", "mcp", "--read-only"}}

	paths, err := Install(dir, nil, server)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("paths: got %d want 2", len(paths))
	}
	for _, p := range paths {
		info, statErr := os.Stat(p)
		if statErr != nil {
			t.Fatalf("stat %s: %v", p, statErr)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s mode = %o, want 0600", p, got)
		}
	}

	claude := readJSON(t, filepath.Join(dir, claudeFile))[claudeKey].(map[string]any)["rbg"].(map[string]any)
	if claude["command"] != "rbg" {
		t.Errorf("claude command: %v", claude["command"])
	}
	args := claude["args"].([]any)
	if len(args) != 2 || args[0] != "mcp" || args[1] != "--read-only" {
		t.Errorf("claude args: %v", args)
	}

	block := readJSON(t, filepath.Join(dir, openCodeFile))[openCodeKey].(map[string]any)
	nested := block[serversKey].(map[string]any)["rbg"].(map[string]any)
	if nested["type"] != "local" {
		t.Errorf("opencode type: %v", nested["type"])
	}
	cmd := nested["command"].([]any)
	if len(cmd) != 3 || cmd[0] != "rbg" || cmd[2] != "--read-only" {
		t.Errorf("opencode command: %v", cmd)
	}
}

func TestInstallRemoteWritesBothShapes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := Server{Name: "finance", URL: "http://127.0.0.1:8099/mcp"}

	if _, err := Install(dir, []Tool{ClaudeCode, OpenCode}, server); err != nil {
		t.Fatalf("Install: %v", err)
	}

	claude := readJSON(t, filepath.Join(dir, claudeFile))[claudeKey].(map[string]any)["finance"].(map[string]any)
	if claude["type"] != "http" || claude["url"] != server.URL {
		t.Errorf("claude entry: %v", claude)
	}

	block := readJSON(t, filepath.Join(dir, openCodeFile))[openCodeKey].(map[string]any)
	remote := block[serversKey].(map[string]any)["finance"].(map[string]any)
	if remote["type"] != "remote" || remote["url"] != server.URL {
		t.Errorf("opencode entry: %v", remote)
	}
}

func TestInstallPreservesOtherServersAndKeys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seed := `{
  "mcp": {"servers": {"rsk": {"type": "local", "command": ["rsk", "mcp"]}}},
  "instructions": [".claude/skills/rsk-guide/SKILL.md"]
}`
	if err := os.WriteFile(filepath.Join(dir, openCodeFile), []byte(seed), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if _, err := Install(dir, []Tool{OpenCode}, Server{Name: "fin", URL: "http://x/mcp"}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	cfg := readJSON(t, filepath.Join(dir, openCodeFile))
	servers := cfg[openCodeKey].(map[string]any)[serversKey].(map[string]any)
	if _, ok := servers["rsk"]; !ok {
		t.Error("the rsk server was dropped")
	}
	if _, ok := servers["fin"]; !ok {
		t.Error("the new server was not written")
	}
	if _, ok := cfg["instructions"]; !ok {
		t.Error("an unrelated key was dropped")
	}
}

func TestInstallReadsTheFlatShape(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seed := `{"mcp": {"rsk": {"type": "local", "command": ["rsk", "mcp"], "enabled": true}}}`
	if err := os.WriteFile(filepath.Join(dir, openCodeFile), []byte(seed), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if _, err := Install(dir, []Tool{OpenCode}, Server{Name: "rbg", Command: []string{"rbg", "mcp"}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	servers := readJSON(t, filepath.Join(dir, openCodeFile))[openCodeKey].(map[string]any)[serversKey].(map[string]any)
	if _, ok := servers["rsk"]; !ok {
		t.Error("the flat rsk entry was dropped")
	}
	if _, ok := servers["rbg"]; !ok {
		t.Error("the rbg entry was not written")
	}
}

func TestInstallIsIdempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := Server{Name: "rbg", Command: []string{"rbg", "mcp"}}
	if _, err := Install(dir, nil, server); err != nil {
		t.Fatalf("first Install: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, claudeFile))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if _, err = Install(dir, nil, server); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, claudeFile))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("a repeated install rewrote the file")
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		server Server
		ok     bool
	}{
		{server: Server{Name: "a", Command: []string{"a", "mcp"}}, name: "local", ok: true},
		{server: Server{Name: "a", URL: "http://x/mcp"}, name: "remote", ok: true},
		{server: Server{Command: []string{"a"}}, name: "no name", ok: false},
		{server: Server{Name: "a"}, name: "nothing", ok: false},
		{server: Server{Name: "a", Command: []string{"a"}, URL: "http://x/mcp"}, name: "both", ok: false},
	}
	for _, c := range cases {
		err := c.server.Validate()
		if c.ok && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: expected an error", c.name)
		}
	}
}

func TestInstallRejectsUnknownTool(t *testing.T) {
	t.Parallel()
	if _, err := Install(t.TempDir(), []Tool{"vim"}, Server{Name: "a", URL: "http://x/mcp"}); err == nil {
		t.Fatal("expected an error for an unknown tool")
	}
}
