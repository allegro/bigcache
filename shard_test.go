package bigcache

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

type atomicClock struct{ atomic.Int64 }

func (c *atomicClock) Epoch() int64 { return c.Load() }

func TestSetLifeWindowStartsAfterLockWait(t *testing.T) {
	clock := new(atomicClock)
	cache, err := newBigCache(context.Background(), Config{
		Shards: 1, LifeWindow: time.Second, MaxEntrySize: 64,
	}, clock)
	if err != nil {
		t.Fatal(err)
	}

	// Hold a reader until Set is queued, then advance past a full life window.
	lock := &cache.shards[0].lock
	lock.RLock()
	done := make(chan error, 1)
	go func() { done <- cache.Set("key", []byte("value")) }()
	deadline := time.Now().Add(5 * time.Second)
	for lock.TryRLock() {
		lock.RUnlock()
		if time.Now().After(deadline) {
			lock.RUnlock()
			t.Fatal("Set did not queue for the shard lock")
		}
		runtime.Gosched()
	}
	clock.Store(2)
	lock.RUnlock()
	noError(t, <-done)

	value, resp, err := cache.GetWithInfo("key")
	noError(t, err)
	assertEqual(t, []byte("value"), value)
	assertEqual(t, Response{}, resp)

	clock.Store(3)
	_, resp, err = cache.GetWithInfo("key")
	noError(t, err)
	assertEqual(t, Response{EntryStatus: Expired}, resp)
}
