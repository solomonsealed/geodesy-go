package geodesy

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
)

// A VerticalGrid is a grid of vertical offsets in metres, such as a geoid
// model's heights of the geoid above the ellipsoid, at nodes regularly
// spaced in longitude and latitude: a grid of PROJ's vgridshift. Grids
// are large (GEOID18 and EGM2008 are tens to hundreds of megabytes), and
// are read from a GTX file (ReadGTX) or from a GridSource, in windows, or
// made from values (NewVerticalGrid). A VerticalGrid is not changed after
// it is made, so it is safe for concurrent use.
type VerticalGrid struct {
	// The extent as PROJ's ExtentAndRes holds it, in radians: the outer
	// nodes, and their spacing.
	west, south, east, north float64
	resX, resY               float64
	width, height            int
	values                   []float32 // row by row from the south; NaN at nodes without data
	largest                  float64   // the largest magnitude in a GTX grid, whose values have a limit (see ReadGTX); 0 in other grids
}

// NewVerticalGrid returns a grid of width × height values (metres), given
// row by row: the value at column i and row j lies at longitude
// lon0 + i·dlon and latitude lat0 + j·dlat. dlat (or dlon) is negative for
// rows from the north, as GeoTIFF stores them. NaN marks nodes without
// data.
func NewVerticalGrid(lon0, lat0, dlon, dlat float64, width, height int, values []float32) (*VerticalGrid, error) {
	return newVerticalGrid(lon0, lat0, dlon, dlat, width, height, slices.Clone(values))
}

// newVerticalGrid is NewVerticalGrid for values that the grid can keep. It puts
// them in the order of its rows and columns.
func newVerticalGrid(lon0, lat0, dlon, dlat float64, width, height int, values []float32) (*VerticalGrid, error) {
	switch {
	case width <= 0 || height <= 0 || len(values) != width*height:
		return nil, fmt.Errorf("geodesy: %d values for a %d × %d vertical grid", len(values), width, height)
	case dlon == 0 || dlat == 0 || math.IsNaN(dlon+dlat+lon0+lat0) || math.IsInf(dlon+dlat+lon0+lat0, 0):
		return nil, fmt.Errorf("geodesy: invalid vertical grid spacing %v, %v from (%v, %v)", dlon, dlat, lon0, lat0)
	}
	if dlon < 0 {
		lon0, dlon = lon0+dlon*float64(width-1), -dlon
		for row := range slices.Chunk(values, width) {
			slices.Reverse(row)
		}
	}
	if dlat < 0 {
		lat0, dlat = lat0+dlat*float64(height-1), -dlat
		for j := range height / 2 {
			a, b := values[j*width:(j+1)*width], values[(height-1-j)*width:(height-j)*width]
			for i := range a {
				a[i], b[i] = b[i], a[i]
			}
		}
	}
	g := &VerticalGrid{width: width, height: height, values: values}
	g.west, g.south = lon0*degToRad, lat0*degToRad
	g.east, g.north = (lon0+dlon*float64(width-1))*degToRad, (lat0+dlat*float64(height-1))*degToRad
	g.resX, g.resY = dlon*degToRad, dlat*degToRad
	return g, nil
}

// gtxPiece is how many values ReadGTX reads at a time.
const gtxPiece = 1 << 14

