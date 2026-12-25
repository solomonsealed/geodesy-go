# geodesy-go

Coordinate transformations in pure Go, as PROJ does them: map projections,
datum shifts between reference frames at a coordinate epoch, and heights
through geoid grids. It moves a survey in NAD83(2011) with NAVD88 heights
to ITRF2020 or WGS 84 (G2296) with EGM2008 heights, within a micrometre of
PROJ 9.7.1, and refuses a height whose geoid grid is missing rather than
leaving it unshifted.

- **CRSs** from EPSG codes, WKT1 (GDAL and ESRI), WKT2 (2015 and 2019),
  PROJJSON and PROJ strings, including bound and compound CRSs, with the
  names PROJ gives their datums and vertical datums. Built in: the UTM
  zones of WGS 84, WGS 72, NAD83, NAD27, ETRS89, GDA94 and GDA2020,
  `OGC:CRS84`, `OGC:CRS83`, `OGC:CRS27`, and 249 common EPSG CRSs;
  `RegisterCRS` adds others.
- **Projections**, ported from PROJ 9.8: transverse Mercator
  (Poder/Engsager) and UTM, Lambert conformal conic, Mercator and Web
  Mercator, polar, oblique and other stereographic projections with UPS,
  Albers equal area, Lambert azimuthal and cylindrical equal area,
  geostationary, sinusoidal, equidistant cylindrical, and rotated poles
  (`ob_tran`).
- **Datum shifts** (`Transformer`) between NAD83(2011), ITRF2008,
  ITRF2014, ITRF2020 and WGS 84's G1762, G2139 and G2296 realizations:
  the EPSG dataset's time-dependent Helmert transformations, at the
  coordinates' epoch, through the steps PROJ chooses.
- **Vertical grids** (`VerticalShift`) interpolated as PROJ's
  `vgridshift` interpolates them, from GTX files or, through a
  `GridSource`, from PROJ's GeoTIFF grids.
- **Survey frames** (package [`frame`](frame)): the horizontal CRS, datum,
  vertical datum and units of a LAS file's WKT, and the whole chain from
  them to a target frame, with NAVD88 (GEOID18), EGM96 and EGM2008 heights.

