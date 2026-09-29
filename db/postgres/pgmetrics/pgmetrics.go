// Package pgmetrics exposes a pgx connection pool's statistics as Prometheus
// metrics. It is a separate package so consumers that do not export metrics do
// not import the Prometheus client.
package pgmetrics

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// Stater is the part of *pgxpool.Pool the collector reads.
type Stater interface {
	Stat() *pgxpool.Stat
}

// collector reports one Stat snapshot per scrape.
type collector struct {
	pool Stater

	acquired, idle, total, maxConns, constructing                   *prometheus.Desc
	acquires, emptyAcquires, canceledAcquires, acquireSec, newConns *prometheus.Desc
}

// Register adds the pool's metrics to reg and returns an error if any of them
// is already registered (for example a second pool without distinguishing
// labels). labels are attached to every series, so two pools in one process can
// be told apart: pass prometheus.Labels{"pool": "reports"}. nil means none.
//
// Gauges, read from one snapshot per scrape so they agree with each other:
//
//	db_pool_acquired_conns      connections checked out
//	db_pool_idle_conns          connections open and free
//	db_pool_total_conns         acquired + idle + being constructed
//	db_pool_max_conns           the configured maximum
//	db_pool_constructing_conns  connections being opened
//
// Counters, cumulative since the pool was created:
//
//	db_pool_acquires_total                 successful acquires
//	db_pool_empty_acquires_total           acquires that had to wait for a connection
//	db_pool_canceled_acquires_total        acquires abandoned by their context
//	db_pool_acquire_duration_seconds_total time spent acquiring
//	db_pool_new_conns_total                connections opened
//
// A rising empty-acquire count against a flat max_conns means the pool is too
// small for the load.
func Register(reg prometheus.Registerer, pool Stater, labels prometheus.Labels) error {
	if err := reg.Register(newCollector(pool, labels)); err != nil {
		return fmt.Errorf("pgmetrics: register: %w", err)
	}

	return nil
}

func newCollector(pool Stater, labels prometheus.Labels) *collector {
	desc := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc("db_pool_"+name, help, nil, labels)
	}

	return &collector{
		pool:             pool,
		acquired:         desc("acquired_conns", "Connections currently checked out of the pool."),
		idle:             desc("idle_conns", "Connections in the pool but not currently in use."),
		total:            desc("total_conns", "Total connections currently open or being opened."),
		maxConns:         desc("max_conns", "Configured maximum pool size."),
		constructing:     desc("constructing_conns", "Connections currently being opened."),
		acquires:         desc("acquires_total", "Successful connection acquires since the pool was created."),
		emptyAcquires:    desc("empty_acquires_total", "Acquires that had to wait because no connection was idle."),
		canceledAcquires: desc("canceled_acquires_total", "Acquires abandoned because their context ended."),
		acquireSec:       desc("acquire_duration_seconds_total", "Time spent acquiring connections, in seconds."),
		newConns:         desc("new_conns_total", "Connections opened since the pool was created."),
	}
}

// Describe implements prometheus.Collector.
func (c *collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		c.acquired, c.idle, c.total, c.maxConns, c.constructing,
		c.acquires, c.emptyAcquires, c.canceledAcquires, c.acquireSec, c.newConns,
	} {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (c *collector) Collect(ch chan<- prometheus.Metric) {
	st := c.pool.Stat()

	gauge := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v)
	}
	counter := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}

	gauge(c.acquired, float64(st.AcquiredConns()))
	gauge(c.idle, float64(st.IdleConns()))
	gauge(c.total, float64(st.TotalConns()))
	gauge(c.maxConns, float64(st.MaxConns()))
	gauge(c.constructing, float64(st.ConstructingConns()))

	counter(c.acquires, float64(st.AcquireCount()))
	counter(c.emptyAcquires, float64(st.EmptyAcquireCount()))
	counter(c.canceledAcquires, float64(st.CanceledAcquireCount()))
	counter(c.acquireSec, st.AcquireDuration().Seconds())
	counter(c.newConns, float64(st.NewConnsCount()))
}
