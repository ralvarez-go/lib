package pgkit_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/ralvarezdev/corekit"
	"github.com/shopspring/decimal"

	"github.com/ralvarezdev/pgkit"
	"github.com/ralvarezdev/pgkit/pgerr"
)

const sampleUUID = "0190a5b2-7c1e-7d3a-9f4b-1234567890ab"

type fakeUUID [16]byte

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

func TestOptTextAndTextPtr(t *testing.T) {
	t.Parallel()

	if got := pgkit.OptText(nil); got.Valid {
		t.Fatalf("OptText(nil) = %+v, want NULL", got)
	}
	s := "hi"
	got := pgkit.OptText(&s)
	if !got.Valid || got.String != "hi" {
		t.Fatalf("OptText(&hi) = %+v", got)
	}
	if p := pgkit.TextPtr(got); p == nil || *p != "hi" {
		t.Fatalf("TextPtr round trip = %v", p)
	}
	if p := pgkit.TextPtr(pgtype.Text{}); p != nil {
		t.Fatalf("TextPtr(NULL) = %v, want nil", *p)
	}
}

func TestTimestamptzHelpers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	if got := pgkit.Timestamptz(now); !got.Valid || !got.Time.Equal(now) {
		t.Fatalf("Timestamptz = %+v", got)
	}
	if got := pgkit.Timestamptz(time.Time{}); !got.Valid {
		t.Fatal("a zero time must stay a valid value; NULL is spelled OptTimestamptz(nil)")
	}
	if got := pgkit.OptTimestamptz(nil); got.Valid {
		t.Fatalf("OptTimestamptz(nil) = %+v, want NULL", got)
	}
	got := pgkit.OptTimestamptz(&now)
	if p := pgkit.TimePtr(got); p == nil || !p.Equal(now) {
		t.Fatalf("TimePtr round trip = %v", p)
	}
	if p := pgkit.TimePtr(pgtype.Timestamptz{}); p != nil {
		t.Fatalf("TimePtr(NULL) = %v, want nil", *p)
	}
}

func TestUUIDOf(t *testing.T) {
	t.Parallel()
	id := fakeUUID{1, 2, 3}
	got := pgkit.UUIDOf(id)
	if !got.Valid || got.Bytes != [16]byte(id) {
		t.Fatalf("UUIDOf = %+v", got)
	}
}

func TestOptUUIDOf(t *testing.T) {
	t.Parallel()
	if got := pgkit.OptUUIDOf[fakeUUID](nil); got.Valid {
		t.Fatalf("nil -> %+v, want NULL", got)
	}
	id := fakeUUID{9}
	if got := pgkit.OptUUIDOf(&id); !got.Valid || got.Bytes != [16]byte(id) {
		t.Fatalf("OptUUIDOf = %+v", got)
	}
}

func TestUUIDPtr(t *testing.T) {
	t.Parallel()
	if got := pgkit.UUIDPtr[fakeUUID](pgtype.UUID{}); got != nil {
		t.Fatalf("NULL -> %v, want nil", got)
	}
	id := fakeUUID{7}
	got := pgkit.UUIDPtr[fakeUUID](pgkit.UUIDOf(id))
	if got == nil || *got != id {
		t.Fatalf("UUIDPtr = %v, want %v", got, id)
	}
}

func TestDateHelpers(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	if d := pgkit.Date(day); !d.Valid || !d.Time.Equal(day) {
		t.Errorf("Date = %+v", d)
	}
	if d := pgkit.OptDate(nil); d.Valid {
		t.Errorf("OptDate(nil) = %+v, want NULL", d)
	}
	if d := pgkit.OptDate(&day); !d.Valid || !d.Time.Equal(day) {
		t.Errorf("OptDate = %+v", d)
	}
	if pgkit.DatePtr(pgtype.Date{}) != nil {
		t.Error("DatePtr(NULL) != nil")
	}
	if got := pgkit.DatePtr(pgkit.Date(day)); got == nil || !got.Equal(day) {
		t.Errorf("DatePtr = %v", got)
	}
	if got := pgkit.DateVal(pgtype.Date{}); !got.IsZero() {
		t.Errorf("DateVal(NULL) = %v, want zero", got)
	}
	if got := pgkit.DateVal(pgkit.Date(day)); !got.Equal(day) {
		t.Errorf("DateVal = %v", got)
	}
}

func TestMapErr(t *testing.T) {
	t.Parallel()

	if err := pgkit.MapErr(nil, "get"); err != nil {
		t.Fatalf("MapErr(nil) = %v, want nil", err)
	}

	notFound := pgkit.MapErr(pgx.ErrNoRows, "get account")
	if !errors.Is(notFound, corekit.ErrNotFound) {
		t.Errorf("MapErr(ErrNoRows) = %v, want corekit.ErrNotFound", notFound)
	}
	if kind, ok := corekit.KindOf(notFound); !ok || kind != corekit.KindNotFound {
		t.Errorf("KindOf(MapErr(ErrNoRows)) = %v, %v", kind, ok)
	}

	conflict := pgkit.MapErr(&pgconn.PgError{Code: pgerr.UniqueViolation}, "insert account")
	if !errors.Is(conflict, corekit.ErrConflict) {
		t.Errorf("MapErr(unique) = %v, want corekit.ErrConflict", conflict)
	}

	plain := errors.New("boom")
	wrapped := pgkit.MapErr(plain, "get account")
	if !errors.Is(wrapped, plain) || wrapped.Error() != "get account: boom" {
		t.Errorf("MapErr(plain) = %v, want it wrapped with op", wrapped)
	}
	if _, ok := corekit.KindOf(wrapped); ok {
		t.Errorf("a plain error must stay unclassified, got a corekit kind")
	}
}