The root package needs only the standard library and does no I/O.
[`projgrid`](projgrid), a module of its own, reads PROJ's GeoTIFF grids from
a directory or the [PROJ CDN](https://cdn.proj.org) through
[geotiff-go](https://github.com/solomonsealed/geotiff-go).

```sh
go get github.com/solomonsealed/geodesy-go
go get github.com/solomonsealed/geodesy-go/projgrid # PROJ's GeoTIFF grids
```

## First example

A point of a survey in NAD83(2011) / UTM zone 10N with NAVD88 heights,
moved to WGS 84 (G2296) with EGM2008 heights at epoch 2020.0
([`ExampleNewTransformer`](frame/example_test.go), which `go test` runs
with the windows of GEOID18 and EGM2008 in [testdata](testdata)):

```go
ctx := context.Background()
// A survey in NAD83(2011) / UTM zone 10N with NAVD88 heights in metres.
// Inspect reads the same from the WKT of a LAS file.
utm, err := geodesy.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
if err != nil {
	panic(err)
}
src := &frame.Source{CRS: utm, Datum: frame.NAD83_2011, Vertical: frame.NAVD88, ZToMetre: 1}

// The target: longitude and latitude in WGS 84 (G2296), with EGM2008
// heights, at epoch 2020.0.
wgs84, err := geodesy.ParseProjString("+proj=longlat +ellps=WGS84")
if err != nil {
	panic(err)
}
wgs84.Datum = "World Geodetic System 1984 (G2296)"
dst := frame.Target{CRS: wgs84, Vertical: frame.EGM2008, Epoch: 2020.0}

// GEOID18 and EGM2008 around Seattle. The projgrid module reads PROJ's
// GeoTIFF grids from a directory or the PROJ CDN instead.
grids := geodesy.GridMap{}
for name, file := range map[string]string{
	frame.GridGEOID18: "../testdata/us_noaa_g2018u0_seattle.gtx",
	frame.GridEGM2008: "../testdata/us_nga_egm08_25_seattle.gtx",
} {
	f, err := os.Open(file)
	if err != nil {
		panic(err)
	}
	g, err := geodesy.ReadGTX(f)
	f.Close()
	if err != nil {
		panic(err)
	}
	grids[name] = g
}

seattle := frame.Box{West: -122.5, South: 47.4, East: -122.1, North: 47.75}
t, err := frame.NewTransformer(ctx, src, dst, seattle, grids)
if err != nil {
	panic(err)
}
lon, lat, h, err := t.Point(550000, 5274000, 30)
if err != nil {
	panic(err)
}
fmt.Printf("%.9f %.9f %.3f\n", lon, lat, h)

// Without GEOID18, the heights are refused.
_, err = frame.NewTransformer(ctx, src, dst, seattle, geodesy.GridMap{frame.GridEGM2008: grids[frame.GridEGM2008]})
fmt.Println(errors.Is(err, geodesy.ErrGridNotFound))
// Output:
// -122.334640510 47.617477533 28.804
// true
```

PROJ gives the same point:

```sh
echo "550000 5274000 30 2020.0" | PROJ_NETWORK=ON cs2cs -d 12 EPSG:6339+5703 EPSG:10606+3855
# 47.617477532823	-122.334640509819 28.803728551034 2020.0
```

With PROJ's grids on the CDN instead of the test windows:

```go
grids, err := projgrid.Open("") // or a directory of PROJ's grid files
```

## Limits and compatibility

- **Datum shifts only between the frames above.** `TransformCoords` and
  `CRS.Forward` and `Inverse` apply none: other CRSs transform through
  their geographic coordinates, as PROJ's ballpark transformations do. PROJ
  strings' `+towgs84` and `+nadgrids` are read and ignored, so a datum
  they name is not shifted. The WGS 84 ensemble, which EPSG:4326 and the
  WGS 84 UTM zones are on, is not a frame a shift reaches: set the CRS's
  `Datum` to a realization.
- **Heights through vertical grids only**: GEOID18, EGM96 and EGM2008 in
  `frame`; any grid with `VerticalShift`. A geoid model that the CRS names
  (WKT2's `BOUNDCRS` or `GEOIDMODEL`, WKT1's `PROJ4_GRIDS` or a name such as
  `NAVD88 height - Geoid12B (metre)`, `+geoidgrids`) is not read: `frame`
  moves NAVD88 heights through GEOID18, where PROJ uses the model named. PROJ
  too ignores the grid lists that old GDAL versions wrote by default for
  EPSG:5703. Horizontal grid shifts (NTv2, NADCON) and deformation models are
  not implemented.
- **`frame` takes WGS 84 sources as already in the target's frame**, and
  NAD83(CSRS) as NAD83(2011): they agree to a few centimetres. It refuses
  targets in NAVD88, whose geoid is on NAD83(2011).
- **Projections beyond the list above are refused** with `ErrUnsupported`,
  as are geocentric and vertical CRSs (a compound CRS's horizontal part is
  read, and the name of its vertical datum and the unit of its heights), and
  CRSs whose prime meridian is not Greenwich (`+pm`, `PRIMEM`,
  `prime_meridian`).
- **WKT and PROJJSON nested deeper than 64 levels are refused** with an
  error, so a hostile definition cannot overflow the stack. PROJ writes 9
  levels at most.
- **PROJJSON takes Python's bare `NaN`, `Infinity` and `-Infinity`**, but
  refuses a number that is not finite (those, or `1e400`) where it would
  enter the CRS: an ellipsoid, prime meridian, unit, parameter or id. The
  error names it. PROJ refuses any document with one.
- **Lambert Conformal Conic (2SP) has no scale factor**, as in PROJ: one
  given with it in WKT or PROJJSON is ignored, whatever its value, and a
  standard parallel that is not given is 0. ESRI's `Lambert_Conformal_Conic`
  is a method of its own. Its scale factor applies, and with one standard
  parallel it is 1SP.
- **An ellipsoid PROJ does not project with is refused**, by the three
  parsers: a semi-major axis or radius that is not positive, or a
  flattening that is not from 0 to below 1 (an inverse flattening of 1 or
  less, other than the 0 that WKT and PROJJSON give a sphere, or a
  semi-minor axis above the semi-major one). So is a WKT or PROJJSON unit
  with a conversion factor of 0 where the horizontal coordinates depend on
  it; a vertical CRS with one reads as if it gave no unit. A scale factor
  that is not positive reads, and its transformations fail with
  `ErrInvalidProjection`, whatever the projection does with it. The
  exception, as in PROJ, is a Transverse Mercator with a negative scale
  factor and no false easting or northing in WKT or PROJJSON, such as the
  South African Lo grids (ESRI:102470). In a PROJ string the first of `+rf`, `+f`,
  `+es`, `+e` and `+b` given decides the shape and `+R` replaces `+a` and
  the shape, as in PROJ, which checks none of what it does not use.
- **A PROJ string is read as a CRS**, as `cs2cs`, `projinfo` and pyproj read
  it. `proj` and `cct` take it for a projection, and give other coordinates
  for a few strings. As a CRS, `+proj=lcc` with `+lat_1` and neither `+lat_0`
  nor `+lat_2` has 0 for both, and the sign of `+lat_ts` gives the pole of a
  polar `+proj=stere`. `+datum` brings its own ellipsoid, whatever `+ellps`
  says. Beside either, `+f`, `+es` and `+e` are ignored, and so is `+rf` beside
  an `+ellps` that PROJ defines by its semi-minor axis, such as `clrk66`.
  `+proj=utm` without `+zone`, a polar `+proj=stere` with both `+lat_ts` and a
  `+k_0` other than 1, and `+proj=cea` with a `+k_0` above 1 fail with
  `ErrInvalidProjection`. Any other string with a parameter that projections
  read and its CRS has no place for is read as `proj` reads it, as in PROJ, so
  `+f`, `+es` and `+e` then count. Such parameters are `+over`, `+lon_wrap`,
  `+R_A`, `+z_0`, `+lat_0` with `+proj=merc` and `+k_0` with `+proj=laea`, for
  example. The PROJ string in a WKT1 `EXTENSION["PROJ4"]` is read as a
  projection too. Two rare combinations are read as `proj` reads them where
  `cs2cs` does not: `+proj=cea` with both `+k_0` and `+R_A`, and `+proj=ups`
  with `+a` and an `+es` or `+e` beside `+ellps` or `+datum`.
- **A scale factor is multiplied by its unit** in WKT2 and PROJJSON, as in
  PROJ. EPSG gives the 1.000007 of EPSG:6996 and EPSG:6997 (San Francisco
  CS13) in parts per million, so both put their whole area within 0.2 m of
  the false origin, in PROJ too. EPSG has deprecated them for EPSG:7131 and
  EPSG:7132.
- **Errors** wrap `ErrUnsupported`, `ErrOutsideDomain` (a point a
  projection or grid does not cover), `ErrInvalidProjection`,
  `ErrGridNotFound` and `frame.ErrUnknownFrame`, for `errors.Is`.
- **Go 1.26.** The root module and `projgrid` build for `GOOS=js
  GOARCH=wasm` and `GOOS=wasip1 GOARCH=wasm`; the tests run natively.
- The API may still change before v1. The names follow geozarr-go's
  (`CRS`, `CRSFromCode`, `NewTransformer`, `VerticalShift`) and
  geographyart-go's `frame` package, where this code comes from; see
  [DECISIONS.md](DECISIONS.md).

## Testing

`./scripts/check` runs CI's offline checks from any directory, for the root
module and `projgrid`: formatting, module tidiness, vet, the js/wasm and
wasip1/wasm builds, and the tests under the race detector. It needs no
network, PROJ or Python, and changes no files. The tests compare with
answers PROJ 9.7.1 gave, recorded beside each test with its `cs2cs`, `cct`
or `projinfo` command, and replay pyproj's answers for every built-in CRS
([consistency](consistency/README.md)).

Two live comparisons are opt-in:

- `GEODESY_PROJ=1` reads GEOID18, EGM2008 and Canada's HT2 from the PROJ CDN
  in `projgrid`, and compares heights, the survey above, and a missing grid
  with PROJ's `cct` and `cs2cs` (with `PROJ_NETWORK=ON`), when they are
  installed:

  ```sh
  cd projgrid && GEODESY_PROJ=1 go test -run Live -v .
  ```

- `GEODESY_PYTHON` runs the CRS comparison against pyproj itself, as
  [consistency](consistency/README.md) describes.

## Releases and issues

The latest release is v0.1.2: see [RELEASE_NOTES.md](RELEASE_NOTES.md). Report
bugs and ask for CRSs, frames or grids in
[issues](https://github.com/solomonsealed/geodesy-go/issues), with the
PROJ command and version that give the answer you expect.
[CONTRIBUTING.md](CONTRIBUTING.md) has the checks and the review rules.

## License

MIT; see [LICENSE](LICENSE). Parts are ported from PROJ and pyproj, and
some data comes from the EPSG dataset and PROJ-data's geoid grids: their
notices are in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
