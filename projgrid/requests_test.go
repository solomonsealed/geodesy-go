package projgrid

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	geodesy "github.com/solomonsealed/geodesy-go"
	"github.com/solomonsealed/geotiff-go/cog"
	zarr "github.com/solomonsealed/zarr-go"
)

// requests is a store that counts its requests. Each takes 30 ms, about what one
// to PROJ's CDN takes, and fails if fail says so.
type requests struct {
	zarr.Store
	n    atomic.Int64
	fail func(n int64) bool
}

func (s *requests) Get(ctx context.Context, key string, r zarr.ByteRange) ([]byte, bool, error) {
	n := s.n.Add(1)
	time.Sleep(30 * time.Millisecond)
	if s.fail != nil && s.fail(n) {
		return nil, false, errors.New("no answer")
	}
	return s.Store.Get(ctx, key, r)
}

// world is a grid of the world, "world.tif": nodes 1° apart from 180°W and 90°N,
// as PROJ's world grids have them, in 6 × 3 tiles of 64° each.
func world(t *testing.T) *zarr.MemoryStore {
	t.Helper()
	const cols, rows = 360, 181
	values := make([]float32, cols*rows)
	for i := range values {
		values[i] = float32(30 * math.Sin(float64(i%cols)/12) * math.Cos(float64(i/cols)/10))
	}
	path := filepath.Join(t.TempDir(), "world.tif")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	spec := cog.Spec{Width: cols, Height: rows, Bands: 1, DataType: "float32", EPSG: 4326, PixelIsPoint: true, BlockSize: 64,
		Transform: [6]float64{-180.5, 1, 0, 90.5, 0, -1}, Overviews: cog.Overviews{Mode: cog.OverviewsNone}}
	if err := cog.Write(context.Background(), cog.NewFileOutput(f), spec, nodes{cols, values}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	st := zarr.NewMemoryStore()
	if err := st.Set(context.Background(), "world.tif", b); err != nil {
		t.Fatal(err)
	}
	return st
}

// around returns the options for a window of 2° around a point.
func around(lon, lat float64) *geodesy.VerticalGridOptions {
	return &geodesy.VerticalGridOptions{West: lon - 1, South: lat - 1, East: lon + 1, North: lat + 1}
}

// A Source opens a file once and reads a tile of it once, for one window or for
// many, and for callers one after the other or at once. The windows have the
// heights of the whole grid.
func TestSourceRequests(t *testing.T) {
	st := world(t)
	whole, err := New(st).VerticalGrid(context.Background(), "world.tif", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		file   string
		area   func(i int) *geodesy.VerticalGridOptions // of the i-th of 100 windows
		want   int64                                    // requests by callers one after the other
		atOnce int64                                    // and by callers at once
	}{
		{"one window", "world.tif", func(int) *geodesy.VerticalGridOptions { return around(-122.3, 47.6) }, 2, 2},
		{"windows in one tile", "world.tif", func(i int) *geodesy.VerticalGridOptions { return around(-150+float64(i%10), 50+float64(i/10)) }, 2, 2},
		{"windows around a corner of tiles", "world.tif", func(i int) *geodesy.VerticalGridOptions {
			return around(-116+float64(i%10-5)/20, 26+float64(i/10-5)/20)
		}, 2, 2},
		{"the whole grid", "world.tif", func(int) *geodesy.VerticalGridOptions { return nil }, 2, 2},
		{"no such grid", "moon.tif", func(int) *geodesy.VerticalGridOptions { return nil }, 100, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				read := func(src *Source, i int) {
					area := tc.area(i)
					g, err := src.VerticalGrid(t.Context(), tc.file, area)
					if tc.file == "moon.tif" {
						if !errors.Is(err, geodesy.ErrGridNotFound) {
							t.Errorf("window %d: %v, want ErrGridNotFound", i, err)
						}
						return
					}
					if err != nil {
						t.Errorf("window %d: %v", i, err)
						return
					}
					if area == nil {
						area = around(10, 10)
					}
					for _, p := range [][2]float64{{area.West, area.South}, {area.West + 0.7, area.North - 0.9}, {area.East, area.North}} {
						v, err := g.Value(p[0], p[1])
						want, _ := whole.Value(p[0], p[1])
						if err != nil || math.Abs(v-want) > 1e-9 {
							t.Errorf("window %d at %v: %v, %v, want %v", i, p, v, err, want)
						}
					}
				}
				one := &requests{Store: st}
				src := New(one)
				for i := range 100 {
					read(src, i)
				}
				if n := one.n.Load(); n != tc.want {
					t.Errorf("one after the other: %d requests, want %d", n, tc.want)
				}
				all := &requests{Store: st}
				src = New(all)
				var wg sync.WaitGroup
				for i := range 100 {
					wg.Go(func() { read(src, i) })
				}
				wg.Wait()
				if n := all.n.Load(); n != tc.atOnce {
					t.Errorf("at once: %d requests, want %d", n, tc.atOnce)
				}
			})
		})
	}
}

// A request that fails is an error for the caller who made it. The next one
// reads again, and opens the file again too: it may have been replaced.
func TestSourceFailedRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &requests{Store: world(t), fail: func(n int64) bool { return n == 1 || n == 3 }}
		src := New(st)
		for i, want := range []int64{1, 3, 5, 5} { // no file; no tile; both; kept
			g, err := src.VerticalGrid(t.Context(), "world.tif", around(-122.3, 47.6))
			if (g != nil) != (i >= 2) || (err == nil) != (i >= 2) || st.n.Load() != want {
				t.Errorf("call %d: %v, %v after %d requests, want %d", i+1, g, err, st.n.Load(), want)
			}
		}
	})
}

// A Source keeps the tiles it read last, up to a limit.
func TestSourceKeepsTiles(t *testing.T) {
	st := &requests{Store: world(t)}
	src := New(st)
	src.tiles.limit = 4 * (64 * 64 * 4) // four of the grid's 18 tiles
	for i, tc := range []struct {
		lon, lat float64
		want     int64 // requests so far
	}{{-150, 60, 2}, {-90, 60, 3}, {-20, 60, 4}, {40, 60, 5}, {-151, 61, 5}, {100, 60, 6}, {-91, 61, 6}, {-152, 62, 7}} {
		if _, err := src.VerticalGrid(context.Background(), "world.tif", around(tc.lon, tc.lat)); err != nil {
			t.Fatal(err)
		}
		if n := st.n.Load(); n != tc.want || src.tiles.total > src.tiles.limit {
			t.Errorf("window %d: %d requests, want %d, and %d bytes kept", i+1, n, tc.want, src.tiles.total)
		}
	}
}
