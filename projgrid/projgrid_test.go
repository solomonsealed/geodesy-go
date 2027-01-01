package projgrid

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
	geotiff "github.com/solomonsealed/geotiff-go"
	"github.com/solomonsealed/geotiff-go/cog"
	"github.com/solomonsealed/geotiff-go/geokeys"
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

// writeGeoKeys writes a grid of 8 × 6 nodes, 1° apart, each holding its
// column. The first pixel's coordinates in the file are 10°E, 50°N. keys are
// the GeoKeys, which can refer to seven doubles; if it is nil the file has
// none. It writes keys that cog.Write does not.
func writeGeoKeys(t *testing.T, path string, keys []uint16) {
	t.Helper()
	const width, height, doubles, pixels, directory = 8, 6, 8, 136, 328
	type entry struct {
		Tag, Type    uint16
		Count, Value uint32
	}
	ifd := []entry{
		{256, 3, 1, width}, {257, 3, 1, height}, {258, 3, 1, 32}, {259, 3, 1, 1}, {262, 3, 1, 1},
		{273, 4, 1, pixels}, {277, 3, 1, 1}, {278, 3, 1, height}, {279, 4, 1, 4 * width * height},
		{339, 3, 1, 3}, {33550, 12, 3, doubles}, {33922, 12, 6, doubles + 24},
	}
	var dir []uint16
	if keys != nil {
		dir = append([]uint16{1, 1, 0, uint16(len(keys) / 4)}, keys...)
		ifd = append(ifd, entry{34735, 3, uint32(len(dir)), directory}, entry{34736, 12, 7, doubles + 72})
	}
	values := make([]float32, width*height)
	for i := range values {
		values[i] = float32(i % width)
	}
	var b bytes.Buffer
	for _, v := range []any{
		[]byte("II*\x00"), uint32(directory + 2*len(dir)),
		[16]float64{1, 1, 0 /* the scale */, 0, 0, 0, 10, 50, 0 /* the tiepoint */}, // and the seven
		values, dir, uint16(len(ifd)), ifd, uint32(0),
	} {
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// PROJ takes a file's coordinates for those of pixels' centres unless its
// GeoKeys say PixelIsArea, and a file without GeoKeys to be on longitude and
// latitude. The values are what PROJ 9.7.1 gives at 12°E, 47°N:
//
//	echo "12 47 0" | cct -d 9 +proj=vgridshift +grids=./point.tif +multiplier=1
//
// geotiff-go does not accept GeoKeys that share more than a few values, or
// that refer to values the file does not have. Such a grid is refused, as it
// could be on other coordinates. PROJ gives 2 for the two of them at points.
func TestVerticalGridGeoKeys(t *testing.T) {
	var (
		geographic = []uint16{1024, 0, 1, 2}
		projected  = []uint16{1024, 0, 1, 1}
		area       = []uint16{1025, 0, 1, 1}
		point      = []uint16{1025, 0, 1, 2}
		other      = []uint16{1025, 0, 1, 0}
		wgs84      = []uint16{2048, 0, 1, 4326}
		shared     = []uint16{2057, 34736, 7, 0, 2062, 34736, 7, 0} // two keys with the same seven doubles
		outside    = []uint16{2057, 34736, 1, 99}
		utm        = []uint16{3072, 0, 1, 32633}
	)
	dir := t.TempDir()
	src := New(zarr.NewLocalStoreReadOnly(dir))
	for _, tc := range []struct {
		name string
		keys []uint16
		want float64
		err  error
	}{
		{"point.tif", slices.Concat(geographic, point, wgs84), 2, nil},
		{"area.tif", slices.Concat(geographic, area, wgs84), 1.5, nil},
		{"other-raster-type.tif", slices.Concat(geographic, other, wgs84), 2, nil},
		{"no-raster-type.tif", slices.Concat(geographic, wgs84), 2, nil},
		{"no-geokeys.tif", nil, 2, nil},
		{"point-shared.tif", slices.Concat(geographic, point, wgs84, shared), 0, geodesy.ErrUnsupported},
		{"point-outside.tif", slices.Concat(geographic, point, wgs84, outside), 0, geodesy.ErrUnsupported},
		{"utm.tif", slices.Concat(projected, point, utm), 0, geodesy.ErrUnsupported},
		{"utm-shared.tif", slices.Concat(projected, point, shared, utm), 0, geodesy.ErrUnsupported},
	} {
		writeGeoKeys(t, filepath.Join(dir, tc.name), tc.keys)
		g, err := src.VerticalGrid(context.Background(), tc.name, nil)
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.err)
		}
		if err != nil || tc.err != nil {
			continue
		}
		if v, err := g.Value(12, 47); err != nil || math.Abs(v-tc.want) > 1e-9 {
			t.Errorf("%s: %v, %v at 12°E, 47°N, PROJ %v", tc.name, v, err, tc.want)
		}
	}
}

