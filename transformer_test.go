package geodesy_test

import (
	"bufio"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// frames are the geographic CRSs of testdata/datum_shifts.txt: their
// datums, and ellipsoids.
var frames = map[string][2]string{
	"6319":  {"NAD83 (National Spatial Reference System 2011)", "GRS80"},
	"7911":  {"International Terrestrial Reference Frame 2008", "GRS80"},
	"7912":  {"International Terrestrial Reference Frame 2014", "GRS80"},
	"9989":  {"International Terrestrial Reference Frame 2020", "GRS80"},
	"7665":  {"World Geodetic System 1984 (G1762)", "WGS84"},
	"9754":  {"World Geodetic System 1984 (G2139)", "WGS84"},
	"10605": {"World Geodetic System 1984 (G2296)", "WGS84"},
}

func frame(t *testing.T, code string) *geo.CRS {
	t.Helper()
	f := frames[code]
	c, err := geo.ParseProjString("+proj=longlat +ellps=" + f[1])
	if err != nil {
		t.Fatal(err)
	}
	c.Datum = f[0]
	return c
}

// distance returns the distance in metres between two points (degrees,
// and heights), near enough for small distances.
func distance(lon1, lat1, h1, lon2, lat2, h2 float64) float64 {
	const m = 6378137 * math.Pi / 180
	dx := (lon1 - lon2) * m * math.Cos(lat1*math.Pi/180)
	return math.Sqrt(dx*dx + (lat1-lat2)*m*(lat1-lat2)*m + (h1-h2)*(h1-h2))
}

// The datum shifts between NAD83(2011), ITRF2008, ITRF2014, ITRF2020 and
// WGS 84's realizations go through the transformations PROJ chooses, and
// transform points as cs2cs does (testdata/datum_shifts.txt), forward and
// inverse, to 1 µm.
func TestTransformerMatchesPROJ(t *testing.T) {
	f, err := os.Open("testdata/datum_shifts.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	var points int
	var worst float64
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		if ops, ok := strings.CutPrefix(line, "op "); ok {
			fields := strings.SplitN(ops, " ", 3)
			tr, err := geo.NewTransformer(frame(t, fields[0]), frame(t, fields[1]))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(tr.Operations(), " + "); got != fields[2] {
				t.Errorf("EPSG:%s to EPSG:%s: %s, PROJ %s", fields[0], fields[1], got, fields[2])
			}
			continue
		}
		fields := strings.Fields(line)
		v := make([]float64, len(fields))
		for i, s := range fields {
			if v[i], err = strconv.ParseFloat(s, 64); err != nil {
				t.Fatal(err)
			}
		}
		from, to := frame(t, fields[0]), frame(t, fields[1])
		lat, lon, h, epoch, wantLat, wantLon, wantH := v[2], v[3], v[4], v[5], v[6], v[7], v[8]
		tr, err := geo.NewTransformer(from, to)
		if err != nil {
			t.Fatal(err)
		}
		gotLon, gotLat, gotH, err := tr.Transform(lon, lat, h, epoch)
		if err != nil {
			t.Fatal(err)
		}
		d := distance(gotLon, gotLat, gotH, wantLon, wantLat, wantH)
		// The same, as the inverse of the reverse transformation.
		rev, err := geo.NewTransformer(to, from)
		if err != nil {
			t.Fatal(err)
		}
		invLon, invLat, invH, err := rev.Inverse(lon, lat, h, epoch)
		if err != nil {
			t.Fatal(err)
		}
		d = math.Max(d, distance(invLon, invLat, invH, wantLon, wantLat, wantH))
		if d > 1e-6 {
			t.Errorf("%s: (%.12f, %.12f, %.12f), %g m from PROJ", line, gotLat, gotLon, gotH, d)
		}
		worst = math.Max(worst, d)
		points++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if points != 420 {
		t.Errorf("%d points, want 420", points)
	}
	t.Logf("%d points, at most %.2g m from PROJ", points, worst)
}

// NAD83(2011) to WGS 84 (G2296) at epoch 2020.0, in UTM zone 10N, as
// PROJ's pipeline for EPSG:6339 to WGS 84 (G2296) / UTM zone 10N:
//
//	echo 550000 5272000 0 2020.0 | cct -d 9 +proj=pipeline \
//	  +step +inv +proj=utm +zone=10 +ellps=GRS80 +step +proj=cart +ellps=GRS80 \
//	  +step +inv +proj=helmert +x=1.0039 +y=-1.90961 +z=-0.54117 \
//	    +rx=0.02678138 +ry=-0.00042027 +rz=0.01093206 +s=-5.109e-05 \
//	    +dx=0.00079 +dy=-0.0007 +dz=-0.00124 +drx=6.667e-05 \
//	    +dry=-0.00075744 +drz=-5.133e-05 +ds=-7.201e-05 +t_epoch=2010 \
//	    +convention=coordinate_frame \
//	  +step +inv +proj=cart +ellps=WGS84 +step +proj=utm +zone=10 +ellps=WGS84
func TestTransformerProjected(t *testing.T) {
	from, err := geo.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	if err != nil {
		t.Fatal(err)
	}
	from.Datum = "NAD83 (National Spatial Reference System 2011)"
	to, err := geo.CRSFromCode("EPSG:32610")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := geo.NewTransformer(from, to); !errors.Is(err, geo.ErrUnsupported) {
		t.Errorf("to the WGS 84 ensemble: %v, want ErrUnsupported", err)
	}
	to.Datum = "World Geodetic System 1984 (G2296)"
	tr, err := geo.NewTransformer(from, to)
	if err != nil {
		t.Fatal(err)
	}
	x, y, z, err := tr.Transform(550000, 5272000, 0, 2020)
	if err != nil {
		t.Fatal(err)
	}
	const wantX, wantY, wantZ = 549998.515552311, 5272000.308852697, -0.316264516
	if d := math.Sqrt((x-wantX)*(x-wantX) + (y-wantY)*(y-wantY) + (z-wantZ)*(z-wantZ)); d > 1e-6 {
		t.Errorf("(%.9f, %.9f, %.9f), %g m from PROJ", x, y, z, d)
	}
	bx, by, bz, err := tr.Inverse(x, y, z, 2020)
	if err != nil {
		t.Fatal(err)
	}
	if d := math.Sqrt((bx-550000)*(bx-550000) + (by-5272000)*(by-5272000) + bz*bz); d > 1e-6 {
		t.Errorf("round trip (%.9f, %.9f, %.9f), %g m away", bx, by, bz, d)
	}
}

// A datum shift refuses what is no place, as PROJ 9.7.1 does for all but the
// infinite epoch, which it takes for none:
//
//	echo "95 -120 0 2020" | cs2cs EPSG:6319 EPSG:9989 # cart: Invalid latitude
//
// NaN gives NaN, as in PROJ. A longitude may go around more than once, where
// PROJ stops at 573°.
func TestTransformerOutsideDomain(t *testing.T) {
	inf := math.Inf(1)
	utm, err := geo.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	if err != nil {
		t.Fatal(err)
	}
	utm.Datum = frames["9989"][0]
	for name, to := range map[string]*geo.CRS{"longitude and latitude": frame(t, "9989"), "UTM": utm} {
		forward, err := geo.NewTransformer(frame(t, "6319"), to)
		if err != nil {
			t.Fatal(err)
		}
		inverse, err := geo.NewTransformer(to, frame(t, "6319"))
		if err != nil {
			t.Fatal(err)
		}
		for way, f := range map[string]func(x, y, z, epoch float64) (float64, float64, float64, error){"Transform": forward.Transform, "Inverse": inverse.Inverse} {
			for _, p := range [][4]float64{
				{inf, 40, 0, 2020}, {-inf, 40, 0, 2020}, {-120, inf, 0, 2020}, {-120, -inf, 0, 2020}, {inf, inf, inf, inf}, {-120, 40, inf, 2020}, {-120, 40, -inf, 2020}, {-120, 40, 0, inf},
				{-120, 95, 0, 2020}, {-120, -95, 0, 2020}, {-120, 90.0000001, 0, 2020},
			} {
				if x, y, z, err := f(p[0], p[1], p[2], p[3]); !errors.Is(err, geo.ErrOutsideDomain) {
					t.Errorf("%s to %s: %v gives %v, %v, %v, %v, want ErrOutsideDomain", way, name, p, x, y, z, err)
				}
			}
			x, y, z, err := f(-120, 40, 0, 2020)
			if err != nil {
				t.Fatal(err)
			}
			x2, y2, z2, err := f(600, 40, 0, 2020)
			if err != nil || math.Abs(x-x2) > 1e-9*math.Abs(x) || math.Abs(y-y2) > 1e-9*math.Abs(y) || math.Abs(z-z2) > 1e-6 {
				t.Errorf("%s to %s: 600° gives %v, %v, %v, %v, want %v, %v, %v as -120°", way, name, x2, y2, z2, err, x, y, z)
			}
			if _, _, _, err := f(-120, 90, 0, 2020); err != nil {
				t.Errorf("%s to %s: the pole: %v", way, name, err)
			}
		}
	}
	toITRF, err := geo.NewTransformer(frame(t, "6319"), frame(t, "9989"))
	if err != nil {
		t.Fatal(err)
	}
	// Plate Carrée goes on beyond a pole, which is at 10,018,754 m.
	eqc, err := geo.ParseProjString("+proj=eqc +ellps=GRS80")
	if err != nil {
		t.Fatal(err)
	}
	eqc.Datum = frames["6319"][0]
	fromEqc, err := geo.NewTransformer(eqc, frame(t, "9989"))
	if err != nil {
		t.Fatal(err)
	}
	if x, y, z, err := fromEqc.Transform(1e6, 1.1e7, 0, 2020); !errors.Is(err, geo.ErrOutsideDomain) {
		t.Errorf("+proj=eqc beyond the pole gives %v, %v, %v, %v, want ErrOutsideDomain", x, y, z, err)
	}
	if x, y, z, err := toITRF.Transform(-120, 40, math.NaN(), 2020); err != nil || !math.IsNaN(x) || !math.IsNaN(y) || !math.IsNaN(z) {
		t.Errorf("a missing height gives %v, %v, %v, %v, want NaN", x, y, z, err)
	}
	// Without a shift, and through a null one, PROJ leaves a latitude as it is.
	null, err := geo.NewTransformer(frame(t, "9989"), frame(t, "10605"))
	if err != nil {
		t.Fatal(err)
	}
	if x, y, z, err := null.Transform(-120, 95, 0, 2020); err != nil || x != -120 || y != 95 || z != 0 {
		t.Errorf("null shift: %v, %v, %v, %v, want the point as it is", x, y, z, err)
	}
}

func TestTransformerRefused(t *testing.T) {
	nad83, _ := geo.CRSFromCode("EPSG:26910")
	utm, _ := geo.CRSFromCode("EPSG:32610")
	plain, _ := geo.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	for _, pair := range [][2]*geo.CRS{{nad83, utm}, {plain, plain}, {plain, utm}} {
		if _, err := geo.NewTransformer(pair[0], pair[1]); !errors.Is(err, geo.ErrUnsupported) {
			t.Errorf("%q to %q: %v, want ErrUnsupported", pair[0].Datum, pair[1].Datum, err)
		}
	}
	// The same datum: no shift.
	tr, err := geo.NewTransformer(utm, utm)
	if err != nil {
		t.Fatal(err)
	}
	x, y, z, err := tr.Transform(550000, 5272000, 12, 2020)
	if err != nil || x != 550000 || y != 5272000 || z != 12 || len(tr.Operations()) != 0 {
		t.Errorf("%v %v %v %v %v", x, y, z, tr.Operations(), err)
	}
}
