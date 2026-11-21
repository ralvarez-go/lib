package lifecycle

import (
	"net/http"
	"slices"
	"sync"
)

// Closers collects release functions as a stack is built and runs them in
// reverse order, so what was opened last is released first. Build code calls
// [Closers.Add] right after the resource it releases opens and defers
// [Closers.CloseAll] for the failure paths; on success [Closers.Release] hands
// the lot to the caller, which disarms that deferred rollback.
//
// The zero value is ready to use.
type Closers struct {
	fns []func()
}

// Add registers fn to run on [Closers.CloseAll] or on the func
// [Closers.Release] returns.
func (c *Closers) Add(fn func()) {
	c.fns = append(c.fns, fn)
}

// CloseAll runs every registered func, last added first, and forgets them, so a
// second call (or a call after Release) does nothing.
func (c *Closers) CloseAll() {
	fns := c.fns
	c.fns = nil
	for _, fn := range slices.Backward(fns) {
		fn()
	}
}

// Release returns one func that runs everything registered so far in reverse
// order, at most once, and empties c so a deferred CloseAll no longer touches
// it.
func (c *Closers) Release() func() {
	own := &Closers{fns: c.fns}
	c.fns = nil
	return sync.OnceFunc(own.CloseAll)
}

// ServerProtocols is what a main HTTP listener speaks: HTTP/1.1 for browsers and
// proxies, and cleartext HTTP/2 so a gRPC client (whose default is gRPC over
// HTTP/2 on this address) reaches the handlers without TLS inside the network.
// A TLS-terminating proxy in front keeps speaking whatever it speaks.
func ServerProtocols() *http.Protocols {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return protocols
}
