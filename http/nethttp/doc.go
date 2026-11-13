// Package nethttp is the net/http adapter for restkit: RFC 9457 problem
// responses, a request-id middleware and panic recovery for services that do
// not use a router framework. It depends only on the standard library and
// restkit/problem.
//
// The request id is stored under one context key owned by this package, so a
// problem written by WriteProblem always finds the id the RequestID
// middleware assigned, and framework adapters (ginkit) can share it.
package nethttp
