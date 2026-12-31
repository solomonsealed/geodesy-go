package geodesy

import (
	"maps"
	"math"
	"strings"
)

// sameCRS reports whether two CRSs are the same, approximating GDAL's
// IsSame (and rasterio's CRS equality): the same authority code, or
// without codes, the same name and definition. EPSG:4326 and OGC:CRS84,
// for one, are not the same.
func sameCRS(a, b *CRS) bool {
	switch {
	case a == b:
		return true
	case a == nil || b == nil:
		return false
	case a.Code != "" || b.Code != "":
		return strings.EqualFold(a.Code, b.Code)
	}
	return a.Name == b.Name && a.sameDefinition(b)
}

// sameDefinition reports whether String gives both CRSs the same PROJ string.
// It compares what String writes and writes nothing, because TransformCoords
// asks for every point.
func (c *CRS) sameDefinition(o *CRS) bool {
	switch {
	case c.projName != o.projName, c.ell.a != o.ell.a, c.rf != o.rf, c.rf == 0 && c.ell.es != o.ell.es, c.toMeter != o.toMeter, c.over != o.over:
		return false
	case c.pp != nil && o.pp != nil && c.pp.lam0 != o.pp.lam0:
		return false // two zones, say: the maps show it too, but take longer
	}
	// Not ==, because String tells -0 from 0.
	same := func(x, y float64) bool { return math.Float64bits(x) == math.Float64bits(y) }
	return maps.EqualFunc(c.params, o.params, same) && maps.Equal(c.strs, o.strs)
}

// TransformCoords transforms coordinates from one CRS to another, through
// their geographic coordinates (without datum shifts: see NewTransformer).
// CRSs with the same code, or without codes the same name and definition,
// return the coordinates as they are.
func TransformCoords(from, to *CRS, x, y float64) (float64, float64, error) {
	if sameCRS(from, to) {
		return x, y, nil
	}
	lon, lat, err := from.Inverse(x, y)
	if err != nil {
		return 0, 0, err
	}
	return to.Forward(lon, lat)
}
