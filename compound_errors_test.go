package geodesy

import (
	"errors"
	"testing"
)

// The components of the compound CRSs below: a geographic CRS with the
// semi-major axis and the prime meridian given, and a vertical CRS.
func compoundGeogWKT1(a, pm string) string {
	return `GEOGCS["x",DATUM["d",SPHEROID["s",` + a + `,298.257223563]],PRIMEM[` + pm + `],UNIT["degree",0.0174532925199433]]`
}

func compoundGeogWKT2(a, pm string) string {
	return `GEOGCRS["x",DATUM["d",ELLIPSOID["s",` + a + `,298.257223563]],PRIMEM[` + pm + `],CS[ellipsoidal,2],AXIS["latitude",north],AXIS["longitude",east],ANGLEUNIT["degree",0.0174532925199433]]`
}

func compoundGeogJSON(a, pm string) string {
	return `{"type":"GeographicCRS","name":"x","datum":{"type":"GeodeticReferenceFrame","name":"d","ellipsoid":{"name":"s","semi_major_axis":` + a + `,"inverse_flattening":298.257223563},"prime_meridian":` + pm + `},"coordinate_system":{"subtype":"ellipsoidal","axis":[{"name":"Longitude","abbreviation":"lon","direction":"east","unit":"degree"},{"name":"Latitude","abbreviation":"lat","direction":"north","unit":"degree"}]}}`
}

const (
	compoundVertWKT1 = `VERT_CS["NAVD88 height",VERT_DATUM["North American Vertical Datum 1988",2005],UNIT["metre",1],AXIS["Up",UP]]`
	compoundVertWKT2 = `VERTCRS["NAVD88 height",VDATUM["North American Vertical Datum 1988"],CS[vertical,1],AXIS["gravity-related height (H)",up],LENGTHUNIT["metre",1]]`
	compoundVertJSON = `{"type":"VerticalCRS","name":"NAVD88 height","datum":{"type":"VerticalReferenceFrame","name":"North American Vertical Datum 1988"},"coordinate_system":{"subtype":"vertical","axis":[{"name":"Gravity-related height","abbreviation":"H","direction":"up","unit":"metre"}]}}`

	greenwichWKT  = `"Greenwich",0`
	parisWKT      = `"Paris",2.5969213`
	greenwichJSON = `{"name":"Greenwich","longitude":0}`
	parisJSON     = `{"name":"Paris","longitude":2.5969213}`

	noHorizontal = "geodesy: unsupported: compound CRS without a horizontal CRS"
)

// The three ways a compound CRS is written, from its components.
var compoundForms = []struct {
	name     string
	compound func(components ...string) string
	geog     func(a, pm string) string
	vert     string
	// boundVert is the vertical CRS as PROJ writes it with a geoid model.
	boundVert          string
	greenwich, paris   string
	other, otherBound  string // the errors of vert and boundVert alone
	invalid, unsupport string // the errors of an invalid and an unsupported geog
}{
	{
		name: "WKT1",
		compound: func(c ...string) string {
			return `COMPD_CS["c",` + join(c) + `,AUTHORITY["EPSG","9999"]]`
		},
		geog:      compoundGeogWKT1,
		vert:      compoundVertWKT1,
		greenwich: greenwichWKT, paris: parisWKT,
		other:     "geodesy: unsupported: WKT VERT_CS",
		invalid:   "geodesy: invalid WKT ellipsoid",
		unsupport: `geodesy: unsupported: prime meridian "Paris"`,
	},
	{
		name: "WKT2",
		compound: func(c ...string) string {
			return `COMPOUNDCRS["c",` + join(c) + `,ID["EPSG",9999]]`
		},
		geog:       compoundGeogWKT2,
		vert:       compoundVertWKT2,
		boundVert:  `BOUNDCRS[SOURCECRS[` + compoundVertWKT2 + `],TARGETCRS[` + compoundGeogWKT2("6378137", greenwichWKT) + `],ABRIDGEDTRANSFORMATION["t",METHOD["GravityRelatedHeight to Geographic3D"],PARAMETERFILE["Geoid (height correction) model file","g.tif"]]]`,
		greenwich:  greenwichWKT,
		paris:      parisWKT,
		other:      "geodesy: unsupported: WKT VERTCRS",
		otherBound: "geodesy: unsupported: WKT VERTCRS",
		invalid:    "geodesy: invalid WKT ellipsoid",
		unsupport:  `geodesy: unsupported: prime meridian "Paris"`,
	},
	{
		name: "PROJJSON",
		compound: func(c ...string) string {
			return `{"type":"CompoundCRS","name":"c","components":[` + join(c) + `]}`
		},
		geog:       compoundGeogJSON,
		vert:       compoundVertJSON,
		boundVert:  `{"type":"BoundCRS","source_crs":` + compoundVertJSON + `,"target_crs":` + compoundGeogJSON("6378137", greenwichJSON) + `,"transformation":{"name":"t","method":{"name":"GravityRelatedHeight to Geographic3D"},"parameters":[{"name":"Geoid (height correction) model file","value":"g.tif"}]}}`,
		greenwich:  greenwichJSON,
		paris:      parisJSON,
		other:      `geodesy: unsupported: PROJJSON "VerticalCRS"`,
		otherBound: `geodesy: unsupported: PROJJSON "VerticalCRS"`,
		invalid:    "geodesy: invalid semi-major axis -6378137",
		unsupport:  `geodesy: unsupported: prime meridian "Paris"`,
	},
}

