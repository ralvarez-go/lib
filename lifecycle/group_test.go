package svckit_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"testing"

	"github.com/ralvarezdev/svckit"
)

func TestGroupFirstFailureCancelsSiblings(t *testing.T) {
	t.Parallel()
	g := svckit.NewGroup(t.Context())
	boom := errors.New("boom")

	sibling := make(chan error, 1)
	started := make(chan struct{})
	g.Go("sibling", func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		sibling <- context.Cause(ctx)
		return ctx.Err() // consequence of the cancel: must not be reported
	})
	<-started
	g.Go("db", func(context.Context) error { return boom })

	err := g.Wait()
	var se *svckit.ServiceError
	if !errors.As(err, &se) || se.Name != "db" {
		t.Fatalf("err = %v, want ServiceError for db", err)
	}
	if !errors.Is(err, boom) {
		t.Fatalf("err does not wrap boom: %v", err)
	}
	if c := <-sibling; !errors.Is(c, boom) {
		t.Fatalf("sibling cause = %v", c)
	}
	if svckit.ExitCode(err) != 1 {
		t.Fatalf("exit code = %d", svckit.ExitCode(err))
	}
}

func TestGroupCleanRun(t *testing.T) {
	t.Parallel()
	g := svckit.NewGroup(t.Context())
	g.Go("a", func(context.Context) error { return nil })
	g.Go("b", func(context.Context) error { return nil })
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestGroupParentCancelIsClean(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	g := svckit.NewGroup(ctx)
	g.Go("a", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	cancel()
	if err := g.Wait(); err != nil {
		t.Fatalf("Wait = %v, want nil", err)
	}
}

func TestGroupJoinsMultipleFailures(t *testing.T) {
	t.Parallel()
	g := svckit.NewGroup(t.Context())
	e1, e2 := errors.New("one"), errors.New("two")
	release := make(chan struct{})
	g.Go("first", func(context.Context) error { defer close(release); return e1 })
	g.Go("second", func(context.Context) error { <-release; return e2 })
	err := g.Wait()
	if !errors.Is(err, e1) || !errors.Is(err, e2) {
		t.Fatalf("err = %v, want both failures", err)
	}
}

func TestGroupSignalYieldsInterrupted(t *testing.T) {
	t.Parallel()
	ctx, stop := svckit.NotifyContext(t.Context(), syscall.SIGUSR1)
	defer stop()

	g := svckit.NewGroup(ctx)
	g.Go("a", func(ctx context.Context) error { <-ctx.Done(); return nil })
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	err := g.Wait()
	if !errors.Is(err, svckit.ErrInterrupted) || svckit.ExitCode(err) != 130 {
		t.Fatalf("err = %v, code %d", err, svckit.ExitCode(err))
	}
}

func TestGroupServersBindFailureStopsSibling(t *testing.T) {
	t.Parallel()
	occupied := newListener(t)
	defer occupied.Close()

	g := svckit.NewGroup(t.Context())
	up := make(chan struct{})
	g.Go("api", func(ctx context.Context) error {
		return svckit.Serve(ctx, &http.Server{Addr: "127.0.0.1:0"}, svckit.Config{
			Logger: quiet(), OnListening: func(net.Addr) { close(up) },
		})
	})
	<-up
	g.Go("metrics", func(ctx context.Context) error {
		return svckit.Serve(ctx, &http.Server{Addr: occupied.Addr().String()}, svckit.Config{Logger: quiet()})
	})
	err := g.Wait()
	var se *svckit.ServiceError
	if !errors.As(err, &se) || se.Name != "metrics" || !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("err = %v", err)
	}
}
