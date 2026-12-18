package geodesy_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// CRSs whose longitudes are counted from a prime meridian other than
// Greenwich (issue #3), as PROJ 9.7.1 writes them:
//
//	projinfo -o $form -q --single-line EPSG:27572
//	projinfo -o $form -q --single-line EPSG:4801
//
// for form in PROJ, WKT1:GDAL, WKT1:ESRI, WKT2:2015, WKT2:2019 and PROJJSON
// (EPSG:4801's USAGE left out of WKT2:2019). EPSG:27572 is NTF (Paris) /
// Lambert zone II; EPSG:4801 is CH1903 (Bern), in degrees.
var primeMeridianCases = []struct{ name, def string }{
	{"EPSG:27572 PROJ", `+proj=lcc +lat_1=46.8 +lat_0=46.8 +lon_0=0 +k_0=0.99987742 +x_0=600000 +y_0=2200000 +ellps=clrk80ign +pm=paris +towgs84=-168,-60,320,0,0,0,0 +units=m +no_defs +type=crs`},
	{"EPSG:27572 WKT1:GDAL", `PROJCS["NTF (Paris) / Lambert zone II",GEOGCS["NTF (Paris)",DATUM["Nouvelle_Triangulation_Francaise_Paris",SPHEROID["Clarke 1880 (IGN)",6378249.2,293.466021293627,AUTHORITY["EPSG","7011"]],AUTHORITY["EPSG","6807"]],PRIMEM["Paris",2.33722917,AUTHORITY["EPSG","8903"]],UNIT["grad",0.0157079632679489,AUTHORITY["EPSG","9105"]],AUTHORITY["EPSG","4807"]],PROJECTION["Lambert_Conformal_Conic_1SP"],PARAMETER["latitude_of_origin",52],PARAMETER["central_meridian",0],PARAMETER["scale_factor",0.99987742],PARAMETER["false_easting",600000],PARAMETER["false_northing",2200000],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","27572"]]`},
	{"EPSG:27572 WKT1:ESRI", `PROJCS["NTF_Paris_Lambert_Zone_II",GEOGCS["GCS_NTF_Paris",DATUM["Nouvelle_Triangulation_Francaise_(Paris)",SPHEROID["Clarke_1880_IGN",6378249.2,293.466021293627]],PRIMEM["Paris",2.33722917],UNIT["Grad",0.0157079632679489]],PROJECTION["Lambert_Conformal_Conic"],PARAMETER["False_Easting",600000.0],PARAMETER["False_Northing",2200000.0],PARAMETER["Central_Meridian",0.0],PARAMETER["Standard_Parallel_1",52.0],PARAMETER["Scale_Factor",0.99987742],PARAMETER["Latitude_Of_Origin",52.0],UNIT["Meter",1.0]]`},
	{"EPSG:27572 WKT2:2015", `PROJCRS["NTF (Paris) / Lambert zone II",BASEGEODCRS["NTF (Paris)",DATUM["Nouvelle Triangulation Francaise (Paris)",ELLIPSOID["Clarke 1880 (IGN)",6378249.2,293.466021293627,LENGTHUNIT["metre",1]]],PRIMEM["Paris",2.5969213,ANGLEUNIT["grad",0.0157079632679489]]],CONVERSION["Lambert zone II",METHOD["Lambert Conic Conformal (1SP)",ID["EPSG",9801]],PARAMETER["Latitude of natural origin",52,ANGLEUNIT["grad",0.0157079632679489],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",0,ANGLEUNIT["grad",0.0157079632679489],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.99987742,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",600000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",2200000,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["easting (X)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["northing (Y)",north,ORDER[2],LENGTHUNIT["metre",1]],SCOPE["Engineering survey, topographic mapping."],AREA["France mainland onshore between 50.5 grads and 53.5 grads North (45°27'N to 48°09'N). Also used over all onshore mainland France."],BBOX[42.33,-4.87,51.14,8.23],ID["EPSG",27572]]`},
	{"EPSG:27572 WKT2:2019", `PROJCRS["NTF (Paris) / Lambert zone II",BASEGEOGCRS["NTF (Paris)",DATUM["Nouvelle Triangulation Francaise (Paris)",ELLIPSOID["Clarke 1880 (IGN)",6378249.2,293.466021293627,LENGTHUNIT["metre",1]]],PRIMEM["Paris",2.5969213,ANGLEUNIT["grad",0.0157079632679489]],ID["EPSG",4807]],CONVERSION["Lambert zone II",METHOD["Lambert Conic Conformal (1SP)",ID["EPSG",9801]],PARAMETER["Latitude of natural origin",52,ANGLEUNIT["grad",0.0157079632679489],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",0,ANGLEUNIT["grad",0.0157079632679489],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.99987742,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",600000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",2200000,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["easting (X)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["northing (Y)",north,ORDER[2],LENGTHUNIT["metre",1]],USAGE[SCOPE["Engineering survey, topographic mapping."],AREA["France mainland onshore between 50.5 grads and 53.5 grads North (45°27'N to 48°09'N). Also used over all onshore mainland France."],BBOX[42.33,-4.87,51.14,8.23]],ID["EPSG",27572]]`},
	{"EPSG:27572 PROJJSON", `{"$schema":"https://proj.org/schemas/v0.7/projjson.schema.json","type":"ProjectedCRS","name":"NTF (Paris) / Lambert zone II","base_crs":{"type":"GeographicCRS","name":"NTF (Paris)","datum":{"type":"GeodeticReferenceFrame","name":"Nouvelle Triangulation Francaise (Paris)","ellipsoid":{"name":"Clarke 1880 (IGN)","semi_major_axis":6378249.2,"semi_minor_axis":6356515},"prime_meridian":{"name":"Paris","longitude":{"value":2.5969213,"unit":{"type":"AngularUnit","name":"grad","conversion_factor":0.0157079632679489}}}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":{"type":"AngularUnit","name":"grad","conversion_factor":0.0157079632679489}},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":{"type":"AngularUnit","name":"grad","conversion_factor":0.0157079632679489}}]},"id":{"authority":"EPSG","code":4807}},"conversion":{"name":"Lambert zone II","method":{"name":"Lambert Conic Conformal (1SP)","id":{"authority":"EPSG","code":9801}},"parameters":[{"name":"Latitude of natural origin","value":52,"unit":{"type":"AngularUnit","name":"grad","conversion_factor":0.0157079632679489},"id":{"authority":"EPSG","code":8801}},{"name":"Longitude of natural origin","value":0,"unit":{"type":"AngularUnit","name":"grad","conversion_factor":0.0157079632679489},"id":{"authority":"EPSG","code":8802}},{"name":"Scale factor at natural origin","value":0.99987742,"unit":"unity","id":{"authority":"EPSG","code":8805}},{"name":"False easting","value":600000,"unit":"metre","id":{"authority":"EPSG","code":8806}},{"name":"False northing","value":2200000,"unit":"metre","id":{"authority":"EPSG","code":8807}}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"X","direction":"east","unit":"metre"},{"name":"Northing","abbreviation":"Y","direction":"north","unit":"metre"}]},"scope":"Engineering survey, topographic mapping.","area":"France mainland onshore between 50.5 grads and 53.5 grads North (45°27'N to 48°09'N). Also used over all onshore mainland France.","bbox":{"south_latitude":42.33,"west_longitude":-4.87,"north_latitude":51.14,"east_longitude":8.23},"id":{"authority":"EPSG","code":27572}}`},
	{"EPSG:4801 PROJ", `+proj=longlat +ellps=bessel +pm=bern +towgs84=674.374,15.056,405.346,0,0,0,0 +no_defs +type=crs`},
	{"EPSG:4801 WKT1:GDAL", `GEOGCS["CH1903 (Bern)",DATUM["CH1903_Bern",SPHEROID["Bessel 1841",6377397.155,299.1528128,AUTHORITY["EPSG","7004"]],AUTHORITY["EPSG","6801"]],PRIMEM["Bern",7.43958333333333,AUTHORITY["EPSG","8907"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","4801"]]`},
	{"EPSG:4801 WKT1:ESRI", `GEOGCS["GCS_Bern_1898_Bern",DATUM["CH1903_(Bern)",SPHEROID["Bessel_1841",6377397.155,299.1528128]],PRIMEM["Bern",7.43958333333333],UNIT["Degree",0.0174532925199433]]`},
	{"EPSG:4801 WKT2:2019", `GEOGCRS["CH1903 (Bern)",DATUM["CH1903 (Bern)",ELLIPSOID["Bessel 1841",6377397.155,299.1528128,LENGTHUNIT["metre",1]]],PRIMEM["Bern",7.43958333333333,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,2],AXIS["geodetic latitude (Lat)",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["geodetic longitude (Lon)",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",4801]]`},
	{"EPSG:4801 PROJJSON", `{"$schema":"https://proj.org/schemas/v0.7/projjson.schema.json","type":"GeographicCRS","name":"CH1903 (Bern)","datum":{"type":"GeodeticReferenceFrame","name":"CH1903 (Bern)","ellipsoid":{"name":"Bessel 1841","semi_major_axis":6377397.155,"inverse_flattening":299.1528128},"prime_meridian":{"name":"Bern","longitude":7.43958333333333}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]},"scope":"Geodesy.","area":"Liechtenstein; Switzerland.","bbox":{"south_latitude":45.81,"west_longitude":5.95,"north_latitude":47.81,"east_longitude":10.5},"id":{"authority":"EPSG","code":4801}}`},
}

