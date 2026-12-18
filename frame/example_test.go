package frame_test

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/solomonsealed/geodesy-go"
	"github.com/solomonsealed/geodesy-go/frame"
)

func ExampleNewTransformer() {
	ctx := context.Background()
	// A survey in NAD83(2011) / UTM zone 10N with NAVD88 heights in metres.
	// Inspect reads the same from the WKT of a LAS file.
	utm, err := geodesy.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	if err != nil {
		panic(err)
	}
	src := &frame.Source{CRS: utm, Datum: frame.NAD83_2011, Vertical: frame.NAVD88, ZToMetre: 1}

	// The target: longitude and latitude in WGS 84 (G2296), with EGM2008
	// heights, at epoch 2020.0.
	wgs84, err := geodesy.ParseProjString("+proj=longlat +ellps=WGS84")
	if err != nil {
		panic(err)
	}
	wgs84.Datum = "World Geodetic System 1984 (G2296)"
	dst := frame.Target{CRS: wgs84, Vertical: frame.EGM2008, Epoch: 2020.0}

	// GEOID18 and EGM2008 around Seattle. The projgrid module reads PROJ's
	// GeoTIFF grids from a directory or the PROJ CDN instead.
	grids := geodesy.GridMap{}
	for name, file := range map[string]string{
		frame.GridGEOID18: "../testdata/us_noaa_g2018u0_seattle.gtx",
		frame.GridEGM2008: "../testdata/us_nga_egm08_25_seattle.gtx",
	} {
		f, err := os.Open(file)
		if err != nil {
			panic(err)
		}
		g, err := geodesy.ReadGTX(f)
		f.Close()
		if err != nil {
			panic(err)
		}
		grids[name] = g
	}

	seattle := frame.Box{West: -122.5, South: 47.4, East: -122.1, North: 47.75}
	t, err := frame.NewTransformer(ctx, src, dst, seattle, grids)
	if err != nil {
		panic(err)
	}
	lon, lat, h, err := t.Point(550000, 5274000, 30)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%.9f %.9f %.3f\n", lon, lat, h)

	// Without GEOID18, the heights are refused.
	_, err = frame.NewTransformer(ctx, src, dst, seattle, geodesy.GridMap{frame.GridEGM2008: grids[frame.GridEGM2008]})
	fmt.Println(errors.Is(err, geodesy.ErrGridNotFound))
	// Output:
	// -122.334640510 47.617477533 28.804
	// true
}
