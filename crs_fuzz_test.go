package geodesy_test

import (
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// FuzzParseCRS gives each parser the same text. None may panic or overflow
// the stack (issue #8), and a CRS comes back exactly when the error is nil.
//
//	go test -run '^$' -fuzz FuzzParseCRS -fuzztime 20s .
func FuzzParseCRS(f *testing.F) {
	f.Add(boundCompoundWKT)
	f.Add(boundCompoundPROJJSON)
	for _, tc := range primeMeridianCases {
		f.Add(tc.def)
	}
	f.Add("+proj=utm +zone=10 +ellps=GRS80 +units=us-ft")
	f.Add("+proj=tmerc +lon_0=-0d30'W +k=1 +ellps=GRS80")
	f.Add(`{"type":"GeographicCRS","x":NaN,"y":-Infinity}`)
	f.Add(nested("A", 65, "[", "]"))
	f.Add(strings.Repeat("[", 65))
	f.Fuzz(func(t *testing.T, s string) {
		check := func(name string, c *geo.CRS, err error) {
			if (c == nil) == (err == nil) {
				t.Errorf("%s(%q) = %v, %v", name, s, c, err)
			}
		}
		c, err := geo.ParseWKT(s)
		check("ParseWKT", c, err)
		c, err = geo.ParsePROJJSON([]byte(s))
		check("ParsePROJJSON", c, err)
		c, err = geo.ParseProjString(s)
		check("ParseProjString", c, err)
		c, err = geo.ParseCRS(s)
		check("ParseCRS", c, err)
	})
}
