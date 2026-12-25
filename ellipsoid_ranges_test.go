package geodesy

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// rangesWKT is a WKT1 Transverse Mercator CRS with the inverse flattening,
// the scale factor and the linear unit given.
func rangesWKT(rf, k0, unit string) string {
	return `PROJCS["p",GEOGCS["x",DATUM["d",SPHEROID["s",6378137,` + rf + `]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",9],PARAMETER["scale_factor",` + k0 + `],PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",` + unit + `]]`
}

// rangesJSON is the same CRS as PROJJSON, with the member that gives the
// ellipsoid's shape.
func rangesJSON(shape, k0, unit string) string {
	u := `{"type":"LinearUnit","name":"u","conversion_factor":` + unit + `}`
	return `{"type":"ProjectedCRS","name":"p","base_crs":{"type":"GeographicCRS","name":"x","datum":{"type":"GeodeticReferenceFrame","name":"d","ellipsoid":{"name":"s","semi_major_axis":6378137,` + shape + `}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Longitude","abbreviation":"lon","direction":"east","unit":"degree"},{"name":"Latitude","abbreviation":"lat","direction":"north","unit":"degree"}]}},"conversion":{"name":"c","method":{"name":"Transverse Mercator"},"parameters":[{"name":"Latitude of natural origin","value":0,"unit":"degree"},{"name":"Longitude of natural origin","value":9,"unit":"degree"},{"name":"Scale factor at natural origin","value":` + k0 + `,"unit":"unity"},{"name":"False easting","value":500000,"unit":"metre"},{"name":"False northing","value":0,"unit":"metre"}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":` + u + `},{"name":"Northing","abbreviation":"N","direction":"north","unit":` + u + `}]}}`
}

const wgs84Shape = `"inverse_flattening":298.257223563`

// PROJ 9.7.1 refuses an ellipsoid whose semi-major axis or radius is not
// positive, or whose flattening is not from 0 to below 1: +rf of 1 or
// less, +f below 0 or from 1, +b of 0 or less or above +a, also the
// semi-minor axis of +ellps=sphere above a +a. Each of these used to be
// read, and most projected.
func TestEllipsoidRanges(t *testing.T) {
	for def, want := range map[string]string{
		"+proj=merc +a=-6378137 +rf=298.257223563": "+a=-6378137",
		"+proj=merc +ellps=WGS84 +a=0":             "+a=0",
		"+proj=merc +a=6378137 +b=-6356752":        "+b=-6356752",
		"+proj=merc +a=6378137 +b=7000000":         "+b=7000000",
		"+proj=merc +ellps=WGS84 +b=0":             "+b=0",
		"+proj=merc +a=6378137 +b=1e-300":          "+b=1e-300",
		"+proj=merc +a=6378137 +rf=1":              "+rf=1",
		"+proj=merc +a=6378137 +rf=0.5":            "+rf=0.5",
		"+proj=merc +a=6378137 +rf=-298.257":       "+rf=-298.257",
		"+proj=merc +ellps=WGS84 +rf=0":            "+rf=0",
		"+proj=merc +a=6378137 +f=1":               "+f=1",
		"+proj=merc +a=6378137 +f=1.5":             "+f=1.5",
		"+proj=merc +a=6378137 +f=-0.003":          "+f=-0.003",
		"+proj=merc +a=6378137 +f=0.5 +rf=1":       "+rf=1",
		"+proj=merc +R=-6371000":                   "+R=-6371000",
		"+proj=merc +ellps=WGS84 +R=0":             "+R=0",
		"+proj=longlat +a=-6378137 +rf=298.257":    "+a=-6378137",
		"+proj=merc +ellps=sphere +a=5":            "invalid ellipsoid",
		"+proj=merc +ellps=WGS84 +f=1.5":           "+f=1.5",
		"+proj=merc +ellps=clrk66 +rf=0":           "+rf=0",
		"+proj=merc +datum=WGS84 +es=1":            "+es=1",
		"+proj=merc +f=0":                          "+f without +a, +ellps or +datum",
		rangesWKT("1", "0.9996", "1"):              "invalid WKT ellipsoid",
		rangesWKT("0.5", "0.9996", "1"):            "invalid WKT ellipsoid",
		`GEOGCS["x",DATUM["d",SPHEROID["s",6378137,298.257223563,LENGTHUNIT["u",-1]]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`: "invalid WKT ellipsoid",
		rangesJSON(`"inverse_flattening":1`, "0.9996", "1"):                                                 "invalid inverse flattening 1",
		rangesJSON(`"inverse_flattening":0.5`, "0.9996", "1"):                                               "invalid inverse flattening 0.5",
		rangesJSON(`"semi_minor_axis":7000000`, "0.9996", "1"):                                              "invalid semi-minor axis 7000000",
		rangesJSON(`"semi_minor_axis":1e-300`, "0.9996", "1"):                                               "invalid semi-minor axis 1e-300",
		rangesWKT("298.257223563", "0.9996", "0"):                                                           `invalid WKT unit "metre"`,
		rangesJSON(wgs84Shape, "0.9996", "0"):                                                               "invalid PROJJSON unit",
		`GEOGCS["x",DATUM["d",SPHEROID["s",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0]]`: `invalid WKT unit "degree"`,
	} {
		c, err := ParseCRS(def)
		if err == nil {
			x, y, ferr := c.Forward(10, 45)
			t.Errorf("%.60s: read, and Forward(10, 45) = %.3f, %.3f, %v", def, x, y, ferr)
			continue
		}
		if errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s: %v, want an error with %q that is not ErrUnsupported", def, err, want)
		}
	}
}

