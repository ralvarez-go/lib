package sqlitekit_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ralvarezdev/sqlitekit"
)

func pragma(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	var v string
	if err := db.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}

	return v
}

// pragmaOnEveryConn opens n simultaneous connections and reads the pragma on each.
func pragmaOnEveryConn(t *testing.T, db *sql.DB, name string, n int) []string {
	t.Helper()
	conns := make([]*sql.Conn, 0, n)
	out := make([]string, 0, n)
	for range n {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		var v string
		if err := c.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	for _, c := range conns {
		_ = c.Close()
	}

	return out
}

func TestDSNDefaults(t *testing.T) {
	t.Parallel()
	got := sqlitekit.DSN("/tmp/x.db", sqlitekit.Config{})
	want := "file:/tmp/x.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(on)"
	if got != want {
		t.Fatalf("DSN = %q\nwant  %q", got, want)
	}
}

func TestDSNCustom(t *testing.T) {
	t.Parallel()
	got := sqlitekit.DSN("a.db", sqlitekit.Config{
		BusyTimeout:        250 * time.Millisecond,
		Journal:            sqlitekit.JournalDelete,
		Synchronous:        sqlitekit.SynchronousFull,
		DisableForeignKeys: true,
	})
	for _, frag := range []string{
		"busy_timeout(250)", "journal_mode(DELETE)", "synchronous(FULL)", "foreign_keys(off)",
	} {
		if !strings.Contains(got, "_pragma="+frag) {
			t.Errorf("DSN %q missing %s", got, frag)
		}
	}
	if neg := sqlitekit.DSN("a.db", sqlitekit.Config{BusyTimeout: -1}); !strings.Contains(neg, "busy_timeout(0)") {
		t.Errorf("negative timeout DSN = %q", neg)
	}
}

func TestDSNEscapesPath(t *testing.T) {
	t.Parallel()
	got := sqlitekit.DSN("a?b#c%d.db", sqlitekit.Config{})
	if !strings.HasPrefix(got, "file:a%3Fb%23c%25d.db?_pragma=") {
		t.Fatalf("DSN = %q", got)
	}
}

func TestOpenAppliesPragmasToEveryConnection(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "odd name #1?.db")
	db, err := sqlitekit.Open(t.Context(), path, sqlitekit.Config{MaxOpenConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for name, want := range map[string]string{
		"journal_mode": "wal",
		"busy_timeout": "5000",
		"foreign_keys": "1",
		"synchronous":  "1", // NORMAL
	} {
		for i, got := range pragmaOnEveryConn(t, db, name, 4) {
			if got != want {
				t.Errorf("conn %d: %s = %q, want %q", i, name, got, want)
			}
		}
	}
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatalf("file with odd name not created: %v", err)
	}
}

func TestOpenCustomConfig(t *testing.T) {
	t.Parallel()
	db, err := sqlitekit.Open(t.Context(), filepath.Join(t.TempDir(), "c.db"), sqlitekit.Config{
		BusyTimeout:        1500 * time.Millisecond,
		Journal:            sqlitekit.JournalDelete,
		Synchronous:        sqlitekit.SynchronousFull,
		DisableForeignKeys: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for name, want := range map[string]string{
		"journal_mode": "delete", "busy_timeout": "1500", "foreign_keys": "0", "synchronous": "2",
	} {
		if got := pragma(t, db, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestDefaultMaxOpenConnsIsOne(t *testing.T) {
	t.Parallel()
	db, err := sqlitekit.Open(t.Context(), filepath.Join(t.TempDir(), "p.db"), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := db.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections = %d, want 1", got)
	}
}

func TestForeignKeysEnforced(t *testing.T) {
	t.Parallel()
	db, err := sqlitekit.OpenMemory(t.Context(), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"CREATE TABLE p (id INTEGER PRIMARY KEY)",
		"CREATE TABLE c (pid INTEGER REFERENCES p(id))",
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO c VALUES (42)"); err == nil {
		t.Fatal("orphan insert succeeded; foreign keys not enforced")
	}
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()
	if _, err := sqlitekit.Open(t.Context(), "", sqlitekit.Config{}); !errors.Is(err, sqlitekit.ErrPathEmpty) {
		t.Fatalf("empty path err = %v", err)
	}
	missing := filepath.Join(t.TempDir(), "no", "such", "dir", "x.db")
	if _, err := sqlitekit.Open(t.Context(), missing, sqlitekit.Config{}); err == nil {
		t.Fatal("expected error for unopenable path")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := sqlitekit.Open(ctx, filepath.Join(t.TempDir(), "x.db"), sqlitekit.Config{}); err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestOpenPersistsAcrossReopen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "r.db")
	db, err := sqlitekit.Open(t.Context(), path, sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('kept')"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	db, err = sqlitekit.Open(t.Context(), path, sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := pragma(t, db, "journal_mode"); got != "wal" {
		t.Fatalf("journal_mode after reopen = %q", got)
	}
	var v string
	if err := db.QueryRowContext(t.Context(), "SELECT v FROM t").Scan(&v); err != nil || v != "kept" {
		t.Fatalf("v = %q, err %v", v, err)
	}
}

func TestOpenMemorySharedAcrossConnections(t *testing.T) {
	t.Parallel()
	db, err := sqlitekit.OpenMemory(t.Context(), sqlitekit.Config{MaxOpenConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE t (id INTEGER); INSERT INTO t VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	// Hold three connections at once; each must see the same table.
	conns := make([]*sql.Conn, 0, 3)
	for range 3 {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		var n int
		if err := c.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&n); err != nil || n != 1 {
			t.Fatalf("conn sees n=%d, err %v", n, err)
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}
}

func TestOpenMemoryIsolated(t *testing.T) {
	t.Parallel()
	a, err := sqlitekit.OpenMemory(t.Context(), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := sqlitekit.OpenMemory(t.Context(), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := a.ExecContext(t.Context(), "CREATE TABLE only_a (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ExecContext(t.Context(), "SELECT * FROM only_a"); err == nil {
		t.Fatal("second in-memory database saw the first one's table")
	}
	if got := pragma(t, a, "foreign_keys"); got != "1" {
		t.Fatalf("foreign_keys = %q", got)
	}
}

func TestConcurrentWritersDoNotBusy(t *testing.T) {
	t.Parallel()
	db, err := sqlitekit.Open(t.Context(), filepath.Join(t.TempDir(), "w.db"), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Go(func() {
			_, err := db.ExecContext(t.Context(), "INSERT INTO t VALUES (?)", i)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestMattnStyleDSNOnCurrentDriver checks the vtitan recorder claim against the
// driver version this module requires. Result: modernc v1.52.0 (vtitan's pin)
// ignores the mattn-style "_journal_mode" and "_busy_timeout" (journal=delete,
// busy=0), so the claim holds there; v1.60.1 honors them (journal=wal,
// busy=5000), so the claim is refuted on the current driver. "_pragma=" works
// on both. The outcome is logged so it is visible with -v.
func TestMattnStyleDSNOnCurrentDriver(t *testing.T) {
	t.Parallel()
	open := func(dsn string) *sql.DB {
		t.Helper()
		db, err := sql.Open(sqlitekit.DriverName, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(1)

		return db
	}
	dir := t.TempDir()

	mattn := open("file:" + filepath.Join(dir, "mattn.db") + "?_journal_mode=WAL&_busy_timeout=5000")
	mj, mb := pragma(t, mattn, "journal_mode"), pragma(t, mattn, "busy_timeout")
	t.Logf("mattn-style DSN:  journal_mode=%s busy_timeout=%s", mj, mb)
	if mj != "wal" || mb != "5000" {
		t.Errorf("mattn-style DSN not honored by current driver: journal_mode=%s busy_timeout=%s", mj, mb)
	}

	modernc := open(
		"file:" + filepath.Join(dir, "modernc.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)",
	)
	wj, wb := pragma(t, modernc, "journal_mode"), pragma(t, modernc, "busy_timeout")
	t.Logf("_pragma= DSN:     journal_mode=%s busy_timeout=%s", wj, wb)
	if wj != "wal" || wb != "5000" {
		t.Errorf("_pragma= DSN not applied: journal_mode=%s busy_timeout=%s", wj, wb)
	}
}

// TestExecPragmaOnlyAffectsOneConnection shows why the DSN is the right place.
func TestExecPragmaOnlyAffectsOneConnection(t *testing.T) {
	t.Parallel()
	db, err := sql.Open(sqlitekit.DriverName, "file:"+filepath.Join(t.TempDir(), "e.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c1, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if _, err := c1.ExecContext(t.Context(), "PRAGMA busy_timeout = 5000"); err != nil {
		t.Fatal(err)
	}
	var v1, v2 string
	_ = c1.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&v1)
	_ = c2.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&v2)
	if v1 != "5000" || v2 == "5000" {
		t.Fatalf("busy_timeout conn1=%s conn2=%s; expected only conn1 set", v1, v2)
	}
}