// A CRS on another prime meridian is refused in every form, as
// ParseProjString refuses +pm: TransformCoords does not apply the
// meridian, so the CRS would put Paris (2.3522, 48.8566), given from
// Greenwich, at (772682.08, 2431272.18) in EPSG:27572, 171.6 km from
// PROJ's (601099.22, 2428688.18).
func TestPrimeMeridianRefused(t *testing.T) {
	wgs84, err := geo.CRSFromCode("EPSG:4326")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range primeMeridianCases {
		c, err := geo.ParseCRS(tc.def)
		if errors.Is(err, geo.ErrUnsupported) && strings.Contains(err.Error(), "prime meridian") {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v, want ErrUnsupported for the prime meridian", tc.name, err)
			continue
		}
		x, y, terr := geo.TransformCoords(wgs84, c, 2.3522, 48.8566)
		t.Errorf("%s: read without an error; TransformCoords(EPSG:4326 -> it, 2.3522, 48.8566) = (%.2f, %.2f, %v)", tc.name, x, y, terr)
	}
}

// Greenwich, in any unit, is still read, and a PRIMEM without a longitude
// is invalid, as PROJ finds it ("not enough children in PRIMEM node").
func TestPrimeMeridianGreenwich(t *testing.T) {
	for _, def := range []string{
		`GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`,
		`GEOGCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["grad",0.0157079632679489]],CS[ellipsoidal,2],AXIS["lat",north],AXIS["lon",east],ANGLEUNIT["degree",0.0174532925199433]]`,
		`{"type":"GeographicCRS","name":"WGS 84","datum":{"type":"GeodeticReferenceFrame","name":"World Geodetic System 1984","ellipsoid":{"name":"WGS 84","semi_major_axis":6378137,"inverse_flattening":298.257223563},"prime_meridian":{"name":"Greenwich","longitude":0}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]}}`,
		`{"type":"GeographicCRS","name":"WGS 84","datum":{"type":"GeodeticReferenceFrame","name":"World Geodetic System 1984","ellipsoid":{"name":"WGS 84","semi_major_axis":6378137,"inverse_flattening":298.257223563},"prime_meridian":{"name":"Greenwich","longitude":{"value":0,"unit":"degree"}}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]}}`,
	} {
		c, err := geo.ParseCRS(def)
		if err != nil {
			t.Errorf("%.40s: %v", def, err)
			continue
		}
		if x, y, err := c.Forward(2.3522, 48.8566); err != nil || math.Abs(x-2.3522) > 0 || math.Abs(y-48.8566) > 0 {
			t.Errorf("%.40s: Forward(2.3522, 48.8566) = (%v, %v, %v)", def, x, y, err)
		}
	}
	def := `GEOGCS["x",DATUM["d",SPHEROID["s",6378137,298.257223563]],PRIMEM["Greenwich"],UNIT["degree",0.0174532925199433]]`
	if c, err := geo.ParseCRS(def); err == nil {
		t.Errorf("PRIMEM without a longitude: read as %s", c)
	}
}
