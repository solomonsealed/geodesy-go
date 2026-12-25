package frame

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// kingCounty2021 is the WKT in every tile of USGS's WA_KingCounty_2021_B21.
const kingCounty2021 = `COMPD_CS["NAD83(2011) / Washington North (ftUS) + NAVD88 height (ftUS) - Geoid18 (ftUS)",PROJCS["NAD83(2011) / Washington North (ftUS)",GEOGCS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","1116"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","6318"]],PROJECTION["Lambert_Conformal_Conic_2SP"],PARAMETER["standard_parallel_1",48.73333333333333],PARAMETER["standard_parallel_2",47.5],PARAMETER["latitude_of_origin",47],PARAMETER["central_meridian",-120.8333333333333],PARAMETER["false_easting",1640416.667],PARAMETER["false_northing",0],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AXIS["X",EAST],AXIS["Y",NORTH],AUTHORITY["EPSG","6597"]],VERT_CS["NAVD88 height (ftUS) - Geoid18 (ftUS)",VERT_DATUM["North American Vertical Datum 1988",2005,AUTHORITY["EPSG","5103"]],UNIT["US survey foot",0.3048006096012192,AUTHORITY["EPSG","9003"]],AXIS["Up",UP],AUTHORITY["EPSG","6360"]]]`

// A row of testdata/proj.json: one point through PROJ 9.5.1's cs2cs, step by
// step, with its network grids.
type projRow struct {
	EFt        float64 `json:"e_ftus"`
	NFt        float64 `json:"n_ftus"`
	ZFt        float64 `json:"z_ftus"`
	NADLat     float64 `json:"nad83_lat"`
	NADLon     float64 `json:"nad83_lon"`
	NAVD88     float64 `json:"navd88_m"`
	NADh       float64 `json:"nad83_h"`
	HelmertLat float64 `json:"helmert_lat"`
	HelmertLon float64 `json:"helmert_lon"`
	Helmerth   float64 `json:"helmert_h"`
	ITRFLat    float64 `json:"itrf_lat"`
	ITRFLon    float64 `json:"itrf_lon"`
	ITRFh      float64 `json:"itrf_h"`
	EGM2008    float64 `json:"egm2008_m"`
	UTMX       float64 `json:"utm10_x"`
	UTMY       float64 `json:"utm10_y"`
}

