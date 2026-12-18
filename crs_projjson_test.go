package geodesy_test

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// A document that is not JSON goes through the scan for Python's NaN and
// Infinity tokens, which copied the rest of the document at every byte
// (issue #7): 200 kB of it took 3.2 s and allocated about 20 GB. The work
// is now linear in the document's size, so the allocation is held to a
// small multiple of it, here 32 bytes a byte of input.
func TestParsePROJJSONInvalidLinear(t *testing.T) {
	for _, doc := range []string{
		"{" + strings.Repeat("x", 50_000),
		`{"a":` + strings.Repeat(`"\"",NaN,`, 5_000),
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err := geo.ParseCRS(doc)
		runtime.ReadMemStats(&after)
		if err == nil || !strings.HasPrefix(err.Error(), "geodesy: invalid PROJJSON: ") {
			t.Errorf("ParseCRS(%.20q...) = %v, want invalid PROJJSON", doc, err)
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > 32*uint64(len(doc)) {
			t.Errorf("ParseCRS of %d bytes of invalid PROJJSON allocated %d bytes, more than 32 a byte", len(doc), n)
		}
	}
}

// nonFiniteCRS is a compound CRS in PROJJSON with a placeholder <key> for
// a number in each kind of member geodesy reads, and in a bounding box,
// which it ignores. The projected CRS's name holds the tokens Python's json
// writes for non-finite numbers, in a string.
const nonFiniteCRS = `{"type":"CompoundCRS","name":"OSGB36 / British National Grid + ODN height","components":[` +
	`{"type":"ProjectedCRS","name":"NaN \"Infinity\" -Infinity\\",` +
	`"base_crs":{"type":"GeographicCRS","name":"OSGB36","datum":{"type":"GeodeticReferenceFrame","name":"Ordnance Survey of Great Britain 1936",` +
	`"ellipsoid":{"name":"Airy 1830","semi_major_axis":<a>,"inverse_flattening":<rf>},"prime_meridian":{"name":"Greenwich","longitude":<pm>}},` +
	`"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Geodetic latitude","abbreviation":"Lat","direction":"north","unit":{"type":"AngularUnit","name":"degree","conversion_factor":<deg>}},{"name":"Geodetic longitude","abbreviation":"Lon","direction":"east","unit":"degree"}]}},` +
	`"conversion":{"name":"British National Grid","method":{"name":"Transverse Mercator","id":{"authority":"EPSG","code":<method>}},"parameters":[` +
	`{"name":"Latitude of natural origin","value":49,"unit":"degree","id":{"authority":"EPSG","code":8801}},` +
	`{"name":"Longitude of natural origin","value":-2,"unit":"degree","id":{"authority":"EPSG","code":8802}},` +
	`{"name":"Scale factor at natural origin","value":0.9996012717,"unit":"unity","id":{"authority":"EPSG","code":8805}},` +
	`{"name":"False easting","value":<fe>,"unit":{"type":"LinearUnit","name":"metre","conversion_factor":<feunit>},"id":{"authority":"EPSG","code":<feid>}},` +
	`{"name":"False northing","value":-100000,"unit":"metre","id":{"authority":"EPSG","code":8807}}]},` +
	`"coordinate_system":{"subtype":"Cartesian","axis":[{"name":"Easting","abbreviation":"E","direction":"east","unit":{"type":"LinearUnit","name":"metre","conversion_factor":<m>}},{"name":"Northing","abbreviation":"N","direction":"north","unit":"metre"}]},` +
	`"bbox":{"south_latitude":<south>,"west_longitude":-9.01,"north_latitude":61.01,"east_longitude":2.01},` +
	`"id":{"authority":"EPSG","code":<id>}},` +
	`{"type":"VerticalCRS","name":"ODN height","datum":{"type":"VerticalReferenceFrame","name":"Ordnance Datum Newlyn"},` +
	`"coordinate_system":{"subtype":"vertical","axis":[{"name":"Gravity-related height","abbreviation":"H","direction":"up","unit":{"type":"LinearUnit","name":"metre","conversion_factor":<vm>}}]}}]}`

// nonFiniteDefaults are the finite numbers of nonFiniteCRS.
var nonFiniteDefaults = map[string]string{
	"a": "6377563.396", "rf": "299.3249646", "pm": "0", "deg": "0.0174532925199433",
	"method": "9807", "fe": "400000", "feunit": "1", "feid": "8806", "m": "1",
	"south": "49.75", "id": "27700", "vm": "1",
}

// nonFiniteDoc returns nonFiniteCRS with v at the placeholder key and the
// finite defaults elsewhere.
func nonFiniteDoc(t *testing.T, key, v string) string {
	t.Helper()
	var r []string
	for k, d := range nonFiniteDefaults {
		if k == key {
			d = v
		}
		r = append(r, "<"+k+">", d)
	}
	doc := strings.NewReplacer(r...).Replace(nonFiniteCRS)
	if strings.Contains(doc, "<") {
		t.Fatalf("nonFiniteCRS has a placeholder without a default: %s", doc)
	}
	return doc
}

// Python's json writes NaN and ±Infinity as bare tokens, which
// ParsePROJJSON refused with "invalid escape sequence" (issue #19). Each
// now decodes to its float, as an overflowing number (1e400) does. A
// non-finite number is refused, with an error that names it, in every
// member geodesy reads; in one it ignores, such as a bounding box, it is
// ignored. The tokens in strings are left as they are.
func TestParsePROJJSONNonFinite(t *testing.T) {
	want, err := geo.ParsePROJJSON([]byte(nonFiniteDoc(t, "", "")))
	if err != nil {
		t.Fatalf("ParsePROJJSON of the finite document: %v", err)
	}
	const name = `NaN "Infinity" -Infinity\`
	if want.Name != name || want.Code != "EPSG:27700" || want.VerticalDatum != "Ordnance Datum Newlyn" || want.VerticalUnits() != 1 {
		t.Fatalf("ParsePROJJSON of the finite document = %q, %q, %q, %v", want.Name, want.Code, want.VerticalDatum, want.VerticalUnits())
	}
	// Each placeholder, and what an error refusing a non-finite number
	// there says ("" for one ParsePROJJSON ignores).
	members := []struct{ key, err string }{
		{"a", "invalid semi-major axis "},
		{"rf", "invalid inverse flattening "},
		{"pm", "invalid PROJJSON prime meridian "},
		{"deg", "invalid PROJJSON unit "},
		{"method", "invalid PROJJSON id "},
		{"fe", `invalid PROJJSON parameter "False easting" value `},
		{"feunit", "invalid PROJJSON unit "},
		{"feid", "invalid PROJJSON id "},
		{"m", "invalid PROJJSON unit "},
		{"id", "invalid PROJJSON id "},
		{"vm", "invalid PROJJSON unit "},
		{"south", ""},
	}
	for _, v := range []struct {
		token string
		f     float64
	}{
		{"NaN", math.NaN()},
		{"Infinity", math.Inf(1)},
		{"-Infinity", math.Inf(-1)},
		{"1e400", math.Inf(1)},
		{"-1e400", math.Inf(-1)},
	} {
		for _, m := range members {
			t.Run(m.key+"="+v.token, func(t *testing.T) {
				doc := nonFiniteDoc(t, m.key, v.token)
				c, err := geo.ParsePROJJSON([]byte(doc))
				if m.err == "" {
					if err != nil {
						t.Fatalf("ParsePROJJSON: %v, want the CRS without %s", err, v.token)
					}
					if c.Name != name || c.Code != want.Code || c.String() != want.String() || c.VerticalDatum != want.VerticalDatum || c.VerticalUnits() != want.VerticalUnits() {
						t.Errorf("ParsePROJJSON = %q %q %s %q %v, want %q %q %s %q %v", c.Name, c.Code, c, c.VerticalDatum, c.VerticalUnits(),
							want.Name, want.Code, want, want.VerticalDatum, want.VerticalUnits())
					}
					return
				}
				// The error names the member and the value as Go prints
				// it: NaN, +Inf or -Inf.
				if err == nil || !strings.Contains(err.Error(), m.err) || !strings.Contains(err.Error(), fmt.Sprint(v.f)) {
					t.Fatalf("ParsePROJJSON = %v, %v; want an error with %q and %v", c, err, m.err, v.f)
				}
				if errors.Is(err, geo.ErrUnsupported) {
					t.Errorf("ParsePROJJSON: %v, an ErrUnsupported; want an invalid PROJJSON", err)
				}
			})
		}
	}
}

// CRSFromPROJJSON refuses a non-finite number given in Go, as ParsePROJJSON
// does one in the document.
func TestCRSFromPROJJSONNonFinite(t *testing.T) {
	for _, f := range []any{math.NaN(), math.Inf(1), float32(math.Inf(-1))} {
		m := map[string]any{"type": "GeographicCRS", "name": "x", "datum": map[string]any{
			"name": "d", "ellipsoid": map[string]any{"name": "e", "semi_major_axis": 6378137, "inverse_flattening": f},
		}}
		c, err := geo.CRSFromPROJJSON(m)
		if err == nil || !strings.Contains(err.Error(), "invalid inverse flattening "+fmt.Sprint(f)) {
			t.Errorf("CRSFromPROJJSON with inverse_flattening %v = %v, %v; want it refused", f, c, err)
		}
	}
}