// bands is a cog.Source of bands of int32 or float32 pixels.
type bands struct {
	dataType string
	count    int
	at       func(band, col, row int) float64
}

func (bands) Levels() []cog.Size { return []cog.Size{} }

func (s bands) Read(_ context.Context, _ int, w geotiff.Window) (*zarr.NDArray, error) {
	var b []byte
	for band := range s.count {
		for row := w.Row; row < w.Row+w.Height; row++ {
			for col := w.Col; col < w.Col+w.Width; col++ {
				v := s.at(band, col, row)
				if s.dataType == "int32" {
					b = binary.LittleEndian.AppendUint32(b, uint32(int32(v)))
				} else {
					b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
				}
			}
		}
	}
	return &zarr.NDArray{Shape: []uint64{uint64(s.count), uint64(w.Height), uint64(w.Width)}, DataType: zarr.MustDataType(s.dataType), Data: b}, nil
}

// The heights are those PROJ reads, from the band it reads: the pixels times
// the band's scale plus its offset, whatever its unit. PROJ compares nodata
// as a float32, with the pixel and with the height. The grids have 8 × 6
// nodes, 1° apart, the first at 10°E, 50°N, and their heights are their
// columns. nodata.tif and nodata-scale.tif have no data at 12°E, 47°N, and
// nodata-height.tif none along 12°E, where the height is the nodata value.
// The values are what PROJ 9.7.1 gives at 12.25°E, 47.25°N:
//
//	echo "12.25 47.25 0" | cct -d 9 +proj=vgridshift +grids=./scale.tif +multiplier=1
//
// It refuses no-heights.tif, whose bands hold no heights. It gives 2.25 for
// latin1.tif too, but the unit there is not UTF-8, so geotiff-go cannot read
// the metadata, and projgrid refuses the grid rather than give 2250. The only
// item in the metadata of empty-item.tif has no value, so nothing is lost.
func TestVerticalGridValues(t *testing.T) {
	number := func(v float64) *float64 { return &v }
	thousands := func(_, col, _ int) float64 { return 1000 * float64(col) }
	hole := func(nodata, factor float64) func(band, col, row int) float64 {
		return func(_, col, row int) float64 {
			if col == 2 && row == 3 {
				return nodata
			}
			return factor * float64(col)
		}
	}
	dir := t.TempDir()
	src := New(zarr.NewLocalStoreReadOnly(dir))
	for _, tc := range []struct {
		name     string
		dataType string
		nodata   any
		bands    []cog.BandInfo
		at       func(band, col, row int) float64
		want     float64
		err      error
	}{
		{"scale.tif", "int32", nil, []cog.BandInfo{{Scale: number(0.001)}}, thousands, 2.25, nil},
		{"offset.tif", "int32", nil, []cog.BandInfo{{Scale: number(0.01), Offset: number(5), Unit: "foot"}},
			func(_, col, _ int) float64 { return 100 * float64(col-5) }, 2.25, nil},
		{"nodata.tif", "float32", -88.8888, nil, hole(-88.8888, 1), 2.571428571, nil},
		{"nodata-scale.tif", "int32", 9999000, []cog.BandInfo{{Scale: number(0.001)}}, hole(9999000, 1000), 2.571428571, nil},
		{"nodata-height.tif", "int32", 2, []cog.BandInfo{{Scale: number(0.001)}}, thousands, 3, nil},
		{"third-band.tif", "int32", nil,
			[]cog.BandInfo{{Description: "latitude_offset"}, {Description: "longitude_offset"}, {Description: "ellipsoidal_height_offset", Scale: number(0.001)}},
			func(band, col, _ int) float64 { return 1000 * float64(100*(2-band)+col) }, 2.25, nil},
		{"last-band.tif", "float32", nil, []cog.BandInfo{{Description: "hydroid_height"}, {Description: "vertical_offset"}},
			func(band, col, _ int) float64 { return float64(100*(1-band) + col) }, 2.25, nil},
		{"first-band.tif", "float32", nil, []cog.BandInfo{{Description: "geoid_undulation"}, {Description: "uncertainty"}},
			func(band, col, _ int) float64 { return float64(100*band + col) }, 2.25, nil},
		{"no-heights.tif", "float32", nil, []cog.BandInfo{{Description: "latitude_offset"}, {Description: "longitude_offset"}},
			func(_, col, _ int) float64 { return float64(col) }, 0, geodesy.ErrUnsupported},
		{"second-band.tif", "float32", -88.8888,
			[]cog.BandInfo{{Description: "geoid_undulation", Offset: number(1)}, {Description: "hydroid_height", Scale: number(0.5)}},
			hole(-88.8888, 2), 2.571428571, nil},
		{"latin1.tif", "int32", nil, []cog.BandInfo{{Scale: number(0.001), Unit: "m\xe8tre"}}, thousands, 0, geodesy.ErrUnsupported},
		{"empty-item.tif", "float32", nil, []cog.BandInfo{{Metadata: map[string]string{"SOURCE": ""}}},
			func(_, col, _ int) float64 { return float64(col) }, 2.25, nil},
	} {
		f, err := os.Create(filepath.Join(dir, tc.name))
		if err != nil {
			t.Fatal(err)
		}
		spec := cog.Spec{Width: 8, Height: 6, Bands: max(1, len(tc.bands)), DataType: tc.dataType, EPSG: 4326, NoData: tc.nodata,
			Transform: [6]float64{9.5, 1, 0, 50.5, 0, -1}, PixelIsPoint: true, BandInfo: tc.bands, Overviews: cog.Overviews{Mode: cog.OverviewsNone}}
		if err := cog.Write(context.Background(), cog.NewFileOutput(f), spec, bands{tc.dataType, spec.Bands, tc.at}); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		g, err := src.VerticalGrid(context.Background(), tc.name, nil)
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.err)
		}
		if err != nil || tc.err != nil {
			continue
		}
		if v, err := g.Value(12.25, 47.25); err != nil || math.Abs(v-tc.want) > 1e-9 {
			t.Errorf("%s: %v, %v at 12.25°E, 47.25°N, PROJ %v", tc.name, v, err, tc.want)
		}
	}
}

