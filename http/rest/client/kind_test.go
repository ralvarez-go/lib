package client_test

import (
	"errors"
	"net/http"
	"testing"

	"go.ralva.dev/lib/errkind"

	"go.ralva.dev/lib/http/rest/client"
)

func TestMapStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status int
		kind   errkind.Kind
		ok     bool
	}{
		{http.StatusBadRequest, errkind.KindInvalid, true},
		{http.StatusUnprocessableEntity, errkind.KindInvalid, true},
		{http.StatusUnauthorized, errkind.KindUnauthenticated, true},
		{http.StatusForbidden, errkind.KindForbidden, true},
		{http.StatusNotFound, errkind.KindNotFound, true},
		{http.StatusConflict, errkind.KindConflict, true},
		{http.StatusPreconditionFailed, errkind.KindPrecondition, true},
		{http.StatusServiceUnavailable, errkind.KindUnavailable, true},
		{http.StatusOK, errkind.KindUnknown, false},
		{http.StatusInternalServerError, errkind.KindUnknown, false},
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
	if kind, ok := client.AsKind(apiErr); !ok || kind != errkind.KindNotFound {
		t.Errorf("AsKind(APIError 404) = %v, %v, want KindNotFound", kind, ok)
	}

	typed := errkind.New(errkind.KindConflict, errors.New("duplicate"))
	if kind, ok := client.AsKind(typed); !ok || kind != errkind.KindConflict {
		t.Errorf("AsKind(corekit) = %v, %v, want KindConflict", kind, ok)
	}

	if _, ok := client.AsKind(errors.New("plain")); ok {
		t.Error("AsKind(plain) reports a kind")
	}
	if _, ok := client.AsKind(errkind.New(errkind.KindUnknown, errors.New("x"))); ok {
		t.Error("AsKind(KindUnknown) reports a kind")
	}
}
