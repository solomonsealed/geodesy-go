package projgrid

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
	"github.com/solomonsealed/geodesy-go/frame"
)

// The live tests read PROJ's grids from the CDN, and run PROJ's cct and
// cs2cs, if they are installed, with PROJ_NETWORK=ON: set GEODESY_PROJ=1.
func live(t *testing.T) *Source {
	t.Helper()
	if os.Getenv("GEODESY_PROJ") == "" {
		t.Skip("set GEODESY_PROJ=1 to read grids from cdn.proj.org and compare with PROJ")
	}
	src, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// proj runs a PROJ program, if it is installed, on lines of input, with the
// CDN's grids, and returns each line's numbers: nil for a line it fails.
func proj(t *testing.T, program string, args []string, lines []string) ([][]float64, bool) {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		t.Logf("%s is not installed: comparing with the recorded answers only", program)
		return nil, false
	}
	version, _ := exec.Command("cs2cs").CombinedOutput()
	t.Logf("%s, from %s", strings.TrimSpace(strings.SplitN(string(version), "\n", 2)[0]), program)
	cmd := exec.Command(program, args...)
	cmd.Env = append(os.Environ(), "PROJ_NETWORK=ON")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", program, err)
	}
	var rows [][]float64
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "# Record"):
			rows = append(rows, nil) // cct's report of a point it failed
			continue
		case strings.HasPrefix(line, "#") || strings.HasPrefix(line, " ("):
			continue
		}
		var row []float64
		for _, f := range strings.Fields(line) {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				row = nil
				break
			}
			row = append(row, v)
		}
		rows = append(rows, row)
	}
	if len(rows) != len(lines) {
		t.Fatalf("%s: %d results for %d points", program, len(rows), len(lines))
	}
	return rows, true
}

// TestLiveVerticalGrids compares bounded windows of PROJ's GEOID18 and
// EGM2008 GeoTIFFs on the CDN with PROJ's vgridshift, forward and inverse, as
// geozarr-go's TestPublicVerticalGrids compares them with pyproj's: at four
// sites in the contiguous US, and for EGM2008 also at Everest and the
// antimeridian. Canada's HT2, compared at three sites there, holds int32
// millimetres with a scale.
func TestLiveVerticalGrids(t *testing.T) {
	src := live(t)
	us := [][2]float64{{-122.3321, 47.6062}, {-104.9903, 39.7392}, {-77.0369, 38.9072}, {-78, 38.036}}
	for _, tc := range []struct {
		grid  string
		sites [][2]float64
	}{
		{"us_noaa_g2018u0.tif", us},
		{"us_nga_egm08_25.tif", append(us, [2]float64{86.925, 27.9881}, [2]float64{179.99, -16.5})},
		{"ca_nrc_HT2_2010v70.tif", [][2]float64{{-123.1207, 49.2827}, {-90, 49.5}, {-79.3832, 43.6532}}},
	} {
		t.Run(tc.grid, func(t *testing.T) {
			ctx := context.Background()
			var lines []string
			var shifts []*geodesy.VerticalShift
			var points [][3]float64
			for _, site := range tc.sites {
				lon, lat := site[0], site[1]
				g, err := src.VerticalGrid(ctx, tc.grid, &geodesy.VerticalGridOptions{West: lon - 0.02, East: lon + 0.02, South: lat - 0.02, North: lat + 0.02})
				if err != nil {
					t.Fatalf("grid near (%v, %v): %v", lon, lat, err)
				}
				west, south, east, north := g.Bounds()
				// Across a global grid's seam all columns are needed, but the
				// latitude range must still be bounded.
				if north-south > 0.2 || math.Abs(lon) < 179.95 && east-west > 0.2 {
					t.Fatalf("unbounded read near (%v, %v): %v %v %v %v", lon, lat, west, south, east, north)
				}
				for _, p := range [][3]float64{{lon, lat, 100}, {lon + 0.0078, lat - 0.0062, 151.2}, {lon - 0.0023, lat + 0.0041, 0}} {
					points = append(points, p)
					shifts = append(shifts, &geodesy.VerticalShift{Grids: []*geodesy.VerticalGrid{g}, Multiplier: 1})
					lines = append(lines, fmt.Sprintf("%.10f %.10f %v", p[0], p[1], p[2]))
				}
			}
			args := []string{"-d", "9", "+proj=vgridshift", "+grids=" + tc.grid, "+multiplier=1"}
			fwd, ok := proj(t, "cct", args, lines)
			if !ok {
				t.Skip("cct is not installed")
			}
			inv, _ := proj(t, "cct", append([]string{"-I"}, args...), lines)
			worst := 0.0
			for i, p := range points {
				f, err := shifts[i].Forward(p[0], p[1], p[2])
				if err != nil {
					t.Fatal(err)
				}
				b, err := shifts[i].Inverse(p[0], p[1], p[2])
				if err != nil {
					t.Fatal(err)
				}
				if fwd[i] == nil || inv[i] == nil {
					t.Fatalf("%v: PROJ failed", p)
				}
				d := math.Max(math.Abs(f-fwd[i][2]), math.Abs(b-inv[i][2]))
				if !(d <= 1e-6) {
					t.Errorf("%v: %.9f and %.9f, PROJ %.9f and %.9f", p, f, b, fwd[i][2], inv[i][2])
				}
				worst = max(worst, d)
			}
			t.Logf("%d windows, %d points, at most %.2g m from PROJ", len(tc.sites), len(points), worst)
		})
	}
}

