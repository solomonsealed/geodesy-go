package projgrid

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
	geotiff "github.com/solomonsealed/geotiff-go"
	"github.com/solomonsealed/geotiff-go/cog"
	zarr "github.com/solomonsealed/zarr-go"
)

// nodes is a cog.Source of one band of float32 values.
type nodes struct {
	width  int
	values []float32
}

func (nodes) Levels() []cog.Size { return []cog.Size{} }

func (n nodes) Read(_ context.Context, _ int, w geotiff.Window) (*zarr.NDArray, error) {
	b := make([]byte, 0, 4*w.Width*w.Height)
	for j := w.Row; j < w.Row+w.Height; j++ {
		for _, v := range n.values[j*n.width+w.Col : j*n.width+w.Col+w.Width] {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
	}
	return &zarr.NDArray{Shape: []uint64{1, uint64(w.Height), uint64(w.Width)}, DataType: zarr.MustDataType("float32"), Data: b}, nil
}

// gtx reads a GTX file's header and values, rows from the south.
func gtx(t *testing.T, path string) (lat0, lon0, dlat, dlon float64, rows, cols int, values []float32) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		Lat0, Lon0, DLat, DLon float64
		Rows, Cols             int32
	}
	r := bytes.NewReader(b)
	if err := binary.Read(r, binary.BigEndian, &h); err != nil {
		t.Fatal(err)
	}
	values = make([]float32, int(h.Rows)*int(h.Cols))
	if err := binary.Read(r, binary.BigEndian, values); err != nil {
		t.Fatal(err)
	}
	return h.Lat0, h.Lon0, h.DLat, h.DLon, int(h.Rows), int(h.Cols), values
}

