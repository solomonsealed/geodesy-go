package geodesy

import (
	"context"
	"errors"
	"fmt"
)

// ErrGridNotFound is wrapped by errors for a grid a GridSource does not
// have: a geoid model that is not installed, or not on the CDN. A height
// that needs the grid is refused, never left unshifted.
var ErrGridNotFound = errors.New("geodesy: grid not found")

// A GridSource reads vertical grids by name, as PROJ names its grid files
// ("us_noaa_g2018u0.tif" for GEOID18, say). This package does no I/O: the
// projgrid module reads PROJ's GeoTIFF grids from a directory or the PROJ
// CDN, and GridMap holds grids in memory. Implementations must be safe for
// concurrent use.
type GridSource interface {
	// VerticalGrid returns the nodes of the named grid that points within
	// opts interpolate between, or the whole grid if opts is nil. It
	// returns an error wrapping ErrGridNotFound if there is no grid of
	// that name, and one wrapping ErrOutsideDomain if the grid does not
	// cover opts. It can block on I/O, and stops when ctx is done.
	VerticalGrid(ctx context.Context, name string, opts *VerticalGridOptions) (*VerticalGrid, error)
}

// A GridMap is a GridSource of grids in memory, by name: GTX files read
// with ReadGTX, say. It returns whole grids, whatever the options; a nil
// GridMap has none.
type GridMap map[string]*VerticalGrid

// VerticalGrid returns the grid of that name.
func (m GridMap) VerticalGrid(ctx context.Context, name string, _ *VerticalGridOptions) (*VerticalGrid, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g, ok := m[name]
	if !ok || g == nil {
		return nil, fmt.Errorf("%w: %s", ErrGridNotFound, name)
	}
	return g, nil
}
