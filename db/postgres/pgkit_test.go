package pgkit_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/ralvarezdev/pgkit"
)

const sampleUUID = "0190a5b2-7c1e-7d3a-9f4b-1234567890ab"

func TestText(t *testing.T) {
	t.Parallel()

	got := pgkit.Text("hi")
	if !got.Valid || got.String != "hi" {
		t.Fatalf("Text = %+v", got)
	}
	if empty := pgkit.Text(""); !empty.Valid {
		t.Fatal("empty string must still be Valid")
	}
}

func TestUUID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		in    string
		valid bool
	}{
		{"valid", sampleUUID, true},
		{"empty", "", false},
		{"malformed", "not-a-uuid", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := pgkit.UUID(tc.in)
			if got.Valid != tc.valid {
				t.Fatalf("Valid = %v, want %v", got.Valid, tc.valid)
			}
			if !tc.valid && got != (pgtype.UUID{}) {
				t.Fatalf("invalid input must yield zero value, got %+v", got)
			}
		})
	}
}

func TestUUIDString(t *testing.T) {
	t.Parallel()

	if got := pgkit.UUIDString(pgkit.UUID(sampleUUID)); got != sampleUUID {
		t.Fatalf("round trip = %q", got)
	}
	if got := pgkit.UUIDString(pgtype.UUID{}); got != "" {
		t.Fatalf("invalid = %q, want empty", got)
	}
}

func TestOptUUID(t *testing.T) {
	t.Parallel()

	if pgkit.OptUUID(nil).Valid {
		t.Fatal("nil must be invalid")
	}
	s := sampleUUID
	if got := pgkit.OptUUID(&s); !got.Valid || got.String() != sampleUUID {
		t.Fatalf("OptUUID = %+v", got)
	}
}

func TestNullDecimal(t *testing.T) {
	t.Parallel()

	if pgkit.NullDecimal(decimal.Zero).Valid {
		t.Fatal("zero must be NULL")
	}
	d := decimal.RequireFromString("12.50")
	got := pgkit.NullDecimal(d)
	if !got.Valid || !got.Decimal.Equal(d) {
		t.Fatalf("NullDecimal = %+v", got)
	}
}

func TestMapNoRows(t *testing.T) {
	t.Parallel()

	notFound := errors.New("not found")
	if got := pgkit.MapNoRows(pgx.ErrNoRows, notFound, "op"); !errors.Is(got, notFound) {
		t.Fatalf("got %v, want notFound", got)
	}
	wrapped := errors.Join(pgx.ErrNoRows)
	if got := pgkit.MapNoRows(wrapped, notFound, "op"); !errors.Is(got, notFound) {
		t.Fatalf("wrapped ErrNoRows: got %v", got)
	}
	boom := errors.New("boom")
	got := pgkit.MapNoRows(boom, notFound, "load user")
	if !errors.Is(got, boom) || got.Error() != "load user: boom" {
		t.Fatalf("got %v", got)
	}
}

func TestMapRows(t *testing.T) {
	t.Parallel()

	got := pgkit.MapRows([]int{1, 2, 3}, strconv.Itoa)
	if len(got) != 3 || got[0] != "1" || got[2] != "3" {
		t.Fatalf("got %v", got)
	}
	if got := pgkit.MapRows([]int(nil), strconv.Itoa); got == nil || len(got) != 0 {
		t.Fatalf("nil input: got %#v, want empty non-nil", got)
	}
}