// A scale factor that is not positive reads, as other invalid projection
// parameters do, and transforms nothing: PROJ's "Invalid value for k/k_0:
// it should be > 0". PROJ checks it as given, so also where the projection
// sets its own (utm, ups, webmerc, merc with +lat_ts) or takes none (laea,
// longlat, ob_tran), and +k_0 is read before +k. A Transverse Mercator with
// a negative factor in WKT and PROJJSON is the exception, but only where the
// false easting and northing are 0 (TestNegativeScaleTransverseMercator);
// here the false easting is 500000.
func TestScaleFactorRange(t *testing.T) {
	for _, def := range []string{
		"+proj=tmerc +ellps=WGS84 +k_0=0",
		"+proj=tmerc +ellps=WGS84 +k_0=-1",
		"+proj=tmerc +ellps=WGS84 +k=1 +k_0=0",
		"+proj=merc +ellps=WGS84 +k=0",
		"+proj=merc +ellps=WGS84 +lat_ts=60 +k_0=0",
		"+proj=lcc +ellps=WGS84 +lat_1=45 +lat_0=45 +k_0=0",
		"+proj=stere +ellps=WGS84 +lat_0=90 +k_0=-1",
		"+proj=utm +zone=33 +ellps=WGS84 +k_0=0",
		"+proj=ups +ellps=WGS84 +k_0=-1",
		"+proj=webmerc +ellps=WGS84 +k_0=0",
		"+proj=laea +ellps=WGS84 +k_0=0",
		"+proj=longlat +ellps=WGS84 +k=-1",
		"+proj=ob_tran +o_proj=longlat +o_lon_p=0 +o_lat_p=40 +lon_0=10 +ellps=WGS84 +k_0=0",
		rangesWKT("298.257223563", "0", "1"),
		rangesWKT("298.257223563", "-1", "1"),
		rangesJSON(wgs84Shape, "0", "1"),
		rangesJSON(wgs84Shape, "-1", "1"),
		strings.Replace(loWKT1, `["false_northing",0]`, `["false_northing",1000]`, 1),
		strings.Replace(loWKT1, `["scale_factor",-1]`, `["scale_factor",0]`, 1),
		strings.Replace(loWKT1, "Transverse_Mercator", "Mercator_1SP", 1),
		strings.Replace(rangesJSON(wgs84Shape, "0.9996", "1"), `"unit":"unity"`, `"unit":{"type":"ScaleUnit","name":"u","conversion_factor":-1}`, 1),
	} {
		c, err := ParseCRS(def)
		if err != nil {
			t.Errorf("%.60s: %v, want a CRS whose transformations fail", def, err)
			continue
		}
		if !errors.Is(c.Err(), ErrInvalidProjection) || !strings.Contains(c.Err().Error(), "k_0 should be > 0") {
			t.Errorf("%.60s: Err() = %v", def, c.Err())
		}
		if x, y, err := c.Forward(10, 45); !errors.Is(err, ErrInvalidProjection) {
			t.Errorf("%.60s: Forward(10, 45) = %.3f, %.3f, %v", def, x, y, err)
		}
		if lon, lat, err := c.Inverse(500000, 5000000); !errors.Is(err, ErrInvalidProjection) {
			t.Errorf("%.60s: Inverse(500000, 5000000) = %.3f, %.3f, %v", def, lon, lat, err)
		}
	}
}

