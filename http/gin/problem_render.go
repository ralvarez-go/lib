package ginkit

import (
	"fmt"
	"net/http"

	"github.com/ralvarezdev/restkit/problem"
)

// problemRender is a gin render.Render writing a problem+json body.
type problemRender struct {
	p problem.Problem
}

// Render implements render.Render.
func (r problemRender) Render(w http.ResponseWriter) error {
	r.WriteContentType(w)
	body, err := r.p.MarshalJSON()
	if err != nil {
		return fmt.Errorf("ginkit: render problem: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("ginkit: write problem: %w", err)
	}

	return nil
}

// WriteContentType implements render.Render.
func (problemRender) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", problem.ContentType)
}
