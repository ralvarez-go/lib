package postgres_test

import (
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	postgres "go.ralva.dev/lib/db/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"go.ralva.dev/lib/errkind"
)

const sampleUUID = "0190a5b2-7c1e-7d3a-9f4b-1234567890ab"

type fakeUUID [16]byte

func TestText(t *testing.T) {
	t.Parallel()

	got := postgres.Text("hi")
	if !got.Valid || got.String != "hi" {
		t.Fatalf("Text = %+v", got)
	}
	if empty := postgres.Text(""); !empty.Valid {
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

			got := postgres.UUID(tc.in)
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

	if got := postgres.UUIDString(postgres.UUID(sampleUUID)); got != sampleUUID {
		t.Fatalf("round trip = %q", got)
	}
	if got := postgres.UUIDString(pgtype.UUID{}); got != "" {
		t.Fatalf("invalid = %q, want empty", got)
	}
}

func TestOptUUID(t *testing.T) {
	t.Parallel()

	if postgres.OptUUID(nil).Valid {
		t.Fatal("nil must be invalid")
	}
	s := sampleUUID
	if got := postgres.OptUUID(&s); !got.Valid || got.String() != sampleUUID {
		t.Fatalf("OptUUID = %+v", got)
	}
}

func TestNullDecimal(t *testing.T) {
	t.Parallel()

	if postgres.NullDecimal(decimal.Zero).Valid {
		t.Fatal("zero must be NULL")
	}
	d := decimal.RequireFromString("12.50")
	got := postgres.NullDecimal(d)
	if !got.Valid || !got.Decimal.Equal(d) {
		t.Fatalf("NullDecimal = %+v", got)
	}
}

func TestMapNoRows(t *testing.T) {
	t.Parallel()

	notFound := errors.New("not found")
	if got := postgres.MapNoRows(pgx.ErrNoRows, notFound, "op"); !errors.Is(got, notFound) {
		t.Fatalf("got %v, want notFound", got)
	}
	wrapped := errors.Join(pgx.ErrNoRows)
	if got := postgres.MapNoRows(wrapped, notFound, "op"); !errors.Is(got, notFound) {
		t.Fatalf("wrapped ErrNoRows: got %v", got)
	}
	boom := errors.New("boom")
	got := postgres.MapNoRows(boom, notFound, "load user")
	if !errors.Is(got, boom) || got.Error() != "load user: boom" {
		t.Fatalf("got %v", got)
	}
}

func TestMapConflict(t *testing.T) {
	t.Parallel()

	conflict := errors.New("conflict")
	if got := postgres.MapConflict(nil, conflict, "insert"); got != nil {
		t.Fatalf("MapConflict(nil) = %v, want nil", got)
	}
	unique := &pgconn.PgError{Code: postgres.UniqueViolation}
	if got := postgres.MapConflict(unique, conflict, "insert"); !errors.Is(got, conflict) {
		t.Fatalf("MapConflict(unique) = %v, want conflict", got)
	}
	if got := postgres.MapConflict(fmt.Errorf("wrap: %w", unique), conflict, "insert"); !errors.Is(got, conflict) {
		t.Fatalf("MapConflict(wrapped unique) = %v, want conflict", got)
	}
	boom := errors.New("boom")
	got := postgres.MapConflict(boom, conflict, "insert account")
	if !errors.Is(got, boom) || got.Error() != "insert account: boom" {
		t.Fatalf("MapConflict(plain) = %v", got)
	}
}

func TestMapRows(t *testing.T) {
	t.Parallel()

	got := postgres.MapRows([]int{1, 2, 3}, strconv.Itoa)
	if len(got) != 3 || got[0] != "1" || got[2] != "3" {
		t.Fatalf("got %v", got)
	}
	if got := postgres.MapRows([]int(nil), strconv.Itoa); got == nil || len(got) != 0 {
		t.Fatalf("nil input: got %#v, want empty non-nil", got)
	}
}

func TestOptTextAndTextPtr(t *testing.T) {
	t.Parallel()

	if got := postgres.OptText(nil); got.Valid {
		t.Fatalf("OptText(nil) = %+v, want NULL", got)
	}
	s := "hi"
	got := postgres.OptText(&s)
	if !got.Valid || got.String != "hi" {
		t.Fatalf("OptText(&hi) = %+v", got)
	}
	if p := postgres.TextPtr(got); p == nil || *p != "hi" {
		t.Fatalf("TextPtr round trip = %v", p)
	}
	if p := postgres.TextPtr(pgtype.Text{}); p != nil {
		t.Fatalf("TextPtr(NULL) = %v, want nil", *p)
	}
}

func TestTimestamptzHelpers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	if got := postgres.Timestamptz(now); !got.Valid || !got.Time.Equal(now) {
		t.Fatalf("Timestamptz = %+v", got)
	}
	if got := postgres.Timestamptz(time.Time{}); !got.Valid {
		t.Fatal("a zero time must stay a valid value; NULL is spelled OptTimestamptz(nil)")
	}
	if got := postgres.OptTimestamptz(nil); got.Valid {
		t.Fatalf("OptTimestamptz(nil) = %+v, want NULL", got)
	}
	got := postgres.OptTimestamptz(&now)
	if p := postgres.TimePtr(got); p == nil || !p.Equal(now) {
		t.Fatalf("TimePtr round trip = %v", p)
	}
	if p := postgres.TimePtr(pgtype.Timestamptz{}); p != nil {
		t.Fatalf("TimePtr(NULL) = %v, want nil", *p)
	}
}

