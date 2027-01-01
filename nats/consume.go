package nats

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// retryPause is how long a consume loop waits before reopening a failed iterator.
const retryPause = time.Second

const (
	// ActionAck confirms the message; the broker will not redeliver it.
	ActionAck Action = iota
	// ActionNak asks for a redelivery after Disposition.Delay.
	ActionNak
	// ActionTerm rejects the message for good; it is never redelivered.
	ActionTerm
	// ActionLeave neither acks nor naks: the broker redelivers after the
	// consumer's ack wait. Use it when the handler was canceled mid-work.
	ActionLeave
)

// Action is what to do with a message once its handler has run.
type Action int

// String returns the stable name of a, or "unknown" for an unrecognized value.
func (a Action) String() string {
	switch a {
	case ActionAck:
		return "ack"
	case ActionNak:
		return "nak"
	case ActionTerm:
		return "term"
	case ActionLeave:
		return "leave"
	default:
		return "unknown"
	}
}

// Disposition is a handler's verdict on one message.
type Disposition struct {
	// Delay applies to ActionNak only.
	Delay  time.Duration
	Action Action
}

// Handler processes one message and says what to do with it. The context is the
// handler context, which outlives shutdown so in-flight work can finish.
type Handler func(ctx context.Context, msg jetstream.Msg) Disposition

// ConsumeConfig describes one pull-consume loop.
type ConsumeConfig struct {
	// Consumer is the durable consumer to pull from.
	Consumer jetstream.Consumer
	// Handler processes each message.
	Handler Handler
	// Lane labels the metrics of this loop.
	Lane string
	// Concurrency is how many messages are handled at once; zero means one.
	Concurrency int
}

// Ack confirms the message.
func Ack() Disposition {
	return Disposition{Action: ActionAck}
}

// Nak asks for a redelivery after delay.
func Nak(delay time.Duration) Disposition {
	return Disposition{Action: ActionNak, Delay: delay}
}

// Term rejects the message for good.
func Term() Disposition {
	return Disposition{Action: ActionTerm}
}

// Leave leaves the message unacknowledged.
func Leave() Disposition {
	return Disposition{Action: ActionLeave}
}

// Consume pulls messages and handles up to Concurrency at once until ctx ends,
// then waits for the in-flight handlers. handlerCtx outlives ctx so a send that
// has begun can finish during the drain; if handlerCtx is canceled mid-handler
// the message is left unacknowledged and the broker redelivers it.
//
// A failed iterator is reopened after a short pause, so a broker restart does
// not stop the loop.
func (c *Client) Consume(ctx, handlerCtx context.Context, cfg ConsumeConfig) {
	concurrency := max(cfg.Concurrency, 1)

	var inflight sync.WaitGroup
	defer inflight.Wait()

	// The slots outlive an iterator, so a reopened one never exceeds Concurrency.
	slots := make(chan struct{}, concurrency)
	for ctx.Err() == nil {
		c.consumeOnce(ctx, handlerCtx, cfg, concurrency, slots, &inflight)

		select {
		case <-ctx.Done():
			return
		case <-time.After(retryPause):
		}
	}
}

// consumeOnce runs one pull iterator until it closes or ctx ends. The semaphore
// is taken before a message is pulled, so no more than Concurrency messages are
// ever being handled.
func (c *Client) consumeOnce(
	ctx, handlerCtx context.Context, cfg ConsumeConfig, concurrency int,
	slots chan struct{}, inflight *sync.WaitGroup,
) {
	iter, err := cfg.Consumer.Messages(jetstream.PullMaxMessages(concurrency))
	if err != nil {
		c.cfg.Logger.ErrorContext(ctx, "nats consumer failed to start", "lane", cfg.Lane, "error", err)

		return
	}
	stop := context.AfterFunc(ctx, iter.Stop)
	defer stop()
	defer iter.Stop()

	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}

		msg, err := iter.Next()
		if err != nil {
			<-slots
			if ctx.Err() != nil || errors.Is(err, jetstream.ErrMsgIteratorClosed) {
				return
			}
			c.cfg.Logger.WarnContext(ctx, "nats consumer receive failed", "lane", cfg.Lane, "error", err)

			continue
		}

		inflight.Go(func() {
			defer func() { <-slots }()
			c.dispatch(handlerCtx, cfg, msg)
		})
	}
}

// dispatch runs the handler and applies its disposition.
func (c *Client) dispatch(handlerCtx context.Context, cfg ConsumeConfig, msg jetstream.Msg) {
	disposition := cfg.Handler(handlerCtx, msg)
	if handlerCtx.Err() != nil {
		return // canceled mid-handler: leave it unacked, the broker redelivers
	}

	switch disposition.Action {
	case ActionAck:
		if err := msg.Ack(); err != nil {
			c.cfg.Logger.WarnContext(handlerCtx, "nats ack failed", "lane", cfg.Lane, "error", err)

			return
		}
		c.observeLag(cfg.Lane, msg)
	case ActionNak:
		if err := msg.NakWithDelay(disposition.Delay); err != nil {
			c.cfg.Logger.WarnContext(handlerCtx, "nats nak failed", "lane", cfg.Lane, "error", err)
		}
	case ActionTerm:
		if err := msg.Term(); err != nil {
			c.cfg.Logger.WarnContext(handlerCtx, "nats term failed", "lane", cfg.Lane, "error", err)
		}
	case ActionLeave:
	}
}

// observeLag records the time from the message reaching the stream to its ack.
func (c *Client) observeLag(lane string, msg jetstream.Msg) {
	meta, err := msg.Metadata()
	if err != nil {
		return
	}
	c.metrics.ackLag.WithLabelValues(lane).Observe(time.Since(meta.Timestamp).Seconds())
}
