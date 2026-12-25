package geodesy_test

import (
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// Datum names as PROJ 9.7.1 gives them: for each definition d below,
//
//	projinfo -o PROJJSON -q "$d"
//
// and the name of the datum or datum_ensemble of its (horizontal and
// vertical) CRS. pyproj 3.8.0 (PROJ 9.8.1) gives the same names, as
// CRS(d).datum.name.
var datumCases = []struct {
	def, datum, vertical string
}{
	{"EPSG:4326", "World Geodetic System 1984 ensemble", ""},
	{"OGC:CRS84", "World Geodetic System 1984 ensemble", ""},
	{"EPSG:32633", "World Geodetic System 1984 ensemble", ""},
	{"EPSG:25832", "European Terrestrial Reference System 1989 ensemble", ""},
	{"EPSG:26910", "North American Datum 1983", ""},
	{"EPSG:6350", "NAD83 (National Spatial Reference System 2011)", ""},
	{"EPSG:3857", "World Geodetic System 1984 ensemble", ""},
	{"+proj=longlat +datum=WGS84 +type=crs", "World Geodetic System 1984", ""},
	{"+proj=utm +zone=10 +datum=NAD83 +type=crs", "North American Datum 1983", ""},
	{"+proj=longlat +datum=OSGB36 +type=crs", "OSGB 1936", ""},
	// PROJ calls it "Unknown based on GRS 1980 ellipsoid".
	{"+proj=utm +zone=10 +ellps=GRS80 +type=crs", "", ""},

	// WKT1 (GDAL), EPSG:6339+5703.
	{`COMPD_CS["NAD83(2011) / UTM zone 10N + NAVD88 height",PROJCS["NAD83(2011) / UTM zone 10N",GEOGCS["NAD83(2011)",DATUM["NAD83_National_Spatial_Reference_System_2011",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","1116"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","6318"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",-123],PARAMETER["scale_factor",0.9996],PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","6339"]],VERT_CS["NAVD88 height",VERT_DATUM["North American Vertical Datum 1988",2005,AUTHORITY["EPSG","5103"]],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Gravity-related height",UP],AUTHORITY["EPSG","5703"]]]`,
		"NAD83 (National Spatial Reference System 2011)", "North American Vertical Datum 1988"},
	// WKT1 (ESRI), EPSG:6339+5703: ESRI writes the horizontal and
	// vertical CRSs one after the other.
	{`PROJCS["NAD_1983_2011_UTM_Zone_10N",GEOGCS["GCS_NAD_1983_2011",DATUM["D_NAD_1983_2011",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["False_Easting",500000.0],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",-123.0],PARAMETER["Scale_Factor",0.9996],PARAMETER["Latitude_Of_Origin",0.0],UNIT["Meter",1.0]],VERTCS["NAVD_1988",VDATUM["North_American_Vertical_Datum_1988"],PARAMETER["Vertical_Shift",0.0],PARAMETER["Direction",1.0],UNIT["Meter",1.0]]`,
		"NAD83 (National Spatial Reference System 2011)", "North American Vertical Datum 1988"},
	// WKT2 2019, EPSG:6349 (without its usage).
	{`COMPOUNDCRS["NAD83(2011) + NAVD88 height",GEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ANCHOREPOCH[2010]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,2],AXIS["geodetic latitude (Lat)",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["geodetic longitude (Lon)",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]]],VERTCRS["NAVD88 height",VDATUM["North American Vertical Datum 1988"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["metre",1]]],ID["EPSG",6349]]`,
		"NAD83 (National Spatial Reference System 2011)", "North American Vertical Datum 1988"},
	// PROJJSON, EPSG:32610+3855 (with two of the ensemble's members).
	{`{"type":"CompoundCRS","name":"WGS 84 / UTM zone 10N + EGM2008 height","components":[{"type":"ProjectedCRS","name":"WGS 84 / UTM zone 10N","base_crs":{"type":"GeographicCRS","name":"WGS 84","datum_ensemble":{"name":"World Geodetic System 1984 ensemble","members":[{"name":"World Geodetic System 1984 (Transit)","id":{"authority":"EPSG","code":1166}},{"name":"World Geodetic System 1984 (G2296)","id":{"authority":"EPSG","code":1383}}],"ellipsoid":{"name":"WGS 84","semi_major_axis":6378137,"inverse_flattening":298.257223563},"accuracy":"2.0","id":{"authority":"EPSG","code":6326}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]},"id":{"authority":"EPSG","code":4326}},"conversion":{"name":"UTM zone 10N","method":{"name":"Transverse Mercator","id":{"authority":"EPSG","code":9807}},"parameters":[{"name":"Latitude of natural origin","value":0,"unit":"degree","id":{"authority":"EPSG","code":8801}},{"name":"Longitude of natural origin","value":-123,"unit":"degree","id":{"authority":"EPSG","code":8802}},{"name":"Scale factor at natural origin","value":0.9996,"unit":"unity","id":{"authority":"EPSG","code":8805}},{"name":"False easting","value":500000,"unit":"metre","id":{"authority":"EPSG","code":8806}},{"name":"False northing","value":0,"unit":"metre","id":{"authority":"EPSG","code":8807}}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":"metre"},{"name":"Northing","abbreviation":"N","direction":"north","unit":"metre"}]},"id":{"authority":"EPSG","code":32610}},{"type":"VerticalCRS","name":"EGM2008 height","datum":{"type":"VerticalReferenceFrame","name":"EGM2008 geoid"},"coordinate_system":{"subtype":"vertical","axis":[{"name":"Gravity-related height","abbreviation":"H","direction":"up","unit":"metre"}]},"id":{"authority":"EPSG","code":3855}}]}`,
		"World Geodetic System 1984 ensemble", "EGM2008 geoid"},
	// WKT2 2019, EPSG:27700+5701 with its vertical CRS bound to a geoid
	// model: projinfo's --boundcrs-to-wgs84 (without its usages).
	{`COMPOUNDCRS["OSGB36 / British National Grid + ODN height",PROJCRS["OSGB36 / British National Grid",BASEGEOGCRS["OSGB36",DATUM["Ordnance Survey of Great Britain 1936",ELLIPSOID["Airy 1830",6377563.396,299.3249646,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",4277]],CONVERSION["British National Grid",METHOD["Transverse Mercator",ID["EPSG",9807]],PARAMETER["Latitude of natural origin",49,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",-2,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.9996012717,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",400000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",-100000,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["(E)",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["(N)",north,ORDER[2],LENGTHUNIT["metre",1]],ID["EPSG",27700]],BOUNDCRS[SOURCECRS[VERTCRS["ODN height",VDATUM["Ordnance Datum Newlyn"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["metre",1]],ID["EPSG",5701]]],TARGETCRS[GEOGCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,3],AXIS["latitude",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["longitude",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],AXIS["ellipsoidal height",up,ORDER[3],LENGTHUNIT["metre",1]],ID["EPSG",4979]]],ABRIDGEDTRANSFORMATION["ETRS89 to ODN height (2)",METHOD["Geographic3D to GravityRelatedHeight (OSGM-GB)",ID["EPSG",9663]],PARAMETERFILE["Geoid (height correction) model file","uk_os_OSGM15_GB.tif"],ID["DERIVED_FROM(EPSG)",7711],REMARK["OSGM15 supersedes OSGM02 geoid model. Replaces ETRS89 to Newlyn height (1) (tfm code 10021). For reversible alternative to this transformation see ETRS89 to ETRS89 + ODN height (2) (code 9587)."]]]]`,
		"Ordnance Survey of Great Britain 1936", "Ordnance Datum Newlyn"},
	// WKT2 2015 and ESRI, EPSG:4326: no ensemble.
	{`GEODCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,2],AXIS["geodetic latitude (Lat)",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["geodetic longitude (Lon)",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",4326]]`,
		"World Geodetic System 1984", ""},
	{`GEOGCS["GCS_WGS_1984",DATUM["D_WGS_1984",SPHEROID["WGS_1984",6378137.0,298.257223563]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]]`,
		"World Geodetic System 1984", ""},
	// WKT1 (GDAL), EPSG:10606, and ESRI, EPSG:9990.
	{`GEOGCS["WGS 84 (G2296)",DATUM["World_Geodetic_System_1984_G2296",SPHEROID["WGS 84",6378137,298.257223563,AUTHORITY["EPSG","7030"]],AUTHORITY["EPSG","1383"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","10606"]]`,
		"World Geodetic System 1984 (G2296)", ""},
	{`GEOGCS["GCS_ITRF2020",DATUM["International_Terrestrial_Reference_Frame_2020",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]]`,
		"International Terrestrial Reference Frame 2020", ""},
	// Names PROJ looks up by equivalence, and names it keeps.
	{`GEOGCS["foo",DATUM["north_american_datum_1983",SPHEROID["GRS 1980",6378137,298.257222101]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`,
		"North American Datum 1983", ""},
	{`GEOGCS["foo",DATUM["My_Funny_Datum",SPHEROID["GRS 1980",6378137,298.257222101]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`,
		"My_Funny_Datum", ""},
	{`GEOGCS["foo",DATUM["NAD83",SPHEROID["GRS 1980",6378137,298.257222101]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]]`,
		"NAD83", ""},
	{`GEOGCRS["foo",DATUM["NAD83_National_Spatial_Reference_System_2011",ELLIPSOID["GRS 1980",6378137,298.257222101]],CS[ellipsoidal,2],AXIS["lat",north],AXIS["lon",east],ANGLEUNIT["degree",0.0174532925199433]]`,
		"NAD83 (National Spatial Reference System 2011)", ""},
	{`GEOGCRS["foo",TRF["ITRF2014",ELLIPSOID["GRS 1980",6378137,298.257222101]],CS[ellipsoidal,2],AXIS["lat",north],AXIS["lon",east],ANGLEUNIT["degree",0.0174532925199433]]`,
		"ITRF2014", ""},
}

func TestCRSDatum(t *testing.T) {
	for _, tc := range datumCases {
		c, err := geo.ParseCRS(tc.def)
		if err != nil {
			t.Errorf("%.60s: %v", tc.def, err)
			continue
		}
		if c.Datum != tc.datum || c.VerticalDatum != tc.vertical {
			t.Errorf("%.60s: datums %q and %q, want %q and %q", tc.def, c.Datum, c.VerticalDatum, tc.datum, tc.vertical)
		}
	}
}

// The unit of a compound CRS's heights. EPSG:6597+6360's are US survey
// feet, as PROJ 9.7.1 writes the CRS in WKT1 (GDAL's and ESRI's), WKT2 2019
// and PROJJSON (the last two without their usages):
//
//	projinfo -o WKT1_GDAL --single-line -q EPSG:6597+6360
//	projinfo -o WKT1_ESRI --single-line -q EPSG:6597+6360
//	projinfo -o WKT2_2019 --single-line -q EPSG:6597+6360
//	projinfo -o PROJJSON --single-line -q EPSG:6597+6360
//
// The last is PROJ's WKT2 2015 of a CRS with a geoid model, whose vertical
// CRS is in a BOUNDCRS:
//
//	projinfo -o WKT2:2015 --single-line -q "+proj=utm +zone=10 +datum=NAD83 +geoidgrids=us_noaa_g2018u0.tif +vunits=us-ft +type=crs"
//
// datumCases' compound CRSs have heights in metres, and its others none.
func TestCRSVerticalUnits(t *testing.T) {
	type unitCase struct {
		def  string
		unit float64
	}
	const ftUS = 0.304800609601219
	cases := []unitCase{
		{`COMPD_CS["NAD83(2011) / Washington North (ftUS) + NAVD88 height (ftUS)",PROJCS["NAD83(2011) / Washington North (ftUS)",GEOGCS["NAD83(2011)",DATUM["NAD83_National_Spatial_Reference_System_2011",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","1116"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","6318"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["latitude_of_origin",47],PARAMETER["central_meridian",-120.833333333333],PARAMETER["standard_parallel_1",48.7333333333333],PARAMETER["standard_parallel_2",47.5],PARAMETER["false_easting",1640416.667],PARAMETER["false_northing",0],UNIT["US survey foot",0.304800609601219,AUTHORITY["EPSG","9003"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","6597"]],VERT_CS["NAVD88 height (ftUS)",VERT_DATUM["North American Vertical Datum 1988",2005,AUTHORITY["EPSG","5103"]],UNIT["US survey foot",0.304800609601219,AUTHORITY["EPSG","9003"]],AXIS["Gravity-related height",UP],AUTHORITY["EPSG","6360"]]]`, ftUS},
		{`PROJCS["NAD_1983_2011_StatePlane_Washington_North_FIPS_4601_Ft_US",GEOGCS["GCS_NAD_1983_2011",DATUM["D_NAD_1983_2011",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Lambert_Conformal_Conic"],PARAMETER["False_Easting",1640416.667],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",-120.833333333333],PARAMETER["Standard_Parallel_1",48.7333333333333],PARAMETER["Standard_Parallel_2",47.5],PARAMETER["Latitude_Of_Origin",47.0],UNIT["US survey foot",0.304800609601219]],VERTCS["NAVD88_height_(ftUS)",VDATUM["North_American_Vertical_Datum_1988"],PARAMETER["Vertical_Shift",0.0],PARAMETER["Direction",1.0],UNIT["US survey foot",0.304800609601219]]`, ftUS},
		{`COMPOUNDCRS["NAD83(2011) / Washington North (ftUS) + NAVD88 height (ftUS)",PROJCRS["NAD83(2011) / Washington North (ftUS)",BASEGEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ANCHOREPOCH[2010]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",6318]],CONVERSION["SPCS83 Washington North zone (US survey foot)",METHOD["Lambert Conic Conformal (2SP)",ID["EPSG",9802]],PARAMETER["Latitude of false origin",47,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8821]],PARAMETER["Longitude of false origin",-120.833333333333,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8822]],PARAMETER["Latitude of 1st standard parallel",48.7333333333333,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8823]],PARAMETER["Latitude of 2nd standard parallel",47.5,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8824]],PARAMETER["Easting at false origin",1640416.667,LENGTHUNIT["US survey foot",0.304800609601219],ID["EPSG",8826]],PARAMETER["Northing at false origin",0,LENGTHUNIT["US survey foot",0.304800609601219],ID["EPSG",8827]]],CS[Cartesian,2],AXIS["easting (X)",east,ORDER[1],LENGTHUNIT["US survey foot",0.304800609601219]],AXIS["northing (Y)",north,ORDER[2],LENGTHUNIT["US survey foot",0.304800609601219]],ID["EPSG",6597]],VERTCRS["NAVD88 height (ftUS)",VDATUM["North American Vertical Datum 1988"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["US survey foot",0.304800609601219]],ID["EPSG",6360]]]`, ftUS},
		{`{"type":"CompoundCRS","name":"NAD83(2011) / Washington North (ftUS) + NAVD88 height (ftUS)","components":[{"type":"ProjectedCRS","name":"NAD83(2011) / Washington North (ftUS)","base_crs":{"type":"GeographicCRS","name":"NAD83(2011)","datum":{"type":"GeodeticReferenceFrame","name":"NAD83 (National Spatial Reference System 2011)","anchor_epoch":2010,"ellipsoid":{"name":"GRS 1980","semi_major_axis":6378137,"inverse_flattening":298.257222101}},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":"degree"},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]},"id":{"authority":"EPSG","code":6318}},"conversion":{"name":"SPCS83 Washington North zone (US survey foot)","method":{"name":"Lambert Conic Conformal (2SP)","id":{"authority":"EPSG","code":9802}},"parameters":[{"name":"Latitude of false origin","value":47,"unit":"degree","id":{"authority":"EPSG","code":8821}},{"name":"Longitude of false origin","value":-120.833333333333,"unit":"degree","id":{"authority":"EPSG","code":8822}},{"name":"Latitude of 1st standard parallel","value":48.7333333333333,"unit":"degree","id":{"authority":"EPSG","code":8823}},{"name":"Latitude of 2nd standard parallel","value":47.5,"unit":"degree","id":{"authority":"EPSG","code":8824}},{"name":"Easting at false origin","value":1640416.667,"unit":{"type":"LinearUnit","name":"US survey foot","conversion_factor":0.304800609601219},"id":{"authority":"EPSG","code":8826}},{"name":"Northing at false origin","value":0,"unit":{"type":"LinearUnit","name":"US survey foot","conversion_factor":0.304800609601219},"id":{"authority":"EPSG","code":8827}}]},"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"X","direction":"east","unit":{"type":"LinearUnit","name":"US survey foot","conversion_factor":0.304800609601219}},{"name":"Northing","abbreviation":"Y","direction":"north","unit":{"type":"LinearUnit","name":"US survey foot","conversion_factor":0.304800609601219}}]},"id":{"authority":"EPSG","code":6597}},{"type":"VerticalCRS","name":"NAVD88 height (ftUS)","datum":{"type":"VerticalReferenceFrame","name":"North American Vertical Datum 1988"},"coordinate_system":{"subtype":"vertical","axis":[{"name":"Gravity-related height","abbreviation":"H","direction":"up","unit":{"type":"LinearUnit","name":"US survey foot","conversion_factor":0.304800609601219}}]},"id":{"authority":"EPSG","code":6360}}]}`, ftUS},
		{`COMPOUNDCRS["unknown",PROJCRS["unknown",BASEGEODCRS["unknown",DATUM["North American Datum 1983",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ID["EPSG",6269]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8901]]],CONVERSION["UTM zone 10N",METHOD["Transverse Mercator",ID["EPSG",9807]],PARAMETER["Latitude of natural origin",0,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",-123,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.9996,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",500000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",0,LENGTHUNIT["metre",1],ID["EPSG",8807]],ID["EPSG",16010]],CS[Cartesian,2],AXIS["(E)",east,ORDER[1],LENGTHUNIT["metre",1,ID["EPSG",9001]]],AXIS["(N)",north,ORDER[2],LENGTHUNIT["metre",1,ID["EPSG",9001]]]],BOUNDCRS[SOURCECRS[VERTCRS["unknown",VDATUM["unknown using geoidgrids=us_noaa_g2018u0.tif"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["US survey foot",0.304800609601219,ID["EPSG",9003]]]]],TARGETCRS[GEODCRS["WGS 84",DATUM["World Geodetic System 1984",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,3],AXIS["latitude",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["longitude",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],AXIS["ellipsoidal height",up,ORDER[3],LENGTHUNIT["metre",1]],ID["EPSG",4979]]],ABRIDGEDTRANSFORMATION["unknown to WGS 84 ellipsoidal height",METHOD["GravityRelatedHeight to Geographic3D"],PARAMETERFILE["Geoid (height correction) model file","us_noaa_g2018u0.tif",ID["EPSG",8666]]]]]`, ftUS},
	}
	for _, tc := range datumCases {
		if tc.vertical != "" {
			cases = append(cases, unitCase{tc.def, 1})
		} else {
			cases = append(cases, unitCase{tc.def, 0})
		}
	}
	for _, tc := range cases {
		c, err := geo.ParseCRS(tc.def)
		if err != nil {
			t.Errorf("%.60s: %v", tc.def, err)
			continue
		}
		if u := c.VerticalUnits(); u != tc.unit {
			t.Errorf("%.60s: vertical unit %v, want %v", tc.def, u, tc.unit)
		}
	}
}
