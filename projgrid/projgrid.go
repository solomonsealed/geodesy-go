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
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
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
// again costs nothing; they are never evicted. It also keeps the tiles that it
// read last, up to 16 MB, so another window in them costs no request. Callers
// who want the same at the same time share one read. It is a
// geodesy.GridSource, and safe for concurrent use.
//
// A Source opens a file once and takes it to stay as it is. Make a new Source
// to read a grid that was replaced.
//
// In a Cloudflare Worker, give each request a Source of its own. A request
// there must not wait for the I/O of another one, or it never gets an answer,
// and callers who share a read wait for the one who reads.
type Source struct {
	st      zarr.Store
	grids   cache[string, *grid]
	windows cache[window, *geodesy.VerticalGrid]
	tiles   cache[window, *zarr.NDArray] // the pixels of whole tiles
}

// keptBytes is how much a Source keeps of the tiles it has read: 64 tiles of
// PROJ's grids, which have 256 × 256 pixels of 4 bytes.
const keptBytes = 16 << 20

// New returns a Source reading grids from st.
func New(st zarr.Store) *Source {
	size := func(pixels *zarr.NDArray) int { return len(pixels.Data) }
	return &Source{st: st, tiles: cache[window, *zarr.NDArray]{limit: keptBytes, size: size}}
}

// A window is the columns [c0, c1) and the rows [r0, r1) of a grid.
type window struct {
	grid           string
	c0, c1, r0, r1 int
}

func (w window) String() string { return w.grid } // for the errors of a cache

// A grid is an open file that holds one vertical grid.
type grid struct {
	name                   string
	img                    *geotiff.Image
	band                   int
	scale, offset          float64 // a height is a pixel times scale, plus offset
	lon0, lat0, dlon, dlat float64 // the node of the first column and row, and the spacing
}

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
// The values are those PROJ's vgridshift reads: a pixel times the scale of
// its band, plus the band's offset, whatever the unit. Both come from the
// file's metadata, and not from its location tags, where GDAL reads them for
// one band with a vertical CRS. The pixels are those of the first band or, if
// bands have descriptions, of the last one described as geoid_undulation,
// vertical_offset, hydroid_height or ellipsoidal_height_offset.
//
// The grid must be a north-up grid of longitude and latitude. If its GeoKeys
// say otherwise, or geotiff-go does not accept them, the error wraps
// geodesy.ErrUnsupported; without GeoKeys it is taken to be one, as in PROJ.
// A file with descriptions but no such band wraps it too, and so does one
// that holds several grids, or one with a negative y scale, which PROJ and
// GDAL read differently. So does one with metadata about a band, such as its
// scale, that geotiff-go cannot read: one byte that is not UTF-8 is enough. A
// grid the store does not have wraps geodesy.ErrGridNotFound; an area it does
// not cover wraps geodesy.ErrOutsideDomain.
func (s *Source) VerticalGrid(ctx context.Context, name string, opts *geodesy.VerticalGridOptions) (*geodesy.VerticalGrid, error) {
	g, err := s.grids.get(ctx, name, func() (*grid, error) { return s.open(ctx, name) })
	if err != nil {
		return nil, err
	}
	c0, c1, r0, r1 := opts.Window(g.lon0, g.lat0, g.dlon, g.dlat, g.img.Width(), g.img.Height())
	if c0 >= c1 || r0 >= r1 {
		return nil, fmt.Errorf("%w: [%v, %v] × [%v, %v] is outside grid %s", geodesy.ErrOutsideDomain, opts.West, opts.East, opts.South, opts.North, name)
	}
	w := window{name, c0, c1, r0, r1}
	return s.windows.get(ctx, w, func() (*geodesy.VerticalGrid, error) { return s.read(ctx, g, w) })
}

