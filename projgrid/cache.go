package projgrid

import (
	"context"
	"fmt"
	"sync"
)

// A cache keeps the values that were read for its keys. A caller who wants one
// that another is reading waits for it.
//
// A failed read is not kept. Those who waited for it try again, but only once:
// what fails then began after they had called, as without the cache. If it
// failed because the reader's context ended, that says nothing about the value,
// and does not count.
type cache[K comparable, V any] struct {
	limit int         // the most that the values may have in size together; 0 for no limit
	size  func(V) int // the size of a value, if there is a limit

	mu     sync.Mutex
	values map[K]V
	order  []K // the keys of values, oldest first, if there is a limit
	total  int // the size of the values
	reads  map[K]*pending[V]
}

// A pending value is one that a caller is reading.
type pending[V any] struct {
	done  chan struct{} // closed when the read has ended
	value V
	err   error
	gone  bool // the reader's context ended, or it panicked
}

// get returns the value of a key, and reads it if it is not kept.
func (c *cache[K, V]) get(ctx context.Context, key K, read func() (V, error)) (V, error) {
	for waited := false; ; {
		c.mu.Lock()
		if v, ok := c.values[key]; ok {
			c.mu.Unlock()
			return v, nil
		}
		p, ok := c.reads[key]
		if !ok {
			p = &pending[V]{done: make(chan struct{}), gone: true}
			if c.reads == nil {
				c.reads, c.values = map[K]*pending[V]{}, map[K]V{}
			}
			c.reads[key] = p
			c.mu.Unlock()
			defer c.finish(key, p)
			p.value, p.err = read()
			p.gone = p.err != nil && ctx.Err() != nil
			return p.value, p.err
		}
		c.mu.Unlock()
		select {
		case <-p.done:
		case <-ctx.Done():
			var none V
			return none, fmt.Errorf("projgrid: grid %v: %w", key, ctx.Err())
		}
		if !p.gone && (p.err == nil || waited) {
			return p.value, p.err
		}
		waited = waited || !p.gone
	}
}

// finish ends a read. It keeps the value, if there is one, and drops the oldest
// if that is too much.
func (c *cache[K, V]) finish(key K, p *pending[V]) {
	c.mu.Lock()
	delete(c.reads, key)
	if !p.gone && p.err == nil {
		c.values[key] = p.value
		if c.limit > 0 {
			c.order, c.total = append(c.order, key), c.total+c.size(p.value)
		}
		for c.total > c.limit {
			oldest := c.order[0]
			c.order, c.total = c.order[1:], c.total-c.size(c.values[oldest])
			delete(c.values, oldest)
		}
	}
	c.mu.Unlock()
	close(p.done)
}

// drop forgets the value of a key, in a cache without a limit.
func (c *cache[K, V]) drop(key K) {
	c.mu.Lock()
	delete(c.values, key)
	c.mu.Unlock()
}
