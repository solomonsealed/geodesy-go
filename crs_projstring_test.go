package geodesy_test

import (
	"errors"
	"math"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// projExtension is a WKT1 CRS that PROJ projects with a PROJ string.
func projExtension(s string) string {
	return `PROJCS["p",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["custom_proj4"],UNIT["metre",1],EXTENSION["PROJ4","` + s + `"]]`
}

// PROJ strings read as the CRS that PROJ reads in them, also where proj and
// cct project with something else (issue #36). x and y are PROJ 9.7.1's for
// 96°W 39°N on the CRS's own ellipsoid, $e being the string's ellipsoid and
// datum:
//
//	echo "-96 39" | cs2cs -d 6 +proj=longlat $e +to $def
func TestProjStringCRS(t *testing.T) {
	const wgs84 = " +lon_0=-100 +datum=WGS84"
	for _, tc := range []struct {
		def  string
		x, y float64
	}{
		// With +lat_1 alone the other latitudes are 0. proj takes 33.
		{"+proj=lcc +lat_1=33 +x_0=500000 +y_0=100000" + wgs84, 860148.063136, 4333896.487938},
		{"+proj=lcc +lat_1=33 +k_0=0.9999 +x_0=500000 +y_0=100000" + wgs84, 860112.048330, 4333473.098289},
		{"+proj=lcc +lat_1=33 +lat_0=33 +x_0=500000 +y_0=100000" + wgs84, 848367.854889, 773616.476509},
		{"+proj=lcc +lat_1=33 +lat_0=40 +x_0=500000 +y_0=100000" + wgs84, 848367.854889, -5136.832430},
		{"+proj=lcc +lat_1=33 +lat_2=0 +x_0=500000 +y_0=100000" + wgs84, 860148.063136, 4333896.487938},
		// The sign of +lat_ts gives the pole. proj takes it from +lat_0.
		{"+proj=stere +lat_0=-90 +lat_ts=70" + wgs84, 411991.890557, -5891758.527334},
		{"+proj=stere +lat_0=90 +lat_ts=-70 +k_0=1" + wgs84, 1795700.643171, 25679715.594944},
		{"+proj=stere +lat_0=90 +lat_ts=90 +k_0=0.994" + wgs84, 422247.235007, -6038416.785653},
		{"+proj=cea +k_0=0.9 +datum=WGS84", -9618004.004539, 4437872.362372},
		// The default is WGS 84. proj's is GRS 1980, 0.13 mm away.
		{"+proj=merc", -10686671.116154, 4694777.271649},
		// Beside +ellps or +datum, +f, +es and +e are ignored, and so is
		// +rf where PROJ defines the +ellps by its semi-minor axis.
		{"+proj=merc +ellps=WGS84 +f=0", -10686671.116154, 4694777.271649},
		{"+proj=merc +ellps=WGS84 +es=0.01", -10686671.116154, 4694777.271649},
		{"+proj=merc +ellps=WGS84 +e=0.1", -10686671.116154, 4694777.271649},
		{"+proj=merc +datum=WGS84 +f=0.01 +b=6350000", -10686671.116154, 4694777.271649},
		{"+proj=merc +ellps=WGS84 +rf=300", -10686671.116154, 4694933.384024},
		{"+proj=merc +ellps=WGS84 +b=6350000", -10686671.116154, 4686294.158143},
		{"+proj=merc +ellps=clrk66 +rf=300", -10686787.396970, 4694529.676851},
		{"+proj=merc +ellps=clrk66 +a=6378137", -10686671.116154, 4694565.510681},
		{"+proj=merc +datum=NAD27 +rf=300", -10686787.396970, 4694984.469220},
		{"+proj=merc +datum=NAD27 +a=6378137", -10686671.116154, 4694478.596604},
		{"+proj=merc +a=6378137 +b=6356752 +f=0", -10686671.116154, 4721671.572580},
		// A datum has its own ellipsoid. proj takes +ellps.
		{"+proj=merc +ellps=bessel +datum=WGS84", -10686671.116154, 4694777.271649},
		{"+proj=merc +datum=ire65", -10685336.046510, 4694286.608631},
		// With a parameter that the CRS has no place for, PROJ projects with
		// the string itself, as proj does. +R_A has a place in the CRS of
		// laea, and +south in that of utm. +R hides +R_A.
		{"+proj=lcc +lat_1=33 +over" + wgs84, 348367.854889, 673616.476509},
		{"+proj=lcc +lat_1=33 +lon_0=-100 +ellps=WGS84 +R_A", 347525.193927, 675022.611183},
		{"+proj=lcc +lat_1=33 +lon_0=-100 +R=6371000 +R_A", 359333.261373, 4251012.780833},
		{"+proj=laea +lat_0=45 +lon_0=-100 +ellps=WGS84 +f=0 +R_A", 345968.523188, -658546.499504},
		{"+proj=stere +lat_0=-90 +lat_ts=70 +lon_wrap=0" + wgs84, 1795700.643171, 25679715.594944},
		{"+proj=stere +lat_0=40 +lat_ts=70 +ellps=WGS84 +f=0", -7345041.198233, 5077679.960483},
		{"+proj=merc +lat_0=40 +ellps=WGS84 +f=0", -10686671.116154, 4721671.572580},
		{"+proj=merc +lat_ts=30 +k_0=1 +ellps=WGS84 +f=0", -9254928.668479, 4089087.530181},
		{"+proj=cea +lat_0=40 +ellps=WGS84 +f=0", -10686671.116154, 4013891.671009},
		{"+proj=sinu +k_0=1 +ellps=WGS84 +f=0", -8305103.299338, 4341460.140938},
		{"+proj=laea +k_0=1 +ellps=WGS84 +f=0", -7273162.605441, 5922133.013006},
		{"+proj=ups +south +ellps=WGS84 +f=0.01", -23848750.851307, -716813.190800},
		{"+proj=ups +ellps=WGS84 +es=0.01", -4022575.992234, 2632998.243993},
		{"+proj=utm +zone=14 +k_0=1 +ellps=WGS84 +f=0.01", 760484.655212, 4275635.773103},
		{"+proj=utm +zone=14 +south +ellps=WGS84 +f=0.01", 759800.192122, 14321059.116467},
		{projExtension("+proj=lcc +lat_1=33 +x_0=500000 +y_0=100000" + wgs84), 848367.854889, 773616.476509},
		{projExtension("+proj=merc +ellps=WGS84 +f=0"), -10686671.116154, 4721671.572580},
		{projExtension("+proj=merc +ellps=clrk66 +a=6378137"), -10686671.116154, 4694478.596604},
	} {
		c, err := geo.ParseCRS(tc.def)
		if err != nil {
			t.Errorf("%s: %v", tc.def, err)
			continue
		}
		x, y, err := c.Forward(-96, 39)
		if err != nil || math.Abs(x-tc.x) > 1e-5 || math.Abs(y-tc.y) > 1e-5 {
			t.Errorf("%s: Forward(-96, 39) = %.6f, %.6f, %v; PROJ gives %.6f, %.6f", tc.def, x, y, err, tc.x, tc.y)
			continue
		}
		if lon, lat, err := c.Inverse(x, y); err != nil || math.Abs(lon+96) > 1e-9 || math.Abs(lat-39) > 1e-9 {
			t.Errorf("%s: Inverse(%.6f, %.6f) = %.10f, %.10f, %v, want -96, 39", tc.def, x, y, lon, lat, err)
		}
		// The CRS's PROJ string is read as the same CRS.
		c2, err := geo.ParseProjString(c.String())
		if err != nil {
			t.Errorf("%s: String() %q: %v", tc.def, c, err)
			continue
		}
		if x2, y2, err := c2.Forward(-96, 39); err != nil || math.Abs(x2-x) > 1e-6 || math.Abs(y2-y) > 1e-6 {
			t.Errorf("%s: String() %q gives %.6f, %.6f, %v, not %.6f, %.6f", tc.def, c, x2, y2, err, x, y)
		}
	}
}

// Strings in which PROJ 9.7.1 reads no CRS, in cs2cs's words. proj projects
// with all but the last, which PROJ refuses because its projection does.
func TestProjStringNoCRS(t *testing.T) {
	for _, def := range []string{
		"+proj=utm +lon_0=-99 +datum=WGS84",                        // Invalid zone number
		"+proj=stere +lat_0=90 +lat_ts=70 +k_0=0.994 +datum=WGS84", // lat_ts != lat_0 and k != 1 not supported for Polar Stereographic
		"+proj=stere +lat_0=-90 +lat_ts=90 +k=0.994 +datum=WGS84",  // the same
		"+proj=cea +k_0=1.0001 +datum=WGS84",                       // k/k_0 should be in [0,1]
		"+proj=utm +zone=14 +ellps=WGS84 +f=0",                     // utm: Invalid value for eccentricity: it should not be zero
	} {
		c, err := geo.ParseProjString(def)
		if err != nil {
			t.Errorf("%s: %v, want a CRS whose transformations fail", def, err)
			continue
		}
		if x, y, err := c.Forward(-96, 39); !errors.Is(err, geo.ErrInvalidProjection) {
			t.Errorf("%s: Forward(-96, 39) = %.3f, %.3f, %v, want ErrInvalidProjection", def, x, y, err)
		}
		if lon, lat, err := c.Inverse(500000, 4000000); !errors.Is(err, geo.ErrInvalidProjection) {
			t.Errorf("%s: Inverse(500000, 4000000) = %.3f, %.3f, %v, want ErrInvalidProjection", def, lon, lat, err)
		}
	}
}
