package geodesy

import "strings"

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
	return a.Name == b.Name && a.String() == b.String()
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