// What PROJ reads is still read, with its coordinates for 10°E 45°N (cs2cs
// 9.7.1, and pyproj 3.8.0 on PROJ 9.9.0 for the WKT and PROJJSON): +R
// replaces +a and the shape, the first of +rf, +f, +es, +e and +b given
// decides the shape and the rest is not checked, +f=0 and +b equal to +a
// are spheres, +a beside +ellps keeps the ellipsoid's semi-minor axis
// where PROJ defines it by one, +k_0 hides +k, UTM keeps its own scale
// factor, and a negative linear unit mirrors the coordinates. The false
// easting of the WKT is in its linear unit, that of the PROJJSON in metres.
func TestEllipsoidPrecedence(t *testing.T) {
	for _, c := range []struct {
		def  string
		x, y float64
	}{
		{"+proj=merc +ellps=WGS84", 1113194.908, 5591295.919},
		{"+proj=merc +a=6378137 +f=0", 1113194.908, 5621521.486},
		{"+proj=merc +a=6378137 +b=6378137", 1113194.908, 5621521.486},
		{"+proj=merc +a=6378137 +rf=298.257 +b=-5", 1113194.908, 5591295.896},
		{"+proj=merc +a=6378137 +rf=298.257 +b=0", 1113194.908, 5591295.896},
		{"+proj=merc +a=6378137 +rf=298.257 +f=7", 1113194.908, 5591295.896},
		{"+proj=merc +a=6378137 +es=0.5 +b=-1", 1113194.908, 3144137.634},
		{"+proj=merc +R=6371000 +a=-1", 1111949.266, 5615231.123},
		{"+proj=merc +R=6371000 +rf=1", 1111949.266, 5615231.123},
		{"+proj=merc +ellps=clrk66 +a=6378137", 1113194.908, 5591057.872},
		{"+proj=tmerc +ellps=WGS84 +k_0=1 +k=0", 788456.443, 5033847.161},
		{"+proj=utm +zone=33 +ellps=WGS84 +k_0=2", 105923.255, 4995124.532},
		{rangesWKT("298.257223563", "0.9996", "1"), 578815.303, 4983436.768},
		{rangesJSON(wgs84Shape, "0.9996", "1"), 578815.303, 4983436.768},
		{rangesWKT("298.257223563", "0.9996", "-1"), 421184.697, -4983436.768},
		{rangesJSON(wgs84Shape, "0.9996", "-1"), -578815.303, -4983436.768},
	} {
		crs, err := ParseCRS(c.def)
		if err != nil {
			t.Errorf("%.60s: %v", c.def, err)
			continue
		}
		x, y, err := crs.Forward(10, 45)
		if err != nil || math.Abs(x-c.x) > 0.001 || math.Abs(y-c.y) > 0.001 {
			t.Errorf("%.60s: Forward(10, 45) = %.3f, %.3f, %v; PROJ gives %.3f, %.3f", c.def, x, y, err, c.x, c.y)
		}
	}
}

