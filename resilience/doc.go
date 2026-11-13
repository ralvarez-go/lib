// Package resilience is the umbrella for three small, standard-library-only
// building blocks. It exports nothing itself; import the subpackage you need:
//
//   - [go.ralva.dev/lib/resilience/backoff]: delay strategies
//     (exponential with jitter, constant) and a stateful Next/Reset backoff.
//   - [go.ralva.dev/lib/resilience/retry]: retry a function with a
//     backoff, a retryable-error classifier, per-attempt timeouts,
//     permanent-error and Retry-After hints.
//   - [go.ralva.dev/lib/resilience/supervise]: keep a long-running
//     function alive with a panic firewall, a restart budget and a backoff
//     that resets once the function has been healthy, plus a Group to
//     supervise several functions at once.
package resilience
