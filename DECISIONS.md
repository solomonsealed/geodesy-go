# Decisions

Decisions made while extracting geodesy-go from geozarr-go (at
`771f2739a883e3021adf4bed58f81a1f10e20b99`) and geographyart-go's `frame`
package (at `ea22808dfccffe2c6cc1ed1c8f84535aa52f1ba7`), with the evidence for
the ones the sources left open.

| Date | Decision | Why |
| --- | --- | --- |
| 2026-12-17 | Module `geodesy-go`, root package `geodesy`, standard library only | The CRS, datum and grid code needs nothing else, and consumers that build for wasm pay for every dependency |
| 2026-12-17 | Keep geozarr-go's exported names (`CRS`, `CRSFromCode`, `ParseCRS`, `NewTransformer`, `Helmert`, `VerticalGrid`, `VerticalShift`, `ReadGTX`, the errors) and frame's (`Inspect`, `Source`, `Overrides`, `Transformer`, `Reach`, `DatumShift`, `SourceBox`) | Each consumer migrates with aliases |
| 2026-12-17 | frame is a package, `frame`, beside the root | Its `Transformer`, `Datum` and `Source` mean other things than the root's |
| 2026-12-17 | Grids come through a `GridSource` interface; PROJ's GeoTIFFs through `projgrid`, a module of its own | Reading GeoTIFFs takes geotiff-go, zarr-go, klauspost/compress and xz, which the root does not otherwise need. copc-go's `gridcog` is the precedent |
| 2026-12-17 | Geocentric to geodetic is PROJ's `cart` (geozarr-go), not frame's one-step Bowring | See "Geocentric conversion" |
| 2026-12-17 | One Helmert, geozarr-go's | It takes any of EPSG's 15-parameter transformations and both conventions; frame's held one. They agree bit for bit: see "Helmert" |
| 2026-12-17 | Vertical grids interpolate as geozarr-go's `VerticalGrid` does, not as frame's `geoid.at` | frame refused points next to nodes without data, where PROJ interpolates: see "Geoid interpolation" |
| 2026-12-17 | Grid windows are geozarr-go's (`VerticalGridOptions.Window`), not frame's | They handle global grids across their seam and both longitude conventions, with tests; frame guessed the convention |
| 2026-12-17 | A missing grid is `ErrGridNotFound`, and a point a grid can't give a height for is `ErrOutsideDomain` | PROJ falls back to leaving heights unshifted: see "Missing grids" |
| 2026-12-17 | A `frame.Target` is a CRS whose `Datum` names a realization of WGS 84 or an ITRF, a vertical datum and an epoch | The world grid's zone, box and EGM2008 stay in geographyart-go. Those are the frames frame's WGS84 sources can be taken to be in without a shift |
| 2026-12-17 | CF grid mappings, the Zarr proj and spatial conventions, rioxarray's grid mapping attributes, `TransformBounds` and the affine transform stay in geozarr-go | They are GeoZarr encodings. The CRS loses its `cf` field; `Builtin` exports what `fromCode` held |
| 2026-12-17 | `TransformCoords` moves with the CRS | `Transformer` uses it for shifts that change no coordinates |
| 2026-12-17 | `crs_meta.json.gz` is test data, not embedded | Only `TestBuiltinCRSDatums` reads it here; geozarr-go writes rioxarray's attributes from its own copy |
| 2026-12-17 | Errors say `geodesy:`, and `ErrUnsupported` is geodesy's | geozarr-go can set its `ErrUnsupported` to geodesy's, so `errors.Is` holds for both |
| 2026-12-17 | Geoid fixtures are windows of the CDN's grids, as GTX | The root reads GTX with the standard library; `cct` gives the same heights with them as with the GeoTIFFs |
| 2026-12-17 | The live checks are opt-in: `GEODESY_PROJ` for PROJ and the CDN, `GEODESY_PYTHON` for pyproj | The default checks need no network, PROJ or Python, as geozarr-go's do |
| 2026-12-18 | frame reads WKT with `ParseWKT` alone, and places datums by the names it gives them, not by EPSG codes | frame's own parser stopped before ESRI's `VERTCS` and knew none of ESRI's datum names ([#6](https://github.com/solomonsealed/geodesy-go/issues/6)). PROJ keeps a datum's name as the WKT spells it, beside its code. frame's codes 1199 to 1201 were not NAD83(CSRS). Of PROJ 9.7.1's WKT1 (GDAL and ESRI) and WKT2 (2015 and 2019) of 19 CRSs, alone and with five vertical CRSs, `Inspect` refuses none it read before |
| 2026-12-18 | PROJJSON's non-finite numbers (Python's bare `NaN`, `Infinity` and `-Infinity`, and numbers beyond float64 such as `1e400`) decode to float64; one in a member geodesy reads into a CRS (an ellipsoid, prime meridian, unit, parameter or id) is refused with an error naming it, and one in a member it ignores, such as a bounding box, is ignored | No CRS can hold one: a `1e400` semi-major axis or false easting gave a CRS whose eastings were all infinite ([#19](https://github.com/solomonsealed/geodesy-go/issues/19)). PROJ 9.7.1's `projinfo` refuses every such document, as its JSON parser takes neither the tokens ("invalid literal") nor `1e400` ("number overflow"). geodesy keeps reading the documents Python's json writes, as zarr-go does, where the number is one no CRS uses |
| 2026-12-24 | Lambert Conformal Conic (2SP) has no scale factor in WKT and PROJJSON: one given with it is ignored, and a standard parallel that is not given is 0. ESRI's `Lambert_Conformal_Conic` is a method of its own, whose factor applies, and which is 1SP with one parallel | PROJ 9.7.1 and 9.9.0 do ([#34](https://github.com/solomonsealed/geodesy-go/issues/34)); geodesy read both names as ESRI's. No CRS in PROJ's database gives the 2SP method a factor or only one parallel. GDAL 2.4.4's source renames ESRI's method to `Lambert_Conformal_Conic_2SP` and leaves the factor, which matters for EPSG:6200 (deprecated), EPSG:6201, EPSG:6202 and EPSG:6966 (NAD27 / Michigan, 1.0000382): PROJ then drops it, and is up to 18.3 m from those CRSs. Applying it would give the CRS that was meant, but other coordinates than PROJ for the same definition. Refusing the definition would refuse one that PROJ projects |
| 2026-12-24 | An ellipsoid PROJ does not project with is refused when it is read: a semi-major axis or radius that is not positive, or a flattening outside [0, 1). So is a WKT or PROJJSON unit of 0 where the horizontal coordinates depend on it: not in a vertical CRS, in a part geodesy does not read, or on a parameter of 0. A scale factor that is not positive reads, with `Err()` set, whatever the projection does with it, except a negative one of a WKT or PROJJSON Transverse Mercator whose false easting and northing are 0, which projects. A PROJ string takes its shape from the first of `+rf`, `+f`, `+es`, `+e` and `+b` given, and `+R` replaces `+a` and the shape | PROJ 9.7.1 refuses those PROJ strings, and refuses the WKT and PROJJSON or builds no transformation with them ([#25](https://github.com/solomonsealed/geodesy-go/issues/25)). geodesy projected with them: `+a=-6378137` mirrored every coordinate and `+k_0=0` put every point at the false origin. The order and what PROJ leaves unchecked were measured with `proj`: `+ellps=WGS84 +f=0` is a sphere, `+a=6378137 +rf=298.257 +b=-5` is read. A negative unit is still read: PROJ mirrors the coordinates, and so does geodesy. PROJ gives the Transverse Mercator exception `+axis=wsu` and the positive factor; ESRI:102470 to 102489, the South African Lo grids, are defined so. Stricter than PROJ: on a parameter that is not 0, PROJ takes a unit of 0 and so the value as 0, and geodesy refuses it |
| 2026-12-25 | `projgrid` takes the coordinates of a grid that has no GeoKeys, or whose GeoKeys say neither PixelIsPoint nor PixelIsArea, for those of pixels' centres. It refuses a grid whose GeoKeys geotiff-go does not accept, with `ErrUnsupported` | PROJ 9.7.1 and 9.9.0 do the first ([#42](https://github.com/solomonsealed/geodesy-go/issues/42)). GDAL 3.12.2 and geotiff-go take those coordinates for the ones of corners, and the GeoTIFF standard (OGC 19-008r4, annex B) calls PixelIsArea the default. `projgrid` followed them: on a grid whose values are its column numbers, it gave 1.5 where `cct` gives 2. The cost: by default GDAL and geotiff-go write no GeoKeys for a grid without a CRS, and the coordinates of corners. Such a grid now reads half a cell north-west of where they have it, without an error, as in PROJ: 2.5 where GDAL has 2. With a CRS, all agree. Refusing every grid without a raster type would refuse some that PROJ reads. The second is stricter than PROJ, which looks only at the model type and the raster type. geotiff-go v0.1.3 does not accept keys that share more than a few values, and gives no GeoKeys then, as for a file that has none. Read on, a PixelIsPoint grid would be half a cell off, and a projected one taken to be on longitude and latitude. Neither changes a grid on PROJ's CDN: all 396 GeoTIFFs there say PixelIsPoint, and geotiff-go accepts their GeoKeys |
| 2026-12-25 | `projgrid` reads the heights that PROJ's `vgridshift` reads: a pixel times the scale of its band plus the band's offset, from the last band described as heights, or from the first if none has a description. Nodata is compared as a float32, with the pixel and with the height. A file with descriptions but no band of heights, one that holds several grids, one with a negative y scale, and one with metadata about a band that geotiff-go cannot read are refused with `ErrUnsupported` | PROJ 9.7.1 and 9.9.0 read them so, and refuse the first of the four files ([#45](https://github.com/solomonsealed/geodesy-go/issues/45)). `projgrid` took the pixels of the first band as they are, and ten Canadian grids on PROJ's CDN read 1000 times too large. PROJ's specification of its grids has nodata compared with the pixel only, and GDAL 3.12.2 does that. PROJ compares it with the height too, so a node whose height equals the nodata value has no data, and matching PROJ comes first here. PROJ reads a file of several grids, each point from the innermost around it, but one `VerticalGrid` cannot hold them. That refuses 15 deformation models on the CDN, and none of its geoid models. With a negative y scale, PROJ takes the first row for the southernmost, as the GeoTIFF standard asks (OGC 19-008r4, requirement 10.5), and GDAL and geotiff-go take it for the northernmost. Whichever `projgrid` followed, it would put such a grid elsewhere than the other does. No grid on the CDN has a negative y scale. PROJ reads the last of the four files, because it searches the metadata as text. geotiff-go v0.1.3 reads it as XML, and gives no items if one byte is not UTF-8. GDAL 3.13.3 writes such files, and a scale of 0.001 in one would be ignored without an error. No grid on the CDN has such metadata |
| 2026-12-31 | A `projgrid.Source` opens a grid's file once, and keeps the tiles it read last, up to 16 MB. A grid that is replaced needs a new `Source` | It used to open the file for every window, also for one it had kept, and to fetch a tile again for every window in it: 200 requests for 100 windows in one tile, which now take 2 ([#51](https://github.com/solomonsealed/geodesy-go/issues/51)). A store has no version of a file to compare. GEOID18, EGM2008 and EGM96 on PROJ's CDN are of January 2020 |
| 2026-12-24 | A scale factor is multiplied by its unit in WKT2 and PROJJSON, also in EPSG:6996 and EPSG:6997, whose factor of 1.000007 EPSG gives in parts per million | PROJ 9.7.1 and 9.9.0 do ([#32](https://github.com/solomonsealed/geodesy-go/issues/32)); geodesy took 999600 parts per million for a factor of 999600. Those two are the only CRSs in PROJ's database whose scale factor has a unit other than 1. PROJ puts their whole area within 0.2 m of the false origin. geodesy did so from PROJ's WKT1, which has the factor 1.000007E-06, but from WKT2 and PROJJSON gave the coordinates of EPSG:7131 and EPSG:7132, for which EPSG has deprecated them. Reading a factor near 1 without its unit would keep that, but the same CRS would still differ between WKT1 and WKT2, and from PROJ |
| 2026-12-25 | `ParseProjString` reads a PROJ string as the CRS that `cs2cs`, `projinfo` and pyproj read in it, not as the projection that `proj` and `cct` set up | It returns a CRS, as `ParseWKT` and `ParsePROJJSON` do, where a parallel that is not given is 0 too. PROJ 9.7.1 and 9.9.0 agree on this reading ([#36](https://github.com/solomonsealed/geodesy-go/issues/36)). The two readings differ for `+proj=lcc` with only `+lat_1` (3,560 km in the issue), in the pole of a polar `+proj=stere` with `+lat_ts`, and in the ellipsoid: `+f=0` beside `+ellps=WGS84` is 30 km in a Mercator northing at 45°N. This replaces what the row of 2026-12-24 says of that sphere. PROJ reads no CRS in `+proj=utm` without `+zone`, in a polar `+proj=stere` with both `+lat_ts` and a `+k_0` other than 1, or in `+proj=cea` with a `+k_0` above 1. Keeping the reading of `proj` would have left released coordinates as they are, but for that of `+f=0`, and apart from those of every program that reads the string as a CRS. As in PROJ, a string is read as the projection in a WKT1 `EXTENSION["PROJ4"]`, or if it gives a parameter that projections read and its CRS has no place for, such as `+over`, `+R_A`, `+z_0`, or `+k_0` with `+proj=laea`. Which these are was read from what `projinfo` 9.7.1 and pyproj on PROJ 9.9.0 write for each projection |
| 2026-12-31 | A pole comes back from its own coordinates in `laea`, `stere`, `sterea` and `cea`, whatever the centre or the standard parallel. PROJ fails for some of them | Their inverses take the arc sine of 1 for a pole, which rounding can take past 1. geodesy now allows 1e-14, as PROJ's `aasin` does in other projections. Of 178 whole degrees of `+lat_0` or `+lat_ts` on WGS 84, a pole did not come back for 40, 32, 40 and 28, and in PROJ 9.9.0 it does not for 24, 17, 24 and 28. Nothing that PROJ answers changes (`TestPoleComesBack`, [#55](https://github.com/solomonsealed/geodesy-go/issues/55)) |
| 2026-12-30 | `ReadGTX` takes 9999 for missing data with any `Multiplier`. PROJ does so only if the shift is beyond 1000 m, and takes it for 9.999 m in a grid used with `+multiplier=0.001` | VERTCON's `vertcone.gtx` marks the 10,420 nodes from 66.95°W eastwards with it, where it has no data. In Eastport, Maine, `cct` 9.7.1 shifts by 2.868 m with that file, and by -0.187 m with PROJ's GeoTIFF of the same grid, `us_noaa_vertcone.tif`, which has nodata there. With 9999 as missing data the GTX file gives the GeoTIFF's heights (`TestGTXNodesWithoutData`, [#57](https://github.com/solomonsealed/geodesy-go/issues/57)) |
| 2026-12-30 | A world grid whose last column repeats its first has one height for a place, whatever the convention of its longitude. PROJ is one column off west of such a grid's first column: in the whole western hemisphere, if the grid runs from 0° to 360° | A full turn is one column less than such a grid has, and PROJ's `read_vgrid_value` counts them all. NGA's file of EGM96, `WW15MGH.GRD`, is such a grid, with 1441 columns. At 122.3321°W, 47.6062°N `cct` 9.7.1 gives -22.093 m with it, and -22.285 m with the same heights in 1440 columns, as geodesy does with both. Over a million random points PROJ 9.9.0 is up to 7.3 m off with that file, and geodesy 2e-12 m (`TestRepeatedColumns`, [#49](https://github.com/solomonsealed/geodesy-go/issues/49)) |
| 2026-12-30 | A vertical grid has the values of its outer nodes up to 1e-12 rad (6 µm) beyond them, where PROJ fails, except beyond a pole. Of several grids, one that has the point itself comes first | The outer nodes of a window are computed from its first one, and rounding puts them up to 1e-14 rad from those of the whole grid, which PROJ reads. With the layout of `us_nga_egm08_25.tif`, 344 of 600 windows from 90°S lacked the South Pole. 1e-12 rad is what PROJ 9.7.1 allows for a latitude beyond a pole (`PJ_EPS_LAT`). To allow it in windows only would keep whole grids as in PROJ, but `NewVerticalGrid` cannot tell the two apart (`TestWindowEdges`, [#56](https://github.com/solomonsealed/geodesy-go/issues/56)) |
| 2026-12-31 | `Inverse` refuses an infinite coordinate of either sign with `ErrOutsideDomain`, but in a geographic CRS | PROJ gives infinite coordinates to a point it could not transform, and refuses +Inf in every projection. It lets -Inf through: 9.7.1 and 9.9.0 then give a pole in Mercator, Lambert Conformal Conic, polar stereographic and Albers on a sphere, NaN or infinity in others, and fail in the rest. No point is there, and `Forward` refuses both signs (`TestInverseInfinite`, [#53](https://github.com/solomonsealed/geodesy-go/issues/53)) |
| 2026-12-31 | A datum shift fails with `ErrOutsideDomain` for a latitude more than 1e-12 rad beyond a pole and for an infinite coordinate, height or epoch. NaN gives NaN | PROJ 9.7.1 and 9.9.0 refuse such coordinates and a height of +Inf ([#72](https://github.com/solomonsealed/geodesy-go/issues/72)), and give NaN for NaN. geodesy took a latitude of 95° for the place at 85° on the other side of the pole. An infinite epoch is none for PROJ, which then takes the parameters at their own epoch; `Transform` asks for one. PROJ also refuses a longitude beyond 573°, which geodesy takes for the angle it is |

## Where the sources overlapped

geozarr-go's `helmert.go`, `transformer.go` and `vgrid.go` and frame's
`helmert.go`, `geoid.go` and `transform.go` each convert to and from
geocentric coordinates, apply ITRF2020 to NAD83(2011) (1), and interpolate
geoid grids. Each pair was compared with PROJ 9.7.1 in a scratch module that
held frame's code as it is at the commit above, with `cct`.

### Geocentric conversion

Points at every half degree of latitude, at five longitudes, from 500 m below
the ellipsoid to 9 km above it, and 5000 random ones (24,855 in all), were
converted to geocentric coordinates by `cct +proj=cart`, and back by each
implementation and by `cct -d 15 -I +proj=cart`, on GRS 1980 and WGS 84:

| | Horizontally from PROJ | Height from PROJ | Time per point |
| --- | --- | --- | --- |
| geozarr-go's `CRS.Geodetic` (PROJ's `cart.cpp`) | 6.3e-9 m | 4.7e-9 m | 76 ns |
| frame's `fromECEF` (one Bowring step, height along the normal) | 6.1e-9 m | 8.6e-7 m | 49 ns |

Both are one step of Bowring's method; frame computes the height without
dividing by cos φ and the sines from square roots. Its heights are within a
micrometre, as its comment says, but not PROJ's. geodesy keeps PROJ's, which
costs 27 ns a point: a billion points take 27 s more. frame's round-trip test
(`TestFromECEFWithinAMicrometre`) runs on the kept code as
`TestGeodeticWithinAMicrometre`, with the same bound.

### Helmert

2000 random points over the contiguous US, at epochs from 2000 to 2030,
through the inverse of ITRF2020 to NAD83(2011) (1), against `cct -d 9 -I
+proj=helmert ... +convention=coordinate_frame`:

| | From PROJ |
| --- | --- |
| geozarr-go's `Helmert.Inverse` | 2.8e-9 m |
| frame's `helmert.inverse` | 2.8e-9 m |

The two gave the same coordinates for every point: 0 m apart. geozarr-go's
is also checked against 420 of PROJ's shifts between seven frames
(`TestTransformerMatchesPROJ`, to 1 µm).

### Geoid interpolation

3000 random points in each grid, against `cct -d 12 +proj=vgridshift`:

| Grid | geozarr-go's `VerticalGrid` | frame's `geoid.at` |
| --- | --- | --- |
| GEOID18, the Seattle window in testdata | 7.5e-13 m from PROJ | 8.1e-13 m from PROJ |
| EGM2008, the Seattle window | 6.9e-13 m | 6.9e-13 m |
| `vgrid_regional.gtx`, with nodes without data | 6e-13 m, and fails exactly where PROJ fails | 6e-13 m, but refuses 512 points PROJ interpolates |

PROJ interpolates between the nodes of a cell that have data, weighted by
their share; frame refused any cell with a node without data. GEOID18 has no
such nodes in the contiguous US, so frame's choice never changed a height
there, but it would at a coast or an edge.

One edge remains as geozarr-go has it: exactly on a node without data, which
node's neighbours interpolate depends on the last bit of the position. `cct`
converts degrees as `deg·π/180` and Go as `deg·(π/180)`, so on such a node of
`vgrid_regional.gtx` (123°W, 24.75°N) PROJ gives -30.791 and Go -30.648. A
point a bit off the node agrees.

### The target's ellipsoid

geozarr-go's `Transformer` and frame's `Transformer` both end NAD83(2011) to
WGS 84 (G2296) on the WGS 84 ellipsoid, and PROJ does too:

```sh
projinfo -s EPSG:6339+5703 -t EPSG:10606+3855 --spatial-test intersects -o PROJ
#   ... +step +inv +proj=helmert ... +step +inv +proj=cart +ellps=WGS84 ...
```

frame's tests compare with points PROJ 9.5.1 took through ITRF2020 on GRS 1980
(`frame/testdata/proj.json`), a tenth of a millimetre away, as their comment
says. The acceptance case compares with the whole operation, to 1 µm.

## Missing grids

With the grids on the CDN, PROJ 9.7.1 moves the acceptance case's first point
to 28.803728551 m above EGM2008. Without them:

```sh
echo "550000 5274000 30 2020.0" | PROJ_NETWORK=OFF cs2cs -d 12 EPSG:6339+5703 EPSG:10606+3855
# 47.617477532784	-122.334640509726 29.684097890742 2020.0
echo "550000 5274000 30 2020.0" | PROJ_NETWORK=OFF cs2cs --only-best -d 12 EPSG:6339+5703 EPSG:10606+3855
# Attempt to use coordinate operation ... failed. Grid us_nga_egm08_25.tif is not available. ...
# *	* inf 2020.0
```

By default PROJ drops both geoids and gives a height 0.88 m off, without an
error. geodesy fails instead: `NewTransformer` with `ErrGridNotFound` when a
`GridSource` has no grid of that name, and `Point` with `ErrOutsideDomain`
outside the window it read or in a cell without data (`TestSurveyMissingGeoid`,
`TestLiveMissingGrid`).

## Tolerances

geozarr-go's: 1 µm for datum shifts against `cs2cs`; 1e-9 m for heights
through GTX grids against `cct`; 1e-6 m for windows of PROJ's GeoTIFF grids.
The acceptance case, which chains both, uses 1 µm; it is 5.3e-8 m from PROJ.
frame's own comparisons keep frame's 2 mm, as they compare with points taken
through GRS 1980.

## Other Go libraries

Read from their source at the versions `go mod download` fetched on 17
December 2026: github.com/go-spatial/proj v0.3.0 (31 December 2024) and
github.com/knoweather/simple-proj v0.3.0 (11 December 2026). Both are MIT.

| | go-spatial/proj | simple-proj | geodesy-go |
| --- | --- | --- | --- |
| Projections | 9 PROJ 5.0.1 names: aea (leac), aeqd, airy, august, eqc, etmerc (utm), merc; EPSG conversions from 4326 to 3395, 3857 and 4087 only | 11: latlong, eqc, geos, stere, laea, lcc, merc, tmerc, aeqd (with Karney's geodesics), utm, ob_tran | 15 of PROJ 9.8's, with UPS, sterea, aea, cea, sinu and webmerc; no aeqd |
| CRS input | PROJ strings | PROJ strings, a subset of WKT1 and WKT2, EPSG 4326, 4269, 3857, 900913 and WGS 84 UTM | PROJ strings, WKT1 (GDAL and ESRI), WKT2 2015 and 2019, PROJJSON, 249 EPSG CRSs and seven UTM families |
| Datum shifts | `+towgs84` and `+nadgrids` are parsed, never applied | `+towgs84`, 3 and 7 parameters, through WGS 84; refuses `+nadgrids` and other `+datum`s | EPSG's transformations between NAD83(2011), three ITRFs and three WGS 84 realizations, through the steps PROJ chooses; reads but ignores `+towgs84` |
| Vertical datums | refuses `+geoidgrids` | refuses `+geoidgrids` and `+vunits` | compound CRSs' vertical datums; NAVD88, EGM96 and EGM2008 heights |
| Coordinate epochs | no | no ("dynamic datums out of scope") | time-dependent Helmert at the coordinates' epoch |
| Grid interpolation | no | no | PROJ's `vgridshift`, GTX and (projgrid) GeoTIFF, local or from the CDN, in windows |
| Checked against | PROJ 5's `gie` files | pyproj 3.8.0 / PROJ 9.8.1 fixtures | PROJ 9.7.1 `cs2cs`, `cct` and `projinfo`; pyproj 3.8.0 for every built-in CRS |
| wasm | builds for js/wasm and wasip1/wasm | builds for both; its tests run under Node, and a `wasm` package exposes it to JavaScript | builds for both (projgrid too); the tests run natively only |

geodesy-go adds what neither has: reference frames that move, the epoch they
are at, vertical datums and the geoid grids between them, and PROJ's choice
of operation between frames, with a missing grid an error. It leaves out what
they have and it does not need yet: `+towgs84` and NTv2 shifts, aeqd and
geodesics, batch APIs, and a JavaScript binding. Neither library is a base to
build on for this: go-spatial/proj has no datum shifts and few projections,
and simple-proj refuses grids and moving frames by design.
