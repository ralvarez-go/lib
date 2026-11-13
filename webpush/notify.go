package webpush

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// defaultNotifyConcurrency is the number of in-flight sends when
// NotifyConfig.Concurrency is unset.
const defaultNotifyConcurrency = 4

// NotifyConfig tunes Notify. The zero value is ready to use.
type NotifyConfig struct {
	// Concurrency bounds how many subscriptions are sent to at once. Zero uses
	// defaultNotifyConcurrency.
	Concurrency int
}

// Outcome is the result of sending to one subscription.
type Outcome struct {
	// Err is the send failure, nil when the push service accepted the
	// notification. Use errors.As with *SendError to classify it.
	Err error
	// PruneErr is set when the subscription was gone but removing it from the
	// store failed.
	PruneErr error
	// Subscription is the registration that was sent to.
	Subscription Subscription
	// Pruned reports that the subscription was gone and has been removed from
	// the store.
	Pruned bool
}

// Result lists the per-subscription outcomes of a Notify, in the order the
// store returned the subscriptions.
type Result struct {
	Outcomes []Outcome
}

// Sent counts the subscriptions the push service accepted.
func (r Result) Sent() int {
	n := 0
	for _, o := range r.Outcomes {
		if o.Err == nil {
			n++
		}
	}
	return n
}

// Pruned counts the subscriptions that were gone and removed.
func (r Result) Pruned() int {
	n := 0
	for _, o := range r.Outcomes {
		if o.Pruned {
			n++
		}
	}
	return n
}

// Failed counts the subscriptions that were neither accepted nor gone: the
// failures the caller may want to retry or log.
func (r Result) Failed() int {
	n := 0
	for _, o := range r.Outcomes {
		if o.Err != nil && !prunable(o.Err) {
			n++
		}
	}
	return n
}

// Notify sends n to every subscription userID has, using the default
// NotifyConfig. See NotifyConfig.Notify.
func Notify(
	ctx context.Context,
	store SubscriptionStore,
	sender Sender,
	userID string,
	n Notification,
) (Result, error) {
	return NotifyConfig{}.Notify(ctx, store, sender, userID, n)
}

// Notify loads userID's subscriptions, sends n to each with bounded
// concurrency and prunes the ones the push service reports gone or whose keys
// are malformed (ErrInvalidKeys): through StaleDeleter when store implements
// it (so a subscription re-saved with fresh keys meanwhile survives), else
// UserEndpointDeleter, otherwise DeleteByEndpoint.
//
// It does only that. Deciding who to notify, and what to do about failed
// sends, stays with the application. The returned error is set only when the
// subscriptions could not be loaded; per-subscription failures, including
// context cancellation, are in Result.Outcomes.
func (c NotifyConfig) Notify(
	ctx context.Context,
	store SubscriptionStore,
	sender Sender,
	userID string,
	n Notification,
) (Result, error) {
	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		return Result{}, fmt.Errorf("webpush: load subscriptions: %w", err)
	}

	concurrency := c.Concurrency
	if concurrency <= 0 {
		concurrency = defaultNotifyConcurrency
	}

	outcomes := make([]Outcome, len(subs))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, sub := range subs {
		outcomes[i].Subscription = sub
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			outcomes[i].Err = ctx.Err()
			continue
		}
		wg.Go(func() {
			defer func() { <-sem }()
			outcomes[i] = sendAndPrune(ctx, store, sender, userID, sub, n)
		})
	}
	wg.Wait()

	return Result{Outcomes: outcomes}, nil
}

// prunable reports whether err means the subscription can never be sent to
// again: the push service says it is gone, or its keys are malformed.
func prunable(err error) bool {
	return errors.Is(err, ErrSubscriptionGone) || errors.Is(err, ErrInvalidKeys)
}

// sendAndPrune sends n to sub and removes sub from the store if it is gone.
func sendAndPrune(
	ctx context.Context,
	store SubscriptionStore,
	sender Sender,
	userID string,
	sub Subscription,
	n Notification,
) Outcome {
	out := Outcome{Subscription: sub}
	out.Err = sender.Send(ctx, sub, n)
	if !prunable(out.Err) {
		return out
	}

	// Pruning must survive the send's context being canceled mid-flight.
	pruneCtx := context.WithoutCancel(ctx)
	switch d := store.(type) {
	case StaleDeleter:
		if sub.UserID == "" {
			sub.UserID = userID
		}
		out.PruneErr = d.DeleteStale(pruneCtx, sub)
	case UserEndpointDeleter:
		out.PruneErr = d.DeleteByUserAndEndpoint(pruneCtx, userID, sub.Endpoint)
	default:
		out.PruneErr = store.DeleteByEndpoint(pruneCtx, sub.Endpoint)
	}
	out.Pruned = out.PruneErr == nil
	return out
}