func TestUUIDOf(t *testing.T) {
	t.Parallel()
	id := fakeUUID{1, 2, 3}
	got := postgres.UUIDOf(id)
	if !got.Valid || got.Bytes != [16]byte(id) {
		t.Fatalf("UUIDOf = %+v", got)
	}
}

func TestOptUUIDOf(t *testing.T) {
	t.Parallel()
	if got := postgres.OptUUIDOf[fakeUUID](nil); got.Valid {
		t.Fatalf("nil -> %+v, want NULL", got)
	}
	id := fakeUUID{9}
	if got := postgres.OptUUIDOf(&id); !got.Valid || got.Bytes != [16]byte(id) {
		t.Fatalf("OptUUIDOf = %+v", got)
	}
}

func TestUUIDPtr(t *testing.T) {
	t.Parallel()
	if got := postgres.UUIDPtr[fakeUUID](pgtype.UUID{}); got != nil {
		t.Fatalf("NULL -> %v, want nil", got)
	}
	id := fakeUUID{7}
	got := postgres.UUIDPtr[fakeUUID](postgres.UUIDOf(id))
	if got == nil || *got != id {
		t.Fatalf("UUIDPtr = %v, want %v", got, id)
	}
}

func TestDateHelpers(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	if d := postgres.Date(day); !d.Valid || !d.Time.Equal(day) {
		t.Errorf("Date = %+v", d)
	}
	if d := postgres.OptDate(nil); d.Valid {
		t.Errorf("OptDate(nil) = %+v, want NULL", d)
	}
	if d := postgres.OptDate(&day); !d.Valid || !d.Time.Equal(day) {
		t.Errorf("OptDate = %+v", d)
	}
	if postgres.DatePtr(pgtype.Date{}) != nil {
		t.Error("DatePtr(NULL) != nil")
	}
	if got := postgres.DatePtr(postgres.Date(day)); got == nil || !got.Equal(day) {
		t.Errorf("DatePtr = %v", got)
	}
	if got := postgres.DateVal(pgtype.Date{}); !got.IsZero() {
		t.Errorf("DateVal(NULL) = %v, want zero", got)
	}
	if got := postgres.DateVal(postgres.Date(day)); !got.Equal(day) {
		t.Errorf("DateVal = %v", got)
	}
}

func TestMapErr(t *testing.T) {
	t.Parallel()

	if err := postgres.MapErr(nil, "get"); err != nil {
		t.Fatalf("MapErr(nil) = %v, want nil", err)
	}

	notFound := postgres.MapErr(pgx.ErrNoRows, "get account")
	if !errors.Is(notFound, errkind.ErrNotFound) {
		t.Errorf("MapErr(ErrNoRows) = %v, want errkind.ErrNotFound", notFound)
	}
	if kind, ok := errkind.KindOf(notFound); !ok || kind != errkind.KindNotFound {
		t.Errorf("KindOf(MapErr(ErrNoRows)) = %v, %v", kind, ok)
	}

	conflict := postgres.MapErr(&pgconn.PgError{Code: postgres.UniqueViolation}, "insert account")
	if !errors.Is(conflict, errkind.ErrConflict) {
		t.Errorf("MapErr(unique) = %v, want errkind.ErrConflict", conflict)
	}

	plain := errors.New("boom")
	wrapped := postgres.MapErr(plain, "get account")
	if !errors.Is(wrapped, plain) || wrapped.Error() != "get account: boom" {
		t.Errorf("MapErr(plain) = %v, want it wrapped with op", wrapped)
	}
	if _, ok := errkind.KindOf(wrapped); ok {
		t.Errorf("a plain error must stay unclassified, got a corekit kind")
	}
}
