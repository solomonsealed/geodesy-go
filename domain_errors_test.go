package geodesy_test

import (
	"errors"
	"math"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// Points outside the domain are ordinary in some data: a fifth of a
// geostationary satellite's full-disk image is space. Each costs one
// allocation, for an error that names the point when it is read.
func TestDomainErrors(t *testing.T) {
	parse := func(def string) *geo.CRS {
		c, err := geo.ParseCRS(def)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	goes := parse("+proj=geos +h=35786023 +lon_0=-75 +sweep=x +ellps=GRS80")
	pole := parse("+proj=ob_tran +o_proj=longlat +o_lon_p=0 +o_lat_p=39.25 +lon_0=18")
	nan := float32(math.NaN())
	grid, err := geo.NewVerticalGrid(0, 0, 1, 1, 3, 2, []float32{1, nan, nan, 2, nan, nan})
	if err != nil {
		t.Fatal(err)
	}
	shift := &geo.VerticalShift{Grids: []*geo.VerticalGrid{grid, grid}, Multiplier: 1}
	xy := func(f func(x, y float64) (float64, float64, error)) func(x, y float64) error {
		return func(x, y float64) error { _, _, err := f(x, y); return err }
	}
	z := func(f func(lon, lat, z float64) (float64, error)) func(x, y float64) error {
		return func(x, y float64) error { _, err := f(x, y, 0); return err }
	}
	value := func(lon, lat float64) error { _, err := grid.Value(lon, lat); return err }
	const outside = "geodesy: coordinate outside the projection domain: "
	for _, c := range []struct {
		name string
		f    func(x, y float64) error
		x, y float64
		want string
	}{
		{"Forward, beyond a pole", xy(goes.Forward), -75, 95, "(-75, 95)"},
		{"Forward, behind the Earth", xy(goes.Forward), 105, 0, "(105, 0)"},
		{"Inverse, in space", xy(goes.Inverse), 5e6, -5e6, "(5e+06, -5e+06)"},
		{"Inverse, infinite", xy(goes.Inverse), math.Inf(1), 0, "(+Inf, 0)"},
		{"Inverse, rotated and infinite", xy(pole.Inverse), 0, math.Inf(-1), "(0, -Inf)"},
		{"Value, outside", value, 45, -40, "(45, -40) is outside the vertical grid"},
		{"Value, no data", value, 1.75, 0.5, "no vertical grid data at (1.75, 0.5)"},
		{"VerticalShift, outside", z(shift.Forward), 45, -40, "(45, -40) is outside the vertical grids"},
		{"VerticalShift, no data", z(shift.Inverse), 1.75, 0.5, "no vertical grid data at (1.75, 0.5)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var err error
			allocs := testing.AllocsPerRun(100, func() { err = c.f(c.x, c.y) })
			if !errors.Is(err, geo.ErrOutsideDomain) || err.Error() != outside+c.want {
				t.Errorf("error %q, want %q wrapping ErrOutsideDomain", err, outside+c.want)
			}
			if allocs > 1 {
				t.Errorf("%v allocations, want at most 1", allocs)
			}
		})
	}
}