// ReadGTX reads a grid in the GTX format of NOAA's VDatum, which PROJ reads
// too (egm96_15.gtx, say). As PROJ does, it moves a grid that starts at
// 180°E or beyond by 360°, and takes -88.8888 for missing data, and values
// beyond ±1000 m. That limit applies after the Multiplier of a VerticalShift,
// so a grid in millimetres, such as VERTCON's, can hold more than 1000. Value
// has no multiplier and takes the values for metres.
//
// 9999 is missing data with any Multiplier. VERTCON marks the nodes without
// data with it, which PROJ shifts by 9.999 m.
//
// It reads the values 64 KiB at a time and makes room for them as they
// arrive, so a file shorter than its header claims fails with
// io.ErrUnexpectedEOF having allocated in proportion to what it holds, not
// to what the header claims.
func ReadGTX(r io.Reader) (*VerticalGrid, error) {
	var h struct {
		Lat0, Lon0, DLat, DLon float64
		Rows, Cols             int32
	}
	if err := binary.Read(r, binary.BigEndian, &h); err != nil {
		return nil, fmt.Errorf("geodesy: GTX header: %w", err)
	}
	if h.Rows <= 0 || h.Cols <= 0 || int64(h.Rows)*int64(h.Cols) > 1<<31 || !(h.Lon0 >= -360 && h.Lon0 <= 360) || !(h.Lat0 >= -90 && h.Lat0 <= 90) || !(h.DLat > 0) || !(h.DLon > 0) {
		return nil, fmt.Errorf("geodesy: invalid GTX header %+v", h)
	}
	if h.Lon0 >= 180 {
		h.Lon0 -= 360
	}
	// The header's size is only a claim. The room for the values grows fourfold as
	// they arrive, in steps that end at the claim: reading a grid then takes a
	// quarter more memory than the grid.
	n := int(h.Rows) * int(h.Cols)
	room := n
	for room > gtxPiece {
		room = (room + 3) / 4
	}
	piece := make([]byte, 4*min(n, gtxPiece))
	largest := 0.0
	values := make([]float32, 0, room)
	for len(values) < n {
		if len(values) == cap(values) {
			grown := make([]float32, len(values), min(n, 4*cap(values)))
			copy(grown, values)
			values = grown
		}
		b := piece[:4*min(cap(values)-len(values), gtxPiece)]
		if k, err := io.ReadFull(r, b); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("geodesy: GTX values: %d of the header's %d × %d nodes: %w", len(values)+k/4, h.Cols, h.Rows, err)
		}
		for i := 0; i < len(b); i += 4 {
			v := math.Float32frombits(binary.BigEndian.Uint32(b[i:]))
			if v == -88.8888 || v == 9999 {
				v = float32(math.NaN())
			} else if a := math.Abs(float64(v)); a > largest {
				largest = a
			}
			values = append(values, v)
		}
	}
	g, err := newVerticalGrid(h.Lon0, h.Lat0, h.DLon, h.DLat, int(h.Cols), int(h.Rows), values)
	if err != nil {
		return nil, err
	}
	g.largest = largest
	return g, nil
}

// VerticalGridOptions limit the nodes of a grid that are read: those that
// points within West, South, East and North (degrees) interpolate between,
// unless all are 0. Longitudes may use either the -180–180 or 0–360
// convention, regardless of the grid's longitudes. An east below west
// crosses the longitude seam.
type VerticalGridOptions struct {
	West, South, East, North float64
}

// Window returns the columns [colStart, colStop) and rows [rowStart,
// rowStop) of the nodes of a grid that points in the area interpolate
// between: a grid of width × height nodes, the node of column i and row j
// at longitude lon0 + i·dlon and latitude lat0 + j·dlat (degrees). A global
// grid's window across its seam takes every column, so that points between
// the last node and the first interpolate. The window is empty
// (colStart >= colStop or rowStart >= rowStop) if the area is outside the
// grid. A nil or zero o selects every node.
func (o *VerticalGridOptions) Window(lon0, lat0, dlon, dlat float64, width, height int) (colStart, colStop, rowStart, rowStop int) {
	if o == nil || *o == (VerticalGridOptions{}) {
		return 0, width, 0, height
	}
	span := func(a, b, origin, res float64, n int) (int, int) {
		i, j := (a-origin)/res, (b-origin)/res
		if math.IsNaN(i) || math.IsNaN(j) {
			return n, 0 // no nodes, on every platform
		}
		start, stop := math.Floor(math.Min(i, j)), math.Floor(math.Max(i, j))+2
		return int(math.Max(0, math.Min(start, float64(n)))), int(math.Max(0, math.Min(stop, float64(n))))
	}
	west, east := o.West, o.East
	global := math.Abs(dlon)*float64(width) >= 360-1e-8
	if global {
		// A global grid: the box's longitudes from the grid's first, or
		// all of them across its seam.
		first := math.Min(lon0, lon0+dlon*float64(width-1))
		west = first + math.Mod(math.Mod(west-first, 360)+360, 360)
		east = first + math.Mod(math.Mod(east-first, 360)+360, 360)
		if east < west || o.East-o.West >= 360 {
			west, east = first, first+360
		}
		colStart, colStop = span(west, east, lon0, dlon, width)
		if colStart == 0 || colStop == width {
			// Points between the last node and the first interpolate across
			// the seam.
			colStart, colStop = 0, width
		}
	} else {
		// A regional grid can use either longitude convention too. Check
		// each equivalent interval, just as contains and value allow a
		// point's longitude to be shifted by 360°.
		if east < west {
			east += 360
		}
		colStart = width
		for _, shift := range []float64{-360, 0, 360} {
			start, stop := span(west+shift, east+shift, lon0, dlon, width)
			if start < stop {
				colStart, colStop = min(colStart, start), max(colStop, stop)
			}
		}
	}
	rowStart, rowStop = span(o.South, o.North, lat0, dlat, height)
	return colStart, colStop, rowStart, rowStop
}