// ESRI:102470 (Cape_Lo15) as WKT1, WKT2 and PROJJSON, without its ids: a
// South African Lo grid, whose coordinates grow to the west and the south.
const (
	loWKT1 = `PROJCS["Cape_Lo15",GEOGCS["Cape",DATUM["Cape",SPHEROID["Clarke 1880 (Arc)",6378249.145,293.4663077]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",15],PARAMETER["scale_factor",-1],PARAMETER["false_easting",0],PARAMETER["false_northing",0],UNIT["metre",1],AXIS["Easting",EAST],AXIS["Northing",NORTH]]`
	loWKT2 = `PROJCRS["Cape_Lo15",BASEGEOGCRS["Cape",DATUM["Cape",ELLIPSOID["Clarke 1880 (Arc)",6378249.145,293.4663077,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]]],CONVERSION["Cape_Lo15",METHOD["Transverse Mercator"],PARAMETER["Latitude of natural origin",0,ANGLEUNIT["degree",0.0174532925199433]],PARAMETER["Longitude of natural origin",15,ANGLEUNIT["degree",0.0174532925199433]],PARAMETER["Scale factor at natural origin",-1,SCALEUNIT["unity",1]],PARAMETER["False easting",0,LENGTHUNIT["metre",1]],PARAMETER["False northing",0,LENGTHUNIT["metre",1]]],CS[Cartesian,2],AXIS["(E)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["(N)",north,ORDER[2],LENGTHUNIT["metre",1]]]`
	loJSON = `{"type":"ProjectedCRS","name":"Cape_Lo15","base_crs":{"type":"GeographicCRS","name":"Cape","datum":{"type":"GeodeticReferenceFrame","name":"Cape","ellipsoid":{"name":"Clarke 1880 (Arc)","semi_major_axis":6378249.145,"inverse_flattening":293.4663077}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]}},"conversion":{"name":"Cape_Lo15","method":{"name":"Transverse Mercator"},"parameters":[{"name":"Latitude of natural origin","value":0,"unit":"degree"},{"name":"Longitude of natural origin","value":15,"unit":"degree"},{"name":"Scale factor at natural origin","value":-1,"unit":"unity"},{"name":"False easting","value":0,"unit":"metre"},{"name":"False northing","value":0,"unit":"metre"}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":"metre"},{"name":"Northing","abbreviation":"N","direction":"north","unit":"metre"}]}}`
)

// PROJ projects a Transverse Mercator with a negative scale factor from WKT
// and PROJJSON if its false easting and northing are 0: the 20 South African
// Lo grids ESRI:102470 to 102489. The coordinates are PROJ 9.7.1's (cs2cs
// EPSG:4222 ESRI:102470), and the same with pyproj 3.8.0 on PROJ 9.9.0.
func TestNegativeScaleTransverseMercator(t *testing.T) {
	for _, def := range []string{loWKT1, loWKT2, loJSON} {
		c, err := ParseCRS(def)
		if err != nil {
			t.Errorf("%.60s: %v", def, err)
			continue
		}
		x, y, err := c.Forward(15.5, -23)
		if err != nil || math.Abs(x+51263.0518) > 0.001 || math.Abs(y-2544411.9083) > 0.001 {
			t.Errorf("%.60s: Forward(15.5, -23) = %.4f, %.4f, %v; PROJ gives -51263.0518, 2544411.9083", def, x, y, err)
		}
		lon, lat, err := c.Inverse(-51263.0518, 2544411.9083)
		if err != nil || math.Abs(lon-15.5) > 1e-8 || math.Abs(lat+23) > 1e-8 {
			t.Errorf("%.60s: Inverse(-51263.0518, 2544411.9083) = %.9f, %.9f, %v, want 15.5, -23", def, lon, lat, err)
		}
	}
}

