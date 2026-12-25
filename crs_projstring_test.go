package geodesy_test

import (
	"errors"
	"math"
	"slices"
	"strings"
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
		{"+proj=lcc +lat_1=33 +lat_2=45 +x_0=500000 +y_0=100000" + wgs84, 844502.695437, 4731216.052753},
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
		// the string itself, as proj does. TestProjStringKept has them all.
		// +R_A has a place in the CRS of laea and cea, and +south in that of
		// utm. +R hides +R_A.
		{"+proj=lcc +lat_1=33 +over" + wgs84, 348367.854889, 673616.476509},
		{"+proj=lcc +lat_1=33 +z_0=0" + wgs84, 348367.854889, 673616.476509},
		{"+proj=merc +over", -10686671.116154, 4694777.271518},
		{"+proj=lcc +lat_1=33 +lon_0=-100 +ellps=WGS84 +R_A", 347525.193927, 675022.611183},
		{"+proj=lcc +lat_1=33 +lon_0=-100 +R=6371000 +R_A", 359333.261373, 4251012.780833},
		{"+proj=laea +lat_0=45 +lon_0=-100 +ellps=WGS84 +f=0 +R_A", 345968.523188, -658546.499504},
		{"+proj=stere +lat_0=-90 +lat_ts=70 +lon_wrap=0" + wgs84, 1795700.643171, 25679715.594944},
		{"+proj=stere +lat_0=-90 +lat_ts=70 +lon_0=-100 +ellps=WGS84 +R_A", 1807296.572541, 25845545.110803},
		{"+proj=stere +lat_0=40 +lat_ts=70 +ellps=WGS84 +f=0", -7345041.198233, 5077679.960483},
		{"+proj=merc +lat_0=40 +ellps=WGS84 +f=0", -10686671.116154, 4721671.572580},
		{"+proj=merc +lat_ts=30 +k_0=1 +ellps=WGS84 +f=0", -9254928.668479, 4089087.530181},
		{"+proj=cea +lat_0=40 +ellps=WGS84 +f=0", -10686671.116154, 4013891.671009},
		{"+proj=cea +lat_ts=30 +k_0=1.0001 +ellps=WGS84 +f=0", -9254928.668479, 4634842.873511},
		{"+proj=cea +ellps=WGS84 +f=0 +R_A", -10674724.989897, 4009404.730580},
		{"+proj=sinu +k_0=1 +ellps=WGS84 +f=0", -8305103.299338, 4341460.140938},
		{"+proj=laea +k_0=1 +ellps=WGS84 +f=0", -7273162.605441, 5922133.013006},
		{"+proj=ups +south +ellps=WGS84 +f=0.01", -23848750.851307, -716813.190800},
		{"+proj=ups +ellps=WGS84 +es=0.01", -4022575.992234, 2632998.243993},
		{"+proj=utm +zone=14 +k_0=1 +ellps=WGS84 +f=0.01", 760484.655212, 4275635.773103},
		{"+proj=utm +zone=14 +algo=poder_engsager +ellps=WGS84 +f=0.01", 760484.655212, 4275635.773103},
		{"+proj=utm +zone=14 +south +ellps=WGS84 +f=0.01", 759800.192122, 14321059.116467},
		{projExtension("+proj=lcc +lat_1=33 +x_0=500000 +y_0=100000" + wgs84), 848367.854889, 773616.476509},
		{projExtension("+proj=merc +ellps=WGS84 +f=0"), -10686671.116154, 4721671.572580},
		{projExtension("+proj=merc +ellps=clrk66 +a=6378137"), -10686671.116154, 4694478.596604},
		// proj ignores the sign of +lat_ts, and +k_0 unless +lat_ts is a pole.
		{projExtension("+proj=stere +lat_0=-90 +lat_ts=70" + wgs84), 1795700.643171, 25679715.594944},
		{projExtension("+proj=stere +lat_0=-90 +lat_ts=0" + wgs84), 928861.574590, 13283339.376892},
		{projExtension("+proj=stere +lat_0=90 +lat_ts=70 +k_0=0.994" + wgs84), 411991.890557, -5891758.527334},
		{projExtension("+proj=stere +lat_0=-90 +lat_ts=90 +k_0=0.994" + wgs84), 1840399.407991, 26318937.712724},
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

// The parameters with which PROJ 9.7.1 keeps a string as it is, because
// projections read them and its CRS has no place for them. +f then counts beside
// +ellps. For $def and each $param:
//
//	projinfo -q -o PROJ "+proj=$def $param +ellps=WGS84 +f=0.01 +type=crs"
//
// writes +f=0.01 if it keeps the string, and only +ellps=WGS84 if not.
func TestProjStringKept(t *testing.T) {
	const always = "+z_0=0 +t_0=0 +over +lon_wrap=0 "
	params := strings.Fields(always + "+lat_0=0 +lon_0=9 +x_0=0 +y_0=0 +k=1 +k_0=1 +lat_ts=0 +to_meter=1 +south +algo=poder_engsager")
	const geographic = always + "+lat_0=0 +lon_0=9 +x_0=0 +y_0=0 +k=1 +k_0=1 "
	for def, kept := range map[string]string{
		"longlat":                             geographic + "+to_meter=1",
		"latlong":                             geographic + "+to_meter=1",
		"lonlat":                              geographic + "+to_meter=1",
		"latlon":                              geographic + "+to_meter=1",
		"longlat +units=m":                    geographic,
		"ob_tran +o_proj=longlat +o_lat_p=39": "",
		"tmerc":                               always + "+algo=poder_engsager",
		"etmerc":                              always,
		"utm +zone=14":                        always + "+lat_0=0 +lon_0=9 +x_0=0 +y_0=0 +k=1 +k_0=1 +algo=poder_engsager",
		"ups":                                 always + "+lat_0=0 +lon_0=9 +x_0=0 +y_0=0 +k=1 +k_0=1 +south",
		"lcc +lat_1=33 +lat_2=45":             always,
		"merc":                                always + "+lat_0=0",
		"merc +lat_ts=30":                     always + "+lat_0=0 +k=1 +k_0=1",
		"webmerc":                             always + "+k=1 +k_0=1",
		"stere":                               always + "+lat_ts=0",
		"stere +lat_0=90":                     always,
		"stere +lat_0=90 +lat_ts=70":          always,
		"sterea":                              always,
		"aea +lat_1=29.5 +lat_2=45.5":         always + "+k=1 +k_0=1",
		"laea":                                always + "+k=1 +k_0=1",
		"geos +h=35785831":                    always + "+lat_0=0 +k=1 +k_0=1",
		"sinu":                                always + "+lat_0=0 +k=1 +k_0=1",
		"cea":                                 always + "+lat_0=0",
		"cea +lat_ts=30":                      always + "+lat_0=0 +k=1 +k_0=1",
		"eqc":                                 always + "+k=1 +k_0=1",
	} {
		for _, param := range append(params, "") {
			if name, _, ok := strings.Cut(param, "="); ok && strings.Contains(def, name+"=") {
				continue
			}
			s := "+proj=" + def + " " + param + " +ellps=WGS84 +f=0.01"
			c, err := geo.ParseProjString(s)
			if err != nil {
				t.Errorf("%s: %v", s, err)
				continue
			}
			want := 298.257223563
			if slices.Contains(strings.Fields(kept), param) {
				want = 100
			}
			if _, rf := c.Ellipsoid(); rf != want {
				t.Errorf("%s: inverse flattening %v, want %v", s, rf, want)
			}
		}
	}
	// So is the string of a geographic CRS in WKT1.
	def := `GEOGCS["g",DATUM["d",SPHEROID["s",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433],EXTENSION["PROJ4","+proj=longlat +ellps=WGS84 +f=0.01"]]`
	c, err := geo.ParseCRS(def)
	if err != nil {
		t.Fatal(err)
	}
	if _, rf := c.Ellipsoid(); rf != 100 {
		t.Errorf("%s: inverse flattening %v, want 100", def, rf)
	}
}

// Without an ellipsoid a string is on WGS 84 itself, not on some datum with its
// ellipsoid, and needs no datum shift to it:
//
//	echo "500000 4000000" | cs2cs -d 10 +proj=utm +zone=14 +to +proj=longlat +datum=WGS84
func TestProjStringDefaultDatum(t *testing.T) {
	from, err := geo.ParseProjString("+proj=utm +zone=14")
	if err != nil {
		t.Fatal(err)
	}
	to, err := geo.ParseProjString("+proj=longlat +datum=WGS84")
	if err != nil {
		t.Fatal(err)
	}
	if want := "World Geodetic System 1984"; from.Datum != want {
		t.Errorf("%s: Datum %q, want %q", from, from.Datum, want)
	}
	tr, err := geo.NewTransformer(from, to)
	if err != nil {
		t.Fatal(err)
	}
	lon, lat, _, err := tr.Transform(500000, 4000000, 0, 0)
	if err != nil || math.Abs(lon+99) > 1e-9 || math.Abs(lat-36.1447180988) > 1e-9 {
		t.Errorf("Transform(500000, 4000000) = %.10f, %.10f, %v, want -99, 36.1447180988", lon, lat, err)
	}
}

// Definitions in which PROJ 9.7.1 reads no CRS, in cs2cs's words. proj projects
// with the first four strings. The projection itself refuses the others.
func TestProjStringNoCRS(t *testing.T) {
	for _, def := range []string{
		"+proj=utm +lon_0=-99 +datum=WGS84",                                   // Invalid zone number
		"+proj=stere +lat_0=90 +lat_ts=70 +k_0=0.994 +datum=WGS84",            // lat_ts != lat_0 and k != 1 not supported for Polar Stereographic
		"+proj=stere +lat_0=-90 +lat_ts=90 +k=0.994 +datum=WGS84",             // the same
		"+proj=cea +k_0=1.0001 +datum=WGS84",                                  // k/k_0 should be in [0,1]
		"+proj=utm +zone=61 +datum=WGS84",                                     // utm: Invalid value for zone
		"+proj=utm +zone=14 +ellps=WGS84 +f=0",                                // utm: Invalid value for eccentricity: it should not be zero
		projExtension("+proj=stere +lat_0=90 +lat_ts=70 +k_0=0 +datum=WGS84"), // Invalid value for k/k_0: it should be > 0
	} {
		c, err := geo.ParseCRS(def)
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
		// Nor is its PROJ string read as a CRS.
		if c2, err := geo.ParseProjString(c.String()); err != nil || !errors.Is(c2.Err(), geo.ErrInvalidProjection) {
			t.Errorf("%s: String() %q: %v, want a CRS whose transformations fail", def, c, err)
		}
	}
}