// fullWorld reports whether the grid goes all around the world, as PROJ's
// ExtentAndRes::fullWorldLongitude.
func (g *VerticalGrid) fullWorld() bool {
	return g.east-g.west+g.resX >= 2*math.Pi-1e-10
}

// contains reports whether the grid covers a point (radians), as PROJ's
// isPointInExtent.
func (g *VerticalGrid) contains(lam, phi float64) bool {
	if !(phi >= g.south && phi <= g.north) {
		return false
	}
	if g.fullWorld() {
		return true
	}
	if lam < g.west {
		lam += 2 * math.Pi
	} else if lam > g.east {
		lam -= 2 * math.Pi
	}
	return lam >= g.west && lam <= g.east
}

// rounding is how far outside a grid a point still has the value at its edge, in
// radians: 6 µm. The outer nodes of a window can come out 1e-14 inside its area.
// PROJ allows as much for a latitude beyond a pole (PJ_EPS_LAT).
const rounding = 1e-12

// snap returns the point of the grid that a point outside it (radians) is within
// rounding of, if there is one.
func (g *VerticalGrid) snap(lam, phi float64) (l, p float64, ok bool) {
	p = min(max(phi, g.south), g.north)
	if !(math.Abs(p-phi) <= rounding) {
		return 0, 0, false
	}
	if g.fullWorld() {
		return lam, p, !math.IsNaN(lam)
	}
	for _, turn := range [...]float64{0, 2 * math.Pi, -2 * math.Pi} {
		l = min(max(lam+turn, g.west), g.east)
		if math.Abs(l-turn-lam) <= rounding {
			return l, p, true
		}
	}
	return 0, 0, false
}

// Bounds returns the longitudes and latitudes (degrees) of the grid's
// outer nodes.
func (g *VerticalGrid) Bounds() (west, south, east, north float64) {
	return g.west * radToDeg, g.south * radToDeg, g.east * radToDeg, g.north * radToDeg
}

// Value returns the grid's value at a longitude and latitude (degrees),
// interpolated bilinearly between the four nodes around it as PROJ's
// vgridshift interpolates (read_vgrid_value): of those with data, weighted
// by their share. It wraps ErrOutsideDomain outside the grid, by more than the
// 6 µm that allow for rounding, or where none of the four has data. In a grid
// of the whole world, longitudes whole turns apart have the same value, also
// if its last column repeats its first, where PROJ can be a column off.
func (g *VerticalGrid) Value(lon, lat float64) (float64, error) {
	return g.value(lon*degToRad, lat*degToRad, 1)
}

