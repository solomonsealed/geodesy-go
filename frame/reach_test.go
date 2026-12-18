package frame

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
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