// The acceptance case of frame's TestSurveyMatchesPROJ, with the CDN's grids
// rather than the windows in testdata: NAD83(2011) / UTM zone 10N with
// NAVD88 heights to WGS 84 (G2296) with EGM2008 heights, against the answers
// PROJ 9.7.1 gave and, if cs2cs is installed, PROJ's answers now.
func TestLiveSurvey(t *testing.T) {
	src := live(t)
	from, err := geodesy.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	if err != nil {
		t.Fatal(err)
	}
	from.Datum = "NAD83 (National Spatial Reference System 2011)"
	to, err := geodesy.ParseProjString("+proj=longlat +ellps=WGS84")
	if err != nil {
		t.Fatal(err)
	}
	to.Datum = "World Geodetic System 1984 (G2296)"
	s := &frame.Source{CRS: from, Datum: frame.NAD83_2011, Vertical: frame.NAVD88, ZToMetre: 1}
	cases := [][7]float64{ // e, n, h, epoch; and PROJ 9.7.1's lat, lon, EGM2008 height
		{550000, 5274000, 30, 2020.0, 47.617477532823, -122.334640509819, 28.803728551034},
		{548000, 5272000, 0, 2020.0, 47.599634317007, -122.361472998538, -1.214322237028},
		{560000, 5280000, 120, 2020.0, 47.670609807304, -122.200753846397, 118.782335661581},
		{545000, 5260000, 100, 2020.0, 47.491880567536, -122.402607887387, 98.803604082758},
		{552500, 5276500, 152.4, 2020.0, 47.639772516652, -122.301074218960, 151.196337831957},
		{550000, 5274000, 30, 2010.0, 47.617478727619, -122.334638401419, 28.791605152450},
		{550000, 5274000, 30, 2024.5, 47.617476995164, -122.334641458599, 28.809184086452},
	}
	var lines []string
	for _, c := range cases {
		lines = append(lines, fmt.Sprintf("%v %v %v %v", c[0], c[1], c[2], c[3]))
	}
	now, _ := proj(t, "cs2cs", []string{"-d", "12", "EPSG:6339+5703", "EPSG:10606+3855"}, lines)
	const m = 6378137 * math.Pi / 180
	worst := 0.0
	for i, c := range cases {
		tr, err := frame.NewTransformer(context.Background(), s, frame.Target{CRS: to, Vertical: frame.EGM2008, Epoch: c[3]},
			frame.Box{West: -122.5, South: 47.4, East: -122.1, North: 47.75}, src)
		if err != nil {
			t.Fatal(err)
		}
		lon, lat, h, err := tr.Point(c[0], c[1], c[2])
		if err != nil {
			t.Fatal(err)
		}
		wants := [][3]float64{{c[4], c[5], c[6]}}
		if now != nil {
			wants = append(wants, [3]float64{now[i][0], now[i][1], now[i][2]})
		}
		for _, w := range wants {
			dx, dy, dz := (lon-w[1])*m*math.Cos(lat*math.Pi/180), (lat-w[0])*m, h-w[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > 1e-6 {
				t.Errorf("(%v, %v, %v) at %v: (%.12f, %.12f, %.9f), %.2g m from PROJ's (%.12f, %.12f, %.9f)", c[0], c[1], c[2], c[3], lat, lon, h, d, w[0], w[1], w[2])
			}
			worst = max(worst, d)
		}
	}
	t.Logf("%d points, at most %.2g m from PROJ", len(cases), worst)
}

// A grid the CDN does not have is refused, not skipped.
func TestLiveMissingGrid(t *testing.T) {
	src := live(t)
	if _, err := src.VerticalGrid(context.Background(), "us_noaa_g2099u0.tif", nil); !errors.Is(err, geodesy.ErrGridNotFound) {
		t.Errorf("%v, want ErrGridNotFound", err)
	}
}
