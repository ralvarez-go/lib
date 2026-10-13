package client_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/ralvarezdev/corekit"

	"github.com/ralvarezdev/restkit/client"
)

func TestMapStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status int
		kind   corekit.Kind
		ok     bool
	}{
		{http.StatusBadRequest, corekit.KindInvalid, true},
		{http.StatusUnprocessableEntity, corekit.KindInvalid, true},
		{http.StatusUnauthorized, corekit.KindUnauthenticated, true},
		{http.StatusForbidden, corekit.KindForbidden, true},
		{http.StatusNotFound, corekit.KindNotFound, true},
		{http.StatusConflict, corekit.KindConflict, true},
		{http.StatusPreconditionFailed, corekit.KindPrecondition, true},
		{http.StatusServiceUnavailable, corekit.KindUnavailable, true},
		{http.StatusOK, corekit.KindUnknown, false},
		{http.StatusInternalServerError, corekit.KindUnknown, false},
	}
	for _, tc := range cases {
		kind, ok := client.MapStatus(tc.status)
		if kind != tc.kind || ok != tc.ok {
			t.Errorf("MapStatus(%d) = %v, %v; want %v, %v", tc.status, kind, ok, tc.kind, tc.ok)
		}
	}
}

func TestAsKind(t *testing.T) {
	t.Parallel()

	apiErr := &client.APIError{Status: http.StatusNotFound, Message: "no such record"}
	if kind, ok := client.AsKind(apiErr); !ok || kind != corekit.KindNotFound {
		t.Errorf("AsKind(APIError 404) = %v, %v, want KindNotFound", kind, ok)
	}

	typed := corekit.New(corekit.KindConflict, errors.New("duplicate"))
	if kind, ok := client.AsKind(typed); !ok || kind != corekit.KindConflict {
		t.Errorf("AsKind(corekit) = %v, %v, want KindConflict", kind, ok)
	}

	if _, ok := client.AsKind(errors.New("plain")); ok {
		t.Error("AsKind(plain) reports a kind")
	}
	if _, ok := client.AsKind(corekit.New(corekit.KindUnknown, errors.New("x"))); ok {
		t.Error("AsKind(KindUnknown) reports a kind")
	}
}
