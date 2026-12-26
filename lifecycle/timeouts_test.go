package lifecycle

import (
	"net/http"
	"testing"
	"time"
)

func TestTimeoutsApplyToFillsZeroFields(t *testing.T) {
	t.Parallel()

	srv := &http.Server{} //nolint:gosec // test verifies DefaultTimeouts fills zero ReadHeaderTimeout
	DefaultTimeouts().applyTo(srv)

	if srv.ReadHeaderTimeout != 10*time.Second ||
		srv.ReadTimeout != 30*time.Second ||
		srv.WriteTimeout != 60*time.Second ||
		srv.IdleTimeout != 120*time.Second {
		t.Fatalf("timeouts = %+v, want the defaults", srv)
	}
}

func TestTimeoutsApplyToRespectsExisting(t *testing.T) {
	t.Parallel()

	srv := &http.Server{ReadHeaderTimeout: time.Second}
	DefaultTimeouts().applyTo(srv)

	if srv.ReadHeaderTimeout != time.Second {
		t.Errorf("ReadHeaderTimeout = %s, want the server's own 1s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 30*time.Second {
		t.Errorf("ReadTimeout = %s, want the default filled in", srv.ReadTimeout)
	}
}

func TestZeroTimeoutsLeaveServerUntouched(t *testing.T) {
	t.Parallel()

	srv := &http.Server{} //nolint:gosec // test verifies zero Timeouts leaves server untouched
	Timeouts{}.applyTo(srv)

	if srv.ReadHeaderTimeout != 0 || srv.ReadTimeout != 0 || srv.WriteTimeout != 0 || srv.IdleTimeout != 0 {
		t.Fatalf("zero Timeouts changed the server: %+v", srv)
	}
}
