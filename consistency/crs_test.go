package consistency

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// The CRS tests compare Go's coordinate transformations with pyproj
// (PROJ): for every built-in code and every form pyproj writes the CRS in
// (WKT1, ESRI WKT1, WKT2 2015 and 2019, PROJJSON, PROJ string). Points go
// from the CRS's geographic CRS (a rotated pole CRS's base CRS) to the CRS
// and back, as Transformer.from_crs(crs.geodetic_crs, crs, always_xy=True)
// transforms them. The test and its recording come from geozarr-go's
// TestCRSCodes, without its CF grid mappings, which geozarr-go reads.

type pyDefs struct {
	Name         string    `json:"name"`
	IsGeographic bool      `json:"is_geographic"`
	WKT1         *string   `json:"wkt1"`
	WKT2_2015    *string   `json:"wkt2_2015"`
	WKT2_2019    *string   `json:"wkt2_2019"`
	ESRI         *string   `json:"esri"`
	PROJJSON     *string   `json:"projjson"`
	Proj4        *string   `json:"proj4"`
	Bounds       []float64 `json:"bounds"`
}

type pyPoints struct {
	Points   [][2]*float64 `json:"points"`
	Pipeline string        `json:"pipeline"`
}

// pointsIn returns n random points (lon, lat) within bounds.
func pointsIn(r *rand.Rand, b []float64, n int) [][2]float64 {
	w, s, e, nn := -180.0, -90.0, 180.0, 90.0
	if len(b) == 4 {
		w, s, e, nn = b[0], b[1], b[2], b[3]
	}
	if e < w {
		e += 360
	}
	shrink := func(lo, hi float64) (float64, float64) {
		d := float64((hi - lo) * 0.01)
		return lo + d, hi - d
	}
	w, e = shrink(w, e)
	s, nn = shrink(s, nn)
	out := make([][2]float64, n)
	for i := range out {
		lon := w + float64(r.Float64()*(e-w))
		if lon > 180 {
			lon -= 360
		}
		out[i] = [2]float64{lon, s + float64(r.Float64()*(nn-s))}
	}
	return out
}

// samePoint compares a Go result with pyproj's, within tol.
func samePoint(gx, gy float64, gerr error, p [2]*float64, tol float64) error {
	if p[0] == nil || p[1] == nil {
		if gerr == nil && !math.IsNaN(gx) && !math.IsInf(gx, 0) {
			return fmt.Errorf("Go (%v, %v), pyproj failed", gx, gy)
		}
		return nil
	}
	if gerr != nil {
		return fmt.Errorf("Go error %v, pyproj (%v, %v)", gerr, *p[0], *p[1])
	}
	if !(math.Abs(gx-*p[0]) <= tol+1e-12*math.Abs(*p[0])) || !(math.Abs(gy-*p[1]) <= tol+1e-12*math.Abs(*p[1])) {
		return fmt.Errorf("Go (%.12g, %.12g), pyproj (%.12g, %.12g), difference (%.3g, %.3g)", gx, gy, *p[0], *p[1], gx-*p[0], gy-*p[1])
	}
	return nil
}

// compareCRS transforms points with a Go CRS and compares them with
// pyproj's forward results fwd and inverse results inv (of fwd).
func compareCRS(t *testing.T, label string, c *geodesy.CRS, pts [][2]float64, fwd, inv pyPoints, linearTol float64) int {
	t.Helper()
	n := 0
	outTol := linearTol
	if c.IsGeographic() || c.IsRotated() {
		outTol = 1e-9
	}
	for i, p := range pts {
		x, y, err := c.Forward(p[0], p[1])
		if e := samePoint(x, y, err, fwd.Points[i], outTol); e != nil {
			t.Errorf("%s: forward %v: %v (%s; pyproj %s)", label, p, e, c, fwd.Pipeline)
			return n
		}
		n++
		if fwd.Points[i][0] == nil {
			continue
		}
		lon, lat, err := c.Inverse(*fwd.Points[i][0], *fwd.Points[i][1])
		if e := samePoint(lon, lat, err, inv.Points[i], 1e-9); e != nil {
			t.Errorf("%s: inverse of %v: %v (%s; pyproj %s)", label, fwd.Points[i], e, c, inv.Pipeline)
			return n
		}
		n++
	}
	return n
}

