package zendesk

import (
	"container/list"
	"sync"
	"time"
)

// Tuned for the webhook processor: ~hundreds of agents/orgs is plenty,
// 5-minute TTL avoids serving stale identity through long bursts while
// keeping the cache useful inside a 10-event-per-minute burst.
const (
	enrichmentCacheCapacity = 256
	enrichmentCacheTTL      = 5 * time.Minute
)

// lruCache is a small thread-safe LRU+TTL cache used by WebhookProcessor to
// avoid re-fetching the same Zendesk user/organization across consecutive
// webhook events. Generic over key and value so we can reuse it for both
// *User and *Organization.
type lruCache[K comparable, V any] struct {
	mu      sync.Mutex
	entries map[K]*list.Element
	lru     *list.List
	cap     int
	ttl     time.Duration
	now     func() time.Time // injectable for tests
}

type lruEntry[K comparable, V any] struct {
	key       K
	val       V
	expiresAt time.Time
}

func newLRUCache[K comparable, V any](capacity int, ttl time.Duration) *lruCache[K, V] {
	return &lruCache[K, V]{
		entries: make(map[K]*list.Element, capacity),
		lru:     list.New(),
		cap:     capacity,
		ttl:     ttl,
		now:     time.Now,
	}
}

// Get returns the cached value and true if present and unexpired. Touches
// the LRU position on hit. Expired entries are removed eagerly.
func (c *lruCache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero V
	elem, ok := c.entries[key]
	if !ok {
		return zero, false
	}
	e := elem.Value.(*lruEntry[K, V])
	if c.now().After(e.expiresAt) {
		c.lru.Remove(elem)
		delete(c.entries, key)
		return zero, false
	}
	c.lru.MoveToFront(elem)
	return e.val, true
}

// Put inserts or refreshes a value. Evicts least-recently-used on overflow.
func (c *lruCache[K, V]) Put(key K, val V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.entries[key]; ok {
		e := elem.Value.(*lruEntry[K, V])
		e.val = val
		e.expiresAt = c.now().Add(c.ttl)
		c.lru.MoveToFront(elem)
		return
	}
	e := &lruEntry[K, V]{key: key, val: val, expiresAt: c.now().Add(c.ttl)}
	elem := c.lru.PushFront(e)
	c.entries[key] = elem
	if c.lru.Len() > c.cap {
		oldest := c.lru.Back()
		if oldest != nil {
			c.lru.Remove(oldest)
			delete(c.entries, oldest.Value.(*lruEntry[K, V]).key)
		}
	}
}

// Len returns the current entry count (primarily for tests).
func (c *lruCache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lru.Len()
}
