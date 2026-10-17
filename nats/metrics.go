package natskit

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
)

// laneLabel names the label that tells apart the streams of work of one
// service: a channel, an event kind, a consumer.
const laneLabel = "lane"

// Metrics are the broker instruments. Names are "<namespace>_nats_<name>", so
// each service keeps its own prefix.
type Metrics struct {
	published       *prometheus.CounterVec
	publishFailures *prometheus.CounterVec
	maxDeliver      *prometheus.CounterVec
	pending         *prometheus.GaugeVec
	ackPending      *prometheus.GaugeVec
	ackLag          *prometheus.HistogramVec
	leader          *prometheus.GaugeVec
	leaseLost       *prometheus.CounterVec
	// permissionViolations counts operations the server refused for lack of permission.
	permissionViolations prometheus.Counter
}

// NewMetrics builds the instruments under namespace and registers them. A nil
// registerer keeps them private.
func NewMetrics(namespace string, reg prometheus.Registerer) (*Metrics, error) {
	lane := []string{laneLabel}
	m := &Metrics{
		published: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: namespace + "_nats_published_total",
			Help: "Messages the broker acknowledged, by lane.",
		}, lane),
		publishFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: namespace + "_nats_publish_failures_total",
			Help: "Publishes that failed, by lane.",
		}, lane),
		maxDeliver: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: namespace + "_nats_max_deliver_total",
			Help: "JetStream max-delivery advisories, by consumer. Alert on any increase.",
		}, []string{"consumer"}),
		pending: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: namespace + "_nats_consumer_pending",
			Help: "Messages waiting for the lane's consumer.",
		}, lane),
		ackPending: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: namespace + "_nats_consumer_ack_pending",
			Help: "Messages delivered to the lane's consumer and not yet acked.",
		}, lane),
		ackLag: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    namespace + "_nats_ack_lag_seconds",
			Help:    "Seconds from a message reaching the stream to its ack, by lane.",
			Buckets: prometheus.ExponentialBuckets(0.01, 4, 8), //nolint:mnd // 10ms to ~160s
		}, lane),
		leader: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: namespace + "_nats_singleton_leader",
			Help: "1 while this replica holds the lease of a singleton job, by task.",
		}, []string{"task"}),
		leaseLost: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: namespace + "_nats_singleton_lease_lost_total",
			Help: "Times this replica lost a singleton lease while running the job, by task.",
		}, []string{"task"}),
		permissionViolations: prometheus.NewCounter(prometheus.CounterOpts{
			Name: namespace + "_nats_permission_violations_total",
			Help: "Operations the server refused for lack of permission. Such a call only times out, so alert on any increase.",
		}),
	}

	if reg == nil {
		return m, nil
	}
	for _, collector := range m.collectors() {
		if err := reg.Register(collector); err != nil {
			return nil, fmt.Errorf("natskit: register metrics: %w", err)
		}
	}

	return m, nil
}

// collectors lists every instrument for registration.
func (m *Metrics) collectors() []prometheus.Collector {
	return []prometheus.Collector{
		m.published,
		m.publishFailures,
		m.maxDeliver,
		m.pending,
		m.ackPending,
		m.ackLag,
		m.leader,
		m.leaseLost,
		m.permissionViolations,
	}
}

// mustPrivateMetrics builds an unregistered set for a client that was given
// none. With no registerer NewMetrics cannot fail.
func mustPrivateMetrics() *Metrics {
	m, err := NewMetrics("natskit", nil)
	if err != nil {
		panic(err)
	}

	return m
}
