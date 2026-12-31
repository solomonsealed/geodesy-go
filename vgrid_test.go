package geodesy_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

func readGTX(t *testing.T, path string) *geo.VerticalGrid {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := geo.ReadGTX(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// A point, its height, and the height PROJ shifts it to (NaN where PROJ
// fails: outside the grid, or in a cell without data).
type vgridCase struct{ lon, lat, z, want float64 }

// Heights PROJ 9.7.1 shifts with the test grids:
//
//	echo "$lon $lat $z" | cct -d 9 +proj=vgridshift +grids=$PWD/testdata/vgrid_regional.gtx +multiplier=1
//
// vgrid_regional.gtx has 9 × 7 nodes from (125°W, 24°N), 0.5° by 0.25°,
// without data at its south-west node (2000 m), at one inner node and at
// the four of its north-east cell (-88.8888). vgrid_global.gtx has 12 × 7
// nodes from (180°E, 90°S), 30° apart, which PROJ moves to 180°W.
var (
	regionalCases = []vgridCase{
		{-124.9, 24.1, 0, -28.654423347},
		{-123.1, 24.8, 10, -19.066455205},
		{-122.75, 24.6, 0, -30.989374638},
		{-121.2, 25.2, 0, -32.009499359},
		{-124.6, 24.05, 0, -27.376904533},
		{-123.37, 25.13, 100, 72.238295657},
		{-121.0001, 25.4999, 0, math.NaN()}, // no data
		{-121.1, 25.4, 0, math.NaN()},
		{-125.1, 24.5, 0, math.NaN()}, // outside
		{-123, 26, 0, math.NaN()},
	}
	globalCases = []vgridCase{
		{-179.9, 0.5, 0, 19.045534331},
		{179.9, -0.5, 0, 18.945534331},
		{175, 45, 0, 23.276716550},
		{-175, -45, 0, 14.276716709},
		{0.1, 89.5, 0, 7.954465666},
		{10, -89.5, 0, -9.503433416},
		{-30.5, 10.2, 0, 1.420705003},
		{200, 10, 0, 19.106866201},
		{-200, 10, 0, 19.106866201},
		{150.3, 60.1, 0, 23.683696308},
	}
)

func checkShift(t *testing.T, label string, s *geo.VerticalShift, cases []vgridCase) {
	t.Helper()
	for _, c := range cases {
		z, err := s.Forward(c.lon, c.lat, c.z)
		switch {
		case math.IsNaN(c.want):
			if !errors.Is(err, geo.ErrOutsideDomain) {
				t.Errorf("%s (%v, %v): %v, %v, want ErrOutsideDomain", label, c.lon, c.lat, z, err)
			}
			continue
		case err != nil:
			t.Errorf("%s (%v, %v): %v", label, c.lon, c.lat, err)
			continue
		case math.Abs(z-c.want) > 1e-9:
			t.Errorf("%s (%v, %v): %.9f, PROJ %.9f", label, c.lon, c.lat, z, c.want)
		}
		// Back again, and the other way with the opposite multiplier, as
		// cct -I +multiplier=-1.
		if back, err := s.Inverse(c.lon, c.lat, z); err != nil || math.Abs(back-c.z) > 1e-9 {
			t.Errorf("%s (%v, %v): back to %v, %v", label, c.lon, c.lat, back, err)
		}
		neg := geo.VerticalShift{Grids: s.Grids, Multiplier: -s.Multiplier}
		if inv, err := neg.Inverse(c.lon, c.lat, c.z); err != nil || math.Abs(inv-c.want) > 1e-9 {
			t.Errorf("%s (%v, %v): inverse of the negative %v, %v", label, c.lon, c.lat, inv, err)
		}
	}
}

func TestVerticalShiftMatchesPROJ(t *testing.T) {
	regional := readGTX(t, "testdata/vgrid_regional.gtx")
	global := readGTX(t, "testdata/vgrid_global.gtx")
	checkShift(t, "regional", &geo.VerticalShift{Grids: []*geo.VerticalGrid{regional}, Multiplier: 1}, regionalCases)
	checkShift(t, "global", &geo.VerticalShift{Grids: []*geo.VerticalGrid{global}, Multiplier: 1}, globalCases)
	// The first grid covering a point applies.
	both := &geo.VerticalShift{Grids: []*geo.VerticalGrid{regional, global}, Multiplier: 1}
	checkShift(t, "both", both, regionalCases[:6])
	checkShift(t, "both", both, globalCases[:2])
	checkBounds(t, global, -180, -90, 150, 90)
}

// EGM96 heights by PROJ 9.7.1, with the grid PROJ's data package
// installs:
//
//	echo "$lon $lat $z" | cct -d 9 +proj=vgridshift +grids=egm96_15.gtx +multiplier=1
func TestEGM96MatchesPROJ(t *testing.T) {
	var path string
	for _, dir := range []string{os.Getenv("PROJ_DATA"), "/usr/share/proj", "/usr/local/share/proj", "/opt/homebrew/share/proj"} {
		if p := filepath.Join(dir, "egm96_15.gtx"); dir != "" {
			if _, err := os.Stat(p); err == nil {
				path = p
				break
			}
		}
	}
	if path == "" {
		t.Skip("egm96_15.gtx (PROJ's data) is not installed")
	}
	g := readGTX(t, path)
	checkShift(t, "egm96_15.gtx", &geo.VerticalShift{Grids: []*geo.VerticalGrid{g}, Multiplier: 1}, []vgridCase{
		{-122.3321, 47.6062, 0, -22.284891609},
		{-104.9903, 39.7392, 1600, 1583.018859574},
		{-77.0369, 38.9072, 0, -33.240646584},
		{-149.9003, 61.2181, 30, 38.332744640},
		{-66.1057, 18.4655, 10, -34.696148052},
		{179.9, -16.5, 0, 53.043659210},
		{-179.95, 51.2, 0, -3.667186146},
		{0, 89.99, 0, 13.618102188},
		{86.925, 27.9881, 8848, 8819.133571057},
		{2.3522, 48.8566, 0, 44.563863568},
	})
}

// gtxValues returns a GTX file's header fields and values.
func gtxValues(t *testing.T, path string) (lat0, lon0, dlat, dlon float64, rows, cols int, values []float32) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := func(i int) float64 {
		var u uint64
		for _, c := range b[i : i+8] {
			u = u<<8 | uint64(c)
		}
		return math.Float64frombits(u)
	}
	n := func(i int) int { return int(b[i])<<24 | int(b[i+1])<<16 | int(b[i+2])<<8 | int(b[i+3]) }
	lat0, lon0, dlat, dlon, rows, cols = f(0), f(8), f(16), f(24), n(32), n(36)
	for i := 40; i+4 <= len(b); i += 4 {
		values = append(values, math.Float32frombits(uint32(n(i))))
	}
	return
}

// A northUp grid is a GTX file's nodes with rows from the north, as
// GeoTIFF stores them and as a GridSource reads them, and missing data as
// NaN.
type northUp struct {
	lon0, lat0, dlon, dlat float64 // the node of the first column and row
	width, height          int
	values                 []float32
}

func gtxNorthUp(t *testing.T, path string, longitudeOffset float64) *northUp {
	t.Helper()
	lat0, lon0, dlat, dlon, rows, cols, values := gtxValues(t, path)
	if lon0 >= 180 {
		lon0 -= 360
	}
	g := &northUp{lon0: lon0 + longitudeOffset, lat0: lat0 + float64(rows-1)*dlat, dlon: dlon, dlat: -dlat, width: cols, height: rows}
	for j := range rows {
		g.values = append(g.values, values[(rows-1-j)*cols:(rows-j)*cols]...)
	}
	for i, v := range g.values {
		if v == -88.8888 || v > 1000 {
			g.values[i] = float32(math.NaN())
		}
	}
	return g
}

// read reads the grid's nodes in a window, as a GridSource does with
// VerticalGridOptions.Window.
func (g *northUp) read(t *testing.T, opts *geo.VerticalGridOptions) (*geo.VerticalShift, error) {
	t.Helper()
	c0, c1, r0, r1 := opts.Window(g.lon0, g.lat0, g.dlon, g.dlat, g.width, g.height)
	if c0 >= c1 || r0 >= r1 {
		return nil, fmt.Errorf("%w: window outside the grid", geo.ErrOutsideDomain)
	}
	var values []float32
	for j := r0; j < r1; j++ {
		values = append(values, g.values[j*g.width+c0:j*g.width+c1]...)
	}
	v, err := geo.NewVerticalGrid(g.lon0+float64(c0)*g.dlon, g.lat0+float64(r0)*g.dlat, g.dlon, g.dlat, c1-c0, r1-r0, values)
	if err != nil {
		return nil, err
	}
	return &geo.VerticalShift{Grids: []*geo.VerticalGrid{v}, Multiplier: 1}, nil
}

func (g *northUp) mustRead(t *testing.T, opts *geo.VerticalGridOptions) *geo.VerticalShift {
	t.Helper()
	s, err := g.read(t, opts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A grid read in north-up rows interpolates as PROJ does with the same grid
// as a GTX file; windows of it too (VerticalGridOptions.Window).
func TestVerticalGridWindow(t *testing.T) {
	regional := gtxNorthUp(t, "testdata/vgrid_regional.gtx", 0)
	checkShift(t, "north-up", regional.mustRead(t, nil), regionalCases)

	// The nodes around 124.7°W to 122.5°W, 24.4°N to 25.2°N.
	box := &geo.VerticalGridOptions{West: -124.7, South: 24.4, East: -122.5, North: 25.2}
	w := regional.mustRead(t, box)
	checkBounds(t, w.Grids[0], -125, 24.25, -122, 25.25)
	var inside []vgridCase
	for _, c := range regionalCases {
		if c.lon >= box.West && c.lon <= box.East && c.lat >= box.South && c.lat <= box.North {
			inside = append(inside, c)
		}
	}
	if len(inside) != 3 {
		t.Fatalf("%d cases in the window", len(inside))
	}
	checkShift(t, "window", w, inside)
	// Regional grids such as GEOID18 use positive longitudes west of
	// Greenwich. Window selection must recognize both representations,
	// just as interpolation of a loaded grid does.
	positive := gtxNorthUp(t, "testdata/vgrid_regional.gtx", 360)
	w = positive.mustRead(t, box)
	checkBounds(t, w.Grids[0], 235, 24.25, 238, 25.25)
	checkShift(t, "positive longitude grid", w, inside)
	w = regional.mustRead(t, &geo.VerticalGridOptions{West: 235.3, South: 24.4, East: 237.5, North: 25.2})
	checkBounds(t, w.Grids[0], -125, 24.25, -122, 25.25)
	checkShift(t, "positive longitude window", w, inside)

	// A regional grid spanning the antimeridian only needs the nodes
	// around that part of the grid.
	crossing := gtxNorthUp(t, "testdata/vgrid_regional.gtx", 302)
	w = crossing.mustRead(t, &geo.VerticalGridOptions{West: 179.1, South: 24.4, East: -179.1, North: 25.2})
	checkBounds(t, w.Grids[0], 179, 24.25, 181, 25.25)
	c := regionalCases[3]
	c.lon += 302 - 360
	checkShift(t, "regional seam", w, []vgridCase{c})
	if _, err := regional.read(t, &geo.VerticalGridOptions{West: 10, South: 10, East: 11, North: 11}); !errors.Is(err, geo.ErrOutsideDomain) {
		t.Errorf("window outside the grid: %v", err)
	}

	// Windows of a global grid: within it, and across its seam, where
	// every column is read.
	global := gtxNorthUp(t, "testdata/vgrid_global.gtx", 0)
	checkShift(t, "global north-up", global.mustRead(t, nil), globalCases)
	w = global.mustRead(t, &geo.VerticalGridOptions{West: -40, South: 0, East: 5, North: 20})
	checkBounds(t, w.Grids[0], -60, -30, 30, 30)
	checkShift(t, "global window", w, globalCases[6:7])
	for _, tc := range []struct {
		box          geo.VerticalGridOptions
		south, north float64
		cases        []vgridCase
	}{
		{geo.VerticalGridOptions{West: 170, South: -50, East: -170, North: 50}, -60, 60, globalCases[:4]},
		{geo.VerticalGridOptions{West: 175, South: -50, East: 179.9, North: 50}, -60, 60, globalCases[:4]},
		{geo.VerticalGridOptions{West: 140, South: 40, East: 200, North: 70}, 30, 90, globalCases[2:3]},
	} {
		w = global.mustRead(t, &tc.box)
		checkBounds(t, w.Grids[0], -180, tc.south, 150, tc.north)
		checkShift(t, "global seam", w, tc.cases)
	}
}

// A grid of the world can end with its first column again, as NGA's file of
// EGM96 does (WW15MGH.GRD, 1441 columns from 0° to 360°). It gives the heights
// PROJ gives with each column once, however many turns away the longitude is.
func TestRepeatedColumns(t *testing.T) {
	global := gtxNorthUp(t, "testdata/vgrid_global.gtx", 0)
	for _, west := range []int{-180, 0} {
		for _, repeated := range []int{0, 1, 5} {
			g := *global
			g.lon0, g.width, g.values = float64(west), global.width+repeated, nil
			for i := range g.width * g.height {
				col := i%g.width + (west+180)/30
				g.values = append(g.values, global.values[i/g.width*global.width+col%global.width])
			}
			for _, turn := range []float64{-720, -360, 0, 360} {
				var cases []vgridCase
				for _, c := range globalCases {
					c.lon += turn
					cases = append(cases, c)
				}
				checkShift(t, fmt.Sprintf("%d columns from %d°", g.width, west), g.mustRead(t, nil), cases)
			}
		}
	}
}

// A window has the values of the whole grid at the edges of its area, also where
// they are on nodes and rounding puts the window's outer nodes 1e-14° inside
// them. The grid is laid out as PROJ's us_nga_egm08_25.tif, whose spacing has
// no exact binary value. PROJ reads the whole grid, and has the South Pole:
//
//	echo "10 -90 0 0" | PROJ_NETWORK=ON cct -d 6 +proj=vgridshift +grids=us_nga_egm08_25.tif +multiplier=1
//	#  10.000000   -90.000000  -30.149969        0.0000
func TestWindowEdges(t *testing.T) {
	const lon0, lat0, step, width, height = -180.0, 90.0, 0.041666666666666664, 8640, 4321
	plane := func(lon, lat float64) float64 { return lat + lon/10 }
	var g *geo.VerticalGrid
	windows, lost := 0, 0
	check := func(west, south, east, north float64) {
		o := &geo.VerticalGridOptions{West: west, South: south, East: east, North: north}
		c0, c1, r0, r1 := o.Window(lon0, lat0, step, -step, width, height)
		var values []float32
		for j := r0; j < r1; j++ {
			for i := c0; i < c1; i++ {
				values = append(values, float32(plane(lon0+float64(i)*step, lat0-float64(j)*step)))
			}
		}
		var err error
		if g, err = geo.NewVerticalGrid(lon0+float64(c0)*step, lat0-float64(r0)*step, step, -step, c1-c0, r1-r0, values); err != nil {
			t.Fatal(err)
		}
		windows++
		for _, p := range [][2]float64{{west, south}, {east, south}, {west, north}, {east, north}} {
			if v, err := g.Value(p[0], p[1]); err != nil || math.Abs(v-plane(p[0], p[1])) > 1e-4 {
				if lost++; lost <= 3 {
					t.Errorf("%+v: at %v: %v, %v", *o, p, v, err)
				}
				break
			}
		}
	}
	for k := range 600 {
		check(9.9, -90, 10.1, -89.9+0.1*float64(k))
	}
	for i := range 1400 {
		west, south := float64(i)/4-178, float64(i*7%680)/4-86
		check(west, south, west+0.5, south+0.25)
	}
	if lost > 0 {
		t.Errorf("%d of %d windows lack a corner of their area", lost, windows)
	}

	// A point outside by more than rounding still has no value.
	w, s, e, n := g.Bounds()
	for _, p := range [][2]float64{{w - 1e-9, s}, {e + 1e-9, s}, {w, s - 1e-9}, {w, n + 1e-9}} {
		if v, err := g.Value(p[0], p[1]); !errors.Is(err, geo.ErrOutsideDomain) {
			t.Errorf("at %v, outside %v %v %v %v: %v, %v, want ErrOutsideDomain", p, w, s, e, n, v, err)
		}
	}
	// Of two grids that meet, the one that has the point applies, as in PROJ.
	south, _ := geo.NewVerticalGrid(0, 40, 10, 10, 2, 2, []float32{1, 1, 1, 1})
	north, _ := geo.NewVerticalGrid(0, 50, 10, 10, 2, 2, []float32{2, 2, 2, 2})
	both := geo.VerticalShift{Grids: []*geo.VerticalGrid{south, north}, Multiplier: 1}
	for lat, want := range map[float64]float64{50: 1, 50 + 1e-12: 2} {
		if z, err := both.Forward(5, lat, 0); err != nil || math.Abs(z-want) > 1e-9 {
			t.Errorf("at %v°N, where two grids meet: %v, %v, want %v", lat, z, err, want)
		}
	}
}

func checkBounds(t *testing.T, g *geo.VerticalGrid, west, south, east, north float64) {
	t.Helper()
	w, s, e, n := g.Bounds()
	if math.Abs(w-west) > 1e-12 || math.Abs(s-south) > 1e-12 || math.Abs(e-east) > 1e-12 || math.Abs(n-north) > 1e-12 {
		t.Errorf("bounds %v %v %v %v, want %v %v %v %v", w, s, e, n, west, south, east, north)
	}
}

func TestNewVerticalGrid(t *testing.T) {
	// Rows from the north and columns from the east are the same grid.
	a, err := geo.NewVerticalGrid(10, 50, 1, 1, 2, 2, []float32{1, 2, 3, 4})
	if err != nil {
		t.Fatal(err)
	}
	values := []float32{4, 3, 2, 1}
	b, err := geo.NewVerticalGrid(11, 51, -1, -1, 2, 2, values)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(values, []float32{4, 3, 2, 1}) {
		t.Errorf("NewVerticalGrid changed its values to %v", values)
	}
	clear(values) // the grid has its own
	for _, p := range [][2]float64{{10.25, 50.75}, {10, 50}, {11, 51}, {10.5, 50.1}} {
		va, errA := a.Value(p[0], p[1])
		vb, errB := b.Value(p[0], p[1])
		if errA != nil || errB != nil || va != vb {
			t.Errorf("%v: %v %v, %v %v", p, va, errA, vb, errB)
		}
	}
	if v, err := a.Value(10.25, 50.75); err != nil || math.Abs(v-2.75) > 1e-12 {
		t.Errorf("bilinear: %v %v", v, err)
	}
	for _, bad := range []func() (*geo.VerticalGrid, error){
		func() (*geo.VerticalGrid, error) { return geo.NewVerticalGrid(0, 0, 1, 1, 2, 2, []float32{1, 2, 3}) },
		func() (*geo.VerticalGrid, error) { return geo.NewVerticalGrid(0, 0, 0, 1, 2, 2, []float32{1, 2, 3, 4}) },
		func() (*geo.VerticalGrid, error) {
			return geo.NewVerticalGrid(math.NaN(), 0, 1, 1, 2, 2, []float32{1, 2, 3, 4})
		},
	} {
		if _, err := bad(); err == nil {
			t.Error("invalid grid accepted")
		}
	}
	if _, err := geo.ReadGTX(bytes.NewReader(make([]byte, 39))); err == nil {
		t.Error("short GTX header accepted")
	}
	if _, err := geo.ReadGTX(bytes.NewReader(gtx(0, 0, math.Inf(1), 1, 1, 1, []float32{1}))); err == nil {
		t.Error("infinite GTX spacing accepted")
	}
}

// An infinite coordinate, which PROJ gives a point that it could not transform,
// is outside every grid, and so is NaN. Go converts the column NaN to an integer
// that depends on the platform: in wasm and on arm64 to 0, which is one (issue
// #70). PROJ 9.9.0's vgridshift fails for the infinite ones too ("Invalid
// longitude").
func TestInfiniteCoordinates(t *testing.T) {
	world, err := geo.NewVerticalGrid(-180, -90, 10, 10, 36, 19, make([]float32, 36*19))
	if err != nil {
		t.Fatal(err)
	}
	region, err := geo.NewVerticalGrid(0, 0, 10, 10, 9, 9, make([]float32, 81))
	if err != nil {
		t.Fatal(err)
	}
	inf, nan := math.Inf(1), math.NaN()
	for _, p := range [][2]float64{{inf, 45}, {-inf, 45}, {nan, 45}, {inf, 90}, {45, inf}, {45, -inf}, {45, nan}, {inf, inf}, {nan, nan}} {
		for name, g := range map[string]*geo.VerticalGrid{"world": world, "region": region} {
			if v, err := g.Value(p[0], p[1]); !errors.Is(err, geo.ErrOutsideDomain) {
				t.Errorf("%s: Value(%v, %v) = %v, %v, want ErrOutsideDomain", name, p[0], p[1], v, err)
			}
		}
		shift := &geo.VerticalShift{Grids: []*geo.VerticalGrid{region, world}, Multiplier: 1}
		if z, err := shift.Forward(p[0], p[1], 100); !errors.Is(err, geo.ErrOutsideDomain) {
			t.Errorf("Forward(%v, %v, 100) = %v, %v, want ErrOutsideDomain", p[0], p[1], z, err)
		}
		if math.Abs(p[0]) <= 180 {
			continue
		}
		area := &geo.VerticalGridOptions{West: p[0], South: 1, East: p[0], North: 2}
		if c0, c1, _, _ := area.Window(-180, -90, 10, 10, 36, 19); c0 < c1 {
			t.Errorf("the window at %v has the columns [%v, %v) of the world, want none", p[0], c0, c1)
		}
	}
	// Without limits in longitude, a window has every column.
	area := &geo.VerticalGridOptions{West: -inf, South: 1, East: inf, North: 2}
	for _, c := range [][2]float64{{-180, 36}, {0, 9}} {
		if c0, c1, _, _ := area.Window(c[0], -90, 10, 10, int(c[1]), 19); c0 != 0 || c1 != int(c[1]) {
			t.Errorf("the window without limits has the columns [%v, %v) from %v°, want all %v", c0, c1, c[0], c[1])
		}
	}
}

// A GridMap gives its grids whole, and refuses names it does not have.
func TestGridMap(t *testing.T) {
	ctx := context.Background()
	regional := readGTX(t, "testdata/vgrid_regional.gtx")
	m := geo.GridMap{"vgrid_regional.gtx": regional}
	g, err := m.VerticalGrid(ctx, "vgrid_regional.gtx", &geo.VerticalGridOptions{West: -124, South: 24.5, East: -123, North: 25})
	if err != nil || g != regional {
		t.Errorf("%v, %v", g, err)
	}
	if _, err := m.VerticalGrid(ctx, "us_noaa_g2018u0.tif", nil); !errors.Is(err, geo.ErrGridNotFound) {
		t.Errorf("a missing grid: %v, want ErrGridNotFound", err)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.VerticalGrid(done, "vgrid_regional.gtx", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read: %v", err)
	}
}

// Synthetic VERTCON-style grid from #57. Reference heights supplied there:
// PROJ 9.7.1, cct -d 9 +proj=vgridshift +grids=./test.gtx +multiplier=0.001
// with longitude, latitude, 0, 0 as input and the buffer below as test.gtx.
func TestGTXScaledNodes(t *testing.T) {
	grid, err := geo.ReadGTX(bytes.NewReader(gtx(40, -112, .05, .05, 3, 3, []float32{900, 950, 1010, 980, 1020, 1100, 1050, 1200, 1700})))
	if err != nil {
		t.Fatal(err)
	}
	shift := geo.VerticalShift{Grids: []*geo.VerticalGrid{grid}, Multiplier: .001}
	for _, pt := range []struct{ lon, lat, height float64 }{
		{-111.99, 40.01, .9256}, {-111.96, 40.02, .9688}, {-111.94, 40.04, 1.0212}, {-111.92, 40.08, 1.3272},
	} {
		got, err := shift.Forward(pt.lon, pt.lat, 0)
		if err != nil || math.IsNaN(got) || math.Abs(got-pt.height) > 1e-9 {
			t.Errorf("(%g, %g): got %g, %v, want %g", pt.lon, pt.lat, got, err, pt.height)
		}
	}
	// Without the multiplier, 1010 and more are missing data (+multiplier=1).
	if got, err := grid.Value(-111.99, 40.01); err != nil || math.Abs(got-921.666666667) > 1e-9 {
		t.Errorf("unscaled lookup beside missing data: got %.9f, %v, want 921.666666667", got, err)
	}
	if _, err := grid.Value(-111.92, 40.08); !errors.Is(err, geo.ErrOutsideDomain) {
		t.Errorf("unscaled lookup: got %v, want ErrOutsideDomain", err)
	}
	shift.Multiplier = -1
	if _, err := shift.Forward(-111.92, 40.08, 0); !errors.Is(err, geo.ErrOutsideDomain) {
		t.Errorf("negative multiplier: got %v, want ErrOutsideDomain", err)
	}
}

// The nodes of VERTCON's vertcone.gtx around Eastport, Maine, in millimetres.
// The grid has no data from 66.95°W eastwards and says so with 9999, which
// PROJ 9.7.1 takes for 9.999 m. PROJ's GeoTIFF of the same grid has nodata
// there, and gives the heights ReadGTX's grid gives:
//
//	echo "-66.985 44.906 0 0" | cct -d 9 +proj=vgridshift +grids=vertcone.gtx +multiplier=0.001
//	#  -66.985000000   44.906000000    2.868490868        0.0000
//	echo "-66.985 44.906 0 0" | PROJ_NETWORK=ON cct -d 9 +proj=vgridshift +grids=us_noaa_vertcone.tif +multiplier=1
//	#  -66.985000000   44.906000000   -0.187441612        0.0000
func TestGTXNodesWithoutData(t *testing.T) {
	grid, err := geo.ReadGTX(bytes.NewReader(gtx(44.85, -67.05, .05, .05, 3, 4, []float32{
		-183.38650512695312, -170.5352020263672, 9999, 9999, // 44.85°N, from 67.05°W
		-190.53939819335938, -187.1282958984375, 9999, 9999,
		-191.46319580078125, -189.7393035888672, 9999, 9999,
	})))
	if err != nil {
		t.Fatal(err)
	}
	shift := geo.VerticalShift{Grids: []*geo.VerticalGrid{grid}, Multiplier: .001}
	for _, pt := range []struct {
		name             string
		lon, lat, height float64
	}{
		{"west of Eastport", -67.01, 44.92, -.188719941},
		{"Eastport", -66.985, 44.906, -.187441612},
		{"Lubec", -66.984, 44.861, -.174185685},
	} {
		// The GeoTIFF holds metres as float32, a few nm from the millimetres here.
		if got, err := shift.Forward(pt.lon, pt.lat, 0); err != nil || math.Abs(got-pt.height) > 1e-8 {
			t.Errorf("%s: got %.9f, %v, want %.9f", pt.name, got, err, pt.height)
		}
	}
	if got, err := shift.Forward(-66.92, 44.9, 0); !errors.Is(err, geo.ErrOutsideDomain) {
		t.Errorf("between nodes without data: got %.9f, %v, want ErrOutsideDomain", got, err)
	}
}