func loadPROJ(t testing.TB) []projRow {
	t.Helper()
	raw, err := os.ReadFile("testdata/proj.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []projRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// Degrees of latitude are 111 km: 1e-9 degrees is 0.1 mm.
const degTol = 1e-9

// The datums frames name, as geodesy names them.
const (
	g2296    = "World Geodetic System 1984 (G2296)"
	itrf2020 = "International Terrestrial Reference Frame 2020"
)

// utm10 returns WGS 84 / UTM zone 10N in WGS 84 (G2296): the world grid's
// zone 10, as geographyart-go's world grid targets it.
func utm10(t testing.TB) *geodesy.CRS {
	t.Helper()
	c, err := geodesy.CRSFromCode("EPSG:32610")
	if err != nil {
		t.Fatal(err)
	}
	c.Datum = g2296
	return c
}

// seattleGrids reads the windows of GEOID18 and EGM2008 around Seattle in
// ../testdata, node for node as PROJ's grids have them.
func seattleGrids(t testing.TB) geodesy.GridMap {
	t.Helper()
	m := geodesy.GridMap{}
	for name, file := range map[string]string{
		GridGEOID18: "../testdata/us_noaa_g2018u0_seattle.gtx",
		GridEGM2008: "../testdata/us_nga_egm08_25_seattle.gtx",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		g, err := geodesy.ReadGTX(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		m[name] = g
	}
	return m
}

func TestInspectKingCounty(t *testing.T) {
	s, err := Inspect(kingCounty2021, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Datum != NAD83_2011 || s.Vertical != NAVD88 || math.Abs(s.ZToMetre-0.3048006096012192) > 1e-15 {
		t.Fatalf("got %+v", s)
	}
	if len(s.Assumed) != 0 {
		t.Fatalf("assumed %v, want nothing", s.Assumed)
	}
}

// ESRI writes a compound CRS as its horizontal CRS, a comma and its VERTCS,
// and spells datums its own way. PROJ 9.7.1 reads these as EPSG:6339+5703
// and EPSG:6597+6360, and writes them so:
//
//	projinfo -o WKT1_ESRI --single-line -q EPSG:6339+5703
//	projinfo -o WKT1_ESRI --single-line -q EPSG:6597+6360
func TestInspectESRI(t *testing.T) {
	const washingtonNorthESRI = `PROJCS["NAD_1983_2011_StatePlane_Washington_North_FIPS_4601_Ft_US",GEOGCS["GCS_NAD_1983_2011",DATUM["D_NAD_1983_2011",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Lambert_Conformal_Conic"],PARAMETER["False_Easting",1640416.667],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",-120.833333333333],PARAMETER["Standard_Parallel_1",48.7333333333333],PARAMETER["Standard_Parallel_2",47.5],PARAMETER["Latitude_Of_Origin",47.0],UNIT["US survey foot",0.304800609601219]],VERTCS["NAVD88_height_(ftUS)",VDATUM["North_American_Vertical_Datum_1988"],PARAMETER["Vertical_Shift",0.0],PARAMETER["Direction",1.0],UNIT["US survey foot",0.304800609601219]]`
	for _, c := range []struct {
		wkt      string
		zToMetre float64
	}{
		{survey6339ESRI, 1},
		{washingtonNorthESRI, 0.304800609601219},
	} {
		for _, o := range []*Overrides{nil, {Datum: NAD83_2011}, {Vertical: NAVD88}} {
			s, err := Inspect(c.wkt, o)
			if err != nil {
				t.Errorf("%.40s with %+v: %v", c.wkt, o, err)
				continue
			}
			if s.Datum != NAD83_2011 || s.Vertical != NAVD88 || s.ZToMetre != c.zToMetre || len(s.Assumed) != 0 {
				t.Errorf("%.40s with %+v: got %+v, want NAD83(2011), NAVD88 and %v m, assuming nothing", c.wkt, o, s, c.zToMetre)
			}
		}
	}
}

// PROJ writes a CRS with a geoid model in WKT2 with its vertical CRS in a
// BOUNDCRS. This is EPSG:6339+6360, heights in US survey feet on a CRS in
// metres, with GEOID18 added to its WKT1 as GDAL names a geoid grid there.
// PROJ 9.7.1 writes it so (without the usage):
//
//	projinfo -o WKT2:2019 --single-line -q "$(projinfo -o WKT1_GDAL --single-line -q EPSG:6339+6360 |
//		sed 's/1988",2005,/&EXTENSION["PROJ4_GRIDS","us_noaa_g2018u0.tif"],/')"
func TestInspectBoundVertical(t *testing.T) {
	const bound = `COMPOUNDCRS["NAD83(2011) / UTM zone 10N + NAVD88 height (ftUS)",PROJCRS["NAD83(2011) / UTM zone 10N",BASEGEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],ID["EPSG",6318]],CONVERSION["UTM zone 10N",METHOD["Transverse Mercator",ID["EPSG",9807]],PARAMETER["Latitude of natural origin",0,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8801]],PARAMETER["Longitude of natural origin",-123,ANGLEUNIT["degree",0.0174532925199433],ID["EPSG",8802]],PARAMETER["Scale factor at natural origin",0.9996,SCALEUNIT["unity",1],ID["EPSG",8805]],PARAMETER["False easting",500000,LENGTHUNIT["metre",1],ID["EPSG",8806]],PARAMETER["False northing",0,LENGTHUNIT["metre",1],ID["EPSG",8807]]],CS[Cartesian,2],AXIS["easting",east,ORDER[1],LENGTHUNIT["metre",1]],AXIS["northing",north,ORDER[2],LENGTHUNIT["metre",1]],ID["EPSG",6339]],BOUNDCRS[SOURCECRS[VERTCRS["NAVD88 height (ftUS)",VDATUM["North American Vertical Datum 1988"],CS[vertical,1],AXIS["gravity-related height",up,LENGTHUNIT["US survey foot",0.304800609601219]],ID["EPSG",6360]]],TARGETCRS[GEOGCRS["NAD83(2011)",DATUM["NAD83 (National Spatial Reference System 2011)",ELLIPSOID["GRS 1980",6378137,298.257222101,LENGTHUNIT["metre",1]],ANCHOREPOCH[2010]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,3],AXIS["geodetic latitude (Lat)",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["geodetic longitude (Lon)",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],AXIS["ellipsoidal height (h)",up,ORDER[3],LENGTHUNIT["metre",1]],ID["EPSG",6319]]],ABRIDGEDTRANSFORMATION["NAVD88 height to NAD83(2011) ellipsoidal height",METHOD["GravityRelatedHeight to Geographic3D"],PARAMETERFILE["Geoid (height correction) model file","us_noaa_g2018u0.tif",ID["EPSG",8666]]]]]`
	for _, o := range []*Overrides{nil, {Datum: NAD83_2011}, {Vertical: NAVD88}} {
		s, err := Inspect(bound, o)
		if err != nil {
			t.Errorf("with %+v: %v", o, err)
			continue
		}
		if s.Datum != NAD83_2011 || s.Vertical != NAVD88 || s.ZToMetre != 0.304800609601219 || len(s.Assumed) != 0 {
			t.Errorf("with %+v: got %+v, want NAD83(2011), NAVD88 and US survey feet, assuming nothing", o, s)
		}
	}
}

// The datums Inspect once placed by their EPSG codes, by the names PROJ
// 9.7.1 gives them, which geodesy.ParseWKT reads WKT's spellings of as:
//
//	projinfo -k datum -o PROJJSON -q EPSG:$code
func TestDatumNames(t *testing.T) {
	for _, c := range []struct {
		code  int
		name  string
		datum Datum
	}{
		{1116, "NAD83 (National Spatial Reference System 2011)", NAD83_2011},
		{6269, "North American Datum 1983", NAD83_2011},
		{6152, "NAD83 (High Accuracy Reference Network)", NAD83_2011},
		{6759, "NAD83 (National Spatial Reference System 2007)", NAD83_2011},
		{1133, "NAD83 (Continuously Operating Reference Station 1996)", NAD83_2011},
		{6140, "NAD83 Canadian Spatial Reference System", NAD83_CSRS},
		{1197, "North American Datum of 1983 (CSRS) version 6", NAD83_CSRS},
		{1198, "North American Datum of 1983 (CSRS) version 7", NAD83_CSRS},
		{6326, "World Geodetic System 1984", WGS84},
		{1309, "World Geodetic System 1984 (G2139)", WGS84},
	} {
		if d, ok := datumOf(c.name); d != c.datum || !ok {
			t.Errorf("EPSG:%d %q: %q, %v, want %q", c.code, c.name, d, ok, c.datum)
		}
	}
	for _, c := range []struct {
		code     int
		name     string
		vertical Vertical
	}{
		{5103, "North American Vertical Datum 1988", NAVD88},
		{1027, "EGM2008 geoid", EGM2008},
		{5171, "EGM96 geoid", EGM96},
	} {
		if v, ok := verticalOf(c.name); v != c.vertical || !ok {
			t.Errorf("EPSG:%d %q: %q, %v, want %q", c.code, c.name, v, ok, c.vertical)
		}
	}
}

// utm10WGS84 is WGS 84 / UTM zone 10N, without a vertical CRS.
const utm10WGS84 = `PROJCS["WGS 84 / UTM zone 10N",GEOGCS["WGS 84",DATUM["WGS_1984",SPHEROID["WGS 84",6378137,298.257223563]],PRIMEM["Greenwich",0],UNIT["degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",-123],PARAMETER["scale_factor",0.9996],PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",1],AUTHORITY["EPSG","32610"]]`

// LAS stores its WKT null-terminated: Inspect reads it as it reads the WKT
// without the NULs.
func TestInspectNullTerminated(t *testing.T) {
	for _, c := range []struct {
		wkt string
		o   *Overrides
	}{
		{utm10WGS84, &Overrides{Vertical: Ellipsoidal}},
		{kingCounty2021, nil},
		{survey6339ESRI, nil},
	} {
		want, err := Inspect(c.wkt, c.o)
		if err != nil {
			t.Fatalf("%.40s without NULs: %v", c.wkt, err)
		}
		for _, nuls := range []string{"\x00", "\x00\x00\x00"} {
			got, err := Inspect(c.wkt+nuls, c.o)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%.40s and %d NULs: %+v, %v, want %+v", c.wkt, len(nuls), got, err, want)
			}
		}
	}
}

func TestInspectRefusesUnnamedVertical(t *testing.T) {
	if _, err := Inspect(utm10WGS84, nil); err == nil {
		t.Fatal("a CRS without a vertical datum was accepted")
	}
	s, err := Inspect(utm10WGS84, &Overrides{Vertical: EGM2008})
	if err != nil {
		t.Fatal(err)
	}
	if s.Datum != WGS84 || s.ZToMetre != 1 {
		t.Fatalf("got %+v", s)
	}
}

func TestProjectionMatchesPROJ(t *testing.T) {
	s, err := Inspect(kingCounty2021, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range loadPROJ(t) {
		lon, lat, err := s.CRS.Inverse(r.EFt, r.NFt)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(lon-r.NADLon) > degTol || math.Abs(lat-r.NADLat) > degTol {
			t.Errorf("(%v, %v): got %.10f %.10f, PROJ %.10f %.10f", r.EFt, r.NFt, lon, lat, r.NADLon, r.NADLat)
		}
	}
}

// The datum shift from NAD83(2011) to ITRF2020 (EPSG:9989, on GRS 1980) at
// 2020.0, as PROJ 9.5.1 shifts proj.json's points.
func TestHelmertMatchesPROJ(t *testing.T) {
	from, err := geodesy.ParseProjString("+proj=longlat +ellps=GRS80")
	if err != nil {
		t.Fatal(err)
	}
	from.Datum = nad83
	to := from.Geographic()
	to.Datum = itrf2020
	tr, err := geodesy.NewTransformer(from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range loadPROJ(t) {
		lon, lat, h, err := tr.Transform(r.NADLon, r.NADLat, r.NADh, 2020.0)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(lon-r.HelmertLon) > degTol || math.Abs(lat-r.HelmertLat) > degTol || math.Abs(h-r.Helmerth) > 1e-4 {
			t.Errorf("got %.10f %.10f %.5f, PROJ %.10f %.10f %.5f", lon, lat, h, r.HelmertLon, r.HelmertLat, r.Helmerth)
		}
	}
}

// zeroGrids returns EGM2008 and GEOID18 grids of zeros over Washington, so
// Point runs without PROJ's: 70 × 40 nodes 0.1° apart.
func zeroGrids() geodesy.GridMap {
	m := geodesy.GridMap{}
	for _, name := range []string{GridEGM2008, GridGEOID18} {
		g, err := geodesy.NewVerticalGrid(-124.95, 49.95, 0.1, -0.1, 70, 40, make([]float32, 70*40))
		if err != nil {
			panic(err)
		}
		m[name] = g
	}
	return m
}

// BenchmarkPoint moves King County's points into zone 10, as sorting its
// survey does: feet, NAD83(2011) and NAVD88 to metres, WGS 84 (G2296) and
// EGM2008, with geoid grids of zeros.
func BenchmarkPoint(b *testing.B) {
	s, err := Inspect(kingCounty2021, nil)
	if err != nil {
		b.Fatal(err)
	}
	box := Box{West: -124, South: 46, East: -120, North: 49}
	tr, err := NewTransformer(context.Background(), s, Target{CRS: utm10(b), Vertical: EGM2008, Epoch: 2020}, box, zeroGrids())
	if err != nil {
		b.Fatal(err)
	}
	rows := loadPROJ(b)
	for i := 0; b.Loop(); i++ {
		r := rows[i%len(rows)]
		if _, _, _, err := tr.Point(r.EFt, r.NFt, r.ZFt); err != nil {
			b.Fatal(err)
		}
	}
}

// TestTransformerMatchesPROJ runs the whole chain from King County's survey
// into zone 10 with the windows of the geoid grids in ../testdata, and
// compares it with PROJ 9.5.1's steps in proj.json.
func TestTransformerMatchesPROJ(t *testing.T) {
	s, err := Inspect(kingCounty2021, nil)
	if err != nil {
		t.Fatal(err)
	}
	box := Box{West: -124, South: 46, East: -120, North: 49}
	tr, err := NewTransformer(context.Background(), s, Target{CRS: utm10(t), Vertical: EGM2008, Epoch: 2020}, box, seattleGrids(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range loadPROJ(t) {
		x, y, z, err := tr.Point(r.EFt, r.NFt, r.ZFt)
		if err != nil {
			t.Fatal(err)
		}
		// The grid's ellipsoid is WGS 84's, proj.json's ITRF2020 is GRS 1980's:
		// a tenth of a millimetre apart. Heights interpolate two grids.
		t.Logf("dx %.5f dy %.5f dz %.5f", x-r.UTMX, y-r.UTMY, z-r.EGM2008)
		if math.Abs(x-r.UTMX) > 2e-3 || math.Abs(y-r.UTMY) > 2e-3 || math.Abs(z-r.EGM2008) > 2e-3 {
			t.Errorf("(%v, %v, %v): got %.4f %.4f %.4f, PROJ %.4f %.4f %.4f", r.EFt, r.NFt, r.ZFt, x, y, z, r.UTMX, r.UTMY, r.EGM2008)
		}
	}
}
