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

// NewLogger builds the house JSON *slog.Logger. It wraps opts.ReplaceAttr
// (running the existing hook first) so that an attribute whose Key matches a
// known-sensitive key — pairing codes, secret IDs, tokens, passwords and
// similar — is replaced with "[REDACTED]" before it reaches the sink.
// Redaction is by key name only, never by value content.
//
// opts may be nil; a new slog.HandlerOptions is created when it is.
func NewLogger(w io.Writer, opts *slog.HandlerOptions) *slog.Logger {
	if opts == nil {
		opts = &slog.HandlerOptions{}
	}

	prevReplaceAttr := opts.ReplaceAttr
	opts.ReplaceAttr = func(groups []string, a slog.Attr) slog.Attr {
		if prevReplaceAttr != nil {
			a = prevReplaceAttr(groups, a)
		}
		if sensitiveKeys[a.Key] {
			a.Value = slog.StringValue("[REDACTED]")
		}

		return a
	}

	return slog.New(slog.NewJSONHandler(w, opts))
}
