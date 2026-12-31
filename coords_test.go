package geodesy_test

import (
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// TransformCoords, and a Transformer whose datum shift is null, ask for every
// point whether the CRSs are the same. That allocates nothing, whatever they
// were read from.
func TestTransformCoordsAllocs(t *testing.T) {
	parse := func(def, datum string) *geo.CRS {
		c, err := geo.ParseCRS(def)
		if err != nil {
			t.Fatal(err)
		}
		c.Datum = datum
		return c
	}
	const lcc = "+proj=lcc +lat_1=49 +lat_2=44 +lat_0=46.5 +x_0=700000 +y_0=6600000 +ellps=GRS80"
	for _, tc := range []struct{ name, from, to string }{
		{"codes", "EPSG:32633", "EPSG:3035"},
		{"a code and a PROJ string", "EPSG:32633", lcc + " +lon_0=3"},
		{"two projections", "+proj=utm +zone=33 +datum=WGS84", lcc + " +lon_0=3"},
		{"two zones", "+proj=utm +zone=33 +datum=WGS84", "+proj=utm +zone=32 +datum=WGS84"},
		{"two standard parallels", lcc + " +lon_0=3", "+proj=lcc +lat_1=48 +lat_2=44 +lat_0=46.5 +lon_0=3 +x_0=700000 +y_0=6600000 +ellps=GRS80"},
		{"the same twice", lcc + " +lon_0=3", lcc + " +lon_0=3"},
	} {
		from := parse(tc.from, "International Terrestrial Reference Frame 2020")
		to := parse(tc.to, "World Geodetic System 1984 (G2296)")
		shift, err := geo.NewTransformer(from, to) // null: the frames are taken to be the same
		if err != nil {
			t.Fatal(err)
		}
		var errs [3]error
		n := testing.AllocsPerRun(100, func() {
			_, _, errs[0] = geo.TransformCoords(from, to, 391000, 5820000)
			_, _, _, errs[1] = shift.Transform(391000, 5820000, 10, 2020)
			_, _, _, errs[2] = shift.Inverse(391000, 5820000, 10, 2020)
		})
		if n != 0 || errs != [3]error{} {
			t.Errorf("%s: %v allocations, errors %v, want none", tc.name, n, errs)
		}
	}
}
