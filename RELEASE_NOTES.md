# v0.1.0 release notes (draft)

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
