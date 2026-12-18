// Package geodesy transforms coordinates as PROJ does, in pure Go: map
// projections, datum shifts between reference frames at a coordinate epoch,
// and heights through geoid grids.
//
// A CRS is read from an authority code, WKT (1 and 2), PROJJSON or a PROJ
// string, and projects as PROJ does, for the projections the package
// implements (see CRS). Its Datum and VerticalDatum name its datums as PROJ
// names them, however the definition spells them.
//
// A Transformer shifts between NAD83(2011), ITRF2008, ITRF2014, ITRF2020
// and the G1762, G2139 and G2296 realizations of WGS 84 with the EPSG
// dataset's time-dependent Helmert transformations, at the coordinates'
// epoch, through the steps PROJ chooses. A VerticalShift shifts heights with
// geoid grids, as PROJ's vgridshift does. Grids come from a GridSource: this
// package does no I/O, and the projgrid module reads PROJ's GeoTIFF grids
// from a directory or the PROJ CDN. A grid a GridSource does not have fails
// with ErrGridNotFound.
//
// Package frame moves a survey's points into a target frame, from the WKT a
// LAS file carries: its horizontal datum, vertical datum and units.
//
// Everything is checked against PROJ: the tests record the cs2cs, cct and
// projinfo commands they compare with, and the consistency directory
// compares every built-in CRS with pyproj.
//
// The package needs only the standard library and builds for js/wasm and
// wasip1/wasm. CRSs, Transformers, VerticalGrids and VerticalShifts are not
// changed by their methods, so they are safe for concurrent use while
// nothing sets their fields.
package geodesy
