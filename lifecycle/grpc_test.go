package lifecycle_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

type failingGRPC struct{ err error }

// fakeGRPC is a GRPCServer whose graceful stop can be made to hang.
type fakeGRPC struct {
	stopped      chan struct{}
	release      chan struct{}
	once         sync.Once
	gracefulHang bool
}

func newFakeGRPC(hang bool) *fakeGRPC {
	return &fakeGRPC{stopped: make(chan struct{}), release: make(chan struct{}), gracefulHang: hang}
}

func (f *fakeGRPC) Serve(ln net.Listener) error {
	<-f.stopped
	_ = ln.Close()
	return nil
}

func (f *fakeGRPC) GracefulStop() {
	if f.gracefulHang {
		<-f.release
	}
	f.Stop()
}

func (f *fakeGRPC) Stop() {
	f.once.Do(func() { close(f.stopped) })
	select {
	case <-f.release:
	default:
		close(f.release)
	}
}

func TestServeGRPCGracefulStop(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	addrCh := make(chan net.Addr, 1)
	done := make(chan error, 1)
	f := newFakeGRPC(false)
	go func() {
		done <- lifecycle.ServeGRPC(ctx, f, "127.0.0.1:0", lifecycle.Config{
			Logger: quiet(), OnListening: func(a net.Addr) { addrCh <- a },
		})
	}()
	recv(t, addrCh, "OnListening")
	cancel()
	if err := recv(t, done, "ServeGRPC"); err != nil {
		t.Fatal(err)
	}
}

func TestServeGRPCBindError(t *testing.T) {
	t.Parallel()
	occupied := newListener(t)
	defer occupied.Close()

	err := lifecycle.ServeGRPC(
		t.Context(),
		newFakeGRPC(false),
		occupied.Addr().String(),
		lifecycle.Config{Logger: quiet()},
	)
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("err = %v, want EADDRINUSE", err)
	}
}

func TestServeGRPCShutdownTimeoutForcesStop(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	addrCh := make(chan net.Addr, 1)
	done := make(chan error, 1)
	f := newFakeGRPC(true)
	go func() {
		done <- lifecycle.ServeGRPC(ctx, f, "127.0.0.1:0", lifecycle.Config{
			Logger: quiet(), ShutdownTimeout: 50 * time.Millisecond, OnListening: func(a net.Addr) { addrCh <- a },
		})
	}()
	recv(t, addrCh, "OnListening")
	cancel()
	if err := recv(t, done, "ServeGRPC"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}

func TestServeGRPCContextAlreadyCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := lifecycle.ServeGRPC(
		ctx,
		newFakeGRPC(false),
		"127.0.0.1:0",
		lifecycle.Config{Logger: quiet()},
	); err != nil {
		t.Fatal(err)
	}
	ln := newListener(t)
	if err := lifecycle.ServeGRPCListener(ctx, newFakeGRPC(false), ln, lifecycle.Config{Logger: quiet()}); err != nil {
		t.Fatal(err)
	}
}

func TestServeGRPCServeFailure(t *testing.T) {
	t.Parallel()
	ln := newListener(t)
	boom := errors.New("boom")
	err := lifecycle.ServeGRPCListener(t.Context(), failingGRPC{boom}, ln, lifecycle.Config{Logger: quiet()})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func (f failingGRPC) Serve(net.Listener) error { return f.err }
func (failingGRPC) GracefulStop()              {}
func (failingGRPC) Stop()                      {}
