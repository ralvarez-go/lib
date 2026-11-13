// Package problem implements RFC 9457 problem details (which obsoletes
// RFC 7807): the application/problem+json error body.
package problem

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
)

// ContentType is the media type of a problem details body.
const ContentType = "application/problem+json"

// TypeAboutBlank is the default problem type: the problem has no semantics
// beyond the HTTP status.
const TypeAboutBlank = "about:blank"

// errorsKey is the extension member that carries per-field validation
// failures. Its shape is application-defined; this package supports a field
// map (WithErrors) and a list of FieldError (WithFieldErrors).
const errorsKey = "errors"

// CorrelationIDKey is the extension member that carries the request
// correlation id, so a client can quote it when reporting a failure.
const CorrelationIDKey = "correlation_id"

// ServerErrorDetail replaces the detail of a 5xx problem in RedactServerError
// so internal error text never reaches the client (RFC 9457 section 5).
const ServerErrorDetail = "An unexpected error occurred. Quote the correlation id when reporting it."

// standardMembers are the members RFC 9457 defines; everything else is an
// extension.
var standardMembers = map[string]struct{}{
	"type": {}, "title": {}, "status": {}, "detail": {}, "instance": {},
}

// FieldError is one entry of the "errors" extension in list form. Pointer is a
// JSON Pointer (RFC 6901) to the offending request member, as in the
// RFC 9457 validation example.
type FieldError struct {
	Pointer string `json:"pointer"`
	Title   string `json:"title,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Problem is an RFC 9457 problem details object. Extension members live in
// Ext and are flattened into the top-level object on the wire.
//
//nolint:errname // implements error but is the RFC 9457 object; the name is the standard term
type Problem struct {
	// Ext holds extension members (for example "errors" or "correlation_id").
	// A key that collides with a standard member is ignored when encoding.
	Ext      map[string]any `json:"-"`
	Type     string         `json:"type,omitempty"`
	Title    string         `json:"title,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	Instance string         `json:"instance,omitempty"`
	// Status must equal the HTTP status of the response.
	Status int `json:"status,omitempty"`
}

// FromStatus builds a problem of type about:blank whose title is the standard
// HTTP status text, as RFC 9457 recommends when there is no specific type.
func FromStatus(status int, detail string) Problem {
	return Problem{
		Type:   TypeAboutBlank,
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	}
}

// WithExt returns a copy of p with the extension member key set to value.
func (p Problem) WithExt(key string, value any) Problem {
	ext := make(map[string]any, len(p.Ext)+1)
	maps.Copy(ext, p.Ext)
	ext[key] = value
	p.Ext = ext

	return p
}

// WithErrors returns a copy of p carrying per-field failures in the "errors"
// extension member.
func (p Problem) WithErrors(fields map[string]string) Problem {
	return p.WithExt(errorsKey, fields)
}

// WithFieldErrors returns a copy of p carrying per-field failures as a list in
// the "errors" extension member.
func (p Problem) WithFieldErrors(errs []FieldError) Problem {
	return p.WithExt(errorsKey, errs)
}

// WithCorrelationID returns a copy of p carrying id in the "correlation_id"
// extension member. An empty id leaves p unchanged.
func (p Problem) WithCorrelationID(id string) Problem {
	if id == "" {
		return p
	}

	return p.WithExt(CorrelationIDKey, id)
}

// CorrelationID returns the "correlation_id" extension member, or "" when it
// is absent or not a string.
func (p Problem) CorrelationID() string {
	id, _ := p.Ext[CorrelationIDKey].(string)

	return id
}

// RedactServerError returns p with its detail replaced by ServerErrorDetail
// when the status is 5xx and debug is false. Client errors and debug builds
// pass through unchanged.
func (p Problem) RedactServerError(debug bool) Problem {
	if debug || p.Status < http.StatusInternalServerError {
		return p
	}
	p.Detail = ServerErrorDetail

	return p
}

// FieldErrors returns the per-field failures from the "errors" extension
// member when it is in list form, or nil when it is absent or not a list of
// FieldError. It also decodes the list from a problem read off the wire.
func (p Problem) FieldErrors() []FieldError {
	switch v := p.Ext[errorsKey].(type) {
	case []FieldError:
		return v
	case []any:
		out := make([]FieldError, 0, len(v))
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil
			}
			var fe FieldError
			fe.Pointer, _ = m["pointer"].(string)
			fe.Title, _ = m["title"].(string)
			fe.Detail, _ = m["detail"].(string)
			out = append(out, fe)
		}

		return out
	default:
		return nil
	}
}

// Fields returns the per-field failures from the "errors" extension member,
// or nil when it is absent or not a field map.
func (p Problem) Fields() map[string]string {
	switch v := p.Ext[errorsKey].(type) {
	case map[string]string:
		return v
	case map[string]any:
		out := make(map[string]string, len(v))
		for k, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil
			}
			out[k] = s
		}

		return out
	default:
		return nil
	}
}

// Error implements error so a decoded problem can be returned directly.
func (p Problem) Error() string {
	msg := p.Detail
	if msg == "" {
		msg = p.Title
	}

	return fmt.Sprintf("problem: %d: %s", p.Status, msg)
}

// MarshalJSON encodes the standard members followed by the extension members
// in sorted key order.
func (p Problem) MarshalJSON() ([]byte, error) {
	type plain Problem
	base, err := json.Marshal(plain(p))
	if err != nil {
		return nil, fmt.Errorf("problem: marshal: %w", err)
	}

	keys := make([]string, 0, len(p.Ext))
	for k := range p.Ext {
		if _, reserved := standardMembers[k]; !reserved {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return base, nil
	}
	slices.Sort(keys)

	var buf bytes.Buffer
	buf.Write(base[:len(base)-1]) // drop the closing brace
	for _, k := range keys {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		name, err := json.Marshal(k)
		if err != nil {
			return nil, fmt.Errorf("problem: marshal extension name: %w", err)
		}
		value, err := json.Marshal(p.Ext[k])
		if err != nil {
			return nil, fmt.Errorf("problem: marshal extension %q: %w", k, err)
		}
		buf.Write(name)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')

	return buf.Bytes(), nil
}

// UnmarshalJSON decodes the standard members and keeps every other member in
// Ext, since RFC 9457 requires consumers to ignore extensions they do not
// recognize rather than reject them.
func (p *Problem) UnmarshalJSON(data []byte) error {
	type plain Problem
	var base plain
	if err := json.Unmarshal(data, &base); err != nil {
		return fmt.Errorf("problem: unmarshal: %w", err)
	}

	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		return fmt.Errorf("problem: unmarshal extensions: %w", err)
	}
	base.Ext = nil
	for k, v := range all {
		if _, reserved := standardMembers[k]; reserved {
			continue
		}
		if base.Ext == nil {
			base.Ext = make(map[string]any)
		}
		base.Ext[k] = v
	}

	*p = Problem(base)

	return nil
}