func pyTransform(t *testing.T, o *oracle, crs any, pts [][2]float64, inverse bool) pyPoints {
	t.Helper()
	var out pyPoints
	if err := o.call("crs_transform", map[string]any{"crs": crs, "points": pts, "inverse": inverse}, &out); err != nil {
		t.Fatalf("pyproj transform of %v: %v", crs, err)
	}
	return out
}

// forwardResults returns pyproj's forward results as points for the
// inverse call (unprojectable points as 0, 0).
func forwardResults(fwd pyPoints) [][2]float64 {
	out := make([][2]float64, len(fwd.Points))
	for i, p := range fwd.Points {
		if p[0] != nil && p[1] != nil {
			out[i] = [2]float64{*p[0], *p[1]}
		}
	}
	return out
}

// knownCRSDivergences are forms pyproj reads differently than the CRS it
// wrote them from, where Go reads what the form says.
var knownCRSDivergences = map[string]string{
	// PROJ writes the EPSG parameter name "Latitude of 1st standard
	// parallel" into ESRI WKT, then ignores it reading the WKT, as it is
	// not an ESRI name: pyproj projects with lat_ts=0 instead of 30.
	"EPSG:3410 as esri": "PROJ drops the standard parallel of its own ESRI WKT",
}

func TestCRSCodes(t *testing.T) {
	o := pythonOracle(t)
	r := rand.New(rand.NewSource(seed(o, 5)))
	codes := geodesy.KnownCodes()
	var compared, forms, unparsed int
	for _, code := range codes {
		// Every UTM zone of every family is a lot; sample them.
		if strings.HasPrefix(code, "EPSG:3") && len(code) == 10 && strings.HasPrefix(code, "EPSG:32") && r.Intn(6) != 0 {
			continue
		}
		var defs pyDefs
		if err := o.call("crs_definitions", map[string]any{"crs": code}, &defs); err != nil {
			t.Errorf("%s: pyproj: %v", code, err)
			continue
		}
		pts := pointsIn(r, defs.Bounds, 12)
		// Each form is compared with pyproj transforming that form: some
		// forms lose information (WKT1 cannot name the spherical variants
		// of methods, for one).
		transforms := func(crs any) (pyPoints, pyPoints) {
			fwd := pyTransform(t, o, crs, pts, false)
			return fwd, pyTransform(t, o, crs, forwardResults(fwd), true)
		}
		reps := map[string]*string{"code": &code, "wkt1": defs.WKT1, "wkt2_2015": defs.WKT2_2015, "wkt2_2019": defs.WKT2_2019, "esri": defs.ESRI, "projjson": defs.PROJJSON, "proj4": defs.Proj4}
		for _, name := range []string{"code", "wkt1", "wkt2_2015", "wkt2_2019", "esri", "projjson", "proj4"} {
			def := reps[name]
			if def == nil || *def == "" {
				continue
			}
			c, err := geodesy.ParseCRS(*def)
			if err != nil {
				if name == "code" || name == "wkt2_2019" || name == "projjson" {
					t.Errorf("%s as %s: %v", code, name, err)
				} else {
					t.Logf("%s as %s: %v", code, name, err)
					unparsed++
				}
				continue
			}
			if why, ok := knownCRSDivergences[code+" as "+name]; ok {
				t.Logf("%s as %s: skipped: %s", code, name, why)
				continue
			}
			forms++
			fwd, inv := transforms(*def)
			compared += compareCRS(t, code+" as "+name, c, pts, fwd, inv, 1e-6)
		}
		if t.Failed() && compared > 2000 {
			break
		}
	}
	count("CRS points transformed", compared)
	t.Logf("%d points compared over %d CRS forms; %d forms Go does not read", compared, forms, unparsed)
}
