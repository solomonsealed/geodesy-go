// Command cropgrids writes the geoid grid fixtures of geodesy-go's tests:
// windows of PROJ's GEOID18 and EGM2008 grids around Seattle, as GTX files,
// node for node.
//
//	go run ./internal/cmd/cropgrids -grids DIR -out ../testdata
//
// DIR holds us_noaa_g2018u0.tif and us_nga_egm08_25.tif from
// https://cdn.proj.org; without -grids they are read from the CDN.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	geodesy "github.com/solomonsealed/geodesy-go"
	"github.com/solomonsealed/geodesy-go/projgrid"
	geotiff "github.com/solomonsealed/geotiff-go"
	zarr "github.com/solomonsealed/zarr-go"
	"github.com/solomonsealed/zarr-go/httpstore"
)

// The area the fixtures cover: the Seattle area, with King County's survey
// (frame's tests) and the points of the acceptance test.
var area = geodesy.VerticalGridOptions{West: -123, South: 47, East: -121.5, North: 48.2}

var fixtures = []struct{ grid, out string }{
	{"us_noaa_g2018u0.tif", "us_noaa_g2018u0_seattle.gtx"},
	{"us_nga_egm08_25.tif", "us_nga_egm08_25_seattle.gtx"},
}

func main() {
	grids := flag.String("grids", "", "directory of PROJ's grids (default: the CDN)")
	out := flag.String("out", "testdata", "directory to write the GTX files to")
	flag.Parse()
	var st zarr.Store = zarr.NewLocalStoreReadOnly(*grids)
	if *grids == "" {
		var err error
		if st, err = httpstore.New(projgrid.CDN, &http.Client{Timeout: time.Minute}); err != nil {
			log.Fatal(err)
		}
	}
	for _, f := range fixtures {
		if err := crop(context.Background(), st, f.grid, filepath.Join(*out, f.out)); err != nil {
			log.Fatal(err)
		}
	}
}

// crop writes the nodes of a grid that points in the area interpolate
// between, as projgrid reads them, in NOAA's GTX format: the south-west
// node, the spacing and the size, then the values row by row from the
// south, big-endian, with -88.8888 for nodes without data.
func crop(ctx context.Context, st zarr.Store, name, path string) error {
	f, err := geotiff.Open(ctx, st, name, nil)
	if err != nil {
		return err
	}
	img := f.Main()
	gt, ok := img.Transform()
	if !ok || gt[2] != 0 || gt[4] != 0 || gt[5] >= 0 {
		return fmt.Errorf("%s: not a north-up grid", name)
	}
	lon0, lat0, dlon, dlat := gt[0]+gt[1]/2, gt[3]+gt[5]/2, gt[1], gt[5]
	c0, c1, r0, r1 := area.Window(lon0, lat0, dlon, dlat, img.Width(), img.Height())
	w := geotiff.Window{Col: c0, Row: r0, Width: c1 - c0, Height: r1 - r0}
	nd, err := img.Read(ctx, w, &geotiff.ReadOptions{Bands: []int{0}})
	if err != nil {
		return err
	}
	vals, err := nd.Float64s()
	if err != nil {
		return err
	}
	nodata, hasNodata := img.NoData()
	// The window's south-west node, and its rows from the south.
	west, south := lon0+float64(c0)*dlon, lat0+float64(r1-1)*dlat
	values := make([]float32, 0, len(vals))
	for j := w.Height - 1; j >= 0; j-- {
		for _, v := range vals[j*w.Width : (j+1)*w.Width] {
			if hasNodata && v == nodata || math.IsNaN(v) {
				v = -88.8888
			}
			values = append(values, float32(v))
		}
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	hdr := struct {
		Lat0, Lon0, DLat, DLon float64
		Rows, Cols             int32
	}{south, west, -dlat, dlon, int32(w.Height), int32(w.Width)}
	if err := binary.Write(out, binary.BigEndian, hdr); err != nil {
		return err
	}
	if err := binary.Write(out, binary.BigEndian, values); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	fmt.Printf("%s: %d × %d nodes of %s from (%v, %v), %v° by %v°\n", path, w.Width, w.Height, name, west, south, dlon, -dlat)
	return nil
}
