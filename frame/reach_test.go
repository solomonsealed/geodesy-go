package frame

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// utm11 is WGS 84 / UTM zone 11N with EGM2008 heights.
const utm11 = `COMPD_CS["WGS 84 / UTM zone 11N + EGM2008 height",` +
	`PROJCS["WGS 84 / UTM zone 11N",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],` +
	`PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],` +
	`PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",-117],PARAMETER["scale_factor",0.9996],` +
	`PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",1],AUTHORITY["EPSG","32611"]],` +
	`VERT_CS["EGM2008 height",VERT_DATUM["EGM2008 geoid",2005,AUTHORITY["EPSG","1027"]],UNIT["metre",1],` +
	`AXIS["Gravity-related height",UP],AUTHORITY["EPSG","3855"]]]`

// TestReach checks, for two sources, that a point outside the box Reach
// returns lands at least reachMargin outside the target box at any height,
// and that the box is no bigger than it must be: just inside each of its
// edges, some point lands within a corner's margin of the target box.
func TestReach(t *testing.T) {
	grids := zeroGrids()
	for _, c := range []struct {
		name     string
		wkt      string
		lon, lat float64
	}{
		// King County's tiles: US feet on NAD83(2011), Washington North.
		{"king county", kingCounty2021, -122.31, 47.655},
		// UTM 11 into zone 10, in their overlap: turned about 4°.
		{"utm 11", utm11, -120.02, 47.6},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := Inspect(c.wkt, nil)
			if err != nil {
				t.Fatal(err)
			}
			box := Box{West: c.lon - 0.1, South: c.lat - 0.1, East: c.lon + 0.1, North: c.lat + 0.1}
			dst := Target{CRS: utm10(t), Vertical: EGM2008, Epoch: 2020}
			tr, err := NewTransformer(context.Background(), s, dst, box, grids)
			if err != nil {
				t.Fatal(err)
			}
			cx, cy, err := dst.CRS.Forward(c.lon, c.lat)
			if err != nil {
				t.Fatal(err)
			}
			xmin, ymin, xmax, ymax := cx-1200, cy-1000, cx+1200, cy+1000
			r, err := tr.Reach(xmin, ymin, xmax, ymax)
			if err != nil {
				t.Fatal(err)
			}
			// outside returns how far a source point lands outside the target
			// box: 0 inside it.
			outside := func(sx, sy, h float64) float64 {
				x, y, _, err := tr.Point(sx, sy, h/s.ZToMetre)
				if err != nil {
					t.Fatal(err)
				}
				return math.Hypot(max(xmin-x, 0, x-xmax), max(ymin-y, 0, y-ymax))
			}
			unit := s.CRS.Units()
			// Lines along each edge of the reach, from 1 source unit inside it
			// to 100 outside, a point every 3 units.
			type edge struct {
				vertical bool
				at       float64
				out      float64 // the outward sign
			}
			edges := []edge{{true, r.MinX, -1}, {true, r.MaxX, 1}, {false, r.MinY, -1}, {false, r.MaxY, 1}}
			for _, e := range edges {
				lo, hi := r.MinY, r.MaxY
				if !e.vertical {
					lo, hi = r.MinX, r.MaxX
				}
				closest := math.Inf(1)
				for _, off := range []float64{-1, -0.25, 0.25, 1, 3, 10, 30, 100} {
					for along := lo - 100; along <= hi+100; along += 3 {
						sx, sy := e.at+e.out*off, along
						if !e.vertical {
							sx, sy = along, e.at+e.out*off
						}
						for _, h := range []float64{-100, 0, 1500} {
							d := outside(sx, sy, h)
							if off > 0 && d < reachMargin-0.01 {
								t.Fatalf("(%.2f, %.2f) at %v m is outside the reach but lands %.3f m from the target box", sx, sy, h, d)
							}
							if off == -0.25 {
								closest = min(closest, d)
							}
						}
					}
				}
				// The reach's extreme on this edge is at most 1.5 units from a
				// point 0.25 inside it.
				if most := reachMargin*math.Sqrt2 + 3*unit; closest > most {
					t.Errorf("edge %+v: the nearest point inside it lands %.2f m from the target box, want at most %.2f", e, closest, most)
				}
			}
			// And anywhere around: a point that lands in the box is in the reach.
			rng := rand.New(rand.NewPCG(1, 2))
			pad := 2000 / unit
			for range 20000 {
				sx := r.MinX - pad + rng.Float64()*(r.MaxX-r.MinX+2*pad)
				sy := r.MinY - pad + rng.Float64()*(r.MaxY-r.MinY+2*pad)
				if outside(sx, sy, 0) == 0 && !r.Holds(sx, sy) {
					t.Fatalf("(%.2f, %.2f) lands in the target box but is outside the reach %+v", sx, sy, r)
				}
			}
		})
	}
}

