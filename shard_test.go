package bigcache

import (
	"testing"
	"time"

	"github.com/allegro/bigcache/v3/queue"
)

func TestShardOnEvictWithShortEntries(t *testing.T) {
	t.Parallel()

	clock := &mockedClock{value: 1000}
	cfg := DefaultConfig(10 * time.Second)
	cfg.MaxEntrySize = 100
	shard := initNewShard(cfg, func(wrappedEntry []byte, reason RemoveReason) {}, clock)

	for length := 0; length < headersSizeInBytes; length++ {
		dummy := make([]byte, length)
		evicted := false
		evictFn := func(reason RemoveReason) error {
			evicted = true
			assertEqual(t, Expired, reason)
			return nil
		}

		res := shard.onEvict(dummy, 1000, evictFn)
		assertEqual(t, true, res)
		assertEqual(t, true, evicted)
	}
}

func TestShardCleanUpWithShortEntries(t *testing.T) {
	t.Parallel()

	clock := &mockedClock{value: 1000}
	cfg := DefaultConfig(10 * time.Second)
	cfg.MaxEntrySize = 100
	cfg.CleanWindow = 1 * time.Second
	onRemoveCalled := false
	shard := initNewShard(cfg, func(wrappedEntry []byte, reason RemoveReason) {
		onRemoveCalled = true
	}, clock)

	for length := 0; length < headersSizeInBytes; length++ {
		_, err := shard.entries.Push(make([]byte, length))
		noError(t, err)
	}

	err := shard.set("validKey", 12345, []byte("validValue"))
	noError(t, err)

	shard.cleanUp(1000)
	assertEqual(t, false, onRemoveCalled)

	val, err := shard.get("validKey", 12345)
	noError(t, err)
	assertEqual(t, []byte("validValue"), val)
}

func TestShardSetWithShortEntriesWhenCleanWindowDisabled(t *testing.T) {
	t.Parallel()

	clock := &mockedClock{value: 1000}
	cfg := DefaultConfig(10 * time.Second)
	cfg.MaxEntrySize = 100
	cfg.CleanWindow = 0
	onRemoveCalled := false
	shard := initNewShard(cfg, func(wrappedEntry []byte, reason RemoveReason) {
		onRemoveCalled = true
	}, clock)

	_, err := shard.entries.Push([]byte{})
	noError(t, err)

	err = shard.set("key1", 111, []byte("val1"))
	noError(t, err)
	assertEqual(t, false, onRemoveCalled)

	val, err := shard.get("key1", 111)
	noError(t, err)
	assertEqual(t, []byte("val1"), val)
}

func TestShardSetWithShortEntriesOnNoSpace(t *testing.T) {
	t.Parallel()

	clock := &mockedClock{value: 1000}
	cfg := DefaultConfig(10 * time.Second)
	shard := initNewShard(cfg, func(wrappedEntry []byte, reason RemoveReason) {}, clock)
	// The wrapped value fits only after both short entries are evicted.
	shard.entries = *queue.NewBytesQueue(64, 64, false)
	for _, dummy := range [][]byte{nil, {1, 2, 3, 4}} {
		_, err := shard.entries.Push(dummy)
		noError(t, err)
	}

	value := make([]byte, 40)
	noError(t, shard.set("key", 1, value))
	assertEqual(t, 1, shard.entries.Len())

	got, err := shard.get("key", 1)
	noError(t, err)
	assertEqual(t, value, got)
}

func TestShardRemoveOldestEntryWithShortEntry(t *testing.T) {
	t.Parallel()

	clock := &mockedClock{value: 1000}
	cfg := DefaultConfig(10 * time.Second)
	cfg.MaxEntrySize = 100
	onRemoveCalled := false
	shard := initNewShard(cfg, func(wrappedEntry []byte, reason RemoveReason) {
		onRemoveCalled = true
	}, clock)

	for length := 0; length < headersSizeInBytes; length++ {
		_, err := shard.entries.Push(make([]byte, length))
		noError(t, err)

		err = shard.removeOldestEntry(Expired)
		noError(t, err)
		assertEqual(t, false, onRemoveCalled)
	}
}
