package geodesy_test

import (
	"errors"
	"math"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// PROJ strings that give the ellipsoid's shape as an eccentricity, +es or
// +e (issue #2). x and y are what PROJ 9.7.1 gives for each definition d:
//
//	echo "10 45" | proj -f %.6f $d
//
// rf is the inverse flattening projinfo reports for it (0: a sphere).
var eccentricityCases = []struct {
	def    string
	x, y   float64
	rf     float64
	sphere bool
}{
	{"+proj=merc +a=6378137 +es=0.0066943799901413165", 1113194.907933, 5591295.918553, 298.257223563, false},
	{"+proj=merc +a=6378137 +e=0.0818191908426215", 1113194.907933, 5591295.918553, 298.257223563, false},
	{"+proj=merc +ellps=GRS80 +e=0.0818191908426215", 1113194.907933, 5591295.918553, 298.257223563, false},
	// An explicit shape replaces the shape of +ellps, and +es=0 or +e=0
	// is a sphere.
	{"+proj=merc +ellps=WGS84 +es=0", 1113194.907933, 5621521.486192, 0, true},
	{"+proj=merc +a=6378137 +e=0", 1113194.907933, 5621521.486192, 0, true},
	// PROJ takes the first of rf, f, es, e and b that is given.
	{"+proj=merc +a=6378137 +rf=298.257223563 +es=0.1", 1113194.907933, 5591295.918553, 298.257223563, false},
	{"+proj=merc +a=6378137 +es=0.1 +e=0.0818191908426215", 1113194.907933, 5162768.505863, 1 / (1 - math.Sqrt(0.9)), false},
	{"+proj=merc +a=6378137 +b=6300000 +es=0.0066943799901413165", 1113194.907933, 5591295.918553, 298.257223563, false},
	// R_A takes the sphere of the ellipsoid +es describes.
	{"+proj=merc +a=6378137 +es=0.0066943799901413165 +R_A", 1111950.519781, 5615237.452118, 0, true},
}

func TestProjStringEccentricity(t *testing.T) {
	for _, tc := range eccentricityCases {
		c, err := geo.ParseProjString(tc.def)
		if err != nil {
			t.Errorf("%s: %v", tc.def, err)
			continue
		}
		x, y, err := c.Forward(10, 45)
		if err != nil {
			t.Errorf("%s: Forward: %v", tc.def, err)
			continue
		}
		if d := math.Hypot(x-tc.x, y-tc.y); d > 1e-3 {
			t.Errorf("%s: Forward(10, 45) = (%.6f, %.6f), PROJ (%.6f, %.6f): %.3f m apart", tc.def, x, y, tc.x, tc.y, d)
		}
		_, rf := c.Ellipsoid()
		if tc.sphere && rf != 0 || !tc.sphere && math.Abs(rf-tc.rf) > 1e-6 {
			t.Errorf("%s: inverse flattening %v, want %v", tc.def, rf, tc.rf)
		}
		// The CRS's PROJ string describes the same ellipsoid.
		c2, err := geo.ParseProjString(c.String())
		if err != nil {
			t.Errorf("%s: String() %q: %v", tc.def, c, err)
			continue
		}
		if x2, y2, err := c2.Forward(10, 45); err != nil || math.Hypot(x2-x, y2-y) > 1e-6 {
			t.Errorf("%s: String() %q projects (10, 45) to (%.6f, %.6f, %v), not (%.6f, %.6f)", tc.def, c, x2, y2, err, x, y)
		}
	}
}

// Eccentricities PROJ 9.7.1 refuses ("Invalid value for an argument"), and
// the spherifications other than R_A, which this package does not
// implement.
func TestProjStringEllipsoidRefused(t *testing.T) {
	for _, def := range []string{
		"+proj=merc +a=6378137 +es=1",
		"+proj=merc +a=6378137 +es=-0.1",
		"+proj=merc +a=6378137 +e=1",
		"+proj=merc +a=6378137 +e=-0.0818191908426215",
	} {
		if c, err := geo.ParseProjString(def); err == nil {
			t.Errorf("%s: read as %s", def, c)
		}
	}
	for _, def := range []string{
		"+proj=merc +ellps=WGS84 +R_V",
		"+proj=merc +ellps=WGS84 +R_a",
		"+proj=merc +ellps=WGS84 +R_g",
		"+proj=merc +ellps=WGS84 +R_h",
		"+proj=merc +ellps=WGS84 +R_lat_a=45",
		"+proj=merc +ellps=WGS84 +R_lat_g=45",
	} {
		if c, err := geo.ParseProjString(def); !errors.Is(err, geo.ErrUnsupported) {
			t.Errorf("%s: %v (%v), want ErrUnsupported", def, c, err)
		}
	}
}
