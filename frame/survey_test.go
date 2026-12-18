package frame

import (
	"context"
	"errors"
	"math"
	"testing"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// The acceptance case: a survey in NAD83(2011) / UTM zone 10N with NAVD88
// heights (GEOID18), EPSG:6339+5703, to WGS 84 (G2296) with EGM2008 heights,
// EPSG:10606+3855, at a stated coordinate epoch, near Seattle. The CRSs are
// as PROJ 9.7.1 writes them:
//
//	projinfo -o WKT1_GDAL --single-line -q EPSG:6339+5703
//	projinfo -o WKT2_2019 --single-line -q EPSG:10606+3855
const (
	survey6339   = `COMPD_CS["NAD83(2011) / UTM zone 10N + NAVD88 height",PROJCS["NAD83(2011) / UTM zone 10N",GEOGCS["NAD83(2011)",DATUM["NAD83_National_Spatial_Reference_System_2011",SPHEROID["GRS 1980",6378137,298.257222101,AUTHORITY["EPSG","7019"]],AUTHORITY["EPSG","1116"]],PRIMEM["Greenwich",0,AUTHORITY["EPSG","8901"]],UNIT["degree",0.0174532925199433,AUTHORITY["EPSG","9122"]],AUTHORITY["EPSG","6318"]],PROJECTION["Transverse_Mercator"],PARAMETER["latitude_of_origin",0],PARAMETER["central_meridian",-123],PARAMETER["scale_factor",0.9996],PARAMETER["false_easting",500000],PARAMETER["false_northing",0],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Easting",EAST],AXIS["Northing",NORTH],AUTHORITY["EPSG","6339"]],VERT_CS["NAVD88 height",VERT_DATUM["North American Vertical Datum 1988",2005,AUTHORITY["EPSG","5103"]],UNIT["metre",1,AUTHORITY["EPSG","9001"]],AXIS["Gravity-related height",UP],AUTHORITY["EPSG","5703"]]]`
	g2296EGM2008 = `COMPOUNDCRS["WGS 84 (G2296) + EGM2008 height",GEOGCRS["WGS 84 (G2296)",DYNAMIC[FRAMEEPOCH[2024]],DATUM["World Geodetic System 1984 (G2296)",ELLIPSOID["WGS 84",6378137,298.257223563,LENGTHUNIT["metre",1]]],PRIMEM["Greenwich",0,ANGLEUNIT["degree",0.0174532925199433]],CS[ellipsoidal,2],AXIS["geodetic latitude (Lat)",north,ORDER[1],ANGLEUNIT["degree",0.0174532925199433]],AXIS["geodetic longitude (Lon)",east,ORDER[2],ANGLEUNIT["degree",0.0174532925199433]],USAGE[SCOPE["Geodesy. Navigation and positioning using GPS satellite system."],AREA["World."],BBOX[-90,-180,90,180]],ID["EPSG",10606]],VERTCRS["EGM2008 height",VDATUM["EGM2008 geoid"],CS[vertical,1],AXIS["gravity-related height (H)",up,LENGTHUNIT["metre",1]],USAGE[SCOPE["Geodesy."],AREA["World."],BBOX[-90,-180,90,180]],ID["EPSG",3855]]]`
)

// survey6339ESRI is the survey's CRS as ESRI writes it: its horizontal CRS,
// a comma and its VERTCS.
//
//	projinfo -o WKT1_ESRI --single-line -q EPSG:6339+5703
//
// PROJ 9.7.1 moves surveyCases from it to the same answers, to the last of
// 12 decimals:
//
//	echo "$e $n $h $epoch" | PROJ_NETWORK=ON cs2cs -d 12 "$(projinfo -o WKT1_ESRI --single-line -q EPSG:6339+5703)" EPSG:10606+3855
const survey6339ESRI = `PROJCS["NAD_1983_2011_UTM_Zone_10N",GEOGCS["GCS_NAD_1983_2011",DATUM["D_NAD_1983_2011",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["False_Easting",500000.0],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",-123.0],PARAMETER["Scale_Factor",0.9996],PARAMETER["Latitude_Of_Origin",0.0],UNIT["Meter",1.0]],VERTCS["NAVD_1988",VDATUM["North_American_Vertical_Datum_1988"],PARAMETER["Vertical_Shift",0.0],PARAMETER["Direction",1.0],UNIT["Meter",1.0]]`

// surveyCases are points PROJ 9.7.1 (December 1st, 2025) moves, with the
// grids of the PROJ CDN, through the operation it chooses:
//
//	echo "$e $n $h $epoch" | PROJ_NETWORK=ON cs2cs -d 12 EPSG:6339+5703 EPSG:10606+3855
//
// which is, by projinfo -s EPSG:6339+5703 -t EPSG:10606+3855 -o PROJ:
//
//	+proj=pipeline
//	  +step +inv +proj=utm +zone=10 +ellps=GRS80
//	  +step +proj=vgridshift +grids=us_noaa_g2018u0.tif +multiplier=1
//	  +step +proj=cart +ellps=GRS80
//	  +step +inv +proj=helmert +x=1.0039 +y=-1.90961 +z=-0.54117 +rx=0.02678138
//	        +ry=-0.00042027 +rz=0.01093206 +s=-5.109e-05 +dx=0.00079 +dy=-0.0007
//	        +dz=-0.00124 +drx=6.667e-05 +dry=-0.00075744 +drz=-5.133e-05
//	        +ds=-7.201e-05 +t_epoch=2010 +convention=coordinate_frame
//	  +step +inv +proj=cart +ellps=WGS84
//	  +step +inv +proj=vgridshift +grids=us_nga_egm08_25.tif +multiplier=1
//
// The GTX files in ../testdata hold those grids' nodes around Seattle:
// cct gives the same heights to the last of 9 decimals with them as with the
// CDN's GeoTIFFs.
var surveyCases = []struct {
	e, n, h, epoch    float64 // EPSG:6339 metres, NAVD88 metres, decimal year
	lat, lon, egm2008 float64 // PROJ's answer
}{
	{550000, 5274000, 30, 2020.0, 47.617477532823, -122.334640509819, 28.803728551034},
	{548000, 5272000, 0, 2020.0, 47.599634317007, -122.361472998538, -1.214322237028},
	{560000, 5280000, 120, 2020.0, 47.670609807304, -122.200753846397, 118.782335661581},
	{545000, 5260000, 100, 2020.0, 47.491880567536, -122.402607887387, 98.803604082758},
	{552500, 5276500, 152.4, 2020.0, 47.639772516652, -122.301074218960, 151.196337831957},
	{550000, 5274000, 30, 2010.0, 47.617478727619, -122.334638401419, 28.791605152450},
	{550000, 5274000, 30, 2024.5, 47.617476995164, -122.334641458599, 28.809184086452},
}

// distance returns the distance in metres between two points (degrees,
// and heights), near enough for small distances.
func distance(lon1, lat1, h1, lon2, lat2, h2 float64) float64 {
	const m = 6378137 * math.Pi / 180
	dx := (lon1 - lon2) * m * math.Cos(lat1*math.Pi/180)
	return math.Sqrt(dx*dx + (lat1-lat2)*m*(lat1-lat2)*m + (h1-h2)*(h1-h2))
}

// surveyTransformer reads both CRSs from PROJ's WKT, the source's from
// wkt (survey6339 or survey6339ESRI), and returns the transformer between
// them at an epoch.
func surveyTransformer(t *testing.T, wkt string, epoch float64, grids geodesy.GridSource) (*Transformer, error) {
	t.Helper()
	src, err := Inspect(wkt, nil)
	if err != nil {
		t.Fatal(err)
	}
	if src.Datum != NAD83_2011 || src.Vertical != NAVD88 || src.ZToMetre != 1 || src.CRS.Datum != nad83 || len(src.Assumed) != 0 {
		t.Fatalf("source %+v", src)
	}
	dst, err := Inspect(g2296EGM2008, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dst.CRS.Datum != g2296 || dst.Vertical != EGM2008 || !dst.CRS.IsGeographic() {
		t.Fatalf("target %+v", dst)
	}
	return NewTransformer(context.Background(), src, Target{CRS: dst.CRS, Vertical: dst.Vertical, Epoch: epoch},
		Box{West: -122.5, South: 47.4, East: -122.1, North: 47.75}, grids)
}

// The survey's points land where PROJ puts them, to 1 µm, as geodesy's datum
// shifts do (TestTransformerMatchesPROJ in the root package): heights through
// both geoids, positions through the time-dependent Helmert at each epoch.
// They do from GDAL's WKT of the survey's CRS and from ESRI's.
func TestSurveyMatchesPROJ(t *testing.T) {
	grids := seattleGrids(t)
	for _, src := range []struct{ name, wkt string }{{"GDAL", survey6339}, {"ESRI", survey6339ESRI}} {
		t.Run(src.name, func(t *testing.T) {
			worst := 0.0
			for _, c := range surveyCases {
				tr, err := surveyTransformer(t, src.wkt, c.epoch, grids)
				if err != nil {
					t.Fatal(err)
				}
				lon, lat, h, err := tr.Point(c.e, c.n, c.h)
				if err != nil {
					t.Fatal(err)
				}
				d := distance(lon, lat, h, c.lon, c.lat, c.egm2008)
				if d > 1e-6 {
					t.Errorf("(%v, %v, %v) at %v: (%.12f, %.12f, %.9f), %.2g m from PROJ", c.e, c.n, c.h, c.epoch, lat, lon, h, d)
				}
				worst = max(worst, d)
			}
			t.Logf("%d points, at most %.2g m from PROJ", len(surveyCases), worst)
		})
	}
}

// A geoid grid that is missing refuses the transformation with
// geodesy.ErrGridNotFound. PROJ 9.7.1, without the grids,
//
//	echo "550000 5274000 30 2020.0" | PROJ_NETWORK=OFF cs2cs -d 12 EPSG:6339+5703 EPSG:10606+3855
//	47.617477532784	-122.334640509726 29.684097890742 2020.0
//
// falls back to an operation without either geoid, and gives a height 0.88 m
// off with no error. Only with --only-best does it refuse ("Grid
// us_noaa_g2018u0.tif is not available"). So does geodesy, always.
func TestSurveyMissingGeoid(t *testing.T) {
	all := seattleGrids(t)
	for _, missing := range []string{GridGEOID18, GridEGM2008} {
		grids := geodesy.GridMap{}
		for name, g := range all {
			if name != missing {
				grids[name] = g
			}
		}
		tr, err := surveyTransformer(t, survey6339, 2020, grids)
		if !errors.Is(err, geodesy.ErrGridNotFound) || tr != nil {
			t.Errorf("without %s: %v, %v, want ErrGridNotFound", missing, tr, err)
		}
	}
	// A point beyond the grids' windows, or in a grid cell without data,
	// fails too: never a height without its geoid.
	tr, err := surveyTransformer(t, survey6339, 2020, all)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, h, err := tr.Point(450000, 5274000, 30); !errors.Is(err, geodesy.ErrOutsideDomain) {
		t.Errorf("outside the grids: %v, %v, want ErrOutsideDomain", h, err)
	}
	holes := seattleGrids(t)
	nodes := make([]float32, 4)
	for i := range nodes {
		nodes[i] = float32(math.NaN())
	}
	g, err := geodesy.NewVerticalGrid(-122.4, 47.6, 0.1, 0.1, 2, 2, nodes)
	if err != nil {
		t.Fatal(err)
	}
	holes[GridGEOID18] = g
	tr, err = surveyTransformer(t, survey6339, 2020, holes)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, h, err := tr.Point(550000, 5274000, 30); !errors.Is(err, geodesy.ErrOutsideDomain) {
		t.Errorf("a cell without data: %v, %v, want ErrOutsideDomain", h, err)
	}
}

// A target is a frame a datum shift reaches: not the WGS 84 ensemble, and
// not heights whose geoid is on another datum.
func TestTargetRefused(t *testing.T) {
	src, err := Inspect(survey6339, nil)
	if err != nil {
		t.Fatal(err)
	}
	ensemble, err := geodesy.CRSFromCode("EPSG:32610")
	if err != nil {
		t.Fatal(err)
	}
	for _, dst := range []Target{
		{CRS: ensemble, Vertical: EGM2008, Epoch: 2020},
		{CRS: utm10(t), Vertical: NAVD88, Epoch: 2020},
		{Vertical: EGM2008, Epoch: 2020},
	} {
		if _, err := NewTransformer(context.Background(), src, dst, Box{-122.5, 47.4, -122.1, 47.75}, seattleGrids(t)); !errors.Is(err, ErrUnknownFrame) {
			t.Errorf("%+v: %v, want ErrUnknownFrame", dst, err)
		}
	}
	if _, _, err := DatumShift(NAD83_2011, src.CRS, -122.3, 47.6, Target{CRS: ensemble}); !errors.Is(err, ErrUnknownFrame) {
		t.Errorf("DatumShift to the ensemble: %v, want ErrUnknownFrame", err)
	}
}

// DatumShift moves a position by what the transformer moves it, in the
// source's CRS; SourceBox holds the corners of a box.
func TestDatumShiftAndSourceBox(t *testing.T) {
	src, err := Inspect(survey6339, nil)
	if err != nil {
		t.Fatal(err)
	}
	dst := Target{CRS: utm10(t), Vertical: Ellipsoidal, Epoch: 2020}
	c := surveyCases[0]
	lon, lat, err := src.CRS.Inverse(c.e, c.n)
	if err != nil {
		t.Fatal(err)
	}
	dx, dy, err := DatumShift(NAD83_2011, src.CRS, lon, lat, dst)
	if err != nil {
		t.Fatal(err)
	}
	// From the case's PROJ answer at its height: the shift varies by under
	// a millimetre with height.
	px, py, err := src.CRS.Forward(c.lon, c.lat)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(c.e+dx-px) > 2e-3 || math.Abs(c.n+dy-py) > 2e-3 {
		t.Errorf("shift (%.4f, %.4f), PROJ (%.4f, %.4f)", dx, dy, px-c.e, py-c.n)
	}
	if dx, dy, err := DatumShift(WGS84, src.CRS, lon, lat, dst); dx != 0 || dy != 0 || err != nil {
		t.Errorf("WGS 84: %v %v %v", dx, dy, err)
	}
	b, err := SourceBox(src.CRS, 545000, 5260000, 560000, 5280000)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]float64{{545000, 5260000}, {560000, 5280000}, {545000, 5280000}, {560000, 5260000}} {
		lon, lat, err := src.CRS.Inverse(p[0], p[1])
		if err != nil {
			t.Fatal(err)
		}
		if lon < b.West || lon > b.East || lat < b.South || lat > b.North {
			t.Errorf("%v at (%v, %v) is outside %+v", p, lon, lat, b)
		}
	}
}