// EPSG:6996 as projinfo 9.7.1 writes it, without its usage: a scale factor of
// 1.000007 parts per million, with which PROJ puts the whole area within 0.2 m
// of the false origin. EPSG has deprecated it for EPSG:7131, whose factor is
// 1.000007.
const sanFranciscoWKT2 = `PROJCRS["NAD83(2011) / San Francisco CS13",BASEGEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ANCHOREPOCH[2010]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",6318]],CONVERSION["City and County of San Francisco CS13 (meters)",METHOD["Transverse Mercator",ID["EPSG",9807]],PARAMETER["Latitude of natural origin",37.75,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",-122.45,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",1.000007,SCALEUNIT["parts per million",1E-06],ID["EPSG",8805]],PARAMETER["False easting",48000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",24000,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["easting (X)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["northing (Y)",north,ORDER[2],LENGTHUNIT["metre",1]],ID["EPSG",6996]]`

// A scale factor in WKT2 and PROJJSON is multiplied by its unit, as in PROJ:
// 999600 parts per million are 0.9996, and a unit below 0 turns the sign.
// The coordinates are PROJ 9.7.1's, and the same with pyproj 3.8.0 on PROJ
// 9.9.0:
//
//	echo "-23 15.5" | cs2cs -f %.4f EPSG:4222 "$definition"
//	echo "37.76 -122.44" | cs2cs -f %.4f EPSG:6318 EPSG:6996
func TestScaleFactorUnits(t *testing.T) {
	wkt := func(value, unit string) string {
		return strings.Replace(loWKT2, `-1,SCALEUNIT["unity",1]`, value+`,SCALEUNIT["u",`+unit+`]`, 1)
	}
	js := func(value, unit string) string {
		return strings.Replace(loJSON, `-1,"unit":"unity"`, value+`,"unit":{"type":"ScaleUnit","name":"u","conversion_factor":`+unit+`}`, 1)
	}
	lambert := strings.NewReplacer("Transverse Mercator", "Lambert Conic Conformal (1SP)",
		`Latitude of natural origin",0`, `Latitude of natural origin",-30`,
		`Latitude of natural origin","value":0`, `Latitude of natural origin","value":-30`).Replace
	for _, c := range []struct {
		name, def      string
		lon, lat, x, y float64
	}{
		{"WKT2, parts per million", wkt("999600", "1E-06"), 15.5, -23, 51242.5466, -2543394.1435},
		{"PROJJSON, parts per million", js("999600", "1E-06"), 15.5, -23, 51242.5466, -2543394.1435},
		{"WKT2, percent", wkt("99.96", "0.01"), 15.5, -23, 51242.5466, -2543394.1435},
		{"PROJJSON, percent", js("99.96", "0.01"), 15.5, -23, 51242.5466, -2543394.1435},
		{"WKT2, -1 in units of -1", wkt("-1", "-1"), 15.5, -23, 51263.0518, -2544411.9083},
		{"PROJJSON, -1 in units of -1", js("-1", "-1"), 15.5, -23, 51263.0518, -2544411.9083},
		{"WKT2, 1 in units of -1", wkt("1", "-1"), 15.5, -23, -51263.0518, 2544411.9083},
		{"PROJJSON, 1 in units of -1", js("1", "-1"), 15.5, -23, -51263.0518, 2544411.9083},
		{"WKT2, Lambert", lambert(wkt("999600", "1E-06")), 15.5, -23, 51615.9738, 776998.7595},
		{"PROJJSON, Lambert", lambert(js("999600", "1E-06")), 15.5, -23, 51615.9738, 776998.7595},
		{"EPSG:6996", sanFranciscoWKT2, -122.44, 37.76, 48000.0009, 24000.0011},
	} {
		crs, err := ParseCRS(c.def)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		x, y, err := crs.Forward(c.lon, c.lat)
		if err != nil || math.Abs(x-c.x) > 0.001 || math.Abs(y-c.y) > 0.001 {
			t.Errorf("%s: Forward(%v, %v) = %.4f, %.4f, %v; PROJ gives %.4f, %.4f", c.name, c.lon, c.lat, x, y, err, c.x, c.y)
		}
		if lon, lat, err := crs.Inverse(x, y); err != nil || math.Abs(lon-c.lon) > 1e-8 || math.Abs(lat-c.lat) > 1e-8 {
			t.Errorf("%s: Inverse(%.4f, %.4f) = %.9f, %.9f, %v, want %v, %v", c.name, x, y, lon, lat, err, c.lon, c.lat)
		}
	}
}

