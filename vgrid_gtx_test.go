package geodesy_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"testing"
	"testing/iotest"

	geo "github.com/solomonsealed/geodesy-go"
)

// gtx returns a GTX file: its 40-byte header, then values.
func gtx(lat0, lon0, dlat, dlon float64, rows, cols int32, values []float32) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, struct {
		Lat0, Lon0, DLat, DLon float64
		Rows, Cols             int32
	}{lat0, lon0, dlat, dlon, rows, cols})
	binary.Write(&b, binary.BigEndian, values)
	return b.Bytes()
}

// A GTX file shorter than its header claims fails with
// io.ErrUnexpectedEOF, having allocated in proportion to the bytes it
// holds, not to the header's claim (issue #9). ReadGTX made the whole
// []float32 from the header, and binary.Read the same again, before it read
// a value: a 40-byte file claiming 8192 × 8192 nodes allocated 512 MiB.
// The claim here is 4096 × 4096, so that the test costs 128 MiB, not 512,
// if the defect returns. The bound allows 16/3 bytes a byte held, for room
// that grows fourfold as values arrive, and 256 KiB for the 64 KiB piece read
// at a time. That room has just grown after 65,536 and 1,048,576 values.
func TestReadGTXTruncated(t *testing.T) {
	for _, held := range []int{0, 1, 65_536, 100_000, 1_048_577} {
		file := gtx(0, 0, 1e-3, 1e-3, 4096, 4096, make([]float32, held))
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err := geo.ReadGTX(bytes.NewReader(file))
		runtime.ReadMemStats(&after)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%d values of 4096 × 4096: err = %v, want io.ErrUnexpectedEOF", held, err)
		}
		if n, limit := after.TotalAlloc-before.TotalAlloc, uint64(16*len(file)/3+256<<10); n > limit {
			t.Errorf("%d bytes of GTX claiming 4096 × 4096 nodes: allocated %d bytes, want at most %d", len(file), n, limit)
		}
	}
}

// Reading a whole grid allocates little more than the grid: here one of 4.2 MB,
// the size of EGM96 at 15 arc-minutes.
func TestReadGTXAllocated(t *testing.T) {
	const rows, cols = 721, 1440
	file := gtx(-90, -180, 0.25, 0.25, rows, cols, make([]float32, rows*cols))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := geo.ReadGTX(bytes.NewReader(file))
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if n, size := after.TotalAlloc-before.TotalAlloc, uint64(4*rows*cols); n > size*3/2 {
		t.Errorf("allocated %d bytes for a grid of %d, want at most 1.5 times as much", n, size)
	}
}

// A grid of more values than ReadGTX reads at a time, given a few bytes a
// read, reads as NewVerticalGrid makes it from the same values.
func TestReadGTXPieces(t *testing.T) {
	const rows, cols = 157, 211 // 33 127 values: two pieces and part of a third
	values := make([]float32, rows*cols)
	for i := range values {
		values[i] = float32(i%2001-1000) / 4
	}
	values[0], values[16384], values[len(values)-1] = -88.8888, 1001, -1001 // no data
	g, err := geo.ReadGTX(iotest.HalfReader(bytes.NewReader(gtx(40, -120, 0.01, 0.02, rows, cols, values))))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 16384} {
		values[i] = float32(math.NaN())
	}
	values[len(values)-1] = float32(math.NaN())
	want, err := geo.NewVerticalGrid(-120, 40, 0.02, 0.01, cols, rows, values)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range []int{0, 1, 16383, 16384, 16385, 32767, 32768, rows*cols - 2, rows*cols - 1} {
		lon, lat := -120+0.02*float64(node%cols), 40+0.01*float64(node/cols)
		v, err := g.Value(lon, lat)
		w, werr := want.Value(lon, lat)
		if (err == nil) != (werr == nil) || err == nil && v != w {
			t.Errorf("node %d (%v, %v): %v %v, want %v %v", node, lon, lat, v, err, w, werr)
		}
	}
}

// FuzzReadGTX reads any bytes as a GTX file. It must not panic, and a grid
// comes back exactly when the error is nil.
//
//	go test -run '^$' -fuzz FuzzReadGTX -fuzztime 20s .
func FuzzReadGTX(f *testing.F) {
	for _, path := range []string{"testdata/vgrid_regional.gtx", "testdata/vgrid_global.gtx"} {
		b, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add(gtx(0, 0, 1e-3, 1e-3, 8192, 8192, []float32{1, 2, 3}))
	f.Add(gtx(-90, 180, 30, 30, 2, 2, []float32{-88.8888, 1001, 0, 1}))
	f.Fuzz(func(t *testing.T, b []byte) {
		g, err := geo.ReadGTX(bytes.NewReader(b))
		if (g == nil) == (err == nil) {
			t.Errorf("ReadGTX = %v, %v", g, err)
		}
	})
}
