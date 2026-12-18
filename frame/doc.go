// Package frame moves a survey's coordinates into a target frame as PROJ
// does: a time-dependent datum shift at the target's coordinate epoch, and
// heights through the geoid grids of their vertical datums.
//
// A source names its horizontal CRS, its datum, its vertical datum and its
// units. Inspect reads them from a CRS's WKT, as LAS 1.4 files carry it. A
// Transformer applies the datum shift and the geoid grids, in pure Go, with
// geodesy's Transformer and VerticalShift. What it can't place, it refuses:
// a datum shift guessed wrong is a metre and a half of error in Seattle,
// and nothing downstream would notice. A geoid grid that is missing fails
// with geodesy.ErrGridNotFound, where PROJ would fall back to leaving the
// heights unshifted.
package frame