func join(parts []string) string {
	s := ""
	for i, p := range parts {
		if i > 0 {
			s += ","
		}
		s += p
	}
	return s
}

// A compound CRS whose horizontal CRS fails used to say, for WKT whatever
// the failure and for PROJJSON when the CRS is unsupported, that it has no
// horizontal CRS, with ErrUnsupported. It fails with the horizontal CRS's
// own error: an invalid one is not ErrUnsupported, and an unsupported one
// names what is unsupported.
func TestCompoundErrors(t *testing.T) {
	for _, f := range compoundForms {
		good := f.geog("6378137", f.greenwich)
		invalid := f.geog("-6378137", f.greenwich)
		unsupported := f.geog("6378137", f.paris)
		verts := []string{f.vert}
		if f.boundVert != "" {
			verts = append(verts, f.boundVert)
		}
		for _, c := range []struct {
			name, def, want string
			unsupported     bool
		}{
			{"invalid horizontal alone", invalid, f.invalid, false},
			{"unsupported horizontal alone", unsupported, f.unsupport, true},
			{"vertical alone", f.vert, f.other, true},
			{"invalid horizontal", f.compound(invalid, f.vert), f.invalid, false},
			{"unsupported horizontal", f.compound(unsupported, f.vert), f.unsupport, true},
			{"vertical first", f.compound(f.vert, unsupported), f.unsupport, true},
			{"invalid after unsupported", f.compound(unsupported, invalid, f.vert), f.invalid, false},
			{"two vertical", f.compound(f.vert, f.vert), noHorizontal, true},
			{"nested, invalid horizontal", f.compound(f.compound(invalid, f.vert), f.vert), f.invalid, false},
			{"nested, two vertical", f.compound(f.compound(f.vert, f.vert), f.vert), noHorizontal, true},
		} {
			crs, err := ParseCRS(c.def)
			if crs != nil || err == nil || err.Error() != c.want || errors.Is(err, ErrUnsupported) != c.unsupported {
				t.Errorf("%s, %s: CRS %v, error %v; want %q with ErrUnsupported %v", f.name, c.name, crs != nil, err, c.want, c.unsupported)
			}
		}
		if f.boundVert != "" {
			for _, c := range []struct{ name, def, want string }{
				{"bound vertical alone", f.boundVert, f.otherBound},
				{"unsupported horizontal, bound vertical", f.compound(unsupported, f.boundVert), f.unsupport},
				{"bound vertical first", f.compound(f.boundVert, unsupported), f.unsupport},
				{"two bound vertical", f.compound(f.boundVert, f.boundVert), noHorizontal},
			} {
				crs, err := ParseCRS(c.def)
				if crs != nil || err == nil || err.Error() != c.want || !errors.Is(err, ErrUnsupported) {
					t.Errorf("%s, %s: CRS %v, error %v; want %q with ErrUnsupported", f.name, c.name, crs != nil, err, c.want)
				}
			}
		}
		// A component that reads is still taken, whatever fails before it.
		for _, v := range verts {
			for name, def := range map[string]string{
				"horizontal and vertical":   f.compound(good, v),
				"vertical first":            f.compound(v, good),
				"invalid before a good one": f.compound(invalid, good, v),
			} {
				crs, err := ParseCRS(def)
				if err != nil || !crs.IsGeographic() {
					t.Errorf("%s, %s: %v, %v", f.name, name, crs, err)
					continue
				}
				if v == f.vert && crs.VerticalDatum != "North American Vertical Datum 1988" {
					t.Errorf("%s, %s: vertical datum %q", f.name, name, crs.VerticalDatum)
				}
			}
		}
	}
}
