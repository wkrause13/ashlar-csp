package zendesk

import (
	"sync"
	"testing"
	"time"
)

// TestLRUCache_HitReturnsValue verifies that a value placed in the cache can
// be retrieved with the same key.
func TestLRUCache_HitReturnsValue(t *testing.T) {
	c := newLRUCache[int64, string](8, time.Minute)
	c.Put(1, "alice")
	got, ok := c.Get(1)
	if !ok {
		t.Fatal("Get returned ok=false after Put, want true")
	}
	if got != "alice" {
		t.Errorf("Get returned %q, want %q", got, "alice")
	}
}

// TestLRUCache_MissReturnsFalse verifies that Get on an unseen key returns
// the zero value and false.
func TestLRUCache_MissReturnsFalse(t *testing.T) {
	c := newLRUCache[int64, string](8, time.Minute)
	got, ok := c.Get(42)
	if ok {
		t.Errorf("Get returned ok=true for missing key, want false")
	}
	if got != "" {
		t.Errorf("Get returned %q, want zero value", got)
	}
}

// TestLRUCache_ExpiredEntryEvicted verifies that an entry past its TTL is
// reported as a miss and removed from the cache.
func TestLRUCache_ExpiredEntryEvicted(t *testing.T) {
	c := newLRUCache[int64, string](8, 30*time.Second)
	t0 := time.Unix(1_700_000_000, 0)
	c.now = func() time.Time { return t0 }

	c.Put(1, "alice")
	if c.Len() != 1 {
		t.Fatalf("Len after Put = %d, want 1", c.Len())
	}

	// Advance the clock past the TTL.
	c.now = func() time.Time { return t0.Add(31 * time.Second) }

	_, ok := c.Get(1)
	if ok {
		t.Error("Get returned ok=true for expired entry, want false")
	}
	if c.Len() != 0 {
		t.Errorf("Len after expired Get = %d, want 0 (entry must be removed)", c.Len())
	}
}

// TestLRUCache_RefreshOnPut verifies that re-Putting a key resets its
// expiration so the entry remains valid past the original deadline.
func TestLRUCache_RefreshOnPut(t *testing.T) {
	c := newLRUCache[int64, string](8, 30*time.Second)
	t0 := time.Unix(1_700_000_000, 0)
	c.now = func() time.Time { return t0 }

	c.Put(1, "v1")

	// Advance to 20s and refresh; new expiry should be t0+20+30 = t0+50.
	c.now = func() time.Time { return t0.Add(20 * time.Second) }
	c.Put(1, "v2")

	// Advance to t0+40s: original Put would have expired at t0+30, but
	// the refresh pushes expiry to t0+50, so this should be a hit.
	c.now = func() time.Time { return t0.Add(40 * time.Second) }
	got, ok := c.Get(1)
	if !ok {
		t.Fatal("Get at t0+40s returned ok=false, want true (Put at t0+20s should have refreshed expiry)")
	}
	if got != "v2" {
		t.Errorf("Get returned %q, want %q (latest value)", got, "v2")
	}

	// Advance past refreshed expiry; should miss.
	c.now = func() time.Time { return t0.Add(51 * time.Second) }
	if _, ok := c.Get(1); ok {
		t.Error("Get past refreshed expiry returned ok=true, want false")
	}
}

// TestLRUCache_EvictsLRUWhenAtCapacity verifies that adding the (cap+1)th
// entry evicts the least-recently-used entry.
func TestLRUCache_EvictsLRUWhenAtCapacity(t *testing.T) {
	c := newLRUCache[int64, string](3, time.Minute)
	c.Put(1, "A")
	c.Put(2, "B")
	c.Put(3, "C")
	c.Put(4, "D") // should evict 1 (LRU)

	if _, ok := c.Get(1); ok {
		t.Error("Get(1) returned ok=true, want false (1 should have been evicted)")
	}
	for k, want := range map[int64]string{2: "B", 3: "C", 4: "D"} {
		got, ok := c.Get(k)
		if !ok {
			t.Errorf("Get(%d) returned ok=false, want true", k)
			continue
		}
		if got != want {
			t.Errorf("Get(%d) returned %q, want %q", k, got, want)
		}
	}
	if c.Len() != 3 {
		t.Errorf("Len = %d, want 3 (cache should stay at capacity)", c.Len())
	}
}

// TestLRUCache_GetTouchesLRU verifies that Get'ing an entry moves it to the
// MRU position, so the next eviction targets a different entry.
func TestLRUCache_GetTouchesLRU(t *testing.T) {
	c := newLRUCache[int64, string](3, time.Minute)
	c.Put(1, "A")
	c.Put(2, "B")
	c.Put(3, "C")

	// Touch 1; the new LRU should be 2.
	if _, ok := c.Get(1); !ok {
		t.Fatal("Get(1) returned ok=false, want true")
	}

	c.Put(4, "D") // should evict 2, NOT 1

	if _, ok := c.Get(2); ok {
		t.Error("Get(2) returned ok=true, want false (2 should have been evicted after touching 1)")
	}
	if _, ok := c.Get(1); !ok {
		t.Error("Get(1) returned ok=false, want true (1 was touched, should not be evicted)")
	}
	if _, ok := c.Get(3); !ok {
		t.Error("Get(3) returned ok=false, want true")
	}
	if _, ok := c.Get(4); !ok {
		t.Error("Get(4) returned ok=false, want true")
	}
}

// TestLRUCache_RaceDetector spawns concurrent readers and writers on
// overlapping keys to confirm the cache is safe under -race.
func TestLRUCache_RaceDetector(t *testing.T) {
	c := newLRUCache[int64, int](64, time.Minute)

	const goroutines = 50
	const opsPerGoroutine = 200

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func(id int) {
			defer wg.Done()
			for i := 0; i < opsPerGoroutine; i++ {
				key := int64((id + i) % 16) // overlap across goroutines
				if i%2 == 0 {
					c.Put(key, id*1000+i)
				} else {
					_, _ = c.Get(key)
				}
			}
		}(g)
	}
	wg.Wait()
}
