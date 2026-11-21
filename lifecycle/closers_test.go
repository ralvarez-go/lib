package lifecycle_test

import (
	"slices"
	"testing"

	"go.ralva.dev/lib/lifecycle"
)

func TestClosersRunInReverseOrder(t *testing.T) {
	t.Parallel()
	var (
		order []string
		stack lifecycle.Closers
	)
	for _, name := range []string{"pool", "valkey", "bus"} {
		stack.Add(func() { order = append(order, name) })
	}
	stack.CloseAll()
	if want := []string{"bus", "valkey", "pool"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	stack.CloseAll()
	if len(order) != 3 {
		t.Fatalf("a second CloseAll ran %d funcs, want none", len(order)-3)
	}
}

func TestClosersReleaseDisarmsTheRollback(t *testing.T) {
	t.Parallel()
	var (
		order []string
		stack lifecycle.Closers
	)
	stack.Add(func() { order = append(order, "first") })
	stack.Add(func() { order = append(order, "second") })
	closeFn := stack.Release()
	stack.CloseAll()
	if len(order) != 0 {
		t.Fatalf("the rollback still owns the funcs after Release: %v", order)
	}
	closeFn()
	closeFn()
	if want := []string{"second", "first"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestClosersRollbackOnAnEarlyReturn(t *testing.T) {
	t.Parallel()
	var closed []string
	build := func(fail bool) func() {
		var stack lifecycle.Closers
		defer stack.CloseAll()
		stack.Add(func() { closed = append(closed, "store") })
		if fail {
			return nil
		}
		stack.Add(func() { closed = append(closed, "bus") })
		return stack.Release()
	}
	if got := build(true); got != nil {
		t.Fatal("the failure path returns no release func")
	}
	if want := []string{"store"}; !slices.Equal(closed, want) {
		t.Fatalf("closed = %v, want %v", closed, want)
	}
	closeFn := build(false)
	if len(closed) != 1 {
		t.Fatalf("the success path released on the way out: %v", closed)
	}
	closeFn()
	if want := []string{"store", "bus", "store"}; !slices.Equal(closed, want) {
		t.Fatalf("closed = %v, want %v", closed, want)
	}
}

func TestServerProtocolsAllowHTTP1AndCleartextHTTP2(t *testing.T) {
	t.Parallel()
	protocols := lifecycle.ServerProtocols()
	if !protocols.HTTP1() {
		t.Error("HTTP/1.1 is off")
	}
	if protocols.HTTP2() {
		t.Error("TLS HTTP/2 is on; the listener speaks cleartext")
	}
	if !protocols.UnencryptedHTTP2() {
		t.Error("cleartext HTTP/2 is off, so a gRPC client cannot reach the handler")
	}
	if got := protocols.String(); got == "" {
		t.Error("String is empty; http.Server logs it")
	}
}