// Existing data in EPSG:6996 hold the coordinates of EPSG:7131, a million
// times farther from the false origin than the parts per million put them.
// PROJ 9.7.1 refuses them with EPSG:6996 and reads them with EPSG:7131, whose
// definition differs in the factor's unit, the conversion's name and the code:
//
//	echo "48881.1855 25109.9733" | cs2cs -I -f %.6f EPSG:6318 EPSG:6996
//	echo "48881.1855 25109.9733" | cs2cs -I -f %.6f EPSG:6318 EPSG:7131
func TestScaleFactorUnitExistingData(t *testing.T) {
	const x, y = 48881.1855, 25109.9733
	crs, err := ParseCRS(sanFranciscoWKT2)
	if err != nil {
		t.Fatal(err)
	}
	if lon, lat, err := crs.Inverse(x, y); !errors.Is(err, ErrOutsideDomain) {
		t.Errorf("EPSG:6996: Inverse(%v, %v) = %v, %v, %v, want ErrOutsideDomain", x, y, lon, lat, err)
	}
	crs, err = ParseCRS(strings.NewReplacer(`SCALEUNIT["parts per million",1E-06]`, `SCALEUNIT["unity",1]`,
		`ID["EPSG",6996]`, `ID["EPSG",7131]`).Replace(sanFranciscoWKT2))
	if err != nil {
		t.Fatal(err)
	}
	if lon, lat, err := crs.Inverse(x, y); err != nil || math.Abs(lon+122.44) > 1e-8 || math.Abs(lat-37.76) > 1e-8 {
		t.Errorf("EPSG:7131: Inverse(%v, %v) = %.9f, %.9f, %v, want -122.44, 37.76", x, y, lon, lat, err)
	}
}

