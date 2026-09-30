// Package resilience is the umbrella for three small, standard-library-only
// building blocks. It exports nothing itself; import the subpackage you need:
//
//   - [github.com/ralvarezdev/resilience/backoff]: delay strategies
//     (exponential with jitter, constant) and a stateful Next/Reset backoff.
//   - [github.com/ralvarezdev/resilience/retry]: retry a function with a
//     backoff, a retryable-error classifier, per-attempt timeouts,
//     permanent-error and Retry-After hints.
//   - [github.com/ralvarezdev/resilience/supervise]: keep a long-running
//     function alive with a panic firewall, a restart budget and a backoff
//     that resets once the function has been healthy, plus a Group to
//     supervise several functions at once.
package resilience
