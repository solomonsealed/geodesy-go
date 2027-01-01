# v0.1.3

The changes to `projgrid` are released as `projgrid/v0.1.2`.

## Before you upgrade

- **`frame.SourceBox` can return an `East` below `West`**, for a box across
  the antimeridian. `VerticalGridOptions` takes it so. `Transformer.Reach` can
  return infinite limits
  ([#48](https://github.com/solomonsealed/geodesy-go/issues/48)).
- **Infinite coordinates fail** with `ErrOutsideDomain`. PROJ gives them to a
  point that it could not transform. This holds for `Inverse` of a projected
  CRS and for `TransformCoords` from one
  ([#53](https://github.com/solomonsealed/geodesy-go/issues/53)), for vertical
  grids ([#70](https://github.com/solomonsealed/geodesy-go/issues/70)) and for
  datum shifts, which also refuse a latitude beyond a pole
  ([#72](https://github.com/solomonsealed/geodesy-go/issues/72)). They
  returned a pole, NaN or another place.

## Fixes

- `ReadGTX` reads grids in millimetres, such as NOAA's VERTCON grids, with a
  `Multiplier` of 0.001
  ([#57](https://github.com/solomonsealed/geodesy-go/issues/57), by
  Aditya27-02). It took values beyond ±1000 for missing data. Where the shift
  is more than 1 m, which is a third of the western US, points failed, or got
  a height up to 0.27 m off.
- A world grid whose last column repeats its first, such as NGA's file of
  EGM96, gives the right height for longitudes outside its own range. It was
  up to 6.8 m off
  ([#49](https://github.com/solomonsealed/geodesy-go/issues/49)).
- `frame.SourceBox` and `Transformer.Reach` hold a box that has a pole in it,
  lies beside one or crosses the antimeridian. They left out most points
  around a pole, and a strip beside 180°
  ([#48](https://github.com/solomonsealed/geodesy-go/issues/48)).
- A grid read in a window has a value at every point of the window's area.
  Rounding left out some edges, such as the South Pole in many windows of
  EGM2008 ([#56](https://github.com/solomonsealed/geodesy-go/issues/56)).
- `Inverse` brings a pole back from its own coordinates in `+proj=laea`,
  `+proj=stere`, `+proj=sterea` and `+proj=cea`. About one definition in five
  failed ([#55](https://github.com/solomonsealed/geodesy-go/issues/55)).

## Faster

- `TransformCoords` between two CRSs without an authority code, such as two
  PROJ strings, is 8 to 15 times as fast and allocates nothing
  ([#50](https://github.com/solomonsealed/geodesy-go/issues/50)).
- `ReadGTX` takes half the time, and 199 MB of memory instead of 567 MB for a
  grid of 149 MB
  ([#54](https://github.com/solomonsealed/geodesy-go/issues/54)).
- A point outside the domain costs one allocation instead of 3 or 4. `Inverse`
  takes less than half the time for a geostationary full-disk image, where a
  fifth of the pixels are in space
  ([#52](https://github.com/solomonsealed/geodesy-go/issues/52)).

It requires Go 1.26 or later and no other module.

## projgrid

`projgrid` requires [geotiff-go
v0.1.4](https://github.com/solomonsealed/geotiff-go/releases/tag/v0.1.4),
which limits the memory
([GHSA-fmgm-vg47-4v2p](https://github.com/solomonsealed/geotiff-go/security/advisories/GHSA-fmgm-vg47-4v2p))
and the time
([GHSA-fr4c-82rx-f6xr](https://github.com/solomonsealed/geotiff-go/security/advisories/GHSA-fr4c-82rx-f6xr))
that a small crafted file can take. Update if you open grid files that you do
not trust.

A `Source` opens the file of a grid once
([#51](https://github.com/solomonsealed/geodesy-go/issues/51)). Make a new
`Source` to read a grid that was replaced. In a Cloudflare Worker, make one
for each request.

- A `Source` keeps the tiles it read last, up to 16 MB, and callers who want
  the same at the same time share one read. 100 windows in one tile took 200
  requests and now take 2
  ([#51](https://github.com/solomonsealed/geodesy-go/issues/51)).
- Reading a large grid takes two thirds of the memory and time. For the whole
  of EGM2008, a grid of 149 MB, it allocates 531 MB instead of 830 MB
  ([#59](https://github.com/solomonsealed/geodesy-go/issues/59)).
- A point on the edge of a grid, or of a window, has a value
  ([#56](https://github.com/solomonsealed/geodesy-go/issues/56)). Rounding
  left some out.
- A scale or offset in the metadata of a grid that is not a number is refused
  with `ErrUnsupported`
  ([#76](https://github.com/solomonsealed/geodesy-go/pull/76)).

## Release verification

The commands are below, under v0.1.0. `projgrid`'s live tests matched PROJ
9.7.1's `cct` and `cs2cs` to 5e-10 m on the g2018u0, EGM2008 and HT2 grids and
5.3e-8 m on the survey. `TestCRSCodes` matched pyproj 3.8.0 (PROJ 9.8.1, numpy
2.5.4, Python 3.14.7) on every built-in code. Of the 396 GeoTIFFs on PROJ's
CDN, `projgrid` reads the same 209 as projgrid/v0.1.1, with the same heights
around the centre of each.

# v0.1.2

The changes to `projgrid` are released as `projgrid/v0.1.1`.

## Fixes

- `projgrid` requires geotiff-go v0.1.3, in which a small crafted file no
  longer takes gigabytes of memory
  ([GHSA-79jr-cr6c-g865](https://github.com/solomonsealed/geotiff-go/security/advisories/GHSA-79jr-cr6c-g865)),
  and reads a grid without GeoKeys, or whose GeoKeys say neither PixelIsPoint
  nor PixelIsArea, where PROJ reads it
  ([#42](https://github.com/solomonsealed/geodesy-go/issues/42)). That is half
  a cell north-west of where it used to read it. A grid that GDAL or
  geotiff-go wrote without a CRS is such a grid: by default they write no
  GeoKeys for it, and the coordinates of corners. It used to read where they
  have it, and now reads half a cell off, without an error, as in PROJ. Give
  it its CRS first, for example with `gdal_translate -a_srs EPSG:4326`, and it
  reads in the right place, in PROJ too. A grid whose GeoKeys geotiff-go does
  not accept is now refused with `ErrUnsupported`. v0.1.3 does not accept keys
  that share more than a few values, also in some harmless files; a copy of
  such a file that GDAL writes opens. This changes no grid on PROJ's CDN.
- `projgrid` reads the heights that PROJ's `vgridshift` reads in a GeoTIFF
  grid ([#45](https://github.com/solomonsealed/geodesy-go/issues/45)). It used
  to take the pixels of the first band as they are, without an error.
  - The scale and offset of the band apply. Natural Resources Canada's
    `ca_nrc_CGG2013*.tif` and `ca_nrc_HT2_*.tif` on PROJ's CDN hold
    millimetres with a scale of 0.001, and used to read 1000 times too large.
    If you corrected that yourself, for example with a `Multiplier` of 0.001,
    stop doing so.
  - If bands have descriptions, the last one described as `geoid_undulation`,
    `vertical_offset`, `hydroid_height` or `ellipsoidal_height_offset` is read.
    A grid with descriptions but no such band is refused with `ErrUnsupported`,
    as PROJ refuses it, also if it has only one band. If it is a geoid grid of
    your own, describe its band as `geoid_undulation`, and it reads, in PROJ
    too. Horizontal grids used to read as if they held heights. Without
    descriptions, the first band is read, as before.
  - Nodata is compared as a float32. Nodes with a nodata value such as
    -88.8888, which no float32 equals, used to read as heights.
  - A file of several grids, and a grid with a negative y scale, which PROJ and
    GDAL put at different places, are refused with `ErrUnsupported`.
  - A grid with metadata about a band, such as its scale, that geotiff-go
    cannot read is refused with `ErrUnsupported` too, although PROJ reads it.
    One byte that is not UTF-8 is enough. Write the metadata in UTF-8, and the
    grid reads.

  The other vertical grids on the CDN read as before.
- A compound WKT whose horizontal CRS is invalid returns the error of that CRS,
  not `ErrUnsupported`
  ([#27](https://github.com/solomonsealed/geodesy-go/issues/27)). A compound
  PROJJSON does so since v0.1.1.
- A PROJ string with a parameter that is not finite, such as `+x_0=inf`, does
  not parse ([#23](https://github.com/solomonsealed/geodesy-go/issues/23)).
- A code that `RegisterCRS` maps to itself, or to a code that leads back to
  it, is an error where it is resolved
  ([#26](https://github.com/solomonsealed/geodesy-go/issues/26)).
  `ParseCRS` and `CRSFromCode` used to end the process with a stack
  overflow.
- A scale factor given with Lambert Conformal Conic (2SP) in WKT or PROJJSON
  is ignored, whatever its value, as in PROJ
  ([#34](https://github.com/solomonsealed/geodesy-go/issues/34)). It used to
  be applied, without an error. A standard parallel that is not given is now
  0, as in PROJ; without the second, the method used to be read as 1SP. With
  neither, `Forward` and `Inverse` now fail with `ErrInvalidProjection`, as
  PROJ fails. ESRI's `Lambert_Conformal_Conic`, the `+k_0` of PROJ strings and
  every CRS in PROJ's database read as before. EPSG:6200 (deprecated),
  EPSG:6201, EPSG:6202 and EPSG:6966 (NAD27 / Michigan) need their factor of
  1.0000382. A definition that names their method
  `Lambert_Conformal_Conic_2SP`, as GDAL 2.4 did, is now up to 18.3 m from
  them, as in PROJ. ESRI's method name keeps the factor.
- An ellipsoid or a scale factor that PROJ refuses no longer projects
  ([#25](https://github.com/solomonsealed/geodesy-go/issues/25)). A
  semi-major axis or radius that is not positive, an inverse flattening of
  1 or less (WKT's and PROJJSON's 0 is still a sphere), a flattening below
  0 or from 1, a semi-minor axis of 0 or less or above the semi-major one,
  and a WKT or PROJJSON unit of 0 that the horizontal coordinates depend on
  are errors. A scale factor that is not positive reads, and its
  transformations fail with `ErrInvalidProjection`, also where the
  projection sets its own, as UTM does. Only a WKT or PROJJSON Transverse
  Mercator with a negative factor and no false easting or northing still
  projects, as in PROJ (ESRI:102470, a South African Lo grid). `+proj=merc
  +a=-6378137` used to mirror every coordinate, and `+k_0=0` to put every
  point at the false origin. `+f=0` is now a sphere beside `+b`, as in PROJ;
  it used to be ignored there. Beside `+ellps` and `+datum` that holds only for
  strings that are read as `proj` reads them (see the next note).
- A PROJ string is read as the CRS that `cs2cs`, `projinfo` and pyproj read
  in it ([#36](https://github.com/solomonsealed/geodesy-go/issues/36)). It
  used to be read as the projection that `proj` and `cct` set up. No string
  that PROJ writes for a CRS in its database changes. These do:
  - `+proj=lcc` with `+lat_1` and neither `+lat_0` nor `+lat_2` has 0 for
    both. They used to be `+lat_1`, 3,560 km away for `+lat_1=33`.
  - The sign of `+lat_ts` gives the pole of a polar `+proj=stere`, also
    against `+lat_0`: `+lat_0=-90 +lat_ts=70` is at the North Pole.
  - `+datum` brings its own ellipsoid, also beside another `+ellps`. Beside
    either, `+f`, `+es` and `+e` are ignored, and so is `+rf` beside an
    `+ellps` that PROJ defines by its semi-minor axis, such as `clrk66`.
    `+a` beside `+datum=NAD27` keeps the datum's flattening.
  - A string without an ellipsoid is on WGS 84, not GRS 1980: 0.1 mm in a
    northing. Its `Datum` is `World Geodetic System 1984`, not empty, so
    `NewTransformer` takes it to a WGS 84 CRS without a shift, as `cs2cs`
    does. It used to fail with `ErrUnsupported`.
  - `Forward` and `Inverse` fail with `ErrInvalidProjection` for `+proj=utm`
    without `+zone`, for a polar `+proj=stere` with both `+lat_ts` and a `+k_0`
    other than 1, and for `+proj=cea` with a `+k_0` above 1.
  - An ellipsoid's shape without its size does not parse, such as `+f=0`
    without `+a`, `+ellps` or `+datum`. That error wraps no sentinel. A
    `+datum` that PROJ does not know beside `+ellps`, and a `+ellps` or
    `+datum` without a value, are refused with `ErrUnsupported`. `proj`
    refuses all of these too.

  A string with a parameter that projections read and its CRS has no place for
  is still read as `proj` reads it, as in PROJ. Such parameters are `+over`,
  `+lon_wrap`, `+R_A`, `+z_0`, `+lat_0` with `+proj=merc` and `+k_0` with
  `+proj=laea`, for example. The PROJ string in a WKT1 `EXTENSION["PROJ4"]` is
  still read as a projection too. In both, `+a` beside an ellipsoid that PROJ
  defines by its semi-minor axis now keeps the flattening, and `+f=0` beside
  `+ellps` or `+datum`, which v0.1.1 ignored, is a sphere. What fails or does
  not parse above does so there too, except that in an `EXTENSION` a polar
  `+proj=stere` with `+lat_ts` and `+k_0`, and `+proj=cea` with a `+k_0` above
  1, still project.

  `String` and `Projection` now give a polar `+proj=stere` that is read as a
  projection a `+lat_ts` on the side of its pole, and no `+k_0` that it ignores.
  So its string is read back as the same CRS. PROJ has no such string for
  `+proj=cea` with a `+k_0` above 1: the one that `String` gives fails.

  For the coordinates of `proj`, give `+lat_0` the value of `+lat_1`, `+lat_ts`
  the sign of `+lat_0`, and the ellipsoid as `+a` with its shape. For the
  strings that now fail, give `+zone`, or leave out the `+k_0` that a polar
  `+proj=stere` ignored. There is no such string for `+proj=cea`.
- A scale factor in WKT2 and PROJJSON is multiplied by its unit, as in PROJ
  ([#32](https://github.com/solomonsealed/geodesy-go/issues/32)). The unit
  used to be ignored, so a factor of 999600 parts per million put every point
  a million times too far from the false origin, without an error. This
  changes EPSG:6996 and EPSG:6997 (NAD83(2011) / San Francisco CS13,
  deprecated) read from WKT2 or PROJJSON. EPSG gives their factor of 1.000007
  in parts per million, and they now put their whole area within 0.2 m of the
  false origin, as in PROJ. `Inverse` of the coordinates in existing data now
  fails with `ErrOutsideDomain`, or, within 17 m of the central meridian,
  gives a wrong position without an error, as in PROJ. The definitions of
  EPSG:7131 and EPSG:7132, which replace the two, read such data as before.
- A WKT2 compound CRS whose vertical CRS is in a `BOUNDCRS`, as PROJ writes
  one bound to a geoid grid, gives its `VerticalDatum` and `VerticalUnits`, as
  its WKT1 and PROJJSON do
  ([#38](https://github.com/solomonsealed/geodesy-go/issues/38)). Both used to
  be empty, without an error. `frame.Inspect` refused such a CRS because it
  had no vertical CRS, and with the vertical datum in `Overrides` took heights
  in feet for metres if the horizontal CRS was in metres. It now reads the CRS
  as it reads the WKT1: NAVD88 heights go through GEOID18, whichever grid the
  CRS names.

## Release verification

The commands are below, under v0.1.0. On commit `f9036fb`, CI passed.
`projgrid`'s live tests matched PROJ 9.7.1's `cct` and `cs2cs` to 5e-10 m on
the g2018u0, EGM2008 and HT2 grids and 5.3e-8 m on the survey. `TestCRSCodes`
matched pyproj 3.8.0 (PROJ 9.8.1, numpy 2.5.4, Python 3.14.7) on every
built-in code.

# v0.1.1

## Fixes

- PROJJSON with a bare `NaN`, `Infinity` or `-Infinity` parses
  ([#19](https://github.com/solomonsealed/geodesy-go/issues/19)). A number
  that is not finite, one of those or one beyond float64 such as `1e400`,
  is refused with an error naming it where the CRS would take it (an
  ellipsoid, prime meridian, unit, parameter or id), and ignored elsewhere.
  A `1e400` semi-major axis or false easting used to give a CRS whose
  eastings were all infinite, without an error. A compound PROJJSON whose
  horizontal component is invalid now returns that component's error, not
  `ErrUnsupported`.

# v0.1.0

## Highlights

- Read CRSs from EPSG codes, WKT1, WKT2, PROJJSON and PROJ strings, and
  project with 15 of PROJ's projections. The code and its tests come from
  geozarr-go, which can alias these types.
- Shift between NAD83(2011), ITRF2008, ITRF2014, ITRF2020 and WGS 84's G1762,
  G2139 and G2296 realizations at a coordinate epoch, through the steps PROJ
  chooses.
- Shift heights through vertical grids as PROJ's `vgridshift` does. Grids
  come from a `GridSource`; `projgrid` reads PROJ's GeoTIFF grids from a
  directory or the CDN. A missing grid fails with `ErrGridNotFound`.
- `frame` reads a survey's frame from LAS WKT and moves its points into a
  target frame: NAD83(2011) with NAVD88 heights to WGS 84 (G2296) with
  EGM2008 heights matches PROJ 9.7.1 to 0.1 µm. The code comes from
  geographyart-go's `frame` package, without its world grid.
- What geodesy-go can't represent is refused, not approximated: a prime
  meridian other than Greenwich, PROJ's `R_V`, `R_a` and other spheres taken
  from the ellipsoid, and WKT or PROJJSON nested more than 64 levels deep.
- Requires Go 1.26. The root module has no dependencies; `projgrid` requires
  geotiff-go v0.1.1 and zarr-go v0.3.0.

## Known issues

- PROJJSON with a bare `NaN` or `Infinity` is refused
  ([#19](https://github.com/solomonsealed/geodesy-go/issues/19)).

## Release verification

Run the offline checks and the live comparisons on the release commit:

```sh
./scripts/check
(cd projgrid && GOWORK=off GEODESY_PROJ=1 go test -run Live -count=1 -v .)
GOWORK=off GEODESY_PYTHON=.venv/bin/python go test ./consistency/ -count=1 -v
```

Keep the PROJ version the live run reports, and the pyproj versions
`TestOracleVersions` logs. Before tagging, have `projgrid` require the
release commit of the root module, then tag the root (`v0.1.0`) and
`projgrid` (`projgrid/v0.1.0`).

For v0.1.0, on commit `4e66480`: CI passed. `projgrid`'s live tests matched
PROJ 9.7.1's `cct` and `cs2cs` to 5e-10 m on the g2018u0 and EGM2008 grids
and 5.3e-8 m on the survey. `TestCRSCodes` matched pyproj 3.8.0 (PROJ 9.8.1,
numpy 2.5.4, Python 3.14.7) on every built-in code.
