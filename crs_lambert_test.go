package geodesy

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// A Lambert Conformal Conic (2SP) CRS as WKT1, WKT2 and PROJJSON, with a
// scale factor, which the method does not have.
const (
	lambertWKT1 = `PROJCS["p",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["latitude_of_origin",40],PARAMETER["central_meridian",-100],PARAMETER["standard_parallel_1",33],PARAMETER["standard_parallel_2",45],PARAMETER["scale_factor",0.9999],PARAMETER["false_easting",500000],PARAMETER["false_northing",100000],UNIT["metre",1]]`
	lambertWKT2 = `PROJCRS["p",BASEGEOGCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563]]],CONVERSION["c",METHOD["Lambert Conic Conformal (2SP)",ID["EPSG",9802]],PARAMETER["Latitude of false origin",40],PARAMETER["Longitude of false origin",-100],PARAMETER["Latitude of 1st standard parallel",33],PARAMETER["Latitude of 2nd standard parallel",45],PARAMETER["Scale factor at natural origin",0.9999],PARAMETER["Easting at false origin",500000],PARAMETER["Northing at false origin",100000]],CS[Cartesian,2],AXIS["(E)",east],AXIS["(N)",north],LENGTHUNIT["metre",1]]`
	lambertJSON = `{"type":"ProjectedCRS","name":"p","base_crs":{"type":"GeographicCRS","name":"WGS 84","datum":{"type":"GeodeticReferenceFrame","name":"World Geodetic System 1984","ellipsoid":{"name":"WGS 84","semi_major_axis":6378137,"inverse_flattening":298.257223563}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Latitude","abbreviation":"lat","direction":"north","unit":"degree"},{"name":"Longitude","abbreviation":"lon","direction":"east","unit":"degree"}]}},"conversion":{"name":"c","method":{"name":"Lambert Conic Conformal (2SP)"},"parameters":[{"name":"Latitude of false origin","value":40,"unit":"degree"},{"name":"Longitude of false origin","value":-100,"unit":"degree"},{"name":"Latitude of 1st standard parallel","value":33,"unit":"degree"},{"name":"Latitude of 2nd standard parallel","value":45,"unit":"degree"},{"name":"Scale factor at natural origin","value":0.9999,"unit":"unity"},{"name":"Easting at false origin","value":500000,"unit":"metre"},{"name":"Northing at false origin","value":100000,"unit":"metre"}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":"metre"},{"name":"Northing","abbreviation":"N","direction":"north","unit":"metre"}]}}`
)

// PROJ ignores a scale factor given with Lambert Conformal Conic (2SP), and
// takes a standard parallel that is not given as 0. ESRI's
// Lambert_Conformal_Conic is another method: PROJ applies its factor (as
// EPSG's 2SP Michigan method), and reads it as 1SP with one parallel. The
// coordinates are PROJ 9.7.1's for 96°W 39°N (cs2cs EPSG:4326 to each
// definition), and the same with pyproj 3.8.0 on PROJ 9.9.0.
func TestLambertScaleFactor(t *testing.T) {
	without := func(def string, parts ...string) string {
		for _, p := range parts {
			if strings.Count(def, p) != 1 {
				t.Fatalf("%.60s: no %s", def, p)
			}
			def = strings.Replace(def, p, "", 1)
		}
		return def
	}
	type row struct {
		name, def string
		x, y      float64
	}
	const first, second, factor = `PARAMETER["standard_parallel_1",33],`, `PARAMETER["standard_parallel_2",45],`, `PARAMETER["scale_factor",0.9999],`
	esri := without(lambertWKT1, "_2SP")
	rows := []row{
		{"ESRI", esri, 844468.245, -2829.594},
		{"ESRI, no factor", without(esri, factor), 844502.695, -2839.878},
		{"ESRI, one parallel", without(esri, second), 846406.985, -3245.718},
	}
	for _, f := range []struct{ name, def, first, second, factor string }{
		{"WKT1", lambertWKT1, first, second, factor},
		{"WKT2", lambertWKT2, `PARAMETER["Latitude of 1st standard parallel",33],`, `PARAMETER["Latitude of 2nd standard parallel",45],`, `PARAMETER["Scale factor at natural origin",0.9999],`},
		{"PROJJSON", lambertJSON, `{"name":"Latitude of 1st standard parallel","value":33,"unit":"degree"},`, `{"name":"Latitude of 2nd standard parallel","value":45,"unit":"degree"},`, `{"name":"Scale factor at natural origin","value":0.9999,"unit":"unity"},`},
	} {
		rows = append(rows,
			row{f.name, f.def, 844502.695, -2839.878},
			row{f.name + ", a factor of 0", strings.Replace(f.def, "0.9999", "0", 1), 844502.695, -2839.878},
			row{f.name + ", no factor", without(f.def, f.factor), 844502.695, -2839.878},
			row{f.name + ", one parallel", without(f.def, f.second), 860148.063, -12230.612},
			row{f.name + ", one parallel, no factor", without(f.def, f.second, f.factor), 860148.063, -12230.612},
		)
		// Both parallels are 0, which PROJ refuses: "|lat_1 + lat_2| should be > 0".
		crs, err := ParseCRS(without(f.def, f.first, f.second))
		if err != nil {
			t.Errorf("%s, no parallel: %v", f.name, err)
			continue
		}
		if x, y, err := crs.Forward(-96, 39); !errors.Is(err, ErrInvalidProjection) {
			t.Errorf("%s, no parallel: Forward(-96, 39) = %.3f, %.3f, %v, want ErrInvalidProjection", f.name, x, y, err)
		}
		if lon, lat, err := crs.Inverse(500000, 100000); !errors.Is(err, ErrInvalidProjection) {
			t.Errorf("%s, no parallel: Inverse(500000, 100000) = %.9f, %.9f, %v, want ErrInvalidProjection", f.name, lon, lat, err)
		}
	}
	for _, r := range rows {
		crs, err := ParseCRS(r.def)
		if err != nil {
			t.Errorf("%s: %v", r.name, err)
			continue
		}
		x, y, err := crs.Forward(-96, 39)
		if err != nil || math.Abs(x-r.x) > 0.001 || math.Abs(y-r.y) > 0.001 {
			t.Errorf("%s: Forward(-96, 39) = %.3f, %.3f, %v; PROJ gives %.3f, %.3f", r.name, x, y, err, r.x, r.y)
			continue
		}
		if lon, lat, err := crs.Inverse(x, y); err != nil || math.Abs(lon+96) > 1e-8 || math.Abs(lat-39) > 1e-8 {
			t.Errorf("%s: Inverse(%.3f, %.3f) = %.9f, %.9f, %v, want -96, 39", r.name, x, y, lon, lat, err)
		}
	}
}
