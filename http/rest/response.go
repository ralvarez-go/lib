package restkit

import "math"

// Response is the envelope returned by every endpoint. Successful responses
// carry Data (and Meta on lists); error responses carry Message and, for
// validation failures, Errors keyed by field.
type Response[T any] struct {
	Data    T                 `json:"data"`
	Meta    *Meta             `json:"meta,omitempty"`
	Errors  map[string]string `json:"errors,omitempty"`
	Message string            `json:"message,omitempty"`
	Status  int               `json:"status"`
}

// Meta is the list metadata. Offset-paginated endpoints set Total, Page,
// PerPage, TotalPages and Offset; cursor-paginated endpoints set NextCursor
// and HasMore instead. One shared shape, only the relevant fields are set.
//
// The int fields use omitempty, so a zero Total, Page, PerPage, TotalPages or
// Offset is omitted from the JSON rather than written as 0. Clients must treat
// a missing number as zero.
//
// The wire names are camelCase on purpose, unlike the snake_case bodies: that
// is the contract existing clients depend on, so do not change it.
//
//nolint:tagliatelle // wire format is deliberately camelCase
type Meta struct {
	NextCursor *string `json:"nextCursor,omitempty"`
	HasMore    *bool   `json:"hasMore,omitempty"`
	Total      int     `json:"total,omitempty"`
	Page       int     `json:"page,omitempty"`
	PerPage    int     `json:"perPage,omitempty"`
	TotalPages int     `json:"totalPages,omitempty"`
	Offset     int     `json:"offset,omitempty"`
}

// NewCursorMeta builds the metadata for a cursor-paginated page. next is nil
// on the last page.
func NewCursorMeta(next *string) *Meta {
	hasMore := next != nil

	return &Meta{NextCursor: next, HasMore: &hasMore}
}

// NewOffsetMeta builds the metadata for an offset-paginated page. page is
// 1-based. It never panics or overflows: a non-positive perPage yields zero
// TotalPages and Offset, a page below 1 yields a zero Offset (never negative),
// a negative total yields zero TotalPages, and an Offset that would exceed
// math.MaxInt saturates at math.MaxInt. Page, PerPage and Total are echoed as
// given.
//
// The lenient parsers (PageSize, PageNumber) fall back to the default for a
// bad value and PageSize clamps an over-max size to maxSize. The strict
// parsers (PageSizeStrict, PageNumberStrict) return an error instead, including
// for a size above maxSize, so over-max values never reach this function from
// them.
//
// Deprecated: no caller in the workspace builds offset-paginated responses; the
// services page by cursor (NewCursorMeta). Build the Meta literal directly if
// offset paging is needed.
func NewOffsetMeta(total, page, perPage int) *Meta {
	totalPages := 0
	if perPage > 0 && total > 0 {
		totalPages = total / perPage
		if total%perPage != 0 {
			totalPages++
		}
	}

	return &Meta{
		Total:      total,
		Page:       page,
		PerPage:    perPage,
		TotalPages: totalPages,
		Offset:     offsetOf(page, perPage),
	}
}

// offsetOf returns (page-1)*perPage, clamped to [0, math.MaxInt].
func offsetOf(page, perPage int) int {
	if page < 2 || perPage < 1 {
		return 0
	}
	if page-1 > math.MaxInt/perPage {
		return math.MaxInt
	}

	return (page - 1) * perPage
}
