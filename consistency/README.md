# Consistency with pyproj

`TestCRSCodes` checks that geodesy-go and pyproj (PROJ) read every built-in
CRS code the same way, in every form pyproj writes it: the code, WKT1, ESRI
WKT1, WKT2 2015 and 2019, PROJJSON and the PROJ string. Points of each CRS's
area of use go from its geographic CRS to the CRS and back, as
`Transformer.from_crs(crs.geodetic_crs, crs, always_xy=True)` transforms
them, and must agree to 1e-6 m (1e-9° for geographic coordinates). PROJ is
built with fused multiply-adds and Go projects with its own code, so they
differ in the last bits.

The test and its recording come from geozarr-go's `TestCRSCodes`, at commit
`771f2739a883e3021adf4bed58f81a1f10e20b99`, without its CF grid mappings,
which stay in geozarr-go. The recording keeps geozarr-go's answers to the
requests this test makes (5487 of its 6940), keyed by a hash of each request.
`TestOracleVersions` checks that they were made with the versions
`requirements.txt` pins: pyproj 3.8.0, with PROJ 9.8.1.

The other comparisons with PROJ are beside the code they check, with the
`cs2cs`, `cct` and `projinfo` commands that give their answers, and need no
Python.

## Running

Without `GEODESY_PYTHON`, the test replays the recording, in a second:

```sh
go test ./consistency/
```

Live, against pyproj (geozarr-go's recordings were made on arm64 macOS, and
live runs belong there):

```sh
python3.13 -m venv .venv
.venv/bin/pip install -r consistency/requirements.txt
GEODESY_PYTHON=.venv/bin/python go test ./consistency/
```

Re-record after changing the test, the built-in codes or the pins, by adding
`-geodesy.record` to the last command. `-geodesy.seed=S` changes the random
points of a live run.

## Generators

`crs_epsg_table.go` comes from `gen_epsg.py` (`go generate` runs it, with the
`.venv` above), and `testdata/crs_meta.json.gz` from `gen_crs_meta.py`, which
also needs rasterio, rioxarray and xarray at the versions geozarr-go's
`consistency/requirements.txt` pins.

## Where Go and PROJ differ on purpose

- **PROJ writes an EPSG parameter name into its own ESRI WKT of EPSG:3410
  and ignores it reading it back**, so pyproj projects that form with a
  standard parallel of 0 instead of 30. Go reads what the WKT says.
- **A CRS that PROJ reads but cannot project with** (exact UTM parameters on
  a sphere, say) also reads in Go, and its transformations fail with
  `ErrInvalidProjection` (`CRS.Err`).
