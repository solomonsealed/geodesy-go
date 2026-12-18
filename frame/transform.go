package frame

import (
	"context"
	"fmt"
	"math"
	"slices"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// The PROJ grid files of the geoid models, as the PROJ CDN names them.
const (
	// GridGEOID18 gives NAD83(2011) ellipsoidal height minus NAVD88 height
	// over the contiguous United States, at 1 arc-minute.
	GridGEOID18 = "us_noaa_g2018u0.tif"
	// GridEGM2008 at 2.5 arc-minutes gives WGS 84 ellipsoidal height minus
	// EGM2008 height.
	GridEGM2008 = "us_nga_egm08_25.tif"
	// GridEGM96 at 15 arc-minutes.
	GridEGM96 = "us_nga_egm96_15.tif"
)

// nad83 is NAD83(2011) as geodesy names its datum.
const nad83 = "NAD83 (National Spatial Reference System 2011)"

// targetFrames are the datums a Target can name, as geodesy names them: the
// realizations of WGS 84 and the ITRFs it shifts NAD83(2011) to, in which a
// WGS84 source is taken to be already.
var targetFrames = []string{
	"World Geodetic System 1984 (G1762)",
	"World Geodetic System 1984 (G2139)",
	"World Geodetic System 1984 (G2296)",
	"International Terrestrial Reference Frame 2008",
	"International Terrestrial Reference Frame 2014",
	"International Terrestrial Reference Frame 2020",
}

// A Target is the frame a Transformer moves points into. A Target without
// a CRS is refused.
type Target struct {
	// CRS gives the target's coordinates: projected, or longitude and
	// latitude. Its Datum names the horizontal frame as geodesy names it: a
	// realization of WGS 84 ("World Geodetic System 1984 (G2296)") or an
	// ITRF ("International Terrestrial Reference Frame 2020"). The WGS 84
	// ensemble, which EPSG:4326 and EPSG:32610 are on, is not a frame a
	// shift reaches: name a realization in a copy of the CRS.
	CRS *geodesy.CRS
	// Vertical is what heights are measured from: EGM2008, EGM96, or
	// Ellipsoidal for heights above the CRS's ellipsoid.
	Vertical Vertical
	// Epoch is the coordinate epoch, a decimal year (2020.0): the
	// time-dependent datum shift is applied at it.
	Epoch float64
}

// checkTarget refuses a target this package can't shift to.
func checkTarget(t Target) error {
	switch {
	case t.CRS == nil:
		return fmt.Errorf("%w: a target without a CRS", ErrUnknownFrame)
	case !slices.Contains(targetFrames, t.CRS.Datum):
		return fmt.Errorf("%w: target datum %q", ErrUnknownFrame, t.CRS.Datum)
	}
	return nil
}

// A Box is an area in longitude and latitude, in degrees.
type Box struct{ West, South, East, North float64 }

// A Transformer moves points from a source's CRS into a target: x and y in
// the target CRS's units (degrees for longitude and latitude), z in metres
// above the target's vertical datum. It is safe for concurrent use.
type Transformer struct {
	src      *Source
	dst      Target
	from, to *geodesy.CRS           // the source's and target's longitude and latitude
	shift    *geodesy.Transformer   // the datum shift, nil if the source is in the target's frame
	vert     *geodesy.VerticalShift // the source's geoid, nil for ellipsoidal heights
	out      *geodesy.VerticalShift // the target's geoid, nil for ellipsoidal heights
}

// NewTransformer returns a transformer for points within a box, which sets
// the windows of the geoid grids it reads from grids. A grid grids does not
// have fails with an error wrapping geodesy.ErrGridNotFound; a source or
// target it can't place, with one wrapping ErrUnknownFrame.
func NewTransformer(ctx context.Context, src *Source, dst Target, area Box, grids geodesy.GridSource) (*Transformer, error) {
	if err := checkTarget(dst); err != nil {
		return nil, err
	}
	t := &Transformer{src: src, dst: dst, from: src.CRS.Geographic(), to: dst.CRS.Geographic()}
	switch src.Datum {
	case WGS84:
		t.from.Datum = t.to.Datum
	case NAD83_2011, NAD83_CSRS:
		t.from.Datum = nad83
		var err error
		if t.shift, err = geodesy.NewTransformer(t.from, t.to); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: datum %q", ErrUnknownFrame, src.Datum)
	}
	// A margin for the datum shift and for points just outside the box.
	opts := &geodesy.VerticalGridOptions{West: area.West - 0.05, South: area.South - 0.05, East: area.East + 0.05, North: area.North + 0.05}
	var err error
	if t.out, err = geoid(ctx, grids, dst.Vertical, opts, true); err != nil {
		return nil, err
	}
	if src.Vertical == dst.Vertical {
		t.vert = t.out
	} else if t.vert, err = geoid(ctx, grids, src.Vertical, opts, false); err != nil {
		return nil, err
	}
	return t, nil
}

// geoid reads the grid of a vertical datum's geoid, as a shift from heights
// above it to ellipsoidal heights: nil for ellipsoidal heights. A target's
// geoid must be on WGS 84, whose realizations and the ITRFs it is taken to
// be on.
func geoid(ctx context.Context, grids geodesy.GridSource, v Vertical, opts *geodesy.VerticalGridOptions, target bool) (*geodesy.VerticalShift, error) {
	var name string
	switch v {
	case EGM2008:
		name = GridEGM2008
	case EGM96:
		name = GridEGM96
	case NAVD88:
		if target {
			return nil, fmt.Errorf("%w: target heights in NAVD88, whose geoid is on NAD83(2011)", ErrUnknownFrame)
		}
		name = GridGEOID18
	case Ellipsoidal:
		return nil, nil
	default:
		return nil, fmt.Errorf("%w: vertical datum %q", ErrUnknownFrame, v)
	}
	g, err := grids.VerticalGrid(ctx, name, opts)
	if err != nil {
		return nil, fmt.Errorf("frame: %s heights: %w", v, err)
	}
	return &geodesy.VerticalShift{Grids: []*geodesy.VerticalGrid{g}, Multiplier: 1}, nil
}

// Target returns the target points are moved into.
func (t *Transformer) Target() Target { return t.dst }

// Point moves one point. Heights in the source's unit become metres. A
// point outside the geoid grids' windows, or where they have no data, fails
// with an error wrapping geodesy.ErrOutsideDomain.
func (t *Transformer) Point(x, y, z float64) (tx, ty, tz float64, err error) {
	lon, lat, h, err := t.LonLat(x, y, z)
	if err != nil {
		return 0, 0, 0, err
	}
	tx, ty, err = t.dst.CRS.Forward(lon, lat)
	if err != nil {
		return 0, 0, 0, err
	}
	return tx, ty, h, nil
}

// LonLat moves one point to the target's frame without projecting it:
// longitude and latitude (degrees) on the target CRS's ellipsoid, and metres
// above the target's vertical datum.
func (t *Transformer) LonLat(x, y, z float64) (lon, lat, height float64, err error) {
	lon, lat, err = t.src.CRS.Inverse(x, y)
	if err != nil {
		return 0, 0, 0, err
	}
	h := z * t.src.ZToMetre
	if t.vert != nil {
		// The ellipsoidal height in the source's datum: h = H + N.
		if h, err = t.vert.Forward(lon, lat, h); err != nil {
			return 0, 0, 0, err
		}
	}
	if t.shift != nil {
		if lon, lat, h, err = t.shift.Transform(lon, lat, h, t.dst.Epoch); err != nil {
			return 0, 0, 0, err
		}
	}
	if t.out != nil {
		// The height above the target's geoid: H = h - N.
		if h, err = t.out.Inverse(lon, lat, h); err != nil {
			return 0, 0, 0, err
		}
	}
	return lon, lat, h, nil
}

// A Rect is a box in a CRS's own units, edges included.
type Rect struct{ MinX, MinY, MaxX, MaxY float64 }

// Holds reports whether a point is in the box.
func (r Rect) Holds(x, y float64) bool {
	return x >= r.MinX && x <= r.MaxX && y >= r.MinY && y <= r.MaxY
}

// reachMargin is metres added around a target box before Reach takes it back
// to the source. What it covers is far smaller: the boundary bulging between
// its samples, under a millimetre for a box 100 km across, and heights moving
// the datum shift, about a millimetre at 4 km.
const reachMargin = 5

// Reach returns a box in the source's CRS that holds every point Point moves
// into a box of the target CRS, given in its units (metres for the targets
// it is meant for: Reach's margin is 5 m), so that callers can skip the rest
// without moving them. It takes the box's boundary back to the source, and
// fails if a position there doesn't come back where it started.
func (t *Transformer) Reach(xmin, ymin, xmax, ymax float64) (Rect, error) {
	xmin, ymin, xmax, ymax = xmin-reachMargin, ymin-reachMargin, xmax+reachMargin, ymax+reachMargin
	r := Rect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	const n = 64
	for i := 0; i <= n; i++ {
		for j := 0; j <= n; j++ {
			if i != 0 && i != n && j != 0 && j != n {
				continue
			}
			x := xmin + (xmax-xmin)*float64(i)/n
			y := ymin + (ymax-ymin)*float64(j)/n
			sx, sy, err := t.back(x, y)
			if err != nil {
				return Rect{}, err
			}
			lon, lat, err := t.src.CRS.Inverse(sx, sy)
			if err != nil {
				return Rect{}, err
			}
			lon, lat, err = t.shiftedAt0(lon, lat)
			if err != nil {
				return Rect{}, err
			}
			zx, zy, err := t.dst.CRS.Forward(lon, lat)
			if err != nil {
				return Rect{}, err
			}
			if math.Hypot(zx-x, zy-y) > 0.01 {
				return Rect{}, fmt.Errorf("frame: (%.2f, %.2f) in the target comes back from the source at (%.2f, %.2f)", x, y, zx, zy)
			}
			r.MinX, r.MaxX = min(r.MinX, sx), max(r.MaxX, sx)
			r.MinY, r.MaxY = min(r.MinY, sy), max(r.MaxY, sy)
		}
	}
	return r, nil
}

// back takes a position in the target to the source's CRS, at height 0.
func (t *Transformer) back(x, y float64) (float64, float64, error) {
	lon, lat, err := t.dst.CRS.Inverse(x, y)
	if err != nil {
		return 0, 0, err
	}
	// The shift is almost the same everywhere nearby, so subtracting it
	// converges at once.
	slon, slat := lon, lat
	for range 3 {
		glon, glat, err := t.shiftedAt0(slon, slat)
		if err != nil {
			return 0, 0, err
		}
		slon, slat = slon-(glon-lon), slat-(glat-lat)
	}
	return t.src.CRS.Forward(slon, slat)
}

// shiftedAt0 moves a position in the source's datum, at ellipsoidal height
// 0, to the target's frame, as LonLat does.
func (t *Transformer) shiftedAt0(lon, lat float64) (float64, float64, error) {
	if t.shift == nil {
		return lon, lat, nil
	}
	lon, lat, _, err := t.shift.Transform(lon, lat, 0, t.dst.Epoch)
	return lon, lat, err
}

// DatumShift returns how far the target's frame moves a position in a datum,
// near a longitude and latitude, in a CRS's units: add it to a raster's
// transform in that datum and the raster sits in the target's frame. It
// changes by well under a millimetre across a scene's few kilometres. Only
// the target's datum and epoch matter, not its CRS's projection.
func DatumShift(d Datum, crs *geodesy.CRS, lon, lat float64, dst Target) (dx, dy float64, err error) {
	if err := checkTarget(dst); err != nil {
		return 0, 0, err
	}
	switch d {
	case WGS84:
		return 0, 0, nil
	case NAD83_2011, NAD83_CSRS:
	default:
		return 0, 0, fmt.Errorf("%w: datum %q", ErrUnknownFrame, d)
	}
	from := crs.Geographic()
	from.Datum = nad83
	shift, err := geodesy.NewTransformer(from, dst.CRS.Geographic())
	if err != nil {
		return 0, 0, err
	}
	x0, y0, err := crs.Forward(lon, lat)
	if err != nil {
		return 0, 0, err
	}
	lon2, lat2, _, err := shift.Transform(lon, lat, 0, dst.Epoch)
	if err != nil {
		return 0, 0, err
	}
	x1, y1, err := crs.Forward(lon2, lat2)
	if err != nil {
		return 0, 0, err
	}
	return x1 - x0, y1 - y0, nil
}

// SourceBox returns the longitude and latitude box of a box in a CRS,
// densified along its edges. It ignores the datum shift, which is metres:
// callers that select by it add a margin.
func SourceBox(crs *geodesy.CRS, minX, minY, maxX, maxY float64) (Box, error) {
	b := Box{West: math.Inf(1), South: math.Inf(1), East: math.Inf(-1), North: math.Inf(-1)}
	const n = 16
	for i := 0; i <= n; i++ {
		for j := 0; j <= n; j++ {
			if i != 0 && i != n && j != 0 && j != n {
				continue
			}
			x := minX + (maxX-minX)*float64(i)/n
			y := minY + (maxY-minY)*float64(j)/n
			lon, lat, err := crs.Inverse(x, y)
			if err != nil {
				return Box{}, err
			}
			b.West, b.East = min(b.West, lon), max(b.East, lon)
			b.South, b.North = min(b.South, lat), max(b.North, lat)
		}
	}
	return b, nil
}
