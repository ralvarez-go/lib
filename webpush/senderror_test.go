package webpush_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/ralvarezdev/webpush"
)

func TestSendErrorClassification(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err           error
		name          string
		status        int
		wantPermanent bool
	}{
		{name: "network", err: errors.New("connection reset"), wantPermanent: false},
		{name: "429", status: http.StatusTooManyRequests, err: errors.New("x"), wantPermanent: false},
		{name: "500", status: http.StatusInternalServerError, err: errors.New("x"), wantPermanent: false},
		{name: "503", status: http.StatusServiceUnavailable, err: errors.New("x"), wantPermanent: false},
		{name: "408", status: http.StatusRequestTimeout, err: errors.New("x"), wantPermanent: false},
		{name: "400", status: http.StatusBadRequest, err: errors.New("x"), wantPermanent: true},
		{name: "401", status: http.StatusUnauthorized, err: errors.New("x"), wantPermanent: true},
		{name: "403", status: http.StatusForbidden, err: errors.New("x"), wantPermanent: true},
		{name: "413", status: http.StatusRequestEntityTooLarge, err: errors.New("x"), wantPermanent: true},
		{name: "410 gone", status: http.StatusGone, err: webpush.ErrSubscriptionGone, wantPermanent: true},
		{name: "forbidden endpoint", err: webpush.ErrEndpointForbidden, wantPermanent: true},
		{name: "payload too large", err: fmt.Errorf("wrap: %w", webpush.ErrPayloadTooLarge), wantPermanent: true},
		{name: "invalid endpoint", err: webpush.ErrInvalidEndpoint, wantPermanent: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var err error = &webpush.SendError{StatusCode: tc.status, Err: tc.err}
			err = fmt.Errorf("outer: %w", err)

			var se *webpush.SendError
			if !errors.As(err, &se) {
				t.Fatal("errors.As did not find *SendError")
			}
			if got := se.Permanent(); got != tc.wantPermanent {
				t.Errorf("Permanent() = %v, want %v", got, tc.wantPermanent)
			}
			if se.Temporary() == tc.wantPermanent {
				t.Errorf("Temporary() = %v, want it opposite of Permanent()", se.Temporary())
			}
			if !errors.Is(err, tc.err) {
				t.Errorf("errors.Is(err, cause) = false, want true")
			}
		})
	}
}
