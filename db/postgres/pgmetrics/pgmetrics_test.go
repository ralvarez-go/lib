package pgmetrics_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ralvarezdev/pgkit/pgmetrics"
	"github.com/ralvarezdev/pgkit/pgtest"
)

// lazyPool builds a pool that has not connected: pgxpool opens connections on
// first use, so the gauges read the configured size and zeros without Docker.
func lazyPool(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

// values gathers reg into name -> value, for series with no labels or the given ones.
func values(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, mf := range families {
		for _, m := range mf.GetMetric() {
			switch {
			case m.GetGauge() != nil:
				out[mf.GetName()] = m.GetGauge().GetValue()
			case m.GetCounter() != nil:
				out[mf.GetName()] = m.GetCounter().GetValue()
			}
		}
	}

	return out
}

func TestRegister_exposesTheDocumentedSeries(t *testing.T) {
	t.Parallel()
	reg := prometheus.NewRegistry()
	if err := pgmetrics.Register(reg, lazyPool(t, 7), nil); err != nil {
		t.Fatal(err)
	}

	got := values(t, reg)
	for _, name := range []string{
		// the four names repuestos-edge already exports
		"db_pool_acquired_conns", "db_pool_idle_conns", "db_pool_total_conns", "db_pool_max_conns",
		"db_pool_constructing_conns", "db_pool_acquires_total", "db_pool_empty_acquires_total",
		"db_pool_canceled_acquires_total", "db_pool_acquire_duration_seconds_total", "db_pool_new_conns_total",
	} {
		if _, ok := got[name]; !ok {
			t.Errorf("series %s missing; got %v", name, got)
		}
	}
	if got["db_pool_max_conns"] != 7 {
		t.Errorf("db_pool_max_conns = %v, want 7", got["db_pool_max_conns"])
	}
	if got["db_pool_total_conns"] != 0 || got["db_pool_acquires_total"] != 0 {
		t.Errorf("an unused pool reports activity: %v", got)
	}
}

func TestRegister_duplicateIsAnError(t *testing.T) {
	t.Parallel()
	reg := prometheus.NewRegistry()
	pool := lazyPool(t, 2)

	if err := pgmetrics.Register(reg, pool, nil); err != nil {
		t.Fatal(err)
	}
	if err := pgmetrics.Register(reg, pool, nil); err == nil {
		t.Fatal("second Register on one registry succeeded, want an error")
	}
}

func TestRegister_labelsLetTwoPoolsShareARegistry(t *testing.T) {
	t.Parallel()
	reg := prometheus.NewRegistry()

	if err := pgmetrics.Register(reg, lazyPool(t, 3), prometheus.Labels{"pool": "a"}); err != nil {
		t.Fatal(err)
	}
	if err := pgmetrics.Register(reg, lazyPool(t, 9), prometheus.Labels{"pool": "b"}); err != nil {
		t.Fatalf("second pool with its own label: %v", err)
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	perPool := map[string]float64{}
	for _, mf := range families {
		if mf.GetName() != "db_pool_max_conns" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				perPool[l.GetValue()] = m.GetGauge().GetValue()
			}
		}
	}
	if perPool["a"] != 3 || perPool["b"] != 9 {
		t.Fatalf("max_conns per pool = %v, want a=3 b=9", perPool)
	}
}

func TestRegister_tracksAcquiredAndIdleConnections(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t, pgtest.Config{Image: "postgres:18-alpine"})
	reg := prometheus.NewRegistry()
	if err := pgmetrics.Register(reg, pool, nil); err != nil {
		t.Fatal(err)
	}

	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	held := values(t, reg)
	conn.Release()
	released := values(t, reg)

	if held["db_pool_acquired_conns"] != 1 || held["db_pool_total_conns"] < 1 {
		t.Errorf("while held: %v", held)
	}
	if released["db_pool_acquired_conns"] != 0 || released["db_pool_idle_conns"] < 1 {
		t.Errorf("after release: %v", released)
	}
	if released["db_pool_acquires_total"] < 1 || released["db_pool_new_conns_total"] < 1 {
		t.Errorf("counters did not move: %v", released)
	}
}