// A unit of 0 is refused where the horizontal coordinates depend on it: PROJ
// 9.9.0 refuses it or builds no transformation. Where they do not, PROJ
// projects, and the CRS reads: in a vertical CRS, in a bound CRS's
// transformation, beside an EXTENSION["PROJ4"], and on a parameter of 0. On
// any other parameter PROJ takes the value as 0, which geodesy refuses.
func TestZeroUnits(t *testing.T) {
	sub := func(def string, oldnew ...string) string {
		for i := 0; i < len(oldnew); i += 2 {
			if !strings.Contains(def, oldnew[i]) {
				t.Fatalf("%.60s: no %s", def, oldnew[i])
			}
		}
		return strings.NewReplacer(oldnew...).Replace(def)
	}
	const (
		metre0  = `,LENGTHUNIT["metre",0]`
		degree0 = `,ANGLEUNIT["degree",0]`
		vert0   = `VERT_CS["h",VERT_DATUM["d",2005],UNIT["metre",0],AXIS["Up",UP]]`
		json0   = `"unit":{"type":"Unit","name":"u","conversion_factor":0}`
		vertJS0 = `{"type":"VerticalCRS","name":"h","datum":{"type":"VerticalReferenceFrame","name":"d"},"coordinate_system":{"subtype":"vertical","axis":[{"name":"Up","abbreviation":"H","direction":"up",` + json0 + `}]}}`
		greenw  = `PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]]`
		lat0    = `origin",0,ANGLEUNIT["degree",0.0174532925199433]`
		lon15   = `origin",15,ANGLEUNIT["degree",0.0174532925199433]`
		fe0     = `easting",0,LENGTHUNIT["metre",1]`
		axis1   = `ORDER[1],LENGTHUNIT["metre",1]`
	)
	for _, def := range []string{
		`COMPD_CS["c",` + loWKT1 + `,` + vert0 + `]`,
		loWKT1 + `,VERTCS["h",VDATUM["d"],PARAMETER["Vertical_Shift",0],PARAMETER["Direction",1],UNIT["Meter",0]]`,
		sub(loWKT1, `UNIT["metre",1],AXIS["Easting",EAST],AXIS["Northing",NORTH]`, `UNIT["unknown",0],EXTENSION["PROJ4","+proj=tmerc +lon_0=15 +a=6378249.145 +rf=293.4663077 +units=m +no_defs"]`),
		`BOUNDCRS[SOURCECRS[` + loWKT2 + `],TARGETCRS[GEOGCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563]],CS[ellipsoidal,2],AXIS["lat",north],AXIS["lon",east],ANGLEUNIT["degree",0.0174532925199433]]],ABRIDGEDTRANSFORMATION["t",METHOD["Geocentric translations (geog2D domain)"],PARAMETER["X-axis translation",0` + metre0 + `]]]`,
		sub(loWKT2, fe0, `easting",0`+metre0),
		sub(loWKT2, lat0, `origin",0`+degree0),
		sub(loJSON, `"False easting","value":0,"unit":"metre"`, `"False easting","value":0,`+json0),
		`{"type":"CompoundCRS","name":"c","components":[` + loJSON + `,` + vertJS0 + `]}`,
	} {
		c, err := ParseCRS(def)
		if err != nil {
			t.Errorf("%.60s: %v", def, err)
			continue
		}
		// The EXTENSION's scale factor is 1, so its signs are the opposite.
		x, y, err := c.Forward(15.5, -23)
		if err != nil || math.Abs(math.Abs(x)-51263.0518) > 0.001 || math.Abs(math.Abs(y)-2544411.9083) > 0.001 || c.VerticalUnits() != 0 {
			t.Errorf("%.60s: Forward(15.5, -23) = %.4f, %.4f, %v, VerticalUnits() = %v", def, x, y, err, c.VerticalUnits())
		}
	}
	const wkt, js = "invalid WKT unit ", "invalid PROJJSON unit "
	for _, c := range []struct{ def, want string }{
		{sub(loWKT1, `UNIT["metre",1]`, `UNIT["metre",0]`), wkt},
		{sub(loWKT1, `UNIT["degree",0.0174532925199433]`, `UNIT["degree",0]`), wkt},
		{sub(loWKT2, axis1, "ORDER[1]"+metre0), wkt},
		{sub(loWKT2, greenw, `PRIMEM["Greenwich",0`+degree0+`]`), wkt},
		{sub(loWKT2, greenw, greenw+degree0), wkt},
		{sub(loWKT2, `SCALEUNIT["unity",1]`, `SCALEUNIT["unity",0]`), wkt},
		{sub(loWKT2, lon15, `origin",15`+degree0), wkt},
		{sub(loWKT2, `293.4663077,LENGTHUNIT["metre",1]`, `293.4663077`+metre0), "invalid WKT ellipsoid"},
		{`GEOGCRS["r",BASEGEOGCRS["x",DATUM["d",ELLIPSOID["s",6378137,298.257223563]]],DERIVINGCONVERSION["c",METHOD["Pole rotation (netCDF CF convention)"],PARAMETER["Grid north pole latitude (netCDF CF convention)",40]],CS[ellipsoidal,2],AXIS["lon",east],AXIS["lat",north]` + degree0 + `]`, wkt},
		{sub(loJSON, `"value":15,"unit":"degree"`, `"value":15,`+json0), js},
		{sub(loJSON, `"direction":"east","unit":"metre"`, `"direction":"east",`+json0), js},
	} {
		if _, err := ParseCRS(c.def); err == nil || errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%.60s: %v, want an error with %q that is not ErrUnsupported", c.def, err, c.want)
		}
	}
}