// seams are boxes that hold a pole, lie beside one, or cross the antimeridian,
// and their longitudes and latitudes by PROJ 9.9.0 (pyproj 3.8.0):
//
//	Transformer.from_crs(code, 4326, always_xy=True).transform_bounds(*box, densify_pts=5001)
//
// With 21 points a side, its default, PROJ leaves out the 127 m of the third box
// that are nearest to the pole.
var seams = []struct {
	code      string
	box       Rect
	want      Box
	tolerance float64 // degrees
}{
	{"EPSG:3031", Rect{-5000, -5000, 5000, 5000}, Box{-180, -90, 180, -89.9349203116241}, 1e-9},
	{"EPSG:3413", Rect{-5000, -5000, 5000, 5000}, Box{-180, 89.93472498885619, 180, 90}, 1e-9},
	{"EPSG:3031", Rect{100, -5200, 10100, 4800}, Box{1.193489423982035, -89.99907963383143, 178.89829388479365, -89.89544630248169}, 1e-5},
	{"EPSG:32660", Rect{700000, 5760000, 712000, 5770000}, Box{179.91066764337808, 51.95023813590977, -179.90877545017068, 52.04447496086236}, 1e-9},
	{"EPSG:32660", Rect{690000, 5760000, 702000, 5770000}, Box{179.76532224440976, 51.95395902499176, 179.94562563478834, 52.047992099416156}, 1e-9},
}

func seamCRS(t *testing.T, code string) *geodesy.CRS {
	t.Helper()
	c, err := geodesy.ParseCRS(code)
	if err != nil {
		t.Fatal(err)
	}
	c.Datum = g2296
	return c
}

func TestSourceBoxSeams(t *testing.T) {
	for _, s := range seams {
		b, err := SourceBox(seamCRS(t, s.code), s.box.MinX, s.box.MinY, s.box.MaxX, s.box.MaxY)
		if err != nil {
			t.Fatal(err)
		}
		if d := max(math.Abs(b.West-s.want.West), math.Abs(b.South-s.want.South), math.Abs(b.East-s.want.East), math.Abs(b.North-s.want.North)); d > s.tolerance {
			t.Errorf("%s %+v: %+v, PROJ %+v", s.code, s.box, b, s.want)
		}
	}
}

// Reach holds every point that Point moves into a target box with a pole in it,
// beside it, or across the antimeridian, whatever the source's projection does
// there. In longitude and latitude, it is no higher than it must be.
func TestReachSeams(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, source := range []string{"+proj=longlat +datum=WGS84", "EPSG:3857", "EPSG:3978", "EPSG:3413", "EPSG:32660"} {
		for _, s := range seams {
			src := &Source{CRS: seamCRS(t, source), Datum: WGS84, Vertical: Ellipsoidal, ZToMetre: 1}
			dst := Target{CRS: seamCRS(t, s.code), Vertical: Ellipsoidal, Epoch: 2020}
			tr, err := NewTransformer(context.Background(), src, dst, Box{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := tr.Reach(s.box.MinX, s.box.MinY, s.box.MaxX, s.box.MaxY)
			if err != nil {
				t.Fatal(err)
			}
			lost := 0
			for k := range 5000 {
				x, y := s.box.MinX+rng.Float64()*(s.box.MaxX-s.box.MinX), s.box.MinY+rng.Float64()*(s.box.MaxY-s.box.MinY)
				if k == 0 { // the pole of EPSG:3031 and EPSG:3413 is at (0, 0)
					x, y = min(max(0, s.box.MinX), s.box.MaxX), min(max(0, s.box.MinY), s.box.MaxY)
				}
				lon, lat, err := dst.CRS.Inverse(x, y)
				if err != nil {
					continue
				}
				if sx, sy, err := src.CRS.Forward(lon, lat); err == nil && !r.Holds(sx, sy) {
					lost++
				}
			}
			if lost > 0 {
				t.Errorf("%s to %s: %d of 5000 points of %+v are outside %+v", source, s.code, lost, s.box, r)
			}
			if src.CRS.IsGeographic() && (r.MinY < s.want.South-1e-4 || r.MaxY > s.want.North+1e-4) {
				t.Errorf("%s: %+v reaches beyond %+v by more than its margin", s.code, r, s.want)
			}
		}
	}
}

// worldGrid is a GridSource of zeros for the whole world, read in windows.
type worldGrid struct{}

func (worldGrid) VerticalGrid(_ context.Context, _ string, o *geodesy.VerticalGridOptions) (*geodesy.VerticalGrid, error) {
	c0, c1, r0, r1 := o.Window(-180, 90, 0.25, -0.25, 1440, 721)
	return geodesy.NewVerticalGrid(-180+0.25*float64(c0), 90-0.25*float64(r0), 0.25, -0.25, c1-c0, r1-r0, make([]float32, (c1-c0)*(r1-r0)))
}

// A Transformer for the area of SourceBox has the geoid of every point of the
// box, a pole included.
func TestSourceBoxArea(t *testing.T) {
	crs := seamCRS(t, "EPSG:3031")
	area, err := SourceBox(crs, -50000, -50000, 50000, 50000)
	if err != nil {
		t.Fatal(err)
	}
	src := &Source{CRS: crs, Datum: WGS84, Vertical: Ellipsoidal, ZToMetre: 1}
	tr, err := NewTransformer(context.Background(), src, Target{CRS: crs, Vertical: EGM2008, Epoch: 2020}, area, worldGrid{})
	if err != nil {
		t.Fatal(err)
	}
	for x := -50000.0; x <= 50000; x += 5000 {
		for y := -50000.0; y <= 50000; y += 5000 {
			if _, _, _, err := tr.Point(x, y, 0); err != nil {
				t.Fatalf("(%v, %v), in the area %+v: %v", x, y, area, err)
			}
		}
	}
}
