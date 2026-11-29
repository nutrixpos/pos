package helpers

import "context"

// ThrottleFunc runs fn while respecting a concurrency limit.
type ThrottleFunc func(ctx context.Context, fn func() error) error

// Throttle returns a ThrottleFunc that allows at most concurrency calls to run
// at once. Values below 1 are treated as 1. Calls waiting for a slot return
// early with ctx.Err() when ctx is cancelled.
func Throttle(concurrency int) ThrottleFunc {
	if concurrency < 1 {
		concurrency = 1
	}

	sem := make(chan struct{}, concurrency)

	return func(ctx context.Context, fn func() error) error {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		defer func() { <-sem }()

		if err := ctx.Err(); err != nil {
			return err
		}

		return fn()
	}
}
