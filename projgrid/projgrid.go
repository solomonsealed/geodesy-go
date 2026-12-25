// Package projgrid reads PROJ's GeoTIFF grids as geodesy vertical grids:
// from a directory of them, or from the PROJ CDN (https://cdn.proj.org).
// The grids are tiled, so a window of one costs a few small ranged reads,
// not the whole file.
//
// It is a module of its own so that geodesy-go itself needs nothing beyond
// the standard library: this one requires geotiff-go and zarr-go.
package projgrid

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"sync"
	"time"

	geodesy "github.com/solomonsealed/geodesy-go"
	geotiff "github.com/solomonsealed/geotiff-go"
	"github.com/solomonsealed/geotiff-go/geokeys"
	zarr "github.com/solomonsealed/zarr-go"
	"github.com/solomonsealed/zarr-go/httpstore"
)

// CDN is where PROJ publishes its grids.
const CDN = "https://cdn.proj.org/"

// A Source reads vertical grids from the GeoTIFF files in a zarr-go store,
// by their names in it. It keeps the windows it has read, so a window read
// again costs nothing; they are never evicted. It is a geodesy.GridSource,
// and safe for concurrent use.
type Source struct {
	st    zarr.Store
	cache sync.Map // name and window -> *geodesy.VerticalGrid
}

// New returns a Source reading grids from st.
func New(st zarr.Store) *Source { return &Source{st: st} }

// Open returns a Source reading grids from a local directory of PROJ's grid
// files if dir is not empty, or else from the CDN, with a timeout of a
// minute for each request.
func Open(dir string) (*Source, error) {
	if dir != "" {
		return New(zarr.NewLocalStoreReadOnly(dir)), nil
	}
	st, err := httpstore.New(CDN, &http.Client{Timeout: 60 * time.Second})
	if err != nil {
		return nil, err
	}
	return New(st), nil
}

// VerticalGrid reads the nodes of the named grid ("us_noaa_g2018u0.tif")
// that points within opts interpolate between, or the whole grid if opts
// is nil. The nodes are the centres of the GeoTIFF's pixels, as PROJ takes
// them, and pixels equal to its nodata value are nodes without data. A file
// that says neither PixelIsPoint nor PixelIsArea is taken to give the
// coordinates of centres, as in PROJ. One that GDAL or geotiff-go wrote
// without a CRS gives those of corners, and is read half a cell off: give it
// its CRS first.
//
// The grid must be a north-up grid of longitude and latitude. If its GeoKeys
// say otherwise, or geotiff-go does not accept them, the error wraps
// geodesy.ErrUnsupported; without GeoKeys it is taken to be one, as in PROJ.
// A grid the store does not have wraps geodesy.ErrGridNotFound; an area it
// does not cover wraps geodesy.ErrOutsideDomain.
func (s *Source) VerticalGrid(ctx context.Context, name string, opts *geodesy.VerticalGridOptions) (*geodesy.VerticalGrid, error) {
	f, err := geotiff.Open(ctx, s.st, name, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s: %w", geodesy.ErrGridNotFound, name, err)
	}
	if err != nil {
		return nil, fmt.Errorf("projgrid: grid %s: %w", name, err)
	}
	img := f.Main()
	keys := img.GeoKeys()
	if _, ok := img.Tag(geotiff.TagGeoKeyDirectory); ok && keys == nil {
		return nil, fmt.Errorf("%w: geotiff-go does not accept the GeoKeys of grid %s", geodesy.ErrUnsupported, name)
	}
	crs := keys.CRS() // the zero CRS without GeoKeys
	if keys != nil && crs.Model != geokeys.ModelGeographic {
		return nil, fmt.Errorf("%w: grid %s is not on longitude and latitude", geodesy.ErrUnsupported, name)
	}
	gt, ok := img.Transform()
	if !ok || gt[2] != 0 || gt[4] != 0 {
		return nil, fmt.Errorf("%w: grid %s has no north-up transform", geodesy.ErrUnsupported, name)
	}
	// The node of column i and row j: the centre of its pixel, whether the
	// file says PixelIsPoint or PixelIsArea (Transform gives corners). In a
	// file that says neither, PROJ takes the coordinates for those of centres;
	// Transform, like GDAL, takes them for those of corners.
	lon0, lat0, dlon, dlat := gt[0]+gt[1]/2, gt[3]+gt[5]/2, gt[1], gt[5]
	if crs.Raster != geokeys.RasterPixelIsPoint && crs.Raster != geokeys.RasterPixelIsArea {
		lon0, lat0 = gt[0], gt[3]
	}
	c0, c1, r0, r1 := opts.Window(lon0, lat0, dlon, dlat, img.Width(), img.Height())
	if c0 >= c1 || r0 >= r1 {
		return nil, fmt.Errorf("%w: [%v, %v] × [%v, %v] is outside grid %s", geodesy.ErrOutsideDomain, opts.West, opts.East, opts.South, opts.North, name)
	}
	key := fmt.Sprintf("%s|%d|%d|%d|%d", name, c0, c1, r0, r1)
	if g, ok := s.cache.Load(key); ok {
		return g.(*geodesy.VerticalGrid), nil
	}
	w := geotiff.Window{Col: c0, Row: r0, Width: c1 - c0, Height: r1 - r0}
	nd, err := img.Read(ctx, w, &geotiff.ReadOptions{Bands: []int{0}})
	if err != nil {
		return nil, fmt.Errorf("projgrid: grid %s: %w", name, err)
	}
	vals, err := nd.Float64s()
	if err != nil {
		return nil, fmt.Errorf("projgrid: grid %s: %w", name, err)
	}
	nodata, hasNodata := img.NoData()
	values := make([]float32, w.Width*w.Height)
	for i := range values {
		v := vals[i]
		if hasNodata && v == nodata {
			v = math.NaN()
		}
		values[i] = float32(v)
	}
	g, err := geodesy.NewVerticalGrid(lon0+float64(c0)*dlon, lat0+float64(r0)*dlat, dlon, dlat, w.Width, w.Height, values)
	if err != nil {
		return nil, fmt.Errorf("projgrid: grid %s: %w", name, err)
	}
	actual, _ := s.cache.LoadOrStore(key, g)
	return actual.(*geodesy.VerticalGrid), nil
}
