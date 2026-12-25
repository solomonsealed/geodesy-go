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
// longlat, ob_tran), and +k_0 is read before +k.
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

// What PROJ reads is still read, with its coordinates for 10°E 45°N (proj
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
		{"+proj=merc +ellps=WGS84 +f=0", 1113194.908, 5621521.486},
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
