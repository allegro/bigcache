package bigcache

import (
	"context"
	"strconv"
	"testing"
	"time"
)

func TestWriteReclaimsOneInvalidatedEntry(t *testing.T) {
	var removed []RemoveReason
	c, err := newBigCache(context.Background(), Config{
		Shards: 1, LifeWindow: time.Minute, CleanWindow: time.Hour, MaxEntrySize: 64,
		OnRemoveWithReason: func(_ string, _ []byte, reason RemoveReason) {
			removed = append(removed, reason)
		},
	}, &mockedClock{value: 10})
	noError(t, err)
	defer c.Close()

	queue := &c.shards[0].entries
	noError(t, c.Set("a", []byte("first")))
	noError(t, c.Set("b", []byte("second")))
	noError(t, c.Append("b", []byte("!")))
	// The live head still pins the old copy of b.
	assertEqual(t, 3, queue.Len())

	// These writes reclaim the old a and b, one at a time.
	noError(t, c.Set("a", []byte("new")))
	assertEqual(t, 3, queue.Len())
	noError(t, c.Set("c", []byte("third")))
	assertEqual(t, 3, queue.Len())
	assertEqual(t, 3, c.Len())
	value, err := c.Get("b")
	noError(t, err)
	assertEqual(t, []byte("second!"), value)
	assertEqual(t, 0, len(removed))

	noError(t, c.Delete("b"))
	noError(t, c.Set("d", []byte("fourth")))
	assertEqual(t, 3, queue.Len())
	assertEqual(t, []RemoveReason{Deleted}, removed)
	c.cleanUp(70)
	assertEqual(t, []RemoveReason{Deleted, Expired, Expired, Expired}, removed)
	assertEqual(t, 0, c.Len())
}

func TestOverwriteReusesQueueWithoutCleaner(t *testing.T) {
	c, err := newBigCache(context.Background(), Config{
		Shards: 1, LifeWindow: time.Hour, MaxEntrySize: 64,
	}, &mockedClock{value: 10})
	noError(t, err)
	defer c.Close()
	initial := c.Capacity()
	for i := 0; i < 256; i++ {
		noError(t, c.Set("key", []byte{byte(i)}))
	}
	assertEqual(t, initial, c.Capacity())
	value, err := c.Get("key")
	noError(t, err)
	assertEqual(t, []byte{255}, value)
}

func TestWriteKeepsLiveZeroHash(t *testing.T) {
	s := initNewShard(Config{
		Shards: 1, LifeWindow: time.Minute, MaxEntrySize: 64,
	}, nil, &mockedClock{value: 10})

	noError(t, s.set("zero", 0, []byte("live")))
	noError(t, s.set("other", 1, []byte("other")))
	value, err := s.get("zero", 0)
	noError(t, err)
	assertEqual(t, []byte("live"), value)
}

func BenchmarkRefreshWorkingSet(b *testing.B) {
	keys := make([]string, 1024)
	for i := range keys {
		keys[i] = strconv.Itoa(i)
	}
	value := make([]byte, 64)
	config := Config{
		Shards: 1, LifeWindow: time.Hour, CleanWindow: time.Hour,
		MaxEntriesInWindow: len(keys), MaxEntrySize: 128,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := newBigCache(context.Background(), config, &mockedClock{value: 10})
		if err != nil {
			b.Fatal(err)
		}
		for round := 0; round < 32; round++ {
			for _, key := range keys {
				if err := c.Set(key, value); err != nil {
					b.Fatal(err)
				}
			}
			c.cleanUp(11)
		}
		b.ReportMetric(float64(c.Capacity()), "queue-bytes")
		c.Close()
	}
}