// writeGrid writes the nodes of a GTX file as PROJ's GeoTIFF grids hold
// them: north up, longitudes as the GTX file gives them (0 to 360 for
// GEOID18), and nodata for nodes without data. With pixelIsPoint the file
// ties the first node to its pixel's centre, as PROJ's grids do; otherwise
// to its corner. GDAL's transform, which Spec takes, is of corners either
// way.
func writeGrid(t *testing.T, dir, name, path string, pixelIsPoint bool, holes ...int) {
	t.Helper()
	lat0, lon0, dlat, dlon, rows, cols, values := gtx(t, path)
	north := make([]float32, 0, len(values))
	for j := rows - 1; j >= 0; j-- {
		north = append(north, values[j*cols:(j+1)*cols]...)
	}
	for _, i := range holes {
		north[i] = -32768
	}
	top := lat0 + float64(rows-1)*dlat
	transform := [6]float64{lon0 - dlon/2, dlon, 0, top + dlat/2, 0, -dlat}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	spec := cog.Spec{Width: cols, Height: rows, Bands: 1, DataType: "float32", EPSG: 4326, NoData: -32768.0,
		Transform: transform, PixelIsPoint: pixelIsPoint, BlockSize: 32, Overviews: cog.Overviews{Mode: cog.OverviewsNone}}
	if err := cog.Write(context.Background(), cog.NewFileOutput(f), spec, nodes{cols, north}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// geoid18 are heights PROJ 9.7.1 shifts with the CDN's GEOID18:
//
//	echo "$lon $lat 0" | PROJ_NETWORK=ON cct -d 9 +proj=vgridshift +grids=us_noaa_g2018u0.tif +multiplier=1
var geoid18 = [][3]float64{
	{-122.3346, 47.6175, -23.706355952},
	{-122.3615, 47.5996, -23.647872590},
	{-122.2008, 47.6706, -23.709119697},
	{-122.4026, 47.4919, -23.028016096},
	{-122.3011, 47.6398, -23.752797432},
	{-122.0154, 47.8163, -22.962238002},
	{-122.9, 47.05, -21.543399811},
}

// A GeoTIFF grid reads as the GTX file it was written from, node for node,
// whether its pixels are points or areas, and interpolates as PROJ does with
// the whole of GEOID18, in windows too.
func TestVerticalGrid(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeGrid(t, dir, "point.tif", "../testdata/us_noaa_g2018u0_seattle.gtx", true)
	writeGrid(t, dir, "area.tif", "../testdata/us_noaa_g2018u0_seattle.gtx", false)
	src := New(zarr.NewLocalStoreReadOnly(dir))
	for _, name := range []string{"point.tif", "area.tif"} {
		for _, opts := range []*geodesy.VerticalGridOptions{
			nil,
			{West: -122.5, South: 47.4, East: -122.1, North: 47.75},
			{West: 237.5, South: 47.4, East: 237.9, North: 47.75},
		} {
			g, err := src.VerticalGrid(ctx, name, opts)
			if err != nil {
				t.Fatal(err)
			}
			if opts != nil {
				w, s, e, n := g.Bounds()
				if s > opts.South || n < opts.North || e-w > 0.45 {
					t.Errorf("%s %+v: window %v %v %v %v", name, opts, w, s, e, n)
				}
			}
			shift := &geodesy.VerticalShift{Grids: []*geodesy.VerticalGrid{g}, Multiplier: 1}
			for _, c := range geoid18 {
				if opts != nil && (c[0] < -122.5 || c[0] > -122.1 || c[1] < 47.4 || c[1] > 47.75) {
					continue
				}
				z, err := shift.Forward(c[0], c[1], 0)
				if err != nil || math.Abs(z-c[2]) > 1e-9 {
					t.Errorf("%s %+v (%v, %v): %.9f, %v, PROJ %.9f", name, opts, c[0], c[1], z, err, c[2])
				}
			}
		}
	}
	// A window is read once.
	a, _ := src.VerticalGrid(ctx, "point.tif", &geodesy.VerticalGridOptions{West: -122.5, South: 47.4, East: -122.1, North: 47.75})
	b, _ := src.VerticalGrid(ctx, "point.tif", &geodesy.VerticalGridOptions{West: -122.5, South: 47.4, East: -122.1, North: 47.75})
	if a == nil || a != b {
		t.Error("a window read twice is not cached")
	}
}

// Missing grids, areas a grid does not cover, and cells without data are
// errors callers can tell apart.
func TestVerticalGridErrors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	// The cell of (-122.3346, 47.6175), its four nodes without data.
	lat0, lon0, dlat, dlon, rows, cols, _ := gtx(t, "../testdata/us_noaa_g2018u0_seattle.gtx")
	top := lat0 + float64(rows-1)*dlat
	col := int(math.Floor((-122.3346 + 360 - lon0) / dlon))
	row := int(math.Floor((top - 47.6175) / dlat))
	writeGrid(t, dir, "holes.tif", "../testdata/us_noaa_g2018u0_seattle.gtx", true,
		row*cols+col, row*cols+col+1, (row+1)*cols+col, (row+1)*cols+col+1)
	src := New(zarr.NewLocalStoreReadOnly(dir))
	if _, err := src.VerticalGrid(ctx, "us_noaa_g2018u0.tif", nil); !errors.Is(err, geodesy.ErrGridNotFound) {
		t.Errorf("a missing grid: %v, want ErrGridNotFound", err)
	}
	if _, err := src.VerticalGrid(ctx, "holes.tif", &geodesy.VerticalGridOptions{West: 10, South: 10, East: 11, North: 11}); !errors.Is(err, geodesy.ErrOutsideDomain) {
		t.Errorf("an area outside the grid: %v, want ErrOutsideDomain", err)
	}
	g, err := src.VerticalGrid(ctx, "holes.tif", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := g.Value(-122.3346, 47.6175); !errors.Is(err, geodesy.ErrOutsideDomain) {
		t.Errorf("a cell without data: %v, %v, want ErrOutsideDomain", v, err)
	}
	// In the next cell, two of whose nodes have data, PROJ interpolates
	// between those.
	if v, err := g.Value(-122.3346+dlon, 47.6175); err != nil || math.IsNaN(v) {
		t.Errorf("a cell with two nodes without data: %v, %v", v, err)
	}
}
