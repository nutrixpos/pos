package helpers

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// trackConcurrency increments the in-flight counter and records the highest
// value seen in maxInFlight.
func trackConcurrency(inFlight, maxInFlight *atomic.Int32) {
	current := inFlight.Add(1)
	for {
		previous := maxInFlight.Load()
		if current <= previous || maxInFlight.CompareAndSwap(previous, current) {
			return
		}
	}
}

func TestThrottle_LimitsConcurrency(t *testing.T) {
	const limit = 3
	const total = 12

	throttle := Throttle(limit)

	var inFlight, maxInFlight atomic.Int32
	started := make(chan struct{}, total)
	release := make(chan struct{})

	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = throttle(context.Background(), func() error {
				trackConcurrency(&inFlight, &maxInFlight)
				started <- struct{}{}
				<-release
				inFlight.Add(-1)
				return nil
			})
		}()
	}

	for i := 0; i < limit; i++ {
		<-started
	}

	select {
	case <-started:
		t.Fatal("more calls than the configured concurrency started")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	wg.Wait()

	assert.Equal(t, int32(limit), maxInFlight.Load())
}

func TestThrottle_NonPositiveConcurrencyRunsSerially(t *testing.T) {
	for _, concurrency := range []int{0, -3} {
		throttle := Throttle(concurrency)

		var inFlight, maxInFlight atomic.Int32
		started := make(chan struct{}, 2)
		release := make(chan struct{})

		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = throttle(context.Background(), func() error {
					trackConcurrency(&inFlight, &maxInFlight)
					started <- struct{}{}
					<-release
					inFlight.Add(-1)
					return nil
				})
			}()
		}

		<-started

		select {
		case <-started:
			t.Fatalf("concurrency %d allowed more than one call at once", concurrency)
		case <-time.After(50 * time.Millisecond):
		}

		close(release)
		wg.Wait()

		assert.Equal(t, int32(1), maxInFlight.Load(), "concurrency %d should run serially", concurrency)
	}
}

func TestThrottle_CancelledWhileWaiting(t *testing.T) {
	throttle := Throttle(1)

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)
		_ = throttle(context.Background(), func() error {
			close(entered)
			<-release
			return nil
		})
	}()

	<-entered

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	err := throttle(ctx, func() error {
		called = true
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, called)

	close(release)
	<-done
}

func TestThrottle_CancelledBeforeRun(t *testing.T) {
	throttle := Throttle(2)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	err := throttle(ctx, func() error {
		called = true
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, called)
}

func TestThrottle_PropagatesErrorAndReleasesSlot(t *testing.T) {
	throttle := Throttle(1)

	wantErr := errors.New("boom")
	err := throttle(context.Background(), func() error {
		return wantErr
	})
	require.ErrorIs(t, err, wantErr)

	ran := false
	err = throttle(context.Background(), func() error {
		ran = true
		return nil
	})
	require.NoError(t, err)
	assert.True(t, ran, "slot should be released after a failed call")
}
