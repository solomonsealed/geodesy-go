package projgrid

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// Of callers at the same time one reads, and the others wait for it. Each read
// takes a second here, of the time in the synctest bubble.
func TestCache(t *testing.T) {
	broken := errors.New("broken")
	type result struct {
		v     int
		err   error
		after time.Duration
	}
	// call has a caller for each timeout ask for the same value, one a
	// millisecond after the other. outcome gives each read's.
	call := func(c *cache[string, int], timeouts []time.Duration, outcome func(read int) (int, error)) (results []result, reads int) {
		results = make([]result, len(timeouts))
		var wg sync.WaitGroup
		for i, timeout := range timeouts {
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				start := time.Now()
				v, err := c.get(ctx, "g.tif", func() (int, error) {
					reads++
					n := reads
					select {
					case <-time.After(time.Second):
						return outcome(n)
					case <-ctx.Done():
						return 0, ctx.Err()
					}
				})
				results[i] = result{v, err, time.Since(start).Round(time.Second / 10)}
			})
			time.Sleep(time.Millisecond)
		}
		wg.Wait()
		return results, reads
	}
	const long = time.Hour
	for _, tc := range []struct {
		name     string
		timeouts []time.Duration
		outcome  func(read int) (int, error)
		want     []result
		reads    int
	}{
		{"a value", []time.Duration{long, long, long}, func(n int) (int, error) { return n, nil },
			[]result{{1, nil, time.Second}, {1, nil, time.Second}, {1, nil, time.Second}}, 1},
		{"a read that fails once", []time.Duration{long, long, long}, func(n int) (int, error) {
			if n == 1 {
				return 0, broken
			}
			return n, nil
		}, []result{{0, broken, time.Second}, {2, nil, 2 * time.Second}, {2, nil, 2 * time.Second}}, 2},
		{"reads that all fail", slices.Repeat([]time.Duration{long}, 5), func(n int) (int, error) { return 0, broken },
			[]result{{0, broken, time.Second}, {0, broken, 2 * time.Second}, {0, broken, 2 * time.Second}, {0, broken, 2 * time.Second}, {0, broken, 2 * time.Second}}, 2},
		{"a reader who leaves", []time.Duration{time.Second / 2, long, long}, func(n int) (int, error) { return n, nil },
			[]result{{0, context.DeadlineExceeded, time.Second / 2}, {2, nil, 3 * time.Second / 2}, {2, nil, 3 * time.Second / 2}}, 2},
		{"a caller who stops waiting", []time.Duration{long, time.Second / 2, long}, func(n int) (int, error) { return n, nil },
			[]result{{1, nil, time.Second}, {0, context.DeadlineExceeded, time.Second / 2}, {1, nil, time.Second}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var c cache[string, int]
				got, reads := call(&c, tc.timeouts, tc.outcome)
				for i, g := range got {
					if w := tc.want[i]; g.v != w.v || !errors.Is(g.err, w.err) || g.after != w.after {
						t.Errorf("caller %d: %+v, want %+v", i, g, w)
					}
				}
				if reads != tc.reads {
					t.Errorf("%d reads, want %d", reads, tc.reads)
				}
				// The value is kept, and an error is not.
				later, wantReads := tc.want[len(tc.want)-1].v, 0
				if later == 0 {
					later, wantReads = 9, 1
				}
				got, reads = call(&c, []time.Duration{long}, func(int) (int, error) { return 9, nil })
				if got[0].v != later || got[0].err != nil || reads != wantReads {
					t.Errorf("later: %+v after %d reads, want %d after %d", got[0], reads, later, wantReads)
				}
			})
		})
	}
}

// A read that panics leaves nothing behind, and those who waited go on.
func TestCachePanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c cache[string, int]
		go func() {
			defer func() { recover() }()
			c.get(t.Context(), "g.tif", func() (int, error) { time.Sleep(time.Second); panic("a broken file") })
		}()
		synctest.Wait()
		if v, err := c.get(t.Context(), "g.tif", func() (int, error) { return 1, nil }); v != 1 || err != nil {
			t.Errorf("%v, %v, want 1", v, err)
		}
	})
}

// A cache with a limit drops the values it has kept longest.
func TestCacheLimit(t *testing.T) {
	c := cache[string, int]{limit: 10, size: func(v int) int { return v }}
	var read []int
	for _, k := range []int{4, 3, 2, 4, 5, 3, 4, 10, 5} {
		v, err := c.get(t.Context(), fmt.Sprint(k), func() (int, error) { read = append(read, k); return k, nil })
		if v != k || err != nil {
			t.Errorf("%d: %v, %v", k, v, err)
		}
		if c.total > c.limit || len(c.values) != len(c.order) {
			t.Errorf("after %d: %v of %d, with %d values", k, c.order, c.total, len(c.values))
		}
	}
	// 5 drops 4, which drops 3 and 2 when it comes back, and so on.
	if want := []int{4, 3, 2, 5, 4, 10, 5}; !slices.Equal(read, want) {
		t.Errorf("read %v, want %v", read, want)
	}
}
