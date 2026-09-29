package restkit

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
// 1-based; a non-positive perPage yields zero TotalPages.
func NewOffsetMeta(total, page, perPage int) *Meta {
	totalPages := 0
	if perPage > 0 {
		totalPages = (total + perPage - 1) / perPage
	}

	return &Meta{
		Total:      total,
		Page:       page,
		PerPage:    perPage,
		TotalPages: totalPages,
		Offset:     (page - 1) * perPage,
	}
}
