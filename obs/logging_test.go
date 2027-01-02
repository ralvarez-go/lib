package obs_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"go.ralva.dev/lib/obs"
)

func TestNewLoggerRedactsSensitiveKeys(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := obs.NewLogger(&buf, nil)
	logger.Info("login", "token", "s3cret", "user", "ana")

	out := buf.String()
	if strings.Contains(out, "s3cret") {
		t.Fatalf("the token reached the sink: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("the token was not redacted: %s", out)
	}
	if !strings.Contains(out, `"user":"ana"`) {
		t.Fatalf("a non-sensitive attribute was lost: %s", out)
	}
}

func TestNewLoggerKeepsTheExistingReplaceAttr(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	opts := &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == "component" {
				return slog.String(a.Key, "rewritten")
			}

			return a
		},
	}

	logger := obs.NewLogger(&buf, opts)
	logger.Info("event", "component", "api", "password", "p")

	out := buf.String()
	if !strings.Contains(out, `"component":"rewritten"`) {
		t.Fatalf("the caller's ReplaceAttr was not preserved: %s", out)
	}
	if strings.Contains(out, `"password":"p"`) {
		t.Fatalf("the password reached the sink: %s", out)
	}
}

func TestNewTextLoggerRedactsSensitiveKeys(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	opts := &slog.HandlerOptions{Level: slog.LevelDebug}
	logger := obs.NewTextLogger(&buf, opts)
	logger.Debug("login", "api_key", "sk-secret", "user", "ana")

	out := buf.String()
	if strings.Contains(out, "sk-secret") {
		t.Fatalf("the api_key reached the sink: %s", out)
	}
	if !strings.Contains(out, "api_key=[REDACTED]") {
		t.Fatalf("the api_key was not redacted: %s", out)
	}
	if !strings.Contains(out, "user=ana") {
		t.Fatalf("a non-sensitive attribute was lost: %s", out)
	}
	if opts.ReplaceAttr != nil {
		t.Fatal("caller-owned HandlerOptions was mutated")
	}
}
