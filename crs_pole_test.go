package geodesy_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// A pole comes back from the coordinates Forward gives it, whatever the centre
// of the projection or its standard parallel. The inverses take the arc sine of
// 1 for it, and rounding can take that past 1. PROJ 9.9.0 (pyproj 3.8.0) fails
// for some of these definitions too: on WGS 84, for 24 in laea, 17 in stere, 24
// in sterea and 28 in cea.
func TestPoleComesBack(t *testing.T) {
	for _, def := range []string{
		"+proj=laea +lat_0=%d +lon_0=10", "+proj=stere +lat_0=%d +lon_0=10", "+proj=sterea +lat_0=%d +lon_0=10", "+proj=cea +lat_ts=%d +lon_0=10",
	} {
		for _, ellipsoid := range []string{" +datum=WGS84", " +ellps=bessel", " +R=6371007.181"} {
			lost, first := 0, ""
			for lat0 := -89; lat0 <= 89; lat0++ {
				c, err := geo.ParseProjString(fmt.Sprintf(def, lat0) + ellipsoid)
				if err != nil {
					t.Fatal(err)
				}
				back := true
				for _, lat := range []float64{-90, 90} {
					for lon := -180.0; lon < 180; lon += 30 {
						x, y, err := c.Forward(lon, lat)
						if err != nil {
							t.Fatal(err)
						}
						if _, got, err := c.Inverse(x, y); err != nil || math.Abs(got-lat) > 1e-5 {
							back = false
							if first == "" {
								first = fmt.Sprintf("with %d, (%v, %v) is at (%v, %v), and comes back at %v, %v", lat0, lon, lat, x, y, got, err)
							}
						}
					}
				}
				if !back {
					lost++
				}
			}
			if lost > 0 {
				t.Errorf(def+"%s: a pole does not come back for %d of 179; %s", 0, ellipsoid, lost, first)
			}
		}
	}

	// Points off the map still fail:
	//
	//	echo "0 40000000" | cs2cs EPSG:3035 EPSG:4326
	//	#  *	* inf
	for _, c := range []struct {
		code string
		x, y float64
	}{{"EPSG:3035", 0, 4e7}, {"EPSG:6933", 0, 7342231}} {
		crs, err := geo.ParseCRS(c.code)
		if err != nil {
			t.Fatal(err)
		}
		if lon, lat, err := crs.Inverse(c.x, c.y); !errors.Is(err, geo.ErrOutsideDomain) {
			t.Errorf("%s: (%v, %v) comes back at %v, %v, %v, want ErrOutsideDomain", c.code, c.x, c.y, lon, lat, err)
		}
	}
}
