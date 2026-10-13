package corekit

// The Kind class set. The zero value is [KindUnknown], so an unclassified
// error is safe by default.
const (
	// KindUnknown is a failure the caller did not classify.
	KindUnknown Kind = iota
	// KindNotFound is a missing record.
	KindNotFound
	// KindInvalid is a broken domain rule or an unusable reference.
	KindInvalid
	// KindConflict is a duplicate name, alias or unique constraint.
	KindConflict
	// KindForbidden is an attempt to change a read-only record.
	KindForbidden
	// KindUnauthenticated is a rejected token.
	KindUnauthenticated
	// KindUnavailable is a failure to reach a dependency.
	KindUnavailable
	// KindPrecondition is a write refused because the resource changed since it
	// was read (a failed optimistic-concurrency precondition).
	KindPrecondition
)

// The HTTP statuses the classes map to. Named literals so the root stays free
// of net/http.
const (
	statusNotFound           = 404
	statusUnprocessable      = 422
	statusConflict           = 409
	statusForbidden          = 403
	statusUnauthenticated    = 401
	statusServiceUnavailable = 503
	statusPreconditionFailed = 412
	statusInternal           = 500
)

// Kind classifies a failure so every transport can map it once: an HTTP
// status, a gRPC code, or an MCP tool-error message.
type Kind uint8

// Class carries the transport-neutral facts of a [Kind]: its stable name, the
// REST status, the default client/agent message, and whether a retry can help.
type Class struct {
	// Name is the stable machine name, e.g. "not_found".
	Name string
	// DefaultMessage is the safe client/agent text when there is no detail.
	DefaultMessage string
	// HTTPStatus is the status a REST problem uses.
	HTTPStatus int
	// Kind is the class's own kind.
	Kind Kind
	// Retryable reports whether a read-only caller may retry the call.
	Retryable bool
}

// ClassOf returns the [Class] of k. An unknown or out-of-range Kind returns
// the KindUnknown class, so a mapper never panics on an unclassified error.
func ClassOf(k Kind) Class {
	switch k { //nolint:exhaustive // the default arm covers the unknown class
	case KindNotFound:
		return Class{Kind: k, Name: "not_found", HTTPStatus: statusNotFound, DefaultMessage: "not found"}
	case KindInvalid:
		return Class{
			Kind:           k,
			Name:           "invalid",
			HTTPStatus:     statusUnprocessable,
			DefaultMessage: "validation failed",
		}
	case KindConflict:
		return Class{Kind: k, Name: "conflict", HTTPStatus: statusConflict, DefaultMessage: "already exists"}
	case KindForbidden:
		return Class{Kind: k, Name: "forbidden", HTTPStatus: statusForbidden, DefaultMessage: "forbidden"}
	case KindUnauthenticated:
		return Class{
			Kind:           k,
			Name:           "unauthenticated",
			HTTPStatus:     statusUnauthenticated,
			DefaultMessage: "unauthenticated",
		}
	case KindUnavailable:
		return Class{
			Kind:           k,
			Name:           "unavailable",
			HTTPStatus:     statusServiceUnavailable,
			DefaultMessage: "a dependency is unavailable",
			Retryable:      true,
		}
	case KindPrecondition:
		return Class{
			Kind:           k,
			Name:           "precondition_failed",
			HTTPStatus:     statusPreconditionFailed,
			DefaultMessage: "the resource changed since it was read",
		}
	default:
		return Class{
			Kind:           KindUnknown,
			Name:           "unknown",
			HTTPStatus:     statusInternal,
			DefaultMessage: "internal error",
		}
	}
}

// HTTPStatus is [ClassOf](k).HTTPStatus.
func (k Kind) HTTPStatus() int { return ClassOf(k).HTTPStatus }

// DefaultMessage is [ClassOf](k).DefaultMessage.
func (k Kind) DefaultMessage() string { return ClassOf(k).DefaultMessage }

// Retryable is [ClassOf](k).Retryable.
func (k Kind) Retryable() bool { return ClassOf(k).Retryable }

// String returns the Kind's stable machine name, e.g. "not_found".
func (k Kind) String() string { return ClassOf(k).Name }
