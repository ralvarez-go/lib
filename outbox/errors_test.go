package outbox_test

import (
	"errors"
	"fmt"
	"testing"

	"go.ralva.dev/lib/outbox"
)

type classified struct{ permanent bool }

func (c classified) Error() string     { return "classified" }
func (c classified) IsPermanent() bool { return c.permanent }

func TestPermanent(t *testing.T) {
	t.Parallel()

	cause := errors.New("boom")
	err := outbox.Permanent(cause)

	if !outbox.IsPermanent(err) {
		t.Fatal("a Permanent error must be permanent")
	}
	if !errors.Is(err, cause) {
		t.Fatal("Permanent must unwrap to its cause")
	}
	if err.Error() != "boom" {
		t.Fatalf("Error() = %q, want the cause's text", err.Error())
	}
	if outbox.Permanent(nil) != nil {
		t.Fatal("Permanent(nil) must stay nil")
	}
}

func TestIsPermanentWalksTheChain(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf("publish: %w", outbox.Permanent(errors.New("x")))
	if !outbox.IsPermanent(wrapped) {
		t.Fatal("a wrapped Permanent must be found")
	}
	if !outbox.IsPermanent(fmt.Errorf("send: %w", classified{permanent: true})) {
		t.Fatal("any error with IsPermanent() == true classifies, as email and webpush do")
	}
	if outbox.IsPermanent(classified{permanent: false}) {
		t.Fatal("IsPermanent() == false is transient")
	}
	if outbox.IsPermanent(errors.New("plain")) || outbox.IsPermanent(nil) {
		t.Fatal("plain and nil errors are transient")
	}
}

func TestErrNotInTx(t *testing.T) {
	t.Parallel()

	if !errors.Is(fmt.Errorf("append: %w", outbox.ErrNotInTx), outbox.ErrNotInTx) {
		t.Fatal("ErrNotInTx must be matchable with errors.Is")
	}
}

func TestOutcomeString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		outcome outbox.Outcome
		want    string
	}{
		{outbox.Done, "done"},
		{outbox.Failed, "failed"},
		{outbox.Outcome(0), "unknown"},
		{outbox.Outcome(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.outcome.String(); got != c.want {
			t.Errorf("Outcome(%d).String() = %q, want %q", c.outcome, got, c.want)
		}
	}
}
