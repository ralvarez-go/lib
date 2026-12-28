package nats

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go"
)

const (
	// MaxTokenLen is the longest identifier allowed in a single NATS subject token.
	MaxTokenLen = 63

	// HeaderContentType names the payload encoding header on event messages.
	HeaderContentType = "Content-Type"
	// HeaderEventKind names the event kind header on event messages.
	HeaderEventKind = "Event-Kind"
	// ContentTypeProto is the MIME type for marshaled protobuf payloads.
	ContentTypeProto = "application/x-protobuf"
)

// ErrInvalidToken reports that a subject segment contains disallowed characters
// (dots, wildcards, whitespace, uppercase, or exceeds MaxTokenLen).
var ErrInvalidToken = errors.New("nats: invalid subject token")

// ValidToken reports whether token matches ^[a-z0-9][a-z0-9_-]{0,62}$.
// Use it for every caller-supplied scope token (application, pool, profile, pair)
// and event segment so a dot or wildcard can never route a message onto another
// tenant's subject.
func ValidToken(token string) bool {
	if token == "" || len(token) > MaxTokenLen || token[0] == '-' || token[0] == '_' {
		return false
	}
	for _, r := range token {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}

	return true
}

// EventSubject builds "<root>.<scope>.<domain>.<kind>", validating every token
// so no segment can inject dots or wildcards. Trailing dots on root are trimmed.
func EventSubject(root, scope, domain, kind string) (string, error) {
	root = strings.TrimSuffix(strings.TrimSpace(root), ".")
	if root == "" || strings.ContainsAny(root, "*> \t\r\n") {
		return "", fmt.Errorf("nats: invalid subject root %q: %w", root, ErrInvalidToken)
	}
	for name, tok := range map[string]string{"scope": scope, "domain": domain, "kind": kind} {
		if !ValidToken(tok) {
			return "", fmt.Errorf("nats: invalid %s token %q: %w", name, tok, ErrInvalidToken)
		}
	}

	return root + "." + scope + "." + domain + "." + kind, nil
}

// ProtoHeaders returns standard metadata headers for a protobuf event message.
func ProtoHeaders(kind string) nats.Header {
	h := nats.Header{}
	h.Set(HeaderContentType, ContentTypeProto)
	if kind != "" {
		h.Set(HeaderEventKind, kind)
	}

	return h
}