// PROJ reads the scale and the offset of a band in its metadata only. For one
// band with a vertical CRS, GDAL and geotiff-go read them in the Z values of
// the location tags instead: tags.tif has them there, and both.tif has 1 and 0
// there and its scale and offset in the metadata. The values are what PROJ
// 9.7.1 gives at 12.25°E, 47.25°N, with the command above.
func TestVerticalGridLocationTags(t *testing.T) {
	scale, offset := 0.001, 5.0
	dir := t.TempDir()
	src := New(zarr.NewLocalStoreReadOnly(dir))
	for _, tc := range []struct {
		name string
		crs  uint16 // the vertical one: geotiff-go writes the tags for 5773, EGM96 height, as GDAL does, and not for 5000, which is none
		want float64
	}{
		{"tags.tif", 5773, 2250},
		{"both.tif", 5000, 7.25},
	} {
		path := filepath.Join(dir, tc.name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		keys := &geokeys.Directory{Version: 1, Revision: 1, Minor: 1, Keys: []geokeys.Key{
			{ID: geokeys.GTModelType, Short: []uint16{geokeys.ModelGeographic}},
			{ID: geokeys.GeodeticCRS, Short: []uint16{4326}},
			{ID: geokeys.VerticalCRS, Short: []uint16{tc.crs}},
		}}
		spec := cog.Spec{Width: 8, Height: 6, Bands: 1, DataType: "int32", GeoKeys: keys, GeoTIFFVersion: "1.1", Transform: [6]float64{9.5, 1, 0, 50.5, 0, -1},
			PixelIsPoint: true, BandInfo: []cog.BandInfo{{Scale: &scale, Offset: &offset}}, Overviews: cog.Overviews{Mode: cog.OverviewsNone}}
		if err := cog.Write(context.Background(), cog.NewFileOutput(f), spec, bands{"int32", 1, func(_, col, _ int) float64 { return 1000 * float64(col) }}); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if tc.name == "both.tif" { // the Z value of ModelPixelScale, from 0 to 1
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			doubles := func(v ...float64) []byte {
				var b []byte
				for _, v := range v {
					b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
				}
				return b
			}
			if n := bytes.Count(b, doubles(1, 1, 0)); n != 1 {
				t.Fatalf("%d places that could be ModelPixelScale", n)
			}
			if err := os.WriteFile(path, bytes.Replace(b, doubles(1, 1, 0), doubles(1, 1, 1), 1), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		g, err := src.VerticalGrid(context.Background(), tc.name, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if v, err := g.Value(12.25, 47.25); err != nil || math.Abs(v-tc.want) > 1e-9 {
			t.Errorf("%s: %v, %v at 12.25°E, 47.25°N, PROJ %v", tc.name, v, err, tc.want)
		}
	}
}

// With a negative y scale, PROJ takes the first row of a grid for the
// southernmost, and GDAL and geotiff-go for the northernmost. In a file of
// several grids, PROJ reads a point from the innermost one around it. Neither
// is read. A further image without coordinates is no grid, to PROJ either, and
// neither is an overview. The metadata of overviews.tif is not UTF-8, but says
// nothing about its band, so the grid is read.
func TestVerticalGridLayouts(t *testing.T) {
	dir := t.TempDir()
	src := New(zarr.NewLocalStoreReadOnly(dir))
	path := filepath.Join(dir, "point.tif")
	writeGeoKeys(t, path, []uint16{1024, 0, 1, 2, 1025, 0, 1, 2, 2048, 0, 1, 4326})
	point, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	negative := slices.Clone(point)
	negative[23] ^= 0x80 // the sign of the y scale
	// Its image twice: the file ends with the IFD, and the IFD with the
	// offset of the next.
	size := len(point)
	two := append(slices.Clone(point), point[binary.LittleEndian.Uint32(point[4:]):]...)
	binary.LittleEndian.PutUint32(two[size-4:], uint32(size))
	unplaced := slices.Clone(two)
	binary.LittleEndian.PutUint16(unplaced[size+2+10*12:], 33551) // for the second's ModelPixelScale
	var overviews cog.Buffer
	spec := cog.Spec{Width: 64, Height: 48, Bands: 1, DataType: "float32", BlockSize: 16, Overviews: cog.Overviews{Resampling: cog.Nearest},
		EPSG: 4326, PixelIsPoint: true, Transform: [6]float64{9.5, 1, 0, 50.5, 0, -1}, Metadata: map[string]string{"AREA": "Qu\xe9bec"}}
	column := func(_, col, _ int) float64 { return float64(col) }
	if err := cog.Write(context.Background(), &overviews, spec, bands{"float32", 1, column}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		file []byte
		err  error
	}{
		{"negative-y.tif", negative, geodesy.ErrUnsupported},
		{"two-grids.tif", two, geodesy.ErrUnsupported},
		{"unplaced.tif", unplaced, nil},
		{"overviews.tif", overviews.Bytes(), nil},
	} {
		if err := os.WriteFile(filepath.Join(dir, tc.name), tc.file, 0o644); err != nil {
			t.Fatal(err)
		}
		g, err := src.VerticalGrid(context.Background(), tc.name, nil)
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.err)
		}
		if err != nil || tc.err != nil {
			continue
		}
		if v, err := g.Value(12, 47); err != nil || math.Abs(v-2) > 1e-9 {
			t.Errorf("%s: %v, %v at 12°E, 47°N, PROJ 2", tc.name, v, err)
		}
	}
}

// Reading a whole grid allocates the bytes of its file, its pixels, their
// heights and NewVerticalGrid's copy of those. That is four times the memory of
// the grid, if the file is not compressed.
func TestWholeGridAllocated(t *testing.T) {
	const cols, rows = 1440, 721
	values := make([]float32, cols*rows)
	for i := range values {
		values[i] = float32(i%cols) / 16
	}
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "world.tif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	spec := cog.Spec{Width: cols, Height: rows, Bands: 1, DataType: "float32", EPSG: 4326, PixelIsPoint: true, BlockSize: 256, Compress: cog.None,
		Transform: [6]float64{-180.125, 0.25, 0, 90.125, 0, -0.25}, Overviews: cog.Overviews{Mode: cog.OverviewsNone}}
	if err := cog.Write(context.Background(), cog.NewFileOutput(f), spec, nodes{cols, values}); err != nil {
		t.Fatal(err)
	}
	src := New(zarr.NewLocalStoreReadOnly(dir))
	// TotalAlloc counts every byte allocated, and collections do not lower it.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	g, err := src.VerticalGrid(context.Background(), "world.tif", nil)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := g.Value(-180+0.25*700, 47.5); err != nil || math.Abs(v-700./16) > 1e-9 {
		t.Errorf("%v, %v, want %v", v, err, 700./16)
	}
	const size = 4 * cols * rows
	if allocated := float64(after.TotalAlloc - before.TotalAlloc); allocated > 4.5*size {
		t.Errorf("%.1f MB allocated for a grid of %.1f MB, %.1f times as much, want at most 4.5", allocated/1e6, size/1e6, allocated/size)
	}
}
