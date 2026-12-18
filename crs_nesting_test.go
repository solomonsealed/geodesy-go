package geodesy_test

import (
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// Bound compound CRSs, the most deeply nested definitions PROJ 9.7.1's
// projinfo writes: 8 levels of WKT and 9 of PROJJSON.
//
//	projinfo -o WKT2:2019 -q --single-line EPSG:6339+5703 --boundcrs-to-wgs84
//	projinfo -o PROJJSON -q --single-line EPSG:27700+5701 --boundcrs-to-wgs84
const (
	boundCompoundWKT      = `COMPOUNDCRS["NAD83(2011) / UTM zone 10N + NAVD88 height",BOUNDCRS[SOURCECRS[PROJCRS["NAD83(2011) / UTM zone 10N",BASEGEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ANCHOREPOCH[2010]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",6318]],CONVERSION["UTM zone 10N",METHOD["Transverse Mercator",ID["EPSG",9807]],PARAMETER["Latitude of natural origin",0,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",-123,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.9996,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",500000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",0,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["(E)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["(N)",north,ORDER[2],LENGTHUNIT["metre",1]],USAGE[SCOPE["Engineering survey, topographic mapping."],AREA["United States (USA) - between 126°W and 120°W onshore and offshore - California; Oregon; Washington."],BBOX[30.54,-126,49.09,-119.99]],ID["EPSG",6339]]],TARGETCRS[GEOGCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,2],AXIS["latitude",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["longitude",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",4326]]],ABRIDGEDTRANSFORMATION["NAD83(2011) to WGS 84 (1)",VERSION["EPSG-Usa Conus AK PRVI"],METHOD["Geocentric translations (geog2D domain)",ID["EPSG",9603]],PARAMETER["X-axis translation",0,ID["EPSG",8605]],PARAMETER["Y-axis translation",0,ID["EPSG",8606]],PARAMETER["Z-axis translation",0,ID["EPSG",8607]],USAGE[SCOPE["(null/copy) Approximation for medium and low accuracy applications assuming equality between plate-fixed static and earth-fixed dynamic CRSs, ignoring static/dynamic CRS differences."],AREA["Puerto Rico - onshore and offshore. United States (USA) onshore and offshore - Alabama; Alaska; Arizona; Arkansas; California; Colorado; Connecticut; Delaware; Florida; Georgia; Idaho; Illinois; Indiana; Iowa; Kansas; Kentucky; Louisiana; Maine; Maryland; Massachusetts; Michigan; Minnesota; Mississippi; Missouri; Montana; Nebraska; Nevada; New Hampshire; New Jersey; New Mexico; New York; North Carolina; North Dakota; Ohio; Oklahoma; Oregon; Pennsylvania; Rhode Island; South Carolina; South Dakota; Tennessee; Texas; Utah; Vermont; Virginia; Washington; West Virginia; Wisconsin; Wyoming. US Virgin Islands - onshore and offshore."],BBOX[14.92,167.65,74.71,-63.88]],ID["EPSG",9774],REMARK["For many purposes NAD83(2011) can be considered to be coincident with WGS 84. This approximation ignores the ~2.2m offset of NAD83 from the geocentre, the low accuracy of the WGS 84 ensemble and the application of tectonic plate motion to WGS 84 data."]]],VERTCRS["NAVD88 height",VDATUM["North American Vertical Datum 1988"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["metre",1]],USAGE[SCOPE["Geodesy, engineering survey, topographic mapping."],AREA["Mexico - onshore. United States (USA) - CONUS and Alaska - onshore - Alabama; Alaska; Arizona; Arkansas; California; Colorado; Connecticut; Delaware; Florida; Georgia; Idaho; Illinois; Indiana; Iowa; Kansas; Kentucky; Louisiana; Maine; Maryland; Massachusetts; Michigan; Minnesota; Mississippi; Missouri; Montana; Nebraska; Nevada; New Hampshire; New Jersey; New Mexico; New York; North Carolina; North Dakota; Ohio; Oklahoma; Oregon; Pennsylvania; Rhode Island; South Carolina; South Dakota; Tennessee; Texas; Utah; Vermont; Virginia; Washington; West Virginia; Wisconsin; Wyoming."],BBOX[14.51,172.42,71.4,-66.91]],ID["EPSG",5703]]]`
	boundCompoundPROJJSON = `{"$schema":"https://proj.org/schemas/v0.7/projjson.schema.json","type":"CompoundCRS","name":"OSGB36 / British National Grid + ODN height","components":[{"type":"ProjectedCRS","name":"OSGB36 / British National Grid","base_crs":{"type":"GeographicCRS","name":"OSGB36","datum":{"type":"GeodeticReferenceFrame","name":"Ordnance Survey of Great Britain 1936","ellipsoid":{"name":"Airy 1830","semi_major_axis":6377563.396,"inverse_flattening":299.3249646}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]},"id":{"authority":"EPSG","code":4277}},"conversion":{"name":"British National Grid","method":{"name":"Transverse Mercator","id":{"authority":"EPSG","code":9807}},"parameters":[{"name":"Latitude of natural origin","value":49,"unit":"degree","id":{"authority":"EPSG","code":8801}},{"name":"Longitude of natural origin","value":-2,"unit":"degree","id":{"authority":"EPSG","code":8802}},{"name":"Scale factor at natural origin","value":0.9996012717,"unit":"unity","id":{"authority":"EPSG","code":8805}},{"name":"False easting","value":400000,"unit":"metre","id":{"authority":"EPSG","code":8806}},{"name":"False northing","value":-100000,"unit":"metre","id":{"authority":"EPSG","code":8807}}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":"metre"},{"name":"Northing","abbreviation":"N","direction":"north","unit":"metre"}]},"id":{"authority":"EPSG","code":27700}},{"type":"BoundCRS","source_crs":{"type":"VerticalCRS","name":"ODN height","datum":{"type":"VerticalReferenceFrame","name":"Ordnance Datum Newlyn"},"coordinate_system":{"subtype":"vertical","axis":[{"name":"Gravity-related height","abbreviation":"H","direction":"up","unit":"metre"}]},"id":{"authority":"EPSG","code":5701}},"target_crs":{"type":"GeographicCRS","name":"WGS 84","datum":{"type":"GeodeticReferenceFrame","name":"World Geodetic System 1984","ellipsoid":{"name":"WGS 84","semi_major_axis":6378137,"inverse_flattening":298.257223563}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Latitude","abbreviation":"lat","direction":"north","unit":"degree"},{"name":"Longitude","abbreviation":"lon","direction":"east","unit":"degree"},{"name":"Ellipsoidal height","abbreviation":"h","direction":"up","unit":"metre"}]},"id":{"authority":"EPSG","code":4979}},"transformation":{"name":"ETRS89 to ODN height (2)","source_crs":{"type":"GeographicCRS","name":"ETRS89","datum_ensemble":{"name":"European Terrestrial Reference System 1989 ensemble","members":[{"name":"European Terrestrial Reference Frame 1989","id":{"authority":"EPSG","code":1178}},{"name":"European Terrestrial Reference Frame 1990","id":{"authority":"EPSG","code":1179}},{"name":"European Terrestrial Reference Frame 1991","id":{"authority":"EPSG","code":1180}},{"name":"European Terrestrial Reference Frame 1992","id":{"authority":"EPSG","code":1181}},{"name":"European Terrestrial Reference Frame 1993","id":{"authority":"EPSG","code":1182}},{"name":"European Terrestrial Reference Frame 1994","id":{"authority":"EPSG","code":1183}},{"name":"European Terrestrial Reference Frame 1996","id":{"authority":"EPSG","code":1184}},{"name":"European Terrestrial Reference Frame 1997","id":{"authority":"EPSG","code":1185}},{"name":"European Terrestrial Reference Frame 2000","id":{"authority":"EPSG","code":1186}},{"name":"European Terrestrial Reference Frame 2005","id":{"authority":"EPSG","code":1204}},{"name":"European Terrestrial Reference Frame 2014","id":{"authority":"EPSG","code":1206}},{"name":"European Terrestrial Reference Frame 2020","id":{"authority":"EPSG","code":1382}}],"ellipsoid":{"name":"GRS 1980","semi_major_axis":6378137,"inverse_flattening":298.257222101},"accuracy":"0.1","id":{"authority":"EPSG","code":6258}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"},{"name":"Ellipsoidal height","abbreviation":"h","direction":"up","unit":"metre"}]},"id":{"authority":"EPSG","code":4937}},"method":{"name":"Geographic3D to GravityRelatedHeight (OSGM-GB)","id":{"authority":"EPSG","code":9663}},"parameters":[{"name":"Geoid (height correction) model file","value":"uk_os_OSGM15_GB.tif","id":{"authority":"EPSG","code":8666}}],"id":{"authority":"DERIVED_FROM(EPSG)","code":7711}}}]}`
)

// nested returns n levels of key[ ... ] around a number, with open and
// close as the brackets.
func nested(key string, n int, open, close string) string {
	return strings.Repeat(key+open, n) + "1" + strings.Repeat(close, n)
}

// A definition nested past 64 levels is refused (issue #8). The WKT parser
// recursed once a bracket with no limit, and a stack overflow is fatal in
// Go: 50 000 levels of "A[" (100 kB) overflowed a 16 MiB stack, so about
// 3 MB would overflow Go's default one. Nested BoundCRSs in PROJJSON cost
// time and memory quadratic in their depth: 800 levels (26 kB) allocated
// 104 MiB.
func TestNestingLimit(t *testing.T) {
	boundCRS := func(n int) string {
		return strings.Repeat(`{"type":"BoundCRS","source_crs":`, n) + `{"type":"GeographicCRS"}` + strings.Repeat("}", n)
	}
	array := func(n int) string {
		return `{"type":"GeographicCRS","x":` + strings.Repeat("[", n-1) + strings.Repeat("]", n-1) + "}"
	}
	for _, tc := range []struct {
		name, def string
		refused   bool
	}{
		{"WKT at the limit", nested("A", 64, "[", "]"), false},
		{"WKT past the limit", nested("A", 65, "[", "]"), true},
		{"WKT in parentheses past the limit", nested("A", 65, "(", ")"), true},
		{"WKT nested 100 000 levels, unterminated", strings.Repeat("A[", 100_000), true},
		{"ESRI's VERTCS past the limit", `GEOGCS["x",DATUM["x",SPHEROID["x",6378137,298.257223563]],UNIT["degree",0.0174532925199433]],VERTCS[` + nested("A", 64, "[", "]") + "]", true},
		{"PROJJSON at the limit", array(64), false},
		{"PROJJSON past the limit", array(65), true},
		{"PROJJSON BoundCRS at the limit", boundCRS(63), false},
		{"PROJJSON BoundCRS past the limit", boundCRS(64), true},
		{"PROJJSON BoundCRS nested 1000 levels", boundCRS(1000), true},
	} {
		_, err := geo.ParseCRS(tc.def)
		got := err != nil && strings.Contains(err.Error(), "nested deeper than 64 levels")
		if got != tc.refused {
			t.Errorf("%s: ParseCRS error %v, want it refused for nesting: %v", tc.name, err, tc.refused)
		}
	}
}

// A Go value given to CRSFromPROJJSON is held to the same limit, which
// also stops a cyclic one.
func TestCRSFromPROJJSONNestingLimit(t *testing.T) {
	m := map[string]any{"type": "BoundCRS"}
	m["source_crs"] = m
	if _, err := geo.CRSFromPROJJSON(m); err == nil || !strings.Contains(err.Error(), "nested deeper than 64 levels") {
		t.Errorf("CRSFromPROJJSON of a cyclic map: %v, want it refused for nesting", err)
	}
}

// The deepest definitions PROJ writes read as before.
func TestNestingLimitReadsPROJ(t *testing.T) {
	for _, tc := range []struct{ def, datum, vertical string }{
		{boundCompoundWKT, "NAD83 (National Spatial Reference System 2011)", "North American Vertical Datum 1988"},
		{boundCompoundPROJJSON, "Ordnance Survey of Great Britain 1936", "Ordnance Datum Newlyn"},
	} {
		c, err := geo.ParseCRS(tc.def)
		if err != nil {
			t.Errorf("%.40s: %v", tc.def, err)
			continue
		}
		if c.Datum != tc.datum || c.VerticalDatum != tc.vertical {
			t.Errorf("%.40s: Datum %q, VerticalDatum %q, want %q, %q", tc.def, c.Datum, c.VerticalDatum, tc.datum, tc.vertical)
		}
	}
}
