package geodesy_test

import (
	"math"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// DMS values of +lon_0 and their sign (issue #5). x is what PROJ 9.7.1
// gives for each value v:
//
//	echo "0 0" | proj -f %.6f +proj=tmerc +lat_0=0 +lon_0=$v +k=1 +x_0=0 +y_0=0 +ellps=GRS80
//
// As in PROJ's dmstor, the sign is the leading + or -, and a hemisphere
// letter replaces it.
var dmsCases = []struct {
	v       string
	lon0, x float64
}{
	{"-0d30'", -0.5, 55660.456627},
	{"-0d0'30\"", -1. / 120, 927.662427},
	{"-0d30'30\"", -(0.5 + 1./120), 56588.155208},
	{"+0d30'", 0.5, -55660.456627},
	{"0d30'W", -0.5, 55660.456627},
	{"-1d30'", -1.5, 166998.442366},
	{"-0d30'W", -0.5, 55660.456627},
	{"-1d30'W", -1.5, 166998.442366},
	{"-1d30'E", 1.5, -166998.442366},
}

func TestProjStringDMSSign(t *testing.T) {
	for _, tc := range dmsCases {
		def := "+proj=tmerc +lat_0=0 +lon_0=" + tc.v + " +k=1 +x_0=0 +y_0=0 +ellps=GRS80"
		c, err := geo.ParseProjString(def)
		if err != nil {
			t.Errorf("+lon_0=%s: %v", tc.v, err)
			continue
		}
		if _, p := c.Projection(); math.Abs(p["lon_0"]-tc.lon0) > 1e-15 {
			t.Errorf("+lon_0=%s: lon_0 = %v, want %v", tc.v, p["lon_0"], tc.lon0)
		}
		x, y, err := c.Forward(0, 0)
		if err != nil || math.Hypot(x-tc.x, y) > 1e-3 {
			t.Errorf("+lon_0=%s: Forward(0, 0) = (%.6f, %.6f, %v), PROJ (%.6f, 0)", tc.v, x, y, err, tc.x)
		}
	}
	// A sign after the degrees is refused: PROJ stops reading there.
	if c, err := geo.ParseProjString("+proj=tmerc +lon_0=10d-30' +ellps=GRS80"); err == nil {
		t.Errorf("+lon_0=10d-30': read as %s", c)
	}
}