// value returns the grid's value at a point (radians), from the nodes that
// have data in a shift with this multiplier.
func (g *VerticalGrid) value(lam, phi, multiplier float64) (float64, error) {
	if math.IsNaN(lam) || math.IsNaN(phi) || !g.contains(lam, phi) {
		l, p, ok := g.snap(lam, phi)
		if !ok {
			return 0, &domainError{lam * radToDeg, phi * radToDeg, "(%v, %v) is outside the vertical grid"}
		}
		lam, phi = l, p
	}
	x := (lam - g.west) * (1 / g.resX)
	switch {
	case (lam < g.west || lam > g.east) && g.fullWorld():
		// A full turn is as many columns as the grid has, or fewer if its
		// last ones repeat its first. Half a column allows for a rounded
		// spacing.
		turn := float64(g.width)
		if n := 2 * math.Pi / g.resX; turn-n > 0.5 {
			turn = n
		}
		x = math.Mod(math.Mod(x+turn, turn)+turn, turn)
	case lam < g.west:
		x = (lam + 2*math.Pi - g.west) * (1 / g.resX)
	case lam > g.east:
		x = (lam - 2*math.Pi - g.west) * (1 / g.resX)
	}
	y := (phi - g.south) * (1 / g.resY)
	// x is NaN for an infinite longitude. As an integer that is 0 in wasm and on
	// arm64, and the smallest one on amd64, so it is refused before.
	if !(x >= 0 && x < float64(g.width) && y >= 0) {
		return 0, &domainError{lam * radToDeg, phi * radToDeg, "(%v, %v) is outside the vertical grid"}
	}
	ix, iy := int(x), min(int(y), g.height-1)
	x, y = x-float64(ix), y-float64(iy)
	ix2, iy2 := ix+1, min(iy+1, g.height-1)
	if ix2 >= g.width {
		ix2 = g.width - 1
		if g.fullWorld() {
			ix2 = 0
		}
	}
	xy := x * y
	// Most grids hold no value beyond the limit of GTX, and then no node does.
	limited := math.Abs(g.largest*multiplier) > 1000
	var value, total float64
	valid := 0
	for _, n := range [4]struct {
		i, j int
		w    float64
	}{{ix, iy, 1 - x - y + xy}, {ix2, iy, x - xy}, {ix, iy2, y - xy}, {ix2, iy2, xy}} {
		v := float64(g.values[n.j*g.width+n.i])
		if !math.IsNaN(v) && !(limited && math.Abs(v*multiplier) > 1000) {
			value += v * n.w
			total += n.w
			valid++
		}
	}
	switch {
	case valid == 0 || total == 0:
		return 0, &domainError{lam * radToDeg, phi * radToDeg, "no vertical grid data at (%v, %v)"}
	case valid < 4:
		value /= total
	}
	return value, nil
}

// A VerticalShift is PROJ's vgridshift: it adds Multiplier times the value
// of a grid to heights, from the first of Grids that covers a point. A
// geoid model's heights of the geoid above the ellipsoid N, with
// Multiplier 1, take heights above the geoid H to ellipsoidal heights
// h = H + N (GEOID18 from NAVD88 to NAD83(2011) heights, say), and back.
// Heights are in metres. A point no grid covers, or in a cell without data,
// fails with ErrOutsideDomain; with no Grids, every point does.
type VerticalShift struct {
	Grids      []*VerticalGrid
	Multiplier float64
}

// Forward returns the height z at a longitude and latitude (degrees),
// shifted.
func (s *VerticalShift) Forward(lon, lat, z float64) (float64, error) {
	d, err := s.shift(lon, lat)
	return z + d, err
}

// Inverse returns the height z at a longitude and latitude (degrees),
// shifted back.
func (s *VerticalShift) Inverse(lon, lat, z float64) (float64, error) {
	d, err := s.shift(lon, lat)
	return z - d, err
}

func (s *VerticalShift) shift(lon, lat float64) (float64, error) {
	lam, phi := lon*degToRad, lat*degToRad
	for _, g := range s.Grids {
		if g.contains(lam, phi) {
			v, err := g.value(lam, phi, s.Multiplier)
			return s.Multiplier * v, err
		}
	}
	// No grid has the point, but one may end just beside it.
	for _, g := range s.Grids {
		if l, p, ok := g.snap(lam, phi); ok {
			v, err := g.value(l, p, s.Multiplier)
			return s.Multiplier * v, err
		}
	}
	return 0, &domainError{lon, lat, "(%v, %v) is outside the vertical grids"}
}
