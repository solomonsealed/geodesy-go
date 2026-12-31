package geodesy_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

func TestProjStringNonFinite(t *testing.T) {
	for _, param := range []string{
		"+a=NaN", "+b=Inf", "+rf=-Inf", "+f=NaN", "+R=Inf",
		"+x_0=inf", "+y_0=-inf", "+lon_0=NaNd", "+lat_0=Infd",
		"+to_meter=NaN", "+to_meter=NaN/1", "+to_meter=1/Inf",
		"+to_meter=1e308/1e-308", "+to_meter=-1/2",
	} {
		t.Run(param, func(t *testing.T) {
			key, _, _ := strings.Cut(param, "=")
			if _, err := geo.ParseProjString("+proj=merc " + param); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("ParseProjString(%q): %v, want error naming %s", param, err, key)
			}
		})
	}
}

// PROJ gives infinite coordinates to a point it could not transform, and fails
// when it is given one back:
//
//	echo "inf 0" | cs2cs EPSG:3413 EPSG:4326
//	#  *	* 0.000
//
// So does Inverse, in every projection. It refuses -Inf too, where PROJ gives a
// pole in some.
func TestInverseInfinite(t *testing.T) {
	inf := math.Inf(1)
	for _, def := range []string{
		"+proj=tmerc +lon_0=9", "+proj=utm +zone=33", "+proj=lcc +lat_1=49 +lat_2=44 +lat_0=46.5 +lon_0=3", "+proj=merc", "+proj=webmerc",
		"+proj=stere +lat_0=90 +lat_ts=70 +lon_0=-45", "+proj=stere +lat_0=-90", "+proj=stere +lat_0=52", "+proj=stere +lat_0=0", "+proj=ups", "+proj=sterea +lat_0=52",
		"+proj=aea +lat_1=29.5 +lat_2=45.5 +lat_0=23", "+proj=laea +lat_0=90", "+proj=laea +lat_0=52", "+proj=laea +lat_0=0", "+proj=geos +h=35785831",
		"+proj=sinu", "+proj=cea +lat_ts=30", "+proj=eqc", "+proj=ob_tran +o_proj=longlat +o_lon_p=0 +o_lat_p=39.25",
	} {
		for _, ellipsoid := range []string{" +datum=WGS84", " +R=6371007.181"} {
			c, err := geo.ParseProjString(def + ellipsoid)
			if err != nil {
				t.Fatal(err)
			}
			if c.Err() != nil {
				continue // UTM and UPS on a sphere
			}
			for _, p := range [][2]float64{{inf, 0}, {0, inf}, {inf, inf}, {-inf, 0}, {0, -inf}, {-inf, -inf}, {inf, -inf}, {-inf, inf}} {
				if lon, lat, err := c.Inverse(p[0], p[1]); !errors.Is(err, geo.ErrOutsideDomain) {
					t.Errorf("%s%s: Inverse(%v, %v) = %v, %v, %v, want ErrOutsideDomain", def, ellipsoid, p[0], p[1], lon, lat, err)
				}
			}
		}
	}
	wgs84, err := geo.ParseCRS("EPSG:4326")
	if err != nil {
		t.Fatal(err)
	}
	if lon, lat, err := wgs84.Inverse(inf, 0); lon != inf || lat != 0 || err != nil {
		t.Errorf("EPSG:4326: Inverse(+Inf, 0) = %v, %v, %v, want the coordinates as they are", lon, lat, err)
	}
}
