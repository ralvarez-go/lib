package lifecycle

import (
	"context"
	"fmt"
	"net/http"
)

// Probe checks that a server answers 200 on url, for a container healthcheck
// subcommand (`app healthcheck`) that has no client to ask. Bound it with ctx:
// a probe without a deadline hangs as long as the server does.
//
// The server being unreachable, a non-200 status and a redirect are all errors,
// so a healthcheck never reports healthy for a proxy's login page.
func Probe(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return fmt.Errorf("lifecycle: build probe request: %w", err)
	}

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("lifecycle: probe %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("lifecycle: probe %s: status %d", url, resp.StatusCode)
	}

	return nil
}
