# nats

Shared NATS JetStream plumbing for Go services that use the broker to distribute work and publish
events while their own database stays the authority.

It owns the generic parts and nothing else:

- a connection whose password comes from a **file** (`Dial`)
- idempotent stream and consumer setup, safe from every replica (`EnsureStream`, `EnsureConsumer`)
- a publisher that sets the dedupe message id and waits for the server's ack (`Publish`)
- a bounded pull-consume loop where the handler returns an explicit disposition (`Consume`)
- a worker runner with a drain timeout that lets in-flight handlers finish (`Run`)
- max-delivery advisories (`WatchMaxDeliver`) and consumer backlog gauges (`Pending`)
- singleton jobs: `RunSingleton` runs a job on one replica at a time with a lease in a JetStream key-value bucket
- a key-value wrapper that retries transient NATS failures with backoff and logs them (`NewKV`)
- a reply inbox of its own per user, and a counter for operations the server refuses (`Config.InboxPrefix`)
- Prometheus instruments named `<namespace>_nats_*` (`NewMetrics`)

## Use

```go
metrics, _ := nats.NewMetrics("myservice", prometheus.DefaultRegisterer)
client, err := nats.Dial(nats.Config{
    URL: "nats://nats:4222", User: "myservice", PasswordFile: "/run/secrets/nats_password",
    Name: "myservice", Metrics: metrics,
})
if err != nil { /* fail at start */ }
defer client.Close()

_ = client.EnsureStream(ctx, jetstream.StreamConfig{Name: "JOBS", Subjects: []string{"jobs.*"},
    Retention: jetstream.WorkQueuePolicy, Storage: jetstream.FileStorage})
consumer, _ := client.EnsureConsumer(ctx, "JOBS", jetstream.ConsumerConfig{
    Durable: "jobs-a", FilterSubject: "jobs.a", AckPolicy: jetstream.AckExplicitPolicy})

_ = client.Publish(ctx, nats.Message{Subject: "jobs.a", ID: "job-1", Lane: "a", Data: body})

client.Run(ctx, 10*time.Second, func(ctx, handlerCtx context.Context) {
    client.Consume(ctx, handlerCtx, nats.ConsumeConfig{
        Consumer: consumer, Lane: "a", Concurrency: 4,
        Handler: func(ctx context.Context, msg jetstream.Msg) nats.Disposition {
            if err := handle(ctx, msg.Data()); err != nil {
                return nats.Nak(5 * time.Second)
            }
            return nats.Ack()
        },
    })
})
```

## Singleton jobs

Jobs that must not run on every replica (a retention prune, a scheduled check) take a lease in a lock
bucket. `EnsureLockBucket` makes the bucket (entries expire after the lease time; it lives in memory, so a
broker restart just elects again) and `RunSingleton` competes for the job's key:

```go
_ = client.EnsureLockBucket(ctx, "myservice-locks", 30*time.Second)
_ = client.RunSingleton(ctx, nats.SingletonConfig{Bucket: "myservice-locks", Name: "retention"},
    func(ctx context.Context) { prune.Run(ctx) }) // blocks until ctx ends
```

The holder renews every third of the lease. If another replica takes the key, or the broker has been out of
reach for most of the lease, the job's context is canceled and the replica goes back to waiting, so two
replicas never run the job for long at once. A graceful stop releases the lease at once; a crash is replaced
when the lease expires. The job must block until its context ends. The service's NATS user needs publish
rights on `$KV.<bucket>.>` and the JetStream API of `KV_<bucket>`.

## One user per service or app

Users share one NATS account, so isolation is subject permissions. `Dial` puts the client's reply inbox under
`_INBOX.<User>` (override with `Config.InboxPrefix`), so a user's permissions can allow `_INBOX.<User>.>` and
nothing wider: with the shared `_INBOX.>` one user could read the replies meant for another. A user name that
is not a plain subject token is refused at `Dial`.

A server refuses an operation outside the user's permissions by an asynchronous error; the caller only sees a
timeout. The client logs it and counts it in `<namespace>_nats_permission_violations_total` (alert on any
increase). The isolation tests in `isolation_test.go` show the allow-list an app that reads a filtered consumer
of another service's stream needs, and that it cannot read other apps' events, forge their subjects, create an
unfiltered consumer or listen on the shared inbox. Grant `$JS.API.CONSUMER.CREATE.<stream>.<consumer>.<filter>`,
never `DURABLE.CREATE` (it carries the filter in the body, so a permission cannot limit it).

## Dispositions

| Verdict | Effect |
|---|---|
| `Ack()` | confirmed; also records ack lag |
| `Nak(d)` | redelivered after `d` |
| `Term()` | rejected for good, never redelivered |
| `Leave()` | not acknowledged; the broker redelivers after the consumer's ack wait |

If the handler context is canceled mid-handler (the drain timed out), the message is left
unacknowledged whatever the handler returned, so unfinished work is redelivered.

## What stays in the service

Subjects, payload schemas, relay logic (claiming from an outbox and publishing), idempotency tokens and
any domain metrics. The broker only distributes work: the database decides state.

## Development

`mise install`, then `task test` and `task lint`. Tests run an in-process JetStream server.