// open opens the file of a grid. It refuses one that it would not read as PROJ
// does.
func (s *Source) open(ctx context.Context, name string) (*grid, error) {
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
	// geotiff-go gives no items for metadata that it cannot read. A scale, an
	// offset or a description in it would be ignored without an error.
	if t, ok := img.Tag(geotiff.TagGDALMetadata); ok && len(img.MetadataItems()) == 0 && bandItem.MatchString(t.Text()) {
		return nil, fmt.Errorf("%w: geotiff-go cannot read the metadata of grid %s, which has to be GDAL's XML in UTF-8", geodesy.ErrUnsupported, name)
	}
	band, ok := heightBand(img)
	if !ok {
		return nil, fmt.Errorf("%w: no band of grid %s is described as heights, such as geoid_undulation", geodesy.ErrUnsupported, name)
	}
	// Not img.Scale and img.Offset: for one band with a vertical CRS they read
	// the location tags, as GDAL does, and PROJ does not.
	scale, offset := 1.0, 0.0
	for role, v := range map[string]*float64{"scale": &scale, "offset": &offset} {
		for _, item := range img.MetadataItems() {
			if item.Sample != band || !strings.EqualFold(item.Role, role) {
				continue
			}
			if *v, err = strconv.ParseFloat(strings.TrimSpace(item.Value), 64); err != nil {
				return nil, fmt.Errorf("%w: the %s of grid %s is %q", geodesy.ErrUnsupported, role, name, item.Value)
			}
			break
		}
	}
	// PROJ reads a point from the innermost of a file's grids around it.
	for _, other := range f.Images()[1:] {
		if _, ok := other.Transform(); ok {
			return nil, fmt.Errorf("%w: %s holds several grids", geodesy.ErrUnsupported, name)
		}
	}
	// With a negative y scale, PROJ takes the first row for the southernmost.
	// Transform, like GDAL, takes it for the northernmost all the same.
	if t, ok := img.Tag(geotiff.TagModelPixelScale); ok {
		if size := t.Floats(); len(size) > 1 && size[1] < 0 {
			return nil, fmt.Errorf("%w: grid %s has a negative y scale", geodesy.ErrUnsupported, name)
		}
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
	return &grid{name, img, band, scale, offset, lon0, lat0, dlon, dlat}, nil
}

// read reads a window of a grid.
func (s *Source) read(ctx context.Context, g *grid, w window) (*geodesy.VerticalGrid, error) {
	nd, err := s.pixels(ctx, g, w)
	if err != nil {
		return nil, err
	}
	// Most grids hold float32, and a whole one can be large: Float64s would take
	// twice its memory.
	pixel := func(i int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(nd.Data[4*i:]))) }
	if nd.DataType.Name != "float32" {
		all, err := nd.Float64s()
		if err != nil {
			return nil, fmt.Errorf("projgrid: grid %s: %w", g.name, err)
		}
		pixel = func(i int) float64 { return all[i] }
	}
	// PROJ compares nodata as a float32, with the pixel and then with the
	// value, so a pixel whose value is the nodata value has no data either.
	nodata, hasNodata := g.img.NoData()
	values := make([]float32, nd.Len())
	for i := range values {
		p := pixel(i)
		v := float32(p)
		if !hasNodata || v != float32(nodata) {
			v = float32(p*g.scale + g.offset)
		}
		if hasNodata && v == float32(nodata) {
			v = float32(math.NaN())
		}
		values[i] = v
	}
	v, err := geodesy.NewVerticalGrid(g.lon0+float64(w.c0)*g.dlon, g.lat0+float64(w.r0)*g.dlat, g.dlon, g.dlat, w.c1-w.c0, w.r1-w.r0, values)
	if err != nil {
		return nil, fmt.Errorf("projgrid: grid %s: %w", g.name, err)
	}
	return v, nil
}

// pixels returns the pixels of a window. geotiff-go fetches and decodes whole
// tiles in any case, so pixels reads the tiles that the window is in and keeps
// them for other windows, unless they are more than a Source keeps.
func (s *Source) pixels(ctx context.Context, g *grid, w window) (*zarr.NDArray, error) {
	read := func(w window) (*zarr.NDArray, error) {
		nd, err := g.img.Read(ctx, geotiff.Window{Col: w.c0, Row: w.r0, Width: w.c1 - w.c0, Height: w.r1 - w.r0}, &geotiff.ReadOptions{Bands: []int{g.band}})
		if err != nil {
			if ctx.Err() == nil {
				s.grids.drop(g.name) // the file may be another one by now: open it again the next time
			}
			return nil, fmt.Errorf("projgrid: grid %s: %w", g.name, err)
		}
		return nd, nil
	}
	tw, th := g.img.TileSize()
	t := window{w.grid, w.c0 / tw * tw, min((w.c1+tw-1)/tw*tw, g.img.Width()), w.r0 / th * th, min((w.r1+th-1)/th*th, g.img.Height())}
	width, height := t.c1-t.c0, t.r1-t.r0
	if t == w || width*height > keptBytes/max(1, g.img.BitsPerSample()/8) {
		return read(w)
	}
	tiles, err := s.tiles.get(ctx, t, func() (*zarr.NDArray, error) { return read(t) })
	if err != nil {
		return nil, err
	}
	size := tiles.DataType.Size
	data := make([]byte, 0, (w.r1-w.r0)*(w.c1-w.c0)*size)
	for row := w.r0 - t.r0; row < w.r1-t.r0; row++ {
		data = append(data, tiles.Data[(row*width+w.c0-t.c0)*size:(row*width+w.c1-t.c0)*size]...)
	}
	return &zarr.NDArray{Shape: []uint64{1, uint64(w.r1 - w.r0), uint64(w.c1 - w.c0)}, DataType: tiles.DataType, Data: data}, nil
}

// bandItem matches an item of a GDAL_METADATA tag with a value for one band,
// such as its scale, offset or description.
var bandItem = regexp.MustCompile(`sample="[^>]*>[^<]`)

// heightBand returns the band of a grid that PROJ's vgridshift reads: the
// last one described as heights, or the first if no band has a description.
// It returns false if there are descriptions, but only of other things, such
// as latitude_offset: PROJ refuses such a grid.
func heightBand(img *geotiff.Image) (band int, ok bool) {
	described := false
	for _, item := range img.MetadataItems() {
		if item.Name != "DESCRIPTION" || item.Sample < 0 || item.Sample >= img.Bands() {
			continue
		}
		described = true
		switch item.Value {
		case "geoid_undulation", "vertical_offset", "hydroid_height", "ellipsoidal_height_offset":
			band, ok = max(band, item.Sample), true
		}
	}
	return band, ok || !described
}
