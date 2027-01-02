package obs

import (
	"io"
	"log/slog"
)

// Sensitive slog attribute keys that must never reach a log sink in plaintext.
// NewLogger redacts any attribute whose Key exactly matches one of these.
const (
	KeyPairingCode  = "pairing_code"
	KeySecretID     = "secret_id"
	KeyRoleID       = "role_id"
	KeyToken        = "token"
	KeyWrappedToken = "wrapped_token"
	KeyClientToken  = "client_token"
	KeyPassword     = "password"
	KeyAPIKey       = "api_key"
	KeyPrivateKey   = "private_key"
	KeyCertificate  = "certificate"
)

// sensitiveKeys is the lookup set used by NewLogger's ReplaceAttr hook.
var sensitiveKeys = map[string]bool{
	KeyPairingCode:  true,
	KeySecretID:     true,
	KeyRoleID:       true,
	KeyToken:        true,
	KeyWrappedToken: true,
	KeyClientToken:  true,
	KeyPassword:     true,
	KeyAPIKey:       true,
	KeyPrivateKey:   true,
	KeyCertificate:  true,
}

// withRedaction returns a shallow copy of opts with sensitive-key redaction
// chained after any caller-supplied ReplaceAttr hook. The caller's struct is
// never mutated.
func withRedaction(opts *slog.HandlerOptions) *slog.HandlerOptions {
	var copied slog.HandlerOptions
	if opts != nil {
		copied = *opts
	}

	prevReplaceAttr := copied.ReplaceAttr
	copied.ReplaceAttr = func(groups []string, a slog.Attr) slog.Attr {
		if prevReplaceAttr != nil {
			a = prevReplaceAttr(groups, a)
		}
		if sensitiveKeys[a.Key] {
			a.Value = slog.StringValue("[REDACTED]")
		}

		return a
	}

	return &copied
}

// NewLogger builds the house JSON *slog.Logger. It wraps opts.ReplaceAttr
// (running the existing hook first) so that an attribute whose Key matches a
// known-sensitive key — pairing codes, secret IDs, tokens, passwords and
// similar — is replaced with "[REDACTED]" before it reaches the sink.
// Redaction is by key name only, never by value content.
//
// opts may be nil; a new slog.HandlerOptions is created when it is.
func NewLogger(w io.Writer, opts *slog.HandlerOptions) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, withRedaction(opts)))
}

// NewTextLogger builds a text *slog.Logger with the same sensitive-key
// redaction as NewLogger, for CLI, stdio MCP, and human-readable stderr logs.
//
// opts may be nil; a new slog.HandlerOptions is created when it is.
func NewTextLogger(w io.Writer, opts *slog.HandlerOptions) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, withRedaction(opts)))
}
